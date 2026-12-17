package l4

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"unicode/utf8"

	"github.com/HugoSkylight/truth-driven-lifecycle-engineering/tools/ssot-lint/internal/config"
	"github.com/HugoSkylight/truth-driven-lifecycle-engineering/tools/ssot-lint/internal/covers"
	"github.com/HugoSkylight/truth-driven-lifecycle-engineering/tools/ssot-lint/internal/landing"
	"github.com/HugoSkylight/truth-driven-lifecycle-engineering/tools/ssot-lint/internal/mdmodel"
	"github.com/HugoSkylight/truth-driven-lifecycle-engineering/tools/ssot-lint/internal/symbols"
)

const RetiredContextMark = "类别:**退役 Context**"

var (
	NonCodeDeliveryRoots = map[string]struct{}{
		"docs":    {},
		".agents": {},
		".claude": {},
		".gitlab": {},
		"wiki":    {},
		"tools":   {},
	}
	NonCodeDeliverySuffixes = map[string]struct{}{
		".md":   {},
		".txt":  {},
		".json": {},
		".yaml": {},
		".yml":  {},
		".toml": {},
		".lock": {},
	}
	rustProptestStartRe = regexp.MustCompile(`\b(?:proptest|proptest_state_machine)!\s*\{`)
	rustMacroFnRe       = regexp.MustCompile(`\bfn\s+([A-Za-z_][A-Za-z0-9_]*)\s*(?:<[^>]*>)?\s*\(`)
)

type GitReadError struct {
	Message string
}

func (e *GitReadError) Error() string {
	return e.Message
}

type ScopeDelta struct {
	Path       string
	Node       string
	Downstream map[string]struct{}
}

type ScopeMap struct {
	Changed            map[string]struct{}
	ProofRequired      map[string]struct{}
	Unresolved         []string
	Graph              *DependencyGraph
	DirectChanged      map[string]struct{}
	SourceAffected     map[string]struct{}
	ProductionAffected map[string]struct{}
	Deltas             []ScopeDelta
	InheritedDebt      map[ClaimPair]struct{}
	RowAuthored        map[string]struct{}
	MixedCodeDelivery  bool
	UnclaimedDebt      map[string]struct{}
}

func (s ScopeMap) Selected() map[string]struct{} {
	out := make(map[string]struct{}, len(s.Changed)+len(s.ProofRequired))
	for k := range s.Changed {
		out[k] = struct{}{}
	}
	for k := range s.ProofRequired {
		out[k] = struct{}{}
	}
	return out
}

func (s ScopeMap) Authored() map[string]struct{} {
	out := make(map[string]struct{}, len(s.DirectChanged)+len(s.SourceAffected)+len(s.ProductionAffected))
	for k := range s.DirectChanged {
		out[k] = struct{}{}
	}
	for k := range s.SourceAffected {
		out[k] = struct{}{}
	}
	for k := range s.ProductionAffected {
		out[k] = struct{}{}
	}
	return out
}

type ScopeOptions struct {
	Claims       map[string][]ClaimPair
	SymbolLookup landing.SymbolLookupFn
}

type VerifyCalculatedOptions struct {
	Claims       map[string][]ClaimPair
	Texts        map[string]string
	SymbolLookup landing.SymbolLookupFn
}

type symbolCacheKey struct {
	suffix string
	hash   [32]byte
}

type SymbolCache struct {
	mu    sync.Mutex
	decls map[symbolCacheKey][]symbols.Decl
}

func NewSymbolCache() *SymbolCache {
	return &SymbolCache{
		decls: make(map[symbolCacheKey][]symbols.Decl),
	}
}

func NewCachedSymbolLookup() landing.SymbolLookupFn {
	return NewSymbolCache().Lookup
}

func (c *SymbolCache) Lookup(filePath, text, symbol string) (bool, error) {
	suf := fileSuffix(filePath)
	if suf != ".go" && !symbols.SupportsAstGrep(filePath) {
		return true, nil
	}
	key := symbolCacheKey{
		suffix: suf,
		hash:   sha256.Sum256([]byte(text)),
	}
	c.mu.Lock()
	decls, cached := c.decls[key]
	c.mu.Unlock()
	if !cached {
		parsed, err := symbols.ListDecls(filePath, text)
		if err != nil {
			return false, err
		}
		c.mu.Lock()
		c.decls[key] = parsed
		c.mu.Unlock()
		decls = parsed
	}
	for _, d := range decls {
		if symbols.MatchesSymbol(d.Name, symbol) {
			return true, nil
		}
	}
	if suf == ".rs" && hasRustProptestFn(text, symbol) {
		return true, nil
	}
	return false, nil
}

func hasRustProptestFn(text, symbol string) bool {
	if !strings.Contains(text, "proptest!") && !strings.Contains(text, "proptest_state_machine!") {
		return false
	}
	short := symbol
	if idx := strings.LastIndex(short, "::"); idx >= 0 {
		short = short[idx+2:]
	}
	if short == "" {
		return false
	}
	masked := maskRustCommentsAndStrings(text)
	for _, loc := range rustProptestStartRe.FindAllStringIndex(masked, -1) {
		braceIdx := loc[1] - 1
		body := landing.Balanced(masked, braceIdx)
		if body == "" {
			continue
		}
		for _, m := range rustMacroFnRe.FindAllStringSubmatch(body, -1) {
			if m[1] == short {
				return true
			}
		}
	}
	return false
}

func maskRustCommentsAndStrings(text string) string {
	n := len(text)
	out := make([]byte, n)
	for i := 0; i < n; {
		ch := text[i]
		if ch == '/' && i+1 < n && text[i+1] == '/' {
			out[i] = ' '
			out[i+1] = ' '
			i += 2
			for i < n && text[i] != '\n' {
				out[i] = ' '
				i++
			}
			continue
		}
		if ch == '/' && i+1 < n && text[i+1] == '*' {
			out[i] = ' '
			out[i+1] = ' '
			i += 2
			depth := 1
			for i < n && depth > 0 {
				if text[i] == '/' && i+1 < n && text[i+1] == '*' {
					out[i] = ' '
					out[i+1] = ' '
					i += 2
					depth++
					continue
				}
				if text[i] == '*' && i+1 < n && text[i+1] == '/' {
					out[i] = ' '
					out[i+1] = ' '
					i += 2
					depth--
					continue
				}
				if text[i] == '\n' {
					out[i] = '\n'
				} else {
					out[i] = ' '
				}
				i++
			}
			continue
		}
		if (ch == 'r' || ch == 'b') && i+1 < n {
			j := i
			if text[j] == 'b' && j+1 < n && text[j+1] == 'r' {
				j++
			}
			if text[j] == 'r' {
				k := j + 1
				hashes := 0
				for k < n && text[k] == '#' {
					hashes++
					k++
				}
				if k < n && text[k] == '"' {
					for p := i; p <= k; p++ {
						out[p] = ' '
					}
					i = k + 1
					for i < n {
						if text[i] == '"' {
							matched := true
							for h := range hashes {
								if i+1+h >= n || text[i+1+h] != '#' {
									matched = false
									break
								}
							}
							if matched {
								for p := i; p <= i+hashes; p++ {
									out[p] = ' '
								}
								i += 1 + hashes
								break
							}
						}
						if text[i] == '\n' {
							out[i] = '\n'
						} else {
							out[i] = ' '
						}
						i++
					}
					continue
				}
			}
		}
		if ch == '"' {
			out[i] = ' '
			i++
			for i < n {
				if text[i] == '\\' && i+1 < n {
					out[i] = ' '
					if text[i+1] == '\n' {
						out[i+1] = '\n'
					} else {
						out[i+1] = ' '
					}
					i += 2
					continue
				}
				c := text[i]
				if c == '\n' {
					out[i] = '\n'
				} else {
					out[i] = ' '
				}
				i++
				if c == '"' {
					break
				}
			}
			continue
		}
		out[i] = ch
		i++
	}
	return string(out)
}

func IsCodeDeliveryPath(relative string) bool {
	clean := normalizeRelPosix(relative)
	if clean == "" || clean == "." {
		return false
	}
	parts := strings.Split(clean, "/")
	if len(parts) <= 1 {
		return false
	}
	if _, nonCodeRoot := NonCodeDeliveryRoots[parts[0]]; nonCodeRoot {
		return false
	}
	suf := strings.ToLower(fileSuffix(parts[len(parts)-1]))
	if _, nonCodeSuffix := NonCodeDeliverySuffixes[suf]; nonCodeSuffix {
		return false
	}
	return true
}

func fileSuffix(p string) string {
	base := path.Base(strings.ReplaceAll(p, `\`, `/`))
	dot := strings.LastIndexByte(base, '.')
	if dot <= 0 || dot == len(base)-1 {
		return ""
	}
	for i := range dot {
		if base[i] != '.' {
			return base[dot:]
		}
	}
	return ""
}

func PathSymbols(value string) []ClaimPair {
	matches := PathSymbolRe.FindAllStringSubmatch(value, -1)
	if len(matches) == 0 {
		return nil
	}
	out := make([]ClaimPair, 0, len(matches))
	for _, m := range matches {
		p := normalizeRelPosix(path.Clean(strings.ReplaceAll(m[1], `\`, `/`)))
		out = append(out, ClaimPair{Path: p, Symbol: m[2]})
	}
	return out
}

type gitExecResult struct {
	stdout []byte
	stderr []byte
	code   int
}

func gitCommandString(args []string) string {
	return "git " + strings.Join(args, " ")
}

func execGit(root string, args []string) gitExecResult {
	cmd := exec.Command("git", args...)
	cmd.Dir = root
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	code := 0
	if err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			code = ee.ExitCode()
		} else {
			code = 1
			if stderr.Len() == 0 {
				stderr.WriteString(err.Error())
			}
		}
	}
	return gitExecResult{stdout: stdout.Bytes(), stderr: stderr.Bytes(), code: code}
}

func gitFailure(args []string, res gitExecResult) string {
	detail := pyTrimSpace(decodeUTF8Replace(res.stderr))
	return fmt.Sprintf("%s 退出码 %d：%s", gitCommandString(args), res.code, detail)
}

func gitOutputText(args []string, payload []byte) (string, error) {
	if !utf8.Valid(payload) {
		return "", &GitReadError{Message: fmt.Sprintf("%s 输出不是合法 UTF-8：invalid utf-8 byte sequence", gitCommandString(args))}
	}
	return normalizeNewlinesStr(string(payload)), nil
}

func gitStdout(root string, args []string) (string, error) {
	res := execGit(root, args)
	if res.code != 0 {
		return "", &GitReadError{Message: gitFailure(args, res)}
	}
	return gitOutputText(args, res.stdout)
}

func revisionKnown(root, against string) bool {
	return execGit(root, []string{"cat-file", "-e", against + "^{commit}"}).code == 0
}

func gitText(root, against, relPath string) (string, error) {
	spec := against + ":" + normalizeRelPosix(relPath)
	args := []string{"show", spec}
	res := execGit(root, args)
	if res.code == 0 {
		return gitOutputText(args, res.stdout)
	}
	if !revisionKnown(root, against) {
		return "", &GitReadError{Message: fmt.Sprintf("%s；基线版本不可读取，无法判定路径缺失", gitFailure(args, res))}
	}
	if execGit(root, []string{"cat-file", "-e", spec}).code != 0 {
		return "", nil
	}
	return "", &GitReadError{Message: gitFailure(args, res)}
}

func isASCIIDigits(s string) bool {
	if s == "" {
		return false
	}
	for i := range len(s) {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

func rsplitSpace2(s string) []string {
	idx2 := strings.LastIndexByte(s, ' ')
	if idx2 < 0 {
		return []string{s}
	}
	idx1 := strings.LastIndexByte(s[:idx2], ' ')
	if idx1 < 0 {
		return []string{s[:idx2], s[idx2+1:]}
	}
	return []string{s[:idx1], s[idx1+1 : idx2], s[idx2+1:]}
}

func gitBatchTexts(root, against string, paths []string) (map[string]string, error) {
	unique := make([]string, 0, len(paths))
	seen := make(map[string]struct{}, len(paths))
	for _, raw := range paths {
		p := normalizeRelPosix(raw)
		if _, ok := seen[p]; ok {
			continue
		}
		seen[p] = struct{}{}
		unique = append(unique, p)
	}
	if len(unique) == 0 {
		return map[string]string{}, nil
	}
	if !revisionKnown(root, against) {
		return nil, &GitReadError{Message: fmt.Sprintf("git cat-file -e %s^{commit} 失败：基线版本不可读取", against)}
	}
	texts := make(map[string]string, len(unique))
	var batchPaths []string
	for _, p := range unique {
		if strings.ContainsRune(p, '\n') {
			t, err := gitText(root, against, p)
			if err != nil {
				return nil, err
			}
			texts[p] = t
		} else {
			batchPaths = append(batchPaths, p)
		}
	}
	if len(batchPaths) == 0 {
		return texts, nil
	}
	specs := make([]string, len(batchPaths))
	var payload strings.Builder
	for i, p := range batchPaths {
		spec := against + ":" + p
		specs[i] = spec
		payload.WriteString(spec)
		payload.WriteByte('\n')
	}
	cmd := exec.Command("git", "cat-file", "--batch")
	cmd.Dir = root
	cmd.Stdin = strings.NewReader(payload.String())
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		code := 1
		if ee, ok := err.(*exec.ExitError); ok {
			code = ee.ExitCode()
		}
		return nil, &GitReadError{Message: gitFailure([]string{"cat-file", "--batch"}, gitExecResult{stderr: stderr.Bytes(), code: code})}
	}
	out := stdout.Bytes()
	pos := 0
	for i, p := range batchPaths {
		nl := bytes.IndexByte(out[pos:], '\n')
		if nl < 0 {
			return nil, &GitReadError{Message: fmt.Sprintf("git cat-file --batch truncated output for %s", specs[i])}
		}
		header := decodeUTF8Replace(out[pos : pos+nl])
		pos += nl + 1
		parts := rsplitSpace2(header)
		if len(parts) != 3 || !isASCIIDigits(parts[2]) {
			texts[p] = ""
			continue
		}
		objType := parts[1]
		size, err := strconv.Atoi(parts[2])
		if err != nil || size < 0 || pos+size > len(out) {
			return nil, &GitReadError{Message: fmt.Sprintf("git cat-file --batch invalid size for %s", specs[i])}
		}
		raw := out[pos : pos+size]
		pos += size + 1
		if objType == "blob" {
			t, err := gitOutputText([]string{"show", specs[i]}, raw)
			if err != nil {
				return nil, err
			}
			texts[p] = t
		} else {
			texts[p] = ""
		}
	}
	return texts, nil
}

func baseContractText(root, against, relPath, legacyRoot string) (string, error) {
	return gitContractText(root, against, normalizeRelPosix(relPath), legacyRoot)
}

func baseContractNames(root, against, legacyRoot string) ([]string, error) {
	roots := []string{ContractRoot}
	if legacyRoot != "" {
		roots = append(roots, legacyRoot)
	}
	args := append([]string{"--literal-pathspecs", "ls-tree", "-r", "--name-only", "-z", against, "--"}, roots...)
	output, err := gitStdout(root, args)
	if err != nil {
		return nil, err
	}
	seen := make(map[string]struct{})
	var names []string
	for _, entry := range strings.Split(output, "\x00") {
		if entry == "" || !strings.HasSuffix(entry, "-contract.md") {
			continue
		}
		if _, ok := seen[entry]; ok {
			continue
		}
		seen[entry] = struct{}{}
		names = append(names, entry)
	}
	return names, nil
}

func scopeLandingState(relPath, text, symbol string, lookup landing.SymbolLookupFn) (string, error) {
	if text == "" {
		return "absent", nil
	}
	return landing.TextStateWithLookup(relPath, text, symbol, false, lookup)
}

func pureRenamedPaths(renames []string) map[string]struct{} {
	out := make(map[string]struct{})
	for _, line := range renames {
		if !strings.HasPrefix(line, "R100\t") {
			continue
		}
		parts := strings.Split(line, "\t")
		if len(parts) >= 3 {
			out[normalizeRelPosix(parts[1])] = struct{}{}
			out[normalizeRelPosix(parts[2])] = struct{}{}
		}
	}
	return out
}

func pathHasSkipDir(relPosix string) bool {
	for _, part := range strings.Split(relPosix, "/") {
		if covers.SkipDirs[part] {
			return true
		}
	}
	return false
}

func BaseClaimsIndex(root, against string, paths map[string]struct{}, renames []string, headClaims map[string][]ClaimPair, cfg config.Config) (map[string][]ClaimPair, error) {
	touched := make(map[string]struct{}, len(paths)+len(renames)*2)
	for p := range paths {
		touched[normalizeRelPosix(p)] = struct{}{}
	}
	for _, line := range renames {
		parts := strings.Split(line, "\t")
		if len(parts) == 3 {
			touched[normalizeRelPosix(parts[1])] = struct{}{}
			touched[normalizeRelPosix(parts[2])] = struct{}{}
		}
	}

	merged := make(map[string]map[ClaimPair]struct{}, len(headClaims))
	for check, landings := range headClaims {
		for _, pair := range landings {
			normPath := normalizeRelPosix(pair.Path)
			if _, ok := touched[normPath]; ok {
				continue
			}
			if merged[check] == nil {
				merged[check] = make(map[ClaimPair]struct{})
			}
			merged[check][ClaimPair{Path: normPath, Symbol: pair.Symbol}] = struct{}{}
		}
	}

	var scanned []string
	_, primaryChanged := touched[config.ConfigRelPath]
	_, legacyChanged := touched[config.LegacyConfigRelPath]
	configChanged := primaryChanged || legacyChanged
	for p := range touched {
		if p == "" || !covers.IsCandidatePath(p) || pathHasSkipDir(p) {
			continue
		}
		underRoot := false
		for _, sr := range cfg.ScanRoots {
			if PathUnder(p, sr) {
				underRoot = true
				break
			}
		}
		if underRoot || configChanged {
			scanned = append(scanned, p)
		}
	}
	sortPosixPaths(scanned)

	texts, err := gitBatchTexts(root, against, scanned)
	if err != nil {
		return nil, err
	}
	for _, p := range scanned {
		attachments, _ := covers.ScanFileAttachments(p, texts[p])
		for _, att := range attachments {
			if merged[att.Claim.CheckID] == nil {
				merged[att.Claim.CheckID] = make(map[ClaimPair]struct{})
			}
			merged[att.Claim.CheckID][ClaimPair{Path: p, Symbol: att.Claim.Symbol}] = struct{}{}
		}
	}

	result := make(map[string][]ClaimPair, len(merged))
	for check, set := range merged {
		pairs := make([]ClaimPair, 0, len(set))
		for pair := range set {
			pairs = append(pairs, pair)
		}
		slices.SortFunc(pairs, compareClaimPairs)
		result[check] = pairs
	}
	return result, nil
}

func InheritedDebts(
	root, against string,
	baseClaims map[string][]ClaimPair,
	renames []string,
	changed map[string]struct{},
	lookup landing.SymbolLookupFn,
	legacyRoot string,
) (map[ClaimPair]struct{}, map[string]struct{}, error) {
	namePaths, err := baseContractNames(root, against, legacyRoot)
	if err != nil {
		return nil, nil, err
	}
	baseContracts, err := gitBatchTexts(root, against, namePaths)
	if err != nil {
		return nil, nil, err
	}

	citedSet := make(map[ClaimPair]struct{})
	for _, p := range namePaths {
		for _, pair := range PathSymbols(baseContracts[p]) {
			citedSet[pair] = struct{}{}
		}
	}

	unclaimed := make(map[string]struct{})
	owners := make(map[ClaimPair]map[string]struct{})
	for _, p := range namePaths {
		c := ParseContractText(p, baseContracts[p])
		for _, test := range c.Tests {
			check := c.Slug + "/" + test.Identity
			unclaimed[check] = struct{}{}
			for _, pair := range PathSymbols(test.Location) {
				citedSet[pair] = struct{}{}
				if owners[pair] == nil {
					owners[pair] = make(map[string]struct{})
				}
				owners[pair][check] = struct{}{}
			}
			for _, pair := range baseClaims[check] {
				norm := ClaimPair{Path: normalizeRelPosix(pair.Path), Symbol: pair.Symbol}
				citedSet[norm] = struct{}{}
				if owners[norm] == nil {
					owners[norm] = make(map[string]struct{})
				}
				owners[norm][check] = struct{}{}
			}
		}
	}

	moved := make(map[string]map[string]struct{})
	for _, line := range renames {
		parts := strings.Split(line, "\t")
		if len(parts) != 3 {
			continue
		}
		oldP := normalizeRelPosix(parts[1])
		newP := normalizeRelPosix(parts[2])
		if path.Base(oldP) == path.Base(newP) {
			oldDir := path.Dir(oldP)
			if moved[oldDir] == nil {
				moved[oldDir] = make(map[string]struct{})
			}
			moved[oldDir][path.Dir(newP)] = struct{}{}
		}
	}

	pureRenamed := pureRenamedPaths(renames)
	touched := make(map[string]struct{}, len(changed))
	for p := range changed {
		norm := normalizeRelPosix(p)
		if _, ok := pureRenamed[norm]; !ok {
			touched[norm] = struct{}{}
		}
	}

	cited := make([]ClaimPair, 0, len(citedSet))
	citedPaths := make([]string, 0, len(citedSet))
	for pair := range citedSet {
		cited = append(cited, pair)
		citedPaths = append(citedPaths, pair.Path)
	}
	slices.SortFunc(cited, compareClaimPairs)

	texts, err := gitBatchTexts(root, against, citedPaths)
	if err != nil {
		return nil, nil, err
	}

	currentTexts := make(map[string]string)
	result := make(map[ClaimPair]struct{})
	for _, pair := range cited {
		before, err := scopeLandingState(pair.Path, texts[pair.Path], pair.Symbol, lookup)
		if err != nil {
			return nil, nil, err
		}
		if before == "ok" {
			for check := range owners[pair] {
				delete(unclaimed, check)
			}
			continue
		}

		currentSet := map[string]struct{}{pair.Path: {}}
		for parent := range moved[path.Dir(pair.Path)] {
			currentSet[path.Join(parent, path.Base(pair.Path))] = struct{}{}
		}
		currents := sortedSetKeys(currentSet)
		for _, current := range currents {
			if before == "hollow" || before == "skipped" {
				_, pTouched := touched[pair.Path]
				_, cTouched := touched[current]
				if pTouched || cTouched {
					continue
				}
			}
			curText, ok := currentTexts[current]
			if !ok {
				target := filepath.Join(root, filepath.FromSlash(current))
				if isRegularFile(target) {
					raw, err := os.ReadFile(target)
					if err != nil {
						return nil, nil, err
					}
					curText = normalizeNewlinesStr(string(raw))
				}
				currentTexts[current] = curText
			}
			after, err := scopeLandingState(current, curText, pair.Symbol, lookup)
			if err != nil {
				return nil, nil, err
			}
			if after == before {
				result[ClaimPair{Path: current, Symbol: pair.Symbol}] = struct{}{}
			}
		}
	}
	return result, unclaimed, nil
}

type e2eClaimTuple struct {
	symbol  string
	checkID string
}

type normalizedE2ECovers struct {
	nonE2E  []e2eClaimTuple
	e2e     map[e2eClaimTuple]struct{}
	retired map[e2eClaimTuple]struct{}
	lines   []string
}

func normalizeE2ECoversLines(relPosix, text string, retired map[string]struct{}) (normalizedE2ECovers, bool) {
	attachments, diagnostics := covers.ScanFileAttachments(relPosix, text)
	if len(diagnostics) > 0 {
		return normalizedE2ECovers{}, false
	}
	nonE2EByLine := make(map[int][]string)
	var nonE2EClaims []e2eClaimTuple
	e2eClaims := make(map[e2eClaimTuple]struct{})
	retiredClaims := make(map[e2eClaimTuple]struct{})
	exemptLines := make(map[int]struct{})
	for _, att := range attachments {
		claim := e2eClaimTuple{symbol: att.Claim.Symbol, checkID: att.Claim.CheckID}
		if strings.HasPrefix(att.Claim.CheckID, "E2E-") {
			e2eClaims[claim] = struct{}{}
			exemptLines[att.Claim.Line] = struct{}{}
			continue
		}
		if _, ok := retired[att.Claim.CheckID]; ok {
			retiredClaims[claim] = struct{}{}
			exemptLines[att.Claim.Line] = struct{}{}
			continue
		}
		nonE2EClaims = append(nonE2EClaims, claim)
		nonE2EByLine[att.Claim.Line] = append(nonE2EByLine[att.Claim.Line], att.Claim.CheckID)
	}
	rawLines := covers.SplitLinesExact(text)
	normalized := make([]string, 0, len(rawLines))
	for idx, line := range rawLines {
		lineno := idx + 1
		_, exempt := exemptLines[lineno]
		kept, inNonE2E := nonE2EByLine[lineno]
		if exempt || inNonE2E {
			if len(kept) > 0 {
				normalized = append(normalized, "__COVERS_NON_E2E__:"+strings.Join(kept, ","))
			}
		} else {
			normalized = append(normalized, line)
		}
	}
	slices.SortFunc(nonE2EClaims, func(a, b e2eClaimTuple) int {
		if a.symbol != b.symbol {
			return strings.Compare(a.symbol, b.symbol)
		}
		return strings.Compare(a.checkID, b.checkID)
	})
	return normalizedE2ECovers{
		nonE2E:  nonE2EClaims,
		e2e:     e2eClaims,
		retired: retiredClaims,
		lines:   normalized,
	}, true
}

func e2eSetsEqual(a, b map[e2eClaimTuple]struct{}) bool {
	if len(a) != len(b) {
		return false
	}
	for k := range a {
		if _, ok := b[k]; !ok {
			return false
		}
	}
	return true
}

func pureE2ECoversOnlyPaths(root, against string, paths map[string]struct{}, retired map[string]struct{}) (map[string]struct{}, error) {
	var candidates []string
	for p := range paths {
		norm := normalizeRelPosix(p)
		if covers.IsCandidatePath(norm) && IsTestPath(norm) && isRegularFile(filepath.Join(root, filepath.FromSlash(norm))) {
			candidates = append(candidates, norm)
		}
	}
	if len(candidates) == 0 {
		return map[string]struct{}{}, nil
	}
	sortPosixPaths(candidates)
	baseTexts, err := gitBatchTexts(root, against, candidates)
	if err != nil {
		return nil, err
	}
	pure := make(map[string]struct{})
	for _, p := range candidates {
		baseText := baseTexts[p]
		if baseText == "" {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(p)))
		if err != nil {
			return nil, err
		}
		headText := normalizeNewlinesStr(string(raw))
		if baseText == headText {
			continue
		}
		baseNorm, ok1 := normalizeE2ECoversLines(p, baseText, retired)
		headNorm, ok2 := normalizeE2ECoversLines(p, headText, retired)
		if !ok1 || !ok2 {
			continue
		}
		retiredRemovalOnly := true
		for claim := range headNorm.retired {
			if _, ok := baseNorm.retired[claim]; !ok {
				retiredRemovalOnly = false
				break
			}
		}
		exemptChanged := !e2eSetsEqual(baseNorm.e2e, headNorm.e2e) || !e2eSetsEqual(baseNorm.retired, headNorm.retired)
		if slices.Equal(baseNorm.nonE2E, headNorm.nonE2E) && retiredRemovalOnly && exemptChanged && slices.Equal(baseNorm.lines, headNorm.lines) {
			pure[p] = struct{}{}
		}
	}
	return pure, nil
}

func pySplitLines(s string) []string {
	if s == "" {
		return nil
	}
	s = normalizeNewlinesStr(s)
	s = strings.TrimSuffix(s, "\n")
	return strings.Split(s, "\n")
}

func contractRemainder(text string) string {
	rows := LedgerRows(text)
	rowLines := make(map[string]struct{})
	for _, lines := range rows {
		for _, line := range lines {
			rowLines[line] = struct{}{}
		}
	}
	allLines := pySplitLines(text)
	kept := make([]string, 0, len(allLines))
	for _, line := range allLines {
		if _, isRow := rowLines[line]; !isRow {
			kept = append(kept, WithoutDerivedTitles(line))
		}
	}
	return strings.Join(kept, "\n")
}

func RowText(line string) string {
	trimmed := strings.Trim(pyTrimSpace(line), "|")
	rawCells := strings.Split(trimmed, "|")
	cells := make([]string, len(rawCells))
	for i, c := range rawCells {
		cells[i] = WithoutDerivedTitles(pyTrimSpace(c))
	}
	if len(cells) > 0 {
		cells[0] = trimBacktickSpace(cells[0])
	}
	splitCells := mdmodel.SplitTableCells(line, false)
	legacy := (len(splitCells) == 4 && strings.HasPrefix(cells[0], "FT-")) ||
		(len(splitCells) == 5 && strings.HasPrefix(cells[0], "PBT-"))
	if legacy {
		cells = cells[:len(cells)-1]
	}
	return "|" + strings.Join(cells, "|") + "|"
}

func collectContractDiff(
	root, against, relPosix string,
	direct, rowAuthored, deleted map[string]struct{},
	legacyRoot string,
) (map[string]struct{}, error) {
	full := filepath.Join(root, filepath.FromSlash(relPosix))
	before, err := baseContractText(root, against, relPosix, legacyRoot)
	if err != nil {
		return nil, err
	}
	oldRows := LedgerRows(before)
	if !isRegularFile(full) {
		if len(oldRows) > 0 {
			slug := strings.TrimSuffix(path.Base(relPosix), "-contract.md")
			for identity := range oldRows {
				deleted[slug+"/"+identity] = struct{}{}
			}
		}
		return map[string]struct{}{}, nil
	}
	c, err := ParseContract(full)
	if err != nil {
		return nil, err
	}
	raw, err := os.ReadFile(full)
	if err != nil {
		return nil, err
	}
	body := normalizeNewlinesStr(string(raw))

	currentRows := make(map[string][]string)
	for identity, lines := range LedgerRows(body) {
		norm := make([]string, len(lines))
		for i, l := range lines {
			norm[i] = RowText(l)
		}
		currentRows[identity] = norm
	}
	baseRows := make(map[string][]string)
	for identity, lines := range oldRows {
		norm := make([]string, len(lines))
		for i, l := range lines {
			norm[i] = RowText(l)
		}
		baseRows[identity] = norm
	}

	editedRows := make(map[string]struct{})
	for identity, cur := range currentRows {
		if !slices.Equal(baseRows[identity], cur) {
			editedRows[identity] = struct{}{}
			rowAuthored[c.Slug+"/"+identity] = struct{}{}
		}
	}
	changed := make(map[string]struct{}, len(editedRows))
	for identity := range editedRows {
		changed[identity] = struct{}{}
	}
	for identity := range oldRows {
		if _, exists := currentRows[identity]; !exists {
			deleted[c.Slug+"/"+identity] = struct{}{}
		}
	}
	if contractRemainder(before) != contractRemainder(body) {
		for identity := range CheckIDs(c) {
			changed[identity] = struct{}{}
		}
	}
	for identity := range changed {
		direct[c.Slug+"/"+identity] = struct{}{}
	}
	added := make(map[string]struct{})
	for identity := range currentRows {
		if _, existed := oldRows[identity]; !existed {
			added[c.Slug+"/"+identity] = struct{}{}
		}
	}
	return added, nil
}

func collectAuthorityDiff(
	root string,
	graph DependencyGraph,
	relPosix string,
	seeds map[string]struct{},
	deltas *[]ScopeDelta,
	errs *[]string,
) error {
	full := filepath.Join(root, filepath.FromSlash(relPosix))
	node := DocumentNode(relPosix)
	if !isRegularFile(full) {
		seeds[node] = struct{}{}
		for _, src := range sortedSetKeys(graph.Incoming(node, "")) {
			*errs = append(*errs, fmt.Sprintf("%s: removed authority is still referenced by %s", relPosix, src))
		}
		return nil
	}
	raw, err := os.ReadFile(full)
	if err != nil {
		return err
	}
	if strings.Contains(string(raw), RetiredContextMark) {
		return nil
	}
	seeds[node] = struct{}{}
	downstream := make(map[string]struct{})
	for n := range graph.ReverseReachable([]string{node}) {
		if IsCheckNode(n) {
			downstream[n] = struct{}{}
		}
	}
	*deltas = append(*deltas, ScopeDelta{Path: relPosix, Node: node, Downstream: downstream})
	return nil
}

func modulesForChangedProductionPaths(root string, codeCandidates map[string]struct{}) (map[string]struct{}, error) {
	var production []string
	for p := range codeCandidates {
		if IsCodeDeliveryPath(p) && !IsTestPath(p) {
			production = append(production, p)
		}
	}
	affected := make(map[string]struct{})
	if len(production) == 0 {
		return affected, nil
	}
	owned, err := CarrierOwnedPrefixes(root)
	if err != nil {
		return nil, err
	}
	for _, p := range production {
		best := -1
		var owners []string
		for module, prefixes := range owned {
			for _, prefix := range prefixes {
				if !PrefixCovers(prefix, p) {
					continue
				}
				rank := prefixSpecificity(prefix)
				if rank > best {
					best, owners = rank, nil
				}
				if rank == best {
					owners = append(owners, module)
				}
			}
		}
		for _, module := range owners {
			affected[module] = struct{}{}
		}
	}
	return affected, nil
}

func prefixSpecificity(prefix string) int {
	return len(strings.TrimSuffix(prefix, "/**"))
}

func scanContracts(
	root string,
	paths, codeCandidates map[string]struct{},
	claims, baseClaims map[string][]ClaimPair,
) (map[string]struct{}, map[string]struct{}, bool, error) {
	source := make(map[string]struct{})
	production := make(map[string]struct{})
	codeLandingChanged := false
	affectedModules, err := modulesForChangedProductionPaths(root, codeCandidates)
	if err != nil {
		return nil, nil, false, err
	}
	contractFiles, err := globContractFiles(root)
	if err != nil {
		return nil, nil, false, err
	}
	for _, p := range contractFiles {
		c, err := ParseContract(p)
		if err != nil {
			return nil, nil, false, err
		}
		moduleAffected := false
		for _, module := range c.Modules {
			if _, ok := affectedModules[module]; ok {
				moduleAffected = true
				break
			}
		}
		for identity, landings := range RowClaims(c, claims) {
			check := c.Slug + "/" + identity
			if moduleAffected {
				production[check] = struct{}{}
			}
			allLandings := make([]ClaimPair, 0, len(landings)+len(baseClaims[check]))
			allLandings = append(allLandings, landings...)
			allLandings = append(allLandings, baseClaims[check]...)
			for _, pair := range allLandings {
				lp := normalizeRelPosix(pair.Path)
				if _, ok := paths[lp]; ok {
					source[check] = struct{}{}
				}
				if !codeLandingChanged {
					if _, ok := codeCandidates[lp]; ok {
						codeLandingChanged = true
					}
				}
			}
		}
	}
	return source, production, codeLandingChanged, nil
}

func isContractRelPath(relPosix string) bool {
	return PathUnder(relPosix, ContractRoot) && strings.HasSuffix(path.Base(relPosix), "-contract.md")
}

func CalculateScope(root, against string, opts ScopeOptions) (ScopeMap, error) {
	base, err := ResolveMergeBase(root, against)
	if err != nil {
		return ScopeMap{}, err
	}
	cfg, err := config.Load(root)
	if err != nil {
		return ScopeMap{}, err
	}
	graph, err := BuildDependencyGraph(root)
	if err != nil {
		return ScopeMap{}, err
	}
	rawPaths, err := ChangedPaths(root, base)
	if err != nil {
		return ScopeMap{}, err
	}
	paths := make(map[string]struct{}, len(rawPaths))
	for p := range rawPaths {
		paths[normalizeRelPosix(p)] = struct{}{}
	}
	renamesOut, err := gitStdout(root, []string{"-c", "core.quotepath=false", "diff", "-M", "--name-status", "--diff-filter=R", base})
	if err != nil {
		return ScopeMap{}, err
	}
	renames := pySplitLines(renamesOut)
	pureRenamed := pureRenamedPaths(renames)

	claims := opts.Claims
	if claims == nil {
		cl, _, err := ClaimsAndDiagnostics(root)
		if err != nil {
			return ScopeMap{}, err
		}
		claims = cl
	}
	baseClaims, err := BaseClaimsIndex(root, base, paths, renames, claims, cfg)
	if err != nil {
		return ScopeMap{}, err
	}

	direct := make(map[string]struct{})
	rowAuthored := make(map[string]struct{})
	addedRows := make(map[string]struct{})
	seeds := make(map[string]struct{})
	deleted := make(map[string]struct{})
	var deltas []ScopeDelta
	var errs []string
	hasContractChange := false

	sortedPaths := sortedSetKeys(paths)
	sortPosixPaths(sortedPaths)
	for _, rel := range sortedPaths {
		if isContractRelPath(rel) {
			hasContractChange = true
			added, err := collectContractDiff(root, base, rel, direct, rowAuthored, deleted, cfg.LegacyContractRoot)
			if err != nil {
				return ScopeMap{}, err
			}
			for id := range added {
				addedRows[id] = struct{}{}
			}
		} else if IsL2Path(rel) || IsL3Path(rel) {
			if err := collectAuthorityDiff(root, graph, rel, seeds, &deltas, &errs); err != nil {
				return ScopeMap{}, err
			}
		}
	}
	pureE2E, err := pureE2ECoversOnlyPaths(root, base, paths, deleted)
	if err != nil {
		return ScopeMap{}, err
	}
	codeCandidates := setDifference(setDifference(paths, pureRenamed), pureE2E)

	source, production, codeLandingChanged, err := scanContracts(root, paths, codeCandidates, claims, baseClaims)
	if err != nil {
		return ScopeMap{}, err
	}
	hasCodeChange := codeLandingChanged
	if !hasCodeChange {
		for p := range codeCandidates {
			if IsCodeDeliveryPath(p) {
				hasCodeChange = true
				break
			}
		}
	}

	startSet := make(map[string]struct{}, len(seeds)+len(deleted)+len(direct)+len(source)+len(production))
	for k := range seeds {
		startSet[k] = struct{}{}
	}
	for k := range deleted {
		startSet[k] = struct{}{}
	}
	for k := range direct {
		startSet[k] = struct{}{}
	}
	for k := range source {
		startSet[k] = struct{}{}
	}
	for k := range production {
		startSet[k] = struct{}{}
	}
	reached := graph.ReverseReachable(sortedSetKeys(startSet))
	checks := make(map[string]struct{})
	for node := range reached {
		if IsCheckNode(node) {
			if _, isDeleted := deleted[node]; !isDeleted {
				checks[node] = struct{}{}
			}
		}
	}

	debt, unclaimed, err := InheritedDebts(root, base, baseClaims, renames, paths, opts.SymbolLookup, cfg.LegacyContractRoot)
	if err != nil {
		return ScopeMap{}, err
	}
	if !hasCodeChange {
		for id := range addedRows {
			unclaimed[id] = struct{}{}
		}
		if cfg.LegacyUnclaimedAllowlist != nil {
			for _, id := range sortedSetKeys(addedRows) {
				if _, allowed := cfg.LegacyUnclaimedAllowlist[id]; !allowed && len(claims[id]) == 0 {
					errs = append(errs, id+": new FT/PBT row has no @covers claim; register it in .ssot-lint.json (or legacy docs/.ssot.json) legacy_unclaimed_allowlist as accepted design not yet implemented, or claim it with a test")
				}
			}
		}
	} else if cfg.LegacyUnclaimedAllowlist != nil {
		for id := range unclaimed {
			if _, allowed := cfg.LegacyUnclaimedAllowlist[id]; !allowed {
				delete(unclaimed, id)
			}
		}
	}

	graphCopy := graph
	return ScopeMap{
		Changed:            direct,
		ProofRequired:      setDifference(checks, direct),
		Unresolved:         errs,
		Graph:              &graphCopy,
		DirectChanged:      direct,
		SourceAffected:     source,
		ProductionAffected: production,
		Deltas:             deltas,
		InheritedDebt:      debt,
		RowAuthored:        rowAuthored,
		MixedCodeDelivery:  hasContractChange && hasCodeChange,
		UnclaimedDebt:      unclaimed,
	}, nil
}

func AlignmentViolations(calculated ScopeMap) []string {
	var out []string
	for _, delta := range calculated.Deltas {
		if len(delta.Downstream) == 0 {
			out = append(out, fmt.Sprintf("%s: no downstream ledger checks for changed authority", delta.Path))
		}
	}
	return out
}

func UnknownCheckViolations(c Contract, selected map[string]struct{}) []string {
	known := CheckIDs(c)
	var out []string
	for _, id := range sortedSetKeys(setDifference(selected, known)) {
		out = append(out, fmt.Sprintf("%s: unknown scoped check %s", c.Slug, id))
	}
	return out
}

func VerifyChecks(root string, c Contract, selected map[string]struct{}, opts VerifyOptions) ([]string, error) {
	errs := UnknownCheckViolations(c, selected)
	sub, err := VerifyContract(root, c, opts)
	if err != nil {
		return nil, err
	}
	return append(errs, sub...), nil
}

func contractsBySlug(root string) (map[string][]Contract, error) {
	files, err := globContractFiles(root)
	if err != nil {
		return nil, err
	}
	result := make(map[string][]Contract)
	for _, p := range files {
		c, err := ParseContract(p)
		if err != nil {
			return nil, err
		}
		result[c.Slug] = append(result[c.Slug], c)
	}
	return result, nil
}

func authoredHygieneViolations(
	root, against string,
	selected map[string]map[string]struct{},
	index map[string]map[string]struct{},
	mixedCodeDelivery bool,
	claims map[string][]ClaimPair,
	stories *StoryInventory,
	modules map[string]string,
	prefixes map[string][]string,
	seamNames map[string]map[string]struct{},
) ([]string, error) {
	if against == "" {
		return nil, nil
	}
	changed, err := ChangedPaths(root, against)
	if err != nil {
		return nil, err
	}
	sortedChanged := sortedSetKeys(changed)
	sortPosixPaths(sortedChanged)
	var errs []string
	for _, rawRel := range sortedChanged {
		rel := normalizeRelPosix(rawRel)
		if !isContractRelPath(rel) {
			continue
		}
		full := filepath.Join(root, filepath.FromSlash(rel))
		if isRegularFile(full) {
			c, err := ParseContract(full)
			if err != nil {
				return nil, err
			}
			if _, ok := selected[c.Slug]; !ok {
				sub, err := VerifyContract(root, c, VerifyOptions{
					Index:     index,
					Claims:    claims,
					Stories:   stories,
					Modules:   modules,
					Prefixes:  prefixes,
					SeamNames: seamNames,
				})
				if err != nil {
					return nil, err
				}
				errs = append(errs, sub...)
			}
			hyg, err := VerifyAuthoredContractHygiene(root, c, against)
			if err != nil {
				return nil, err
			}
			errs = append(errs, hyg...)
			if mixedCodeDelivery {
				mix, err := VerifyMixedContractCodeDelivery(root, c, against)
				if err != nil {
					return nil, err
				}
				errs = append(errs, mix...)
			}
		} else if mixedCodeDelivery {
			baseText, err := GitContractText(root, against, full)
			if err != nil {
				return nil, err
			}
			if baseText != "" {
				slug := strings.TrimSuffix(path.Base(rel), "-contract.md")
				errs = append(errs, fmt.Sprintf("%s: mixed contract+code change must not delete base contract %s; use a standalone Design Amendment MR", slug, rel))
			}
		}
	}
	return errs, nil
}

func subsetReadiness(
	root string,
	c Contract,
	rows map[string]struct{},
	debt map[ClaimPair]struct{},
	claims map[string][]ClaimPair,
	unclaimed map[string]struct{},
	texts map[string]string,
	lookup landing.SymbolLookupFn,
) ([]string, error) {
	if len(rows) == 0 {
		return nil, nil
	}
	scoped := c
	filtered := make([]FrozenTest, 0, len(rows))
	for _, t := range c.Tests {
		if _, ok := rows[t.Identity]; ok {
			filtered = append(filtered, t)
		}
	}
	scoped.Tests = filtered
	return VerifyImplementationReadiness(root, scoped, ReadinessOptions{
		Debt:         debt,
		Claims:       claims,
		Unclaimed:    unclaimed,
		Texts:        texts,
		SymbolLookup: lookup,
	})
}

func authoredReadinessViolations(
	root string,
	c Contract,
	slug string,
	identities map[string]struct{},
	calculated ScopeMap,
	claims map[string][]ClaimPair,
	texts map[string]string,
	lookup landing.SymbolLookupFn,
) ([]string, error) {
	allAuthored := calculated.Authored()
	authored := make(map[string]struct{})
	for id := range identities {
		if _, ok := allAuthored[slug+"/"+id]; ok {
			authored[id] = struct{}{}
		}
	}
	if len(authored) == 0 {
		return nil, nil
	}
	if !calculated.MixedCodeDelivery {
		return subsetReadiness(root, c, authored, calculated.InheritedDebt, claims, calculated.UnclaimedDebt, texts, lookup)
	}
	strictRows := make(map[string]struct{})
	for id := range authored {
		if _, ok := calculated.RowAuthored[slug+"/"+id]; ok {
			strictRows[id] = struct{}{}
		}
	}
	e1, err := subsetReadiness(root, c, strictRows, nil, claims, nil, texts, lookup)
	if err != nil {
		return nil, err
	}
	e2, err := subsetReadiness(root, c, setDifference(authored, strictRows), calculated.InheritedDebt, claims, calculated.UnclaimedDebt, texts, lookup)
	if err != nil {
		return nil, err
	}
	return append(e1, e2...), nil
}

func VerifyCalculated(root string, calculated ScopeMap, against string, opts VerifyCalculatedOptions) ([]string, error) {
	errs := make([]string, 0, len(calculated.Unresolved))
	errs = append(errs, calculated.Unresolved...)
	errs = append(errs, AlignmentViolations(calculated)...)

	contracts, err := contractsBySlug(root)
	if err != nil {
		return nil, err
	}
	index := make(map[string]map[string]struct{}, len(contracts))
	for slug, cands := range contracts {
		if len(cands) == 1 {
			index[slug] = CheckIDs(cands[0])
		}
	}
	claims := opts.Claims
	if claims == nil {
		cl, _, err := ClaimsAndDiagnostics(root)
		if err != nil {
			return nil, err
		}
		claims = cl
	}
	stories, err := StoryIndex(root)
	if err != nil {
		return nil, err
	}
	modules, err := ModulePages(root)
	if err != nil {
		return nil, err
	}
	prefixes, err := CarrierPrefixes(root)
	if err != nil {
		return nil, err
	}
	seamNames := make(map[string]map[string]struct{}, len(modules))
	for mod := range modules {
		names, err := ModuleSeamNames(root, mod)
		if err != nil {
			return nil, err
		}
		seamNames[mod] = names
	}

	selected := make(map[string]map[string]struct{})
	for ref := range calculated.Selected() {
		idx := strings.LastIndexByte(ref, '/')
		if idx < 0 {
			continue
		}
		slug, id := ref[:idx], ref[idx+1:]
		if selected[slug] == nil {
			selected[slug] = make(map[string]struct{})
		}
		selected[slug][id] = struct{}{}
	}
	for _, slug := range sortedMapKeys(selected) {
		identities := selected[slug]
		cands := contracts[slug]
		if len(cands) != 1 {
			errs = append(errs, fmt.Sprintf("unknown or ambiguous Contract %s", slug))
			continue
		}
		c := cands[0]
		checkErrs, err := VerifyChecks(root, c, identities, VerifyOptions{
			Index:     index,
			Claims:    claims,
			Stories:   &stories,
			Modules:   modules,
			Prefixes:  prefixes,
			SeamNames: seamNames,
		})
		if err != nil {
			return nil, err
		}
		errs = append(errs, checkErrs...)
		readinessErrs, err := authoredReadinessViolations(root, c, slug, identities, calculated, claims, opts.Texts, opts.SymbolLookup)
		if err != nil {
			return nil, err
		}
		errs = append(errs, readinessErrs...)
	}

	hygErrs, err := authoredHygieneViolations(root, against, selected, index, calculated.MixedCodeDelivery, claims, &stories, modules, prefixes, seamNames)
	if err != nil {
		return nil, err
	}
	errs = append(errs, hygErrs...)
	return dedupeStrings(errs), nil
}

package l4

import (
	"fmt"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/HugoSkylight/truth-driven-lifecycle-engineering/tools/ssot-lint/internal/config"
	"github.com/HugoSkylight/truth-driven-lifecycle-engineering/tools/ssot-lint/internal/covers"
	"github.com/HugoSkylight/truth-driven-lifecycle-engineering/tools/ssot-lint/internal/landing"
	"github.com/HugoSkylight/truth-driven-lifecycle-engineering/tools/ssot-lint/internal/pyre"
)

type SymbolLookupFn = landing.SymbolLookupFn

type e2eFlowSection struct {
	flow     string
	hashes   string
	diagrams []string
}

type funcUnit struct {
	name string
	recv string
	code string
	file string
}

type directImport struct {
	aliases  []string
	targetRT string
}

type fileImportInfo struct {
	direct       []directImport
	protoAliases map[string]string
}

type pkgUnitCacheKey struct {
	dir    string
	suffix string
}

type pkgUnitCacheEntry struct {
	units         []funcUnit
	importsByFile map[string]fileImportInfo
}

type peerPattern struct {
	runtime string
	re      *pyre.Regexp
}

var (
	e2eHeadingRe         = regexp.MustCompile(`\A(#{2,6})` + pyre.SpaceClass + `+(E2E-` + pyre.DigitClass + `{2})`)
	anyHeadingLineRe     = regexp.MustCompile(`\A#{1,6}` + pyre.SpaceClass)
	e2eParticipantRe     = regexp.MustCompile(`(?m)^` + pyre.SpaceClass + `*(?:participant|actor)` + pyre.SpaceClass + `+(?:` + pyre.WordClass + `+` + pyre.SpaceClass + `+as` + pyre.SpaceClass + `+)?([^` + pyre.SpaceChars + `]+)`)
	e2eProcessExecWordRe = regexp.MustCompile(`(?:exec\.Command(?:Context)?|Start-Process|subprocess\.(?:run|Popen)|Command::new|Invoke-(?:RestMethod|WebRequest)|Get-Service)`)
	e2eProcessDoRe       = regexp.MustCompile(`\.Do` + pyre.SpaceClass + `*\(`)
	e2eRPCDialCoreRe     = regexp.MustCompile(`grpc\.(?:NewClient|Dial(?:Context)?)`)
	e2eImportLineRe      = regexp.MustCompile(`\A` + pyre.SpaceClass + `*(?:import|from|use)`)
	e2eGoSingleImportRe  = regexp.MustCompile(`\A` + pyre.SpaceClass + `*import` + pyre.SpaceClass + `+(?:([A-Za-z_]` + pyre.WordClass + `*|\.)` + pyre.SpaceClass + `+)?"([^"]+)"` + pyre.SpaceClass + `*\z`)
	e2eGoImportBlockRe   = regexp.MustCompile(`\A` + pyre.SpaceClass + `*import` + pyre.SpaceClass + `*\(` + pyre.SpaceClass + `*\z`)
	e2eGoImportEntryRe   = regexp.MustCompile(`\A` + pyre.SpaceClass + `*(?:([A-Za-z_]` + pyre.WordClass + `*|\.)` + pyre.SpaceClass + `+)?"([^"]+)"` + pyre.SpaceClass + `*\z`)
	e2eCrossModuleRe     = regexp.MustCompile(`(?:^|["'])[a-z][a-z0-9-]*/([a-z][a-z0-9-]*)(?:/|["']|$)`)
	e2eVersionPartRe     = regexp.MustCompile(`\Av` + pyre.DigitClass + `+\z`)

	slashCommentOrStringRe = regexp.MustCompile(`(?s)/\*.*?\*/|//[^\r\n]*|` + "`" + `(?:\\.|[^` + "`" + `\\])*` + "`" + `|"(?:\\.|[^"\\\r\n])*"|'(?:\\.|[^'\\\r\n])*'`)
	hashCommentOrStringRe  = regexp.MustCompile(`(?s)#[^\r\n]*|@'.*?'@|@".*?"@|""".*?"""|'''.*?'''|"(?:\\.|[^"\\\r\n])*"|'(?:''|\\.|[^'\\\r\n])*'`)

	goFuncUnitCoreRe  = regexp.MustCompile(`func` + pyre.SpaceClass + `+(?:\(` + pyre.SpaceClass + `*(?:[A-Za-z_]` + pyre.WordClass + `*` + pyre.SpaceClass + `+)?\*?` + pyre.SpaceClass + `*([A-Za-z_]` + pyre.WordClass + `*)(?:\[[^\]]*\])?` + pyre.SpaceClass + `*\)\s*)?([A-Za-z_]` + pyre.WordClass + `*)` + pyre.SpaceClass + `*(?:\[[^\]]*\]` + pyre.SpaceClass + `*)?\(([^{;]*)\{`)
	ps1FuncUnitCoreRe = regexp.MustCompile(`(?i)(?:function|filter)` + pyre.SpaceClass + `+(?:(?:global|script|local|private):)?([A-Za-z_][\p{L}\p{N}_-]*)` + pyre.SpaceClass + `*(?:\([^)]*\))?` + pyre.SpaceClass + `*\{`)
	identTokenCoreRe  = regexp.MustCompile(`[A-Za-z_][\p{L}\p{N}_-]*`)
	pyDefLineRe       = regexp.MustCompile(`\A(?:async` + pyre.SpaceClass + `+)?def` + pyre.SpaceClass + `+([A-Za-z_]` + pyre.WordClass + `*)` + pyre.SpaceClass + `*\(`)
	pyClassLineRe     = regexp.MustCompile(`\Aclass` + pyre.SpaceClass + `+([A-Za-z_]` + pyre.WordClass + `*)` + pyre.SpaceClass + `*(?:\(|:)`)
)

func ClaimsDiagnosticsAndTexts(root string) (map[string][]ClaimPair, []covers.CoverDiagnostic, map[string]string, error) {
	attachments, diagnostics, texts, err := covers.ScanRepoAttachmentsWithTexts(root, nil)
	if err != nil {
		return nil, nil, nil, err
	}
	grouped := make(map[string]map[ClaimPair]struct{})
	for _, attachment := range attachments {
		c := attachment.Claim
		pair := ClaimPair{Path: normalizeRelPosix(c.Path), Symbol: c.Symbol}
		if grouped[c.CheckID] == nil {
			grouped[c.CheckID] = make(map[ClaimPair]struct{})
		}
		grouped[c.CheckID][pair] = struct{}{}
	}
	result := make(map[string][]ClaimPair, len(grouped))
	for checkID, set := range grouped {
		pairs := make([]ClaimPair, 0, len(set))
		for p := range set {
			pairs = append(pairs, p)
		}
		slices.SortFunc(pairs, compareClaimPairs)
		result[checkID] = pairs
	}
	return result, diagnostics, texts, nil
}

func ClaimsAndDiagnostics(root string) (map[string][]ClaimPair, []covers.CoverDiagnostic, error) {
	claims, diags, _, err := ClaimsDiagnosticsAndTexts(root)
	return claims, diags, err
}

func RowClaims(c Contract, claims map[string][]ClaimPair) map[string][]ClaimPair {
	out := make(map[string][]ClaimPair, len(c.Tests))
	for _, test := range c.Tests {
		key := c.Slug + "/" + test.Identity
		if pairs, ok := claims[key]; ok {
			out[test.Identity] = pairs
		} else {
			out[test.Identity] = nil
		}
	}
	return out
}

func compareClaimPairs(a, b ClaimPair) int {
	if cmp := comparePosixPaths(a.Path, b.Path); cmp != 0 {
		return cmp
	}
	return strings.Compare(a.Symbol, b.Symbol)
}

func e2eFlowSections(root string) ([]e2eFlowSection, error) {
	p := filepath.Join(root, filepath.FromSlash(SystemOverview))
	if !isRegularFile(p) {
		return nil, nil
	}
	raw, err := os.ReadFile(p)
	if err != nil {
		return nil, err
	}
	text := normalizeNewlinesStr(string(raw))
	type lineSpan struct {
		start int
		end   int
		text  string
	}
	var lines []lineSpan
	pos := 0
	for pos < len(text) {
		nl := strings.IndexByte(text[pos:], '\n')
		if nl < 0 {
			lines = append(lines, lineSpan{start: pos, end: len(text), text: text[pos:]})
			break
		}
		lines = append(lines, lineSpan{start: pos, end: pos + nl, text: text[pos : pos+nl]})
		pos += nl + 1
	}

	var sections []e2eFlowSection
	for i := 0; i < len(lines); i++ {
		line := lines[i].text
		m := e2eHeadingRe.FindStringSubmatchIndex(line)
		if m == nil {
			continue
		}
		idEnd := m[5]
		validBound := pyre.HasWordBoundary(line, idEnd)
		if !validBound && idEnd < len(line) {
			r, _ := utf8.DecodeRuneInString(line[idEnd:])
			if r == '：' || r == ':' {
				validBound = true
			}
		}
		if !validBound {
			continue
		}
		if lines[i].end >= len(text) || text[lines[i].end] != '\n' {
			continue
		}
		bodyStart := lines[i].end + 1
		bodyEnd := len(text)
		for j := i + 1; j < len(lines); j++ {
			nextLine := lines[j].text
			if anyHeadingLineRe.MatchString(nextLine) || isHashOnlyHeading(nextLine) {
				bodyEnd = lines[j].start
				break
			}
		}
		body := text[bodyStart:bodyEnd]
		var diagrams []string
		for _, dm := range mermaidRe.FindAllStringSubmatch(body, -1) {
			if strings.HasPrefix(pyTrimLeftSpace(dm[1]), "sequenceDiagram") {
				diagrams = append(diagrams, dm[1])
			}
		}
		sections = append(sections, e2eFlowSection{
			flow:     line[m[4]:m[5]],
			hashes:   line[m[2]:m[3]],
			diagrams: diagrams,
		})
	}
	return sections, nil
}

func isHashOnlyHeading(line string) bool {
	if len(line) == 0 || len(line) > 6 {
		return false
	}
	for i := range len(line) {
		if line[i] != '#' {
			return false
		}
	}
	return true
}

func stripCommentsKeepStrings(text, suffix string) string {
	if suffix == ".py" || suffix == ".ps1" || suffix == ".sh" {
		return hashCommentOrStringRe.ReplaceAllStringFunc(text, func(s string) string {
			if strings.HasPrefix(s, "#") {
				return " "
			}
			return s
		})
	}
	return slashCommentOrStringRe.ReplaceAllStringFunc(text, func(s string) string {
		if strings.HasPrefix(s, "//") || strings.HasPrefix(s, "/*") {
			if n := strings.Count(s, "\n"); n > 0 {
				return strings.Repeat("\n", n)
			}
			return " "
		}
		return s
	})
}

func stripAllLiterals(text, suffix string) string {
	pat := slashCommentOrStringRe
	if suffix == ".py" || suffix == ".ps1" || suffix == ".sh" {
		pat = hashCommentOrStringRe
	}
	return pat.ReplaceAllStringFunc(text, func(s string) string {
		if n := strings.Count(s, "\n"); n > 0 {
			return strings.Repeat("\n", n)
		}
		return " "
	})
}

func extractImportBindings(codeText, suffix string) [][2]string {
	var bindings [][2]string
	lines := strings.Split(normalizeNewlinesStr(codeText), "\n")
	if suffix == ".go" {
		inBlock := false
		for _, line := range lines {
			if inBlock {
				if pyTrimSpace(line) == ")" {
					inBlock = false
				} else if m := e2eGoImportEntryRe.FindStringSubmatch(line); m != nil {
					bindings = append(bindings, [2]string{m[1], m[2]})
				}
			} else if e2eGoImportBlockRe.MatchString(line) {
				inBlock = true
			} else if m := e2eGoSingleImportRe.FindStringSubmatch(line); m != nil {
				bindings = append(bindings, [2]string{m[1], m[2]})
			}
		}
		return bindings
	}
	for _, line := range lines {
		if loc := e2eImportLineRe.FindStringIndex(line); loc != nil && pyre.HasWordBoundary(line, loc[1]) {
			bindings = append(bindings, [2]string{"_", line})
		}
	}
	return bindings
}

func goDefaultAliases(spec string) []string {
	var parts []string
	for _, p := range strings.Split(spec, "/") {
		if p != "" && !e2eVersionPartRe.MatchString(p) {
			parts = append(parts, p)
		}
	}
	if len(parts) == 0 {
		return nil
	}
	tail := parts[len(parts)-1]
	return dedupeStrings([]string{tail, strings.ReplaceAll(tail, "-", "")})
}

func e2eOwnerRuntime(relPosix string, rtRoots map[string]string) string {
	bestLen := -1
	bestRT := ""
	for rt, r := range rtRoots {
		if r == "" || r == "-" {
			continue
		}
		if PrefixCovers(r+"/**", relPosix) {
			if len(r) > bestLen || (len(r) == bestLen && rt > bestRT) {
				bestLen = len(r)
				bestRT = rt
			}
		}
	}
	return bestRT
}

func matchLongestRuntimeRoot(spec string, rtRoots map[string]string, rtOrder []string) string {
	bestLen := -1
	bestRT := ""
	for _, rt := range rtOrder {
		rtRoot := rtRoots[rt]
		if rtRoot == "" || rtRoot == "-" {
			continue
		}
		for _, cand := range []string{rtRoot, strings.ReplaceAll(rtRoot, "/", ".")} {
			if strings.Contains(spec, cand) && matchRuntimeCandidateInSpec(spec, cand) && len(rtRoot) > bestLen {
				bestLen = len(rtRoot)
				bestRT = rt
			}
		}
	}
	return bestRT
}

func matchRuntimeCandidateInSpec(spec, cand string) bool {
	if cand == "" {
		return false
	}
	offset := 0
	for {
		idx := strings.Index(spec[offset:], cand)
		if idx < 0 {
			return false
		}
		start := offset + idx
		end := start + len(cand)
		leftOK := start == 0
		if !leftOK {
			r, _ := utf8.DecodeLastRuneInString(spec[:start])
			leftOK = isSpecBoundaryRune(r)
		}
		rightOK := end == len(spec)
		if !rightOK {
			r, _ := utf8.DecodeRuneInString(spec[end:])
			rightOK = isSpecBoundaryRune(r)
		}
		if leftOK && rightOK {
			return true
		}
		offset = start + 1
	}
}

func isSpecBoundaryRune(r rune) bool {
	return r == '/' || r == '"' || r == '\'' || r == '.' || pyre.IsSpace(r)
}

func extractFuncUnits(fileRel, rawText, suffix string) []funcUnit {
	clean := stripAllLiterals(rawText, suffix)
	var units []funcUnit
	if suffix == ".go" {
		for _, m := range pyre.FindAllSubmatchIndex(goFuncUnitCoreRe, clean, true, false) {
			recv := ""
			if m[2] >= 0 && m[3] >= 0 {
				recv = clean[m[2]:m[3]]
			}
			name := clean[m[4]:m[5]]
			params := clean[m[6]:m[7]]
			body := landing.Balanced(clean, m[1]-1)
			units = append(units, funcUnit{name: name, recv: recv, code: params + " " + body, file: fileRel})
		}
		return units
	}
	if suffix == ".ps1" || suffix == ".sh" {
		for _, m := range pyre.FindAllSubmatchIndex(ps1FuncUnitCoreRe, clean, true, false) {
			name := clean[m[2]:m[3]]
			body := landing.Balanced(clean, m[1]-1)
			units = append(units, funcUnit{name: name, code: body, file: fileRel})
		}
		return units
	}
	if suffix == ".py" {
		return extractPyFuncUnits(fileRel, clean)
	}
	if suffix == ".ts" || suffix == ".tsx" || suffix == ".js" || suffix == ".jsx" || suffix == ".mjs" {
		for _, tc := range landing.JSTestCaseBodies(rawText) {
			units = append(units, funcUnit{name: tc.Name, code: tc.Body, file: fileRel})
		}
	}
	type declEntry struct {
		name   string
		endPos int
	}
	decls := landing.DeclSymbols(clean)
	ordered := make([]declEntry, 0, len(decls))
	for name, endPos := range decls {
		ordered = append(ordered, declEntry{name: name, endPos: endPos})
	}
	slices.SortFunc(ordered, func(a, b declEntry) int {
		if a.endPos != b.endPos {
			return a.endPos - b.endPos
		}
		return strings.Compare(a.name, b.name)
	})
	for _, d := range ordered {
		relBrace := strings.IndexByte(clean[d.endPos:], '{')
		if relBrace >= 0 {
			brace := d.endPos + relBrace
			units = append(units, funcUnit{name: d.name, code: landing.Balanced(clean, brace), file: fileRel})
		}
	}
	return units
}

func extractPyFuncUnits(fileRel, clean string) []funcUnit {
	lines := strings.Split(normalizeNewlinesStr(clean), "\n")
	var units []funcUnit
	n := len(lines)

	findBlockEnd := func(startLine, baseIndent int) int {
		end := startLine
		for j := startLine + 1; j < n; j++ {
			trimmed := pyTrimSpace(lines[j])
			if trimmed == "" {
				continue
			}
			ind := lineIndentCols(lines[j])
			if ind <= baseIndent {
				break
			}
			end = j
		}
		return end
	}

	for i := 0; i < n; i++ {
		trimmed := pyTrimSpace(lines[i])
		if trimmed == "" {
			continue
		}
		if lineIndentCols(lines[i]) != 0 {
			continue
		}
		if m := pyDefLineRe.FindStringSubmatch(trimmed); m != nil {
			end := findBlockEnd(i, 0)
			units = append(units, funcUnit{
				name: m[1],
				code: strings.Join(lines[i:end+1], "\n"),
				file: fileRel,
			})
			i = end
			continue
		}
		if m := pyClassLineRe.FindStringSubmatch(trimmed); m != nil {
			className := m[1]
			classEnd := findBlockEnd(i, 0)
			methodIndent := -1
			for j := i + 1; j <= classEnd; j++ {
				subTrim := pyTrimSpace(lines[j])
				if subTrim == "" {
					continue
				}
				subInd := lineIndentCols(lines[j])
				if methodIndent < 0 {
					methodIndent = subInd
				}
				if subInd == methodIndent {
					if dm := pyDefLineRe.FindStringSubmatch(subTrim); dm != nil {
						mEnd := findBlockEnd(j, subInd)
						if mEnd > classEnd {
							mEnd = classEnd
						}
						units = append(units, funcUnit{
							name: dm[1],
							recv: className,
							code: strings.Join(lines[j:mEnd+1], "\n"),
							file: fileRel,
						})
						j = mEnd
					}
				}
			}
			i = classEnd
		}
	}
	return units
}

func lineIndentCols(line string) int {
	cols := 0
	for i := range len(line) {
		switch line[i] {
		case ' ':
			cols++
		case '\t':
			cols += 8 - (cols % 8)
		default:
			return cols
		}
	}
	return cols
}

func mappedProtoRuntime(spec string, protoServiceMap map[string]string) string {
	if rt := protoServiceMap[spec]; rt != "" {
		return rt
	}
	parts := strings.Split(spec, "/")
	pkg := parts[len(parts)-1]
	if len(parts) > 1 && e2eVersionPartRe.MatchString(pkg) {
		pkg = parts[len(parts)-2]
	}
	return protoServiceMap[pkg]
}

func isE2EProductionRuntime(rt string, rtRoots map[string]string, harnessRuntimes map[string]struct{}) bool {
	r, ok := rtRoots[rt]
	if !ok || r == "" || r == "-" {
		return false
	}
	_, isHarness := harnessRuntimes[rt]
	return !isHarness
}

func classifyFileImports(
	rawText, suffix string,
	rtRoots map[string]string,
	rtOrder []string,
	harnessRuntimes map[string]struct{},
	protoServiceMap map[string]string,
) fileImportInfo {
	tailOwners := make(map[string][]string)
	for _, rt := range rtOrder {
		if !isE2EProductionRuntime(rt, rtRoots, harnessRuntimes) {
			continue
		}
		r := rtRoots[rt]
		tail := r
		if idx := strings.LastIndexByte(r, '/'); idx >= 0 {
			tail = r[idx+1:]
		}
		tailOwners[tail] = append(tailOwners[tail], rt)
	}
	rtByTail := make(map[string]string)
	for tail, owners := range tailOwners {
		if len(owners) == 1 {
			rtByTail[tail] = owners[0]
		}
	}
	var direct []directImport
	protoAliases := make(map[string]string)
	bindings := extractImportBindings(stripCommentsKeepStrings(rawText, suffix), suffix)
	for _, b := range bindings {
		alias, spec := b[0], b[1]
		var aliases []string
		if alias != "" && alias != "." && alias != "_" {
			aliases = []string{alias}
		} else if alias == "_" {
			aliases = []string{"_"}
		} else {
			aliases = goDefaultAliases(spec)
		}
		if suffix == ".go" {
			targetRT := mappedProtoRuntime(spec, protoServiceMap)
			if targetRT != "" {
				if isE2EProductionRuntime(targetRT, rtRoots, harnessRuntimes) {
					for _, a := range aliases {
						if a != "_" {
							protoAliases[a] = targetRT
						}
					}
				}
				continue
			}
		}
		targetRT := ""
		for _, m := range e2eCrossModuleRe.FindAllStringSubmatch(spec, -1) {
			mod := m[1]
			if isE2EProductionRuntime(mod, rtRoots, harnessRuntimes) {
				targetRT = mod
				continue
			}
			if mapped, ok := rtByTail[mod]; ok {
				targetRT = mapped
			}
		}
		matchedRT := matchLongestRuntimeRoot(spec, rtRoots, rtOrder)
		if isE2EProductionRuntime(matchedRT, rtRoots, harnessRuntimes) {
			targetRT = matchedRT
		}
		if targetRT != "" {
			if len(aliases) == 0 {
				aliases = []string{"_"}
			}
			direct = append(direct, directImport{aliases: aliases, targetRT: targetRT})
		}
	}
	return fileImportInfo{direct: direct, protoAliases: protoAliases}
}

func findIdentTokens(s string) []string {
	var out []string
	for _, loc := range pyre.FindAllSubmatchIndex(identTokenCoreRe, s, true, true) {
		out = append(out, s[loc[0]:loc[1]])
	}
	return out
}

func hasProcessExec(s string) bool {
	if pyre.FindSubmatchIndex(e2eProcessExecWordRe, s, true, true) != nil {
		return true
	}
	return e2eProcessDoRe.MatchString(s)
}

func hasRPCDial(s string) bool {
	return pyre.FindSubmatchIndex(e2eRPCDialCoreRe, s, true, true) != nil
}

func evalE2EUnits(
	relPath, text, symbol, ownRuntime string,
	harnessRuntimes map[string]struct{},
	allUnits []funcUnit,
	importsByFile map[string]fileImportInfo,
	peerPatterns []peerPattern,
) map[string]struct{} {
	crossed := make(map[string]struct{})
	if ownRuntime != "" {
		if _, isHarness := harnessRuntimes[ownRuntime]; !isHarness {
			crossed[ownRuntime] = struct{}{}
		}
	}
	short := symbol
	recvHint := ""
	if dot := strings.IndexByte(symbol, '.'); dot >= 0 {
		recvHint = symbol[:dot]
		short = symbol[strings.LastIndexByte(symbol, '.')+1:]
	}
	visited := make(map[int]struct{})
	var reachable []funcUnit
	seenTokens := make(map[string]struct{})
	if recvHint != "" {
		seenTokens[recvHint] = struct{}{}
	}
	for idx, u := range allUnits {
		if u.file == relPath && u.name == short && (recvHint == "" || u.recv == recvHint) {
			visited[idx] = struct{}{}
			reachable = append(reachable, u)
			for _, tok := range findIdentTokens(u.code) {
				seenTokens[tok] = struct{}{}
			}
		}
	}
	if len(reachable) == 0 {
		cleanSelf := stripAllLiterals(text, path.Ext(relPath))
		reachable = append(reachable, funcUnit{name: short, code: cleanSelf, file: relPath})
		for _, tok := range findIdentTokens(cleanSelf) {
			seenTokens[tok] = struct{}{}
		}
	}
	changed := true
	for changed {
		changed = false
		for idx, u := range allUnits {
			if _, seen := visited[idx]; seen {
				continue
			}
			if _, ok := seenTokens[u.name]; !ok {
				continue
			}
			if u.recv != "" {
				if _, ok := seenTokens[u.recv]; !ok {
					continue
				}
			}
			visited[idx] = struct{}{}
			reachable = append(reachable, u)
			for _, tok := range findIdentTokens(u.code) {
				seenTokens[tok] = struct{}{}
			}
			changed = true
		}
	}
	parts := make([]string, len(reachable))
	filesSeen := make(map[string]struct{})
	for i, u := range reachable {
		parts[i] = u.code
		filesSeen[u.file] = struct{}{}
	}
	combinedCode := strings.Join(parts, "\n")

	for fRel := range filesSeen {
		info := importsByFile[fRel]
		for _, imp := range info.direct {
			matched := false
			for _, a := range imp.aliases {
				if a == "_" {
					matched = true
					break
				}
				if _, ok := seenTokens[a]; ok {
					matched = true
					break
				}
			}
			if matched {
				crossed[imp.targetRT] = struct{}{}
			}
		}
	}
	if hasRPCDial(combinedCode) {
		for _, u := range reachable {
			info := importsByFile[u.file]
			for alias, targetRT := range info.protoAliases {
				callRe := regexp.MustCompile(regexp.QuoteMeta(alias) + `\.New[A-Za-z0-9_]*Client` + pyre.SpaceClass + `*\(`)
				if pyre.FindSubmatchIndex(callRe, u.code, true, false) != nil {
					crossed[targetRT] = struct{}{}
				}
			}
		}
	}
	if hasProcessExec(combinedCode) {
		for _, pp := range peerPatterns {
			if pp.runtime == ownRuntime {
				continue
			}
			if _, isHarness := harnessRuntimes[pp.runtime]; isHarness {
				continue
			}
			if pp.re.MatchString(combinedCode) {
				crossed[pp.runtime] = struct{}{}
			}
		}
	}
	return crossed
}

func e2eCrossesTwoCarriers(
	root, relPath, text, symbol string,
	rtRoots map[string]string,
	rtOrder []string,
	harnessRuntimes map[string]struct{},
	texts map[string]string,
	pkgCache map[pkgUnitCacheKey]pkgUnitCacheEntry,
	protoServiceMap map[string]string,
	peerPatterns []peerPattern,
) (bool, string) {
	relPosix := normalizeRelPosix(relPath)
	suffix := path.Ext(relPosix)
	ownRuntime := e2eOwnerRuntime(relPosix, rtRoots)
	selfUnits := extractFuncUnits(relPosix, text, suffix)
	selfImports := classifyFileImports(text, suffix, rtRoots, rtOrder, harnessRuntimes, protoServiceMap)
	crossed := evalE2EUnits(relPosix, text, symbol, ownRuntime, harnessRuntimes, selfUnits, map[string]fileImportInfo{relPosix: selfImports}, peerPatterns)
	if len(crossed) >= 2 {
		return true, ownRuntime
	}
	dir := path.Dir(relPosix)
	if dir == "." {
		dir = ""
	}
	key := pkgUnitCacheKey{dir: dir, suffix: suffix}
	var allUnits []funcUnit
	var importsByFile map[string]fileImportInfo
	if cached, ok := pkgCache[key]; ok {
		allUnits = cached.units
		importsByFile = cached.importsByFile
	} else {
		allUnits = append([]funcUnit(nil), selfUnits...)
		importsByFile = map[string]fileImportInfo{relPosix: selfImports}
		parentDir := filepath.Join(root, filepath.FromSlash(dir))
		if entries, err := os.ReadDir(parentDir); err == nil {
			baseName := path.Base(relPosix)
			names := make([]string, 0, len(entries))
			for _, e := range entries {
				if !e.IsDir() && path.Ext(e.Name()) == suffix && e.Name() != baseName {
					names = append(names, e.Name())
				}
			}
			sort.Strings(names)
			for _, name := range names {
				sibRel := name
				if dir != "" {
					sibRel = dir + "/" + name
				}
				var sibRaw string
				if texts != nil {
					sibRaw = texts[sibRel]
				}
				if sibRaw == "" {
					if raw, err := os.ReadFile(filepath.Join(parentDir, name)); err == nil {
						sibRaw = decodeUTF8Replace(raw)
					}
				}
				allUnits = append(allUnits, extractFuncUnits(sibRel, sibRaw, suffix)...)
				importsByFile[sibRel] = classifyFileImports(sibRaw, suffix, rtRoots, rtOrder, harnessRuntimes, protoServiceMap)
			}
		}
		if pkgCache != nil {
			pkgCache[key] = pkgUnitCacheEntry{units: allUnits, importsByFile: importsByFile}
		}
	}
	crossed = evalE2EUnits(relPosix, text, symbol, ownRuntime, harnessRuntimes, allUnits, importsByFile, peerPatterns)
	if len(crossed) >= 2 {
		return true, ownRuntime
	}
	if _, isHarness := harnessRuntimes[ownRuntime]; isHarness && len(crossed) > 0 {
		return false, fmt.Sprintf("%s -> %s", ownRuntime, strings.Join(sortedSetKeys(crossed), ", "))
	}
	if ownRuntime != "" {
		return false, ownRuntime
	}
	return false, "unregistered"
}

func CoversClosureViolations(root string, opts CoversClosureOptions) ([]string, error) {
	claims := opts.Claims
	diagnostics := opts.Diagnostics
	texts := opts.Texts
	if claims == nil {
		scClaims, scDiags, scTexts, err := ClaimsDiagnosticsAndTexts(root)
		if err != nil {
			return nil, err
		}
		claims = scClaims
		if diagnostics == nil {
			diagnostics = scDiags
		}
		if texts == nil {
			texts = scTexts
		}
	}
	cfg, err := config.Load(root)
	if err != nil {
		return nil, err
	}
	var peerPatterns []peerPattern
	for _, rt := range sortedMapKeys(cfg.E2ERuntimePeerPatterns) {
		compiled, err := pyre.Compile(cfg.E2ERuntimePeerPatterns[rt])
		if err != nil {
			return nil, err
		}
		peerPatterns = append(peerPatterns, peerPattern{runtime: rt, re: compiled})
	}
	contractFiles, err := globContractFiles(root)
	if err != nil {
		return nil, err
	}
	declared := make(map[string]struct{})
	for _, p := range contractFiles {
		c, err := ParseContract(p)
		if err != nil {
			return nil, err
		}
		for _, t := range c.Tests {
			declared[c.Slug+"/"+t.Identity] = struct{}{}
		}
	}
	sections, err := e2eFlowSections(root)
	if err != nil {
		return nil, err
	}
	grouped := make(map[string][]e2eFlowSection)
	for _, sec := range sections {
		grouped[sec.flow] = append(grouped[sec.flow], sec)
	}
	flows := make(map[string]string, len(grouped))
	for flow, entries := range grouped {
		if len(entries) == 1 && entries[0].hashes == "###" && len(entries[0].diagrams) == 1 {
			flows[flow] = entries[0].diagrams[0]
		} else {
			flows[flow] = ""
		}
	}
	carriers, err := CarrierRegistry(root)
	if err != nil {
		return nil, err
	}
	rtRoots, rtOrder, _, _, err := OwnershipRuntimeRoots(root)
	if err != nil {
		return nil, err
	}
	harnessRuntimes, err := DedicatedHarnessRuntimes(root, rtRoots, cfg.E2EHarnessRuntimes)
	if err != nil {
		return nil, err
	}
	validPeerPatterns := peerPatterns[:0]
	for _, pp := range peerPatterns {
		if isE2EProductionRuntime(pp.runtime, rtRoots, harnessRuntimes) {
			validPeerPatterns = append(validPeerPatterns, pp)
		}
	}
	peerPatterns = validPeerPatterns
	pkgCache := make(map[pkgUnitCacheKey]pkgUnitCacheEntry)

	var errs []string
	for _, d := range diagnostics {
		errs = append(errs, fmt.Sprintf("@covers %s in %s:%d: %s", d.Kind, d.Path, d.Line, d.Detail))
	}
	for _, flow := range sortedMapKeys(grouped) {
		entries := grouped[flow]
		if len(entries) > 1 {
			errs = append(errs, fmt.Sprintf("%s: duplicate L3 flow heading (%d definitions; must be 1:1)", flow, len(entries)))
		}
		for _, entry := range entries {
			if entry.hashes != "###" {
				errs = append(errs, fmt.Sprintf("%s: L3 flow heading must use ### level", flow))
			}
			if len(entry.diagrams) == 0 {
				errs = append(errs, fmt.Sprintf("%s: L3 flow must own one sequenceDiagram", flow))
			} else if len(entry.diagrams) > 1 {
				errs = append(errs, fmt.Sprintf("%s: L3 flow must own exactly one sequenceDiagram (found %d)", flow, len(entry.diagrams)))
			}
			for _, body := range entry.diagrams {
				names := make(map[string]struct{})
				for _, m := range e2eParticipantRe.FindAllStringSubmatch(body, -1) {
					names[m[1]] = struct{}{}
				}
				for _, name := range sortedSetKeys(setDifference(names, carriers)) {
					errs = append(errs, fmt.Sprintf("%s: participant %s is not a registered carrier", flow, name))
				}
				if matched := len(setIntersection(names, carriers)); matched < 2 {
					errs = append(errs, fmt.Sprintf("%s: L3 flow must cross at least 2 registered carriers (found %d)", flow, matched))
				}
			}
		}
		for _, pair := range claims[flow] {
			relPosix := normalizeRelPosix(pair.Path)
			target := filepath.Join(root, filepath.FromSlash(relPosix))
			var fileText string
			hasText := false
			if texts != nil {
				if t, ok := texts[relPosix]; ok {
					fileText = t
					hasText = true
				}
			}
			if !hasText && isRegularFile(target) {
				raw, err := os.ReadFile(target)
				if err != nil {
					return nil, err
				}
				fileText = string(raw)
				hasText = true
			}
			if !hasText {
				errs = append(errs, fmt.Sprintf("%s: @covers landing file does not exist: %s", flow, relPosix))
				continue
			}
			if pair.Symbol == "" {
				errs = append(errs, fmt.Sprintf("%s: @covers landing %s declares an empty symbol", flow, relPosix))
				continue
			}
			state, err := landing.TextStateWithLookup(target, fileText, pair.Symbol, false, opts.SymbolLookup)
			if err != nil {
				return nil, err
			}
			if state != "ok" {
				errs = append(errs, fmt.Sprintf("%s: @covers landing symbol %s is %s: %s", flow, pair.Symbol, landing.FormatState(state), relPosix))
			} else if len(rtRoots) > 0 {
				crosses, scopeLabel := e2eCrossesTwoCarriers(
					root, relPosix, fileText, pair.Symbol,
					rtRoots, rtOrder, harnessRuntimes,
					texts, pkgCache, cfg.E2EProtoServiceMap, peerPatterns,
				)
				if !crosses {
					errs = append(errs, fmt.Sprintf("%s: @covers(%s) must cross at least 2 runtime/carrier boundaries: %s (only %s)", flow, flow, relPosix, scopeLabel))
				}
			}
		}
	}
	for _, check := range sortedMapKeys(claims) {
		if !CheckIDRe.MatchString(check) {
			continue
		}
		if _, ok := declared[check]; ok {
			continue
		}
		if _, ok := flows[check]; ok {
			continue
		}
		pairs := claims[check]
		if len(pairs) > 0 {
			errs = append(errs, fmt.Sprintf("dangling @covers(%s) in %s", check, normalizeRelPosix(pairs[0].Path)))
		}
	}
	for _, flow := range sortedMapKeys(flows) {
		if _, ok := claims[flow]; !ok {
			errs = append(errs, fmt.Sprintf("%s: L3 flow is not claimed by any @covers(%s) test", flow, flow))
		}
	}
	return dedupeStrings(errs), nil
}

func readinessCheck(
	root, slug string,
	test FrozenTest,
	pairs []ClaimPair,
	texts map[string]string,
	pbt bool,
	debt map[ClaimPair]struct{},
	unclaimed map[string]struct{},
	lookup landing.SymbolLookupFn,
) ([]string, error) {
	if len(pairs) == 0 {
		if _, ok := unclaimed[slug+"/"+test.Identity]; ok {
			return nil, nil
		}
		return []string{fmt.Sprintf("%s: no @covers(%s/%s) claim in any test source", test.Identity, slug, test.Identity)}, nil
	}
	var errs []string
	for _, pair := range pairs {
		normPair := ClaimPair{Path: normalizeRelPosix(pair.Path), Symbol: pair.Symbol}
		if _, ok := debt[normPair]; ok {
			continue
		}
		if _, ok := debt[pair]; ok {
			continue
		}
		target := filepath.Join(root, filepath.FromSlash(normPair.Path))
		text, ok := texts[normPair.Path]
		if !ok {
			if !isRegularFile(target) {
				errs = append(errs, fmt.Sprintf("%s: landing file does not exist: %s", test.Identity, normPair.Path))
				continue
			}
			raw, err := os.ReadFile(target)
			if err != nil {
				return nil, err
			}
			text = string(raw)
			texts[normPair.Path] = text
		}
		state, err := landing.TextStateWithLookup(target, text, normPair.Symbol, pbt, lookup)
		if err != nil {
			return nil, err
		}
		if state != "ok" {
			if pbt && state == "not-property" {
				errs = append(errs, fmt.Sprintf("%s: %s :: %s: %s; PBT requires rapid.Check/rapid.Repeat, @given/RuleBasedStateMachine, fc.assert/modelRun, or proptest!", test.Identity, normPair.Path, normPair.Symbol, state))
			} else {
				errs = append(errs, fmt.Sprintf("%s: landing symbol %s is %s: %s", test.Identity, normPair.Symbol, landing.FormatState(state), normPair.Path))
			}
		}
	}
	return errs, nil
}

func AuditLandings(root string, paths []string, opts ReadinessOptions, allowlist map[string]struct{}) (warnings, violations []string, err error) {
	claims := opts.Claims
	if claims == nil {
		cl, _, err := ClaimsAndDiagnostics(root)
		if err != nil {
			return nil, nil, err
		}
		claims = cl
	}
	cache := make(map[string]string, len(opts.Texts))
	for k, v := range opts.Texts {
		cache[normalizeRelPosix(k)] = v
	}
	active := make(map[string]struct{}, len(allowlist))
	for _, p := range paths {
		c, err := ParseContract(p)
		if err != nil {
			return nil, nil, err
		}
		resolved := RowClaims(c, claims)
		for _, test := range c.Tests {
			pbt := strings.HasPrefix(test.Identity, "PBT-")
			id := c.Slug + "/" + test.Identity
			_, listed := allowlist[id]
			unclaimed := listed && len(resolved[test.Identity]) == 0
			if unclaimed {
				active[id] = struct{}{}
			}
			errs, err := readinessCheck(root, c.Slug, test, resolved[test.Identity], cache, pbt, nil, nil, opts.SymbolLookup)
			if err != nil {
				return nil, nil, err
			}
			for _, e := range errs {
				if allowlist == nil || unclaimed {
					warnings = append(warnings, c.Slug+"/"+e)
				} else {
					violations = append(violations, c.Slug+"/"+e)
				}
			}
		}
	}
	for _, id := range sortedSetKeys(setDifference(allowlist, active)) {
		violations = append(violations, id+": stale legacy_unclaimed_allowlist entry (remove it)")
	}
	return warnings, violations, nil
}

func VerifyImplementationReadiness(root string, c Contract, opts ReadinessOptions) ([]string, error) {
	claims := opts.Claims
	if claims == nil {
		cl, _, err := ClaimsAndDiagnostics(root)
		if err != nil {
			return nil, err
		}
		claims = cl
	}
	resolved := RowClaims(c, claims)
	texts := make(map[string]string, len(opts.Texts))
	for k, v := range opts.Texts {
		texts[normalizeRelPosix(k)] = v
	}
	var errs []string
	for _, test := range c.Tests {
		pbt := strings.HasPrefix(test.Identity, "PBT-")
		rowErrs, err := readinessCheck(root, c.Slug, test, resolved[test.Identity], texts, pbt, opts.Debt, opts.Unclaimed, opts.SymbolLookup)
		if err != nil {
			return nil, err
		}
		for _, e := range rowErrs {
			errs = append(errs, c.Slug+"/"+e)
		}
	}
	return dedupeStrings(errs), nil
}

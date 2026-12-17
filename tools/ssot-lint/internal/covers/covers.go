package covers

import (
	"bytes"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"

	"github.com/HugoSkylight/truth-driven-lifecycle-engineering/tools/ssot-lint/internal/config"
	"github.com/HugoSkylight/truth-driven-lifecycle-engineering/tools/ssot-lint/internal/mdmodel"
	"github.com/HugoSkylight/truth-driven-lifecycle-engineering/tools/ssot-lint/internal/pyre"
)

const CoversTokenPattern = `(?:[a-z][a-z0-9-]*/(?:FT|PBT|INV)-` + pyre.DigitClass + `{2}|E2E-` + pyre.DigitClass + `{2}|US-` + pyre.DigitClass + `{4}/AC-` + pyre.DigitClass + `{2})`

var (
	SlashCoversRe      = regexp.MustCompile(`\A[ \t]*//[ \t]*@covers\((` + CoversTokenPattern + `(?:,[ \t]*` + CoversTokenPattern + `)*)\)[ \t]*\z`)
	HashCoversRe       = regexp.MustCompile(`\A[ \t]*#[ \t]*@covers\((` + CoversTokenPattern + `(?:,[ \t]*` + CoversTokenPattern + `)*)\)[ \t]*\z`)
	TokenSplitRe       = regexp.MustCompile(`,[ \t]*`)
	wrongPrefixRawRe   = regexp.MustCompile(`(?:^|[ \t])(?://|#)[ \t]*@covers`)
	coversMentionRawRe = regexp.MustCompile(`@covers`)
)

var SkipDirs = map[string]bool{
	".git":         true,
	".svelte-kit":  true,
	".venv":        true,
	"__pycache__":  true,
	"build":        true,
	"coverage":     true,
	"dist":         true,
	"gen":          true,
	"node_modules": true,
	"target":       true,
	"testdata":     true,
	"third_party":  true,
	"vendor":       true,
}

var SlashSuffixes = map[string]bool{
	".go":  true,
	".rs":  true,
	".ts":  true,
	".tsx": true,
	".js":  true,
	".jsx": true,
	".mjs": true,
}

var HashSuffixes = map[string]bool{
	".py":  true,
	".ps1": true,
	".sh":  true,
}

var SupportedSuffixes = map[string]bool{
	".go":  true,
	".rs":  true,
	".ts":  true,
	".tsx": true,
	".js":  true,
	".jsx": true,
	".mjs": true,
	".py":  true,
	".ps1": true,
	".sh":  true,
}

type CoverClaim struct {
	CheckID string `json:"check_id"`
	Path    string `json:"path"`
	Symbol  string `json:"symbol"`
	Line    int    `json:"line"`
}

type Attachment struct {
	Claim CoverClaim `json:"claim"`
}

type CoverDiagnostic struct {
	Path   string `json:"path"`
	Line   int    `json:"line"`
	Kind   string `json:"kind"`
	Detail string `json:"detail"`
}

func hasCoversMention(s string) bool {
	return pyre.FindSubmatchIndex(coversMentionRawRe, s, false, true) != nil
}

func findAllCoversMentions(s string) [][]int {
	return pyre.FindAllSubmatchIndex(coversMentionRawRe, s, false, true)
}

func hasWrongPrefixCovers(s string) bool {
	return pyre.FindSubmatchIndex(wrongPrefixRawRe, s, false, true) != nil
}

func pathSuffix(p string) string {
	base := filepath.Base(p)
	dot := strings.LastIndexByte(base, '.')
	if dot <= 0 || dot+1 >= len(base) {
		return ""
	}
	return base[dot:]
}

func ParseCoversLine(line, suffix string) []string {
	var re *regexp.Regexp
	if SlashSuffixes[suffix] {
		re = SlashCoversRe
	} else if HashSuffixes[suffix] {
		re = HashCoversRe
	} else {
		return nil
	}
	cleaned, _ := StripBOM(line)
	m := re.FindStringSubmatch(strings.TrimRight(cleaned, "\r\n"))
	if m == nil {
		return nil
	}
	parts := TokenSplitRe.Split(pyStrip(m[1]), -1)
	tokens := make([]string, 0, len(parts))
	for _, tok := range parts {
		if tok != "" {
			tokens = append(tokens, tok)
		}
	}
	return tokens
}

func isStandaloneLineComment(lexRes *lexResult, c Comment) bool {
	if !c.LineComment {
		return false
	}
	lineIdx := c.Line - 1
	if lineIdx < 0 || lineIdx >= len(lexRes.lineOffsets) {
		return false
	}
	return pyStrip(lexRes.body[lexRes.lineOffsets[lineIdx]:c.Start]) == ""
}

func diagnoseMalformedComment(relPath string, lexRes *lexResult, c Comment) []CoverDiagnostic {
	if c.LineComment {
		return []CoverDiagnostic{{
			Path:   relPath,
			Line:   c.Line,
			Kind:   "malformed_directive",
			Detail: pyStrip(lexRes.rawLines[c.Line-1]),
		}}
	}
	mentions := findAllCoversMentions(c.Text)
	diags := make([]CoverDiagnostic, 0, len(mentions))
	for _, loc := range mentions {
		errLine := c.Line + lineCount(c.Text[:loc[0]])
		diags = append(diags, CoverDiagnostic{
			Path:   relPath,
			Line:   errLine,
			Kind:   "malformed_directive",
			Detail: pyStrip(lexRes.rawLines[errLine-1]),
		})
	}
	return diags
}

func isLineIndependent(body, suffix string) bool {
	if strings.IndexByte(body, '\r') >= 0 {
		return false
	}
	switch suffix {
	case ".go", ".ts", ".tsx", ".js", ".jsx", ".mjs":
		if strings.Contains(body, "/*") || strings.Contains(body, "\\\n") {
			return false
		}
		if strings.IndexByte(body, '`') < 0 {
			return true
		}
		pos := 0
		for {
			relHit := strings.IndexByte(body[pos:], '`')
			if relHit < 0 {
				return true
			}
			hit := pos + relHit
			lineStart := strings.LastIndexByte(body[:hit], '\n') + 1
			lineEnd := len(body)
			if relEnd := strings.IndexByte(body[hit:], '\n'); relEnd >= 0 {
				lineEnd = hit + relEnd
			}
			line := body[lineStart:lineEnd]
			pre := body[lineStart:hit]
			btCount := strings.Count(line, "`")
			if btCount%2 != 0 ||
				(!(suffix == ".go" && btCount == 2 && !strings.Contains(pre, "//") && strings.IndexByte(pre, '"') < 0 && strings.IndexByte(pre, '\'') < 0) &&
					(strings.Contains(line, "//") || strings.IndexByte(line, '"') >= 0 || strings.IndexByte(line, '\'') >= 0 || strings.Contains(line, "\\`"))) {
				return false
			}
			pos = lineEnd + 1
			if pos >= len(body) {
				return true
			}
		}
	case ".py":
		return !strings.Contains(body, `"""`) && !strings.Contains(body, `'''`) && !strings.Contains(body, "\\\n")
	default:
		return false
	}
}

func isJSFamily(suffix string) bool {
	switch suffix {
	case ".ts", ".tsx", ".js", ".jsx", ".mjs":
		return true
	default:
		return false
	}
}

func scanLineIndependent(relPath, body, suffix string) ([]Attachment, []CoverDiagnostic, bool) {
	rawLines := SplitLinesExact(body)
	prefixTok := "#"
	if SlashSuffixes[suffix] {
		prefixTok = "//"
	}
	var attachments []Attachment
	var diagnostics []CoverDiagnostic
	total := len(rawLines)
	var hitIndices []int
	pos, lineIdx, lastPos, lastIdx := 0, 0, 0, -1
	for {
		relHit := strings.Index(body[pos:], "@covers")
		if relHit < 0 {
			break
		}
		hit := pos + relHit
		lineIdx += strings.Count(body[lastPos:hit], "\n")
		lastPos = hit
		if lineIdx != lastIdx && lineIdx < total {
			hitIndices = append(hitIndices, lineIdx)
			lastIdx = lineIdx
		}
		pos = hit + 7
	}
	for _, idx := range hitIndices {
		rawLine := rawLines[idx]
		stripped := strings.TrimLeft(rawLine, " \t")
		if strings.HasPrefix(stripped, prefixTok) {
			if !hasCoversMention(stripped) {
				continue
			}
			tokens := ParseCoversLine(rawLine, suffix)
			if len(tokens) == 0 {
				diagnostics = append(diagnostics, CoverDiagnostic{
					Path:   relPath,
					Line:   idx + 1,
					Kind:   "malformed_directive",
					Detail: pyStrip(rawLine),
				})
				continue
			}
			symbol, declLine, ok := fastLineDecl(rawLines, idx+1, suffix)
			if !ok {
				endIdx := min(idx+120, len(rawLines))
				subLex := lex(strings.Join(rawLines[idx:endIdx], "\n"), suffix)
				var relDecl *int
				symbol, relDecl = resolveAttachedDeclaration(&subLex, 1, suffix)
				if relDecl != nil {
					d := idx + *relDecl
					declLine = &d
				} else {
					declLine = nil
				}
			}
			for _, tok := range tokens {
				attachments = append(attachments, Attachment{
					Claim: CoverClaim{
						CheckID: tok,
						Path:    relPath,
						Symbol:  symbol,
						Line:    idx + 1,
					},
				})
			}
			if declLine == nil || symbol == "" {
				diagnostics = append(diagnostics, CoverDiagnostic{
					Path:   relPath,
					Line:   idx + 1,
					Kind:   "unattached_directive",
					Detail: pyStrip(stripped),
				})
			}
		} else {
			if isJSFamily(suffix) {
				if hitPos := strings.Index(rawLine, "@covers"); hitPos >= 0 && strings.IndexByte(rawLine[:hitPos], '/') >= 0 {
					return nil, nil, false
				}
			}
			subLex := lex(rawLine, suffix)
			for _, c := range subLex.comments {
				if hasCoversMention(c.Text) {
					diagnostics = append(diagnostics, CoverDiagnostic{
						Path:   relPath,
						Line:   idx + 1,
						Kind:   "malformed_directive",
						Detail: pyStrip(rawLine),
					})
				}
			}
			if len(subLex.maskLines) > 0 && hasWrongPrefixCovers(subLex.maskLines[0]) {
				diagnostics = append(diagnostics, CoverDiagnostic{
					Path:   relPath,
					Line:   idx + 1,
					Kind:   "malformed_directive",
					Detail: pyStrip(rawLine),
				})
			}
		}
	}
	return attachments, diagnostics, true
}

func truncateAfterLastCovers(body string, extraLines int) string {
	pos := strings.LastIndex(body, "@covers")
	if pos < 0 {
		return body
	}
	for range extraLines {
		if pos+1 >= len(body) {
			return body
		}
		nl := strings.IndexByte(body[pos+1:], '\n')
		if nl < 0 {
			return body
		}
		pos = pos + 1 + nl
	}
	return body[:pos]
}

func ScanFileAttachments(relPath, text string) ([]Attachment, []CoverDiagnostic) {
	suffix := pathSuffix(relPath)
	if !SupportedSuffixes[suffix] {
		return nil, nil
	}
	body, _ := StripBOM(text)
	if !strings.Contains(body, "@covers") {
		return nil, nil
	}
	if isLineIndependent(body, suffix) {
		if attachments, diagnostics, ok := scanLineIndependent(relPath, body, suffix); ok {
			return attachments, diagnostics
		}
	}
	lexRes := lex(truncateAfterLastCovers(body, 160), suffix)
	var attachments []Attachment
	var diagnostics []CoverDiagnostic
	for _, c := range lexRes.comments {
		if !hasCoversMention(c.Text) {
			continue
		}
		var tokens []string
		if isStandaloneLineComment(&lexRes, c) {
			tokens = ParseCoversLine(c.Text, suffix)
		}
		if len(tokens) == 0 {
			diagnostics = append(diagnostics, diagnoseMalformedComment(relPath, &lexRes, c)...)
			continue
		}
		symbol, declLine := resolveAttachedDeclaration(&lexRes, c.Line, suffix)
		for _, tok := range tokens {
			attachments = append(attachments, Attachment{
				Claim: CoverClaim{
					CheckID: tok,
					Path:    relPath,
					Symbol:  symbol,
					Line:    c.Line,
				},
			})
		}
		if declLine == nil || symbol == "" {
			diagnostics = append(diagnostics, CoverDiagnostic{
				Path:   relPath,
				Line:   c.Line,
				Kind:   "unattached_directive",
				Detail: pyStrip(c.Text),
			})
		}
	}
	if strings.Contains(lexRes.codeMask, "@covers") {
		for idx, maskLine := range lexRes.maskLines {
			if hasWrongPrefixCovers(maskLine) {
				diagnostics = append(diagnostics, CoverDiagnostic{
					Path:   relPath,
					Line:   idx + 1,
					Kind:   "malformed_directive",
					Detail: pyStrip(lexRes.rawLines[idx]),
				})
			}
		}
	}
	return attachments, diagnostics
}

func ScanTextWithDiagnostics(relPath, text string) ([]CoverClaim, []CoverDiagnostic) {
	attachments, diagnostics := ScanFileAttachments(relPath, text)
	claims := make([]CoverClaim, len(attachments))
	for i, a := range attachments {
		claims[i] = a.Claim
	}
	return claims, diagnostics
}

func resolvePath(p string) (string, error) {
	abs, err := filepath.Abs(p)
	if err != nil {
		return "", err
	}
	if resolved, err := filepath.EvalSymlinks(abs); err == nil {
		return resolved, nil
	}
	return abs, nil
}

func IsCandidatePath(p string) bool {
	suffix := pathSuffix(p)
	return SupportedSuffixes[suffix] && (suffix != ".go" || strings.HasSuffix(filepath.Base(p), "_test.go"))
}

func resolveScanRoots(root string, roots []string) ([]string, error) {
	if roots != nil {
		return roots, nil
	}
	cfg, err := config.Load(root)
	if err != nil {
		return nil, err
	}
	return cfg.ScanRoots, nil
}

func iterCandidatePaths(root string, roots []string) ([]string, error) {
	effectiveRoots, err := resolveScanRoots(root, roots)
	if err != nil {
		return nil, err
	}
	var stack []string
	for _, relRoot := range effectiveRoots {
		full := filepath.Join(root, filepath.FromSlash(relRoot))
		if info, err := os.Lstat(full); err == nil && info.IsDir() {
			stack = append(stack, full)
		}
	}
	var found []string
	for len(stack) > 0 {
		current := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		entries, err := os.ReadDir(current)
		if err != nil {
			return nil, err
		}
		for _, entry := range entries {
			name := entry.Name()
			fullPath := filepath.Join(current, name)
			if entry.Type()&os.ModeSymlink != 0 {
				resolved, err := filepath.EvalSymlinks(fullPath)
				if err != nil {
					continue
				}
				info, err := os.Stat(resolved)
				if err != nil || info.IsDir() {
					continue
				}
				rel, err := filepath.Rel(root, resolved)
				if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(os.PathSeparator)) || filepath.IsAbs(rel) {
					continue
				}
			}
			if entry.IsDir() {
				if !SkipDirs[name] {
					stack = append(stack, fullPath)
				}
				continue
			}
			dot := strings.LastIndexByte(name, '.')
			if dot > 0 {
				suffix := name[dot:]
				if SupportedSuffixes[suffix] && (suffix != ".go" || strings.HasSuffix(name, "_test.go")) {
					found = append(found, fullPath)
				}
			}
		}
	}
	sort.Strings(found)
	return found, nil
}

type candidateHit struct {
	path string
	raw  []byte
	err  error
}

var coversNeedle = []byte("@covers")

func readCandidateHit(pathStr string) (candidateHit, bool) {
	raw, err := os.ReadFile(pathStr)
	if err != nil {
		return candidateHit{path: pathStr, err: err}, true
	}
	if !bytes.Contains(raw, coversNeedle) {
		return candidateHit{}, false
	}
	return candidateHit{path: pathStr, raw: raw}, true
}

func ScanRepoAttachmentsWithTexts(root string, roots []string) ([]Attachment, []CoverDiagnostic, map[string]string, error) {
	resolvedRoot, err := resolvePath(root)
	if err != nil {
		return nil, nil, nil, err
	}
	effectiveRoots, err := resolveScanRoots(resolvedRoot, roots)
	if err != nil {
		return nil, nil, nil, err
	}
	cands, err := iterCandidatePaths(resolvedRoot, effectiveRoots)
	if err != nil {
		return nil, nil, nil, err
	}

	var hits []candidateHit
	if len(cands) > 64 {
		results := make([]candidateHit, len(cands))
		present := make([]bool, len(cands))
		const workers = 8
		jobs := make(chan int, len(cands))
		var wg sync.WaitGroup
		wg.Add(workers)
		for range workers {
			go func() {
				defer wg.Done()
				for i := range jobs {
					if h, ok := readCandidateHit(cands[i]); ok {
						results[i] = h
						present[i] = true
					}
				}
			}()
		}
		for i := range cands {
			jobs <- i
		}
		close(jobs)
		wg.Wait()
		for i, ok := range present {
			if ok {
				hits = append(hits, results[i])
			}
		}
	} else {
		for _, p := range cands {
			if h, ok := readCandidateHit(p); ok {
				hits = append(hits, h)
			}
		}
	}

	rootPrefix := resolvedRoot + string(os.PathSeparator)
	var attachments []Attachment
	var diagnostics []CoverDiagnostic
	texts := make(map[string]string, len(hits))
	for _, h := range hits {
		if h.err != nil {
			return nil, nil, nil, h.err
		}
		var relPosix string
		if strings.HasPrefix(h.path, rootPrefix) {
			relPosix = filepath.ToSlash(h.path[len(rootPrefix):])
		} else {
			rel, err := filepath.Rel(resolvedRoot, h.path)
			if err != nil {
				return nil, nil, nil, err
			}
			relPosix = filepath.ToSlash(rel)
		}
		decoded := mdmodel.DecodeText(h.raw)
		texts[relPosix] = decoded
		fileAttachments, fileDiags := ScanFileAttachments(relPosix, decoded)
		attachments = append(attachments, fileAttachments...)
		diagnostics = append(diagnostics, fileDiags...)
	}
	return attachments, diagnostics, texts, nil
}

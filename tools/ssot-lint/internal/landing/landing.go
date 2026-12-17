package landing

import (
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/HugoSkylight/truth-driven-lifecycle-engineering/tools/ssot-lint/internal/pyre"
)

type JSTestCase struct {
	Name string
	Body string
}

type SymbolLookupFn func(filePath, text, symbol string) (bool, error)

var (
	codeStripRe  = regexp.MustCompile("(?s)/\\*.*?\\*/|//[^\\n]*|`[^`]*`|\"(?:[^\"\\\\\\n]|\\\\.)*\"|'(?:[^'\\\\\\n]|\\\\.)*'")
	emptyBraceRe = regexp.MustCompile(`^\s*\}`)
	jsPBTRe      = regexp.MustCompile(`\bfc\.(?:assert|modelRun|asyncModelRun)\s*\(`)
	declKeywords = map[string]bool{
		"function": true,
		"class":    true,
		"const":    true,
		"let":      true,
		"var":      true,
		"fn":       true,
		"struct":   true,
	}
	stateDetails = map[string]string{
		"hollow":  "hollow (no assertion can fail)",
		"skipped": "skipped (unconditional skip)",
	}
)

func FormatState(state string) string {
	if detail, ok := stateDetails[state]; ok {
		return detail
	}
	return state
}

func Balanced(text string, start int) string {
	return balancedDelim(text, start, '{', '}')
}

func balancedDelim(text string, start int, left, right byte) string {
	if start < 0 || start >= len(text) || text[start] != left {
		return ""
	}
	depth, pos := 1, start+1
	for depth > 0 {
		relR := strings.IndexByte(text[pos:], right)
		if relR < 0 {
			return ""
		}
		nxtR := pos + relR
		relL := strings.IndexByte(text[pos:nxtR], left)
		if relL < 0 {
			depth--
			pos = nxtR + 1
		} else {
			depth++
			pos = pos + relL + 1
		}
	}
	return text[start+1 : pos-1]
}

func DeclSymbols(clean string) map[string]int {
	symbols := make(map[string]int)
	forEachDeclSymbol(clean, func(name string, end int) bool {
		if _, exists := symbols[name]; !exists {
			symbols[name] = end
		}
		return true
	})
	return symbols
}

func forEachDeclSymbol(clean string, fn func(name string, end int) bool) {
	n := len(clean)
	for i := 0; i < n; {
		r, sz := utf8.DecodeRuneInString(clean[i:])
		if !isASCIIAlpha(r) {
			i += sz
			continue
		}
		if i > 0 {
			prev, _ := utf8.DecodeLastRuneInString(clean[:i])
			if pyre.IsWord(prev) {
				i += sz
				continue
			}
		}
		j := i + sz
		for j < n {
			nr, nsz := utf8.DecodeRuneInString(clean[j:])
			if !pyre.IsWord(nr) {
				break
			}
			j += nsz
		}
		kw := clean[i:j]
		if !declKeywords[kw] {
			i = j
			continue
		}
		k := j
		for k < n {
			nr, nsz := utf8.DecodeRuneInString(clean[k:])
			if !pyre.IsSpace(nr) {
				break
			}
			k += nsz
		}
		if k == j || k >= n {
			i = j
			continue
		}
		r0, sz0 := utf8.DecodeRuneInString(clean[k:])
		if !isJSIdentStart(r0) {
			i = k
			continue
		}
		end := k + sz0
		for end < n {
			nr, nsz := utf8.DecodeRuneInString(clean[end:])
			if !isJSIdentPart(nr) {
				break
			}
			end += nsz
		}
		if !pyre.HasWordBoundary(clean, end) {
			trimmed := end
			for trimmed > k && clean[trimmed-1] == '$' {
				trimmed--
			}
			if trimmed == k || !pyre.HasWordBoundary(clean, trimmed) {
				i = end
				continue
			}
			end = trimmed
		}
		if !fn(clean[k:end], end) {
			return
		}
		i = end
	}
}

func isASCIIAlpha(r rune) bool {
	return (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z')
}

func isJSIdentStart(r rune) bool {
	return (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || r == '_' || r == '$'
}

func isJSIdentPart(r rune) bool {
	return pyre.IsWord(r) || r == '$'
}

func normalizeLandingText(text string) string {
	if !strings.ContainsRune(text, '\r') {
		return text
	}
	return strings.ReplaceAll(strings.ReplaceAll(text, "\r\n", "\n"), "\r", "\n")
}

func textStateWithError(filePath, text, symbol string, pbt bool) (string, error) {
	text = normalizeLandingText(text)
	suf := fileSuffix(filePath)
	switch suf {
	case ".py":
		return pythonStateWithError(text, symbol, pbt)
	case ".go":
		return goState(filePath, text, symbol, pbt), nil
	case ".ts", ".tsx", ".js", ".jsx", ".mjs":
		return jsStateWithError(suf, text, symbol, pbt)
	case ".rs":
		return rustStateWithError(text, symbol, pbt)
	case ".ps1", ".sh":
		return ps1State(text, symbol), nil
	}
	short := splitLastColonColon(symbol)
	code := stripCode(text)
	endPos, ok := DeclSymbols(code)[short]
	if !ok && short == "" {
		forEachDeclSymbol(code, func(_ string, end int) bool {
			endPos = end
			ok = true
			return false
		})
	}
	if !ok {
		return "missing", nil
	}
	relBrace := strings.IndexByte(code[endPos:], '{')
	if relBrace < 0 {
		return "stub", nil
	}
	start := endPos + relBrace
	if emptyBraceRe.MatchString(code[start+1:]) {
		return "stub", nil
	}
	if pbt {
		body := Balanced(code, start)
		if strings.TrimSpace(body) == "" {
			return "stub", nil
		}
		if !jsPBTRe.MatchString(body) {
			return "not-property", nil
		}
	}
	return "ok", nil
}

func TextState(filePath, text, symbol string, pbt bool) string {
	state, err := textStateWithError(filePath, text, symbol, pbt)
	if err != nil {
		return "missing"
	}
	return state
}

func TextStateWithLookup(filePath, text, symbol string, pbt bool, lookup SymbolLookupFn) (string, error) {
	text = normalizeLandingText(text)
	if lookup != nil && isASTGrepNonGoSuffix(fileSuffix(filePath)) {
		found, err := lookup(filePath, text, symbol)
		if err != nil {
			return "", err
		}
		if !found {
			return "missing", nil
		}
	}
	return textStateWithError(filePath, text, symbol, pbt)
}

func isASTGrepNonGoSuffix(suf string) bool {
	switch suf {
	case ".ts", ".tsx", ".js", ".jsx", ".mjs", ".rs", ".py":
		return true
	}
	return false
}

func ExtractTestSymbolsWithError(filePath, text string) ([]string, error) {
	text = normalizeLandingText(text)
	suf := fileSuffix(filePath)
	switch suf {
	case ".go":
		return extractGoTestSymbols(filePath, text), nil
	case ".py":
		return extractPythonTestSymbolsWithError(text)
	case ".ts", ".tsx", ".js", ".jsx", ".mjs":
		return extractJSTestSymbolsWithError(suf, text)
	case ".rs":
		return extractRustTestSymbolsWithError(text)
	case ".ps1", ".sh":
		return extractPS1TestSymbols(text), nil
	}
	return nil, nil
}

func ExtractTestSymbols(filePath, text string) []string {
	out, _ := ExtractTestSymbolsWithError(filePath, text)
	return out
}

func fileSuffix(filePath string) string {
	base := filePath
	if idx := strings.LastIndexAny(base, `/\`); idx >= 0 {
		base = base[idx+1:]
	}
	dot := strings.LastIndexByte(base, '.')
	if dot <= 0 || dot == len(base)-1 {
		return ""
	}
	allDots := true
	for i := range dot {
		if base[i] != '.' {
			allDots = false
			break
		}
	}
	if allDots {
		return ""
	}
	return base[dot:]
}

func splitLastColonColon(symbol string) string {
	if idx := strings.LastIndex(symbol, "::"); idx >= 0 {
		return symbol[idx+2:]
	}
	return symbol
}

func stripCode(text string) string {
	return codeStripRe.ReplaceAllString(text, "")
}

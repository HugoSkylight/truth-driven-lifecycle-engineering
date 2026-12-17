package landing

import (
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/HugoSkylight/truth-driven-lifecycle-engineering/cli/internal/pyre"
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
	jsClosureKws = regexp.MustCompile(`\b(?:if|else|for|while|switch|try|catch)\b`)
	fnKeywordRe  = regexp.MustCompile(`\bfunction\b`)
	returnWordRe = regexp.MustCompile(`\breturn\b`)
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

func TextState(filePath, text, symbol string, pbt bool) string {
	text = normalizeLandingText(text)
	suf := fileSuffix(filePath)
	switch suf {
	case ".py":
		return pythonState(text, symbol, pbt)
	case ".go":
		return goState(filePath, text, symbol, pbt)
	case ".ts", ".tsx", ".js", ".jsx", ".mjs":
		return jsState(text, symbol, pbt)
	case ".rs":
		return rustState(text, symbol, pbt)
	case ".ps1", ".sh":
		return ps1State(text, symbol)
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
		return "missing"
	}
	relBrace := strings.IndexByte(code[endPos:], '{')
	if relBrace < 0 {
		return "stub"
	}
	start := endPos + relBrace
	if emptyBraceRe.MatchString(code[start+1:]) {
		return "stub"
	}
	if pbt {
		body := Balanced(code, start)
		if strings.TrimSpace(body) == "" {
			return "stub"
		}
		if !jsPBTRe.MatchString(body) {
			return "not-property"
		}
	}
	return "ok"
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
	return TextState(filePath, text, symbol, pbt), nil
}

func isASTGrepNonGoSuffix(suf string) bool {
	switch suf {
	case ".ts", ".tsx", ".js", ".jsx", ".mjs", ".rs", ".py":
		return true
	}
	return false
}

func ExtractTestSymbols(filePath, text string) []string {
	text = normalizeLandingText(text)
	switch fileSuffix(filePath) {
	case ".go":
		return extractGoTestSymbols(filePath, text)
	case ".py":
		return extractPythonTestSymbols(text)
	case ".ts", ".tsx", ".js", ".jsx", ".mjs":
		cases := JSTestCaseBodies(text)
		out := make([]string, 0, len(cases))
		for _, c := range cases {
			out = append(out, c.Name)
		}
		return out
	case ".rs":
		return extractRustTestSymbols(text)
	case ".ps1", ".sh":
		return extractPS1TestSymbols(text)
	}
	return nil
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

type rawMaskedPair struct {
	raw    string
	masked string
}

func splitTopLevel(raw, masked string) []rawMaskedPair {
	var parts []rawMaskedPair
	dParen, dBrack, dBrace := 0, 0, 0
	start := 0
	for idx := range len(masked) {
		switch masked[idx] {
		case '(':
			dParen++
		case ')':
			if dParen > 0 {
				dParen--
			}
		case '[':
			dBrack++
		case ']':
			if dBrack > 0 {
				dBrack--
			}
		case '{':
			dBrace++
		case '}':
			if dBrace > 0 {
				dBrace--
			}
		case ',':
			if dParen == 0 && dBrack == 0 && dBrace == 0 {
				parts = append(parts, rawMaskedPair{raw: raw[start:idx], masked: masked[start:idx]})
				start = idx + 1
			}
		}
	}
	tailRaw, tailMasked := raw[start:], masked[start:]
	if strings.TrimSpace(tailMasked) != "" || len(parts) > 0 {
		parts = append(parts, rawMaskedPair{raw: tailRaw, masked: tailMasked})
	}
	return parts
}

func isJSClosureBrace(text string, segStart, brace int) bool {
	head := text[segStart:brace]
	if strings.HasSuffix(strings.TrimRightFunc(head, unicode.IsSpace), "=>") {
		return true
	}
	locs := fnKeywordRe.FindAllStringIndex(head, -1)
	if len(locs) == 0 {
		return false
	}
	tail := head[locs[len(locs)-1][1]:]
	return !jsClosureKws.MatchString(tail)
}

func hasJSNonClosureReturn(block string) bool {
	pos, size := 0, len(block)
	for pos < size {
		relBrace := strings.IndexByte(block[pos:], '{')
		var seg string
		brace := -1
		if relBrace < 0 {
			seg = block[pos:]
		} else {
			brace = pos + relBrace
			seg = block[pos:brace]
		}
		if returnWordRe.MatchString(seg) {
			return true
		}
		if brace < 0 {
			break
		}
		inner := Balanced(block, brace)
		if inner == "" && (brace+1 >= size || block[brace+1] != '}') {
			break
		}
		end := brace + 1 + len(inner) + 1
		if !isJSClosureBrace(block, pos, brace) && hasJSNonClosureReturn(inner) {
			return true
		}
		pos = end
	}
	return false
}

func jsTopLevelBeforeEarlyReturn(body string) string {
	var b strings.Builder
	pos, size := 0, len(body)
	for pos < size {
		relBrace := strings.IndexByte(body[pos:], '{')
		if relBrace < 0 {
			b.WriteString(body[pos:])
			break
		}
		brace := pos + relBrace
		b.WriteString(body[pos:brace])
		inner := Balanced(body, brace)
		if inner == "" && (brace+1 >= size || body[brace+1] != '}') {
			break
		}
		end := brace + 1 + len(inner) + 1
		if !isJSClosureBrace(body, pos, brace) && hasJSNonClosureReturn(inner) {
			b.WriteString("{}")
			break
		}
		b.WriteString("{}")
		pos = end
	}
	return b.String()
}

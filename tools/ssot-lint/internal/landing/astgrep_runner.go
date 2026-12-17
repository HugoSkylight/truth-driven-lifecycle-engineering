package landing

import (
	"strings"

	"github.com/HugoSkylight/truth-driven-lifecycle-engineering/tools/ssot-lint/internal/symbols"
)

func landingRulesForLang(lang string) string {
	switch lang {
	case "Rust":
		return rsLandingRules
	case "TypeScript", "Tsx", "JavaScript":
		return buildJSLandingRules(lang)
	case "Python":
		return pyLandingRules
	default:
		return ""
	}
}

func scanLandingAST(fileSuffix, lang, text string) ([]symbols.AstGrepMatch, error) {
	rules := landingRulesForLang(lang)
	if rules == "" {
		return nil, nil
	}
	return symbols.ScanAstGrep(fileSuffix, lang, rules, text)
}

func PreloadFiles(paths []string) error {
	return symbols.PreloadAstGrep(paths, landingRulesForLang)
}

type byteSpan struct {
	start int
	end   int
}

func spanContainedIn(spans []byteSpan, boundStart, boundEnd, start, end int) bool {
	for _, sp := range spans {
		if sp.start >= boundStart && sp.end <= boundEnd && start >= sp.start && end <= sp.end {
			return true
		}
	}
	return false
}

func filterMultiArgs(items []symbols.AstGrepMetaVar) []symbols.AstGrepMetaVar {
	out := make([]symbols.AstGrepMetaVar, 0, len(items))
	for _, it := range items {
		if strings.TrimSpace(it.Text) != "," {
			out = append(out, it)
		}
	}
	return out
}

func stripByteSpans(text string, baseStart int, spans []byteSpan) string {
	if len(spans) == 0 {
		return text
	}
	var b strings.Builder
	b.Grow(len(text))
	cur := 0
	for _, sp := range spans {
		rs, re := sp.start-baseStart, sp.end-baseStart
		if re <= cur || rs >= len(text) {
			continue
		}
		if rs < cur {
			rs = cur
		}
		if re > len(text) {
			re = len(text)
		}
		if rs > cur {
			b.WriteString(text[cur:rs])
		}
		b.WriteByte(' ')
		cur = re
	}
	if cur < len(text) {
		b.WriteString(text[cur:])
	}
	return b.String()
}

// skipPyString skips a Python string/bytes literal (single or triple quoted) starting at pos.
// Returns the index immediately after the closing quote, or -1 if pos does not start a string.
func skipPyString(s string, pos int) int {
	prefEnd, _, _, _, ok := matchPyStrPrefix(s, pos)
	if !ok {
		return -1
	}
	size := len(s)
	q := s[prefEnd]
	triple := prefEnd+2 < size && s[prefEnd+1] == q && s[prefEnd+2] == q
	qLen := 1
	if triple {
		qLen = 3
	}
	cur := prefEnd + qLen
	for cur < size {
		if s[cur] == '\\' {
			cur += 2
			continue
		}
		if triple {
			if cur+2 < size && s[cur] == q && s[cur+1] == q && s[cur+2] == q {
				return cur + 3
			}
		} else if s[cur] == q {
			return cur + 1
		}
		cur++
	}
	return size
}

// splitCommaArgs splits top-level comma-separated items, respecting (), [], {}, and string literals.
func splitCommaArgs(raw string, pyMode bool) []string {
	var parts []string
	dParen, dBrack, dBrace := 0, 0, 0
	start, size := 0, len(raw)
	for i := 0; i < size; i++ {
		ch := raw[i]
		if pyMode {
			if ch == '#' {
				for i < size && raw[i] != '\n' {
					i++
				}
				continue
			}
			if end := skipPyString(raw, i); end > i {
				i = end - 1
				continue
			}
		} else {
			if ch == '"' {
				i++
				for i < size && raw[i] != '"' {
					if raw[i] == '\\' {
						i++
					}
					i++
				}
				continue
			}
			if ch == '\'' {
				if i+2 < size && raw[i+1] != '\'' && raw[i+1] != '\\' && raw[i+2] == '\'' {
					i += 2
					continue
				}
				if i+2 < size && raw[i+1] == '\\' {
					j := i + 2
					for j < size && raw[j] != '\'' && raw[j] != '\n' {
						j++
					}
					if j < size && raw[j] == '\'' {
						i = j
						continue
					}
				}
			}
		}
		switch ch {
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
				parts = append(parts, raw[start:i])
				start = i + 1
			}
		}
	}
	if tail := raw[start:]; strings.TrimSpace(tail) != "" || (!pyMode && len(parts) > 0) {
		parts = append(parts, tail)
	}
	return parts
}

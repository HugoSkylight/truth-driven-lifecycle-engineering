package landing

import (
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/HugoSkylight/truth-driven-lifecycle-engineering/cli/internal/pyre"
)

var (
	rsPBTRe         = regexp.MustCompile(`proptest!|proptest_state_machine`)
	rsFnRe          = regexp.MustCompile(`fn\s+([A-Za-z_][\p{L}\p{N}_]*)`)
	rsQualifierRe   = regexp.MustCompile(`(?:pub(?:\s*\([^)]*\))?|default|const|async|unsafe|extern(?:\s+"[^"]*")?)\s*$`)
	rsPanicMacroRe  = regexp.MustCompile(`\b(?:panic|unreachable|unimplemented|todo)!\s*[({\[]`)
	rsUnwrapRe      = regexp.MustCompile(`\.(?:unwrap|expect|unwrap_err|expect_err)\s*\(`)
	rsAssertMacroRe = regexp.MustCompile(`\b((?:debug_|prop_)?assert\w*)!\s*([({\[])`)
	rsCallRe        = regexp.MustCompile(`\b([A-Za-z_]\w*)\s*(?:::<[^>]*>\s*)?\(`)
	rsErrCallRe     = regexp.MustCompile(`\bErr\s*\(`)
	rsShouldPanicRe = regexp.MustCompile(`^\s*should_panic\b`)
	rsIgnoreAttrRe  = regexp.MustCompile(`^\s*ignore\b`)
	rsTestAttrRe    = regexp.MustCompile(`(?:^|::)test\b`)
)

type rsFuncEntry struct {
	bStart    int
	bEnd      int
	attrs     []string
	hasResult bool
}

func rsLeadingAttrs(rsCode, rsMasked string, fnPos int) []string {
	pos := fnPos
	for {
		for pos > 0 && isASCIISpace(rsMasked[pos-1]) {
			pos--
		}
		loc := rsQualifierRe.FindStringIndex(rsMasked[:pos])
		if loc == nil {
			break
		}
		pos = loc[0]
	}
	var attrs []string
	for {
		for pos > 0 && isASCIISpace(rsMasked[pos-1]) {
			pos--
		}
		if pos <= 0 || rsMasked[pos-1] != ']' {
			break
		}
		depth := 0
		idx := pos - 1
		for idx >= 0 {
			if rsMasked[idx] == ']' {
				depth++
			} else if rsMasked[idx] == '[' {
				depth--
				if depth == 0 {
					break
				}
			}
			idx--
		}
		if idx <= 0 || rsMasked[idx-1] != '#' {
			break
		}
		attrs = append(attrs, strings.TrimSpace(rsCode[idx+1:pos-1]))
		pos = idx - 1
	}
	for i, j := 0, len(attrs)-1; i < j; i, j = i+1, j-1 {
		attrs[i], attrs[j] = attrs[j], attrs[i]
	}
	return attrs
}

func rsFuncs(rsCode, rsMasked string) (map[string]rsFuncEntry, []string) {
	funcs := make(map[string]rsFuncEntry)
	var order []string
	size := len(rsMasked)
	for _, m := range rsFnRe.FindAllStringSubmatchIndex(rsMasked, -1) {
		fnStart := m[0]
		if fnStart > 0 {
			prev, _ := utf8.DecodeLastRuneInString(rsMasked[:fnStart])
			if pyre.IsWord(prev) || prev == ':' {
				continue
			}
		}
		name := rsMasked[m[2]:m[3]]
		pos := m[1]
		for pos < size && isASCIISpace(rsMasked[pos]) {
			pos++
		}
		if pos < size && rsMasked[pos] == '<' {
			gen := balancedDelim(rsMasked, pos, '<', '>')
			if gen == "" && (pos+1 >= size || rsMasked[pos+1] != '>') {
				continue
			}
			pos = pos + 1 + len(gen) + 1
			for pos < size && isASCIISpace(rsMasked[pos]) {
				pos++
			}
		}
		if pos >= size || rsMasked[pos] != '(' {
			continue
		}
		params := balancedDelim(rsMasked, pos, '(', ')')
		if params == "" && (pos+1 >= size || rsMasked[pos+1] != ')') {
			continue
		}
		sigStart := pos + 1 + len(params) + 1
		scan := sigStart
		dParen, dBrack := 0, 0
		brace := -1
		for scan < size {
			ch := rsMasked[scan]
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
			default:
				if dParen == 0 && dBrack == 0 {
					switch ch {
					case ';':
						scan = size
					case '{':
						brace = scan
						scan = size
					}
				}
			}
			scan++
		}
		if brace < 0 {
			continue
		}
		body := Balanced(rsMasked, brace)
		if body == "" && (brace+1 >= size || rsMasked[brace+1] != '}') {
			continue
		}
		retSig := rsMasked[sigStart:brace]
		hasResult := strings.Contains(retSig, "->") && strings.Contains(retSig, "Result")
		attrs := rsLeadingAttrs(rsCode, rsMasked, fnStart)
		if _, exists := funcs[name]; !exists {
			funcs[name] = rsFuncEntry{
				bStart:    brace,
				bEnd:      brace + 1 + len(body),
				attrs:     attrs,
				hasResult: hasResult,
			}
			order = append(order, name)
		}
	}
	return funcs, order
}

func rsFnDirectCanFail(rawBody, maskedBody string, attrs []string, hasResult bool) bool {
	for _, attr := range attrs {
		if rsShouldPanicRe.MatchString(attr) {
			return true
		}
	}
	if hasResult && (strings.Contains(maskedBody, "?") || rsErrCallRe.MatchString(maskedBody)) {
		return true
	}
	if rsPanicMacroRe.MatchString(maskedBody) || rsUnwrapRe.MatchString(maskedBody) {
		return true
	}
	for _, m := range rsAssertMacroRe.FindAllStringSubmatchIndex(maskedBody, -1) {
		macro := maskedBody[m[2]:m[3]]
		openCh := maskedBody[m[4]]
		var closeCh byte
		switch openCh {
		case '(':
			closeCh = ')'
		case '{':
			closeCh = '}'
		case '[':
			closeCh = ']'
		}
		openPos := m[1] - 1
		argsMasked := balancedDelim(maskedBody, openPos, openCh, closeCh)
		argsRaw := rawBody[openPos+1 : openPos+1+len(argsMasked)]
		parts := splitTopLevel(argsRaw, argsMasked)
		switch macro {
		case "assert", "debug_assert", "prop_assert":
			if len(parts) > 0 {
				val, ok := evalJSConst(parts[0].raw)
				if !ok || !val.truthy() {
					return true
				}
			}
		case "assert_eq", "debug_assert_eq", "prop_assert_eq":
			if len(parts) >= 2 {
				v1, ok1 := evalJSConst(parts[0].raw)
				v2, ok2 := evalJSConst(parts[1].raw)
				if !ok1 || !ok2 || !sameConstValue(v1, v2) {
					return true
				}
			}
		case "assert_ne", "debug_assert_ne", "prop_assert_ne":
			if len(parts) >= 2 {
				v1, ok1 := evalJSConst(parts[0].raw)
				v2, ok2 := evalJSConst(parts[1].raw)
				if !ok1 || !ok2 || sameConstValue(v1, v2) {
					return true
				}
			}
		default:
			return true
		}
	}
	return false
}

func rsCanFail(name, rsCode, rsMasked string, funcs map[string]rsFuncEntry) bool {
	visited := make(map[string]bool)
	queue := []string{name}
	for len(queue) > 0 {
		cur := queue[len(queue)-1]
		queue = queue[:len(queue)-1]
		if visited[cur] {
			continue
		}
		visited[cur] = true
		entry := funcs[cur]
		rawB := rsCode[entry.bStart+1 : entry.bEnd]
		maskedB := rsMasked[entry.bStart+1 : entry.bEnd]
		if rsFnDirectCanFail(rawB, maskedB, entry.attrs, entry.hasResult) {
			return true
		}
		for _, m := range rsCallRe.FindAllStringSubmatchIndex(maskedB, -1) {
			if m[0] > 0 && maskedB[m[0]-1] == '.' {
				continue
			}
			callee := maskedB[m[2]:m[3]]
			if _, ok := funcs[callee]; ok {
				if !visited[callee] {
					queue = append(queue, callee)
				}
			} else if strings.HasPrefix(callee, "assert_") || strings.HasPrefix(callee, "expect_") {
				return true
			}
		}
	}
	return false
}

func rustState(text, symbol string, pbt bool) string {
	short := splitLastColonColon(symbol)
	rsCode, rsMasked := rsLex(text)
	funcs, _ := rsFuncs(rsCode, rsMasked)
	entry, ok := funcs[short]
	if !ok {
		endPos, found := DeclSymbols(rsMasked)[short]
		if !found {
			return "missing"
		}
		relBrace := strings.IndexByte(rsMasked[endPos:], '{')
		if relBrace < 0 {
			return "stub"
		}
		start := endPos + relBrace
		if emptyBraceRe.MatchString(rsMasked[start+1:]) {
			return "stub"
		}
		bodyMasked := Balanced(rsMasked, start)
		if strings.TrimSpace(bodyMasked) == "" {
			return "stub"
		}
		bodyRaw := rsCode[start+1 : start+1+len(bodyMasked)]
		if pbt && !rsPBTRe.MatchString(rsMasked) {
			return "not-property"
		}
		if rsFnDirectCanFail(bodyRaw, bodyMasked, nil, false) {
			return "ok"
		}
		return "hollow"
	}
	for _, attr := range entry.attrs {
		if rsIgnoreAttrRe.MatchString(attr) {
			return "skipped"
		}
	}
	if strings.TrimSpace(rsMasked[entry.bStart+1:entry.bEnd]) == "" {
		return "stub"
	}
	if pbt && !rsPBTRe.MatchString(rsMasked) {
		return "not-property"
	}
	if !rsCanFail(short, rsCode, rsMasked, funcs) {
		return "hollow"
	}
	return "ok"
}

func extractRustTestSymbols(text string) []string {
	if !strings.Contains(text, "test") {
		return nil
	}
	rsCode, rsMasked := rsLex(text)
	funcs, order := rsFuncs(rsCode, rsMasked)
	var out []string
	for _, name := range order {
		entry := funcs[name]
		for _, attr := range entry.attrs {
			if rsTestAttrRe.MatchString(strings.TrimSpace(attr)) {
				out = append(out, name)
				break
			}
		}
	}
	return out
}

func isASCIISpace(b byte) bool {
	return b == ' ' || b == '\t' || b == '\r' || b == '\n'
}

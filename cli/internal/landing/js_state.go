package landing

import (
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/HugoSkylight/truth-driven-lifecycle-engineering/cli/internal/pyre"
)

var (
	jsHelperDeclRe      = regexp.MustCompile(`\b(function|const|let|var)\s+([A-Za-z_$][\p{L}\p{N}_$]*)`)
	jsTestHeadRe        = regexp.MustCompile(`(describe|it|test|xdescribe|xit|xtest)\b`)
	jsTestModRe         = regexp.MustCompile(`^\s*\.\s*(only|skip|concurrent|sequential|todo|fails|runIf|skipIf|each)\b`)
	jsSkipCallRe        = regexp.MustCompile(`\b(?:this|ctx|context|t|test)\s*\.\s*skip\s*\(`)
	jsReturnWordRe      = regexp.MustCompile(`\breturn\b`)
	jsAlwaysFailRe      = regexp.MustCompile(`(?i)\bthrow\b|\b(?:fail|fc\.(?:assert|modelRun|asyncModelRun))\s*\(|\bexpect\.(?:fail|unreachable)\s*\(|\bassert\.(?:fail|throws|rejects|doesNotThrow|doesNotReject|match|doesNotMatch|ifError)\s*\(|\b(?:expect[A-Za-z0-9_$]+|assert[A-Za-z0-9_$]+)\s*\(`)
	jsTestingLibThrowRe = regexp.MustCompile(`\b(?:get|find)(?:All)?By[A-Z][A-Za-z0-9_$]*\s*\(`)
	jsExpectCallRe      = regexp.MustCompile(`\bexpect(?:\.(?:soft|poll))?\s*\(`)
	jsExpectChainRe     = regexp.MustCompile(`^\s*(?:\.\s*(?:resolves|rejects|to|be|been|is|that|which|and|has|have|with|at|of|same|but|does|still|also)\b|\.\s*(not)\b)*\s*\.\s*([A-Za-z_$][\w$]*)\s*\(`)
	jsDotNotRe          = regexp.MustCompile(`\.\s*not\b`)
	jsAssertCallRe      = regexp.MustCompile(`\bassert(?:\s*\.\s*([A-Za-z_$][\w$]*))?\s*\(`)
	jsCallRe            = regexp.MustCompile(`\b([A-Za-z_$][\w$]*)\s*(?:<[^>\n;{}]*>\s*)?\(`)
	jsElseEndRe         = regexp.MustCompile(`\belse$`)
	jsCondHeadEndRe     = regexp.MustCompile(`\b(?:if|while|for)$`)
	jsSkipTrueOptRe     = regexp.MustCompile(`\bskip\s*:\s*true\b`)
	jsAsyncPrefixRe     = regexp.MustCompile(`^async\b`)
	jsFunctionPrefixRe  = regexp.MustCompile(`^function\b`)
	jsIdentPrefixRe     = regexp.MustCompile(`^[A-Za-z_$][\w$]*`)
)

type jsTestCaseEntry struct {
	openP     int
	isSkipped bool
}

func matchJSCaseName(jsCode string, openP int) (string, bool) {
	size := len(jsCode)
	pos := openP
	for pos < size && unicode.IsSpace(rune(jsCode[pos])) {
		pos++
	}
	if pos >= size || jsCode[pos] != '(' {
		return "", false
	}
	pos++
	for pos < size && unicode.IsSpace(rune(jsCode[pos])) {
		pos++
	}
	if pos >= size {
		return "", false
	}
	quote := jsCode[pos]
	if quote != '\'' && quote != '"' && quote != '`' {
		return "", false
	}
	cur := pos + 1
	for cur < size {
		ch := jsCode[cur]
		if ch == '\r' || ch == '\n' {
			return "", false
		}
		if ch == '\\' {
			if cur+1 >= size {
				return "", false
			}
			cur += 2
			continue
		}
		if ch == quote {
			rawName := jsCode[pos+1 : cur]
			name := strings.ReplaceAll(rawName, `\`+string(quote), string(quote))
			name = strings.ReplaceAll(name, `\\`, `\`)
			return name, true
		}
		cur++
	}
	return "", false
}

func jsTestCasesLexed(jsCode, masked string) (map[string]jsTestCaseEntry, []string) {
	cases := make(map[string]jsTestCaseEntry)
	var order []string
	size := len(masked)
	for _, head := range jsTestHeadRe.FindAllStringSubmatchIndex(masked, -1) {
		hStart := head[0]
		if hStart > 0 {
			prev, _ := utf8.DecodeLastRuneInString(masked[:hStart])
			if prev == '.' || pyre.IsWord(prev) {
				continue
			}
		}
		headName := masked[head[2]:head[3]]
		pos := head[1]
		isSkipped := headName == "xdescribe" || headName == "xit" || headName == "xtest"
		valid := true
		for {
			mod := jsTestModRe.FindStringSubmatchIndex(masked[pos:])
			if mod == nil {
				break
			}
			modName := masked[pos+mod[2] : pos+mod[3]]
			if modName == "skip" || modName == "todo" {
				isSkipped = true
			}
			pos += mod[1]
			if modName == "each" || modName == "runIf" || modName == "skipIf" {
				for pos < size && isASCIISpace(masked[pos]) {
					pos++
				}
				if pos < size && masked[pos] == '(' {
					inner := balancedDelim(masked, pos, '(', ')')
					if inner == "" && (pos+1 >= size || masked[pos+1] != ')') {
						valid = false
						break
					}
					pos = pos + 1 + len(inner) + 1
				} else if modName == "each" && pos < size && jsCode[pos] == '`' {
					end := matchClikeString(jsCode, pos)
					if end < 0 {
						valid = false
						break
					}
					pos = end
				} else {
					valid = false
					break
				}
			}
		}
		if !valid {
			continue
		}
		for pos < size && isASCIISpace(masked[pos]) {
			pos++
		}
		if pos >= size || masked[pos] != '(' {
			continue
		}
		name, ok := matchJSCaseName(jsCode, pos)
		if !ok || name == "" {
			continue
		}
		if _, exists := cases[name]; !exists {
			cases[name] = jsTestCaseEntry{openP: pos, isSkipped: isSkipped}
			order = append(order, name)
		}
	}
	return cases, order
}

func jsPrecededByConditional(top string, pos int) bool {
	pre := strings.TrimRightFunc(top[:pos], unicode.IsSpace)
	if pre == "" {
		return false
	}
	if strings.HasSuffix(pre, "&&") || strings.HasSuffix(pre, "||") || strings.HasSuffix(pre, "?") || strings.HasSuffix(pre, ":") || jsElseEndRe.MatchString(pre) {
		return true
	}
	if strings.HasSuffix(pre, ")") {
		depth := 0
		for idx := len(pre) - 1; idx >= 0; idx-- {
			switch pre[idx] {
			case ')':
				depth++
			case '(':
				depth--
				if depth == 0 {
					return jsCondHeadEndRe.MatchString(strings.TrimRightFunc(pre[:idx], unicode.IsSpace))
				}
			}
		}
	}
	return false
}

func jsFindReturnStmtEnd(masked string, retEnd int) int {
	size := len(masked)
	pos := retEnd
	for pos < size && (masked[pos] == ' ' || masked[pos] == '\t') {
		pos++
	}
	if pos >= size || masked[pos] == '\r' || masked[pos] == '\n' || masked[pos] == ';' || masked[pos] == '}' {
		if pos < size && masked[pos] == ';' {
			return pos + 1
		}
		return retEnd
	}
	dParen, dBrack, dBrace := 0, 0, 0
	for pos < size {
		ch := masked[pos]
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
		default:
			if dParen == 0 && dBrack == 0 && dBrace == 0 {
				if ch == ';' {
					return pos + 1
				}
				if ch == '\r' || ch == '\n' {
					nxt := pos + 1
					for nxt < size && isASCIISpace(masked[nxt]) {
						nxt++
					}
					if nxt < size && strings.IndexByte(".?:+-*/%&|,)]}", masked[nxt]) >= 0 {
						pos = nxt
						continue
					}
					prev := strings.TrimRightFunc(masked[retEnd:pos], unicode.IsSpace)
					if prev != "" && (strings.IndexByte("+-*/%&|?:,=([{", prev[len(prev)-1]) >= 0 || strings.HasSuffix(prev, "=>")) {
						pos = nxt
						continue
					}
					return pos
				}
			}
		}
		pos++
	}
	return size
}

func jsTruncateAtUnconditionalReturn(rawBody, maskedBody string) (string, string) {
	var topChunks strings.Builder
	pos, size := 0, len(maskedBody)
	dParen, dBrack := 0, 0
	for pos < size {
		relBrace := strings.IndexByte(maskedBody[pos:], '{')
		var seg string
		brace := -1
		if relBrace < 0 {
			seg = maskedBody[pos:]
		} else {
			brace = pos + relBrace
			seg = maskedBody[pos:brace]
		}
		for _, m := range jsReturnWordRe.FindAllStringIndex(seg, -1) {
			if m[0] > 0 && seg[m[0]-1] == '.' {
				continue
			}
			after := m[1]
			for after < len(seg) && unicode.IsSpace(rune(seg[after])) {
				after++
			}
			if after < len(seg) && seg[after] == ':' {
				continue
			}
			localP := dParen + strings.Count(seg[:m[0]], "(") - strings.Count(seg[:m[0]], ")")
			localB := dBrack + strings.Count(seg[:m[0]], "[") - strings.Count(seg[:m[0]], "]")
			if localP > 0 || localB > 0 {
				continue
			}
			prefix := topChunks.String() + seg[:m[0]]
			if jsPrecededByConditional(prefix, len(prefix)) {
				continue
			}
			cut := jsFindReturnStmtEnd(maskedBody, pos+m[1])
			return rawBody[:cut], maskedBody[:cut]
		}
		dParen = max(0, dParen+strings.Count(seg, "(")-strings.Count(seg, ")"))
		dBrack = max(0, dBrack+strings.Count(seg, "[")-strings.Count(seg, "]"))
		if brace < 0 {
			break
		}
		topChunks.WriteString(seg)
		inner := Balanced(maskedBody, brace)
		if inner == "" && (brace+1 >= size || maskedBody[brace+1] != '}') {
			break
		}
		topChunks.WriteString("{}")
		pos = brace + 1 + len(inner) + 1
	}
	return rawBody, maskedBody
}

func jsHasUnconditionalSkip(bodyMasked string) bool {
	top := jsTopLevelBeforeEarlyReturn(bodyMasked)
	for _, m := range jsSkipCallRe.FindAllStringIndex(top, -1) {
		argStr := strings.TrimSpace(balancedDelim(top, m[1]-1, '(', ')'))
		firstArg := argStr
		if comma := strings.IndexByte(argStr, ','); comma >= 0 {
			firstArg = strings.TrimSpace(argStr[:comma])
		}
		if firstArg != "" && firstArg != "true" {
			continue
		}
		if jsPrecededByConditional(top, m[0]) {
			continue
		}
		return true
	}
	return false
}

func jsExpectCanFail(subVal constVal, matcher, argRaw string, negated bool) bool {
	switch matcher {
	case "toBe", "toEqual", "toStrictEqual", "equal", "eql", "eq":
		rhsVal, okRHS := evalJSConst(argRaw)
		if !okRHS {
			return true
		}
		always := sameConstValue(subVal, rhsVal)
		if negated {
			return always
		}
		return !always
	case "toBeTruthy":
		always := subVal.truthy()
		if negated {
			return always
		}
		return !always
	case "toBeFalsy":
		always := !subVal.truthy()
		if negated {
			return always
		}
		return !always
	case "toBeNull":
		always := subVal.kind == constNone
		if negated {
			return always
		}
		return !always
	case "toBeUndefined":
		always := subVal.kind == constUndef
		if negated {
			return always
		}
		return !always
	case "toBeDefined":
		always := subVal.kind != constUndef
		if negated {
			return always
		}
		return !always
	}
	return true
}

func jsDirectBodyCanFail(rawBody, maskedBody string) bool {
	if jsAlwaysFailRe.MatchString(maskedBody) || jsTestingLibThrowRe.MatchString(maskedBody) {
		return true
	}
	for _, m := range jsExpectCallRe.FindAllStringIndex(maskedBody, -1) {
		openP := m[1] - 1
		argMasked := balancedDelim(maskedBody, openP, '(', ')')
		argRaw := rawBody[openP+1 : openP+1+len(argMasked)]
		subVal, okSub := evalJSConst(argRaw)
		if !okSub {
			return true
		}
		afterP := openP + 1 + len(argMasked) + 1
		if afterP > len(maskedBody) {
			continue
		}
		chain := jsExpectChainRe.FindStringSubmatchIndex(maskedBody[afterP:])
		if chain == nil {
			continue
		}
		chainEnd := afterP + chain[1]
		negated := jsDotNotRe.MatchString(maskedBody[afterP:chainEnd])
		matcher := maskedBody[afterP+chain[4] : afterP+chain[5]]
		mOpen := chainEnd - 1
		mMasked := balancedDelim(maskedBody, mOpen, '(', ')')
		mRaw := rawBody[mOpen+1 : mOpen+1+len(mMasked)]
		if jsExpectCanFail(subVal, matcher, mRaw, negated) {
			return true
		}
	}
	for _, m := range jsAssertCallRe.FindAllStringSubmatchIndex(maskedBody, -1) {
		method := "ok"
		if m[2] >= 0 {
			method = maskedBody[m[2]:m[3]]
		}
		openP := m[1] - 1
		argsMasked := balancedDelim(maskedBody, openP, '(', ')')
		argsRaw := rawBody[openP+1 : openP+1+len(argsMasked)]
		parts := splitTopLevel(argsRaw, argsMasked)
		switch method {
		case "ok", "isTrue", "isOk":
			if len(parts) > 0 {
				val, ok := evalJSConst(parts[0].raw)
				if !ok || !val.truthy() {
					return true
				}
			}
		case "isFalse", "isNotOk":
			if len(parts) > 0 {
				val, ok := evalJSConst(parts[0].raw)
				if !ok || val.truthy() {
					return true
				}
			}
		case "equal", "strictEqual", "deepEqual", "deepStrictEqual":
			if len(parts) >= 2 {
				v1, ok1 := evalJSConst(parts[0].raw)
				v2, ok2 := evalJSConst(parts[1].raw)
				if !ok1 || !ok2 || !sameConstValue(v1, v2) {
					return true
				}
			}
		case "notEqual", "notStrictEqual", "notDeepEqual", "notDeepStrictEqual":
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

func jsSkipFunctionSigToBrace(masked string, pos int) int {
	size := len(masked)
	for pos < size && isASCIISpace(masked[pos]) {
		pos++
	}
	if pos < size && masked[pos] == '<' {
		gen := balancedDelim(masked, pos, '<', '>')
		if gen != "" || (pos+1 < size && masked[pos+1] == '>') {
			pos = pos + 1 + len(gen) + 1
			for pos < size && isASCIISpace(masked[pos]) {
				pos++
			}
		}
	}
	if pos >= size || masked[pos] != '(' {
		return -1
	}
	params := balancedDelim(masked, pos, '(', ')')
	if params == "" && (pos+1 >= size || masked[pos+1] != ')') {
		return -1
	}
	pos = pos + 1 + len(params) + 1
	dParen, dBrack := 0, 0
	for pos < size {
		ch := masked[pos]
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
				if ch == ';' {
					return -1
				}
				if ch == '{' {
					inner := Balanced(masked, pos)
					after := pos + 1 + len(inner) + 1
					for after < size && isASCIISpace(masked[after]) {
						after++
					}
					if after < size && masked[after] == '{' {
						pos = after
						continue
					}
					return pos
				}
			}
		}
		pos++
	}
	return -1
}

func jsFindTopArrow(masked string, start int) int {
	size := len(masked)
	dParen, dBrack, dBrace := 0, 0, 0
	for pos := start; pos < size; pos++ {
		ch := masked[pos]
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
		default:
			if dParen == 0 && dBrack == 0 && dBrace == 0 {
				if ch == ';' {
					return -1
				}
				if ch == '=' && pos+1 < size && masked[pos+1] == '>' {
					return pos
				}
			}
		}
	}
	return -1
}

func jsExtractArrowOrFnExpr(jsCode, masked string, start int) (string, string, bool) {
	size := len(masked)
	pos := start
	for pos < size && isASCIISpace(masked[pos]) {
		pos++
	}
	if jsAsyncPrefixRe.MatchString(masked[pos:]) {
		pos += 5
		for pos < size && isASCIISpace(masked[pos]) {
			pos++
		}
	}
	if jsFunctionPrefixRe.MatchString(masked[pos:]) {
		pos += 8
		for pos < size && (isASCIISpace(masked[pos]) || masked[pos] == '*') {
			pos++
		}
		if nameLoc := jsIdentPrefixRe.FindStringIndex(masked[pos:]); nameLoc != nil {
			pos += nameLoc[1]
		}
		brace := jsSkipFunctionSigToBrace(masked, pos)
		if brace < 0 {
			return "", "", false
		}
		bodyMasked := Balanced(masked, brace)
		return jsCode[brace+1 : brace+1+len(bodyMasked)], bodyMasked, true
	}
	arrow := jsFindTopArrow(masked, pos)
	if arrow < 0 {
		return "", "", false
	}
	after := arrow + 2
	for after < size && isASCIISpace(masked[after]) {
		after++
	}
	if after < size && masked[after] == '{' {
		bodyMasked := Balanced(masked, after)
		return jsCode[after+1 : after+1+len(bodyMasked)], bodyMasked, true
	}
	end := jsFindReturnStmtEnd(masked, after)
	return jsCode[after:end], masked[after:end], true
}

func jsHelpers(jsCode, masked string) map[string]rawMaskedPair {
	helpers := make(map[string]rawMaskedPair)
	size := len(masked)
	for _, m := range jsHelperDeclRe.FindAllStringSubmatchIndex(masked, -1) {
		kw := masked[m[2]:m[3]]
		name := masked[m[4]:m[5]]
		if _, exists := helpers[name]; exists {
			continue
		}
		pos := m[1]
		if kw == "function" {
			brace := jsSkipFunctionSigToBrace(masked, pos)
			if brace < 0 {
				continue
			}
			bodyMasked := Balanced(masked, brace)
			helpers[name] = rawMaskedPair{
				raw:    jsCode[brace+1 : brace+1+len(bodyMasked)],
				masked: bodyMasked,
			}
			continue
		}
		dParen, dBrack, dBrace := 0, 0, 0
		eqPos := -1
		for pos < size {
			ch := masked[pos]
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
			default:
				if dParen == 0 && dBrack == 0 && dBrace == 0 {
					switch ch {
					case ';':
						pos = size
					case '=':
						var prev, nxt byte
						if pos > 0 {
							prev = masked[pos-1]
						}
						if pos+1 < size {
							nxt = masked[pos+1]
						}
						if nxt != '=' && nxt != '>' && prev != '=' && prev != '!' && prev != '<' && prev != '>' {
							eqPos = pos
							pos = size
						}
					}
				}
			}
			pos++
		}
		if eqPos < 0 {
			continue
		}
		if bodyRaw, bodyMasked, ok := jsExtractArrowOrFnExpr(jsCode, masked, eqPos+1); ok {
			helpers[name] = rawMaskedPair{raw: bodyRaw, masked: bodyMasked}
		}
	}
	return helpers
}

func jsExtractCaseCallback(jsCode, masked string, openP int) (string, string, bool, bool) {
	callArgsMasked := balancedDelim(masked, openP, '(', ')')
	callArgsRaw := jsCode[openP+1 : openP+1+len(callArgsMasked)]
	args := splitTopLevel(callArgsRaw, callArgsMasked)
	var cbPair *rawMaskedPair
	for i := 1; i < len(args); i++ {
		arg := args[i]
		stripped := strings.TrimLeftFunc(arg.masked, unicode.IsSpace)
		if strings.HasPrefix(stripped, "{") {
			if jsSkipTrueOptRe.MatchString(arg.masked) {
				return "", "", true, false
			}
			continue
		}
		cp := arg
		cbPair = &cp
		break
	}
	if cbPair == nil {
		return "", "", false, false
	}
	if bodyRaw, bodyMasked, ok := jsExtractArrowOrFnExpr(cbPair.raw, cbPair.masked, 0); ok {
		return bodyRaw, bodyMasked, false, false
	}
	if strings.TrimSpace(cbPair.masked) == "" {
		return "", "", false, false
	}
	return cbPair.raw, cbPair.masked, false, true
}

func JSTestCaseBodies(rawText string) []JSTestCase {
	jsCode, masked := jsLex(rawText)
	cases, order := jsTestCasesLexed(jsCode, masked)
	var result []JSTestCase
	for _, name := range order {
		entry := cases[name]
		_, bodyMasked, _, _ := jsExtractCaseCallback(jsCode, masked, entry.openP)
		if bodyMasked != "" {
			result = append(result, JSTestCase{Name: name, Body: bodyMasked})
		}
	}
	return result
}

func jsCanFail(rawBody, maskedBody string, helpers map[string]rawMaskedPair, initial string) bool {
	visited := make(map[string]bool)
	if initial != "" {
		visited[initial] = true
	}
	queue := []rawMaskedPair{{raw: rawBody, masked: maskedBody}}
	for len(queue) > 0 {
		cur := queue[len(queue)-1]
		queue = queue[:len(queue)-1]
		effRaw, effMasked := jsTruncateAtUnconditionalReturn(cur.raw, cur.masked)
		if jsDirectBodyCanFail(effRaw, effMasked) {
			return true
		}
		for _, m := range jsCallRe.FindAllStringSubmatchIndex(effMasked, -1) {
			if m[0] > 0 && effMasked[m[0]-1] == '.' {
				continue
			}
			callee := effMasked[m[2]:m[3]]
			if h, ok := helpers[callee]; ok && !visited[callee] {
				visited[callee] = true
				queue = append(queue, h)
			}
		}
	}
	return false
}

func jsState(text, symbol string, pbt bool) string {
	short := splitLastColonColon(symbol)
	jsCode, masked := jsLex(text)
	helpers := jsHelpers(jsCode, masked)
	cases, _ := jsTestCasesLexed(jsCode, masked)
	var bodyRaw, bodyMasked string
	hasBody := false
	initialSym := ""
	if entry, ok := cases[short]; ok {
		if entry.isSkipped {
			return "skipped"
		}
		cbRaw, cbMasked, optsSkipped, isBareRef := jsExtractCaseCallback(jsCode, masked, entry.openP)
		if optsSkipped {
			return "skipped"
		}
		if strings.TrimSpace(cbMasked) == "" {
			return "stub"
		}
		if isBareRef {
			ref := strings.TrimSpace(cbMasked)
			if h, exists := helpers[ref]; exists {
				bodyRaw, bodyMasked, hasBody = h.raw, h.masked, true
				initialSym = ref
			} else {
				if pbt && !jsPBTRe.MatchString(cbMasked) {
					return "not-property"
				}
				return "ok"
			}
		} else {
			bodyRaw, bodyMasked, hasBody = cbRaw, cbMasked, true
		}
	} else if h, ok := helpers[short]; ok {
		bodyRaw, bodyMasked, hasBody = h.raw, h.masked, true
		initialSym = short
	} else {
		endPos, ok := DeclSymbols(masked)[short]
		if !ok {
			return "missing"
		}
		relBrace := strings.IndexByte(masked[endPos:], '{')
		if relBrace < 0 {
			return "stub"
		}
		brace := endPos + relBrace
		bodyMasked = Balanced(masked, brace)
		bodyRaw = jsCode[brace+1 : brace+1+len(bodyMasked)]
		hasBody = true
	}
	if !hasBody || strings.TrimSpace(bodyMasked) == "" {
		return "stub"
	}
	effRaw, effMasked := jsTruncateAtUnconditionalReturn(bodyRaw, bodyMasked)
	if jsHasUnconditionalSkip(effMasked) {
		return "skipped"
	}
	if pbt && !jsPBTRe.MatchString(effMasked) {
		return "not-property"
	}
	if !jsCanFail(effRaw, effMasked, helpers, initialSym) {
		return "hollow"
	}
	return "ok"
}

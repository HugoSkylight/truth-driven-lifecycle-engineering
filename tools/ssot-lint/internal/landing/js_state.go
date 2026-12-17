package landing

import (
	"regexp"
	"sort"
	"strings"
	"unicode"

	"github.com/HugoSkylight/truth-driven-lifecycle-engineering/tools/ssot-lint/internal/symbols"
)

const jsLandingRulesTemplate = `id: test_call
language: {{LANG}}
rule:
  any:
    - pattern: $FN($NAME, $$$REST)
    - pattern: $FN($NAME)
constraints:
  FN: { regex: "^(?:it|test|describe|xit|xtest|xdescribe)(?:$|\\s*\\.)" }
  NAME: { any: [{ kind: string }, { kind: template_string }] }
---
id: call
language: {{LANG}}
rule:
  kind: call_expression
  all:
    - has: { field: function, pattern: $FN }
    - has: { field: arguments, pattern: $ARGS }
---
id: skip_call
language: {{LANG}}
rule: { pattern: $OBJ.skip($$$ARGS) }
constraints:
  OBJ: { regex: "^(?:this|ctx|context|t|test)$" }
---
id: assert_call
language: {{LANG}}
rule:
  any:
    - pattern: assert($$$ARGS)
    - pattern: assert.$METHOD($$$ARGS)
---
id: skip_opt
language: {{LANG}}
rule:
  kind: pair
  all:
    - has: { field: key, regex: "^skip$" }
    - has: { field: value, kind: "true" }
---
id: func_decl
language: {{LANG}}
rule:
  any: [{ kind: function_declaration }, { kind: generator_function_declaration }]
  all:
    - has: { field: name, pattern: $NAME }
    - has: { field: body, pattern: $BODY }
---
id: var_fn
language: {{LANG}}
rule:
  kind: variable_declarator
  all:
    - has: { field: name, kind: identifier, pattern: $NAME }
    - has:
        field: value
        any: [{ kind: arrow_function }, { kind: function_expression }]
        has: { field: body, pattern: $BODY }
---
id: fn_expr
language: {{LANG}}
rule:
  any: [{ kind: arrow_function }, { kind: function_expression }]
  has: { field: body, pattern: $BODY }
---
id: fallback_decl
language: {{LANG}}
rule:
  any: [{ kind: method_definition }, { kind: class_declaration }]
  all:
    - has: { field: name, pattern: $NAME }
    - has: { field: body, pattern: $BODY }
---
id: ret_stmt
language: {{LANG}}
rule: { kind: return_statement }
---
id: throw_stmt
language: {{LANG}}
rule: { kind: throw_statement }
---
id: branch
language: {{LANG}}
rule:
  any:
    - { kind: if_statement }
    - { kind: else_clause }
    - { kind: for_statement }
    - { kind: for_in_statement }
    - { kind: while_statement }
    - { kind: do_statement }
    - { kind: switch_statement }
    - { kind: try_statement }
    - { kind: catch_clause }
    - { kind: ternary_expression }
---
id: short_circuit
language: {{LANG}}
rule:
  any: [{ pattern: $L && $R }, { pattern: $L || $R }]
---
id: comment
language: {{LANG}}
rule: { kind: comment }`

func buildJSLandingRules(lang string) string {
	return strings.ReplaceAll(jsLandingRulesTemplate, "{{LANG}}", lang)
}

var (
	jsTestingLibThrowRe = regexp.MustCompile(`^(?:get|find)(?:All)?By[A-Z][A-Za-z0-9_$]*$`)
	jsExpectChainRe     = regexp.MustCompile(`^\s*(?:\.\s*(?:resolves|rejects|to|be|been|is|that|which|and|has|have|with|at|of|same|but|does|still|also)\b|\.\s*(not)\b)*\s*\.\s*([A-Za-z_$][\w$]*)\s*$`)
	jsDotNotRe          = regexp.MustCompile(`\.\s*not\b`)
	jsBareIdentRe       = regexp.MustCompile(`^[A-Za-z_$][\p{L}\p{N}_$]*$`)
)

type jsBodySpan struct {
	start, end           int
	innerStart, innerEnd int
	isBlock              bool
}

type jsCaseNode struct {
	name                   string
	start                  int
	isSkipped, optsSkipped bool
	hasCallback, isBareRef bool
	bareRef, rawArg        string
	body                   jsBodySpan
}

type jsCallNode struct {
	start, end     int
	fnStart, fnEnd int
	fnText, args   string
}

type jsAssertNode struct {
	start, end int
	method     string
	args       []string
}

type jsSkipNode struct {
	start, end int
	uncondArg  bool
}

type jsFileModel struct {
	text               string
	cases              []jsCaseNode
	caseByName         map[string]jsCaseNode
	helpers            map[string]jsBodySpan
	fallbackDecl       map[string]jsBodySpan
	fnBodies, branches []byteSpan
	returns, throws    []byteSpan
	comments           []byteSpan
	calls              []jsCallNode
	asserts            []jsAssertNode
	skips              []jsSkipNode
}

func jsParseTestHead(fn string) (isSkipped bool, ok bool) {
	s := strings.TrimSpace(fn)
	pos, size := 0, len(s)
	for pos < size && isASCIIAlpha(rune(s[pos])) {
		pos++
	}
	switch s[:pos] {
	case "it", "test", "describe":
	case "xit", "xtest", "xdescribe":
		isSkipped = true
	default:
		return false, false
	}
	for pos < size {
		for pos < size && isASCIISpace(s[pos]) {
			pos++
		}
		if pos >= size {
			break
		}
		if s[pos] != '.' {
			return false, false
		}
		for pos++; pos < size && isASCIISpace(s[pos]); pos++ {
		}
		mStart := pos
		for pos < size && isASCIIAlpha(rune(s[pos])) {
			pos++
		}
		switch mod := s[mStart:pos]; mod {
		case "skip", "todo":
			isSkipped = true
		case "only", "concurrent", "sequential", "fails":
		case "each", "runIf", "skipIf":
			for pos < size && isASCIISpace(s[pos]) {
				pos++
			}
			if pos < size && s[pos] == '(' {
				inner := balancedDelim(s, pos, '(', ')')
				if inner == "" && (pos+1 >= size || s[pos+1] != ')') {
					return false, false
				}
				pos += len(inner) + 2
			} else if mod == "each" && pos < size && s[pos] == '`' {
				cur := pos + 1
				for cur < size && s[cur] != '`' {
					if s[cur] == '\\' {
						cur++
					}
					cur++
				}
				if cur >= size {
					return false, false
				}
				pos = cur + 1
			} else {
				return false, false
			}
		default:
			return false, false
		}
	}
	return isSkipped, true
}

func jsUnescapeTestName(lit string) (string, bool) {
	if len(lit) < 2 {
		return "", false
	}
	q := lit[0]
	if (q != '\'' && q != '"' && q != '`') || lit[len(lit)-1] != q {
		return "", false
	}
	inner := lit[1 : len(lit)-1]
	if strings.ContainsAny(inner, "\r\n") {
		return "", false
	}
	inner = strings.ReplaceAll(inner, `\`+string(q), string(q))
	inner = strings.ReplaceAll(inner, `\\`, `\`)
	return inner, inner != ""
}

func makeJSBodySpan(body symbols.AstGrepMetaVar) jsBodySpan {
	s, e := body.Range.ByteOffset.Start, body.Range.ByteOffset.End
	isBlock := len(body.Text) >= 2 && body.Text[0] == '{' && body.Text[len(body.Text)-1] == '}'
	if isBlock {
		return jsBodySpan{s, e, s + 1, e - 1, true}
	}
	return jsBodySpan{s, e, s, e, false}
}

func parseJSModel(fileSuffix, lang, text string) (*jsFileModel, error) {
	matches, err := scanLandingAST(fileSuffix, lang, text)
	if err != nil {
		return nil, err
	}
	m := &jsFileModel{
		text:         text,
		caseByName:   make(map[string]jsCaseNode),
		helpers:      make(map[string]jsBodySpan),
		fallbackDecl: make(map[string]jsBodySpan),
	}

	var skipOpts []byteSpan
	fnExprByStart := make(map[int]jsBodySpan)
	var testCalls []symbols.AstGrepMatch

	for _, hit := range matches {
		s, e := hit.Range.ByteOffset.Start, hit.Range.ByteOffset.End
		switch hit.RuleID {
		case "test_call":
			testCalls = append(testCalls, hit)
		case "skip_opt":
			skipOpts = append(skipOpts, byteSpan{s, e})
		case "fn_expr":
			if body := hit.MetaVariables.Single["BODY"]; body.Range.ByteOffset.End > body.Range.ByteOffset.Start {
				fnExprByStart[s] = makeJSBodySpan(body)
				m.fnBodies = append(m.fnBodies, byteSpan{s, e})
			}
		case "func_decl", "var_fn":
			name, body := hit.MetaVariables.Single["NAME"].Text, hit.MetaVariables.Single["BODY"]
			if name != "" && body.Range.ByteOffset.End > body.Range.ByteOffset.Start {
				if _, exists := m.helpers[name]; !exists {
					m.helpers[name] = makeJSBodySpan(body)
				}
				if hit.RuleID == "func_decl" {
					m.fnBodies = append(m.fnBodies, byteSpan{s, e})
				}
			}
		case "fallback_decl":
			name, body := hit.MetaVariables.Single["NAME"].Text, hit.MetaVariables.Single["BODY"]
			if name != "" && body.Range.ByteOffset.End > body.Range.ByteOffset.Start {
				if _, exists := m.fallbackDecl[name]; !exists {
					m.fallbackDecl[name] = makeJSBodySpan(body)
				}
				if !strings.HasPrefix(strings.TrimSpace(hit.Text), "class") {
					m.fnBodies = append(m.fnBodies, byteSpan{s, e})
				}
			}
		case "ret_stmt":
			m.returns = append(m.returns, byteSpan{s, e})
		case "throw_stmt":
			m.throws = append(m.throws, byteSpan{s, e})
		case "branch":
			m.branches = append(m.branches, byteSpan{s, e})
		case "short_circuit":
			if rhs := hit.MetaVariables.Single["R"]; rhs.Range.ByteOffset.End > rhs.Range.ByteOffset.Start {
				m.branches = append(m.branches, byteSpan{rhs.Range.ByteOffset.Start, rhs.Range.ByteOffset.End})
			}
		case "comment":
			m.comments = append(m.comments, byteSpan{s, e})
		case "call":
			fn, args := hit.MetaVariables.Single["FN"], hit.MetaVariables.Single["ARGS"]
			m.calls = append(m.calls, jsCallNode{
				start: s, end: e, fnStart: fn.Range.ByteOffset.Start, fnEnd: fn.Range.ByteOffset.End,
				fnText: fn.Text, args: args.Text,
			})
		case "assert_call":
			method := hit.MetaVariables.Single["METHOD"].Text
			if method == "" {
				method = "ok"
			}
			rawArgs := filterMultiArgs(hit.MetaVariables.Multi["ARGS"])
			argTexts := make([]string, len(rawArgs))
			for i, a := range rawArgs {
				argTexts[i] = a.Text
			}
			m.asserts = append(m.asserts, jsAssertNode{s, e, method, argTexts})
		case "skip_call":
			rawArgs := filterMultiArgs(hit.MetaVariables.Multi["ARGS"])
			uncond := len(rawArgs) == 0
			if !uncond {
				a0 := strings.TrimSpace(rawArgs[0].Text)
				uncond = a0 == "true" || (len(a0) > 0 && (a0[0] == '"' || a0[0] == '\'' || a0[0] == '`'))
			}
			m.skips = append(m.skips, jsSkipNode{s, e, uncond})
		}
	}

	sort.Slice(m.comments, func(i, j int) bool { return m.comments[i].start < m.comments[j].start })
	sort.Slice(m.returns, func(i, j int) bool { return m.returns[i].start < m.returns[j].start })
	sort.Slice(testCalls, func(i, j int) bool { return testCalls[i].Range.ByteOffset.Start < testCalls[j].Range.ByteOffset.Start })

	for _, tc := range testCalls {
		isSkipped, validHead := jsParseTestHead(tc.MetaVariables.Single["FN"].Text)
		if !validHead {
			continue
		}
		name, okName := jsUnescapeTestName(tc.MetaVariables.Single["NAME"].Text)
		if !okName {
			continue
		}
		if _, exists := m.caseByName[name]; exists {
			continue
		}
		node := jsCaseNode{name: name, start: tc.Range.ByteOffset.Start, isSkipped: isSkipped}
		for _, arg := range filterMultiArgs(tc.MetaVariables.Multi["REST"]) {
			if strings.HasPrefix(strings.TrimLeftFunc(arg.Text, unicode.IsSpace), "{") {
				for _, opt := range skipOpts {
					if opt.start >= arg.Range.ByteOffset.Start && opt.end <= arg.Range.ByteOffset.End {
						node.optsSkipped = true
						break
					}
				}
				if node.optsSkipped {
					break
				}
				continue
			}
			node.hasCallback, node.rawArg = true, arg.Text
			if bs, okFn := fnExprByStart[arg.Range.ByteOffset.Start]; okFn {
				node.body = bs
			} else {
				node.isBareRef = true
				node.bareRef = strings.TrimSpace(stripByteSpans(arg.Text, arg.Range.ByteOffset.Start, m.comments))
			}
			break
		}
		m.cases = append(m.cases, node)
		m.caseByName[name] = node
	}
	return m, nil
}

func (m *jsFileModel) isStubBody(body jsBodySpan) bool {
	return body.innerEnd <= body.innerStart ||
		strings.TrimSpace(stripByteSpans(m.text[body.innerStart:body.innerEnd], body.innerStart, m.comments)) == ""
}

func (m *jsFileModel) effectiveEnd(body jsBodySpan) int {
	if !body.isBlock {
		return body.innerEnd
	}
	for _, ret := range m.returns {
		if ret.start < body.innerStart || ret.end > body.innerEnd {
			continue
		}
		if spanContainedIn(m.fnBodies, body.innerStart, body.innerEnd, ret.start, ret.end) ||
			spanContainedIn(m.branches, body.innerStart, body.innerEnd, ret.start, ret.end) {
			continue
		}
		return ret.end
	}
	return body.innerEnd
}

func (m *jsFileModel) hasUnconditionalSkip(body jsBodySpan, effEnd int) bool {
	earliestCondRetEnd := effEnd
	for _, br := range m.branches {
		if br.start < body.innerStart || br.end > effEnd ||
			spanContainedIn(m.fnBodies, body.innerStart, body.innerEnd, br.start, br.end) {
			continue
		}
		for _, ret := range m.returns {
			if ret.start >= br.start && ret.end <= br.end &&
				!spanContainedIn(m.fnBodies, body.innerStart, body.innerEnd, ret.start, ret.end) {
				if br.end < earliestCondRetEnd {
					earliestCondRetEnd = br.end
				}
				break
			}
		}
	}
	for _, sk := range m.skips {
		if !sk.uncondArg || sk.start < body.innerStart || sk.end > effEnd || sk.start >= earliestCondRetEnd {
			continue
		}
		if spanContainedIn(m.fnBodies, body.innerStart, body.innerEnd, sk.start, sk.end) ||
			spanContainedIn(m.branches, body.innerStart, body.innerEnd, sk.start, sk.end) {
			continue
		}
		return true
	}
	return false
}

func (m *jsFileModel) hasPBTInRange(start, end int) bool {
	for _, c := range m.calls {
		if c.start >= start && c.end <= end {
			switch compactSpaces(c.fnText) {
			case "fc.assert", "fc.modelRun", "fc.asyncModelRun":
				return true
			}
		}
	}
	return false
}

func compactSpaces(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for i := range len(s) {
		if !isASCIISpace(s[i]) {
			b.WriteByte(s[i])
		}
	}
	return b.String()
}

func jsExpectCanFail(subVal constVal, matcher, argRaw string, negated bool) bool {
	var always bool
	switch matcher {
	case "toBe", "toEqual", "toStrictEqual", "equal", "eql", "eq":
		rhsVal, okRHS := evalJSConst(argRaw)
		if !okRHS {
			return true
		}
		always = sameConstValue(subVal, rhsVal)
	case "toBeTruthy":
		always = subVal.truthy()
	case "toBeFalsy":
		always = !subVal.truthy()
	case "toBeNull":
		always = subVal.kind == constNone
	case "toBeUndefined":
		always = subVal.kind == constUndef
	case "toBeDefined":
		always = subVal.kind != constUndef
	default:
		return true
	}
	if negated {
		return always
	}
	return !always
}

func jsAssertCanFail(a jsAssertNode) bool {
	switch a.method {
	case "ok", "isTrue", "isOk":
		if len(a.args) == 0 {
			return false
		}
		v, ok := evalJSConst(a.args[0])
		return !ok || !v.truthy()
	case "isFalse", "isNotOk":
		if len(a.args) == 0 {
			return false
		}
		v, ok := evalJSConst(a.args[0])
		return !ok || v.truthy()
	case "equal", "strictEqual", "deepEqual", "deepStrictEqual":
		if len(a.args) < 2 {
			return false
		}
		v1, ok1 := evalJSConst(a.args[0])
		v2, ok2 := evalJSConst(a.args[1])
		return !ok1 || !ok2 || !sameConstValue(v1, v2)
	case "notEqual", "notStrictEqual", "notDeepEqual", "notDeepStrictEqual":
		if len(a.args) < 2 {
			return false
		}
		v1, ok1 := evalJSConst(a.args[0])
		v2, ok2 := evalJSConst(a.args[1])
		return !ok1 || !ok2 || sameConstValue(v1, v2)
	default:
		return true
	}
}

func (m *jsFileModel) directBodyCanFail(start, end int) (bool, []string) {
	for _, th := range m.throws {
		if th.start >= start && th.end <= end {
			return true, nil
		}
	}
	for _, a := range m.asserts {
		if a.start >= start && a.end <= end && jsAssertCanFail(a) {
			return true, nil
		}
	}
	var callees []string
	for _, c := range m.calls {
		if c.start < start || c.end > end {
			continue
		}
		fn := compactSpaces(c.fnText)
		if fn == "fc.assert" || fn == "fc.modelRun" || fn == "fc.asyncModelRun" ||
			fn == "expect.fail" || fn == "expect.unreachable" || strings.EqualFold(fn, "fail") {
			return true, nil
		}
		if fn == "expect" || fn == "expect.soft" || fn == "expect.poll" {
			argRaw := ""
			if len(c.args) >= 2 {
				argRaw = c.args[1 : len(c.args)-1]
			}
			subVal, okSub := evalJSConst(argRaw)
			if !okSub {
				return true, nil
			}
			var outer *jsCallNode
			for i := range m.calls {
				cand := &m.calls[i]
				if cand.start == c.start && cand.fnEnd > c.end && cand.end <= end && (outer == nil || cand.end < outer.end) {
					outer = cand
				}
			}
			if outer == nil {
				continue
			}
			chainRaw := stripByteSpans(m.text[c.end:outer.fnEnd], c.end, m.comments)
			if chain := jsExpectChainRe.FindStringSubmatch(chainRaw); chain != nil {
				mRaw := ""
				if len(outer.args) >= 2 {
					mRaw = outer.args[1 : len(outer.args)-1]
				}
				if jsExpectCanFail(subVal, chain[2], mRaw, jsDotNotRe.MatchString(chainRaw)) {
					return true, nil
				}
			}
			continue
		}
		lastSeg := fn
		if dot := strings.LastIndexByte(lastSeg, '.'); dot >= 0 {
			lastSeg = lastSeg[dot+1:]
		}
		if jsTestingLibThrowRe.MatchString(lastSeg) {
			return true, nil
		}
		lower := strings.ToLower(lastSeg)
		if (strings.HasPrefix(lower, "expect") && len(lower) > 6) ||
			(strings.HasPrefix(lower, "assert") && len(lower) > 6) {
			return true, nil
		}
		bare := c.fnText
		if lt := strings.IndexByte(bare, '<'); lt >= 0 {
			bare = strings.TrimSpace(bare[:lt])
		}
		if jsBareIdentRe.MatchString(bare) {
			callees = append(callees, bare)
		}
	}
	return false, callees
}

func (m *jsFileModel) canFail(startBody jsBodySpan, initial string) bool {
	visited := make(map[string]bool)
	if initial != "" {
		visited[initial] = true
	}
	for queue := []jsBodySpan{startBody}; len(queue) > 0; {
		cur := queue[len(queue)-1]
		queue = queue[:len(queue)-1]
		ok, callees := m.directBodyCanFail(cur.innerStart, m.effectiveEnd(cur))
		if ok {
			return true
		}
		for _, callee := range callees {
			if h, exists := m.helpers[callee]; exists && !visited[callee] {
				visited[callee] = true
				queue = append(queue, h)
			}
		}
	}
	return false
}

func jsStateWithError(fileSuffix, text, symbol string, pbt bool) (string, error) {
	lang := symbols.LangForSuffix(fileSuffix)
	if lang == "" {
		lang = "Tsx"
	}
	model, err := parseJSModel(fileSuffix, lang, text)
	if err != nil {
		return "", err
	}
	short := splitLastColonColon(symbol)
	var body jsBodySpan
	hasBody, initialSym := false, ""

	if c, ok := model.caseByName[short]; ok {
		if c.isSkipped || c.optsSkipped {
			return "skipped", nil
		}
		if !c.hasCallback {
			return "stub", nil
		}
		if c.isBareRef {
			if c.bareRef == "" {
				return "stub", nil
			}
			if h, exists := model.helpers[c.bareRef]; exists {
				body, hasBody, initialSym = h, true, c.bareRef
			} else {
				if pbt && !jsPBTRe.MatchString(stripCode(c.rawArg)) {
					return "not-property", nil
				}
				return "ok", nil
			}
		} else {
			body, hasBody = c.body, true
		}
	} else if h, ok := model.helpers[short]; ok {
		body, hasBody, initialSym = h, true, short
	} else if fb, ok := model.fallbackDecl[short]; ok {
		body, hasBody = fb, true
	} else {
		return "missing", nil
	}

	if !hasBody || model.isStubBody(body) {
		return "stub", nil
	}
	effEnd := model.effectiveEnd(body)
	if model.hasUnconditionalSkip(body, effEnd) {
		return "skipped", nil
	}
	if pbt && !model.hasPBTInRange(body.innerStart, effEnd) {
		return "not-property", nil
	}
	if !model.canFail(body, initialSym) {
		return "hollow", nil
	}
	return "ok", nil
}

func jsTestCaseBodiesForSuffix(fileSuffix, rawText string) ([]JSTestCase, error) {
	text := normalizeLandingText(rawText)
	lang := symbols.LangForSuffix(fileSuffix)
	if lang == "" {
		lang = "Tsx"
	}
	model, err := parseJSModel(fileSuffix, lang, text)
	if err != nil {
		return nil, err
	}
	var result []JSTestCase
	for _, c := range model.cases {
		if c.optsSkipped || !c.hasCallback {
			continue
		}
		rawBody := ""
		if c.isBareRef {
			rawBody = c.rawArg
		} else if c.body.innerEnd > c.body.innerStart {
			rawBody = text[c.body.innerStart:c.body.innerEnd]
		}
		if rawBody != "" {
			if masked := stripCode(rawBody); masked != "" {
				result = append(result, JSTestCase{Name: c.name, Body: masked})
			}
		}
	}
	return result, nil
}

func JSTestCaseBodies(rawText string) []JSTestCase {
	out, _ := jsTestCaseBodiesForSuffix(".tsx", rawText)
	return out
}

func extractJSTestSymbolsWithError(fileSuffix, text string) ([]string, error) {
	cases, err := jsTestCaseBodiesForSuffix(fileSuffix, text)
	if err != nil {
		return nil, err
	}
	out := make([]string, 0, len(cases))
	for _, c := range cases {
		out = append(out, c.Name)
	}
	return out, nil
}

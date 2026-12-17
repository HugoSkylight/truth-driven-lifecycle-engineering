package landing

import (
	"sort"
	"strings"

	"github.com/HugoSkylight/truth-driven-lifecycle-engineering/tools/ssot-lint/internal/symbols"
)

const pyLandingRules = `id: class_def
language: Python
rule:
  kind: class_definition
  all:
    - has: { field: name, pattern: $NAME }
    - has: { field: body, pattern: $BODY }
---
id: class_bases
language: Python
rule:
  kind: class_definition
  has: { field: superclasses, pattern: $BASES }
---
id: func_def
language: Python
rule:
  kind: function_definition
  all:
    - has: { field: name, pattern: $NAME }
    - has: { field: parameters, pattern: $PARAMS }
    - has: { field: body, pattern: $BODY }
---
id: decorated
language: Python
rule: { kind: decorated_definition }
---
id: decorator
language: Python
rule: { kind: decorator }
---
id: assert_stmt
language: Python
rule:
  any: [{ pattern: "assert $TEST, $MSG" }, { pattern: "assert $TEST" }]
---
id: tuple_expr
language: Python
rule: { kind: tuple }
---
id: bool_or
language: Python
rule: { pattern: "$A or $B" }
---
id: raise_stmt
language: Python
rule:
  any:
    - { pattern: "raise $EXC from $CAUSE" }
    - { pattern: "raise $EXC" }
    - { kind: raise_statement }
---
id: return_stmt
language: Python
rule: { kind: return_statement }
---
id: pass_stmt
language: Python
rule: { kind: pass_statement }
---
id: str_expr_stmt
language: Python
rule:
  kind: expression_statement
  has: { any: [{ kind: string }, { kind: concatenated_string }] }
---
id: ellipsis_stmt
language: Python
rule:
  kind: expression_statement
  has: { kind: ellipsis }
---
id: assign_pytestmark
language: Python
rule:
  kind: assignment
  all:
    - has: { field: left, regex: "\\bpytestmark\\b" }
    - has: { field: right, pattern: $VAL }
---
id: call
language: Python
rule:
  any:
    - pattern: $FN($$$ARGS)
    - kind: call
      all:
        - has: { field: function, pattern: $FN }
        - has: { field: arguments, kind: generator_expression }
---
id: branch
language: Python
rule:
  any:
    - { kind: if_statement }
    - { kind: for_statement }
    - { kind: while_statement }
    - { kind: try_statement }
    - { kind: with_statement }
    - { kind: match_statement }
    - { kind: lambda }
---
id: comment
language: Python
rule: { kind: comment }`

type pyArgItem struct {
	name, value string
	span        byteSpan
}

type pyCallNode struct {
	start, end int
	fnText     string
	pos, kw    []pyArgItem
}

type pyAssertNode struct {
	start, end int
	testText   string
	testSpan   byteSpan
}

type pyRaiseNode struct {
	start, end int
	excText    string
}

type pyBoolOrNode struct {
	aText, bText string
	aSpan, bSpan byteSpan
}

type pyDefNode struct {
	isClass            bool
	name               string
	start, end         int
	defStart           int
	bodyStart, bodyEnd int
	decorators, bases  []string
	parent             *pyDefNode
	children           []*pyDefNode
}

type pyFileModel struct {
	text              string
	defs, topDefs     []*pyDefNode
	moduleHasSkip     bool
	syntaxInvalid     bool
	asserts           []pyAssertNode
	raises            []pyRaiseNode
	calls             []pyCallNode
	branches, returns []byteSpan
	stubSpans         []byteSpan
	tupleSpans        map[byteSpan]bool
	boolOrBySpan      map[byteSpan]pyBoolOrNode
}

func pyHasTopLevelAssignEq(item string) bool {
	dParen, dBrack, dBrace := 0, 0, 0
	for i, size := 0, len(item); i < size; i++ {
		if end := skipPyString(item, i); end > i {
			i = end - 1
			continue
		}
		switch item[i] {
		case '#':
			for i < size && item[i] != '\n' {
				i++
			}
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
		case '=':
			if dParen == 0 && dBrack == 0 && dBrace == 0 {
				var prev, nxt byte
				if i > 0 {
					prev = item[i-1]
				}
				if i+1 < size {
					nxt = item[i+1]
				}
				if nxt != '=' && prev != '=' && prev != '!' && prev != '<' && prev != '>' && prev != ':' {
					return true
				}
			}
		}
	}
	return false
}

func pyValidateParams(params string) bool {
	if len(params) < 2 || params[0] != '(' || params[len(params)-1] != ')' {
		return false
	}
	seenDefault, kwOnly, seenKwargs := false, false, false
	for _, raw := range splitCommaArgs(params[1:len(params)-1], true) {
		item := strings.TrimSpace(raw)
		if item == "" || item == "/" {
			continue
		}
		if seenKwargs {
			return false
		}
		if strings.HasPrefix(item, "**") {
			seenKwargs = true
		} else if strings.HasPrefix(item, "*") {
			kwOnly, seenDefault = true, false
		} else if pyHasTopLevelAssignEq(item) {
			seenDefault = true
		} else if !kwOnly && seenDefault {
			return false
		}
	}
	return true
}

func pyParseArgItem(text string, span byteSpan) (pyArgItem, bool) {
	trimmed := strings.TrimSpace(text)
	if trimmed == "" || strings.HasPrefix(trimmed, "*") {
		return pyArgItem{value: trimmed, span: span}, false
	}
	i := 0
	for i < len(trimmed) && (isASCIIAlpha(rune(trimmed[i])) || trimmed[i] == '_' || (i > 0 && trimmed[i] >= '0' && trimmed[i] <= '9')) {
		i++
	}
	if i > 0 {
		j := i
		for j < len(trimmed) && isASCIISpace(trimmed[j]) {
			j++
		}
		if j < len(trimmed) && trimmed[j] == '=' && (j+1 >= len(trimmed) || trimmed[j+1] != '=') {
			val := strings.TrimSpace(trimmed[j+1:])
			off := strings.Index(text, trimmed) + j + 1
			for off < len(text) && isASCIISpace(text[off]) {
				off++
			}
			return pyArgItem{trimmed[:i], val, byteSpan{span.start + off, span.start + off + len(val)}}, true
		}
	}
	return pyArgItem{value: trimmed, span: span}, false
}

func pyDottedParts(expr string) []string {
	s := strings.TrimSpace(expr)
	if idx := strings.IndexAny(s, "(["); idx >= 0 {
		s = strings.TrimSpace(s[:idx])
	}
	if s == "" {
		return nil
	}
	raw := strings.Split(s, ".")
	out := make([]string, 0, len(raw))
	for _, p := range raw {
		if p = strings.TrimSpace(p); p == "" {
			return nil
		}
		out = append(out, p)
	}
	return out
}

func pyIsSkipMarkText(expr string) bool {
	s := strings.TrimSpace(expr)
	parts := pyDottedParts(s)
	switch len(parts) {
	case 1:
		if parts[0] == "skip" {
			return true
		}
	case 2:
		if (parts[0] == "mark" || parts[0] == "unittest") && parts[1] == "skip" {
			return true
		}
	case 3:
		if parts[0] == "pytest" && parts[1] == "mark" && parts[2] == "skip" {
			return true
		}
	}
	isXfail := (len(parts) == 1 && parts[0] == "xfail") ||
		(len(parts) == 2 && parts[0] == "mark" && parts[1] == "xfail") ||
		(len(parts) == 3 && parts[0] == "pytest" && parts[1] == "mark" && parts[2] == "xfail")
	if !isXfail {
		return false
	}
	openP := strings.IndexByte(s, '(')
	if openP < 0 {
		return false
	}
	inner := balancedDelim(s, openP, '(', ')')
	if inner == "" && (openP+1 >= len(s) || s[openP+1] != ')') {
		return false
	}
	var posArgs []string
	var runVal, condVal string
	hasRun, hasCondKW := false, false
	for _, raw := range splitCommaArgs(inner, true) {
		item, isKW := pyParseArgItem(raw, byteSpan{})
		if isKW {
			if item.name == "run" && !hasRun {
				runVal, hasRun = item.value, true
			} else if item.name == "condition" && !hasCondKW {
				condVal, hasCondKW = item.value, true
			}
		} else if item.value != "" {
			posArgs = append(posArgs, item.value)
		}
	}
	if !hasRun {
		return false
	}
	if vRun, ok := evalPyConst(runVal); !ok || vRun.truthy() {
		return false
	}
	cond := condVal
	if len(posArgs) > 0 {
		cond = posArgs[0]
	}
	if cond == "" {
		return true
	}
	vCond, ok := evalPyConst(cond)
	return ok && vCond.truthy()
}

func parsePythonModel(text string) (*pyFileModel, error) {
	matches, err := scanLandingAST(".py", "Python", text)
	if err != nil {
		return nil, err
	}
	m := &pyFileModel{
		text:         text,
		tupleSpans:   make(map[byteSpan]bool),
		boolOrBySpan: make(map[byteSpan]pyBoolOrNode),
	}

	var decoratedSpans []byteSpan
	var decorators, pytestMarks []symbols.AstGrepMatch
	basesByStart := make(map[int]string)

	for _, hit := range matches {
		s, e := hit.Range.ByteOffset.Start, hit.Range.ByteOffset.End
		switch hit.RuleID {
		case "func_def", "class_def":
			isClass := hit.RuleID == "class_def"
			if !isClass && !pyValidateParams(hit.MetaVariables.Single["PARAMS"].Text) {
				m.syntaxInvalid = true
				return m, nil
			}
			name, body := hit.MetaVariables.Single["NAME"].Text, hit.MetaVariables.Single["BODY"]
			if name != "" && body.Range.ByteOffset.End > body.Range.ByteOffset.Start {
				m.defs = append(m.defs, &pyDefNode{
					isClass: isClass, name: name, start: s, end: e, defStart: s,
					bodyStart: body.Range.ByteOffset.Start, bodyEnd: body.Range.ByteOffset.End,
				})
			}
		case "class_bases":
			basesByStart[s] = hit.MetaVariables.Single["BASES"].Text
		case "decorated":
			decoratedSpans = append(decoratedSpans, byteSpan{s, e})
		case "decorator":
			decorators = append(decorators, hit)
		case "assign_pytestmark":
			pytestMarks = append(pytestMarks, hit)
		case "assert_stmt":
			t := hit.MetaVariables.Single["TEST"]
			m.asserts = append(m.asserts, pyAssertNode{s, e, t.Text, byteSpan{t.Range.ByteOffset.Start, t.Range.ByteOffset.End}})
		case "tuple_expr":
			m.tupleSpans[byteSpan{s, e}] = true
		case "bool_or":
			a, b := hit.MetaVariables.Single["A"], hit.MetaVariables.Single["B"]
			m.boolOrBySpan[byteSpan{s, e}] = pyBoolOrNode{
				a.Text, b.Text,
				byteSpan{a.Range.ByteOffset.Start, a.Range.ByteOffset.End},
				byteSpan{b.Range.ByteOffset.Start, b.Range.ByteOffset.End},
			}
		case "raise_stmt":
			m.raises = append(m.raises, pyRaiseNode{s, e, hit.MetaVariables.Single["EXC"].Text})
		case "return_stmt":
			m.returns = append(m.returns, byteSpan{s, e})
		case "branch":
			m.branches = append(m.branches, byteSpan{s, e})
		case "pass_stmt", "str_expr_stmt", "ellipsis_stmt", "comment":
			m.stubSpans = append(m.stubSpans, byteSpan{s, e})
		case "call":
			var posArgs, kwArgs []pyArgItem
			for _, a := range filterMultiArgs(hit.MetaVariables.Multi["ARGS"]) {
				item, isKW := pyParseArgItem(a.Text, byteSpan{a.Range.ByteOffset.Start, a.Range.ByteOffset.End})
				if isKW {
					kwArgs = append(kwArgs, item)
				} else {
					posArgs = append(posArgs, item)
				}
			}
			m.calls = append(m.calls, pyCallNode{s, e, hit.MetaVariables.Single["FN"].Text, posArgs, kwArgs})
		}
	}

	sort.Slice(m.defs, func(i, j int) bool { return m.defs[i].defStart < m.defs[j].defStart })
	sort.Slice(decorators, func(i, j int) bool {
		return decorators[i].Range.ByteOffset.Start < decorators[j].Range.ByteOffset.Start
	})
	sort.Slice(m.stubSpans, func(i, j int) bool { return m.stubSpans[i].start < m.stubSpans[j].start })

	for _, d := range m.defs {
		for _, ds := range decoratedSpans {
			if ds.start <= d.defStart && ds.end == d.end && ds.start < d.start {
				d.start = ds.start
			}
		}
		if d.start < d.defStart {
			for _, dec := range decorators {
				if dec.Range.ByteOffset.Start >= d.start && dec.Range.ByteOffset.End <= d.defStart {
					d.decorators = append(d.decorators, strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(dec.Text), "@")))
				}
			}
		}
		if rawBases := basesByStart[d.defStart]; d.isClass && len(rawBases) >= 2 && rawBases[0] == '(' && rawBases[len(rawBases)-1] == ')' {
			for _, b := range splitCommaArgs(rawBases[1:len(rawBases)-1], true) {
				if trimmed := strings.TrimSpace(b); trimmed != "" {
					d.bases = append(d.bases, trimmed)
				}
			}
		}
	}

	for _, d := range m.defs {
		var parent *pyDefNode
		for _, cand := range m.defs {
			if cand != d && d.start >= cand.bodyStart && d.end <= cand.bodyEnd &&
				(parent == nil || cand.bodyEnd-cand.bodyStart < parent.bodyEnd-parent.bodyStart) {
				parent = cand
			}
		}
		d.parent = parent
		if parent == nil {
			m.topDefs = append(m.topDefs, d)
		} else {
			parent.children = append(parent.children, d)
		}
	}

	for _, pm := range pytestMarks {
		inDef := false
		for _, d := range m.topDefs {
			if pm.Range.ByteOffset.Start >= d.start && pm.Range.ByteOffset.End <= d.end {
				inDef = true
				break
			}
		}
		if inDef {
			continue
		}
		val := strings.TrimSpace(pm.MetaVariables.Single["VAL"].Text)
		if (strings.HasPrefix(val, "[") && strings.HasSuffix(val, "]")) ||
			(strings.HasPrefix(val, "(") && strings.HasSuffix(val, ")")) {
			for _, item := range splitCommaArgs(val[1:len(val)-1], true) {
				if pyIsSkipMarkText(item) {
					m.moduleHasSkip = true
					break
				}
			}
		} else if pyIsSkipMarkText(val) {
			m.moduleHasSkip = true
		}
	}
	return m, nil
}

func (m *pyFileModel) isAlwaysTrue(exprText string, span byteSpan) bool {
	if m.tupleSpans[span] {
		return strings.TrimSpace(exprText) != "()"
	}
	if bo, ok := m.boolOrBySpan[span]; ok && (m.isAlwaysTrue(bo.aText, bo.aSpan) || m.isAlwaysTrue(bo.bText, bo.bSpan)) {
		return true
	}
	v, ok := evalPyConst(exprText)
	return ok && v.truthy()
}

func pyDefHasSkipDecorator(d *pyDefNode) bool {
	for _, dec := range d.decorators {
		if pyIsSkipMarkText(dec) {
			return true
		}
	}
	return false
}

func (m *pyFileModel) isStubDef(d *pyDefNode) bool {
	if d.bodyEnd <= d.bodyStart {
		return true
	}
	clean := stripByteSpans(m.text[d.bodyStart:d.bodyEnd], d.bodyStart, m.stubSpans)
	for i := range len(clean) {
		if ch := clean[i]; !isASCIISpace(ch) && ch != ';' && ch != '\\' {
			return false
		}
	}
	return true
}

func (m *pyFileModel) insideChildDef(d *pyDefNode, start, end int) bool {
	for _, ch := range d.children {
		if start >= ch.start && end <= ch.end {
			return true
		}
	}
	return false
}

func (m *pyFileModel) hasUnconditionalSkip(d *pyDefNode) bool {
	if pyDefHasSkipDecorator(d) {
		return true
	}
	if d.isClass {
		var testMethods []*pyDefNode
		for _, ch := range d.children {
			if !ch.isClass && strings.HasPrefix(ch.name, "test") {
				testMethods = append(testMethods, ch)
			}
		}
		if len(testMethods) == 0 {
			return false
		}
		for _, tm := range testMethods {
			if !m.hasUnconditionalSkip(tm) {
				return false
			}
		}
		return true
	}
	cutoff := d.bodyEnd
	for _, br := range m.branches {
		if br.start < d.bodyStart || br.end > d.bodyEnd || m.insideChildDef(d, br.start, br.end) {
			continue
		}
		for _, ret := range m.returns {
			if ret.start >= br.start && ret.end <= br.end && !m.insideChildDef(d, ret.start, ret.end) {
				if br.start < cutoff {
					cutoff = br.start
				}
				break
			}
		}
	}
	for _, c := range m.calls {
		if c.start < d.bodyStart || c.end > cutoff ||
			m.insideChildDef(d, c.start, c.end) || spanContainedIn(m.branches, d.bodyStart, d.bodyEnd, c.start, c.end) {
			continue
		}
		parts := pyDottedParts(c.fnText)
		if (len(parts) == 2 && parts[0] == "pytest" && parts[1] == "skip") ||
			(len(parts) > 0 && parts[len(parts)-1] == "skipTest") {
			return true
		}
	}
	for _, r := range m.raises {
		if r.start < d.bodyStart || r.end > cutoff ||
			m.insideChildDef(d, r.start, r.end) || spanContainedIn(m.branches, d.bodyStart, d.bodyEnd, r.start, r.end) {
			continue
		}
		if parts := pyDottedParts(r.excText); len(parts) > 0 && parts[len(parts)-1] == "SkipTest" {
			return true
		}
	}
	return false
}

func (m *pyFileModel) findNodeWithAncestors(symbol string) (*pyDefNode, []*pyDefNode) {
	parts := strings.Split(symbol, ".")
	curList := m.topDefs
	var cur *pyDefNode
	var ancestors []*pyDefNode
	found := true
	for _, part := range parts {
		var matched *pyDefNode
		for _, cand := range curList {
			if cand.name == part {
				matched = cand
				break
			}
		}
		if matched == nil {
			found = false
			break
		}
		if cur != nil {
			ancestors = append(ancestors, cur)
		}
		cur, curList = matched, matched.children
	}
	if found && cur != nil {
		return cur, ancestors
	}
	if strings.Contains(symbol, ".") {
		return nil, nil
	}
	var matches []*pyDefNode
	for _, d := range m.defs {
		if d.name == symbol {
			matches = append(matches, d)
		}
	}
	if len(matches) != 1 {
		return nil, nil
	}
	var chain []*pyDefNode
	for p := matches[0].parent; p != nil; p = p.parent {
		chain = append(chain, p)
	}
	for i, j := 0, len(chain)-1; i < j; i, j = i+1, j-1 {
		chain[i], chain[j] = chain[j], chain[i]
	}
	return matches[0], chain
}

func (m *pyFileModel) pyCallCanFail(c pyCallNode) bool {
	parts := pyDottedParts(c.fnText)
	if len(parts) == 0 {
		return false
	}
	name := strings.ToLower(parts[len(parts)-1])
	if name == "check_call" || name == "check_output" {
		return true
	}
	if name == "run" {
		for _, kw := range c.kw {
			if kw.name == "check" {
				v, ok := evalPyConst(kw.value)
				return ok && v.truthy()
			}
		}
	}
	if !strings.HasPrefix(name, "assert") && !strings.HasPrefix(name, "fail") && !strings.HasPrefix(name, "expect") && !strings.HasPrefix(name, "raises") {
		return false
	}
	firstOrExpr := func() *pyArgItem {
		if len(c.pos) > 0 {
			return &c.pos[0]
		}
		for i := range c.kw {
			if c.kw[i].name == "expr" {
				return &c.kw[i]
			}
		}
		return nil
	}
	switch name {
	case "asserttrue", "assert_":
		arg := firstOrExpr()
		return arg == nil || !m.isAlwaysTrue(arg.value, arg.span)
	case "assertfalse":
		arg := firstOrExpr()
		if arg == nil {
			return true
		}
		v, ok := evalPyConst(arg.value)
		return !ok || v.truthy()
	case "assertisnone", "assertisnotnone":
		if len(c.pos) == 0 {
			return true
		}
		v, ok := evalPyConst(c.pos[0].value)
		if name == "assertisnone" {
			return !ok || v.kind != constNone
		}
		return !ok || v.kind == constNone
	}
	cmpOps := map[string]string{
		"assertequal": "==", "assertequals": "==",
		"assertnotequal": "!=", "assertnotequals": "!=",
		"assertis": "is", "assertisnot": "is not",
		"assertin": "in", "assertnotin": "not in",
	}
	if op := cmpOps[name]; op != "" && len(c.pos) >= 2 {
		v1, ok1 := evalPyConst(c.pos[0].value)
		v2, ok2 := evalPyConst(c.pos[1].value)
		if ok1 && ok2 {
			if res, okCmp := pyConstCompare(op, v1, v2); okCmp && res {
				return false
			}
		}
	}
	return true
}

func (m *pyFileModel) nodeCanFail(node *pyDefNode, ancestors []*pyDefNode) bool {
	topFuncs := make(map[string]*pyDefNode)
	topClasses := make(map[string]*pyDefNode)
	classMethods := make(map[string]map[string]*pyDefNode)
	for _, d := range m.topDefs {
		if !d.isClass {
			topFuncs[d.name] = d
		} else {
			if _, exists := topClasses[d.name]; !exists {
				topClasses[d.name] = d
			}
			methods := make(map[string]*pyDefNode)
			for _, ch := range d.children {
				if !ch.isClass {
					methods[ch.name] = ch
				}
			}
			classMethods[d.name] = methods
		}
	}

	var enclosingCls *pyDefNode
	for i := len(ancestors) - 1; i >= 0; i-- {
		if ancestors[i].isClass {
			enclosingCls = ancestors[i]
			break
		}
	}
	if enclosingCls == nil && node.isClass {
		enclosingCls = node
	}

	type workItem struct {
		fn, cls *pyDefNode
	}
	visited := make(map[*pyDefNode]bool)
	for queue := []workItem{{node, enclosingCls}}; len(queue) > 0; {
		item := queue[len(queue)-1]
		queue = queue[:len(queue)-1]
		if visited[item.fn] {
			continue
		}
		visited[item.fn] = true

		curMethods := make(map[string]*pyDefNode)
		if item.cls != nil {
			for _, ch := range item.cls.children {
				if !ch.isClass {
					curMethods[ch.name] = ch
				}
			}
		}
		var skippedChildren []byteSpan
		if item.fn.isClass {
			for _, ch := range item.fn.children {
				if !ch.isClass && m.hasUnconditionalSkip(ch) {
					skippedChildren = append(skippedChildren, byteSpan{ch.start, ch.end})
				}
			}
		}
		inSkipped := func(start, end int) bool {
			return spanContainedIn(skippedChildren, item.fn.start, item.fn.end, start, end)
		}

		for _, a := range m.asserts {
			if a.start >= item.fn.start && a.end <= item.fn.end && !inSkipped(a.start, a.end) && !m.isAlwaysTrue(a.testText, a.testSpan) {
				return true
			}
		}
		for _, r := range m.raises {
			if r.start >= item.fn.start && r.end <= item.fn.end && !inSkipped(r.start, r.end) {
				if parts := pyDottedParts(r.excText); len(parts) == 0 || parts[len(parts)-1] != "SkipTest" {
					return true
				}
			}
		}
		for _, c := range m.calls {
			if c.start < item.fn.start || c.end > item.fn.end || inSkipped(c.start, c.end) {
				continue
			}
			if m.pyCallCanFail(c) {
				return true
			}
			parts := pyDottedParts(c.fnText)
			var helper, nextCls *pyDefNode
			if len(parts) == 1 {
				helper = topFuncs[parts[0]]
			} else if len(parts) == 2 {
				if parts[0] == "self" || parts[0] == "cls" {
					helper, nextCls = curMethods[parts[1]], item.cls
				} else if ms := classMethods[parts[0]]; ms != nil {
					helper, nextCls = ms[parts[1]], topClasses[parts[0]]
				}
			}
			if helper != nil && !visited[helper] && !m.hasUnconditionalSkip(helper) {
				queue = append(queue, workItem{helper, nextCls})
			}
		}
	}
	return false
}

func pythonStateWithError(text, symbol string, pbt bool) (string, error) {
	mod, err := parsePythonModel(text)
	if err != nil {
		return "", err
	}
	if mod == nil || mod.syntaxInvalid {
		return "missing", nil
	}
	node, ancestors := mod.findNodeWithAncestors(symbol)
	if node == nil {
		return "missing", nil
	}
	if mod.moduleHasSkip || pyDefHasSkipDecorator(node) {
		return "skipped", nil
	}
	for _, anc := range ancestors {
		if pyDefHasSkipDecorator(anc) {
			return "skipped", nil
		}
	}
	if mod.isStubDef(node) {
		return "stub", nil
	}
	if mod.hasUnconditionalSkip(node) {
		return "skipped", nil
	}
	if pbt {
		hasPBT := false
		for _, dec := range node.decorators {
			if parts := pyDottedParts(dec); len(parts) > 0 && parts[len(parts)-1] == "given" {
				hasPBT = true
				break
			}
		}
		if !hasPBT && node.isClass {
			for _, base := range node.bases {
				if parts := pyDottedParts(base); len(parts) > 0 && parts[len(parts)-1] == "RuleBasedStateMachine" {
					hasPBT = true
					break
				}
			}
		}
		if !hasPBT {
			return "not-property", nil
		}
	}
	if !mod.nodeCanFail(node, ancestors) {
		return "hollow", nil
	}
	return "ok", nil
}

func extractPythonTestSymbolsWithError(text string) ([]string, error) {
	mod, err := parsePythonModel(text)
	if err != nil {
		return nil, err
	}
	if mod == nil || mod.syntaxInvalid {
		return nil, nil
	}
	type rawSym struct{ name, cls string }
	var rawSyms []rawSym
	counts := make(map[string]int)
	for _, d := range mod.topDefs {
		if !d.isClass {
			if strings.HasPrefix(d.name, "test_") {
				rawSyms = append(rawSyms, rawSym{name: d.name})
				counts[d.name]++
			}
		} else {
			for _, ch := range d.children {
				if !ch.isClass && strings.HasPrefix(ch.name, "test_") {
					rawSyms = append(rawSyms, rawSym{name: ch.name, cls: d.name})
					counts[ch.name]++
				}
			}
		}
	}
	out := make([]string, 0, len(rawSyms))
	for _, r := range rawSyms {
		if r.cls != "" && counts[r.name] > 1 {
			out = append(out, r.cls+"."+r.name)
		} else {
			out = append(out, r.name)
		}
	}
	return out, nil
}

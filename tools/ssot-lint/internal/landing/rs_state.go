package landing

import (
	"regexp"
	"sort"
	"strings"

	"github.com/HugoSkylight/truth-driven-lifecycle-engineering/tools/ssot-lint/internal/symbols"
)

const rsLandingRules = `id: fn_item
language: Rust
rule:
  kind: function_item
  all:
    - has: { field: name, pattern: $NAME }
    - has: { field: body, pattern: $BODY }
---
id: fn_ret
language: Rust
rule:
  kind: function_item
  has: { field: return_type, pattern: $RET }
---
id: attr
language: Rust
rule: { kind: attribute_item }
---
id: macro
language: Rust
rule:
  kind: macro_invocation
  all:
    - has: { field: macro, pattern: $M }
    - has: { kind: token_tree, pattern: $TT }
---
id: try_expr
language: Rust
rule: { kind: try_expression }
---
id: method_call
language: Rust
rule:
  kind: call_expression
  has:
    field: function
    kind: field_expression
    has: { field: field, pattern: $METHOD }
---
id: fn_call
language: Rust
rule:
  kind: call_expression
  has: { field: function, pattern: $FN, not: { kind: field_expression } }
---
id: comment
language: Rust
rule:
  any: [{ kind: line_comment }, { kind: block_comment }]`

var (
	rsShouldPanicRe = regexp.MustCompile(`^\s*should_panic\b`)
	rsIgnoreAttrRe  = regexp.MustCompile(`^\s*ignore\b`)
	rsTestAttrRe    = regexp.MustCompile(`(?:^|::)test\b`)
	rsAssertMacroRe = regexp.MustCompile(`^(?:debug_|prop_)?assert\w*$`)
	rsProptestFnRe  = regexp.MustCompile(`\bfn\s+([A-Za-z_][\p{L}\p{N}_]*)`)
)

type rsFuncNode struct {
	name               string
	fnStart, fnEnd     int
	bodyStart, bodyEnd int
	attrs              []string
	hasResult          bool
	isStub             bool
	directOK           bool
	callees            []string
}

type rsFileModel struct {
	funcs  []*rsFuncNode
	byName map[string]*rsFuncNode
	hasPBT bool
}

func rsLastPathSeg(raw string) string {
	s := strings.TrimSpace(raw)
	if idx := strings.Index(s, "::<"); idx >= 0 {
		s = strings.TrimSpace(s[:idx])
	}
	if idx := strings.LastIndex(s, "::"); idx >= 0 {
		s = strings.TrimSpace(s[idx+2:])
	}
	return s
}

func rsCollectPrecedingAttrs(text string, fnStart int, attrs []symbols.AstGrepMatch, comments []byteSpan) []string {
	pos := fnStart
	skipGap := func() {
		for {
			for pos > 0 && isASCIISpace(text[pos-1]) {
				pos--
			}
			moved := false
			for i := len(comments) - 1; i >= 0; i-- {
				if comments[i].end == pos {
					pos = comments[i].start
					moved = true
					break
				}
			}
			if !moved {
				return
			}
		}
	}
	var out []string
	for {
		skipGap()
		found := -1
		for i := len(attrs) - 1; i >= 0; i-- {
			if attrs[i].Range.ByteOffset.End == pos {
				found = i
				break
			}
		}
		if found < 0 {
			break
		}
		if raw := attrs[found].Text; strings.HasPrefix(raw, "#[") && strings.HasSuffix(raw, "]") {
			out = append(out, strings.TrimSpace(raw[2:len(raw)-1]))
		}
		pos = attrs[found].Range.ByteOffset.Start
	}
	for i, j := 0, len(out)-1; i < j; i, j = i+1, j-1 {
		out[i], out[j] = out[j], out[i]
	}
	return out
}

func rsAssertMacroCanFail(macroName, tokenTree string) bool {
	if len(tokenTree) < 2 {
		return true
	}
	parts := splitCommaArgs(tokenTree[1:len(tokenTree)-1], false)
	switch macroName {
	case "assert", "debug_assert", "prop_assert":
		if len(parts) == 0 {
			return false
		}
		val, ok := evalJSConst(parts[0])
		return !ok || !val.truthy()
	case "assert_eq", "debug_assert_eq", "prop_assert_eq":
		if len(parts) < 2 {
			return false
		}
		v1, ok1 := evalJSConst(parts[0])
		v2, ok2 := evalJSConst(parts[1])
		return !ok1 || !ok2 || !sameConstValue(v1, v2)
	case "assert_ne", "debug_assert_ne", "prop_assert_ne":
		if len(parts) < 2 {
			return false
		}
		v1, ok1 := evalJSConst(parts[0])
		v2, ok2 := evalJSConst(parts[1])
		return !ok1 || !ok2 || sameConstValue(v1, v2)
	default:
		return true
	}
}

// rsSanitizeProptestBody rewrites proptest! strategy parameter lists (`fn x(v in 0..10)`)
// into valid Rust `fn x()` inside a synthetic module so tree-sitter Rust parses all inner fns.
func rsSanitizeProptestBody(rawTT string, ttStart int, comments []byteSpan) string {
	if len(rawTT) < 2 || rawTT[0] != '{' || rawTT[len(rawTT)-1] != '}' {
		return ""
	}
	inner := stripByteSpans(rawTT[1:len(rawTT)-1], ttStart+1, comments)
	var b strings.Builder
	b.Grow(len(inner) + 32)
	b.WriteString("mod __proptest__ {\n")
	for pos, depth, size := 0, 0, len(inner); pos < size; {
		ch := inner[pos]
		if ch == '"' {
			start := pos
			for pos++; pos < size && inner[pos] != '"'; pos++ {
				if inner[pos] == '\\' {
					pos++
				}
			}
			if pos < size {
				pos++
			}
			b.WriteString(inner[start:pos])
			continue
		}
		if depth == 0 && ch == 'f' && strings.HasPrefix(inner[pos:], "fn") &&
			(pos == 0 || (!isASCIIAlpha(rune(inner[pos-1])) && inner[pos-1] != '_' && inner[pos-1] != ':')) {
			if loc := rsProptestFnRe.FindStringIndex(inner[pos:]); loc != nil && loc[0] == 0 {
				p := pos + loc[1]
				for p < size && isASCIISpace(inner[p]) {
					p++
				}
				if p < size && inner[p] == '(' {
					if params := balancedDelim(inner, p, '(', ')'); params != "" || (p+1 < size && inner[p+1] == ')') {
						b.WriteString(inner[pos:p])
						b.WriteString("()")
						pos = p + 1 + len(params) + 1
						continue
					}
				}
			}
		}
		if ch == '{' {
			depth++
		} else if ch == '}' && depth > 0 {
			depth--
		}
		b.WriteByte(ch)
		pos++
	}
	b.WriteString("\n}\n")
	return b.String()
}

func buildRustModelFromMatches(text string, matches []symbols.AstGrepMatch, expandProptest bool) (*rsFileModel, error) {
	model := &rsFileModel{byName: make(map[string]*rsFuncNode)}
	var attrs, proptestMacros []symbols.AstGrepMatch
	var comments []byteSpan
	retByStart := make(map[int]string)

	for _, m := range matches {
		switch m.RuleID {
		case "fn_item":
			name := m.MetaVariables.Single["NAME"].Text
			body := m.MetaVariables.Single["BODY"]
			if name != "" && body.Range.ByteOffset.End > body.Range.ByteOffset.Start {
				model.funcs = append(model.funcs, &rsFuncNode{
					name: name, fnStart: m.Range.ByteOffset.Start, fnEnd: m.Range.ByteOffset.End,
					bodyStart: body.Range.ByteOffset.Start, bodyEnd: body.Range.ByteOffset.End,
				})
			}
		case "fn_ret":
			retByStart[m.Range.ByteOffset.Start] = m.MetaVariables.Single["RET"].Text
		case "attr":
			attrs = append(attrs, m)
		case "comment":
			comments = append(comments, byteSpan{m.Range.ByteOffset.Start, m.Range.ByteOffset.End})
		case "macro":
			if base := rsLastPathSeg(m.MetaVariables.Single["M"].Text); base == "proptest" || base == "proptest_state_machine" {
				model.hasPBT = true
				proptestMacros = append(proptestMacros, m)
			}
		}
	}

	sort.Slice(attrs, func(i, j int) bool { return attrs[i].Range.ByteOffset.Start < attrs[j].Range.ByteOffset.Start })
	sort.Slice(comments, func(i, j int) bool { return comments[i].start < comments[j].start })
	sort.Slice(model.funcs, func(i, j int) bool { return model.funcs[i].fnStart < model.funcs[j].fnStart })

	for _, fn := range model.funcs {
		fn.hasResult = strings.Contains(retByStart[fn.fnStart], "Result")
		fn.attrs = rsCollectPrecedingAttrs(text, fn.fnStart, attrs, comments)
		for _, attr := range fn.attrs {
			if rsShouldPanicRe.MatchString(attr) {
				fn.directOK = true
				break
			}
		}
		fn.isStub = fn.bodyEnd-fn.bodyStart < 2 ||
			strings.TrimSpace(stripByteSpans(text[fn.bodyStart+1:fn.bodyEnd-1], fn.bodyStart+1, comments)) == ""
		if _, exists := model.byName[fn.name]; !exists {
			model.byName[fn.name] = fn
		}
	}

	enclosingFunc := func(start, end int) *rsFuncNode {
		var best *rsFuncNode
		for _, fn := range model.funcs {
			if start >= fn.bodyStart && end <= fn.bodyEnd &&
				(best == nil || fn.bodyEnd-fn.bodyStart < best.bodyEnd-best.bodyStart) {
				best = fn
			}
		}
		return best
	}

	for _, m := range matches {
		fn := enclosingFunc(m.Range.ByteOffset.Start, m.Range.ByteOffset.End)
		if fn == nil {
			continue
		}
		switch m.RuleID {
		case "try_expr":
			if fn.hasResult {
				fn.directOK = true
			}
		case "method_call":
			switch m.MetaVariables.Single["METHOD"].Text {
			case "unwrap", "expect", "unwrap_err", "expect_err":
				fn.directOK = true
			}
		case "fn_call":
			callee := rsLastPathSeg(m.MetaVariables.Single["FN"].Text)
			if (callee == "Err" && fn.hasResult) || strings.HasPrefix(callee, "assert_") || strings.HasPrefix(callee, "expect_") {
				fn.directOK = true
			} else if callee != "" {
				fn.callees = append(fn.callees, callee)
			}
		case "macro":
			base := rsLastPathSeg(m.MetaVariables.Single["M"].Text)
			switch base {
			case "panic", "unreachable", "unimplemented", "todo":
				fn.directOK = true
			default:
				if rsAssertMacroRe.MatchString(base) {
					tt := m.MetaVariables.Single["TT"]
					if rsAssertMacroCanFail(base, stripByteSpans(tt.Text, tt.Range.ByteOffset.Start, comments)) {
						fn.directOK = true
					}
				}
			}
		}
	}

	if expandProptest && len(proptestMacros) > 0 {
		for _, pm := range proptestMacros {
			tt := pm.MetaVariables.Single["TT"]
			synthetic := rsSanitizeProptestBody(tt.Text, tt.Range.ByteOffset.Start, comments)
			if synthetic == "" {
				continue
			}
			subMatches, err := scanLandingAST(".rs", "Rust", synthetic)
			if err != nil {
				return nil, err
			}
			subModel, err := buildRustModelFromMatches(synthetic, subMatches, false)
			if err != nil {
				return nil, err
			}
			for _, subFn := range subModel.funcs {
				subFn.fnStart = pm.Range.ByteOffset.Start + subFn.fnStart
				model.funcs = append(model.funcs, subFn)
				if _, exists := model.byName[subFn.name]; !exists {
					model.byName[subFn.name] = subFn
				}
			}
		}
		sort.Slice(model.funcs, func(i, j int) bool { return model.funcs[i].fnStart < model.funcs[j].fnStart })
	}

	return model, nil
}

func parseRustModel(text string) (*rsFileModel, error) {
	matches, err := scanLandingAST(".rs", "Rust", text)
	if err != nil {
		return nil, err
	}
	return buildRustModelFromMatches(text, matches, true)
}

func rsNodeCanFail(start *rsFuncNode, model *rsFileModel) bool {
	visited := make(map[*rsFuncNode]bool)
	for queue := []*rsFuncNode{start}; len(queue) > 0; {
		cur := queue[len(queue)-1]
		queue = queue[:len(queue)-1]
		if visited[cur] {
			continue
		}
		visited[cur] = true
		if cur.directOK {
			return true
		}
		for _, callee := range cur.callees {
			if target, ok := model.byName[callee]; ok && !visited[target] {
				queue = append(queue, target)
			}
		}
	}
	return false
}

func rustStateWithError(text, symbol string, pbt bool) (string, error) {
	model, err := parseRustModel(text)
	if err != nil {
		return "", err
	}
	entry, ok := model.byName[splitLastColonColon(symbol)]
	if !ok {
		return "missing", nil
	}
	for _, attr := range entry.attrs {
		if rsIgnoreAttrRe.MatchString(attr) {
			return "skipped", nil
		}
	}
	if entry.isStub {
		return "stub", nil
	}
	if pbt && !model.hasPBT {
		return "not-property", nil
	}
	if !rsNodeCanFail(entry, model) {
		return "hollow", nil
	}
	return "ok", nil
}

func extractRustTestSymbolsWithError(text string) ([]string, error) {
	if !strings.Contains(text, "test") {
		return nil, nil
	}
	model, err := parseRustModel(text)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, fn := range model.funcs {
		for _, attr := range fn.attrs {
			if rsTestAttrRe.MatchString(strings.TrimSpace(attr)) {
				out = append(out, fn.name)
				break
			}
		}
	}
	return out, nil
}

func isASCIISpace(b byte) bool {
	return b == ' ' || b == '\t' || b == '\r' || b == '\n'
}

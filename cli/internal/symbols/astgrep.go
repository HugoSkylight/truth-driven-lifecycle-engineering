package symbols

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os/exec"
	"sort"
	"strings"
)

type astGrepMatch struct {
	RuleID        string       `json:"ruleId"`
	Text          string       `json:"text"`
	Range         astGrepRange `json:"range"`
	MetaVariables struct {
		Single map[string]struct {
			Text string `json:"text"`
		} `json:"single"`
	} `json:"metaVariables"`
}

type astGrepRange struct {
	ByteOffset struct {
		Start int `json:"start"`
		End   int `json:"end"`
	} `json:"byteOffset"`
}

func langForSuffix(suffix string) string {
	switch suffix {
	case ".ts":
		return "TypeScript"
	case ".tsx":
		return "Tsx"
	case ".js", ".jsx", ".mjs":
		return "JavaScript"
	case ".rs":
		return "Rust"
	case ".py":
		return "Python"
	default:
		return ""
	}
}

func inlineRulesForLang(lang string) string {
	switch lang {
	case "TypeScript", "Tsx":
		return buildJSFamilyRules(lang, true)
	case "JavaScript":
		return buildJSFamilyRules(lang, false)
	case "Rust":
		return rustInlineRules
	case "Python":
		return pythonInlineRules
	default:
		return ""
	}
}

func buildJSFamilyRules(lang string, includeTS bool) string {
	base := strings.ReplaceAll(jsBaseInlineRules, "{{LANG}}", lang)
	if !includeTS {
		return base
	}
	return base + "\n---\n" + strings.ReplaceAll(tsExtraInlineRules, "{{LANG}}", lang)
}

const jsBaseInlineRules = `id: func
language: {{LANG}}
rule:
  kind: function_declaration
  has:
    field: name
    pattern: $NAME
---
id: gen_func
language: {{LANG}}
rule:
  kind: generator_function_declaration
  has:
    field: name
    pattern: $NAME
---
id: class
language: {{LANG}}
rule:
  kind: class_declaration
  has:
    field: name
    pattern: $NAME
---
id: method
language: {{LANG}}
rule:
  kind: method_definition
  has:
    field: name
    pattern: $NAME
---
id: class_method
language: {{LANG}}
rule:
  kind: method_definition
  has:
    field: name
    pattern: $NAME
  inside:
    kind: class_body
    inside:
      kind: class_declaration
      has:
        field: name
        pattern: $CLS
---
id: const_decl
language: {{LANG}}
rule:
  kind: variable_declarator
  has:
    field: name
    kind: identifier
    pattern: $NAME
  inside:
    kind: lexical_declaration
    regex: "^const\\b"
---
id: var_decl
language: {{LANG}}
rule:
  kind: variable_declarator
  has:
    field: name
    kind: identifier
    pattern: $NAME
  not:
    inside:
      kind: lexical_declaration
      regex: "^const\\b"
---
id: test_call
language: {{LANG}}
rule:
  any:
    - pattern: $FN($NAME, $$$)
    - pattern: $FN($NAME)
constraints:
  FN:
    regex: "^(?:it|test|describe|xit|xtest|xdescribe)(?:$|\\s*\\.)"
  NAME:
    any:
      - kind: string
      - kind: template_string
---
id: export_spec
language: {{LANG}}
rule:
  kind: export_specifier`

const tsExtraInlineRules = `id: abstract_class
language: {{LANG}}
rule:
  kind: abstract_class_declaration
  has:
    field: name
    pattern: $NAME
---
id: abstract_class_method
language: {{LANG}}
rule:
  kind: method_definition
  has:
    field: name
    pattern: $NAME
  inside:
    kind: class_body
    inside:
      kind: abstract_class_declaration
      has:
        field: name
        pattern: $CLS
---
id: iface
language: {{LANG}}
rule:
  kind: interface_declaration
  has:
    field: name
    pattern: $NAME
---
id: type_alias
language: {{LANG}}
rule:
  kind: type_alias_declaration
  has:
    field: name
    pattern: $NAME
---
id: enum
language: {{LANG}}
rule:
  kind: enum_declaration
  has:
    field: name
    pattern: $NAME`

const rustInlineRules = `id: fn
language: Rust
rule:
  kind: function_item
  has:
    field: name
    pattern: $NAME
  not:
    inside:
      kind: declaration_list
      inside:
        kind: impl_item
---
id: impl_method
language: Rust
rule:
  kind: function_item
  has:
    field: name
    pattern: $NAME
  inside:
    kind: declaration_list
    inside:
      kind: impl_item
      has:
        field: type
        pattern: $IMPL_TYPE
---
id: mod_fn
language: Rust
rule:
  kind: function_item
  has:
    field: name
    pattern: $NAME
  inside:
    kind: declaration_list
    inside:
      kind: mod_item
      has:
        field: name
        pattern: $MOD
---
id: trait_fn
language: Rust
rule:
  kind: function_signature_item
  has:
    field: name
    pattern: $NAME
---
id: struct
language: Rust
rule:
  kind: struct_item
  has:
    field: name
    pattern: $NAME
---
id: enum
language: Rust
rule:
  kind: enum_item
  has:
    field: name
    pattern: $NAME
---
id: trait
language: Rust
rule:
  kind: trait_item
  has:
    field: name
    pattern: $NAME
---
id: type_item
language: Rust
rule:
  kind: type_item
  has:
    field: name
    pattern: $NAME
---
id: mod
language: Rust
rule:
  kind: mod_item
  has:
    field: name
    pattern: $NAME
---
id: const_item
language: Rust
rule:
  kind: const_item
  has:
    field: name
    pattern: $NAME
---
id: static_item
language: Rust
rule:
  kind: static_item
  has:
    field: name
    pattern: $NAME`

const pythonInlineRules = `id: class
language: Python
rule:
  kind: class_definition
  has:
    field: name
    pattern: $NAME
---
id: method
language: Python
rule:
  kind: function_definition
  has:
    field: name
    pattern: $NAME
  any:
    - inside:
        kind: block
        inside:
          kind: class_definition
          has:
            field: name
            pattern: $CLS
    - inside:
        kind: decorated_definition
        inside:
          kind: block
          inside:
            kind: class_definition
            has:
              field: name
              pattern: $CLS
---
id: func
language: Python
rule:
  kind: function_definition
  has:
    field: name
    pattern: $NAME
  not:
    any:
      - inside:
          kind: block
          inside:
            kind: class_definition
      - inside:
          kind: decorated_definition
          inside:
            kind: block
            inside:
              kind: class_definition`

func runAstGrepStdin(bin, lang, text string) ([]astGrepMatch, error) {
	rules := inlineRulesForLang(lang)
	cmd := exec.Command(bin, "scan", "--stdin", "--json=compact", "--inline-rules", rules)
	cmd.Stdin = strings.NewReader(text)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return nil, &NotRunError{Lang: lang, Tool: "ast-grep", Reason: fmt.Sprintf("scan failed: %v: %s", err, strings.TrimSpace(stderr.String()))}
	}
	matches, err := decodeAstGrepMatches(stdout.Bytes())
	if err != nil {
		return nil, &NotRunError{Lang: lang, Tool: "ast-grep", Reason: err.Error()}
	}
	return matches, nil
}

func decodeAstGrepMatches(raw []byte) ([]astGrepMatch, error) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 {
		return nil, fmt.Errorf("invalid ast-grep response: empty output")
	}
	var matches []astGrepMatch
	if err := json.Unmarshal(trimmed, &matches); err != nil {
		return nil, fmt.Errorf("decode ast-grep json: %w", err)
	}
	if matches == nil {
		return nil, fmt.Errorf("invalid ast-grep response: expected an array")
	}
	for i, match := range matches {
		if match.RuleID == "" || match.Text == "" || match.Range.ByteOffset.End <= match.Range.ByteOffset.Start {
			return nil, fmt.Errorf("invalid ast-grep response: match %d is missing required fields", i)
		}
	}
	return matches, nil
}

func rustQualifiedName(matches []astGrepMatch, target astGrepMatch, name string) string {
	type module struct {
		name  string
		start int
		end   int
	}
	var enclosing []module
	for _, match := range matches {
		if match.RuleID != "mod" {
			continue
		}
		modName := match.MetaVariables.Single["NAME"].Text
		if modName != "" && match.Range.ByteOffset.Start <= target.Range.ByteOffset.Start && match.Range.ByteOffset.End >= target.Range.ByteOffset.End {
			enclosing = append(enclosing, module{name: modName, start: match.Range.ByteOffset.Start, end: match.Range.ByteOffset.End})
		}
	}
	sort.Slice(enclosing, func(i, j int) bool {
		return enclosing[i].start < enclosing[j].start
	})
	parts := make([]string, 0, len(enclosing)+1)
	for _, mod := range enclosing {
		parts = append(parts, mod.name)
	}
	parts = append(parts, name)
	return strings.Join(parts, "::")
}

func declsFromMatches(lang string, matches []astGrepMatch) []Decl {
	type dedupKey struct {
		name      string
		kind      DeclKind
		startByte int
		endByte   int
	}
	seen := make(map[dedupKey]struct{}, len(matches)*2)
	var decls []Decl

	add := func(name string, kind DeclKind, r astGrepRange) {
		if name == "" {
			return
		}
		k := dedupKey{name: name, kind: kind, startByte: r.ByteOffset.Start, endByte: r.ByteOffset.End}
		if _, exists := seen[k]; exists {
			return
		}
		seen[k] = struct{}{}
		decls = append(decls, Decl{
			Name:      name,
			Kind:      kind,
			StartByte: r.ByteOffset.Start,
			EndByte:   r.ByteOffset.End,
		})
	}

	for _, m := range matches {
		name := m.MetaVariables.Single["NAME"].Text
		switch lang {
		case "TypeScript", "Tsx", "JavaScript":
			switch m.RuleID {
			case "func", "gen_func":
				add(name, KindFunc, m.Range)
			case "class", "abstract_class":
				add(name, KindClass, m.Range)
			case "method":
				add(name, KindMethod, m.Range)
			case "class_method", "abstract_class_method":
				cls := m.MetaVariables.Single["CLS"].Text
				if cls != "" && name != "" {
					add(cls+"."+name, KindMethod, m.Range)
				}
			case "const_decl":
				add(name, KindConst, m.Range)
			case "var_decl":
				add(name, KindVar, m.Range)
			case "iface", "type_alias", "enum":
				add(name, KindType, m.Range)
			case "test_call":
				add(unescapeJSString(name), KindTest, m.Range)
			case "export_spec":
				add(parseExportSpecifier(m.Text), KindExport, m.Range)
			}
		case "Rust":
			switch m.RuleID {
			case "fn":
				add(name, KindFunc, m.Range)
			case "impl_method":
				implType := normalizeRustImplType(m.MetaVariables.Single["IMPL_TYPE"].Text)
				if implType != "" && name != "" {
					add(implType+"::"+name, KindMethod, m.Range)
				}
				add(name, KindMethod, m.Range)
			case "mod_fn":
				modName := m.MetaVariables.Single["MOD"].Text
				if modName != "" && name != "" {
					add(rustQualifiedName(matches, m, name), KindFunc, m.Range)
				}
			case "trait_fn":
				add(name, KindMethod, m.Range)
			case "struct", "enum", "trait", "type_item":
				add(name, KindType, m.Range)
			case "mod":
				add(name, KindExport, m.Range)
			case "const_item":
				add(name, KindConst, m.Range)
			case "static_item":
				add(name, KindVar, m.Range)
			}
		case "Python":
			switch m.RuleID {
			case "class":
				add(name, KindClass, m.Range)
			case "func":
				add(name, KindFunc, m.Range)
			case "method":
				cls := m.MetaVariables.Single["CLS"].Text
				if cls != "" && name != "" {
					add(cls+"."+name, KindMethod, m.Range)
				}
				add(name, KindMethod, m.Range)
			}
		}
	}

	sort.Slice(decls, func(i, j int) bool {
		if decls[i].StartByte != decls[j].StartByte {
			return decls[i].StartByte < decls[j].StartByte
		}
		if decls[i].EndByte != decls[j].EndByte {
			return decls[i].EndByte < decls[j].EndByte
		}
		if decls[i].Kind != decls[j].Kind {
			return decls[i].Kind < decls[j].Kind
		}
		return decls[i].Name < decls[j].Name
	})
	return decls
}

func unescapeJSString(lit string) string {
	if len(lit) < 2 {
		return lit
	}
	quote := lit[0]
	if quote != '\'' && quote != '"' && quote != '`' {
		return lit
	}
	if lit[len(lit)-1] != quote {
		return lit
	}
	inner := lit[1 : len(lit)-1]
	q := string(quote)
	inner = strings.ReplaceAll(inner, `\`+q, q)
	inner = strings.ReplaceAll(inner, `\\`, `\`)
	return inner
}

func parseExportSpecifier(text string) string {
	trimmed := strings.TrimSpace(text)
	if idx := strings.Index(trimmed, " as "); idx >= 0 {
		return strings.TrimSpace(trimmed[idx+4:])
	}
	return trimmed
}

func normalizeRustImplType(raw string) string {
	s := strings.TrimSpace(raw)
	s = strings.TrimLeft(s, "&")
	s = strings.TrimSpace(s)
	if strings.HasPrefix(s, "mut ") {
		s = strings.TrimSpace(s[4:])
	}
	if idx := strings.IndexByte(s, '<'); idx >= 0 {
		s = strings.TrimSpace(s[:idx])
	}
	if idx := strings.LastIndex(s, "::"); idx >= 0 {
		s = strings.TrimSpace(s[idx+2:])
	}
	return s
}

package landing

import (
	"regexp"
)

var ps1SymbolFindRe = regexp.MustCompile(
	`(?m)^\s*(?:(?:function\s+)?([A-Za-z_][\w-]*)\s*(?:\([^)]*\))?|(?i:Describe|Context|It)\s+(?:'([^'"\r\n]+)'|"([^'"\r\n]+)"))\s*\{(\s*\})?`,
)

func ps1Symbols(text string) (map[string]string, []string) {
	states := make(map[string]string)
	var order []string
	for _, m := range ps1SymbolFindRe.FindAllStringSubmatch(text, -1) {
		name := m[1]
		if name == "" {
			name = m[2]
		}
		if name == "" {
			name = m[3]
		}
		if name == "" {
			continue
		}
		if _, exists := states[name]; !exists {
			if m[4] != "" {
				states[name] = "stub"
			} else {
				states[name] = "ok"
			}
			order = append(order, name)
		}
	}
	return states, order
}

func ps1State(text, symbol string) string {
	short := splitLastColonColon(symbol)
	states, _ := ps1Symbols(text)
	if st, ok := states[short]; ok {
		return st
	}
	quoted := regexp.QuoteMeta(short)
	re, err := regexp.Compile(`(?m)^\s*(?:(?:function\s+)?` + quoted + `\s*(?:\([^)]*\))?|(?i:Describe|Context|It)\s+(?:'` + quoted + `'|"` + quoted + `"))\s*\{(\s*\})?`)
	if err != nil {
		return "missing"
	}
	m := re.FindStringSubmatch(text)
	if m == nil {
		return "missing"
	}
	if m[1] != "" {
		return "stub"
	}
	return "ok"
}

func extractPS1TestSymbols(text string) []string {
	_, order := ps1Symbols(text)
	return order
}

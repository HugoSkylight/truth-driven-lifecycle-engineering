package covers

import (
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/HugoSkylight/truth-driven-lifecycle-engineering/tools/ssot-lint/internal/pyre"
)

var (
	goFuncRe   = regexp.MustCompile(`\A[ \t]*func[ \t]+([A-Za-z_]` + pyre.WordClass + `*)[ \t]*(?:\[|\()`)
	goMethodRe = regexp.MustCompile(
		`\A[ \t]*func[ \t]*\([ \t]*(?:[A-Za-z_]` + pyre.WordClass + `*[ \t]+)?(\*?[ \t]*[A-Za-z_]` + pyre.WordClass + `*)(?:\[[^\]]*\])?[ \t]*\)[ \t]*([A-Za-z_]` + pyre.WordClass + `*)[ \t]*(?:\[|\()`,
	)
	pyDeclRe = regexp.MustCompile(`\A[ \t]*(?:async[ \t]+def|def|class)[ \t]+([A-Za-z_]` + pyre.WordClass + `*)`)
	rsFnRe   = regexp.MustCompile(
		`\A[ \t]*(?:pub(?:` + pyre.SpaceClass + `*\([^)]*\))?[ \t]+)?(?:default[ \t]+)?(?:const[ \t]+)?(?:async[ \t]+)?(?:unsafe[ \t]+)?(?:extern[ \t]+(?:"+[ \t]+)?)?fn[ \t]+([A-Za-z_]` + pyre.WordClass + `*)`,
	)
	rsItemRe = regexp.MustCompile(
		`\A[ \t]*(?:pub(?:` + pyre.SpaceClass + `*\([^)]*\))?[ \t]+)?(?:unsafe[ \t]+)?(struct|enum|trait|mod)[ \t]+([A-Za-z_]` + pyre.WordClass + `*)`,
	)
	tsTestStartRe  = regexp.MustCompile(`\A[ \t]*(?:it|test|describe|xit|xtest|xdescribe)`)
	tsTestModRe    = regexp.MustCompile(`\A[ \t\r\n]*(only|skip|concurrent|sequential|todo|fails|runIf|skipIf|each)`)
	tsQuotedStrRe  = regexp.MustCompile(`\A(?:'((?:\\.|[^'\\\r\n])*)'|"((?:\\.|[^"\\\r\n])*)"|` + "`" + `((?:\\.|[^` + "`" + `\\\r\n])*)` + "`" + `)`)
	tsTemplateRe   = regexp.MustCompile(`\A` + "`" + `(?:\\.|[^` + "`" + `\\])*` + "`")
	tsFuncDeclRe   = regexp.MustCompile(`\A[ \t]*(?:export[ \t]+(?:default[ \t]+)?)?(?:declare[ \t]+)?(?:async[ \t]+)?function(?:` + pyre.SpaceClass + `*\*)?[ \t]+([A-Za-z_$][\p{L}\p{N}_$]*)[ \t]*(?:<|\()`)
	tsClassDeclRe  = regexp.MustCompile(`\A[ \t]*(?:export[ \t]+(?:default[ \t]+)?)?(?:declare[ \t]+)?(?:abstract[ \t]+)?class[ \t]+([A-Za-z_$][\p{L}\p{N}_$]*)`)
	tsVarDeclRe    = regexp.MustCompile(`\A[ \t]*(?:export[ \t]+)?(?:declare[ \t]+)?(?:const|let|var)[ \t]+([A-Za-z_$][\p{L}\p{N}_$]*)`)
	ps1BlockRe     = regexp.MustCompile(`(?i)\A[ \t]*(?:Describe|Context|It)`)
	ps1NameParamRe = regexp.MustCompile(`(?i)\A-Name[ \t]+`)
	ps1QuotedStrRe = regexp.MustCompile(`\A(?:'((?:''|[^'\r\n])*)'|"((?:` + "`" + `.|[^"` + "`" + `\r\n])*)")`)
	ps1FuncRe      = regexp.MustCompile(`(?i)\A[ \t]*(?:function|filter)[ \t]+(?:(?:global|script|local|private):)?([A-Za-z_][\p{L}\p{N}_-]*)`)
	shDeclRe       = regexp.MustCompile(`\A[ \t]*(?:function[ \t]+([A-Za-z_][\p{L}\p{N}_-]*)(?:[ \t]*\([ \t]*\))?[ \t]*(?:\{|\z)|([A-Za-z_][\p{L}\p{N}_-]*)[ \t]*\([ \t]*\))`)
)

func trimToWordBoundary(s string, start, end int) string {
	for end > start {
		if pyre.HasWordBoundary(s, end) {
			return s[start:end]
		}
		_, sz := utf8.DecodeLastRuneInString(s[:end])
		end -= sz
	}
	return ""
}

func skipWS(text string, pos int) int {
	size := len(text)
	for pos < size {
		c := text[pos]
		if c == ' ' || c == '\t' || c == '\r' || c == '\n' {
			pos++
			continue
		}
		break
	}
	return pos
}

func skipBalanced(text string, pos int, openCh, closeCh byte) (int, bool) {
	size := len(text)
	if pos >= size || text[pos] != openCh {
		return 0, false
	}
	depth := 0
	for pos < size {
		ch := text[pos]
		if ch == openCh {
			depth++
		} else if ch == closeCh {
			depth--
			if depth == 0 {
				return pos + 1, true
			}
		}
		pos++
	}
	return 0, false
}

func unescapeJSString(literal string) string {
	quote := literal[0:1]
	inner := literal[1 : len(literal)-1]
	inner = strings.ReplaceAll(inner, `\`+quote, quote)
	inner = strings.ReplaceAll(inner, `\\`, `\`)
	return inner
}

func stripLeadingRSAttrs(maskLine string) string {
	pos, size := 0, len(maskLine)
	for pos < size {
		for pos < size && (maskLine[pos] == ' ' || maskLine[pos] == '\t') {
			pos++
		}
		if strings.HasPrefix(maskLine[pos:], "#[") {
			end, ok := skipBalanced(maskLine, pos+1, '[', ']')
			if !ok {
				return ""
			}
			pos = end
			continue
		}
		break
	}
	return maskLine[pos:]
}

func matchRustDeclWithKind(strippedMask string) (string, string) {
	if m := rsFnRe.FindStringSubmatch(strippedMask); m != nil {
		return "fn", m[1]
	}
	if m := rsItemRe.FindStringSubmatch(strippedMask); m != nil {
		return m[1], m[2]
	}
	return "", ""
}

func consumeTSModifiers(lexRes *lexResult, pos int) (int, bool) {
	size := len(lexRes.codeMask)
	for {
		pos = skipWS(lexRes.codeMask, pos)
		if pos >= size || lexRes.codeMask[pos] != '.' {
			return pos, true
		}
		m := tsTestModRe.FindStringSubmatchIndex(lexRes.codeMask[pos+1:])
		if m == nil {
			return 0, false
		}
		modEnd := pos + 1 + m[1]
		if !pyre.HasWordBoundary(lexRes.codeMask, modEnd) {
			return 0, false
		}
		modName := lexRes.codeMask[pos+1+m[2] : pos+1+m[3]]
		pos = modEnd
		if modName != "each" && modName != "runIf" && modName != "skipIf" {
			continue
		}
		pos = skipWS(lexRes.codeMask, pos)
		var nextPos int
		var ok bool
		if pos < size && lexRes.codeMask[pos] == '(' {
			nextPos, ok = skipBalanced(lexRes.codeMask, pos, '(', ')')
		} else if modName == "each" && pos < size && lexRes.body[pos] == '`' {
			if tmpl := tsTemplateRe.FindStringIndex(lexRes.body[pos:]); tmpl != nil {
				nextPos, ok = pos+tmpl[1], true
			}
		}
		if !ok {
			return 0, false
		}
		pos = nextPos
	}
}

func matchTSDecl(lexRes *lexResult, idx int) string {
	maskLine := lexRes.maskLines[idx]
	if loc := tsTestStartRe.FindStringIndex(maskLine); loc != nil && pyre.HasWordBoundary(maskLine, loc[1]) {
		if pos, ok := consumeTSModifiers(lexRes, lexRes.lineOffsets[idx]+loc[1]); ok {
			pos = skipWS(lexRes.codeMask, pos)
			if pos < len(lexRes.codeMask) && lexRes.codeMask[pos] == '(' {
				pos = skipWS(lexRes.codeMask, pos+1)
				if sm := tsQuotedStrRe.FindStringIndex(lexRes.body[pos:]); sm != nil {
					strEnd := pos + sm[1]
					after := skipWS(lexRes.codeMask, strEnd)
					if after < len(lexRes.codeMask) && (lexRes.codeMask[after] == ',' || lexRes.codeMask[after] == ')') {
						name := unescapeJSString(lexRes.body[pos:strEnd])
						if name != "" {
							return name
						}
					}
				}
			}
		}
	}
	if m := tsFuncDeclRe.FindStringSubmatch(maskLine); m != nil {
		return m[1]
	}
	if m := tsClassDeclRe.FindStringSubmatchIndex(maskLine); m != nil {
		if name := trimToWordBoundary(maskLine, m[2], m[3]); name != "" {
			return name
		}
	}
	if m := tsVarDeclRe.FindStringSubmatchIndex(maskLine); m != nil {
		if name := trimToWordBoundary(maskLine, m[2], m[3]); name != "" {
			return name
		}
	}
	return ""
}

func matchPS1Decl(lexRes *lexResult, idx int) string {
	maskLine := lexRes.maskLines[idx]
	if loc := ps1BlockRe.FindStringIndex(maskLine); loc != nil && pyre.HasWordBoundary(maskLine, loc[1]) {
		pos := lexRes.lineOffsets[idx] + loc[1]
		size := len(lexRes.codeMask)
		for pos < size && (lexRes.codeMask[pos] == ' ' || lexRes.codeMask[pos] == '\t') {
			pos++
		}
		if nm := ps1NameParamRe.FindStringIndex(lexRes.codeMask[pos:]); nm != nil {
			pos += nm[1]
		}
		if sm := ps1QuotedStrRe.FindStringSubmatchIndex(lexRes.body[pos:]); sm != nil {
			end := pos + sm[1]
			if end >= size || lexRes.codeMask[end] == ' ' || lexRes.codeMask[end] == '\t' ||
				lexRes.codeMask[end] == '\r' || lexRes.codeMask[end] == '\n' ||
				lexRes.codeMask[end] == '{' || lexRes.codeMask[end] == '-' {
				if sm[2] >= 0 {
					return strings.ReplaceAll(lexRes.body[pos+sm[2]:pos+sm[3]], "''", "'")
				}
				if sm[4] >= 0 {
					s := strings.ReplaceAll(lexRes.body[pos+sm[4]:pos+sm[5]], "`\"", `"`)
					return strings.ReplaceAll(s, "``", "`")
				}
			}
		}
	}
	if m := ps1FuncRe.FindStringSubmatchIndex(maskLine); m != nil {
		return trimToWordBoundary(maskLine, m[2], m[3])
	}
	return ""
}

func isPS1AttributeStart(strippedMask string) bool {
	if !strings.HasPrefix(strippedMask, "[") {
		return false
	}
	pos, size := 0, len(strippedMask)
	for pos < size {
		for pos < size && (strippedMask[pos] == ' ' || strippedMask[pos] == '\t') {
			pos++
		}
		if pos >= size {
			return true
		}
		if strippedMask[pos] != '[' {
			return false
		}
		end, ok := skipBalanced(strippedMask, pos, '[', ']')
		if !ok {
			return true
		}
		pos = end
	}
	return true
}

func matchDeclAt(lexRes *lexResult, idx int, suffix string) string {
	maskLine := lexRes.maskLines[idx]
	switch suffix {
	case ".go":
		if m := goFuncRe.FindStringSubmatch(maskLine); m != nil {
			return m[1]
		}
		if m := goMethodRe.FindStringSubmatch(maskLine); m != nil {
			return pyStrip(strings.TrimLeft(m[1], "*")) + "." + m[2]
		}
		return ""
	case ".py":
		if m := pyDeclRe.FindStringSubmatch(maskLine); m != nil {
			return m[1]
		}
		return ""
	case ".rs":
		_, name := matchRustDeclWithKind(stripLeadingRSAttrs(maskLine))
		return name
	case ".ts", ".tsx", ".js", ".jsx", ".mjs":
		return matchTSDecl(lexRes, idx)
	case ".ps1":
		return matchPS1Decl(lexRes, idx)
	case ".sh":
		if m := shDeclRe.FindStringSubmatch(maskLine); m != nil {
			if m[1] != "" {
				return m[1]
			}
			return m[2]
		}
		return ""
	default:
		return ""
	}
}

func isPureCommentLine(lexRes *lexResult, idx int) bool {
	if pyStrip(lexRes.maskLines[idx]) != "" {
		return false
	}
	if pyStrip(lexRes.rawLines[idx]) != "" {
		return true
	}
	_, inBlock := lexRes.blockCommentLines[idx]
	return inBlock
}

func isAttrOrDecoratorStart(strippedMask, suffix string) bool {
	switch suffix {
	case ".py", ".ts", ".tsx", ".js", ".jsx", ".mjs":
		return strings.HasPrefix(strippedMask, "@")
	case ".rs":
		return strings.HasPrefix(strippedMask, "#[")
	case ".ps1":
		return isPS1AttributeStart(strippedMask)
	default:
		return false
	}
}

func updateDepths(depths [3]int, mask string) [3]int {
	return [3]int{
		max(0, depths[0]+strings.Count(mask, "(")-strings.Count(mask, ")")),
		max(0, depths[1]+strings.Count(mask, "[")-strings.Count(mask, "]")),
		max(0, depths[2]+strings.Count(mask, "{")-strings.Count(mask, "}")),
	}
}

func resolveAttachedDeclaration(lexRes *lexResult, startIndex int, suffix string) (string, *int) {
	var depths [3]int
	for index := startIndex; index < len(lexRes.rawLines); index++ {
		mask := lexRes.maskLines[index]
		if depths[0] != 0 || depths[1] != 0 || depths[2] != 0 {
			depths = updateDepths(depths, mask)
			continue
		}
		if isPureCommentLine(lexRes, index) {
			continue
		}
		if pyStrip(lexRes.rawLines[index]) == "" {
			return "", nil
		}
		if symbol := matchDeclAt(lexRes, index, suffix); symbol != "" {
			idx := index
			return symbol, &idx
		}
		if isAttrOrDecoratorStart(pyLStrip(mask), suffix) {
			depths = updateDepths([3]int{}, mask)
			continue
		}
		return "", nil
	}
	return "", nil
}

func fastLineDecl(rawLines []string, start int, suffix string) (string, *int, bool) {
	prefixTok := "#"
	if SlashSuffixes[suffix] {
		prefixTok = "//"
	}
	for index := start; index < len(rawLines); index++ {
		raw := rawLines[index]
		stripped := strings.TrimLeft(raw, " \t")
		if stripped == "" {
			return "", nil, true
		}
		if strings.HasPrefix(stripped, prefixTok) {
			continue
		}
		switch suffix {
		case ".go":
			if m := goFuncRe.FindStringSubmatch(raw); m != nil {
				idx := index
				return m[1], &idx, true
			}
			if m := goMethodRe.FindStringSubmatch(raw); m != nil {
				idx := index
				return pyStrip(strings.TrimLeft(m[1], "*")) + "." + m[2], &idx, true
			}
			return "", nil, false
		case ".py":
			if strings.HasPrefix(stripped, "@") {
				return "", nil, false
			}
			if m := pyDeclRe.FindStringSubmatch(raw); m != nil {
				idx := index
				return m[1], &idx, true
			}
			return "", nil, true
		case ".rs":
			if strings.HasPrefix(stripped, "#[") {
				if strings.Count(stripped, "[") == strings.Count(stripped, "]") && strings.HasSuffix(stripped, "]") {
					continue
				}
				return "", nil, false
			}
			if m := rsFnRe.FindStringSubmatch(raw); m != nil {
				idx := index
				return m[1], &idx, true
			}
			return "", nil, false
		case ".ps1":
			if strings.HasPrefix(stripped, "[") {
				return "", nil, false
			}
			if m := ps1FuncRe.FindStringSubmatchIndex(raw); m != nil {
				if name := trimToWordBoundary(raw, m[2], m[3]); name != "" {
					idx := index
					return name, &idx, true
				}
			}
			return "", nil, false
		case ".sh":
			if m := shDeclRe.FindStringSubmatch(raw); m != nil {
				idx := index
				if m[1] != "" {
					return m[1], &idx, true
				}
				return m[2], &idx, true
			}
			return "", nil, false
		default:
			return "", nil, false
		}
	}
	return "", nil, true
}

package covers

import (
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/HugoSkylight/truth-driven-lifecycle-engineering/tools/ssot-lint/internal/pyre"
)

type blockDelim struct {
	open  string
	close string
}

type stringKind int

const (
	strNone stringKind = iota
	strGo
	strPy
	strRust
	strCLike
	strShell
	strPS1
	strYAML
	strHTML
)

type Syntax struct {
	Line           []string
	Blocks         []blockDelim
	Strings        stringKind
	HashNeedsSpace bool
	Regex          bool
}

type Comment struct {
	Start       int
	End         int
	Line        int
	Text        string
	LineComment bool
}

type lexResult struct {
	body              string
	codeMask          string
	comments          []Comment
	rawLines          []string
	maskLines         []string
	lineOffsets       []int
	blockCommentLines map[int]struct{}
}

const regexAfterChars = "(,=:[!&|?{};+-*%<>~^"

var regexAfterWord = map[string]bool{
	"return":     true,
	"typeof":     true,
	"case":       true,
	"in":         true,
	"of":         true,
	"new":        true,
	"delete":     true,
	"void":       true,
	"yield":      true,
	"await":      true,
	"instanceof": true,
	"throw":      true,
}

var newlineRe = regexp.MustCompile(`\r\n?|\n`)

var Syntaxes = map[string]Syntax{
	".go":     {Line: []string{"//"}, Blocks: []blockDelim{{"/*", "*/"}}, Strings: strGo},
	".proto":  {Line: []string{"//"}, Blocks: []blockDelim{{"/*", "*/"}}, Strings: strGo},
	".py":     {Line: []string{"#"}, Strings: strPy},
	".sh":     {Line: []string{"#"}, Strings: strShell, HashNeedsSpace: true},
	".ps1":    {Line: []string{"#"}, Blocks: []blockDelim{{"<#", "#>"}}, Strings: strPS1},
	".rs":     {Line: []string{"//"}, Blocks: []blockDelim{{"/*", "*/"}}, Strings: strRust},
	".ts":     {Line: []string{"//"}, Blocks: []blockDelim{{"/*", "*/"}}, Strings: strCLike, Regex: true},
	".tsx":    {Line: []string{"//"}, Blocks: []blockDelim{{"/*", "*/"}}, Strings: strCLike, Regex: true},
	".js":     {Line: []string{"//"}, Blocks: []blockDelim{{"/*", "*/"}}, Strings: strCLike, Regex: true},
	".jsx":    {Line: []string{"//"}, Blocks: []blockDelim{{"/*", "*/"}}, Strings: strCLike, Regex: true},
	".mjs":    {Line: []string{"//"}, Blocks: []blockDelim{{"/*", "*/"}}, Strings: strCLike, Regex: true},
	".yaml":   {Line: []string{"#"}, Strings: strYAML, HashNeedsSpace: true},
	".yml":    {Line: []string{"#"}, Strings: strYAML, HashNeedsSpace: true},
	".html":   {Blocks: []blockDelim{{"<!--", "-->"}}, Strings: strHTML},
	".svelte": {Line: []string{"//"}, Blocks: []blockDelim{{"/*", "*/"}, {"<!--", "-->"}}, Strings: strCLike, Regex: true},
}

func StripBOM(text string) (string, bool) {
	if strings.HasPrefix(text, "\ufeff") {
		return text[len("\ufeff"):], true
	}
	return text, false
}

func SplitLinesExact(text string) []string {
	if text == "" {
		return nil
	}
	if strings.IndexByte(text, '\r') < 0 {
		lines := strings.Split(text, "\n")
		if strings.HasSuffix(text, "\n") {
			lines = lines[:len(lines)-1]
		}
		return lines
	}
	locs := newlineRe.FindAllStringIndex(text, -1)
	lines := make([]string, 0, len(locs)+1)
	pos := 0
	for _, loc := range locs {
		lines = append(lines, text[pos:loc[0]])
		pos = loc[1]
	}
	if pos < len(text) {
		lines = append(lines, text[pos:])
	}
	return lines
}

func splitLinesWithOffsets(body, codeMask string) ([]string, []string, []int) {
	if body == "" {
		return nil, nil, nil
	}
	if strings.IndexByte(body, '\r') < 0 {
		rawLines := strings.Split(body, "\n")
		maskLines := strings.Split(codeMask, "\n")
		if strings.HasSuffix(body, "\n") {
			rawLines = rawLines[:len(rawLines)-1]
			maskLines = maskLines[:len(maskLines)-1]
		}
		offsets := make([]int, len(rawLines))
		pos := 0
		for i, raw := range rawLines {
			offsets[i] = pos
			pos += len(raw) + 1
		}
		return rawLines, maskLines, offsets
	}
	locs := newlineRe.FindAllStringIndex(body, -1)
	rawLines := make([]string, 0, len(locs)+1)
	maskLines := make([]string, 0, len(locs)+1)
	offsets := make([]int, 0, len(locs)+1)
	pos := 0
	for _, loc := range locs {
		offsets = append(offsets, pos)
		rawLines = append(rawLines, body[pos:loc[0]])
		maskLines = append(maskLines, codeMask[pos:loc[0]])
		pos = loc[1]
	}
	if pos < len(body) {
		offsets = append(offsets, pos)
		rawLines = append(rawLines, body[pos:])
		maskLines = append(maskLines, codeMask[pos:])
	}
	return rawLines, maskLines, offsets
}

func lineCount(text string) int {
	if strings.IndexByte(text, '\r') < 0 {
		return strings.Count(text, "\n")
	}
	return len(newlineRe.FindAllStringIndex(text, -1))
}

func isRegexWordRune(r rune) bool {
	return unicode.IsLetter(r) || unicode.IsNumber(r) || r == '_' || r == '$'
}

func RegexAllowed(text string, index int) bool {
	end := index
	for end > 0 {
		c := text[end-1]
		if c == ' ' || c == '\t' || c == '\r' || c == '\n' {
			end--
			continue
		}
		break
	}
	if end == 0 {
		return true
	}
	r, size := utf8.DecodeLastRuneInString(text[:end])
	if r < 128 && strings.IndexByte(regexAfterChars, byte(r)) >= 0 {
		return true
	}
	if !isRegexWordRune(r) {
		return false
	}
	start := end - size
	for start > 0 {
		p, psz := utf8.DecodeLastRuneInString(text[:start])
		if !isRegexWordRune(p) {
			break
		}
		start -= psz
	}
	return regexAfterWord[text[start:end]]
}

func FindBlockCommentEnd(body string, index int, openTok, closeTok string, nested bool) int {
	size := len(body)
	if !nested {
		rel := strings.Index(body[index+len(openTok):], closeTok)
		if rel < 0 {
			return size
		}
		return index + len(openTok) + rel + len(closeTok)
	}
	depth := 1
	pos := index + len(openTok)
	for pos < size && depth > 0 {
		if strings.HasPrefix(body[pos:], openTok) {
			depth++
			pos += len(openTok)
		} else if strings.HasPrefix(body[pos:], closeTok) {
			depth--
			pos += len(closeTok)
		} else {
			pos++
		}
	}
	return pos
}

func writeMaskedChunk(b *strings.Builder, chunk string, fill byte, spanLines int) {
	if spanLines == 0 {
		for range len(chunk) {
			b.WriteByte(fill)
		}
		return
	}
	for i := range len(chunk) {
		ch := chunk[i]
		if ch == '\r' || ch == '\n' {
			b.WriteByte(ch)
		} else {
			b.WriteByte(fill)
		}
	}
}

func plainSkipEnd(body string, index int, suffix string) int {
	i := index
	n := len(body)
	switch suffix {
	case ".go", ".ts", ".tsx", ".js", ".jsx", ".mjs":
		for i < n {
			switch body[i] {
			case '/', '"', '\'', '`', '\r':
				return i
			}
			i++
		}
		return i
	case ".rs":
		for i < n {
			switch body[i] {
			case '/', '"', '\'', '\r', 'r', 'b':
				return i
			}
			i++
		}
		return i
	case ".py":
		for i < n {
			switch body[i] {
			case '#', '\'', '"', '\r', 'r', 'R', 'b', 'B', 'u', 'U', 'f', 'F':
				return i
			}
			i++
		}
		return i
	case ".ps1":
		for i < n {
			switch body[i] {
			case '#', '<', '\'', '"', '@', '\r':
				return i
			}
			i++
		}
		return i
	case ".sh":
		for i < n {
			switch body[i] {
			case '#', '\'', '"', '$', '\r':
				return i
			}
			i++
		}
		return i
	default:
		return index
	}
}

type tokenKind int

const (
	tokNone tokenKind = iota
	tokLiteral
	tokLineComment
	tokBlockComment
)

func tryLexComment(body string, index int, suffix string, syntax Syntax, hasCR bool) (byte, int, tokenKind) {
	for _, blk := range syntax.Blocks {
		if strings.HasPrefix(body[index:], blk.open) {
			end := FindBlockCommentEnd(body, index, blk.open, blk.close, suffix == ".rs" && blk.open == "/*")
			return ' ', end, tokBlockComment
		}
	}
	spaced := index == 0 || body[index-1] == ' ' || body[index-1] == '\t' || body[index-1] == '\r' || body[index-1] == '\n'
	for _, marker := range syntax.Line {
		if strings.HasPrefix(body[index:], marker) && (!syntax.HashNeedsSpace || marker != "#" || spaced) {
			if !hasCR {
				nl := strings.IndexByte(body[index:], '\n')
				if nl < 0 {
					return ' ', len(body), tokLineComment
				}
				return ' ', index + nl, tokLineComment
			}
			loc := newlineRe.FindStringIndex(body[index:])
			if loc == nil {
				return ' ', len(body), tokLineComment
			}
			return ' ', index + loc[0], tokLineComment
		}
	}
	return 0, 0, tokNone
}

func matchCLikeRegex(body string, index int) int {
	n := len(body)
	if index >= n || body[index] != '/' {
		return -1
	}
	p := index + 1
	matched := false
	for p < n {
		ch := body[p]
		if ch == '/' {
			if !matched {
				return -1
			}
			p++
			for p < n && ((body[p] >= 'A' && body[p] <= 'Z') || (body[p] >= 'a' && body[p] <= 'z')) {
				p++
			}
			return p
		}
		if ch == '\r' || ch == '\n' {
			return -1
		}
		if ch == '\\' {
			if p+1 >= n || body[p+1] == '\n' {
				return -1
			}
			_, sz := utf8.DecodeRuneInString(body[p+1:])
			p += 1 + sz
			matched = true
			continue
		}
		if ch == '[' {
			p++
			closed := false
			for p < n {
				c := body[p]
				if c == ']' {
					p++
					closed = true
					break
				}
				if c == '\r' || c == '\n' {
					return -1
				}
				if c == '\\' {
					if p+1 >= n || body[p+1] == '\n' {
						return -1
					}
					_, sz := utf8.DecodeRuneInString(body[p+1:])
					p += 1 + sz
					continue
				}
				_, sz := utf8.DecodeRuneInString(body[p:])
				p += sz
			}
			if !closed {
				return -1
			}
			matched = true
			continue
		}
		_, sz := utf8.DecodeRuneInString(body[p:])
		p += sz
		matched = true
	}
	return -1
}

func scanQuotedEscaped(body string, index int, quote byte, allowNewline bool) int {
	n := len(body)
	p := index + 1
	for p < n {
		ch := body[p]
		if ch == quote {
			return p + 1
		}
		if !allowNewline && (ch == '\r' || ch == '\n') {
			return -1
		}
		if ch == '\\' {
			if p+1 >= n || body[p+1] == '\n' {
				return -1
			}
			_, sz := utf8.DecodeRuneInString(body[p+1:])
			p += 1 + sz
			continue
		}
		_, sz := utf8.DecodeRuneInString(body[p:])
		p += sz
	}
	return -1
}

func matchStringLiteral(body string, index int, kind stringKind) int {
	n := len(body)
	if index >= n {
		return -1
	}
	switch kind {
	case strGo:
		switch body[index] {
		case '`':
			rel := strings.IndexByte(body[index+1:], '`')
			if rel < 0 {
				return -1
			}
			return index + 1 + rel + 1
		case '"', '\'':
			return scanQuotedEscaped(body, index, body[index], false)
		}
	case strPy:
		p := index
		for count := 0; count < 2 && p < n; count++ {
			switch body[p] {
			case 'r', 'R', 'b', 'B', 'u', 'U', 'f', 'F':
				p++
				continue
			}
			break
		}
		if p >= n {
			return -1
		}
		if strings.HasPrefix(body[p:], `"""`) || strings.HasPrefix(body[p:], `'''`) {
			delim := body[p : p+3]
			q := p + 3
			for q < n {
				if strings.HasPrefix(body[q:], delim) {
					return q + 3
				}
				if body[q] == '\\' && q+1 < n && body[q+1] != '\n' {
					_, sz := utf8.DecodeRuneInString(body[q+1:])
					q += 1 + sz
					continue
				}
				_, sz := utf8.DecodeRuneInString(body[q:])
				q += sz
			}
			return -1
		}
		if body[p] == '"' || body[p] == '\'' {
			return scanQuotedEscaped(body, p, body[p], false)
		}
	case strRust:
		p := index
		if body[p] == 'b' {
			p++
			if p >= n {
				return -1
			}
		}
		if body[p] == 'r' {
			q := p + 1
			hashes := 0
			for q < n && body[q] == '#' {
				hashes++
				q++
			}
			if q < n && body[q] == '"' {
				closeTok := `"` + strings.Repeat("#", hashes)
				search := q + 1
				for search < n {
					rel := strings.Index(body[search:], closeTok)
					if rel < 0 {
						return -1
					}
					end := search + rel + len(closeTok)
					if end < n && body[end] == '"' {
						search = search + rel + 1
						continue
					}
					return end
				}
				return -1
			}
			return -1
		}
		if body[p] == '"' {
			return scanQuotedEscaped(body, p, '"', true)
		}
		if body[p] == '\'' {
			q := p + 1
			if q >= n {
				return -1
			}
			if body[q] == '\\' {
				if q+1 >= n || body[q+1] == '\n' {
					return -1
				}
				_, sz := utf8.DecodeRuneInString(body[q+1:])
				q += 1 + sz
			} else {
				if body[q] == '\'' || body[q] == '\r' || body[q] == '\n' {
					return -1
				}
				_, sz := utf8.DecodeRuneInString(body[q:])
				q += sz
			}
			if q < n && body[q] == '\'' {
				return q + 1
			}
			return -1
		}
	case strCLike:
		switch body[index] {
		case '`', '"', '\'':
			return scanQuotedEscaped(body, index, body[index], true)
		}
	case strShell:
		switch body[index] {
		case '\'':
			rel := strings.IndexByte(body[index+1:], '\'')
			if rel < 0 {
				return -1
			}
			return index + 1 + rel + 1
		case '"':
			return scanQuotedEscaped(body, index, '"', true)
		case '$':
			if index+1 < n && body[index+1] == '\'' {
				return scanQuotedEscaped(body, index+1, '\'', true)
			}
		}
	case strPS1:
		switch body[index] {
		case '@':
			if index+1 < n && (body[index+1] == '\'' || body[index+1] == '"') {
				q := body[index+1]
				p := index + 2
				if p < n && body[p] == '\r' {
					p++
				}
				if p < n && body[p] == '\n' {
					p++
					closeTok := string([]byte{q, '@'})
					if strings.HasPrefix(body[p:], closeTok) {
						return p + 2
					}
					for p < n {
						nl := strings.IndexByte(body[p:], '\n')
						if nl < 0 {
							return -1
						}
						p += nl + 1
						if strings.HasPrefix(body[p:], closeTok) {
							return p + 2
						}
					}
				}
			}
			return -1
		case '\'':
			p := index + 1
			for p < n {
				if body[p] == '\'' {
					if p+1 < n && body[p+1] == '\'' {
						p += 2
						continue
					}
					return p + 1
				}
				p++
			}
			return -1
		case '"':
			p := index + 1
			for p < n {
				ch := body[p]
				if ch == '"' {
					return p + 1
				}
				if ch == '`' {
					if p+1 >= n || body[p+1] == '\n' {
						return -1
					}
					_, sz := utf8.DecodeRuneInString(body[p+1:])
					p += 1 + sz
					continue
				}
				_, sz := utf8.DecodeRuneInString(body[p:])
				p += sz
			}
			return -1
		}
	case strYAML:
		if body[index] == '"' || body[index] == '\'' {
			q := body[index]
			p := index + 1
			for p < n {
				if body[p] == q {
					return p + 1
				}
				if body[p] == '\r' || body[p] == '\n' {
					return -1
				}
				p++
			}
		}
	case strHTML:
		if body[index] == '"' || body[index] == '\'' {
			rel := strings.IndexByte(body[index+1:], body[index])
			if rel < 0 {
				return -1
			}
			return index + 1 + rel + 1
		}
	}
	return -1
}

func tryLexLiteral(body string, index int, syntax Syntax) (byte, int, tokenKind) {
	if syntax.Regex && body[index] == '/' && (index+1 >= len(body) || (body[index+1] != '/' && body[index+1] != '*')) {
		if RegexAllowed(body, index) {
			if end := matchCLikeRegex(body, index); end > index {
				return '~', end, tokLiteral
			}
		}
	}
	if syntax.Strings != strNone {
		r, _ := utf8.DecodeRuneInString(body[index:])
		okStart := !unicode.IsLetter(r) || index == 0
		if !okStart {
			prev, _ := utf8.DecodeLastRuneInString(body[:index])
			okStart = !(unicode.IsLetter(prev) || unicode.IsNumber(prev) || prev == '_')
		}
		if okStart {
			if end := matchStringLiteral(body, index, syntax.Strings); end > index {
				return '"', end, tokLiteral
			}
		}
	}
	return 0, 0, tokNone
}

func pyStrip(s string) string {
	return strings.TrimFunc(s, pyre.IsSpace)
}

func pyRStrip(s string) string {
	return strings.TrimRightFunc(s, pyre.IsSpace)
}

func pyLStrip(s string) string {
	return strings.TrimLeftFunc(s, pyre.IsSpace)
}

func lex(text, suffix string) lexResult {
	body, _ := StripBOM(text)
	syntax := Syntaxes[suffix]
	hasCR := strings.IndexByte(body, '\r') >= 0
	var out strings.Builder
	out.Grow(len(body))
	var comments []Comment
	blockLines := make(map[int]struct{})
	index, size, line := 0, len(body), 1
	for index < size {
		if nextPlain := plainSkipEnd(body, index, suffix); nextPlain > index {
			chunk := body[index:nextPlain]
			out.WriteString(chunk)
			line += strings.Count(chunk, "\n")
			index = nextPlain
			continue
		}
		fill, end, kind := tryLexComment(body, index, suffix, syntax, hasCR)
		if kind == tokNone {
			fill, end, kind = tryLexLiteral(body, index, syntax)
		}
		if kind != tokNone {
			chunk := body[index:end]
			spanLines := strings.Count(chunk, "\n")
			if hasCR {
				spanLines = lineCount(chunk)
			}
			switch kind {
			case tokLineComment:
				comments = append(comments, Comment{
					Start:       index,
					End:         end,
					Line:        line,
					Text:        pyRStrip(chunk),
					LineComment: true,
				})
			case tokBlockComment:
				comments = append(comments, Comment{
					Start:       index,
					End:         end,
					Line:        line,
					Text:        chunk,
					LineComment: false,
				})
				for bl := line - 1; bl < line+spanLines; bl++ {
					blockLines[bl] = struct{}{}
				}
			}
			writeMaskedChunk(&out, chunk, fill, spanLines)
			line += spanLines
			index = end
			continue
		}
		ch := body[index]
		out.WriteByte(ch)
		if ch == '\n' || (ch == '\r' && (index+1 >= size || body[index+1] != '\n')) {
			line++
		}
		index++
	}
	codeMask := out.String()
	rawLines, maskLines, lineOffsets := splitLinesWithOffsets(body, codeMask)
	return lexResult{
		body:              body,
		codeMask:          codeMask,
		comments:          comments,
		rawLines:          rawLines,
		maskLines:         maskLines,
		lineOffsets:       lineOffsets,
		blockCommentLines: blockLines,
	}
}

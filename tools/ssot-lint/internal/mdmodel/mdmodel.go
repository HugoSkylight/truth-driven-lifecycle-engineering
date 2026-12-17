package mdmodel

import (
	"bytes"
	"os"
	"regexp"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/HugoSkylight/truth-driven-lifecycle-engineering/tools/ssot-lint/internal/pyre"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	east "github.com/yuin/goldmark/extension/ast"
	"github.com/yuin/goldmark/text"
)

type Section struct {
	Level        int
	Title        string
	Heading      string
	Line         int
	HeadingStart int
	BodyStart    int
	BodyEnd      int
}

type TableRow struct {
	Cells []string
	Raw   string
	Line  int
}

type Table struct {
	Headers    []string
	Rows       []TableRow
	Malformed  []TableRow
	Line       int
	Start      int
	End        int
	SectionIdx int
}

type CodeBlock struct {
	Info       string
	Lang       string
	Body       string
	Line       int
	Start      int
	End        int
	SectionIdx int
}

type Doc struct {
	Path       string
	Source     []byte
	Sections   []Section
	Tables     []Table
	CodeBlocks []CodeBlock
	lineStarts []int
}

var (
	mdParser      = goldmark.New(goldmark.WithExtensions(extension.Table))
	normHeaderRe  = regexp.MustCompile("[" + pyre.SpaceChars + "`*_]+")
	sepCellRe     = regexp.MustCompile(`^:?-+:?$`)
	strictSepCell = regexp.MustCompile(`^:?-{1,}:?$`)
)

func DecodeText(raw []byte) string {
	if utf8.Valid(raw) {
		return string(raw)
	}
	var b strings.Builder
	b.Grow(len(raw))
	for i := 0; i < len(raw); {
		r, size := utf8.DecodeRune(raw[i:])
		if r != utf8.RuneError || size > 1 {
			b.Write(raw[i : i+size])
			i += size
			continue
		}
		b.WriteRune(utf8.RuneError)
		i += invalidUTF8Subpart(raw[i:])
	}
	return b.String()
}

func invalidUTF8Subpart(raw []byte) int {
	if len(raw) == 0 {
		return 0
	}
	need, lo, hi := 0, byte(0x80), byte(0xbf)
	switch first := raw[0]; {
	case first >= 0xc2 && first <= 0xdf:
		need = 2
	case first == 0xe0:
		need, lo = 3, 0xa0
	case first >= 0xe1 && first <= 0xec, first >= 0xee && first <= 0xef:
		need = 3
	case first == 0xed:
		need, hi = 3, 0x9f
	case first == 0xf0:
		need, lo = 4, 0x90
	case first >= 0xf1 && first <= 0xf3:
		need = 4
	case first == 0xf4:
		need, hi = 4, 0x8f
	default:
		return 1
	}
	if len(raw) < 2 || raw[1] < lo || raw[1] > hi {
		return 1
	}
	n := 2
	for n < need && n < len(raw) && raw[n] >= 0x80 && raw[n] <= 0xbf {
		n++
	}
	return n
}

func ParseFile(path string) (*Doc, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return Parse(path, data), nil
}

func Parse(path string, src []byte) *Doc {
	normalized := normalizeNewlines(src)
	doc := &Doc{
		Path:       path,
		Source:     normalized,
		lineStarts: computeLineStarts(normalized),
	}

	root := mdParser.Parser().Parse(text.NewReader(normalized))
	_ = ast.Walk(root, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		switch node := n.(type) {
		case *ast.Heading:
			if node.Parent() == root {
				doc.addSection(node)
			}
			return ast.WalkSkipChildren, nil
		case *ast.FencedCodeBlock:
			doc.addCodeBlock(node)
			return ast.WalkSkipChildren, nil
		case *east.Table:
			doc.addGoldmarkTable(node)
			return ast.WalkSkipChildren, nil
		case *ast.Paragraph:
			doc.addParagraphTables(node)
			return ast.WalkSkipChildren, nil
		}
		return ast.WalkContinue, nil
	})

	for i := range doc.Sections {
		end := len(normalized)
		for j := i + 1; j < len(doc.Sections); j++ {
			if doc.Sections[j].Level <= doc.Sections[i].Level {
				end = doc.Sections[j].HeadingStart
				break
			}
		}
		doc.Sections[i].BodyEnd = end
	}

	for i := range doc.Tables {
		doc.Tables[i].SectionIdx = doc.findOwningSection(doc.Tables[i].Start)
	}
	for i := range doc.CodeBlocks {
		doc.CodeBlocks[i].SectionIdx = doc.findOwningSection(doc.CodeBlocks[i].Start)
	}

	return doc
}

func (d *Doc) LineAt(offset int) int {
	if offset < 0 {
		return 1
	}
	idx := sort.Search(len(d.lineStarts), func(i int) bool {
		return d.lineStarts[i] > offset
	})
	if idx == 0 {
		return 1
	}
	return idx
}

func (d *Doc) SectionBody(s Section) []byte {
	if s.BodyStart >= s.BodyEnd || s.BodyStart >= len(d.Source) {
		return nil
	}
	return d.Source[s.BodyStart:s.BodyEnd]
}

func (d *Doc) FindSections(heading string) []Section {
	var out []Section
	for _, s := range d.Sections {
		if s.Heading == heading {
			out = append(out, s)
		}
	}
	return out
}

func (d *Doc) TablesInSection(s Section) []Table {
	var out []Table
	for _, tbl := range d.Tables {
		if tbl.Start >= s.BodyStart && tbl.Start < s.BodyEnd {
			out = append(out, tbl)
		}
	}
	return out
}

func (d *Doc) CodeBlocksInSection(s Section) []CodeBlock {
	var out []CodeBlock
	for _, cb := range d.CodeBlocks {
		if cb.Start >= s.BodyStart && cb.Start < s.BodyEnd {
			out = append(out, cb)
		}
	}
	return out
}

func (d *Doc) InCodeBlock(offset int) bool {
	for _, cb := range d.CodeBlocks {
		if offset >= cb.Start && offset < cb.End {
			return true
		}
	}
	return false
}

func NormalizeHeader(value string) string {
	return strings.ToLower(normHeaderRe.ReplaceAllString(strings.TrimSpace(value), " "))
}

func IsSeparatorCell(value string) bool {
	return sepCellRe.MatchString(value)
}

func SplitTableCells(line string, requireLeadingPipe bool) []string {
	trimmed := strings.TrimSpace(line)
	if trimmed == "" {
		return nil
	}
	hasLeading := trimmed[0] == '|'
	if requireLeadingPipe && !hasLeading {
		return nil
	}
	if hasLeading {
		trimmed = trimmed[1:]
	}
	if len(trimmed) == 0 {
		return nil
	}
	if endsWithUnescapedPipe(trimmed) {
		trimmed = trimmed[:len(trimmed)-1]
	}

	var cells []string
	var buf strings.Builder
	for i := 0; i < len(trimmed); i++ {
		if trimmed[i] == '\\' && i+1 < len(trimmed) && trimmed[i+1] == '|' {
			buf.WriteByte('|')
			i++
			continue
		}
		if trimmed[i] == '|' {
			cells = append(cells, strings.TrimSpace(buf.String()))
			buf.Reset()
			continue
		}
		buf.WriteByte(trimmed[i])
	}
	cells = append(cells, strings.TrimSpace(buf.String()))
	return cells
}

func endsWithUnescapedPipe(s string) bool {
	if len(s) == 0 || s[len(s)-1] != '|' {
		return false
	}
	backslashes := 0
	for i := len(s) - 2; i >= 0 && s[i] == '\\'; i-- {
		backslashes++
	}
	return backslashes%2 == 0
}

func (d *Doc) addSection(node *ast.Heading) {
	pos := node.Pos()
	if pos < 0 && node.Lines().Len() > 0 {
		pos = node.Lines().At(0).Start
	}
	if pos < 0 {
		return
	}
	headingStart := d.lineStartOf(pos)
	lastPos := pos
	if n := node.Lines().Len(); n > 0 {
		lastSeg := node.Lines().At(n - 1)
		if lastSeg.Stop > lastPos {
			lastPos = lastSeg.Stop
			if lastPos > headingStart && lastPos <= len(d.Source) && d.Source[lastPos-1] == '\n' {
				lastPos--
			}
		}
	}
	lineEnd := d.lineEndOf(lastPos)
	rawLine := strings.TrimSpace(string(d.Source[headingStart:lineEnd]))
	bodyStart := d.afterLine(lineEnd)

	if !strings.HasPrefix(rawLine, "#") && bodyStart < len(d.Source) {
		underlineEnd := d.lineEndOf(bodyStart)
		underline := strings.TrimSpace(string(d.Source[bodyStart:underlineEnd]))
		if isSetextUnderline(underline) {
			bodyStart = d.afterLine(underlineEnd)
		}
	}

	title := extractHeadingTitle(rawLine)
	d.Sections = append(d.Sections, Section{
		Level:        node.Level,
		Title:        title,
		Heading:      rawLine,
		Line:         d.LineAt(headingStart),
		HeadingStart: headingStart,
		BodyStart:    bodyStart,
	})
}

func (d *Doc) addCodeBlock(node *ast.FencedCodeBlock) {
	pos := node.Pos()
	if pos < 0 {
		if node.Info != nil {
			pos = node.Info.Segment.Start
		} else if node.Lines().Len() > 0 {
			pos = node.Lines().At(0).Start
		}
	}
	if pos < 0 {
		return
	}
	start := d.lineStartOf(pos)
	openEnd := d.lineEndOf(start)
	openLine := string(d.Source[start:openEnd])
	fenceChar, fenceLen := parseOpeningFence(openLine)

	var info, lang string
	if node.Info != nil {
		info = strings.TrimSpace(string(node.Info.Segment.Value(d.Source)))
		if fields := strings.Fields(info); len(fields) > 0 {
			lang = fields[0]
		}
	}

	var body strings.Builder
	lastBodyEnd := d.afterLine(openEnd)
	for i := range node.Lines().Len() {
		seg := node.Lines().At(i)
		body.Write(seg.Value(d.Source))
		if seg.Stop > lastBodyEnd {
			lastBodyEnd = seg.Stop
		}
	}

	end := lastBodyEnd
	if end < len(d.Source) {
		closeLineEnd := d.lineEndOf(end)
		closeLine := string(d.Source[end:closeLineEnd])
		if isClosingFence(closeLine, fenceChar, fenceLen) {
			end = d.afterLine(closeLineEnd)
		}
	}

	d.CodeBlocks = append(d.CodeBlocks, CodeBlock{
		Info:  info,
		Lang:  lang,
		Body:  body.String(),
		Line:  d.LineAt(start),
		Start: start,
		End:   end,
	})
}

func (d *Doc) addGoldmarkTable(node *east.Table) {
	first := node.FirstChild()
	last := node.LastChild()
	if first == nil || last == nil {
		return
	}
	startPos := first.Pos()
	if startPos < 0 {
		startPos = node.Pos()
	}
	endPos := last.Pos()
	if endPos < startPos {
		endPos = startPos
	}
	start := d.lineStartOf(startPos)
	end := d.afterLine(d.lineEndOf(endPos))
	if first == last && end < len(d.Source) {
		end = d.afterLine(d.lineEndOf(end))
	}

	rawLines := splitRangeLines(d.Source, start, end)
	if len(rawLines) < 2 {
		return
	}

	headers := SplitTableCells(rawLines[0].text, false)
	if len(headers) == 0 {
		return
	}
	width := len(headers)
	tbl := Table{
		Headers: headers,
		Line:    d.LineAt(rawLines[0].start),
		Start:   rawLines[0].start,
		End:     end,
	}

	sepCells := SplitTableCells(rawLines[1].text, false)
	if len(sepCells) != width {
		tbl.Malformed = append(tbl.Malformed, TableRow{
			Cells: sepCells,
			Raw:   rawLines[1].text,
			Line:  d.LineAt(rawLines[1].start),
		})
	}

	for _, rl := range rawLines[2:] {
		cells := SplitTableCells(rl.text, false)
		row := TableRow{
			Cells: cells,
			Raw:   rl.text,
			Line:  d.LineAt(rl.start),
		}
		if len(cells) == width {
			tbl.Rows = append(tbl.Rows, row)
		} else {
			tbl.Malformed = append(tbl.Malformed, row)
		}
	}
	d.Tables = append(d.Tables, tbl)
}

func (d *Doc) addParagraphTables(node *ast.Paragraph) {
	lines := node.Lines()
	if lines.Len() < 2 {
		return
	}
	i := 0
	for i < lines.Len() {
		seg := lines.At(i)
		lineStart := d.lineStartOf(seg.Start)
		lineEnd := d.lineEndOf(seg.Start)
		textLine := string(d.Source[lineStart:lineEnd])
		if !strings.HasPrefix(strings.TrimLeft(textLine, " \t"), "|") {
			i++
			continue
		}
		block := []rawLine{{start: lineStart, end: lineEnd, text: textLine}}
		j := i + 1
		for j < lines.Len() {
			s := lines.At(j)
			ls := d.lineStartOf(s.Start)
			le := d.lineEndOf(s.Start)
			tl := string(d.Source[ls:le])
			if !strings.HasPrefix(strings.TrimLeft(tl, " \t"), "|") {
				break
			}
			block = append(block, rawLine{start: ls, end: le, text: tl})
			j++
		}
		i = j

		if len(block) < 2 {
			continue
		}
		headers := SplitTableCells(block[0].text, true)
		sepCells := SplitTableCells(block[1].text, true)
		if len(headers) == 0 || !isSeparatorRow(sepCells) {
			continue
		}
		width := len(headers)
		tbl := Table{
			Headers: headers,
			Line:    d.LineAt(block[0].start),
			Start:   block[0].start,
			End:     d.afterLine(block[len(block)-1].end),
		}
		if len(sepCells) != width {
			tbl.Malformed = append(tbl.Malformed, TableRow{
				Cells: sepCells,
				Raw:   block[1].text,
				Line:  d.LineAt(block[1].start),
			})
		}
		for _, rl := range block[2:] {
			cells := SplitTableCells(rl.text, true)
			row := TableRow{
				Cells: cells,
				Raw:   rl.text,
				Line:  d.LineAt(rl.start),
			}
			if len(cells) == width {
				tbl.Rows = append(tbl.Rows, row)
			} else {
				tbl.Malformed = append(tbl.Malformed, row)
			}
		}
		d.Tables = append(d.Tables, tbl)
	}
}

func (d *Doc) findOwningSection(offset int) int {
	owner := -1
	for i, s := range d.Sections {
		if offset >= s.BodyStart && offset < s.BodyEnd {
			owner = i
		}
	}
	return owner
}

type rawLine struct {
	start int
	end   int
	text  string
}

func splitRangeLines(src []byte, start, end int) []rawLine {
	var out []rawLine
	pos := start
	for pos < end {
		nl := bytes.IndexByte(src[pos:end], '\n')
		var lineEnd int
		var next int
		if nl < 0 {
			lineEnd = end
			next = end
		} else {
			lineEnd = pos + nl
			next = lineEnd + 1
		}
		out = append(out, rawLine{start: pos, end: lineEnd, text: string(src[pos:lineEnd])})
		pos = next
	}
	return out
}

func (d *Doc) lineStartOf(offset int) int {
	if offset <= 0 {
		return 0
	}
	if offset > len(d.Source) {
		offset = len(d.Source)
	}
	idx := bytes.LastIndexByte(d.Source[:offset], '\n')
	if idx < 0 {
		return 0
	}
	return idx + 1
}

func (d *Doc) lineEndOf(offset int) int {
	if offset < 0 {
		offset = 0
	}
	if offset >= len(d.Source) {
		return len(d.Source)
	}
	idx := bytes.IndexByte(d.Source[offset:], '\n')
	if idx < 0 {
		return len(d.Source)
	}
	return offset + idx
}

func (d *Doc) afterLine(lineEnd int) int {
	if lineEnd < len(d.Source) && d.Source[lineEnd] == '\n' {
		return lineEnd + 1
	}
	return lineEnd
}

func normalizeNewlines(src []byte) []byte {
	if bytes.IndexByte(src, '\r') < 0 {
		return src
	}
	out := make([]byte, 0, len(src))
	for i := 0; i < len(src); i++ {
		if src[i] == '\r' {
			out = append(out, '\n')
			if i+1 < len(src) && src[i+1] == '\n' {
				i++
			}
			continue
		}
		out = append(out, src[i])
	}
	return out
}

func computeLineStarts(src []byte) []int {
	starts := []int{0}
	for i, b := range src {
		if b == '\n' && i+1 < len(src) {
			starts = append(starts, i+1)
		}
	}
	return starts
}

func extractHeadingTitle(rawLine string) string {
	s := strings.TrimSpace(rawLine)
	if !strings.HasPrefix(s, "#") {
		return s
	}
	s = strings.TrimLeft(s, "#")
	s = strings.TrimSpace(s)
	trimmed := strings.TrimRight(s, "#")
	if len(trimmed) < len(s) && (trimmed == "" || trimmed[len(trimmed)-1] == ' ' || trimmed[len(trimmed)-1] == '\t') {
		s = strings.TrimSpace(trimmed)
	}
	return s
}

func isSetextUnderline(s string) bool {
	if s == "" {
		return false
	}
	ch := s[0]
	if ch != '=' && ch != '-' {
		return false
	}
	for i := 1; i < len(s); i++ {
		if s[i] != ch {
			return false
		}
	}
	return true
}

func parseOpeningFence(line string) (byte, int) {
	s := strings.TrimLeft(line, " \t")
	if len(s) < 3 || (s[0] != '`' && s[0] != '~') {
		return 0, 0
	}
	ch := s[0]
	n := 0
	for n < len(s) && s[n] == ch {
		n++
	}
	return ch, n
}

func isClosingFence(line string, fenceChar byte, minLen int) bool {
	if fenceChar == 0 || minLen < 3 {
		return false
	}
	s := strings.TrimLeft(line, " \t")
	n := 0
	for n < len(s) && s[n] == fenceChar {
		n++
	}
	return n >= minLen && strings.TrimSpace(s[n:]) == ""
}

func isSeparatorRow(cells []string) bool {
	if len(cells) == 0 {
		return false
	}
	for _, c := range cells {
		if !strictSepCell.MatchString(c) {
			return false
		}
	}
	return true
}

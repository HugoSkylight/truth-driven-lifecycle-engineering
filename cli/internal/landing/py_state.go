package landing

import (
	"math/big"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

type pyTokKind uint8

const (
	pyTokEOF pyTokKind = iota
	pyTokNewline
	pyTokIndent
	pyTokDedent
	pyTokIdent
	pyTokNumber
	pyTokString
	pyTokFString
	pyTokOp
)

type pyTok struct {
	kind     pyTokKind
	text     string
	strVal   string
	isBytes  bool
	isRaw    bool
	isTriple bool
}

func pyIdentStart(r rune) bool {
	return r == '_' || unicode.IsLetter(r) || unicode.Is(unicode.Other_ID_Start, r)
}

func pyIdentContinue(r rune) bool {
	return pyIdentStart(r) || unicode.IsDigit(r) || unicode.Is(unicode.Mn, r) || unicode.Is(unicode.Mc, r) || unicode.Is(unicode.Pc, r) || unicode.Is(unicode.Other_ID_Continue, r)
}

func pyLex(src string) ([]pyTok, bool) {
	src = strings.TrimPrefix(src, "\ufeff")
	var toks []pyTok
	indents := []int{0}
	parenDepth := 0
	atLineStart := true
	pos, size := 0, len(src)

	for pos < size {
		if atLineStart && parenDepth == 0 {
			col := 0
			scan := pos
		scanIndent:
			for scan < size {
				switch src[scan] {
				case ' ':
					col++
					scan++
				case '\t':
					col = (col/8 + 1) * 8
					scan++
				case '\f':
					col = 0
					scan++
				default:
					break scanIndent
				}
			}
			if scan >= size {
				break
			}
			if src[scan] == '#' {
				nl := strings.IndexAny(src[scan:], "\r\n")
				if nl < 0 {
					break
				}
				pos = scan + nl
				if src[pos] == '\r' && pos+1 < size && src[pos+1] == '\n' {
					pos += 2
				} else {
					pos++
				}
				continue
			}
			if src[scan] == '\r' || src[scan] == '\n' {
				if src[scan] == '\r' && scan+1 < size && src[scan+1] == '\n' {
					pos = scan + 2
				} else {
					pos = scan + 1
				}
				continue
			}
			pos = scan
			atLineStart = false
			top := indents[len(indents)-1]
			if col > top {
				indents = append(indents, col)
				toks = append(toks, pyTok{kind: pyTokIndent})
			} else if col < top {
				for len(indents) > 1 && indents[len(indents)-1] > col {
					indents = indents[:len(indents)-1]
					toks = append(toks, pyTok{kind: pyTokDedent})
				}
				if indents[len(indents)-1] != col {
					return nil, false
				}
			}
		}

		ch := src[pos]
		if ch == ' ' || ch == '\t' || ch == '\f' {
			pos++
			continue
		}
		if ch == '\\' {
			nxt := pos + 1
			if nxt < size && src[nxt] == '\r' {
				nxt++
			}
			if nxt < size && src[nxt] == '\n' {
				pos = nxt + 1
				continue
			}
			return nil, false
		}
		if ch == '#' {
			nl := strings.IndexAny(src[pos:], "\r\n")
			if nl < 0 {
				pos = size
			} else {
				pos += nl
			}
			continue
		}
		if ch == '\r' || ch == '\n' {
			if ch == '\r' && pos+1 < size && src[pos+1] == '\n' {
				pos += 2
			} else {
				pos++
			}
			if parenDepth == 0 {
				if len(toks) > 0 && toks[len(toks)-1].kind != pyTokNewline && toks[len(toks)-1].kind != pyTokIndent && toks[len(toks)-1].kind != pyTokDedent {
					toks = append(toks, pyTok{kind: pyTokNewline})
				}
				atLineStart = true
			}
			continue
		}

		if tok, nextPos, ok, matched := pyLexString(src, pos); matched {
			if !ok {
				return nil, false
			}
			toks = append(toks, tok)
			pos = nextPos
			continue
		}

		if (ch >= '0' && ch <= '9') || (ch == '.' && pos+1 < size && src[pos+1] >= '0' && src[pos+1] <= '9') {
			end := pyScanNumber(src, pos)
			toks = append(toks, pyTok{kind: pyTokNumber, text: src[pos:end]})
			pos = end
			continue
		}

		r, sz := utf8.DecodeRuneInString(src[pos:])
		if pyIdentStart(r) {
			end := pos + sz
			for end < size {
				nr, nsz := utf8.DecodeRuneInString(src[end:])
				if !pyIdentContinue(nr) {
					break
				}
				end += nsz
			}
			toks = append(toks, pyTok{kind: pyTokIdent, text: src[pos:end]})
			pos = end
			continue
		}

		op, opLen := pyScanOp(src, pos)
		if opLen == 0 {
			return nil, false
		}
		switch op {
		case "(", "[", "{":
			parenDepth++
		case ")", "]", "}":
			if parenDepth == 0 {
				return nil, false
			}
			parenDepth--
		}
		toks = append(toks, pyTok{kind: pyTokOp, text: op})
		pos += opLen
	}

	if parenDepth != 0 {
		return nil, false
	}
	if len(toks) > 0 && toks[len(toks)-1].kind != pyTokNewline && toks[len(toks)-1].kind != pyTokDedent {
		toks = append(toks, pyTok{kind: pyTokNewline})
	}
	for len(indents) > 1 {
		indents = indents[:len(indents)-1]
		toks = append(toks, pyTok{kind: pyTokDedent})
	}
	toks = append(toks, pyTok{kind: pyTokEOF})
	return toks, true
}

func pyLexString(src string, pos int) (pyTok, int, bool, bool) {
	size := len(src)
	cur := pos
	isRaw, isBytes, isFStr := false, false, false
	for cur < size && cur-pos < 2 {
		switch src[cur] {
		case 'r', 'R':
			if isRaw {
				return pyTok{}, pos, false, false
			}
			isRaw = true
			cur++
		case 'b', 'B':
			if isBytes || isFStr {
				return pyTok{}, pos, false, false
			}
			isBytes = true
			cur++
		case 'f', 'F', 't', 'T':
			if isFStr || isBytes {
				return pyTok{}, pos, false, false
			}
			isFStr = true
			cur++
		case 'u', 'U':
			if cur > pos {
				return pyTok{}, pos, false, false
			}
			cur++
		default:
			goto checkQuote
		}
	}
checkQuote:
	if cur >= size || (src[cur] != '\'' && src[cur] != '"') {
		return pyTok{}, pos, false, false
	}
	q := src[cur]
	triple := cur+2 < size && src[cur+1] == q && src[cur+2] == q
	qLen := 1
	if triple {
		qLen = 3
	}
	bodyStart := cur + qLen
	scan := bodyStart
	if isFStr {
		end, ok := pyScanFStringEnd(src, scan, q, triple)
		if !ok {
			return pyTok{}, pos, false, true
		}
		return pyTok{kind: pyTokFString, text: src[pos:end], isRaw: isRaw, isTriple: triple}, end, true, true
	}
	for scan < size {
		ch := src[scan]
		if !triple && (ch == '\r' || ch == '\n') {
			return pyTok{}, pos, false, true
		}
		if ch == '\\' {
			if scan+1 >= size {
				return pyTok{}, pos, false, true
			}
			if src[scan+1] == '\r' && scan+2 < size && src[scan+2] == '\n' {
				scan += 3
			} else {
				scan += 2
			}
			continue
		}
		if triple {
			if ch == q && scan+2 < size && src[scan+1] == q && src[scan+2] == q {
				rawBody := src[bodyStart:scan]
				val := rawBody
				if !isRaw {
					if u, ok := unescapePythonString(string(q) + rawBody + string(q)); ok {
						val = u
					}
				}
				return pyTok{kind: pyTokString, text: src[pos : scan+3], strVal: val, isBytes: isBytes, isRaw: isRaw, isTriple: true}, scan + 3, true, true
			}
			scan++
			continue
		}
		if ch == q {
			rawBody := src[bodyStart:scan]
			val := rawBody
			if !isRaw {
				if u, ok := unescapePythonString(src[cur : scan+1]); ok {
					val = u
				}
			}
			return pyTok{kind: pyTokString, text: src[pos : scan+1], strVal: val, isBytes: isBytes, isRaw: isRaw}, scan + 1, true, true
		}
		scan++
	}
	return pyTok{}, pos, false, true
}

func pyScanFStringEnd(src string, scan int, q byte, triple bool) (int, bool) {
	size := len(src)
	for scan < size {
		ch := src[scan]
		if !triple && (ch == '\r' || ch == '\n') {
			return 0, false
		}
		if ch == '\\' {
			if scan+1 >= size {
				return 0, false
			}
			scan += 2
			continue
		}
		if ch == '{' {
			if scan+1 < size && src[scan+1] == '{' {
				scan += 2
				continue
			}
			endExpr, ok := pyScanFStringExpr(src, scan+1)
			if !ok {
				return 0, false
			}
			scan = endExpr
			continue
		}
		if triple {
			if ch == q && scan+2 < size && src[scan+1] == q && src[scan+2] == q {
				return scan + 3, true
			}
			scan++
			continue
		}
		if ch == q {
			return scan + 1, true
		}
		scan++
	}
	return 0, false
}

func pyScanFStringExpr(src string, pos int) (int, bool) {
	size := len(src)
	depth := 1
	for pos < size && depth > 0 {
		ch := src[pos]
		if ch == '#' {
			nl := strings.IndexAny(src[pos:], "\r\n")
			if nl < 0 {
				return 0, false
			}
			pos += nl
			continue
		}
		if _, nextPos, ok, matched := pyLexString(src, pos); matched {
			if !ok {
				return 0, false
			}
			pos = nextPos
			continue
		}
		switch ch {
		case '{', '(', '[':
			depth++
		case '}', ')', ']':
			depth--
		}
		pos++
	}
	return pos, depth == 0
}

func pyScanNumber(src string, pos int) int {
	size := len(src)
	cur := pos
	if cur+1 < size && src[cur] == '0' && (src[cur+1] == 'x' || src[cur+1] == 'X' || src[cur+1] == 'o' || src[cur+1] == 'O' || src[cur+1] == 'b' || src[cur+1] == 'B') {
		cur += 2
		for cur < size && isHexOrUnderscore(src[cur]) {
			cur++
		}
		return cur
	}
	for cur < size && ((src[cur] >= '0' && src[cur] <= '9') || src[cur] == '_') {
		cur++
	}
	if cur < size && src[cur] == '.' {
		cur++
		for cur < size && ((src[cur] >= '0' && src[cur] <= '9') || src[cur] == '_') {
			cur++
		}
	}
	if cur < size && (src[cur] == 'e' || src[cur] == 'E') {
		nxt := cur + 1
		if nxt < size && (src[nxt] == '+' || src[nxt] == '-') {
			nxt++
		}
		if nxt < size && src[nxt] >= '0' && src[nxt] <= '9' {
			cur = nxt
			for cur < size && ((src[cur] >= '0' && src[cur] <= '9') || src[cur] == '_') {
				cur++
			}
		}
	}
	if cur < size && (src[cur] == 'j' || src[cur] == 'J') {
		cur++
	}
	return cur
}

var pyThreeOps = []string{"...", "//=", "**=", ">>=", "<<="}
var pyTwoOps = []string{"==", "!=", "<=", ">=", "//", "**", "<<", ">>", "->", ":=", "+=", "-=", "*=", "/=", "%=", "&=", "|=", "^=", "@="}

func pyScanOp(src string, pos int) (string, int) {
	rem := src[pos:]
	for _, op := range pyThreeOps {
		if strings.HasPrefix(rem, op) {
			return op, 3
		}
	}
	for _, op := range pyTwoOps {
		if strings.HasPrefix(rem, op) {
			return op, 2
		}
	}
	ch := src[pos]
	if strings.IndexByte("+-*/%@&|^~<>=()[]{}:,.;!?", ch) >= 0 {
		return string(ch), 1
	}
	return "", 0
}

type pyStmt interface {
	pyStmtNode()
}

type pyExpr interface {
	pyExprNode()
}

type pyModule struct {
	body []pyStmt
}

type pyFuncDef struct {
	name       string
	decorators []pyExpr
	body       []pyStmt
}

type pyClassDef struct {
	name       string
	decorators []pyExpr
	bases      []pyExpr
	body       []pyStmt
}

type pyAssignStmt struct {
	targetNames []string
	value       pyExpr
	extraExprs  []pyExpr
}

type pyExprStmt struct {
	expr pyExpr
}

type pyPassStmt struct{}

type pyAssertStmt struct {
	test pyExpr
	msg  pyExpr
}

type pyRaiseStmt struct {
	exc   pyExpr
	cause pyExpr
}

type pyReturnStmt struct {
	value pyExpr
}

type pyBranchStmt struct {
	isBranch bool
	exprs    []pyExpr
	body     []pyStmt
}

type pySimpleStmt struct {
	exprs []pyExpr
}

func (*pyFuncDef) pyStmtNode()    {}
func (*pyClassDef) pyStmtNode()   {}
func (*pyAssignStmt) pyStmtNode() {}
func (*pyExprStmt) pyStmtNode()   {}
func (*pyPassStmt) pyStmtNode()   {}
func (*pyAssertStmt) pyStmtNode() {}
func (*pyRaiseStmt) pyStmtNode()  {}
func (*pyReturnStmt) pyStmtNode() {}
func (*pyBranchStmt) pyStmtNode() {}
func (*pySimpleStmt) pyStmtNode() {}

type pyConstExpr struct {
	val        constVal
	isEllipsis bool
	isStrLit   bool
}

type pyNameExpr struct {
	id string
}

type pyAttrExpr struct {
	value pyExpr
	attr  string
}

type pyKeyword struct {
	name  string
	value pyExpr
}

type pyCallExpr struct {
	fn       pyExpr
	args     []pyExpr
	keywords []pyKeyword
}

type pyUnaryExpr struct {
	op      string
	operand pyExpr
}

type pyBinExpr struct {
	op    string
	left  pyExpr
	right pyExpr
}

type pyBoolExpr struct {
	op     string
	values []pyExpr
}

type pyCompareExpr struct {
	left        pyExpr
	ops         []string
	comparators []pyExpr
}

type pySeqExpr struct {
	kind       constKind
	elts       []pyExpr
	hasStarred bool
}

type pyDictExpr struct {
	keys   []pyExpr
	values []pyExpr
}

type pyLambdaExpr struct {
	body pyExpr
}

type pyOtherExpr struct {
	children []pyExpr
}

func (*pyConstExpr) pyExprNode()   {}
func (*pyNameExpr) pyExprNode()    {}
func (*pyAttrExpr) pyExprNode()    {}
func (*pyCallExpr) pyExprNode()    {}
func (*pyUnaryExpr) pyExprNode()   {}
func (*pyBinExpr) pyExprNode()     {}
func (*pyBoolExpr) pyExprNode()    {}
func (*pyCompareExpr) pyExprNode() {}
func (*pySeqExpr) pyExprNode()     {}
func (*pyDictExpr) pyExprNode()    {}
func (*pyLambdaExpr) pyExprNode()  {}
func (*pyOtherExpr) pyExprNode()   {}

type pyParser struct {
	toks   []pyTok
	pos    int
	failed bool
}

func (p *pyParser) peek() pyTok {
	if p.pos >= len(p.toks) {
		return pyTok{kind: pyTokEOF}
	}
	return p.toks[p.pos]
}

func (p *pyParser) peekAt(offset int) pyTok {
	idx := p.pos + offset
	if idx < 0 || idx >= len(p.toks) {
		return pyTok{kind: pyTokEOF}
	}
	return p.toks[idx]
}

func (p *pyParser) next() pyTok {
	t := p.peek()
	if p.pos < len(p.toks) {
		p.pos++
	}
	return t
}

func (p *pyParser) isOp(op string) bool {
	t := p.peek()
	return t.kind == pyTokOp && t.text == op
}

func (p *pyParser) isIdent(kw string) bool {
	t := p.peek()
	return t.kind == pyTokIdent && t.text == kw
}

func (p *pyParser) matchOp(op string) bool {
	if p.isOp(op) {
		p.pos++
		return true
	}
	return false
}

func (p *pyParser) matchIdent(kw string) bool {
	if p.isIdent(kw) {
		p.pos++
		return true
	}
	return false
}

func (p *pyParser) skipNewlines() {
	for p.peek().kind == pyTokNewline {
		p.pos++
	}
}

func pyParse(src string) *pyModule {
	toks, ok := pyLex(src)
	if !ok {
		return nil
	}
	p := &pyParser{toks: toks}
	mod := &pyModule{}
	for p.peek().kind != pyTokEOF && !p.failed {
		if p.peek().kind == pyTokNewline {
			p.pos++
			continue
		}
		if p.peek().kind == pyTokDedent || p.peek().kind == pyTokIndent {
			return nil
		}
		stmts := p.parseStmt()
		if p.failed {
			return nil
		}
		mod.body = append(mod.body, stmts...)
	}
	if p.failed {
		return nil
	}
	return mod
}

func (p *pyParser) parseStmt() []pyStmt {
	if p.isOp("@") {
		return []pyStmt{p.parseDecorated()}
	}
	if p.isIdent("def") || (p.isIdent("async") && p.peekAt(1).kind == pyTokIdent && p.peekAt(1).text == "def") {
		return []pyStmt{p.parseFuncDef(nil)}
	}
	if p.isIdent("class") {
		return []pyStmt{p.parseClassDef(nil)}
	}
	if p.isIdent("if") {
		return []pyStmt{p.parseIfStmt()}
	}
	if p.isIdent("for") || (p.isIdent("async") && p.peekAt(1).kind == pyTokIdent && p.peekAt(1).text == "for") {
		return []pyStmt{p.parseForStmt()}
	}
	if p.isIdent("while") {
		return []pyStmt{p.parseWhileStmt()}
	}
	if p.isIdent("try") {
		return []pyStmt{p.parseTryStmt()}
	}
	if p.isIdent("with") || (p.isIdent("async") && p.peekAt(1).kind == pyTokIdent && p.peekAt(1).text == "with") {
		return []pyStmt{p.parseWithStmt()}
	}
	if p.isIdent("match") && p.looksLikeMatchStmt() {
		return []pyStmt{p.parseMatchStmt()}
	}
	return p.parseSimpleStmts()
}

func (p *pyParser) looksLikeMatchStmt() bool {
	depth := 0
	for i := p.pos + 1; i < len(p.toks); i++ {
		t := p.toks[i]
		if t.kind == pyTokNewline || t.kind == pyTokEOF {
			return false
		}
		if t.kind == pyTokOp {
			switch t.text {
			case "(", "[", "{":
				depth++
			case ")", "]", "}":
				depth--
			case ":":
				if depth == 0 && i+1 < len(p.toks) && p.toks[i+1].kind == pyTokNewline {
					return true
				}
			}
		}
	}
	return false
}

func (p *pyParser) parseDecorated() pyStmt {
	var decs []pyExpr
	for p.matchOp("@") {
		dec := p.parseExpr()
		if dec != nil {
			decs = append(decs, dec)
		}
		p.skipToNewline()
		p.skipNewlines()
	}
	if p.isIdent("def") || (p.isIdent("async") && p.peekAt(1).kind == pyTokIdent && p.peekAt(1).text == "def") {
		return p.parseFuncDef(decs)
	}
	if p.isIdent("class") {
		return p.parseClassDef(decs)
	}
	p.failed = true
	return nil
}

func pyValidParams(toks []pyTok) bool {
	sawDefault, keywordOnly := false, false
	depth, start := 0, 0
	check := func(end int) bool {
		if start == end {
			return true
		}
		first := toks[start].text
		if first == "/" {
			return true
		}
		if first == "*" {
			keywordOnly = true
			return true
		}
		if first == "**" {
			return true
		}
		hasDefault := false
		for i := start; i < end; i++ {
			if toks[i].kind == pyTokOp && toks[i].text == "=" {
				hasDefault = true
				break
			}
		}
		if hasDefault {
			sawDefault = true
			return true
		}
		return !sawDefault || keywordOnly
	}
	for i, tok := range toks {
		if tok.kind == pyTokOp {
			switch tok.text {
			case "(", "[", "{":
				depth++
			case ")", "]", "}":
				depth--
			case ",":
				if depth == 0 {
					if !check(i) {
						return false
					}
					start = i + 1
				}
			}
		}
	}
	return check(len(toks))
}

func (p *pyParser) parseFuncDef(decs []pyExpr) pyStmt {
	p.matchIdent("async")
	if !p.matchIdent("def") {
		p.failed = true
		return nil
	}
	nameTok := p.next()
	if nameTok.kind != pyTokIdent {
		p.failed = true
		return nil
	}
	if p.isOp("[") {
		p.skipBalanced("[", "]")
	}
	if !p.isOp("(") {
		p.failed = true
		return nil
	}
	start := p.pos + 1
	p.skipBalanced("(", ")")
	if p.pos == 0 || p.toks[p.pos-1].text != ")" || !pyValidParams(p.toks[start:p.pos-1]) {
		p.failed = true
		return nil
	}
	if p.matchOp("->") {
		p.skipUntilColon()
	}
	if !p.matchOp(":") {
		p.failed = true
		return nil
	}
	body := p.parseSuite()
	return &pyFuncDef{name: nameTok.text, decorators: decs, body: body}
}

func (p *pyParser) parseClassDef(decs []pyExpr) pyStmt {
	if !p.matchIdent("class") {
		p.failed = true
		return nil
	}
	nameTok := p.next()
	if nameTok.kind != pyTokIdent {
		p.failed = true
		return nil
	}
	if p.isOp("[") {
		p.skipBalanced("[", "]")
	}
	var bases []pyExpr
	if p.matchOp("(") {
		for !p.isOp(")") && p.peek().kind != pyTokEOF && !p.failed {
			if p.peek().kind == pyTokIdent && p.peekAt(1).kind == pyTokOp && p.peekAt(1).text == "=" {
				p.pos += 2
				_ = p.parseExpr()
			} else if p.matchOp("**") {
				_ = p.parseExpr()
			} else if p.matchOp("*") {
				if e := p.parseExpr(); e != nil {
					bases = append(bases, e)
				}
			} else {
				if e := p.parseExpr(); e != nil {
					bases = append(bases, e)
				}
			}
			if !p.matchOp(",") {
				break
			}
		}
		if !p.matchOp(")") {
			p.failed = true
			return nil
		}
	}
	if !p.matchOp(":") {
		p.failed = true
		return nil
	}
	body := p.parseSuite()
	return &pyClassDef{name: nameTok.text, decorators: decs, bases: bases, body: body}
}

func (p *pyParser) parseIfStmt() pyStmt {
	br := &pyBranchStmt{isBranch: true}
	p.matchIdent("if")
	if cond := p.parseExpr(); cond != nil {
		br.exprs = append(br.exprs, cond)
	}
	if !p.matchOp(":") {
		p.failed = true
		return br
	}
	br.body = append(br.body, p.parseSuite()...)
	for p.isIdent("elif") {
		p.pos++
		if cond := p.parseExpr(); cond != nil {
			br.exprs = append(br.exprs, cond)
		}
		if !p.matchOp(":") {
			p.failed = true
			return br
		}
		br.body = append(br.body, p.parseSuite()...)
	}
	if p.matchIdent("else") {
		if !p.matchOp(":") {
			p.failed = true
			return br
		}
		br.body = append(br.body, p.parseSuite()...)
	}
	return br
}

func (p *pyParser) parseForStmt() pyStmt {
	br := &pyBranchStmt{isBranch: true}
	p.matchIdent("async")
	p.matchIdent("for")
	p.parseTargetExprs(&br.exprs)
	if !p.matchIdent("in") {
		p.failed = true
		return br
	}
	if iter := p.parseExprList(); iter != nil {
		br.exprs = append(br.exprs, iter)
	}
	if !p.matchOp(":") {
		p.failed = true
		return br
	}
	br.body = append(br.body, p.parseSuite()...)
	if p.matchIdent("else") {
		if !p.matchOp(":") {
			p.failed = true
			return br
		}
		br.body = append(br.body, p.parseSuite()...)
	}
	return br
}

func (p *pyParser) parseWhileStmt() pyStmt {
	br := &pyBranchStmt{isBranch: true}
	p.matchIdent("while")
	if cond := p.parseExpr(); cond != nil {
		br.exprs = append(br.exprs, cond)
	}
	if !p.matchOp(":") {
		p.failed = true
		return br
	}
	br.body = append(br.body, p.parseSuite()...)
	if p.matchIdent("else") {
		if !p.matchOp(":") {
			p.failed = true
			return br
		}
		br.body = append(br.body, p.parseSuite()...)
	}
	return br
}

func (p *pyParser) parseTryStmt() pyStmt {
	br := &pyBranchStmt{isBranch: true}
	p.matchIdent("try")
	if !p.matchOp(":") {
		p.failed = true
		return br
	}
	br.body = append(br.body, p.parseSuite()...)
	for p.isIdent("except") {
		p.pos++
		p.matchOp("*")
		if !p.isOp(":") {
			if e := p.parseExpr(); e != nil {
				br.exprs = append(br.exprs, e)
			}
			if p.matchIdent("as") {
				p.next()
			}
		}
		if !p.matchOp(":") {
			p.failed = true
			return br
		}
		br.body = append(br.body, p.parseSuite()...)
	}
	if p.matchIdent("else") {
		if !p.matchOp(":") {
			p.failed = true
			return br
		}
		br.body = append(br.body, p.parseSuite()...)
	}
	if p.matchIdent("finally") {
		if !p.matchOp(":") {
			p.failed = true
			return br
		}
		br.body = append(br.body, p.parseSuite()...)
	}
	return br
}

func (p *pyParser) parseWithStmt() pyStmt {
	br := &pyBranchStmt{isBranch: false}
	p.matchIdent("async")
	p.matchIdent("with")
	for !p.isOp(":") && p.peek().kind != pyTokEOF && !p.failed {
		if p.isOp("(") && p.withParensContainsAs() {
			p.pos++
			for !p.isOp(")") && p.peek().kind != pyTokEOF && !p.failed {
				if e := p.parseExpr(); e != nil {
					br.exprs = append(br.exprs, e)
				}
				if p.matchIdent("as") {
					p.parseWithTarget(&br.exprs)
				}
				if !p.matchOp(",") {
					break
				}
			}
			p.matchOp(")")
			break
		}
		if e := p.parseExpr(); e != nil {
			br.exprs = append(br.exprs, e)
		}
		if p.matchIdent("as") {
			p.parseWithTarget(&br.exprs)
		}
		if !p.matchOp(",") {
			break
		}
	}
	if !p.matchOp(":") {
		p.failed = true
		return br
	}
	br.body = append(br.body, p.parseSuite()...)
	return br
}

func (p *pyParser) withParensContainsAs() bool {
	depth := 0
	for i := p.pos; i < len(p.toks); i++ {
		t := p.toks[i]
		if t.kind == pyTokOp {
			switch t.text {
			case "(":
				depth++
			case ")":
				depth--
				if depth == 0 {
					return i+1 < len(p.toks) && p.toks[i+1].kind == pyTokOp && p.toks[i+1].text == ":"
				}
			}
		}
	}
	return false
}

func (p *pyParser) parseWithTarget(out *[]pyExpr) {
	if e := p.parseExpr(); e != nil {
		*out = append(*out, e)
	}
}

func (p *pyParser) parseMatchStmt() pyStmt {
	br := &pyBranchStmt{isBranch: true}
	p.matchIdent("match")
	if subj := p.parseExprList(); subj != nil {
		br.exprs = append(br.exprs, subj)
	}
	if !p.matchOp(":") {
		p.failed = true
		return br
	}
	p.skipNewlines()
	if p.peek().kind != pyTokIndent {
		p.failed = true
		return br
	}
	p.pos++
	for p.peek().kind != pyTokDedent && p.peek().kind != pyTokEOF && !p.failed {
		if p.peek().kind == pyTokNewline {
			p.pos++
			continue
		}
		if p.matchIdent("case") {
			p.skipUntilColon()
			if !p.matchOp(":") {
				p.failed = true
				return br
			}
			br.body = append(br.body, p.parseSuite()...)
		} else {
			p.failed = true
			return br
		}
	}
	if p.peek().kind == pyTokDedent {
		p.pos++
	}
	return br
}

func (p *pyParser) parseSuite() []pyStmt {
	if p.peek().kind != pyTokNewline {
		return p.parseSimpleStmts()
	}
	p.skipNewlines()
	if p.peek().kind != pyTokIndent {
		p.failed = true
		return nil
	}
	p.pos++
	var stmts []pyStmt
	for p.peek().kind != pyTokDedent && p.peek().kind != pyTokEOF && !p.failed {
		if p.peek().kind == pyTokNewline {
			p.pos++
			continue
		}
		stmts = append(stmts, p.parseStmt()...)
	}
	if p.peek().kind == pyTokDedent {
		p.pos++
	}
	return stmts
}

func (p *pyParser) parseSimpleStmts() []pyStmt {
	var stmts []pyStmt
	for !p.failed {
		if p.peek().kind == pyTokNewline || p.peek().kind == pyTokEOF || p.peek().kind == pyTokDedent {
			break
		}
		stmt := p.parseSmallStmt()
		if stmt != nil {
			stmts = append(stmts, stmt)
		}
		if !p.matchOp(";") {
			break
		}
		if p.peek().kind == pyTokNewline || p.peek().kind == pyTokEOF {
			break
		}
	}
	if p.peek().kind == pyTokNewline {
		p.pos++
	} else if p.peek().kind != pyTokEOF && p.peek().kind != pyTokDedent {
		p.failed = true
	}
	return stmts
}

func (p *pyParser) parseSmallStmt() pyStmt {
	if p.matchIdent("pass") {
		return &pyPassStmt{}
	}
	if p.matchIdent("assert") {
		test := p.parseExpr()
		var msg pyExpr
		if p.matchOp(",") {
			msg = p.parseExpr()
		}
		return &pyAssertStmt{test: test, msg: msg}
	}
	if p.matchIdent("raise") {
		var exc, cause pyExpr
		if !p.atStmtEnd() {
			exc = p.parseExpr()
			if p.matchIdent("from") {
				cause = p.parseExpr()
			}
		}
		return &pyRaiseStmt{exc: exc, cause: cause}
	}
	if p.matchIdent("return") {
		var val pyExpr
		if !p.atStmtEnd() {
			val = p.parseExprList()
		}
		return &pyReturnStmt{value: val}
	}
	if p.matchIdent("break") || p.matchIdent("continue") {
		return &pySimpleStmt{}
	}
	if p.matchIdent("import") || p.matchIdent("from") || p.matchIdent("global") || p.matchIdent("nonlocal") || p.matchIdent("type") {
		p.skipToSmallStmtEnd()
		return &pySimpleStmt{}
	}
	if p.matchIdent("del") {
		var exprs []pyExpr
		if !p.atStmtEnd() {
			if e := p.parseExprList(); e != nil {
				exprs = append(exprs, e)
			}
		}
		return &pySimpleStmt{exprs: exprs}
	}

	first := p.parseExprList()
	if p.matchOp(":") {
		ann := p.parseExpr()
		var val pyExpr
		if p.matchOp("=") {
			val = p.parseExprList()
		}
		var targetNames []string
		if nm, ok := first.(*pyNameExpr); ok {
			targetNames = []string{nm.id}
		}
		var extras []pyExpr
		if first != nil {
			extras = append(extras, first)
		}
		if ann != nil {
			extras = append(extras, ann)
		}
		return &pyAssignStmt{targetNames: targetNames, value: val, extraExprs: extras}
	}
	if p.isOp("=") {
		targets := []pyExpr{first}
		for p.matchOp("=") {
			targets = append(targets, p.parseExprList())
		}
		val := targets[len(targets)-1]
		lhs := targets[:len(targets)-1]
		var targetNames []string
		for _, t := range lhs {
			if nm, ok := t.(*pyNameExpr); ok {
				targetNames = append(targetNames, nm.id)
			}
		}
		return &pyAssignStmt{targetNames: targetNames, value: val, extraExprs: lhs}
	}
	if p.isAugAssignOp() {
		p.pos++
		rhs := p.parseExprList()
		return &pySimpleStmt{exprs: []pyExpr{first, rhs}}
	}
	return &pyExprStmt{expr: first}
}

func (p *pyParser) isAugAssignOp() bool {
	if p.peek().kind != pyTokOp {
		return false
	}
	switch p.peek().text {
	case "+=", "-=", "*=", "/=", "//=", "%=", "**=", "&=", "|=", "^=", ">>=", "<<=", "@=":
		return true
	}
	return false
}

func (p *pyParser) atStmtEnd() bool {
	t := p.peek()
	return t.kind == pyTokNewline || t.kind == pyTokEOF || t.kind == pyTokDedent || (t.kind == pyTokOp && t.text == ";")
}

func (p *pyParser) skipToSmallStmtEnd() {
	for !p.atStmtEnd() {
		p.pos++
	}
}

func (p *pyParser) skipToNewline() {
	for p.peek().kind != pyTokNewline && p.peek().kind != pyTokEOF {
		p.pos++
	}
}

func (p *pyParser) skipUntilColon() {
	depth := 0
	for p.peek().kind != pyTokEOF {
		t := p.peek()
		if t.kind == pyTokNewline && depth == 0 {
			return
		}
		if t.kind == pyTokOp {
			switch t.text {
			case "(", "[", "{":
				depth++
			case ")", "]", "}":
				if depth > 0 {
					depth--
				}
			case ":":
				if depth == 0 {
					return
				}
			}
		}
		p.pos++
	}
}

func (p *pyParser) skipBalanced(openOp, closeOp string) {
	if !p.matchOp(openOp) {
		return
	}
	depth := 1
	for p.peek().kind != pyTokEOF && depth > 0 {
		t := p.next()
		if t.kind == pyTokOp {
			switch t.text {
			case openOp:
				depth++
			case closeOp:
				depth--
			}
		}
	}
}

func (p *pyParser) parseTargetExprs(out *[]pyExpr) {
	for !p.isIdent("in") && !p.atStmtEnd() && !p.failed {
		if p.matchOp("*") {
			if e := p.parseBitOr(); e != nil {
				*out = append(*out, &pyStarredMarker{inner: e})
			}
		} else if e := p.parseBitOr(); e != nil {
			*out = append(*out, e)
		}
		if !p.matchOp(",") {
			break
		}
	}
}

func (p *pyParser) parseExprList() pyExpr {
	first := p.parseStarExpr()
	if !p.matchOp(",") {
		return first
	}
	elts := []pyExpr{first}
	hasStarred := isStarredExpr(first)
	for !p.atStmtEnd() && !p.isOp("=") && !p.isOp(":") && !p.isOp(")") && !p.isOp("]") && !p.isOp("}") && !p.failed {
		e := p.parseStarExpr()
		if e == nil {
			break
		}
		if isStarredExpr(e) {
			hasStarred = true
		}
		elts = append(elts, e)
		if !p.matchOp(",") {
			break
		}
	}
	return &pySeqExpr{kind: constTuple, elts: elts, hasStarred: hasStarred}
}

type pyStarredMarker struct {
	inner pyExpr
}

func (*pyStarredMarker) pyExprNode() {}

func isStarredExpr(e pyExpr) bool {
	_, ok := e.(*pyStarredMarker)
	return ok
}

func (p *pyParser) parseStarExpr() pyExpr {
	if p.matchOp("*") {
		return &pyStarredMarker{inner: p.parseExpr()}
	}
	return p.parseExpr()
}

func (p *pyParser) parseExpr() pyExpr {
	if p.matchIdent("yield") {
		p.matchIdent("from")
		if p.atStmtEnd() || p.isOp(")") || p.isOp("]") || p.isOp("}") || p.isOp(",") {
			return &pyOtherExpr{}
		}
		return &pyOtherExpr{children: []pyExpr{p.parseExpr()}}
	}
	if p.isIdent("lambda") {
		return p.parseLambda()
	}
	if p.peek().kind == pyTokIdent && p.peekAt(1).kind == pyTokOp && p.peekAt(1).text == ":=" {
		p.pos += 2
		return &pyOtherExpr{children: []pyExpr{p.parseExpr()}}
	}
	e := p.parseOr()
	if p.matchIdent("if") {
		cond := p.parseOr()
		var elseE pyExpr
		if p.matchIdent("else") {
			elseE = p.parseExpr()
		}
		return &pyOtherExpr{children: []pyExpr{e, cond, elseE}}
	}
	return e
}

func (p *pyParser) parseLambda() pyExpr {
	p.matchIdent("lambda")
	p.skipUntilColon()
	p.matchOp(":")
	return &pyLambdaExpr{body: p.parseExpr()}
}

func (p *pyParser) parseOr() pyExpr {
	left := p.parseAnd()
	if !p.isIdent("or") {
		return left
	}
	vals := []pyExpr{left}
	for p.matchIdent("or") {
		vals = append(vals, p.parseAnd())
	}
	return &pyBoolExpr{op: "or", values: vals}
}

func (p *pyParser) parseAnd() pyExpr {
	left := p.parseNot()
	if !p.isIdent("and") {
		return left
	}
	vals := []pyExpr{left}
	for p.matchIdent("and") {
		vals = append(vals, p.parseNot())
	}
	return &pyBoolExpr{op: "and", values: vals}
}

func (p *pyParser) parseNot() pyExpr {
	if p.matchIdent("not") {
		return &pyUnaryExpr{op: "not", operand: p.parseNot()}
	}
	return p.parseCompare()
}

func (p *pyParser) matchCompareOp() (string, bool) {
	t := p.peek()
	if t.kind == pyTokOp {
		switch t.text {
		case "==", "!=", "<", "<=", ">", ">=":
			p.pos++
			return t.text, true
		}
	}
	if t.kind == pyTokIdent {
		switch t.text {
		case "in":
			p.pos++
			return "in", true
		case "is":
			p.pos++
			if p.matchIdent("not") {
				return "is not", true
			}
			return "is", true
		case "not":
			if p.peekAt(1).kind == pyTokIdent && p.peekAt(1).text == "in" {
				p.pos += 2
				return "not in", true
			}
		}
	}
	return "", false
}

func (p *pyParser) parseCompare() pyExpr {
	left := p.parseBitOr()
	var ops []string
	var comps []pyExpr
	for {
		op, ok := p.matchCompareOp()
		if !ok {
			break
		}
		ops = append(ops, op)
		comps = append(comps, p.parseBitOr())
	}
	if len(ops) == 0 {
		return left
	}
	return &pyCompareExpr{left: left, ops: ops, comparators: comps}
}

func (p *pyParser) parseBitOr() pyExpr {
	left := p.parseBitXor()
	for p.matchOp("|") {
		left = &pyBinExpr{op: "|", left: left, right: p.parseBitXor()}
	}
	return left
}

func (p *pyParser) parseBitXor() pyExpr {
	left := p.parseBitAnd()
	for p.matchOp("^") {
		left = &pyBinExpr{op: "^", left: left, right: p.parseBitAnd()}
	}
	return left
}

func (p *pyParser) parseBitAnd() pyExpr {
	left := p.parseShift()
	for p.matchOp("&") {
		left = &pyBinExpr{op: "&", left: left, right: p.parseShift()}
	}
	return left
}

func (p *pyParser) parseShift() pyExpr {
	left := p.parseAdd()
	for p.isOp("<<") || p.isOp(">>") {
		op := p.next().text
		left = &pyBinExpr{op: op, left: left, right: p.parseAdd()}
	}
	return left
}

func (p *pyParser) parseAdd() pyExpr {
	left := p.parseMul()
	for p.isOp("+") || p.isOp("-") {
		op := p.next().text
		left = &pyBinExpr{op: op, left: left, right: p.parseMul()}
	}
	return left
}

func (p *pyParser) parseMul() pyExpr {
	left := p.parseUnary()
	for p.isOp("*") || p.isOp("/") || p.isOp("//") || p.isOp("%") || p.isOp("@") {
		op := p.next().text
		left = &pyBinExpr{op: op, left: left, right: p.parseUnary()}
	}
	return left
}

func (p *pyParser) parseUnary() pyExpr {
	if p.isOp("+") || p.isOp("-") || p.isOp("~") {
		op := p.next().text
		return &pyUnaryExpr{op: op, operand: p.parseUnary()}
	}
	return p.parsePower()
}

func (p *pyParser) parsePower() pyExpr {
	base := p.parseAwait()
	if p.matchOp("**") {
		return &pyBinExpr{op: "**", left: base, right: p.parseUnary()}
	}
	return base
}

func (p *pyParser) parseAwait() pyExpr {
	if p.matchIdent("await") {
		return &pyOtherExpr{children: []pyExpr{p.parsePostfix()}}
	}
	return p.parsePostfix()
}

func (p *pyParser) parsePostfix() pyExpr {
	e := p.parseAtom()
	for !p.failed {
		if p.matchOp(".") {
			attr := p.next()
			if attr.kind != pyTokIdent {
				p.failed = true
				return e
			}
			e = &pyAttrExpr{value: e, attr: attr.text}
			continue
		}
		if p.matchOp("(") {
			var args []pyExpr
			var kws []pyKeyword
			for !p.isOp(")") && p.peek().kind != pyTokEOF && !p.failed {
				if p.matchOp("**") {
					v := p.parseExpr()
					kws = append(kws, pyKeyword{name: "", value: v})
				} else if p.matchOp("*") {
					args = append(args, &pyStarredMarker{inner: p.parseExpr()})
				} else if p.peek().kind == pyTokIdent && p.peekAt(1).kind == pyTokOp && p.peekAt(1).text == "=" {
					kwName := p.next().text
					p.pos++
					v := p.parseExpr()
					kws = append(kws, pyKeyword{name: kwName, value: v})
				} else {
					arg := p.parseExpr()
					if p.isIdent("for") || (p.isIdent("async") && p.peekAt(1).kind == pyTokIdent && p.peekAt(1).text == "for") {
						compChildren := []pyExpr{arg}
						p.parseCompClauses(&compChildren)
						arg = &pyOtherExpr{children: compChildren}
					}
					args = append(args, arg)
				}
				if !p.matchOp(",") {
					break
				}
			}
			if !p.matchOp(")") {
				p.failed = true
				return e
			}
			e = &pyCallExpr{fn: e, args: args, keywords: kws}
			continue
		}
		if p.matchOp("[") {
			var children []pyExpr
			if e != nil {
				children = append(children, e)
			}
			for !p.isOp("]") && p.peek().kind != pyTokEOF && !p.failed {
				if !p.isOp(":") && !p.isOp(",") && !p.isOp("]") {
					if idx := p.parseStarExpr(); idx != nil {
						children = append(children, idx)
					}
				}
				for p.matchOp(":") {
					if !p.isOp(":") && !p.isOp(",") && !p.isOp("]") {
						if s := p.parseExpr(); s != nil {
							children = append(children, s)
						}
					}
				}
				if !p.matchOp(",") {
					break
				}
			}
			if !p.matchOp("]") {
				p.failed = true
				return e
			}
			e = &pyOtherExpr{children: children}
			continue
		}
		break
	}
	return e
}

func (p *pyParser) parseCompClauses(children *[]pyExpr) {
	for p.isIdent("for") || (p.isIdent("async") && p.peekAt(1).kind == pyTokIdent && p.peekAt(1).text == "for") {
		p.matchIdent("async")
		p.matchIdent("for")
		p.parseTargetExprs(children)
		if !p.matchIdent("in") {
			p.failed = true
			return
		}
		if iter := p.parseOr(); iter != nil {
			*children = append(*children, iter)
		}
		for p.matchIdent("if") {
			if cond := p.parseOr(); cond != nil {
				*children = append(*children, cond)
			}
		}
	}
}

func (p *pyParser) parseAtom() pyExpr {
	t := p.peek()
	switch t.kind {
	case pyTokIdent:
		p.pos++
		switch t.text {
		case "True":
			return &pyConstExpr{val: boolConst(true)}
		case "False":
			return &pyConstExpr{val: boolConst(false)}
		case "None":
			return &pyConstExpr{val: noneConst()}
		default:
			return &pyNameExpr{id: t.text}
		}
	case pyTokNumber:
		p.pos++
		return parsePyNumberExpr(t.text)
	case pyTokString, pyTokFString:
		var buf strings.Builder
		isF := false
		isBytes := t.isBytes
		var fChildren []pyExpr
		for p.peek().kind == pyTokString || p.peek().kind == pyTokFString {
			cur := p.next()
			if cur.kind == pyTokFString {
				isF = true
				fChildren = append(fChildren, pyExtractFStringExprs(cur.text)...)
			} else {
				buf.WriteString(cur.strVal)
			}
		}
		if isF {
			return &pyOtherExpr{children: fChildren}
		}
		if isBytes {
			return &pyConstExpr{val: bytesConst(buf.String())}
		}
		return &pyConstExpr{val: stringConst(buf.String()), isStrLit: true}
	case pyTokOp:
		switch t.text {
		case "...":
			p.pos++
			return &pyConstExpr{val: ellipsisConst(), isEllipsis: true}
		case "(":
			p.pos++
			if p.matchOp(")") {
				return &pySeqExpr{kind: constTuple}
			}
			first := p.parseStarExpr()
			if p.isIdent("for") || (p.isIdent("async") && p.peekAt(1).kind == pyTokIdent && p.peekAt(1).text == "for") {
				children := []pyExpr{first}
				p.parseCompClauses(&children)
				if !p.matchOp(")") {
					p.failed = true
				}
				return &pyOtherExpr{children: children}
			}
			if p.matchOp(",") {
				elts := []pyExpr{first}
				hasStarred := isStarredExpr(first)
				for !p.isOp(")") && p.peek().kind != pyTokEOF && !p.failed {
					e := p.parseStarExpr()
					if isStarredExpr(e) {
						hasStarred = true
					}
					elts = append(elts, e)
					if !p.matchOp(",") {
						break
					}
				}
				if !p.matchOp(")") {
					p.failed = true
				}
				return &pySeqExpr{kind: constTuple, elts: elts, hasStarred: hasStarred}
			}
			if !p.matchOp(")") {
				p.failed = true
			}
			return first
		case "[":
			p.pos++
			if p.matchOp("]") {
				return &pySeqExpr{kind: constList}
			}
			first := p.parseStarExpr()
			if p.isIdent("for") || (p.isIdent("async") && p.peekAt(1).kind == pyTokIdent && p.peekAt(1).text == "for") {
				children := []pyExpr{first}
				p.parseCompClauses(&children)
				if !p.matchOp("]") {
					p.failed = true
				}
				return &pyOtherExpr{children: children}
			}
			elts := []pyExpr{first}
			hasStarred := isStarredExpr(first)
			for p.matchOp(",") {
				if p.isOp("]") {
					break
				}
				e := p.parseStarExpr()
				if isStarredExpr(e) {
					hasStarred = true
				}
				elts = append(elts, e)
			}
			if !p.matchOp("]") {
				p.failed = true
			}
			return &pySeqExpr{kind: constList, elts: elts, hasStarred: hasStarred}
		case "{":
			p.pos++
			if p.matchOp("}") {
				return &pyDictExpr{}
			}
			if p.matchOp("**") {
				return p.parseDictRest(nil, p.parseExpr())
			}
			first := p.parseStarExpr()
			if p.matchOp(":") {
				val := p.parseExpr()
				if p.isIdent("for") || (p.isIdent("async") && p.peekAt(1).kind == pyTokIdent && p.peekAt(1).text == "for") {
					children := []pyExpr{first, val}
					p.parseCompClauses(&children)
					if !p.matchOp("}") {
						p.failed = true
					}
					return &pyOtherExpr{children: children}
				}
				return p.parseDictRest(first, val)
			}
			if p.isIdent("for") || (p.isIdent("async") && p.peekAt(1).kind == pyTokIdent && p.peekAt(1).text == "for") {
				children := []pyExpr{first}
				p.parseCompClauses(&children)
				if !p.matchOp("}") {
					p.failed = true
				}
				return &pyOtherExpr{children: children}
			}
			elts := []pyExpr{first}
			hasStarred := isStarredExpr(first)
			for p.matchOp(",") {
				if p.isOp("}") {
					break
				}
				e := p.parseStarExpr()
				if isStarredExpr(e) {
					hasStarred = true
				}
				elts = append(elts, e)
			}
			if !p.matchOp("}") {
				p.failed = true
			}
			return &pySeqExpr{kind: constSet, elts: elts, hasStarred: hasStarred}
		}
	}
	p.failed = true
	return nil
}

func (p *pyParser) parseDictRest(firstKey, firstVal pyExpr) pyExpr {
	keys := []pyExpr{firstKey}
	vals := []pyExpr{firstVal}
	for p.matchOp(",") {
		if p.isOp("}") {
			break
		}
		if p.matchOp("**") {
			keys = append(keys, nil)
			vals = append(vals, p.parseExpr())
			continue
		}
		k := p.parseExpr()
		if !p.matchOp(":") {
			p.failed = true
			break
		}
		v := p.parseExpr()
		keys = append(keys, k)
		vals = append(vals, v)
	}
	if !p.matchOp("}") {
		p.failed = true
	}
	return &pyDictExpr{keys: keys, values: vals}
}

func pyExtractFStringExprs(lit string) []pyExpr {
	start := 0
	for start < len(lit) && lit[start] != '\'' && lit[start] != '"' {
		start++
	}
	if start >= len(lit) {
		return nil
	}
	q := lit[start]
	qLen := 1
	if start+2 < len(lit) && lit[start+1] == q && lit[start+2] == q {
		qLen = 3
	}
	if len(lit) < start+2*qLen {
		return nil
	}
	body := lit[start+qLen : len(lit)-qLen]
	var out []pyExpr
	pos := 0
	for pos < len(body) {
		if body[pos] == '\\' {
			pos += 2
			continue
		}
		if body[pos] == '{' {
			if pos+1 < len(body) && body[pos+1] == '{' {
				pos += 2
				continue
			}
			end, ok := pyScanFStringExpr(body, pos+1)
			if !ok {
				break
			}
			exprText := body[pos+1 : end-1]
			if cut := pyFindFStringFormatCut(exprText); cut >= 0 {
				exprText = exprText[:cut]
			}
			exprText = strings.TrimSpace(exprText)
			if strings.HasSuffix(exprText, "=") && !strings.HasSuffix(exprText, "==") && !strings.HasSuffix(exprText, "!=") && !strings.HasSuffix(exprText, "<=") && !strings.HasSuffix(exprText, ">=") {
				exprText = strings.TrimSpace(exprText[:len(exprText)-1])
			}
			if exprText != "" {
				if sub := pyParse(exprText + "\n"); sub != nil && len(sub.body) == 1 {
					if es, ok := sub.body[0].(*pyExprStmt); ok && es.expr != nil {
						out = append(out, es.expr)
					}
				}
			}
			pos = end
			continue
		}
		pos++
	}
	return out
}

func pyFindFStringFormatCut(expr string) int {
	depth := 0
	for i := 0; i < len(expr); i++ {
		if _, nextPos, ok, matched := pyLexString(expr, i); matched && ok {
			i = nextPos - 1
			continue
		}
		switch expr[i] {
		case '(', '[', '{':
			depth++
		case ')', ']', '}':
			if depth > 0 {
				depth--
			}
		case ':', '!':
			if depth == 0 {
				if expr[i] == '!' && i+1 < len(expr) && expr[i+1] == '=' {
					i++
					continue
				}
				if expr[i] == ':' && i+1 < len(expr) && expr[i+1] == '=' {
					i++
					continue
				}
				return i
			}
		}
	}
	return -1
}

func parsePyNumberExpr(lit string) pyExpr {
	clean := strings.ReplaceAll(lit, "_", "")
	if strings.HasSuffix(clean, "j") || strings.HasSuffix(clean, "J") {
		return &pyOtherExpr{}
	}
	base, digits := 10, clean
	if len(clean) >= 2 && clean[0] == '0' {
		switch clean[1] {
		case 'x', 'X':
			base, digits = 16, clean[2:]
		case 'o', 'O':
			base, digits = 8, clean[2:]
		case 'b', 'B':
			base, digits = 2, clean[2:]
		}
	}
	if base != 10 {
		if v, ok := new(big.Int).SetString(digits, base); ok {
			return &pyConstExpr{val: pyIntConst(v)}
		}
		return &pyOtherExpr{}
	}
	if strings.ContainsAny(clean, ".eE") {
		if v, err := strconv.ParseFloat(clean, 64); err == nil {
			return &pyConstExpr{val: floatConst(v)}
		}
		return &pyOtherExpr{}
	}
	if v, ok := new(big.Int).SetString(clean, 10); ok {
		return &pyConstExpr{val: pyIntConst(v)}
	}
	return &pyOtherExpr{}
}

func pyDottedName(e pyExpr) []string {
	switch x := e.(type) {
	case *pyCallExpr:
		return pyDottedName(x.fn)
	case *pyNameExpr:
		return []string{x.id}
	case *pyAttrExpr:
		prefix := pyDottedName(x.value)
		if len(prefix) == 0 {
			return nil
		}
		return append(prefix, x.attr)
	}
	return nil
}

func pyIsSkipDecoratorParts(parts []string) bool {
	switch len(parts) {
	case 1:
		return parts[0] == "skip"
	case 2:
		return (parts[0] == "mark" || parts[0] == "unittest") && parts[1] == "skip"
	case 3:
		return parts[0] == "pytest" && parts[1] == "mark" && parts[2] == "skip"
	}
	return false
}

func pyIsXfailDecoratorParts(parts []string) bool {
	switch len(parts) {
	case 1:
		return parts[0] == "xfail"
	case 2:
		return parts[0] == "mark" && parts[1] == "xfail"
	case 3:
		return parts[0] == "pytest" && parts[1] == "mark" && parts[2] == "xfail"
	}
	return false
}

func pyConstEvalExpr(e pyExpr) (constVal, bool) {
	if e == nil {
		return constVal{}, false
	}
	switch x := e.(type) {
	case *pyConstExpr:
		return x.val, true
	case *pyUnaryExpr:
		v, ok := pyConstEvalExpr(x.operand)
		if !ok {
			return constVal{}, false
		}
		return pyConstUnary(x.op, v)
	case *pyBinExpr:
		l, okL := pyConstEvalExpr(x.left)
		r, okR := pyConstEvalExpr(x.right)
		if !okL || !okR {
			return constVal{}, false
		}
		return pyConstBinary(x.op, l, r)
	case *pyBoolExpr:
		isOr := x.op == "or"
		var last constVal
		for _, operand := range x.values {
			v, ok := pyConstEvalExpr(operand)
			if !ok {
				return constVal{}, false
			}
			last = v
			if v.truthy() == isOr {
				return v, true
			}
		}
		return last, true
	case *pyCompareExpr:
		cur, ok := pyConstEvalExpr(x.left)
		if !ok {
			return constVal{}, false
		}
		for i, op := range x.ops {
			nxt, okN := pyConstEvalExpr(x.comparators[i])
			if !okN {
				return constVal{}, false
			}
			res, okCmp := pyConstCompare(op, cur, nxt)
			if !okCmp {
				return constVal{}, false
			}
			if !res {
				return boolConst(false), true
			}
			cur = nxt
		}
		return boolConst(true), true
	case *pySeqExpr:
		if x.hasStarred {
			return constVal{}, false
		}
		items := make([]constVal, 0, len(x.elts))
		for _, elt := range x.elts {
			v, ok := pyConstEvalExpr(elt)
			if !ok {
				return constVal{}, false
			}
			if x.kind == constSet && !v.isHashable() {
				return constVal{}, false
			}
			items = append(items, v)
		}
		if x.kind == constSet {
			var uniq []constVal
			for _, it := range items {
				dup := false
				for _, u := range uniq {
					if pyConstEqual(u, it) {
						dup = true
						break
					}
				}
				if !dup {
					uniq = append(uniq, it)
				}
			}
			items = uniq
		}
		return constVal{kind: x.kind, items: items}, true
	case *pyDictExpr:
		var entries []constDictEntry
		for i := range x.keys {
			if x.keys[i] == nil {
				return constVal{}, false
			}
			kv, okK := pyConstEvalExpr(x.keys[i])
			vv, okV := pyConstEvalExpr(x.values[i])
			if !okK || !okV || !kv.isHashable() {
				return constVal{}, false
			}
			replaced := false
			for j := range entries {
				if pyConstEqual(entries[j].key, kv) {
					entries[j].val = vv
					replaced = true
					break
				}
			}
			if !replaced {
				entries = append(entries, constDictEntry{key: kv, val: vv})
			}
		}
		return constVal{kind: constDict, dict: entries}, true
	}
	return constVal{}, false
}

func pyIsAlwaysTrue(e pyExpr) bool {
	if seq, ok := e.(*pySeqExpr); ok && seq.kind == constTuple && len(seq.elts) > 0 {
		return true
	}
	if b, ok := e.(*pyBoolExpr); ok && b.op == "or" {
		for _, v := range b.values {
			if pyIsAlwaysTrue(v) {
				return true
			}
		}
	}
	v, ok := pyConstEvalExpr(e)
	return ok && v.truthy()
}

func pyIsSkipMark(expr pyExpr) bool {
	parts := pyDottedName(expr)
	if pyIsSkipDecoratorParts(parts) {
		return true
	}
	if pyIsXfailDecoratorParts(parts) {
		call, ok := expr.(*pyCallExpr)
		if !ok {
			return false
		}
		var runKW pyExpr
		var condKW pyExpr
		for _, kw := range call.keywords {
			if kw.name == "run" && runKW == nil {
				runKW = kw.value
			}
			if kw.name == "condition" && condKW == nil {
				condKW = kw.value
			}
		}
		if runKW == nil {
			return false
		}
		valRun, okRun := pyConstEvalExpr(runKW)
		if !okRun || valRun.truthy() {
			return false
		}
		var cond pyExpr
		if len(call.args) > 0 {
			cond = call.args[0]
		} else {
			cond = condKW
		}
		if cond == nil {
			return true
		}
		valCond, okCond := pyConstEvalExpr(cond)
		return okCond && valCond.truthy()
	}
	return false
}

func pyNodeDecorators(node pyStmt) []pyExpr {
	switch x := node.(type) {
	case *pyFuncDef:
		return x.decorators
	case *pyClassDef:
		return x.decorators
	}
	return nil
}

func pyNodeBody(node pyStmt) []pyStmt {
	switch x := node.(type) {
	case *pyFuncDef:
		return x.body
	case *pyClassDef:
		return x.body
	}
	return nil
}

func pyNodeName(node pyStmt) string {
	switch x := node.(type) {
	case *pyFuncDef:
		return x.name
	case *pyClassDef:
		return x.name
	}
	return ""
}

func pyHasSkipDecorator(node pyStmt) bool {
	for _, dec := range pyNodeDecorators(node) {
		if pyIsSkipMark(dec) {
			return true
		}
	}
	return false
}

func pyModuleHasSkipMark(mod *pyModule) bool {
	for _, stmt := range mod.body {
		asgn, ok := stmt.(*pyAssignStmt)
		if !ok || asgn.value == nil {
			continue
		}
		hasMark := false
		for _, name := range asgn.targetNames {
			if name == "pytestmark" {
				hasMark = true
				break
			}
		}
		if !hasMark {
			continue
		}
		if seq, ok := asgn.value.(*pySeqExpr); ok && (seq.kind == constList || seq.kind == constTuple) {
			for _, item := range seq.elts {
				if pyIsSkipMark(item) {
					return true
				}
			}
		} else if pyIsSkipMark(asgn.value) {
			return true
		}
	}
	return false
}

func pyIsSkipStmt(stmt pyStmt) bool {
	switch s := stmt.(type) {
	case *pyExprStmt:
		call, ok := s.expr.(*pyCallExpr)
		if !ok {
			return false
		}
		parts := pyDottedName(call.fn)
		if len(parts) == 2 && parts[0] == "pytest" && parts[1] == "skip" {
			return true
		}
		return len(parts) > 0 && parts[len(parts)-1] == "skipTest"
	case *pyRaiseStmt:
		if s.exc == nil {
			return false
		}
		parts := pyDottedName(s.exc)
		return len(parts) > 0 && parts[len(parts)-1] == "SkipTest"
	}
	return false
}

func pyStmtHasReturn(stmt pyStmt) bool {
	switch s := stmt.(type) {
	case *pyReturnStmt:
		return true
	case *pyBranchStmt:
		for _, child := range s.body {
			if pyStmtHasReturn(child) {
				return true
			}
		}
	}
	return false
}

func pyHasUnconditionalSkip(node pyStmt) bool {
	if pyHasSkipDecorator(node) {
		return true
	}
	if cls, ok := node.(*pyClassDef); ok {
		var testMethods []pyStmt
		for _, s := range cls.body {
			if fn, ok := s.(*pyFuncDef); ok && strings.HasPrefix(fn.name, "test") {
				testMethods = append(testMethods, fn)
			}
		}
		if len(testMethods) == 0 {
			return false
		}
		for _, m := range testMethods {
			if !pyHasUnconditionalSkip(m) {
				return false
			}
		}
		return true
	}
	for _, stmt := range pyNodeBody(node) {
		if pyIsSkipStmt(stmt) {
			return true
		}
		if br, ok := stmt.(*pyBranchStmt); ok && br.isBranch && pyStmtHasReturn(br) {
			break
		}
	}
	return false
}

func pyNodeWithAncestors(mod *pyModule, symbol string) (pyStmt, []pyStmt) {
	parts := strings.Split(symbol, ".")
	curBody := mod.body
	var curNode pyStmt
	var ancestors []pyStmt
	found := true
	for _, part := range parts {
		var matched pyStmt
		for _, stmt := range curBody {
			if pyNodeName(stmt) == part {
				matched = stmt
				break
			}
		}
		if matched == nil {
			found = false
			break
		}
		if curNode != nil {
			ancestors = append(ancestors, curNode)
		}
		curNode = matched
		curBody = pyNodeBody(matched)
	}
	if found && curNode != nil {
		return curNode, ancestors
	}
	if strings.Contains(symbol, ".") {
		return nil, nil
	}
	type candidate struct {
		node      pyStmt
		ancestors []pyStmt
	}
	var matches []candidate
	var walk func(stmts []pyStmt, chain []pyStmt)
	walk = func(stmts []pyStmt, chain []pyStmt) {
		for _, stmt := range stmts {
			switch s := stmt.(type) {
			case *pyFuncDef:
				if s.name == symbol {
					cp := append([]pyStmt(nil), chain...)
					matches = append(matches, candidate{node: s, ancestors: cp})
				}
				walk(s.body, append(chain, s))
			case *pyClassDef:
				if s.name == symbol {
					cp := append([]pyStmt(nil), chain...)
					matches = append(matches, candidate{node: s, ancestors: cp})
				}
				walk(s.body, append(chain, s))
			case *pyBranchStmt:
				walk(s.body, chain)
			}
		}
	}
	walk(mod.body, nil)
	if len(matches) == 1 {
		return matches[0].node, matches[0].ancestors
	}
	return nil, nil
}

func pyCallCanFail(call *pyCallExpr) bool {
	var rawName string
	switch fn := call.fn.(type) {
	case *pyAttrExpr:
		rawName = fn.attr
	case *pyNameExpr:
		rawName = fn.id
	}
	name := strings.ToLower(rawName)
	if name == "check_call" || name == "check_output" {
		return true
	}
	if name == "run" {
		for _, kw := range call.keywords {
			if kw.name == "check" {
				if v, ok := pyConstEvalExpr(kw.value); ok && v.truthy() {
					return true
				}
				break
			}
		}
	}
	if !strings.HasPrefix(name, "assert") && !strings.HasPrefix(name, "fail") && !strings.HasPrefix(name, "expect") && !strings.HasPrefix(name, "raises") {
		return false
	}
	if name == "asserttrue" || name == "assert_" {
		var arg pyExpr
		if len(call.args) > 0 {
			arg = call.args[0]
		} else {
			for _, kw := range call.keywords {
				if kw.name == "expr" {
					arg = kw.value
					break
				}
			}
		}
		return arg == nil || !pyIsAlwaysTrue(arg)
	}
	if name == "assertfalse" {
		var arg pyExpr
		if len(call.args) > 0 {
			arg = call.args[0]
		} else {
			for _, kw := range call.keywords {
				if kw.name == "expr" {
					arg = kw.value
					break
				}
			}
		}
		if arg == nil {
			return true
		}
		v, ok := pyConstEvalExpr(arg)
		return !ok || v.truthy()
	}
	if (name == "assertisnone" || name == "assertisnotnone") && len(call.args) > 0 {
		v, ok := pyConstEvalExpr(call.args[0])
		if name == "assertisnone" {
			return !ok || v.kind != constNone
		}
		return !ok || v.kind == constNone
	}
	var cmpOp string
	switch name {
	case "assertequal", "assertequals":
		cmpOp = "=="
	case "assertnotequal", "assertnotequals":
		cmpOp = "!="
	case "assertis":
		cmpOp = "is"
	case "assertisnot":
		cmpOp = "is not"
	case "assertin":
		cmpOp = "in"
	case "assertnotin":
		cmpOp = "not in"
	}
	if cmpOp != "" && len(call.args) >= 2 {
		v1, ok1 := pyConstEvalExpr(call.args[0])
		v2, ok2 := pyConstEvalExpr(call.args[1])
		if ok1 && ok2 {
			if res, okCmp := pyConstCompare(cmpOp, v1, v2); okCmp && res {
				return false
			}
		}
	}
	return true
}

func pyNodeCanFail(node pyStmt, mod *pyModule, ancestors []pyStmt) bool {
	topFuncs := make(map[string]pyStmt)
	classMethods := make(map[string]map[string]pyStmt)
	topClasses := make(map[string]*pyClassDef)
	for _, stmt := range mod.body {
		switch s := stmt.(type) {
		case *pyFuncDef:
			topFuncs[s.name] = s
		case *pyClassDef:
			if _, exists := topClasses[s.name]; !exists {
				topClasses[s.name] = s
			}
			methods := make(map[string]pyStmt)
			for _, sub := range s.body {
				if fn, ok := sub.(*pyFuncDef); ok {
					methods[fn.name] = fn
				}
			}
			classMethods[s.name] = methods
		}
	}
	var enclosingCls *pyClassDef
	for i := len(ancestors) - 1; i >= 0; i-- {
		if cls, ok := ancestors[i].(*pyClassDef); ok {
			enclosingCls = cls
			break
		}
	}
	if enclosingCls == nil {
		if cls, ok := node.(*pyClassDef); ok {
			enclosingCls = cls
		}
	}

	type workItem struct {
		fn  pyStmt
		cls *pyClassDef
	}
	visited := make(map[pyStmt]bool)
	queue := []workItem{{fn: node, cls: enclosingCls}}

	for len(queue) > 0 {
		item := queue[len(queue)-1]
		queue = queue[:len(queue)-1]
		if visited[item.fn] {
			continue
		}
		visited[item.fn] = true
		curMethods := make(map[string]pyStmt)
		if item.cls != nil {
			for _, sub := range item.cls.body {
				if fn, ok := sub.(*pyFuncDef); ok {
					curMethods[fn.name] = fn
				}
			}
		}

		var checkExpr func(e pyExpr) bool
		checkExpr = func(e pyExpr) bool {
			if e == nil {
				return false
			}
			switch x := e.(type) {
			case *pyCallExpr:
				if pyCallCanFail(x) {
					return true
				}
				switch fn := x.fn.(type) {
				case *pyNameExpr:
					if helper, ok := topFuncs[fn.id]; ok && !visited[helper] && !pyHasUnconditionalSkip(helper) {
						queue = append(queue, workItem{fn: helper, cls: nil})
					}
				case *pyAttrExpr:
					if recv, ok := fn.value.(*pyNameExpr); ok {
						if (recv.id == "self" || recv.id == "cls") && curMethods[fn.attr] != nil {
							helper := curMethods[fn.attr]
							if !visited[helper] && !pyHasUnconditionalSkip(helper) {
								queue = append(queue, workItem{fn: helper, cls: item.cls})
							}
						} else if ms, ok := classMethods[recv.id]; ok && ms[fn.attr] != nil {
							helper := ms[fn.attr]
							if !visited[helper] && !pyHasUnconditionalSkip(helper) {
								queue = append(queue, workItem{fn: helper, cls: topClasses[recv.id]})
							}
						}
					}
				}
				if checkExpr(x.fn) {
					return true
				}
				for _, arg := range x.args {
					if checkExpr(arg) {
						return true
					}
				}
				for _, kw := range x.keywords {
					if checkExpr(kw.value) {
						return true
					}
				}
			case *pyAttrExpr:
				return checkExpr(x.value)
			case *pyUnaryExpr:
				return checkExpr(x.operand)
			case *pyBinExpr:
				return checkExpr(x.left) || checkExpr(x.right)
			case *pyBoolExpr:
				for _, v := range x.values {
					if checkExpr(v) {
						return true
					}
				}
			case *pyCompareExpr:
				if checkExpr(x.left) {
					return true
				}
				for _, c := range x.comparators {
					if checkExpr(c) {
						return true
					}
				}
			case *pySeqExpr:
				for _, elt := range x.elts {
					if checkExpr(elt) {
						return true
					}
				}
			case *pyDictExpr:
				for i := range x.keys {
					if checkExpr(x.keys[i]) || checkExpr(x.values[i]) {
						return true
					}
				}
			case *pyLambdaExpr:
				return checkExpr(x.body)
			case *pyStarredMarker:
				return checkExpr(x.inner)
			case *pyOtherExpr:
				for _, c := range x.children {
					if checkExpr(c) {
						return true
					}
				}
			}
			return false
		}

		var checkStmt func(s pyStmt) bool
		checkStmt = func(s pyStmt) bool {
			if s == nil {
				return false
			}
			switch x := s.(type) {
			case *pyAssertStmt:
				if !pyIsAlwaysTrue(x.test) {
					return true
				}
				return checkExpr(x.test) || checkExpr(x.msg)
			case *pyRaiseStmt:
				parts := pyDottedName(x.exc)
				if len(parts) == 0 || parts[len(parts)-1] != "SkipTest" {
					return true
				}
				return checkExpr(x.exc) || checkExpr(x.cause)
			case *pyExprStmt:
				return checkExpr(x.expr)
			case *pyAssignStmt:
				for _, e := range x.extraExprs {
					if checkExpr(e) {
						return true
					}
				}
				return checkExpr(x.value)
			case *pyReturnStmt:
				return checkExpr(x.value)
			case *pySimpleStmt:
				for _, e := range x.exprs {
					if checkExpr(e) {
						return true
					}
				}
			case *pyBranchStmt:
				for _, e := range x.exprs {
					if checkExpr(e) {
						return true
					}
				}
				for _, child := range x.body {
					if checkStmt(child) {
						return true
					}
				}
			case *pyFuncDef:
				for _, dec := range x.decorators {
					if checkExpr(dec) {
						return true
					}
				}
				for _, child := range x.body {
					if checkStmt(child) {
						return true
					}
				}
			case *pyClassDef:
				for _, dec := range x.decorators {
					if checkExpr(dec) {
						return true
					}
				}
				for _, base := range x.bases {
					if checkExpr(base) {
						return true
					}
				}
				for _, child := range x.body {
					if fn, ok := child.(*pyFuncDef); ok && pyHasUnconditionalSkip(fn) {
						continue
					}
					if checkStmt(child) {
						return true
					}
				}
			}
			return false
		}

		if checkStmt(item.fn) {
			return true
		}
	}
	return false
}

func pyBaseLastIdent(e pyExpr) string {
	switch x := e.(type) {
	case *pyNameExpr:
		return x.id
	case *pyAttrExpr:
		return x.attr
	case *pyCallExpr:
		return pyBaseLastIdent(x.fn)
	}
	return ""
}

func pythonState(text, symbol string, pbt bool) string {
	mod := pyParse(text)
	if mod == nil {
		return "missing"
	}
	node, ancestors := pyNodeWithAncestors(mod, symbol)
	if node == nil {
		return "missing"
	}
	if pyModuleHasSkipMark(mod) || pyHasSkipDecorator(node) {
		return "skipped"
	}
	for _, anc := range ancestors {
		if pyHasSkipDecorator(anc) {
			return "skipped"
		}
	}
	var statements []pyStmt
	for _, s := range pyNodeBody(node) {
		if es, ok := s.(*pyExprStmt); ok {
			if c, ok := es.expr.(*pyConstExpr); ok && c.isStrLit {
				continue
			}
		}
		statements = append(statements, s)
	}
	if len(statements) == 0 {
		return "stub"
	}
	allPassOrEllipsis := true
	for _, s := range statements {
		if _, ok := s.(*pyPassStmt); ok {
			continue
		}
		if es, ok := s.(*pyExprStmt); ok {
			if c, ok := es.expr.(*pyConstExpr); ok && c.isEllipsis {
				continue
			}
		}
		allPassOrEllipsis = false
		break
	}
	if allPassOrEllipsis {
		return "stub"
	}
	if pyHasUnconditionalSkip(node) {
		return "skipped"
	}
	if pbt {
		hasPBT := false
		for _, dec := range pyNodeDecorators(node) {
			parts := pyDottedName(dec)
			if len(parts) > 0 && parts[len(parts)-1] == "given" {
				hasPBT = true
				break
			}
		}
		if !hasPBT {
			if cls, ok := node.(*pyClassDef); ok {
				for _, base := range cls.bases {
					if pyBaseLastIdent(base) == "RuleBasedStateMachine" {
						hasPBT = true
						break
					}
				}
			}
		}
		if !hasPBT {
			return "not-property"
		}
	}
	if !pyNodeCanFail(node, mod, ancestors) {
		return "hollow"
	}
	return "ok"
}

func extractPythonTestSymbols(text string) []string {
	mod := pyParse(text)
	if mod == nil {
		return nil
	}
	type rawSym struct {
		name string
		cls  string
	}
	var rawSyms []rawSym
	counts := make(map[string]int)
	for _, stmt := range mod.body {
		switch s := stmt.(type) {
		case *pyFuncDef:
			if strings.HasPrefix(s.name, "test_") {
				rawSyms = append(rawSyms, rawSym{name: s.name})
				counts[s.name]++
			}
		case *pyClassDef:
			for _, sub := range s.body {
				if fn, ok := sub.(*pyFuncDef); ok && strings.HasPrefix(fn.name, "test_") {
					rawSyms = append(rawSyms, rawSym{name: fn.name, cls: s.name})
					counts[fn.name]++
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
	return out
}

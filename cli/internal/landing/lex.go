package landing

import (
	"math"
	"math/big"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/HugoSkylight/truth-driven-lifecycle-engineering/cli/internal/pyre"
)

type constKind uint8

const (
	constNone constKind = iota
	constUndef
	constBool
	constInt
	constFloat
	constString
	constBytes
	constEllipsis
	constTuple
	constList
	constSet
	constDict
)

type constDictEntry struct {
	key constVal
	val constVal
}

type constVal struct {
	kind  constKind
	b     bool
	i     int64
	bi    *big.Int
	f     float64
	s     string
	items []constVal
	dict  []constDictEntry
}

func noneConst() constVal       { return constVal{kind: constNone} }
func undefConst() constVal      { return constVal{kind: constUndef} }
func boolConst(b bool) constVal { return constVal{kind: constBool, b: b} }
func intConst(i int64) constVal { return constVal{kind: constInt, i: i} }
func pyIntConst(i *big.Int) constVal {
	return constVal{kind: constInt, bi: i}
}
func floatConst(f float64) constVal {
	return constVal{kind: constFloat, f: f}
}
func stringConst(s string) constVal { return constVal{kind: constString, s: s} }
func bytesConst(s string) constVal  { return constVal{kind: constBytes, s: s} }
func ellipsisConst() constVal       { return constVal{kind: constEllipsis} }

func (v constVal) asBig() (*big.Int, bool) {
	if v.kind == constInt && v.bi != nil {
		return v.bi, true
	}
	if i, ok := v.asInt(); ok {
		return big.NewInt(i), true
	}
	return nil, false
}

func (v constVal) truthy() bool {
	switch v.kind {
	case constNone:
		return false
	case constUndef, constEllipsis:
		return true
	case constBool:
		return v.b
	case constInt:
		if v.bi != nil {
			return v.bi.Sign() != 0
		}
		return v.i != 0
	case constFloat:
		return v.f != 0
	case constString, constBytes:
		return len(v.s) > 0
	case constTuple, constList, constSet:
		return len(v.items) > 0
	case constDict:
		return len(v.dict) > 0
	}
	return false
}

func (v constVal) isNumeric() bool {
	return v.kind == constBool || v.kind == constInt || v.kind == constFloat
}

func (v constVal) asInt() (int64, bool) {
	switch v.kind {
	case constBool:
		if v.b {
			return 1, true
		}
		return 0, true
	case constInt:
		if v.bi != nil {
			if v.bi.IsInt64() {
				return v.bi.Int64(), true
			}
			return 0, false
		}
		return v.i, true
	}
	return 0, false
}

func (v constVal) asFloat() (float64, bool) {
	switch v.kind {
	case constBool:
		if v.b {
			return 1, true
		}
		return 0, true
	case constInt:
		if v.bi != nil {
			f, _ := new(big.Float).SetInt(v.bi).Float64()
			return f, true
		}
		return float64(v.i), true
	case constFloat:
		return v.f, true
	}
	return 0, false
}

func (v constVal) isHashable() bool {
	switch v.kind {
	case constNone, constUndef, constEllipsis, constBool, constInt, constFloat, constString, constBytes:
		return true
	case constTuple:
		for _, item := range v.items {
			if !item.isHashable() {
				return false
			}
		}
		return true
	}
	return false
}

func pyConstEqual(a, b constVal) bool {
	if a.isNumeric() && b.isNumeric() {
		if a.kind == constFloat || b.kind == constFloat {
			af, _ := a.asFloat()
			bf, _ := b.asFloat()
			return af == bf
		}
		if a.bi != nil || b.bi != nil {
			ai, _ := a.asBig()
			bi, _ := b.asBig()
			return ai.Cmp(bi) == 0
		}
		ai, _ := a.asInt()
		bi, _ := b.asInt()
		return ai == bi
	}
	if a.kind != b.kind {
		return false
	}
	switch a.kind {
	case constNone, constUndef, constEllipsis:
		return true
	case constString, constBytes:
		return a.s == b.s
	case constTuple, constList:
		if len(a.items) != len(b.items) {
			return false
		}
		for i := range a.items {
			if !pyConstEqual(a.items[i], b.items[i]) {
				return false
			}
		}
		return true
	case constSet:
		if len(a.items) != len(b.items) {
			return false
		}
		for _, x := range a.items {
			found := false
			for _, y := range b.items {
				if pyConstEqual(x, y) {
					found = true
					break
				}
			}
			if !found {
				return false
			}
		}
		return true
	case constDict:
		if len(a.dict) != len(b.dict) {
			return false
		}
		for _, ea := range a.dict {
			found := false
			for _, eb := range b.dict {
				if pyConstEqual(ea.key, eb.key) && pyConstEqual(ea.val, eb.val) {
					found = true
					break
				}
			}
			if !found {
				return false
			}
		}
		return true
	}
	return false
}

func sameConstValue(a, b constVal) bool {
	if (a.kind == constBool) != (b.kind == constBool) {
		return false
	}
	return pyConstEqual(a, b)
}

func pyConstIs(a, b constVal) bool {
	if a.kind != b.kind {
		return false
	}
	switch a.kind {
	case constNone, constUndef, constEllipsis:
		return true
	case constBool:
		return a.b == b.b
	case constInt:
		return pyConstEqual(a, b)
	case constString, constBytes:
		return a.s == b.s
	}
	return false
}

func pyConstOrder(a, b constVal) (int, bool) {
	if a.isNumeric() && b.isNumeric() {
		if a.kind == constFloat || b.kind == constFloat {
			af, _ := a.asFloat()
			bf, _ := b.asFloat()
			if math.IsNaN(af) || math.IsNaN(bf) {
				return 0, false
			}
			if af < bf {
				return -1, true
			}
			if af > bf {
				return 1, true
			}
			return 0, true
		}
		if a.bi != nil || b.bi != nil {
			ai, _ := a.asBig()
			bi, _ := b.asBig()
			return ai.Cmp(bi), true
		}
		ai, _ := a.asInt()
		bi, _ := b.asInt()
		if ai < bi {
			return -1, true
		}
		if ai > bi {
			return 1, true
		}
		return 0, true
	}
	if a.kind == constString && b.kind == constString {
		if a.s < b.s {
			return -1, true
		}
		if a.s > b.s {
			return 1, true
		}
		return 0, true
	}
	if (a.kind == constTuple && b.kind == constTuple) || (a.kind == constList && b.kind == constList) {
		n := min(len(a.items), len(b.items))
		for i := range n {
			if pyConstEqual(a.items[i], b.items[i]) {
				continue
			}
			return pyConstOrder(a.items[i], b.items[i])
		}
		if len(a.items) < len(b.items) {
			return -1, true
		}
		if len(a.items) > len(b.items) {
			return 1, true
		}
		return 0, true
	}
	return 0, false
}

func pyConstIn(elem, container constVal) (bool, bool) {
	switch container.kind {
	case constString:
		if elem.kind != constString {
			return false, false
		}
		return strings.Contains(container.s, elem.s), true
	case constBytes:
		if elem.kind == constBytes {
			return strings.Contains(container.s, elem.s), true
		}
		if elem.kind == constInt || elem.kind == constBool {
			n, ok := elem.asBig()
			if !ok {
				return false, false
			}
			if !n.IsInt64() || n.Sign() < 0 || n.Int64() > 255 {
				return false, true
			}
			return strings.IndexByte(container.s, byte(n.Int64())) >= 0, true
		}
		return false, false
	case constTuple, constList, constSet:
		for _, item := range container.items {
			if pyConstEqual(elem, item) {
				return true, true
			}
		}
		return false, true
	case constDict:
		if !elem.isHashable() {
			return false, false
		}
		for _, entry := range container.dict {
			if pyConstEqual(elem, entry.key) {
				return true, true
			}
		}
		return false, true
	}
	return false, false
}

func pyConstCompare(op string, a, b constVal) (bool, bool) {
	switch op {
	case "==":
		return pyConstEqual(a, b), true
	case "!=":
		return !pyConstEqual(a, b), true
	case "is":
		return pyConstIs(a, b), true
	case "is not":
		return !pyConstIs(a, b), true
	case "in":
		return pyConstIn(a, b)
	case "not in":
		res, ok := pyConstIn(a, b)
		return !res, ok
	case "<", "<=", ">", ">=":
		ord, ok := pyConstOrder(a, b)
		if !ok {
			return false, false
		}
		switch op {
		case "<":
			return ord < 0, true
		case "<=":
			return ord <= 0, true
		case ">":
			return ord > 0, true
		case ">=":
			return ord >= 0, true
		}
	}
	return false, false
}

func pyConstUnary(op string, v constVal) (constVal, bool) {
	if v.bi != nil {
		switch op {
		case "+":
			return v, true
		case "-":
			return pyIntConst(new(big.Int).Neg(v.bi)), true
		case "~":
			return pyIntConst(new(big.Int).Not(v.bi)), true
		}
	}
	switch op {
	case "not":
		return boolConst(!v.truthy()), true
	case "+":
		if v.kind == constFloat {
			return v, true
		}
		if i, ok := v.asInt(); ok {
			return intConst(i), true
		}
	case "-":
		if v.kind == constFloat {
			return floatConst(-v.f), true
		}
		if i, ok := v.asInt(); ok {
			return intConst(-i), true
		}
	case "~":
		if i, ok := v.asInt(); ok {
			return intConst(^i), true
		}
	}
	return constVal{}, false
}

func pyBigBinary(op string, l, r constVal) (constVal, bool) {
	li, okL := l.asBig()
	ri, okR := r.asBig()
	if !okL || !okR {
		return constVal{}, false
	}
	switch op {
	case "+":
		return pyIntConst(new(big.Int).Add(li, ri)), true
	case "-":
		return pyIntConst(new(big.Int).Sub(li, ri)), true
	case "*":
		return pyIntConst(new(big.Int).Mul(li, ri)), true
	case "|":
		return pyIntConst(new(big.Int).Or(li, ri)), true
	case "&":
		return pyIntConst(new(big.Int).And(li, ri)), true
	case "^":
		return pyIntConst(new(big.Int).Xor(li, ri)), true
	case "//":
		if ri.Sign() == 0 {
			return constVal{}, false
		}
		q, rem := new(big.Int), new(big.Int)
		q.QuoRem(li, ri, rem)
		if rem.Sign() != 0 && (rem.Sign() < 0) != (ri.Sign() < 0) {
			q.Sub(q, big.NewInt(1))
		}
		return pyIntConst(q), true
	case "%":
		if ri.Sign() == 0 {
			return constVal{}, false
		}
		rem := new(big.Int).Rem(li, ri)
		if rem.Sign() != 0 && (rem.Sign() < 0) != (ri.Sign() < 0) {
			rem.Add(rem, ri)
		}
		return pyIntConst(rem), true
	}
	return constVal{}, false
}

func pyConstBinary(op string, l, r constVal) (constVal, bool) {
	if l.isNumeric() && r.isNumeric() && l.kind != constFloat && r.kind != constFloat && (l.bi != nil || r.bi != nil) {
		switch op {
		case "+", "-", "*", "//", "%", "|", "&", "^":
			return pyBigBinary(op, l, r)
		}
	}
	switch op {
	case "+":
		if l.kind == constString && r.kind == constString {
			return stringConst(l.s + r.s), true
		}
		if l.kind == constList && r.kind == constList {
			out := make([]constVal, 0, len(l.items)+len(r.items))
			out = append(out, l.items...)
			out = append(out, r.items...)
			return constVal{kind: constList, items: out}, true
		}
		if l.kind == constTuple && r.kind == constTuple {
			out := make([]constVal, 0, len(l.items)+len(r.items))
			out = append(out, l.items...)
			out = append(out, r.items...)
			return constVal{kind: constTuple, items: out}, true
		}
		if l.isNumeric() && r.isNumeric() {
			if l.kind == constFloat || r.kind == constFloat {
				lf, _ := l.asFloat()
				rf, _ := r.asFloat()
				return floatConst(lf + rf), true
			}
			li, _ := l.asInt()
			ri, _ := r.asInt()
			return intConst(li + ri), true
		}
	case "-":
		if l.isNumeric() && r.isNumeric() {
			if l.kind == constFloat || r.kind == constFloat {
				lf, _ := l.asFloat()
				rf, _ := r.asFloat()
				return floatConst(lf - rf), true
			}
			li, _ := l.asInt()
			ri, _ := r.asInt()
			return intConst(li - ri), true
		}
	case "*":
		if l.isNumeric() && r.isNumeric() {
			if l.kind == constFloat || r.kind == constFloat {
				lf, _ := l.asFloat()
				rf, _ := r.asFloat()
				return floatConst(lf * rf), true
			}
			li, _ := l.asInt()
			ri, _ := r.asInt()
			return intConst(li * ri), true
		}
		if l.kind == constString && (r.kind == constInt || r.kind == constBool) {
			n, _ := r.asInt()
			if n <= 0 {
				return stringConst(""), true
			}
			if n <= 1024 {
				return stringConst(strings.Repeat(l.s, int(n))), true
			}
		}
		if r.kind == constString && (l.kind == constInt || l.kind == constBool) {
			n, _ := l.asInt()
			if n <= 0 {
				return stringConst(""), true
			}
			if n <= 1024 {
				return stringConst(strings.Repeat(r.s, int(n))), true
			}
		}
	case "/":
		if l.isNumeric() && r.isNumeric() {
			lf, _ := l.asFloat()
			rf, _ := r.asFloat()
			if rf == 0 {
				return constVal{}, false
			}
			return floatConst(lf / rf), true
		}
	case "//":
		if l.isNumeric() && r.isNumeric() {
			if l.kind == constFloat || r.kind == constFloat {
				lf, _ := l.asFloat()
				rf, _ := r.asFloat()
				if rf == 0 {
					return constVal{}, false
				}
				return floatConst(math.Floor(lf / rf)), true
			}
			li, _ := l.asInt()
			ri, _ := r.asInt()
			if ri == 0 {
				return constVal{}, false
			}
			q := li / ri
			rem := li % ri
			if rem != 0 && ((rem < 0) != (ri < 0)) {
				q--
			}
			return intConst(q), true
		}
	case "%":
		if l.isNumeric() && r.isNumeric() {
			if l.kind == constFloat || r.kind == constFloat {
				lf, _ := l.asFloat()
				rf, _ := r.asFloat()
				if rf == 0 {
					return constVal{}, false
				}
				rem := math.Mod(lf, rf)
				if rem != 0 && ((rem < 0) != (rf < 0)) {
					rem += rf
				}
				return floatConst(rem), true
			}
			li, _ := l.asInt()
			ri, _ := r.asInt()
			if ri == 0 {
				return constVal{}, false
			}
			rem := li % ri
			if rem != 0 && ((rem < 0) != (ri < 0)) {
				rem += ri
			}
			return intConst(rem), true
		}
	case "|":
		if l.kind == constBool && r.kind == constBool {
			return boolConst(l.b || r.b), true
		}
		if li, okL := l.asInt(); okL {
			if ri, okR := r.asInt(); okR {
				return intConst(li | ri), true
			}
		}
	case "&":
		if l.kind == constBool && r.kind == constBool {
			return boolConst(l.b && r.b), true
		}
		if li, okL := l.asInt(); okL {
			if ri, okR := r.asInt(); okR {
				return intConst(li & ri), true
			}
		}
	case "^":
		if l.kind == constBool && r.kind == constBool {
			return boolConst(l.b != r.b), true
		}
		if li, okL := l.asInt(); okL {
			if ri, okR := r.asInt(); okR {
				return intConst(li ^ ri), true
			}
		}
	}
	return constVal{}, false
}

type exprTokKind uint8

const (
	etEOF exprTokKind = iota
	etOp
	etVal
)

type exprTok struct {
	kind exprTokKind
	op   string
	val  constVal
}

type constExprParser struct {
	toks []exprTok
	pos  int
}

func (p *constExprParser) peek() exprTok {
	if p.pos >= len(p.toks) {
		return exprTok{kind: etEOF}
	}
	return p.toks[p.pos]
}

func (p *constExprParser) next() exprTok {
	t := p.peek()
	if p.pos < len(p.toks) {
		p.pos++
	}
	return t
}

func (p *constExprParser) matchOp(op string) bool {
	t := p.peek()
	if t.kind == etOp && t.op == op {
		p.pos++
		return true
	}
	return false
}

func (p *constExprParser) parse() (constVal, bool) {
	v, ok := p.parseOr()
	if !ok || p.peek().kind != etEOF {
		return constVal{}, false
	}
	return v, true
}

func (p *constExprParser) parseOr() (constVal, bool) {
	v, ok := p.parseAnd()
	if !ok {
		return constVal{}, false
	}
	vals := []constVal{v}
	for p.matchOp("or") {
		rhs, ok := p.parseAnd()
		if !ok {
			return constVal{}, false
		}
		vals = append(vals, rhs)
	}
	last := vals[0]
	for _, x := range vals {
		last = x
		if x.truthy() {
			return x, true
		}
	}
	return last, true
}

func (p *constExprParser) parseAnd() (constVal, bool) {
	v, ok := p.parseNot()
	if !ok {
		return constVal{}, false
	}
	vals := []constVal{v}
	for p.matchOp("and") {
		rhs, ok := p.parseNot()
		if !ok {
			return constVal{}, false
		}
		vals = append(vals, rhs)
	}
	last := vals[0]
	for _, x := range vals {
		last = x
		if !x.truthy() {
			return x, true
		}
	}
	return last, true
}

func (p *constExprParser) parseNot() (constVal, bool) {
	if p.matchOp("not") {
		v, ok := p.parseNot()
		if !ok {
			return constVal{}, false
		}
		return pyConstUnary("not", v)
	}
	return p.parseCompare()
}

func isCmpOp(op string) bool {
	switch op {
	case "==", "!=", "<", "<=", ">", ">=":
		return true
	}
	return false
}

func (p *constExprParser) parseCompare() (constVal, bool) {
	left, ok := p.parseAdd()
	if !ok {
		return constVal{}, false
	}
	var ops []string
	var comps []constVal
	for p.peek().kind == etOp && isCmpOp(p.peek().op) {
		op := p.next().op
		rhs, ok := p.parseAdd()
		if !ok {
			return constVal{}, false
		}
		ops = append(ops, op)
		comps = append(comps, rhs)
	}
	if len(ops) == 0 {
		return left, true
	}
	cur := left
	for i, op := range ops {
		res, ok := pyConstCompare(op, cur, comps[i])
		if !ok {
			return constVal{}, false
		}
		if !res {
			return boolConst(false), true
		}
		cur = comps[i]
	}
	return boolConst(true), true
}

func (p *constExprParser) parseAdd() (constVal, bool) {
	v, ok := p.parseMul()
	if !ok {
		return constVal{}, false
	}
	for p.peek().kind == etOp && (p.peek().op == "+" || p.peek().op == "-") {
		op := p.next().op
		rhs, ok := p.parseMul()
		if !ok {
			return constVal{}, false
		}
		v, ok = pyConstBinary(op, v, rhs)
		if !ok {
			return constVal{}, false
		}
	}
	return v, true
}

func (p *constExprParser) parseMul() (constVal, bool) {
	v, ok := p.parseUnary()
	if !ok {
		return constVal{}, false
	}
	for p.peek().kind == etOp && (p.peek().op == "*" || p.peek().op == "/" || p.peek().op == "%") {
		op := p.next().op
		rhs, ok := p.parseUnary()
		if !ok {
			return constVal{}, false
		}
		v, ok = pyConstBinary(op, v, rhs)
		if !ok {
			return constVal{}, false
		}
	}
	return v, true
}

func (p *constExprParser) parseUnary() (constVal, bool) {
	if p.peek().kind == etOp && (p.peek().op == "+" || p.peek().op == "-") {
		op := p.next().op
		v, ok := p.parseUnary()
		if !ok {
			return constVal{}, false
		}
		return pyConstUnary(op, v)
	}
	return p.parsePrimary()
}

func (p *constExprParser) parsePrimary() (constVal, bool) {
	t := p.peek()
	if t.kind == etVal {
		p.next()
		return t.val, true
	}
	if p.matchOp("(") {
		if p.matchOp(")") {
			return constVal{kind: constTuple}, true
		}
		first, ok := p.parseOr()
		if !ok {
			return constVal{}, false
		}
		if p.matchOp(",") {
			items := []constVal{first}
			for !p.matchOp(")") {
				item, ok := p.parseOr()
				if !ok {
					return constVal{}, false
				}
				items = append(items, item)
				if !p.matchOp(",") {
					if !p.matchOp(")") {
						return constVal{}, false
					}
					break
				}
			}
			return constVal{kind: constTuple, items: items}, true
		}
		if !p.matchOp(")") {
			return constVal{}, false
		}
		return first, true
	}
	if p.matchOp("[") {
		var items []constVal
		for !p.matchOp("]") {
			item, ok := p.parseOr()
			if !ok {
				return constVal{}, false
			}
			items = append(items, item)
			if !p.matchOp(",") {
				if !p.matchOp("]") {
					return constVal{}, false
				}
				break
			}
		}
		return constVal{kind: constList, items: items}, true
	}
	return constVal{}, false
}

func unescapePythonString(quoted string) (string, bool) {
	if len(quoted) < 2 {
		return "", false
	}
	quote := quoted[0]
	inner := quoted[1 : len(quoted)-1]
	var b strings.Builder
	b.Grow(len(inner))
	for i := 0; i < len(inner); i++ {
		ch := inner[i]
		if ch != '\\' {
			b.WriteByte(ch)
			continue
		}
		i++
		if i >= len(inner) {
			return "", false
		}
		switch inner[i] {
		case '\\', '\'', '"':
			b.WriteByte(inner[i])
		case 'a':
			b.WriteByte('\a')
		case 'b':
			b.WriteByte('\b')
		case 'f':
			b.WriteByte('\f')
		case 'n':
			b.WriteByte('\n')
		case 'r':
			b.WriteByte('\r')
		case 't':
			b.WriteByte('\t')
		case 'v':
			b.WriteByte('\v')
		case '\n':
		case 'x':
			if i+2 >= len(inner) {
				return "", false
			}
			v, err := strconv.ParseUint(inner[i+1:i+3], 16, 8)
			if err != nil {
				return "", false
			}
			b.WriteRune(rune(v))
			i += 2
		case 'u':
			if i+4 >= len(inner) {
				return "", false
			}
			v, err := strconv.ParseUint(inner[i+1:i+5], 16, 32)
			if err != nil {
				return "", false
			}
			b.WriteRune(rune(v))
			i += 4
		case 'U':
			if i+8 >= len(inner) {
				return "", false
			}
			v, err := strconv.ParseUint(inner[i+1:i+9], 16, 32)
			if err != nil {
				return "", false
			}
			b.WriteRune(rune(v))
			i += 8
		case '0', '1', '2', '3', '4', '5', '6', '7':
			end := i + 1
			for end < len(inner) && end < i+3 && inner[end] >= '0' && inner[end] <= '7' {
				end++
			}
			v, err := strconv.ParseUint(inner[i:end], 8, 16)
			if err != nil {
				return "", false
			}
			b.WriteRune(rune(v))
			i = end - 1
		default:
			if inner[i] == quote {
				b.WriteByte(quote)
			} else {
				b.WriteByte('\\')
				b.WriteByte(inner[i])
			}
		}
	}
	return b.String(), true
}

func parseNumberConst(lit string) (constVal, bool) {
	clean := strings.ReplaceAll(lit, "_", "")
	if strings.HasPrefix(clean, "0x") || strings.HasPrefix(clean, "0X") {
		v, err := strconv.ParseInt(clean[2:], 16, 64)
		if err != nil {
			return constVal{}, false
		}
		return intConst(v), true
	}
	if strings.ContainsRune(clean, '.') {
		v, err := strconv.ParseFloat(clean, 64)
		if err != nil {
			return constVal{}, false
		}
		return floatConst(v), true
	}
	v, err := strconv.ParseInt(clean, 10, 64)
	if err != nil {
		return constVal{}, false
	}
	return intConst(v), true
}

func evalJSConst(expr string) (constVal, bool) {
	s := strings.TrimSpace(expr)
	if s == "" {
		return constVal{}, false
	}
	var toks []exprTok
	pos, size := 0, len(s)
	for pos < size {
		for pos < size && unicode.IsSpace(rune(s[pos])) {
			pos++
		}
		if pos >= size {
			break
		}
		rem := s[pos:]
		if strings.HasPrefix(rem, "===") {
			toks = append(toks, exprTok{kind: etOp, op: "=="})
			pos += 3
			continue
		}
		if strings.HasPrefix(rem, "!==") {
			toks = append(toks, exprTok{kind: etOp, op: "!="})
			pos += 3
			continue
		}
		if strings.HasPrefix(rem, "==") || strings.HasPrefix(rem, "!=") || strings.HasPrefix(rem, "<=") || strings.HasPrefix(rem, ">=") {
			toks = append(toks, exprTok{kind: etOp, op: rem[:2]})
			pos += 2
			continue
		}
		if strings.HasPrefix(rem, "&&") {
			toks = append(toks, exprTok{kind: etOp, op: "and"})
			pos += 2
			continue
		}
		if strings.HasPrefix(rem, "||") {
			toks = append(toks, exprTok{kind: etOp, op: "or"})
			pos += 2
			continue
		}
		ch := s[pos]
		if ch == '!' {
			toks = append(toks, exprTok{kind: etOp, op: "not"})
			pos++
			continue
		}
		if strings.IndexByte("+-*/%<>()[],", ch) >= 0 {
			toks = append(toks, exprTok{kind: etOp, op: string(ch)})
			pos++
			continue
		}
		if ch >= '0' && ch <= '9' {
			end := pos
			for end < size && s[end] >= '0' && s[end] <= '9' {
				end++
			}
			if end+1 < size && s[end] == '.' && s[end+1] >= '0' && s[end+1] <= '9' {
				end++
				for end < size && s[end] >= '0' && s[end] <= '9' {
					end++
				}
			}
			v, ok := parseNumberConst(s[pos:end])
			if !ok {
				return constVal{}, false
			}
			toks = append(toks, exprTok{kind: etVal, val: v})
			pos = end
			continue
		}
		if ch == '\'' || ch == '"' {
			end := pos + 1
			closed := false
			for end < size {
				if s[end] == '\\' {
					end += 2
					continue
				}
				if s[end] == ch {
					end++
					closed = true
					break
				}
				end++
			}
			if !closed {
				return constVal{}, false
			}
			sv, ok := unescapePythonString(s[pos:end])
			if !ok {
				return constVal{}, false
			}
			toks = append(toks, exprTok{kind: etVal, val: stringConst(sv)})
			pos = end
			continue
		}
		if ch == '`' {
			end := pos + 1
			closed := false
			for end < size {
				if s[end] == '\\' {
					if end+1 >= size {
						return constVal{}, false
					}
					end += 2
					continue
				}
				if s[end] == '$' && end+1 < size && s[end+1] == '{' {
					return constVal{}, false
				}
				if s[end] == '`' {
					closed = true
					break
				}
				end++
			}
			if !closed {
				return constVal{}, false
			}
			toks = append(toks, exprTok{kind: etVal, val: stringConst(s[pos+1 : end])})
			pos = end + 1
			continue
		}
		if isASCIIAlpha(rune(ch)) {
			end := pos
			for end < size {
				r, sz := utf8.DecodeRuneInString(s[end:])
				if !pyre.IsWord(r) {
					break
				}
				end += sz
			}
			word := s[pos:end]
			switch word {
			case "true":
				toks = append(toks, exprTok{kind: etVal, val: boolConst(true)})
			case "false":
				toks = append(toks, exprTok{kind: etVal, val: boolConst(false)})
			case "null":
				toks = append(toks, exprTok{kind: etVal, val: noneConst()})
			case "undefined":
				toks = append(toks, exprTok{kind: etVal, val: undefConst()})
			default:
				return constVal{}, false
			}
			pos = end
			continue
		}
		return constVal{}, false
	}
	p := constExprParser{toks: toks}
	return p.parse()
}

func isHexOrUnderscore(b byte) bool {
	return (b >= '0' && b <= '9') || (b >= 'a' && b <= 'f') || (b >= 'A' && b <= 'F') || b == '_'
}

func maskNonNewlines(s string) string {
	buf := make([]byte, len(s))
	for i := range len(s) {
		if s[i] == '\r' || s[i] == '\n' {
			buf[i] = s[i]
		} else {
			buf[i] = ' '
		}
	}
	return string(buf)
}

func findBlockCommentEnd(body string, index int, openTok, closeTok string, nested bool) int {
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

var regexAfterWords = map[string]bool{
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

func jsRegexAllowed(text string, index int) bool {
	pos := index - 1
	for pos >= 0 && (text[pos] == ' ' || text[pos] == '\t' || text[pos] == '\r' || text[pos] == '\n') {
		pos--
	}
	if pos < 0 {
		return true
	}
	ch := text[pos]
	if strings.IndexByte("(,=:[!&|?{};+-*%<>~^", ch) >= 0 {
		return true
	}
	r, sz := utf8.DecodeLastRuneInString(text[:pos+1])
	if !unicode.IsLetter(r) && !unicode.IsNumber(r) && r != '_' && r != '$' {
		return false
	}
	end := pos + 1
	cur := end - sz
	for cur > 0 {
		pr, psz := utf8.DecodeLastRuneInString(text[:cur])
		if !unicode.IsLetter(pr) && !unicode.IsNumber(pr) && pr != '_' && pr != '$' {
			break
		}
		cur -= psz
	}
	return regexAfterWords[text[cur:end]]
}

func matchClikeRegex(raw string, pos int) int {
	size := len(raw)
	if pos >= size || raw[pos] != '/' {
		return -1
	}
	cur := pos + 1
	hasBody := false
	for cur < size {
		ch := raw[cur]
		if ch == '\r' || ch == '\n' {
			return -1
		}
		if ch == '\\' {
			if cur+1 >= size || raw[cur+1] == '\r' || raw[cur+1] == '\n' {
				return -1
			}
			hasBody = true
			cur += 2
			continue
		}
		if ch == '[' {
			cur++
			closed := false
			for cur < size {
				c := raw[cur]
				if c == '\r' || c == '\n' {
					return -1
				}
				if c == '\\' {
					if cur+1 >= size || raw[cur+1] == '\r' || raw[cur+1] == '\n' {
						return -1
					}
					cur += 2
					continue
				}
				if c == ']' {
					cur++
					closed = true
					break
				}
				cur++
			}
			if !closed {
				return -1
			}
			hasBody = true
			continue
		}
		if ch == '/' {
			if !hasBody {
				return -1
			}
			cur++
			for cur < size && isASCIIAlpha(rune(raw[cur])) {
				cur++
			}
			return cur
		}
		hasBody = true
		cur++
	}
	return -1
}

func matchClikeString(raw string, pos int) int {
	size := len(raw)
	if pos >= size {
		return -1
	}
	q := raw[pos]
	if q != '"' && q != '\'' && q != '`' {
		return -1
	}
	cur := pos + 1
	for cur < size {
		ch := raw[cur]
		if ch == '\\' {
			if cur+1 >= size {
				return -1
			}
			cur += 2
			continue
		}
		if ch == q {
			return cur + 1
		}
		cur++
	}
	return -1
}

func jsLex(raw string) (string, string) {
	var codeOut, maskOut strings.Builder
	codeOut.Grow(len(raw))
	maskOut.Grow(len(raw))
	pos, size := 0, len(raw)
	for pos < size {
		ch := raw[pos]
		if ch == '/' && pos+1 < size {
			nxt := raw[pos+1]
			if nxt == '/' {
				nl := strings.IndexByte(raw[pos:], '\n')
				end := size
				if nl >= 0 {
					end = pos + nl
				}
				spaces := maskNonNewlines(raw[pos:end])
				codeOut.WriteString(spaces)
				maskOut.WriteString(spaces)
				pos = end
				continue
			}
			if nxt == '*' {
				closeRel := strings.Index(raw[pos+2:], "*/")
				end := size
				if closeRel >= 0 {
					end = pos + 2 + closeRel + 2
				}
				chunk := maskNonNewlines(raw[pos:end])
				codeOut.WriteString(chunk)
				maskOut.WriteString(chunk)
				pos = end
				continue
			}
			if nxt != '>' && (pos == 0 || raw[pos-1] != '<') && jsRegexAllowed(raw, pos) {
				if end := matchClikeRegex(raw, pos); end > pos {
					chunk := raw[pos:end]
					codeOut.WriteString(chunk)
					maskOut.WriteString(maskNonNewlines(chunk))
					pos = end
					continue
				}
			}
		}
		if ch == '"' || ch == '\'' || ch == '`' {
			if end := matchClikeString(raw, pos); end > pos {
				chunk := raw[pos:end]
				codeOut.WriteString(chunk)
				maskOut.WriteString(maskNonNewlines(chunk))
				pos = end
				continue
			}
		}
		codeOut.WriteByte(ch)
		maskOut.WriteByte(ch)
		pos++
	}
	return codeOut.String(), maskOut.String()
}

func matchRustLiteral(text string, pos int) int {
	size := len(text)
	cur := pos
	if cur < size && text[cur] == 'b' {
		cur++
	}
	if cur < size && text[cur] == 'r' {
		cur++
		hashes := 0
		for cur < size && text[cur] == '#' {
			hashes++
			cur++
		}
		if cur < size && text[cur] == '"' {
			cur++
			for cur < size {
				if text[cur] == '"' {
					if hashes == 0 {
						if cur+1 < size && text[cur+1] == '"' {
							cur++
							continue
						}
						return cur + 1
					}
					if cur+hashes < size {
						allHash := true
						for k := 1; k <= hashes; k++ {
							if text[cur+k] != '#' {
								allHash = false
								break
							}
						}
						if allHash && (cur+hashes+1 >= size || text[cur+hashes+1] != '"') {
							return cur + hashes + 1
						}
					}
				}
				cur++
			}
		}
		return -1
	}
	if cur < size && text[cur] == '"' {
		cur++
		for cur < size {
			if text[cur] == '\\' {
				if cur+1 >= size {
					return -1
				}
				cur += 2
				continue
			}
			if text[cur] == '"' {
				return cur + 1
			}
			cur++
		}
		return -1
	}
	if cur < size && text[cur] == '\'' {
		cur++
		if cur >= size || text[cur] == '\r' || text[cur] == '\n' {
			return -1
		}
		if text[cur] == '\\' {
			cur++
			if cur >= size {
				return -1
			}
			switch text[cur] {
			case 'x':
				if cur+2 >= size || !isHexDigit(text[cur+1]) || !isHexDigit(text[cur+2]) {
					return -1
				}
				cur += 3
			case 'u':
				if cur+1 >= size || text[cur+1] != '{' {
					return -1
				}
				cur += 2
				digits := 0
				for cur < size && isHexOrUnderscore(text[cur]) {
					digits++
					cur++
				}
				if digits == 0 || cur >= size || text[cur] != '}' {
					return -1
				}
				cur++
			default:
				if text[cur] == '\r' || text[cur] == '\n' {
					return -1
				}
				_, sz := utf8.DecodeRuneInString(text[cur:])
				cur += sz
			}
		} else {
			if text[cur] == '\'' {
				return -1
			}
			_, sz := utf8.DecodeRuneInString(text[cur:])
			cur += sz
		}
		if cur < size && text[cur] == '\'' {
			return cur + 1
		}
		return -1
	}
	return -1
}

func isHexDigit(b byte) bool {
	return (b >= '0' && b <= '9') || (b >= 'a' && b <= 'f') || (b >= 'A' && b <= 'F')
}

func rsLex(text string) (string, string) {
	var codeOut, maskOut strings.Builder
	codeOut.Grow(len(text))
	maskOut.Grow(len(text))
	pos, size := 0, len(text)
	for pos < size {
		ch := text[pos]
		if ch == '/' && pos+1 < size {
			nxt := text[pos+1]
			if nxt == '/' {
				nl := strings.IndexByte(text[pos:], '\n')
				end := size
				if nl >= 0 {
					end = pos + nl
				}
				spaces := maskNonNewlines(text[pos:end])
				codeOut.WriteString(spaces)
				maskOut.WriteString(spaces)
				pos = end
				continue
			}
			if nxt == '*' {
				end := findBlockCommentEnd(text, pos, "/*", "*/", true)
				chunk := maskNonNewlines(text[pos:end])
				codeOut.WriteString(chunk)
				maskOut.WriteString(chunk)
				pos = end
				continue
			}
		}
		if ch == '"' || ch == '\'' || ch == 'r' || ch == 'b' {
			if end := matchRustLiteral(text, pos); end > pos {
				chunk := text[pos:end]
				codeOut.WriteString(chunk)
				maskOut.WriteString(maskNonNewlines(chunk))
				pos = end
				continue
			}
		}
		codeOut.WriteByte(ch)
		maskOut.WriteByte(ch)
		pos++
	}
	return codeOut.String(), maskOut.String()
}

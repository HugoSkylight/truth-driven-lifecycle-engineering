package landing

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
)

var (
	goBuiltinTypes = map[string]bool{
		"any": true, "bool": true, "byte": true, "comparable": true, "complex64": true,
		"complex128": true, "error": true, "float32": true, "float64": true,
		"int": true, "int8": true, "int16": true, "int32": true, "int64": true,
		"rune": true, "string": true, "uint": true, "uint8": true, "uint16": true,
		"uint32": true, "uint64": true, "uintptr": true,
	}
	goNonSUTBuiltins = map[string]bool{
		"any": true, "append": true, "bool": true, "byte": true, "cap": true, "clear": true,
		"complex": true, "complex64": true, "complex128": true, "copy": true, "delete": true,
		"error": true, "float32": true, "float64": true, "imag": true, "int": true,
		"int8": true, "int16": true, "int32": true, "int64": true, "len": true, "make": true,
		"max": true, "min": true, "new": true, "print": true, "println": true, "real": true,
		"rune": true, "string": true, "uint": true, "uint8": true, "uint16": true,
		"uint32": true, "uint64": true, "uintptr": true,
	}
	goStdlibRoots = map[string]bool{
		"archive": true, "arena": true, "bufio": true, "builtin": true, "bytes": true,
		"cmp": true, "compress": true, "container": true, "context": true, "crypto": true,
		"database": true, "debug": true, "embed": true, "encoding": true, "errors": true,
		"expvar": true, "flag": true, "fmt": true, "go": true, "hash": true, "html": true,
		"image": true, "index": true, "io": true, "iter": true, "log": true, "maps": true,
		"math": true, "mime": true, "net": true, "os": true, "path": true, "plugin": true,
		"reflect": true, "regexp": true, "runtime": true, "simd": true, "slices": true,
		"sort": true, "strconv": true, "strings": true, "structs": true, "sync": true,
		"syscall": true, "testing": true, "text": true, "time": true, "unicode": true,
		"unique": true, "unsafe": true, "weak": true,
	}
	goFatalLogImportPaths = map[string]bool{
		"log": true, "k8s.io/klog": true, "k8s.io/klog/v2": true, "github.com/sirupsen/logrus": true,
	}
	goNonFailingTRecvs = map[string]bool{
		"fmt": true, "log": true, "reflect": true, "testing": true,
	}
	goAssertionCtors = map[string]bool{
		"NewWithT": true, "NewGomegaWithT": true,
	}
	goFailingPrefixRe = regexp.MustCompile(`^(?:Expect|Eventually|Consistently|Assert|Require|Check|Must|Ω)(?:$|[^a-z])`)
	goMajorVerRe      = regexp.MustCompile(`^v\d+$`)
)

type goFuncDef struct {
	params        *ast.FieldList
	body          *ast.BlockStmt
	isMethod      bool
	recvVar       string
	recvType      string
	returnTypes   []string
	hasTypeParams bool
	imports       map[string]string
	isTestFile    bool
}

type goPkgVarInit struct {
	names   []string
	values  []ast.Expr
	imports map[string]string
}

type goPkgVarChunk struct {
	declared [][2]string
	inits    []goPkgVarInit
}

type goMethodKey struct {
	recvType string
	method   string
}

type goTypeMeta struct {
	funcReturns    map[string][]string
	methodReturns  map[goMethodKey][]string
	knownRecvTypes map[string]bool
	pkgVarTypes    map[string]string
	pkgExitVars    map[string]string
}

type goCallInfo struct {
	node          *ast.CallExpr
	isSelector    bool
	recv          string
	isChained     bool
	rootRecv      string
	recvExpr      ast.Expr
	callee        string
	isBracketed   bool
	isIndexCall   bool
	indexHeadName string
	indexHasDot   bool
}

type goHelperRef struct {
	isSel     bool
	recv      string
	isChained bool
	rtypeOv   string
	callee    string
	isBrack   bool
}

func goParseFile(filePath, text string) *ast.File {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, filePath, text, 0)
	if err == nil {
		return file
	}
	if file != nil && file.Name != nil && file.Name.Name != "" {
		return nil
	}
	file, err = parser.ParseFile(fset, filePath, "package _\n"+text, 0)
	if err != nil {
		return nil
	}
	return file
}

type goFileAnalysis struct {
	file     *ast.File
	imports  map[string]string
	topFuncs map[string]*goFuncDef
	allFuncs map[string][]*goFuncDef
	order    []string
	vars     goPkgVarChunk
}

var goAnalysisCache struct {
	sync.Mutex
	key   string
	value *goFileAnalysis
}

func goAnalyze(filePath, text string) *goFileAnalysis {
	key := filePath + "\x00" + text
	goAnalysisCache.Lock()
	cached := goAnalysisCache.value
	if cached != nil && goAnalysisCache.key == key {
		goAnalysisCache.Unlock()
		return cached
	}
	goAnalysisCache.Unlock()

	file := goParseFile(filePath, text)
	if file == nil {
		return nil
	}
	imports := goImportMap(file)
	topFuncs, allFuncs, order := goFuncsIndex(file, imports, true)
	analysis := &goFileAnalysis{
		file: file, imports: imports, topFuncs: topFuncs, allFuncs: allFuncs, order: order,
		vars: goPkgVars(file, imports),
	}
	goAnalysisCache.Lock()
	goAnalysisCache.key = key
	goAnalysisCache.value = analysis
	goAnalysisCache.Unlock()
	return analysis
}

func goAddImportEntry(imports map[string]string, alias, spec string) {
	if alias == "." || alias == "_" {
		return
	}
	if alias != "" {
		imports[alias] = spec
		return
	}
	rawParts := strings.Split(spec, "/")
	var parts []string
	for _, p := range rawParts {
		if p != "" && !goMajorVerRe.MatchString(p) {
			parts = append(parts, p)
		}
	}
	if len(parts) > 0 {
		tail := parts[len(parts)-1]
		imports[tail] = spec
		nodash := strings.ReplaceAll(tail, "-", "")
		if nodash != tail {
			imports[nodash] = spec
		}
	}
}

func goImportMap(file *ast.File) map[string]string {
	imports := make(map[string]string)
	for _, imp := range file.Imports {
		if imp.Path == nil {
			continue
		}
		spec, err := strconv.Unquote(imp.Path.Value)
		if err != nil {
			continue
		}
		alias := ""
		if imp.Name != nil {
			alias = imp.Name.Name
		}
		goAddImportEntry(imports, alias, spec)
	}
	return imports
}

func goIsStdlibPkg(pkg string, imports map[string]string, localVars map[string]bool) bool {
	if pkg == "" || localVars[pkg] {
		return false
	}
	if spec, ok := imports[pkg]; ok {
		root := spec
		if slash := strings.IndexByte(spec, '/'); slash >= 0 {
			root = spec[:slash]
		}
		return goStdlibRoots[root]
	}
	return len(imports) == 0 && goStdlibRoots[pkg]
}

func goUnwrapIndex(expr ast.Expr) ast.Expr {
	switch e := expr.(type) {
	case *ast.IndexExpr:
		return e.X
	case *ast.IndexListExpr:
		return e.X
	}
	return expr
}

func goClassifyTypeExpr(expr ast.Expr, imports map[string]string) string {
	for expr != nil {
		switch e := expr.(type) {
		case *ast.StarExpr:
			expr = e.X
			continue
		case *ast.ParenExpr:
			expr = e.X
			continue
		}
		break
	}
	if expr == nil {
		return ""
	}
	expr = goUnwrapIndex(expr)
	switch e := expr.(type) {
	case *ast.SelectorExpr:
		if xid, ok := e.X.(*ast.Ident); ok && goIsStdlibPkg(xid.Name, imports, nil) {
			return "__stdlib__"
		}
		return ""
	case *ast.Ident:
		if !goBuiltinTypes[e.Name] {
			return e.Name
		}
	}
	return ""
}

func goParseRecv(recv *ast.FieldList) (string, string) {
	if recv == nil || len(recv.List) == 0 {
		return "", ""
	}
	f := recv.List[0]
	rvar := ""
	if len(f.Names) > 0 && f.Names[0].Name != "_" {
		rvar = f.Names[0].Name
	}
	t := f.Type
	for {
		if st, ok := t.(*ast.StarExpr); ok {
			t = st.X
			continue
		}
		break
	}
	t = goUnwrapIndex(t)
	id, ok := t.(*ast.Ident)
	if !ok || goBuiltinTypes[id.Name] {
		return "", ""
	}
	return rvar, id.Name
}

func goExtractReturnTypes(results *ast.FieldList, imports map[string]string) []string {
	if results == nil || len(results.List) == 0 {
		return nil
	}
	var out []string
	for _, f := range results.List {
		ct := goClassifyTypeExpr(f.Type, imports)
		if len(f.Names) == 0 {
			out = append(out, ct)
		} else {
			for range len(f.Names) {
				out = append(out, ct)
			}
		}
	}
	return out
}

func goFuncsIndex(file *ast.File, imports map[string]string, isTestFile bool) (map[string]*goFuncDef, map[string][]*goFuncDef, []string) {
	topFuncs := make(map[string]*goFuncDef)
	allFuncs := make(map[string][]*goFuncDef)
	var topOrder []string
	for _, decl := range file.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || fn.Name == nil || fn.Body == nil {
			continue
		}
		name := fn.Name.Name
		isMethod := fn.Recv != nil && len(fn.Recv.List) > 0
		var recvVar, recvType string
		if isMethod {
			recvVar, recvType = goParseRecv(fn.Recv)
			if recvType == "" {
				continue
			}
		}
		hasTypeParams := fn.Type != nil && fn.Type.TypeParams != nil && len(fn.Type.TypeParams.List) > 0
		var params *ast.FieldList
		var retTypes []string
		if fn.Type != nil {
			params = fn.Type.Params
			retTypes = goExtractReturnTypes(fn.Type.Results, imports)
		}
		def := &goFuncDef{
			params:        params,
			body:          fn.Body,
			isMethod:      isMethod,
			recvVar:       recvVar,
			recvType:      recvType,
			returnTypes:   retTypes,
			hasTypeParams: hasTypeParams,
			imports:       imports,
			isTestFile:    isTestFile,
		}
		if !isMethod {
			if _, exists := topFuncs[name]; !exists {
				topFuncs[name] = def
				topOrder = append(topOrder, name)
			}
		}
		allFuncs[name] = append(allFuncs[name], def)
	}
	return topFuncs, allFuncs, topOrder
}

func goPkgVars(file *ast.File, imports map[string]string) goPkgVarChunk {
	var chunk goPkgVarChunk
	for _, decl := range file.Decls {
		gd, ok := decl.(*ast.GenDecl)
		if !ok || gd.Tok != token.VAR {
			continue
		}
		for _, spec := range gd.Specs {
			vs, ok := spec.(*ast.ValueSpec)
			if !ok || len(vs.Names) == 0 {
				continue
			}
			names := make([]string, len(vs.Names))
			for i, n := range vs.Names {
				names[i] = n.Name
			}
			if vs.Type != nil {
				tname := goClassifyTypeExpr(vs.Type, imports)
				for _, n := range names {
					if n != "_" {
						chunk.declared = append(chunk.declared, [2]string{n, tname})
					}
				}
			}
			if len(vs.Values) > 0 {
				chunk.inits = append(chunk.inits, goPkgVarInit{
					names:   names,
					values:  vs.Values,
					imports: imports,
				})
			}
		}
	}
	return chunk
}

func goConstEvalAST(expr ast.Expr) (constVal, bool) {
	if expr == nil {
		return constVal{}, false
	}
	switch e := expr.(type) {
	case *ast.ParenExpr:
		return goConstEvalAST(e.X)
	case *ast.Ident:
		switch e.Name {
		case "true":
			return boolConst(true), true
		case "false":
			return boolConst(false), true
		case "nil":
			return noneConst(), true
		}
		return constVal{}, false
	case *ast.BasicLit:
		switch e.Kind {
		case token.INT:
			if v, err := strconv.ParseInt(e.Value, 0, 64); err == nil {
				return intConst(v), true
			}
			return constVal{}, false
		case token.FLOAT:
			clean := strings.ReplaceAll(e.Value, "_", "")
			if v, err := strconv.ParseFloat(clean, 64); err == nil {
				return floatConst(v), true
			}
			return constVal{}, false
		case token.STRING:
			if strings.HasPrefix(e.Value, "`") && strings.HasSuffix(e.Value, "`") && len(e.Value) >= 2 {
				return stringConst(e.Value[1 : len(e.Value)-1]), true
			}
			if s, err := strconv.Unquote(e.Value); err == nil {
				return stringConst(s), true
			}
			if s, ok := unescapePythonString(e.Value); ok {
				return stringConst(s), true
			}
			return constVal{}, false
		case token.CHAR:
			if len(e.Value) >= 2 && e.Value[0] == '\'' && e.Value[len(e.Value)-1] == '\'' {
				return stringConst(e.Value[1 : len(e.Value)-1]), true
			}
			return constVal{}, false
		}
		return constVal{}, false
	case *ast.UnaryExpr:
		v, ok := goConstEvalAST(e.X)
		if !ok {
			return constVal{}, false
		}
		switch e.Op {
		case token.ADD:
			return pyConstUnary("+", v)
		case token.SUB:
			return pyConstUnary("-", v)
		case token.NOT:
			return pyConstUnary("not", v)
		}
		return constVal{}, false
	case *ast.BinaryExpr:
		switch e.Op {
		case token.LAND:
			l, okL := goConstEvalAST(e.X)
			if !okL {
				return constVal{}, false
			}
			if !l.truthy() {
				return l, true
			}
			return goConstEvalAST(e.Y)
		case token.LOR:
			l, okL := goConstEvalAST(e.X)
			if !okL {
				return constVal{}, false
			}
			if l.truthy() {
				return l, true
			}
			return goConstEvalAST(e.Y)
		}
		l, okL := goConstEvalAST(e.X)
		r, okR := goConstEvalAST(e.Y)
		if !okL || !okR {
			return constVal{}, false
		}
		switch e.Op {
		case token.EQL:
			res, ok := pyConstCompare("==", l, r)
			return boolConst(res), ok
		case token.NEQ:
			res, ok := pyConstCompare("!=", l, r)
			return boolConst(res), ok
		case token.LSS:
			res, ok := pyConstCompare("<", l, r)
			return boolConst(res), ok
		case token.LEQ:
			res, ok := pyConstCompare("<=", l, r)
			return boolConst(res), ok
		case token.GTR:
			res, ok := pyConstCompare(">", l, r)
			return boolConst(res), ok
		case token.GEQ:
			res, ok := pyConstCompare(">=", l, r)
			return boolConst(res), ok
		case token.ADD:
			return pyConstBinary("+", l, r)
		case token.SUB:
			return pyConstBinary("-", l, r)
		case token.MUL:
			return pyConstBinary("*", l, r)
		case token.QUO:
			return pyConstBinary("/", l, r)
		case token.REM:
			return pyConstBinary("%", l, r)
		}
	}
	return constVal{}, false
}

func goIsStandardTestingType(expr ast.Expr) bool {
	if st, ok := expr.(*ast.StarExpr); ok {
		if sel, ok := st.X.(*ast.SelectorExpr); ok {
			if pkg, ok := sel.X.(*ast.Ident); ok {
				if pkg.Name == "testing" && (sel.Sel.Name == "T" || sel.Sel.Name == "B" || sel.Sel.Name == "F") {
					return true
				}
				if pkg.Name == "rapid" && sel.Sel.Name == "T" {
					return true
				}
			}
		}
		return false
	}
	if sel, ok := expr.(*ast.SelectorExpr); ok {
		if pkg, ok := sel.X.(*ast.Ident); ok && pkg.Name == "testing" && sel.Sel.Name == "TB" {
			return true
		}
	}
	return false
}

func goIsCustomTestingType(expr ast.Expr) bool {
	if st, ok := expr.(*ast.StarExpr); ok {
		expr = st.X
	}
	var tail string
	switch e := expr.(type) {
	case *ast.Ident:
		tail = e.Name
	case *ast.SelectorExpr:
		tail = e.Sel.Name
	}
	return len(tail) > 0 && (strings.HasSuffix(tail, "Testing") || strings.HasSuffix(tail, "TB"))
}

func goTestingParams(params *ast.FieldList, includeCustom bool) []string {
	if params == nil {
		return nil
	}
	seen := make(map[string]bool)
	var out []string
	addNames := func(names []*ast.Ident) {
		for _, n := range names {
			if n.Name != "_" && !seen[n.Name] {
				seen[n.Name] = true
				out = append(out, n.Name)
			}
		}
	}
	for _, f := range params.List {
		if goIsStandardTestingType(f.Type) {
			addNames(f.Names)
		}
	}
	if includeCustom {
		for _, f := range params.List {
			if goIsCustomTestingType(f.Type) {
				addNames(f.Names)
			}
		}
	}
	return out
}

func goParamsTakeT(params *ast.FieldList) bool {
	if params == nil {
		return false
	}
	for _, f := range params.List {
		if goIsStandardTestingType(f.Type) || goIsCustomTestingType(f.Type) {
			return true
		}
		if id, ok := f.Type.(*ast.Ident); ok && id.Name == "any" {
			return true
		}
		if iface, ok := f.Type.(*ast.InterfaceType); ok && (iface.Methods == nil || len(iface.Methods.List) == 0) {
			return true
		}
	}
	return false
}

func goStmtHasNonClosureReturn(stmt ast.Stmt) bool {
	found := false
	ast.Inspect(stmt, func(n ast.Node) bool {
		if found || n == nil {
			return false
		}
		if _, isFunc := n.(*ast.FuncLit); isFunc {
			return false
		}
		if _, isRet := n.(*ast.ReturnStmt); isRet {
			found = true
			return false
		}
		return true
	})
	return found
}

func goExprHasSkipCall(node ast.Node, activeT map[string]bool) bool {
	found := false
	ast.Inspect(node, func(n ast.Node) bool {
		if found || n == nil {
			return false
		}
		switch x := n.(type) {
		case *ast.FuncLit, *ast.BlockStmt:
			return false
		case *ast.CallExpr:
			if sel, ok := x.Fun.(*ast.SelectorExpr); ok {
				if id, ok := sel.X.(*ast.Ident); ok && activeT[id.Name] {
					if sel.Sel.Name == "Skip" || sel.Sel.Name == "Skipf" || sel.Sel.Name == "SkipNow" {
						found = true
						return false
					}
				}
			}
		}
		return true
	})
	return found
}

func goDirectSkip(body *ast.BlockStmt, tNames []string) bool {
	if body == nil {
		return false
	}
	activeT := make(map[string]bool)
	for _, n := range tNames {
		if n != "" && n != "_" {
			activeT[n] = true
		}
	}
	if len(activeT) == 0 {
		return false
	}
	for _, stmt := range body.List {
		switch s := stmt.(type) {
		case *ast.IfStmt:
			if s.Init != nil && goExprHasSkipCall(s.Init, activeT) {
				return true
			}
			if s.Cond != nil && goExprHasSkipCall(s.Cond, activeT) {
				return true
			}
			if goStmtHasNonClosureReturn(s) {
				return false
			}
		case *ast.ForStmt:
			if s.Init != nil && goExprHasSkipCall(s.Init, activeT) {
				return true
			}
			if s.Cond != nil && goExprHasSkipCall(s.Cond, activeT) {
				return true
			}
			if s.Post != nil && goExprHasSkipCall(s.Post, activeT) {
				return true
			}
			if goStmtHasNonClosureReturn(s) {
				return false
			}
		case *ast.RangeStmt:
			if s.X != nil && goExprHasSkipCall(s.X, activeT) {
				return true
			}
			if goStmtHasNonClosureReturn(s) {
				return false
			}
		case *ast.SwitchStmt:
			if s.Init != nil && goExprHasSkipCall(s.Init, activeT) {
				return true
			}
			if s.Tag != nil && goExprHasSkipCall(s.Tag, activeT) {
				return true
			}
			if goStmtHasNonClosureReturn(s) {
				return false
			}
		case *ast.TypeSwitchStmt:
			if s.Init != nil && goExprHasSkipCall(s.Init, activeT) {
				return true
			}
			if s.Assign != nil && goExprHasSkipCall(s.Assign, activeT) {
				return true
			}
			if goStmtHasNonClosureReturn(s) {
				return false
			}
		case *ast.SelectStmt, *ast.BlockStmt:
			if goStmtHasNonClosureReturn(s) {
				return false
			}
		default:
			if goExprHasSkipCall(s, activeT) {
				return true
			}
		}
	}
	return false
}

func goHasPBTAnchor(body *ast.BlockStmt) bool {
	if body == nil {
		return false
	}
	found := false
	ast.Inspect(body, func(n ast.Node) bool {
		if found || n == nil {
			return false
		}
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		sel, ok := call.Fun.(*ast.SelectorExpr)
		if !ok {
			return true
		}
		pkg, ok := sel.X.(*ast.Ident)
		if !ok {
			return true
		}
		if pkg.Name == "rapid" && (sel.Sel.Name == "Check" || sel.Sel.Name == "Repeat") {
			found = true
			return false
		}
		if pkg.Name == "statemachine" && (sel.Sel.Name == "Check" || sel.Sel.Name == "Run" || sel.Sel.Name == "ReplayITF") {
			found = true
			return false
		}
		return true
	})
	return found
}

func goTestifyMethodCanFail(method string, args []ast.Expr) bool {
	if method == "New" {
		return false
	}
	if method == "Fail" || method == "FailNow" {
		return true
	}
	switch method {
	case "True":
		if len(args) == 0 {
			return false
		}
		v, ok := goConstEvalAST(args[0])
		return !ok || !v.truthy()
	case "False":
		if len(args) == 0 {
			return false
		}
		v, ok := goConstEvalAST(args[0])
		return !ok || v.truthy()
	case "Nil", "NoError":
		if len(args) == 0 {
			return false
		}
		v, ok := goConstEvalAST(args[0])
		return !ok || v.kind != constNone
	case "NotNil":
		if len(args) == 0 {
			return false
		}
		v, ok := goConstEvalAST(args[0])
		return !ok || v.kind == constNone
	case "Equal", "Exactly", "EqualValues", "Same":
		if len(args) < 2 {
			return true
		}
		v1, ok1 := goConstEvalAST(args[0])
		v2, ok2 := goConstEvalAST(args[1])
		return !ok1 || !ok2 || !sameConstValue(v1, v2)
	case "NotEqual", "NotEqualValues", "NotSame":
		if len(args) < 2 {
			return true
		}
		v1, ok1 := goConstEvalAST(args[0])
		v2, ok2 := goConstEvalAST(args[1])
		return !ok1 || !ok2 || sameConstValue(v1, v2)
	case "Empty", "Zero":
		if len(args) == 0 {
			return false
		}
		v, ok := goConstEvalAST(args[0])
		return !ok || v.truthy()
	case "NotEmpty", "NotZero":
		if len(args) == 0 {
			return false
		}
		v, ok := goConstEvalAST(args[0])
		return !ok || !v.truthy()
	case "Greater", "GreaterOrEqual", "Less", "LessOrEqual":
		if len(args) >= 2 {
			v1, ok1 := goConstEvalAST(args[0])
			v2, ok2 := goConstEvalAST(args[1])
			if ok1 && ok2 {
				op := ">"
				switch method {
				case "GreaterOrEqual":
					op = ">="
				case "Less":
					op = "<"
				case "LessOrEqual":
					op = "<="
				}
				if res, okCmp := pyConstCompare(op, v1, v2); okCmp && res {
					return false
				}
			}
		}
		return true
	}
	if len(args) == 0 {
		return true
	}
	for _, arg := range args {
		if _, ok := goConstEvalAST(arg); !ok {
			return true
		}
	}
	return false
}

func goIsTestifyNewCall(expr ast.Expr) bool {
	call, ok := expr.(*ast.CallExpr)
	if !ok {
		return false
	}
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok || sel.Sel.Name != "New" {
		return false
	}
	id, ok := sel.X.(*ast.Ident)
	return ok && (id.Name == "assert" || id.Name == "require")
}

func goLocalTestifyReceivers(body *ast.BlockStmt, ignored map[*ast.CallExpr]bool) map[string]bool {
	recvs := make(map[string]bool)
	if body == nil {
		return recvs
	}
	ast.Inspect(body, func(n ast.Node) bool {
		if n == nil {
			return false
		}
		if call, ok := n.(*ast.CallExpr); ok && ignored[call] {
			return false
		}
		switch x := n.(type) {
		case *ast.AssignStmt:
			if x.Tok != token.DEFINE && x.Tok != token.ASSIGN {
				return true
			}
			for i := 0; i < len(x.Lhs) && i < len(x.Rhs); i++ {
				if id, ok := x.Lhs[i].(*ast.Ident); ok && id.Name != "_" && goIsTestifyNewCall(x.Rhs[i]) {
					recvs[id.Name] = true
				}
			}
		case *ast.ValueSpec:
			for i := 0; i < len(x.Names) && i < len(x.Values); i++ {
				if x.Names[i].Name != "_" && goIsTestifyNewCall(x.Values[i]) {
					recvs[x.Names[i].Name] = true
				}
			}
		}
		return true
	})
	return recvs
}

func goTestifyCanFail(body *ast.BlockStmt, ignored map[*ast.CallExpr]bool) bool {
	if body == nil {
		return false
	}
	localRecvs := goLocalTestifyReceivers(body, ignored)
	found := false
	ast.Inspect(body, func(n ast.Node) bool {
		if found || n == nil {
			return false
		}
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		if ignored[call] {
			return false
		}
		sel, ok := call.Fun.(*ast.SelectorExpr)
		if !ok {
			return true
		}
		if goIsTestifyNewCall(sel.X) {
			if goTestifyMethodCanFail(sel.Sel.Name, call.Args) {
				found = true
				return false
			}
			return true
		}
		id, ok := sel.X.(*ast.Ident)
		if !ok {
			return true
		}
		if localRecvs[id.Name] {
			if goTestifyMethodCanFail(sel.Sel.Name, call.Args) {
				found = true
				return false
			}
		} else if id.Name == "assert" || id.Name == "require" {
			args := call.Args
			if len(args) > 0 {
				args = args[1:]
			}
			if goTestifyMethodCanFail(sel.Sel.Name, args) {
				found = true
				return false
			}
		}
		return true
	})
	return found
}

func goIsFailMethod(name string) bool {
	switch name {
	case "Error", "Errorf", "Fatal", "Fatalf", "Fail", "FailNow":
		return true
	}
	return false
}

func goDirectFail(body *ast.BlockStmt, activeT map[string]bool, isHelper bool, ignored map[*ast.CallExpr]bool) bool {
	if body == nil {
		return false
	}
	found := false
	ast.Inspect(body, func(n ast.Node) bool {
		if found || n == nil {
			return false
		}
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		if ignored[call] {
			return false
		}
		switch fun := call.Fun.(type) {
		case *ast.Ident:
			if fun.Name == "panic" {
				found = true
				return false
			}
		case *ast.SelectorExpr:
			if !goIsFailMethod(fun.Sel.Name) {
				return true
			}
			if id, ok := fun.X.(*ast.Ident); ok && activeT[id.Name] {
				found = true
				return false
			}
			if isHelper {
				if inner, ok := fun.X.(*ast.SelectorExpr); ok {
					if inner.Sel.Name == "t" || inner.Sel.Name == "tb" || inner.Sel.Name == "rt" {
						found = true
						return false
					}
				}
			}
		}
		return true
	})
	if found {
		return true
	}
	return goTestifyCanFail(body, ignored)
}

func goSelectorRootIdent(expr ast.Expr) string {
	for expr != nil {
		switch e := expr.(type) {
		case *ast.SelectorExpr:
			expr = e.X
		case *ast.Ident:
			return e.Name
		default:
			return ""
		}
	}
	return ""
}

func goCollectCalls(body *ast.BlockStmt, ignored map[*ast.CallExpr]bool) []goCallInfo {
	if body == nil {
		return nil
	}
	var calls []goCallInfo
	ast.Inspect(body, func(n ast.Node) bool {
		if n == nil {
			return false
		}
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		if ignored[call] {
			return false
		}
		fun := call.Fun
		isBracketed := false
		isIndexCall := false
		indexHeadName := ""
		indexHasDot := false
		switch f := fun.(type) {
		case *ast.IndexExpr:
			isBracketed = true
			isIndexCall = true
			switch ix := f.X.(type) {
			case *ast.Ident:
				indexHeadName = ix.Name
			case *ast.SelectorExpr:
				indexHasDot = true
			}
			fun = f.X
		case *ast.IndexListExpr:
			isBracketed = true
			fun = f.X
		}
		switch f := fun.(type) {
		case *ast.Ident:
			calls = append(calls, goCallInfo{
				node:          call,
				callee:        f.Name,
				isBracketed:   isBracketed,
				isIndexCall:   isIndexCall,
				indexHeadName: indexHeadName,
				indexHasDot:   indexHasDot,
			})
		case *ast.SelectorExpr:
			info := goCallInfo{
				node:        call,
				isSelector:  true,
				callee:      f.Sel.Name,
				isBracketed: isBracketed,
				isIndexCall: isIndexCall,
				indexHasDot: indexHasDot,
			}
			switch rx := f.X.(type) {
			case *ast.Ident:
				info.recv = rx.Name
				info.rootRecv = rx.Name
			case *ast.SelectorExpr:
				info.recv = rx.Sel.Name
				info.isChained = true
				info.rootRecv = goSelectorRootIdent(rx)
			default:
				info.recvExpr = f.X
			}
			calls = append(calls, info)
		default:
			if isIndexCall {
				calls = append(calls, goCallInfo{
					node:        call,
					isIndexCall: true,
				})
			}
		}
		return true
	})
	return calls
}

func goArgIsT(arg ast.Expr, activeT map[string]bool) bool {
	for arg != nil {
		switch e := arg.(type) {
		case *ast.ParenExpr:
			arg = e.X
			continue
		case *ast.UnaryExpr:
			if e.Op == token.AND {
				arg = e.X
				continue
			}
		case *ast.Ident:
			return activeT[e.Name]
		}
		break
	}
	return false
}

func goArgsPassT(args []ast.Expr, activeT map[string]bool) bool {
	for _, arg := range args {
		if goArgIsT(arg, activeT) {
			return true
		}
	}
	return false
}

func goExitArgCanFail(args []ast.Expr) bool {
	if len(args) == 0 {
		return false
	}
	v, ok := goConstEvalAST(args[0])
	return !ok || !sameConstValue(v, intConst(0))
}

func goRHSExitKind(expr ast.Expr, imports map[string]string, exitVars map[string]string, funcs map[string][]*goFuncDef) string {
	for expr != nil {
		if p, ok := expr.(*ast.ParenExpr); ok {
			expr = p.X
			continue
		}
		break
	}
	if expr == nil {
		return ""
	}
	switch e := expr.(type) {
	case *ast.SelectorExpr:
		id, ok := e.X.(*ast.Ident)
		if !ok {
			return ""
		}
		r, m := id.Name, e.Sel.Name
		if m == "Exit" && (r == "os" || imports[r] == "os") {
			return "os_exit"
		}
		if strings.HasPrefix(m, "Fatal") && (r == "log" || r == "klog" || r == "logger" || goFatalLogImportPaths[imports[r]]) {
			return "fatal"
		}
	case *ast.Ident:
		if ek, ok := exitVars[e.Name]; ok {
			return ek
		}
		for _, d := range funcs[e.Name] {
			if !d.isMethod {
				return "func:" + e.Name
			}
		}
	case *ast.FuncLit:
		if e.Body == nil {
			return ""
		}
		firstParam := ""
		if e.Type != nil && e.Type.Params != nil {
			for _, f := range e.Type.Params.List {
				for _, n := range f.Names {
					if n.Name != "_" {
						firstParam = n.Name
						break
					}
				}
				if firstParam != "" {
					break
				}
			}
		}
		for _, call := range goCollectCalls(e.Body, nil) {
			if !call.isSelector && call.callee == "panic" {
				return "fatal"
			}
			if call.isSelector {
				if !call.isChained && call.callee == "Exit" && (call.recv == "os" || imports[call.recv] == "os") {
					if firstParam != "" && len(call.node.Args) > 0 {
						if aid, ok := call.node.Args[0].(*ast.Ident); ok && aid.Name == firstParam {
							return "os_exit"
						}
					}
					if goExitArgCanFail(call.node.Args) {
						return "fatal"
					}
				}
				if strings.HasPrefix(call.callee, "Fatal") && (call.recv == "log" || call.recv == "klog" || call.recv == "logger" || (!call.isChained && goFatalLogImportPaths[imports[call.recv]])) {
					return "fatal"
				}
			}
		}
	}
	return ""
}

func goInferExprTypes(
	expr ast.Expr,
	varTypes map[string]string,
	localVars map[string]bool,
	funcReturns map[string][]string,
	methodReturns map[goMethodKey][]string,
	knownRecvTypes map[string]bool,
	imports map[string]string,
	depth int,
) []string {
	if depth > 4 || expr == nil {
		return []string{""}
	}
	for expr != nil {
		switch e := expr.(type) {
		case *ast.ParenExpr:
			expr = e.X
			continue
		case *ast.UnaryExpr:
			if e.Op == token.AND {
				expr = e.X
				continue
			}
		case *ast.StarExpr:
			expr = e.X
			continue
		}
		break
	}
	if expr == nil {
		return []string{""}
	}
	switch e := expr.(type) {
	case *ast.CompositeLit:
		return []string{goClassifyTypeExpr(e.Type, imports)}
	case *ast.TypeAssertExpr:
		return []string{goClassifyTypeExpr(e.Type, imports), ""}
	case *ast.CallExpr:
		fun := e.Fun
		if p, ok := fun.(*ast.ParenExpr); ok {
			return []string{goClassifyTypeExpr(p.X, imports)}
		}
		fun = goUnwrapIndex(fun)
		switch f := fun.(type) {
		case *ast.Ident:
			if f.Name == "new" && len(e.Args) > 0 {
				return []string{goClassifyTypeExpr(e.Args[0], imports)}
			}
			if rets, ok := funcReturns[f.Name]; ok {
				return rets
			}
			if knownRecvTypes[f.Name] {
				return []string{f.Name}
			}
			return []string{""}
		case *ast.SelectorExpr:
			if rxID, ok := f.X.(*ast.Ident); ok {
				_, inImp := imports[rxID.Name]
				if inImp || !localVars[rxID.Name] {
					if goIsStdlibPkg(rxID.Name, imports, localVars) {
						return []string{"__stdlib__"}
					}
					if inImp {
						return []string{""}
					}
				}
			}
			recvT := goInferExprTypes(f.X, varTypes, localVars, funcReturns, methodReturns, knownRecvTypes, imports, depth+1)
			r := ""
			if len(recvT) > 0 {
				r = recvT[0]
			}
			if r == "__stdlib__" {
				return []string{"__stdlib__"}
			}
			if r != "" {
				if rets, ok := methodReturns[goMethodKey{recvType: r, method: f.Sel.Name}]; ok {
					return rets
				}
			}
			return []string{""}
		}
		return []string{""}
	case *ast.Ident:
		return []string{varTypes[e.Name]}
	}
	return []string{""}
}

func goBuildTypeMeta(funcs map[string][]*goFuncDef, pkgVarChunks []goPkgVarChunk) *goTypeMeta {
	funcReturns := make(map[string][]string)
	methodReturns := make(map[goMethodKey][]string)
	knownRecvTypes := make(map[string]bool)
	for name, defs := range funcs {
		for _, d := range defs {
			if d.isMethod {
				if d.recvType != "" {
					knownRecvTypes[d.recvType] = true
					key := goMethodKey{recvType: d.recvType, method: name}
					if len(d.returnTypes) > 0 {
						if _, exists := methodReturns[key]; !exists {
							methodReturns[key] = d.returnTypes
						}
					}
				}
			} else if len(d.returnTypes) > 0 {
				if _, exists := funcReturns[name]; !exists {
					funcReturns[name] = d.returnTypes
				}
			}
		}
	}
	pkgVarTypes := make(map[string]string)
	pkgExitVars := make(map[string]string)
	var allInits []goPkgVarInit
	for _, chunk := range pkgVarChunks {
		for _, pair := range chunk.declared {
			pkgVarTypes[pair[0]] = pair[1]
		}
		allInits = append(allInits, chunk.inits...)
	}
	for range 2 {
		for _, init := range allInits {
			if len(init.names) > 1 && len(init.values) == 1 {
				inferred := goInferExprTypes(init.values[0], pkgVarTypes, nil, funcReturns, methodReturns, knownRecvTypes, init.imports, 0)
				for idx, n := range init.names {
					if n != "_" && idx < len(inferred) && inferred[idx] != "" {
						pkgVarTypes[n] = inferred[idx]
					}
				}
			} else {
				for idx, n := range init.names {
					if n == "_" || idx >= len(init.values) {
						continue
					}
					expr := init.values[idx]
					if pkgVarTypes[n] == "" {
						inferred := goInferExprTypes(expr, pkgVarTypes, nil, funcReturns, methodReturns, knownRecvTypes, init.imports, 0)
						if len(inferred) > 0 && inferred[0] != "" {
							pkgVarTypes[n] = inferred[0]
						}
					}
					if ek := goRHSExitKind(expr, init.imports, pkgExitVars, funcs); ek != "" {
						pkgExitVars[n] = ek
					}
				}
			}
		}
	}
	return &goTypeMeta{
		funcReturns:    funcReturns,
		methodReturns:  methodReturns,
		knownRecvTypes: knownRecvTypes,
		pkgVarTypes:    pkgVarTypes,
		pkgExitVars:    pkgExitVars,
	}
}

func goInferBodyEnv(
	body *ast.BlockStmt,
	params *ast.FieldList,
	recvVar, recvType string,
	imports map[string]string,
	funcs map[string][]*goFuncDef,
	meta *goTypeMeta,
	enclosingVarTypes map[string]string,
	enclosingLocalVars map[string]bool,
	enclosingExitVars map[string]string,
) (map[string]string, map[string]bool, map[string]string) {
	varTypes := make(map[string]string)
	if enclosingVarTypes != nil {
		for k, v := range enclosingVarTypes {
			varTypes[k] = v
		}
	} else {
		for k, v := range meta.pkgVarTypes {
			varTypes[k] = v
		}
	}
	localVars := make(map[string]bool)
	for k, v := range enclosingLocalVars {
		localVars[k] = v
	}
	exitVars := make(map[string]string)
	if enclosingExitVars != nil {
		for k, v := range enclosingExitVars {
			exitVars[k] = v
		}
	} else {
		for k, v := range meta.pkgExitVars {
			exitVars[k] = v
		}
	}
	if recvVar != "" && recvVar != "_" {
		varTypes[recvVar] = recvType
		localVars[recvVar] = true
		delete(exitVars, recvVar)
	}
	if params != nil {
		for _, f := range params.List {
			pt := goClassifyTypeExpr(f.Type, imports)
			for _, n := range f.Names {
				if n.Name != "_" {
					varTypes[n.Name] = pt
					localVars[n.Name] = true
					delete(exitVars, n.Name)
				}
			}
		}
	}
	if body == nil {
		return varTypes, localVars, exitVars
	}

	applyBinding := func(names []string, explicitType string, values []ast.Expr) {
		if len(names) > 1 && len(values) == 1 {
			inferred := goInferExprTypes(values[0], varTypes, localVars, meta.funcReturns, meta.methodReturns, meta.knownRecvTypes, imports, 0)
			for idx, n := range names {
				if n == "_" {
					continue
				}
				localVars[n] = true
				delete(exitVars, n)
				t := explicitType
				if t == "" && idx < len(inferred) {
					t = inferred[idx]
				}
				varTypes[n] = t
			}
			return
		}
		for idx, n := range names {
			if n == "_" {
				continue
			}
			localVars[n] = true
			delete(exitVars, n)
			var expr ast.Expr
			if idx < len(values) {
				expr = values[idx]
			}
			if explicitType != "" {
				varTypes[n] = explicitType
			} else if expr != nil {
				inferred := goInferExprTypes(expr, varTypes, localVars, meta.funcReturns, meta.methodReturns, meta.knownRecvTypes, imports, 0)
				if len(inferred) > 0 {
					varTypes[n] = inferred[0]
				} else {
					varTypes[n] = ""
				}
			} else {
				varTypes[n] = ""
			}
			if expr != nil {
				if ek := goRHSExitKind(expr, imports, exitVars, funcs); ek != "" {
					exitVars[n] = ek
				}
			}
		}
	}

	ast.Inspect(body, func(n ast.Node) bool {
		if n == nil {
			return false
		}
		if _, isFunc := n.(*ast.FuncLit); isFunc {
			return false
		}
		switch x := n.(type) {
		case *ast.ValueSpec:
			names := make([]string, len(x.Names))
			for i, id := range x.Names {
				names[i] = id.Name
			}
			explicitType := ""
			if x.Type != nil {
				explicitType = goClassifyTypeExpr(x.Type, imports)
			}
			applyBinding(names, explicitType, x.Values)
		case *ast.AssignStmt:
			if x.Tok != token.DEFINE {
				return true
			}
			var names []string
			for _, lhs := range x.Lhs {
				if id, ok := lhs.(*ast.Ident); ok {
					names = append(names, id.Name)
				} else {
					names = append(names, "_")
				}
			}
			applyBinding(names, "", x.Rhs)
		case *ast.RangeStmt:
			if x.Tok == token.DEFINE {
				for _, target := range []ast.Expr{x.Key, x.Value} {
					if id, ok := target.(*ast.Ident); ok && id.Name != "_" {
						localVars[id.Name] = true
						varTypes[id.Name] = ""
						delete(exitVars, id.Name)
					}
				}
			}
		}
		return true
	})

	return varTypes, localVars, exitVars
}

func goResolveCallee(
	funcs map[string][]*goFuncDef,
	callee string,
	isSelector bool,
	recv string,
	importedPkgs map[string]string,
	varTypes map[string]string,
	localVars map[string]bool,
	recvTypeOverride string,
	isChained bool,
	isBracketed bool,
	passesT bool,
	nameFallback bool,
) []*goFuncDef {
	if isSelector {
		if !isChained {
			if _, inImp := importedPkgs[recv]; inImp {
				return nil
			}
		}
		rtype := recvTypeOverride
		if rtype == "" && !isChained {
			rtype = varTypes[recv]
		}
		if rtype == "__stdlib__" || (rtype == "" && !nameFallback) {
			return nil
		}
		var matched []*goFuncDef
		for _, d := range funcs[callee] {
			if !d.isMethod {
				continue
			}
			if rtype != "" && d.recvType != rtype {
				continue
			}
			if passesT && !goParamsTakeT(d.params) {
				continue
			}
			matched = append(matched, d)
		}
		return matched
	}
	if localVars[callee] {
		return nil
	}
	var matched []*goFuncDef
	for _, d := range funcs[callee] {
		if d.isMethod {
			continue
		}
		if isBracketed && !d.hasTypeParams {
			continue
		}
		if passesT && (d.params == nil || len(d.params.List) == 0) {
			continue
		}
		matched = append(matched, d)
	}
	return matched
}

func goFuzzHasSUTCall(
	body *ast.BlockStmt,
	tNames []string,
	imports map[string]string,
	varTypes map[string]string,
	localVars map[string]bool,
	meta *goTypeMeta,
) bool {
	if body == nil {
		return false
	}
	skipRecvs := goLocalTestifyReceivers(body, nil)
	skipRecvs["assert"] = true
	skipRecvs["require"] = true
	for _, n := range tNames {
		if n != "" && n != "_" {
			skipRecvs[n] = true
		}
	}
	for _, call := range goCollectCalls(body, nil) {
		if call.isSelector {
			if !call.isChained {
				if skipRecvs[call.recv] {
					continue
				}
				if call.recv != "" && (goIsStdlibPkg(call.recv, imports, localVars) || varTypes[call.recv] == "__stdlib__") {
					continue
				}
				if call.recv == "" && call.recvExpr != nil {
					inferred := goInferExprTypes(call.recvExpr, varTypes, localVars, meta.funcReturns, meta.methodReturns, meta.knownRecvTypes, imports, 0)
					if len(inferred) > 0 && inferred[0] == "__stdlib__" {
						continue
					}
				}
			} else if call.rootRecv != "" && (goIsStdlibPkg(call.rootRecv, imports, localVars) || varTypes[call.rootRecv] == "__stdlib__") {
				continue
			}
			return true
		}
		if call.callee == "" || goNonSUTBuiltins[call.callee] {
			continue
		}
		return true
	}
	return false
}

func goParseRefExpr(expr ast.Expr) (isSel bool, recvID string, isChained bool, name string, isBrack bool, isNil bool) {
	for expr != nil {
		if p, ok := expr.(*ast.ParenExpr); ok {
			expr = p.X
			continue
		}
		break
	}
	if expr == nil {
		return
	}
	switch e := expr.(type) {
	case *ast.IndexExpr:
		isBrack = true
		expr = e.X
	case *ast.IndexListExpr:
		isBrack = true
		expr = e.X
	}
	switch e := expr.(type) {
	case *ast.Ident:
		if e.Name == "nil" {
			isNil = true
			return
		}
		name = e.Name
	case *ast.SelectorExpr:
		isSel = true
		name = e.Sel.Name
		switch rx := e.X.(type) {
		case *ast.Ident:
			recvID = rx.Name
		case *ast.SelectorExpr:
			recvID = rx.Sel.Name
			isChained = true
		default:
			isChained = true
		}
	}
	return
}

func goUnwrapFuncLit(expr ast.Expr) *ast.FuncLit {
	for expr != nil {
		if p, ok := expr.(*ast.ParenExpr); ok {
			expr = p.X
			continue
		}
		break
	}
	lit, _ := expr.(*ast.FuncLit)
	return lit
}

func goHasCallbackWrapper(body *ast.BlockStmt) bool {
	if body == nil {
		return false
	}
	found := false
	ast.Inspect(body, func(n ast.Node) bool {
		if found || n == nil {
			return false
		}
		if id, ok := n.(*ast.Ident); ok {
			if id.Name == "Run" || id.Name == "Fuzz" || id.Name == "rapid" || id.Name == "synctest" {
				found = true
				return false
			}
		}
		return true
	})
	return found
}

func goOnlySkippedSubtests(body *ast.BlockStmt, runCalls map[*ast.CallExpr]bool, activeT map[string]bool) bool {
	if body == nil {
		return true
	}
	for _, stmt := range body.List {
		switch s := stmt.(type) {
		case *ast.EmptyStmt:
			continue
		case *ast.ExprStmt:
			call, ok := s.X.(*ast.CallExpr)
			if !ok {
				return false
			}
			if runCalls[call] {
				continue
			}
			if sel, ok := call.Fun.(*ast.SelectorExpr); ok && sel.Sel.Name == "Parallel" && len(call.Args) == 0 {
				if id, ok := sel.X.(*ast.Ident); ok && activeT[id.Name] {
					continue
				}
			}
			return false
		case *ast.ForStmt:
			if !goOnlySkippedSubtests(s.Body, runCalls, activeT) {
				return false
			}
		case *ast.RangeStmt:
			if !goOnlySkippedSubtests(s.Body, runCalls, activeT) {
				return false
			}
		default:
			return false
		}
	}
	return true
}

func goVisitKey(d *goFuncDef, name string) string {
	if d.isMethod && d.recvType != "" {
		return d.recvType + "." + name
	}
	return name
}

func goCopyVisitedWith(visited map[string]bool, key string) map[string]bool {
	cp := make(map[string]bool, len(visited)+1)
	for k, v := range visited {
		cp[k] = v
	}
	cp[key] = true
	return cp
}

func goMergeTNames(a, b []string) []string {
	seen := make(map[string]bool)
	var out []string
	for _, list := range [][]string{a, b} {
		for _, n := range list {
			if n != "" && n != "_" && !seen[n] {
				seen[n] = true
				out = append(out, n)
			}
		}
	}
	return out
}

func goEvalBody(
	body *ast.BlockStmt,
	tNames []string,
	funcs map[string][]*goFuncDef,
	visited map[string]bool,
	params *ast.FieldList,
	recvVar, recvType string,
	meta *goTypeMeta,
	enclosingVarTypes map[string]string,
	enclosingLocalVars map[string]bool,
	enclosingExitVars map[string]string,
	isHelper bool,
	allowUnresolvedT bool,
	importedPkgs map[string]string,
	inTestFile bool,
) (bool, bool) {
	if goDirectSkip(body, tNames) {
		return true, false
	}

	activeT := make(map[string]bool)
	for _, n := range tNames {
		if n != "" && n != "_" {
			activeT[n] = true
		}
	}
	hasWrapper := goHasCallbackWrapper(body)
	if !hasWrapper && goDirectFail(body, activeT, isHelper, nil) {
		return false, true
	}

	if meta == nil {
		meta = goBuildTypeMeta(funcs, nil)
	}
	bodyVarTypes, bodyLocalVars, bodyExitVars := goInferBodyEnv(
		body, params, recvVar, recvType, importedPkgs, funcs, meta,
		enclosingVarTypes, enclosingLocalVars, enclosingExitVars,
	)

	evalInline := func(cbBody *ast.BlockStmt, cbT []string, cbParams *ast.FieldList) (bool, bool) {
		return goEvalBody(
			cbBody, cbT, funcs, visited, cbParams, "", "", meta,
			bodyVarTypes, bodyLocalVars, bodyExitVars,
			isHelper, allowUnresolvedT, importedPkgs, inTestFile,
		)
	}

	evalDef := func(h *goFuncDef, name string) (bool, bool) {
		return goEvalBody(
			h.body, goTestingParams(h.params, true), funcs, goCopyVisitedWith(visited, goVisitKey(h, name)),
			h.params, h.recvVar, h.recvType, meta, nil, nil, nil,
			true, allowUnresolvedT, h.imports, h.isTestFile,
		)
	}

	resolve := func(name string, isSel bool, recv string, isChained bool, rtypeOv string, isBrack bool, passesT bool, nameFallback bool) []*goFuncDef {
		return goResolveCallee(
			funcs, name, isSel, recv, importedPkgs,
			bodyVarTypes, bodyLocalVars, rtypeOv, isChained, isBrack, passesT, nameFallback,
		)
	}

	ignored := make(map[*ast.CallExpr]bool)
	var extraHelperRefs []goHelperRef

	if hasWrapper && body != nil {
		runCalls := make(map[*ast.CallExpr]bool)
		var runResults [][2]bool
		if len(activeT) > 0 {
			ast.Inspect(body, func(n ast.Node) bool {
				if n == nil {
					return false
				}
				call, ok := n.(*ast.CallExpr)
				if !ok {
					return true
				}
				sel, ok := call.Fun.(*ast.SelectorExpr)
				if !ok || sel.Sel.Name != "Run" {
					return true
				}
				id, ok := sel.X.(*ast.Ident)
				if !ok || !activeT[id.Name] {
					return true
				}
				ignored[call] = true
				runCalls[call] = true
				if len(call.Args) < 2 {
					runResults = append(runResults, [2]bool{false, false})
					return false
				}
				if lit := goUnwrapFuncLit(call.Args[1]); lit != nil {
					subT := goTestingParams(lit.Type.Params, isHelper)
					if len(subT) == 0 {
						subT = tNames
					}
					sk, cf := evalInline(lit.Body, subT, lit.Type.Params)
					runResults = append(runResults, [2]bool{sk, cf})
					return false
				}
				isSel, recvID, isChained, refName, isBrack, isNil := goParseRefExpr(call.Args[1])
				var defs []*goFuncDef
				if refName != "" {
					for _, d := range resolve(refName, isSel, recvID, isChained, "", isBrack, true, false) {
						if !visited[goVisitKey(d, refName)] {
							defs = append(defs, d)
						}
					}
				}
				if len(defs) > 0 {
					allSk := true
					anyCF := false
					for _, h := range defs {
						sk, cf := evalDef(h, refName)
						if !sk {
							allSk = false
						}
						if cf && !sk {
							anyCF = true
						}
					}
					runResults = append(runResults, [2]bool{allSk, anyCF})
				} else if allowUnresolvedT && !isNil && !visited[refName] {
					runResults = append(runResults, [2]bool{false, true})
				} else {
					runResults = append(runResults, [2]bool{false, false})
				}
				return false
			})
		}

		if len(runResults) > 0 {
			allSk := true
			anyCF := false
			for _, r := range runResults {
				if !r[0] {
					allSk = false
				}
				if r[1] && !r[0] {
					anyCF = true
				}
			}
			if allSk && goOnlySkippedSubtests(body, runCalls, activeT) {
				return true, false
			}
			if anyCF {
				return false, true
			}
		}

		fuzzFailed := false
		if len(activeT) > 0 {
			ast.Inspect(body, func(n ast.Node) bool {
				if fuzzFailed || n == nil {
					return false
				}
				call, ok := n.(*ast.CallExpr)
				if !ok {
					return true
				}
				if ignored[call] {
					return false
				}
				sel, ok := call.Fun.(*ast.SelectorExpr)
				if !ok || sel.Sel.Name != "Fuzz" {
					return true
				}
				id, ok := sel.X.(*ast.Ident)
				if !ok || !activeT[id.Name] {
					return true
				}
				ignored[call] = true
				if len(call.Args) == 0 {
					return false
				}
				if lit := goUnwrapFuncLit(call.Args[0]); lit != nil {
					subT := goTestingParams(lit.Type.Params, true)
					fuzzT := subT
					if len(fuzzT) == 0 {
						fuzzT = tNames
					}
					sk, cf := evalInline(lit.Body, fuzzT, lit.Type.Params)
					if cf && !sk {
						fuzzFailed = true
						return false
					}
					if !sk {
						cbVarTypes, cbLocalVars, _ := goInferBodyEnv(
							lit.Body, lit.Type.Params, "", "", importedPkgs, funcs, meta,
							bodyVarTypes, bodyLocalVars, bodyExitVars,
						)
						if goFuzzHasSUTCall(lit.Body, fuzzT, importedPkgs, cbVarTypes, cbLocalVars, meta) {
							fuzzFailed = true
							return false
						}
					}
					return false
				}
				isSel, recvID, isChained, refName, isBrack, isNil := goParseRefExpr(call.Args[0])
				var defs []*goFuncDef
				if refName != "" {
					for _, d := range resolve(refName, isSel, recvID, isChained, "", isBrack, true, false) {
						if !visited[goVisitKey(d, refName)] {
							defs = append(defs, d)
						}
					}
				}
				if len(defs) > 0 {
					for _, h := range defs {
						hT := goTestingParams(h.params, true)
						sk, cf := evalDef(h, refName)
						if !sk {
							if cf {
								fuzzFailed = true
								return false
							}
							hVarTypes, hLocalVars, _ := goInferBodyEnv(
								h.body, h.params, h.recvVar, h.recvType, h.imports, funcs, meta, nil, nil, nil,
							)
							if goFuzzHasSUTCall(h.body, hT, h.imports, hVarTypes, hLocalVars, meta) {
								fuzzFailed = true
								return false
							}
						}
					}
				} else if allowUnresolvedT && !isNil && !visited[refName] {
					fuzzFailed = true
				}
				return false
			})
		}
		if fuzzFailed {
			return false, true
		}

		hasEmptyInlineRapid := false
		inlineRapidOK := 0
		hasNonInlineRapid := false
		ast.Inspect(body, func(n ast.Node) bool {
			if n == nil {
				return false
			}
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			if ignored[call] {
				return false
			}
			sel, ok := call.Fun.(*ast.SelectorExpr)
			if !ok || (sel.Sel.Name != "Check" && sel.Sel.Name != "Repeat") {
				return true
			}
			id, ok := sel.X.(*ast.Ident)
			if !ok || id.Name != "rapid" {
				return true
			}
			var lit *ast.FuncLit
			for _, arg := range call.Args {
				if fl := goUnwrapFuncLit(arg); fl != nil {
					lit = fl
					break
				}
			}
			if lit == nil {
				hasNonInlineRapid = true
				propParts := call.Args
				if len(propParts) > 0 {
					propParts = propParts[1:]
				}
				allResolved := len(propParts) > 0
				for _, part := range propParts {
					isSel, recvID, isChained, refName, isBrack, _ := goParseRefExpr(part)
					if refName != "" {
						extraHelperRefs = append(extraHelperRefs, goHelperRef{
							isSel: isSel, recv: recvID, isChained: isChained, callee: refName, isBrack: isBrack,
						})
					}
					if refName == "" || len(resolve(refName, isSel, recvID, isChained, "", isBrack, false, false)) == 0 {
						allResolved = false
					}
				}
				if allResolved {
					ignored[call] = true
				}
				return false
			}
			if lit.Body == nil || len(lit.Body.List) == 0 {
				hasEmptyInlineRapid = true
				ignored[call] = true
				return false
			}
			rtNames := goTestingParams(lit.Type.Params, true)
			sk, cf := evalInline(lit.Body, goMergeTNames(rtNames, tNames), lit.Type.Params)
			if cf && !sk {
				inlineRapidOK++
			} else {
				ignored[call] = true
			}
			return false
		})
		if inlineRapidOK > 0 {
			return false, true
		}
		if hasEmptyInlineRapid && !hasNonInlineRapid {
			return false, false
		}

		synctestFailed := false
		ast.Inspect(body, func(n ast.Node) bool {
			if synctestFailed || n == nil {
				return false
			}
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			if ignored[call] {
				return false
			}
			sel, ok := call.Fun.(*ast.SelectorExpr)
			if !ok || sel.Sel.Name != "Test" {
				return true
			}
			id, ok := sel.X.(*ast.Ident)
			if !ok || id.Name != "synctest" {
				return true
			}
			ignored[call] = true
			if len(call.Args) >= 2 {
				if lit := goUnwrapFuncLit(call.Args[1]); lit != nil {
					subT := goTestingParams(lit.Type.Params, true)
					if len(subT) == 0 {
						subT = tNames
					}
					sk, cf := evalInline(lit.Body, subT, lit.Type.Params)
					if cf && !sk {
						synctestFailed = true
					}
				} else {
					isSel, recvID, isChained, refName, isBrack, isNil := goParseRefExpr(call.Args[1])
					if refName != "" && len(resolve(refName, isSel, recvID, isChained, "", isBrack, true, false)) > 0 {
						extraHelperRefs = append(extraHelperRefs, goHelperRef{
							isSel: isSel, recv: recvID, isChained: isChained, callee: refName, isBrack: isBrack,
						})
					} else if allowUnresolvedT && !isNil && !visited[refName] {
						synctestFailed = true
					}
				}
			}
			return false
		})
		if synctestFailed {
			return false, true
		}

		if goDirectFail(body, activeT, isHelper, ignored) {
			return false, true
		}
	}

	calls := goCollectCalls(body, ignored)

	callRecvType := func(call goCallInfo) string {
		if !call.isSelector || call.recv != "" || call.recvExpr == nil {
			return ""
		}
		inferred := goInferExprTypes(call.recvExpr, bodyVarTypes, bodyLocalVars, meta.funcReturns, meta.methodReturns, meta.knownRecvTypes, importedPkgs, 0)
		if len(inferred) > 0 {
			return inferred[0]
		}
		return ""
	}

	for _, call := range calls {
		if call.callee == "" {
			continue
		}
		if call.isSelector {
			if !call.isChained && call.callee == "Exit" && (call.recv == "os" || importedPkgs[call.recv] == "os") && goExitArgCanFail(call.node.Args) {
				return false, true
			}
			if strings.HasPrefix(call.callee, "Fatal") && (call.recv == "log" || call.recv == "klog" || call.recv == "logger" || (!call.isChained && goFatalLogImportPaths[importedPkgs[call.recv]])) {
				vt := bodyVarTypes[call.recv]
				if call.isChained || vt == "" || vt == "__stdlib__" || len(resolve(call.callee, true, call.recv, false, "", false, false, false)) == 0 {
					return false, true
				}
			}
		} else if target, ok := bodyExitVars[call.callee]; ok {
			if target == "os_exit" {
				if goExitArgCanFail(call.node.Args) {
					return false, true
				}
			} else if target == "fatal" {
				return false, true
			} else if strings.HasPrefix(target, "func:") {
				extraHelperRefs = append(extraHelperRefs, goHelperRef{callee: target[5:]})
			}
		}
	}

	type helperKey struct {
		isSel    bool
		effRType string
		recv     string
		callee   string
		isBrack  bool
	}
	seenHelpers := make(map[helperKey]bool)
	var helperTargets []goHelperRef
	for _, call := range calls {
		if call.callee == "" {
			continue
		}
		if call.isSelector && !call.isChained && activeT[call.recv] {
			continue
		}
		helperTargets = append(helperTargets, goHelperRef{
			isSel: call.isSelector, recv: call.recv, isChained: call.isChained,
			rtypeOv: callRecvType(call), callee: call.callee, isBrack: call.isBracketed,
		})
	}
	helperTargets = append(helperTargets, extraHelperRefs...)
	for _, ht := range helperTargets {
		effRType := ht.rtypeOv
		if effRType == "" && !ht.isChained {
			effRType = bodyVarTypes[ht.recv]
		}
		key := helperKey{isSel: ht.isSel, callee: ht.callee, isBrack: ht.isBrack}
		if ht.isSel {
			key.effRType = effRType
			key.recv = ht.recv
		}
		if seenHelpers[key] {
			continue
		}
		seenHelpers[key] = true
		defs := resolve(ht.callee, ht.isSel, ht.recv, ht.isChained, ht.rtypeOv, ht.isBrack, false, true)
		for _, h := range defs {
			if visited[goVisitKey(h, ht.callee)] {
				continue
			}
			sk, cf := evalDef(h, ht.callee)
			if cf && !sk {
				return false, true
			}
		}
	}

	if allowUnresolvedT {
		testifyRecvs := goLocalTestifyReceivers(body, ignored)
		testifyRecvs["assert"] = true
		testifyRecvs["require"] = true
		for _, call := range calls {
			passesT := len(activeT) > 0 && goArgsPassT(call.node.Args, activeT)
			if call.isIndexCall && passesT {
				resolvedGeneric := false
				if !call.indexHasDot && call.indexHeadName != "" {
					if len(resolve(call.indexHeadName, false, "", false, "", true, true, false)) > 0 {
						resolvedGeneric = true
					}
				}
				if !resolvedGeneric {
					return false, true
				}
			}
			if call.callee == "" {
				continue
			}
			if call.isSelector && !call.isChained && (activeT[call.recv] || testifyRecvs[call.recv]) {
				continue
			}
			if len(resolve(call.callee, call.isSelector, call.recv, call.isChained, callRecvType(call), call.isBracketed, passesT, false)) > 0 {
				continue
			}
			if passesT {
				if goAssertionCtors[call.callee] {
					continue
				}
				if call.isSelector && call.callee == "Draw" {
					continue
				}
				if call.isSelector && !call.isChained && goNonFailingTRecvs[call.recv] {
					continue
				}
				if call.isSelector && !call.isChained && (call.recv == "qt" || call.recv == "quicktest") && call.callee == "New" {
					continue
				}
				return false, true
			}
			if (!isHelper || len(activeT) > 0 || inTestFile) && goFailingPrefixRe.MatchString(call.callee) {
				var nonTArgs []ast.Expr
				for _, arg := range call.node.Args {
					if !goArgIsT(arg, activeT) {
						nonTArgs = append(nonTArgs, arg)
					}
				}
				if len(nonTArgs) > 0 {
					for _, arg := range nonTArgs {
						if _, ok := goConstEvalAST(arg); !ok {
							return false, true
						}
					}
				}
			}
		}
	}

	return false, false
}

func goPackageData(filePath string, currentFuncs map[string][]*goFuncDef, currentVars goPkgVarChunk) (map[string][]*goFuncDef, []goPkgVarChunk) {
	merged := make(map[string][]*goFuncDef, len(currentFuncs))
	for k, v := range currentFuncs {
		cp := make([]*goFuncDef, len(v))
		copy(cp, v)
		merged[k] = cp
	}
	varChunks := []goPkgVarChunk{currentVars}
	targetResolved, err := filepath.EvalSymlinks(filePath)
	if err != nil {
		targetResolved = filepath.Clean(filePath)
	}
	dir := filepath.Dir(filePath)
	entries, err := os.ReadDir(dir)
	if err != nil {
		return merged, varChunks
	}
	var goFiles []string
	for _, entry := range entries {
		if !entry.IsDir() && strings.HasSuffix(entry.Name(), ".go") {
			goFiles = append(goFiles, filepath.Join(dir, entry.Name()))
		}
	}
	sort.Strings(goFiles)
	for _, sib := range goFiles {
		sibResolved, err := filepath.EvalSymlinks(sib)
		if err != nil {
			sibResolved = filepath.Clean(sib)
		}
		if sibResolved == targetResolved {
			continue
		}
		data, err := os.ReadFile(sib)
		if err != nil {
			continue
		}
		sibFile := goParseFile(sib, string(data))
		if sibFile == nil {
			continue
		}
		sibImports := goImportMap(sibFile)
		_, sibFuncs, _ := goFuncsIndex(sibFile, sibImports, strings.HasSuffix(sib, "_test.go"))
		for name, defs := range sibFuncs {
			merged[name] = append(merged[name], defs...)
		}
		varChunks = append(varChunks, goPkgVars(sibFile, sibImports))
	}
	return merged, varChunks
}

func goState(filePath, text, symbol string, pbt bool) string {
	analysis := goAnalyze(filePath, text)
	if analysis == nil {
		return "missing"
	}
	importedPkgs := analysis.imports
	topFuncs, allFuncs := analysis.topFuncs, analysis.allFuncs
	entry, ok := topFuncs[symbol]
	if !ok {
		return "missing"
	}
	if entry.body == nil || len(entry.body.List) == 0 {
		return "stub"
	}
	tNames := goTestingParams(entry.params, false)
	if goDirectSkip(entry.body, tNames) {
		return "skipped"
	}
	if pbt && !goHasPBTAnchor(entry.body) {
		return "not-property"
	}
	activeT := make(map[string]bool)
	for _, n := range tNames {
		if n != "" && n != "_" {
			activeT[n] = true
		}
	}
	if !goHasCallbackWrapper(entry.body) && goDirectFail(entry.body, activeT, false, nil) {
		return "ok"
	}
	curVars := analysis.vars
	meta1 := goBuildTypeMeta(allFuncs, []goPkgVarChunk{curVars})
	visited := map[string]bool{symbol: true}
	skipped, canFail := goEvalBody(
		entry.body, tNames, allFuncs, visited, entry.params, "", "", meta1,
		nil, nil, nil, false, false, importedPkgs, true,
	)
	if skipped {
		return "skipped"
	}
	if canFail {
		return "ok"
	}

	pkgFuncs := allFuncs
	meta2 := meta1
	if filepath.IsAbs(filePath) {
		if info, err := os.Stat(filePath); err == nil && !info.IsDir() {
			var varChunks []goPkgVarChunk
			pkgFuncs, varChunks = goPackageData(filePath, allFuncs, curVars)
			meta2 = goBuildTypeMeta(pkgFuncs, varChunks)
		}
	}
	skipped, canFail = goEvalBody(
		entry.body, tNames, pkgFuncs, visited, entry.params, "", "", meta2,
		nil, nil, nil, false, true, importedPkgs, true,
	)
	if skipped {
		return "skipped"
	}
	if canFail {
		return "ok"
	}
	return "hollow"
}

func isGoTestFuncName(name string) bool {
	if name == "TestMain" {
		return false
	}
	var rest string
	if strings.HasPrefix(name, "Test") {
		rest = name[4:]
	} else if strings.HasPrefix(name, "Fuzz") {
		rest = name[4:]
	} else {
		return false
	}
	if rest == "" {
		return true
	}
	return rest[0] < 'a' || rest[0] > 'z'
}

func extractGoTestSymbols(filePath, text string) []string {
	analysis := goAnalyze(filePath, text)
	if analysis == nil {
		return nil
	}
	order := analysis.order
	var out []string
	for _, name := range order {
		if isGoTestFuncName(name) {
			out = append(out, name)
		}
	}
	return out
}

package symbols

import (
	"go/ast"
	"go/parser"
	"go/token"
	"strings"
)

func listGoDecls(filePath, text string) ([]Decl, error) {
	if strings.TrimSpace(text) == "" {
		return nil, nil
	}
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, filePath, text, 0)
	if err != nil {
		return nil, err
	}
	var decls []Decl
	for _, d := range file.Decls {
		switch node := d.(type) {
		case *ast.FuncDecl:
			if node.Name == nil || node.Name.Name == "_" {
				continue
			}
			start := fset.Position(node.Pos())
			end := fset.Position(node.End())
			if node.Recv == nil || len(node.Recv.List) == 0 {
				decls = append(decls, Decl{
					Name:      node.Name.Name,
					Kind:      KindFunc,
					StartByte: start.Offset,
					EndByte:   end.Offset,
				})
				continue
			}
			recvType := goReceiverTypeName(node.Recv.List[0].Type)
			if recvType != "" {
				decls = append(decls, Decl{
					Name:      recvType + "." + node.Name.Name,
					Kind:      KindMethod,
					StartByte: start.Offset,
					EndByte:   end.Offset,
				})
			}
			decls = append(decls, Decl{
				Name:      node.Name.Name,
				Kind:      KindMethod,
				StartByte: start.Offset,
				EndByte:   end.Offset,
			})
		case *ast.GenDecl:
			decls = appendGoGenDecls(decls, fset, node)
		}
	}
	return decls, nil
}

func appendGoGenDecls(decls []Decl, fset *token.FileSet, node *ast.GenDecl) []Decl {
	grouped := node.Lparen.IsValid()
	for _, spec := range node.Specs {
		spanNode := ast.Node(spec)
		if !grouped {
			spanNode = node
		}
		start := fset.Position(spanNode.Pos())
		end := fset.Position(spanNode.End())
		switch s := spec.(type) {
		case *ast.TypeSpec:
			if s.Name == nil || s.Name.Name == "_" {
				continue
			}
			decls = append(decls, Decl{
				Name:      s.Name.Name,
				Kind:      KindType,
				StartByte: start.Offset,
				EndByte:   end.Offset,
			})
		case *ast.ValueSpec:
			kind := KindVar
			if node.Tok == token.CONST {
				kind = KindConst
			}
			for _, ident := range s.Names {
				if ident == nil || ident.Name == "_" {
					continue
				}
				decls = append(decls, Decl{
					Name:      ident.Name,
					Kind:      kind,
					StartByte: start.Offset,
					EndByte:   end.Offset,
				})
			}
		}
	}
	return decls
}

func goReceiverTypeName(expr ast.Expr) string {
	for {
		switch e := expr.(type) {
		case *ast.StarExpr:
			expr = e.X
		case *ast.ParenExpr:
			expr = e.X
		case *ast.IndexExpr:
			expr = e.X
		case *ast.IndexListExpr:
			expr = e.X
		case *ast.Ident:
			return e.Name
		default:
			return ""
		}
	}
}

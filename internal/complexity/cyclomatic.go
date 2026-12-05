package complexity

import (
	"go/ast"
	"go/token"

	"github.com/fummicc1/calipers-go/internal/load"
)

const (
	cyclomaticBase = 1
	branchValue    = 1

	kindIf    = "if"
	kindFor   = "for"
	kindRange = "range"
	kindCase  = "case"
)

// cyclomatic returns the elements of fn that each add one path. The
// definition is the one gocyclo uses.
func cyclomatic(pkg *load.Package, fn *ast.FuncDecl) []Increment {
	var increments []Increment
	add := func(kind string, pos token.Pos) {
		increments = append(increments, Increment{Kind: kind, Pos: pkg.Position(pos), Value: branchValue})
	}
	ast.Inspect(fn.Body, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.IfStmt:
			add(kindIf, n.Pos())
		case *ast.ForStmt:
			add(kindFor, n.Pos())
		case *ast.RangeStmt:
			add(kindRange, n.Pos())
		case *ast.CaseClause:
			if n.List != nil {
				add(kindCase, n.Pos())
			}
		case *ast.CommClause:
			if n.Comm != nil {
				add(kindCase, n.Pos())
			}
		case *ast.BinaryExpr:
			if isLogical(n.Op) {
				add(n.Op.String(), n.OpPos)
			}
		}
		return true
	})
	return increments
}

func isLogical(op token.Token) bool {
	return op == token.LAND || op == token.LOR
}

package complexity

import (
	"go/ast"
	"go/token"

	"github.com/fummicc1/calipers-go/internal/load"
)

const (
	structureValue = 1
	nestingStep    = 1

	kindElseIf    = "else if"
	kindElse      = "else"
	kindSwitch    = "switch"
	kindSelect    = "select"
	kindRecursion = "recursion"
)

// cognitive returns the elements of fn that add to its cognitive complexity,
// following the SonarSource specification as gocognit applies it to Go.
// recursive reports whether fn takes part in a recursion cycle.
func cognitive(pkg *load.Package, fn *ast.FuncDecl, recursive bool) []Increment {
	scanner := &cognitiveScanner{
		pkg:     pkg,
		elseIfs: make(map[*ast.IfStmt]bool),
		counted: make(map[ast.Expr]bool),
	}
	ast.Walk(scanner, fn.Body)
	if recursive {
		scanner.add(kindRecursion, fn.Pos())
	}
	return scanner.increments
}

type cognitiveScanner struct {
	pkg        *load.Package
	nesting    int
	increments []Increment
	elseIfs    map[*ast.IfStmt]bool
	counted    map[ast.Expr]bool
}

func (s *cognitiveScanner) add(kind string, pos token.Pos) {
	s.increments = append(s.increments, Increment{Kind: kind, Pos: s.pkg.Position(pos), Value: structureValue})
}

func (s *cognitiveScanner) addNested(kind string, pos token.Pos) {
	s.increments = append(s.increments, Increment{
		Kind:    kind,
		Pos:     s.pkg.Position(pos),
		Value:   structureValue + s.nesting,
		Nesting: s.nesting,
	})
}

func (s *cognitiveScanner) walkStmt(stmt ast.Stmt) {
	if stmt != nil {
		ast.Walk(s, stmt)
	}
}

func (s *cognitiveScanner) walkExpr(expr ast.Expr) {
	if expr != nil {
		ast.Walk(s, expr)
	}
}

func (s *cognitiveScanner) walkNested(body *ast.BlockStmt) {
	s.nesting += nestingStep
	ast.Walk(s, body)
	s.nesting -= nestingStep
}

func (s *cognitiveScanner) Visit(node ast.Node) ast.Visitor {
	switch n := node.(type) {
	case *ast.IfStmt:
		s.visitIf(n)
		return nil
	case *ast.SwitchStmt:
		s.addNested(kindSwitch, n.Pos())
		s.walkStmt(n.Init)
		s.walkExpr(n.Tag)
		s.walkNested(n.Body)
		return nil
	case *ast.TypeSwitchStmt:
		s.addNested(kindSwitch, n.Pos())
		s.walkStmt(n.Init)
		s.walkStmt(n.Assign)
		s.walkNested(n.Body)
		return nil
	case *ast.SelectStmt:
		s.addNested(kindSelect, n.Pos())
		s.walkNested(n.Body)
		return nil
	case *ast.ForStmt:
		s.addNested(kindFor, n.Pos())
		s.walkStmt(n.Init)
		s.walkExpr(n.Cond)
		s.walkStmt(n.Post)
		s.walkNested(n.Body)
		return nil
	case *ast.RangeStmt:
		s.addNested(kindRange, n.Pos())
		s.walkExpr(n.Key)
		s.walkExpr(n.Value)
		s.walkExpr(n.X)
		s.walkNested(n.Body)
		return nil
	case *ast.FuncLit:
		ast.Walk(s, n.Type)
		s.walkNested(n.Body)
		return nil
	case *ast.BranchStmt:
		if n.Label != nil {
			s.add(n.Tok.String(), n.Pos())
		}
	case *ast.BinaryExpr:
		s.visitLogical(n)
	}
	return s
}

func (s *cognitiveScanner) visitIf(n *ast.IfStmt) {
	if s.elseIfs[n] {
		s.add(kindElseIf, n.Pos())
	} else {
		s.addNested(kindIf, n.Pos())
	}
	s.walkStmt(n.Init)
	s.walkExpr(n.Cond)
	s.walkNested(n.Body)

	switch branch := n.Else.(type) {
	case *ast.BlockStmt:
		s.add(kindElse, branch.Pos())
		s.walkNested(branch)
	case *ast.IfStmt:
		s.elseIfs[branch] = true
		ast.Walk(s, branch)
	}
}

type operator struct {
	token token.Token
	pos   token.Pos
}

// visitLogical adds one increment for each run of the same logical operator
// in the expression rooted at n.
func (s *cognitiveScanner) visitLogical(n *ast.BinaryExpr) {
	if !isLogical(n.Op) || s.counted[n] {
		return
	}
	previous := token.ILLEGAL
	for _, op := range s.logicalOperators(n) {
		if op.token != previous {
			s.add(op.token.String(), op.pos)
			previous = op.token
		}
	}
}

func (s *cognitiveScanner) logicalOperators(expr ast.Expr) []operator {
	s.counted[expr] = true
	switch e := expr.(type) {
	case *ast.ParenExpr:
		return s.logicalOperators(e.X)
	case *ast.BinaryExpr:
		operators := s.logicalOperators(e.X)
		if isLogical(e.Op) {
			operators = append(operators, operator{token: e.Op, pos: e.OpPos})
		}
		return append(operators, s.logicalOperators(e.Y)...)
	}
	return nil
}

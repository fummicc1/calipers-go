package complexity

import (
	"go/ast"
	"go/types"

	"github.com/fummicc1/calipers-go/internal/load"
)

// recursiveFuncs returns the declarations that take part in a recursion
// cycle inside the package: those that call themselves and those that reach
// themselves through other declarations.
func recursiveFuncs(pkg *load.Package, decls []*ast.FuncDecl) map[*ast.FuncDecl]bool {
	byObject := make(map[*types.Func]*ast.FuncDecl, len(decls))
	for _, fn := range decls {
		if obj, ok := pkg.Info.Defs[fn.Name].(*types.Func); ok {
			byObject[obj] = fn
		}
	}

	finder := &cycleFinder{
		callees:   make(map[*ast.FuncDecl][]*ast.FuncDecl, len(decls)),
		index:     make(map[*ast.FuncDecl]int, len(decls)),
		lowLink:   make(map[*ast.FuncDecl]int, len(decls)),
		onStack:   make(map[*ast.FuncDecl]bool, len(decls)),
		recursive: make(map[*ast.FuncDecl]bool),
	}
	for _, fn := range decls {
		ast.Inspect(fn.Body, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			if callee := calledFunc(pkg.Info, call.Fun); callee != nil {
				if target, ok := byObject[callee.Origin()]; ok {
					finder.callees[fn] = append(finder.callees[fn], target)
				}
			}
			return true
		})
	}
	for _, fn := range decls {
		if _, visited := finder.index[fn]; !visited {
			finder.visit(fn)
		}
	}
	return finder.recursive
}

func calledFunc(info *types.Info, fun ast.Expr) *types.Func {
	switch f := ast.Unparen(fun).(type) {
	case *ast.IndexExpr:
		return calledFunc(info, f.X)
	case *ast.IndexListExpr:
		return calledFunc(info, f.X)
	case *ast.Ident:
		obj, _ := info.Uses[f].(*types.Func)
		return obj
	case *ast.SelectorExpr:
		obj, _ := info.Uses[f.Sel].(*types.Func)
		return obj
	}
	return nil
}

// cycleFinder marks the members of strongly connected components of the call
// graph with Tarjan's algorithm.
type cycleFinder struct {
	callees   map[*ast.FuncDecl][]*ast.FuncDecl
	index     map[*ast.FuncDecl]int
	lowLink   map[*ast.FuncDecl]int
	onStack   map[*ast.FuncDecl]bool
	stack     []*ast.FuncDecl
	next      int
	recursive map[*ast.FuncDecl]bool
}

func (c *cycleFinder) visit(fn *ast.FuncDecl) {
	c.index[fn] = c.next
	c.lowLink[fn] = c.next
	c.next++
	c.stack = append(c.stack, fn)
	c.onStack[fn] = true

	for _, callee := range c.callees[fn] {
		if callee == fn {
			c.recursive[fn] = true
			continue
		}
		if _, visited := c.index[callee]; !visited {
			c.visit(callee)
			c.lowLink[fn] = min(c.lowLink[fn], c.lowLink[callee])
		} else if c.onStack[callee] {
			c.lowLink[fn] = min(c.lowLink[fn], c.index[callee])
		}
	}

	if c.lowLink[fn] != c.index[fn] {
		return
	}
	var component []*ast.FuncDecl
	for {
		last := c.stack[len(c.stack)-1]
		c.stack = c.stack[:len(c.stack)-1]
		c.onStack[last] = false
		component = append(component, last)
		if last == fn {
			break
		}
	}
	if len(component) > 1 {
		for _, member := range component {
			c.recursive[member] = true
		}
	}
}

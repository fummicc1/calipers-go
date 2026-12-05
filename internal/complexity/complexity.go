// Package complexity measures the cyclomatic and cognitive complexity of
// functions and records which syntax elements add to each value.
package complexity

import (
	"go/ast"

	"github.com/fummicc1/calipers-go/internal/load"
)

// Increment is one syntax element that adds to a complexity value.
type Increment struct {
	// Kind names the element, such as "if" or "&&".
	Kind string
	Pos  load.Position
	// Value is the amount added, including Nesting.
	Value int
	// Nesting is the part of Value that comes from the nesting depth. It is
	// always 0 for cyclomatic complexity.
	Nesting int
}

// Function holds the complexity of one function or method declaration.
type Function struct {
	// Name is the function name, or "Type.Method" for a method.
	Name    string
	Package string
	Pos     load.Position

	Cyclomatic           int
	CyclomaticIncrements []Increment
	Cognitive            int
	CognitiveIncrements  []Increment
}

// Analyze measures every function and method declaration in pkg that has a
// body. A function literal is measured as part of its enclosing declaration.
func Analyze(pkg *load.Package) []Function {
	var decls []*ast.FuncDecl
	for _, file := range pkg.Files {
		for _, decl := range file.Decls {
			if fn, ok := decl.(*ast.FuncDecl); ok && fn.Body != nil {
				decls = append(decls, fn)
			}
		}
	}

	recursive := recursiveFuncs(pkg, decls)
	functions := make([]Function, 0, len(decls))
	for _, fn := range decls {
		cyclomaticIncrements := cyclomatic(pkg, fn)
		cognitiveIncrements := cognitive(pkg, fn, recursive[fn])
		functions = append(functions, Function{
			Name:                 displayName(pkg, fn),
			Package:              pkg.Path,
			Pos:                  pkg.Position(fn.Pos()),
			Cyclomatic:           cyclomaticBase + total(cyclomaticIncrements),
			CyclomaticIncrements: cyclomaticIncrements,
			Cognitive:            total(cognitiveIncrements),
			CognitiveIncrements:  cognitiveIncrements,
		})
	}
	return functions
}

func displayName(pkg *load.Package, fn *ast.FuncDecl) string {
	if owner := pkg.Receiver(fn); owner != nil {
		return owner.Name() + "." + fn.Name.Name
	}
	return fn.Name.Name
}

func total(increments []Increment) int {
	sum := 0
	for _, inc := range increments {
		sum += inc.Value
	}
	return sum
}

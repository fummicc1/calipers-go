// Package cohesion measures LCOM4, the number of connected components in the
// graph of the methods of a struct type.
package cohesion

import (
	"go/ast"
	"go/token"
	"go/types"
	"sort"

	"github.com/fummicc1/calipers-go/internal/load"
)

const (
	// ReasonNoField marks a method that is related to no field and no other
	// method of its type.
	ReasonNoField = "touches no field"
	// ReasonAccessor marks a method that only returns or only sets one field.
	ReasonAccessor = "accessor"

	minMeasuredMethods = 2
)

// Options adjusts how the graph is built.
type Options struct {
	// NoEdgeTypes lists types, written as "import/path.Name", whose fields
	// do not connect the methods that access them.
	NoEdgeTypes []string
}

// Method identifies a method declaration.
type Method struct {
	Name string
	Pos  load.Position
}

// Component is one connected component: methods that are related to one
// another, and the fields they access.
type Component struct {
	Methods []Method
	Fields  []string
}

// Exclusion records a method that was left out of the graph.
type Exclusion struct {
	Method Method
	Reason string
}

// Type holds the cohesion of one named struct type that has methods.
type Type struct {
	Name    string
	Package string
	Pos     load.Position

	// Measured is false when fewer than two methods remain in the graph. In
	// that case LCOM4 and Components are not set.
	Measured   bool
	LCOM4      int
	Components []Component
	// SharedFields are the accessed fields that create no edge.
	SharedFields []string
	Excluded     []Exclusion
}

// Analyze measures every named struct type in pkg that has at least one
// method.
func Analyze(pkg *load.Package, opts Options) []Type {
	noEdge := make(map[string]bool, len(opts.NoEdgeTypes))
	for _, name := range opts.NoEdgeTypes {
		noEdge[name] = true
	}

	methods := pkg.Methods()
	var results []Type
	for _, owner := range pkg.NamedTypes() {
		structType, ok := owner.Type().Underlying().(*types.Struct)
		if !ok || len(methods[owner]) == 0 {
			continue
		}
		analysis := &typeAnalysis{pkg: pkg, owner: owner, structType: structType, noEdge: noEdge}
		results = append(results, analysis.run(methods[owner]))
	}
	return results
}

type typeAnalysis struct {
	pkg        *load.Package
	owner      *types.TypeName
	structType *types.Struct
	noEdge     map[string]bool
}

// usage is what one method does with its own type.
type usage struct {
	decl   *ast.FuncDecl
	fields map[int]bool
	calls  map[string]bool
}

func (a *typeAnalysis) run(decls []*ast.FuncDecl) Type {
	sort.Slice(decls, func(i, j int) bool { return decls[i].Name.Name < decls[j].Name.Name })

	result := Type{Name: a.owner.Name(), Package: a.pkg.Path, Pos: a.pkg.Position(a.owner.Pos())}

	accessors := make(map[string]int)
	var candidates []*usage
	for _, decl := range decls {
		if field, ok := a.accessorField(decl); ok {
			accessors[decl.Name.Name] = field
			result.Excluded = append(result.Excluded, Exclusion{Method: a.method(decl), Reason: ReasonAccessor})
			continue
		}
		candidates = append(candidates, a.scan(decl))
	}
	for _, u := range candidates {
		for name := range u.calls {
			if field, ok := accessors[name]; ok {
				u.fields[field] = true
				delete(u.calls, name)
			}
		}
	}

	vertices := a.dropUnrelated(candidates, &result)
	sort.Slice(result.Excluded, func(i, j int) bool { return result.Excluded[i].Method.Name < result.Excluded[j].Method.Name })
	result.SharedFields = a.fieldNames(vertices, true)
	if len(vertices) < minMeasuredMethods {
		return result
	}

	result.Measured = true
	result.Components = a.components(vertices)
	result.LCOM4 = len(result.Components)
	return result
}

func (a *typeAnalysis) method(decl *ast.FuncDecl) Method {
	return Method{Name: decl.Name.Name, Pos: a.pkg.Position(decl.Pos())}
}

// scan collects the fields of the type that decl accesses and the methods of
// the type that it calls or refers to. Access through an embedded field
// counts as access to that field.
func (a *typeAnalysis) scan(decl *ast.FuncDecl) *usage {
	u := &usage{decl: decl, fields: make(map[int]bool), calls: make(map[string]bool)}
	ast.Inspect(decl.Body, func(n ast.Node) bool {
		selector, ok := n.(*ast.SelectorExpr)
		if !ok {
			return true
		}
		selection := a.pkg.Info.Selections[selector]
		if selection == nil || load.NamedOrigin(selection.Recv()) != a.owner {
			return true
		}
		index := selection.Index()
		if selection.Kind() == types.FieldVal || len(index) > 1 {
			u.fields[index[0]] = true
		} else {
			u.calls[selection.Obj().Name()] = true
		}
		return true
	})
	return u
}

// accessorField reports the field that decl returns or sets when its body
// does nothing else.
func (a *typeAnalysis) accessorField(decl *ast.FuncDecl) (int, bool) {
	if len(decl.Body.List) != 1 {
		return 0, false
	}
	fn, ok := a.pkg.Info.Defs[decl.Name].(*types.Func)
	if !ok {
		return 0, false
	}
	signature := fn.Signature()
	switch stmt := decl.Body.List[0].(type) {
	case *ast.ReturnStmt:
		if len(stmt.Results) == 1 {
			return a.receiverField(signature, stmt.Results[0])
		}
	case *ast.AssignStmt:
		if stmt.Tok == token.ASSIGN && len(stmt.Lhs) == 1 && len(stmt.Rhs) == 1 && a.isParameter(signature, stmt.Rhs[0]) {
			return a.receiverField(signature, stmt.Lhs[0])
		}
	}
	return 0, false
}

func (a *typeAnalysis) receiverField(signature *types.Signature, expr ast.Expr) (int, bool) {
	selector, ok := ast.Unparen(expr).(*ast.SelectorExpr)
	if !ok {
		return 0, false
	}
	base, ok := selector.X.(*ast.Ident)
	if !ok || a.pkg.Info.Uses[base] != signature.Recv() {
		return 0, false
	}
	selection := a.pkg.Info.Selections[selector]
	if selection == nil || selection.Kind() != types.FieldVal || len(selection.Index()) != 1 {
		return 0, false
	}
	return selection.Index()[0], true
}

func (a *typeAnalysis) isParameter(signature *types.Signature, expr ast.Expr) bool {
	ident, ok := ast.Unparen(expr).(*ast.Ident)
	if !ok {
		return false
	}
	obj := a.pkg.Info.Uses[ident]
	params := signature.Params()
	for i := range params.Len() {
		if params.At(i) == obj {
			return true
		}
	}
	return false
}

func (a *typeAnalysis) createsEdge(field int) bool {
	declared := load.NamedOrigin(a.structType.Field(field).Type())
	if declared == nil || declared.Pkg() == nil {
		return true
	}
	return !a.noEdge[declared.Pkg().Path()+"."+declared.Name()]
}

func (a *typeAnalysis) hasEdgeField(u *usage) bool {
	for field := range u.fields {
		if a.createsEdge(field) {
			return true
		}
	}
	return false
}

// dropUnrelated removes the methods that have no edge-creating field and no
// call relation with another candidate, and records them in result.
func (a *typeAnalysis) dropUnrelated(candidates []*usage, result *Type) []*usage {
	names := make(map[string]bool, len(candidates))
	for _, u := range candidates {
		names[u.decl.Name.Name] = true
	}
	called := make(map[string]bool)
	for _, u := range candidates {
		for name := range u.calls {
			if names[name] && name != u.decl.Name.Name {
				called[name] = true
			}
		}
	}

	var vertices []*usage
	for _, u := range candidates {
		callsOther := false
		for name := range u.calls {
			if names[name] && name != u.decl.Name.Name {
				callsOther = true
				break
			}
		}
		if a.hasEdgeField(u) || callsOther || called[u.decl.Name.Name] {
			vertices = append(vertices, u)
			continue
		}
		result.Excluded = append(result.Excluded, Exclusion{Method: a.method(u.decl), Reason: ReasonNoField})
	}
	return vertices
}

func (a *typeAnalysis) components(vertices []*usage) []Component {
	parent := make([]int, len(vertices))
	for i := range parent {
		parent[i] = i
	}
	var find func(int) int
	find = func(i int) int {
		if parent[i] != i {
			parent[i] = find(parent[i])
		}
		return parent[i]
	}
	union := func(i, j int) { parent[find(i)] = find(j) }

	byName := make(map[string]int, len(vertices))
	for i, u := range vertices {
		byName[u.decl.Name.Name] = i
	}
	firstUser := make(map[int]int)
	for i, u := range vertices {
		for field := range u.fields {
			if !a.createsEdge(field) {
				continue
			}
			if first, ok := firstUser[field]; ok {
				union(i, first)
			} else {
				firstUser[field] = i
			}
		}
		for name := range u.calls {
			if j, ok := byName[name]; ok {
				union(i, j)
			}
		}
	}

	groups := make(map[int][]*usage)
	var roots []int
	for i, u := range vertices {
		root := find(i)
		if _, seen := groups[root]; !seen {
			roots = append(roots, root)
		}
		groups[root] = append(groups[root], u)
	}

	components := make([]Component, 0, len(roots))
	for _, root := range roots {
		members := groups[root]
		component := Component{Fields: a.fieldNames(members, false)}
		for _, u := range members {
			component.Methods = append(component.Methods, a.method(u.decl))
		}
		components = append(components, component)
	}
	return components
}

// fieldNames returns the sorted names of the fields that users access,
// keeping either the fields that create no edge or those that do.
func (a *typeAnalysis) fieldNames(users []*usage, noEdgeOnly bool) []string {
	seen := make(map[int]bool)
	var names []string
	for _, u := range users {
		for field := range u.fields {
			if seen[field] || a.createsEdge(field) == noEdgeOnly {
				continue
			}
			seen[field] = true
			names = append(names, a.structType.Field(field).Name())
		}
	}
	sort.Strings(names)
	return names
}

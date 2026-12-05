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
	// ReasonNoField marks a method in a connected component that accesses no
	// field, other than fields that create no edge.
	ReasonNoField = "touches no field"
	// ReasonAccessor marks a method whose body is a single return statement
	// or a single assignment of a parameter to a field.
	ReasonAccessor = "accessor"

	minMeasuredMethods = 2
	minSplitParts      = 2
)

// Options adjusts how the graph is built.
type Options struct {
	// NoEdgeTypes lists types, written as "import/path.Name", whose fields
	// do not connect the methods that access them.
	NoEdgeTypes []string
	// MinComponentMethods is the number of methods a connected component
	// needs to count as a part the type could be split into.
	MinComponentMethods int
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
	Measured bool
	LCOM4    int
	// Splittable is true when at least two components have
	// Options.MinComponentMethods methods or more. A type whose extra
	// components are smaller is rarely worth splitting.
	Splittable bool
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
		analysis := &typeAnalysis{pkg: pkg, owner: owner, structType: structType, noEdge: noEdge, minComponentMethods: opts.MinComponentMethods}
		results = append(results, analysis.run(methods[owner]))
	}
	return results
}

type typeAnalysis struct {
	pkg        *load.Package
	owner      *types.TypeName
	structType *types.Struct
	noEdge     map[string]bool

	minComponentMethods int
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

	accessors := make(map[string]*usage)
	var candidates []*usage
	for _, decl := range decls {
		u := a.scan(decl)
		if isAccessorBody(a.pkg, decl) && len(u.fields)+len(u.calls) > 0 {
			accessors[decl.Name.Name] = u
			result.Excluded = append(result.Excluded, Exclusion{Method: a.method(decl), Reason: ReasonAccessor})
			continue
		}
		candidates = append(candidates, u)
	}
	for _, u := range candidates {
		inheritFromAccessors(u, accessors)
	}
	bridges := make([]*usage, 0, len(accessors))
	for _, u := range accessors {
		inheritFromAccessors(u, accessors)
		bridges = append(bridges, u)
	}

	var vertices []*usage
	var groups [][]*usage
	for _, group := range a.connect(candidates, bridges) {
		if !a.hasEdgeField(group) {
			for _, u := range group {
				result.Excluded = append(result.Excluded, Exclusion{Method: a.method(u.decl), Reason: ReasonNoField})
			}
			continue
		}
		groups = append(groups, group)
		vertices = append(vertices, group...)
	}
	sort.Slice(result.Excluded, func(i, j int) bool { return result.Excluded[i].Method.Name < result.Excluded[j].Method.Name })
	result.SharedFields = a.fieldNames(vertices, true)
	if len(vertices) < minMeasuredMethods {
		return result
	}

	result.Measured = true
	for _, group := range groups {
		component := Component{Fields: a.fieldNames(group, false)}
		for _, u := range group {
			component.Methods = append(component.Methods, a.method(u.decl))
		}
		result.Components = append(result.Components, component)
	}
	result.LCOM4 = len(result.Components)
	parts := 0
	for _, component := range result.Components {
		if len(component.Methods) >= a.minComponentMethods {
			parts++
		}
	}
	result.Splittable = parts >= minSplitParts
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

// isAccessorBody reports whether the body of decl is a single return
// statement or a single assignment of a parameter to a field of the receiver.
func isAccessorBody(pkg *load.Package, decl *ast.FuncDecl) bool {
	if len(decl.Body.List) != 1 {
		return false
	}
	switch stmt := decl.Body.List[0].(type) {
	case *ast.ReturnStmt:
		return true
	case *ast.AssignStmt:
		if stmt.Tok != token.ASSIGN || len(stmt.Lhs) != 1 || len(stmt.Rhs) != 1 {
			return false
		}
		fn, ok := pkg.Info.Defs[decl.Name].(*types.Func)
		if !ok {
			return false
		}
		signature := fn.Signature()
		return isParameter(pkg, signature, stmt.Rhs[0]) && isReceiverField(pkg, signature, stmt.Lhs[0])
	}
	return false
}

func isReceiverField(pkg *load.Package, signature *types.Signature, expr ast.Expr) bool {
	selector, ok := ast.Unparen(expr).(*ast.SelectorExpr)
	if !ok {
		return false
	}
	base, ok := selector.X.(*ast.Ident)
	if !ok || pkg.Info.Uses[base] != signature.Recv() {
		return false
	}
	selection := pkg.Info.Selections[selector]
	return selection != nil && selection.Kind() == types.FieldVal
}

func isParameter(pkg *load.Package, signature *types.Signature, expr ast.Expr) bool {
	ident, ok := ast.Unparen(expr).(*ast.Ident)
	if !ok {
		return false
	}
	obj := pkg.Info.Uses[ident]
	params := signature.Params()
	for i := range params.Len() {
		if params.At(i) == obj {
			return true
		}
	}
	return false
}

// inheritFromAccessors replaces each call from u to an accessor with what
// the accessor itself uses, following accessors that call other accessors.
func inheritFromAccessors(u *usage, accessors map[string]*usage) {
	visited := make(map[string]bool)
	pending := make([]string, 0, len(u.calls))
	for name := range u.calls {
		pending = append(pending, name)
	}
	for len(pending) > 0 {
		name := pending[len(pending)-1]
		pending = pending[:len(pending)-1]
		accessor, ok := accessors[name]
		if !ok || visited[name] {
			continue
		}
		visited[name] = true
		delete(u.calls, name)
		for field := range accessor.fields {
			u.fields[field] = true
		}
		for callee := range accessor.calls {
			if _, isAccessor := accessors[callee]; isAccessor {
				pending = append(pending, callee)
			} else if callee != u.decl.Name.Name {
				u.calls[callee] = true
			}
		}
	}
}

func (a *typeAnalysis) createsEdge(field int) bool {
	declared := load.NamedOrigin(a.structType.Field(field).Type())
	if declared == nil || declared.Pkg() == nil {
		return true
	}
	return !a.noEdge[declared.Pkg().Path()+"."+declared.Name()]
}

// hasEdgeField reports whether any of the methods accesses a field that
// creates edges.
func (a *typeAnalysis) hasEdgeField(group []*usage) bool {
	for _, u := range group {
		for field := range u.fields {
			if a.createsEdge(field) {
				return true
			}
		}
	}
	return false
}

// connect groups the methods into connected components. Two methods are
// connected when they access the same edge-creating field or when one calls
// the other. A bridge is an accessor: it is not a vertex, but it connects the
// methods that access its fields or that it calls, because removing it must
// not separate state that it relates. The groups keep the order of the first
// method of each.
func (a *typeAnalysis) connect(methods, bridges []*usage) [][]*usage {
	parent := make([]int, len(methods))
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

	byName := make(map[string]int, len(methods))
	for i, u := range methods {
		byName[u.decl.Name.Name] = i
	}
	firstUser := make(map[int]int)
	for i, u := range methods {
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
	for _, bridge := range bridges {
		anchor := -1
		link := func(i int) {
			if anchor < 0 {
				anchor = i
			}
			union(i, anchor)
		}
		for field := range bridge.fields {
			if first, ok := firstUser[field]; ok {
				link(first)
			}
		}
		for name := range bridge.calls {
			if i, ok := byName[name]; ok {
				link(i)
			}
		}
	}

	members := make(map[int][]*usage)
	var roots []int
	for i, u := range methods {
		root := find(i)
		if _, seen := members[root]; !seen {
			roots = append(roots, root)
		}
		members[root] = append(members[root], u)
	}
	groups := make([][]*usage, 0, len(roots))
	for _, root := range roots {
		groups = append(groups, members[root])
	}
	return groups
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

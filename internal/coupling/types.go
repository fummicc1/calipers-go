package coupling

import (
	"go/ast"
	"go/types"
	"sort"

	"github.com/fummicc1/calipers-go/internal/load"
)

// Places in which a type can refer to another type.
const (
	PlaceField       = "field"
	PlaceSignature   = "signature"
	PlaceBody        = "body"
	PlaceDeclaration = "declaration"
)

var placeOrder = []string{PlaceField, PlaceDeclaration, PlaceSignature, PlaceBody}

// Dependency is one named type that another type refers to.
type Dependency struct {
	// Type is written as "import/path.Name".
	Type     string
	Internal bool
	Places   []string
}

// Type holds the CBO of one named type: the number of other named types it
// refers to.
type Type struct {
	Name    string
	Package string
	Pos     load.Position

	Internal     int
	External     int
	Dependencies []Dependency
}

// Types measures every named type declared at package level in pkg. internal
// reports whether an import path belongs to the analyzed code.
func Types(pkg *load.Package, internal func(path string) bool) []Type {
	methods := pkg.Methods()
	var results []Type
	for _, owner := range pkg.NamedTypes() {
		c := &collector{pkg: pkg, owner: owner, places: make(map[*types.TypeName]map[string]bool)}
		c.declaration()
		for _, decl := range methods[owner] {
			c.method(decl)
		}

		result := Type{Name: owner.Name(), Package: pkg.Path, Pos: pkg.Position(owner.Pos())}
		for dependency, places := range c.places {
			entry := Dependency{
				Type:     dependency.Pkg().Path() + "." + dependency.Name(),
				Internal: internal(dependency.Pkg().Path()),
			}
			for _, place := range placeOrder {
				if places[place] {
					entry.Places = append(entry.Places, place)
				}
			}
			if entry.Internal {
				result.Internal++
			} else {
				result.External++
			}
			result.Dependencies = append(result.Dependencies, entry)
		}
		sort.Slice(result.Dependencies, func(i, j int) bool {
			return result.Dependencies[i].Type < result.Dependencies[j].Type
		})
		results = append(results, result)
	}
	return results
}

type collector struct {
	pkg    *load.Package
	owner  *types.TypeName
	places map[*types.TypeName]map[string]bool
}

func (c *collector) declaration() {
	switch underlying := c.owner.Type().Underlying().(type) {
	case *types.Struct:
		for i := range underlying.NumFields() {
			c.add(underlying.Field(i).Type(), PlaceField)
		}
	case *types.Interface:
		c.add(underlying, PlaceSignature)
	default:
		c.add(underlying, PlaceDeclaration)
	}
}

func (c *collector) method(decl *ast.FuncDecl) {
	if fn, ok := c.pkg.Info.Defs[decl.Name].(*types.Func); ok {
		signature := fn.Signature()
		c.add(signature.Params(), PlaceSignature)
		c.add(signature.Results(), PlaceSignature)
	}
	ast.Inspect(decl.Body, func(n ast.Node) bool {
		expr, ok := n.(ast.Expr)
		if !ok {
			return true
		}
		if ident, ok := expr.(*ast.Ident); ok {
			if named, ok := c.pkg.Info.Uses[ident].(*types.TypeName); ok {
				c.add(named.Type(), PlaceBody)
			}
		}
		if typeAndValue, ok := c.pkg.Info.Types[expr]; ok && typeAndValue.Type != nil {
			// A function value is skipped: the types it uses are already
			// counted at the call and at its arguments.
			if _, isFunc := typeAndValue.Type.Underlying().(*types.Signature); !isFunc || typeAndValue.IsType() {
				c.add(typeAndValue.Type, PlaceBody)
			}
		}
		return true
	})
}

// add records every named type that appears in t. It does not look inside a
// named type, so a dependency of a dependency is not counted.
func (c *collector) add(t types.Type, place string) {
	switch t := types.Unalias(t).(type) {
	case *types.Named:
		c.record(t.Origin().Obj(), place)
		arguments := t.TypeArgs()
		for i := range arguments.Len() {
			c.add(arguments.At(i), place)
		}
	case *types.Pointer:
		c.add(t.Elem(), place)
	case *types.Slice:
		c.add(t.Elem(), place)
	case *types.Array:
		c.add(t.Elem(), place)
	case *types.Chan:
		c.add(t.Elem(), place)
	case *types.Map:
		c.add(t.Key(), place)
		c.add(t.Elem(), place)
	case *types.Signature:
		c.add(t.Params(), place)
		c.add(t.Results(), place)
	case *types.Tuple:
		for i := range t.Len() {
			c.add(t.At(i).Type(), place)
		}
	case *types.Struct:
		for i := range t.NumFields() {
			c.add(t.Field(i).Type(), place)
		}
	case *types.Interface:
		for i := range t.NumExplicitMethods() {
			c.add(t.ExplicitMethod(i).Type(), place)
		}
		for i := range t.NumEmbeddeds() {
			c.add(t.EmbeddedType(i), place)
		}
	}
}

func (c *collector) record(dependency *types.TypeName, place string) {
	if dependency == c.owner || dependency.Pkg() == nil {
		return
	}
	if c.places[dependency] == nil {
		c.places[dependency] = make(map[string]bool)
	}
	c.places[dependency][place] = true
}

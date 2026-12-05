// Package load loads type-checked Go packages for measurement.
package load

import (
	"errors"
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"path/filepath"
	"sort"
	"strings"

	"golang.org/x/tools/go/packages"
)

const (
	testVariantMarker = " ["
	testBinarySuffix  = ".test"
)

// Options selects the packages to load.
type Options struct {
	// Dir is the directory in which patterns are resolved. Empty means the
	// current directory.
	Dir string
	// Patterns are Go package patterns such as "./...".
	Patterns []string
	// Tests includes _test.go files.
	Tests bool
}

// Position identifies a line in a source file.
type Position struct {
	File string
	Line int
}

func (p Position) String() string {
	return fmt.Sprintf("%s:%d", p.File, p.Line)
}

// Package is one type-checked package without its generated files.
type Package struct {
	Path  string
	Fset  *token.FileSet
	Files []*ast.File
	Types *types.Package
	Info  *types.Info

	baseDir string
}

// Set is the result of a load.
type Set struct {
	Packages []*Package

	roots       map[string]bool
	mainModules []string
}

// Load loads and type-checks the packages that match opts.Patterns. It
// returns an error when no package matches or when any package fails to
// type-check.
func Load(opts Options) (*Set, error) {
	baseDir, err := filepath.Abs(opts.Dir)
	if err != nil {
		return nil, fmt.Errorf("resolve directory: %w", err)
	}
	if resolved, err := filepath.EvalSymlinks(baseDir); err == nil {
		baseDir = resolved
	}

	cfg := &packages.Config{
		Mode:  packages.LoadSyntax | packages.NeedModule,
		Dir:   baseDir,
		Tests: opts.Tests,
	}
	loaded, err := packages.Load(cfg, opts.Patterns...)
	if err != nil {
		return nil, fmt.Errorf("load packages: %w", err)
	}
	if len(loaded) == 0 {
		return nil, fmt.Errorf("no packages match %s", strings.Join(opts.Patterns, " "))
	}
	if err := packageErrors(loaded); err != nil {
		return nil, err
	}

	selected := selectVariants(loaded)
	sort.Slice(selected, func(i, j int) bool { return selected[i].ID < selected[j].ID })

	set := &Set{roots: make(map[string]bool)}
	modules := make(map[string]bool)
	for _, p := range selected {
		set.roots[p.PkgPath] = true
		if p.Module != nil && p.Module.Main && !modules[p.Module.Path] {
			modules[p.Module.Path] = true
			set.mainModules = append(set.mainModules, p.Module.Path)
		}
		set.Packages = append(set.Packages, &Package{
			Path:    p.PkgPath,
			Fset:    p.Fset,
			Files:   withoutGenerated(p.Syntax),
			Types:   p.Types,
			Info:    p.TypesInfo,
			baseDir: baseDir,
		})
	}
	return set, nil
}

// Internal reports whether the package at path belongs to the analyzed code:
// it is one of the loaded packages or it lies in a main module.
func (s *Set) Internal(path string) bool {
	if s.roots[path] {
		return true
	}
	for _, m := range s.mainModules {
		if path == m || strings.HasPrefix(path, m+"/") {
			return true
		}
	}
	return false
}

// Position converts pos to a path relative to the load directory. A file
// outside that directory keeps its absolute path.
func (p *Package) Position(pos token.Pos) Position {
	position := p.Fset.Position(pos)
	file := position.Filename
	if rel, err := filepath.Rel(p.baseDir, file); err == nil && !escapes(rel) {
		file = rel
	}
	return Position{File: filepath.ToSlash(file), Line: position.Line}
}

// NamedTypes returns the named types declared at package level, in source
// order. Aliases are not included.
func (p *Package) NamedTypes() []*types.TypeName {
	var names []*types.TypeName
	for _, file := range p.Files {
		for _, decl := range file.Decls {
			gen, ok := decl.(*ast.GenDecl)
			if !ok || gen.Tok != token.TYPE {
				continue
			}
			for _, spec := range gen.Specs {
				typeSpec := spec.(*ast.TypeSpec)
				if typeSpec.Assign.IsValid() {
					continue
				}
				if obj, ok := p.Info.Defs[typeSpec.Name].(*types.TypeName); ok {
					names = append(names, obj)
				}
			}
		}
	}
	return names
}

// Methods returns the method declarations that have a body, grouped by the
// declared type of their receiver.
func (p *Package) Methods() map[*types.TypeName][]*ast.FuncDecl {
	methods := make(map[*types.TypeName][]*ast.FuncDecl)
	for _, file := range p.Files {
		for _, decl := range file.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Recv == nil || fn.Body == nil {
				continue
			}
			if owner := p.Receiver(fn); owner != nil {
				methods[owner] = append(methods[owner], fn)
			}
		}
	}
	return methods
}

// Receiver returns the declared type of the receiver of fn, or nil when fn is
// not a method.
func (p *Package) Receiver(fn *ast.FuncDecl) *types.TypeName {
	obj, ok := p.Info.Defs[fn.Name].(*types.Func)
	if !ok {
		return nil
	}
	recv := obj.Signature().Recv()
	if recv == nil {
		return nil
	}
	return NamedOrigin(recv.Type())
}

// NamedOrigin returns the declaration of the named type that t denotes,
// looking through one pointer and through aliases. For an instantiated
// generic type it returns the generic declaration.
func NamedOrigin(t types.Type) *types.TypeName {
	t = types.Unalias(t)
	if ptr, ok := t.(*types.Pointer); ok {
		t = types.Unalias(ptr.Elem())
	}
	named, ok := t.(*types.Named)
	if !ok {
		return nil
	}
	return named.Origin().Obj()
}

func escapes(rel string) bool {
	return rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

func packageErrors(loaded []*packages.Package) error {
	var errs []error
	for _, p := range loaded {
		for _, e := range p.Errors {
			errs = append(errs, fmt.Errorf("%s: %s", p.PkgPath, e.Msg))
		}
	}
	return errors.Join(errs...)
}

// selectVariants keeps one variant of each package. With tests enabled,
// go/packages returns a package both as compiled alone and as compiled for
// its test, plus a generated test binary.
func selectVariants(loaded []*packages.Package) []*packages.Package {
	hasTestVariant := make(map[string]bool)
	for _, p := range loaded {
		if strings.Contains(p.ID, testVariantMarker) {
			hasTestVariant[p.PkgPath] = true
		}
	}
	var selected []*packages.Package
	for _, p := range loaded {
		isVariant := strings.Contains(p.ID, testVariantMarker)
		if !isVariant && strings.HasSuffix(p.ID, testBinarySuffix) && p.Name == "main" {
			continue
		}
		if !isVariant && hasTestVariant[p.PkgPath] {
			continue
		}
		selected = append(selected, p)
	}
	return selected
}

func withoutGenerated(files []*ast.File) []*ast.File {
	var kept []*ast.File
	for _, f := range files {
		if !ast.IsGenerated(f) {
			kept = append(kept, f)
		}
	}
	return kept
}

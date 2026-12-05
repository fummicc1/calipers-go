package load

import (
	"go/ast"
	"testing"
)

const (
	basicModule     = "testdata/basic"
	typeErrorModule = "testdata/typeerror"
)

func functionCounts(t *testing.T, set *Set) map[string]int {
	t.Helper()
	counts := make(map[string]int)
	for _, pkg := range set.Packages {
		for _, file := range pkg.Files {
			for _, decl := range file.Decls {
				if fn, ok := decl.(*ast.FuncDecl); ok {
					counts[fn.Name.Name]++
				}
			}
		}
	}
	return counts
}

func TestLoadSelectsFiles(t *testing.T) {
	tests := []struct {
		id    string
		tests bool
		want  map[string]int
	}{
		{id: "LD-1 LD-2", tests: false, want: map[string]int{"Regular": 1}},
		{id: "LD-3", tests: true, want: map[string]int{"Regular": 1, "TestRegular": 1}},
	}
	for _, tt := range tests {
		t.Run(tt.id, func(t *testing.T) {
			set, err := Load(Options{Dir: basicModule, Patterns: []string{"./..."}, Tests: tt.tests})
			if err != nil {
				t.Fatalf("Load: %v", err)
			}
			got := functionCounts(t, set)
			if len(got) != len(tt.want) {
				t.Fatalf("functions = %v, want %v", got, tt.want)
			}
			for name, count := range tt.want {
				if got[name] != count {
					t.Errorf("count of %s = %d, want %d", name, got[name], count)
				}
			}
		})
	}
}

func TestLoadErrors(t *testing.T) {
	tests := []struct {
		id      string
		dir     string
		pattern string
	}{
		{id: "LD-4", dir: typeErrorModule, pattern: "./..."},
		{id: "LD-5", dir: basicModule, pattern: "./missing/..."},
	}
	for _, tt := range tests {
		t.Run(tt.id, func(t *testing.T) {
			set, err := Load(Options{Dir: tt.dir, Patterns: []string{tt.pattern}})
			if err == nil {
				t.Fatal("Load returned no error")
			}
			if set != nil {
				t.Errorf("Load returned a set together with an error")
			}
		})
	}
}

func TestInternalAndPosition(t *testing.T) {
	set, err := Load(Options{Dir: basicModule, Patterns: []string{"./..."}})
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if !set.Internal("example.com/basic") {
		t.Error("the loaded package is not internal")
	}
	if !set.Internal("example.com/basic/sub") {
		t.Error("a package in the main module is not internal")
	}
	if set.Internal("fmt") {
		t.Error("fmt is internal")
	}

	pkg := set.Packages[0]
	got := pkg.Position(pkg.Files[0].Decls[0].Pos())
	want := Position{File: "a.go", Line: 3}
	if got != want {
		t.Errorf("Position = %v, want %v", got, want)
	}
}

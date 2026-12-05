package oracle

import (
	"go/ast"
	"go/importer"
	"go/parser"
	"go/token"
	"go/types"
	"testing"
)

const sample = `package sample

func plain() {}

func nested(xs []int) int {
	total := 0
	for _, x := range xs {
		if x > 0 {
			total += x
		}
	}
	return total
}
`

func TestOracleValues(t *testing.T) {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "sample.go", sample, 0)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	files := []*ast.File{file}
	info := &types.Info{Defs: map[*ast.Ident]types.Object{}, Uses: map[*ast.Ident]types.Object{}}
	conf := types.Config{Importer: importer.Default()}
	if _, err := conf.Check("sample", fset, files, info); err != nil {
		t.Fatalf("type-check: %v", err)
	}

	tests := []struct {
		name       string
		key        Key
		cyclomatic int
		cognitive  int
	}{
		{name: "plain", key: Key{File: "sample.go", Line: 3}, cyclomatic: 1, cognitive: 0},
		{name: "nested", key: Key{File: "sample.go", Line: 5}, cyclomatic: 3, cognitive: 3},
	}
	cyclomatic := Cyclomatic(fset, files)
	cognitive := Cognitive(fset, files, info)
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := cyclomatic[tt.key]; got != tt.cyclomatic {
				t.Errorf("cyclomatic = %d, want %d", got, tt.cyclomatic)
			}
			if got := cognitive[tt.key]; got != tt.cognitive {
				t.Errorf("cognitive = %d, want %d", got, tt.cognitive)
			}
		})
	}
}

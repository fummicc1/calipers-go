// Package oracle returns the complexity values that gocyclo and gocognit
// report, so that tests can compare them with the values from calipers.
//
// It lives in its own module to keep gocyclo and gocognit out of the
// dependencies of calipers.
package oracle

import (
	"go/ast"
	"go/token"
	"go/types"
	"path/filepath"

	"github.com/fzipp/gocyclo"
	"github.com/uudashr/gocognit"
)

// Key identifies a function declaration by the base name of its file and the
// line on which the declaration starts.
type Key struct {
	File string
	Line int
}

func keyOf(pos token.Position) Key {
	return Key{File: filepath.Base(pos.Filename), Line: pos.Line}
}

// Cyclomatic returns the cyclomatic complexity that gocyclo reports for each
// function in files.
func Cyclomatic(fset *token.FileSet, files []*ast.File) map[Key]int {
	var stats gocyclo.Stats
	for _, f := range files {
		stats = gocyclo.AnalyzeASTFile(f, fset, stats)
	}
	values := make(map[Key]int, len(stats))
	for _, s := range stats {
		values[keyOf(s.Pos)] = s.Complexity
	}
	return values
}

// Cognitive returns the cognitive complexity that gocognit reports for each
// function in files. The files must form one package, and info must hold its
// type information so that gocognit can resolve recursion.
func Cognitive(fset *token.FileSet, files []*ast.File, info *types.Info) map[Key]int {
	stats := gocognit.ComplexityStatsForFiles(files, fset, info, nil)
	values := make(map[Key]int, len(stats))
	for _, s := range stats {
		values[keyOf(s.Pos)] = s.Complexity
	}
	return values
}

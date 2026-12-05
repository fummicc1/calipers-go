package oracle

import (
	"path/filepath"
	"testing"

	"github.com/fummicc1/calipers-go/internal/complexity"
	"github.com/fummicc1/calipers-go/internal/load"
)

const complexityFixture = "../../internal/complexity/testdata/src"

func TestCalipersAgreesWithGocycloAndGocognit(t *testing.T) {
	set, err := load.Load(load.Options{Dir: complexityFixture, Patterns: []string{"./..."}})
	if err != nil {
		t.Fatalf("load fixture: %v", err)
	}
	compared := 0
	for _, pkg := range set.Packages {
		cyclomatic := Cyclomatic(pkg.Fset, pkg.Files)
		cognitive := Cognitive(pkg.Fset, pkg.Files, pkg.Info)
		for _, fn := range complexity.Analyze(pkg) {
			key := Key{File: filepath.Base(fn.Pos.File), Line: fn.Pos.Line}
			wantCyclomatic, ok := cyclomatic[key]
			if !ok {
				t.Errorf("gocyclo reports nothing for %s at %s", fn.Name, fn.Pos)
				continue
			}
			wantCognitive, ok := cognitive[key]
			if !ok {
				t.Errorf("gocognit reports nothing for %s at %s", fn.Name, fn.Pos)
				continue
			}
			if fn.Cyclomatic != wantCyclomatic {
				t.Errorf("cyclomatic of %s = %d, gocyclo reports %d", fn.Name, fn.Cyclomatic, wantCyclomatic)
			}
			if fn.Cognitive != wantCognitive {
				t.Errorf("cognitive of %s = %d, gocognit reports %d", fn.Name, fn.Cognitive, wantCognitive)
			}
			compared++
		}
	}
	if compared == 0 {
		t.Fatal("no function was compared")
	}
}

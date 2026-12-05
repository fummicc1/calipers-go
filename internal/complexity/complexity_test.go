package complexity

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/fummicc1/calipers-go/internal/load"
)

const fixtureDir = "testdata/src"

var loadFixture = sync.OnceValues(func() (map[string]Function, error) {
	set, err := load.Load(load.Options{Dir: fixtureDir, Patterns: []string{"./..."}})
	if err != nil {
		return nil, err
	}
	functions := make(map[string]Function)
	for _, pkg := range set.Packages {
		for _, fn := range Analyze(pkg) {
			functions[fn.Name] = fn
		}
	}
	return functions, nil
})

func fixture(t *testing.T) map[string]Function {
	t.Helper()
	functions, err := loadFixture()
	if err != nil {
		t.Fatalf("load fixture: %v", err)
	}
	return functions
}

func function(t *testing.T, name string) Function {
	t.Helper()
	fn, ok := fixture(t)[name]
	if !ok {
		t.Fatalf("function %s is not in the fixture", name)
	}
	return fn
}

// lineOf returns the 1-based line of the first line in file that contains
// text, searching from the declaration of fn.
func lineOf(t *testing.T, fn Function, text string) int {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(fixtureDir, fn.Pos.File))
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	lines := strings.Split(string(data), "\n")
	for i := fn.Pos.Line - 1; i < len(lines); i++ {
		if strings.Contains(lines[i], text) {
			return i + 1
		}
	}
	t.Fatalf("%q not found after %s", text, fn.Pos)
	return 0
}

func TestCyclomatic(t *testing.T) {
	tests := []struct {
		id   string
		name string
		want int
	}{
		{id: "CY-1", name: "cy1", want: 1},
		{id: "CY-2", name: "cy2", want: 2},
		{id: "CY-3", name: "cy3", want: 3},
		{id: "CY-4", name: "cy4", want: 3},
		{id: "CY-5", name: "cy5", want: 4},
		{id: "CY-6", name: "cy6", want: 3},
		{id: "CY-7", name: "cy7", want: 4},
		{id: "CY-8", name: "cy8", want: 2},
		{id: "CY-9", name: "receiver.cy9", want: 2},
	}
	for _, tt := range tests {
		t.Run(tt.id, func(t *testing.T) {
			if got := function(t, tt.name).Cyclomatic; got != tt.want {
				t.Errorf("cyclomatic of %s = %d, want %d", tt.name, got, tt.want)
			}
		})
	}
}

func TestCyclomaticEqualsIncrementsPlusOne(t *testing.T) {
	for name, fn := range fixture(t) {
		if want := cyclomaticBase + total(fn.CyclomaticIncrements); fn.Cyclomatic != want {
			t.Errorf("IN-1: cyclomatic of %s = %d, increments give %d", name, fn.Cyclomatic, want)
		}
	}
}

func TestCyclomaticIncrementPositions(t *testing.T) {
	fn := function(t, "cy7")
	tests := []struct {
		kind string
		text string
	}{
		{kind: "if", text: "if a && b || c"},
		{kind: "&&", text: "if a && b || c"},
		{kind: "||", text: "if a && b || c"},
	}
	if len(fn.CyclomaticIncrements) != len(tests) {
		t.Fatalf("IN-4: increments = %v, want %d entries", fn.CyclomaticIncrements, len(tests))
	}
	found := make(map[string]Increment)
	for _, inc := range fn.CyclomaticIncrements {
		found[inc.Kind] = inc
	}
	for _, tt := range tests {
		inc, ok := found[tt.kind]
		if !ok {
			t.Errorf("IN-4: no increment of kind %q", tt.kind)
			continue
		}
		if want := lineOf(t, fn, tt.text); inc.Pos.Line != want {
			t.Errorf("IN-4: line of %q = %d, want %d", tt.kind, inc.Pos.Line, want)
		}
		if inc.Pos.File != "cy.go" {
			t.Errorf("IN-4: file of %q = %s, want cy.go", tt.kind, inc.Pos.File)
		}
	}
}

func TestCognitive(t *testing.T) {
	tests := []struct {
		id   string
		name string
		want int
	}{
		{id: "CG-1", name: "cg1", want: 0},
		{id: "CG-2", name: "cg2", want: 1},
		{id: "CG-3", name: "cg3", want: 3},
		{id: "CG-4", name: "cg4", want: 3},
		{id: "CG-5", name: "cg5", want: 1},
		{id: "CG-6", name: "cg6", want: 2},
		{id: "CG-7", name: "cg7", want: 3},
		{id: "CG-8", name: "cg8", want: 2},
		{id: "CG-9", name: "cg9", want: 1},
		{id: "CG-10", name: "cg10", want: 1},
		{id: "CG-11", name: "cg11", want: 2},
		{id: "CG-12", name: "cg12", want: 1},
		{id: "CG-12", name: "cg13", want: 1},
		{id: "CG-13", name: "cg14", want: 7},
	}
	for _, tt := range tests {
		t.Run(tt.id+" "+tt.name, func(t *testing.T) {
			if got := function(t, tt.name).Cognitive; got != tt.want {
				t.Errorf("cognitive of %s = %d, want %d", tt.name, got, tt.want)
			}
		})
	}
}

func TestCognitiveEqualsIncrements(t *testing.T) {
	for name, fn := range fixture(t) {
		if want := total(fn.CognitiveIncrements); fn.Cognitive != want {
			t.Errorf("IN-2: cognitive of %s = %d, increments give %d", name, fn.Cognitive, want)
		}
	}
}

func TestCognitiveNestingIsRecordedSeparately(t *testing.T) {
	fn := function(t, "cg3")
	want := []Increment{
		{Kind: "range", Pos: load.Position{File: "cg.go", Line: lineOf(t, fn, "for _, x := range xs")}, Value: 1, Nesting: 0},
		{Kind: "if", Pos: load.Position{File: "cg.go", Line: lineOf(t, fn, "if x > 0")}, Value: 2, Nesting: 1},
	}
	if len(fn.CognitiveIncrements) != len(want) {
		t.Fatalf("IN-3: increments = %v, want %v", fn.CognitiveIncrements, want)
	}
	for i, inc := range fn.CognitiveIncrements {
		if inc != want[i] {
			t.Errorf("IN-3 IN-4: increment %d = %+v, want %+v", i, inc, want[i])
		}
	}
}

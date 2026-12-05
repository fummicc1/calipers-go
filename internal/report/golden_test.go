package report_test

import (
	"bytes"
	"encoding/json"
	"flag"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/fummicc1/calipers-go/internal/analysis"
	"github.com/fummicc1/calipers-go/internal/cohesion"
	"github.com/fummicc1/calipers-go/internal/config"
	"github.com/fummicc1/calipers-go/internal/load"
	"github.com/fummicc1/calipers-go/internal/report"
)

const (
	violationsModule = "../../testdata/e2e/violations"
	goldenJSON       = "testdata/violations.json"
	goldenTable      = "testdata/violations.txt"
)

var update = flag.Bool("update", false, "rewrite the golden files")

type measurement struct {
	result     report.Result
	violations []report.Violation
	thresholds config.Thresholds
}

// measure analyzes the fixture with the default thresholds plus thresholds
// for CBO and instability, so that every kind of fix plan appears.
func measure(t *testing.T) measurement {
	t.Helper()
	set, err := load.Load(load.Options{Dir: violationsModule, Patterns: []string{"./..."}})
	if err != nil {
		t.Fatalf("load fixture: %v", err)
	}
	maxCBO, maxInstability := 0, 0.5
	cfg := config.Resolve(config.File{}, config.Thresholds{CBO: &maxCBO, Instability: &maxInstability})
	areas := report.Areas{Complexity: true, Cohesion: true, Coupling: true}
	result := analysis.Run(set, areas, cohesion.Options{NoEdgeTypes: cfg.NoEdgeTypes})
	return measurement{result: result, violations: report.Check(result, cfg.Thresholds), thresholds: cfg.Thresholds}
}

func renderJSON(t *testing.T) []byte {
	t.Helper()
	m := measure(t)
	var buf bytes.Buffer
	if err := report.WriteJSON(&buf, m.result, m.violations, m.thresholds); err != nil {
		t.Fatalf("WriteJSON: %v", err)
	}
	return buf.Bytes()
}

func compareGolden(t *testing.T, path string, got []byte) {
	t.Helper()
	if *update {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatalf("create golden directory: %v", err)
		}
		if err := os.WriteFile(path, got, 0o644); err != nil {
			t.Fatalf("write golden file: %v", err)
		}
		return
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read golden file: %v", err)
	}
	if !bytes.Equal(got, want) {
		t.Errorf("output differs from %s\n--- got ---\n%s", path, got)
	}
}

func TestJSONMatchesGolden(t *testing.T) {
	compareGolden(t, goldenJSON, renderJSON(t))
}

func TestJSONIsDeterministic(t *testing.T) {
	first := renderJSON(t)
	second := renderJSON(t)
	if !bytes.Equal(first, second) {
		t.Error("RP-7: two runs over the same input produced different JSON")
	}
}

type decodedReport struct {
	Version   int `json:"version"`
	Functions []struct {
		Name       string           `json:"name"`
		Pos        string           `json:"pos"`
		Increments *json.RawMessage `json:"increments"`
	} `json:"functions"`
	Types []struct {
		Name       string            `json:"name"`
		Pos        string            `json:"pos"`
		LCOM4      *int              `json:"lcom4"`
		Components []json.RawMessage `json:"components"`
		Excluded   []json.RawMessage `json:"excluded"`
	} `json:"types"`
	Packages []struct {
		Path         string           `json:"path"`
		Instability  *float64         `json:"instability"`
		Abstractness *float64         `json:"abstractness"`
		Distance     *float64         `json:"distance"`
		Dependencies *json.RawMessage `json:"dependencies"`
	} `json:"packages"`
	Violations []struct {
		Metric string `json:"metric"`
		Target string `json:"target"`
	} `json:"violations"`
}

func decode(t *testing.T) decodedReport {
	t.Helper()
	var decoded decodedReport
	if err := json.Unmarshal(renderJSON(t), &decoded); err != nil {
		t.Fatalf("decode JSON: %v", err)
	}
	return decoded
}

func TestJSONFixPlanOnlyOnViolations(t *testing.T) {
	decoded := decode(t)
	if decoded.Version != report.FormatVersion {
		t.Errorf("version = %d, want %d", decoded.Version, report.FormatVersion)
	}
	for _, fn := range decoded.Functions {
		wantPlan := fn.Name == "Tangled"
		if (fn.Increments != nil) != wantPlan {
			t.Errorf("RP-4: increments present for %s = %v, want %v", fn.Name, fn.Increments != nil, wantPlan)
		}
	}
	for _, typ := range decoded.Types {
		wantPlan := typ.Name == "Mixed"
		if (len(typ.Components) > 0) != wantPlan {
			t.Errorf("RP-4: components present for %s = %v, want %v", typ.Name, len(typ.Components) > 0, wantPlan)
		}
		if typ.Name == "Point" && (typ.LCOM4 != nil || len(typ.Excluded) != 2) {
			t.Errorf("Point: lcom4 = %v, excluded = %d; want no value and 2 exclusions", typ.LCOM4, len(typ.Excluded))
		}
	}
	for _, pkg := range decoded.Packages {
		wantPlan := pkg.Path == "example.com/violations"
		if (pkg.Dependencies != nil) != wantPlan {
			t.Errorf("RP-4: dependencies present for %s = %v, want %v", pkg.Path, pkg.Dependencies != nil, wantPlan)
		}
	}
}

func TestJSONMissingValuesAreNull(t *testing.T) {
	for _, pkg := range decode(t).Packages {
		if pkg.Path != "example.com/violations/isolated" {
			continue
		}
		if pkg.Instability != nil || pkg.Abstractness != nil || pkg.Distance != nil {
			t.Errorf("RP-3: isolated has values: I=%v A=%v D=%v", pkg.Instability, pkg.Abstractness, pkg.Distance)
		}
		return
	}
	t.Fatal("the isolated package is not in the output")
}

func TestJSONPositionsAreRelative(t *testing.T) {
	decoded := decode(t)
	for _, fn := range decoded.Functions {
		if fn.Name == "Tangled" && fn.Pos != "tangled.go:3" {
			t.Errorf("RP-5: position of Tangled = %s, want tangled.go:3", fn.Pos)
		}
	}
	for _, typ := range decoded.Types {
		if typ.Name == "Record" && !strings.HasPrefix(typ.Pos, "store/store.go:") {
			t.Errorf("RP-5: position of Record = %s, want a path under store/", typ.Pos)
		}
	}
}

func renderTable(t *testing.T) string {
	t.Helper()
	m := measure(t)
	var buf bytes.Buffer
	if err := report.WriteTable(&buf, m.result, m.violations, m.thresholds); err != nil {
		t.Fatalf("WriteTable: %v", err)
	}
	return buf.String()
}

func TestTableMatchesGolden(t *testing.T) {
	compareGolden(t, goldenTable, []byte(renderTable(t)))
}

func TestTableMarksViolationsAndMissingValues(t *testing.T) {
	tests := []struct {
		id     string
		prefix string
		want   string
	}{
		{id: "RP-2 violating function", prefix: "!  Tangled ", want: "tangled.go:3"},
		{id: "RP-2 function within thresholds", prefix: "   Simple ", want: "tangled.go:34"},
		{id: "RP-2 violating type", prefix: "!  Mixed ", want: "types.go:9"},
		{id: "RP-3 unmeasured LCOM4", prefix: "   Point ", want: " -  "},
		{id: "RP-3 package without values", prefix: "   example.com/violations/isolated ", want: "-     -     -"},
	}
	lines := strings.Split(renderTable(t), "\n")
	for _, tt := range tests {
		t.Run(tt.id, func(t *testing.T) {
			for _, line := range lines {
				if strings.HasPrefix(line, tt.prefix) {
					if !strings.Contains(line, tt.want) {
						t.Errorf("line %q does not contain %q", line, tt.want)
					}
					return
				}
			}
			t.Errorf("no line starts with %q", tt.prefix)
		})
	}
}

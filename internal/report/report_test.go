package report

import (
	"testing"

	"github.com/fummicc1/calipers-go/internal/cohesion"
	"github.com/fummicc1/calipers-go/internal/complexity"
	"github.com/fummicc1/calipers-go/internal/config"
	"github.com/fummicc1/calipers-go/internal/coupling"
)

func ptr[T any](v T) *T { return &v }

func TestCheckBoundaries(t *testing.T) {
	limit := config.DefaultMaxCyclomatic
	tests := []struct {
		id         string
		cyclomatic int
		want       int
	}{
		{id: "TH-2 equal to the threshold", cyclomatic: limit, want: 0},
		{id: "TH-3 one above the threshold", cyclomatic: limit + 1, want: 1},
	}
	for _, tt := range tests {
		t.Run(tt.id, func(t *testing.T) {
			result := Result{Functions: []complexity.Function{{Name: "f", Package: "p", Cyclomatic: tt.cyclomatic}}}
			got := Check(result, config.Default().Thresholds)
			if len(got) != tt.want {
				t.Fatalf("violations = %+v, want %d", got, tt.want)
			}
			if tt.want == 1 {
				v := got[0]
				if v.Metric != MetricCyclomatic || v.Target != "p.f" || v.Value != float64(tt.cyclomatic) || v.Threshold != float64(limit) {
					t.Errorf("violation = %+v", v)
				}
			}
		})
	}
}

func TestCheckUsesOnlyConfiguredThresholds(t *testing.T) {
	result := Result{
		Types:    []TypeEntry{{Name: "T", Package: "p", Coupling: &coupling.Type{Internal: 99}}},
		Packages: []coupling.Package{{Path: "p", Instability: ptr(1.0), Distance: ptr(1.0)}},
	}
	if got := Check(result, config.Default().Thresholds); len(got) != 0 {
		t.Errorf("TH-4: violations without thresholds = %+v", got)
	}

	thresholds := config.Thresholds{CBO: ptr(10), Instability: ptr(0.5), Distance: ptr(0.5)}
	got := Check(result, thresholds)
	want := []Metric{MetricCBO, MetricInstability, MetricDistance}
	if len(got) != len(want) {
		t.Fatalf("violations = %+v, want %v", got, want)
	}
	for i, metric := range want {
		if got[i].Metric != metric {
			t.Errorf("violation %d has metric %s, want %s", i, got[i].Metric, metric)
		}
	}
}

func TestCheckSkipsMissingValues(t *testing.T) {
	result := Result{
		Types: []TypeEntry{
			{Name: "Unmeasured", Package: "p", Cohesion: &cohesion.Type{Measured: false}},
			{Name: "Split", Package: "p", Cohesion: &cohesion.Type{Measured: true, LCOM4: 2, Splittable: true}},
			{Name: "OneStray", Package: "p", Cohesion: &cohesion.Type{Measured: true, LCOM4: 2}},
		},
		Packages: []coupling.Package{{Path: "isolated"}},
	}
	thresholds := config.Thresholds{LCOM4: ptr(1), Instability: ptr(0.0), Distance: ptr(0.0)}
	got := Check(result, thresholds)
	if len(got) != 1 || got[0].Target != "p.Split" {
		t.Errorf("TH-9: violations = %+v, want only p.Split: an unmeasured type and a type that is not splittable are skipped", got)
	}
}

func TestSortAndLimit(t *testing.T) {
	result := Result{
		Functions: []complexity.Function{
			{Name: "low", Cyclomatic: 1},
			{Name: "high", Cyclomatic: 9},
			{Name: "middle", Cyclomatic: 5},
		},
		Types: []TypeEntry{{Name: "kept"}},
	}
	if err := Sort(&result, MetricCyclomatic, 2); err != nil {
		t.Fatalf("Sort: %v", err)
	}
	if len(result.Functions) != 2 || result.Functions[0].Name != "high" || result.Functions[1].Name != "middle" {
		t.Errorf("RP-6: functions = %+v, want high then middle", result.Functions)
	}
	if len(result.Types) != 1 {
		t.Errorf("RP-6: the type list changed: %+v", result.Types)
	}
	if err := Sort(&result, Metric("unknown"), 0); err == nil {
		t.Error("Sort accepted an unknown metric")
	}
}

func TestSortPutsMissingValuesLast(t *testing.T) {
	result := Result{Packages: []coupling.Package{
		{Path: "isolated"},
		{Path: "stable", Instability: ptr(0.0)},
		{Path: "unstable", Instability: ptr(1.0)},
	}}
	if err := Sort(&result, MetricInstability, 0); err != nil {
		t.Fatalf("Sort: %v", err)
	}
	want := []string{"unstable", "stable", "isolated"}
	for i, path := range want {
		if result.Packages[i].Path != path {
			t.Errorf("package %d = %s, want %s", i, result.Packages[i].Path, path)
		}
	}
}

func TestMergeTypes(t *testing.T) {
	cohesionTypes := []cohesion.Type{{Name: "B", Package: "p", Measured: true, LCOM4: 2}}
	couplingTypes := []coupling.Type{{Name: "A", Package: "p"}, {Name: "B", Package: "p", Internal: 3}}
	entries := MergeTypes(cohesionTypes, couplingTypes)
	if len(entries) != 2 {
		t.Fatalf("entries = %+v, want 2", entries)
	}
	if entries[0].Name != "A" || entries[0].Cohesion != nil {
		t.Errorf("entry 0 = %+v", entries[0])
	}
	if entries[1].Name != "B" || entries[1].Cohesion == nil || entries[1].Coupling == nil {
		t.Errorf("entry 1 = %+v", entries[1])
	}
}

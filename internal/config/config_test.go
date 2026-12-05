package config

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func writeFile(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), DefaultFileName)
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatalf("write configuration: %v", err)
	}
	return path
}

func intValue(t *testing.T, label string, got *int) int {
	t.Helper()
	if got == nil {
		t.Fatalf("%s is not set", label)
	}
	return *got
}

func TestDefault(t *testing.T) {
	cfg := Default()
	if got := intValue(t, "cyclomatic", cfg.Thresholds.Cyclomatic); got != DefaultMaxCyclomatic {
		t.Errorf("TH-1: cyclomatic = %d, want %d", got, DefaultMaxCyclomatic)
	}
	if got := intValue(t, "cognitive", cfg.Thresholds.Cognitive); got != DefaultMaxCognitive {
		t.Errorf("TH-1: cognitive = %d, want %d", got, DefaultMaxCognitive)
	}
	if got := intValue(t, "lcom4", cfg.Thresholds.LCOM4); got != DefaultMaxLCOM4 {
		t.Errorf("TH-1: lcom4 = %d, want %d", got, DefaultMaxLCOM4)
	}
	if cfg.Thresholds.CBO != nil || cfg.Thresholds.Instability != nil || cfg.Thresholds.Distance != nil {
		t.Errorf("TH-1: CBO, instability, or distance has a default threshold: %+v", cfg.Thresholds)
	}
	if !slices.Equal(cfg.NoEdgeTypes, DefaultNoEdgeTypes()) {
		t.Errorf("TH-1: no-edge types = %v, want %v", cfg.NoEdgeTypes, DefaultNoEdgeTypes())
	}
}

func TestFileSetsThresholds(t *testing.T) {
	file, err := ReadFile(writeFile(t, `{"thresholds": {"cbo": 7, "instability": 0.8}}`))
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}
	cfg := Resolve(file, Thresholds{})
	if got := intValue(t, "cbo", cfg.Thresholds.CBO); got != 7 {
		t.Errorf("TH-5: cbo = %d, want 7", got)
	}
	if cfg.Thresholds.Instability == nil || *cfg.Thresholds.Instability != 0.8 {
		t.Errorf("TH-5: instability = %v, want 0.8", cfg.Thresholds.Instability)
	}
	if got := intValue(t, "cyclomatic", cfg.Thresholds.Cyclomatic); got != DefaultMaxCyclomatic {
		t.Errorf("TH-5: cyclomatic = %d, want the default %d", got, DefaultMaxCyclomatic)
	}
}

func TestFlagTakesPrecedenceOverFile(t *testing.T) {
	file, err := ReadFile(writeFile(t, `{"thresholds": {"cyclomatic": 20, "cognitive": 30}}`))
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}
	fromFlag := 5
	cfg := Resolve(file, Thresholds{Cyclomatic: &fromFlag})
	if got := intValue(t, "cyclomatic", cfg.Thresholds.Cyclomatic); got != fromFlag {
		t.Errorf("TH-6: cyclomatic = %d, want the flag value %d", got, fromFlag)
	}
	if got := intValue(t, "cognitive", cfg.Thresholds.Cognitive); got != 30 {
		t.Errorf("TH-6: cognitive = %d, want the file value 30", got)
	}
}

func TestReadFileRejectsBadInput(t *testing.T) {
	tests := []struct {
		id      string
		content string
	}{
		{id: "TH-7 invalid JSON", content: `{"thresholds": `},
		{id: "TH-8 unknown key", content: `{"threshold": {"cyclomatic": 5}}`},
		{id: "TH-8 unknown nested key", content: `{"thresholds": {"cyclo": 5}}`},
		{id: "negative threshold", content: `{"thresholds": {"cyclomatic": -1}}`},
		{id: "trailing content", content: `{} {}`},
	}
	for _, tt := range tests {
		t.Run(tt.id, func(t *testing.T) {
			if _, err := ReadFile(writeFile(t, tt.content)); err == nil {
				t.Error("ReadFile returned no error")
			}
		})
	}
}

func TestMinComponentMethodsFromFile(t *testing.T) {
	tests := []struct {
		name    string
		content string
		want    int
	}{
		{name: "absent keeps the default", content: `{}`, want: DefaultMinComponentMethods},
		{name: "one reports every type over the threshold", content: `{"cohesion": {"minComponentMethods": 1}}`, want: 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			file, err := ReadFile(writeFile(t, tt.content))
			if err != nil {
				t.Fatalf("ReadFile: %v", err)
			}
			if got := Resolve(file, Thresholds{}).MinComponentMethods; got != tt.want {
				t.Errorf("minimum component methods = %d, want %d", got, tt.want)
			}
		})
	}
	if _, err := ReadFile(writeFile(t, `{"cohesion": {"minComponentMethods": 0}}`)); err == nil {
		t.Error("a minimum below 1 is accepted")
	}
}

func TestNoEdgeTypesFromFile(t *testing.T) {
	tests := []struct {
		name    string
		content string
		want    []string
	}{
		{name: "absent keeps the default", content: `{}`, want: DefaultNoEdgeTypes()},
		{name: "empty list", content: `{"cohesion": {"noEdgeTypes": []}}`, want: []string{}},
		{name: "custom list", content: `{"cohesion": {"noEdgeTypes": ["example.com/log.Logger"]}}`, want: []string{"example.com/log.Logger"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			file, err := ReadFile(writeFile(t, tt.content))
			if err != nil {
				t.Fatalf("ReadFile: %v", err)
			}
			if got := Resolve(file, Thresholds{}).NoEdgeTypes; !slices.Equal(got, tt.want) {
				t.Errorf("no-edge types = %v, want %v", got, tt.want)
			}
		})
	}
}

package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

const (
	e2eRoot          = "../../testdata/e2e"
	cleanModule      = "clean"
	violationsModule = "violations"
	typeErrorModule  = "typeerror"
)

var binary string

func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "calipers-e2e")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	binary = filepath.Join(dir, programName)
	build := exec.Command("go", "build", "-o", binary, ".")
	build.Stderr = os.Stderr
	if err := build.Run(); err != nil {
		fmt.Fprintln(os.Stderr, "build:", err)
		os.RemoveAll(dir)
		os.Exit(1)
	}
	code := m.Run()
	os.RemoveAll(dir)
	os.Exit(code)
}

type execution struct {
	exitCode int
	stdout   string
	stderr   string
}

func execute(t *testing.T, module string, args ...string) execution {
	t.Helper()
	cmd := exec.Command(binary, args...)
	cmd.Dir = filepath.Join(e2eRoot, module)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	var exitErr *exec.ExitError
	if err != nil && !errors.As(err, &exitErr) {
		t.Fatalf("run calipers: %v", err)
	}
	return execution{exitCode: cmd.ProcessState.ExitCode(), stdout: stdout.String(), stderr: stderr.String()}
}

type output struct {
	Functions  *json.RawMessage `json:"functions"`
	Types      *json.RawMessage `json:"types"`
	Packages   *json.RawMessage `json:"packages"`
	Violations []struct {
		Metric string `json:"metric"`
		Target string `json:"target"`
	} `json:"violations"`
}

func decodeOutput(t *testing.T, e execution) output {
	t.Helper()
	var out output
	if err := json.Unmarshal([]byte(e.stdout), &out); err != nil {
		t.Fatalf("decode output: %v\nstdout: %s\nstderr: %s", err, e.stdout, e.stderr)
	}
	return out
}

func violatedMetrics(out output) map[string]bool {
	metrics := make(map[string]bool)
	for _, v := range out.Violations {
		metrics[v.Metric] = true
	}
	return metrics
}

func TestExitStatus(t *testing.T) {
	tests := []struct {
		id     string
		module string
		args   []string
		want   int
	}{
		{id: "E2E-1", module: cleanModule, want: exitOK},
		{id: "E2E-2", module: violationsModule, want: exitViolations},
		{id: "E2E-3", module: typeErrorModule, want: exitError},
		{id: "E2E-4", module: cleanModule, args: []string{"-no-such-flag"}, want: exitError},
		{id: "top without sort", module: cleanModule, args: []string{"-top", "3"}, want: exitError},
		{id: "unknown format", module: cleanModule, args: []string{"-format", "xml"}, want: exitError},
		{id: "unknown area", module: cleanModule, args: []string{"-metrics", "speed"}, want: exitError},
		{id: "missing configuration file", module: cleanModule, args: []string{"-config", "missing.json"}, want: exitError},
		{id: "help", module: cleanModule, args: []string{"-h"}, want: exitOK},
	}
	for _, tt := range tests {
		t.Run(tt.id, func(t *testing.T) {
			got := execute(t, tt.module, tt.args...)
			if got.exitCode != tt.want {
				t.Errorf("exit status = %d, want %d\nstdout: %s\nstderr: %s", got.exitCode, tt.want, got.stdout, got.stderr)
			}
			if tt.want == exitError && got.stderr == "" {
				t.Error("nothing was printed to standard error")
			}
		})
	}
}

func TestViolationsAreReported(t *testing.T) {
	table := execute(t, violationsModule)
	if !strings.Contains(table.stdout, "!  Tangled") {
		t.Errorf("E2E-2: the table does not mark Tangled:\n%s", table.stdout)
	}

	out := decodeOutput(t, execute(t, violationsModule, "-format", "json"))
	metrics := violatedMetrics(out)
	for _, metric := range []string{"cyclomatic", "cognitive", "lcom4"} {
		if !metrics[metric] {
			t.Errorf("E2E-2: no %s violation in %+v", metric, out.Violations)
		}
	}
}

func TestTypeErrorIsExplained(t *testing.T) {
	got := execute(t, typeErrorModule)
	if !strings.Contains(got.stderr, "example.com/typeerror") {
		t.Errorf("E2E-3: standard error does not name the package: %s", got.stderr)
	}
	if got.stdout != "" {
		t.Errorf("E2E-3: measurements were printed despite the error: %s", got.stdout)
	}
}

func TestMetricsFlagLimitsTheAreas(t *testing.T) {
	out := decodeOutput(t, execute(t, violationsModule, "-format", "json", "-metrics", "complexity"))
	if out.Functions == nil {
		t.Error("E2E-5: functions are missing")
	}
	if out.Types != nil || out.Packages != nil {
		t.Error("E2E-5: types or packages are present")
	}
}

func TestThresholdFlag(t *testing.T) {
	out := decodeOutput(t, execute(t, violationsModule, "-format", "json", "-max-cyclomatic", "100"))
	metrics := violatedMetrics(out)
	if metrics["cyclomatic"] {
		t.Errorf("E2E-6: a cyclomatic violation remains: %+v", out.Violations)
	}
	if !metrics["cognitive"] {
		t.Errorf("E2E-6: the cognitive violation disappeared: %+v", out.Violations)
	}
}

func TestConfigurationFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "calipers.json")
	content := `{"thresholds": {"cbo": 0, "cyclomatic": 100}}`
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatalf("write configuration: %v", err)
	}

	fromFile := violatedMetrics(decodeOutput(t, execute(t, violationsModule, "-format", "json", "-config", path)))
	if !fromFile["cbo"] || fromFile["cyclomatic"] {
		t.Errorf("TH-5: violations with the file = %v, want cbo and no cyclomatic", fromFile)
	}

	withFlag := violatedMetrics(decodeOutput(t, execute(t, violationsModule, "-format", "json", "-config", path, "-max-cyclomatic", "5")))
	if !withFlag["cyclomatic"] {
		t.Errorf("TH-6: the flag did not override the file: %v", withFlag)
	}
}

func TestSortAndTop(t *testing.T) {
	got := execute(t, violationsModule, "-metrics", "complexity", "-sort", "cyclomatic", "-top", "2")
	lines := strings.Split(strings.TrimSpace(got.stdout), "\n")
	var rows []string
	for _, line := range lines {
		if strings.Contains(line, ".go:") {
			rows = append(rows, line)
		}
	}
	if len(rows) != 2 || !strings.Contains(rows[0], "Tangled") {
		t.Errorf("RP-6: rows = %q, want two rows starting with Tangled", rows)
	}
	if got.exitCode != exitViolations {
		t.Errorf("RP-6: exit status = %d, want %d", got.exitCode, exitViolations)
	}
}

func hashFiles(t *testing.T, root string) map[string][sha256.Size]byte {
	t.Helper()
	hashes := make(map[string][sha256.Size]byte)
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		hashes[path] = sha256.Sum256(data)
		return nil
	})
	if err != nil {
		t.Fatalf("hash files: %v", err)
	}
	return hashes
}

func TestSourceFilesAreNotModified(t *testing.T) {
	root := filepath.Join(e2eRoot, violationsModule)
	before := hashFiles(t, root)
	execute(t, violationsModule, "-format", "json")
	execute(t, violationsModule)
	after := hashFiles(t, root)
	if len(before) != len(after) {
		t.Fatalf("E2E-7: the number of files changed from %d to %d", len(before), len(after))
	}
	for path, hash := range before {
		if after[path] != hash {
			t.Errorf("E2E-7: %s was modified", path)
		}
	}
}

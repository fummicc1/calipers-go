//go:build examples

// Package examples runs calipers on pinned commits of open-source projects
// and compares a summary of each report with a golden file.
package examples

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

const (
	listFile     = "examples.json"
	goldenDir    = "testdata"
	reportName   = "calipers-report.json"
	binaryName   = "calipers"
	commandPath  = "../cmd/calipers"
	topFunctions = 5

	// cacheEnv names a directory that keeps the checkouts between runs.
	cacheEnv = "CALIPERS_EXAMPLES_DIR"

	exitViolations = 1
)

// The files that Go selects depend on the platform, so every run measures
// the same one.
var platform = []string{"GOOS=linux", "GOARCH=amd64", "CGO_ENABLED=0", "GOFLAGS=-mod=mod"}

var update = flag.Bool("update", false, "rewrite the golden summaries")

type example struct {
	Name       string `json:"name"`
	Repository string `json:"repository"`
	Commit     string `json:"commit"`
}

type report struct {
	Functions []struct {
		Name       string `json:"name"`
		Package    string `json:"package"`
		Cyclomatic int    `json:"cyclomatic"`
		Cognitive  int    `json:"cognitive"`
	} `json:"functions"`
	Types []struct {
		LCOM4 *int `json:"lcom4"`
	} `json:"types"`
	Packages   []json.RawMessage `json:"packages"`
	Violations []struct {
		Metric string `json:"metric"`
		Target string `json:"target"`
	} `json:"violations"`
}

type ranked struct {
	Function string `json:"function"`
	Value    int    `json:"value"`
}

type summary struct {
	Repository      string         `json:"repository"`
	Commit          string         `json:"commit"`
	Packages        int            `json:"packages"`
	Functions       int            `json:"functions"`
	Types           int            `json:"types"`
	TypesWithLCOM4  int            `json:"typesWithLCOM4"`
	Violations      map[string]int `json:"violations"`
	LCOM4Violations []string       `json:"lcom4Violations"`
	TopCyclomatic   []ranked       `json:"topCyclomatic"`
	TopCognitive    []ranked       `json:"topCognitive"`
}

func TestExamples(t *testing.T) {
	data, err := os.ReadFile(listFile)
	if err != nil {
		t.Fatal(err)
	}
	var examples []example
	if err := json.Unmarshal(data, &examples); err != nil {
		t.Fatalf("parse %s: %v", listFile, err)
	}

	root := os.Getenv(cacheEnv)
	if root == "" {
		root = t.TempDir()
	}
	root, err = filepath.Abs(root)
	if err != nil {
		t.Fatal(err)
	}
	binary := filepath.Join(t.TempDir(), binaryName)
	run(t, ".", nil, "go", "build", "-o", binary, commandPath)

	for _, ex := range examples {
		t.Run(ex.Name, func(t *testing.T) {
			dir := filepath.Join(root, ex.Name)
			checkout(t, dir, ex)
			got := summarize(t, ex, measure(t, binary, dir))

			golden := filepath.Join(goldenDir, ex.Name+".json")
			encoded, err := json.MarshalIndent(got, "", "  ")
			if err != nil {
				t.Fatal(err)
			}
			encoded = append(encoded, '\n')
			if *update {
				if err := os.WriteFile(golden, encoded, 0o644); err != nil {
					t.Fatal(err)
				}
				return
			}
			want, err := os.ReadFile(golden)
			if err != nil {
				t.Fatalf("%v (run with -update to create it)", err)
			}
			if !bytes.Equal(encoded, want) {
				t.Errorf("summary of %s differs from %s\ngot:\n%s\nwant:\n%s", ex.Name, golden, encoded, want)
			}
		})
	}
}

func checkout(t *testing.T, dir string, ex example) {
	t.Helper()
	if head, err := exec.Command("git", "-C", dir, "rev-parse", "HEAD").Output(); err == nil && strings.TrimSpace(string(head)) == ex.Commit {
		return
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	run(t, dir, nil, "git", "init", "--quiet")
	run(t, dir, nil, "git", "fetch", "--quiet", "--depth", "1", ex.Repository, ex.Commit)
	run(t, dir, nil, "git", "checkout", "--quiet", "--force", "FETCH_HEAD")
}

func measure(t *testing.T, binary, dir string) report {
	t.Helper()
	path := filepath.Join(t.TempDir(), reportName)
	out, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer out.Close()

	cmd := exec.Command(binary, "-format", "json", "./...")
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), platform...)
	cmd.Stdout = out
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		var exit *exec.ExitError
		if !errors.As(err, &exit) || exit.ExitCode() != exitViolations {
			t.Fatalf("calipers: %v\n%s", err, stderr.String())
		}
	}

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var r report
	if err := json.Unmarshal(data, &r); err != nil {
		t.Fatalf("parse the report: %v", err)
	}
	return r
}

func summarize(t *testing.T, ex example, r report) summary {
	t.Helper()
	s := summary{
		Repository:      ex.Repository,
		Commit:          ex.Commit,
		Packages:        len(r.Packages),
		Functions:       len(r.Functions),
		Types:           len(r.Types),
		Violations:      map[string]int{},
		LCOM4Violations: []string{},
	}
	for _, typ := range r.Types {
		if typ.LCOM4 != nil {
			s.TypesWithLCOM4++
		}
	}
	for _, v := range r.Violations {
		s.Violations[v.Metric]++
		if v.Metric == "lcom4" {
			s.LCOM4Violations = append(s.LCOM4Violations, v.Target)
		}
	}
	sort.Strings(s.LCOM4Violations)

	top := func(value func(i int) int) []ranked {
		all := make([]ranked, len(r.Functions))
		for i, fn := range r.Functions {
			all[i] = ranked{Function: fn.Package + "." + fn.Name, Value: value(i)}
		}
		sort.Slice(all, func(i, j int) bool {
			if all[i].Value != all[j].Value {
				return all[i].Value > all[j].Value
			}
			return all[i].Function < all[j].Function
		})
		return all[:min(topFunctions, len(all))]
	}
	s.TopCyclomatic = top(func(i int) int { return r.Functions[i].Cyclomatic })
	s.TopCognitive = top(func(i int) int { return r.Functions[i].Cognitive })
	return s
}

func run(t *testing.T, dir string, env []string, name string, args ...string) {
	t.Helper()
	cmd := exec.Command(name, args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), env...)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%s %s: %v\n%s", name, strings.Join(args, " "), err, out)
	}
}

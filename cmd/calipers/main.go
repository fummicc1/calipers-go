// Command calipers measures the complexity, cohesion, and coupling of Go code.
package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/fummicc1/calipers-go/internal/analysis"
	"github.com/fummicc1/calipers-go/internal/cohesion"
	"github.com/fummicc1/calipers-go/internal/config"
	"github.com/fummicc1/calipers-go/internal/load"
	"github.com/fummicc1/calipers-go/internal/report"
)

const (
	exitOK         = 0
	exitViolations = 1
	exitError      = 2

	programName    = "calipers"
	defaultPattern = "./..."

	formatTable = "table"
	formatJSON  = "json"

	areaComplexity = "complexity"
	areaCohesion   = "cohesion"
	areaCoupling   = "coupling"

	flagMaxCyclomatic  = "max-cyclomatic"
	flagMaxCognitive   = "max-cognitive"
	flagMaxLCOM4       = "max-lcom4"
	flagMaxCBO         = "max-cbo"
	flagMaxInstability = "max-instability"
	flagMaxDistance    = "max-distance"
	flagConfig         = "config"
)

var allAreas = strings.Join([]string{areaComplexity, areaCohesion, areaCoupling}, ",")

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

type options struct {
	patterns   []string
	format     string
	areas      report.Areas
	sortBy     report.Metric
	top        int
	tests      bool
	configPath string
	thresholds config.Thresholds
}

func run(args []string, stdout, stderr io.Writer) int {
	opts, err := parseArgs(args, stderr)
	if errors.Is(err, flag.ErrHelp) {
		return exitOK
	}
	if err != nil {
		fmt.Fprintf(stderr, "%s: %v\n", programName, err)
		return exitError
	}

	violations, err := measure(opts, stdout)
	if err != nil {
		fmt.Fprintf(stderr, "%s: %v\n", programName, err)
		return exitError
	}
	if violations > 0 {
		return exitViolations
	}
	return exitOK
}

// measure runs the analysis, prints the result, and returns the number of
// violations.
func measure(opts options, stdout io.Writer) (int, error) {
	file, err := readConfig(opts.configPath)
	if err != nil {
		return 0, err
	}
	cfg := config.Resolve(file, opts.thresholds)

	set, err := load.Load(load.Options{Patterns: opts.patterns, Tests: opts.tests})
	if err != nil {
		return 0, err
	}
	result := analysis.Run(set, opts.areas, cohesion.Options{NoEdgeTypes: cfg.NoEdgeTypes, MinComponentMethods: cfg.MinComponentMethods})
	violations := report.Check(result, cfg.Thresholds)
	if opts.sortBy != "" {
		if err := report.Sort(&result, opts.sortBy, opts.top); err != nil {
			return 0, err
		}
	}

	write := report.WriteTable
	if opts.format == formatJSON {
		write = report.WriteJSON
	}
	if err := write(stdout, result, violations, cfg.Thresholds); err != nil {
		return 0, fmt.Errorf("write output: %w", err)
	}
	return len(violations), nil
}

// readConfig reads the file at path. Without a path it reads calipers.json
// from the working directory when that file exists.
func readConfig(path string) (config.File, error) {
	if path != "" {
		return config.ReadFile(path)
	}
	if _, err := os.Stat(config.DefaultFileName); err != nil {
		return config.File{}, nil
	}
	return config.ReadFile(config.DefaultFileName)
}

func parseArgs(args []string, stderr io.Writer) (options, error) {
	flags := flag.NewFlagSet(programName, flag.ContinueOnError)
	flags.SetOutput(stderr)
	flags.Usage = func() {
		fmt.Fprintf(stderr, "Usage: %s [flags] [packages]\n\nFlags:\n", programName)
		flags.PrintDefaults()
	}

	var (
		opts    options
		metrics string
		sortBy  string
		limits  struct {
			cyclomatic, cognitive, lcom4, cbo int
			instability, distance             float64
		}
	)
	flags.StringVar(&opts.format, "format", formatTable, "output format: table or json")
	flags.StringVar(&metrics, "metrics", allAreas, "comma-separated areas to measure")
	flags.StringVar(&sortBy, "sort", "", "metric to sort by, highest first: "+metricNames())
	flags.IntVar(&opts.top, "top", 0, "keep only the first N entries of the sorted list (requires -sort)")
	flags.BoolVar(&opts.tests, "tests", false, "include _test.go files")
	flags.StringVar(&opts.configPath, flagConfig, "", "configuration file (default: "+config.DefaultFileName+" in the working directory, if present)")
	flags.IntVar(&limits.cyclomatic, flagMaxCyclomatic, config.DefaultMaxCyclomatic, "threshold for cyclomatic complexity")
	flags.IntVar(&limits.cognitive, flagMaxCognitive, config.DefaultMaxCognitive, "threshold for cognitive complexity")
	flags.IntVar(&limits.lcom4, flagMaxLCOM4, config.DefaultMaxLCOM4, "threshold for LCOM4")
	flags.IntVar(&limits.cbo, flagMaxCBO, 0, "threshold for CBO (not checked by default)")
	flags.Float64Var(&limits.instability, flagMaxInstability, 0, "threshold for instability (not checked by default)")
	flags.Float64Var(&limits.distance, flagMaxDistance, 0, "threshold for the distance from the main sequence (not checked by default)")

	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return options{}, err
		}
		return options{}, errors.New("invalid arguments")
	}

	flags.Visit(func(f *flag.Flag) {
		switch f.Name {
		case flagMaxCyclomatic:
			opts.thresholds.Cyclomatic = &limits.cyclomatic
		case flagMaxCognitive:
			opts.thresholds.Cognitive = &limits.cognitive
		case flagMaxLCOM4:
			opts.thresholds.LCOM4 = &limits.lcom4
		case flagMaxCBO:
			opts.thresholds.CBO = &limits.cbo
		case flagMaxInstability:
			opts.thresholds.Instability = &limits.instability
		case flagMaxDistance:
			opts.thresholds.Distance = &limits.distance
		}
	})
	if err := opts.thresholds.Validate(); err != nil {
		return options{}, err
	}

	if opts.format != formatTable && opts.format != formatJSON {
		return options{}, fmt.Errorf("unknown format %q: use %s or %s", opts.format, formatTable, formatJSON)
	}
	areas, err := parseAreas(metrics)
	if err != nil {
		return options{}, err
	}
	opts.areas = areas

	if sortBy != "" {
		metric, err := parseMetric(sortBy)
		if err != nil {
			return options{}, err
		}
		opts.sortBy = metric
	}
	if opts.top < 0 {
		return options{}, fmt.Errorf("-top is negative: %d", opts.top)
	}
	if opts.top > 0 && opts.sortBy == "" {
		return options{}, errors.New("-top requires -sort")
	}

	opts.patterns = flags.Args()
	if len(opts.patterns) == 0 {
		opts.patterns = []string{defaultPattern}
	}
	return opts, nil
}

func parseAreas(list string) (report.Areas, error) {
	var areas report.Areas
	for _, name := range strings.Split(list, ",") {
		switch strings.TrimSpace(name) {
		case areaComplexity:
			areas.Complexity = true
		case areaCohesion:
			areas.Cohesion = true
		case areaCoupling:
			areas.Coupling = true
		default:
			return report.Areas{}, fmt.Errorf("unknown area %q in -metrics: use %s", name, allAreas)
		}
	}
	return areas, nil
}

func parseMetric(name string) (report.Metric, error) {
	for _, metric := range report.Metrics {
		if string(metric) == name {
			return metric, nil
		}
	}
	return "", fmt.Errorf("unknown metric %q in -sort: use %s", name, metricNames())
}

func metricNames() string {
	names := make([]string, len(report.Metrics))
	for i, metric := range report.Metrics {
		names[i] = string(metric)
	}
	return strings.Join(names, ", ")
}

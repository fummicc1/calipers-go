// Package report checks measurements against thresholds and prints them as
// a table or as JSON.
package report

import (
	"fmt"
	"sort"

	"github.com/fummicc1/calipers-go/internal/cohesion"
	"github.com/fummicc1/calipers-go/internal/complexity"
	"github.com/fummicc1/calipers-go/internal/config"
	"github.com/fummicc1/calipers-go/internal/coupling"
	"github.com/fummicc1/calipers-go/internal/load"
)

// Metric names a value that has a threshold and can be sorted by.
type Metric string

const (
	MetricCyclomatic  Metric = "cyclomatic"
	MetricCognitive   Metric = "cognitive"
	MetricLCOM4       Metric = "lcom4"
	MetricCBO         Metric = "cbo"
	MetricInstability Metric = "instability"
	MetricDistance    Metric = "distance"
)

// Metrics lists every metric in display order.
var Metrics = []Metric{MetricCyclomatic, MetricCognitive, MetricLCOM4, MetricCBO, MetricInstability, MetricDistance}

// missingValue sorts an entry without a value after every entry with one.
const missingValue = -1.0

// Areas records which groups of metrics were measured.
type Areas struct {
	Complexity bool
	Cohesion   bool
	Coupling   bool
}

// TypeEntry joins the cohesion and the coupling of one type. Either part is
// nil when it was not measured for the type.
type TypeEntry struct {
	Name     string
	Package  string
	Pos      load.Position
	Cohesion *cohesion.Type
	Coupling *coupling.Type
}

// Result holds the measurements of a run.
type Result struct {
	Areas     Areas
	Functions []complexity.Function
	Types     []TypeEntry
	Packages  []coupling.Package
}

// Violation is a value that exceeds its threshold.
type Violation struct {
	Metric Metric
	// Target is "import/path.Name" for a function or type and the import
	// path for a package.
	Target string
	// Pos is nil for a package.
	Pos       *load.Position
	Value     float64
	Threshold float64
}

// MergeTypes joins the two measurements of each type. The order follows
// couplingTypes, then any type that only cohesionTypes contains.
func MergeTypes(cohesionTypes []cohesion.Type, couplingTypes []coupling.Type) []TypeEntry {
	type key struct{ pkg, name string }
	index := make(map[key]int)
	entries := make([]TypeEntry, 0, max(len(cohesionTypes), len(couplingTypes)))
	for i := range couplingTypes {
		t := &couplingTypes[i]
		index[key{t.Package, t.Name}] = len(entries)
		entries = append(entries, TypeEntry{Name: t.Name, Package: t.Package, Pos: t.Pos, Coupling: t})
	}
	for i := range cohesionTypes {
		t := &cohesionTypes[i]
		if at, ok := index[key{t.Package, t.Name}]; ok {
			entries[at].Cohesion = t
			continue
		}
		entries = append(entries, TypeEntry{Name: t.Name, Package: t.Package, Pos: t.Pos, Cohesion: t})
	}
	return entries
}

func functionValue(fn complexity.Function, metric Metric) (float64, bool) {
	switch metric {
	case MetricCyclomatic:
		return float64(fn.Cyclomatic), true
	case MetricCognitive:
		return float64(fn.Cognitive), true
	}
	return 0, false
}

func typeValue(entry TypeEntry, metric Metric) (float64, bool) {
	switch metric {
	case MetricLCOM4:
		if entry.Cohesion != nil && entry.Cohesion.Measured {
			return float64(entry.Cohesion.LCOM4), true
		}
	case MetricCBO:
		if entry.Coupling != nil {
			return float64(entry.Coupling.Internal), true
		}
	}
	return 0, false
}

func packageValue(pkg coupling.Package, metric Metric) (float64, bool) {
	switch metric {
	case MetricInstability:
		if pkg.Instability != nil {
			return *pkg.Instability, true
		}
	case MetricDistance:
		if pkg.Distance != nil {
			return *pkg.Distance, true
		}
	}
	return 0, false
}

func threshold(thresholds config.Thresholds, metric Metric) (float64, bool) {
	fromInt := func(v *int) (float64, bool) {
		if v == nil {
			return 0, false
		}
		return float64(*v), true
	}
	fromFloat := func(v *float64) (float64, bool) {
		if v == nil {
			return 0, false
		}
		return *v, true
	}
	switch metric {
	case MetricCyclomatic:
		return fromInt(thresholds.Cyclomatic)
	case MetricCognitive:
		return fromInt(thresholds.Cognitive)
	case MetricLCOM4:
		return fromInt(thresholds.LCOM4)
	case MetricCBO:
		return fromInt(thresholds.CBO)
	case MetricInstability:
		return fromFloat(thresholds.Instability)
	case MetricDistance:
		return fromFloat(thresholds.Distance)
	}
	return 0, false
}

// exceeds reports whether a value is a violation. A missing value and a
// missing threshold never are, and neither is a value equal to the threshold.
func exceeds(value float64, hasValue bool, thresholds config.Thresholds, metric Metric) (float64, bool) {
	limit, hasLimit := threshold(thresholds, metric)
	if !hasValue || !hasLimit || value <= limit {
		return 0, false
	}
	return limit, true
}

// typeExceeds is exceeds for a type. LCOM4 is a violation only when the type
// is splittable, so that a single unrelated method does not report a type.
func typeExceeds(entry TypeEntry, thresholds config.Thresholds, metric Metric) (value, limit float64, violated bool) {
	value, ok := typeValue(entry, metric)
	limit, violated = exceeds(value, ok, thresholds, metric)
	if metric == MetricLCOM4 && violated && !entry.Cohesion.Splittable {
		return value, 0, false
	}
	return value, limit, violated
}

// Check returns the violations in result, in the order functions, types,
// packages.
func Check(result Result, thresholds config.Thresholds) []Violation {
	violations := []Violation{}
	for _, fn := range result.Functions {
		for _, metric := range []Metric{MetricCyclomatic, MetricCognitive} {
			value, ok := functionValue(fn, metric)
			if limit, violated := exceeds(value, ok, thresholds, metric); violated {
				pos := fn.Pos
				violations = append(violations, Violation{Metric: metric, Target: fn.Package + "." + fn.Name, Pos: &pos, Value: value, Threshold: limit})
			}
		}
	}
	for _, entry := range result.Types {
		for _, metric := range []Metric{MetricLCOM4, MetricCBO} {
			if value, limit, violated := typeExceeds(entry, thresholds, metric); violated {
				pos := entry.Pos
				violations = append(violations, Violation{Metric: metric, Target: entry.Package + "." + entry.Name, Pos: &pos, Value: value, Threshold: limit})
			}
		}
	}
	for _, pkg := range result.Packages {
		for _, metric := range []Metric{MetricInstability, MetricDistance} {
			value, ok := packageValue(pkg, metric)
			if limit, violated := exceeds(value, ok, thresholds, metric); violated {
				violations = append(violations, Violation{Metric: metric, Target: pkg.Path, Value: value, Threshold: limit})
			}
		}
	}
	return violations
}

// Sort orders the entries that carry metric from the highest value to the
// lowest, with entries that have no value last. A positive top keeps only
// the first top entries of that list. The other lists are left unchanged.
func Sort(result *Result, metric Metric, top int) error {
	switch metric {
	case MetricCyclomatic, MetricCognitive:
		sortDescending(result.Functions, func(fn complexity.Function) (float64, bool) { return functionValue(fn, metric) })
		result.Functions = limit(result.Functions, top)
	case MetricLCOM4, MetricCBO:
		sortDescending(result.Types, func(entry TypeEntry) (float64, bool) { return typeValue(entry, metric) })
		result.Types = limit(result.Types, top)
	case MetricInstability, MetricDistance:
		sortDescending(result.Packages, func(pkg coupling.Package) (float64, bool) { return packageValue(pkg, metric) })
		result.Packages = limit(result.Packages, top)
	default:
		return fmt.Errorf("unknown metric %q", metric)
	}
	return nil
}

func sortDescending[T any](entries []T, value func(T) (float64, bool)) {
	key := func(entry T) float64 {
		if v, ok := value(entry); ok {
			return v
		}
		return missingValue
	}
	sort.SliceStable(entries, func(i, j int) bool { return key(entries[i]) > key(entries[j]) })
}

func limit[T any](entries []T, top int) []T {
	if top > 0 && len(entries) > top {
		return entries[:top]
	}
	return entries
}

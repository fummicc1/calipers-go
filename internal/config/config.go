// Package config holds the thresholds and options of a run and merges them
// from flags, a configuration file, and defaults.
package config

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
)

// DefaultFileName is the configuration file that is read from the working
// directory when no path is given.
const DefaultFileName = "calipers.json"

// Default thresholds. Cyclomatic complexity uses the limit McCabe proposed,
// and cognitive complexity uses the SonarSource default. CBO, instability,
// and distance have no default because no reference value is widely used.
const (
	DefaultMaxCyclomatic = 10
	DefaultMaxCognitive  = 15
	DefaultMaxLCOM4      = 1
)

// DefaultMinComponentMethods keeps a type from being reported for LCOM4 when
// every component but one is a single method. In the Go standard library
// such a method is almost always tied to the rest of the type through code
// that the method graph does not see, such as another type in the package.
const DefaultMinComponentMethods = 2

// DefaultNoEdgeTypes returns the types whose fields do not connect methods
// in the cohesion graph.
func DefaultNoEdgeTypes() []string {
	return []string{"sync.Mutex", "sync.RWMutex"}
}

// Thresholds are the largest allowed values. A nil threshold is not checked.
type Thresholds struct {
	Cyclomatic  *int     `json:"cyclomatic"`
	Cognitive   *int     `json:"cognitive"`
	LCOM4       *int     `json:"lcom4"`
	CBO         *int     `json:"cbo"`
	Instability *float64 `json:"instability"`
	Distance    *float64 `json:"distance"`
}

// Validate reports a negative threshold.
func (t Thresholds) Validate() error {
	var errs []error
	checkInt := func(name string, v *int) {
		if v != nil && *v < 0 {
			errs = append(errs, fmt.Errorf("threshold %s is negative: %d", name, *v))
		}
	}
	checkFloat := func(name string, v *float64) {
		if v != nil && *v < 0 {
			errs = append(errs, fmt.Errorf("threshold %s is negative: %g", name, *v))
		}
	}
	checkInt("cyclomatic", t.Cyclomatic)
	checkInt("cognitive", t.Cognitive)
	checkInt("lcom4", t.LCOM4)
	checkInt("cbo", t.CBO)
	checkFloat("instability", t.Instability)
	checkFloat("distance", t.Distance)
	return errors.Join(errs...)
}

// File is the content of a configuration file.
type File struct {
	Thresholds Thresholds `json:"thresholds"`
	Cohesion   struct {
		// NoEdgeTypes replaces the default list when present. An empty list
		// makes every field create edges.
		NoEdgeTypes *[]string `json:"noEdgeTypes"`
		// MinComponentMethods replaces DefaultMinComponentMethods. A value
		// of 1 reports every type whose LCOM4 exceeds the threshold.
		MinComponentMethods *int `json:"minComponentMethods"`
	} `json:"cohesion"`
}

// Config is the resolved configuration of a run.
type Config struct {
	Thresholds          Thresholds
	NoEdgeTypes         []string
	MinComponentMethods int
}

// Default returns the configuration used when nothing is specified.
func Default() Config {
	return Resolve(File{}, Thresholds{})
}

// ReadFile reads a configuration file. It rejects invalid JSON, unknown
// keys, and negative thresholds.
func ReadFile(path string) (File, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return File{}, fmt.Errorf("read configuration: %w", err)
	}
	var file File
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&file); err != nil {
		return File{}, fmt.Errorf("parse %s: %w", path, err)
	}
	if _, err := decoder.Token(); err != io.EOF {
		return File{}, fmt.Errorf("parse %s: unexpected content after the configuration object", path)
	}
	if err := file.Thresholds.Validate(); err != nil {
		return File{}, fmt.Errorf("%s: %w", path, err)
	}
	if n := file.Cohesion.MinComponentMethods; n != nil && *n < 1 {
		return File{}, fmt.Errorf("%s: cohesion.minComponentMethods is less than 1: %d", path, *n)
	}
	return file, nil
}

// Resolve merges the sources. A flag takes precedence over the file, and the
// file takes precedence over the default.
func Resolve(file File, flags Thresholds) Config {
	defaultCyclomatic, defaultCognitive, defaultLCOM4 := DefaultMaxCyclomatic, DefaultMaxCognitive, DefaultMaxLCOM4
	cfg := Config{
		Thresholds: Thresholds{
			Cyclomatic:  first(flags.Cyclomatic, file.Thresholds.Cyclomatic, &defaultCyclomatic),
			Cognitive:   first(flags.Cognitive, file.Thresholds.Cognitive, &defaultCognitive),
			LCOM4:       first(flags.LCOM4, file.Thresholds.LCOM4, &defaultLCOM4),
			CBO:         first(flags.CBO, file.Thresholds.CBO),
			Instability: first(flags.Instability, file.Thresholds.Instability),
			Distance:    first(flags.Distance, file.Thresholds.Distance),
		},
		NoEdgeTypes:         DefaultNoEdgeTypes(),
		MinComponentMethods: DefaultMinComponentMethods,
	}
	if file.Cohesion.MinComponentMethods != nil {
		cfg.MinComponentMethods = *file.Cohesion.MinComponentMethods
	}
	if file.Cohesion.NoEdgeTypes != nil {
		cfg.NoEdgeTypes = *file.Cohesion.NoEdgeTypes
	}
	return cfg
}

func first[T any](candidates ...*T) *T {
	for _, candidate := range candidates {
		if candidate != nil {
			return candidate
		}
	}
	return nil
}

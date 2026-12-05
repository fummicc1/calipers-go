package report

import (
	"encoding/json"
	"io"

	"github.com/fummicc1/calipers-go/internal/complexity"
	"github.com/fummicc1/calipers-go/internal/config"
	"github.com/fummicc1/calipers-go/internal/coupling"
)

// FormatVersion identifies the JSON format. It changes whenever the format
// changes incompatibly.
const FormatVersion = 1

const jsonIndent = "  "

type jsonReport struct {
	Version    int             `json:"version"`
	Functions  *[]jsonFunction `json:"functions,omitempty"`
	Types      *[]jsonType     `json:"types,omitempty"`
	Packages   *[]jsonPackage  `json:"packages,omitempty"`
	Violations []jsonViolation `json:"violations"`
}

type jsonFunction struct {
	Name       string          `json:"name"`
	Package    string          `json:"package"`
	Pos        string          `json:"pos"`
	Cyclomatic int             `json:"cyclomatic"`
	Cognitive  int             `json:"cognitive"`
	Increments *jsonIncrements `json:"increments,omitempty"`
}

type jsonIncrements struct {
	Cyclomatic []jsonIncrement `json:"cyclomatic,omitempty"`
	Cognitive  []jsonIncrement `json:"cognitive,omitempty"`
}

type jsonIncrement struct {
	Kind    string `json:"kind"`
	Pos     string `json:"pos"`
	Value   int    `json:"value"`
	Nesting int    `json:"nesting,omitempty"`
}

// cohesiveLCOM4 is the LCOM4 of a type whose methods form one component.
const cohesiveLCOM4 = 1

type jsonType struct {
	Name         string          `json:"name"`
	Package      string          `json:"package"`
	Pos          string          `json:"pos"`
	LCOM4        *int            `json:"lcom4,omitempty"`
	Splittable   *bool           `json:"splittable,omitempty"`
	Components   []jsonComponent `json:"components,omitempty"`
	SharedFields []string        `json:"sharedFields,omitempty"`
	Excluded     []jsonExcluded  `json:"excluded,omitempty"`
	CBO          *jsonCBO        `json:"cbo,omitempty"`
}

type jsonComponent struct {
	Methods []jsonMethod `json:"methods"`
	Fields  []string     `json:"fields"`
}

type jsonMethod struct {
	Name string `json:"name"`
	Pos  string `json:"pos"`
}

type jsonExcluded struct {
	Method string `json:"method"`
	Pos    string `json:"pos"`
	Reason string `json:"reason"`
}

type jsonCBO struct {
	Internal     int              `json:"internal"`
	External     int              `json:"external"`
	Dependencies []jsonDependency `json:"dependencies,omitempty"`
}

type jsonDependency struct {
	Type     string   `json:"type"`
	Internal bool     `json:"internal"`
	Places   []string `json:"places"`
}

type jsonPackage struct {
	Path         string            `json:"path"`
	Ca           int               `json:"ca"`
	Ce           jsonEfferent      `json:"ce"`
	Instability  *float64          `json:"instability"`
	Abstractness *float64          `json:"abstractness"`
	Distance     *float64          `json:"distance"`
	Dependents   []string          `json:"dependents,omitempty"`
	Dependencies *jsonDependencies `json:"dependencies,omitempty"`
}

type jsonEfferent struct {
	Internal int `json:"internal"`
	External int `json:"external"`
}

type jsonDependencies struct {
	Internal []string `json:"internal"`
	External []string `json:"external"`
}

type jsonViolation struct {
	Metric    Metric  `json:"metric"`
	Target    string  `json:"target"`
	Pos       string  `json:"pos,omitempty"`
	Value     float64 `json:"value"`
	Threshold float64 `json:"threshold"`
}

// WriteJSON prints result and violations as JSON. A fix plan is attached to
// an entry only for the metrics on which that entry exceeds thresholds.
func WriteJSON(w io.Writer, result Result, violations []Violation, thresholds config.Thresholds) error {
	out := jsonReport{Version: FormatVersion, Violations: make([]jsonViolation, 0, len(violations))}
	if result.Areas.Complexity {
		functions := make([]jsonFunction, 0, len(result.Functions))
		for _, fn := range result.Functions {
			functions = append(functions, functionJSON(fn, thresholds))
		}
		out.Functions = &functions
	}
	if result.Areas.Cohesion || result.Areas.Coupling {
		types := make([]jsonType, 0, len(result.Types))
		for _, entry := range result.Types {
			types = append(types, typeJSON(entry, thresholds))
		}
		out.Types = &types
	}
	if result.Areas.Coupling {
		packages := make([]jsonPackage, 0, len(result.Packages))
		for _, pkg := range result.Packages {
			packages = append(packages, packageJSON(pkg, thresholds))
		}
		out.Packages = &packages
	}
	for _, v := range violations {
		entry := jsonViolation{Metric: v.Metric, Target: v.Target, Value: v.Value, Threshold: v.Threshold}
		if v.Pos != nil {
			entry.Pos = v.Pos.String()
		}
		out.Violations = append(out.Violations, entry)
	}

	encoder := json.NewEncoder(w)
	encoder.SetIndent("", jsonIndent)
	encoder.SetEscapeHTML(false)
	return encoder.Encode(out)
}

func violates(value float64, hasValue bool, thresholds config.Thresholds, metric Metric) bool {
	_, violated := exceeds(value, hasValue, thresholds, metric)
	return violated
}

func functionJSON(fn complexity.Function, thresholds config.Thresholds) jsonFunction {
	out := jsonFunction{Name: fn.Name, Package: fn.Package, Pos: fn.Pos.String(), Cyclomatic: fn.Cyclomatic, Cognitive: fn.Cognitive}
	var increments jsonIncrements
	if violates(float64(fn.Cyclomatic), true, thresholds, MetricCyclomatic) {
		increments.Cyclomatic = incrementsJSON(fn.CyclomaticIncrements)
	}
	if violates(float64(fn.Cognitive), true, thresholds, MetricCognitive) {
		increments.Cognitive = incrementsJSON(fn.CognitiveIncrements)
	}
	if increments.Cyclomatic != nil || increments.Cognitive != nil {
		out.Increments = &increments
	}
	return out
}

func incrementsJSON(increments []complexity.Increment) []jsonIncrement {
	out := make([]jsonIncrement, 0, len(increments))
	for _, inc := range increments {
		out = append(out, jsonIncrement{Kind: inc.Kind, Pos: inc.Pos.String(), Value: inc.Value, Nesting: inc.Nesting})
	}
	return out
}

func typeJSON(entry TypeEntry, thresholds config.Thresholds) jsonType {
	out := jsonType{Name: entry.Name, Package: entry.Package, Pos: entry.Pos.String()}
	if c := entry.Cohesion; c != nil {
		for _, e := range c.Excluded {
			out.Excluded = append(out.Excluded, jsonExcluded{Method: e.Method.Name, Pos: e.Method.Pos.String(), Reason: e.Reason})
		}
		if c.Measured {
			lcom4 := c.LCOM4
			out.LCOM4 = &lcom4
			if c.LCOM4 > cohesiveLCOM4 {
				splittable := c.Splittable
				out.Splittable = &splittable
			}
		}
		if _, _, violated := typeExceeds(entry, thresholds, MetricLCOM4); violated {
			out.SharedFields = c.SharedFields
			for _, component := range c.Components {
				item := jsonComponent{Methods: make([]jsonMethod, 0, len(component.Methods)), Fields: component.Fields}
				if item.Fields == nil {
					item.Fields = []string{}
				}
				for _, m := range component.Methods {
					item.Methods = append(item.Methods, jsonMethod{Name: m.Name, Pos: m.Pos.String()})
				}
				out.Components = append(out.Components, item)
			}
		}
	}
	if c := entry.Coupling; c != nil {
		cbo := jsonCBO{Internal: c.Internal, External: c.External}
		if violates(float64(c.Internal), true, thresholds, MetricCBO) {
			for _, d := range c.Dependencies {
				cbo.Dependencies = append(cbo.Dependencies, jsonDependency{Type: d.Type, Internal: d.Internal, Places: d.Places})
			}
		}
		out.CBO = &cbo
	}
	return out
}

func packageJSON(pkg coupling.Package, thresholds config.Thresholds) jsonPackage {
	out := jsonPackage{
		Path:         pkg.Path,
		Ca:           pkg.Afferent,
		Ce:           jsonEfferent{Internal: pkg.EfferentInternal, External: pkg.EfferentExternal},
		Instability:  pkg.Instability,
		Abstractness: pkg.Abstractness,
		Distance:     pkg.Distance,
	}
	instability, hasInstability := packageValue(pkg, MetricInstability)
	distance, hasDistance := packageValue(pkg, MetricDistance)
	if violates(instability, hasInstability, thresholds, MetricInstability) || violates(distance, hasDistance, thresholds, MetricDistance) {
		out.Dependents = pkg.Dependents
		out.Dependencies = &jsonDependencies{
			Internal: emptyIfNil(pkg.InternalDependencies),
			External: emptyIfNil(pkg.ExternalDependencies),
		}
	}
	return out
}

func emptyIfNil(values []string) []string {
	if values == nil {
		return []string{}
	}
	return values
}

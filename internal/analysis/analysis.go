// Package analysis runs the measurements over a set of loaded packages.
package analysis

import (
	"sync"

	"github.com/fummicc1/calipers-go/internal/cohesion"
	"github.com/fummicc1/calipers-go/internal/complexity"
	"github.com/fummicc1/calipers-go/internal/coupling"
	"github.com/fummicc1/calipers-go/internal/load"
	"github.com/fummicc1/calipers-go/internal/report"
)

// Run measures the requested areas. Packages are measured concurrently, and
// the results keep the order of set.Packages so that the output does not
// depend on scheduling.
func Run(set *load.Set, areas report.Areas, cohesionOptions cohesion.Options) report.Result {
	type perPackage struct {
		functions     []complexity.Function
		cohesionTypes []cohesion.Type
		couplingTypes []coupling.Type
	}
	measured := make([]perPackage, len(set.Packages))

	var wg sync.WaitGroup
	for i, pkg := range set.Packages {
		wg.Go(func() {
			if areas.Complexity {
				measured[i].functions = complexity.Analyze(pkg)
			}
			if areas.Cohesion {
				measured[i].cohesionTypes = cohesion.Analyze(pkg, cohesionOptions)
			}
			if areas.Coupling {
				measured[i].couplingTypes = coupling.Types(pkg, set.Internal)
			}
		})
	}
	wg.Wait()

	result := report.Result{Areas: areas}
	var cohesionTypes []cohesion.Type
	var couplingTypes []coupling.Type
	for _, m := range measured {
		result.Functions = append(result.Functions, m.functions...)
		cohesionTypes = append(cohesionTypes, m.cohesionTypes...)
		couplingTypes = append(couplingTypes, m.couplingTypes...)
	}
	result.Types = report.MergeTypes(cohesionTypes, couplingTypes)
	if areas.Coupling {
		result.Packages = coupling.Packages(set)
	}
	return result
}

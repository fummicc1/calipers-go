// Package coupling measures how packages and types depend on one another.
package coupling

import (
	"go/types"
	"math"
	"sort"
	"strconv"

	"github.com/fummicc1/calipers-go/internal/load"
)

const (
	cgoImportPath = "C"
	// mainSequenceSum is the value of abstractness plus instability on the
	// main sequence.
	mainSequenceSum = 1.0
)

// Package holds the coupling of one package.
type Package struct {
	Path string

	// Afferent is Ca, the number of analyzed packages that import this one.
	Afferent int
	// EfferentInternal and EfferentExternal are Ce, split by whether the
	// imported package belongs to the analyzed code.
	EfferentInternal int
	EfferentExternal int

	// Instability, Abstractness, and Distance are nil when they cannot be
	// calculated.
	Instability  *float64
	Abstractness *float64
	Distance     *float64

	Dependents           []string
	InternalDependencies []string
	ExternalDependencies []string
}

// Packages measures every package in set.
func Packages(set *load.Set) []Package {
	results := make([]Package, len(set.Packages))
	dependents := make(map[string][]string)
	for i, pkg := range set.Packages {
		result := Package{Path: pkg.Path}
		for _, path := range importPaths(pkg) {
			if set.Internal(path) {
				result.InternalDependencies = append(result.InternalDependencies, path)
			} else {
				result.ExternalDependencies = append(result.ExternalDependencies, path)
			}
			dependents[path] = append(dependents[path], pkg.Path)
		}
		result.EfferentInternal = len(result.InternalDependencies)
		result.EfferentExternal = len(result.ExternalDependencies)
		result.Abstractness = abstractness(pkg)
		results[i] = result
	}

	for i := range results {
		result := &results[i]
		result.Dependents = dependents[result.Path]
		sort.Strings(result.Dependents)
		result.Afferent = len(result.Dependents)
		if total := result.Afferent + result.EfferentInternal; total > 0 {
			instability := float64(result.EfferentInternal) / float64(total)
			result.Instability = &instability
		}
		if result.Abstractness != nil && result.Instability != nil {
			distance := math.Abs(*result.Abstractness + *result.Instability - mainSequenceSum)
			result.Distance = &distance
		}
	}
	return results
}

// importPaths returns the sorted, distinct import paths of the measured files
// of pkg.
func importPaths(pkg *load.Package) []string {
	seen := make(map[string]bool)
	var paths []string
	for _, file := range pkg.Files {
		for _, spec := range file.Imports {
			path, err := strconv.Unquote(spec.Path.Value)
			if err != nil || path == cgoImportPath || path == pkg.Path || seen[path] {
				continue
			}
			seen[path] = true
			paths = append(paths, path)
		}
	}
	sort.Strings(paths)
	return paths
}

// abstractness returns the share of interface types among the named types of
// pkg, or nil when pkg declares no named type.
func abstractness(pkg *load.Package) *float64 {
	named := pkg.NamedTypes()
	if len(named) == 0 {
		return nil
	}
	interfaces := 0
	for _, obj := range named {
		if types.IsInterface(obj.Type()) {
			interfaces++
		}
	}
	ratio := float64(interfaces) / float64(len(named))
	return &ratio
}

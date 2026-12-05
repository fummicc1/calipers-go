package coupling

import (
	"slices"
	"sync"
	"testing"

	"github.com/fummicc1/calipers-go/internal/load"
)

const (
	fixtureDir    = "testdata/src"
	fixtureModule = "example.com/coupling/"
)

var loadFixture = sync.OnceValues(func() (*load.Set, error) {
	return load.Load(load.Options{Dir: fixtureDir, Patterns: []string{"./..."}})
})

func fixtureSet(t *testing.T) *load.Set {
	t.Helper()
	set, err := loadFixture()
	if err != nil {
		t.Fatalf("load fixture: %v", err)
	}
	return set
}

func packageResult(t *testing.T, name string) Package {
	t.Helper()
	for _, pkg := range Packages(fixtureSet(t)) {
		if pkg.Path == fixtureModule+name {
			return pkg
		}
	}
	t.Fatalf("package %s is not in the results", name)
	return Package{}
}

func value(v float64) *float64 { return &v }

func checkOptional(t *testing.T, label string, got, want *float64) {
	t.Helper()
	switch {
	case got == nil && want == nil:
	case got == nil || want == nil:
		t.Errorf("%s = %v, want %v", label, got, want)
	case *got != *want:
		t.Errorf("%s = %v, want %v", label, *got, *want)
	}
}

func TestPackageCoupling(t *testing.T) {
	tests := []struct {
		id               string
		name             string
		afferent         int
		efferentInternal int
		efferentExternal int
		instability      *float64
		abstractness     *float64
		distance         *float64
	}{
		{id: "PK-1", name: "a", afferent: 0, efferentInternal: 2, efferentExternal: 2, instability: value(1)},
		{id: "PK-2 PK-5 PK-7", name: "b", afferent: 1, efferentInternal: 1, instability: value(0.5), abstractness: value(0.25), distance: value(0.25)},
		{id: "PK-3", name: "c", afferent: 2, efferentInternal: 0, instability: value(0), abstractness: value(0), distance: value(1)},
		{id: "PK-4 PK-6", name: "d"},
	}
	for _, tt := range tests {
		t.Run(tt.id, func(t *testing.T) {
			got := packageResult(t, tt.name)
			if got.Afferent != tt.afferent {
				t.Errorf("Ca = %d, want %d", got.Afferent, tt.afferent)
			}
			if got.EfferentInternal != tt.efferentInternal {
				t.Errorf("Ce (internal) = %d, want %d", got.EfferentInternal, tt.efferentInternal)
			}
			if got.EfferentExternal != tt.efferentExternal {
				t.Errorf("Ce (external) = %d, want %d", got.EfferentExternal, tt.efferentExternal)
			}
			checkOptional(t, "I", got.Instability, tt.instability)
			checkOptional(t, "A", got.Abstractness, tt.abstractness)
			checkOptional(t, "D", got.Distance, tt.distance)
		})
	}
}

func TestPackageFixPlan(t *testing.T) {
	c := packageResult(t, "c")
	if want := []string{fixtureModule + "a", fixtureModule + "b"}; !slices.Equal(c.Dependents, want) {
		t.Errorf("PK-8: dependents of c = %v, want %v", c.Dependents, want)
	}
	a := packageResult(t, "a")
	if want := []string{fixtureModule + "b", fixtureModule + "c"}; !slices.Equal(a.InternalDependencies, want) {
		t.Errorf("internal dependencies of a = %v, want %v", a.InternalDependencies, want)
	}
	if want := []string{"fmt", "os"}; !slices.Equal(a.ExternalDependencies, want) {
		t.Errorf("external dependencies of a = %v, want %v", a.ExternalDependencies, want)
	}
}

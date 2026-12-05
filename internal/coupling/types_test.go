package coupling

import (
	"slices"
	"testing"
)

const cboPackage = fixtureModule + "cbo"

func typeResult(t *testing.T, name string) Type {
	t.Helper()
	set := fixtureSet(t)
	for _, pkg := range set.Packages {
		if pkg.Path != cboPackage {
			continue
		}
		for _, typ := range Types(pkg, set.Internal) {
			if typ.Name == name {
				return typ
			}
		}
	}
	t.Fatalf("type %s is not in the results", name)
	return Type{}
}

func TestCBO(t *testing.T) {
	tests := []struct {
		id       string
		name     string
		internal int
		external int
	}{
		{id: "CB-1", name: "cb1", internal: 1},
		{id: "CB-2", name: "cb2", internal: 2},
		{id: "CB-3", name: "cb3", internal: 1},
		{id: "CB-4", name: "cb4", internal: 1},
		{id: "CB-5", name: "cb5", internal: 1},
		{id: "CB-6", name: "cb6", internal: 0},
		{id: "CB-7", name: "cb7", internal: 0},
		{id: "CB-8", name: "cb8", internal: 1, external: 1},
		{id: "CB-9", name: "cb9", internal: 2},
	}
	for _, tt := range tests {
		t.Run(tt.id, func(t *testing.T) {
			got := typeResult(t, tt.name)
			if got.Internal != tt.internal || got.External != tt.external {
				t.Errorf("CBO of %s = %d internal, %d external; want %d and %d (dependencies %+v)",
					tt.name, got.Internal, got.External, tt.internal, tt.external, got.Dependencies)
			}
		})
	}
}

func TestTypeFixPlan(t *testing.T) {
	tests := []struct {
		id   string
		name string
		want []Dependency
	}{
		{
			id:   "CB-4",
			name: "cb4",
			want: []Dependency{{Type: cboPackage + ".Dep", Internal: true, Places: []string{PlaceField, PlaceSignature, PlaceBody}}},
		},
		{
			id:   "CB-8",
			name: "cb8",
			want: []Dependency{
				{Type: "bytes.Buffer", Internal: false, Places: []string{PlaceField}},
				{Type: cboPackage + ".Dep", Internal: true, Places: []string{PlaceField}},
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.id, func(t *testing.T) {
			got := typeResult(t, tt.name).Dependencies
			if len(got) != len(tt.want) {
				t.Fatalf("dependencies = %+v, want %+v", got, tt.want)
			}
			for i, dependency := range got {
				want := tt.want[i]
				if dependency.Type != want.Type || dependency.Internal != want.Internal || !slices.Equal(dependency.Places, want.Places) {
					t.Errorf("dependency %d = %+v, want %+v", i, dependency, want)
				}
			}
		})
	}
}

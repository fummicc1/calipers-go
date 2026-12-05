package cohesion

import (
	"slices"
	"sync"
	"testing"

	"github.com/fummicc1/calipers-go/internal/load"
)

const (
	fixtureDir  = "testdata/src"
	loggerType  = "example.com/cohesion.logger"
	mutexType   = "sync.Mutex"
	rwMutexType = "sync.RWMutex"
)

const minComponentMethods = 2

var defaultOptions = Options{NoEdgeTypes: []string{mutexType, rwMutexType}, MinComponentMethods: minComponentMethods}

var loadFixture = sync.OnceValues(func() (*load.Set, error) {
	return load.Load(load.Options{Dir: fixtureDir, Patterns: []string{"./..."}})
})

func analyze(t *testing.T, opts Options) map[string]Type {
	t.Helper()
	set, err := loadFixture()
	if err != nil {
		t.Fatalf("load fixture: %v", err)
	}
	types := make(map[string]Type)
	for _, pkg := range set.Packages {
		for _, typ := range Analyze(pkg, opts) {
			types[typ.Name] = typ
		}
	}
	return types
}

func methodNames(methods []Method) []string {
	names := make([]string, len(methods))
	for i, m := range methods {
		names[i] = m.Name
	}
	return names
}

func TestLCOM4(t *testing.T) {
	types := analyze(t, defaultOptions)
	tests := []struct {
		id   string
		name string
		want int
	}{
		{id: "CO-1", name: "co1", want: 1},
		{id: "CO-2", name: "co2", want: 2},
		{id: "CO-3", name: "co3", want: 1},
		{id: "CO-4", name: "co4", want: 1},
		{id: "CO-5", name: "co5", want: 1},
		{id: "CO-6", name: "co6", want: 1},
		{id: "CO-7", name: "co7", want: 1},
		{id: "CO-8", name: "co8", want: 1},
		{id: "CO-12", name: "co12", want: 2},
		{id: "CO-14 default", name: "co14", want: 1},
		{id: "CO-15", name: "co15", want: 2},
		{id: "CO-16", name: "co16", want: 1},
		{id: "CO-17", name: "co17", want: 1},
		{id: "CO-19", name: "co19", want: 1},
		{id: "CO-20", name: "co20", want: 1},
		{id: "CO-21", name: "co21", want: 1},
		{id: "CO-22", name: "co22", want: 1},
		{id: "CO-23", name: "co23", want: 1},
		{id: "CO-24", name: "co24", want: 1},
		{id: "CO-25", name: "co25", want: 1},
		{id: "CO-26", name: "co26", want: 2},
	}
	for _, tt := range tests {
		t.Run(tt.id, func(t *testing.T) {
			typ, ok := types[tt.name]
			if !ok {
				t.Fatalf("%s is not in the results", tt.name)
			}
			if !typ.Measured {
				t.Fatalf("%s is not measured", tt.name)
			}
			if typ.LCOM4 != tt.want {
				t.Errorf("LCOM4 of %s = %d, want %d", tt.name, typ.LCOM4, tt.want)
			}
		})
	}
}

func TestSplittable(t *testing.T) {
	tests := []struct {
		id   string
		name string
		min  int
		want bool
	}{
		{id: "CO-27 two components of two methods", name: "co2", min: minComponentMethods, want: true},
		{id: "CO-28 one extra method", name: "co26", min: minComponentMethods, want: false},
		{id: "CO-29 minimum of one", name: "co26", min: 1, want: true},
		{id: "CO-30 one component", name: "co1", min: 1, want: false},
	}
	for _, tt := range tests {
		t.Run(tt.id, func(t *testing.T) {
			opts := defaultOptions
			opts.MinComponentMethods = tt.min
			if got := analyze(t, opts)[tt.name].Splittable; got != tt.want {
				t.Errorf("Splittable of %s with minimum %d = %v, want %v", tt.name, tt.min, got, tt.want)
			}
		})
	}
}

func TestNotMeasured(t *testing.T) {
	types := analyze(t, defaultOptions)
	tests := []struct {
		id      string
		name    string
		present bool
	}{
		{id: "CO-9", name: "co9", present: true},
		{id: "CO-10", name: "co10", present: false},
		{id: "CO-11", name: "co11", present: true},
		{id: "CO-18", name: "co18", present: false},
	}
	for _, tt := range tests {
		t.Run(tt.id, func(t *testing.T) {
			typ, ok := types[tt.name]
			if ok != tt.present {
				t.Fatalf("presence of %s = %v, want %v", tt.name, ok, tt.present)
			}
			if typ.Measured {
				t.Errorf("%s is measured with LCOM4 %d", tt.name, typ.LCOM4)
			}
		})
	}
}

func TestComponents(t *testing.T) {
	types := analyze(t, defaultOptions)
	tests := []struct {
		id     string
		name   string
		want   []Component
		shared []string
	}{
		{
			id:   "CO-2",
			name: "co2",
			want: []Component{
				{Methods: []Method{{Name: "a1"}, {Name: "a2"}}, Fields: []string{"a"}},
				{Methods: []Method{{Name: "b1"}, {Name: "b2"}}, Fields: []string{"b"}},
			},
		},
		{
			id:   "CO-12",
			name: "co12",
			want: []Component{
				{Methods: []Method{{Name: "a1"}, {Name: "a2"}}, Fields: []string{"a"}},
				{Methods: []Method{{Name: "b1"}, {Name: "b2"}}, Fields: []string{"b"}},
			},
			shared: []string{"mu"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.id, func(t *testing.T) {
			typ := types[tt.name]
			if len(typ.Components) != len(tt.want) {
				t.Fatalf("components = %+v, want %d", typ.Components, len(tt.want))
			}
			for i, component := range typ.Components {
				if got, want := methodNames(component.Methods), methodNames(tt.want[i].Methods); !slices.Equal(got, want) {
					t.Errorf("methods of component %d = %v, want %v", i, got, want)
				}
				if !slices.Equal(component.Fields, tt.want[i].Fields) {
					t.Errorf("fields of component %d = %v, want %v", i, component.Fields, tt.want[i].Fields)
				}
				for _, m := range component.Methods {
					if m.Pos.File != "types.go" || m.Pos.Line == 0 {
						t.Errorf("position of %s = %v", m.Name, m.Pos)
					}
				}
			}
			if !slices.Equal(typ.SharedFields, tt.shared) {
				t.Errorf("shared fields = %v, want %v", typ.SharedFields, tt.shared)
			}
		})
	}
}

func TestExcludedMethods(t *testing.T) {
	types := analyze(t, defaultOptions)
	tests := []struct {
		id   string
		name string
		want map[string]string
	}{
		{id: "CO-7", name: "co7", want: map[string]string{"Error": ReasonNoField}},
		{id: "CO-8", name: "co8", want: map[string]string{"N": ReasonAccessor, "SetM": ReasonAccessor}},
		{id: "CO-9", name: "co9", want: map[string]string{"A": ReasonAccessor, "B": ReasonAccessor}},
		{id: "CO-11", name: "co11", want: map[string]string{"N": ReasonAccessor}},
		{id: "CO-21", name: "co21", want: map[string]string{}},
		{id: "CO-22", name: "co22", want: map[string]string{"IsZero": ReasonAccessor}},
		{id: "CO-23", name: "co23", want: map[string]string{"positive": ReasonAccessor, "checked": ReasonAccessor}},
		{id: "CO-24", name: "co24", want: map[string]string{"format": ReasonNoField, "emit": ReasonNoField}},
	}
	for _, tt := range tests {
		t.Run(tt.id, func(t *testing.T) {
			got := make(map[string]string)
			for _, e := range types[tt.name].Excluded {
				got[e.Method.Name] = e.Reason
			}
			if len(got) != len(tt.want) {
				t.Fatalf("excluded = %v, want %v", got, tt.want)
			}
			for name, reason := range tt.want {
				if got[name] != reason {
					t.Errorf("reason for %s = %q, want %q", name, got[name], reason)
				}
			}
		})
	}
}

func TestNoEdgeTypesAreConfigurable(t *testing.T) {
	tests := []struct {
		id   string
		opts Options
		name string
		want int
	}{
		{id: "CO-13", opts: Options{}, name: "co12", want: 1},
		{id: "CO-14", opts: Options{NoEdgeTypes: []string{loggerType}}, name: "co14", want: 2},
	}
	for _, tt := range tests {
		t.Run(tt.id, func(t *testing.T) {
			typ := analyze(t, tt.opts)[tt.name]
			if typ.LCOM4 != tt.want {
				t.Errorf("LCOM4 of %s = %d, want %d", tt.name, typ.LCOM4, tt.want)
			}
		})
	}
}

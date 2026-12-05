package b

import "example.com/coupling/c"

type Describer interface {
	Describe(c.Value) string
}

type Plain struct{}

type Quoted struct{}

type Counter struct{ n int }

func Describe(v c.Value) string {
	return v.Name
}

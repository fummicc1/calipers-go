package cbo

import "bytes"

type Dep struct{ n int }

type Other struct{ n int }

type cb1 struct{ d Dep }

type cb2 struct{}

func (cb2) m(d Dep) Other { return Other{n: d.n} }

type cb3 struct{}

func (cb3) m() int {
	var d Dep
	return d.n
}

type cb4 struct{ d Dep }

func (c cb4) m(d Dep) int {
	var local Dep
	return local.n + d.n + c.d.n
}

type cb5 struct {
	p *Dep
	s []Dep
	m map[string]Dep
}

type cb6 struct{ next *cb6 }

type cb7 struct {
	n   int
	s   string
	err error
}

func (c cb7) m() string { return c.s }

type cb8 struct {
	d   Dep
	buf bytes.Buffer
}

type List[T any] struct{ items []T }

type Item struct{ n int }

type cb9 struct{ l List[Item] }

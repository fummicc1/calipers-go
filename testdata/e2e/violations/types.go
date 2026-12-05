package violations

import (
	"strings"

	"example.com/violations/store"
)

type Mixed struct {
	count int
	name  string
}

func (m *Mixed) Increment()         { m.count++ }
func (m *Mixed) Reset()             { m.count = 0 }
func (m *Mixed) Rename(name string) { m.name = "renamed " + name }
func (m *Mixed) Shout() string {
	m.name = strings.ToUpper(m.name)
	return m.name
}

type Focused struct{ total int }

func (f *Focused) Add(n int)      { f.total += n }
func (f *Focused) Subtract(n int) { f.total -= n }

type Point struct{ X, Y int }

func (p Point) GetX() int { return p.X }
func (p Point) GetY() int { return p.Y }

type Catalog struct{ records []store.Record }

func (c *Catalog) Add(r store.Record) { c.records = append(c.records, r) }
func (c *Catalog) Len() int           { return len(c.records) }

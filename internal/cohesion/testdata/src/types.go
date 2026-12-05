package fixture

import "sync"

type co1 struct{ n int }

func (c *co1) first()  { c.n++ }
func (c *co1) second() { c.n-- }
func (c *co1) third()  { c.n *= 2 }

type co2 struct{ a, b int }

func (c *co2) a1() { c.a++ }
func (c *co2) a2() { c.a-- }
func (c *co2) b1() { c.b++ }
func (c *co2) b2() { c.b-- }

type co3 struct{ a, b int }

func (c *co3) a1() {
	c.a++
	c.b1()
}
func (c *co3) a2() { c.a-- }
func (c *co3) b1() { c.b++ }
func (c *co3) b2() { c.b-- }

type co4 struct{ a, b int }

func (c *co4) a1() func() {
	c.a++
	return c.b1
}
func (c *co4) a2() { c.a-- }
func (c *co4) b1() { c.b++ }
func (c *co4) b2() { c.b-- }

type inner struct{ v int }

func (i *inner) bump() { i.v++ }

type co5 struct {
	inner
	other int
}

func (c *co5) viaField()  { c.v++ }
func (c *co5) viaMethod() { c.bump() }

type co6 struct{ x int }

func (c *co6) own()                 { c.x++ }
func (c *co6) fromOther(other *co6) { other.x-- }

type co7 struct{ n int }

func (c *co7) inc()          { c.n++ }
func (c *co7) dec()          { c.n-- }
func (c *co7) Error() string { return "co7" }

type co8 struct{ n, m int }

func (c *co8) N() int     { return c.n }
func (c *co8) SetM(m int) { c.m = m }
func (c *co8) inc()       { c.n++ }
func (c *co8) add()       { c.n += 2 }

type co9 struct{ a, b int }

func (c *co9) A() int { return c.a }
func (c *co9) B() int { return c.b }

type co10 struct{ a int }

type co11 struct{ n int }

func (c *co11) N() int { return c.n }
func (c *co11) inc()   { c.n++ }

type co12 struct {
	mu   sync.Mutex
	a, b int
}

func (c *co12) a1() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.a++
}

func (c *co12) a2() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.a--
}

func (c *co12) b1() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.b++
}

func (c *co12) b2() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.b--
}

type logger struct{ prefix string }

func (l *logger) print(string) {}

type co14 struct {
	log  *logger
	a, b int
}

func (c *co14) a1() {
	c.log.print("a")
	c.a++
}

func (c *co14) b1() {
	c.log.print("b")
	c.b++
}

type co15[T any] struct{ a, b T }

func (c *co15[T]) a1(v T) T {
	c.a = v
	return c.a
}

func (c *co15[T]) a2(v T) T {
	c.a = v
	return v
}

func (c *co15[T]) b1(v T) T {
	c.b = v
	return c.b
}

func (c *co15[T]) b2(v T) T {
	c.b = v
	return v
}

type co16 struct{ n int }

func (c co16) read() int {
	n := c.n
	return n + 1
}
func (c *co16) write() { c.n++ }

type co17 struct{ n int }

func (c *co17) direct() { c.n++ }
func (c *co17) viaLiteral() func() {
	increment := func() { c.n++ }
	return increment
}

type co18 int

func (c co18) one() int { return int(c) }
func (c co18) two() int { return int(c) + 1 }

type co19 struct{ n int }

func (c *co19) inFirstFile() { c.n++ }

type co20 struct{ n int }

func (c *co20) N() int { return c.n }
func (c *co20) inc()   { c.n++ }
func (c *co20) double() int {
	n := c.N()
	return n * 2
}

type co21 struct{ a, b int }

func (c *co21) a1() {
	c.a++
	c.helper()
}

func (c *co21) b1() {
	c.b++
	c.helper()
}
func (c *co21) helper() {}

type co22 struct{ n, m int }

func (c *co22) inc()         { c.n++ }
func (c *co22) dec()         { c.n-- }
func (c *co22) IsZero() bool { return c.m == 0 }

type co23 struct{ n int }

func (c *co23) positive() bool { return c.n > 0 }
func (c *co23) checked() bool  { return c.positive() }
func (c *co23) inc()           { c.n++ }
func (c *co23) guard() int {
	if c.checked() {
		return 1
	}
	return 0
}

type co24 struct{ n int }

func (c *co24) inc()         { c.n++ }
func (c *co24) dec()         { c.n-- }
func (c *co24) format(v int) { c.emit(v + 1) }
func (c *co24) emit(v int)   { _ = v }

type co25 struct{ a, b int }

func (c *co25) incA()    { c.a++ }
func (c *co25) incB()    { c.b++ }
func (c *co25) sum() int { return c.a + c.b }

type co26 struct{ a, b int }

func (c *co26) a1() { c.a++ }
func (c *co26) a2() { c.a-- }
func (c *co26) b1() { c.b++ }

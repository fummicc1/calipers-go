package clean

type Counter struct{ n int }

func (c *Counter) Increment() { c.n++ }
func (c *Counter) Decrement() { c.n-- }

func Double(n int) int {
	return n * 2
}

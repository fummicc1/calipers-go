package funcs

func cy1() {}

func cy2(a bool) int {
	if a {
		return 1
	}
	return 0
}

func cy3(a, b bool) int {
	if a {
		return 1
	} else if b {
		return 2
	} else {
		return 3
	}
}

func cy4(xs []int) int {
	total := 0
	for i := 0; i < len(xs); i++ {
		total += xs[i]
	}
	for _, x := range xs {
		total += x
	}
	return total
}

func cy5(x int) int {
	switch x {
	case 1:
		return 1
	case 2:
		return 2
	case 3:
		return 3
	default:
		return 0
	}
}

func cy6(a, b chan int) int {
	select {
	case v := <-a:
		return v
	case v := <-b:
		return v
	default:
		return 0
	}
}

func cy7(a, b, c bool) int {
	if a && b || c {
		return 1
	}
	return 0
}

func cy8() func(bool) int {
	return func(a bool) int {
		if a {
			return 1
		}
		return 0
	}
}

type receiver struct{}

func (receiver) cy9(a bool) int {
	if a {
		return 1
	}
	return 0
}

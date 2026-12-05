package funcs

func cg1() {}

func cg2(a bool) int {
	if a {
		return 1
	}
	return 0
}

func cg3(xs []int) int {
	total := 0
	for _, x := range xs {
		if x > 0 {
			total += x
		}
	}
	return total
}

func cg4(a, b bool) int {
	if a {
		return 1
	} else if b {
		return 2
	} else {
		return 3
	}
}

func cg5(x int) int {
	switch x {
	case 1:
		return 1
	case 2:
		return 2
	case 3:
		return 3
	}
	return 0
}

func cg6(a, b, c bool) int {
	if a && b && c {
		return 1
	}
	return 0
}

func cg7(a, b, c bool) int {
	if a && b || c {
		return 1
	}
	return 0
}

func cg8(rows [][]int) int {
	total := 0
outer:
	for _, row := range rows {
		total += len(row)
		break outer
	}
	return total
}

func cg9() int {
	x := 1
	goto done
done:
	return x
}

func cg10(n int) int {
	return cg10(n - 1)
}

func cg11() func(bool) int {
	return func(a bool) int {
		if a {
			return 1
		}
		return 0
	}
}

func cg12(n int) int {
	return cg13(n)
}

func cg13(n int) int {
	return cg12(n)
}

func cg14(a, b bool, xs []int) int {
	total := 0
	if a {
		total++
	} else if b {
		for _, x := range xs {
			total += x
		}
	} else {
		for _, x := range xs {
			total -= x
		}
	}
	return total
}

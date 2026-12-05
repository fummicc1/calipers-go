package violations

func Tangled(rows [][]int, limit int) int {
	total := 0
	for _, row := range rows {
		for _, v := range row {
			if v < 0 {
				continue
			} else if v == 0 {
				total--
			} else {
				if v > limit && limit > 0 {
					total += limit
				} else if v%2 == 0 || v%3 == 0 {
					total += v / 2
				} else {
					total += v
				}
			}
		}
		switch {
		case total > 100:
			total = 100
		case total < -100:
			total = -100
		}
	}
	if total == 0 {
		return limit
	}
	return total
}

func Simple(n int) int {
	return n + 1
}

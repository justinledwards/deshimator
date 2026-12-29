package solver

import "math"

// qefCell minimizes local Hermite plane error with a small centroid prior.
// Trilinear gradients are evaluated at the actual zero-crossings. It is
// source-independent: only the reconstructed spline field is consulted.
func qefCell(points [12]Vec, list []int, values [8]float64, mean Vec) Vec {
	for _, v := range values {
		if !finite(v) {
			return mean
		}
	}
	var A [3][3]float64
	var b Vec
	valid := 0
	for _, i := range list {
		p := points[i]
		var n Vec
		for k := 0; k < 3; k++ {
			j, h := (k+1)%3, (k+2)%3
			for a := 0; a < 2; a++ {
				for c := 0; c < 2; c++ {
					w := 1.
					if a == 0 {
						w *= 1 - p[j]
					} else {
						w *= p[j]
					}
					if c == 0 {
						w *= 1 - p[h]
					} else {
						w *= p[h]
					}
					idx := (a << j) + (c << h)
					n[k] += w * (values[idx+(1<<k)] - values[idx])
				}
			}
		}
		if norm(n) < 1e-9 {
			continue
		}
		n = unit(n)
		d := dot(n, p)
		valid++
		for j := 0; j < 3; j++ {
			b[j] += n[j] * d
			for k := 0; k < 3; k++ {
				A[j][k] += n[j] * n[k]
			}
		}
	}
	if valid < 2 {
		return mean
	}
	// Prior constrains underdetermined planar and straight-line directions.
	reg := .025 * float64(valid)
	for i := 0; i < 3; i++ {
		A[i][i] += reg
		b[i] += reg * mean[i]
	}
	// Enumerate active sets (lower, free, upper) for bounded cell QEF.
	// Unlike clipping an unconstrained minimizer, solve on each boundary.
	best, bestCost := mean, math.Inf(1)
	for state := 0; state < 27; state++ {
		q := state
		var x Vec
		var free []int
		fixed := [3]bool{}
		for i := 0; i < 3; i++ {
			v := q % 3
			q /= 3
			if v == 1 {
				free = append(free, i)
			} else {
				fixed[i] = true
				if v == 2 {
					x[i] = 1
				}
			}
		}
		var a [3][4]float64
		for i, j := range free {
			for k, h := range free {
				a[i][k] = A[j][h]
			}
			a[i][3] = b[j]
			for h := 0; h < 3; h++ {
				if fixed[h] {
					a[i][3] -= A[j][h] * x[h]
				}
			}
		}
		ok := true
		for i := 0; i < len(free); i++ {
			p := i
			for j := i + 1; j < len(free); j++ {
				if math.Abs(a[j][i]) > math.Abs(a[p][i]) {
					p = j
				}
			}
			a[i], a[p] = a[p], a[i]
			v := a[i][i]
			if math.Abs(v) < 1e-12 {
				ok = false
				break
			}
			for k := i; k < len(free); k++ {
				a[i][k] /= v
			}
			a[i][3] /= v
			for j := 0; j < len(free); j++ {
				if j == i {
					continue
				}
				v = a[j][i]
				for k := i; k < len(free); k++ {
					a[j][k] -= v * a[i][k]
				}
				a[j][3] -= v * a[i][3]
			}
		}
		if !ok {
			continue
		}
		for i, j := range free {
			x[j] = a[i][3]
			if x[j] < -1e-7 || x[j] > 1+1e-7 {
				ok = false
			}
		}
		if !ok {
			continue
		}
		cost := 0.
		for j := 0; j < 3; j++ {
			cost -= 2 * b[j] * x[j]
			for k := 0; k < 3; k++ {
				cost += A[j][k] * x[j] * x[k]
			}
		}
		if cost < bestCost {
			best, bestCost = x, cost
		}
	}
	// Small inset avoids exact coincident vertices across neighboring cells.
	for i := range best {
		best[i] = math.Max(.003, math.Min(.997, best[i]))
	}
	return best
}

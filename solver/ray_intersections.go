package solver

import "math"

func rayThicknessBox(p, d Vec, b Box, best, eps float64) bool {
	lo, hi := eps, best
	for j := 0; j < 3; j++ {
		if math.Abs(d[j]) < 1e-14 {
			if p[j] < b.Lo[j]-eps || p[j] > b.Hi[j]+eps {
				return false
			}
			continue
		}
		a, c := (b.Lo[j]-p[j]-eps)/d[j], (b.Hi[j]-p[j]+eps)/d[j]
		if a > c {
			a, c = c, a
		}
		lo = max(lo, a)
		hi = min(hi, c)
		if lo > hi {
			return false
		}
	}
	return true
}
func rayThicknessTriangle(p, d Vec, t tri, eps float64) float64 {
	a, b := sub(t.b, t.a), sub(t.c, t.a)
	h := cross(d, b)
	det := dot(a, h)
	if math.Abs(det) < 1e-12*norm(a)*norm(b) {
		return math.Inf(1)
	}
	v := sub(p, t.a)
	u := dot(v, h) / det
	if u < -1e-9 || u > 1+1e-9 {
		return math.Inf(1)
	}
	q := cross(v, a)
	w := dot(d, q) / det
	if w < -1e-9 || u+w > 1+1e-9 {
		return math.Inf(1)
	}
	dist := dot(b, q) / det
	if dist <= eps {
		return math.Inf(1)
	}
	return dist
}

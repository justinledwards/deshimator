package main

import (
	"math"
	"math/big"
)

type V [3]float64
type Face [3]V

func minus(a, b V) V     { return V{a[0] - b[0], a[1] - b[1], a[2] - b[2]} }
func dot(a, b V) float64 { return a[0]*b[0] + a[1]*b[1] + a[2]*b[2] }
func cross(a, b V) V     { return V{a[1]*b[2] - a[2]*b[1], a[2]*b[0] - a[0]*b[2], a[0]*b[1] - a[1]*b[0]} }
func normal(a Face) V    { return cross(minus(a[1], a[0]), minus(a[2], a[0])) }

// Signed projection of (r-s) onto (p-q) x (u-v). Exact fallback is
// integer arithmetic on binary32 coordinates in units of 2^-149.
func integer(x float64) *big.Int {
	v := math.Float32bits(float32(x))
	exp := int(v>>23) & 255
	part := int64(v & 0x7fffff)
	if exp != 0 {
		part += 1 << 23
	}
	if v>>31 != 0 {
		part = -part
	}
	return new(big.Int).Lsh(big.NewInt(part), uint(max(0, exp-1)))
}
func sign(p, q, u, v, r, s V) int {
	if p == q || u == v || r == s {
		return 0
	}
	x, y, z := minus(p, q), minus(u, v), minus(r, s)
	det := dot(cross(x, y), z)
	scale := 0.
	for i := range 3 {
		j, k := (i+1)%3, (i+2)%3
		scale += math.Abs(x[j]*y[k]*z[i]) + math.Abs(x[k]*y[j]*z[i])
	}
	if math.Abs(det) > 1e-13*scale {
		if det > 0 {
			return 1
		}
		return -1
	}
	if scale == 0 {
		return 0
	}
	var a, b, c [3]big.Int
	for i := range 3 {
		a[i].Sub(integer(p[i]), integer(q[i]))
		b[i].Sub(integer(u[i]), integer(v[i]))
		c[i].Sub(integer(r[i]), integer(s[i]))
	}
	var sum, h, l big.Int
	for i := range 3 {
		j, k := (i+1)%3, (i+2)%3
		h.Mul(&a[j], &b[k])
		l.Mul(&a[k], &b[j])
		h.Sub(&h, &l)
		h.Mul(&h, &c[i])
		sum.Add(&sum, &h)
	}
	return sum.Sign()
}
func plane(a Face, p V) int { return sign(a[1], a[0], a[2], a[0], p, a[0]) }
func planar(a, b Face, n int) string {
	var axis V
	for i := range 3 {
		axis = V{}
		axis[i] = 1
		if sign(a[1], a[0], a[2], a[0], axis, V{}) != 0 {
			break
		}
	}
	orient := func(x, y, z V) int { return sign(y, x, z, x, axis, V{}) }
	touching := false
	for range 2 {
		for i, x := range a {
			y := a[(i+1)%3]
			o := orient(x, y, a[(i+2)%3])
			side := -1
			for _, p := range b {
				side = max(side, o*orient(x, y, p))
			}
			if side < 0 {
				return ""
			}
			if side == 0 {
				touching = true
			}
		}
		a, b = b, a
	}
	if !touching {
		return "overlap"
	}
	if n == 0 {
		return "contact"
	}
	if n == 1 {
		for _, p := range a[1:] {
			for _, q := range b[1:] {
				if orient(a[0], p, q) == 0 && dot(minus(p, a[0]), minus(q, b[0])) > 0 {
					return "contact"
				}
			}
		}
	}
	return ""
}
func common(a, b Face) (Face, Face, int) {
	var x, y Face
	i, j, n := 2, 2, 0
	for _, p := range a {
		if p == b[0] || p == b[1] || p == b[2] {
			x[n] = p
			y[n] = p
			n++
		} else {
			x[i] = p
			i--
		}
	}
	for _, p := range b {
		if p != a[0] && p != a[1] && p != a[2] {
			y[j] = p
			j--
		}
	}
	return x, y, n
}
func incident(a, b Face, n int) string {
	if n == 3 {
		return "duplicate"
	}
	if n == 2 {
		if plane(a, b[2]) == 0 {
			return planar(a, b, n)
		}
		return ""
	}
	// For two cones at a shared apex O, seek nonnegative coefficients
	// of (A1-O,A2-O,O-B1,O-B2) with zero weighted sum. In rank three
	// the four signed minors span the null space. In rank two use 2D SAT.
	c := [4]int{plane(b, a[2]), -plane(b, a[1]), -plane(a, b[2]), plane(a, b[1])}
	lo, hi := min(c[0], c[1], c[2], c[3]), max(c[0], c[1], c[2], c[3])
	if lo < 0 && hi > 0 {
		return ""
	}
	if lo == 0 && hi == 0 {
		return planar(a, b, n)
	}
	if c[0]*c[1]*c[2]*c[3] == 0 {
		return "contact"
	}
	return "cross"
}
func conflict(a, b Face) string {
	x, y, n := common(a, b)
	if n != 0 {
		return incident(x, y, n)
	}
	// Separating axis test: face normals then all pairwise edge crosses.
	proper := true
	for range 2 {
		p, q, r := plane(a, b[0]), plane(a, b[1]), plane(a, b[2])
		if p == q && q == r {
			if p == 0 {
				return planar(a, b, 0)
			}
			return ""
		}
		if min(p, q, r) >= 0 || max(p, q, r) <= 0 {
			proper = false
		}
		a, b = b, a
	}
	for i, p := range a {
		q, u := a[(i+1)%3], a[(i+2)%3]
		for j, r := range b {
			s, v := b[(j+1)%3], b[(j+2)%3]
			t := sign(p, q, r, s, p, r)
			if t != 0 && sign(p, q, r, s, u, r) == t && sign(p, q, r, s, p, v) == t && sign(p, q, r, s, u, v) == t {
				return ""
			}
		}
	}
	if proper {
		return "straddling"
	}
	return "contact"
}

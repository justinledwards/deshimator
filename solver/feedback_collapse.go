package solver

import "math"

// Hot cells come from a rejected, fully evaluated reduction. Restrict
// collapses in those neighborhoods before trading away accuracy elsewhere.
type collapseFeedback struct {
	Hot     []Vec
	Guarded bool
}

func (f collapseFeedback) propose(q quadric, a, b, p Vec, e float64) (Vec, float64) {
	mid := mul(add(a, b), .5)
	lam := .00025 * (q[0] + q[4] + q[7])
	if lam > 1e-15 {
		rhs := sub(mul(mid, lam), Vec{q[3], q[6], q[8]})
		x := solveSymmetric3(Vec{q[0] + lam, q[1], q[2]}, Vec{q[1], q[4] + lam, q[5]}, Vec{q[2], q[5], q[7] + lam}, rhs)
		v := sub(x, mid)
		if l, r := norm(v), .42*norm(sub(a, b)); l > r {
			x = add(mid, mul(v, r/l))
		}
		if v := qerr(q, x); v < e {
			p, e = x, v
		}
	}
	if f.Guarded {
		for _, lo := range f.Hot {
			// Smooth overlap avoids a hard jump in density at the cell border.
			d := boxDistance(mid, Box{lo, add(lo, Vec{10, 10, 10})})
			if d < 16 {
				e *= 1 + 48*math.Pow(1-d/16, 2)
				break
			}
		}
	}
	return p, e
}

package solver

import (
	"math"
	"math/big"
)

// Adaptive exact orientation predicates used by deterministic source
// intersection diagnosis and axis-aligned solid union. A fast float64
// evaluation is accepted only when its magnitude exceeds a conservative
// rounding-error bound; otherwise the sign is recomputed exactly with
// math/big.Rat (every input float64 is represented exactly by Rat.SetFloat64).

func ratFloat(v float64) *big.Rat {
	r := new(big.Rat)
	if r.SetFloat64(v) == nil {
		return new(big.Rat)
	}
	return r
}

func ratDiff(a, b float64) *big.Rat {
	return new(big.Rat).Sub(ratFloat(a), ratFloat(b))
}

func ratMul(a, b *big.Rat) *big.Rat { return new(big.Rat).Mul(a, b) }
func ratSub(a, b *big.Rat) *big.Rat { return new(big.Rat).Sub(a, b) }
func ratAdd(a, b *big.Rat) *big.Rat { return new(big.Rat).Add(a, b) }

func maxAbsDiff3(a, b, c, d Vec) float64 {
	m := 0.0
	for k := 0; k < 3; k++ {
		d1 := math.Abs(b[k] - a[k])
		d2 := math.Abs(c[k] - a[k])
		d3 := math.Abs(d[k] - a[k])
		m = max(m, d1, d2, d3)
	}
	return m
}

func maxAbsCoord3(a, b, c, d Vec) float64 {
	m := 0.0
	for k := 0; k < 3; k++ {
		m = max(m, math.Abs(a[k]), math.Abs(b[k]), math.Abs(c[k]), math.Abs(d[k]))
	}
	return m
}

// orient3dValue returns dot(b-a, cross(c-a, d-a)) in float64.
func orient3dValue(a, b, c, d Vec) float64 {
	bx, by, bz := b[0]-a[0], b[1]-a[1], b[2]-a[2]
	cx, cy, cz := c[0]-a[0], c[1]-a[1], c[2]-a[2]
	dx, dy, dz := d[0]-a[0], d[1]-a[1], d[2]-a[2]
	return bx*(cy*dz-cz*dy) - by*(cx*dz-cz*dx) + bz*(cx*dy-cy*dx)
}

func orient3dRatValue(a, b, c, d Vec) *big.Rat {
	stageInc(scOrient3dRat)
	bx, by, bz := ratDiff(b[0], a[0]), ratDiff(b[1], a[1]), ratDiff(b[2], a[2])
	cx, cy, cz := ratDiff(c[0], a[0]), ratDiff(c[1], a[1]), ratDiff(c[2], a[2])
	dx, dy, dz := ratDiff(d[0], a[0]), ratDiff(d[1], a[1]), ratDiff(d[2], a[2])
	// bx*(cy*dz-cz*dy) - by*(cx*dz-cz*dx) + bz*(cx*dy-cy*dx)
	t1 := ratMul(bx, ratSub(ratMul(cy, dz), ratMul(cz, dy)))
	t2 := ratMul(by, ratSub(ratMul(cx, dz), ratMul(cz, dx)))
	t3 := ratMul(bz, ratSub(ratMul(cx, dy), ratMul(cy, dx)))
	return ratAdd(ratSub(t1, t2), t3)
}

// floatMantExp returns the exact signed integer mantissa and power-of-two
// exponent of a finite float64: x = m * 2^e. Subnormals use e = -1074.
func floatMantExp(x float64) (int64, int) {
	if x == 0 {
		return 0, 0
	}
	bits := math.Float64bits(x)
	neg := bits>>63 != 0
	eb := int((bits >> 52) & 0x7ff)
	frac := bits & ((uint64(1) << 52) - 1)
	var m uint64
	var e int
	if eb == 0 {
		m = frac
		e = -1074
	} else {
		m = frac | (uint64(1) << 52)
		e = eb - 1023 - 52
	}
	if neg {
		return -int64(m), e
	}
	return int64(m), e
}

// orient3dExactSignDyadic computes the exact sign of the 3D orientation
// determinant with integer arithmetic on the exact dyadic float64 inputs.
// Independent positive per-axis scaling (the common power-of-two exponent of
// the four coordinates on each axis) does not change the determinant sign.
// It avoids big.Rat's per-operation GCD normalization while remaining exact.
func orient3dExactSignDyadic(a, b, c, d Vec) int {
	var u, v, w [3]big.Int
	for axis := 0; axis < 3; axis++ {
		vals := [4]float64{a[axis], b[axis], c[axis], d[axis]}
		var mant [4]int64
		var exps [4]int
		minE := int(^uint(0) >> 1)
		allZero := true
		for i, x := range vals {
			m, e := floatMantExp(x)
			mant[i], exps[i] = m, e
			if m != 0 {
				allZero = false
				if e < minE {
					minE = e
				}
			}
		}
		if allZero {
			continue
		}
		var sc [4]big.Int
		for i := range sc {
			if mant[i] == 0 {
				continue
			}
			sc[i].SetInt64(mant[i])
			if shift := exps[i] - minE; shift > 0 {
				sc[i].Lsh(&sc[i], uint(shift))
			}
		}
		u[axis].Sub(&sc[1], &sc[0])
		v[axis].Sub(&sc[2], &sc[0])
		w[axis].Sub(&sc[3], &sc[0])
	}
	var t1, t2, t3, tmp big.Int
	t1.Mul(&v[1], &w[2])
	tmp.Mul(&v[2], &w[1])
	t1.Sub(&t1, &tmp)
	t1.Mul(&u[0], &t1)
	t2.Mul(&v[0], &w[2])
	tmp.Mul(&v[2], &w[0])
	t2.Sub(&t2, &tmp)
	t2.Mul(&u[1], &t2)
	t3.Mul(&v[0], &w[1])
	tmp.Mul(&v[1], &w[0])
	t3.Sub(&t3, &tmp)
	t3.Mul(&u[2], &t3)
	t1.Sub(&t1, &t2)
	t1.Add(&t1, &t3)
	return t1.Sign()
}

// orient2dExactSignDyadic computes the exact sign of (b-a)x(c-a) for finite
// float64 inputs using exact dyadic integer arithmetic (per-axis positive
// power-of-two scaling preserves sign).
func orient2dExactSignDyadic(ax, ay, bx, by, cx, cy float64) int {
	var diff [2][2]big.Int
	vals := [2][3]float64{{ax, bx, cx}, {ay, by, cy}}
	for axis := 0; axis < 2; axis++ {
		mant := [3]int64{}
		exps := [3]int{}
		minE := int(^uint(0) >> 1)
		allZero := true
		for i, x := range vals[axis] {
			m, e := floatMantExp(x)
			mant[i], exps[i] = m, e
			if m != 0 {
				allZero = false
				if e < minE {
					minE = e
				}
			}
		}
		if allZero {
			continue
		}
		var sc [3]big.Int
		for i := range sc {
			if mant[i] == 0 {
				continue
			}
			sc[i].SetInt64(mant[i])
			if sh := exps[i] - minE; sh > 0 {
				sc[i].Lsh(&sc[i], uint(sh))
			}
		}
		diff[axis][0].Sub(&sc[1], &sc[0])
		diff[axis][1].Sub(&sc[2], &sc[0])
	}
	var p, q big.Int
	p.Mul(&diff[0][0], &diff[1][1])
	q.Mul(&diff[1][0], &diff[0][1])
	p.Sub(&p, &q)
	return p.Sign()
}

func signFloat(v float64) int {
	if v > 0 {
		return 1
	}
	if v < 0 {
		return -1
	}
	return 0
}

// orient3dSign reports the exact sign of dot(b-a, cross(c-a, d-a)).
func orient3dSign(a, b, c, d Vec) int {
	det := orient3dValue(a, b, c, d)
	if finite(det) {
		m := maxAbsCoord3(a, b, c, d)
		e := maxAbsDiff3(a, b, c, d)
		bound := 1e-12 * (m*e*e + e*e*e)
		if finite(bound) && math.Abs(det) > bound {
			return signFloat(det)
		}
	}
	return orient3dRatValue(a, b, c, d).Sign()
}

// orient2dValue returns (b-a) x (c-a) in float64.
func orient2dValue(ax, ay, bx, by, cx, cy float64) float64 {
	return (bx-ax)*(cy-ay) - (by-ay)*(cx-ax)
}

func orient2dRatValue(ax, ay, bx, by, cx, cy float64) *big.Rat {
	stageInc(scOrient2dRat)
	bxma := ratDiff(bx, ax)
	byma := ratDiff(by, ay)
	cxma := ratDiff(cx, ax)
	cyma := ratDiff(cy, ay)
	return ratSub(ratMul(bxma, cyma), ratMul(byma, cxma))
}

// orient2dSign reports the exact sign of (b-a) x (c-a).
func orient2dSign(ax, ay, bx, by, cx, cy float64) int {
	det := orient2dValue(ax, ay, bx, by, cx, cy)
	if finite(det) {
		m := max(math.Abs(ax), math.Abs(ay), math.Abs(bx), math.Abs(by), math.Abs(cx), math.Abs(cy))
		e := max(math.Abs(bx-ax), math.Abs(by-ay), math.Abs(cx-ax), math.Abs(cy-ay))
		bound := 1e-12 * (m*e + e*e)
		if finite(bound) && math.Abs(det) > bound {
			return signFloat(det)
		}
	}
	return orient2dRatValue(ax, ay, bx, by, cx, cy).Sign()
}

// dropAxis picks the dominant absolute normal component and returns the two
// remaining coordinate axes (preserving cyclic order).
func dropAxis(n Vec) int {
	axis := 0
	if math.Abs(n[1]) > math.Abs(n[axis]) {
		axis = 1
	}
	if math.Abs(n[2]) > math.Abs(n[axis]) {
		axis = 2
	}
	return axis
}

func planeAxes(axis int) (int, int) {
	switch axis {
	case 0:
		return 1, 2
	case 1:
		return 2, 0
	default:
		return 0, 1
	}
}

func proj2(p Vec, u, v int) (float64, float64) { return p[u], p[v] }

// pointInTri2D classifies a point against a non-degenerate 2D triangle:
// 2 = strictly inside, 1 = edge interior, 0 = coincident vertex, -1 = outside.
func pointInTri2D(px, py, ax, ay, bx, by, cx, cy float64) int {
	o := orient2dSign(ax, ay, bx, by, cx, cy)
	if o == 0 {
		return -1
	}
	o0 := orient2dSign(ax, ay, bx, by, px, py)
	o1 := orient2dSign(bx, by, cx, cy, px, py)
	o2 := orient2dSign(cx, cy, ax, ay, px, py)
	ok := func(s int) bool { return s == 0 || s == o }
	if !ok(o0) || !ok(o1) || !ok(o2) {
		return -1
	}
	if px == ax && py == ay || px == bx && py == by || px == cx && py == cy {
		return 0
	}
	if o0 != 0 && o1 != 0 && o2 != 0 {
		return 2
	}
	return 1
}

func pointOnSegment2D(px, py, ax, ay, bx, by float64) bool {
	if orient2dSign(ax, ay, bx, by, px, py) != 0 {
		return false
	}
	return px >= min(ax, bx) && px <= max(ax, bx) && py >= min(ay, by) && py <= max(ay, by)
}

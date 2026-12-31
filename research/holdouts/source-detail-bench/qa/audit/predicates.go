package audit

import (
	"math"
	"math/big"
)

// Robust orientation predicates copied/reimplemented for the independent QA
// process. Every input float64 is represented exactly by big.Rat in the
// fallback; no epsilon fuzzing or vertex movement is applied.

func ratFloat(v float64) *big.Rat {
	r := new(big.Rat)
	if r.SetFloat64(v) == nil {
		return new(big.Rat)
	}
	return r
}
func ratDiff(a, b float64) *big.Rat { return new(big.Rat).Sub(ratFloat(a), ratFloat(b)) }
func ratMul(a, b *big.Rat) *big.Rat { return new(big.Rat).Mul(a, b) }
func ratSub(a, b *big.Rat) *big.Rat { return new(big.Rat).Sub(a, b) }
func ratAdd(a, b *big.Rat) *big.Rat { return new(big.Rat).Add(a, b) }

func signFloat(v float64) int {
	if v > 0 {
		return 1
	}
	if v < 0 {
		return -1
	}
	return 0
}

func orient3dValue(a, b, c, d V) float64 {
	bx, by, bz := b[0]-a[0], b[1]-a[1], b[2]-a[2]
	cx, cy, cz := c[0]-a[0], c[1]-a[1], c[2]-a[2]
	dx, dy, dz := d[0]-a[0], d[1]-a[1], d[2]-a[2]
	return bx*(cy*dz-cz*dy) - by*(cx*dz-cz*dx) + bz*(cx*dy-cy*dx)
}

func orient3dRatValue(a, b, c, d V) *big.Rat {
	bx, by, bz := ratDiff(b[0], a[0]), ratDiff(b[1], a[1]), ratDiff(b[2], a[2])
	cx, cy, cz := ratDiff(c[0], a[0]), ratDiff(c[1], a[1]), ratDiff(c[2], a[2])
	dx, dy, dz := ratDiff(d[0], a[0]), ratDiff(d[1], a[1]), ratDiff(d[2], a[2])
	t1 := ratMul(bx, ratSub(ratMul(cy, dz), ratMul(cz, dy)))
	t2 := ratMul(by, ratSub(ratMul(cx, dz), ratMul(cz, dx)))
	t3 := ratMul(bz, ratSub(ratMul(cx, dy), ratMul(cy, dx)))
	return ratAdd(ratSub(t1, t2), t3)
}

func orient3dSign(a, b, c, d V) int {
	det := orient3dValue(a, b, c, d)
	if finite64(det) {
		m := 0.0
		e := 0.0
		for k := 0; k < 3; k++ {
			m = math.Max(m, math.Max(math.Abs(a[k]), math.Max(math.Abs(b[k]), math.Max(math.Abs(c[k]), math.Abs(d[k])))))
			e = math.Max(e, math.Max(math.Abs(b[k]-a[k]), math.Max(math.Abs(c[k]-a[k]), math.Abs(d[k]-a[k]))))
		}
		bound := 1e-12 * (m*e*e + e*e*e)
		if finite64(bound) && math.Abs(det) > bound {
			return signFloat(det)
		}
	}
	return orient3dRatValue(a, b, c, d).Sign()
}

func orient2dValue(ax, ay, bx, by, cx, cy float64) float64 {
	return (bx-ax)*(cy-ay) - (by-ay)*(cx-ax)
}

func orient2dRatValue(ax, ay, bx, by, cx, cy float64) *big.Rat {
	bxma, byma := ratDiff(bx, ax), ratDiff(by, ay)
	cxma, cyma := ratDiff(cx, ax), ratDiff(cy, ay)
	return ratSub(ratMul(bxma, cyma), ratMul(byma, cxma))
}

func orient2dSign(ax, ay, bx, by, cx, cy float64) int {
	det := orient2dValue(ax, ay, bx, by, cx, cy)
	if finite64(det) {
		m := math.Max(math.Max(math.Abs(ax), math.Abs(ay)), math.Max(math.Max(math.Abs(bx), math.Abs(by)), math.Max(math.Abs(cx), math.Abs(cy))))
		e := math.Max(math.Max(math.Abs(bx-ax), math.Abs(by-ay)), math.Max(math.Abs(cx-ax), math.Abs(cy-ay)))
		bound := 1e-12 * (m*e + e*e)
		if finite64(bound) && math.Abs(det) > bound {
			return signFloat(det)
		}
	}
	return orient2dRatValue(ax, ay, bx, by, cx, cy).Sign()
}

func dropAxis(n V) int {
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

func seamSide(a, b, c, d V) int {
	for k := range 3 {
		if a[k] == b[k] && a[k] == c[k] && a[k] == d[k] {
			return 0
		}
	}
	u, v, w := sub(b, a), sub(c, a), sub(d, a)
	x, y, z := u[0]*v[1], u[0]*v[2], u[1]*v[2]
	r, s, t := u[1]*v[0], u[2]*v[0], u[2]*v[1]
	det := (x-r)*w[2] + (s-y)*w[1] + (z-t)*w[0]
	m := (math.Abs(x)+math.Abs(r))*math.Abs(w[2]) + (math.Abs(s)+math.Abs(y))*math.Abs(w[1]) + (math.Abs(z)+math.Abs(t))*math.Abs(w[0])
	if math.Abs(det) > 1e-14*m {
		return signFloat(det)
	}
	return orient3dRatValue(a, b, c, d).Sign()
}

func seamOrient(a, b, c V, i, j int) int {
	x, y := (b[i]-a[i])*(c[j]-a[j]), (b[j]-a[j])*(c[i]-a[i])
	if math.Abs(x-y) > 1e-14*(math.Abs(x)+math.Abs(y)) {
		return signFloat(x - y)
	}
	if a[i] == b[i] && a[i] == c[i] || a[j] == b[j] && a[j] == c[j] || a == b || a == c || b == c {
		return 0
	}
	return orient2dRatValue(a[i], a[j], b[i], b[j], c[i], c[j]).Sign()
}

// pointInTri2D: 2 strictly inside, 1 edge interior, 0 coincident vertex, -1 outside.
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
	if (px == ax && py == ay) || (px == bx && py == by) || (px == cx && py == cy) {
		return 0
	}
	if o0 != 0 && o1 != 0 && o2 != 0 {
		return 2
	}
	return 1
}

func coplanarPositiveArea(a, b [3]V, i, j int) bool {
	for k := 0; k < 3; k++ {
		if pointInTri2D(a[k][i], a[k][j], b[0][i], b[0][j], b[1][i], b[1][j], b[2][i], b[2][j]) == 2 {
			return true
		}
		if pointInTri2D(b[k][i], b[k][j], a[0][i], a[0][j], a[1][i], a[1][j], a[2][i], a[2][j]) == 2 {
			return true
		}
	}
	properCross := func(p, q, r, s V) bool {
		o1 := orient2dSign(p[i], p[j], q[i], q[j], r[i], r[j])
		o2 := orient2dSign(p[i], p[j], q[i], q[j], s[i], s[j])
		o3 := orient2dSign(r[i], r[j], s[i], s[j], p[i], p[j])
		o4 := orient2dSign(r[i], r[j], s[i], s[j], q[i], q[j])
		return o1*o2 < 0 && o3*o4 < 0
	}
	for ka := 0; ka < 3; ka++ {
		for kb := 0; kb < 3; kb++ {
			if properCross(a[ka], a[(ka+1)%3], b[kb], b[(kb+1)%3]) {
				return true
			}
		}
	}
	return false
}

// seamCoplanar returns "coplanar_overlap" for positive-area overlap and
// "coplanar_contact" for zero-area touching, or "" for legal adjacency.
func seamCoplanar(a, b [3]V, skip int) string {
	i, j := planeAxes(dropAxis(cross(sub(a[1], a[0]), sub(a[2], a[0]))))
	touch := false
	aa, bb := a, b
	for range 2 {
		for k := range 3 {
			p, q, r := aa[k], aa[(k+1)%3], aa[(k+2)%3]
			o := seamOrient(p, q, r, i, j)
			if o == 0 {
				return "degenerate"
			}
			side := -1
			for _, v := range bb {
				side = maxInt(side, o*seamOrient(p, q, v, i, j))
				if side > 0 {
					break
				}
			}
			if side < 0 {
				return ""
			}
			if side == 0 {
				touch = true
			}
		}
		aa, bb = bb, aa
	}
	if !touch {
		return "coplanar_overlap"
	}
	if coplanarPositiveArea(a, b, i, j) {
		return "coplanar_overlap"
	}
	if skip == 0 {
		return "coplanar_contact"
	}
	if skip == 1 {
		for _, p := range a[1:] {
			for _, q := range b[1:] {
				if seamOrient(a[0], p, q, i, j) == 0 && dot(sub(p, a[0]), sub(q, a[0])) > 0 {
					return "coplanar_contact"
				}
			}
		}
	}
	return ""
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func seamSegment(p, q V, sp, sq int, t [3]V) bool {
	if sp*sq > 0 {
		return false
	}
	if sp == 0 && sq == 0 {
		i, j := planeAxes(dropAxis(cross(sub(t[1], t[0]), sub(t[2], t[0]))))
		o := seamOrient(t[0], t[1], t[2], i, j)
		for k := range 3 {
			a, b := t[k], t[(k+1)%3]
			if o*seamOrient(a, b, p, i, j) < 0 && o*seamOrient(a, b, q, i, j) < 0 {
				return false
			}
		}
		s := seamOrient(p, q, t[0], i, j)
		return s == 0 || seamOrient(p, q, t[1], i, j) != s || seamOrient(p, q, t[2], i, j) != s
	}
	a := seamSide(p, q, t[0], t[1])
	b := seamSide(p, q, t[1], t[2])
	if a*b < 0 {
		return false
	}
	c := seamSide(p, q, t[2], t[0])
	return a*c >= 0 && b*c >= 0
}

func seamHasPosNeg(s [3]int) bool {
	pos, neg := false, false
	for _, x := range s {
		if x > 0 {
			pos = true
		}
		if x < 0 {
			neg = true
		}
	}
	return pos && neg
}

type seamTriangle struct{ a, b, c V }

func seamEdgePlaneCoordRat(plane seamTriangle, p, q V, sp, sq int, axis int) *big.Rat {
	if sp == 0 {
		return ratFloat(p[axis])
	}
	if sq == 0 {
		return ratFloat(q[axis])
	}
	vp := orient3dRatValue(plane.a, plane.b, plane.c, p)
	vq := orient3dRatValue(plane.a, plane.b, plane.c, q)
	den := ratSub(vp, vq)
	if den.Sign() == 0 {
		return ratFloat(p[axis])
	}
	t := new(big.Rat).Quo(vp, den)
	d := ratDiff(q[axis], p[axis])
	return ratAdd(ratFloat(p[axis]), ratMul(t, d))
}

func seamTriPlaneCoordRatEndpoints(T, plane seamTriangle, s [3]int, axis int) (lo, hi *big.Rat, ok bool) {
	v := [3]V{T.a, T.b, T.c}
	var cs []*big.Rat
	addC := func(c *big.Rat) {
		for _, x := range cs {
			if x.Cmp(c) == 0 {
				return
			}
		}
		cs = append(cs, c)
	}
	for i := 0; i < 3; i++ {
		if s[i] == 0 {
			addC(ratFloat(v[i][axis]))
		}
	}
	for i := 0; i < 3; i++ {
		j := (i + 1) % 3
		if s[i]*s[j] < 0 {
			addC(seamEdgePlaneCoordRat(plane, v[i], v[j], s[i], s[j], axis))
		}
	}
	if len(cs) < 2 {
		return nil, nil, false
	}
	lo, hi = cs[0], cs[0]
	for _, c := range cs[1:] {
		if c.Cmp(lo) < 0 {
			lo = c
		}
		if c.Cmp(hi) > 0 {
			hi = c
		}
	}
	return lo, hi, true
}

func seamConflictPair(m *Mesh, ia, ib int) (string, int) {
	aIds := [3]int{m.Idx[3*ia], m.Idx[3*ia+1], m.Idx[3*ia+2]}
	bIds := [3]int{m.Idx[3*ib], m.Idx[3*ib+1], m.Idx[3*ib+2]}
	a := [3]V{m.vertex(aIds[0]), m.vertex(aIds[1]), m.vertex(aIds[2])}
	b := [3]V{m.vertex(bIds[0]), m.vertex(bIds[1]), m.vertex(bIds[2])}
	n := 0
	for i := 0; i < 3; i++ {
		for j := n; j < 3; j++ {
			if bIds[j] != aIds[i] {
				continue
			}
			// move matching vertex in both to position n
			// (aIds and bIds move in parallel with a/b so shared vertices line up)
			a[n], a[i] = a[i], a[n]
			aIds[n], aIds[i] = aIds[i], aIds[n]
			b[n], b[j] = b[j], b[n]
			bIds[n], bIds[j] = bIds[j], bIds[n]
			n++
			break
		}
	}
	if n == 3 {
		return "duplicate", 3
	}
	if n == 2 {
		if seamSide(a[0], a[1], a[2], b[2]) != 0 {
			return "", 2
		}
		i, j := planeAxes(dropAxis(cross(sub(a[1], a[0]), sub(a[2], a[0]))))
		if seamOrient(a[0], a[1], a[2], i, j)*seamOrient(a[0], a[1], b[2], i, j) > 0 {
			return "coplanar_overlap", 2
		}
		return "", 2
	}
	var sa, sb [3]int
	for k := n; k < 3; k++ {
		sa[k] = seamSide(b[0], b[1], b[2], a[k])
	}
	if sa == [3]int{} {
		return seamCoplanar(a, b, n), n
	}
	if (n == 0 && sa[0] != 0 && sa[0] == sa[1] && sa[0] == sa[2]) || (n == 1 && sa[1]*sa[2] > 0) {
		return "", n
	}
	for k := n; k < 3; k++ {
		sb[k] = seamSide(a[0], a[1], a[2], b[k])
	}
	if (n == 0 && sb[0] != 0 && sb[0] == sb[1] && sb[0] == sb[2]) || (n == 1 && sb[1]*sb[2] > 0) {
		return "", n
	}
	hit := false
	if n == 1 {
		hit = seamSegment(a[1], a[2], sa[1], sa[2], b) || seamSegment(b[1], b[2], sb[1], sb[2], a)
	} else {
		for k := range 3 {
			j := (k + 1) % 3
			if seamSegment(a[k], a[j], sa[k], sa[j], b) || seamSegment(b[k], b[j], sb[k], sb[j], a) {
				hit = true
				break
			}
		}
	}
	if !hit {
		return "", n
	}
	if seamHasPosNeg(sa) && seamHasPosNeg(sb) {
		if n == 1 {
			return "crossing", n
		}
		x, y := seamTriangle{a: a[0], b: a[1], c: a[2]}, seamTriangle{a: b[0], b: b[1], c: b[2]}
		axis := dropAxis(cross(cross(sub(a[1], a[0]), sub(a[2], a[0])), cross(sub(b[1], b[0]), sub(b[2], b[0]))))
		for k := range 3 {
			lo, hi, ok := seamTriPlaneCoordRatEndpoints(x, y, sa, (axis+k)%3)
			l, h, valid := seamTriPlaneCoordRatEndpoints(y, x, sb, (axis+k)%3)
			if !ok || !valid {
				continue
			}
			if hi.Cmp(l) > 0 && h.Cmp(lo) > 0 {
				return "crossing", n
			}
			return "contact", n
		}
		return "contact", n
	}
	return "contact", n
}

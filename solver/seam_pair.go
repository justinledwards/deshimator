package solver

import (
	"math"
)

// FoldPair identifies a non-simplex intersection or near contact.
// A legal intersection is exactly the common indexed vertex or edge.
// Even two triangles sharing an index can intersect elsewhere.
type FoldPair struct {
	A, B int
	Kind string
}

func seamSide(a, b, c, d Vec) int {
	// Zero on an axis-aligned plane is common on CAD facets.
	for k := range 3 {
		if a[k] == b[k] && a[k] == c[k] && a[k] == d[k] {
			return 0
		}
	}
	u, v, w := sub(b, a), sub(c, a), sub(d, a)
	x, y, z := u[0]*v[1], u[0]*v[2], u[1]*v[2]
	r, s, t := u[1]*v[0], u[2]*v[0], u[2]*v[1]
	stageInc(scSeamSide)
	det := (x-r)*w[2] + (s-y)*w[1] + (z-t)*w[0]
	m := (math.Abs(x)+math.Abs(r))*math.Abs(w[2]) + (math.Abs(s)+math.Abs(y))*math.Abs(w[1]) + (math.Abs(z)+math.Abs(t))*math.Abs(w[0])
	if math.Abs(det) > 1e-14*m {
		return signFloat(det)
	}
	stageInc(scSeamSideRat)
	return orient3dExactSignDyadic(a, b, c, d)
}

func seamOrient(a, b, c Vec, i, j int) int {
	stageInc(scSeamOrient)
	x, y := (b[i]-a[i])*(c[j]-a[j]), (b[j]-a[j])*(c[i]-a[i])
	if math.Abs(x-y) > 1e-14*(math.Abs(x)+math.Abs(y)) {
		return signFloat(x - y)
	}
	if a[i] == b[i] && a[i] == c[i] || a[j] == b[j] && a[j] == c[j] || a == b || a == c || b == c {
		return 0
	}
	stageInc(scSeamOrientRat)
	return orient2dRatValue(a[i], a[j], b[i], b[j], c[i], c[j]).Sign()
}

// For coplanar convex triangles test each edge's supporting half plane.
// An overlap with positive area has no separating (even tangent) line.
func seamCoplanar(a, b [3]Vec, skip int) string {
	i, j := planeAxes(dropAxis(cross(sub(a[1], a[0]), sub(a[2], a[0]))))
	touch := false
	for range 2 {
		for k := range 3 {
			p, q, r := a[k], a[(k+1)%3], a[(k+2)%3]
			o := seamOrient(p, q, r, i, j)
			if o == 0 {
				return "degenerate"
			}
			side := -1
			for _, v := range b {
				side = max(side, o*seamOrient(p, q, v, i, j))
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
		a, b = b, a
	}
	if !touch {
		return "coplanar_overlap"
	}
	if skip == 0 {
		return "contact"
	}
	if skip == 1 {
		// The only possible extra contact is a segment along incident rays.
		for _, p := range a[1:] {
			for _, q := range b[1:] {
				if seamOrient(a[0], p, q, i, j) == 0 && dot(sub(p, a[0]), sub(q, a[0])) > 0 {
					return "contact"
				}
			}
		}
	}
	return ""
}

func seamSegment(p, q Vec, sp, sq int, t [3]Vec) bool {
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
		// The last separating axis is perpendicular to the segment.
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

func seamConflict(A, B tri) string {
	stageInc(scSeamConflict)
	if !overlap(A.box, B.box) {
		return ""
	}
	a, b := [3]Vec{A.a, A.b, A.c}, [3]Vec{B.a, B.b, B.c}
	// Move the common simplex to the beginning of each triangle.
	n := 0
	for i := 0; i < 3; i++ {
		for j := n; j < 3; j++ {
			if a[i] != b[j] {
				continue
			}
			a[n], a[i] = a[i], a[n]
			b[n], b[j] = b[j], b[n]
			n++
			break
		}
	}
	if n == 3 {
		return "duplicate"
	}
	if n == 2 {
		if seamSide(a[0], a[1], a[2], b[2]) != 0 {
			return ""
		}
		i, j := planeAxes(dropAxis(cross(sub(a[1], a[0]), sub(a[2], a[0]))))
		if seamOrient(a[0], a[1], a[2], i, j)*seamOrient(a[0], a[1], b[2], i, j) > 0 {
			return "coplanar_overlap"
		}
		return ""
	}
	var sa, sb [3]int
	for k := n; k < 3; k++ {
		sa[k] = seamSide(b[0], b[1], b[2], a[k])
	}
	if sa == [3]int{} {
		return seamCoplanar(a, b, n)
	}
	if (n == 0 && sa[0] != 0 && sa[0] == sa[1] && sa[0] == sa[2]) || (n == 1 && sa[1]*sa[2] > 0) {
		return ""
	}
	for k := n; k < 3; k++ {
		sb[k] = seamSide(a[0], a[1], a[2], b[k])
	}
	if (n == 0 && sb[0] != 0 && sb[0] == sb[1] && sb[0] == sb[2]) || (n == 1 && sb[1]*sb[2] > 0) {
		return ""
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
		return ""
	}
	if seamHasPosNeg(sa) && seamHasPosNeg(sb) {
		if n == 1 {
			return "crossing"
		}
		// A single endpoint of contact can straddle both supporting planes.
		// Require a positive-length common chord before calling it a crossing.
		x, y := seamTriangle{a: a[0], b: a[1], c: a[2]}, seamTriangle{a: b[0], b: b[1], c: b[2]}
		axis := dropAxis(cross(seamCross(A), seamCross(B)))
		for k := range 3 {
			lo, hi, ok := seamTriPlaneCoordRatEndpoints(x, y, sa, (axis+k)%3)
			l, h, valid := seamTriPlaneCoordRatEndpoints(y, x, sb, (axis+k)%3)
			if !ok || !valid {
				continue
			}
			if hi.Cmp(l) > 0 && h.Cmp(lo) > 0 {
				return "crossing"
			}
			return "contact"
		}
		return "unresolved"
	}
	return "contact"
}

// seamPlaneSeparated proves that every point of q is farther than near from
// the supporting plane of plane, using a conservative floating error bound
// derived from the same magnitude/difference bound as orient3dSign. A true
// result is a safe lower bound on triangle-triangle distance; ambiguous or
// mixed-side configurations return false and take the exact distance path.
func seamPlaneSeparated(plane, q tri, near float64) bool {
	n := seamCross(plane)
	nn := norm(n)
	if nn == 0 || !finite(nn) {
		return false
	}
	m := 0.0
	em := 0.0
	for _, p := range [3]Vec{plane.a, plane.b, plane.c} {
		for k := range 3 {
			m = max(m, math.Abs(p[k]))
		}
	}
	for _, p := range [3]Vec{plane.a, plane.b, plane.c} {
		for k := range 3 {
			em = max(em, math.Abs(p[k]-plane.a[k]))
		}
	}
	for _, p := range [3]Vec{q.a, q.b, q.c} {
		for k := range 3 {
			m = max(m, math.Abs(p[k]))
			em = max(em, math.Abs(p[k]-plane.a[k]))
		}
	}
	bound := 1e-12 * (m*em*em + em*em*em)
	pos, neg := false, false
	minAbs := math.Inf(1)
	for _, p := range [3]Vec{q.a, q.b, q.c} {
		v := orient3dValue(plane.a, plane.b, plane.c, p)
		if !finite(v) {
			return false
		}
		if v > bound {
			pos = true
		} else if v < -bound {
			neg = true
		} else {
			return false
		}
		if pos && neg {
			return false
		}
		minAbs = min(minAbs, math.Abs(v)-bound)
	}
	if minAbs <= 0 || pos == neg {
		return false
	}
	nUpper := nn*(1+1e-12) + 1e-12*em*em
	return minAbs/nUpper > near
}

func seamCheck(a, b tri, near float64) string {
	stageInc(scSeamCheck)
	if sourceBoxDistanceSq(a.box, b.box) > near*near {
		return ""
	}
	if k := seamConflict(a, b); k != "" {
		return k
	}
	if near > 0 {
		for _, x := range a.ids {
			for _, y := range b.ids {
				if x == y {
					return ""
				}
			}
		}
		stageInc(scSeamNearChecks)
		if seamPlaneSeparated(a, b, near) || seamPlaneSeparated(b, a, near) {
			stageInc(scSeamNearPlaneRejected)
			return ""
		}
		if sourceTriTriDistanceSq(a, b) <= near*near {
			return "near_contact"
		}
	}
	return ""
}

func seamPairs(t *tree, limit int, near float64) []FoldPair {
	return seamPairsExcept(t, limit, near, nil)
}

// Truly collapsed facets have no supporting plane. During source
// diagnosis they are already counted separately. Never omit nonzero
// slivers or exclude a pair merely because it shares a vertex.
func seamPairsExcept(t *tree, limit int, near float64, collapsed []bool) []FoldPair {
	stageInc(scSeamPairs)
	var out []FoldPair
	for i, a := range t.t {
		if collapsed != nil && collapsed[i] {
			continue
		}
		var walk func(n *node)
		walk = func(n *node) {
			if n == nil || sourceBoxDistanceSq(a.box, n.box) > near*near || len(out) >= limit {
				return
			}
			if n.left != nil {
				walk(n.left)
				walk(n.right)
				return
			}
			for _, j := range n.triangles {
				if j > i && (collapsed == nil || !collapsed[j]) {
					stageInc(scSeamPairsTriTests)
					if kind := seamCheck(a, t.t[j], near); kind != "" {
						out = append(out, FoldPair{i, j, kind})
					}
				}
			}
		}
		walk(t.root)
		if len(out) >= limit {
			break
		}
	}
	return out
}

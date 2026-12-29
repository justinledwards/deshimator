package solver

import (
	"math"
	"slices"
)

// EdgeWeights are an optional, source-independent predictor. The complete
// coefficient vector is included in any recipe that depends on it.
type EdgeWeights [14]float64
type EdgeObservation struct {
	X                                                                 EdgeWeights
	BeforeF, AfterF, BeforeR, AfterR, BeforeSigned, AfterSigned, Turn float64
	Illegal                                                           bool
}
type EdgeStudy struct {
	ref                      *tree
	Seen, Proposed, Executed int
	Observe                  func(EdgeObservation)
}

func NewEdgeStudy(original Scan, fn func(EdgeObservation)) (*EdgeStudy, error) {
	ref, _, err := Normalize(original)
	if err != nil {
		return nil, err
	}
	return &EdgeStudy{ref: makeTree(ref.Position, ref.Index), Observe: fn}, nil
}

// nearestSigned returns the nearest point and its oriented, local plane
// residual. A point on an edge gets the normal of the first nearest face.
func (t *tree) nearestSigned(p Vec) (Vec, float64) {
	best := math.Inf(1)
	var hit tri
	var visit func(*node)
	visit = func(n *node) {
		if n == nil || boxDistance(p, n.box) >= best {
			return
		}
		if n.left == nil {
			for _, i := range n.triangles {
				q := t.t[i]
				if d := triDistance(p, q); d < best {
					best, hit = d, q
				}
			}
			return
		}
		if boxDistance(p, n.left.box) < boxDistance(p, n.right.box) {
			visit(n.left)
			visit(n.right)
		} else {
			visit(n.right)
			visit(n.left)
		}
	}
	visit(t.root)
	a, b, c := hit.a, hit.b, hit.c
	u, v, w := sub(b, a), sub(c, a), sub(p, a)
	normal := unit(cross(u, v))
	signed := dot(w, normal)
	proj := sub(p, mul(normal, signed))
	aa, bb, cc, d, e := dot(u, u), dot(u, v), dot(v, v), dot(u, w), dot(v, w)
	det := aa*cc - bb*bb
	if det > 1e-15 {
		s, r := (cc*d-bb*e)/det, (aa*e-bb*d)/det
		if s >= 0 && r >= 0 && s+r <= 1 {
			return proj, signed
		}
	}
	best = math.Inf(1)
	for _, seg := range [3][2]Vec{{a, b}, {b, c}, {c, a}} {
		d := sub(seg[1], seg[0])
		t := min(1., max(0., dot(sub(p, seg[0]), d)/max(1e-30, dot(d, d))))
		q := add(seg[0], mul(d, t))
		if x := dot(sub(q, p), sub(q, p)); x < best {
			proj, best = q, x
		}
	}
	return proj, signed
}

// SignedResiduals samples output triangle interiors against the true
// source in object space. These diagnostics never replace a solver gate.
func SignedResiduals(src Scan, out Mesh, n int) (mean, negative, positive float64) {
	if n <= 0 || len(src.Index) < 3 || len(out.Index) < 3 {
		return
	}
	ref := makeTree(src.Position, src.Index)
	a := make([]float64, n)
	for i, p := range areaPoints(triangleList(out.Position, out.Index), n, 41789) {
		_, a[i] = ref.nearestSigned(p.p)
		mean += a[i]
	}
	slices.Sort(a)
	return mean / float64(n), a[n/20], a[n*19/20]
}

// All predictors use only the reconstruction and accumulated plane quadrics.
// No source sample, source normal or training reference enters replay.
func localFeatures(v candidate, p []Vec, adj [][]int, normals []Vec, ext []bool) EdgeWeights {
	a, b := v.a, v.b
	d := sub(p[b], p[a])
	l := norm(d)
	n, m := normals[a], normals[b]
	bend := norm(sub(n, m))
	tangent := math.Abs(dot(d, n)) + math.Abs(dot(d, m))
	sag := dot(d, sub(m, n))
	area := v.q[0] + v.q[4] + v.q[7]
	va, vb := len(adj[a]), len(adj[b])
	border := 0.
	if ext[a] || ext[b] {
		border = 1
	}
	mid := 0.
	if v.p != p[a] && v.p != p[b] {
		mid = 1
	}
	// Logs put edge and quadric scales in comparable ranges without
	// implicitly favoring a high-valence neighborhood.
	return EdgeWeights{
		math.Log(1e-14 + v.e), math.Log(1e-14 + area),
		math.Log(1e-8 + l), math.Log(1e-7 + bend), math.Log(1e-8 + tangent),
		sag / (l + 1e-8), float64(va + vb), math.Abs(float64(va - vb)), mid, border,
		bend, math.Abs(dot(d, add(n, m))) / (l + 1e-8), math.Log(1e-7 + math.Abs(sag)), l,
	}
}
func (w *EdgeWeights) Rank(x EdgeWeights) float64 {
	score := 0.
	for k, v := range x {
		score += v * w[k]
	}
	return score
}
func orderEdges(p []Vec, f [][3]int, inc, adj [][]int, ext []bool, cs []candidate, c SimplifyConfig, round int) {
	if len(cs) == 0 {
		return
	}
	study := c.Study
	if study != nil {
		study.Seen += len(cs)
	}
	record := study != nil && study.Observe != nil && round%3 == 0
	if c.Order == nil && !record {
		return
	}
	ns := make([]Vec, len(p))
	for _, face := range f {
		a, b, d := face[0], face[1], face[2]
		normal := cross(sub(p[b], p[a]), sub(p[d], p[a]))
		ns[a] = add(ns[a], normal)
		ns[b] = add(ns[b], normal)
		ns[d] = add(ns[d], normal)
	}
	for i, n := range ns {
		ns[i] = unit(n)
	}
	step := max(1, len(cs)/64)
	for i, v := range cs {
		chosen := record && i%step == step/2
		if !chosen && c.Order == nil {
			continue
		}
		x := localFeatures(v, p, adj, ns, ext)
		if chosen {
			study.Observe(study.inspect(v, p, f, inc, c.MinDot, x))
		}
		// e has already passed the original guard and is subsequently
		// used exclusively for sorting.
		if c.Order != nil {
			cs[i].e = c.Order.Rank(x)
		}
	}
}

// Measure training examples on the actual candidate stream before conflict
// resolution. Compare both fans to the same source samples, and compare
// both sets of triangle centroids to true nearest points on the input.
func (s *EdgeStudy) inspect(v candidate, p []Vec, f [][3]int, inc [][]int, limit float64, x EdgeWeights) EdgeObservation {
	o := EdgeObservation{X: x}
	var before, after []tri
	for _, a := range [2]int{v.a, v.b} {
		for _, k := range inc[a] {
			face := f[k]
			both := contains(face[:], v.a) && contains(face[:], v.b)
			if both && a == v.b {
				continue
			}
			q := tri{a: p[face[0]], b: p[face[1]], c: p[face[2]]}
			before = append(before, q)
			if both {
				continue
			}
			nq := q
			if face[0] == a {
				nq.a = v.p
			}
			if face[1] == a {
				nq.b = v.p
			}
			if face[2] == a {
				nq.c = v.p
			}
			u := cross(sub(q.b, q.a), sub(q.c, q.a))
			w := cross(sub(nq.b, nq.a), sub(nq.c, nq.a))
			d := dot(unit(u), unit(w))
			o.Turn = max(o.Turn, 1-d)
			if norm(w) < 1e-7 || d < limit {
				o.Illegal = true
			}
			after = append(after, nq)
		}
	}
	if len(after) == 0 {
		o.Illegal = true
		return o
	}
	distance := func(q Vec, fan []tri) float64 {
		r := math.Inf(1)
		for _, t := range fan {
			r = min(r, triDistance(q, t))
		}
		return math.Sqrt(r)
	}
	for j, fan := range [][]tri{before, after} {
		var sign, err float64
		for _, t := range fan {
			pt := mul(add(t.a, add(t.b, t.c)), 1./3)
			closest, res := s.ref.nearestSigned(pt)
			sign += res
			err = max(err, norm(sub(pt, closest)))
			if j == 0 {
				o.BeforeF = max(o.BeforeF, distance(closest, before))
				o.AfterF = max(o.AfterF, distance(closest, after))
			}
		}
		if j == 0 {
			o.BeforeSigned = sign / float64(len(fan))
			o.BeforeR = err
		} else {
			o.AfterSigned = sign / float64(len(fan))
			o.AfterR = err
		}
	}
	return o
}

// Try a regularized minimizer near the edge midpoint as a separate
// deterministic ablation. The original link, error and flip guards apply.
func relocateEdge(q quadric, a, b, p Vec, e float64) (Vec, float64) {
	mid := mul(add(a, b), .5)
	tr := q[0] + q[4] + q[7]
	if tr <= 1e-13 {
		return p, e
	}
	lam := tr * .00025
	x := Vec{q[0] + lam, q[1], q[2]}
	y := Vec{q[1], q[4] + lam, q[5]}
	z := Vec{q[2], q[5], q[7] + lam}
	rhs := sub(mul(mid, lam), Vec{q[3], q[6], q[8]})
	r := cross(y, z)
	det := dot(x, r)
	if det <= 0 {
		return p, e
	}
	m := mul(Vec{dot(r, rhs), dot(cross(z, x), rhs), dot(cross(x, y), rhs)}, 1/det)
	delta := sub(m, mid)
	radius := .42 * norm(sub(a, b))
	if l := norm(delta); l > radius {
		m = add(mid, mul(delta, radius/l))
	}
	if value := qerr(q, m); value < e {
		return m, value
	}
	return p, e
}

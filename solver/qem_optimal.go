package solver

import "math"

// Explicit rounding prevents a fused multiply-add on arm64 changing
// the order of near-tied collapses relative to WASM and amd64.
func qemDot(a, b Vec) float64 { return float64(a[0]*b[0]) + float64(a[1]*b[1]) + float64(a[2]*b[2]) }

func qemPlane(p, q, r Vec) (float64, [4]float64) {
	a, b := sub(q, p), sub(r, p)
	var n Vec
	for i := range 3 {
		j, k := (i+1)%3, (i+2)%3
		n[i] = float64(a[j]*b[k]) - float64(a[k]*b[j])
	}
	l := math.Sqrt(qemDot(n, n))
	if l > 0 {
		for i := range n {
			n[i] /= l
		}
	}
	return l / 2, [4]float64{n[0], n[1], n[2], -qemDot(n, p)}
}

// SimplifyPlacementStats measures opt-in analytic optimal QEM placement.
// MaxMoveAbsolute is in normalized source coordinates; MaxMoveRelative is the
// same displacement divided by the collapsed edge length.
type SimplifyPlacementStats struct {
	OptimalComputed    int
	OptimalUsed        int
	OptimalFallback    int
	OptimalAlternative int
	MaxMoveAbsolute    float64
	MaxMoveRelative    float64
}

type qemEigenPair struct {
	val float64
	vec Vec
}

// eigSym3Jacobi diagonalizes a symmetric 3x3 matrix deterministically.
func eigSym3Jacobi(a [3][3]float64) [3]qemEigenPair {
	m := a
	v := [3][3]float64{{1, 0, 0}, {0, 1, 0}, {0, 0, 1}}
	scale := 0.0
	for i := 0; i < 3; i++ {
		scale = max(scale, math.Abs(m[0][0]), math.Abs(m[1][1]), math.Abs(m[2][2]))
	}
	if scale == 0 {
		return [3]qemEigenPair{{0, Vec{1, 0, 0}}, {0, Vec{0, 1, 0}}, {0, Vec{0, 0, 1}}}
	}
	for iter := 0; iter < 16; iter++ {
		p, q := 0, 1
		best := math.Abs(m[0][1])
		if x := math.Abs(m[0][2]); x > best {
			p, q, best = 0, 2, x
		}
		if x := math.Abs(m[1][2]); x > best {
			p, q, best = 1, 2, x
		}
		if best <= 1e-15*scale {
			break
		}
		c, s := qemRotation(2*m[p][q], m[p][p]-m[q][q])
		// A <- J^T A J with J[p][p]=J[q][q]=c, J[p][q]=-s, J[q][p]=s.
		var t [3][3]float64
		for i := 0; i < 3; i++ {
			for j := 0; j < 3; j++ {
				t[i][j] = m[i][j]
			}
		}
		rotate := func(a, b float64) (float64, float64) {
			return float64(c*a) + float64(s*b), float64(-s*a) + float64(c*b)
		}
		for i := range 3 {
			t[i][p], t[i][q] = rotate(t[i][p], t[i][q])
		}
		for j := range 3 {
			t[p][j], t[q][j] = rotate(t[p][j], t[q][j])
		}
		// Preserve exact symmetry against round-off.
		for i := 0; i < 3; i++ {
			for j := i + 1; j < 3; j++ {
				x := .5 * (t[i][j] + t[j][i])
				t[i][j], t[j][i] = x, x
			}
		}
		m = t
		for i := 0; i < 3; i++ {
			v[i][p], v[i][q] = rotate(v[i][p], v[i][q])
		}
	}
	var out [3]qemEigenPair
	for k := 0; k < 3; k++ {
		out[k] = qemEigenPair{val: m[k][k], vec: Vec{v[0][k], v[1][k], v[2][k]}}
	}
	// Deterministic order: descending eigenvalue, then lexicographic vector.
	for i := 0; i < 3; i++ {
		for j := i + 1; j < 3; j++ {
			less := out[j].val > out[i].val
			if out[j].val == out[i].val {
				for c := 0; c < 3; c++ {
					if out[j].vec[c] != out[i].vec[c] {
						less = out[j].vec[c] > out[i].vec[c]
						break
					}
				}
			}
			if less {
				out[i], out[j] = out[j], out[i]
			}
		}
	}
	return out
}

func quadricMatrix(q quadric) ([3][3]float64, Vec) {
	a := [3][3]float64{{q[0], q[1], q[2]}, {q[1], q[4], q[5]}, {q[2], q[5], q[7]}}
	b := Vec{q[3], q[6], q[8]}
	return a, b
}

// optimalQuadricPoint minimizes p^T A p + 2 b^T p over the accumulated plane
// quadric. Rank-deficient systems use the closest point to anchor on the
// minimizer manifold (plane/line/corner) via a deterministic symmetric
// eigendecomposition and scale-relative rank threshold. The result is then
// clamped to a trust sphere of radius trustRel*edgeLen around anchor.
func optimalQuadricPoint(q quadric, anchor Vec, edgeLen, trustRel float64) (Vec, bool) {
	a, b := quadricMatrix(q)
	eig := eigSym3Jacobi(a)
	maxEig := eig[0].val
	if !finite(maxEig) || maxEig <= 0 {
		return Vec{}, false
	}
	tol := 1e-10 * maxEig
	// Small negative eigenvalues from round-off belong to the nullspace.
	rank := 0
	for _, e := range eig {
		if e.val > tol {
			rank++
		}
	}
	if rank == 0 {
		return Vec{}, false
	}
	p := Vec{}
	for _, e := range eig {
		if e.val > tol {
			coef := -qemDot(e.vec, b) / e.val
			p = add(p, mul(e.vec, coef))
		}
	}
	// Nullspace coordinates: anchor the minimum manifold at the edge midpoint.
	// Gram-Schmidt against the range vectors keeps numerical orthogonality.
	for _, e := range eig {
		if e.val <= tol {
			p = add(p, mul(e.vec, qemDot(e.vec, sub(anchor, p))))
		}
	}
	if trustRel <= 0 {
		trustRel = .75
	}
	radius := trustRel * edgeLen
	d := sub(p, anchor)
	if l := math.Sqrt(qemDot(d, d)); l > radius && l > 0 {
		p = add(anchor, mul(d, radius/l))
	}
	if !finite(p[0]) || !finite(p[1]) || !finite(p[2]) {
		return Vec{}, false
	}
	return p, true
}

// quadricScore evaluates the analytic quadratic form at p and reports whether
// it is finite and non-negative within float round-off.
func quadricScore(q quadric, p Vec) (float64, bool) {
	e := qerr(q, p)
	if !finite(e) {
		return 0, false
	}
	return e, true
}

package solver

import "math"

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
		theta := .5 * math.Atan2(2*m[p][q], m[p][p]-m[q][q])
		c, s := math.Cos(theta), math.Sin(theta)
		// A <- J^T A J with J[p][p]=J[q][q]=c, J[p][q]=-s, J[q][p]=s.
		var t [3][3]float64
		for i := 0; i < 3; i++ {
			for j := 0; j < 3; j++ {
				t[i][j] = m[i][j]
			}
		}
		colP := [3]float64{c*t[0][p] + s*t[0][q], c*t[1][p] + s*t[1][q], c*t[2][p] + s*t[2][q]}
		colQ := [3]float64{-s*t[0][p] + c*t[0][q], -s*t[1][p] + c*t[1][q], -s*t[2][p] + c*t[2][q]}
		for i := 0; i < 3; i++ {
			t[i][p], t[i][q] = colP[i], colQ[i]
		}
		for j := 0; j < 3; j++ {
			rp := c*t[p][j] + s*t[q][j]
			rq := -s*t[p][j] + c*t[q][j]
			t[p][j], t[q][j] = rp, rq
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
			viP, viQ := v[i][p], v[i][q]
			v[i][p], v[i][q] = c*viP+s*viQ, -s*viP+c*viQ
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
			coef := -dot(e.vec, b) / e.val
			p = add(p, mul(e.vec, coef))
		}
	}
	// Nullspace coordinates: anchor the minimum manifold at the edge midpoint.
	// Gram-Schmidt against the range vectors keeps numerical orthogonality.
	for _, e := range eig {
		if e.val <= tol {
			p = add(p, mul(e.vec, dot(e.vec, sub(anchor, p))))
		}
	}
	if trustRel <= 0 {
		trustRel = .75
	}
	radius := trustRel * edgeLen
	d := sub(p, anchor)
	if l := norm(d); l > radius && l > 0 {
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

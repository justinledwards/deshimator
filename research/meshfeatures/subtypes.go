package meshfeatures

import (
	"cmp"
	"math"
	"slices"
	"sort"
)

// SubtypeNames returns the canonical ordered vocabulary for Report.FaceSubtype.
func SubtypeNames() []string {
	return []string{
		"analytic",
		"near_planar",
		"quadratic_elliptic",
		"quadratic_hyperbolic",
		"quadratic_parabolic",
		"cubic",
		"extruded_profile",
		"ruled_loft",
		"axisymmetric",
		"blend_ribbon",
		"transition_ribbon",
		"stitch_ribbon",
		"unresolved_freeform",
		"unresolved",
	}
}

const (
	stAnalytic int = iota
	stNearPlanar
	stQuadElliptic
	stQuadHyperbolic
	stQuadParabolic
	stCubic
	stExtrudedProfile
	stRuledLoft
	stAxisymmetric
	stBlendRibbon
	stTransitionRibbon
	stStitchRibbon
	stUnresolvedFreeform
	stUnresolved
)

func subtypeIndex(name string) int {
	for i, s := range SubtypeNames() {
		if s == name {
			return i
		}
	}
	return stUnresolvedFreeform
}

// LocalFrame is a rotation-, translation-, scale-, and order-invariant
// orthonormal frame centered on a freeform patch. Height polynomials evaluate
// z(u,v) = N·(p-Origin)/Scale as a function of (U·(p-Origin)/Scale, V·(p-Origin)/Scale).
// For axisymmetric models, N is the revolution axis and Origin lies on that axis.
type LocalFrame struct {
	Origin Vec     `json:"origin"`
	U      Vec     `json:"u"`
	V      Vec     `json:"v"`
	N      Vec     `json:"n"`
	Scale  float64 `json:"scale"`
}

// SubtypeHypothesis records one evaluated candidate surface family with
// independent 80/20 held-out area-weighted error metrics and parsimony gain.
type SubtypeHypothesis struct {
	Kind            string      `json:"kind"`
	Params          int         `json:"params"`
	Accepted        bool        `json:"accepted"`
	Confidence      float64     `json:"confidence"`
	HeldOutRMS      float64     `json:"heldOutRms"`
	HeldOutP95      float64     `json:"heldOutP95"`
	MaxError        float64     `json:"maxError"`
	RelHeldOutP95   float64     `json:"relHeldOutP95"`
	NormalAgreement float64     `json:"normalAgreement"`
	SimplerGain     float64     `json:"simplerGain,omitempty"`
	Reason          string      `json:"reason,omitempty"`
	Coefficients    []float64   `json:"coefficients,omitempty"`
	Direction       Vec         `json:"direction,omitempty"`
	Frame           *LocalFrame `json:"frame,omitempty"`
}

// FreeformSubpatch is one coherent parent or ribbon sub-patch discovered
// inside a broad freeform region without altering Region.Surface or Region.Model.
type FreeformSubpatch struct {
	ID                 int                 `json:"id"`
	Kind               string              `json:"kind"`
	Faces              int                 `json:"faces"`
	FaceIDs            []int               `json:"-"`
	Area               float64             `json:"area"`
	AreaFraction       float64             `json:"areaFraction"`
	Confidence         float64             `json:"confidence"`
	Frame              *LocalFrame         `json:"frame,omitempty"`
	Winner             *SubtypeHypothesis  `json:"winner,omitempty"`
	Hypotheses         []SubtypeHypothesis `json:"hypotheses,omitempty"`
	AdjacentSubpatches []int               `json:"adjacentSubpatches,omitempty"`
	AdjacentRegions    []int               `json:"adjacentRegions,omitempty"`
}

// SurfaceSubtype attaches compact freeform subtype classification, ranked
// competing hypotheses, and optional subpatch decomposition to a freeform Region.
type SurfaceSubtype struct {
	Kind        string              `json:"kind"`
	Confidence  float64             `json:"confidence"`
	CoveredFrac float64             `json:"coveredFraction"`
	Frame       *LocalFrame         `json:"frame,omitempty"`
	Winner      *SubtypeHypothesis  `json:"winner,omitempty"`
	Hypotheses  []SubtypeHypothesis `json:"hypotheses,omitempty"`
	Subpatches  []FreeformSubpatch  `json:"subpatches,omitempty"`
}

// SubtypeStats summarizes mesh-wide freeform subtype coverage for diagnostics.
type SubtypeStats struct {
	FreeformArea           float64            `json:"freeformArea"`
	ClassifiedFreeformArea float64            `json:"classifiedFreeformArea"`
	ClassifiedFreeformFrac float64            `json:"classifiedFreeformFraction"`
	AreaBySubtype          map[string]float64 `json:"areaBySubtype"`
	AreaFractionBySubtype  map[string]float64 `json:"areaFractionBySubtype"`
	SubpatchCount          int                `json:"subpatchCount"`
}

// polyLS solves weighted least squares up to 10 parameters on stack with tiny
// Tikhonov regularization for numerical stability on degenerate basis columns.
type polyLS [10][11]float64

func (s *polyLS) add(row []float64, y, w float64) {
	n := len(row)
	for i := range n {
		wi := w * row[i]
		for j := i; j < n; j++ {
			s[i][j] += wi * row[j]
		}
		s[i][n] += wi * y
	}
}

func (s polyLS) solve(n int) ([]float64, bool) {
	for i := range n {
		for j := range i {
			s[i][j] = s[j][i]
		}
	}
	var scale float64
	for i := range n {
		scale = max(scale, math.Abs(s[i][i]))
	}
	if scale <= 1e-24 || !finite(scale) {
		return nil, false
	}
	for i := range n {
		s[i][i] += 1e-11 * scale
	}
	for k := range n {
		p := k
		for i := k + 1; i < n; i++ {
			if math.Abs(s[i][k]) > math.Abs(s[p][k]) {
				p = i
			}
		}
		if math.Abs(s[p][k]) <= 1e-13*scale {
			return nil, false
		}
		s[k], s[p] = s[p], s[k]
		for i := k + 1; i < n; i++ {
			q := s[i][k] / s[k][k]
			for j := k + 1; j <= n; j++ {
				s[i][j] -= q * s[k][j]
			}
		}
	}
	x := make([]float64, n)
	for i := n - 1; i >= 0; i-- {
		t := s[i][n]
		for j := i + 1; j < n; j++ {
			t -= x[j] * s[i][j]
		}
		x[i] = t / s[i][i]
		if !finite(x[i]) {
			return nil, false
		}
	}
	return x, true
}

type weightedErr struct {
	err float64
	w   float64
}

func weightedStats(samples []weightedErr) (rms, p95, mx float64) {
	if len(samples) == 0 {
		return math.Inf(1), math.Inf(1), math.Inf(1)
	}
	var wsum, sq float64
	for _, s := range samples {
		wsum += s.w
		sq += s.w * s.err * s.err
		mx = max(mx, s.err)
	}
	if wsum <= 0 {
		return math.Inf(1), math.Inf(1), math.Inf(1)
	}
	rms = math.Sqrt(sq / wsum)
	slices.SortFunc(samples, func(a, b weightedErr) int { return cmp.Compare(a.err, b.err) })
	acc := 0.
	target := 0.95 * wsum
	p95 = samples[len(samples)-1].err
	for _, s := range samples {
		acc += s.w
		if acc >= target {
			p95 = s.err
			break
		}
	}
	return rms, p95, mx
}

// buildLocalFrame builds a rotation-, translation-, scale-, and order-invariant
// right-handed frame (Origin, U, V, N) on face subset ids.
func (m *mesh) buildLocalFrame(ids []int) (LocalFrame, bool) {
	var area float64
	var center, nsum Vec
	for _, i := range ids {
		f := m.f[i]
		area += f.area
		center = center.add(m.mid(i).mul(f.area))
		nsum = nsum.add(f.normal.mul(f.area))
	}
	if area <= 0 || nsum.length() < 1e-9*area {
		return LocalFrame{}, false
	}
	center = center.mul(1 / area)
	n := nsum.unit()
	// Check single-valued graph admissibility (no severe overhang).
	for _, i := range ids {
		if m.f[i].normal.dot(n) < 0.30 {
			return LocalFrame{}, false
		}
	}
	// Tangent-plane PCA for rotation-invariant U, V.
	var cov matrix
	for _, i := range ids {
		f := m.f[i]
		w := f.area / (3 * area)
		for _, vi := range f.v {
			t := m.p[vi].sub(center).reject(n)
			cov.outer(t, w)
		}
	}
	vecs, vals := cov.eigen()
	u := vecs[2].reject(n).unit()
	if u.length() < 0.5 || vals[2] <= 1e-20*m.size*m.size {
		u, _ = n.basis()
	}
	// Canonicalize sign of U by 3rd moment along U (rotation-invariant when asymmetric).
	var m3, m3v float64
	v := n.cross(u).unit()
	for _, i := range ids {
		f := m.f[i]
		q := m.mid(i).sub(center)
		xu, xv := q.dot(u), q.dot(v)
		m3 += f.area * xu * xu * xu
		m3v += f.area * xv * xv * xv
	}
	thresh := 1e-12 * area * math.Pow(math.Sqrt(max(vals[2], 1e-20)), 3)
	if m3 < -thresh {
		u = u.mul(-1)
		v = n.cross(u).unit()
	} else if math.Abs(m3) <= thresh && m3v < 0 {
		u = u.mul(-1)
		v = n.cross(u).unit()
	}
	scale := 0.
	for _, i := range ids {
		for _, vi := range m.f[i].v {
			q := m.p[vi].sub(center)
			scale = max(scale, math.Abs(q.dot(u)), math.Abs(q.dot(v)))
		}
	}
	if scale <= 1e-10*m.size {
		return LocalFrame{}, false
	}
	return LocalFrame{Origin: center, U: u, V: v, N: n, Scale: scale}, true
}

type patchVert struct {
	u, v, z float64
	w       float64
}

type patchFace struct {
	u, v       float64
	nu, nv, nz float64
	area       float64
}

// collectPatchSamples precomputes local-frame vertex and face coordinates once
// per patch and builds a deterministic, vertex-order- and rotation-invariant
// 80/20 train/holdout partition of unique vertices weighted by incident area.
func (m *mesh) collectPatchSamples(ids []int, fr LocalFrame) ([]patchVert, []patchFace, float64) {
	weights := make(map[int]float64, len(ids))
	faces := make([]patchFace, len(ids))
	invS := 1 / fr.Scale
	var area float64
	for k, i := range ids {
		f := m.f[i]
		area += f.area
		w := f.area / 3
		for _, vi := range f.v {
			weights[vi] += w
		}
		q := m.mid(i).sub(fr.Origin)
		faces[k] = patchFace{
			u:    q.dot(fr.U) * invS,
			v:    q.dot(fr.V) * invS,
			nu:   f.normal.dot(fr.U),
			nv:   f.normal.dot(fr.V),
			nz:   f.normal.dot(fr.N),
			area: f.area,
		}
	}
	verts := make([]patchVert, 0, len(weights))
	for vi, w := range weights {
		q := m.p[vi].sub(fr.Origin)
		verts = append(verts, patchVert{
			u: q.dot(fr.U) * invS,
			v: q.dot(fr.V) * invS,
			z: q.dot(fr.N) * invS,
			w: w,
		})
	}
	// Primary key (r^2, z) is invariant to tangent-plane frame rotations on
	// symmetric domes, with (u, v) breaking ties deterministically.
	quant := func(x float64) int64 { return int64(math.Round(x * 1e5)) }
	slices.SortFunc(verts, func(a, b patchVert) int {
		if qa, qb := quant(a.u*a.u+a.v*a.v), quant(b.u*b.u+b.v*b.v); qa != qb {
			return cmp.Compare(qa, qb)
		}
		if qa, qb := quant(a.z), quant(b.z); qa != qb {
			return cmp.Compare(qa, qb)
		}
		if qa, qb := quant(a.u), quant(b.u); qa != qb {
			return cmp.Compare(qa, qb)
		}
		return cmp.Compare(quant(a.v), quant(b.v))
	})
	return verts, faces, area
}

type polyModel struct {
	fr     LocalFrame
	kind   string
	basis  string // "poly1", "poly2", "poly3", "extrude", "ruled"
	coef   []float64
	rotCos float64 // optional tangent-plane rotation for extrude/ruled
	rotSin float64
}

func (pm polyModel) evalLocal(u0, v0 float64) (f, dfu, dfv float64) {
	u, v := u0, v0
	if pm.basis == "extrude" || pm.basis == "ruled" {
		u = pm.rotCos*u0 + pm.rotSin*v0
		v = -pm.rotSin*u0 + pm.rotCos*v0
	}
	var dfuR, dfvR float64
	c := pm.coef
	switch pm.basis {
	case "poly1":
		f = c[0] + c[1]*u + c[2]*v
		return f, c[1], c[2]
	case "poly2":
		f = c[0] + c[1]*u + c[2]*v + c[3]*u*u + c[4]*u*v + c[5]*v*v
		return f, c[1] + 2*c[3]*u + c[4]*v, c[2] + c[4]*u + 2*c[5]*v
	case "poly3":
		u2, v2 := u*u, v*v
		f = c[0] + c[1]*u + c[2]*v + c[3]*u2 + c[4]*u*v + c[5]*v2 +
			c[6]*u2*u + c[7]*u2*v + c[8]*u*v2 + c[9]*v2*v
		dfu = c[1] + 2*c[3]*u + c[4]*v + 3*c[6]*u2 + 2*c[7]*u*v + c[8]*v2
		dfv = c[2] + c[4]*u + 2*c[5]*v + c[7]*u2 + 2*c[8]*u*v + 3*c[9]*v2
		return f, dfu, dfv
	case "extrude":
		u2 := u * u
		f = c[0] + c[1]*u + c[2]*u2 + c[3]*u2*u
		dfuR = c[1] + 2*c[2]*u + 3*c[3]*u2
		dfvR = 0
	case "ruled":
		u2 := u * u
		u3 := u2 * u
		f = (c[0] + c[1]*u + c[2]*u2 + c[3]*u3) + v*(c[4]+c[5]*u+c[6]*u2+c[7]*u3)
		dfuR = (c[1] + 2*c[2]*u + 3*c[3]*u2) + v*(c[5]+2*c[6]*u+3*c[7]*u2)
		dfvR = c[4] + c[5]*u + c[6]*u2 + c[7]*u3
	}
	dfu = pm.rotCos*dfuR - pm.rotSin*dfvR
	dfv = pm.rotSin*dfuR + pm.rotCos*dfvR
	return f, dfu, dfv
}

func (pm polyModel) eval(p Vec) (dist float64, normal Vec) {
	q := p.sub(pm.fr.Origin)
	invS := 1 / pm.fr.Scale
	u0, v0, z := q.dot(pm.fr.U)*invS, q.dot(pm.fr.V)*invS, q.dot(pm.fr.N)*invS
	f, dfu, dfv := pm.evalLocal(u0, v0)
	invNorm := 1 / math.Sqrt(dfu*dfu+dfv*dfv+1)
	cosSlope := max(0.25, invNorm)
	dist = math.Abs(z-f) * pm.fr.Scale * cosSlope
	normal = pm.fr.N.sub(pm.fr.U.mul(dfu)).sub(pm.fr.V.mul(dfv)).mul(invNorm)
	return dist, normal
}

// evaluatePolyVerts computes 80/20 held-out vertex RMS/P95 and all-vertex
// MaxError using precomputed local coordinates (avoids chordal centroid sagitta
// bias on coarse curved meshes and runs ~15x faster during direction sweeps).
func evaluatePolyVerts(pm polyModel, verts []patchVert) (rms, p95, mx float64) {
	samples := make([]weightedErr, 0, len(verts)/4+1)
	for i, vt := range verts {
		f, dfu, dfv := pm.evalLocal(vt.u, vt.v)
		cosSlope := max(0.25, 1/math.Sqrt(dfu*dfu+dfv*dfv+1))
		d := math.Abs(vt.z-f) * pm.fr.Scale * cosSlope
		mx = max(mx, d)
		if i%5 == 2 {
			samples = append(samples, weightedErr{d, vt.w})
		}
	}
	rms, p95, _ = weightedStats(samples)
	return
}

func evaluatePolyNormals(pm polyModel, faces []patchFace, area float64) float64 {
	if area <= 0 {
		return 0
	}
	cos14 := math.Cos(14 * deg)
	var agreeArea float64
	for _, fc := range faces {
		_, dfu, dfv := pm.evalLocal(fc.u, fc.v)
		invNorm := 1 / math.Sqrt(dfu*dfu+dfv*dfv+1)
		dot := (-dfu*fc.nu - dfv*fc.nv + fc.nz) * invNorm
		if dot >= cos14 {
			agreeArea += fc.area
		}
	}
	return agreeArea / area
}

func fitHeightBasis(verts []patchVert, fr LocalFrame, basis string, theta float64) (polyModel, float64, float64, float64, bool) {
	dim := 0
	switch basis {
	case "poly1":
		dim = 3
	case "poly2":
		dim = 6
	case "poly3":
		dim = 10
	case "extrude":
		dim = 4
	case "ruled":
		dim = 8
	}
	if len(verts) < max(15, dim*3) {
		return polyModel{}, 0, 0, 0, false
	}
	sT, cT := math.Sincos(theta)
	var ls polyLS
	var row [10]float64
	for i, vt := range verts {
		if i%5 == 2 {
			continue
		}
		u, v := vt.u, vt.v
		if basis == "extrude" || basis == "ruled" {
			u = cT*vt.u + sT*vt.v
			v = -sT*vt.u + cT*vt.v
		}
		switch basis {
		case "poly1":
			row[0], row[1], row[2] = 1, u, v
		case "poly2":
			row[0], row[1], row[2], row[3], row[4], row[5] = 1, u, v, u*u, u*v, v*v
		case "poly3":
			u2, v2 := u*u, v*v
			row[0], row[1], row[2] = 1, u, v
			row[3], row[4], row[5] = u2, u*v, v2
			row[6], row[7], row[8], row[9] = u2*u, u2*v, u*v2, v2*v
		case "extrude":
			u2 := u * u
			row[0], row[1], row[2], row[3] = 1, u, u2, u2*u
		case "ruled":
			u2 := u * u
			u3 := u2 * u
			row[0], row[1], row[2], row[3] = 1, u, u2, u3
			row[4], row[5], row[6], row[7] = v, v*u, v*u2, v*u3
		}
		ls.add(row[:dim], vt.z, vt.w)
	}
	coef, ok := ls.solve(dim)
	if !ok {
		return polyModel{}, 0, 0, 0, false
	}
	pm := polyModel{fr: fr, basis: basis, coef: coef, rotCos: cT, rotSin: sT}
	rms, p95, mx := evaluatePolyVerts(pm, verts)
	return pm, rms, p95, mx, finite(p95)
}

func classifyQuadraticKind(coef []float64) string {
	// Hessian of c3*u^2 + c4*u*v + c5*v^2 is [[2*c3, c4], [c4, 2*c5]].
	a, b, c := 2*coef[3], coef[4], 2*coef[5]
	tr := a + c
	disc := math.Hypot(a-c, 2*b)
	l1 := 0.5 * (tr - disc)
	l2 := 0.5 * (tr + disc)
	hi := max(math.Abs(l1), math.Abs(l2))
	lo := min(math.Abs(l1), math.Abs(l2))
	if hi <= 1e-9 || lo < 0.15*hi {
		return "quadratic_parabolic"
	}
	if l1*l2 > 0 {
		return "quadratic_elliptic"
	}
	return "quadratic_hyperbolic"
}

type axisymModel struct {
	origin Vec
	axis   Vec
	zMid   float64
	zScale float64
	coef   []float64 // r(t) = sum_k coef[k] * t^k (len 4 cubic or len 5 quartic)
	inward bool
	sweep  float64
}

func (am axisymModel) eval(p Vec) (dist float64, normal Vec) {
	q := p.sub(am.origin)
	z := q.dot(am.axis)
	t := (z - am.zMid) / am.zScale
	radVec := q.reject(am.axis)
	r := radVec.length()
	c := am.coef
	t2 := t * t
	rFit := c[0] + c[1]*t + c[2]*t2 + c[3]*t2*t
	drdt := c[1] + 2*c[2]*t + 3*c[3]*t2
	if len(c) >= 5 {
		rFit += c[4] * t2 * t2
		drdt += 4 * c[4] * t2 * t
	}
	drdz := drdt / am.zScale
	radialDir := radVec.unit()
	if radialDir.length() < 0.5 {
		radialDir, _ = am.axis.basis()
	}
	normal = radialDir.sub(am.axis.mul(drdz)).unit()
	if am.inward {
		normal = normal.mul(-1)
	}
	cosSlope := 1 / math.Hypot(1, drdz)
	dist = math.Abs(r-rFit) * cosSlope
	return dist, normal
}

// estimateRevolutionAxis solves the exact 3x3 Schur-complement Plücker normal
// intersection problem. Returns axis, point on axis, Schur eigenvalue ratio
// (tiny for exact surfaces of revolution, even hollow/folded ones), and sweep.
func (m *mesh) estimateRevolutionAxis(ids []int) (origin, axis Vec, eigRatio, sweep, span, area float64, ok bool) {
	if len(ids) < 24 {
		return
	}
	var center Vec
	for _, i := range ids {
		area += m.f[i].area
		center = center.add(m.mid(i).mul(m.f[i].area))
	}
	if area <= 0 {
		return
	}
	center = center.mul(1 / area)
	for _, i := range ids {
		for _, vi := range m.f[i].v {
			span = max(span, m.p[vi].sub(center).length())
		}
	}
	if span <= 1e-10*m.size {
		return
	}
	invS := 1 / span

	var A, B, C matrix
	for _, i := range ids {
		f := m.f[i]
		w := f.area / area
		q := m.mid(i).sub(center).mul(invS)
		n := f.normal
		mom := q.cross(n)
		A.outer(mom, w)
		C.outer(n, w)
		for a := range 3 {
			for b := range 3 {
				B[a][b] += w * mom[a] * n[b]
			}
		}
	}
	for i := range 3 {
		C[i][i] += 1e-8
	}
	var X matrix
	for col := range 3 {
		var ls leastSquares
		for r := range 3 {
			ls[r][0], ls[r][1], ls[r][2] = C[r][0], C[r][1], C[r][2]
			ls[r][3] = B[col][r]
		}
		sol, solved := ls.solve(3)
		if !solved {
			return
		}
		X[0][col], X[1][col], X[2][col] = sol[0], sol[1], sol[2]
	}
	var S matrix
	for i := range 3 {
		for j := range 3 {
			v := A[i][j]
			for k := range 3 {
				v -= B[i][k] * X[k][j]
			}
			S[i][j] = v
		}
	}
	for i := range 3 {
		for j := i + 1; j < 3; j++ {
			avg := 0.5 * (S[i][j] + S[j][i])
			S[i][j], S[j][i] = avg, avg
		}
	}
	vecs, vals := S.eigen()
	axis = vecs[0].unit()
	if axis.length() < 0.5 {
		return
	}
	if axis[0] < -1e-9 || (math.Abs(axis[0]) <= 1e-9 && (axis[1] < -1e-9 || (math.Abs(axis[1]) <= 1e-9 && axis[2] < 0))) {
		axis = axis.mul(-1)
	}
	var cVec Vec
	for i := range 3 {
		cVec[i] = -(X[i][0]*axis[0] + X[i][1]*axis[1] + X[i][2]*axis[2])
	}
	origin = center.add(axis.cross(cVec).mul(span))
	denom := max(1e-12, math.Abs(vals[1])+math.Abs(vals[2]))
	eigRatio = math.Abs(vals[0]) / denom
	p := m.patch(ids)
	sweep = p.sweep(&Model{Origin: origin, Axis: axis, Radius: span})
	ok = true
	return
}

// fitAxisymmetric fits a 4-param cubic (or 5-param quartic if needed) meridian
// r(z) around the Plücker-estimated revolution axis with 80/20 held-out
// vertex validation and all-face normal agreement.
func (m *mesh) fitAxisymmetric(ids []int, patchGoal float64) (axisymModel, float64, float64, float64, float64, int, bool) {
	origin, axis, _, sweep, span, area, ok := m.estimateRevolutionAxis(ids)
	if !ok || sweep < 55 {
		return axisymModel{}, 0, 0, 0, 0, 0, false
	}
	return m.fitAxisymmetricWithAxis(ids, origin, axis, sweep, span, area, patchGoal)
}

func (m *mesh) fitAxisymmetricWithAxis(ids []int, origin, axis Vec, sweep, span, area, patchGoal float64) (axisymModel, float64, float64, float64, float64, int, bool) {
	u, v := axis.basis()
	weights := make(map[int]float64, len(ids))
	for _, i := range ids {
		w := m.f[i].area / 3
		for _, vi := range m.f[i].v {
			weights[vi] += w
		}
	}
	type axVert struct {
		z, r, th float64
		w        float64
	}
	av := make([]axVert, 0, len(weights))
	zLo, zHi := math.Inf(1), math.Inf(-1)
	for vi, w := range weights {
		q := m.p[vi].sub(origin)
		z := q.dot(axis)
		rad := q.reject(axis)
		r := rad.length()
		th := math.Atan2(rad.dot(v), rad.dot(u))
		zLo, zHi = min(zLo, z), max(zHi, z)
		av = append(av, axVert{z, r, th, w})
	}
	if zHi-zLo < 0.04*span || len(av) < 16 {
		return axisymModel{}, 0, 0, 0, 0, 0, false
	}
	zMid := 0.5 * (zLo + zHi)
	zScale := 0.5 * (zHi - zLo)
	quant := func(x float64) int64 { return int64(math.Round(x * 1e5)) }
	slices.SortFunc(av, func(a, b axVert) int {
		if qa, qb := quant((a.z-zMid)/zScale), quant((b.z-zMid)/zScale); qa != qb {
			return cmp.Compare(qa, qb)
		}
		if qa, qb := quant(a.r/span), quant(b.r/span); qa != qb {
			return cmp.Compare(qa, qb)
		}
		return cmp.Compare(quant(a.th), quant(b.th))
	})

	tryDegree := func(dim int) (axisymModel, float64, float64, float64, float64, bool) {
		if len(av) < dim*4 {
			return axisymModel{}, 0, 0, 0, 0, false
		}
		var ls polyLS
		var row [5]float64
		for i, pt := range av {
			if i%5 == 2 {
				continue
			}
			t := (pt.z - zMid) / zScale
			t2 := t * t
			row[0], row[1], row[2], row[3] = 1, t, t2, t2*t
			if dim == 5 {
				row[4] = t2 * t2
			}
			ls.add(row[:dim], pt.r, pt.w)
		}
		coef, solved := ls.solve(dim)
		if !solved {
			return axisymModel{}, 0, 0, 0, 0, false
		}
		am := axisymModel{origin: origin, axis: axis, zMid: zMid, zScale: zScale, coef: coef, sweep: sweep}
		var orient float64
		for _, fi := range ids {
			_, n := am.eval(m.mid(fi))
			orient += m.f[fi].area * n.dot(m.f[fi].normal)
		}
		if orient < 0 {
			am.inward = true
		}
		samples := make([]weightedErr, 0, len(av)/4+1)
		var mx float64
		for i, pt := range av {
			t := (pt.z - zMid) / zScale
			t2 := t * t
			rFit := coef[0] + coef[1]*t + coef[2]*t2 + coef[3]*t2*t
			drdt := coef[1] + 2*coef[2]*t + 3*coef[3]*t2
			if dim == 5 {
				rFit += coef[4] * t2 * t2
				drdt += 4 * coef[4] * t2 * t
			}
			cosSlope := 1 / math.Hypot(1, drdt/zScale)
			d := math.Abs(pt.r-rFit) * cosSlope
			mx = max(mx, d)
			if i%5 == 2 {
				samples = append(samples, weightedErr{d, pt.w})
			}
		}
		rms, p95, _ := weightedStats(samples)
		var agreeArea float64
		cos14 := math.Cos(14 * deg)
		for _, fi := range ids {
			f := m.f[fi]
			_, n := am.eval(m.mid(fi))
			if n.dot(f.normal) >= cos14 {
				agreeArea += f.area
			}
		}
		return am, rms, p95, mx, agreeArea / area, finite(p95)
	}

	am4, rms4, p95_4, mx4, na4, ok4 := tryDegree(4)
	if ok4 && p95_4 <= patchGoal && mx4 <= 4.0*patchGoal && na4 >= 0.88 {
		return am4, rms4, p95_4, mx4, na4, 4, true
	}
	if am5, rms5, p95_5, mx5, na5, ok5 := tryDegree(5); ok5 {
		// Accept 5-param quartic meridian only if it meaningfully improves over cubic.
		if !ok4 || p95_5 < 0.72*p95_4 {
			return am5, rms5, p95_5, mx5, na5, 5, true
		}
	}
	if ok4 {
		return am4, rms4, p95_4, mx4, na4, 4, true
	}
	return axisymModel{}, 0, 0, 0, 0, 0, false
}

// fittedPatchResult carries the selected model and ranked competing hypotheses.
type fittedPatchResult struct {
	winner     SubtypeHypothesis
	hypotheses []SubtypeHypothesis
	frame      *LocalFrame
	poly       *polyModel
	axisym     *axisymModel
}

// patchAxisProbeAngles returns candidate ruling/section directions for the
// extruded-profile and ruled-loft fits, expressed in the fitted PCA tangent
// frame. The set combines a dense angular section probe with directions
// measured from the patch itself: its triangle-pattern principal axis, the
// dominant direction of face-normal variation (a principal-curvature proxy),
// and the principal direction of the measured boundary/guide edges. Because
// every candidate is derived in an intrinsic frame, the probe is invariant to
// rigid transforms, translation, scale and vertex/triangle order.
func (m *mesh) patchAxisProbeAngles(ids []int, fr LocalFrame, regionPattern *TrianglePattern) []float64 {
	angles := make([]float64, 0, 28)
	const probes = 18
	for k := 0; k < probes; k++ {
		angles = append(angles, math.Pi*float64(k)/float64(probes))
	}
	if regionPattern != nil && regionPattern.OrientationCoherence >= 0.35 {
		t := regionPattern.PrincipalAxis.reject(fr.N).unit()
		if t.length() > 0.5 {
			th := math.Atan2(t.dot(fr.V), t.dot(fr.U))
			angles = append(angles, th, th+math.Pi/2)
		}
	}
	// Principal-curvature proxy: dominant direction of face-normal variation in
	// the tangent plane, weighted by face area.
	var cuu, cuv, cvv float64
	for _, i := range ids {
		f := m.f[i]
		nu, nv := f.normal.dot(fr.U), f.normal.dot(fr.V)
		cuu += f.area * nu * nu
		cuv += f.area * nu * nv
		cvv += f.area * nv * nv
	}
	if hi, lo := covEigen2(cuu, cuv, cvv); hi > 0 && lo < .9*hi {
		th := .5 * math.Atan2(2*cuv, cuu-cvv)
		angles = append(angles, th, th+math.Pi/2)
	}
	// Measured boundary/guide tangents: unsigned edge directions averaged with
	// the doubled-angle method, weighted by squared edge length.
	in := make(map[int]bool, len(ids))
	for _, i := range ids {
		in[i] = true
	}
	var c2, s2, sumW float64
	for _, i := range ids {
		for k := 0; k < 3; k++ {
			if in[m.f[i].adj[k]] {
				continue
			}
			a, b := m.edge(i, k)
			d := b.sub(a)
			l2 := d.dot(d)
			if l2 <= 0 {
				continue
			}
			d = d.reject(fr.N)
			if d.length() < 1e-12 {
				continue
			}
			phi := math.Atan2(d.dot(fr.V), d.dot(fr.U))
			c2 += l2 * math.Cos(2*phi)
			s2 += l2 * math.Sin(2*phi)
			sumW += l2
		}
	}
	if sumW > 0 && math.Hypot(c2, s2) >= .2*sumW {
		th := .5 * math.Atan2(s2, c2)
		angles = append(angles, th, th+math.Pi/2)
	}
	// Deduplicate modulo pi; the extrude and ruled bases are invariant to a
	// half-turn of the section direction.
	out := angles[:0]
	for _, a := range angles {
		a = math.Mod(a, math.Pi)
		if a < 0 {
			a += math.Pi
		}
		dup := false
		for _, b := range out {
			if math.Abs(a-b) < 1e-3 || math.Abs(math.Abs(a-b)-math.Pi) < 1e-3 {
				dup = true
				break
			}
		}
		if !dup {
			out = append(out, a)
		}
	}
	return out
}

// covEigen2 returns the larger and smaller eigenvalues of a symmetric 2x2
// covariance matrix [[a,b],[b,c]].
func covEigen2(a, b, c float64) (hi, lo float64) {
	tr := a + c
	d := math.Hypot(a-c, 2*b)
	return .5 * (tr + d), .5 * (tr - d)
}

func (m *mesh) fitPatchSubtypes(ids []int, regionPattern *TrianglePattern, goal float64) fittedPatchResult {
	// Patch-local scale check prevents microscopic local Taylor fits from passing loosely.
	p := m.patch(ids)
	patchGoal := min(goal, 0.008*max(p.scale, m.Options.Tolerance))
	patchGoal = max(patchGoal, 2*m.Options.Tolerance)

	type candidate struct {
		hyp    SubtypeHypothesis
		poly   *polyModel
		axisym *axisymModel
	}
	var cands []candidate

	makeHyp := func(kind string, params int, rms, p95, mx, na float64, coef []float64, dir Vec, fr *LocalFrame) SubtypeHypothesis {
		acc := p95 <= patchGoal && mx <= 4.0*patchGoal && na >= 0.88
		conf := 0.0
		if acc {
			errScore := clamp01(1 - p95/max(1e-12, patchGoal))
			conf = clamp01(0.55*errScore + 0.45*na)
		}
		return SubtypeHypothesis{
			Kind:            kind,
			Params:          params,
			Accepted:        acc,
			Confidence:      conf,
			HeldOutRMS:      rms,
			HeldOutP95:      p95,
			MaxError:        mx,
			RelHeldOutP95:   p95 / max(1e-12, m.size),
			NormalAgreement: na,
			Coefficients:    coef,
			Direction:       dir,
			Frame:           fr,
		}
	}

	// Always test axisymmetric (works on 360° wraparound shells with overhangs).
	if am, rms, p95, mx, na, dim, ok := m.fitAxisymmetric(ids, patchGoal); ok {
		u, v := am.axis.basis()
		afr := &LocalFrame{Origin: am.origin, U: u, V: v, N: am.axis, Scale: am.zScale}
		amCopy := am
		h := makeHyp("axisymmetric", dim, rms, p95, mx, na, am.coef, am.axis, afr)
		cands = append(cands, candidate{hyp: h, axisym: &amCopy})
	}

	// Single-valued height models in rotation-invariant local frame.
	fr, graphOK := m.buildLocalFrame(ids)
	var frPtr *LocalFrame
	if graphOK {
		frCopy := fr
		frPtr = &frCopy
		verts, faces, area := m.collectPatchSamples(ids, fr)

		// 1. Near-planar (3 params)
		if pm, rms, p95, mx, ok := fitHeightBasis(verts, fr, "poly1", 0); ok {
			na := evaluatePolyNormals(pm, faces, area)
			pm.kind = "near_planar"
			pmCopy := pm
			h := makeHyp("near_planar", 3, rms, p95, mx, na, pm.coef, fr.N, frPtr)
			cands = append(cands, candidate{hyp: h, poly: &pmCopy})
		}

		// 2. Quadratic (6 params, classified into elliptic/hyperbolic/parabolic)
		if pm, rms, p95, mx, ok := fitHeightBasis(verts, fr, "poly2", 0); ok {
			na := evaluatePolyNormals(pm, faces, area)
			qKind := classifyQuadraticKind(pm.coef)
			pm.kind = qKind
			pmCopy := pm
			h := makeHyp(qKind, 6, rms, p95, mx, na, pm.coef, fr.N, frPtr)
			cands = append(cands, candidate{hyp: h, poly: &pmCopy})
		}

		// 3. Multi-direction extruded profile (4 params) & ruled/loft (8 params).
		// A dense local section probe plus measured curvature/guide directions
		// is scored by held-out fit; the winner is refined by local search.
		angles := m.patchAxisProbeAngles(ids, fr, regionPattern)

		sweepDir := func(basis, kind string, params int) (candidate, bool) {
			bestP95 := math.Inf(1)
			bestTh := 0.
			var bestPM polyModel
			var bestRMS, bestMx float64
			for _, th := range angles {
				if pm, rms, p95, mx, ok := fitHeightBasis(verts, fr, basis, th); ok && p95 < bestP95 {
					bestP95, bestRMS, bestMx, bestTh, bestPM = p95, rms, mx, th, pm
				}
			}
			if !finite(bestP95) {
				return candidate{}, false
			}
			for _, step := range []float64{math.Pi / 18, math.Pi / 36, math.Pi / 90, math.Pi / 180, math.Pi / 360, math.Pi / 900} {
				cur := bestTh
				for _, dt := range []float64{-step, step} {
					th := cur + dt
					if pm, rms, p95, mx, ok := fitHeightBasis(verts, fr, basis, th); ok && p95 < bestP95 {
						bestP95, bestRMS, bestMx, bestTh, bestPM = p95, rms, mx, th, pm
					}
				}
			}
			na := evaluatePolyNormals(bestPM, faces, area)
			bestPM.kind = kind
			pmCopy := bestPM
			rulingDir := fr.U.mul(-math.Sin(bestTh)).add(fr.V.mul(math.Cos(bestTh)))
			h := makeHyp(kind, params, bestRMS, bestP95, bestMx, na, bestPM.coef, rulingDir, frPtr)
			return candidate{hyp: h, poly: &pmCopy}, true
		}

		if c, ok := sweepDir("extrude", "extruded_profile", 4); ok {
			cands = append(cands, c)
		}
		if c, ok := sweepDir("ruled", "ruled_loft", 8); ok {
			cands = append(cands, c)
		}

		// 4. General bivariate cubic (10 params)
		if pm, rms, p95, mx, ok := fitHeightBasis(verts, fr, "poly3", 0); ok {
			na := evaluatePolyNormals(pm, faces, area)
			pm.kind = "cubic"
			pmCopy := pm
			h := makeHyp("cubic", 10, rms, p95, mx, na, pm.coef, fr.N, frPtr)
			cands = append(cands, candidate{hyp: h, poly: &pmCopy})
		}
	}

	if len(cands) == 0 {
		return fittedPatchResult{
			winner: SubtypeHypothesis{Kind: "unresolved_freeform", Reason: "insufficient vertices or non-graph overhang"},
			frame:  frPtr,
		}
	}

	find := func(match func(string) bool) *candidate {
		for i := range cands {
			if match(cands[i].hyp.Kind) {
				return &cands[i]
			}
		}
		return nil
	}
	isQuad := func(k string) bool {
		return k == "quadratic_elliptic" || k == "quadratic_hyperbolic" || k == "quadratic_parabolic"
	}
	cPlane := find(func(k string) bool { return k == "near_planar" })
	cQuad := find(isQuad)
	cExt := find(func(k string) bool { return k == "extruded_profile" })
	cAxis := find(func(k string) bool { return k == "axisymmetric" })
	cRuled := find(func(k string) bool { return k == "ruled_loft" })
	cCubic := find(func(k string) bool { return k == "cubic" })

	// Compute SimplerGain relative to the best strictly simpler model.
	for i := range cands {
		simpler := math.Inf(1)
		for j := range cands {
			if cands[j].hyp.Params < cands[i].hyp.Params && finite(cands[j].hyp.HeldOutP95) {
				simpler = min(simpler, cands[j].hyp.HeldOutP95)
			}
		}
		if finite(simpler) && cands[i].hyp.HeldOutP95 > 0 {
			cands[i].hyp.SimplerGain = simpler / cands[i].hyp.HeldOutP95
		}
	}

	// Parsimonious winner selection (matching REPORT.md shallow-quadratic rule
	// and penalizing unnecessary complexity to avoid overfit).
	var chosen *candidate
	switch {
	case cPlane != nil && cPlane.hyp.Accepted:
		if cQuad != nil && cQuad.hyp.Accepted && cPlane.hyp.HeldOutP95 > 0.02*patchGoal && cQuad.hyp.HeldOutP95 < 0.50*cPlane.hyp.HeldOutP95 {
			chosen = cQuad
			chosen.hyp.Reason = "shallow quadratic reduces held-out P95 >2x over near-planar"
		} else {
			chosen = cPlane
			chosen.hyp.Reason = "near-planar meets held-out goal parsimoniously"
		}
	case cAxis != nil && cAxis.hyp.Accepted && (cQuad == nil || !cQuad.hyp.Accepted || cAxis.hyp.HeldOutP95 < 0.65*cQuad.hyp.HeldOutP95 || !graphOK):
		chosen = cAxis
		chosen.hyp.Reason = "axisymmetric revolved profile meets held-out goal"
	case cQuad != nil && cQuad.hyp.Accepted:
		if cExt != nil && cExt.hyp.Accepted && cExt.hyp.HeldOutP95 < 0.65*cQuad.hyp.HeldOutP95 {
			chosen = cExt
			chosen.hyp.Reason = "extruded profile beats quadratic with fewer parameters"
		} else {
			chosen = cQuad
			chosen.hyp.Reason = "quadratic meets held-out goal parsimoniously"
		}
	case cExt != nil && cExt.hyp.Accepted:
		chosen = cExt
		chosen.hyp.Reason = "1D extruded cubic profile meets held-out goal (4 params)"
	case cAxis != nil && cAxis.hyp.Accepted:
		chosen = cAxis
		chosen.hyp.Reason = "axisymmetric revolved profile meets held-out goal"
	case cRuled != nil && cRuled.hyp.Accepted:
		if cCubic != nil && cCubic.hyp.Accepted && cCubic.hyp.HeldOutP95 < 0.74*cRuled.hyp.HeldOutP95 {
			chosen = cCubic
			chosen.hyp.Reason = "general cubic meaningfully beats ruled loft on held-out P95"
		} else {
			chosen = cRuled
			chosen.hyp.Reason = "ruled/loft model meets held-out goal with fewer params than cubic"
		}
	case cCubic != nil && cCubic.hyp.Accepted:
		chosen = cCubic
		chosen.hyp.Reason = "cubic meets held-out goal after simpler models failed"
	}

	var chosenVal candidate
	hasChosen := false
	if chosen != nil {
		chosenVal = *chosen
		hasChosen = true
	}

	sort.SliceStable(cands, func(i, j int) bool {
		if cands[i].hyp.Accepted != cands[j].hyp.Accepted {
			return cands[i].hyp.Accepted
		}
		if hasChosen {
			ci := cands[i].hyp.Kind == chosenVal.hyp.Kind
			cj := cands[j].hyp.Kind == chosenVal.hyp.Kind
			if ci != cj {
				return ci
			}
		}
		if cands[i].hyp.Confidence != cands[j].hyp.Confidence {
			return cands[i].hyp.Confidence > cands[j].hyp.Confidence
		}
		if cands[i].hyp.HeldOutP95 != cands[j].hyp.HeldOutP95 {
			return cands[i].hyp.HeldOutP95 < cands[j].hyp.HeldOutP95
		}
		return cands[i].hyp.Params < cands[j].hyp.Params
	})
	ranked := make([]SubtypeHypothesis, 0, min(3, len(cands)))
	for i := 0; i < min(3, len(cands)); i++ {
		h := cands[i].hyp
		if !h.Accepted && h.Reason == "" {
			h.Reason = "held-out residual or normal agreement outside goal"
		}
		if i > 0 {
			h.Coefficients = nil
			h.Frame = nil
		}
		ranked = append(ranked, h)
	}

	if !hasChosen {
		return fittedPatchResult{
			winner: SubtypeHypothesis{
				Kind:            "unresolved_freeform",
				HeldOutRMS:      cands[0].hyp.HeldOutRMS,
				HeldOutP95:      cands[0].hyp.HeldOutP95,
				MaxError:        cands[0].hyp.MaxError,
				RelHeldOutP95:   cands[0].hyp.RelHeldOutP95,
				NormalAgreement: cands[0].hyp.NormalAgreement,
				Reason:          "no low-order subtype passed held-out residual and normal gates",
			},
			hypotheses: ranked,
			frame:      frPtr,
		}
	}
	return fittedPatchResult{
		winner:     chosenVal.hyp,
		hypotheses: ranked,
		frame:      chosenVal.hyp.Frame,
		poly:       chosenVal.poly,
		axisym:     chosenVal.axisym,
	}
}

func (r fittedPatchResult) evalPoint(p Vec) (float64, Vec, bool) {
	if r.poly != nil {
		d, n := r.poly.eval(p)
		return d, n, true
	}
	if r.axisym != nil {
		d, n := r.axisym.eval(p)
		return d, n, true
	}
	return 0, Vec{}, false
}

// classifyFreeformSubtypes classifies every freeform region (and decomposes broad
// multi-surface/wraparound freeform regions via pattern-coherent seeding,
// frozen-model adjacency expansion, and held-out-verified parent merging)
// without modifying strict analytic regions.
func (m *mesh) classifyFreeformSubtypes() {
	m.SubtypeNames = SubtypeNames()
	m.FaceSubtype = make([]int, len(m.f))
	for i := range m.f {
		rid := m.FaceRegion[i]
		if rid < 0 || m.Regions[rid].Surface == "unresolved" {
			m.FaceSubtype[i] = stUnresolved
		} else if m.Regions[rid].Surface != "freeform" {
			m.FaceSubtype[i] = stAnalytic
		} else {
			m.FaceSubtype[i] = stUnresolvedFreeform
		}
	}
	if m.Options.DisablePatternEvidence {
		return
	}

	groups := make([][]int, len(m.Regions))
	regNormal := make([]Vec, len(m.Regions))
	for i, id := range m.FaceRegion {
		if id >= 0 {
			groups[id] = append(groups[id], i)
			regNormal[id] = regNormal[id].add(m.f[i].normal.mul(m.f[i].area))
		}
	}
	for id := range regNormal {
		if regNormal[id].length() > 0 {
			regNormal[id] = regNormal[id].unit()
		}
	}
	// Index smooth (G1) seams incident to each region to identify narrow
	// tangent blend ribbons bridging two larger angled supports, even when
	// irregular or coarse tessellation prevents curvaturePass from setting LocalRadius.
	type seamRef struct {
		other  int
		length float64
		turn   float64
	}
	g1Seams := make([][]seamRef, len(m.Regions))
	for _, sm := range m.Seams {
		if sm.MeanTurn <= 16.0 && sm.Length > 0 {
			a, b := sm.Regions[0], sm.Regions[1]
			g1Seams[a] = append(g1Seams[a], seamRef{b, sm.Length, sm.MeanTurn})
			g1Seams[b] = append(g1Seams[b], seamRef{a, sm.Length, sm.MeanTurn})
		}
	}
	isG1BlendRibbon := func(rid int) bool {
		r := &m.Regions[rid]
		seams := g1Seams[rid]
		if len(seams) < 2 {
			return false
		}
		for i := 0; i < len(seams); i++ {
			sa := seams[i]
			ra := &m.Regions[sa.other]
			if ra.Area < 2.0*r.Area || regNormal[sa.other].length() < 0.5 {
				continue
			}
			for j := i + 1; j < len(seams); j++ {
				sb := seams[j]
				rb := &m.Regions[sb.other]
				if rb.Area < 2.0*r.Area || regNormal[sb.other].length() < 0.5 {
					continue
				}
				loLen, hiLen := min(sa.length, sb.length), max(sa.length, sb.length)
				if loLen < 0.4*hiLen {
					continue
				}
				width := 2 * r.Area / (sa.length + sb.length)
				if width > 0.28*loLen {
					continue
				}
				if regNormal[sa.other].dot(regNormal[sb.other]) <= math.Cos(40*deg) {
					return true
				}
			}
		}
		return false
	}

	// Scale-relative held-out residual goal (from hull-spline-sweeps holdouts).
	goal := 0.00085 * m.size

	var totalSubpatches int
	for rid := range m.Regions {
		r := &m.Regions[rid]
		if r.Surface != "freeform" {
			continue
		}
		faces := groups[rid]
		if len(faces) == 0 {
			continue
		}

		// 1. Explicit verified ribbon categories first (detected blends, G1
		// narrow blend ribbons bridging two larger angled supports, or stitch bands).
		if r.Feature == "blend" || isG1BlendRibbon(rid) {
			conf := 0.80
			reason := "narrow G1 blend ribbon bridging two larger angled supports"
			if r.Feature == "blend" {
				conf = 0.85
				reason = "smooth high-curvature blend ribbon between distinct supports"
			}
			r.Subtype = &SurfaceSubtype{
				Kind:        "blend_ribbon",
				Confidence:  conf,
				CoveredFrac: 1,
				Winner:      &SubtypeHypothesis{Kind: "blend_ribbon", Accepted: true, Confidence: conf, Reason: reason},
			}
			for _, fi := range faces {
				m.FaceSubtype[fi] = stBlendRibbon
			}
			continue
		}
		if r.Pattern != nil && r.Pattern.Arrangement == "stitch_band" {
			conf := clamp01(r.Pattern.StitchScore)
			r.Subtype = &SurfaceSubtype{
				Kind:        "stitch_ribbon",
				Confidence:  conf,
				CoveredFrac: 1,
				Winner:      &SubtypeHypothesis{Kind: "stitch_ribbon", Accepted: true, Confidence: conf, Reason: "narrow high-contrast tessellation stitch band"},
			}
			for _, fi := range faces {
				m.FaceSubtype[fi] = stStitchRibbon
			}
			continue
		}

		// 2. Try classifying the whole freeform region directly first.
		whole := m.fitPatchSubtypes(faces, r.Pattern, goal)
		if whole.winner.Accepted {
			r.Subtype = &SurfaceSubtype{
				Kind:        whole.winner.Kind,
				Confidence:  whole.winner.Confidence,
				CoveredFrac: 1,
				Frame:       whole.frame,
				Winner:      &whole.winner,
				Hypotheses:  whole.hypotheses,
			}
			code := subtypeIndex(whole.winner.Kind)
			for _, fi := range faces {
				m.FaceSubtype[fi] = code
			}
			continue
		}

		// 3. Broad or wraparound freeform region that failed a single model:
		// try axisymmetric meridian-band decomposition (for hollow/multi-segment
		// revolved shells), then multi-scale pattern-coherent seeding +
		// frozen-model expansion + held-out-verified parent merging.
		if len(faces) >= 48 && r.Area >= 0.002*m.Area {
			if sub := m.decomposeFreeformRegion(rid, faces, goal); sub != nil {
				r.Subtype = sub
				totalSubpatches += len(sub.Subpatches)
				continue
			}
		}

		// 4. Narrow high-curvature strip fallback (unmatched blend ribbon).
		// Require ribbon-like tessellation/elongation so small organic bumps
		// are not falsely tagged as blend ribbons.
		isRibbonLike := r.Pattern != nil && (r.Pattern.Arrangement == "structured_strip" ||
			r.Pattern.Arrangement == "periodic_band" || r.Pattern.AspectMedian >= 2.2)
		if r.LocalRadius > 0 && r.Area < 0.025*m.Area && r.LocalRadius < 0.12*m.size && isRibbonLike {
			conf := 0.68
			r.Subtype = &SurfaceSubtype{
				Kind:        "blend_ribbon",
				Confidence:  conf,
				CoveredFrac: 1,
				Frame:       whole.frame,
				Winner:      &SubtypeHypothesis{Kind: "blend_ribbon", Accepted: true, Confidence: conf, Reason: "narrow high-curvature ribbon with estimated local radius"},
				Hypotheses:  whole.hypotheses,
			}
			for _, fi := range faces {
				m.FaceSubtype[fi] = stBlendRibbon
			}
			continue
		}

		// 5. Remains honestly unresolved_freeform with ranked diagnostics.
		r.Subtype = &SurfaceSubtype{
			Kind:        "unresolved_freeform",
			Confidence:  0,
			CoveredFrac: 0,
			Frame:       whole.frame,
			Winner:      &whole.winner,
			Hypotheses:  whole.hypotheses,
		}
		for _, fi := range faces {
			m.FaceSubtype[fi] = stUnresolvedFreeform
		}
	}

	// Compute mesh-wide subtype stats.
	stats := &SubtypeStats{
		AreaBySubtype:         map[string]float64{},
		AreaFractionBySubtype: map[string]float64{},
		SubpatchCount:         totalSubpatches,
	}
	for i, f := range m.f {
		if f.area <= 0 {
			continue
		}
		rid := m.FaceRegion[i]
		if rid < 0 || m.Regions[rid].Surface != "freeform" {
			continue
		}
		stats.FreeformArea += f.area
		code := m.FaceSubtype[i]
		name := m.SubtypeNames[code]
		stats.AreaBySubtype[name] += f.area
		if code != stUnresolvedFreeform && code != stUnresolved {
			stats.ClassifiedFreeformArea += f.area
		}
	}
	if stats.FreeformArea > 0 {
		stats.ClassifiedFreeformFrac = stats.ClassifiedFreeformArea / stats.FreeformArea
		for k, v := range stats.AreaBySubtype {
			stats.AreaFractionBySubtype[k] = v / stats.FreeformArea
		}
	}
	m.SubtypeStats = stats
}

// decomposeAxisymmetricBands partitions a wraparound region whose normals all
// intersect a common revolution axis (tiny Plücker Schur eigenvalue ratio) into
// connected smooth radial-sign meridian bands (e.g. outer wall vs inner wall vs
// rolled lip on a hollow revolved part).
func (m *mesh) decomposeAxisymmetricBands(faces []int, faceSet map[int]bool, owner map[int]int, goal float64) ([]int, []fittedPatchResult, [][]int) {
	origin, axis, eigRatio, sweep, span, _, ok := m.estimateRevolutionAxis(faces)
	if !ok || eigRatio > 0.015 || sweep < 90 {
		return nil, nil, nil
	}
	// Classify each face by outward/inward radial normal sign and polar angle.
	radSign := make(map[int]int, len(faces))
	zCoord := make(map[int]float64, len(faces))
	for _, fi := range faces {
		q := m.mid(fi).sub(origin)
		zCoord[fi] = q.dot(axis)
		rad := q.reject(axis).unit()
		dot := rad.dot(m.f[fi].normal)
		if dot > 0.18 {
			radSign[fi] = 1
		} else if dot < -0.18 {
			radSign[fi] = -1
		} else {
			radSign[fi] = 0 // horizontal rim / cap transition
		}
	}
	// Group connected faces sharing radial sign and smooth meridian slope (<22 deg).
	cosMer := math.Cos(22 * deg)
	seen := make(map[int]bool, len(faces))
	var bands [][]int
	var q []int
	for _, s := range faces {
		if seen[s] || owner[s] != 0 || radSign[s] == 0 {
			continue
		}
		sign := radSign[s]
		seen[s] = true
		q = append(q[:0], s)
		for head := 0; head < len(q); head++ {
			u := q[head]
			for _, v := range m.f[u].adj {
				if v < 0 || !faceSet[v] || seen[v] || owner[v] != 0 || radSign[v] != sign {
					continue
				}
				// Check meridian normal angle in the (r, z) plane.
				nu, nv := m.f[u].normal, m.f[v].normal
				qu := m.mid(u).sub(origin).reject(axis).unit()
				qv := m.mid(v).sub(origin).reject(axis).unit()
				ru, zu := nu.dot(qu), nu.dot(axis)
				rv, zv := nv.dot(qv), nv.dot(axis)
				lu, lv := math.Hypot(ru, zu), math.Hypot(rv, zv)
				if lu > 1e-6 && lv > 1e-6 && (ru*rv+zu*zv)/(lu*lv) < cosMer {
					continue
				}
				seen[v] = true
				q = append(q, v)
			}
		}
		if len(q) >= 24 {
			bands = append(bands, slices.Clone(q))
		}
	}
	// If a band still spans a multi-segment meridian (e.g., an S-belly + neck),
	// try fitting directly first, and if it fails, split along z into upper/lower
	// halves at the axial midpoint.
	var tryBand func(bf []int, depth int)
	var outIDs []int
	var outRes []fittedPatchResult
	var outFaces [][]int
	tryBand = func(bf []int, depth int) {
		var bArea float64
		for _, fi := range bf {
			bArea += m.f[fi].area
		}
		p := m.patch(bf)
		patchGoal := max(2*m.Options.Tolerance, min(goal, 0.008*max(p.scale, m.Options.Tolerance)))
		bSweep := p.sweep(&Model{Origin: origin, Axis: axis, Radius: span})
		if bSweep >= 55 {
			if am, rms, p95, mx, na, dim, ok := m.fitAxisymmetricWithAxis(bf, origin, axis, bSweep, span, bArea, patchGoal); ok &&
				p95 <= patchGoal && mx <= 4.0*patchGoal && na >= 0.88 {
				u, v := axis.basis()
				afr := &LocalFrame{Origin: origin, U: u, V: v, N: axis, Scale: am.zScale}
				amCopy := am
				errScore := clamp01(1 - p95/max(1e-12, patchGoal))
				h := SubtypeHypothesis{
					Kind:            "axisymmetric",
					Params:          dim,
					Accepted:        true,
					Confidence:      clamp01(0.55*errScore + 0.45*na),
					HeldOutRMS:      rms,
					HeldOutP95:      p95,
					MaxError:        mx,
					RelHeldOutP95:   p95 / max(1e-12, m.size),
					NormalAgreement: na,
					Reason:          "axisymmetric meridian band around shared revolution axis",
					Coefficients:    am.coef,
					Direction:       axis,
					Frame:           afr,
				}
				outIDs = append(outIDs, len(outIDs)+1)
				outRes = append(outRes, fittedPatchResult{winner: h, hypotheses: []SubtypeHypothesis{h}, frame: afr, axisym: &amCopy})
				outFaces = append(outFaces, bf)
				return
			}
		}
		if depth >= 2 || len(bf) < 96 {
			return
		}
		// Split band at axial median z into two smooth meridian zones.
		zLo, zHi := math.Inf(1), math.Inf(-1)
		for _, fi := range bf {
			zLo = min(zLo, zCoord[fi])
			zHi = max(zHi, zCoord[fi])
		}
		zMid := 0.5 * (zLo + zHi)
		var lo, hi []int
		for _, fi := range bf {
			if zCoord[fi] <= zMid {
				lo = append(lo, fi)
			} else {
				hi = append(hi, fi)
			}
		}
		if len(lo) >= 32 {
			tryBand(lo, depth+1)
		}
		if len(hi) >= 32 {
			tryBand(hi, depth+1)
		}
	}
	for _, bf := range bands {
		tryBand(bf, 0)
	}
	return outIDs, outRes, outFaces
}

// decomposeFreeformRegion groups connected faces inside one broad freeform
// region via axisymmetric band check, multi-scale pattern-coherent & quiet-core
// seeding, immediate frozen-model expansion, and held-out-verified adjacent
// parent merging (flagging multi-owner overlap bands as transition_ribbon).
func (m *mesh) decomposeFreeformRegion(rid int, faces []int, goal float64) *SurfaceSubtype {
	type seedGroup struct {
		faces []int
		area  float64
	}
	type acceptedSeed struct {
		id      int
		res     fittedPatchResult
		faces   []int
		area    float64
		pattern bool
		alive   bool
	}

	faceSet := make(map[int]bool, len(faces))
	var totalArea float64
	for _, fi := range faces {
		faceSet[fi] = true
		totalArea += m.f[fi].area
	}

	// Precompute per-face max adjacent dihedral angle inside this region so
	// quiet-core seeds start from smooth interiors rather than blend ridges.
	faceTurn := make(map[int]float64, len(faces))
	for _, fi := range faces {
		minDot := 1.0
		for _, v := range m.f[fi].adj {
			if v >= 0 && faceSet[v] {
				minDot = min(minDot, m.f[fi].normal.dot(m.f[v].normal))
			}
		}
		faceTurn[fi] = minDot
	}
	starts := slices.Clone(faces)
	slices.SortStableFunc(starts, func(a, b int) int {
		// Prefer smoother interior faces (higher minDot) then larger area.
		qa, qb := int(math.Round(faceTurn[a]*1000)), int(math.Round(faceTurn[b]*1000))
		if qa != qb {
			return cmp.Compare(qb, qa)
		}
		if m.f[a].area != m.f[b].area {
			return cmp.Compare(m.f[b].area, m.f[a].area)
		}
		return cmp.Compare(a, b)
	})

	owner := make(map[int]int, len(faces)) // 0=unclaimed, >0=accepted 1-based idx, -1=transition_ribbon
	var accepted []acceptedSeed
	patternAccepted := 0

	// Helper: frozen-model expansion for newly accepted seeds [fromIdx:].
	// Only expands into currently unclaimed (owner==0) faces; overlapping
	// claims between two parents in the same wave become transition_ribbon.
	expandFrom := func(fromIdx int, markOverlap bool) {
		if fromIdx >= len(accepted) {
			return
		}
		claims := make(map[int]int, len(faces)/4)
		claimOwner := make(map[int]int, len(faces)/4)
		cos14 := math.Cos(14 * deg)
		for idx := fromIdx; idx < len(accepted); idx++ {
			ac := &accepted[idx]
			if !ac.alive {
				continue
			}
			vis := make(map[int]bool, len(ac.faces)*2)
			q := slices.Clone(ac.faces)
			for _, fi := range q {
				vis[fi] = true
			}
			for head := 0; head < len(q); head++ {
				u := q[head]
				for _, v := range m.f[u].adj {
					if v < 0 || !faceSet[v] || vis[v] {
						continue
					}
					vis[v] = true
					if owner[v] != 0 {
						continue
					}
					fv := m.f[v]
					ok := true
					for _, vi := range fv.v {
						d, n, valid := ac.res.evalPoint(m.p[vi])
						if !valid || d > goal || n.dot(fv.normal) < cos14 {
							ok = false
							break
						}
					}
					if !ok {
						continue
					}
					q = append(q, v)
					claims[v]++
					claimOwner[v] = ac.id
				}
			}
		}
		for fi, cnt := range claims {
			if cnt == 1 {
				id := claimOwner[fi]
				owner[fi] = id
				accepted[id-1].faces = append(accepted[id-1].faces, fi)
				accepted[id-1].area += m.f[fi].area
			} else if cnt > 1 && markOverlap {
				owner[fi] = -1
			}
		}
	}

	// Pass 0: check for shared revolution axis (hollow pots, teapots, turned shells).
	if _, axRes, axFaces := m.decomposeAxisymmetricBands(faces, faceSet, owner, goal); len(axRes) > 0 {
		startIdx := len(accepted)
		for i := range axRes {
			id := len(accepted) + 1
			var a float64
			for _, fi := range axFaces[i] {
				owner[fi] = id
				a += m.f[fi].area
			}
			accepted = append(accepted, acceptedSeed{id: id, res: axRes[i], faces: axFaces[i], area: a, pattern: true, alive: true})
			patternAccepted++
		}
		expandFrom(startIdx, true)
	}

	minSeed := max(24, min(64, len(faces)/120))
	groupSeeds := func(usePattern bool, maxAngleDeg, maxSpreadDeg float64) []seedGroup {
		cosStep := math.Cos(maxAngleDeg * deg)
		cosSpread := math.Cos(maxSpreadDeg * deg)
		seen := make(map[int]bool, len(faces))
		var out []seedGroup
		var q []int
		for _, s := range starts {
			if seen[s] || owner[s] != 0 {
				continue
			}
			seen[s] = true
			q = append(q[:0], s)
			area := m.f[s].area
			nsum := m.f[s].normal.mul(m.f[s].area)
			for head := 0; head < len(q); head++ {
				u := q[head]
				fu := m.f[u]
				meanN := nsum.unit()
				for side, v := range fu.adj {
					if v < 0 || !faceSet[v] || seen[v] || owner[v] != 0 {
						continue
					}
					fv := m.f[v]
					if fu.normal.dot(fv.normal) < cosStep || fv.normal.dot(meanN) < cosSpread {
						continue
					}
					if usePattern {
						aRat, aspRat, _, _, isShift, _ := m.edgePatternMetrics(u, side)
						if isShift || aRat > 1.50 || aspRat > 1.50 {
							continue
						}
					}
					seen[v] = true
					q = append(q, v)
					area += fv.area
					nsum = nsum.add(fv.normal.mul(fv.area))
				}
			}
			if len(q) >= minSeed && area > 0 {
				out = append(out, seedGroup{faces: slices.Clone(q), area: area})
			}
		}
		sort.SliceStable(out, func(i, j int) bool {
			if out[i].area != out[j].area {
				return out[i].area > out[j].area
			}
			return out[i].faces[0] < out[j].faces[0]
		})
		return out
	}

	// Stage A: multi-scale seeding from tightest pattern-coherent cores to
	// tessellation-agnostic quiet cores, expanding accepted parents after each pass.
	passes := []struct {
		usePattern bool
		maxAngle   float64
		maxSpread  float64
		capSeeds   int
	}{
		{true, 4.5, 42, 48},
		{true, 8.0, 55, 32},
		{false, 3.5, 36, 48},
		{false, 7.5, 50, 32},
	}
	for _, ps := range passes {
		seeds := groupSeeds(ps.usePattern, ps.maxAngle, ps.maxSpread)
		startIdx := len(accepted)
		tried := 0
		for _, sg := range seeds {
			if tried >= ps.capSeeds {
				break
			}
			// Skip seeds that already lost faces to an earlier wave.
			unclaimed := 0
			for _, fi := range sg.faces {
				if owner[fi] == 0 {
					unclaimed++
				}
			}
			if unclaimed < minSeed {
				continue
			}
			tried++
			res := m.fitPatchSubtypes(sg.faces, nil, goal)
			if res.winner.Accepted {
				id := len(accepted) + 1
				for _, fi := range sg.faces {
					owner[fi] = id
				}
				accepted = append(accepted, acceptedSeed{id: id, res: res, faces: sg.faces, area: sg.area, pattern: ps.usePattern, alive: true})
				if ps.usePattern {
					patternAccepted++
				}
				continue
			}
			// If a large smooth seed failed single-model fit (e.g. two distinct
			// C1-joined parents with no sharp crease or pattern shift between them),
			// probe disjoint outer cores along its PCA tangent axes (U, then V).
			// High-frequency organic negatives still fail on these large cores,
			// while C1-joined CAD parents lock cleanly and expand to the seam.
			if len(sg.faces) >= 160 && sg.area >= 0.08*totalArea {
				if fr, ok := m.buildLocalFrame(sg.faces); ok {
					probeAxes := []Vec{
						fr.U,
						fr.V,
						fr.U.add(fr.V).unit(),
						fr.U.sub(fr.V).unit(),
					}
					for _, axis := range probeAxes {
						var lo, hi []int
						var loA, hiA float64
						for _, fi := range sg.faces {
							if owner[fi] != 0 {
								continue
							}
							t := m.mid(fi).sub(fr.Origin).dot(axis) / fr.Scale
							if t < -0.22 {
								lo = append(lo, fi)
								loA += m.f[fi].area
							} else if t > 0.22 {
								hi = append(hi, fi)
								hiA += m.f[fi].area
							}
						}
						added := 0
						for _, part := range []struct {
							fs []int
							a  float64
						}{{lo, loA}, {hi, hiA}} {
							if len(part.fs) < max(minSeed, 32) {
								continue
							}
							pres := m.fitPatchSubtypes(part.fs, nil, goal)
							if !pres.winner.Accepted {
								continue
							}
							id := len(accepted) + 1
							for _, fi := range part.fs {
								owner[fi] = id
							}
							accepted = append(accepted, acceptedSeed{id: id, res: pres, faces: part.fs, area: part.a, pattern: ps.usePattern, alive: true})
							if ps.usePattern {
								patternAccepted++
							}
							added++
						}
						if added > 0 {
							break
						}
					}
				}
			}
		}
		expandFrom(startIdx, true)
	}

	if len(accepted) == 0 {
		return nil
	}

	// Stage B: held-out-verified merging of adjacent accepted subpatches.
	// Unifies over-split sides/bows/curved parents (naturally discovering cubic,
	// ruled_loft, and axisymmetric parents) without ever weakening held-out gates.
	mergeBudget := 48
	for mergeBudget > 0 {
		// Find adjacent live parent pairs (either directly adjacent or bridged
		// by a thin overlap transition_ribbon owner==-1), sorted by descending area.
		type pair struct {
			a, b int
			area float64
		}
		seenPair := map[[2]int]bool{}
		var pairs []pair
		addPair := func(oa, ob int) {
			if oa <= 0 || ob <= 0 || oa == ob || !accepted[oa-1].alive || !accepted[ob-1].alive {
				return
			}
			k := [2]int{min(oa, ob), max(oa, ob)}
			if !seenPair[k] {
				seenPair[k] = true
				pairs = append(pairs, pair{k[0], k[1], accepted[k[0]-1].area + accepted[k[1]-1].area})
			}
		}
		for _, fi := range faces {
			oa := owner[fi]
			if oa > 0 && accepted[oa-1].alive {
				for _, v := range m.f[fi].adj {
					if v >= 0 && faceSet[v] {
						addPair(oa, owner[v])
					}
				}
			} else if oa == -1 {
				var adjLive [3]int
				nAdj := 0
				for _, v := range m.f[fi].adj {
					if v >= 0 && faceSet[v] && owner[v] > 0 && accepted[owner[v]-1].alive {
						adjLive[nAdj] = owner[v]
						nAdj++
					}
				}
				for i := 0; i < nAdj; i++ {
					for j := i + 1; j < nAdj; j++ {
						addPair(adjLive[i], adjLive[j])
					}
				}
			}
		}
		if len(pairs) == 0 {
			break
		}
		sort.SliceStable(pairs, func(i, j int) bool {
			if pairs[i].area != pairs[j].area {
				return pairs[i].area > pairs[j].area
			}
			if pairs[i].a != pairs[j].a {
				return pairs[i].a < pairs[j].a
			}
			return pairs[i].b < pairs[j].b
		})
		mergedAny := false
		for _, pr := range pairs {
			if mergeBudget <= 0 {
				break
			}
			if !accepted[pr.a-1].alive || !accepted[pr.b-1].alive {
				continue
			}
			mergeBudget--
			comb := make([]int, 0, len(accepted[pr.a-1].faces)+len(accepted[pr.b-1].faces))
			comb = append(comb, accepted[pr.a-1].faces...)
			comb = append(comb, accepted[pr.b-1].faces...)
			res := m.fitPatchSubtypes(comb, nil, goal)
			if !res.winner.Accepted {
				continue
			}
			// Merge b into a and release any bridging overlap (-1) faces adjacent
			// to a so the final expansion wave re-evaluates them cleanly.
			accepted[pr.a-1].res = res
			accepted[pr.a-1].faces = comb
			accepted[pr.a-1].area = pr.area
			accepted[pr.a-1].pattern = accepted[pr.a-1].pattern || accepted[pr.b-1].pattern
			accepted[pr.b-1].alive = false
			for _, fi := range accepted[pr.b-1].faces {
				owner[fi] = pr.a
			}
			for _, fi := range comb {
				for _, v := range m.f[fi].adj {
					if v >= 0 && faceSet[v] && owner[v] == -1 {
						owner[v] = 0
					}
				}
			}
			mergedAny = true
			break
		}
		if !mergedAny {
			break
		}
	}

	// Final expansion wave from all surviving merged parents into unclaimed faces.
	expandFrom(0, true)

	// Collect live parents.
	var live []*acceptedSeed
	var liveCovered float64
	for i := range accepted {
		if accepted[i].alive && len(accepted[i].faces) > 0 {
			live = append(live, &accepted[i])
			liveCovered += accepted[i].area
		}
	}
	if len(live) == 0 {
		return nil
	}
	sort.SliceStable(live, func(i, j int) bool {
		if live[i].area != live[j].area {
			return live[i].area > live[j].area
		}
		return live[i].id < live[j].id
	})

	// Stage C: anti-overfragmentation guard against smooth organic negatives.
	// If no pattern-bounded or axisymmetric parent existed, and even after
	// merging the largest subpatch is tiny (<15% of region) while fragmentation
	// is high, keep the region honestly unresolved_freeform rather than tiling
	// an organic surface into dozens of local Taylor patches.
	if patternAccepted == 0 && len(live) >= 4 {
		largestFrac := live[0].area / max(1e-12, totalArea)
		covFrac := liveCovered / max(1e-12, totalArea)
		medFrac := live[len(live)/2].area / max(1e-12, totalArea)
		if largestFrac < 0.15 && (covFrac < 0.55 || medFrac < 0.04) {
			return nil
		}
	}

	// Compact ID remap for live parents (1..len(live)).
	remapID := make(map[int]int, len(live))
	for i, ac := range live {
		remapID[ac.id] = i + 1
	}

	// Assign per-face subtypes and detect unclaimed narrow transition/blend ribbons.
	var coveredArea float64
	subAreaByKind := map[string]float64{}
	for _, fi := range faces {
		a := m.f[fi].area
		o := owner[fi]
		if o > 0 {
			if nid, ok := remapID[o]; ok {
				k := live[nid-1].res.winner.Kind
				m.FaceSubtype[fi] = subtypeIndex(k)
				coveredArea += a
				subAreaByKind[k] += a
				continue
			}
		}
		if o == -1 {
			m.FaceSubtype[fi] = stTransitionRibbon
			coveredArea += a
			subAreaByKind["transition_ribbon"] += a
		} else {
			m.FaceSubtype[fi] = stUnresolvedFreeform
		}
	}

	// Unclaimed narrow connected strips bridging >=2 distinct parents -> transition/blend ribbon.
	seenRem := make(map[int]bool)
	var qRem []int
	for _, fi := range faces {
		if owner[fi] != 0 || seenRem[fi] {
			continue
		}
		seenRem[fi] = true
		qRem = append(qRem[:0], fi)
		remArea := 0.
		touchParents := map[int]bool{}
		var aspSum float64
		for head := 0; head < len(qRem); head++ {
			u := qRem[head]
			remArea += m.f[u].area
			aspSum += m.f[u].area * m.fpat[u].aspect
			for _, v := range m.f[u].adj {
				if v < 0 || !faceSet[v] {
					continue
				}
				if nid := remapID[owner[v]]; nid > 0 {
					touchParents[nid] = true
				} else if owner[v] == 0 && !seenRem[v] {
					seenRem[v] = true
					qRem = append(qRem, v)
				}
			}
		}
		if len(touchParents) >= 2 && remArea < 0.08*totalArea && len(qRem) >= 6 {
			code := stTransitionRibbon
			kind := "transition_ribbon"
			if aspSum/max(1e-12, remArea) >= 3.0 {
				code = stBlendRibbon
				kind = "blend_ribbon"
			}
			for _, u := range qRem {
				m.FaceSubtype[u] = code
			}
			coveredArea += remArea
			subAreaByKind[kind] += remArea
		}
	}

	// Build subpatch-to-subpatch and subpatch-to-region adjacency for DSH.
	subAdj := make([]map[int]bool, len(live))
	regAdj := make([]map[int]bool, len(live))
	for i := range live {
		subAdj[i] = map[int]bool{}
		regAdj[i] = map[int]bool{}
	}
	for _, fi := range faces {
		nid := remapID[owner[fi]]
		if nid == 0 {
			continue
		}
		for _, v := range m.f[fi].adj {
			if v < 0 {
				continue
			}
			if m.FaceRegion[v] != rid && m.FaceRegion[v] >= 0 {
				regAdj[nid-1][m.FaceRegion[v]] = true
			} else if on := remapID[owner[v]]; on > 0 && on != nid {
				subAdj[nid-1][on] = true
			}
		}
	}

	// Store compact top subpatches (up to 16 per region) with referentially
	// valid AdjacentSubpatches IDs.
	keepIdx := make([]int, 0, min(16, len(live)))
	storedID := make(map[int]bool, 16)
	for i, ac := range live {
		if ac.area < 0.0015*m.Area && len(keepIdx) >= 4 {
			continue
		}
		if len(keepIdx) >= 16 {
			break
		}
		keepIdx = append(keepIdx, i)
		storedID[i+1] = true
	}
	var subpatches []FreeformSubpatch
	for _, i := range keepIdx {
		ac := live[i]
		nid := i + 1
		var sa, ra []int
		for k := range subAdj[i] {
			if storedID[k] {
				sa = append(sa, k)
			}
		}
		for k := range regAdj[i] {
			ra = append(ra, k)
		}
		slices.Sort(sa)
		slices.Sort(ra)
		w := ac.res.winner
		faceIDs := append([]int(nil), ac.faces...)
		slices.Sort(faceIDs)
		subpatches = append(subpatches, FreeformSubpatch{
			ID:                 nid,
			Kind:               w.Kind,
			Faces:              len(ac.faces),
			FaceIDs:            faceIDs,
			Area:               ac.area,
			AreaFraction:       ac.area / max(1e-12, totalArea),
			Confidence:         w.Confidence,
			Frame:              ac.res.frame,
			Winner:             &w,
			Hypotheses:         ac.res.hypotheses,
			AdjacentSubpatches: sa,
			AdjacentRegions:    ra,
		})
	}

	domKind := "unresolved_freeform"
	domArea := 0.
	for k, a := range subAreaByKind {
		if a > domArea {
			domArea = a
			domKind = k
		}
	}
	var topWinner *SubtypeHypothesis
	var topFrame *LocalFrame
	var topHyps []SubtypeHypothesis
	if len(subpatches) > 0 {
		topWinner = subpatches[0].Winner
		topFrame = subpatches[0].Frame
		topHyps = subpatches[0].Hypotheses
	}
	return &SurfaceSubtype{
		Kind:        domKind,
		Confidence:  clamp01(coveredArea / max(1e-12, totalArea)),
		CoveredFrac: coveredArea / max(1e-12, totalArea),
		Frame:       topFrame,
		Winner:      topWinner,
		Hypotheses:  topHyps,
		Subpatches:  subpatches,
	}
}

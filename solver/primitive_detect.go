// Detector portion of wasm-preview 42dfca7. Research uses the standard Go
// trigonometric functions for the Jacobi rotation. No LOD dispatch here.
package solver

import (
	"fmt"
	"math"
	"sort"
	"time"
)

const (
	primitiveGroupAngleDeg = 25.0
)

// PrimitiveRegion reports one deterministic analytic fit produced by
// DetectAnalyticPrimitives. HeldOutVertexP95 and MaxVertexError are measured
// on a deterministic 80/20 split of the region's unique source vertices; the
// strictest held-out witness is the canonical binding constraint.
type PrimitiveRegion struct {
	StableID         string  `json:"stableId"`
	Kind             string  `json:"kind"`
	Faces            int     `json:"faces"`
	Area             float64 `json:"area"`
	AreaFraction     float64 `json:"areaFraction"`
	HeldOutVertices  int     `json:"heldOutVertices"`
	HeldOutVertexP95 float64 `json:"heldOutVertexP95"`
	MaxVertexError   float64 `json:"maxVertexError"`
	NormalP95        float64 `json:"normalP95"`
	RawCentroidP95   float64 `json:"rawCentroidP95,omitempty"`
	RadiusAtOrigin   float64 `json:"radiusAtOrigin,omitempty"`
	Slope            float64 `json:"slope,omitempty"`
	AxialMin         float64 `json:"axialMin,omitempty"`
	AxialMax         float64 `json:"axialMax,omitempty"`
	AngularCoverage  float64 `json:"angularCoverage,omitempty"`
	AngularStart     float64 `json:"angularStart,omitempty"`
	Axis             Vec     `json:"axis,omitempty"`
	Origin           Vec     `json:"origin,omitempty"`
	Orientation      int     `json:"orientation"`
	Goal             float64 `json:"goal"`
	firstFace        int
	faceIDs          []int
}

// PrimitiveProbe is the deterministic detection report for a source mesh.
// The group angle and fit goal are applied without model-specific tuning.
type PrimitiveProbe struct {
	AngleDeg     float64           `json:"angleDeg"`
	Goal         float64           `json:"goal"`
	TotalArea    float64           `json:"totalArea"`
	PlaneArea    float64           `json:"planeArea"`
	CylinderArea float64           `json:"cylinderArea"`
	ConeArea     float64           `json:"coneArea"`
	Regions      []PrimitiveRegion `json:"regions,omitempty"`
	ElapsedMS    float64           `json:"elapsedMs"`
}
type primDetectFace struct {
	n, center Vec
	area      float64
	ids       [3]int
}

func primP95(a []float64) float64 {
	if len(a) == 0 {
		return math.Inf(1)
	}
	sort.Float64s(a)
	return a[int(.95*float64(len(a)-1))]
}

func primSolveLinear(A [][]float64, b []float64) ([]float64, bool) {
	n := len(b)
	for i := 0; i < n; i++ {
		p := i
		for j := i + 1; j < n; j++ {
			if math.Abs(A[j][i]) > math.Abs(A[p][i]) {
				p = j
			}
		}
		if math.Abs(A[p][i]) < 1e-11 {
			return nil, false
		}
		A[i], A[p] = A[p], A[i]
		b[i], b[p] = b[p], b[i]
		v := A[i][i]
		for k := i; k < n; k++ {
			A[i][k] /= v
		}
		b[i] /= v
		for j := 0; j < n; j++ {
			if i == j {
				continue
			}
			v = A[j][i]
			for k := i; k < n; k++ {
				A[j][k] -= v * A[i][k]
			}
			b[j] -= v * b[i]
		}
	}
	return b, true
}

// primFitRegion fits plane -> cylinder -> cone in that deterministic order.
// The 80/20 vertex split is fixed by sorted unique vertex index (every fifth
// vertex held out), so the witness is independent of map iteration order.
func primFitRegion(s Scan, faces []primDetectFace, ids []int, goal float64) PrimitiveRegion {
	out := PrimitiveRegion{Kind: "unknown", Goal: goal, Faces: len(ids), faceIDs: ids}
	if len(ids) == 0 {
		return out
	}
	out.firstFace = ids[0]
	var avgN, center Vec
	var verts []int
	seen := map[int]bool{}
	for _, i := range ids {
		f := faces[i]
		out.Area += f.area
		avgN = add(avgN, mul(f.n, f.area))
		center = add(center, mul(f.center, f.area))
		if i < out.firstFace {
			out.firstFace = i
		}
		for _, j := range f.ids {
			if !seen[j] {
				seen[j] = true
				verts = append(verts, j)
			}
		}
	}
	if out.Area <= 0 || len(verts) < 4 {
		return out
	}
	sort.Ints(verts)
	center = mul(center, 1/out.Area)
	avgN = mul(avgN, 1/out.Area)

	// Plane fit: charge all source vertices and normals, but report the
	// held-out vertex p95 and the all-vertex maximum separately.
	if norm(avgN) > .5 {
		n := unit(avgN)
		var held []float64
		mx := 0.
		for i, id := range verts {
			d := math.Abs(dot(sub(Vec(s.Position[3*id:3*id+3]), center), n))
			mx = max(mx, d)
			if i%5 == 2 {
				held = append(held, d)
			}
		}
		var angles []float64
		for _, i := range ids {
			angles = append(angles, math.Acos(max(-1., min(1., dot(n, faces[i].n))))*180/math.Pi)
		}
		ep, an := primP95(held), primP95(angles)
		if ep <= goal && mx <= 2*goal && an <= 5 {
			out.Kind = "plane"
			out.Axis = n
			out.Origin = center
			out.HeldOutVertices = len(held)
			out.HeldOutVertexP95 = ep
			out.MaxVertexError = mx
			out.NormalP95 = an
			out.Orientation = 1
			return out
		}
	}
	if len(verts) < 18 {
		return out
	}

	// Centered covariance of normals: the smallest eigenvector identifies a
	// cylinder/cone axis. A plane, torus, rounded box or freeform normal set
	// fails the eigenvalue-shape gates.
	var cov [3][3]float64
	for _, i := range ids {
		f := faces[i]
		d := sub(f.n, avgN)
		for j := 0; j < 3; j++ {
			for k := 0; k < 3; k++ {
				cov[j][k] += f.area * d[j] * d[k]
			}
		}
	}
	eig := eigSym3Jacobi(cov)
	if eig[0].val <= 0 || eig[1].val < eig[0].val*.02 || eig[2].val > eig[1].val*.12 {
		return out
	}
	axis := unit(eig[2].vec)
	k := 0
	for j := 1; j < 3; j++ {
		if math.Abs(axis[j]) > math.Abs(axis[k]) {
			k = j
		}
	}
	if axis[k] < 0 {
		axis = mul(axis, -1)
	}
	u, v := extrusionFrame(axis)
	scale := 0.
	for _, i := range verts {
		scale = max(scale, norm(sub(Vec(s.Position[i*3:i*3+3]), center)))
	}
	if scale <= 0 {
		return out
	}
	xyz := func(p Vec) Vec {
		q := mul(sub(p, center), 1/scale)
		return Vec{dot(q, u), dot(q, v), dot(q, axis)}
	}
	points := make([]Vec, len(verts))
	for i, j := range verts {
		points[i] = xyz(Vec(s.Position[j*3 : j*3+3]))
	}

	for _, cone := range []bool{false, true} {
		dim := 3
		if cone {
			dim = 5
		}
		A := make([][]float64, dim)
		B := make([]float64, dim)
		for i := range A {
			A[i] = make([]float64, dim)
		}
		for i, p := range points {
			if i%5 == 2 {
				continue
			}
			x, y, z := p[0], p[1], p[2]
			w := []float64{2 * x, 2 * y, 1, z, z * z}
			val := x*x + y*y
			for j := 0; j < dim; j++ {
				B[j] += w[j] * val
				for k := 0; k < dim; k++ {
					A[j][k] += w[j] * w[k]
				}
			}
		}
		coef, ok := primSolveLinear(A, B)
		if !ok {
			continue
		}
		cx, cy := coef[0], coef[1]
		rad := func(p Vec) float64 { return math.Hypot(p[0]-cx, p[1]-cy) }
		sums, sr, sz, srz, szz := 0., 0., 0., 0., 0.
		for i, p := range points {
			if i%5 == 2 {
				continue
			}
			r, z := rad(p), p[2]
			sums++
			sr += r
			sz += z
			srz += r * z
			szz += z * z
		}
		if sums == 0 {
			continue
		}
		slope := 0.
		if cone {
			den := sums*szz - sz*sz
			if math.Abs(den) < 1e-10 {
				continue
			}
			slope = (sums*srz - sr*sz) / den
		}
		r0 := (sr - slope*sz) / sums
		// A slope smaller than the fit goal is not separately claimed as a
		// cone; the cylinder witness already covers the geometry within goal.
		if r0 <= 0 || math.Abs(slope) > 5 || cone && math.Abs(slope) < goal/scale {
			continue
		}
		var es, raw, an, phi []float64
		heldCount := 0
		positive, negative := 0., 0.
		mx := 0.
		zlo, zhi := math.Inf(1), math.Inf(-1)
		valid := true
		for i, p := range points {
			zlo = min(zlo, p[2])
			zhi = max(zhi, p[2])
			rr := r0 + slope*p[2]
			if rr <= 0 {
				valid = false
				break
			}
			e := math.Abs(rad(p)-rr) / math.Sqrt(1+slope*slope) * scale
			mx = max(mx, e)
			if i%5 == 2 {
				es = append(es, e)
				heldCount++
			}
			phi = append(phi, math.Atan2(p[1]-cy, p[0]-cx))
		}
		if !valid || zhi-zlo < 1e-5 {
			continue
		}
		for _, i := range ids {
			f := faces[i]
			p := xyz(f.center)
			rr := r0 + slope*p[2]
			raw = append(raw, math.Abs(rad(p)-rr)/math.Sqrt(1+slope*slope)*scale)
			n := unit(sub(unit(add(mul(u, p[0]-cx), mul(v, p[1]-cy))), mul(axis, slope)))
			d := dot(n, f.n)
			if d >= 0 {
				positive += f.area
			} else {
				negative += f.area
			}
			an = append(an, math.Acos(max(-1., min(1., math.Abs(d))))*180/math.Pi)
		}
		// Mixed orientation on one analytic surface is never routed as a
		// primitive; consistent inward surfaces preserve a negative sign.
		if min(positive, negative) > .01*(positive+negative) {
			continue
		}
		ep, np := primP95(es), primP95(an)
		sort.Float64s(phi)
		gap := 2*math.Pi - phi[len(phi)-1] + phi[0]
		startAngle := phi[0]
		for i := 1; i < len(phi); i++ {
			if phi[i]-phi[i-1] > gap {
				gap = phi[i] - phi[i-1]
				startAngle = phi[i]
			}
		}
		coverage := (2*math.Pi - gap) * 180 / math.Pi
		if ep > goal || mx > 2*goal || np > 12 || coverage < 45 {
			continue
		}
		out.Kind = "cylinder"
		if cone {
			out.Kind = "cone"
		}
		out.Axis = axis
		out.Origin = add(center, mul(add(mul(u, cx), mul(v, cy)), scale))
		out.HeldOutVertices = heldCount
		out.HeldOutVertexP95 = ep
		out.MaxVertexError = mx
		out.NormalP95 = np
		out.RawCentroidP95 = primP95(raw)
		out.RadiusAtOrigin = r0 * scale
		out.Slope = slope
		out.AxialMin = zlo * scale
		out.AxialMax = zhi * scale
		out.AngularCoverage = coverage
		out.AngularStart = startAngle
		if negative > positive {
			out.Orientation = -1
		} else {
			out.Orientation = 1
		}
		return out
	}
	return out
}

// DetectAnalyticPrimitives is the deterministic production detector. It fits
// in the supplied normalized coordinate system and is scale-invariant by the
// caller's intrinsic-extent-relative goal. The default production grouping is
// primitiveGroupAngleDeg (25 degrees); tests may vary the angle explicitly.
func DetectAnalyticPrimitives(mesh Mesh, angleDeg, goal float64) PrimitiveProbe {
	start := time.Now()
	r := PrimitiveProbe{AngleDeg: angleDeg, Goal: goal}
	if len(mesh.Index) == 0 || goal <= 0 || angleDeg <= 0 || angleDeg >= 180 {
		r.ElapsedMS = float64(time.Since(start)) / 1e6
		return r
	}
	s := weldScan(Scan{Position: mesh.Position, Index: mesh.Index})
	tr := triangleList(s.Position, s.Index)
	faces := make([]primDetectFace, len(tr))
	edges := map[edgeKey][]int{}
	for i, t := range tr {
		n := cross(sub(t.b, t.a), sub(t.c, t.a))
		a := norm(n) / 2
		r.TotalArea += a
		normal := Vec{}
		if a > 0 {
			normal = unit(n)
		}
		faces[i] = primDetectFace{n: normal, center: t.center, area: a, ids: t.ids}
		for k := 0; k < 3; k++ {
			e := edge(t.ids[k], t.ids[(k+1)%3])
			edges[e] = append(edges[e], i)
		}
	}
	adj := make([][]int, len(faces))
	for _, c := range edges {
		if len(c) == 2 {
			adj[c[0]] = append(adj[c[0]], c[1])
			adj[c[1]] = append(adj[c[1]], c[0])
		}
	}
	for _, a := range adj {
		sort.Ints(a)
	}
	seen := make([]bool, len(faces))
	cos := math.Cos(angleDeg * math.Pi / 180)
	for i := range faces {
		if seen[i] || faces[i].area <= 0 {
			continue
		}
		seen[i] = true
		q := []int{i}
		for j := 0; j < len(q); j++ {
			k := q[j]
			for _, l := range adj[k] {
				if !seen[l] && faces[l].area > 0 && dot(faces[k].n, faces[l].n) >= cos {
					seen[l] = true
					q = append(q, l)
				}
			}
		}
		if len(q) < 4 {
			continue
		}
		fit := primFitRegion(s, faces, q, goal)
		if fit.Kind == "unknown" {
			continue
		}
		fit.StableID = fmt.Sprintf("primitive-%s-%d", fit.Kind, fit.firstFace)
		if r.TotalArea > 0 {
			fit.AreaFraction = fit.Area / r.TotalArea
		}
		switch fit.Kind {
		case "plane":
			r.PlaneArea += fit.Area
		case "cylinder":
			r.CylinderArea += fit.Area
		case "cone":
			r.ConeArea += fit.Area
		}
		r.Regions = append(r.Regions, fit)
	}
	sort.SliceStable(r.Regions, func(i, j int) bool {
		if r.Regions[i].Area != r.Regions[j].Area {
			return r.Regions[i].Area > r.Regions[j].Area
		}
		return r.Regions[i].StableID < r.Regions[j].StableID
	})
	r.ElapsedMS = float64(time.Since(start)) / 1e6
	return r
}

type primitiveEigenPair struct {
	val float64
	vec Vec
}

// eigSym3Jacobi diagonalizes a symmetric 3x3 matrix deterministically.
func eigSym3Jacobi(a [3][3]float64) [3]primitiveEigenPair {
	m := a
	v := [3][3]float64{{1, 0, 0}, {0, 1, 0}, {0, 0, 1}}
	scale := 0.0
	for i := 0; i < 3; i++ {
		scale = max(scale, math.Abs(m[0][0]), math.Abs(m[1][1]), math.Abs(m[2][2]))
	}
	if scale == 0 {
		return [3]primitiveEigenPair{{0, Vec{1, 0, 0}}, {0, Vec{0, 1, 0}}, {0, Vec{0, 0, 1}}}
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
		s, c := math.Sincos(.5 * math.Atan2(2*m[p][q], m[p][p]-m[q][q]))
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
	var out [3]primitiveEigenPair
	for k := 0; k < 3; k++ {
		out[k] = primitiveEigenPair{val: m[k][k], vec: Vec{v[0][k], v[1][k], v[2][k]}}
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

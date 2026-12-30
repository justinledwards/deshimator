package solver

import (
	"fmt"
	"math"
	"sort"
	"time"
)

const (
	primitiveGroupAngleDeg            = 25.0
	primitiveDefaultRelativeTolerance = .00085
	primitiveDefaultChordPercent      = 8.0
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

// PrimitiveSelection records one tried canonical replay. CandidateTriangles
// is the replay's triangle count before whole-model comparison.
type PrimitiveSelection struct {
	StableID           string  `json:"stableId"`
	Kind               string  `json:"kind"`
	SourceFaces        int     `json:"sourceFaces"`
	SourceTriangles    int     `json:"sourceTriangles"`
	CandidateTriangles int     `json:"candidateTriangles"`
	Stations           int     `json:"stations"`
	Caps               bool    `json:"caps"`
	Closed             bool    `json:"closed"`
	Phase              float64 `json:"phase"`
	Span               float64 `json:"span"`
	ChordCap           float64 `json:"chordCap"`
	ChordActual        float64 `json:"chordActual"`
	SagittaGoal        float64 `json:"sagittaGoal"`
	SagittaActual      float64 `json:"sagittaActual"`
	FitTolerance       float64 `json:"fitTolerance"`
	FitP95             float64 `json:"fitP95"`
	SourceFit          bool    `json:"sourceFit"`
	Selected           bool    `json:"selected"`
	Note               string  `json:"note,omitempty"`
}

// PrimitiveRouteReport is the opt-in canonical plane/cylinder/cone route
// report. Detection is always recorded on a run; Applied/Selected only become
// true after the existing whole-model gates and guarded comparison accept the
// replay candidate.
type PrimitiveRouteReport struct {
	IntrinsicExtent      float64              `json:"intrinsicExtent"`
	FitToleranceRelative float64              `json:"fitToleranceRelative"`
	ChordPercent         float64              `json:"chordPercent"`
	ChordCapFraction     float64              `json:"chordCapFraction"`
	Probe                *PrimitiveProbe      `json:"probe,omitempty"`
	Selections           []PrimitiveSelection `json:"selections,omitempty"`
	Graph                *FeatureGraphReport  `json:"graph,omitempty"`
	Applied              bool                 `json:"applied"`
	Fallback             bool                 `json:"fallback"`
	FallbackReason       string               `json:"fallbackReason,omitempty"`
	ElapsedMS            float64              `json:"elapsedMs"`
	SourceTriangles      int                  `json:"sourceTriangles"`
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

func primMaxRadius(f PrimitiveRegion) float64 {
	return max(f.RadiusAtOrigin+f.Slope*f.AxialMin, f.RadiusAtOrigin+f.Slope*f.AxialMax)
}

// primReplay builds the canonical mesh for an isolated fit. The angular
// station count obeys both the user chord cap and the sagitta objective.
// Orientation follows the source fit's consistent side sign.
func primReplay(f PrimitiveRegion, chord, sagitta float64, caps bool, phase, span float64) (Mesh, int, bool) {
	r0 := f.RadiusAtOrigin + f.Slope*f.AxialMin
	r1 := f.RadiusAtOrigin + f.Slope*f.AxialMax
	r := max(r0, r1)
	if r0 <= 0 || r1 <= 0 || f.AxialMax <= f.AxialMin || chord <= 0 || sagitta <= 0 {
		return Mesh{}, 0, false
	}
	a := min(2*math.Asin(min(1., chord/(2*r))), 2*math.Acos(max(-1., min(1., 1-sagitta/r))))
	if a <= 0 {
		return Mesh{}, 0, false
	}
	if span <= 0 || span > 2*math.Pi+1e-9 {
		return Mesh{}, 0, false
	}
	closed := math.Abs(span-2*math.Pi) < 1e-9
	if caps && !closed {
		return Mesh{}, 0, false
	}
	n := max(3, int(math.Ceil(span/a)))
	ring := n
	if !closed {
		ring = n + 1
	}
	if n > 100000 {
		return Mesh{}, 0, false
	}
	u, v := extrusionFrame(f.Axis)
	m := Mesh{}
	addPoint := func(p Vec) { m.Position = append(m.Position, p[:]...) }
	for j := 0; j < 2; j++ {
		z, rr := f.AxialMin, r0
		if j == 1 {
			z, rr = f.AxialMax, r1
		}
		for i := 0; i < ring; i++ {
			theta := phase + span*float64(i)/float64(n)
			p := add(f.Origin, add(mul(f.Axis, z), mul(add(mul(u, math.Cos(theta)), mul(v, math.Sin(theta))), rr)))
			addPoint(p)
		}
	}
	for i := 0; i < n; i++ {
		j := (i + 1) % ring
		m.Index = append(m.Index, i, j, j+ring, i, j+ring, i+ring)
	}
	if caps {
		b, t := 2*n, 2*n+1
		addPoint(add(f.Origin, mul(f.Axis, f.AxialMin)))
		addPoint(add(f.Origin, mul(f.Axis, f.AxialMax)))
		for i := 0; i < n; i++ {
			j := (i + 1) % n
			m.Index = append(m.Index, b, j, i, t, n+i, n+j)
		}
	}
	if f.Orientation < 0 {
		for i := 0; i < len(m.Index); i += 3 {
			m.Index[i+1], m.Index[i+2] = m.Index[i+2], m.Index[i+1]
		}
	}
	m.Vertices = len(m.Position) / 3
	m.Triangles = len(m.Index) / 3
	return m, n, true
}

func primSeedPhase(src Scan, f PrimitiveRegion) (float64, bool) {
	maxR := primMaxRadius(f)
	u, v := extrusionFrame(f.Axis)
	for i := 0; i < len(src.Position)/3; i++ {
		p := sub(Vec(src.Position[3*i:3*i+3]), f.Origin)
		a, b := dot(p, u), dot(p, v)
		if math.Hypot(a, b) > .5*maxR {
			return math.Atan2(b, a), true
		}
	}
	return 0, false
}

func primAngleDelta(a, b float64) float64 {
	return math.Abs(math.Atan2(math.Sin(a-b), math.Cos(a-b)))
}

func primMod2Pi(a float64) float64 {
	a = math.Mod(a+2*math.Pi, 2*math.Pi)
	if a < 0 {
		a += 2 * math.Pi
	}
	return a
}

// primOpenTrim recovers the actual angular trim of an isolated open cylinder
// or cone strip from its two axial seam boundary edges. A largest-gap guess is
// deliberately not used: stock tessellation gaps are not seams. Irregular
// trims, holes and one-sided caps fail and leave the ordinary heap path.
func primOpenTrim(src Scan, side PrimitiveRegion, goal float64) (phase, span float64, trimVertices int, ok bool, reason string) {
	maxR := primMaxRadius(side)
	if maxR <= 0 {
		return 0, 0, 0, false, "invalid primitive radius"
	}
	u, v := extrusionFrame(side.Axis)
	angleZ := func(id int) (float64, float64) {
		p := sub(Vec(src.Position[3*id:3*id+3]), side.Origin)
		return math.Atan2(dot(p, v), dot(p, u)), dot(p, side.Axis)
	}
	edges := map[edgeKey]int{}
	for i := 0; i < len(src.Index); i += 3 {
		a, b, c := src.Index[i], src.Index[i+1], src.Index[i+2]
		for _, e := range []edgeKey{edge(a, b), edge(b, c), edge(c, a)} {
			edges[e]++
		}
	}
	boundary := map[int]bool{}
	var seam []float64
	for e, n := range edges {
		if n != 1 {
			continue
		}
		boundary[e[0]] = true
		boundary[e[1]] = true
		a, z := angleZ(e[0])
		b, w := angleZ(e[1])
		if math.Abs(z-w) <= goal || primAngleDelta(a, b)*maxR > 2*goal {
			continue
		}
		found := false
		for _, q := range seam {
			if primAngleDelta(q, a)*maxR <= 2*goal {
				found = true
				break
			}
		}
		if !found {
			seam = append(seam, a)
		}
	}
	trimVertices = len(boundary)
	loops := sourceBoundaryLoopCount(src)
	switch len(seam) {
	case 2:
		if loops != 1 {
			return 0, 0, trimVertices, false, "partial primitive has multiple boundary loops"
		}
		for id := range boundary {
			a, z := angleZ(id)
			onEnd := math.Abs(z-side.AxialMin) <= 2*goal || math.Abs(z-side.AxialMax) <= 2*goal
			onSeam := primAngleDelta(a, seam[0])*maxR <= 2*goal || primAngleDelta(a, seam[1])*maxR <= 2*goal
			if !onEnd && !onSeam {
				return 0, 0, trimVertices, false, "partial primitive has irregular trim"
			}
		}
		sort.Float64s(seam)
		for i := 0; i < 2; i++ {
			a, b := seam[i], seam[1-i]
			w := primMod2Pi(b - a)
			good := true
			for j := 0; j < len(src.Position)/3; j++ {
				q, _ := angleZ(j)
				d := primMod2Pi(q - a)
				if d > w+2*goal/maxR && 2*math.Pi-d > 2*goal/maxR {
					good = false
					break
				}
			}
			if good {
				phase, span = a, w
				ok = true
				break
			}
		}
		if !ok {
			return 0, 0, trimVertices, false, "angular seam interval does not explain source"
		}
		if span*maxR <= 4*goal {
			return 0, 0, trimVertices, false, "partial primitive trim is degenerate"
		}
		return phase, span, trimVertices, true, ""
	case 0:
		// A full 360-degree open tube has two boundary rings and no axial seam.
		if loops != 2 {
			return 0, 0, trimVertices, false, "open primitive with no axial seam is not a closed two-ring tube"
		}
		for id := range boundary {
			_, z := angleZ(id)
			if math.Abs(z-side.AxialMin) > 2*goal && math.Abs(z-side.AxialMax) > 2*goal {
				return 0, 0, trimVertices, false, "open tube has non-axial boundary trim"
			}
		}
		phase, ok = primSeedPhase(src, side)
		if !ok {
			return 0, 0, trimVertices, false, "cannot seed open-tube phase"
		}
		return phase, 2 * math.Pi, trimVertices, true, ""
	default:
		return 0, 0, trimVertices, false, "partial primitive does not have exactly two axial seams"
	}
}

func primBoundaryRecords(base Mesh, id string, kind string, vertices int, capStations int) []FeatureBoundary {
	if kind == "primitive-cylinder" || kind == "primitive-cone" {
		if capStations > 0 {
			return []FeatureBoundary{
				{StableID: "boundary-" + id + "-min", Kind: "primitive-cap-rim", Vertices: capStations, Locked: true, Immutable: true, OwnerRegions: []string{id}},
				{StableID: "boundary-" + id + "-max", Kind: "primitive-cap-rim", Vertices: capStations, Locked: true, Immutable: true, OwnerRegions: []string{id}},
			}
		}
		if vertices > 0 {
			return []FeatureBoundary{{StableID: "boundary-" + id, Kind: "primitive-trim", Vertices: vertices, Locked: true, Immutable: true, OwnerRegions: []string{id}}}
		}
	}
	return nil
}

func primGraph(base Mesh, id, kind string, sourceFaces, candidateFaces int, trueError, tolerance float64, boundaries []FeatureBoundary, target int) *FeatureGraphReport {
	lo, hi := meshBounds(base)
	fg := &FeatureGraphReport{Regions: []FeatureRegion{{StableID: id, Kind: kind, SourceFaces: sourceFaces,
		MinimumUsefulFaces: candidateFaces, AllocatedFaces: candidateFaces, TrueError: trueError,
		Tolerance: tolerance, ConstraintsSatisfied: true, Bounds: Box{lo, hi}}}, Boundaries: boundaries}
	_, plan := AllocateFeatureOptions([]AllocationOption{{StableID: id, Kind: kind, MinFaces: candidateFaces,
		TrueError: trueError, Tolerance: tolerance, ConstraintOK: true}}, target)
	fg.Plan = plan
	return fg
}

type primitiveRouteOutcome struct {
	Report  PrimitiveRouteReport
	Mesh    Mesh
	Locks   []bool
	Graph   *FeatureGraphReport
	Planar  *PlanarRegionStats
	Applied bool
}

func primClosedCaps(src Scan, side PrimitiveRegion, regions []PrimitiveRegion, goal float64) ([]PrimitiveRegion, bool, string) {
	if side.AxialMax-side.AxialMin <= 8*goal {
		return nil, false, "primitive axial height is not separable from caps"
	}
	rMin := side.RadiusAtOrigin + side.Slope*side.AxialMin
	rMax := side.RadiusAtOrigin + side.Slope*side.AxialMax
	var atMin, atMax []PrimitiveRegion
	for _, pr := range regions {
		if pr.Kind != "plane" {
			continue
		}
		if math.Abs(dot(unit(pr.Axis), side.Axis)) < math.Cos(5*math.Pi/180) {
			continue
		}
		seen := map[int]bool{}
		radius := 0.
		tmin, tmax := math.Inf(1), math.Inf(-1)
		for _, fi := range pr.faceIDs {
			for k := 0; k < 3; k++ {
				vid := src.Index[3*fi+k]
				if seen[vid] {
					continue
				}
				seen[vid] = true
				p := sub(Vec(src.Position[3*vid:3*vid+3]), side.Origin)
				t := dot(p, side.Axis)
				tmin, tmax = min(tmin, t), max(tmax, t)
				radius = max(radius, norm(sub(p, mul(side.Axis, t))))
			}
		}
		atMinEnd := math.Abs(tmin-side.AxialMin) <= 2*goal && math.Abs(tmax-side.AxialMin) <= 2*goal
		atMaxEnd := math.Abs(tmin-side.AxialMax) <= 2*goal && math.Abs(tmax-side.AxialMax) <= 2*goal
		if atMinEnd == atMaxEnd {
			continue
		}
		if atMinEnd {
			if dot(pr.Axis, side.Axis) >= 0 || math.Abs(radius-rMin) > max(4*goal, .02*rMin) {
				return nil, false, "primitive min-end cap normal or radius does not match the side"
			}
			atMin = append(atMin, pr)
		} else {
			if dot(pr.Axis, side.Axis) <= 0 || math.Abs(radius-rMax) > max(4*goal, .02*rMax) {
				return nil, false, "primitive max-end cap normal or radius does not match the side"
			}
			atMax = append(atMax, pr)
		}
	}
	if len(atMin) != 1 || len(atMax) != 1 {
		return nil, false, "isolated closed primitive does not have exactly one cap at each end"
	}
	return []PrimitiveRegion{atMin[0], atMax[0]}, true, ""
}

func primAllTrue(n int) []bool {
	l := make([]bool, n)
	for i := range l {
		l[i] = true
	}
	return l
}

func primActualChordSagitta(maxR float64, span float64, n int) (float64, float64) {
	if n <= 0 {
		return math.Inf(1), math.Inf(1)
	}
	return 2 * maxR * math.Sin(span/(2*float64(n))), maxR * (1 - math.Cos(span/(2*float64(n))))
}

// tryPrimitiveRoute attempts only whole-mesh isolated primitives. Mixed or
// connected multi-feature geometry is intentionally reported and left to the
// established guarded source-detail path.
func tryPrimitiveRoute(base Mesh, o BuildOptions) primitiveRouteOutcome {
	start := time.Now()
	out := primitiveRouteOutcome{}
	out.Report.Fallback = true
	out.Report.SourceTriangles = base.Triangles
	relTol := o.SourcePrimitiveTolerance
	if relTol == 0 {
		relTol = primitiveDefaultRelativeTolerance
	}
	chordPct := o.SourcePrimitiveChordPercent
	if chordPct == 0 {
		chordPct = primitiveDefaultChordPercent
	}
	out.Report.FitToleranceRelative = relTol
	out.Report.ChordPercent = chordPct
	out.Report.ChordCapFraction = chordPct / 100
	src := weldScan(Scan{Position: base.Position, Index: base.Index})
	intrinsic := IntrinsicExtent(src)
	out.Report.IntrinsicExtent = intrinsic
	if intrinsic <= 0 || relTol <= 0 || chordPct <= 0 {
		out.Report.FallbackReason = "invalid primitive route tolerance or intrinsic extent"
		out.Report.ElapsedMS = float64(time.Since(start)) / 1e6
		return out
	}
	goal := intrinsic * relTol
	mesh := Mesh{Position: src.Position, Index: src.Index, Vertices: len(src.Position) / 3, Triangles: len(src.Index) / 3}
	probe := DetectAnalyticPrimitives(mesh, primitiveGroupAngleDeg, goal)
	out.Report.Probe = &probe
	topo := TopologyOf(src.Position, src.Index)
	srcTris := len(src.Index) / 3
	reason := "no isolated analytic primitive passed held-out gates"

	finish := func(m Mesh, locks []bool, graph *FeatureGraphReport, planar *PlanarRegionStats, sel PrimitiveSelection) primitiveRouteOutcome {
		out.Mesh, out.Locks, out.Graph, out.Planar, out.Applied = m, locks, graph, planar, true
		out.Report.Applied = true
		out.Report.Fallback = false
		out.Report.FallbackReason = ""
		out.Report.Graph = graph
		out.Report.Selections = []PrimitiveSelection{sel}
		out.Report.ElapsedMS = float64(time.Since(start)) / 1e6
		return out
	}
	attemptReplay := func(side PrimitiveRegion, caps bool, phase, span float64, trimVertices int, capStations int) (Mesh, int, PrimitiveSelection, bool) {
		maxR := primMaxRadius(side)
		chordCap := maxR * chordPct / 100
		sagGoal := goal * .5
		if o.Tolerance > 0 {
			sagGoal = min(sagGoal, o.Tolerance*.25)
		}
		m, n, ok := primReplay(side, chordCap, sagGoal, caps, phase, span)
		if !ok {
			reason = "canonical replay parameters were invalid"
			return Mesh{}, 0, PrimitiveSelection{}, false
		}
		chordActual, sagActual := primActualChordSagitta(maxR, span, n)
		sel := PrimitiveSelection{StableID: side.StableID, Kind: side.Kind, SourceFaces: srcTris,
			SourceTriangles: srcTris, CandidateTriangles: m.Triangles, Stations: n, Caps: caps,
			Closed: math.Abs(span-2*math.Pi) < 1e-9, Phase: phase, Span: span, ChordCap: chordCap,
			ChordActual: chordActual, SagittaGoal: sagGoal, SagittaActual: sagActual,
			FitTolerance: goal, FitP95: side.HeldOutVertexP95, SourceFit: true}
		if chordActual > chordCap*(1+1e-9) || sagActual > sagGoal*(1+1e-9) {
			sel.Note = "canonical replay exceeded chord or sagitta objective"
			out.Report.Selections = append(out.Report.Selections, sel)
			reason = sel.Note
			return Mesh{}, 0, sel, false
		}
		if m.Triangles > o.Target {
			sel.Note = fmt.Sprintf("canonical replay %d triangles exceeds target %d", m.Triangles, o.Target)
			out.Report.Selections = append(out.Report.Selections, sel)
			reason = sel.Note
			return Mesh{}, 0, sel, false
		}
		mt := TopologyOf(m.Position, m.Index)
		if mt.NonManifold != 0 || mt.Degenerate != 0 || mt.DuplicateFaces != 0 {
			sel.Note = "canonical replay has non-manifold, degenerate or duplicate faces"
			out.Report.Selections = append(out.Report.Selections, sel)
			reason = sel.Note
			return Mesh{}, 0, sel, false
		}
		if mt.Components != topo.Components || mt.Euler != topo.Euler {
			sel.Note = "canonical replay topology differs from source"
			out.Report.Selections = append(out.Report.Selections, sel)
			reason = sel.Note
			return Mesh{}, 0, sel, false
		}
		if caps {
			if mt.Boundary != 0 || topo.Boundary != 0 {
				sel.Note = "capped primitive replay is not closed"
				out.Report.Selections = append(out.Report.Selections, sel)
				reason = sel.Note
				return Mesh{}, 0, sel, false
			}
		} else {
			if mt.Boundary == 0 || sourceBoundaryLoopCount(Scan{Position: m.Position, Index: m.Index}) != sourceBoundaryLoopCount(src) {
				sel.Note = "open primitive replay changed boundary loop count"
				out.Report.Selections = append(out.Report.Selections, sel)
				reason = sel.Note
				return Mesh{}, 0, sel, false
			}
		}
		return m, n, sel, true
	}

	// Whole-mesh isolated plane. Existing exact planar retriangulation preserves
	// the exact boundary and any hole loops; it is gated by the same target.
	var plane *PrimitiveRegion
	for i := range probe.Regions {
		if probe.Regions[i].Kind == "plane" && (plane == nil || probe.Regions[i].Area > plane.Area) {
			plane = &probe.Regions[i]
		}
	}
	if plane != nil && plane.AreaFraction >= 1-1e-7 && topo.Boundary > 0 {
		planar := SimplifyPlanarExact(base)
		if planar.Planar != nil && planar.Planar.ReplacedComponents > 0 && planar.Triangles > 0 {
			if planar.Triangles > o.Target {
				reason = fmt.Sprintf("exact planar primitive %d triangles exceeds target %d", planar.Triangles, o.Target)
			} else {
				var bounds []FeatureBoundary
				for i, rec := range planar.Planar.Regions {
					bounds = append(bounds, FeatureBoundary{StableID: fmt.Sprintf("boundary-%s-%d", plane.StableID, i), Kind: "planar-loop",
						Vertices: rec.BoundaryVertices, Locked: true, Immutable: true, OwnerRegions: []string{plane.StableID}})
				}
				graph := primGraph(base, plane.StableID, "primitive-plane", srcTris, planar.Triangles, 0, 0, bounds, o.Target)
				sel := PrimitiveSelection{StableID: plane.StableID, Kind: "plane", SourceFaces: srcTris, SourceTriangles: srcTris,
					CandidateTriangles: planar.Triangles, FitTolerance: goal, FitP95: plane.HeldOutVertexP95, SourceFit: true,
					Selected: true, Note: "exact planar retriangulation with unchanged boundary"}
				return finish(planar, primAllTrue(len(planar.Position)/3), graph, planar.Planar, sel)
			}
		} else {
			reason = "exact planar retriangulation rejected the isolated plane"
		}
	}

	// Whole-mesh isolated closed cylinder/cone with two planar caps.
	if topo.Boundary == 0 && topo.Components == 1 && topo.Euler == 2 && topo.NonManifold == 0 && topo.Degenerate == 0 && topo.DuplicateFaces == 0 {
		for _, side := range probe.Regions {
			if (side.Kind != "cylinder" && side.Kind != "cone") || side.Orientation != 1 || side.AngularCoverage < 330 {
				continue
			}
			caps, ok, why := primClosedCaps(src, side, probe.Regions, goal)
			if !ok {
				reason = why
				continue
			}
			accounted := side.Area + caps[0].Area + caps[1].Area
			if accounted < probe.TotalArea*(1-1e-7) {
				reason = "closed primitive leaves unaccounted analytic area"
				continue
			}
			phase, ok := primSeedPhase(src, side)
			if !ok {
				reason = "cannot seed closed primitive phase"
				continue
			}
			m, n, sel, ok := attemptReplay(side, true, phase, 2*math.Pi, 0, 0)
			if !ok {
				continue
			}
			sel.Selected = true
			sel.Note = "isolated closed primitive; common angular stations across side and both caps"
			fitP95 := max(side.HeldOutVertexP95, max(caps[0].HeldOutVertexP95, caps[1].HeldOutVertexP95))
			sel.FitP95 = fitP95
			sel.SourceFaces = srcTris
			bounds := primBoundaryRecords(base, side.StableID, "primitive-"+side.Kind, 0, n)
			graph := primGraph(base, side.StableID, "primitive-"+side.Kind, srcTris, m.Triangles, fitP95, goal, bounds, o.Target)
			return finish(m, primAllTrue(len(m.Position)/3), graph, nil, sel)
		}
	}

	// Whole-mesh isolated open cylinder/cone. Partial cylinders are never
	// capped or closed; their true angular seam interval is recovered from the
	// two axial boundary seam edges.
	if topo.Boundary > 0 && topo.Components == 1 && topo.Euler == 1 && topo.NonManifold == 0 && topo.Degenerate == 0 && topo.DuplicateFaces == 0 {
		for _, side := range probe.Regions {
			if (side.Kind != "cylinder" && side.Kind != "cone") || side.Area < probe.TotalArea*(1-1e-7) {
				continue
			}
			phase, span, trimVertices, ok, why := primOpenTrim(src, side, goal)
			if !ok {
				reason = why
				continue
			}
			m, _, sel, ok := attemptReplay(side, false, phase, span, trimVertices, 0)
			if !ok {
				continue
			}
			sel.Selected = true
			sel.SourceFaces = srcTris
			if sel.Closed {
				sel.Note = "isolated open tube; two boundary rings preserved, no caps added"
			} else {
				sel.Note = "isolated open strip; true axial seam interval preserved, no caps added"
			}
			bounds := primBoundaryRecords(base, side.StableID, "primitive-"+side.Kind, trimVertices, 0)
			graph := primGraph(base, side.StableID, "primitive-"+side.Kind, srcTris, m.Triangles, side.HeldOutVertexP95, goal, bounds, o.Target)
			return finish(m, primAllTrue(len(m.Position)/3), graph, nil, sel)
		}
	}

	out.Report.Fallback = true
	out.Report.FallbackReason = reason
	out.Report.ElapsedMS = float64(time.Since(start)) / 1e6
	return out
}

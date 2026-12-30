package solver

import (
	"math"
	"sort"
)

// StructuredStripReport records one independently retessellated circular or
// toric strip. It is an experimental, source-derived candidate report.
type StructuredStripReport struct {
	RimAligned        bool                 `json:"rimAligned,omitempty"`
	Concentric        *ConcentricFacetPlan `json:"concentric,omitempty"`
	Kind              string               `json:"kind"`
	Index             int                  `json:"index"`
	StableID          string               `json:"stableId"`
	Accepted          bool                 `json:"accepted"`
	Reason            string               `json:"reason,omitempty"`
	SourceFaces       int                  `json:"sourceFaces"`
	OutputFaces       int                  `json:"outputFaces"`
	AzimuthStations   int                  `json:"azimuthStations"`
	MeridianStations  int                  `json:"meridianStations"`
	BoundaryA         int                  `json:"boundaryA"`
	BoundaryB         int                  `json:"boundaryB"`
	RequestedChord    float64              `json:"requestedChord"`
	ProfileTolerance  float64              `json:"profileTolerance"`
	MeridionalSagitta float64              `json:"meridionalSagitta"`
	MaxChordSource    float64              `json:"maxChordSource"`
	MaxChordOutput    float64              `json:"maxChordOutput"`
	CompleteSections  int                  `json:"completeSections"`
	RequiredSections  int                  `json:"requiredSections"`
	BoundaryChordMax  float64              `json:"boundaryChordMax"`
	ResidualP95       float64              `json:"residualP95,omitempty"`
	ResidualMax       float64              `json:"residualMax,omitempty"`
}
type StructuredFilletReport struct {
	Strips          []StructuredStripReport `json:"strips"`
	Replaced        int                     `json:"replaced"`
	Rejected        int                     `json:"rejected"`
	InputTriangles  int                     `json:"inputTriangles"`
	OutputTriangles int                     `json:"outputTriangles"`
	Fallback        bool                    `json:"fallback"`
	FallbackReason  string                  `json:"fallbackReason,omitempty"`
}

type structuredRow struct {
	ids    []int
	angles []float64
}

func normalizeAngle(a float64) float64 {
	a = math.Mod(a, 2*math.Pi)
	if a < 0 {
		a += 2 * math.Pi
	}
	return a
}

func structuredLoopRow(loop []int, P []Vec, origin, axis Vec) (structuredRow, bool) {
	u, v := extrusionFrame(axis)
	type pt struct {
		id  int
		ang float64
	}
	pts := make([]pt, 0, len(loop))
	for _, id := range loop {
		rel := sub(P[id], origin)
		pts = append(pts, pt{id: id, ang: normalizeAngle(math.Atan2(dot(rel, v), dot(rel, u)))})
	}
	sort.Slice(pts, func(i, j int) bool {
		if pts[i].ang != pts[j].ang {
			return pts[i].ang < pts[j].ang
		}
		return pts[i].id < pts[j].id
	})
	for i := 1; i < len(pts); i++ {
		if pts[i].ang-pts[i-1].ang <= 1e-9 {
			return structuredRow{}, false
		}
	}
	inLoop := map[edgeKey]bool{}
	for i, a := range loop {
		b := loop[(i+1)%len(loop)]
		inLoop[edge(a, b)] = true
	}
	for i := range pts {
		if !inLoop[edge(pts[i].id, pts[(i+1)%len(pts)].id)] {
			return structuredRow{}, false
		}
	}
	row := structuredRow{ids: make([]int, len(pts)), angles: make([]float64, len(pts))}
	for i, p := range pts {
		row.ids[i], row.angles[i] = p.id, p.ang
	}
	return row, true
}

// zipperRows triangulates the annulus between two unequal cyclic rows whose
// vertices are ordered counter-clockwise by azimuth. Every vertex is used
// exactly once; boundary edges are exactly the two row cycles.
func zipperRows(A, B structuredRow) ([][3]int, bool) {
	n, m := len(A.ids), len(B.ids)
	if n < 3 || m < 3 {
		return nil, false
	}
	type ev struct {
		ang float64
		id  int
	}
	cut := A.angles[0]
	ae := make([]ev, 0, n)
	for i := 1; i < n; i++ {
		ae = append(ae, ev{A.angles[i], A.ids[i]})
	}
	ae = append(ae, ev{cut + 2*math.Pi, A.ids[0]})
	// First B vertex strictly beyond cut is the next B event.
	k := 0
	for k < m && B.angles[k] <= cut+1e-12 {
		k++
	}
	kk := k % m
	prev := (kk - 1 + m) % m
	be := make([]ev, 0, m)
	for t := 0; t < m; t++ {
		idx := (kk + t) % m
		ang := B.angles[idx]
		if ang <= cut+1e-12 {
			ang += 2 * math.Pi
		}
		be = append(be, ev{ang, B.ids[idx]})
	}
	aCur, bCur := A.ids[0], B.ids[prev]
	var tris [][3]int
	ai, bi := 0, 0
	for ai < len(ae) || bi < len(be) {
		if ai >= len(ae) {
			e := be[bi]
			tris = append(tris, [3]int{aCur, e.id, bCur})
			bCur = e.id
			bi++
			continue
		}
		if bi >= len(be) {
			e := ae[ai]
			tris = append(tris, [3]int{aCur, e.id, bCur})
			aCur = e.id
			ai++
			continue
		}
		ea, eb := ae[ai], be[bi]
		if math.Abs(ea.ang-eb.ang) <= 1e-12 {
			tris = append(tris, [3]int{aCur, ea.id, bCur}, [3]int{ea.id, eb.id, bCur})
			aCur, bCur = ea.id, eb.id
			ai++
			bi++
		} else if ea.ang < eb.ang {
			tris = append(tris, [3]int{aCur, ea.id, bCur})
			aCur = ea.id
			ai++
		} else {
			tris = append(tris, [3]int{aCur, eb.id, bCur})
			bCur = eb.id
			bi++
		}
	}
	out := tris[:0]
	for _, t := range tris {
		if t[0] != t[1] && t[1] != t[2] && t[0] != t[2] {
			out = append(out, t)
		}
	}
	if len(out) < 2 {
		return nil, false
	}
	return out, true
}

func boundaryLoopsFromMap(boundary map[edgeKey][2]int) ([][]int, bool) {
	next := map[int]int{}
	indeg := map[int]int{}
	for _, e := range boundary {
		if _, ok := next[e[0]]; ok {
			return nil, false
		}
		next[e[0]] = e[1]
		indeg[e[1]]++
	}
	for v := range next {
		if indeg[v] != 1 {
			return nil, false
		}
	}
	starts := make([]int, 0, len(next))
	for v := range next {
		starts = append(starts, v)
	}
	sort.Ints(starts)
	seen := map[int]bool{}
	var loops [][]int
	for _, st := range starts {
		if seen[st] {
			continue
		}
		var loop []int
		cur := st
		for !seen[cur] {
			seen[cur] = true
			loop = append(loop, cur)
			cur = next[cur]
		}
		if cur != st || len(loop) < 3 {
			return nil, false
		}
		loops = append(loops, loop)
	}
	return loops, true
}

func ringStripMember(p Vec, f CircularFillet) bool {
	rel := sub(p, f.Center)
	h := -dot(rel, f.Axis)
	q := norm(add(rel, mul(f.Axis, h))) - f.RingRadius
	rf := f.FilletRadius
	return h >= -.006*rf && h <= 1.015*rf &&
		q*float64(f.RadialSign) >= -.006*rf &&
		math.Abs(math.Hypot(q, h-rf)-rf) <= max(.025*rf, .00035*f.RingRadius)
}
func coaxStripMember(p Vec, f CoaxialFillet) bool {
	rel := sub(p, f.AxisOrigin)
	h := dot(rel, f.Axis)
	rad := norm(sub(rel, mul(f.Axis, h)))
	lo, hi := math.Min(f.Start[1], f.End[1]), math.Max(f.Start[1], f.End[1])
	return h >= lo-.004*f.Radius && h <= hi+.004*f.Radius &&
		math.Abs(math.Hypot(rad-f.ArcCenter[0], h-f.ArcCenter[1])-f.Radius) <= max(.025*f.Radius, 2*f.Residual)
}

func loopChordMax(loop []int, P []Vec) float64 {
	maxc := 0.0
	for i, a := range loop {
		b := loop[(i+1)%len(loop)]
		maxc = max(maxc, norm(sub(P[a], P[b])))
	}
	return maxc
}

func structuredStations(f CircularFillet, rf, requested, profileTol, sweep, rhoMax float64) (nAz, nMer int, sagitta float64, ok bool) {
	if requested <= 0 || !finite(requested) || rf <= 0 || !finite(rf) || rhoMax <= 0 || !finite(rhoMax) || profileTol <= 0 || !finite(profileTol) || sweep <= 0 {
		return 0, 0, 0, false
	}
	nAz = segmentsForChord(rhoMax, 2*math.Pi, requested)
	if nAz < 3 {
		nAz = 3
	}
	if nAz > 1024 {
		return 0, 0, 0, false
	}
	ratio := min(profileTol/rf, .95)
	merByRes := int(math.Ceil(sweep / (2 * math.Acos(1-ratio))))
	merByChord := segmentsForChord(rf, sweep, requested)
	nMer = max(2, max(merByRes, merByChord))
	if nMer > 512 {
		return 0, 0, 0, false
	}
	sagitta = rf * (1 - math.Cos(sweep/(2*float64(nMer))))
	return nAz, nMer, sagitta, true
}

func structuredPoint(P, newPts []Vec, id int) Vec {
	if id < len(P) {
		return P[id]
	}
	return newPts[id-len(P)]
}

func replaceFaces(base [][3]int, comp []int, first int, repl [][3]int) [][3]int {
	out := make([][3]int, 0, len(base)-len(comp)+len(repl))
	compSet := map[int]bool{}
	for _, fi := range comp {
		compSet[fi] = true
	}
	for fi, f := range base {
		if compSet[fi] {
			if fi == first {
				out = append(out, repl...)
			}
			continue
		}
		out = append(out, f)
	}
	return out
}

func ringRow(loop []int, P []Vec, f CircularFillet) (meanH, minH, maxH, maxR float64) {
	minH, maxH = math.Inf(1), math.Inf(-1)
	for _, id := range loop {
		rel := sub(P[id], f.Center)
		h := -dot(rel, f.Axis)
		r := norm(add(rel, mul(f.Axis, h)))
		meanH += h
		minH = min(minH, h)
		maxH = max(maxH, h)
		maxR = max(maxR, r)
	}
	meanH /= float64(len(loop))
	return
}
func coaxRow(loop []int, P []Vec, f CoaxialFillet) (meanH, minH, maxH, meanR, maxRad float64) {
	minH, maxH = math.Inf(1), math.Inf(-1)
	for _, id := range loop {
		rel := sub(P[id], f.AxisOrigin)
		h := dot(rel, f.Axis)
		rad := norm(sub(rel, mul(f.Axis, h)))
		meanH += h
		meanR += rad
		maxRad = max(maxRad, rad)
		minH = min(minH, h)
		maxH = max(maxH, h)
	}
	meanH /= float64(len(loop))
	meanR /= float64(len(loop))
	return
}

type structuredProfileRow struct {
	h, r float64
}

// sourceProfileRows clusters strip vertices into cyclic source rows and
// returns mean (h,r) profile stations ordered from loopA to loopB.
func sourceProfileRows(P []Vec, comp []int, F [][3]int, kind string, f CircularFillet, cf CoaxialFillet, origin, axis Vec, loopA, loopB []int, profileTol float64) ([]structuredProfileRow, bool) {
	seen := map[int]bool{}
	type hr struct{ h, r float64 }
	var pts []hr
	for _, fi := range comp {
		for _, id := range F[fi] {
			if seen[id] {
				continue
			}
			seen[id] = true
			rel := sub(P[id], origin)
			if kind == "cap" {
				h := -dot(rel, axis)
				r := norm(add(rel, mul(axis, h)))
				pts = append(pts, hr{h, r})
			} else {
				h := dot(rel, axis)
				r := norm(sub(rel, mul(axis, h)))
				pts = append(pts, hr{h, r})
			}
		}
	}
	if len(pts) < 6 {
		return nil, false
	}
	sort.Slice(pts, func(i, j int) bool {
		if pts[i].h != pts[j].h {
			return pts[i].h < pts[j].h
		}
		return pts[i].r < pts[j].r
	})
	hmin, hmax := pts[0].h, pts[len(pts)-1].h
	span := hmax - hmin
	if !(span > 0) {
		return nil, false
	}
	tolH := max(1e-7, 1e-4*span)
	var rows []structuredProfileRow
	for i := 0; i < len(pts); {
		j := i + 1
		for j < len(pts) && pts[j].h-pts[i].h <= tolH {
			j++
		}
		meanH, meanR := 0.0, 0.0
		for _, p := range pts[i:j] {
			meanH += p.h
			meanR += p.r
		}
		meanH /= float64(j - i)
		meanR /= float64(j - i)
		spread := 0.0
		for _, p := range pts[i:j] {
			spread = max(spread, math.Abs(p.r-meanR))
		}
		fitRes := f.ProfileMaxResidual
		if kind == "coaxial" {
			fitRes = cf.Residual
		}
		if spread > max(profileTol, 2*fitRes)+1e-9 {
			return nil, false
		}
		rows = append(rows, structuredProfileRow{meanH, meanR})
		i = j
	}
	if len(rows) < 2 {
		return nil, false
	}
	meanLoopH := func(loop []int) float64 {
		s := 0.0
		for _, id := range loop {
			rel := sub(P[id], origin)
			if kind == "cap" {
				s += -dot(rel, axis)
			} else {
				s += dot(rel, axis)
			}
		}
		return s / float64(len(loop))
	}
	hA, hB := meanLoopH(loopA), meanLoopH(loopB)
	if math.Abs(rows[0].h-hA) > math.Abs(rows[0].h-hB) {
		// loopA is at higher h; reverse the profile.
		for l, r := 0, len(rows)-1; l < r; l, r = l+1, r-1 {
			rows[l], rows[r] = rows[r], rows[l]
		}
		_ = hA
		_ = hB
	}
	if math.Abs(rows[0].h-hA) > max(4*tolH, 1e-4*span) || math.Abs(rows[len(rows)-1].h-hB) > max(4*tolH, 1e-4*span) {
		return nil, false
	}
	return rows, true
}

// solveMeridianDP finds the minimum-station ordered subsequence of source
// profile rows whose piecewise-linear radial interpolation reproduces every
// skipped source row within profileTol. It is a deterministic anchored DAG
// dynamic program over the fixed start/end boundary rows.
func solveMeridianDP(rows []structuredProfileRow, profileTol float64) (selected []int, maxDev float64, ok bool) {
	n := len(rows)
	if n < 2 || profileTol <= 0 {
		return nil, 0, false
	}
	for i := 1; i < n; i++ {
		if math.Abs(rows[i].h-rows[i-1].h) <= 0 || (rows[i].h > rows[i-1].h) != (rows[1].h > rows[0].h) {
			return nil, 0, false
		}
	}
	adm := make([][]bool, n)
	dev := make([][]float64, n)
	for i := 0; i < n; i++ {
		adm[i] = make([]bool, n)
		dev[i] = make([]float64, n)
		for j := i + 1; j < n; j++ {
			dh := rows[j].h - rows[i].h
			if dh == 0 {
				continue
			}
			md := 0.0
			for k := i + 1; k < j; k++ {
				frac := (rows[k].h - rows[i].h) / dh
				pred := rows[i].r + (rows[j].r-rows[i].r)*frac
				md = max(md, math.Abs(pred-rows[k].r))
			}
			dev[i][j] = md
			adm[i][j] = md <= profileTol*(1+1e-9)
		}
	}
	const inf = int(^uint(0) >> 1)
	dp := make([]int, n)
	prev := make([]int, n)
	for i := range dp {
		dp[i], prev[i] = inf, -1
	}
	dp[0] = 0
	for j := 1; j < n; j++ {
		for i := 0; i < j; i++ {
			if dp[i] == inf || !adm[i][j] {
				continue
			}
			if dp[i]+1 < dp[j] {
				dp[j] = dp[i] + 1
				prev[j] = i
			}
		}
	}
	if dp[n-1] == inf {
		return nil, 0, false
	}
	for cur := n - 1; cur >= 0; cur = prev[cur] {
		selected = append(selected, cur)
		if cur == 0 {
			break
		}
	}
	for l, r := 0, len(selected)-1; l < r; l, r = l+1, r-1 {
		selected[l], selected[r] = selected[r], selected[l]
	}
	for k := 0; k+1 < len(selected); k++ {
		maxDev = max(maxDev, dev[selected[k]][selected[k+1]])
	}
	return selected, maxDev, true
}

// structuredCircularTessellate is the independent circular/toric strip
// retessellation candidate. It preserves exact boundary loop vertices and
// edges, creates independently solved interior azimuth/meridian stations,
// zipper-triangulates unequal cyclic rows, verifies patch coverage/edges,
// boundary chord limits, fitted-circle residual budget and measured chord
// limits, and falls back per feature on any failure.
func structuredCircularTessellate(base Mesh, rep *CircularFilletReport, lockedIn []bool, profileTolNorm float64) (Mesh, []bool, *StructuredFilletReport) {
	return structuredCircularTessellateMasked(base, rep, lockedIn, profileTolNorm, nil)
}

// structuredCircularTessellateMasked is the production mask-aware form used
// by per-feature selection. A nil mask means "all features", preserving the
// existing structured mode byte-for-byte. Features absent from a non-nil mask
// are left on the guarded source route.
func structuredCircularTessellateMasked(base Mesh, rep *CircularFilletReport, lockedIn []bool, profileTolNorm float64, mask map[string]bool, concentric ...bool) (Mesh, []bool, *StructuredFilletReport) {
	nv, nf := len(base.Position)/3, len(base.Index)/3
	P := make([]Vec, nv)
	for i := range P {
		copy(P[i][:], base.Position[3*i:3*i+3])
	}
	F := make([][3]int, nf)
	for i := range F {
		copy(F[i][:], base.Index[3*i:3*i+3])
	}
	outReport := &StructuredFilletReport{InputTriangles: nf, OutputTriangles: nf}
	if rep == nil {
		outReport.Fallback = true
		return base, append([]bool(nil), lockedIn...), outReport
	}
	locked := make([]bool, nv)
	copy(locked, lockedIn)
	efaces := make(map[edgeKey][]int, nf*2)
	activeFaceKeys := make(map[[3]int]int, nf)
	for fi, f := range F {
		activeFaceKeys[faceKey3(f)]++
		for j := 0; j < 3; j++ {
			k := edge(f[j], f[(j+1)%3])
			efaces[k] = append(efaces[k], fi)
		}
	}
	claimed := make([]bool, nf)
	var newPts []Vec
	replacements := map[int][][3]int{}
	replacedFaces := make([]bool, nf)
	inPatch := make([]bool, nf)
	newLocked := append([]bool(nil), locked...)

	process := func(kind string, idx int, f CircularFillet, cf CoaxialFillet) {
		stable := "cap-" + itoa(idx)
		if kind == "coaxial" {
			stable = "coax-" + itoa(idx)
		}
		sr := StructuredStripReport{Kind: kind, Index: idx, StableID: stable}
		if mask != nil && !mask[stable] {
			sr.Reason = "feature route is not selected by per-feature scoring"
			sr.Accepted = false
			outReport.Strips = append(outReport.Strips, sr)
			outReport.Rejected++
			return
		}
		featureFlat := f.Flat
		if kind == "coaxial" {
			featureFlat = cf.Flat
		}
		requested := featureFlat.Requested
		sr.RequestedChord = requested
		sr.MaxChordSource = featureFlat.Source.MaxChord
		sr.RequiredSections = featureFlat.Source.Sections
		reject := func(reason string) {
			sr.Accepted = false
			sr.Reason = reason
			outReport.Strips = append(outReport.Strips, sr)
			outReport.Rejected++
		}
		if requested <= 0 || !finite(requested) {
			reject("no requested flat target")
			return
		}
		if featureFlat.Source.Sections <= 0 || featureFlat.Source.CompleteSections != featureFlat.Source.Sections || featureFlat.Source.MaxChord <= 0 {
			reject("source section audit incomplete")
			return
		}
		rf := f.FilletRadius
		if kind == "coaxial" {
			rf = cf.Radius
		}
		if rf <= 0 || !finite(rf) {
			reject("invalid feature radius")
			return
		}
		profileTol := profileTolNorm
		if profileTol <= 0 {
			profileTol = min(.01*rf, requested*.05)
		}
		sr.ProfileTolerance = profileTol
		if profileTol <= 0 {
			reject("invalid profile tolerance")
			return
		}
		var origin, axis Vec
		if kind == "cap" {
			origin, axis = f.Center, f.Axis
		} else {
			origin, axis = cf.AxisOrigin, cf.Axis
		}
		var comp []int
		for fi := 0; fi < nf; fi++ {
			fi3 := F[fi]
			match := true
			for _, v := range fi3 {
				if kind == "cap" {
					if !ringStripMember(P[v], f) {
						match = false
						break
					}
				} else {
					if !coaxStripMember(P[v], cf) {
						match = false
						break
					}
				}
			}
			if match {
				if claimed[fi] {
					reject("patch overlaps an accepted structured strip")
					return
				}
				comp = append(comp, fi)
			}
		}
		if len(comp) < 2 {
			reject("no connected strip faces")
			return
		}
		for _, fi := range comp {
			inPatch[fi] = true
		}
		defer func() {
			for _, fi := range comp {
				inPatch[fi] = false
			}
		}()
		boundary := map[edgeKey][2]int{}
		bad := false
		for _, fi := range comp {
			fi3 := F[fi]
			for j := 0; j < 3; j++ {
				a, b := fi3[j], fi3[(j+1)%3]
				k := edge(a, b)
				list := efaces[k]
				if len(list) != 2 {
					bad = true
					break
				}
				other := list[0]
				if other == fi {
					other = list[1]
				}
				if inPatch[other] {
					continue
				}
				if _, exists := boundary[k]; exists {
					bad = true
					break
				}
				boundary[k] = [2]int{a, b}
			}
			if bad {
				break
			}
		}
		if bad {
			reject("non-manifold strip boundary")
			return
		}
		loops, ok := boundaryLoopsFromMap(boundary)
		if !ok || len(loops) != 2 {
			reject("strip is not a two-boundary-loop annulus")
			return
		}
		var loopA, loopB []int
		var startMer, sweep, rhoMax float64
		if kind == "cap" {
			ma, mina, maxa, rA := ringRow(loops[0], P, f)
			mb, minb, maxb, rB := ringRow(loops[1], P, f)
			if ma > mb {
				loops[0], loops[1] = loops[1], loops[0]
				ma, mina, maxa, rA, mb, minb, maxb, rB = mb, minb, maxb, rB, ma, mina, maxa, rA
			}
			tolH := max(.08*rf, 4*f.ProfileMaxResidual)
			if mina < -tolH || maxa > .25*rf || minb < .75*rf || maxb > rf+tolH || mb-ma < .5*rf {
				reject("boundary loops do not match tangent/transition rows")
				return
			}
			_ = rA
			_ = rB
			loopA, loopB = loops[0], loops[1]
			sweep = math.Pi / 2
			rhoMax = max(f.RingRadius, f.RingRadius+float64(f.RadialSign)*rf)
			for _, id := range loopA {
				rel := sub(P[id], f.Center)
				h := -dot(rel, f.Axis)
				rhoMax = max(rhoMax, norm(add(rel, mul(f.Axis, h))))
			}
			for _, id := range loopB {
				rel := sub(P[id], f.Center)
				h := -dot(rel, f.Axis)
				rhoMax = max(rhoMax, norm(add(rel, mul(f.Axis, h))))
			}
		} else {
			ma, _, _, ra, maxRa := coaxRow(loops[0], P, cf)
			mb, _, _, rb, maxRb := coaxRow(loops[1], P, cf)
			startH, endH := cf.Start[1], cf.End[1]
			tolH := max(.15*cf.Radius, .25*math.Abs(endH-startH), 4*cf.Residual)
			d0start := math.Abs(ma - startH)
			d0end := math.Abs(ma - endH)
			d1start := math.Abs(mb - startH)
			d1end := math.Abs(mb - endH)
			best0, best1 := math.Min(d0start, d0end), math.Min(d1start, d1end)
			if best0 > tolH || best1 > tolH || math.Min(d0start+d1end, d0end+d1start) > tolH {
				reject("boundary loops do not match coaxial arc transitions")
				return
			}
			if d0start+d1end <= d0end+d1start {
				loopA, loopB = loops[0], loops[1]
				_ = ra
				_ = rb
				_ = maxRa
				_ = maxRb
			} else {
				loopA, loopB = loops[1], loops[0]
			}
			lambda0 := math.Atan2(cf.Start[1]-cf.ArcCenter[1], cf.Start[0]-cf.ArcCenter[0])
			lambda1 := math.Atan2(cf.End[1]-cf.ArcCenter[1], cf.End[0]-cf.ArcCenter[0])
			sweep = math.Atan2(math.Sin(lambda1-lambda0), math.Cos(lambda1-lambda0))
			if math.Abs(sweep) < .25 || math.Abs(sweep) > 2.4 {
				reject("coaxial arc sweep invalid")
				return
			}
			if math.Abs(math.Abs(sweep)-cf.SweepDegrees*math.Pi/180) > .35 {
				reject("coaxial sweep differs from reported arc")
				return
			}
			startMer = lambda0
			for t := 0; t <= 64; t++ {
				phi := startMer + sweep*float64(t)/64
				rd := cf.ArcCenter[0] + cf.Radius*math.Cos(phi)
				if rd > rhoMax {
					rhoMax = rd
				}
			}
			for _, id := range loopA {
				rel := sub(P[id], cf.AxisOrigin)
				h := dot(rel, cf.Axis)
				rhoMax = max(rhoMax, norm(sub(rel, mul(cf.Axis, h))))
			}
			for _, id := range loopB {
				rel := sub(P[id], cf.AxisOrigin)
				h := dot(rel, cf.Axis)
				rhoMax = max(rhoMax, norm(sub(rel, mul(cf.Axis, h))))
			}
		}
		if loopA == nil || len(loopA) < 3 || loopB == nil || len(loopB) < 3 {
			reject("empty boundary loop")
			return
		}
		bmax := max(loopChordMax(loopA, P), loopChordMax(loopB, P))
		sr.BoundaryChordMax = bmax
		if bmax > requested*(1+1e-6) {
			reject("shared boundary chord already exceeds requested limit")
			return
		}
		nAz := segmentsForChord(rhoMax, 2*math.Pi, requested)
		if nAz < 3 {
			nAz = 3
		}
		if nAz > 1024 {
			reject("azimuth station count exceeds bound")
			return
		}
		profileRows, ok := sourceProfileRows(P, comp, F, kind, f, cf, origin, axis, loopA, loopB, profileTol)
		if !ok {
			reject("source profile rows not clean concentric rows")
			return
		}
		selected, sagitta, ok := solveMeridianDP(profileRows, profileTol)
		if !ok || len(selected) < 2 {
			reject("meridian profile DP failed")
			return
		}
		nMer := len(selected) - 1
		if sagitta > profileTol*(1+1e-6) {
			reject("meridional profile residual exceeds tolerance")
			return
		}
		sr.AzimuthStations, sr.MeridianStations, sr.MeridionalSagitta = nAz, nMer, sagitta
		u, v := extrusionFrame(axis)
		rowA, okA := structuredLoopRow(loopA, P, origin, axis)
		rowB, okB := structuredLoopRow(loopB, P, origin, axis)
		if !okA || !okB {
			reject("boundary loop is not azimuth-monotone")
			return
		}
		sr.BoundaryA, sr.BoundaryB = len(rowA.ids), len(rowB.ids)
		// Opt-in adaptive azimuth allocation for measured compatible rings.
		// Fixed trim rows are never moved. Irregular rim phases are bridged
		// using the existing zipper without claiming rim alignment.
		var plan *ConcentricFacetPlan
		if len(concentric) > 0 && concentric[0] && len(selected) > 2 {
			uniform := func(r structuredRow) bool {
				step := 2 * math.Pi / float64(len(r.angles))
				for i, a := range r.angles {
					b := r.angles[(i+1)%len(r.angles)]
					if i == len(r.angles)-1 {
						b += 2 * math.Pi
					}
					if math.Abs(b-a-step) > 1e-4 {
						return false
					}
				}
				return true
			}
			na, nb := len(rowA.ids), len(rowB.ids)
			g := facetGCD(na, nb)
			common := na / g * nb
			// An irregular original rim can still remain immutable while a
			// common phase is used across the newly generated interior rows.
			// The zipper then connects the exact old rim to that lattice.
			// Do not infer repetition or modify rim vertices from a count.
			rimAligned := uniform(rowA) && uniform(rowB) && common <= 1024 && math.Abs(math.Remainder(rowA.angles[0]-rowB.angles[0], 2*math.Pi/float64(common))) <= 1e-4
			if !rimAligned {
				g = 1
			}
			var goals []CircularFacetGoal
			for _, k := range selected[1 : len(selected)-1] {
				goals = append(goals, CircularFacetGoal{Radius: profileRows[k].r, MaxChord: requested})
			}
			p, err := PlanConcentricFacets(goals, g, rowA.angles[0], 1024, 0)
			if err != nil {
				reject(err.Error())
				return
			}
			if rimAligned {
				lattice := p.CommonSegments / facetGCD(p.CommonSegments, common) * common
				if lattice <= 1024 {
					p.CommonSegments = lattice
					sr.RimAligned = true
				}
			}
			plan = &p
			sr.Concentric = plan
			sr.AzimuthStations = p.CommonSegments
		}

		newStart := len(newPts)
		rows := make([]structuredRow, 0, nMer+1)
		rows = append(rows, rowA)
		// Interior rows follow the selected source-profile meridian stations;
		// azimuth stations are independently uniform.
		for si := 1; si+1 < len(selected); si++ {
			pr := profileRows[selected[si]]
			count, phase := nAz, 0.
			if plan != nil {
				count = plan.Rings[si-1].Segments
				phase = math.Mod(plan.Phase, 2*math.Pi/float64(count))
			}
			ids := make([]int, count)
			ang := make([]float64, count)
			for j := 0; j < count; j++ {
				theta := phase + 2*math.Pi*float64(j)/float64(count)
				dir := add(mul(u, math.Cos(theta)), mul(v, math.Sin(theta)))
				var p Vec
				if kind == "cap" {
					p = add(f.Center, add(mul(f.Axis, -pr.h), mul(dir, pr.r)))
				} else {
					p = add(cf.AxisOrigin, add(mul(axis, pr.h), mul(dir, pr.r)))
				}
				ids[j] = len(P) + len(newPts)
				newPts = append(newPts, p)
				ang[j] = theta
			}
			rows = append(rows, structuredRow{ids: ids, angles: ang})
		}
		rows = append(rows, rowB)
		var newFaces [][3]int
		for i := 0; i+1 < len(rows); i++ {
			tr, ok := zipperRows(rows[i], rows[i+1])
			if !ok {
				newPts = newPts[:newStart]
				reject("zipper triangulation failed")
				return
			}
			newFaces = append(newFaces, tr...)
		}
		// Local topology, non-degeneracy and orientation checks.
		ecount := map[edgeKey]int{}
		edir := map[edgeKey][2]int{}
		fkeys := map[[3]int]bool{}
		valid := true
		for _, t := range newFaces {
			if t[0] == t[1] || t[1] == t[2] || t[0] == t[2] {
				valid = false
				break
			}
			if fkeys[faceKey3(t)] {
				valid = false
				break
			}
			fkeys[faceKey3(t)] = true
			pa, pb, pc := structuredPoint(P, newPts, t[0]), structuredPoint(P, newPts, t[1]), structuredPoint(P, newPts, t[2])
			if norm(cross(sub(pb, pa), sub(pc, pa))) < 1e-7 {
				valid = false
				break
			}
			for j := 0; j < 3; j++ {
				a, b := t[j], t[(j+1)%3]
				kk := edge(a, b)
				ecount[kk]++
				if ecount[kk] == 1 {
					edir[kk] = [2]int{a, b}
				} else if ecount[kk] == 2 {
					first := edir[kk]
					if first[0] == a && first[1] == b {
						valid = false
					}
				} else {
					valid = false
				}
			}
			if !valid {
				break
			}
		}
		if valid {
			for k := range boundary {
				if ecount[k] != 1 {
					valid = false
					break
				}
			}
			for k, cnt := range ecount {
				_, isB := boundary[k]
				if isB && cnt != 1 || !isB && cnt != 2 {
					valid = false
					break
				}
			}
		}
		if valid {
			// Orientation relation to source patch boundary directions.
			match, mismatch := 0, 0
			for k, srcDir := range boundary {
				d := edir[k]
				if d == srcDir {
					match++
				} else if d[0] == srcDir[1] && d[1] == srcDir[0] {
					mismatch++
				} else {
					valid = false
					break
				}
			}
			if valid && match > 0 && mismatch > 0 {
				valid = false
			}
			if valid && mismatch > 0 {
				for i := range newFaces {
					newFaces[i][1], newFaces[i][2] = newFaces[i][2], newFaces[i][1]
				}
			}
		}
		if valid {
			keyDelta := map[[3]int]int{}
			for _, fi := range comp {
				keyDelta[faceKey3(F[fi])]--
			}
			for _, fc := range newFaces {
				keyDelta[faceKey3(fc)]++
			}
			for k, d := range keyDelta {
				if activeFaceKeys[k]+d > 1 {
					valid = false
					break
				}
			}
		}
		if !valid {
			newPts = newPts[:newStart]
			reject("strip topology/face collision validation failed")
			return
		}
		// Chord audit for this feature on the candidate patch.
		Ptmp := make([]Vec, 0, len(P)+len(newPts))
		Ptmp = append(Ptmp, P...)
		Ptmp = append(Ptmp, newPts...)
		Ftmp := replaceFaces(F, comp, comp[0], newFaces)
		var outMeasure CircularFlatMeasure
		if kind == "cap" {
			outMeasure = capFlatMeasure(Ptmp, Ftmp, f)
		} else {
			outMeasure = coaxFlatMeasure(Ptmp, Ftmp, cf)
		}
		sr.MaxChordOutput = outMeasure.MaxChord
		sr.CompleteSections = outMeasure.CompleteSections
		if outMeasure.CompleteSections != outMeasure.Sections || outMeasure.MaxChord > requested*(1+1e-6) {
			newPts = newPts[:newStart]
			reject("structured patch failed measured section/chord audit")
			return
		}
		if len(newFaces) >= len(comp) {
			newPts = newPts[:newStart]
			reject("structured patch does not reduce triangle allocation")
			return
		}
		resComplete, resP95, resMax, resOK := circularResidualAudit(P, Ptmp, F, Ftmp, kind, f, cf)
		sr.ResidualP95, sr.ResidualMax = resP95, resMax
		fitRes := f.ProfileMaxResidual
		if kind == "coaxial" {
			fitRes = cf.Residual
		}
		resP95Bound := max(2*profileTol, 4*fitRes)
		resMaxBound := max(4*profileTol, 8*fitRes)
		if !resOK || resComplete != len(circResidualFractions) || resP95 > resP95Bound*(1+1e-6) || resMax > resMaxBound*(1+1e-6) {
			newPts = newPts[:newStart]
			reject("structured patch failed signed corrected profile residual gate")
			return
		}
		// Accept this strip.
		for _, fi := range comp {
			claimed[fi] = true
			replacedFaces[fi] = true
		}
		for k, d := range mapDelta(comp, F, newFaces) {
			activeFaceKeys[k] += d
			if activeFaceKeys[k] <= 0 {
				delete(activeFaceKeys, k)
			}
		}
		sort.Ints(comp)
		first := comp[0]
		replacements[first] = newFaces
		for len(newLocked) < len(P)+len(newPts) {
			newLocked = append(newLocked, true)
		}
		for _, loop := range loops {
			for _, id := range loop {
				if id < len(newLocked) {
					newLocked[id] = true
				}
			}
		}
		sr.Accepted = true
		sr.SourceFaces = len(comp)
		sr.OutputFaces = len(newFaces)
		outReport.Strips = append(outReport.Strips, sr)
		outReport.Replaced++
		locked = newLocked
	}
	for i := range rep.Rings {
		process("cap", i, rep.Rings[i], CoaxialFillet{})
	}
	for i := range rep.Coaxial {
		process("coaxial", i, CircularFillet{}, rep.Coaxial[i])
	}
	if outReport.Replaced == 0 {
		outReport.Fallback = true
		outReport.OutputTriangles = nf
		return base, append([]bool(nil), lockedIn...), outReport
	}
	Fnew := make([][3]int, 0, nf)
	for fi := 0; fi < nf; fi++ {
		if replacedFaces[fi] {
			if repl, ok := replacements[fi]; ok {
				Fnew = append(Fnew, repl...)
			}
			continue
		}
		Fnew = append(Fnew, F[fi])
	}
	Pnew := append(append([]Vec(nil), P...), newPts...)
	out := base
	out.Position = make([]float64, 0, len(Pnew)*3)
	for _, p := range Pnew {
		out.Position = append(out.Position, p[:]...)
	}
	out.Index = make([]int, 0, len(Fnew)*3)
	for _, f := range Fnew {
		out.Index = append(out.Index, f[:]...)
	}
	out.Vertices = len(Pnew)
	out.Triangles = len(Fnew)
	outReport.OutputTriangles = len(Fnew)
	if len(newLocked) < len(Pnew) {
		newLocked = append(newLocked, make([]bool, len(Pnew)-len(newLocked))...)
	}
	return out, newLocked, outReport
}

func mapDelta(comp []int, F [][3]int, newFaces [][3]int) map[[3]int]int {
	d := map[[3]int]int{}
	for _, fi := range comp {
		d[faceKey3(F[fi])]--
	}
	for _, f := range newFaces {
		d[faceKey3(f)]++
	}
	return d
}
func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b [20]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	return string(b[i:])
}

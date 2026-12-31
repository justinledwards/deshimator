package solve

import (
	"fmt"
	"math"
	"sort"

	mf "meshfeatures"
)

// subtypeChart is one frozen fitted chart from Neon's surface subtype
// detector: either a whole single-chart region or a measured subpatch of a
// larger freeform region, identified by its exposed face membership.
type subtypeChart struct {
	region          int
	subpatch        int
	split           string
	faces           []int
	area            float64
	kind            string
	coverage        float64
	confidence      float64
	heldOutP95      float64
	maxError        float64
	normalAgreement float64
	frame           *mf.LocalFrame
	winner          *mf.SubtypeHypothesis
}

func subtypeWinnerFrame(st *mf.SurfaceSubtype) *mf.LocalFrame {
	if st == nil {
		return nil
	}
	if st.Winner != nil && st.Winner.Frame != nil {
		return st.Winner.Frame
	}
	return st.Frame
}

// singleChartSubtypes selects supported whole-region winners in descending
// measured area. It never guesses a frame or re-fit; it only consumes the
// accepted frozen subtype hypothesis.
func singleChartSubtypes(p *part) []subtypeChart {
	if p.report == nil {
		return nil
	}
	var out []subtypeChart
	for i, reg := range p.report.Regions {
		st := reg.Subtype
		if st == nil || len(st.Subpatches) != 0 {
			continue
		}
		w := st.Winner
		fr := subtypeWinnerFrame(st)
		if w == nil || fr == nil || !w.Accepted || len(w.Coefficients) == 0 {
			continue
		}
		switch w.Kind {
		case "near_planar", "quadratic_elliptic", "quadratic_hyperbolic", "quadratic_parabolic", "cubic":
		default:
			continue
		}
		if st.CoveredFrac < .8 {
			continue
		}
		out = append(out, subtypeChart{
			region: i, faces: regionFaces(p, i), area: reg.Area, kind: w.Kind, coverage: st.CoveredFrac,
			confidence: w.Confidence, heldOutP95: w.HeldOutP95, maxError: w.MaxError,
			normalAgreement: w.NormalAgreement, frame: fr, winner: w,
		})
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].area != out[j].area {
			return out[i].area > out[j].area
		}
		return out[i].region < out[j].region
	})
	return out
}

// subtypeCharts returns supported whole-region charts plus supported
// subpatches of the large multi-chart regions, ranked by measured area.
func subtypeCharts(p *part) []subtypeChart {
	out := singleChartSubtypes(p)
	if p.report == nil {
		return out
	}
	for ri, reg := range p.report.Regions {
		st := reg.Subtype
		if st == nil {
			continue
		}
		for _, sp := range st.Subpatches {
			w := sp.Winner
			fr := sp.Frame
			if fr == nil && w != nil {
				fr = w.Frame
			}
			if w == nil || fr == nil || !w.Accepted || len(w.Coefficients) == 0 || len(sp.FaceIDs) == 0 {
				continue
			}
			switch w.Kind {
			case "near_planar", "quadratic_elliptic", "quadratic_hyperbolic", "quadratic_parabolic", "cubic":
			default:
				continue
			}
			out = append(out, subtypeChart{
				region: ri, subpatch: sp.ID, faces: append([]int(nil), sp.FaceIDs...), area: sp.Area,
				kind: w.Kind, coverage: 1, confidence: w.Confidence, heldOutP95: w.HeldOutP95,
				maxError: w.MaxError, normalAgreement: w.NormalAgreement, frame: fr, winner: w,
			})
		}
	}
	// Boundary-incapable charts are dropped before sorting so budgeted native
	// builds always select trimmable charts.
	valid := make([]subtypeChart, 0, len(out))
	for _, c := range out {
		if subtypeChartBoundaryOK(p, c) {
			valid = append(valid, c)
		}
	}
	out = valid
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].area != out[j].area {
			return out[i].area > out[j].area
		}
		if out[i].region != out[j].region {
			return out[i].region < out[j].region
		}
		if out[i].subpatch != out[j].subpatch {
			return out[i].subpatch < out[j].subpatch
		}
		return out[i].faces[0] < out[j].faces[0]
	})
	return out
}

func frameVec(v mf.Vec) V { return V{v[0], v[1], v[2]} }

// splitChartAtParentSign divides a mixed frozen chart into connected
// same-sign face components relative to the audited coarse hull. Each component
// keeps the frozen winner/frame but uses its own measured footprint, so the
// parent surface is replaced/trimmed at the measured sign boundary instead of
// being tangentially fused across a whole mixed chart. Pure-sign charts pass
// through unchanged.
func (p *part) splitChartAtParentSign(base coarseBase, c subtypeChart) []subtypeChart {
	if len(c.faces) == 0 {
		return []subtypeChart{c}
	}
	type edgeKey [2]int
	key := func(a, b int) edgeKey {
		if a > b {
			a, b = b, a
		}
		return edgeKey{a, b}
	}
	inChart := make(map[int]bool, len(c.faces))
	outside := make(map[int]bool, len(c.faces))
	edgeFaces := make(map[edgeKey][]int, len(c.faces)*2)
	outCount := 0
	area := 0.
	for _, fi := range c.faces {
		if fi < 0 || fi >= p.m.Triangles {
			continue
		}
		inChart[fi] = true
		area += p.m.Areas[fi]
		a, b, cc := p.m.Triangle(fi)
		cent := mul(add(add(V(a), V(b)), V(cc)), 1.0/3)
		sgn := base.signedMargin(cent) > 0
		outside[fi] = sgn
		if sgn {
			outCount++
		}
		for k := 0; k < 3; k++ {
			x, y := p.m.Idx[3*fi+k], p.m.Idx[3*fi+(k+1)%3]
			if x == y {
				continue
			}
			ek := key(x, y)
			edgeFaces[ek] = append(edgeFaces[ek], fi)
		}
	}
	if len(inChart) == 0 {
		return nil
	}
	frac := float64(outCount) / float64(len(inChart))
	if frac >= .98 || frac <= .02 {
		return []subtypeChart{c}
	}
	seen := make(map[int]bool, len(inChart))
	var parts []subtypeChart
	for _, start := range c.faces {
		if !inChart[start] || seen[start] {
			continue
		}
		sgn := outside[start]
		comp := []int{start}
		seen[start] = true
		for head := 0; head < len(comp); head++ {
			fi := comp[head]
			for k := 0; k < 3; k++ {
				x, y := p.m.Idx[3*fi+k], p.m.Idx[3*fi+(k+1)%3]
				if x == y {
					continue
				}
				for _, nb := range edgeFaces[key(x, y)] {
					if !inChart[nb] || seen[nb] || outside[nb] != sgn {
						continue
					}
					seen[nb] = true
					comp = append(comp, nb)
				}
			}
		}
		partArea := 0.
		for _, fi := range comp {
			partArea += p.m.Areas[fi]
		}
		if len(comp) < 8 || partArea < max(c.area*.01, 1e-9) {
			continue
		}
		part := c
		part.faces = append([]int(nil), comp...)
		sort.Ints(part.faces)
		part.area = partArea
		if sgn {
			part.split = "outside"
		} else {
			part.split = "inside"
		}
		if !subtypeChartBoundaryOK(p, part) {
			continue
		}
		parts = append(parts, part)
	}
	return parts
}

// subtypeChartBoundaryOK verifies that a chart's measured face set has a
// single valid outer boundary loop. Multiple outer loops or a non-manifold
// face-set boundary cannot be trimmed by the native prism route, so such
// charts are excluded from selection instead of failing budgeted builds.
func subtypeChartBoundaryOK(p *part, c subtypeChart) bool {
	if c.frame == nil {
		return false
	}
	loops, err := faceSetBoundaryLoops(p, c.faces)
	if err != nil || len(loops) == 0 {
		return false
	}
	U, Vv := frameVec(c.frame.U), frameVec(c.frame.V)
	outer := 0
	for i := range loops {
		nested := false
		for j := range loops {
			if i != j && polygonContains2D(loops[i][0], loops[j], U, Vv) {
				nested = true
				break
			}
		}
		if !nested {
			outer++
		}
	}
	return outer == 1
}

func subtypeFrameCoordinates(fr *mf.LocalFrame, q V) (u, v, z float64) {
	q0 := sub(q, frameVec(fr.Origin))
	inv := 1 / fr.Scale
	return dot(q0, frameVec(fr.U)) * inv, dot(q0, frameVec(fr.V)) * inv, dot(q0, frameVec(fr.N)) * inv
}

// subtypeHeight evaluates the frozen normalized height polynomial and its
// tangent derivatives. Coefficient ordering follows meshfeatures.polyModel.
func subtypeHeight(kind string, c []float64, u, v float64) (f, dfu, dfv float64, ok bool) {
	switch kind {
	case "near_planar":
		if len(c) < 3 {
			return 0, 0, 0, false
		}
		return c[0] + c[1]*u + c[2]*v, c[1], c[2], true
	case "quadratic_elliptic", "quadratic_hyperbolic", "quadratic_parabolic":
		if len(c) < 6 {
			return 0, 0, 0, false
		}
		u2, v2 := u*u, v*v
		f = c[0] + c[1]*u + c[2]*v + c[3]*u2 + c[4]*u*v + c[5]*v2
		return f, c[1] + 2*c[3]*u + c[4]*v, c[2] + c[4]*u + 2*c[5]*v, true
	case "cubic":
		if len(c) < 10 {
			return 0, 0, 0, false
		}
		u2, v2 := u*u, v*v
		f = c[0] + c[1]*u + c[2]*v + c[3]*u2 + c[4]*u*v + c[5]*v2 +
			c[6]*u2*u + c[7]*u2*v + c[8]*u*v2 + c[9]*v2*v
		dfu = c[1] + 2*c[3]*u + c[4]*v + 3*c[6]*u2 + 2*c[7]*u*v + c[8]*v2
		dfv = c[2] + c[4]*u + 2*c[5]*v + c[7]*u2 + 2*c[8]*u*v + 3*c[9]*v2
		return f, dfu, dfv, true
	}
	return 0, 0, 0, false
}

// subtypeSurfacePoint evaluates the frozen fitted surface at normalized (u,v)
// and returns the fitted outward normal. The fit's normal agreement is with a
// frame whose N is the height axis, so the returned normal follows the same
// sign convention as the accepted hypothesis.
func subtypeSurfacePoint(fr *mf.LocalFrame, kind string, c []float64, u, v float64) (p, n V, f float64, ok bool) {
	f, dfu, dfv, ok := subtypeHeight(kind, c, u, v)
	if !ok {
		return V{}, V{}, 0, false
	}
	origin, U, Vv, N := frameVec(fr.Origin), frameVec(fr.U), frameVec(fr.V), frameVec(fr.N)
	tangent := add(mul(U, u), mul(Vv, v))
	p = add(origin, mul(add(tangent, mul(N, f)), fr.Scale))
	n = unit(sub(sub(N, mul(U, dfu)), mul(Vv, dfv)))
	return p, n, f, true
}

func regionFaces(p *part, region int) []int {
	var out []int
	if p.report == nil {
		return nil
	}
	for i := 0; i < p.m.Triangles; i++ {
		if i < len(p.report.FaceRegion) && p.report.FaceRegion[i] == region {
			out = append(out, i)
		}
	}
	return out
}

// subtypeChartResidual evaluates the frozen surface at the measured region
// vertices using the same normalized height metric as the subtype fit.
func subtypeChartResidual(p *part, c subtypeChart) (p95, maxErr float64, samples int) {
	if c.frame == nil || c.winner == nil {
		return 0, 0, 0
	}
	faces := c.faces
	if len(faces) == 0 {
		faces = regionFaces(p, c.region)
	}
	seen := map[int]bool{}
	var ds []float64
	for _, fi := range faces {
		for k := 0; k < 3; k++ {
			vi := p.m.Idx[3*fi+k]
			if seen[vi] {
				continue
			}
			seen[vi] = true
			q := point(p.m, vi)
			u, v, z := subtypeFrameCoordinates(c.frame, q)
			f, dfu, dfv, ok := subtypeHeight(c.kind, c.winner.Coefficients, u, v)
			if !ok {
				continue
			}
			cosSlope := max(.25, 1/math.Sqrt(dfu*dfu+dfv*dfv+1))
			ds = append(ds, math.Abs(z-f)*c.frame.Scale*cosSlope)
		}
	}
	if len(ds) == 0 {
		return 0, 0, 0
	}
	sort.Float64s(ds)
	p95 = ds[int(math.Floor(float64(len(ds)-1)*.95))]
	return p95, ds[len(ds)-1], len(ds)
}

func lessPoint(a, b V) bool {
	for k := 0; k < 3; k++ {
		if a[k] != b[k] {
			return a[k] < b[k]
		}
	}
	return false
}

func canonicalizeLoop(pts []V) []V {
	n := len(pts)
	if n < 3 {
		return pts
	}
	minIdx := 0
	for i := 1; i < n; i++ {
		if lessPoint(pts[i], pts[minIdx]) {
			minIdx = i
		}
	}
	out := append(append([]V(nil), pts[minIdx:]...), pts[:minIdx]...)
	if lessPoint(out[n-1], out[1]) {
		rev := append([]V(nil), out[0])
		for i := n - 1; i >= 1; i-- {
			rev = append(rev, out[i])
		}
		out = rev
	}
	return out
}

// regionBoundaryLoops traces the measured open boundary of one region from
// its mesh faces. It returns deterministic closed loops; non-manifold or
// pinched boundary vertices reject rather than guessing.
func regionBoundaryLoops(p *part, region int) ([][]V, error) {
	return faceSetBoundaryLoops(p, regionFaces(p, region))
}

func faceSetBoundaryLoops(p *part, faces []int) ([][]V, error) {
	if len(faces) == 0 {
		return nil, fmt.Errorf("empty face set")
	}
	type ek [2]int
	key := func(a, b int) ek {
		if a > b {
			a, b = b, a
		}
		return ek{a, b}
	}
	count := map[ek]int{}
	for _, i := range faces {
		if i < 0 || i >= p.m.Triangles {
			continue
		}
		for k := 0; k < 3; k++ {
			a, b := p.m.Idx[3*i+k], p.m.Idx[3*i+(k+1)%3]
			if a == b {
				continue
			}
			count[key(a, b)]++
		}
	}
	adj := map[int][]int{}
	for e, c := range count {
		if c != 1 {
			continue
		}
		adj[e[0]] = append(adj[e[0]], e[1])
		adj[e[1]] = append(adj[e[1]], e[0])
	}
	for v, ns := range adj {
		if len(ns) != 2 {
			return nil, fmt.Errorf("face set boundary vertex %d has degree %d", v, len(ns))
		}
	}
	used := map[ek]bool{}
	var loops [][]V
	for start := range adj {
		has := false
		for _, nb := range adj[start] {
			if !used[key(start, nb)] {
				has = true
				break
			}
		}
		if !has {
			continue
		}
		prev, cur := -1, start
		var loop []V
		for {
			loop = append(loop, point(p.m, cur))
			next := -1
			for _, nb := range adj[cur] {
				if nb == prev {
					continue
				}
				if !used[key(cur, nb)] {
					next = nb
					break
				}
			}
			if next < 0 {
				break
			}
			used[key(cur, next)] = true
			prev, cur = cur, next
			if cur == start {
				break
			}
		}
		if len(loop) >= 3 {
			loops = append(loops, canonicalizeLoop(loop))
		}
	}
	for e, c := range count {
		if c == 1 && !used[e] {
			return nil, fmt.Errorf("face set has an untraced boundary edge")
		}
	}
	if len(loops) == 0 {
		return nil, fmt.Errorf("face set has no boundary loops")
	}
	sort.SliceStable(loops, func(i, j int) bool { return lessPoint(loops[i][0], loops[j][0]) })
	return loops, nil
}

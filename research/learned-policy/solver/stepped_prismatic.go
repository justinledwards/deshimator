package solver

import (
	"fmt"
	"math"
	"sort"
)

// SteppedProfile is an analytic planar profile: either a simple polygon or a
// fitted circle. It deliberately stores no source triangles.
type SteppedProfile struct {
	Polygon  [][2]float64 `json:",omitempty"`
	Circle   bool
	Center   [2]float64
	Radius   float64
	Segments int
}

// SteppedTier is a constant profile over [Lower, Upper] along the support
// axis. Adjacent tiers share an axial transition plane.
type SteppedTier struct {
	Lower, Upper float64
	Profile      SteppedProfile
}

// SteppedRecipe is a source-free stack of analytic profile slabs.
type SteppedRecipe struct {
	Axis, U, V Vec
	Tiers      []SteppedTier
}

type SteppedReport struct {
	Candidates                               int
	Axis                                     Vec
	CapAreaFraction                          float64
	TransitionPlanes                         int
	Tiers                                    int
	SourceProfileVertices, ProfileParameters int
	Result                                   BuildReport
}

type steppedSlab struct {
	lower, upper float64
	profile      SteppedProfile
	rawVertices  int
}

func steppedProfilePoints(p SteppedProfile) [][2]float64 {
	if !p.Circle {
		return append([][2]float64(nil), p.Polygon...)
	}
	q := make([][2]float64, p.Segments)
	for i := range q {
		a := 2 * math.Pi * float64(i) / float64(len(q))
		q[i] = [2]float64{p.Center[0] + p.Radius*math.Cos(a), p.Center[1] + p.Radius*math.Sin(a)}
	}
	return q
}

func steppedLoop(p SteppedProfile) ([][2]float64, error) {
	q := steppedProfilePoints(p)
	if len(q) < 3 || len(q) > 100000 {
		return nil, fmt.Errorf("invalid stepped profile")
	}
	if math.Abs(polygonArea2(q)) <= 1e-14 {
		return nil, fmt.Errorf("degenerate stepped profile")
	}
	if polygonArea2(q) < 0 {
		reverse2(q)
	}
	return q, nil
}

func validateSteppedProfile(p SteppedProfile) (int, error) {
	if p.Circle {
		if !finite(p.Center[0]) || !finite(p.Center[1]) || !finite(p.Radius) || p.Radius <= 0 || p.Segments < 3 || p.Segments > 4096 {
			return 0, fmt.Errorf("invalid stepped circle")
		}
		return p.Segments, nil
	}
	if len(p.Polygon) < 3 || len(p.Polygon) > 4096 {
		return 0, fmt.Errorf("invalid stepped polygon")
	}
	for i, q := range p.Polygon {
		if !finite(q[0]) || !finite(q[1]) {
			return 0, fmt.Errorf("invalid stepped point")
		}
		r := p.Polygon[(i+1)%len(p.Polygon)]
		if dist2(q, r) <= 1e-24 {
			return 0, fmt.Errorf("degenerate stepped polygon edge")
		}
	}
	if math.Abs(polygonArea2(p.Polygon)) <= 1e-14 {
		return 0, fmt.Errorf("degenerate stepped polygon")
	}
	if !steppedLoopSimple2(p.Polygon) {
		return 0, fmt.Errorf("self-intersecting stepped polygon")
	}
	return len(p.Polygon), nil
}

func validateSteppedRecipe(r SteppedRecipe) error {
	if len(r.Tiers) == 0 || len(r.Tiers) > 4096 {
		return fmt.Errorf("invalid stepped tier count")
	}
	for _, q := range []Vec{r.Axis, r.U, r.V} {
		if !finite(q[0]) || !finite(q[1]) || !finite(q[2]) || math.Abs(norm(q)-1) > 1e-6 {
			return fmt.Errorf("invalid stepped frame")
		}
	}
	if math.Abs(dot(r.Axis, r.U)) > 1e-6 || math.Abs(dot(r.Axis, r.V)) > 1e-6 || math.Abs(dot(r.U, r.V)) > 1e-6 {
		return fmt.Errorf("invalid stepped frame")
	}
	if dot(cross(r.U, r.V), r.Axis) < 1-1e-6 {
		return fmt.Errorf("invalid stepped frame handedness")
	}
	total := 0
	var prev float64
	for i, t := range r.Tiers {
		if !finite(t.Lower) || !finite(t.Upper) || t.Upper <= t.Lower {
			return fmt.Errorf("invalid stepped tier bounds")
		}
		if i > 0 && t.Lower != prev {
			return fmt.Errorf("non-contiguous stepped tiers")
		}
		n, e := validateSteppedProfile(t.Profile)
		if e != nil {
			return e
		}
		total += n
		if total > 1_000_000 {
			return fmt.Errorf("stepped vertex budget exceeded")
		}
		prev = t.Upper
	}
	return nil
}

// loopSimple2 checks polygon simplicity for ordinary mechanical profiles.
func steppedLoopSimple2(p [][2]float64) bool {
	n := len(p)
	if n < 3 || n > 4096 {
		return false
	}
	for i := 0; i < n; i++ {
		a, b := p[i], p[(i+1)%n]
		for j := i + 2; j < n; j++ {
			if i == 0 && j == n-1 {
				continue
			}
			c, d := p[j], p[(j+1)%n]
			if segmentsIntersect2(a, b, c, d, 1e-12) {
				return false
			}
		}
	}
	return true
}

func pointSegmentDistance2(p, a, b [2]float64) float64 {
	vx, vy := b[0]-a[0], b[1]-a[1]
	l := vx*vx + vy*vy
	t := 0.
	if l > 0 {
		t = max(0., min(1., ((p[0]-a[0])*vx+(p[1]-a[1])*vy)/l))
	}
	q := [2]float64{a[0] + t*vx, a[1] + t*vy}
	return dist2(p, q)
}

func pointInPolygonStrict(poly [][2]float64, q [2]float64, eps float64) bool {
	inside := false
	for i, a := range poly {
		b := poly[(i+1)%len(poly)]
		if pointSegmentDistance2(q, a, b) <= eps {
			return false
		}
		if (a[1] > q[1]) != (b[1] > q[1]) && q[0] < (b[0]-a[0])*(q[1]-a[1])/(b[1]-a[1])+a[0] {
			inside = !inside
		}
	}
	return inside
}

func segmentsIntersect2(a, b, c, d [2]float64, eps float64) bool {
	o1, o2 := cross2(a, b, c), cross2(a, b, d)
	o3, o4 := cross2(c, d, a), cross2(c, d, b)
	if ((o1 > eps && o2 < -eps) || (o1 < -eps && o2 > eps)) &&
		((o3 > eps && o4 < -eps) || (o3 < -eps && o4 > eps)) {
		return true
	}
	on := func(p [2]float64, u, v [2]float64, o float64) bool {
		return math.Abs(o) <= eps && pointSegmentDistance2(p, u, v) <= eps
	}
	if on(c, a, b, o1) || on(d, a, b, o2) || on(a, c, d, o3) || on(b, c, d, o4) {
		return true
	}
	return false
}

func loopContainsStrict(outer, inner [][2]float64) bool {
	if len(outer) < 3 || len(inner) < 3 {
		return false
	}
	const eps = 1e-10
	for i := 0; i < len(inner); i++ {
		a, b := inner[i], inner[(i+1)%len(inner)]
		for j := 0; j < len(outer); j++ {
			c, d := outer[j], outer[(j+1)%len(outer)]
			if segmentsIntersect2(a, b, c, d, eps) {
				return false
			}
		}
	}
	for _, q := range inner {
		if !pointInPolygonStrict(outer, q, eps) {
			return false
		}
	}
	// The outer boundary must not lie inside the inner loop either.
	for _, q := range outer {
		if pointInPolygonStrict(inner, q, eps) {
			return false
		}
	}
	return true
}

func steppedProfilesEqual(a, b SteppedProfile, eps float64) bool {
	if a.Circle != b.Circle {
		return false
	}
	if a.Circle {
		return dist2(a.Center, b.Center) <= eps && math.Abs(a.Radius-b.Radius) <= eps
	}
	if len(a.Polygon) != len(b.Polygon) {
		return false
	}
	n := len(a.Polygon)
	for shift := 0; shift < n; shift++ {
		if dist2(a.Polygon[0], b.Polygon[shift]) > eps {
			continue
		}
		ok := true
		for i := 0; i < n; i++ {
			if dist2(a.Polygon[i], b.Polygon[(shift+i)%n]) > eps {
				ok = false
				break
			}
		}
		if ok {
			return true
		}
	}
	return false
}

func clusterSortedValues(v []float64, eps float64) []float64 {
	if len(v) == 0 {
		return nil
	}
	sort.Float64s(v)
	var out []float64
	sum, count := v[0], 1
	cur := v[0]
	flush := func() {
		out = append(out, sum/float64(count))
	}
	for _, x := range v[1:] {
		if x-cur <= eps {
			sum += x
			count++
			cur = sum / float64(count)
			continue
		}
		flush()
		sum, count, cur = x, 1, x
	}
	flush()
	return out
}

func steppedAxisCandidates(s Scan) []extrusionCandidate {
	base := extrusionAxes(s)
	out := make([]extrusionCandidate, 0, len(base)+32)
	seen := map[[3]int]bool{}
	add := func(n Vec, area float64) {
		if norm(n) == 0 {
			return
		}
		n = unit(n)
		k := 0
		for j := 1; j < 3; j++ {
			if math.Abs(n[j]) > math.Abs(n[k]) {
				k = j
			}
		}
		if n[k] < 0 {
			n = mul(n, -1)
		}
		key := [3]int{int(math.Round(n[0] * 1000)), int(math.Round(n[1] * 1000)), int(math.Round(n[2] * 1000))}
		if seen[key] {
			return
		}
		seen[key] = true
		out = append(out, extrusionCandidate{n: n, area: area})
	}
	for _, c := range base {
		add(c.n, c.area)
	}
	lim := min(8, len(base))
	for i := 0; i < lim; i++ {
		for j := i + 1; j < lim; j++ {
			w := cross(base[i].n, base[j].n)
			if norm(w) <= 1e-8 {
				continue
			}
			add(w, min(base[i].area, base[j].area)*.1)
		}
	}
	return out
}

// DiscoverSteppedPrismatic detects an orientation-independent stack of
// constant planar profiles. Every candidate axis requires all faces to be
// either orthogonal cap planes or axis-parallel side walls; transitions are
// found from cap planes and verified by cross-section slicing. Draft/bevel,
// freeform and hollow shells are declined rather than filled.
func DiscoverSteppedPrismatic(s Scan, tolerance float64) (SteppedRecipe, SteppedReport, error) {
	var r SteppedRecipe
	var report SteppedReport
	if len(s.Index) < 12 || !finite(tolerance) || tolerance <= 0 {
		return r, report, fmt.Errorf("invalid input")
	}
	if t := TopologyOf(s.Position, s.Index); t.Boundary != 0 || t.NonManifold != 0 || t.Degenerate != 0 || t.DuplicateFaces != 0 {
		return r, report, fmt.Errorf("stepped prismatic requires clean closed source")
	} else if t.Components != 1 {
		return r, report, fmt.Errorf("stepped prismatic requires a single closed shell; enclosed cavity or disconnected solid declined")
	}
	if f, w := ManifoldFans(s.Index, len(s.Position)/3); f != 0 || w != 0 {
		return r, report, fmt.Errorf("stepped prismatic requires manifold vertex fans and consistent winding")
	}
	bestReason := ""
	axes := steppedAxisCandidates(s)
	for _, cand := range axes {
		report.Candidates++
		n := cand.n
		u, v := extrusionFrame(n)
		m := meshFromScan(s)
		m.n = make([]Vec, len(m.p))
		lo, hi := math.Inf(1), math.Inf(-1)
		for i, p := range m.p {
			q := Vec{dot(p, n), dot(p, u), dot(p, v)}
			m.p[i] = q
			lo = min(lo, q[0])
			hi = max(hi, q[0])
		}
		height := hi - lo
		if height <= 1e-8 {
			continue
		}
		const capCos, sideSin = 0.99999, 1e-4
		total, capArea, bad := 0., 0., 0.
		var capZ []float64
		maxCapSpread := 0.
		for _, f := range m.f {
			a, b, c := m.p[f[0]], m.p[f[1]], m.p[f[2]]
			w := cross(sub(b, a), sub(c, a))
			area := norm(w) / 2
			if area < 1e-15 {
				continue
			}
			total += area
			axisN := math.Abs(w[0]) / (2 * area)
			if axisN >= capCos {
				zmin, zmax := min(a[0], b[0], c[0]), max(a[0], b[0], c[0])
				if zmax-zmin > height*1e-3 {
					bad += area
					continue
				}
				maxCapSpread = max(maxCapSpread, zmax-zmin)
				capArea += area
				capZ = append(capZ, (a[0]+b[0]+c[0])/3)
			} else if axisN <= sideSin {
				// Axis-parallel side wall.
			} else {
				bad += area
			}
		}
		if total <= 0 || capArea <= 0 || bad > total*1e-6 {
			bestReason = "faces are not orthogonal cap planes plus axis-parallel side walls (draft, bevel/chamfer or freeform surface declined)"
			continue
		}
		epsZ := max(1e-6, height*5e-6, maxCapSpread*2)
		heights := clusterSortedValues(capZ, epsZ)
		if len(heights) < 2 {
			bestReason = "no discrete stepped transition planes detected"
			continue
		}
		if heights[0]-lo > epsZ*3 || hi-heights[len(heights)-1] > epsZ*3 {
			bestReason = "cap planes do not bound the full axial extent"
			continue
		}
		// Snap the extreme cap planes to the exact axial bounds so the recipe
		// preserves the measured source bounds independently of axis noise.
		heights[0], heights[len(heights)-1] = lo, hi
		ok := true
		for i := 0; i+1 < len(heights); i++ {
			if heights[i+1]-heights[i] <= epsZ {
				ok = false
				break
			}
		}
		if !ok {
			bestReason = "degenerate stepped slab thickness"
			continue
		}
		faces := make([]int, len(m.f))
		for i := range faces {
			faces[i] = i
		}
		simplifyEps := max(1e-6, height*3e-6)
		var slabs []steppedSlab
		rawVertices := 0
		sliceReason := ""
		for i := 0; i+1 < len(heights); i++ {
			// Probe strictly inside a slab, avoiding a regular tessellation seam.
			mid := heights[i] + (heights[i+1]-heights[i])*.3819660112501051
			paths := cut(m, 0, mid, faces)
			if len(paths) == 0 {
				sliceReason = "empty stepped cross-section"
				break
			}
			if len(paths) != 1 {
				sliceReason = fmt.Sprintf("stepped cross-section has %d loops (enclosed cavity or unsupported hole)", len(paths))
				break
			}
			path := paths[0]
			if len(path) < 4 || norm(sub(path[0].p, path[len(path)-1].p)) > max(epsZ*4, height*3e-5) {
				sliceReason = "open or degenerate stepped cross-section"
				break
			}
			p := make([][2]float64, len(path)-1)
			for j, x := range path[:len(path)-1] {
				p[j] = [2]float64{x.p[1], x.p[2]}
			}
			rawVertices += len(p)
			// The plane can cross multiple edges at a shared mesh vertex.
			clean := p[:0]
			for _, x := range p {
				if len(clean) == 0 || dist2(clean[len(clean)-1], x) > simplifyEps {
					clean = append(clean, x)
				}
			}
			if len(clean) > 1 && dist2(clean[0], clean[len(clean)-1]) <= simplifyEps {
				clean = clean[:len(clean)-1]
			}
			p = simplifyCollinear2(clean, simplifyEps)
			if len(p) < 3 || math.Abs(polygonArea2(p)) <= max(epsZ*epsZ, 1e-14) {
				sliceReason = "degenerate stepped planar profile"
				break
			}
			if polygonArea2(p) < 0 {
				reverse2(p)
			}
			prof := SteppedProfile{Polygon: p}
			if c, rad, err, fit := fitCircle2(p); fit && err <= tolerance*.35 {
				prof = SteppedProfile{Circle: true, Center: c, Radius: rad}
			}
			slabs = append(slabs, steppedSlab{lower: heights[i], upper: heights[i+1], profile: prof, rawVertices: rawVertices})
		}
		if len(slabs) == 0 || sliceReason != "" {
			if sliceReason != "" {
				bestReason = sliceReason
			}
			continue
		}
		mergeEps := max(1e-5, height*5e-6)
		var tiers []SteppedTier
		for _, sl := range slabs {
			if len(tiers) > 0 && steppedProfilesEqual(tiers[len(tiers)-1].Profile, sl.profile, mergeEps) {
				tiers[len(tiers)-1].Upper = sl.upper
				continue
			}
			tiers = append(tiers, SteppedTier{Lower: sl.lower, Upper: sl.upper, Profile: sl.profile})
		}
		if len(tiers) < 2 {
			bestReason = "no stepped transition planes where the planar profile changes"
			continue
		}
		maxSeg := 0
		hasCircle := false
		tessOK := true
		for _, t := range tiers {
			if !t.Profile.Circle {
				continue
			}
			hasCircle = true
			rad := t.Profile.Radius
			theta := math.Acos(max(-1., min(1., 1-tolerance*.3/rad)))
			nseg := max(12, int(math.Ceil(math.Pi/max(theta, 1e-6))))
			if nseg > 50000 {
				tessOK = false
				break
			}
			maxSeg = max(maxSeg, nseg)
		}
		if !tessOK {
			bestReason = "stepped circle tessellation exceeds supported budget"
			continue
		}
		if hasCircle {
			for i := range tiers {
				if tiers[i].Profile.Circle {
					tiers[i].Profile.Segments = maxSeg
				}
			}
		}
		nestOK := true
		for i := 1; i < len(tiers); i++ {
			a, ea := steppedLoop(tiers[i-1].Profile)
			b, eb := steppedLoop(tiers[i].Profile)
			if ea != nil || eb != nil {
				nestOK = false
				bestReason = "invalid stepped profile geometry"
				break
			}
			acb := loopContainsStrict(a, b)
			bca := loopContainsStrict(b, a)
			if acb == bca {
				nestOK = false
				bestReason = "adjacent stepped profiles are not strictly nested (overlap or touching unsupported)"
				break
			}
		}
		if !nestOK {
			continue
		}
		r = SteppedRecipe{Axis: n, U: u, V: v, Tiers: tiers}
		report.Axis = n
		report.CapAreaFraction = capArea / total
		report.TransitionPlanes = len(heights)
		report.Tiers = len(tiers)
		report.SourceProfileVertices = rawVertices
		params := 0
		for _, t := range tiers {
			if t.Profile.Circle {
				params += 3
			} else {
				params += len(t.Profile.Polygon) * 2
			}
		}
		report.ProfileParameters = params
		return r, report, nil
	}
	if bestReason != "" {
		return r, report, fmt.Errorf("no verified stepped prismatic solid: %s", bestReason)
	}
	return r, report, fmt.Errorf("no verified stepped prismatic support axis or transition planes")
}

func GenerateSteppedPrismatic(r SteppedRecipe) (Mesh, error) {
	var m Mesh
	if e := validateSteppedRecipe(r); e != nil {
		return m, e
	}
	loops := make([][][2]float64, len(r.Tiers))
	for i, t := range r.Tiers {
		q, e := steppedLoop(t.Profile)
		if e != nil {
			return m, e
		}
		if !steppedLoopSimple2(q) {
			return m, fmt.Errorf("non-simple stepped profile")
		}
		loops[i] = q
	}
	contains := make([]bool, len(r.Tiers)) // contains[i] is true when tier i contains tier i+1
	for i := 0; i+1 < len(r.Tiers); i++ {
		acb := loopContainsStrict(loops[i], loops[i+1])
		bca := loopContainsStrict(loops[i+1], loops[i])
		if acb == bca {
			return m, fmt.Errorf("adjacent stepped profiles must be strictly nested")
		}
		contains[i] = acb
	}
	offsLo := make([]int, len(r.Tiers))
	offsUp := make([]int, len(r.Tiers))
	addLoop := func(loop [][2]float64, z float64) int {
		off := len(m.Position) / 3
		for _, q := range loop {
			v := add(add(mul(r.Axis, z), mul(r.U, q[0])), mul(r.V, q[1]))
			m.Position = append(m.Position, v[:]...)
		}
		return off
	}
	for i, t := range r.Tiers {
		offsLo[i] = addLoop(loops[i], t.Lower)
		offsUp[i] = addLoop(loops[i], t.Upper)
		n := len(loops[i])
		for j := 0; j < n; j++ {
			k := (j + 1) % n
			m.Index = append(m.Index,
				offsLo[i]+j, offsLo[i]+k, offsUp[i]+j,
				offsLo[i]+k, offsUp[i]+k, offsUp[i]+j)
		}
	}
	// Bottom cap: normal -axis; top cap: normal +axis.
	bt, e := steppedEarClip2(loops[0])
	if e != nil {
		return Mesh{}, e
	}
	for _, t := range bt {
		m.Index = append(m.Index, offsLo[0]+t[2], offsLo[0]+t[1], offsLo[0]+t[0])
	}
	last := len(r.Tiers) - 1
	tt, e := steppedEarClip2(loops[last])
	if e != nil {
		return Mesh{}, e
	}
	for _, t := range tt {
		m.Index = append(m.Index, offsUp[last]+t[0], offsUp[last]+t[1], offsUp[last]+t[2])
	}
	// Annular transition faces connect the two adjacent wall loops with shared
	// vertex indices (no T-junctions).
	for i := 0; i+1 < len(r.Tiers); i++ {
		var outer, inner [][2]float64
		var outerOff, innerOff int
		reverseNormal := false
		if contains[i] {
			outer, outerOff = loops[i], offsUp[i]
			inner, innerOff = loops[i+1], offsLo[i+1]
		} else {
			outer, outerOff = loops[i+1], offsLo[i+1]
			inner, innerOff = loops[i], offsUp[i]
			reverseNormal = true
		}
		tris, e := triangulateAnnulus2(outer, inner, outerOff, innerOff)
		if e != nil {
			return Mesh{}, e
		}
		for _, t := range tris {
			if reverseNormal {
				m.Index = append(m.Index, t[2], t[1], t[0])
			} else {
				m.Index = append(m.Index, t[0], t[1], t[2])
			}
		}
	}
	m.Vertices = len(m.Position) / 3
	m.Triangles = len(m.Index) / 3
	return m, nil
}

type steppedCapVertex struct {
	p  [2]float64
	id int
}

func triangulateAnnulus2(outer, inner [][2]float64, outerOff, innerOff int) ([][3]int, error) {
	m, n := len(outer), len(inner)
	if m < 3 || n < 3 {
		return nil, fmt.Errorf("invalid stepped annulus")
	}
	oi, hi, ok := findSteppedBridge(outer, inner)
	if !ok {
		return nil, fmt.Errorf("cannot bridge nested stepped profiles")
	}
	seq := make([]steppedCapVertex, 0, m+n+2)
	coord := map[int][2]float64{}
	for i := 0; i <= oi; i++ {
		seq = append(seq, steppedCapVertex{outer[i], outerOff + i})
		coord[outerOff+i] = outer[i]
	}
	for k := 0; k < n; k++ {
		idx := (hi - k + n) % n
		seq = append(seq, steppedCapVertex{inner[idx], innerOff + idx})
		coord[innerOff+idx] = inner[idx]
	}
	seq = append(seq, steppedCapVertex{inner[hi], innerOff + hi})
	seq = append(seq, steppedCapVertex{outer[oi], outerOff + oi})
	for i := oi + 1; i < m; i++ {
		seq = append(seq, steppedCapVertex{outer[i], outerOff + i})
		coord[outerOff+i] = outer[i]
	}
	tris, e := earClipSteppedWithBridge(seq)
	if e != nil {
		return nil, e
	}
	want := polygonArea2(outer) - polygonArea2(inner)
	got := 0.
	for _, t := range tris {
		got += cross2(coord[t[0]], coord[t[1]], coord[t[2]]) * .5
	}
	if want <= 0 || math.Abs(got-want) > max(1e-7, want*1e-7) {
		return nil, fmt.Errorf("non-simple stepped transition face")
	}
	return tris, nil
}

func findSteppedBridge(outer, inner [][2]float64) (oi, hi int, ok bool) {
	m, n := len(outer), len(inner)
	iorder := make([]int, n)
	for i := range iorder {
		iorder[i] = i
	}
	sort.SliceStable(iorder, func(a, b int) bool {
		x, y := inner[iorder[a]], inner[iorder[b]]
		if x[0] != y[0] {
			return x[0] > y[0]
		}
		return x[1] > y[1]
	})
	oorder := make([]int, m)
	for i := range oorder {
		oorder[i] = i
	}
	for _, h := range iorder {
		sort.SliceStable(oorder, func(a, b int) bool {
			return dist2(inner[h], outer[oorder[a]]) < dist2(inner[h], outer[oorder[b]])
		})
		for _, o := range oorder {
			if bridgeVisible2(outer, inner, o, h) {
				return o, h, true
			}
		}
	}
	return 0, 0, false
}

func bridgeVisible2(outer, inner [][2]float64, oi, hi int) bool {
	a, b := outer[oi], inner[hi]
	mid := [2]float64{(a[0] + b[0]) * .5, (a[1] + b[1]) * .5}
	const eps = 1e-12
	if !pointInPolygonStrict(outer, mid, eps) || pointInPolygonStrict(inner, mid, 0) {
		return false
	}
	for j := range outer {
		k := (j + 1) % len(outer)
		if j == oi || k == oi {
			continue
		}
		if segmentsIntersect2(a, b, outer[j], outer[k], eps) {
			return false
		}
	}
	for j := range inner {
		k := (j + 1) % len(inner)
		if j == hi || k == hi {
			continue
		}
		if segmentsIntersect2(a, b, inner[j], inner[k], eps) {
			return false
		}
	}
	return true
}

func earClipSteppedWithBridge(seq []steppedCapVertex) ([][3]int, error) {
	poly := append([]steppedCapVertex(nil), seq...)
	const eps = 1e-12
	var tris [][3]int
	for len(poly) > 3 {
		found := false
		N := len(poly)
		for i := 0; i < N; i++ {
			a := poly[(i+N-1)%N]
			b := poly[i]
			c := poly[(i+1)%N]
			if cross2(a.p, b.p, c.p) <= eps {
				continue
			}
			good := true
			for j := 0; j < N; j++ {
				if j == (i+N-1)%N || j == i || j == (i+1)%N {
					continue
				}
				q := poly[j]
				if q.id == a.id || q.id == b.id || q.id == c.id {
					continue
				}
				if cross2(a.p, b.p, q.p) >= -eps && cross2(b.p, c.p, q.p) >= -eps && cross2(c.p, a.p, q.p) >= -eps {
					good = false
					break
				}
			}
			if !good {
				continue
			}
			tris = append(tris, [3]int{a.id, b.id, c.id})
			poly = append(poly[:i], poly[i+1:]...)
			found = true
			break
		}
		if !found {
			return nil, fmt.Errorf("non-simple stepped transition face")
		}
	}
	if len(poly) != 3 || cross2(poly[0].p, poly[1].p, poly[2].p) <= eps {
		return nil, fmt.Errorf("degenerate stepped transition face")
	}
	tris = append(tris, [3]int{poly[0].id, poly[1].id, poly[2].id})
	return tris, nil
}

// Preserve the original stepped cap triangulation for exact recipe playback.
func steppedEarClip2(p [][2]float64) ([][3]int, error) {
	idx := make([]int, len(p))
	for i := range idx {
		idx[i] = i
	}
	var tris [][3]int
	for len(idx) > 3 {
		found := false
		for i, b := range idx {
			a, c := idx[(i+len(idx)-1)%len(idx)], idx[(i+1)%len(idx)]
			if cross2(p[a], p[b], p[c]) <= 1e-12 {
				continue
			}
			good := true
			for _, j := range idx {
				if j == a || j == b || j == c {
					continue
				}
				q := p[j]
				if cross2(p[a], p[b], q) >= -1e-12 && cross2(p[b], p[c], q) >= -1e-12 && cross2(p[c], p[a], q) >= -1e-12 {
					good = false
					break
				}
			}
			if good {
				tris = append(tris, [3]int{a, b, c})
				idx = append(idx[:i], idx[i+1:]...)
				found = true
				break
			}
		}
		if !found {
			return nil, fmt.Errorf("non-simple extrusion cap")
		}
	}
	tris = append(tris, [3]int{idx[0], idx[1], idx[2]})
	return tris, nil
}

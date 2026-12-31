package meshfeatures

import (
	"cmp"
	"math"
	"slices"
	"sort"
)

// TrianglePattern summarizes deterministic source-triangle tessellation
// evidence for one region. All metrics are invariant to uniform scale,
// rigid rotation/translation, and input face/vertex ordering.
type TrianglePattern struct {
	Arrangement           string  `json:"arrangement"`
	NormAreaMedian        float64 `json:"normAreaMedian"`
	NormEdgeMedian        float64 `json:"normEdgeMedian"`
	RelativeDensity       float64 `json:"relativeDensity"`
	AreaSpread            float64 `json:"areaSpread"`
	AspectMedian          float64 `json:"aspectMedian"`
	AspectP90             float64 `json:"aspectP90"`
	ElongatedFraction     float64 `json:"elongatedFraction"`
	OrientationCoherence  float64 `json:"orientationCoherence"`
	PrincipalAxis         Vec     `json:"principalAxis,omitempty"`
	QuadStripFraction     float64 `json:"quadStripFraction"`
	FanVertices           int     `json:"fanVertices,omitempty"`
	FanFraction           float64 `json:"fanFraction,omitempty"`
	Periodicity           float64 `json:"periodicity,omitempty"`
	InternalShiftFraction float64 `json:"internalShiftFraction"`
	BoundaryContrast      float64 `json:"boundaryContrast"`
	StitchScore           float64 `json:"stitchScore,omitempty"`
}

// RegionSeam captures geometric continuity and triangle-pattern transition
// evidence across the shared boundary between two adjacent regions.
type RegionSeam struct {
	Regions              [2]int  `json:"regions"`
	Length               float64 `json:"length"`
	MeanTurn             float64 `json:"meanTurnDegrees"`
	MaxTurn              float64 `json:"maxTurnDegrees"`
	Continuity           string  `json:"continuity"`
	AreaRatio            float64 `json:"areaRatio"`
	AspectRatioJump      float64 `json:"aspectRatioJump"`
	PatternShiftFraction float64 `json:"patternShiftFraction"`
	CurvatureSignFlip    bool    `json:"curvatureSignFlip,omitempty"`
	BoundaryConfidence   float64 `json:"boundaryConfidence"`
}

// PatternStats summarizes mesh-wide triangle pattern metrics and counts
// of pattern-guided merge/split refinements.
type PatternStats struct {
	Enabled                 bool           `json:"enabled"`
	MeshMedianTriArea       float64        `json:"meshMedianTriArea"`
	MeshMedianEdge          float64        `json:"meshMedianEdge"`
	PatternShiftEdges       int            `json:"patternShiftEdges"`
	SmoothPatternShiftEdges int            `json:"smoothPatternShiftEdges"`
	QuadPairEdges           int            `json:"quadPairEdges"`
	FanVertices             int            `json:"fanVertices"`
	ArrangementCounts       map[string]int `json:"arrangementCounts"`
	StitchBandRegions       int            `json:"stitchBandRegions"`
	StripRecoveredRegions   int            `json:"stripRecoveredRegions"`
	PatternSplitRegions     int            `json:"patternSplitRegions"`
}

type facePat struct {
	maxEdge  float64
	minEdge  float64
	logArea  float64
	aspect   float64
	elong    float64
	longSide int
	dir      Vec
}

func (m *mesh) initFacePatterns() {
	m.fpat = make([]facePat, len(m.f))
	m.vdeg = make([]int, len(m.p))
	const aspectDenom = 6.928203230275509 // 4 * sqrt(3)
	areas := make([]float64, 0, len(m.f))
	edges := make([]float64, 0, len(m.f))
	for i, f := range m.f {
		if f.area <= 0 {
			continue
		}
		var ds [3]Vec
		var ls [3]float64
		longIdx, shortIdx := 0, 0
		for k := range 3 {
			a, b := m.edge(i, k)
			ds[k] = b.sub(a)
			ls[k] = ds[k].length()
			if ls[k] > ls[longIdx] {
				longIdx = k
			}
			if ls[k] < ls[shortIdx] {
				shortIdx = k
			}
			m.vdeg[f.v[k]]++
		}
		perim := ls[0] + ls[1] + ls[2]
		eMax := ls[longIdx]
		eMin := max(ls[shortIdx], 1e-30*m.size)
		asp := (eMax * perim) / (aspectDenom * f.area)
		if !finite(asp) || asp < 1 {
			asp = 1
		}
		if asp > 1e6 {
			asp = 1e6
		}
		elong := clamp01((eMax/eMin - 1.15) / 0.85)
		m.fpat[i] = facePat{
			maxEdge:  eMax,
			minEdge:  eMin,
			logArea:  math.Log(f.area),
			aspect:   asp,
			elong:    elong,
			longSide: longIdx,
			dir:      ds[longIdx].unit(),
		}
		areas = append(areas, f.area)
		edges = append(edges, eMax)
	}
	slices.Sort(areas)
	slices.Sort(edges)
	if len(areas) > 0 {
		m.medArea = areas[len(areas)/2]
		m.medEdge = edges[len(edges)/2]
	}
}

func clamp01(x float64) float64 {
	if x < 0 {
		return 0
	}
	if x > 1 {
		return 1
	}
	return x
}

func ratioSym(a, b float64) float64 {
	if a <= 0 || b <= 0 {
		return 1
	}
	if a >= b {
		return a / b
	}
	return b / a
}

// edgePatternMetrics returns area ratio, aspect ratio jump, orientation diff,
// shift score in [0,1], abrupt-shift flag, and quad-diagonal flag across (i, side).
func (m *mesh) edgePatternMetrics(i, side int) (areaRat, aspRat, orientDiff, shiftScore float64, isShift, isQuad bool) {
	j := m.f[i].adj[side]
	if j < 0 || m.f[i].area <= 0 || m.f[j].area <= 0 {
		return 1, 1, 0, 0, false, false
	}
	pi, pj := m.fpat[i], m.fpat[j]
	areaRat = ratioSym(m.f[i].area, m.f[j].area)
	aspRat = ratioSym(pi.aspect, pj.aspect)
	orientDiff = (1 - math.Abs(pi.dir.dot(pj.dir))) * min(pi.elong, pj.elong)

	sArea := clamp01((math.Log(areaRat) - 0.35) / 0.95)
	sAsp := clamp01((math.Log(aspRat) - 0.30) / 0.85)
	shiftScore = max(sArea, max(sAsp, orientDiff))

	isShift = areaRat >= 2.2 || aspRat >= 2.0 || (orientDiff >= 0.45 && min(pi.aspect, pj.aspect) >= 2.0)

	// Structured quad pair: shared edge is close to the longest edge (diagonal)
	// of both triangles, with matched areas, matched max edges, and low turn.
	a, b := m.edge(i, side)
	el := b.sub(a).length()
	turn := angle(m.f[i].normal.dot(m.f[j].normal))
	if turn < 15 && areaRat <= 1.35 && ratioSym(pi.maxEdge, pj.maxEdge) <= 1.25 {
		if el >= 0.85*pi.maxEdge && el >= 0.85*pj.maxEdge {
			isQuad = true
		}
	}
	return
}

// hasStrongInternalSeam reports whether a smooth patch contains an interior
// seam where both abrupt triangle-pattern shift and >12° normal turn occur
// (e.g. a bevel meeting a cone, which can otherwise fit a spurious 3-ring torus).
func (m *mesh) hasStrongInternalSeam(ids []int) bool {
	if len(ids) < 16 {
		return false
	}
	in := make(map[int]bool, len(ids))
	for _, i := range ids {
		in[i] = true
	}
	const turnBarrier = 0.9781476007338057 // cos(12 deg)
	seamEdges := 0
	for _, u := range ids {
		f := &m.f[u]
		for side, v := range f.adj {
			if v <= u || !in[v] {
				continue
			}
			if f.normal.dot(m.f[v].normal) > turnBarrier {
				continue
			}
			_, _, _, _, isShift, _ := m.edgePatternMetrics(u, side)
			if isShift {
				seamEdges++
			}
		}
	}
	return seamEdges >= 6
}

// recoverStripSurfaces merges smooth chains of fragmented narrow plane strips
// when pattern and strip-adjacency evidence identifies them as a subdivided
// curved surface (cylinder, cone, sphere, torus, or coherent curved ribbon).
// Every analytic surface must still pass the exact geometric verify() gate.
func (m *mesh) recoverStripSurfaces() {
	nReg := len(m.Regions)
	if nReg < 3 {
		return
	}
	sets := make([][]int, nReg)
	for i, id := range m.FaceRegion {
		if id >= 0 {
			sets[id] = append(sets[id], i)
		}
	}

	// Measure region perimeters and smooth plane-plane shared contacts.
	type planeLink struct {
		other  int
		length float64
		turn   float64
		dir    Vec // unit shared-edge direction
		fold   Vec // unit(n_a x n_b)
		aRatio float64
	}
	perim := make([]float64, nReg)
	type edgeAcc struct {
		length float64
		dir    Vec
	}
	contacts := make(map[[2]int]edgeAcc)
	for i, f := range m.f {
		a := m.FaceRegion[i]
		if a < 0 || m.Regions[a].Surface != "plane" || m.Regions[a].Model == nil {
			continue
		}
		for k, j := range f.adj {
			if j >= 0 && m.FaceRegion[j] == a {
				continue
			}
			u, v := m.edge(i, k)
			d := v.sub(u)
			l := d.length()
			perim[a] += l
			if j < 0 {
				continue
			}
			b := m.FaceRegion[j]
			if b < 0 || b == a || m.Regions[b].Surface != "plane" || m.Regions[b].Model == nil {
				continue
			}
			if f.normal.dot(m.f[j].normal) <= m.sharpCos {
				continue
			}
			key := [2]int{a, b}
			acc := contacts[key]
			acc.length += l
			acc.dir = acc.dir.add(d)
			contacts[key] = acc
		}
	}

	// Compute median triangle area per plane region for density consistency.
	medArea := make([]float64, nReg)
	for id, ids := range sets {
		if len(ids) == 0 || m.Regions[id].Surface != "plane" {
			continue
		}
		medArea[id] = m.Regions[id].Area / float64(len(ids))
	}

	// Build undirected graph of smooth strip-like plane links.
	links := make([][]planeLink, nReg)
	for key, acc := range contacts {
		a, b := key[0], key[1]
		if a > b {
			continue
		}
		rev, ok := contacts[[2]int{b, a}]
		if !ok {
			continue
		}
		length := 0.5 * (acc.length + rev.length)
		if length <= 0 {
			continue
		}
		na, nb := m.Regions[a].Model.Axis, m.Regions[b].Model.Axis
		turn := angle(na.dot(nb))
		if turn < 0.35 || turn >= m.Options.SharpAngle {
			continue
		}
		// Require contact edge to be predominantly straight and aligned with
		// the dihedral fold axis (signature of cylinder/cone/fillet generator).
		dirLen := acc.dir.length()
		if dirLen < 0.80*acc.length {
			continue
		}
		dir := acc.dir.mul(1 / dirLen)
		fold := na.cross(nb)
		if fold.length() < 1e-9 {
			continue
		}
		fold = fold.unit()
		if math.Abs(dir.dot(fold)) < 0.85 {
			continue
		}
		// Protect large parent flat walls: both sides must have substantial
		// contact along the shared generator fold and comparable area.
		ra, rb := m.Regions[a], m.Regions[b]
		wa, wb := ra.Area/length, rb.Area/length
		stripA := wa <= 0.95*length || length >= 0.22*perim[a]
		stripB := wb <= 0.95*length || length >= 0.22*perim[b]
		if !stripA || !stripB {
			continue
		}
		if ratioSym(ra.Area, rb.Area) > 6.0 {
			continue
		}
		ar := ratioSym(medArea[a], medArea[b])
		links[a] = append(links[a], planeLink{other: b, length: length, turn: turn, dir: dir, fold: fold, aRatio: ar})
		links[b] = append(links[b], planeLink{other: a, length: length, turn: turn, dir: dir.mul(-1), fold: fold.mul(-1), aRatio: ar})
	}
	for id := range links {
		sort.Slice(links[id], func(i, j int) bool { return links[id][i].other < links[id][j].other })
	}

	// Find connected strip chains; split internally when fold axis, dihedral
	// step, or triangle density shifts abruptly between consecutive strips.
	visited := make([]bool, nReg)
	var chains [][]int
	for start := range nReg {
		if visited[start] || len(links[start]) == 0 {
			continue
		}
		queue := []int{start}
		visited[start] = true
		for head := 0; head < len(queue); head++ {
			u := queue[head]
			for _, lk := range links[u] {
				if !visited[lk.other] {
					visited[lk.other] = true
					queue = append(queue, lk.other)
				}
			}
		}
		if len(queue) >= 3 {
			slices.Sort(queue)
			chains = append(chains, queue)
		}
	}

	// Helper to trim oversized or half-angle tangent parent walls from chain ends
	// so flat walls do not contaminate curved strip analytic fits.
	trimChain := func(group []int) []int {
		if len(group) < 3 {
			return group
		}
		inG := make(map[int]bool, len(group))
		areas := make([]float64, 0, len(group))
		var turns []float64
		for _, id := range group {
			inG[id] = true
			areas = append(areas, m.Regions[id].Area)
		}
		for _, id := range group {
			for _, lk := range links[id] {
				if inG[lk.other] && lk.other > id {
					turns = append(turns, lk.turn)
				}
			}
		}
		if len(turns) == 0 {
			return group
		}
		slices.Sort(areas)
		slices.Sort(turns)
		medA := areas[len(areas)/2]
		medT := turns[len(turns)/2]
		keep := make([]int, 0, len(group))
		for _, id := range group {
			deg := 0
			maxT := 0.
			for _, lk := range links[id] {
				if inG[lk.other] {
					deg++
					maxT = max(maxT, lk.turn)
				}
			}
			// A tangent flat parent wall sits at the boundary of a curved strip
			// chain (low degree) with either oversized area or half-facet turn.
			if deg <= 1 && (m.Regions[id].Area > 2.2*medA || (medT >= 4.0 && maxT < 0.72*medT)) {
				continue
			}
			keep = append(keep, id)
		}
		return keep
	}

	// Helper to split a large chain into sub-chains with consistent fold axis
	// and tight turn/density progression so distinct radii separate cleanly.
	splitChain := func(chain []int, turnRatioLimit float64) [][]int {
		inChain := make(map[int]bool, len(chain))
		for _, id := range chain {
			inChain[id] = true
		}
		domFold := make(map[int]Vec, len(chain))
		domTurn := make(map[int]float64, len(chain))
		for _, id := range chain {
			var fsum Vec
			var turns []float64
			for _, lk := range links[id] {
				if !inChain[lk.other] {
					continue
				}
				f := lk.fold
				if fsum.length() > 0 && f.dot(fsum) < 0 {
					f = f.mul(-1)
				}
				fsum = fsum.add(f.mul(lk.length))
				turns = append(turns, lk.turn)
			}
			if fsum.length() > 0 {
				domFold[id] = fsum.unit()
			}
			if len(turns) > 0 {
				slices.Sort(turns)
				domTurn[id] = turns[len(turns)/2]
			}
		}
		seen := make(map[int]bool, len(chain))
		var subs [][]int
		for _, start := range chain {
			if seen[start] {
				continue
			}
			q := []int{start}
			seen[start] = true
			for head := 0; head < len(q); head++ {
				u := q[head]
				for _, lk := range links[u] {
					v := lk.other
					if !inChain[v] || seen[v] {
						continue
					}
					if math.Abs(domFold[u].dot(domFold[v])) < 0.95 {
						continue
					}
					if domTurn[u] > 0 && domTurn[v] > 0 && ratioSym(domTurn[u], domTurn[v]) > turnRatioLimit {
						continue
					}
					if lk.aRatio > 2.5 {
						continue
					}
					seen[v] = true
					q = append(q, v)
				}
			}
			if len(q) >= 3 {
				slices.Sort(q)
				subs = append(subs, q)
			}
		}
		return subs
	}

	consumed := make([]bool, nReg)
	var recovered []struct {
		ids         []int
		kind        string
		model       *Model
		localRadius float64
	}

	tryAnalytic := func(group []int) bool {
		group = trimChain(group)
		if len(group) < 3 {
			return false
		}
		var faces []int
		for _, id := range group {
			if consumed[id] {
				return false
			}
			faces = append(faces, sets[id]...)
		}
		if len(faces) < 6 {
			return false
		}
		kind, model := m.patch(faces).fit()
		if model == nil || kind == "plane" {
			return false
		}
		for _, id := range group {
			consumed[id] = true
		}
		recovered = append(recovered, struct {
			ids         []int
			kind        string
			model       *Model
			localRadius float64
		}{faces, kind, model, 0})
		return true
	}

	// Merge a coherent smooth non-circular extruded spline/loft strip chain
	// (>=5 narrow parallel strips, consistent fold axis, small smooth turns <=16°)
	// into one freeform curved sheet with measured LocalRadius so spline curves
	// do not masquerade as dozens of fragmented false-positive "plane" regions.
	tryCurvedRibbon := func(group []int) bool {
		group = trimChain(group)
		if len(group) < 5 {
			return false
		}
		inG := make(map[int]bool, len(group))
		for _, id := range group {
			if consumed[id] {
				return false
			}
			inG[id] = true
		}
		var refFold Vec
		totalArea := 0.
		totalTurnLen := 0.
		totalTurn := 0.
		edgeCount := 0
		for _, id := range group {
			totalArea += m.Regions[id].Area
			maxContact := 0.
			for _, lk := range links[id] {
				if !inG[lk.other] {
					continue
				}
				maxContact = max(maxContact, lk.length)
				if lk.other < id {
					continue
				}
				if lk.turn < 0.4 || lk.turn > 16.0 {
					return false
				}
				if refFold.length() == 0 {
					refFold = lk.fold
				} else if math.Abs(refFold.dot(lk.fold)) < 0.94 {
					return false
				}
				totalTurnLen += lk.length * (lk.turn * deg)
				totalTurn += lk.turn
				edgeCount++
			}
			// Every strip in a curved ribbon must be strip-proportioned along its contact.
			if maxContact <= 0 || m.Regions[id].Area/maxContact > 0.95*maxContact {
				return false
			}
		}
		if edgeCount < 4 || totalTurn < 18.0 || totalTurnLen <= 0 {
			return false
		}
		var faces []int
		for _, id := range group {
			consumed[id] = true
			faces = append(faces, sets[id]...)
		}
		recovered = append(recovered, struct {
			ids         []int
			kind        string
			model       *Model
			localRadius float64
		}{faces, "freeform", nil, totalArea / totalTurnLen})
		return true
	}

	for _, chain := range chains {
		if tryAnalytic(chain) {
			continue
		}
		// Try tight-turn sub-chains first (recovers exact circular cylinders/cones/fillets),
		// then broader sub-chains, and finally consolidate remaining genuine spline ribbons.
		for _, sub := range splitChain(chain, 1.45) {
			if tryAnalytic(sub) {
				continue
			}
			tryCurvedRibbon(sub)
		}
		for _, sub := range splitChain(chain, 2.2) {
			if tryAnalytic(sub) {
				continue
			}
			tryCurvedRibbon(sub)
		}
	}

	if len(recovered) == 0 {
		return
	}
	// Rebuild region list cleanly keeping unconsumed regions and adding
	// newly recovered strip surfaces.
	old := m.Regions
	m.Regions = nil
	for i := range m.FaceRegion {
		if m.FaceRegion[i] >= 0 {
			m.FaceRegion[i] = unassigned
		}
	}
	for id, ids := range sets {
		if len(ids) == 0 || consumed[id] {
			continue
		}
		m.assign(ids, old[id].Surface, old[id].Model)
		m.Regions[len(m.Regions)-1].LocalRadius = old[id].LocalRadius
	}
	for _, rec := range recovered {
		m.assign(rec.ids, rec.kind, rec.model)
		m.Regions[len(m.Regions)-1].LocalRadius = rec.localRadius
	}
	m.stripRecovered += len(recovered)
}

// patternRounds partitions an unassigned smooth component along abrupt
// triangle-pattern shifts and medium normal turns (>12°) so fine fillet
// ribbons, cylinders, cones, and dense planes embedded inside coarser
// smooth regions get clean analytic seeds. Every candidate still undergoes
// geometric growth and strict patch.verify().
func (m *mesh) patternRounds(ids []int) {
	inSet := make(map[int]bool, len(ids))
	for _, i := range ids {
		if m.FaceRegion[i] == unassigned {
			inSet[i] = true
		}
	}
	if len(inSet) < 16 {
		return
	}

	// Partition without crossing abrupt pattern shifts or >12° local turns.
	seen := make(map[int]bool, len(inSet))
	type subPatch struct {
		faces []int
		area  float64
	}
	var subs []subPatch
	var buf []int
	const turnBarrier = 0.9781476007338057 // cos(12 deg)
	for _, start := range ids {
		if seen[start] || !inSet[start] || m.FaceRegion[start] != unassigned {
			continue
		}
		buf = buf[:0]
		buf = append(buf, start)
		seen[start] = true
		area := 0.
		for head := 0; head < len(buf); head++ {
			u := buf[head]
			area += m.f[u].area
			f := &m.f[u]
			for side, v := range f.adj {
				if v < 0 || seen[v] || !inSet[v] || m.FaceRegion[v] != unassigned {
					continue
				}
				if f.normal.dot(m.f[v].normal) <= turnBarrier {
					continue
				}
				_, _, _, _, isShift, _ := m.edgePatternMetrics(u, side)
				if isShift {
					continue
				}
				seen[v] = true
				buf = append(buf, v)
			}
		}
		if len(buf) >= 6 && len(buf) < len(inSet) && area >= m.size*m.size*1e-5 {
			subs = append(subs, subPatch{faces: slices.Clone(buf), area: area})
		}
	}
	// Deterministic largest-area-first trial order.
	sort.SliceStable(subs, func(i, j int) bool {
		if subs[i].area != subs[j].area {
			return subs[i].area > subs[j].area
		}
		return subs[i].faces[0] < subs[j].faces[0]
	})

	var whole []int
	for _, sp := range subs {
		// Re-filter to still-unassigned faces in case an earlier growth claimed some.
		seed := sp.faces[:0]
		for _, f := range sp.faces {
			if m.FaceRegion[f] == unassigned {
				seed = append(seed, f)
			}
		}
		if len(seed) < 6 {
			continue
		}
		p := m.patch(seed)
		kind, model := p.fit()
		if model == nil {
			continue
		}
		if kind == "plane" {
			// Guard against stealing a single curved facet strip as a plane.
			if p.area < m.size*m.size*6e-5 || p.area < 0.015*p.scale*p.scale || model.NormalRMS > 0.45 || m.isFacet(seed) {
				continue
			}
		}
		// Geometrically grow the verified hypothesis across unassigned faces.
		assigned := false
		for _, trial := range []float64{.45, 1} {
			whole = m.flood(whole, seed[0], func(j int) bool {
				f := m.f[j]
				var mid Vec
				for _, v := range f.v {
					q := m.p[v]
					d, _ := model.residual(q)
					if math.Abs(d) > m.Options.Tolerance*trial {
						return false
					}
					mid = mid.add(q)
				}
				_, n := model.residual(mid.mul(1. / 3))
				if kind == "plane" {
					return f.normal.dot(model.Axis) > .9994
				}
				if trial < 1 && math.Abs(math.Abs(f.normal.dot(model.Axis))-math.Abs(n.dot(model.Axis))) > .025 {
					return false
				}
				return math.Abs(f.normal.dot(n)) > .98
			})
			if len(whole) < len(seed) {
				continue
			}
			if name, fit := m.patch(whole).fit(); fit != nil && name == kind {
				if kind == "plane" && m.isFacet(whole) {
					continue
				}
				m.assign(whole, kind, fit)
				m.patternSplits++
				assigned = true
				break
			}
		}
		if !assigned && kind != "plane" && len(seed) >= 12 {
			// Strict pattern-bounded analytic sub-patch already verified.
			m.assign(seed, kind, model)
			m.patternSplits++
		}
	}

	// Also try the finer side of strong area gaps (rounds() only tried >= cutoff),
	// which isolates dense fillet ribbons and small bores inside coarse parents.
	rem := make([]int, 0, len(ids))
	for _, i := range ids {
		if m.FaceRegion[i] == unassigned {
			rem = append(rem, i)
		}
	}
	if len(rem) < 16 {
		return
	}
	areas := make([]float64, len(rem))
	for k, i := range rem {
		areas[k] = m.f[i].area
	}
	slices.Sort(areas)
	var cuts []float64
	for i := 8; i < len(areas)-8; i++ {
		if areas[i] > 1.7*areas[i-1] {
			cuts = append(cuts, math.Sqrt(areas[i]*areas[i-1]))
		}
	}
	if len(cuts) > 6 {
		cuts = cuts[:6]
	}
	var part []int
	tried := make(map[int]int)
	for pass, cutoff := range cuts {
		for _, i := range rem {
			if m.FaceRegion[i] != unassigned || m.f[i].area > cutoff || tried[i] == pass+1 {
				continue
			}
			part = m.flood(part, i, func(j int) bool { return m.f[j].area <= cutoff })
			for _, j := range part {
				tried[j] = pass + 1
			}
			if len(part) < 8 || len(part) == len(rem) {
				continue
			}
			kind, model := m.patch(part).fit()
			if kind != "cylinder" && kind != "cone" && kind != "sphere" && kind != "torus" {
				continue
			}
			for _, trial := range []float64{.45, 1} {
				whole = m.flood(whole, i, func(j int) bool {
					f := m.f[j]
					var mid Vec
					for _, v := range f.v {
						q := m.p[v]
						d, _ := model.residual(q)
						if math.Abs(d) > m.Options.Tolerance*trial {
							return false
						}
						mid = mid.add(q)
					}
					_, n := model.residual(mid.mul(1. / 3))
					if trial < 1 && math.Abs(math.Abs(f.normal.dot(model.Axis))-math.Abs(n.dot(model.Axis))) > .025 {
						return false
					}
					return math.Abs(f.normal.dot(n)) > .98
				})
				if len(whole) < len(part) {
					continue
				}
				if name, fit := m.patch(whole).fit(); fit != nil && name == kind {
					m.assign(whole, kind, fit)
					m.patternSplits++
					break
				}
			}
		}
	}
}

// splitMixedFreeform splits large multi-regime freeform regions only across
// strong internal pattern-shift or medium-turn seams when the resulting
// substantial sub-patches show distinct density, aspect, curvature, or fit.
func (m *mesh) splitMixedFreeform() {
	nReg := len(m.Regions)
	sets := make([][]int, nReg)
	for i, id := range m.FaceRegion {
		if id >= 0 {
			sets[id] = append(sets[id], i)
		}
	}
	type replacement struct {
		ids         []int
		kind        string
		model       *Model
		localRadius float64
	}
	replaced := make(map[int][]replacement)
	for id, r := range m.Regions {
		if r.Surface != "freeform" || r.LocalRadius > 0 || len(sets[id]) < 64 || r.Area < 0.005*m.Area {
			continue
		}
		faces := sets[id]
		// Compute region's median interior normal turn so coarse smooth meshes
		// (like pots, teapots, or decimated shells) are not over-split on normal
		// discretization steps.
		turns := make([]float64, 0, len(faces))
		for _, u := range faces {
			f := &m.f[u]
			for _, v := range f.adj {
				if v <= u || m.FaceRegion[v] != id {
					continue
				}
				turns = append(turns, angle(f.normal.dot(m.f[v].normal)))
			}
		}
		medTurn := 0.
		if len(turns) > 0 {
			slices.Sort(turns)
			medTurn = turns[len(turns)/2]
		}
		turnLimitDeg := max(12.0, 4.0*medTurn)
		turnBarrier := math.Cos(min(turnLimitDeg, m.Options.SharpAngle) * deg)

		// Check if this freeform region actually contains internal barriers.
		barrierEdges := 0
		for _, u := range faces {
			f := &m.f[u]
			for side, v := range f.adj {
				if v <= u || m.FaceRegion[v] != id {
					continue
				}
				_, _, _, _, isShift, _ := m.edgePatternMetrics(u, side)
				if isShift || f.normal.dot(m.f[v].normal) <= turnBarrier {
					barrierEdges++
				}
			}
		}
		if barrierEdges < 6 {
			continue
		}
		// Flood sub-components across non-barrier edges inside region id.
		seen := make(map[int]int, len(faces))
		var comps [][]int
		var compArea []float64
		var buf []int
		for _, start := range faces {
			if _, ok := seen[start]; ok {
				continue
			}
			cid := len(comps)
			buf = buf[:0]
			buf = append(buf, start)
			seen[start] = cid
			area := 0.
			for head := 0; head < len(buf); head++ {
				u := buf[head]
				area += m.f[u].area
				f := &m.f[u]
				for side, v := range f.adj {
					if v < 0 || m.FaceRegion[v] != id {
						continue
					}
					if _, ok := seen[v]; ok {
						continue
					}
					if f.normal.dot(m.f[v].normal) <= turnBarrier {
						continue
					}
					_, _, _, _, isShift, _ := m.edgePatternMetrics(u, side)
					if isShift {
						continue
					}
					seen[v] = cid
					buf = append(buf, v)
				}
			}
			comps = append(comps, slices.Clone(buf))
			compArea = append(compArea, area)
		}
		// Identify substantial sub-components; absorb small fragments into
		// their longest-shared-edge substantial neighbor to avoid confetti.
		major := make([]int, 0)
		majorIdx := make([]int, len(comps))
		for i := range majorIdx {
			majorIdx[i] = -1
		}
		minArea := max(0.001*m.Area, 0.03*r.Area)
		for cid, c := range comps {
			if len(c) >= 24 && compArea[cid] >= minArea {
				majorIdx[cid] = len(major)
				major = append(major, cid)
			}
		}
		if len(major) < 2 {
			continue
		}
		// Map each minor component to the nearest major component via multi-source BFS.
		owner := make([]int, len(comps))
		for i := range owner {
			owner[i] = majorIdx[i]
		}
		// Build component adjacency weighted by shared edge length.
		type cEdge struct{ to int; w float64 }
		cadj := make([][]cEdge, len(comps))
		cw := make(map[[2]int]float64)
		for _, u := range faces {
			cu := seen[u]
			for side, v := range m.f[u].adj {
				if v <= u || m.FaceRegion[v] != id {
					continue
				}
				cv := seen[v]
				if cu == cv {
					continue
				}
				a, b := m.edge(u, side)
				l := b.sub(a).length()
				k := [2]int{min(cu, cv), max(cu, cv)}
				cw[k] += l
			}
		}
		for k, w := range cw {
			cadj[k[0]] = append(cadj[k[0]], cEdge{k[1], w})
			cadj[k[1]] = append(cadj[k[1]], cEdge{k[0], w})
		}
		for range 8 {
			changed := false
			for cid := range comps {
				if owner[cid] >= 0 {
					continue
				}
				bestO, bestW := -1, 0.
				for _, e := range cadj[cid] {
					if owner[e.to] >= 0 && e.w > bestW {
						bestO, bestW = owner[e.to], e.w
					}
				}
				if bestO >= 0 {
					owner[cid] = bestO
					changed = true
				}
			}
			if !changed {
				break
			}
		}
		merged := make([][]int, len(major))
		for cid, c := range comps {
			o := owner[cid]
			if o < 0 {
				o = 0
			}
			merged[o] = append(merged[o], c...)
		}
		// Verify genuine pattern contrast or newly verified analytic fit
		// before accepting the split.
		medLogArea := make([]float64, len(merged))
		medAsp := make([]float64, len(merged))
		anyAnalytic := false
		var reps []replacement
		for k, sub := range merged {
			if len(sub) == 0 {
				continue
			}
			la := make([]float64, len(sub))
			as := make([]float64, len(sub))
			for j, fi := range sub {
				la[j] = m.fpat[fi].logArea
				as[j] = m.fpat[fi].aspect
			}
			slices.Sort(la)
			slices.Sort(as)
			medLogArea[k] = la[len(la)/2]
			medAsp[k] = as[len(as)/2]
			kind, model := m.patch(sub).fit()
			if model != nil {
				anyAnalytic = true
				reps = append(reps, replacement{ids: sub, kind: kind, model: model})
			} else {
				reps = append(reps, replacement{ids: sub, kind: "freeform"})
			}
		}
		// Check contrast across merged parts.
		minLA, maxLA := medLogArea[0], medLogArea[0]
		minAs, maxAs := medAsp[0], medAsp[0]
		for k := 1; k < len(merged); k++ {
			minLA, maxLA = min(minLA, medLogArea[k]), max(maxLA, medLogArea[k])
			minAs, maxAs = min(minAs, medAsp[k]), max(maxAs, medAsp[k])
		}
		// Also check if mean normal turn or pattern shift across internal split seam is genuinely sharp.
		seamLen, seamTurn, seamShift := 0., 0., 0.
		for _, u := range faces {
			ou := owner[seen[u]]
			for side, v := range m.f[u].adj {
				if v <= u || m.FaceRegion[v] != id {
					continue
				}
				ov := owner[seen[v]]
				if ou == ov {
					continue
				}
				a, b := m.edge(u, side)
				l := b.sub(a).length()
				seamLen += l
				seamTurn += l * angle(m.f[u].normal.dot(m.f[v].normal))
				_, _, _, sc, _, _ := m.edgePatternMetrics(u, side)
				seamShift += l * sc
			}
		}
		meanSeamTurn, meanSeamShift := 0., 0.
		if seamLen > 0 {
			meanSeamTurn = seamTurn / seamLen
			meanSeamShift = seamShift / seamLen
		}
		if anyAnalytic || meanSeamTurn >= turnLimitDeg || (meanSeamShift >= 0.45 && ((maxLA-minLA) >= 0.55 || ratioSym(maxAs, minAs) >= 1.55)) {
			replaced[id] = reps
		}
	}
	if len(replaced) == 0 {
		return
	}
	old := m.Regions
	m.Regions = nil
	for i := range m.FaceRegion {
		if m.FaceRegion[i] >= 0 {
			m.FaceRegion[i] = unassigned
		}
	}
	for id, ids := range sets {
		if len(ids) == 0 {
			continue
		}
		if reps, ok := replaced[id]; ok {
			for _, rep := range reps {
				m.assign(rep.ids, rep.kind, rep.model)
				m.Regions[len(m.Regions)-1].LocalRadius = rep.localRadius
			}
			m.patternSplits += len(reps) - 1
			continue
		}
		m.assign(ids, old[id].Surface, old[id].Model)
		m.Regions[len(m.Regions)-1].LocalRadius = old[id].LocalRadius
	}
}

// analyzePatterns computes compact region-level triangle pattern metrics,
// region-to-region seam evidence, and mesh-wide pattern stats. It always
// runs deterministically so both baseline and pattern-aware reports carry
// comparable diagnostics.
func (m *mesh) analyzePatterns() {
	nReg := len(m.Regions)
	groups := make([][]int, nReg)
	for i, id := range m.FaceRegion {
		if id >= 0 {
			groups[id] = append(groups[id], i)
		}
	}

	stats := &PatternStats{
		Enabled:           !m.Options.DisablePatternEvidence,
		MeshMedianTriArea: m.medArea,
		MeshMedianEdge:    m.medEdge,
		ArrangementCounts: map[string]int{},
		StripRecoveredRegions: m.stripRecovered,
		PatternSplitRegions:   m.patternSplits,
	}
	for _, d := range m.vdeg {
		if d >= 8 {
			stats.FanVertices++
		}
	}

	// Accumulate per-region interior/boundary stats and per-seam stats in one O(E) pass.
	type regAcc struct {
		intEdges, intShifts int
		quadFace            map[int]bool
		boundLen            float64
		boundShift          float64
		transSteps          []float64
	}
	racc := make([]regAcc, nReg)
	for i := range racc {
		racc[i].quadFace = map[int]bool{}
	}
	type seamAcc struct {
		length     float64
		turnSum    float64
		maxTurn    float64
		shiftLen   float64
		curvFlip   float64
		curvActive float64
	}
	seams := make(map[[2]int]*seamAcc)

	meanCurv := func(fi int) float64 {
		if fi < 0 || fi >= len(m.Curvature) || m.Curvature[fi].Shape == "unresolved" {
			return 0
		}
		return 0.5 * (float64(m.Curvature[fi].Min) + float64(m.Curvature[fi].Max))
	}

	for i, f := range m.f {
		ra := m.FaceRegion[i]
		if ra < 0 || f.area <= 0 {
			continue
		}
		for side, j := range f.adj {
			if j <= i {
				continue
			}
			rb := m.FaceRegion[j]
			if rb < 0 || m.f[j].area <= 0 {
				continue
			}
			_, _, _, shiftScore, isShift, isQuad := m.edgePatternMetrics(i, side)
			a, b := m.edge(i, side)
			el := b.sub(a).length()
			turn := angle(f.normal.dot(m.f[j].normal))
			if isShift {
				stats.PatternShiftEdges++
				if turn <= m.Options.SharpAngle {
					stats.SmoothPatternShiftEdges++
				}
			}
			if isQuad {
				stats.QuadPairEdges++
			}
			if ra == rb {
				racc[ra].intEdges++
				if isShift {
					racc[ra].intShifts++
				}
				if isQuad {
					racc[ra].quadFace[i] = true
					racc[ra].quadFace[j] = true
					// Transverse step width across quad strip: 2*area / longestEdge.
					if m.fpat[i].maxEdge > 0 {
						racc[ra].transSteps = append(racc[ra].transSteps, 2*f.area/m.fpat[i].maxEdge)
					}
				}
			} else {
				racc[ra].boundLen += el
				racc[ra].boundShift += el * shiftScore
				racc[rb].boundLen += el
				racc[rb].boundShift += el * shiftScore

				key := [2]int{min(ra, rb), max(ra, rb)}
				sa := seams[key]
				if sa == nil {
					sa = &seamAcc{}
					seams[key] = sa
				}
				sa.length += el
				sa.turnSum += el * turn
				sa.maxTurn = max(sa.maxTurn, turn)
				if isShift {
					sa.shiftLen += el
				}
				hi, hj := meanCurv(i), meanCurv(j)
				noise := 0.25 / m.size
				if math.Abs(hi) > noise && math.Abs(hj) > noise {
					sa.curvActive += el
					if hi*hj < 0 {
						sa.curvFlip += el
					}
				}
			}
		}
	}

	// Build per-region TrianglePattern.
	regMedArea := make([]float64, nReg)
	regMedAsp := make([]float64, nReg)
	for id, faces := range groups {
		if len(faces) == 0 {
			continue
		}
		r := &m.Regions[id]
		areas := make([]float64, len(faces))
		edges := make([]float64, len(faces))
		logAreas := make([]float64, len(faces))
		aspects := make([]float64, len(faces))
		var elongArea, quadArea, fanArea, wOrient float64
		var tensor matrix
		fanSeen := map[int]bool{}
		for k, fi := range faces {
			f := m.f[fi]
			fp := m.fpat[fi]
			areas[k] = f.area
			edges[k] = fp.maxEdge
			logAreas[k] = fp.logArea
			aspects[k] = fp.aspect
			if fp.aspect >= 3.0 {
				elongArea += f.area
			}
			if racc[id].quadFace[fi] {
				quadArea += f.area
			}
			hasFan := false
			for _, v := range f.v {
				if m.vdeg[v] >= 8 {
					fanSeen[v] = true
					hasFan = true
				}
			}
			if hasFan {
				fanArea += f.area
			}
			if fp.elong > 0 {
				w := f.area * fp.elong
				tensor.outer(fp.dir, w)
				wOrient += w
			}
		}
		slices.Sort(areas)
		slices.Sort(edges)
		slices.Sort(logAreas)
		slices.Sort(aspects)
		n := len(faces)
		q := func(a []float64, p float64) float64 { return a[int(p*float64(len(a)-1))] }

		medA := q(areas, 0.5)
		medE := q(edges, 0.5)
		medAsp := q(aspects, 0.5)
		p90Asp := q(aspects, 0.9)
		regMedArea[id] = medA
		regMedAsp[id] = medAsp

		relDens := 1.0
		if medA > 0 && m.medArea > 0 {
			relDens = m.medArea / medA
		}
		coherence := 0.0
		var pAxis Vec
		if wOrient > 0.10*r.Area {
			for a := range 3 {
				for b := range 3 {
					tensor[a][b] /= wOrient
				}
			}
			vecs, vals := tensor.eigen()
			// eigen returns sorted ascending: vals[2] is largest eigenvalue in [1/3, 1].
			coherence = clamp01((3*vals[2] - 1) * 0.5)
			if coherence >= 0.25 {
				ax := vecs[2]
				// Canonical sign for determinism.
				if ax[0] < -1e-9 || (math.Abs(ax[0]) <= 1e-9 && (ax[1] < -1e-9 || (math.Abs(ax[1]) <= 1e-9 && ax[2] < 0))) {
					ax = ax.mul(-1)
				}
				pAxis = ax
			}
		}
		periodicity := 0.0
		if steps := racc[id].transSteps; len(steps) >= 6 {
			sum := 0.
			for _, x := range steps {
				sum += x
			}
			mean := sum / float64(len(steps))
			if mean > 0 {
				var2 := 0.
				for _, x := range steps {
					d := x - mean
					var2 += d * d
				}
				cv := math.Sqrt(var2/float64(len(steps))) / mean
				periodicity = 1 / (1 + cv)
			}
		}
		intShiftFrac := 0.0
		if racc[id].intEdges > 0 {
			intShiftFrac = float64(racc[id].intShifts) / float64(racc[id].intEdges)
		}
		boundContrast := 0.0
		if racc[id].boundLen > 0 {
			boundContrast = racc[id].boundShift / racc[id].boundLen
		}
		quadFrac := quadArea / r.Area
		fanFrac := fanArea / r.Area
		elongFrac := elongArea / r.Area
		areaSpread := q(logAreas, 0.9) - q(logAreas, 0.1)

		// Anomalous stitch-band score: narrow region with high aspect/irregularity
		// and strong pattern contrast against adjacent larger surfaces.
		stitch := 0.0
		if r.Area < 0.015*m.Area && racc[id].boundLen > 0 {
			thinness := clamp01((0.18 - (2*r.Area/racc[id].boundLen)/max(1e-9, m.size)) / 0.18)
			if p90Asp >= 4.0 && boundContrast >= 0.35 && (areaSpread >= 1.2 || elongFrac >= 0.5) {
				stitch = clamp01(0.4*boundContrast + 0.35*clamp01((p90Asp-3)/8) + 0.25*thinness)
			}
		}

		arr := "irregular"
		switch {
		case stitch >= 0.55:
			arr = "stitch_band"
			stats.StitchBandRegions++
		case fanFrac >= 0.55 && len(fanSeen) > 0:
			arr = "fan_cap"
		case coherence >= 0.70 && periodicity >= 0.78 && quadFrac >= 0.50:
			arr = "periodic_band"
		case coherence >= 0.65 && (elongFrac >= 0.45 || p90Asp >= 3.0):
			arr = "structured_strip"
		case quadFrac >= 0.60 && areaSpread <= 1.2:
			arr = "structured_grid"
		case r.Surface == "plane" && n <= 8:
			arr = "coarse_planar"
		}

		stats.ArrangementCounts[arr]++
		r.Pattern = &TrianglePattern{
			Arrangement:           arr,
			NormAreaMedian:        medA / (m.size * m.size),
			NormEdgeMedian:        medE / m.size,
			RelativeDensity:       relDens,
			AreaSpread:            areaSpread,
			AspectMedian:          medAsp,
			AspectP90:             p90Asp,
			ElongatedFraction:     elongFrac,
			OrientationCoherence:  coherence,
			PrincipalAxis:         pAxis,
			QuadStripFraction:     quadFrac,
			FanVertices:           len(fanSeen),
			FanFraction:           fanFrac,
			Periodicity:           periodicity,
			InternalShiftFraction: intShiftFrac,
			BoundaryContrast:      boundContrast,
			StitchScore:           stitch,
		}
	}

	// Build sorted compact RegionSeam table.
	keys := make([][2]int, 0, len(seams))
	for k := range seams {
		keys = append(keys, k)
	}
	slices.SortFunc(keys, func(a, b [2]int) int {
		if a[0] != b[0] {
			return cmp.Compare(a[0], b[0])
		}
		return cmp.Compare(a[1], b[1])
	})
	m.Seams = make([]RegionSeam, 0, len(keys))
	for _, k := range keys {
		sa := seams[k]
		if sa.length <= 0 {
			continue
		}
		meanTurn := sa.turnSum / sa.length
		cont := "G1_tangent"
		if meanTurn >= m.Options.SharpAngle || sa.maxTurn >= m.Options.SharpAngle {
			cont = "G0_crease"
		} else if meanTurn >= 8.0 {
			cont = "G1_weak"
		}
		ar := ratioSym(regMedArea[k[0]], regMedArea[k[1]])
		aspJ := ratioSym(regMedAsp[k[0]], regMedAsp[k[1]])
		shiftFrac := sa.shiftLen / sa.length
		curvFlip := sa.curvActive > 0 && sa.curvFlip/sa.curvActive >= 0.45

		// Boundary confidence combines geometric turn/curvature continuity
		// with pattern-shift corroboration (never requires pattern shift alone).
		geomConf := clamp01(meanTurn / m.Options.SharpAngle)
		if curvFlip {
			geomConf = max(geomConf, 0.65)
		}
		if m.Regions[k[0]].Surface != m.Regions[k[1]].Surface {
			geomConf = max(geomConf, 0.70)
		}
		patConf := max(shiftFrac, max(clamp01((math.Log(ar)-0.4)/1.0), clamp01((math.Log(aspJ)-0.35)/0.9)))
		conf := clamp01(max(geomConf, 0.65*patConf+0.35*geomConf))

		m.Seams = append(m.Seams, RegionSeam{
			Regions:              k,
			Length:               sa.length,
			MeanTurn:             meanTurn,
			MaxTurn:              sa.maxTurn,
			Continuity:           cont,
			AreaRatio:            ar,
			AspectRatioJump:      aspJ,
			PatternShiftFraction: shiftFrac,
			CurvatureSignFlip:    curvFlip,
			BoundaryConfidence:   conf,
		})
	}
	m.PatternStats = stats
}

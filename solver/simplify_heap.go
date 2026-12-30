package solver

import "math"

// SimplifyHeapStats reports incremental persistent-heap simplification work.
type SimplifyHeapStats struct {
	Fallback                                     bool
	CandidatePushes                              int
	CandidatePops                                int
	StaleDiscarded                               int
	GuardRejected                                int
	Accepted                                     int
	CleanupPasses                                int
	CleanupRemoved                               int
	InitialTriangles                             int
	FinalTriangles                               int
	InitialHeap                                  int
	MaxHeap                                      int
	FinalHeap                                    int
	Generation                                   uint64
	CircularRankedPushes, CircularRankedAccepted int
}

type heapCandidate struct {
	a, b       int
	p          Vec
	e          float64
	genA, genB uint32
	serial     uint64
	alt        Vec
	hasAlt     bool
	optimal    bool
	discounted bool
}

type heapState struct {
	P    []Vec
	Q    []quadric
	gen  []uint32
	dead []bool
	ext  []bool

	faces       [][3]int
	alive       []bool
	activeFaces int
	vfaces      [][]int
	vfaceCount  []int
	efaces      map[edgeKey][]int
	faceKeys    map[[3]int]int

	c         SimplifyConfig
	placement *SimplifyPlacementStats
	stats     SimplifyHeapStats
	serial    uint64
	h         []heapCandidate

	affected   []int
	star       []int
	delta      map[[3]int]int
	refreshed  map[edgeKey]bool
	once       []uint64
	onceSerial uint64
}

func heapBetter(a, b heapCandidate) bool {
	if a.e != b.e {
		return a.e < b.e
	}
	if a.a != b.a {
		return a.a < b.a
	}
	if a.b != b.b {
		return a.b < b.b
	}
	return a.serial < b.serial
}

func (s *heapState) heapPush(c heapCandidate) {
	s.h = append(s.h, c)
	s.stats.CandidatePushes++
	if len(s.h) > s.stats.MaxHeap {
		s.stats.MaxHeap = len(s.h)
	}
	i := len(s.h) - 1
	for i > 0 {
		p := (i - 1) / 2
		if !heapBetter(s.h[i], s.h[p]) {
			break
		}
		s.h[i], s.h[p] = s.h[p], s.h[i]
		i = p
	}
}

func (s *heapState) heapPop() heapCandidate {
	out := s.h[0]
	last := len(s.h) - 1
	s.h[0] = s.h[last]
	s.h = s.h[:last]
	s.stats.CandidatePops++
	i := 0
	for {
		l, r, best := 2*i+1, 2*i+2, i
		if l < len(s.h) && heapBetter(s.h[l], s.h[best]) {
			best = l
		}
		if r < len(s.h) && heapBetter(s.h[r], s.h[best]) {
			best = r
		}
		if best == i {
			break
		}
		s.h[i], s.h[best] = s.h[best], s.h[i]
		i = best
	}
	return out
}

func edgeKeyOfFace(a, b int) edgeKey { return edge(a, b) }

func faceKey3(f [3]int) [3]int {
	k := f
	if k[0] > k[1] {
		k[0], k[1] = k[1], k[0]
	}
	if k[1] > k[2] {
		k[1], k[2] = k[2], k[1]
	}
	if k[0] > k[1] {
		k[0], k[1] = k[1], k[0]
	}
	return k
}

func quadricAdd(a, b quadric) quadric {
	var q quadric
	for i := range q {
		q[i] = a[i] + b[i]
	}
	return q
}

func (s *heapState) faceHas(fi, v int) bool {
	f := s.faces[fi]
	return f[0] == v || f[1] == v || f[2] == v
}

func (s *heapState) incidentFaces(v int) []int {
	out := s.star[:0]
	for _, fi := range s.vfaces[v] {
		if !s.alive[fi] || !s.faceHas(fi, v) {
			continue
		}
		dup := false
		for _, x := range out {
			if x == fi {
				dup = true
				break
			}
		}
		if !dup {
			out = append(out, fi)
		}
	}
	s.star = out
	return out
}

func (s *heapState) gatherAffected(a, b int) []int {
	out := s.affected[:0]
	add := func(fi int) {
		if !s.alive[fi] {
			return
		}
		for _, x := range out {
			if x == fi {
				return
			}
		}
		out = append(out, fi)
	}
	for _, fi := range s.vfaces[a] {
		if s.alive[fi] && s.faceHas(fi, a) {
			add(fi)
		}
	}
	for _, fi := range s.vfaces[b] {
		if s.alive[fi] && s.faceHas(fi, b) {
			add(fi)
		}
	}
	s.affected = out
	return out
}

func (s *heapState) addEdgeFace(k edgeKey, fi int) {
	list := s.efaces[k]
	for _, x := range list {
		if x == fi {
			return
		}
	}
	s.efaces[k] = append(list, fi)
}

func (s *heapState) removeEdgeFace(k edgeKey, fi int) {
	list := s.efaces[k]
	for j, x := range list {
		if x == fi {
			list = append(list[:j], list[j+1:]...)
			break
		}
	}
	if len(list) == 0 {
		delete(s.efaces, k)
	} else {
		s.efaces[k] = list
	}
}

func (s *heapState) appendVertexFace(v, fi int) {
	for _, x := range s.vfaces[v] {
		if x == fi {
			return
		}
	}
	s.vfaces[v] = append(s.vfaces[v], fi)
}

func (s *heapState) compactVertexFaces(v int) {
	list := s.vfaces[v][:0]
	for _, fi := range s.vfaces[v] {
		if !s.alive[fi] || !s.faceHas(fi, v) {
			continue
		}
		dup := false
		for _, x := range list {
			if x == fi {
				dup = true
				break
			}
		}
		if !dup {
			list = append(list, fi)
		}
	}
	s.vfaces[v] = list
}

func (s *heapState) edgeAlive(k edgeKey) (int, int, bool) {
	list := s.efaces[k]
	if len(list) != 2 || !s.alive[list[0]] || !s.alive[list[1]] {
		return 0, 0, false
	}
	a, b := k[0], k[1]
	opp := func(fi int) int {
		f := s.faces[fi]
		for _, v := range f {
			if v != a && v != b {
				return v
			}
		}
		return -1
	}
	c, d := opp(list[0]), opp(list[1])
	if c < 0 || d < 0 || c == d {
		return 0, 0, false
	}
	return c, d, true
}

func (s *heapState) pushEdge(k edgeKey) {
	a, b := k[0], k[1]
	if a == b || s.dead[a] || s.dead[b] || s.ext[a] || s.ext[b] {
		return
	}
	if _, _, ok := s.edgeAlive(k); !ok {
		return
	}
	pa, pb := s.P[a], s.P[b]
	edgeLen := norm(sub(pa, pb))
	if edgeLen > s.c.MaxEdge {
		return
	}
	q := quadricAdd(s.Q[a], s.Q[b])
	mid := mul(add(pa, pb), .5)
	p := pa
	e := qerr(q, p)
	for _, opt := range [2]Vec{pb, mid} {
		if x := qerr(q, opt); x < e {
			e = x
			p = opt
		}
	}
	tolerance := s.c.MaxError
	errLimit := tolerance * tolerance * math.Max(1, q[0]+q[4]+q[7])
	alt := Vec{}
	hasAlt, optimal := false, false
	if s.c.Optimal {
		s.placement.OptimalComputed++
		if pOpt, ok := optimalQuadricPoint(q, mid, edgeLen, s.c.OptimalTrustRel); ok {
			if eOpt, okE := quadricScore(q, pOpt); okE && eOpt <= e && eOpt <= errLimit {
				alt, hasAlt = p, e <= errLimit
				p, e, optimal = pOpt, eOpt, true
			} else {
				s.placement.OptimalFallback++
			}
		} else {
			s.placement.OptimalFallback++
		}
	}
	if e > errLimit {
		return
	}
	discounted := false
	if s.c.CircularAllocation && len(s.c.CircularFaceGuards) == len(s.faces) {
		fs := s.efaces[k]
		if len(fs) == 2 {
			g, h := s.c.CircularFaceGuards[fs[0]], s.c.CircularFaceGuards[fs[1]]
			if g.Requested == h.Requested && g.Origin == h.Origin && g.Axis == h.Axis && g.ProfileCenter == h.ProfileCenter && g.CurveRadius == h.CurveRadius {
				sag := g.angularAllowance(pa, pb, p)
				// Use the accumulated quadric area weight as the conversion from a
				// squared geometric allowance to a priority allowance. This is a
				// bounded scheduling heuristic, NOT an exact QEM energy separation.
				credit := min(.85*e, max(0, q[0]+q[4]+q[7])*sag*sag)
				if credit > 0 {
					e -= credit
					discounted = true
					s.stats.CircularRankedPushes++
				}
			}
		}
	}
	s.serial++
	s.heapPush(heapCandidate{a: a, b: b, p: p, e: e, genA: s.gen[a], genB: s.gen[b], serial: s.serial, alt: alt, hasAlt: hasAlt, optimal: optimal, discounted: discounted})
}

func (s *heapState) nextSerial() uint64 {
	s.onceSerial++
	return s.onceSerial
}

func (s *heapState) checkPoint(a, b int, point Vec) bool {
	checkFace := func(fi int) bool {
		f := s.faces[fi]
		hasA, hasB := false, false
		var old, neu [3]Vec
		for j, k := range f {
			old[j] = s.P[k]
			neu[j] = s.P[k]
			if k == a {
				hasA = true
				neu[j] = point
			}
			if k == b {
				hasB = true
				neu[j] = point
			}
		}
		if hasA && hasB {
			return true
		}
		if len(s.c.CircularFaceGuards) == len(s.faces) {
			g := s.c.CircularFaceGuards[fi]
			if g.Limit > 0 && g.width(neu) > g.Limit*(1+1e-6) {
				return false
			}
			if g.ProfileChordLimit > 0 {
				w, res := g.profileMetrics(neu)
				if w > g.ProfileChordLimit*(1+1e-6) || res > g.ProfileShapeLimit*(1+1e-6) {
					return false
				}
			}
		}
		n := cross(sub(neu[1], neu[0]), sub(neu[2], neu[0]))
		o := cross(sub(old[1], old[0]), sub(old[2], old[0]))
		return norm(n) >= 1e-7 && dot(unit(n), unit(o)) >= s.c.MinDot
	}
	for _, fi := range s.vfaces[a] {
		if s.alive[fi] && s.faceHas(fi, a) && !checkFace(fi) {
			return false
		}
	}
	for _, fi := range s.vfaces[b] {
		if s.alive[fi] && s.faceHas(fi, b) && !checkFace(fi) {
			return false
		}
	}
	return true
}

func (s *heapState) canApply(a, b int) bool {
	// Simulate topology changes and reject any duplicate face creation before
	// mutating state. This keeps the heap simplifier at least as strict as the
	// legacy link/common guard plus duplicate-face checks.
	clear(s.delta)
	aff := s.gatherAffected(a, b)
	for _, fi := range aff {
		f := s.faces[fi]
		hasA, hasB := s.faceHas(fi, a), s.faceHas(fi, b)
		s.delta[faceKey3(f)]--
		if hasA && hasB {
			continue
		}
		if hasB {
			nf := f
			for j := range nf {
				if nf[j] == b {
					nf[j] = a
				}
			}
			s.delta[faceKey3(nf)]++
		} else {
			s.delta[faceKey3(f)]++
		}
	}
	for k, d := range s.delta {
		if s.faceKeys[k]+d > 1 {
			return false
		}
	}
	return true
}

func (s *heapState) apply(a, b int, point Vec, q quadric) {
	clear(s.delta)
	aff := append([]int(nil), s.gatherAffected(a, b)...)
	touched := make([]int, 0, 8)
	addTouched := func(v int) {
		for _, x := range touched {
			if x == v {
				return
			}
		}
		touched = append(touched, v)
	}
	clear(s.refreshed)
	// Remove all affected faces from edge/key/count structures.
	for _, fi := range aff {
		f := s.faces[fi]
		for _, v := range f {
			addTouched(v)
			s.vfaceCount[v]--
		}
		for j := 0; j < 3; j++ {
			s.removeEdgeFace(edge(f[j], f[(j+1)%3]), fi)
		}
		k := faceKey3(f)
		s.faceKeys[k]--
		if s.faceKeys[k] <= 0 {
			delete(s.faceKeys, k)
		}
	}
	// Drop faces containing both endpoints, update faces containing b only.
	kept := make([]int, 0, len(aff))
	for _, fi := range aff {
		f := s.faces[fi]
		hasA, hasB := s.faceHas(fi, a), s.faceHas(fi, b)
		if hasA && hasB {
			s.alive[fi] = false
			s.activeFaces--
			continue
		}
		nf := f
		if hasB {
			for j := range nf {
				if nf[j] == b {
					nf[j] = a
				}
			}
			s.faces[fi] = nf
			s.appendVertexFace(a, fi)
		}
		kept = append(kept, fi)
	}
	for _, fi := range kept {
		f := s.faces[fi]
		for _, v := range f {
			addTouched(v)
			s.vfaceCount[v]++
		}
		for j := 0; j < 3; j++ {
			k := edge(f[j], f[(j+1)%3])
			s.addEdgeFace(k, fi)
			s.refreshed[k] = true
		}
		s.faceKeys[faceKey3(f)]++
	}
	s.dead[b] = true
	s.P[a] = point
	s.Q[a] = q
	addTouched(a)
	addTouched(b)
	for _, v := range touched {
		s.gen[v]++
		s.stats.Generation++
		if len(s.vfaces[v]) > max(32, 4*s.vfaceCount[v]+16) {
			s.compactVertexFaces(v)
		}
	}
	for k := range s.refreshed {
		s.pushEdge(k)
	}
}

func (s *heapState) compactHeap() {
	kept := s.h[:0]
	for _, c := range s.h {
		if s.dead[c.a] || s.dead[c.b] || s.gen[c.a] != c.genA || s.gen[c.b] != c.genB {
			continue
		}
		if _, _, ok := s.edgeAlive(edge(c.a, c.b)); !ok {
			continue
		}
		kept = append(kept, c)
	}
	removed := len(s.h) - len(kept)
	s.h = kept
	for i := len(s.h)/2 - 1; i >= 0; i-- {
		// sift down
		j := i
		for {
			l, r, best := 2*j+1, 2*j+2, j
			if l < len(s.h) && heapBetter(s.h[l], s.h[best]) {
				best = l
			}
			if r < len(s.h) && heapBetter(s.h[r], s.h[best]) {
				best = r
			}
			if best == j {
				break
			}
			s.h[j], s.h[best] = s.h[best], s.h[j]
			j = best
		}
	}
	s.stats.CleanupPasses++
	s.stats.CleanupRemoved += removed
}

// SimplifyHeap is an opt-in persistent min-heap simplifier for source-detail
// experiments. Unsupported legacy modes fall back to Simplify unchanged.
func SimplifyHeap(mesh Mesh, c SimplifyConfig) Mesh {
	if c.Planes != nil || c.PlanarOnly || c.PlanarPost || c.BoundaryError > 0 {
		m := Simplify(mesh, c)
		if m.Heap == nil {
			m.Heap = &SimplifyHeapStats{Fallback: true}
		}
		return m
	}
	stageInc(scSimplifyHeap)
	if c.Rounds == 0 {
		c.Rounds = 23
	}
	if c.MaxTriangles == 0 {
		c.MaxTriangles = 3800
	}
	if c.MaxError == 0 {
		c.MaxError = .085
	}
	if c.MaxEdge == 0 {
		c.MaxEdge = 3.5
	}
	if c.MinDot == 0 {
		c.MinDot = .65
	}
	P := make([]Vec, len(mesh.Position)/3)
	for i := range P {
		copy(P[i][:], mesh.Position[i*3:i*3+3])
	}
	F := make([][3]int, len(mesh.Index)/3)
	for i := range F {
		copy(F[i][:], mesh.Index[i*3:i*3+3])
	}
	Q := make([]quadric, len(P))
	for _, f := range F {
		a, b, cc := P[f[0]], P[f[1]], P[f[2]]
		v := cross(sub(b, a), sub(cc, a))
		area, n := norm(v)/2, unit(v)
		plane := [4]float64{n[0], n[1], n[2], -dot(n, a)}
		for _, i := range f {
			for j, ix := range qi {
				Q[i][j] += area * plane[ix[0]] * plane[ix[1]]
			}
		}
	}
	if c.FeatureWeight > 0 && c.FeatureAngle > 0 {
		type faceEdge struct {
			n     Vec
			count int
		}
		edgeFaces := map[edgeKey]faceEdge{}
		addPlane := func(i int, n Vec, p Vec, w float64) {
			pl := [4]float64{n[0], n[1], n[2], -dot(n, p)}
			for j, ij := range qi {
				Q[i][j] += w * pl[ij[0]] * pl[ij[1]]
			}
		}
		for _, f := range F {
			n := unit(cross(sub(P[f[1]], P[f[0]]), sub(P[f[2]], P[f[0]])))
			for j, a := range f {
				b := f[(j+1)%3]
				k := edge(a, b)
				prev := edgeFaces[k]
				if prev.count == 1 && dot(prev.n, n) < math.Cos(c.FeatureAngle*math.Pi/180) {
					u := sub(P[b], P[a])
					l := norm(u)
					if l > 0 {
						w := c.FeatureWeight * l * l
						for _, fn := range []Vec{n, prev.n} {
							v := unit(cross(u, fn))
							addPlane(a, v, P[a], w)
							addPlane(b, v, P[a], w)
						}
					}
				}
				edgeFaces[k] = faceEdge{n, prev.count + 1}
			}
		}
	}
	s := &heapState{
		P: P, Q: Q, gen: make([]uint32, len(P)), dead: make([]bool, len(P)), ext: make([]bool, len(P)),
		faces: F, alive: make([]bool, len(F)), activeFaces: len(F),
		vfaces: make([][]int, len(P)), vfaceCount: make([]int, len(P)),
		efaces: make(map[edgeKey][]int, len(F)*2), faceKeys: make(map[[3]int]int, len(F)),
		c: c, delta: map[[3]int]int{}, refreshed: map[edgeKey]bool{},
	}
	if c.Optimal {
		s.placement = &SimplifyPlacementStats{}
	}
	initialEdges := make([]edgeKey, 0, len(F)*2)
	seenEdge := make(map[edgeKey]bool, len(F)*2)
	for fi, f := range F {
		s.alive[fi] = true
		s.faceKeys[faceKey3(f)]++
		for _, v := range f {
			s.appendVertexFace(v, fi)
			s.vfaceCount[v]++
		}
		for j := 0; j < 3; j++ {
			k := edge(f[j], f[(j+1)%3])
			s.addEdgeFace(k, fi)
			if !seenEdge[k] {
				seenEdge[k] = true
				initialEdges = append(initialEdges, k)
			}
		}
	}
	for k, list := range s.efaces {
		if len(list) != 2 {
			s.ext[k[0]] = true
			s.ext[k[1]] = true
		}
	}
	if len(c.LockVertices) == len(s.ext) {
		for i, locked := range c.LockVertices {
			s.ext[i] = s.ext[i] || locked
		}
	}
	s.stats.InitialTriangles = len(F)
	for _, k := range initialEdges {
		s.pushEdge(k)
	}
	s.stats.InitialHeap = len(s.h)
	for s.activeFaces > c.MaxTriangles && len(s.h) > 0 {
		cand := s.heapPop()
		a, b := cand.a, cand.b
		if s.dead[a] || s.dead[b] || s.gen[a] != cand.genA || s.gen[b] != cand.genB {
			s.stats.StaleDiscarded++
			continue
		}
		k := edge(a, b)
		if _, _, ok := s.edgeAlive(k); !ok {
			s.stats.StaleDiscarded++
			continue
		}
		if !s.canApply(a, b) {
			s.stats.GuardRejected++
			continue
		}
		p := cand.p
		if !s.checkPoint(a, b, p) {
			if cand.discounted || !cand.hasAlt || !s.checkPoint(a, b, cand.alt) {
				s.stats.GuardRejected++
				continue
			}
			p = cand.alt
			if cand.optimal && s.placement != nil {
				s.placement.OptimalAlternative++
			}
		} else if cand.optimal && s.placement != nil {
			s.placement.OptimalUsed++
			edgeLen := norm(sub(s.P[a], s.P[b]))
			moveAbs := max(norm(sub(p, s.P[a])), norm(sub(p, s.P[b])))
			s.placement.MaxMoveAbsolute = max(s.placement.MaxMoveAbsolute, moveAbs)
			if edgeLen > 0 {
				s.placement.MaxMoveRelative = max(s.placement.MaxMoveRelative, moveAbs/edgeLen)
			}
		}
		q := quadricAdd(s.Q[a], s.Q[b])
		s.apply(a, b, p, q)
		s.stats.Accepted++
		if cand.discounted {
			s.stats.CircularRankedAccepted++
		}
		if len(s.h) > max(4096, 6*s.activeFaces) {
			s.compactHeap()
		}
	}
	live := make([][3]int, 0, s.activeFaces)
	for fi, f := range s.faces {
		if s.alive[fi] {
			live = append(live, f)
		}
	}
	out := compact(P, live)
	out.Grid = mesh.Grid
	out.RollingSlabs = mesh.RollingSlabs
	out.LatticeBytes = mesh.LatticeBytes
	out.Samples = mesh.Samples
	out.Collapsed = s.stats.Accepted
	s.stats.FinalTriangles = out.Triangles
	s.stats.FinalHeap = len(s.h)
	if c.Optimal {
		out.Placement = s.placement
	}
	h := s.stats
	out.Heap = &h
	return out
}

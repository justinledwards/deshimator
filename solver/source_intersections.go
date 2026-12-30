package solver

import (
	"fmt"
	"math"
	"math/big"
	"sort"
)

// Intersection interaction kinds. Proper transversal crossings are kept
// separate from contact/overlap/near-contact classifications.
const (
	IntersectionProperCrossing  = "proper_crossing"
	IntersectionVertexOnFace    = "vertex_on_face"
	IntersectionVertexOnEdge    = "vertex_on_edge"
	IntersectionVertexVertex    = "vertex_vertex"
	IntersectionEdgeOnFace      = "edge_on_face"
	IntersectionEdgeOnEdge      = "edge_on_edge"
	IntersectionCoplanarOverlap = "coplanar_overlap"
	IntersectionCoplanarTouch   = "coplanar_touch"
	IntersectionNearContact     = "near_contact"
)

var intersectionKindOrder = []string{
	IntersectionProperCrossing,
	IntersectionVertexOnFace,
	IntersectionEdgeOnFace,
	IntersectionVertexOnEdge,
	IntersectionVertexVertex,
	IntersectionEdgeOnEdge,
	IntersectionCoplanarOverlap,
	IntersectionCoplanarTouch,
	IntersectionNearContact,
}

// SourceIntersectionOptions configures deterministic intersection diagnosis.
// NearTolerance <= 0 selects max(1e-12, extent*1e-9). Sample lists are always
// bounded to at most 16 sorted entries.
type SourceIntersectionOptions struct {
	NearTolerance float64
	SampleLimit   int
}

// SourceIntersectionCounts is a fixed-order count vector for every
// intersection/contact kind.
type SourceIntersectionCounts struct {
	ProperCrossings int `json:"properCrossings"`
	VertexOnFace    int `json:"vertexOnFace"`
	VertexOnEdge    int `json:"vertexOnEdge"`
	VertexVertex    int `json:"vertexVertex"`
	EdgeOnFace      int `json:"edgeOnFace"`
	EdgeOnEdge      int `json:"edgeOnEdge"`
	CoplanarOverlap int `json:"coplanarOverlap"`
	CoplanarTouch   int `json:"coplanarTouch"`
	NearContact     int `json:"nearContact"`
	Contacts        int `json:"contacts"`
	Total           int `json:"total"`
}

func (c *SourceIntersectionCounts) add(kind string, n int) {
	if n <= 0 {
		return
	}
	switch kind {
	case IntersectionProperCrossing:
		c.ProperCrossings += n
	case IntersectionVertexOnFace:
		c.VertexOnFace += n
	case IntersectionVertexOnEdge:
		c.VertexOnEdge += n
	case IntersectionVertexVertex:
		c.VertexVertex += n
	case IntersectionEdgeOnFace:
		c.EdgeOnFace += n
	case IntersectionEdgeOnEdge:
		c.EdgeOnEdge += n
	case IntersectionCoplanarOverlap:
		c.CoplanarOverlap += n
	case IntersectionCoplanarTouch:
		c.CoplanarTouch += n
	case IntersectionNearContact:
		c.NearContact += n
	default:
		return
	}
	c.recompute()
}

func (c *SourceIntersectionCounts) merge(o SourceIntersectionCounts) {
	c.ProperCrossings += o.ProperCrossings
	c.VertexOnFace += o.VertexOnFace
	c.VertexOnEdge += o.VertexOnEdge
	c.VertexVertex += o.VertexVertex
	c.EdgeOnFace += o.EdgeOnFace
	c.EdgeOnEdge += o.EdgeOnEdge
	c.CoplanarOverlap += o.CoplanarOverlap
	c.CoplanarTouch += o.CoplanarTouch
	c.NearContact += o.NearContact
	c.recompute()
}

func (c *SourceIntersectionCounts) recompute() {
	c.Contacts = c.VertexOnFace + c.VertexOnEdge + c.VertexVertex + c.EdgeOnFace +
		c.EdgeOnEdge + c.CoplanarOverlap + c.CoplanarTouch
	c.Total = c.ProperCrossings + c.Contacts + c.NearContact
}

func (c SourceIntersectionCounts) exact() int {
	return c.ProperCrossings + c.Contacts
}

// SourceIntersectionSample localizes one triangle-pair interaction. IDs are
// stable within the diagnosed mesh and use canonical welded face indices.
type SourceIntersectionSample struct {
	ID       string  `json:"id"`
	Kind     string  `json:"kind"`
	Scope    string  `json:"scope"`
	FaceA    int     `json:"faceA"`
	FaceB    int     `json:"faceB"`
	Shell    int     `json:"shell"`
	ShellB   int     `json:"shellB"`
	Location Vec     `json:"location"`
	Distance float64 `json:"distance,omitempty"`
}

func intersectionSampleLess(a, b SourceIntersectionSample) bool {
	for k := 0; k < 3; k++ {
		if a.Location[k] != b.Location[k] {
			return a.Location[k] < b.Location[k]
		}
	}
	if a.ID != b.ID {
		return a.ID < b.ID
	}
	if a.Shell != b.Shell {
		return a.Shell < b.Shell
	}
	if a.ShellB != b.ShellB {
		return a.ShellB < b.ShellB
	}
	if a.FaceA != b.FaceA {
		return a.FaceA < b.FaceA
	}
	return a.FaceB < b.FaceB
}

type intersectionBoundedSamples struct {
	limit int
	list  []SourceIntersectionSample
}

func newIntersectionBoundedSamples(limit int) *intersectionBoundedSamples {
	if limit <= 0 || limit > sourceFindingSampleLimit {
		limit = sourceFindingSampleLimit
	}
	return &intersectionBoundedSamples{limit: limit}
}

func (b *intersectionBoundedSamples) add(s SourceIntersectionSample) {
	if len(b.list) < b.limit {
		b.list = append(b.list, s)
		return
	}
	worst := 0
	for i := 1; i < len(b.list); i++ {
		if intersectionSampleLess(b.list[worst], b.list[i]) {
			worst = i
		}
	}
	if intersectionSampleLess(s, b.list[worst]) {
		b.list[worst] = s
	}
}

func (b *intersectionBoundedSamples) sorted() []SourceIntersectionSample {
	out := append([]SourceIntersectionSample(nil), b.list...)
	sort.Slice(out, func(i, j int) bool { return intersectionSampleLess(out[i], out[j]) })
	if out == nil {
		out = []SourceIntersectionSample{}
	}
	return out
}

type SourceIntersectionClusterStats struct {
	Events              int   `json:"events"`
	Clusters            int   `json:"clusters"`
	IsolatedEvents      int   `json:"isolatedEvents"`
	PathEvents          int   `json:"pathEvents"`
	MaxClusterSize      int   `json:"maxClusterSize"`
	LargestClusterSizes []int `json:"largestClusterSizes"`
}

type SourceIntersectionShellSummary struct {
	Shell                  int                            `json:"shell"`
	Triangles              int                            `json:"triangles"`
	DegenerateSkipped      int                            `json:"degenerateSkipped"`
	Topology               Topology                       `json:"topology"`
	ClosedManifoldSurface  bool                           `json:"closedManifoldSurface"`
	SignedVolume           float64                        `json:"signedVolume"`
	Counts                 SourceIntersectionCounts       `json:"counts"`
	Samples                []SourceIntersectionSample     `json:"samples"`
	Clusters               SourceIntersectionClusterStats `json:"clusters"`
	GrazingProperCrossings int                            `json:"grazingProperCrossings"`
}

type SourceIntersectionPairSummary struct {
	A             int                        `json:"a"`
	B             int                        `json:"b"`
	Relation      string                     `json:"relation"`
	BoundsOverlap bool                       `json:"boundsOverlap"`
	MinBoundsGap  float64                    `json:"minBoundsGap"`
	Counts        SourceIntersectionCounts   `json:"counts"`
	Samples       []SourceIntersectionSample `json:"samples"`
}

type SourceIntersectionRepairAssessment struct {
	SafeLocalRepair          bool     `json:"safeLocalRepair"`
	Status                   string   `json:"status"`
	Reasons                  []string `json:"reasons"`
	CandidateOperations      []string `json:"candidateOperations"`
	ExactDuplicateFacePairs  int      `json:"exactDuplicateFacePairs"`
	ReversedDuplicatePairs   int      `json:"reversedDuplicatePairs"`
	CoincidentPlaneOverlaps  int      `json:"coincidentPlaneOverlaps"`
	SelfProperCrossings      int      `json:"selfProperCrossings"`
	ShellPairProperCrossings int      `json:"shellPairProperCrossings"`
	ContactEvents            int      `json:"contactEvents"`
	NearContactEvents        int      `json:"nearContactEvents"`
}

type SourceIntersectionDiagnosis struct {
	Mode              string                             `json:"mode"`
	SourceDerived     bool                               `json:"sourceDerived"`
	SourceFree        bool                               `json:"sourceFree"`
	RecipeEmitted     bool                               `json:"recipeEmitted"`
	Triangles         int                                `json:"triangles"`
	Shells            int                                `json:"shells"`
	DegenerateSkipped int                                `json:"degenerateSkipped"`
	NearTolerance     float64                            `json:"nearTolerance"`
	SampleLimit       int                                `json:"sampleLimit"`
	Topology          Topology                           `json:"topology"`
	Counts            SourceIntersectionCounts           `json:"counts"`
	SelfCounts        SourceIntersectionCounts           `json:"selfCounts"`
	ShellPairCounts   SourceIntersectionCounts           `json:"shellPairCounts"`
	Samples           []SourceIntersectionSample         `json:"samples"`
	ShellSummary      []SourceIntersectionShellSummary   `json:"shellSummary"`
	Pairs             []SourceIntersectionPairSummary    `json:"shellPairs"`
	Repair            SourceIntersectionRepairAssessment `json:"repairAssessment"`
	DeterministicNote string                             `json:"deterministicNote"`
}

type ixTri struct {
	a, b, c Vec
	v       [3]int
	box     Box
	center  Vec
	face    int
	normal  Vec
}

type ixNode struct {
	box         Box
	left, right *ixNode
	ids         []int
}

type ixShellPart struct {
	faces []int
}

func ixPartitionShells(nv int, faces [][3]int) []ixShellPart {
	par := make([]int, nv)
	for i := range par {
		par[i] = i
	}
	var find func(int) int
	find = func(x int) int {
		for par[x] != x {
			par[x] = par[par[x]]
			x = par[x]
		}
		return x
	}
	union := func(a, b int) {
		ra, rb := find(a), find(b)
		if ra != rb {
			par[rb] = ra
		}
	}
	for _, f := range faces {
		union(f[0], f[1])
		union(f[1], f[2])
	}
	byRoot := map[int]int{}
	out := []ixShellPart{}
	for fi, f := range faces {
		r := find(f[0])
		si, ok := byRoot[r]
		if !ok {
			si = len(out)
			byRoot[r] = si
			out = append(out, ixShellPart{})
		}
		out[si].faces = append(out[si].faces, fi)
	}
	return out
}

func ixBuildTree(tris []ixTri) *ixNode {
	ids := make([]int, len(tris))
	for i := range ids {
		ids[i] = i
	}
	var build func([]int) *ixNode
	build = func(list []int) *ixNode {
		if len(list) == 0 {
			return nil
		}
		n := &ixNode{box: tris[list[0]].box}
		for _, id := range list[1:] {
			for k := 0; k < 3; k++ {
				n.box.Lo[k] = min(n.box.Lo[k], tris[id].box.Lo[k])
				n.box.Hi[k] = max(n.box.Hi[k], tris[id].box.Hi[k])
			}
		}
		if len(list) <= 8 {
			n.ids = append([]int(nil), list...)
			sort.Ints(n.ids)
			return n
		}
		extent := sub(n.box.Hi, n.box.Lo)
		axis := 0
		for k := 1; k < 3; k++ {
			if extent[k] > extent[axis] {
				axis = k
			}
		}
		sort.Slice(list, func(i, j int) bool {
			ci, cj := tris[list[i]].center[axis], tris[list[j]].center[axis]
			if ci != cj {
				return ci < cj
			}
			return list[i] < list[j]
		})
		mid := len(list) / 2
		n.left = build(list[:mid])
		n.right = build(list[mid:])
		return n
	}
	return build(ids)
}

func ixBoxDistSq(a, b Box) float64 {
	return sourceBoxDistanceSq(a, b)
}

func ixMakeTri(pos []Vec, faces [][3]int, fi int) ixTri {
	f := faces[fi]
	a, b, c := pos[f[0]], pos[f[1]], pos[f[2]]
	t := ixTri{a: a, b: b, c: c, v: f, face: fi, center: mul(add(add(a, b), c), 1.0/3.0)}
	for k := 0; k < 3; k++ {
		t.box.Lo[k] = min(a[k], b[k], c[k])
		t.box.Hi[k] = max(a[k], b[k], c[k])
	}
	t.normal = cross(sub(b, a), sub(c, a))
	return t
}

func ixDegenerate(pos []Vec, f [3]int) bool {
	return sourceFaceDegenerate(pos, f)
}

func ixSharedVertex(a, b [3]int) bool {
	for _, x := range a {
		for _, y := range b {
			if x == y {
				return true
			}
		}
	}
	return false
}

// ---------------------------------------------------------------------------
// Triangle/triangle classification

func ixAllSign(s [3]int, want int) bool {
	return s[0] == want && s[1] == want && s[2] == want
}

func ixHasPosNeg(s [3]int) bool {
	pos, neg := false, false
	for _, x := range s {
		if x > 0 {
			pos = true
		}
		if x < 0 {
			neg = true
		}
	}
	return pos && neg
}

func ixPointClassOnTri(p Vec, T ixTri) (int, Vec) {
	n := T.normal
	axis := dropAxis(n)
	u, v := planeAxes(axis)
	px, py := proj2(p, u, v)
	ax, ay := proj2(T.a, u, v)
	bx, by := proj2(T.b, u, v)
	cx, cy := proj2(T.c, u, v)
	return pointInTri2D(px, py, ax, ay, bx, by, cx, cy), p
}

func ixEdgeCrossPoint(plane ixTri, p, q Vec, sp, sq int, axis int) (Vec, float64, bool) {
	if sp == 0 {
		return p, p[axis], true
	}
	if sq == 0 {
		return q, q[axis], true
	}
	if sp*sq >= 0 {
		return Vec{}, 0, false
	}
	vp := orient3dValue(plane.a, plane.b, plane.c, p)
	vq := orient3dValue(plane.a, plane.b, plane.c, q)
	den := vp - vq
	if den == 0 || !finite(den) {
		return Vec{}, 0, false
	}
	t := vp / den
	x := add(p, mul(sub(q, p), t))
	if !finite(x[0]) || !finite(x[1]) || !finite(x[2]) {
		return Vec{}, 0, false
	}
	return x, x[axis], true
}

func ixEdgePlaneCoordRat(plane ixTri, p, q Vec, sp, sq int, axis int) *big.Rat {
	if sp == 0 {
		return ratFloat(p[axis])
	}
	if sq == 0 {
		return ratFloat(q[axis])
	}
	vp := orient3dRatValue(plane.a, plane.b, plane.c, p)
	vq := orient3dRatValue(plane.a, plane.b, plane.c, q)
	den := ratSub(vp, vq)
	if den.Sign() == 0 {
		return ratFloat(p[axis])
	}
	t := new(big.Rat).Quo(vp, den)
	d := ratDiff(q[axis], p[axis])
	return ratAdd(ratFloat(p[axis]), ratMul(t, d))
}

func ixTriPlaneEndpoints(T, plane ixTri, s [3]int, axis int) (pts [2]Vec, coords [2]float64, ok bool) {
	var got []Vec
	var cs []float64
	v := [3]Vec{T.a, T.b, T.c}
	add := func(x Vec, c float64) {
		if !finite(x[0]) || !finite(x[1]) || !finite(x[2]) || !finite(c) {
			return
		}
		for i := range got {
			if got[i] == x {
				return
			}
		}
		got = append(got, x)
		cs = append(cs, c)
	}
	for i := 0; i < 3; i++ {
		if s[i] == 0 {
			add(v[i], v[i][axis])
		}
	}
	for i := 0; i < 3; i++ {
		j := (i + 1) % 3
		if s[i]*s[j] < 0 {
			if x, c, good := ixEdgeCrossPoint(plane, v[i], v[j], s[i], s[j], axis); good {
				add(x, c)
			}
		}
	}
	if len(got) < 2 {
		return pts, coords, false
	}
	// Intersection of a non-degenerate triangle with a plane is a segment (or
	// point); endpoints are the extreme axis coordinates among the boundary
	// intersection candidates.
	mini, maxi := 0, 0
	for i := 1; i < len(got); i++ {
		if cs[i] < cs[mini] {
			mini = i
		}
		if cs[i] > cs[maxi] {
			maxi = i
		}
	}
	if mini == maxi {
		return pts, coords, false
	}
	pts = [2]Vec{got[mini], got[maxi]}
	coords = [2]float64{cs[mini], cs[maxi]}
	return pts, coords, true
}

func ixTriPlaneCoordRatEndpoints(T, plane ixTri, s [3]int, axis int) (lo, hi *big.Rat, ok bool) {
	v := [3]Vec{T.a, T.b, T.c}
	var cs []*big.Rat
	add := func(c *big.Rat) {
		for _, x := range cs {
			if x.Cmp(c) == 0 {
				return
			}
		}
		cs = append(cs, c)
	}
	for i := 0; i < 3; i++ {
		if s[i] == 0 {
			add(ratFloat(v[i][axis]))
		}
	}
	for i := 0; i < 3; i++ {
		j := (i + 1) % 3
		if s[i]*s[j] < 0 {
			c := ixEdgePlaneCoordRat(plane, v[i], v[j], s[i], s[j], axis)
			add(c)
		}
	}
	if len(cs) < 2 {
		return nil, nil, false
	}
	lo, hi = cs[0], cs[0]
	for _, c := range cs[1:] {
		if c.Cmp(lo) < 0 {
			lo = c
		}
		if c.Cmp(hi) > 0 {
			hi = c
		}
	}
	return lo, hi, true
}

func ixProperCrossing(A, B ixTri, sA, sB [3]int, coordTol float64) (string, Vec) {
	if !ixHasPosNeg(sA) || !ixHasPosNeg(sB) {
		return "", Vec{}
	}
	dir := cross(A.normal, B.normal)
	if norm(dir) == 0 || !finite(dir[0]) || !finite(dir[1]) || !finite(dir[2]) {
		return "", Vec{}
	}
	axis := dropAxis(dir)
	aPts, aCs, okA := ixTriPlaneEndpoints(A, B, sB, axis)
	_, bCs, okB := ixTriPlaneEndpoints(B, A, sA, axis)
	if !okA || !okB {
		return "", Vec{}
	}
	lo := max(aCs[0], bCs[0])
	hi := min(aCs[1], bCs[1])
	overlap := hi - lo
	if overlap > coordTol {
		if aCs[1]-aCs[0] != 0 {
			mid := (lo + hi) * .5
			t := (mid - aCs[0]) / (aCs[1] - aCs[0])
			loc := add(aPts[0], mul(sub(aPts[1], aPts[0]), t))
			if finite(loc[0]) && finite(loc[1]) && finite(loc[2]) {
				return IntersectionProperCrossing, loc
			}
		}
		return IntersectionProperCrossing, mul(add(A.center, B.center), .5)
	}
	// If clearly separated, no intersection. Otherwise resolve the interval
	// ordering exactly.
	if overlap < -coordTol {
		return "", Vec{}
	}
	aLo, aHi, okRA := ixTriPlaneCoordRatEndpoints(A, B, sB, axis)
	bLo, bHi, okRB := ixTriPlaneCoordRatEndpoints(B, A, sA, axis)
	if !okRA || !okRB {
		return "", Vec{}
	}
	loR, hiR := aLo, aHi
	if bLo.Cmp(loR) > 0 {
		loR = bLo
	}
	if bHi.Cmp(hiR) < 0 {
		hiR = bHi
	}
	if hiR.Cmp(loR) <= 0 {
		return "", Vec{}
	}
	// Positive exact overlap. Build a stable location from the rational
	// midpoint on triangle A's intersection chord.
	midR := new(big.Rat).Add(loR, hiR)
	midR.Quo(midR, big.NewRat(2, 1))
	endLo, _ := loR.Float64()
	endHi, _ := hiR.Float64()
	if aCs[1]-aCs[0] != 0 {
		mid := (endLo + endHi) * .5
		t := (mid - aCs[0]) / (aCs[1] - aCs[0])
		loc := add(aPts[0], mul(sub(aPts[1], aPts[0]), t))
		if finite(loc[0]) && finite(loc[1]) && finite(loc[2]) {
			return IntersectionProperCrossing, loc
		}
	}
	return IntersectionProperCrossing, mul(add(A.center, B.center), .5)
}

func ixPointInProjectedTri(p Vec, T ixTri, axis int) int {
	u, v := planeAxes(axis)
	px, py := proj2(p, u, v)
	ax, ay := proj2(T.a, u, v)
	bx, by := proj2(T.b, u, v)
	cx, cy := proj2(T.c, u, v)
	return pointInTri2D(px, py, ax, ay, bx, by, cx, cy)
}

func ixClipSegmentToTri2D(p0, p1 Vec, T ixTri, axis int) (float64, float64, bool) {
	u, v := planeAxes(axis)
	x0, y0 := proj2(p0, u, v)
	x1, y1 := proj2(p1, u, v)
	tv := [3][2]float64{}
	for k, p := range [3]Vec{T.a, T.b, T.c} {
		tv[k][0], tv[k][1] = proj2(p, u, v)
	}
	O := orient2dSign(tv[0][0], tv[0][1], tv[1][0], tv[1][1], tv[2][0], tv[2][1])
	if O == 0 {
		return 0, 0, false
	}
	lo, hi := 0.0, 1.0
	for e := 0; e < 3; e++ {
		ax, ay := tv[e][0], tv[e][1]
		bx, by := tv[(e+1)%3][0], tv[(e+1)%3][1]
		s0 := orient2dSign(ax, ay, bx, by, x0, y0) * O
		s1 := orient2dSign(ax, ay, bx, by, x1, y1) * O
		if s0 < 0 && s1 < 0 {
			return 0, 0, false
		}
		if s0 == 0 && s1 == 0 {
			continue
		}
		v0 := orient2dValue(ax, ay, bx, by, x0, y0) * float64(O)
		v1 := orient2dValue(ax, ay, bx, by, x1, y1) * float64(O)
		if s0 < 0 && s1 > 0 {
			den := v0 - v1
			if den == 0 {
				continue
			}
			t := v0 / den
			if t > lo {
				lo = t
			}
		} else if s0 > 0 && s1 < 0 {
			den := v0 - v1
			if den == 0 {
				continue
			}
			t := v0 / den
			if t < hi {
				hi = t
			}
		} else if s0 < 0 && s1 == 0 {
			if hi > 1 {
				hi = 1
			}
		} else if s0 == 0 && s1 < 0 {
			if lo < 0 {
				lo = 0
			}
		}
		if lo > hi {
			return 0, 0, false
		}
	}
	return lo, hi, lo <= hi
}

func ixSegCollinearOverlap3D(p0, p1, q0, q1 Vec) (bool, Vec, bool) {
	s := 0.0
	axis := 0
	for k := 0; k < 3; k++ {
		a := math.Abs(p1[k] - p0[k])
		s = max(s, a)
		if a > math.Abs(p1[axis]-p0[axis]) {
			axis = k
		}
	}
	if s == 0 {
		return false, Vec{}, false
	}
	if !ixVecCollinear3D(p0, p1, q0) || !ixVecCollinear3D(p0, p1, q1) {
		return false, Vec{}, false
	}
	lo := max(min(p0[axis], p1[axis]), min(q0[axis], q1[axis]))
	hi := min(max(p0[axis], p1[axis]), max(q0[axis], q1[axis]))
	if hi < lo {
		return false, Vec{}, false
	}
	if p1[axis] == p0[axis] {
		return false, Vec{}, false
	}
	t := (lo - p0[axis]) / (p1[axis] - p0[axis])
	atLo := add(p0, mul(sub(p1, p0), t))
	if hi > lo {
		midCoord := (lo + hi) * .5
		tm := (midCoord - p0[axis]) / (p1[axis] - p0[axis])
		return true, add(p0, mul(sub(p1, p0), tm)), true
	}
	return true, atLo, true
}

func ixVecCollinear3D(p0, p1, q Vec) bool {
	d := sub(p1, p0)
	v := sub(q, p0)
	c := cross(d, v)
	scaleD := max(math.Abs(d[0]), math.Abs(d[1]), math.Abs(d[2]))
	scaleV := max(math.Abs(v[0]), math.Abs(v[1]), math.Abs(v[2]))
	bound := 1e-12 * scaleD * scaleV
	if finite(bound) && (math.Abs(c[0]) > bound || math.Abs(c[1]) > bound || math.Abs(c[2]) > bound) {
		return false
	}
	dx, dy, dz := ratDiff(p1[0], p0[0]), ratDiff(p1[1], p0[1]), ratDiff(p1[2], p0[2])
	vx, vy, vz := ratDiff(q[0], p0[0]), ratDiff(q[1], p0[1]), ratDiff(q[2], p0[2])
	cx := ratSub(ratMul(dy, vz), ratMul(dz, vy))
	cy := ratSub(ratMul(dz, vx), ratMul(dx, vz))
	cz := ratSub(ratMul(dx, vy), ratMul(dy, vx))
	return cx.Sign() == 0 && cy.Sign() == 0 && cz.Sign() == 0
}

func ixSegmentSegmentContact3D(p0, p1, q0, q1 Vec) (string, Vec, bool) {
	if p0 == p1 || q0 == q1 {
		return "", Vec{}, false
	}
	if ok, loc, _ := ixSegCollinearOverlap3D(p0, p1, q0, q1); ok {
		// Distinguish a point endpoint contact from an overlapping segment.
		// Collinear overlap of positive length is edge_on_edge; a single
		// endpoint touch is also reported as edge_on_edge at this stage
		// (vertex/edge contacts are classified with higher priority earlier).
		return IntersectionEdgeOnEdge, loc, true
	}
	if orient3dSign(p0, p1, q0, q1) != 0 {
		return "", Vec{}, false
	}
	n := cross(sub(p1, p0), sub(q1, q0))
	if norm(n) == 0 {
		return "", Vec{}, false
	}
	axis := dropAxis(n)
	u, v := planeAxes(axis)
	ax, ay := proj2(p0, u, v)
	bx, by := proj2(p1, u, v)
	cx, cy := proj2(q0, u, v)
	dx, dy := proj2(q1, u, v)
	o1 := orient2dSign(ax, ay, bx, by, cx, cy)
	o2 := orient2dSign(ax, ay, bx, by, dx, dy)
	o3 := orient2dSign(cx, cy, dx, dy, ax, ay)
	o4 := orient2dSign(cx, cy, dx, dy, bx, by)
	if o1*o2 > 0 || o3*o4 > 0 {
		return "", Vec{}, false
	}
	if o1 == 0 && o2 == 0 {
		return "", Vec{}, false
	}
	// Intersection point along p0-p1 from orientation values of q-edge.
	v0 := orient2dValue(cx, cy, dx, dy, ax, ay)
	v1 := orient2dValue(cx, cy, dx, dy, bx, by)
	den := v0 - v1
	if den == 0 || !finite(den) {
		return IntersectionEdgeOnEdge, mul(add(p0, q0), .5), true
	}
	t := v0 / den
	loc := add(p0, mul(sub(p1, p0), t))
	if !finite(loc[0]) || !finite(loc[1]) || !finite(loc[2]) {
		loc = mul(add(p0, q0), .5)
	}
	return IntersectionEdgeOnEdge, loc, true
}

func ixCoplanarClassify(A, B ixTri) (string, Vec) {
	n := B.normal
	axis := dropAxis(n)
	u, v := planeAxes(axis)
	type p2 struct{ x, y float64 }
	proj := func(p Vec) p2 { x, y := proj2(p, u, v); return p2{x, y} }
	av := [3]p2{proj(A.a), proj(A.b), proj(A.c)}
	bv := [3]p2{proj(B.a), proj(B.b), proj(B.c)}
	oA := orient2dSign(av[0].x, av[0].y, av[1].x, av[1].y, av[2].x, av[2].y)
	oB := orient2dSign(bv[0].x, bv[0].y, bv[1].x, bv[1].y, bv[2].x, bv[2].y)
	if oA == 0 || oB == 0 {
		return "", Vec{}
	}
	mid := func() Vec { return mul(add(A.center, B.center), .5) }
	// Proper 2D edge crossings imply positive-area overlap for convex triangles.
	edgesA := [3][2]p2{{av[0], av[1]}, {av[1], av[2]}, {av[2], av[0]}}
	edgesB := [3][2]p2{{bv[0], bv[1]}, {bv[1], bv[2]}, {bv[2], bv[0]}}
	for _, ea := range edgesA {
		for _, eb := range edgesB {
			o1 := orient2dSign(ea[0].x, ea[0].y, ea[1].x, ea[1].y, eb[0].x, eb[0].y)
			o2 := orient2dSign(ea[0].x, ea[0].y, ea[1].x, ea[1].y, eb[1].x, eb[1].y)
			o3 := orient2dSign(eb[0].x, eb[0].y, eb[1].x, eb[1].y, ea[0].x, ea[0].y)
			o4 := orient2dSign(eb[0].x, eb[0].y, eb[1].x, eb[1].y, ea[1].x, ea[1].y)
			if o1*o2 < 0 && o3*o4 < 0 {
				return IntersectionCoplanarOverlap, mid()
			}
		}
	}
	// Strict containment (including coincident triangles via centroid test).
	for i := 0; i < 3; i++ {
		if pointInTri2D(av[i].x, av[i].y, bv[0].x, bv[0].y, bv[1].x, bv[1].y, bv[2].x, bv[2].y) == 2 {
			return IntersectionCoplanarOverlap, mid()
		}
		if pointInTri2D(bv[i].x, bv[i].y, av[0].x, av[0].y, av[1].x, av[1].y, av[2].x, av[2].y) == 2 {
			return IntersectionCoplanarOverlap, mid()
		}
	}
	ca := p2{(av[0].x + av[1].x + av[2].x) / 3, (av[0].y + av[1].y + av[2].y) / 3}
	cb := p2{(bv[0].x + bv[1].x + bv[2].x) / 3, (bv[0].y + bv[1].y + bv[2].y) / 3}
	if pointInTri2D(ca.x, ca.y, bv[0].x, bv[0].y, bv[1].x, bv[1].y, bv[2].x, bv[2].y) == 2 ||
		pointInTri2D(cb.x, cb.y, av[0].x, av[0].y, av[1].x, av[1].y, av[2].x, av[2].y) == 2 {
		return IntersectionCoplanarOverlap, mid()
	}
	// Boundary contacts.
	bestKind := ""
	bestLoc := Vec{}
	bestPrio := 99
	set := func(kind string, loc Vec, prio int) {
		if prio < bestPrio {
			bestPrio = prio
			bestKind = kind
			bestLoc = loc
		}
	}
	for i, p := range [3]Vec{A.a, A.b, A.c} {
		w := pointInTri2D(av[i].x, av[i].y, bv[0].x, bv[0].y, bv[1].x, bv[1].y, bv[2].x, bv[2].y)
		if w == 1 {
			set(IntersectionVertexOnEdge, p, 3)
		}
	}
	for i, p := range [3]Vec{B.a, B.b, B.c} {
		w := pointInTri2D(bv[i].x, bv[i].y, av[0].x, av[0].y, av[1].x, av[1].y, av[2].x, av[2].y)
		if w == 1 {
			set(IntersectionVertexOnEdge, p, 3)
		}
	}
	a3 := [3]Vec{A.a, A.b, A.c}
	b3 := [3]Vec{B.a, B.b, B.c}
	for ei := 0; ei < 3; ei++ {
		ea := edgesA[ei]
		for ej := 0; ej < 3; ej++ {
			eb := edgesB[ej]
			if orient2dSign(ea[0].x, ea[0].y, ea[1].x, ea[1].y, eb[0].x, eb[0].y) != 0 ||
				orient2dSign(ea[0].x, ea[0].y, ea[1].x, ea[1].y, eb[1].x, eb[1].y) != 0 {
				continue
			}
			// Collinear projected edges: overlap along dominant 2D axis.
			useX := math.Abs(ea[1].x-ea[0].x) >= math.Abs(ea[1].y-ea[0].y)
			coord := func(p p2) float64 {
				if useX {
					return p.x
				}
				return p.y
			}
			alo, ahi := min(coord(ea[0]), coord(ea[1])), max(coord(ea[0]), coord(ea[1]))
			blo, bhi := min(coord(eb[0]), coord(eb[1])), max(coord(eb[0]), coord(eb[1]))
			lo := max(alo, blo)
			hi := min(ahi, bhi)
			if hi < lo {
				continue
			}
			if hi > lo {
				midc := (lo + hi) * .5
				// Interpolate on 3D edge A.
				t := 0.5
				if ahi != alo {
					t = (midc - alo) / (ahi - alo)
				}
				loc := add(a3[ei], mul(sub(a3[(ei+1)%3], a3[ei]), t))
				set(IntersectionEdgeOnEdge, loc, 4)
			} else {
				t := 0.5
				if ahi != alo {
					t = (lo - alo) / (ahi - alo)
				}
				loc := add(a3[ei], mul(sub(a3[(ei+1)%3], a3[ei]), t))
				set(IntersectionCoplanarTouch, loc, 6)
			}
		}
	}
	if bestKind != "" {
		return bestKind, bestLoc
	}
	_ = b3
	return "", Vec{}
}

func ixContactClassify(A, B ixTri, sA, sB [3]int) (string, Vec) {
	bestKind := ""
	bestLoc := Vec{}
	bestPrio := 99
	set := func(kind string, loc Vec, prio int) {
		if prio < bestPrio {
			bestPrio = prio
			bestKind = kind
			bestLoc = loc
		}
	}
	av := [3]Vec{A.a, A.b, A.c}
	bv := [3]Vec{B.a, B.b, B.c}
	// Vertex-on-face / vertex-on-edge contacts.
	for i := 0; i < 3; i++ {
		if sB[i] == 0 {
			w, _ := ixPointClassOnTri(av[i], B)
			switch w {
			case 2:
				set(IntersectionVertexOnFace, av[i], 1)
			case 1:
				set(IntersectionVertexOnEdge, av[i], 3)
			case 0:
				set(IntersectionVertexVertex, av[i], 5)
			}
		}
		if sA[i] == 0 {
			w, _ := ixPointClassOnTri(bv[i], A)
			switch w {
			case 2:
				set(IntersectionVertexOnFace, bv[i], 1)
			case 1:
				set(IntersectionVertexOnEdge, bv[i], 3)
			case 0:
				set(IntersectionVertexVertex, bv[i], 5)
			}
		}
	}
	// Edge lying in the other triangle's plane.
	axisB := dropAxis(B.normal)
	axisA := dropAxis(A.normal)
	for i := 0; i < 3; i++ {
		j := (i + 1) % 3
		if sB[i] == 0 && sB[j] == 0 {
			lo, hi, ok := ixClipSegmentToTri2D(av[i], av[j], B, axisB)
			if ok && hi > lo {
				mid := (lo + hi) * .5
				p := add(av[i], mul(sub(av[j], av[i]), mid))
				if ixPointInProjectedTri(p, B, axisB) == 2 {
					set(IntersectionEdgeOnFace, p, 2)
				}
			}
		}
		if sA[i] == 0 && sA[j] == 0 {
			lo, hi, ok := ixClipSegmentToTri2D(bv[i], bv[j], A, axisA)
			if ok && hi > lo {
				mid := (lo + hi) * .5
				p := add(bv[i], mul(sub(bv[j], bv[i]), mid))
				if ixPointInProjectedTri(p, A, axisA) == 2 {
					set(IntersectionEdgeOnFace, p, 2)
				}
			}
		}
	}
	// Edge-edge contacts.
	for i := 0; i < 3; i++ {
		p0, p1 := av[i], av[(i+1)%3]
		for j := 0; j < 3; j++ {
			q0, q1 := bv[j], bv[(j+1)%3]
			if kind, loc, ok := ixSegmentSegmentContact3D(p0, p1, q0, q1); ok {
				prio := 4
				if kind == IntersectionEdgeOnEdge {
					prio = 4
				}
				set(kind, loc, prio)
			}
		}
	}
	if bestKind != "" {
		return bestKind, bestLoc
	}
	return "", Vec{}
}

func ixTriTriDistanceSq(A, B ixTri) float64 {
	x := tri{a: A.a, b: A.b, c: A.c, box: A.box, center: A.center}
	y := tri{a: B.a, b: B.b, c: B.c, box: B.box, center: B.center}
	return sourceTriTriDistanceSq(x, y)
}

func ixClassify(A, B ixTri, nearTol, coordTol float64) (string, Vec, float64, bool) {
	var sA, sB [3]int
	av := [3]Vec{A.a, A.b, A.c}
	bv := [3]Vec{B.a, B.b, B.c}
	for i := 0; i < 3; i++ {
		sB[i] = orient3dSign(B.a, B.b, B.c, av[i])
		sA[i] = orient3dSign(A.a, A.b, A.c, bv[i])
	}
	if sB[0] == 0 && sB[1] == 0 && sB[2] == 0 {
		if kind, loc := ixCoplanarClassify(A, B); kind != "" {
			return kind, loc, 0, true
		}
	} else if !ixAllSign(sB, 1) && !ixAllSign(sB, -1) &&
		!ixAllSign(sA, 1) && !ixAllSign(sA, -1) {
		if kind, loc := ixProperCrossing(A, B, sA, sB, coordTol); kind != "" {
			return kind, loc, 0, true
		}
		if kind, loc := ixContactClassify(A, B, sA, sB); kind != "" {
			return kind, loc, 0, true
		}
	}
	if nearTol > 0 && ixBoxDistSq(A.box, B.box) <= nearTol*nearTol {
		d2 := ixTriTriDistanceSq(A, B)
		if d2 <= nearTol*nearTol {
			d := math.Sqrt(max(0, d2))
			loc := mul(add(A.center, B.center), .5)
			if !finite(loc[0]) || !finite(loc[1]) || !finite(loc[2]) {
				loc = Vec{}
			}
			return IntersectionNearContact, loc, d, true
		}
	}
	return "", Vec{}, 0, false
}

// ---------------------------------------------------------------------------
// Diagnosis driver

type ixCollector struct {
	shellA  int
	shellB  int
	scope   string
	counts  SourceIntersectionCounts
	samples *intersectionBoundedSamples
	events  []ixEvent
}

type ixEvent struct {
	faceA int
	faceB int
	kind  string
	loc   Vec
}

func (c *ixCollector) add(A, B ixTri, kind string, loc Vec, dist float64) {
	if A.face > B.face && c.scope == "self" {
		A, B = B, A
	} else if c.scope == "shell_pair" && A.face > B.face && c.shellA == c.shellB {
		A, B = B, A
	}
	c.counts.add(kind, 1)
	id := ""
	if c.scope == "self" {
		id = fmt.Sprintf("self:%d:%d:%d:%s", c.shellA, A.face, B.face, kind)
	} else {
		id = fmt.Sprintf("pair:%d:%d:%d:%d:%s", c.shellA, c.shellB, A.face, B.face, kind)
	}
	s := SourceIntersectionSample{
		ID:       id,
		Kind:     kind,
		Scope:    c.scope,
		FaceA:    A.face,
		FaceB:    B.face,
		Shell:    c.shellA,
		ShellB:   c.shellB,
		Location: loc,
		Distance: dist,
	}
	c.samples.add(s)
	if c.scope == "self" {
		c.events = append(c.events, ixEvent{faceA: A.face, faceB: B.face, kind: kind, loc: loc})
	}
}

func ixWalkSelf(root *ixNode, tris []ixTri, faces [][3]int, i int, nearTol float64, col *ixCollector, coordTol float64) {
	box := tris[i].box
	var walk func(*ixNode)
	walk = func(n *ixNode) {
		if n == nil || ixBoxDistSq(box, n.box) > nearTol*nearTol {
			return
		}
		if n.left == nil {
			for _, j := range n.ids {
				if j <= i {
					continue
				}
				if ixSharedVertex(tris[i].v, tris[j].v) {
					continue
				}
				if ixBoxDistSq(tris[i].box, tris[j].box) > nearTol*nearTol {
					continue
				}
				if kind, loc, d, ok := ixClassify(tris[i], tris[j], nearTol, coordTol); ok {
					col.add(tris[i], tris[j], kind, loc, d)
				}
			}
			return
		}
		if ixBoxDistSq(box, n.left.box) <= nearTol*nearTol {
			walk(n.left)
		}
		if ixBoxDistSq(box, n.right.box) <= nearTol*nearTol {
			walk(n.right)
		}
	}
	walk(root)
	_ = faces
}

func ixWalkPair(ta, tb *ixNode, trisA, trisB []ixTri, nearTol, coordTol float64, col *ixCollector) {
	var walk func(*ixNode, *ixNode)
	walk = func(na, nb *ixNode) {
		if na == nil || nb == nil || ixBoxDistSq(na.box, nb.box) > nearTol*nearTol {
			return
		}
		if na.left == nil && nb.left == nil {
			for _, i := range na.ids {
				for _, j := range nb.ids {
					if ixBoxDistSq(trisA[i].box, trisB[j].box) > nearTol*nearTol {
						continue
					}
					if ixSharedVertex(trisA[i].v, trisB[j].v) {
						continue
					}
					if kind, loc, d, ok := ixClassify(trisA[i], trisB[j], nearTol, coordTol); ok {
						col.add(trisA[i], trisB[j], kind, loc, d)
					}
				}
			}
			return
		}
		if na.left == nil {
			walk(na, nb.left)
			walk(na, nb.right)
			return
		}
		if nb.left == nil {
			walk(na.left, nb)
			walk(na.right, nb)
			return
		}
		walk(na.left, nb.left)
		walk(na.left, nb.right)
		walk(na.right, nb.left)
		walk(na.right, nb.right)
	}
	walk(ta, tb)
}

func ixClusterStats(events []ixEvent, faces [][3]int) SourceIntersectionClusterStats {
	st := SourceIntersectionClusterStats{}
	if len(events) == 0 {
		st.LargestClusterSizes = []int{}
		return st
	}
	st.Events = len(events)
	n := len(events)
	par := make([]int, n)
	for i := range par {
		par[i] = i
	}
	var find func(int) int
	find = func(x int) int {
		for par[x] != x {
			par[x] = par[par[x]]
			x = par[x]
		}
		return x
	}
	union := func(a, b int) {
		ra, rb := find(a), find(b)
		if ra != rb {
			par[rb] = ra
		}
	}
	// Face -> events containing that face.
	faceEvents := map[int][]int{}
	for i, e := range events {
		faceEvents[e.faceA] = append(faceEvents[e.faceA], i)
		faceEvents[e.faceB] = append(faceEvents[e.faceB], i)
	}
	// Edge adjacency within this shell (global faces, but only events' faces
	// matter; build from face vertices of events' faces).
	edgeFaces := map[edgeKey][]int{}
	eventFaces := map[int]bool{}
	for _, e := range events {
		eventFaces[e.faceA] = true
		eventFaces[e.faceB] = true
	}
	for fi := range eventFaces {
		f := faces[fi]
		for j := 0; j < 3; j++ {
			k := edge(f[j], f[(j+1)%3])
			edgeFaces[k] = append(edgeFaces[k], fi)
		}
	}
	// Sort each edgeFaces slice for deterministic traversal.
	for k := range edgeFaces {
		sort.Ints(edgeFaces[k])
		_ = k
	}
	for fi, evs := range faceEvents {
		for _, e := range evs {
			// Same face and edge-adjacent crossing faces connect events.
			f := faces[fi]
			for j := 0; j < 3; j++ {
				k := edge(f[j], f[(j+1)%3])
				for _, nf := range edgeFaces[k] {
					for _, e2 := range faceEvents[nf] {
						union(e, e2)
					}
				}
			}
		}
	}
	sizes := map[int]int{}
	for i := 0; i < n; i++ {
		sizes[find(i)]++
	}
	// Iterate events in order to make cluster sizes deterministic without map
	// iteration affecting the result.
	seen := map[int]bool{}
	var list []int
	for i := 0; i < n; i++ {
		r := find(i)
		if !seen[r] {
			seen[r] = true
			list = append(list, sizes[r])
		}
	}
	sort.Sort(sort.Reverse(sort.IntSlice(list)))
	st.Clusters = len(list)
	st.MaxClusterSize = list[0]
	for _, sz := range list {
		if sz == 1 {
			st.IsolatedEvents++
		} else {
			st.PathEvents += sz
		}
	}
	lim := min(8, len(list))
	st.LargestClusterSizes = append([]int(nil), list[:lim]...)
	return st
}

func ixDuplicateFaceCounts(faces [][3]int) (dupPairs, revPairs int) {
	type group struct {
		face  int
		cycle [3]int
	}
	groups := map[[3]int][]group{}
	for fi, f := range faces {
		k := f
		sort.Ints(k[:])
		cyc := sourceFaceCycle3(f)
		groups[k] = append(groups[k], group{face: fi, cycle: cyc})
	}
	for _, g := range groups {
		if len(g) <= 1 {
			continue
		}
		for i := 0; i < len(g); i++ {
			for j := i + 1; j < len(g); j++ {
				if g[i].cycle == g[j].cycle {
					dupPairs++
				} else {
					revPairs++
				}
			}
		}
	}
	return
}

// DiagnoseSourceIntersections returns a deterministic, bounded, localized
// classification of all triangle-triangle interactions on the exact-welded
// canonical view of an arbitrary triangle mesh. Topologically adjacent pairs
// sharing a vertex index are not reported as defects; degenerate triangles are
// skipped and counted.
func DiagnoseSourceIntersections(input Scan) (SourceIntersectionDiagnosis, error) {
	return DiagnoseSourceIntersectionsWithOptions(input, SourceIntersectionOptions{})
}

func DiagnoseSourceIntersectionsWithOptions(input Scan, opts SourceIntersectionOptions) (SourceIntersectionDiagnosis, error) {
	if err := sourceValidateScan(input); err != nil {
		return SourceIntersectionDiagnosis{}, err
	}
	if opts.SampleLimit <= 0 || opts.SampleLimit > sourceFindingSampleLimit {
		opts.SampleLimit = sourceFindingSampleLimit
	}
	welded, _ := canonicalizeSourceScan(input)
	pos := make([]Vec, len(welded.Position)/3)
	for i := range pos {
		pos[i] = Vec{welded.Position[3*i], welded.Position[3*i+1], welded.Position[3*i+2]}
	}
	nf := len(welded.Index) / 3
	faces := make([][3]int, nf)
	for i := range faces {
		faces[i] = [3]int{welded.Index[3*i], welded.Index[3*i+1], welded.Index[3*i+2]}
	}
	lo, hi, _ := referencedBounds(welded.Position, welded.Index)
	extent := 0.0
	for k := 0; k < 3; k++ {
		extent = max(extent, hi[k]-lo[k])
	}
	nearTol := opts.NearTolerance
	if nearTol <= 0 {
		nearTol = max(1e-12, extent*1e-9)
	}
	coordTol := max(1e-12, extent*1e-9)
	parts := ixPartitionShells(len(pos), faces)
	diag := SourceIntersectionDiagnosis{
		Mode:              "source-intersections",
		SourceDerived:     true,
		SourceFree:        false,
		RecipeEmitted:     false,
		Triangles:         nf,
		Shells:            len(parts),
		NearTolerance:     nearTol,
		SampleLimit:       opts.SampleLimit,
		Topology:          TopologyOf(welded.Position, welded.Index),
		Samples:           []SourceIntersectionSample{},
		ShellSummary:      make([]SourceIntersectionShellSummary, 0, len(parts)),
		Pairs:             []SourceIntersectionPairSummary{},
		DeterministicNote: "exact-welded canonical face indices; adaptive exact orientation predicates with big.Rat fallback; sorted, bounded <=16 sample lists; no map-order dependence",
	}
	topSamples := newIntersectionBoundedSamples(opts.SampleLimit)

	// Build per-shell triangle lists and BVHs.
	shellTris := make([][]ixTri, len(parts))
	shellTrees := make([]*ixNode, len(parts))
	shellFaces := make([][][3]int, len(parts))
	shellBoxes := make([]Box, len(parts))
	shellDeg := make([]int, len(parts))
	for si, part := range parts {
		tris := make([]ixTri, 0, len(part.faces))
		for _, fi := range part.faces {
			if ixDegenerate(pos, faces[fi]) {
				shellDeg[si]++
				diag.DegenerateSkipped++
				continue
			}
			tris = append(tris, ixMakeTri(pos, faces, fi))
		}
		shellTris[si] = tris
		shellTrees[si] = ixBuildTree(tris)
		shellFaces[si] = make([][3]int, len(tris))
		for i, t := range tris {
			shellFaces[si][i] = t.v
		}
		if len(tris) > 0 {
			box := tris[0].box
			for _, t := range tris[1:] {
				for k := 0; k < 3; k++ {
					box.Lo[k] = min(box.Lo[k], t.box.Lo[k])
					box.Hi[k] = max(box.Hi[k], t.box.Hi[k])
				}
			}
			shellBoxes[si] = box
		}
	}
	// Self interactions.
	shellCollectors := make([]*ixCollector, len(parts))
	for si, part := range parts {
		col := &ixCollector{shellA: si, shellB: si, scope: "self", samples: newIntersectionBoundedSamples(opts.SampleLimit)}
		shellCollectors[si] = col
		tris := shellTris[si]
		if len(tris) > 0 {
			for i := range tris {
				ixWalkSelf(shellTrees[si], tris, shellFaces[si], i, nearTol, col, coordTol)
			}
		}
		sum := SourceIntersectionShellSummary{
			Shell:             si,
			Triangles:         len(part.faces),
			DegenerateSkipped: shellDeg[si],
			Counts:            col.counts,
			Samples:           col.samples.sorted(),
		}
		// Shell topology and signed volume on the shell-local view.
		sub := sourceScanFromFaces(pos, faces, part.faces)
		sum.Topology = TopologyOf(sub.Position, sub.Index)
		vol, _ := signedVolumeArea(sub.Position, sub.Index)
		if !finite(vol) {
			vol = 0
		}
		sum.SignedVolume = vol
		fans, wind := ManifoldFans(sub.Index, len(sub.Position)/3)
		t := sum.Topology
		sum.ClosedManifoldSurface = t.Triangles > 0 && t.Boundary == 0 && t.NonManifold == 0 &&
			t.Degenerate == 0 && t.DuplicateFaces == 0 && t.Components == 1 && fans == 0 && wind == 0
		properEvents := make([]ixEvent, 0, col.counts.ProperCrossings)
		for _, ev := range col.events {
			if ev.kind == IntersectionProperCrossing {
				properEvents = append(properEvents, ev)
			}
		}
		sum.Clusters = ixClusterStats(properEvents, faces)
		// Normal-angle statistic for proper crossings: |dot(unit normals)|.
		faceToNormal := map[int]Vec{}
		for _, tr := range tris {
			faceToNormal[tr.face] = tr.normal
		}
		for _, ev := range col.events {
			if ev.kind != IntersectionProperCrossing {
				continue
			}
			na, nb := faceToNormal[ev.faceA], faceToNormal[ev.faceB]
			la, lb := norm(na), norm(nb)
			if la > 0 && lb > 0 {
				if math.Abs(dot(na, nb)/(la*lb)) >= 0.95 {
					sum.GrazingProperCrossings++
				}
			}
		}
		diag.SelfCounts.merge(col.counts)
		for _, s := range col.samples.sorted() {
			topSamples.add(s)
		}
		diag.ShellSummary = append(diag.ShellSummary, sum)
	}
	// Shell pair interactions.
	for i := 0; i < len(parts); i++ {
		for j := i + 1; j < len(parts); j++ {
			boxA, boxB := shellBoxes[i], shellBoxes[j]
			gap := 0.0
			if len(shellTris[i]) > 0 && len(shellTris[j]) > 0 {
				gap = math.Sqrt(max(0, ixBoxDistSq(boxA, boxB)))
			} else {
				gap = math.Sqrt(max(0, ixBoxDistSq(boxA, boxB)))
			}
			pair := SourceIntersectionPairSummary{
				A:             i,
				B:             j,
				Relation:      "disjoint",
				BoundsOverlap: overlap(boxA, boxB),
				MinBoundsGap:  gap,
				Samples:       []SourceIntersectionSample{},
			}
			if len(shellTris[i]) > 0 && len(shellTris[j]) > 0 && gap <= nearTol {
				col := &ixCollector{shellA: i, shellB: j, scope: "shell_pair", samples: newIntersectionBoundedSamples(opts.SampleLimit)}
				ixWalkPair(shellTrees[i], shellTrees[j], shellTris[i], shellTris[j], nearTol, coordTol, col)
				pair.Counts = col.counts
				pair.Samples = col.samples.sorted()
				switch {
				case col.counts.ProperCrossings > 0:
					pair.Relation = "intersecting"
				case col.counts.Contacts > 0:
					pair.Relation = "touching"
				case col.counts.NearContact > 0:
					pair.Relation = "near_contact"
				case pair.BoundsOverlap:
					pair.Relation = "bounds_overlap_no_contact"
				}
				diag.ShellPairCounts.merge(col.counts)
				for _, s := range col.samples.sorted() {
					topSamples.add(s)
				}
			} else if pair.BoundsOverlap {
				pair.Relation = "bounds_overlap_no_contact"
			}
			diag.Pairs = append(diag.Pairs, pair)
		}
	}
	diag.Counts.merge(diag.SelfCounts)
	diag.Counts.merge(diag.ShellPairCounts)
	diag.Samples = topSamples.sorted()

	// Coincident/duplicate face evidence and conservative repair assessment.
	dupPairs, revPairs := ixDuplicateFaceCounts(faces)
	ra := SourceIntersectionRepairAssessment{
		ExactDuplicateFacePairs:  dupPairs,
		ReversedDuplicatePairs:   revPairs,
		CoincidentPlaneOverlaps:  diag.Counts.CoplanarOverlap,
		SelfProperCrossings:      diag.SelfCounts.ProperCrossings,
		ShellPairProperCrossings: diag.ShellPairCounts.ProperCrossings,
		ContactEvents:            diag.Counts.Contacts,
		NearContactEvents:        diag.Counts.NearContact,
		Reasons:                  []string{},
		CandidateOperations:      []string{},
	}
	reasonSet := map[string]bool{}
	addReason := func(r string) { reasonSet[r] = true }
	switch {
	case diag.Counts.exact() == 0 && diag.Counts.NearContact == 0:
		ra.Status = "clean"
		ra.SafeLocalRepair = false
	case diag.SelfCounts.ProperCrossings > 0 || diag.ShellPairCounts.ProperCrossings > 0:
		ra.Status = "unsupported"
		if diag.SelfCounts.ProperCrossings > 0 {
			addReason("proper_self_intersection_requires_local_surface_edit_not_topology_only_repair")
		}
		if diag.ShellPairCounts.ProperCrossings > 0 {
			addReason("cross_shell_intersection_requires_explicit_boolean_union_or_source_edit")
			addReason("shells_must_not_be_merged_or_dropped_implicitly")
		}
		if diag.Counts.Contacts > 0 {
			addReason("simultaneous_contact_and_crossing_ambiguous")
		}
	case diag.Counts.Contacts > 0:
		// A deterministic local repair exists only when every contact is
		// explained by exact duplicate/reversed-duplicate face evidence that
		// the existing source repair can remove without guessing geometry.
		if dupPairs > 0 || revPairs > 0 {
			ra.SafeLocalRepair = true
			ra.Status = "exact_duplicate_evidence"
			if dupPairs > 0 {
				ra.CandidateOperations = append(ra.CandidateOperations, "remove_duplicate_faces")
			}
			if revPairs > 0 {
				ra.CandidateOperations = append(ra.CandidateOperations, "remove_reversed_duplicate_faces")
			}
			addReason("only_exact_coincident_duplicate_face_evidence")
		} else {
			ra.Status = "unsupported"
			addReason("surface_contact_without_exact_duplicate_or_coincident_face_evidence")
		}
	default:
		ra.Status = "unsupported"
		addReason("near_contact_within_tolerance_ambiguous")
	}
	for r := range reasonSet {
		ra.Reasons = append(ra.Reasons, r)
	}
	sort.Strings(ra.Reasons)
	diag.Repair = ra
	return diag, nil
}

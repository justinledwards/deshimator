package solver

import (
	"fmt"
	"math"
	"sort"
	"strings"
)

// SplitConnectedScans partitions a scan into vertex-connected components after
// exact-position vertex welding. It never splits intersecting or touching
// solids along synthetic cuts and it does not repair input geometry. Stable
// ordering (first triangle occurrence) makes subsequent recipes replayable.
func SplitConnectedScans(s Scan) []Scan {
	// Validate the index stream before welding; malformed input must not panic
	// or silently lose individual indices.
	if len(s.Position)%3 != 0 || len(s.Index)%3 != 0 {
		return nil
	}
	for _, v := range s.Position {
		if !finite(v) {
			return nil
		}
	}
	for _, i := range s.Index {
		if i < 0 || i >= len(s.Position)/3 {
			return nil
		}
	}
	w := weldScan(s)
	s = w
	n := len(s.Position) / 3
	if n == 0 || len(s.Index) == 0 {
		return nil
	}
	parent := make([]int, n)
	for i := range parent {
		parent[i] = i
	}
	root := func(i int) int {
		for parent[i] != i {
			parent[i] = parent[parent[i]]
			i = parent[i]
		}
		return i
	}
	for i := 0; i < len(s.Index); i += 3 {
		a, b, c := root(s.Index[i]), root(s.Index[i+1]), root(s.Index[i+2])
		parent[b] = a
		parent[c] = a
	}
	type component struct {
		first int
		mesh  Scan
		remap map[int]int
	}
	groups := map[int]*component{}
	for i := 0; i < len(s.Index); i += 3 {
		r := root(s.Index[i])
		m := groups[r]
		if m == nil {
			m = &component{first: i, remap: map[int]int{}}
			groups[r] = m
		}
		for _, v := range s.Index[i : i+3] {
			j, ok := m.remap[v]
			if !ok {
				j = len(m.mesh.Position) / 3
				m.remap[v] = j
				m.mesh.Position = append(m.mesh.Position, s.Position[3*v:3*v+3]...)
			}
			m.mesh.Index = append(m.mesh.Index, j)
		}
	}
	list := make([]*component, 0, len(groups))
	for _, p := range groups {
		list = append(list, p)
	}
	sort.Slice(list, func(i, j int) bool { return list[i].first < list[j].first })
	out := make([]Scan, len(list))
	for i, p := range list {
		out[i] = p.mesh
	}
	return out
}

// weldScan creates a new indexed scan welding only exactly equal vertex
// coordinates, matching the loader/normalizer convention. No epsilon weld and
// no geometry repair are applied.
func weldScan(s Scan) Scan {
	lookup := map[Vec]int{}
	remap := make([]int, len(s.Position)/3)
	out := Scan{}
	for i := range remap {
		p := Vec{s.Position[3*i], s.Position[3*i+1], s.Position[3*i+2]}
		j, ok := lookup[p]
		if !ok {
			j = len(out.Position) / 3
			lookup[p] = j
			out.Position = append(out.Position, p[:]...)
		}
		remap[i] = j
	}
	for _, i := range s.Index {
		if i >= 0 && i < len(remap) {
			out.Index = append(out.Index, remap[i])
		}
	}
	return out
}

// ComponentInfo describes one connected closed component in physical input
// coordinates. Components are never repaired or reoriented during analysis.
type ComponentInfo struct {
	Index            int
	Scan             Scan
	Triangles        int
	Vertices         int
	Bounds           Box
	SurfaceArea      float64
	SignedVolume     float64
	Topology         Topology
	PinchedVertices  int
	WindingErrors    int
	SelfCrossings    int
	ClosedValidSolid bool
}

// ComponentPairRelation records the deterministic pairwise relation used
// before independent reconstruction is allowed.
type ComponentPairRelation struct {
	A, B          int
	Relation      string
	Crossings     int
	MinSeparation float64
}

// ComponentAnalysis is the deterministic result of welded connectivity and
// disjointness classification. Supported is true only for multiple exactly
// disjoint, outward-oriented, closed manifold solids. Single-component input
// is reported as "single" and is not redirected by the component path.
type ComponentAnalysis struct {
	Count      int
	Supported  bool
	Relation   string
	Rejection  string
	Components []ComponentInfo
	Pairs      []ComponentPairRelation
}

// AnalyzeConnectedComponents welds exact positions, splits deterministic
// vertex-connected components, and classifies their spatial relationship.
// Intersecting, touching, nested or bounding-box-overlapping components are
// rejected explicitly. It does not repair, reorient, cap or merge geometry.
func AnalyzeConnectedComponents(input Scan) ComponentAnalysis {
	return analyzeConnectedScans(SplitConnectedScans(input))
}

func analyzeConnectedScans(comps []Scan) ComponentAnalysis {
	a := ComponentAnalysis{}
	a.Count = len(comps)
	if a.Count == 0 {
		a.Relation = "empty"
		a.Rejection = "input has no triangle components"
		return a
	}
	for i, c := range comps {
		info := ComponentInfo{Index: i, Scan: c, Triangles: len(c.Index) / 3, Vertices: len(c.Position) / 3}
		lo, hi, ok := referencedBounds(c.Position, c.Index)
		if ok {
			info.Bounds = Box{Lo: lo, Hi: hi}
		}
		v, area := signedVolumeArea(c.Position, c.Index)
		info.SignedVolume, info.SurfaceArea = v, area
		info.Topology = TopologyOf(c.Position, c.Index)
		info.PinchedVertices, info.WindingErrors = ManifoldFans(c.Index, len(c.Position)/3)
		info.SelfCrossings = makeTree(c.Position, c.Index).crossings()
		t := info.Topology
		info.ClosedValidSolid = ok && t.Triangles > 0 && t.Boundary == 0 && t.NonManifold == 0 && t.Degenerate == 0 && t.DuplicateFaces == 0 && t.Components == 1 && info.PinchedVertices == 0 && info.WindingErrors == 0 && info.SelfCrossings == 0 && finite(info.SignedVolume) && info.SignedVolume != 0
		a.Components = append(a.Components, info)
	}
	if a.Count == 1 {
		a.Relation = "single"
		if a.Components[0].ClosedValidSolid {
			a.Supported = true
		} else {
			a.Rejection = "single component is not a closed valid solid"
		}
		return a
	}
	// All components must be clean closed manifold solids before geometric
	// relationship classification can be trusted.
	var invalid []string
	for _, info := range a.Components {
		if !info.ClosedValidSolid {
			invalid = append(invalid, componentInvalidReason(info))
		}
	}
	if len(invalid) > 0 {
		a.Relation = "invalid"
		a.Rejection = strings.Join(invalid, "; ")
		return a
	}
	// Compute an overall scale for only deterministically used tolerances
	// (box containment / touch separation). Geometry itself is never altered.
	extent := 0.
	for _, info := range a.Components {
		for k := 0; k < 3; k++ {
			extent = max(extent, info.Bounds.Hi[k]-info.Bounds.Lo[k])
		}
	}
	eps := max(1e-12, extent*1e-9)
	var reasons []string
	primary := ""
	setPrimary := func(rel string) {
		if primary == "" || relationPriority(rel) > relationPriority(primary) {
			primary = rel
		}
	}
	for i := 0; i < len(a.Components); i++ {
		for j := i + 1; j < len(a.Components); j++ {
			ci, cj := a.Components[i], a.Components[j]
			pair := ComponentPairRelation{A: i, B: j, Relation: "disjoint", MinSeparation: math.Inf(1)}
			if !overlap(ci.Bounds, cj.Bounds) {
				a.Pairs = append(a.Pairs, pair)
				continue
			}
			cross := crossingsBetweenScans(ci.Scan, cj.Scan)
			pair.Crossings = cross
			if cross > 0 {
				pair.Relation = "intersecting"
				setPrimary(pair.Relation)
				reasons = append(reasons, fmt.Sprintf("components %d and %d intersect (%d proper surface crossings): intersecting solids are unsupported (ambiguous topology)", i, j, cross))
				a.Pairs = append(a.Pairs, pair)
				continue
			}
			nested := false
			if boxContains(ci.Bounds, cj.Bounds, eps) && allVerticesInside(cj.Scan, ci.Scan) {
				nested = true
				pair.Relation = "nested"
				setPrimary(pair.Relation)
				reasons = append(reasons, fmt.Sprintf("component %d is nested wholly inside component %d: nested cavity shells are unsupported (ambiguous topology)", j, i))
			} else if boxContains(cj.Bounds, ci.Bounds, eps) && allVerticesInside(ci.Scan, cj.Scan) {
				nested = true
				pair.Relation = "nested"
				setPrimary(pair.Relation)
				reasons = append(reasons, fmt.Sprintf("component %d is nested wholly inside component %d: nested cavity shells are unsupported (ambiguous topology)", i, j))
			}
			if nested {
				a.Pairs = append(a.Pairs, pair)
				continue
			}
			sep := minSurfaceSeparation(ci.Scan, cj.Scan)
			pair.MinSeparation = sep
			if sep <= eps*100 {
				pair.Relation = "touching"
				setPrimary(pair.Relation)
				reasons = append(reasons, fmt.Sprintf("components %d and %d touch (minimum surface separation %.6g): touching solids are unsupported (ambiguous topology)", i, j, sep))
			} else {
				pair.Relation = "overlapping-bounds"
				setPrimary(pair.Relation)
				reasons = append(reasons, fmt.Sprintf("components %d and %d have overlapping bounding boxes (touching or intersecting surfaces cannot be ruled out): ambiguous topology; rejected without repair or silent merge", i, j))
			}
			a.Pairs = append(a.Pairs, pair)
		}
	}
	for _, info := range a.Components {
		if info.SignedVolume <= 0 {
			reasons = append(reasons, fmt.Sprintf("component %d has non-positive signed volume %.6g (inward or degenerate orientation): unsupported without winding repair", info.Index, info.SignedVolume))
			setPrimary("invalid")
		}
	}
	if len(reasons) > 0 {
		a.Relation = primary
		a.Rejection = strings.Join(reasons, "; ")
		return a
	}
	a.Relation = "disjoint"
	a.Supported = true
	return a
}

func relationPriority(rel string) int {
	switch rel {
	case "nested":
		return 4
	case "intersecting":
		return 3
	case "touching":
		return 2
	case "overlapping-bounds":
		return 1
	}
	return 0
}

func componentInvalidReason(info ComponentInfo) string {
	t := info.Topology
	switch {
	case t.Boundary != 0:
		return fmt.Sprintf("component %d is not closed (Boundary=%d): unsupported without repair", info.Index, t.Boundary)
	case t.NonManifold != 0:
		return fmt.Sprintf("component %d is non-manifold (NonManifold=%d): unsupported without repair", info.Index, t.NonManifold)
	case t.Degenerate != 0:
		return fmt.Sprintf("component %d has degenerate faces (%d): unsupported without repair", info.Index, t.Degenerate)
	case t.DuplicateFaces != 0:
		return fmt.Sprintf("component %d has duplicate faces (%d): unsupported without repair", info.Index, t.DuplicateFaces)
	case t.Components != 1:
		return fmt.Sprintf("component %d is not a single connected shell (Components=%d)", info.Index, t.Components)
	case info.PinchedVertices != 0:
		return fmt.Sprintf("component %d has pinched vertices (%d): unsupported without repair", info.Index, info.PinchedVertices)
	case info.WindingErrors != 0:
		return fmt.Sprintf("component %d has inconsistent winding (%d): unsupported without repair", info.Index, info.WindingErrors)
	case info.SelfCrossings != 0:
		return fmt.Sprintf("component %d self-intersects (%d crossings): unsupported without repair", info.Index, info.SelfCrossings)
	case !finite(info.SignedVolume) || info.SignedVolume == 0:
		return fmt.Sprintf("component %d has zero or non-finite volume", info.Index)
	}
	return fmt.Sprintf("component %d is not a valid closed solid", info.Index)
}

func boxContains(outer, inner Box, eps float64) bool {
	for k := 0; k < 3; k++ {
		if inner.Lo[k] < outer.Lo[k]-eps || inner.Hi[k] > outer.Hi[k]+eps {
			return false
		}
	}
	return true
}

func allVerticesInside(inner, outer Scan) bool {
	t := makeTree(outer.Position, outer.Index)
	for i := 0; i < len(inner.Position)/3; i++ {
		p := Vec{inner.Position[3*i], inner.Position[3*i+1], inner.Position[3*i+2]}
		if !pointInsideTree(t, p) {
			return false
		}
	}
	return true
}

var insideRayDirs = []Vec{
	unit(Vec{0.7071067811865476, 0.5773502691896258, 0.4142135623730951}),
	unit(Vec{-0.3713906763541037, 0.8017837257372732, 0.46709936649691397}),
	unit(Vec{0.5222329678670935, -0.3481553119113957, 0.779612192016412}),
}

func pointInsideTree(t *tree, p Vec) bool {
	if t == nil || t.root == nil {
		return false
	}
	votes := 0
	for _, dir := range insideRayDirs {
		if rayParity(t, p, dir) {
			votes++
		}
	}
	return votes >= 2
}

func rayParity(t *tree, origin, dir Vec) bool {
	inv := Vec{1 / dir[0], 1 / dir[1], 1 / dir[2]}
	hits := 0
	var visit func(*node)
	visit = func(n *node) {
		if n == nil {
			return
		}
		if !rayBoxOverlap(origin, inv, n.box) {
			return
		}
		if n.left == nil {
			for _, i := range n.triangles {
				if rayTriangle(origin, dir, t.t[i]) {
					hits++
				}
			}
			return
		}
		visit(n.left)
		visit(n.right)
	}
	visit(t.root)
	return hits%2 == 1
}

func rayBoxOverlap(o, inv Vec, b Box) bool {
	tmin, tmax := 0., math.Inf(1)
	for k := 0; k < 3; k++ {
		t1 := (b.Lo[k] - o[k]) * inv[k]
		t2 := (b.Hi[k] - o[k]) * inv[k]
		if t1 > t2 {
			t1, t2 = t2, t1
		}
		tmin = max(tmin, t1)
		tmax = min(tmax, t2)
		if tmin > tmax {
			return false
		}
	}
	return tmax > 1e-12
}

// rayTriangle reports a ray/triangle intersection strictly ahead of the
// origin. Adjacent edges may both be hit by a degenerate ray; majority voting
// across three non-axis-aligned deterministic directions handles that.
func rayTriangle(o, dir Vec, t tri) bool {
	e1, e2 := sub(t.b, t.a), sub(t.c, t.a)
	h := cross(dir, e2)
	det := dot(e1, h)
	if math.Abs(det) < 1e-14 {
		return false
	}
	f := 1 / det
	s := sub(o, t.a)
	u := f * dot(s, h)
	if u < 0 || u > 1 {
		return false
	}
	q := cross(s, e1)
	v := f * dot(dir, q)
	if v < 0 || u+v > 1 {
		return false
	}
	r := f * dot(e2, q)
	return r > 1e-10
}

func minSurfaceSeparation(a, b Scan) float64 {
	at := makeTree(a.Position, a.Index)
	bt := makeTree(b.Position, b.Index)
	best := math.Inf(1)
	for i := 0; i < len(a.Position)/3; i++ {
		best = min(best, bt.distance(Vec{a.Position[3*i], a.Position[3*i+1], a.Position[3*i+2]}))
	}
	for i := 0; i < len(b.Position)/3; i++ {
		best = min(best, at.distance(Vec{b.Position[3*i], b.Position[3*i+1], b.Position[3*i+2]}))
	}
	return best
}

func crossingsBetweenScans(a, b Scan) int {
	return treePairCrossings(makeTree(a.Position, a.Index), makeTree(b.Position, b.Index))
}

func treePairCrossings(a *tree, b *tree) int {
	if a == nil || b == nil || a.root == nil || b.root == nil {
		return 0
	}
	return nodePairCrossings(a, a.root, b, b.root)
}

func nodePairCrossings(ta *tree, na *node, tb *tree, nb *node) int {
	if na == nil || nb == nil || !overlap(na.box, nb.box) {
		return 0
	}
	if na.left == nil && nb.left == nil {
		count := 0
		for _, i := range na.triangles {
			x := ta.t[i]
			for _, j := range nb.triangles {
				y := tb.t[j]
				if !overlap(x.box, y.box) {
					continue
				}
				if segmentTriangle(x.a, x.b, y) || segmentTriangle(x.b, x.c, y) || segmentTriangle(x.c, x.a, y) ||
					segmentTriangle(y.a, y.b, x) || segmentTriangle(y.b, y.c, x) || segmentTriangle(y.c, y.a, x) {
					count++
				}
			}
		}
		return count
	}
	if na.left == nil {
		return nodePairCrossings(ta, na, tb, nb.left) + nodePairCrossings(ta, na, tb, nb.right)
	}
	if nb.left == nil {
		return nodePairCrossings(ta, na.left, tb, nb) + nodePairCrossings(ta, na.right, tb, nb)
	}
	return nodePairCrossings(ta, na.left, tb, nb.left) + nodePairCrossings(ta, na.left, tb, nb.right) +
		nodePairCrossings(ta, na.right, tb, nb.left) + nodePairCrossings(ta, na.right, tb, nb.right)
}

// AllocateComponentTargets deterministically divides total among weights with
// at least 4 triangles per component and an exact integer sum equal to total.
// The remaining budget after the 4-per-component floor is distributed by
// largest remainder (ties by component index). It returns an error when total
// is below the 4-per-component minimum.
func AllocateComponentTargets(total int, weights []int) ([]int, error) {
	n := len(weights)
	if n == 0 {
		return nil, fmt.Errorf("no components to allocate a triangle target")
	}
	if total < 4*n {
		return nil, fmt.Errorf("triangle target %d is below the minimum 4 per component for %d components (%d required)", total, n, 4*n)
	}
	targets := make([]int, n)
	for i := range targets {
		targets[i] = 4
	}
	remaining := total - 4*n
	if remaining == 0 {
		return targets, nil
	}
	var sumW int64
	for _, w := range weights {
		if w > 0 {
			sumW += int64(w)
		}
	}
	useWeights := make([]int64, n)
	if sumW > 0 {
		for i, w := range weights {
			if w > 0 {
				useWeights[i] = int64(w)
			}
		}
	} else {
		for i := range useWeights {
			useWeights[i] = 1
			sumW++
		}
	}
	type remainder struct {
		index int
		frac  int64
	}
	rems := make([]remainder, n)
	allocated := 0
	for i, w := range useWeights {
		q := int64(remaining) * w / sumW
		targets[i] += int(q)
		allocated += int(q)
		rems[i] = remainder{index: i, frac: int64(remaining)*w - q*sumW}
	}
	left := remaining - allocated
	sort.Slice(rems, func(i, j int) bool {
		if rems[i].frac != rems[j].frac {
			return rems[i].frac > rems[j].frac
		}
		return rems[i].index < rems[j].index
	})
	for k := 0; k < left; k++ {
		targets[rems[k%n].index]++
	}
	return targets, nil
}

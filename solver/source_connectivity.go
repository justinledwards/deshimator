package solver

import (
	"math"
	"sort"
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
	return splitConnectedScansCanonical(weldScan(s))
}

// splitConnectedScansCanonical requires an already exact-position-welded scan
// (as produced by canonicalizeSourceScan/compact/weldScan). It skips the
// redundant welding copy while keeping identical component compaction.
func splitConnectedScansCanonical(s Scan) []Scan {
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
	return tmax > 0
}

// rayTriangle reports a ray/triangle intersection strictly ahead of the
// origin. Adjacent edges may both be hit by a degenerate ray; majority voting
// across three non-axis-aligned deterministic directions handles that.
func rayTriangle(o, dir Vec, t tri) bool {
	e1, e2 := sub(t.b, t.a), sub(t.c, t.a)
	h := cross(dir, e2)
	det := dot(e1, h)
	if math.Abs(det) <= 1e-14*norm(e1)*norm(e2)*norm(dir) {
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
	return r > 0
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

package solver

import (
	"math"
	"sort"
)

func intersects(a, b tri) bool {
	if !overlap(a.box, b.box) {
		return false
	}
	for _, x := range a.ids {
		for _, y := range b.ids {
			if x == y {
				return false
			}
		}
	}
	return segmentTriangle(a.a, a.b, b) || segmentTriangle(a.b, a.c, b) || segmentTriangle(a.c, a.a, b) || segmentTriangle(b.a, b.b, a) || segmentTriangle(b.b, b.c, a) || segmentTriangle(b.c, b.a, a)
}
func (t *tree) pairList() [][2]int {
	out := [][2]int{}
	for i, a := range t.t {
		var visit func(*node)
		visit = func(n *node) {
			if n == nil || !overlap(a.box, n.box) {
				return
			}
			if n.left != nil {
				visit(n.left)
				visit(n.right)
				return
			}
			for _, j := range n.triangles {
				if j > i && intersects(a, t.t[j]) {
					out = append(out, [2]int{i, j})
				}
			}
		}
		visit(t.root)
	}
	return out
}
func changedTri(a tri, v int, p Vec) tri {
	if a.ids[0] == v {
		a.a = p
	}
	if a.ids[1] == v {
		a.b = p
	}
	if a.ids[2] == v {
		a.c = p
	}
	for k := 0; k < 3; k++ {
		a.box.Lo[k] = min(a.a[k], a.b[k], a.c[k])
		a.box.Hi[k] = max(a.a[k], a.b[k], a.c[k])
	}
	return a
}
func (t *tree) localCross(a tri) int {
	count := 0
	var visit func(*node)
	visit = func(n *node) {
		if n == nil || !overlap(a.box, n.box) {
			return
		}
		if n.left != nil {
			visit(n.left)
			visit(n.right)
			return
		}
		for _, j := range n.triangles {
			if intersects(a, t.t[j]) {
				count++
			}
		}
	}
	visit(t.root)
	return count
}

// UntangleLocal only accepts a vertex move that reduces the number of proper
// crossings and doesn't flip incident triangles. Absolute displacement bound
// is relative to the input mesh, not the previous iteration.
func UntangleLocal(s Scan, limit float64) (Scan, int, int, float64) {
	q := Scan{Position: append([]float64(nil), s.Position...), Index: s.Index}
	incidence := make([][]int, len(s.Position)/3)
	for i, v := range s.Index {
		incidence[v] = append(incidence[v], i/3)
	}
	original := func(i int) Vec { return Vec(s.Position[3*i : 3*i+3]) }
	pos := func(i int) Vec { return Vec(q.Position[3*i : 3*i+3]) }
	changed := map[int]bool{}
	initial := -1
	remaining := 0
	dirs := []Vec{}
	for x := -1; x <= 1; x++ {
		for y := -1; y <= 1; y++ {
			for z := -1; z <= 1; z++ {
				if x != 0 || y != 0 || z != 0 {
					dirs = append(dirs, unit(Vec{float64(x), float64(y), float64(z)}))
				}
			}
		}
	}
	for step := 0; step < 100; step++ {
		t := makeTree(q.Position, q.Index)
		pairs := t.pairList()
		remaining = len(pairs)
		if initial < 0 {
			initial = remaining
		}
		if remaining == 0 || remaining > 128 || limit <= 0 {
			break
		}
		candmap := map[int]bool{}
		for _, a := range pairs {
			for _, i := range a {
				for _, v := range t.t[i].ids {
					candmap[v] = true
				}
			}
		}
		cands := []int{}
		for v := range candmap {
			cands = append(cands, v)
		}
		sort.Ints(cands)
		bestV := -1
		bestP := Vec{}
		bestGain := 0
		bestDist := math.Inf(1)
		for _, v := range cands {
			oldCount := 0
			for _, j := range incidence[v] {
				oldCount += t.localCross(t.t[j])
			}
			for _, f := range []float64{.025, .05, .10, .20, .35, .5, .75, 1} {
				for _, dir := range dirs {
					p := add(pos(v), mul(dir, limit*f))
					d := norm(sub(p, original(v)))
					if d > limit+1e-12 {
						continue
					}
					after := 0
					ok := true
					for _, j := range incidence[v] {
						a := t.t[j]
						b := changedTri(a, v, p)
						na, nb := cross(sub(a.b, a.a), sub(a.c, a.a)), cross(sub(b.b, b.a), sub(b.c, b.a))
						if norm(nb) < 1e-7 || dot(unit(na), unit(nb)) < .80 {
							ok = false
							break
						}
						after += t.localCross(b)
					}
					if !ok {
						continue
					}
					g := oldCount - after
					if g > bestGain || (g == bestGain && g > 0 && d < bestDist) {
						bestV = v
						bestP = p
						bestDist = d
						bestGain = g
					}
				}
			}
		}
		if bestV < 0 {
			break
		}
		copy(q.Position[3*bestV:3*bestV+3], bestP[:])
		changed[bestV] = true
	}
	remaining = len(makeTree(q.Position, q.Index).pairList())
	maxD := 0.
	for v := range changed {
		maxD = max(maxD, norm(sub(pos(v), original(v))))
	}
	return q, initial, remaining, maxD
}

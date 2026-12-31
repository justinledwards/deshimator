package solver

import (
	"encoding/binary"
	"io"
	"math"
	"sort"
)

type Box struct{ Lo, Hi Vec }
type tri struct {
	a, b, c Vec
	ids     [3]int
	box     Box
	center  Vec
}
type node struct {
	box         Box
	left, right *node
	triangles   []int
}
type tree struct {
	t    []tri
	root *node
}

func triangleList(pos []float64, idx []int) []tri {
	p := func(i int) Vec { return Vec{pos[i*3], pos[i*3+1], pos[i*3+2]} }
	out := make([]tri, len(idx)/3)
	for i := range out {
		a, b, c := p(idx[3*i]), p(idx[3*i+1]), p(idx[3*i+2])
		t := tri{a: a, b: b, c: c, ids: [3]int{idx[3*i], idx[3*i+1], idx[3*i+2]}, center: mul(add(add(a, b), c), 1./3)}
		for k := 0; k < 3; k++ {
			t.box.Lo[k] = min(a[k], b[k], c[k])
			t.box.Hi[k] = max(a[k], b[k], c[k])
		}
		out[i] = t
	}
	return out
}
func makeTree(pos []float64, idx []int) *tree {
	stageInc(scMakeTree)
	stageAdd(scMakeTreeTriangles, int64(len(idx)/3))
	t := &tree{t: triangleList(pos, idx)}
	indices := make([]int, len(t.t))
	for i := range indices {
		indices[i] = i
	}
	// Quickselect partition preserves the deterministic split sets of a full
	// center-axis sort without paying O(n log^2 n) sorting at every level.
	// Ties are handled by the Hoare/median-of-three loop and remain within
	// either side; the resulting tree is a valid conservative BVH.
	partition := func(ids []int, axis, mid int) {
		lo, hi := 0, len(ids)-1
		key := func(i int) float64 { return t.t[ids[i]].center[axis] }
		for lo < hi {
			a, b, c := key(lo), key((lo+hi)/2), key(hi)
			pivot := a
			if b < a {
				pivot = b
			}
			if c < pivot {
				pivot = c
			}
			if b > a {
				if c > b {
					pivot = c
				}
			} else if c > a {
				pivot = a
			}
			i, j := lo, hi
			for i <= j {
				for key(i) < pivot {
					i++
				}
				for key(j) > pivot {
					j--
				}
				if i <= j {
					ids[i], ids[j] = ids[j], ids[i]
					i++
					j--
				}
			}
			if mid <= j {
				hi = j
			} else if mid >= i {
				lo = i
			} else {
				break
			}
		}
	}
	var build func([]int) *node
	build = func(ids []int) *node {
		if len(ids) == 0 {
			return nil
		}
		n := &node{box: t.t[ids[0]].box}
		for _, i := range ids[1:] {
			for k := 0; k < 3; k++ {
				n.box.Lo[k] = min(n.box.Lo[k], t.t[i].box.Lo[k])
				n.box.Hi[k] = max(n.box.Hi[k], t.t[i].box.Hi[k])
			}
		}
		if len(ids) <= 8 {
			n.triangles = ids
			return n
		}
		extent := sub(n.box.Hi, n.box.Lo)
		axis := 0
		for k := 1; k < 3; k++ {
			if extent[k] > extent[axis] {
				axis = k
			}
		}
		mid := len(ids) / 2
		partition(ids, axis, mid)
		n.left, n.right = build(ids[:mid]), build(ids[mid:])
		return n
	}
	t.root = build(indices)
	return t
}
func boxDistance(p Vec, b Box) float64 {
	d := 0.
	for i := 0; i < 3; i++ {
		v := max(b.Lo[i]-p[i], p[i]-b.Hi[i], 0)
		d += v * v
	}
	return d
}
func segDistance(p, a, b Vec) float64 {
	v := sub(b, a)
	den := dot(v, v)
	t := 0.
	if den > 0 {
		t = max(0., min(1., dot(sub(p, a), v)/den))
	}
	q := sub(p, add(a, mul(v, t)))
	return dot(q, q)
}
func triDistance(p Vec, t tri) float64 {
	u, v, w := sub(t.b, t.a), sub(t.c, t.a), sub(p, t.a)
	// The Gram determinant loses the altitude of skinny triangles to
	// cancellation. Use oriented projected areas, with no world-unit cutoff.
	n := cross(u, v)
	if nn := dot(n, n); nn > 0 && dot(n, cross(u, w)) >= 0 && dot(n, cross(w, v)) >= 0 && dot(n, cross(sub(t.c, t.b), sub(p, t.b))) >= 0 {
		d := dot(n, w)
		return (d / nn) * d
	}
	return min(segDistance(p, t.a, t.b), segDistance(p, t.b, t.c), segDistance(p, t.c, t.a))
}
func (t *tree) distance(p Vec) float64 {
	best := math.Inf(1)
	var visit func(*node)
	visit = func(n *node) {
		if n == nil || boxDistance(p, n.box) >= best {
			return
		}
		if n.left == nil {
			for _, i := range n.triangles {
				if boxDistance(p, t.t[i].box) < best {
					best = min(best, triDistance(p, t.t[i]))
				}
			}
			return
		}
		if boxDistance(p, n.left.box) <= boxDistance(p, n.right.box) {
			visit(n.left)
			visit(n.right)
		} else {
			visit(n.right)
			visit(n.left)
		}
	}
	visit(t.root)
	return math.Sqrt(best)
}
func overlap(a, b Box) bool {
	for k := 0; k < 3; k++ {
		if a.Hi[k] < b.Lo[k] || b.Hi[k] < a.Lo[k] {
			return false
		}
	}
	return true
}

// Proper interior segment-triangle intersection, excluding contacts along shared vertices.
func segmentTriangle(a, b Vec, t tri) bool {
	v := sub(b, a)
	e1, e2 := sub(t.b, t.a), sub(t.c, t.a)
	h := cross(v, e2)
	det := dot(e1, h)
	if math.Abs(det) <= 1e-14*norm(e1)*norm(e2)*norm(v) {
		return false
	}
	f := 1 / det
	s := sub(a, t.a)
	u := f * dot(s, h)
	if u <= 1e-7 || u >= 1-1e-7 {
		return false
	}
	q := cross(s, e1)
	w := f * dot(v, q)
	if w <= 1e-7 || u+w >= 1-1e-7 {
		return false
	}
	r := f * dot(e2, q)
	return r > 1e-7 && r < 1-1e-7
}
func (t *tree) crossings() int { return t.crossingAudit(nil) }

// CrossingLocations returns intersection pair centroids for diagnostics.
// Values are in the coordinates of the supplied mesh.
func CrossingLocations(p []float64, idx []int) []Vec {
	var loc []Vec
	makeTree(p, idx).crossingAudit(func(a, b Vec) { loc = append(loc, mul(add(a, b), .5)) })
	return loc
}
func (t *tree) crossingAudit(report func(Vec, Vec)) int {
	count := 0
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
				if j <= i {
					continue
				}
				b := t.t[j]
				if !overlap(a.box, b.box) {
					continue
				}
				shared := false
				for _, x := range a.ids {
					for _, y := range b.ids {
						if x == y {
							shared = true
						}
					}
				}
				if shared {
					continue
				}
				if segmentTriangle(a.a, a.b, b) || segmentTriangle(a.b, a.c, b) || segmentTriangle(a.c, a.a, b) || segmentTriangle(b.a, b.b, a) || segmentTriangle(b.b, b.c, a) || segmentTriangle(b.c, b.a, a) {
					count++
					if report != nil {
						report(a.center, b.center)
					}
				}
			}
		}
		visit(t.root)
	}
	return count
}

type DistStats struct {
	N                          int `json:"n"`
	P95, Mean, Max, WithinHalf float64
}
type Validation struct {
	Held, Forward, Reverse                                   DistStats
	Boundary, NonManifold, Degenerate, Crossings, Components int
	Euler, DuplicateFaces, Pinched, Winding                  int
	ReferenceTopology                                        Topology
	Passed                                                   bool
}

func stats(a []float64) DistStats {
	if len(a) == 0 {
		return DistStats{}
	}
	sort.Float64s(a)
	s := DistStats{N: len(a), P95: a[int(.95*float64(len(a)-1))], Max: a[len(a)-1]}
	for _, v := range a {
		s.Mean += v
		if v <= .5 {
			s.WithinHalf++
		}
	}
	s.Mean /= float64(s.N)
	s.WithinHalf /= float64(s.N)
	return s
}
func Validate(scan Scan, held []Vec, m Mesh) Validation {
	return validateWithCache(scan, held, m, nil)
}

func validateWithCache(scan Scan, held []Vec, m Mesh, cache *treeCache) Validation {
	stageInc(scValidate)
	v := Validation{}
	if len(m.Index) == 0 || len(scan.Index) == 0 {
		return v
	}
	mt := cache.get(m.Position, m.Index)
	st := cache.get(scan.Position, scan.Index)
	d := make([]float64, len(held))
	for i, p := range held {
		d[i] = mt.distance(p)
	}
	v.Held = stats(d)
	// With no explicit held-out samples, take deterministic source-center
	// probes instead of treating the complete validator as a reverse-only test.
	if len(held) == 0 {
		count := min(4096, len(st.t))
		forward := make([]float64, count)
		for i := 0; i < count; i++ {
			j := int((float64(i) + .5) * float64(len(st.t)) / float64(count))
			forward[i] = mt.distance(st.t[j].center)
		}
		v.Forward = stats(forward)
	} else {
		v.Forward = v.Held
	}
	d = make([]float64, len(mt.t))
	for i, t := range mt.t {
		d[i] = st.distance(t.center)
	}
	v.Reverse = stats(d)
	out := TopologyOf(m.Position, m.Index)
	ref := TopologyOf(scan.Position, scan.Index)
	v.ReferenceTopology = ref
	v.Boundary = out.Boundary
	v.NonManifold = out.NonManifold
	v.Degenerate = out.Degenerate
	v.Components = out.Components
	v.Euler = out.Euler
	v.DuplicateFaces = out.DuplicateFaces
	v.Pinched, v.Winding = ManifoldFans(m.Index, len(m.Position)/3)
	rf, rw := ManifoldFans(scan.Index, len(scan.Position)/3)
	v.Crossings = mt.crossings()
	topologyOK := ref.Components == out.Components && ref.Euler == out.Euler && out.NonManifold == 0 && out.Degenerate == 0 && out.DuplicateFaces == 0 && v.Pinched == 0 && v.Winding == 0 && rf == 0 && rw == 0 && ref.NonManifold == 0 && ref.Degenerate == 0 && ref.DuplicateFaces == 0 && v.Crossings == 0
	if ref.Boundary == 0 {
		topologyOK = topologyOK && out.Boundary == 0
	} else {
		topologyOK = topologyOK && out.Boundary > 0
	}
	v.Passed = topologyOK && v.Forward.N > 0 && v.Forward.P95 <= .5 && v.Reverse.P95 <= .5
	return v
}
func WriteSTL(w io.Writer, m Mesh) error {
	var header [80]byte
	copy(header[:], "Deshimator reconstructed curve field")
	if _, e := w.Write(header[:]); e != nil {
		return e
	}
	if e := binary.Write(w, binary.LittleEndian, uint32(m.Triangles)); e != nil {
		return e
	}
	for _, t := range triangleList(m.Position, m.Index) {
		n := unit(cross(sub(t.b, t.a), sub(t.c, t.a)))
		for _, p := range [4]Vec{n, t.a, t.b, t.c} {
			for _, v := range p {
				if e := binary.Write(w, binary.LittleEndian, float32(v)); e != nil {
					return e
				}
			}
		}
		if e := binary.Write(w, binary.LittleEndian, uint16(0)); e != nil {
			return e
		}
	}
	return nil
}

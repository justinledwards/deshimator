package solver

import (
	"slices"
	"sort"
)

type seamState struct {
	t         *tree
	pos       []float64
	star      [][]int
	orig      []float64
	near      float64
	areaFloor float64
	limit     float64
	changed   map[int]bool
	attempts  int
	component []int
	domains   []seamDomain
}

func newSeam(s Scan, limit float64) *seamState {
	t := makeTree(s.Position, s.Index)
	m := &seamState{
		t: t, pos: slices.Clone(s.Position), orig: s.Position, star: make([][]int, len(s.Position)/3),
		areaFloor: sourceAreaFloor(s.Position, s.Index), near: 1e-9 * norm(sub(t.root.box.Hi, t.root.box.Lo)), limit: limit, changed: map[int]bool{},
	}
	for i, f := range t.t {
		for _, v := range f.ids {
			m.star[v] = append(m.star[v], i)
		}
	}
	return m
}

func (m *seamState) point(i int) Vec { return Vec(m.pos[3*i : 3*i+3]) }
func (m *seamState) face(ids [3]int) tri {
	a, b, c := m.point(ids[0]), m.point(ids[1]), m.point(ids[2])
	t := tri{a: a, b: b, c: c, ids: ids, center: mul(add(add(a, b), c), 1./3)}
	for k := range 3 {
		t.box.Lo[k] = min(a[k], b[k], c[k])
		t.box.Hi[k] = max(a[k], b[k], c[k])
	}
	return t
}

func (m *seamState) across(a, b int) (int, int) {
	stageInc(scSeamAcrossCalls)
	for _, i := range m.star[b] {
		f := m.t.t[i]
		for k := range 3 {
			if f.ids[k] == b && f.ids[(k+1)%3] == a {
				return i, f.ids[(k+2)%3]
			}
		}
	}
	return -1, -1
}

func seamCross(f tri) Vec { return cross(sub(f.b, f.a), sub(f.c, f.a)) }
func seamBend(a, b tri) float64 {
	d := dot(unit(seamCross(a)), unit(seamCross(b)))
	return max(0., -d-0.4) * max(0., -d-0.4)
}

func (m *seamState) halo(pairs []FoldPair) []int {
	hits := map[int]bool{}
	out := []int{}
	for _, p := range pairs {
		for _, i := range []int{p.A, p.B} {
			for _, v := range m.t.t[i].ids {
				for _, j := range m.star[v] {
					if !hits[j] {
						hits[j] = true
						out = append(out, j)
					}
				}
			}
		}
	}
	sort.Ints(out)
	return out
}

// A crossed pair must be in the same local surface neighborhood.
// A short Euclidean distance alone is ambiguous on thin walls.
func (m *seamState) local(p FoldPair) bool {
	a, b := m.t.t[p.A], m.t.t[p.B]
	for _, v := range a.ids {
		for _, i := range m.star[v] {
			for _, u := range m.t.t[i].ids {
				if slices.Contains(b.ids[:], u) {
					return true
				}
			}
		}
	}
	return false
}

// Component labels are safe here only because pinched fans, boundaries,
// edge multiplicity and winding were checked before the search.
type seamDomain struct {
	box   Box
	limit float64
}

func (m *seamState) domain(v int) seamDomain {
	if m.component == nil {
		return seamDomain{m.t.root.box, m.limit}
	}
	return m.domains[m.component[v]-1]
}

func (m *seamState) isolate(s Scan, count int, prepass float64) bool {
	m.component = make([]int, len(m.star))
	seen := make([]bool, len(m.t.t))
	for start := range m.star {
		if m.component[start] != 0 {
			continue
		}
		id := len(m.domains) + 1
		m.component[start] = id
		vertices := []int{start}
		part := Scan{Position: s.Position}
		for i := 0; i < len(vertices); i++ {
			for _, j := range m.star[vertices[i]] {
				if seen[j] {
					continue
				}
				seen[j] = true
				for _, v := range m.t.t[j].ids {
					part.Index = append(part.Index, v)
					if m.component[v] == 0 {
						m.component[v] = id
						vertices = append(vertices, v)
					}
				}
			}
		}
		lo, hi, ok := referencedBounds(part.Position, part.Index)
		limit := min(m.limit, seamFraction*IntrinsicExtent(part)-prepass)
		if !ok || limit <= 0 {
			return false
		}
		m.domains = append(m.domains, seamDomain{Box{lo, hi}, limit})
	}
	return len(m.domains) == count
}

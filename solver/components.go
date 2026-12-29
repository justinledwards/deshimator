package solver

import "sort"

// SplitConnectedScans partitions a welded indexed scan into vertex-connected
// components. It does not split intersecting or touching solids, and it does
// not repair input geometry. Stable ordering makes subsequent recipes replayable.
func SplitConnectedScans(s Scan) []Scan {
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

// Package connectivity partitions original triangle records by exact shared
// edges. Vertex-only contacts do not join parts. Ambiguous edge contacts are
// kept together for diagnosis and never imply an instruction to fuse.
package connectivity

import "sort"

type Edge [2]int
type Incidence struct {
	Groups [][]int
	Edges  map[Edge][]int
}

func Pair(a, b int) Edge { return Edge{min(a, b), max(a, b)} }
func Analyze(idx []int) Incidence {
	n := len(idx) / 3
	parent := make([]int, n)
	for i := range parent {
		parent[i] = i
	}
	root := func(i int) int {
		for i != parent[i] {
			parent[i] = parent[parent[i]]
			i = parent[i]
		}
		return i
	}
	edges := make(map[Edge][]int, 3*n/2)
	for i := range parent {
		tri := idx[3*i : 3*i+3]
		for j, a := range tri {
			b := tri[(j+1)%3]
			if a == b {
				continue
			}
			k := Pair(a, b)
			if ids := edges[k]; len(ids) > 0 {
				parent[root(i)] = root(ids[0])
			}
			edges[k] = append(edges[k], i)
		}
	}
	groups := map[int][]int{}
	for i := range parent {
		j := root(i)
		groups[j] = append(groups[j], i)
	}
	var g [][]int
	for _, v := range groups {
		g = append(g, v)
	}
	sort.Slice(g, func(i, j int) bool {
		if len(g[i]) != len(g[j]) {
			return len(g[i]) > len(g[j])
		}
		return g[i][0] < g[j][0]
	})
	return Incidence{g, edges}
}

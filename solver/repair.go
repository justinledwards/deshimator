package solver

import (
	"sort"
)

type RepairConfig struct {
	Enabled                     bool
	MaxPerimeter, TinyComponent float64
}

// CleanMeasurement removes exact duplicate and degenerate triangles but never
// changes coordinates or fills input holes. Original remains a reference.
func CleanMeasurement(s Scan) Scan {
	q := s
	q.Index = make([]int, 0, len(s.Index))
	seen := map[[3]int]bool{}
	for i := 0; i < len(s.Index); i += 3 {
		a, b, c := s.Index[i], s.Index[i+1], s.Index[i+2]
		p, v, w := Vec(s.Position[3*a:3*a+3]), Vec(s.Position[3*b:3*b+3]), Vec(s.Position[3*c:3*c+3])
		if cross(sub(v, p), sub(w, p)) == (Vec{}) && sourceCollinear(p, v, w) {
			continue
		}
		k := [3]int{a, b, c}
		sort.Ints(k[:])
		if seen[k] {
			continue
		}
		seen[k] = true
		q.Index = append(q.Index, a, b, c)
	}
	return q
}

// BoundedRepair is opt-in and source-independent. The candidate may be rejected
// as a whole if it introduces a crossing, degenerate face, or worsens topology.
func BoundedRepair(m Mesh, c RepairConfig) Mesh {
	if !c.Enabled || m.Triangles == 0 {
		return m
	}
	if c.MaxPerimeter <= 0 {
		c.MaxPerimeter = 6
	}
	orig := TopologyOf(m.Position, m.Index)
	if orig.Boundary == 0 && orig.NonManifold == 0 && orig.Degenerate == 0 && orig.DuplicateFaces == 0 && (orig.Components <= 1 || c.TinyComponent <= 0) {
		return m
	}
	areaFloor := sourceAreaFloor(m.Position, m.Index)
	s := CleanMeasurement(Scan{Position: m.Position, Index: m.Index})
	P := make([]Vec, len(s.Position)/3)
	for i := range P {
		P[i] = Vec(s.Position[3*i : 3*i+3])
	}
	F := make([][3]int, len(s.Index)/3)
	for i := range F {
		F[i] = [3]int(s.Index[i*3 : i*3+3])
	}
	// Bounded tiny connected components. Never delete a meaningful component;
	// option off by default, and smallest parts still need source validation.
	if c.TinyComponent > 0 {
		par := make([]int, len(P))
		for i := range par {
			par[i] = i
		}
		root := func(i int) int {
			for par[i] != i {
				par[i] = par[par[i]]
				i = par[i]
			}
			return i
		}
		for _, f := range F {
			par[root(f[1])] = root(f[0])
			par[root(f[2])] = root(f[0])
		}
		groups := map[int][]int{}
		for i, f := range F {
			q := root(f[0])
			groups[q] = append(groups[q], i)
		}
		drop := map[int]bool{}
		largest := -1
		for k, g := range groups {
			if largest < 0 || len(g) > len(groups[largest]) || (len(g) == len(groups[largest]) && k < largest) {
				largest = k
			}
		}
		for k, g := range groups {
			if k == largest || len(g) > 48 {
				continue
			}
			lo, hi := P[F[g[0]][0]], P[F[g[0]][0]]
			for _, i := range g {
				for _, j := range F[i] {
					for k, x := range P[j] {
						lo[k] = min(lo[k], x)
						hi[k] = max(hi[k], x)
					}
				}
			}
			span := max(hi[0]-lo[0], hi[1]-lo[1], hi[2]-lo[2])
			if span <= c.TinyComponent {
				for _, i := range g {
					drop[i] = true
				}
			}
		}
		kept := F[:0]
		for i, f := range F {
			if !drop[i] {
				kept = append(kept, f)
			}
		}
		F = kept
	}
	// Remove surplus incidences only where two opposite-oriented faces can
	// be identified. The full repaired candidate is checked below.
	incidents := map[edgeKey][]int{}
	for i, f := range F {
		for j, a := range f {
			b := f[(j+1)%3]
			k := edge(a, b)
			incidents[k] = append(incidents[k], i)
		}
	}
	keys := make([]edgeKey, 0, len(incidents))
	for k := range incidents {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool {
		a, b := keys[i], keys[j]
		if a[0] != b[0] {
			return a[0] < b[0]
		}
		return a[1] < b[1]
	})
	removed := map[int]bool{}
	orient := func(f [3]int, k edgeKey) int {
		for j, a := range f {
			b := f[(j+1)%3]
			if a == k[0] && b == k[1] {
				return 1
			}
			if a == k[1] && b == k[0] {
				return -1
			}
		}
		return 0
	}
	area := func(f [3]int) float64 { return norm(cross(sub(P[f[1]], P[f[0]]), sub(P[f[2]], P[f[0]]))) }
	for _, k := range keys {
		var active []int
		for _, i := range incidents[k] {
			if !removed[i] {
				active = append(active, i)
			}
		}
		if len(active) <= 2 {
			continue
		}
		a, b := -1, -1
		best := -1.
		for i, x := range active {
			for _, y := range active[i+1:] {
				if orient(F[x], k) == orient(F[y], k) {
					continue
				}
				score := area(F[x]) + area(F[y])
				if score > best {
					a, b, best = x, y, score
				}
			}
		}
		if a < 0 {
			continue
		}
		for _, i := range active {
			if i != a && i != b {
				removed[i] = true
			}
		}
	}
	kept := F[:0]
	for i, f := range F {
		if !removed[i] {
			kept = append(kept, f)
		}
	}
	F = kept
	// Directed boundary edges follow the existing face winding. A new center
	// per loop avoids reusing existing triangulation diagonals.
	type directed struct{ a, b int }
	inc := map[edgeKey]int{}
	direction := map[edgeKey]directed{}
	for _, f := range F {
		for j, a := range f {
			b := f[(j+1)%3]
			k := edge(a, b)
			inc[k]++
			direction[k] = directed{a, b}
		}
	}
	outgoing, incoming := map[int][]int{}, map[int]int{}
	for k, n := range inc {
		if n == 1 {
			d := direction[k]
			outgoing[d.a] = append(outgoing[d.a], d.b)
			incoming[d.b]++
		}
	}
	vertices := make([]int, 0, len(outgoing))
	for a := range outgoing {
		vertices = append(vertices, a)
	}
	sort.Ints(vertices)
	visited := map[int]bool{}
	for _, a := range vertices {
		if visited[a] || len(outgoing[a]) != 1 || incoming[a] != 1 {
			continue
		}
		path := []int{}
		u := a
		perimeter := 0.
		good := true
		seen := map[int]bool{}
		for {
			if seen[u] {
				if u != a {
					good = false
				}
				break
			}
			seen[u] = true
			visited[u] = true
			path = append(path, u)
			if len(outgoing[u]) != 1 || incoming[u] != 1 || len(path) > 64 {
				good = false
				break
			}
			v := outgoing[u][0]
			perimeter += norm(sub(P[u], P[v]))
			u = v
		}
		if !good || len(path) < 3 || perimeter > c.MaxPerimeter {
			continue
		}
		var center Vec
		for _, i := range path {
			center = add(center, mul(P[i], 1/float64(len(path))))
		}
		valid := true
		for j, i := range path {
			v := path[(j+1)%len(path)]
			if smallArea(cross(sub(P[i], center), sub(P[v], center)), areaFloor) {
				valid = false
				break
			}
		}
		if !valid {
			continue
		}
		k := len(P)
		P = append(P, center)
		for j, i := range path {
			v := path[(j+1)%len(path)]
			F = append(F, [3]int{v, i, k})
		}
	}
	candidate := compact(P, F)
	t := TopologyOf(candidate.Position, candidate.Index)
	if t.Boundary+t.NonManifold+t.Degenerate+t.DuplicateFaces >= orig.Boundary+orig.NonManifold+orig.Degenerate+orig.DuplicateFaces && t.Components >= orig.Components {
		return m
	}
	if t.Degenerate > 0 || t.DuplicateFaces > 0 || t.NonManifold > orig.NonManifold || t.Components > orig.Components {
		return m
	}
	if makeTree(candidate.Position, candidate.Index).crossings() > makeTree(m.Position, m.Index).crossings() {
		return m
	}
	candidate.Samples = m.Samples
	candidate.Grid = m.Grid
	candidate.Collapsed = m.Collapsed
	candidate.PlanarCollapsed = m.PlanarCollapsed
	candidate.RollingSlabs = m.RollingSlabs
	candidate.LatticeBytes = m.LatticeBytes
	candidate.ArtifactFacesRemoved = m.ArtifactFacesRemoved
	return candidate
}

package solver

import (
	"math"
	"sort"
)

type FeatureStraightPath struct {
	Points []Vec
	Length float64
}
type featureCrease struct {
	faces int
	n     Vec
	angle float64
}

// Detect true source-mesh crease chains independently of slice orientation.
// No reference regions or trained classifier are consulted.
func straightFeaturePaths(m triMesh) []FeatureStraightPath {
	return traceStraightGraph(m, featureCreaseGraph(m))
}

func featureCreaseGraph(m triMesh) map[int][]int {
	edges := map[[2]int]featureCrease{}
	for _, f := range m.f {
		n := cross(sub(m.p[f[1]], m.p[f[0]]), sub(m.p[f[2]], m.p[f[0]]))
		if norm(n) < 1e-10 {
			continue
		}
		n = unit(n)
		for i, a := range f {
			b := f[(i+1)%3]
			k := [2]int{min(a, b), max(a, b)}
			e := edges[k]
			e.faces++
			if e.faces == 1 {
				e.n = n
			} else if e.faces == 2 {
				e.angle = math.Acos(max(-1, min(1, dot(e.n, n))))
			}
			edges[k] = e
		}
	}
	adj := map[int][]int{}
	for k, e := range edges {
		if e.faces == 2 && e.angle >= 25*math.Pi/180 {
			a, b := k[0], k[1]
			adj[a] = append(adj[a], b)
			adj[b] = append(adj[b], a)
		}
	}
	return adj
}
func traceStraightGraph(m triMesh, adj map[int][]int) []FeatureStraightPath {
	return traceStraightGraphWithSeen(m, adj, map[[2]int]bool{})
}
func traceStraightGraphWithSeen(m triMesh, adj map[int][]int, seen map[[2]int]bool) []FeatureStraightPath {
	nodes := make([]int, 0, len(adj))
	for a := range adj {
		nodes = append(nodes, a)
		sort.Ints(adj[a])
	}
	sort.Ints(nodes)
	// On degree-two vertices continue when direction is coherent; split at corners and junctions.
	continuation := func(a, b int) int {
		x := adj[b]
		if len(x) != 2 {
			return -1
		}
		c := x[0]
		if c == a {
			c = x[1]
		}
		if dot(unit(sub(m.p[b], m.p[a])), unit(sub(m.p[c], m.p[b]))) < math.Cos(8*math.Pi/180) {
			return -1
		}
		return c
	}
	var out []FeatureStraightPath
	trace := func(a, b int) {
		p := []Vec{m.p[a]}
		length := 0.
		for {
			k := [2]int{min(a, b), max(a, b)}
			if seen[k] {
				break
			}
			seen[k] = true
			length += norm(sub(m.p[b], m.p[a]))
			p = append(p, m.p[b])
			c := continuation(a, b)
			if c < 0 {
				break
			}
			a, b = b, c
		}
		if length >= 1.5 && norm(sub(p[0], p[len(p)-1])) >= .988*length {
			out = append(out, FeatureStraightPath{p, length})
		}
	}
	// Start at actual endpoints / sharp changes so long chains aren't split by arbitrary vertex ordering.
	for _, a := range nodes {
		for _, b := range adj[a] {
			if continuation(b, a) < 0 {
				trace(a, b)
			}
		}
	}
	for _, a := range nodes {
		for _, b := range adj[a] {
			trace(a, b)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Length > out[j].Length })
	return out
}
func straightFeatureSeeds(paths []FeatureStraightPath, n int) []FeatureSeed {
	if len(paths) == 0 || n <= 0 {
		return nil
	}
	total := 0.
	for _, p := range paths {
		total += p.Length
	}
	var out []FeatureSeed
	i, j := 0, 0
	cum := 0.
	local := 0.
	for k := 0; k < n; k++ {
		t := (float64(k) + .5) * total / float64(n)
		for i+1 < len(paths) && t >= cum+paths[i].Length {
			cum += paths[i].Length
			i++
			j = 0
			local = 0
		}
		p := paths[i]
		s := t - cum
		for j+2 < len(p.Points) && s > local+norm(sub(p.Points[j+1], p.Points[j])) {
			local += norm(sub(p.Points[j+1], p.Points[j]))
			j++
		}
		a, b := p.Points[j], p.Points[j+1]
		l := norm(sub(b, a))
		f := max(0, min(1, (s-local)/max(l, 1e-12)))
		out = append(out, FeatureSeed{add(a, mul(sub(b, a), f)), p.Length})
	}
	return out
}
func combineFeatureStudy(r *FeatureSearchResult, paths, planes []FeatureStraightPath, step float64, budget int) {
	cell := step * 1.5
	key := func(p Vec) [3]int {
		return [3]int{int(math.Floor(p[0] / cell)), int(math.Floor(p[1] / cell)), int(math.Floor(p[2] / cell))}
	}
	// Uniformly select from each already score-filtered spatially ordered pool.
	pick := func(x []FeatureSeed, n int) []FeatureSeed {
		n = min(n, len(x))
		res := make([]FeatureSeed, 0, n)
		for i := 0; i < n; i++ {
			res = append(res, x[(2*i+1)*len(x)/(2*n)])
		}
		return res
	}
	mix := func(streams [][]FeatureSeed, quotas []int) []FeatureSeed {
		used := map[[3]int]bool{}
		out := make([]FeatureSeed, 0, budget)
		take := func(s FeatureSeed) {
			k := key(s.P)
			if !used[k] && len(out) < budget {
				out = append(out, s)
				used[k] = true
			}
		}
		for i, x := range streams {
			for _, s := range pick(x, quotas[i]) {
				take(s)
			}
		}
		// Fill duplicates/empty input streams without exceeding same total budget.
		for _, x := range streams {
			for _, s := range x {
				take(s)
			}
		}
		return out
	}
	var parts [][]FeatureSeed
	for _, name := range []string{"radius-1-morton", "radius-2-morton", "radius-4-morton", "radius-8-morton"} {
		parts = append(parts, r.Seeds[name])
	}
	r.Seeds["balanced-morton"] = mix(parts, []int{budget / 4, budget / 4, budget / 4, budget - budget/4*3})
	r.StraightPaths = paths
	r.PlanePaths = planes
	for _, quota := range []int{budget / 8, budget / 4, budget / 2} {
		tag := map[int]string{budget / 8: "12", budget / 4: "25", budget / 2: "50"}[quota]
		edge := straightFeatureSeeds(paths, quota)
		for _, method := range []string{"dyadic-ranked", "balanced-morton", "normalized-half-morton", "linear-morton"} {
			base := r.Seeds[method]
			r.Seeds[method+"+straight-"+tag] = mix([][]FeatureSeed{edge, base}, []int{quota, budget - quota})
			border := straightFeatureSeeds(planes, quota)
			r.Seeds[method+"+plane-"+tag] = mix([][]FeatureSeed{border, base}, []int{quota, budget - quota})
			mixedEdge := straightFeatureSeeds(paths, quota/2)
			mixedPlane := straightFeatureSeeds(planes, quota-quota/2)
			r.Seeds[method+"+both-"+tag] = mix([][]FeatureSeed{mixedEdge, mixedPlane, base}, []int{quota / 2, quota - quota/2, budget - quota})

		}
	}
}

// Area-led, connectivity-constrained planar patch extraction. Each region
// uses a fixed seed plane, preventing gradual drift around a fillet.
// Border paths include smooth transitions, not only hard dihedral creases.
func planarBorderPaths(m triMesh) []FeatureStraightPath {
	type faceData struct {
		n    Vec
		area float64
		adj  []int
	}
	type edgeFaces struct{ a, b, count int }
	fdata := make([]faceData, len(m.f))
	edges := map[[2]int]edgeFaces{}
	order := make([]int, 0, len(m.f))
	for i, f := range m.f {
		n := cross(sub(m.p[f[1]], m.p[f[0]]), sub(m.p[f[2]], m.p[f[0]]))
		a := norm(n) * .5
		if a < 1e-10 {
			continue
		}
		fdata[i].n = unit(n)
		fdata[i].area = a
		order = append(order, i)
		for j, v := range f {
			w := f[(j+1)%3]
			k := [2]int{min(v, w), max(v, w)}
			e := edges[k]
			e.count++
			if e.count == 1 {
				e.a = i
			} else if e.count == 2 {
				e.b = i
			}
			edges[k] = e
		}
	}
	for _, e := range edges {
		if e.count == 2 {
			fdata[e.a].adj = append(fdata[e.a].adj, e.b)
			fdata[e.b].adj = append(fdata[e.b].adj, e.a)
		}
	}
	sort.SliceStable(order, func(i, j int) bool { return fdata[order[i]].area > fdata[order[j]].area })
	ids := make([]int, len(m.f))
	for i := range ids {
		ids[i] = -1
	}
	var areas []float64
	for _, i := range order {
		if ids[i] >= 0 {
			continue
		}
		id := len(areas)
		ids[i] = id
		area := 0.
		n := fdata[i].n
		d := dot(n, m.p[m.f[i][0]])
		queue := []int{i}
		for k := 0; k < len(queue); k++ {
			a := queue[k]
			area += fdata[a].area
			for _, b := range fdata[a].adj {
				if ids[b] >= 0 || dot(fdata[b].n, n) < math.Cos(1*math.Pi/180) {
					continue
				}
				f := m.f[b]
				if math.Abs(dot(n, m.p[f[0]])-d) > .025 || math.Abs(dot(n, m.p[f[1]])-d) > .025 || math.Abs(dot(n, m.p[f[2]])-d) > .025 {
					continue
				}
				ids[b] = id
				queue = append(queue, b)
			}
		}
		areas = append(areas, area)
	}
	adj := map[int][]int{}
	for k, e := range edges {
		if e.count != 2 {
			continue
		}
		a, b := ids[e.a], ids[e.b]
		if a < 0 || b < 0 || a == b || max(areas[a], areas[b]) < 5 {
			continue
		}
		v, w := k[0], k[1]
		adj[v] = append(adj[v], w)
		adj[w] = append(adj[w], v)
	}
	return traceStraightGraph(m, adj)
}

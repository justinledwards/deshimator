package solver

import (
	"container/heap"
	"fmt"
	"math"
	"sort"
	"time"
)

type routeEdge struct {
	to           int
	length, cost float64
	strong       bool
}
type routeGraph struct {
	p                 []Vec
	adj               [][]routeEdge
	comp, featureComp []int
	strong            []bool
	landmarks         [][]float64
	chainID           []int
	chainPrefix       []float64
	chains            []routeChain
}
type routePair struct {
	a, b   int
	budget float64
}
type routeNode struct {
	vertex    int
	dist, key float64
}
type routeHeap []routeNode

func (h routeHeap) Len() int { return len(h) }
func (h routeHeap) Less(i, j int) bool {
	if h[i].key != h[j].key {
		return h[i].key < h[j].key
	}
	return h[i].vertex < h[j].vertex
}
func (h routeHeap) Swap(i, j int) { h[i], h[j] = h[j], h[i] }
func (h *routeHeap) Push(x any)   { *h = append(*h, x.(routeNode)) }
func (h *routeHeap) Pop() any     { v := (*h)[len(*h)-1]; *h = (*h)[:len(*h)-1]; return v }

type routeWorkspace struct {
	dist  []float64
	stamp []uint32
	epoch uint32
	h     routeHeap
}

func newRouteWorkspace(n int) *routeWorkspace {
	return &routeWorkspace{dist: make([]float64, n), stamp: make([]uint32, n)}
}
func (w *routeWorkspace) get(i int) float64 {
	if w.stamp[i] != w.epoch {
		return math.Inf(1)
	}
	return w.dist[i]
}
func (w *routeWorkspace) set(i int, d float64) { w.stamp[i] = w.epoch; w.dist[i] = d }
func (g *routeGraph) lower(a, b int) float64 {
	h := norm(sub(g.p[a], g.p[b]))
	for _, ds := range g.landmarks {
		if finite(ds[a]) && finite(ds[b]) {
			h = max(h, math.Abs(ds[a]-ds[b]))
		}
	}
	// Floating point margin retains a conservative lower bound.
	return max(0, h-1e-9*max(1, h))
}
func (g *routeGraph) search(w *routeWorkspace, a, b int, budget float64, strong, useHeuristic, baseMetric bool) (float64, int) {
	w.epoch++
	w.h = w.h[:0]
	w.set(a, 0)
	heuristic := func(v int) float64 {
		if b >= 0 && useHeuristic {
			return g.lower(v, b)
		}
		return 0
	}
	heap.Push(&w.h, routeNode{a, 0, heuristic(a)})
	pops := 0
	for len(w.h) > 0 {
		v := heap.Pop(&w.h).(routeNode)
		if v.dist != w.get(v.vertex) {
			continue
		}
		if v.key > budget {
			return math.Inf(1), pops
		}
		pops++
		if v.vertex == b {
			return v.dist, pops
		}
		for _, e := range g.adj[v.vertex] {
			if strong && !e.strong {
				continue
			}
			cost := e.cost
			if baseMetric {
				cost = e.length
			}
			d := v.dist + cost
			if d >= w.get(e.to) {
				continue
			}
			key := d + heuristic(e.to)
			if key > budget {
				continue
			}
			w.set(e.to, d)
			heap.Push(&w.h, routeNode{e.to, d, key})
		}
	}
	return math.Inf(1), pops
}
func routeRoot(p []int, k int) int {
	for p[k] != k {
		p[k] = p[p[k]]
		k = p[k]
	}
	return k
}
func routeJoin(p []int, i, j int) {
	a, b := routeRoot(p, i), routeRoot(p, j)
	if a != b {
		p[max(a, b)] = min(a, b)
	}
}
func buildRouteGraph(s Scan) routeGraph {
	n := len(s.Position) / 3
	g := routeGraph{p: make([]Vec, n), adj: make([][]routeEdge, n), comp: make([]int, n), featureComp: make([]int, n), strong: make([]bool, n)}
	for i := range n {
		g.p[i] = Vec(s.Position[3*i : 3*i+3])
		g.comp[i] = i
		g.featureComp[i] = i
	}
	type faceData struct {
		n      Vec
		count  int
		minDot float64
	}
	es := map[edgeKey]faceData{}
	for i := 0; i < len(s.Index); i += 3 {
		a, b, c := s.Index[i], s.Index[i+1], s.Index[i+2]
		normal := unit(cross(sub(g.p[b], g.p[a]), sub(g.p[c], g.p[a])))
		for _, e := range []edgeKey{edge(a, b), edge(b, c), edge(c, a)} {
			v := es[e]
			if v.count == 0 {
				v.n = normal
				v.minDot = 1
			} else {
				v.minDot = min(v.minDot, dot(normal, v.n))
			}
			v.count++
			es[e] = v
		}
	}
	for k, v := range es {
		a, b := k[0], k[1]
		l := norm(sub(g.p[a], g.p[b]))
		if l <= 0 {
			continue
		}
		score := max(0, min(1, (1-v.minDot)/.25))
		if v.count == 1 {
			score = 1
		}
		strong := v.count == 1 || v.minDot < math.Cos(20*math.Pi/180)
		cost := l * (1 + 2*(1-score))
		g.adj[a] = append(g.adj[a], routeEdge{b, l, cost, strong})
		g.adj[b] = append(g.adj[b], routeEdge{a, l, cost, strong})
		routeJoin(g.comp, a, b)
		if strong {
			g.strong[a] = true
			g.strong[b] = true
			routeJoin(g.featureComp, a, b)
		}
	}
	for i := range n {
		g.comp[i] = routeRoot(g.comp, i)
		g.featureComp[i] = routeRoot(g.featureComp, i)
		sort.Slice(g.adj[i], func(a, b int) bool { return g.adj[i][a].to < g.adj[i][b].to })
	}
	return g
}

// Base-metric shortest distances are reusable admissible lower bounds
// for every cost metric that only adds nonnegative penalties to length.
func (g *routeGraph) buildLandmarks(k int) {
	if len(g.p) == 0 {
		return
	}
	sizes := map[int]int{}
	largest := 0
	root := 0
	for _, c := range g.comp {
		sizes[c]++
		if sizes[c] > largest {
			largest = sizes[c]
			root = c
		}
	}
	w := newRouteWorkspace(len(g.p))
	chosen := make([]bool, len(g.p))
	next := root
	for range k {
		if chosen[next] {
			break
		}
		chosen[next] = true
		g.search(w, next, -1, math.Inf(1), false, false, true)
		d := make([]float64, len(g.p))
		for i := range d {
			d[i] = w.get(i)
		}
		g.landmarks = append(g.landmarks, d)
		maxDist := -1.
		for i := range g.p {
			if g.comp[i] != root || chosen[i] {
				continue
			}
			h := math.Inf(1)
			for _, ds := range g.landmarks {
				h = min(h, ds[i])
			}
			if finite(h) && h > maxDist {
				maxDist = h
				next = i
			}
		}
		if maxDist < 0 {
			break
		}
	}
}

type routeChain struct {
	total float64
	cycle bool
}

// Contract non-branching strong-feature components to a prefix-length index.
// Exact subgraph lengths on a chain/cycle in O(1); a failure is only a
// failure of that restricted route, and never rules out a weak-edge shortcut.
func (g *routeGraph) buildChains() (int, int) {
	n := len(g.p)
	g.chainID = make([]int, n)
	g.chainPrefix = make([]float64, n)
	for i := range g.chainID {
		g.chainID[i] = -1
	}
	vertices := map[int][]int{}
	for i, k := range g.strong {
		if k {
			vertices[g.featureComp[i]] = append(vertices[g.featureComp[i]], i)
		}
	}
	roots := make([]int, 0, len(vertices))
	for k := range vertices {
		roots = append(roots, k)
	}
	sort.Ints(roots)
	covered := 0
	for _, k := range roots {
		vs := vertices[k]
		start := vs[0]
		ends := 0
		ok := true
		for _, v := range vs {
			degree := 0
			for _, e := range g.adj[v] {
				if e.strong {
					degree++
				}
			}
			if degree == 1 {
				if ends == 0 {
					start = v
				}
				ends++
			} else if degree != 2 {
				ok = false
				break
			}
		}
		if !ok || (ends != 0 && ends != 2) {
			continue
		}
		id := len(g.chains)
		prev, at := -1, start
		prefix := 0.
		seen := 0
		for {
			g.chainID[at] = id
			g.chainPrefix[at] = prefix
			seen++
			next := -1
			cost := 0.
			for _, e := range g.adj[at] {
				if e.strong && e.to != prev {
					next = e.to
					cost = e.cost
					break
				}
			}
			if next < 0 {
				break
			}
			prefix += cost
			if next == start {
				break
			}
			if seen >= len(vs) || g.chainID[next] >= 0 {
				ok = false
				break
			}
			prev, at = at, next
		}
		if !ok || seen != len(vs) {
			for _, v := range vs {
				g.chainID[v] = -1
			}
			continue
		}
		g.chains = append(g.chains, routeChain{prefix, ends == 0})
		covered += seen
	}
	return len(g.chains), covered
}
func (g *routeGraph) chainDistance(a, b int) (float64, bool) {
	if len(g.chainID) == 0 || g.chainID[a] < 0 || g.chainID[a] != g.chainID[b] {
		return 0, false
	}
	c := g.chains[g.chainID[a]]
	d := math.Abs(g.chainPrefix[a] - g.chainPrefix[b])
	if c.cycle {
		d = min(d, c.total-d)
	}
	return max(0, d), true
}
func (g *routeGraph) pairs(count int) []routePair {
	seeds := []int{}
	for i, v := range g.strong {
		if v {
			seeds = append(seeds, i)
		}
	}
	if len(seeds) < 2 {
		for i := range g.p {
			seeds = append(seeds, i)
		}
	}
	if len(seeds) < 2 {
		return nil
	}
	// Deterministic mixed local and longer query pairs, no ground-truth tuning.
	var pairs []routePair
	for k := 0; k < count; k++ {
		a := seeds[(k*7919+13)%len(seeds)]
		b := -1
		if k%4 != 0 {
			best := math.Inf(1)
			for z := 0; z < 32; z++ {
				i := seeds[(k*104729+z*1543+37)%len(seeds)]
				if i == a {
					continue
				}
				l := norm(sub(g.p[a], g.p[i]))
				if l < best {
					best = l
					b = i
				}
			}
		} else {
			b = seeds[(k*3571+59)%len(seeds)]
		}
		if b < 0 || b == a {
			continue
		}
		chord := norm(sub(g.p[a], g.p[b]))
		if chord <= 1e-8 {
			continue
		}
		budget := 2.0 * chord
		if k%3 == 0 {
			budget = 1.35 * chord
		}
		pairs = append(pairs, routePair{a, b, budget})
	}
	return pairs
}

type RouteDecisionReport struct {
	Vertices, Triangles, Components, StrongVertices, StrongComponents, Landmarks, Queries, Feasible, Mismatches int
	Supported                                                                                                   bool
	RejectionReason                                                                                             string
	Chains, ChainVertices, ChainAccepted, ChainFallback                                                         int
	ChainMS                                                                                                     float64
	ComponentRejected, LowerBoundRejected, StrongAccepted, BoundedAccepted, BoundedRejected                     int
	BaselinePopped, BranchPopped                                                                                int64
	InputCheckMS, GraphMS, LandmarkMS, BaselineMS, BranchMS                                                     float64
	BaselineMedianUS, BranchMedianUS, BaselineP95US, BranchP95US                                                float64
}

// FeatureRouteDecision: compare full exact Dijkstra against a branch that
// rejects impossible connections, tries the sparse strong-feature graph,
// and only then searches a bounded full graph with reusable lower bounds.
// Success means an actual path satisfies the specified cost budget; it is
// not a guarantee of a physically intended feature.
func FeatureRouteDecision(s Scan, queryCount, landmarks int) (RouteDecisionReport, error) {
	return FeatureRouteDecisionWithChains(s, queryCount, landmarks, false)
}
func FeatureRouteDecisionWithChains(s Scan, queryCount, landmarks int, chains bool) (RouteDecisionReport, error) {
	if queryCount < 4 || queryCount > 256 || landmarks < 0 || landmarks > 8 {
		return RouteDecisionReport{}, fmt.Errorf("query limits")
	}
	inputStart := time.Now()
	s, _, e := Normalize(s)
	if e != nil {
		return RouteDecisionReport{}, e
	}
	top := TopologyOf(s.Position, s.Index)
	fans, winding := ManifoldFans(s.Index, len(s.Position)/3)
	r := RouteDecisionReport{Vertices: len(s.Position) / 3, Triangles: len(s.Index) / 3, InputCheckMS: float64(time.Since(inputStart)) / 1e6}
	if top.NonManifold != 0 || top.Degenerate != 0 || top.DuplicateFaces != 0 || fans != 0 || winding != 0 {
		r.RejectionReason = "nonmanifold_or_ambiguous_vertex_graph"
		return r, nil
	}
	r.Supported = true
	start := time.Now()
	g := buildRouteGraph(s)
	roots, features := map[int]bool{}, map[int]bool{}
	for i, c := range g.comp {
		roots[c] = true
		if g.strong[i] {
			r.StrongVertices++
			features[g.featureComp[i]] = true
		}
	}
	r.Components, r.StrongComponents = len(roots), len(features)
	r.GraphMS = float64(time.Since(start)) / 1e6
	start = time.Now()
	g.buildLandmarks(landmarks)
	r.Landmarks = len(g.landmarks)
	r.LandmarkMS = float64(time.Since(start)) / 1e6
	if chains {
		start = time.Now()
		r.Chains, r.ChainVertices = g.buildChains()
		r.ChainMS = float64(time.Since(start)) / 1e6
	}
	work := newRouteWorkspace(len(g.p))
	var baseTimes, branchTimes []float64
	for _, p := range g.pairs(queryCount) {
		r.Queries++
		start := time.Now()
		d, pops := g.search(work, p.a, p.b, math.Inf(1), false, false, false)
		elapsed := float64(time.Since(start)) / 1e6
		r.BaselineMS += elapsed
		baseTimes = append(baseTimes, elapsed*1000)
		r.BaselinePopped += int64(pops)
		truth := d <= p.budget
		if truth {
			r.Feasible++
		}
		start = time.Now()
		found := false
		if g.comp[p.a] != g.comp[p.b] {
			r.ComponentRejected++
		} else if g.lower(p.a, p.b) > p.budget {
			r.LowerBoundRejected++
		} else {
			if q, ok := g.chainDistance(p.a, p.b); ok && math.Abs(q-p.budget) > 1e-9*max(1, p.budget) {
				if q <= p.budget {
					found = true
					r.ChainAccepted++
				} else {
					r.ChainFallback++
				}
			} else if g.strong[p.a] && g.strong[p.b] && g.featureComp[p.a] == g.featureComp[p.b] {
				q, n := g.search(work, p.a, p.b, p.budget, true, true, false)
				r.BranchPopped += int64(n)
				if q <= p.budget {
					found = true
					r.StrongAccepted++
				}
			}
			if !found {
				q, n := g.search(work, p.a, p.b, p.budget, false, true, false)
				r.BranchPopped += int64(n)
				found = q <= p.budget
				if found {
					r.BoundedAccepted++
				} else {
					r.BoundedRejected++
				}
			}
		}
		elapsed = float64(time.Since(start)) / 1e6
		r.BranchMS += elapsed
		branchTimes = append(branchTimes, elapsed*1000)
		if truth != found {
			r.Mismatches++
		}
	}
	sort.Float64s(baseTimes)
	sort.Float64s(branchTimes)
	if len(baseTimes) > 0 {
		i := len(baseTimes) / 2
		j := int(.95 * float64(len(baseTimes)-1))
		r.BaselineMedianUS = baseTimes[i]
		r.BranchMedianUS = branchTimes[i]
		r.BaselineP95US = baseTimes[j]
		r.BranchP95US = branchTimes[j]
	}
	return r, nil
}

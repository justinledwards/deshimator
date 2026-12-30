package solver

import (
	"fmt"
	"math"
	"sort"
	"time"
)

type probeCoord [3]int
type probeHit struct {
	t    float64
	face int
}
type probeLine struct {
	hits []probeHit
	odd  bool
}
type probeGraph struct {
	edges  map[edgeKey][]int
	parent []int
}
type ProbeCoverage struct{ HalfStep, OneStep, OneAndHalfStep float64 }
type ProbePathReport struct {
	Name                                                                                      string
	Segments                                                                                  int
	AxisSegments                                                                              [3]int
	UsedRays, OddRays                                                                         int
	Intersections, MultiHitSegments, EvenMultiHitSegments                                     int
	MinHitGap                                                                                 float64
	SampleCoverage, HighCurvatureCoverage                                                     ProbeCoverage
	SourceEdgeComponentsTouched, SampledFaces, SampledFaceClusters, LargestSampledFaceCluster int
	WalkMS                                                                                    float64
}
type HilbertProbeReport struct {
	Grid                                  int
	Step                                  float64
	SourceTriangles, SourceEdgeComponents int
	ReferenceSamples                      int
	AllRayQueries, AllOddRays             int
	RayMS, TotalMS                        float64
	Paths                                 []ProbePathReport
}

func hilbertPoint(i, bits int) probeCoord {
	var x probeCoord
	for b := 0; b < bits; b++ {
		for a := 0; a < 3; a++ {
			x[a] |= ((i >> (3*b + 2 - a)) & 1) << b
		}
	}
	t := x[2] >> 1
	for j := 2; j > 0; j-- {
		x[j] ^= x[j-1]
	}
	x[0] ^= t
	for q := 2; q < 1<<bits; q <<= 1 {
		p := q - 1
		for j := 2; j >= 0; j-- {
			if x[j]&q != 0 {
				x[0] ^= p
			} else {
				t = (x[0] ^ x[j]) & p
				x[0] ^= t
				x[j] ^= t
			}
		}
	}
	return x
}
func serpentPoint(i, n, axis int) probeCoord {
	z, j, x := i/(n*n), (i/n)%n, i%n
	y := j
	if z%2 != 0 {
		y = n - 1 - j
	}
	if (z*n+j)%2 != 0 {
		x = n - 1 - x
	}
	var p probeCoord
	p[axis], p[(axis+1)%3], p[(axis+2)%3] = x, y, z
	return p
}
func probeRay(t *tree, p, dir Vec, eps float64) probeLine {
	h := []probeHit{}
	var visit func(*node)
	visit = func(v *node) {
		if v == nil || !rayThicknessBox(p, dir, v.box, math.Inf(1), eps) {
			return
		}
		if v.left != nil {
			visit(v.left)
			visit(v.right)
			return
		}
		for _, j := range v.triangles {
			a := rayThicknessTriangle(p, dir, t.t[j], eps)
			if finite(a) {
				h = append(h, probeHit{a, j})
			}
		}
	}
	visit(t.root)
	sort.Slice(h, func(i, j int) bool {
		if h[i].t != h[j].t {
			return h[i].t < h[j].t
		}
		return h[i].face < h[j].face
	})
	z := h[:0]
	for _, a := range h {
		if len(z) == 0 || a.t-z[len(z)-1].t > eps*4 {
			z = append(z, a)
		}
	}
	return probeLine{z, len(z)%2 != 0}
}
func probeRoot(p []int, i int) int {
	for p[i] != i {
		p[i] = p[p[i]]
		i = p[i]
	}
	return i
}
func probeUnion(p []int, a, b int) {
	a, b = probeRoot(p, a), probeRoot(p, b)
	if a != b {
		p[max(a, b)] = min(a, b)
	}
}
func makeProbeGraph(s Scan) probeGraph {
	g := probeGraph{map[edgeKey][]int{}, make([]int, len(s.Index)/3)}
	for i := range g.parent {
		g.parent[i] = i
	}
	for i := 0; i < len(s.Index); i += 3 {
		for k := 0; k < 3; k++ {
			e := edge(s.Index[i+k], s.Index[i+(k+1)%3])
			g.edges[e] = append(g.edges[e], i/3)
		}
	}
	for _, fs := range g.edges {
		for _, f := range fs[1:] {
			probeUnion(g.parent, fs[0], f)
		}
	}
	return g
}
func (g probeGraph) sampleClusters(visited []bool) (touched, clusters, largest int) {
	seen := map[int]bool{}
	p := make([]int, len(visited))
	for i := range p {
		p[i] = i
	}
	for i, k := range visited {
		if k {
			seen[probeRoot(g.parent, i)] = true
		}
	}
	for _, fs := range g.edges {
		first := -1
		for _, f := range fs {
			if !visited[f] {
				continue
			}
			if first < 0 {
				first = f
			} else {
				probeUnion(p, first, f)
			}
		}
	}
	sizes := map[int]int{}
	for i, k := range visited {
		if k {
			r := probeRoot(p, i)
			sizes[r]++
			largest = max(largest, sizes[r])
		}
	}
	return len(seen), len(sizes), largest
}

// HilbertProbe compares equal-length continuous lattice walks. It does not
// infer design intent or certify inside/outside on dirty/open sources.
// The full orthogonal grid is an upper bound at ~3x the path length.
func HilbertProbe(s Scan, bits, sampleCount int) (HilbertProbeReport, error) {
	start := time.Now()
	if bits < 3 || bits > 6 || sampleCount < 100 || sampleCount > 50000 {
		return HilbertProbeReport{}, fmt.Errorf("unsupported probe bounds")
	}
	if len(s.Position)%3 != 0 || len(s.Index)%3 != 0 {
		return HilbertProbeReport{}, fmt.Errorf("invalid scan")
	}
	s, _, e := Normalize(s)
	if e != nil {
		return HilbertProbeReport{}, e
	}
	t := makeTree(s.Position, s.Index)
	area := 0.
	for _, q := range t.t {
		area += norm(cross(sub(q.b, q.a), sub(q.c, q.a))) / 2
	}
	if area <= 0 || !finite(area) {
		return HilbertProbeReport{}, fmt.Errorf("no finite surface area")
	}
	n := 1 << bits
	step := 110. / float64(n-1)
	lo := Vec{-55.137, -55.271, -55.389}
	eps := step * 1e-8
	g := makeProbeGraph(s)
	graphRoots := map[int]bool{}
	for i := range g.parent {
		graphRoots[probeRoot(g.parent, i)] = true
	}
	// Shared complete ray map is reused for all path comparisons. We count
	// distinct required line queries too, rather than hiding the cost of turns.
	rays := make([]probeLine, 3*n*n)
	odd := 0
	rt := time.Now()
	for axis := range 3 {
		u, v := (axis+1)%3, (axis+2)%3
		dir := Vec{}
		dir[axis] = 1
		for j := 0; j < n; j++ {
			for i := 0; i < n; i++ {
				p := lo
				p[u] += float64(i) * step
				p[v] += float64(j) * step
				p[axis] -= step
				row := probeRay(t, p, dir, eps)
				for k := range row.hits {
					row.hits[k].t -= step
				}
				if row.odd {
					odd++
				}
				rays[axis*n*n+i+j*n] = row
			}
		}
	}
	rayMS := float64(time.Since(rt)) / 1e6
	ref := areaPoints(t.t, sampleCount, 1777)
	m := meshFromScan(s)
	curv := make([]float64, len(t.t))
	for i, t := range t.t {
		a, b, c := m.n[t.ids[0]], m.n[t.ids[1]], m.n[t.ids[2]]
		curv[i] = 1 - min(dot(a, b), dot(b, c), dot(c, a))
	}
	rank := make([]int, len(ref))
	for i := range rank {
		rank[i] = i
	}
	sort.SliceStable(rank, func(i, j int) bool { return curv[ref[rank[i]].triangle] > curv[ref[rank[j]].triangle] })
	hard := make([]bool, len(ref))
	hardN := max(1, len(ref)/20)
	for _, i := range rank[:hardN] {
		hard[i] = true
	}
	run := func(name string, point func(int) probeCoord, full bool) ProbePathReport {
		started := time.Now()
		r := ProbePathReport{Name: name}
		used := make([]bool, len(rays))
		visited := make([]bool, len(t.t))
		hits := map[probeCoord][]Vec{}
		minGap := math.Inf(1)
		edgeVisit := func(a, b probeCoord) {
			axis := -1
			for k := range 3 {
				if a[k] != b[k] {
					axis = k
					break
				}
			}
			if axis < 0 {
				return
			}
			u, v := (axis+1)%3, (axis+2)%3
			key := axis*n*n + a[u] + a[v]*n
			ray := rays[key]
			if !used[key] {
				used[key] = true
				r.UsedRays++
				if ray.odd {
					r.OddRays++
				}
			}
			r.Segments++
			r.AxisSegments[axis]++
			k := min(a[axis], b[axis])
			first := float64(k) * step
			last := first + step
			j := sort.Search(len(ray.hits), func(i int) bool { return ray.hits[i].t >= first })
			count := 0
			prior := 0.
			for ; j < len(ray.hits) && ray.hits[j].t < last; j++ {
				ev := ray.hits[j]
				if count > 0 {
					minGap = min(minGap, ev.t-prior)
				}
				count++
				prior = ev.t
				r.Intersections++
				if !visited[ev.face] {
					visited[ev.face] = true
					r.SampledFaces++
				}
				p := lo
				p[u] += float64(a[u]) * step
				p[v] += float64(a[v]) * step
				p[axis] += ev.t
				var bin probeCoord
				for i := range 3 {
					bin[i] = int(math.Floor((p[i] - lo[i]) / step))
				}
				hits[bin] = append(hits[bin], p)
			}
			if count >= 2 {
				r.MultiHitSegments++
				if count%2 == 0 {
					r.EvenMultiHitSegments++
				}
			}
		}
		if full {
			for z := 0; z < n; z++ {
				for y := 0; y < n; y++ {
					for x := 0; x < n; x++ {
						a := probeCoord{x, y, z}
						for k := range 3 {
							if a[k]+1 < n {
								b := a
								b[k]++
								edgeVisit(a, b)
							}
						}
					}
				}
			}
		} else {
			a := point(0)
			for i := 1; i < n*n*n; i++ {
				b := point(i)
				edgeVisit(a, b)
				a = b
			}
		}
		if finite(minGap) {
			r.MinHitGap = minGap
		}
		r.SourceEdgeComponentsTouched, r.SampledFaceClusters, r.LargestSampledFaceCluster = g.sampleClusters(visited)
		ar, hi := [3]int{}, [3]int{}
		for i, q := range ref {
			p := q.p
			var b probeCoord
			for k := range 3 {
				b[k] = int(math.Floor((p[k] - lo[k]) / step))
			}
			best := math.Inf(1)
			for z := -2; z <= 2; z++ {
				for y := -2; y <= 2; y++ {
					for x := -2; x <= 2; x++ {
						for _, v := range hits[probeCoord{b[0] + x, b[1] + y, b[2] + z}] {
							d := sub(v, p)
							best = min(best, dot(d, d))
						}
					}
				}
			}
			for j, h := range []float64{.5, 1, 1.5} {
				if best <= h*h*step*step {
					ar[j]++
					if hard[i] {
						hi[j]++
					}
				}
			}
		}
		r.SampleCoverage = ProbeCoverage{float64(ar[0]) / float64(len(ref)), float64(ar[1]) / float64(len(ref)), float64(ar[2]) / float64(len(ref))}
		r.HighCurvatureCoverage = ProbeCoverage{float64(hi[0]) / float64(hardN), float64(hi[1]) / float64(hardN), float64(hi[2]) / float64(hardN)}
		r.WalkMS = float64(time.Since(started)) / 1e6
		return r
	}
	out := HilbertProbeReport{Grid: n, Step: step, SourceTriangles: len(t.t), SourceEdgeComponents: len(graphRoots), ReferenceSamples: sampleCount, AllRayQueries: len(rays), AllOddRays: odd, RayMS: rayMS}
	out.Paths = append(out.Paths, run("hilbert", func(i int) probeCoord { return hilbertPoint(i, bits) }, false))
	for a := range 3 {
		out.Paths = append(out.Paths, run(fmt.Sprintf("serpentine-%d", a), func(i int) probeCoord { return serpentPoint(i, n, a) }, false))
	}
	out.Paths = append(out.Paths, run("full-grid", nil, true))
	out.TotalMS = float64(time.Since(start)) / 1e6
	return out, nil
}

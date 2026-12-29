// Private experiment: predict a mirrored crease from one known feature,
// then directly validate against target source-mesh crease adjacency.
package solver

import (
	"math"
	"sort"
	"time"
)

type MirrorPredictionReport struct {
	Plane                                          MirrorPlane
	SourcePaths, Predicted, UnmatchedSource        int
	BaselineCount, FallbackCount, ResultCount      int
	ExactGeometryEqual                             bool
	GraphMS, FullTraceMS, PredictionMS, FallbackMS float64
	Pairs                                          []MirroredFeaturePair
	Source, Target                                 []FeatureStraightPath
}
type directedCreasePath struct {
	FeatureStraightPath
	nodes []int
}

func creaseContinuation(m triMesh, adj map[int][]int, a, b int) int {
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
func walkKnownCrease(m triMesh, adj map[int][]int, a, b int) directedCreasePath {
	start := a
	p := directedCreasePath{FeatureStraightPath: FeatureStraightPath{Points: []Vec{m.p[a]}}, nodes: []int{a}}
	for len(p.nodes) <= len(adj)+1 {
		p.Length += norm(sub(m.p[b], m.p[a]))
		p.Points = append(p.Points, m.p[b])
		p.nodes = append(p.nodes, b)
		if b == start {
			break
		}
		c := creaseContinuation(m, adj, a, b)
		if c < 0 {
			break
		}
		a, b = b, c
	}
	return p
}
func validLongCrease(p directedCreasePath) bool {
	return len(p.Points) > 1 && p.Length >= 1.5 && norm(sub(p.Points[0], p.Points[len(p.Points)-1])) >= .988*p.Length
}
func canonicalCreaseSignature(p FeatureStraightPath) string {
	// For exact baseline comparison; all paths are source vertices, no snapping.
	// Unique endpoints alone aren't enough: hash entire forward/reverse path.
	b := make([]byte, 24*len(p.Points))
	r := make([]byte, len(b))
	for i, x := range p.Points {
		for k, v := range x {
			u := math.Float64bits(v)
			for j := 0; j < 8; j++ {
				b[24*i+8*k+j] = byte(u >> uint(8*j))
				r[24*(len(p.Points)-1-i)+8*k+j] = byte(u >> uint(8*j))
			}
		}
	}
	x, y := string(b), string(r)
	if y < x {
		return y
	}
	return x
}
func PredictMirrorCreases(scan Scan, plane MirrorPlane, tol float64) MirrorPredictionReport {
	if tol <= 0 {
		tol = .025
	}
	m := meshFromScan(scan)
	r := MirrorPredictionReport{Plane: plane}
	t := time.Now()
	adj := featureCreaseGraph(m)
	r.GraphMS = float64(time.Since(t).Microseconds()) / 1000
	t = time.Now()
	baseline := traceStraightGraph(m, adj)
	r.FullTraceMS = float64(time.Since(t).Microseconds()) / 1000
	r.BaselineCount = len(baseline)
	// Direct feature prediction starts with the graph, not the baseline paths.
	t = time.Now()
	nodes := make([]int, 0, len(adj))
	for a := range adj {
		nodes = append(nodes, a)
	}
	sort.Ints(nodes)
	key := func(v Vec) [3]int {
		return [3]int{int(math.Floor(v[0] / tol)), int(math.Floor(v[1] / tol)), int(math.Floor(v[2] / tol))}
	}
	index := map[[3]int][]int{}
	side := func(v Vec) float64 { return dot(v, plane.Normal) - plane.Offset }
	for _, a := range nodes {
		if side(m.p[a]) >= -tol {
			continue
		}
		for _, b := range adj[a] {
			if creaseContinuation(m, adj, b, a) < 0 {
				q := key(m.p[a])
				index[q] = append(index[q], a)
				break
			}
		}
	}
	seen := map[[2]int]bool{}
	mark := func(p directedCreasePath) {
		for i := 1; i < len(p.nodes); i++ {
			a, b := p.nodes[i-1], p.nodes[i]
			seen[[2]int{min(a, b), max(a, b)}] = true
		}
	}
	unused := func(p directedCreasePath) bool {
		for i := 1; i < len(p.nodes); i++ {
			a, b := p.nodes[i-1], p.nodes[i]
			if seen[[2]int{min(a, b), max(a, b)}] {
				return false
			}
		}
		return true
	}
	var out []FeatureStraightPath
	for _, a := range nodes {
		if side(m.p[a]) <= tol {
			continue
		}
		for _, b := range adj[a] {
			if creaseContinuation(m, adj, b, a) >= 0 || seen[[2]int{min(a, b), max(a, b)}] {
				continue
			}
			p := walkKnownCrease(m, adj, a, b)
			if !validLongCrease(p) || !unused(p) {
				continue
			}
			allPositive := true
			for _, v := range p.Points {
				if side(v) <= tol {
					allPositive = false
					break
				}
			}
			if !allPositive {
				continue
			}
			r.SourcePaths++
			mark(p)
			out = append(out, p.FeatureStraightPath)
			// Predict target endpoint and walk only the adjacent source crease.
			x := reflectFeature(p.Points[0], plane)
			q := key(x)
			best := math.Inf(1)
			var picked directedCreasePath
			for i := -1; i <= 1; i++ {
				for j := -1; j <= 1; j++ {
					for k := -1; k <= 1; k++ {
						for _, c := range index[[3]int{q[0] + i, q[1] + j, q[2] + k}] {
							if norm(sub(m.p[c], x)) > tol {
								continue
							}
							for _, d := range adj[c] {
								if creaseContinuation(m, adj, d, c) >= 0 || seen[[2]int{min(c, d), max(c, d)}] {
									continue
								}
								z := walkKnownCrease(m, adj, c, d)
								if !validLongCrease(z) || !unused(z) {
									continue
								}
								neg := true
								for _, v := range z.Points {
									if side(v) >= -tol {
										neg = false
										break
									}
								}
								if !neg {
									continue
								}
								a0, b0 := mirrorPath{FeatureStraightPath: p.FeatureStraightPath}, mirrorPath{FeatureStraightPath: z.FeatureStraightPath}
								err := mirrorError(a0, b0, plane, tol)
								if err < best && err <= tol && certifyMirror(a0, b0, plane, tol) {
									best = err
									picked = z
								}
							}
						}
					}
				}
			}
			if len(picked.Points) > 0 {
				mark(picked)
				out = append(out, picked.FeatureStraightPath)
				r.Predicted++
				r.Pairs = append(r.Pairs, MirroredFeaturePair{r.SourcePaths - 1, r.Predicted - 1, best, min(p.Length, picked.Length)})
				r.Source = append(r.Source, p.FeatureStraightPath)
				r.Target = append(r.Target, picked.FeatureStraightPath)
			} else {
				r.UnmatchedSource++
			}
		}
	}
	r.PredictionMS = float64(time.Since(t).Microseconds()) / 1000
	// All asymmetric, central, crossing, short and unverified chains retain the
	// normal graph-trace fallback. Original adjacency remains intact.
	t = time.Now()
	fallback := traceStraightGraphWithSeen(m, adj, seen)
	r.FallbackMS = float64(time.Since(t).Microseconds()) / 1000
	r.FallbackCount = len(fallback)
	out = append(out, fallback...)
	r.ResultCount = len(out)
	bset := map[string]int{}
	for _, p := range baseline {
		bset[canonicalCreaseSignature(p)]++
	}
	for _, p := range out {
		bset[canonicalCreaseSignature(p)]--
	}
	r.ExactGeometryEqual = true
	for _, n := range bset {
		if n != 0 {
			r.ExactGeometryEqual = false
			break
		}
	}
	return r
}

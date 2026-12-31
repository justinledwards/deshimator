package operations

import (
	"math"
	"sort"
)

// Relief is an observed shallow signed extrusion or engraving on a planar
// support. Each planar contour is retained independently, including holes.
// The measured floor level and host boundary are independent evidence.
type Relief struct {
	HostPlane                                             int
	Normal                                                V
	PlaneOffset, SignedDepth, BoundaryP95, FloorP95, Area float64
	Loops                                                 [][]V
	SourceRegions                                         []int
	SourceFaces                                           int
	Kind                                                  string
}

func discoverReliefs(reg map[int]Region, pts []V, fs []Tri, labels []int, diag float64) []Relief {
	edges := map[Edge][]int{}
	byRegion := map[int][]int{}
	faceNormals := make([]V, len(fs))
	for i, f := range fs {
		n := cross(sub(pts[f[1]], pts[f[0]]), sub(pts[f[2]], pts[f[0]]))
		faceNormals[i] = n
		byRegion[labels[i]] = append(byRegion[labels[i]], i)
		for j, a := range f {
			b := f[(j+1)%3]
			if a != b {
				e := edge(a, b)
				edges[e] = append(edges[e], i)
			}
		}
	}
	var out []Relief
	// Relative depth ceiling keeps broad bores and shell walls out of this
	// hypothesis. Local feature depth/width and floor-planarity are checked too.
	// Let the local floor / outline and nested-loop gates distinguish
	// narrow engraving from bores. A diagonal-only threshold excluded
	// supported planar recesses on the opposite side of a part.
	maxDepth := diag * .006
	for id, r := range reg {
		if r.Surface != "plane" || r.Model == nil || r.Area < diag*diag*.0015 {
			continue
		}
		host := byRegion[id]
		if len(host) == 0 {
			continue
		}
		p := plane(r)
		var n V
		for _, i := range host {
			n = add(n, faceNormals[i])
		}
		if dot(n, p.N) < 0 {
			p.N = mul(p.N, -1)
			p.D = -p.D
		}
		noise := math.Max(diag*8e-6, r.Model.RMS*4)
		if noise >= maxDepth*.15 {
			continue
		}
		distance := func(v int) float64 { return dot(pts[v], p.N) - p.D }
		// Cache face eligibility for this support. Search only adjacent evidence.
		cache := map[int]bool{}
		tested := map[int]bool{}
		eligible := func(i int) bool {
			if tested[i] {
				return cache[i]
			}
			tested[i] = true
			if labels[i] == id {
				return false
			}
			lo, hi := math.Inf(1), math.Inf(-1)
			for _, v := range fs[i] {
				d := distance(v)
				lo = math.Min(lo, d)
				hi = math.Max(hi, d)
			}
			b := lo >= -maxDepth && hi <= maxDepth && (lo < -noise || hi > noise) && !(lo < -noise && hi > noise)
			cache[i] = b
			return b
		}
		seen := map[int]bool{}
		for _, hf := range host {
			for j, a := range fs[hf] {
				b := fs[hf][(j+1)%3]
				for _, seed := range edges[edge(a, b)] {
					if seen[seed] || !eligible(seed) {
						continue
					}
					comp := []int{seed}
					seen[seed] = true
					for q := 0; q < len(comp); q++ {
						for k, x := range fs[comp[q]] {
							y := fs[comp[q]][(k+1)%3]
							for _, f := range edges[edge(x, y)] {
								if !seen[f] && eligible(f) {
									seen[f] = true
									comp = append(comp, f)
								}
							}
						}
					}
					if len(comp) < 4 {
						continue
					}
					members := map[int]bool{}
					regions := map[int]bool{}
					vp := map[int]bool{}
					for _, i := range comp {
						members[i] = true
						regions[labels[i]] = true
						for _, v := range fs[i] {
							vp[v] = true
						}
					}
					var distances []float64
					lo, hi := math.Inf(1), math.Inf(-1)
					for v := range vp {
						d := distance(v)
						distances = append(distances, d)
						lo = math.Min(lo, d)
						hi = math.Max(hi, d)
					}
					depth := hi
					if math.Abs(lo) > math.Abs(hi) {
						depth = lo
					}
					if math.Abs(depth) < noise*3 || (depth > 0 && lo < -noise*2) || (depth < 0 && hi > noise*2) {
						continue
					}
					// Floor faces must be roughly parallel to the support. Estimate their
					// signed offset from all their vertices, not extreme outliers.
					var floor []float64
					for _, i := range comp {
						nn := unit(faceNormals[i])
						if math.Abs(dot(nn, p.N)) < .985 {
							continue
						}
						for _, v := range fs[i] {
							d := distance(v)
							if d*depth > 0 && math.Abs(d) > math.Abs(depth)*.65 {
								floor = append(floor, d)
							}
						}
					}
					if len(floor) < 3 {
						continue
					}
					depth = median(floor)
					var floorErr []float64
					for _, d := range floor {
						floorErr = append(floorErr, math.Abs(d-depth))
					}
					fp := p95(floorErr)
					if fp > math.Max(noise*2, math.Abs(depth)*.08) {
						continue
					}
					// Recover the physical meeting edges, not the triangulation of the floor.
					var boundary []LoopEdge
					var boundaryErr []float64
					closed := true
					for _, i := range comp {
						f := fs[i]
						for j, a := range f {
							b := f[(j+1)%3]
							ei := edges[edge(a, b)]
							cnt := 0
							for _, q := range ei {
								if members[q] {
									cnt++
								}
							}
							if cnt != 1 {
								continue
							}
							if len(ei) != 2 || math.Abs(distance(a)) > noise*3 || math.Abs(distance(b)) > noise*3 {
								closed = false
								continue
							}
							boundary = append(boundary, LoopEdge{a, b, id})
							boundaryErr = append(boundaryErr, math.Abs(distance(a)), math.Abs(distance(b)))
						}
					}
					if !closed || len(boundary) < 3 {
						continue
					}
					loops := traceLoops(boundary)
					count := 0
					for _, l := range loops {
						count += len(l.Points)
					}
					if count != len(boundary) {
						continue
					}
					u, v := basis(p.N)
					sort.Slice(loops, func(i, j int) bool {
						return math.Abs(areaLoop(loops[i].Points, pts, u, v)) > math.Abs(areaLoop(loops[j].Points, pts, u, v))
					})
					var outlines [][]V
					area := 0.
					for i, l := range loops {
						ar := math.Abs(areaLoop(l.Points, pts, u, v))
						nest := 0
						for j := 0; j < i; j++ {
							if inside(pts[l.Points[0]], loops[j].Points, pts, u, v) {
								nest++
							}
						}
						if nest%2 == 0 {
							area += ar
						} else {
							area -= ar
						}
						var loop []V
						for _, k := range l.Points {
							q := pts[k]
							loop = append(loop, sub(q, mul(p.N, distance(k))))
						}
						outlines = append(outlines, loop)
					}
					if area < diag*diag*1e-8 || math.Abs(depth) > math.Sqrt(area)*.5 {
						continue
					}
					var ids []int
					for k := range regions {
						ids = append(ids, k)
					}
					sort.Ints(ids)
					kind := "engraving"
					if depth > 0 {
						kind = "emboss"
					}
					out = append(out, Relief{HostPlane: id, Normal: p.N, PlaneOffset: p.D, SignedDepth: depth, BoundaryP95: p95(boundaryErr), FloorP95: fp, Area: area, Loops: outlines, SourceRegions: ids, SourceFaces: len(comp), Kind: kind})
				}
			}
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].HostPlane != out[j].HostPlane {
			return out[i].HostPlane < out[j].HostPlane
		}
		return out[i].Area > out[j].Area
	})
	return out
}

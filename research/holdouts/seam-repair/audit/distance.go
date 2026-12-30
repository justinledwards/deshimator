package main

import (
	"math"
	"sort"
)

type samples struct {
	Count         int
	P95, P99, Max float64
	WorstAt       V
}
type distances struct {
	From, To         string
	Forward, Reverse samples
}

func mul(p V, k float64) V { return V{p[0] * k, p[1] * k, p[2] * k} }
func add(p, q V) V         { return V{p[0] + q[0], p[1] + q[1], p[2] + q[2]} }
func n2(p V) float64       { return dot(p, p) }
func distance2(p V, f Face) float64 {
	n := normal(f)
	in := n2(n) > 0
	best := math.Inf(1)
	for k, a := range f {
		d := minus(f[(k+1)%3], a)
		w := minus(p, a)
		if dot(cross(d, w), n) < 0 {
			in = false
		}
		if n2(d) > 0 {
			w = minus(w, mul(d, max(0, min(1, dot(w, d)/n2(d)))))
		}
		best = min(best, n2(w))
	}
	if in {
		h := dot(n, minus(p, f[0]))
		return h * h / n2(n)
	}
	return best
}
func (b box) lower(p V) float64 {
	sum := 0.
	for i, x := range p {
		v := max(b.lo[i]-x, x-b.hi[i], 0)
		sum += v * v
	}
	return sum
}
func (b *branch) nearest(p V, faces []Face, best float64) float64 {
	if b.l == nil {
		for _, i := range b.ids {
			best = min(best, distance2(p, faces[i]))
		}
		return best
	}
	a, c := b.l, b.r
	x, y := a.lower(p), c.lower(p)
	if x > y {
		a, c = c, a
		x, y = y, x
	}
	if x < best {
		best = a.nearest(p, faces, best)
	}
	if y < best {
		best = c.nearest(p, faces, best)
	}
	return best
}
func index(fs []Face) *branch {
	boxes := make([]box, len(fs))
	ids := make([]int, len(fs))
	for i, f := range fs {
		boxes[i] = bound(f)
		ids[i] = i
	}
	return tree(boxes, ids)
}
func sampleTree(src, dst []Face, sites []int, b *branch) samples {
	var s samples
	var values []float64
	test := func(p V) {
		d := math.Sqrt(b.nearest(p, dst, math.Inf(1)))
		if d > s.Max {
			s.Max = d
			s.WorstAt = p
		}
		values = append(values, d)
	}
	if sites == nil {
		seen := map[V]bool{}
		for _, f := range src {
			for _, p := range f {
				if !seen[p] {
					test(p)
					seen[p] = true
				}
			}
			test(mul(add(f[0], add(f[1], f[2])), 1./3))
		}
	} else {
		for _, k := range sites {
			f := src[k]
			for i := 0; i <= 12; i++ {
				for j := 0; j <= 12-i; j++ {
					test(mul(add(mul(f[0], float64(i)), add(mul(f[1], float64(j)), mul(f[2], float64(12-i-j)))), 1./12))
				}
			}
		}
	}
	s.Count = len(values)
	sort.Float64s(values)
	if s.Count > 0 {
		s.P95 = values[(95*s.Count-1)/100]
		s.P99 = values[(99*s.Count-1)/100]
	}
	return s
}

type region struct {
	Faces                                        int
	Min, Max                                     V
	BeforeToAfter, AfterToBefore, AfterToReduced samples
}

func sites(a, b, out []Face) []region {
	if len(a) != len(b) {
		panic("expected matching prepass and repaired facets")
	}
	// Group changed facets by shared original vertices, not by model labels.
	uses := map[V][]int{}
	for i, f := range a {
		if f != b[i] {
			for _, p := range f {
				uses[p] = append(uses[p], i)
			}
		}
	}
	seen := map[int]bool{}
	regions := []region{}
	// Reuse three trees across sites.
	ta, tb, to := index(a), index(b), index(out)
	for i, f := range a {
		if f == b[i] || seen[i] {
			continue
		}
		r := region{Min: f[0], Max: f[0]}
		ids := []int{i}
		seen[i] = true
		for j := 0; j < len(ids); j++ {
			for _, p := range a[ids[j]] {
				for k, x := range p {
					r.Min[k] = min(r.Min[k], x)
					r.Max[k] = max(r.Max[k], x)
				}
				for _, v := range uses[p] {
					if !seen[v] {
						seen[v] = true
						ids = append(ids, v)
					}
				}
			}
		}
		r.Faces = len(ids)
		r.BeforeToAfter = sampleTree(a, b, ids, tb)
		r.AfterToBefore = sampleTree(b, a, ids, ta)
		r.AfterToReduced = sampleTree(b, out, ids, to)
		regions = append(regions, r)
	}
	return regions
}

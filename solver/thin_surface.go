package solver

import (
	"math"
	"sort"
)

type ThicknessReport struct {
	Samples, OpposedHits       int
	P05, P10, P25, Median, P90 float64
}

// Inward rays through deterministic area-weighted triangle centers. Accept only
// the first opposing face, not a distant face hidden behind a closer one.
func MeasureThickness(s Scan, samples int) ThicknessReport {
	t := makeTree(s.Position, s.Index)
	r := ThicknessReport{Samples: samples}
	if samples < 1 || t.root == nil {
		return r
	}
	total := 0.
	cdf := make([]float64, len(t.t))
	for i, q := range t.t {
		total += norm(cross(sub(q.b, q.a), sub(q.c, q.a))) * .5
		cdf[i] = total
	}
	eps := norm(sub(t.root.box.Hi, t.root.box.Lo)) * 1e-8
	if eps <= 0 || total <= 0 {
		return r
	}
	ds := make([]float64, 0, samples)
	for i := 0; i < samples; i++ {
		k := sort.SearchFloat64s(cdf, total*(float64(i)+.5)/float64(samples))
		q := t.t[k]
		n := unit(cross(sub(q.b, q.a), sub(q.c, q.a)))
		d := mul(n, -1)
		p := q.center
		best := math.Inf(1)
		hit := -1
		var visit func(*node)
		visit = func(v *node) {
			if v == nil || !rayThicknessBox(p, d, v.box, best, eps) {
				return
			}
			if v.left != nil {
				visit(v.left)
				visit(v.right)
				return
			}
			for _, j := range v.triangles {
				if j == k {
					continue
				}
				x := rayThicknessTriangle(p, d, t.t[j], eps)
				if x < best {
					best = x
					hit = j
				}
			}
		}
		visit(t.root)
		if hit >= 0 {
			v := t.t[hit]
			b := unit(cross(sub(v.b, v.a), sub(v.c, v.a)))
			if dot(b, n) < -.5 {
				ds = append(ds, best)
			}
		}
	}
	sort.Float64s(ds)
	r.OpposedHits = len(ds)
	if len(ds) > 0 {
		q := func(p float64) float64 { return ds[int(p*float64(len(ds)-1))] }
		r.P05 = q(.05)
		r.P10 = q(.1)
		r.P25 = q(.25)
		r.Median = q(.5)
		r.P90 = q(.9)
	}
	return r
}

func rayThicknessBox(p, d Vec, b Box, best, eps float64) bool {
	lo, hi := eps, best
	for j := 0; j < 3; j++ {
		if math.Abs(d[j]) < 1e-14 {
			if p[j] < b.Lo[j]-eps || p[j] > b.Hi[j]+eps {
				return false
			}
			continue
		}
		a, c := (b.Lo[j]-p[j]-eps)/d[j], (b.Hi[j]-p[j]+eps)/d[j]
		if a > c {
			a, c = c, a
		}
		lo = max(lo, a)
		hi = min(hi, c)
		if lo > hi {
			return false
		}
	}
	return true
}
func rayThicknessTriangle(p, d Vec, t tri, eps float64) float64 {
	a, b := sub(t.b, t.a), sub(t.c, t.a)
	h := cross(d, b)
	det := dot(a, h)
	if math.Abs(det) < 1e-12*norm(a)*norm(b) {
		return math.Inf(1)
	}
	v := sub(p, t.a)
	u := dot(v, h) / det
	if u < -1e-9 || u > 1+1e-9 {
		return math.Inf(1)
	}
	q := cross(v, a)
	w := dot(d, q) / det
	if w < -1e-9 || u+w > 1+1e-9 {
		return math.Inf(1)
	}
	dist := dot(b, q) / det
	if dist <= eps {
		return math.Inf(1)
	}
	return dist
}

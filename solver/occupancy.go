package solver

import (
	"math"
	"sort"
)

// OccupancyReport is a deterministic sampled ray-volume diagnostic, not an
// exact Boolean. Projected cells integrate the lengths of alternating
// inside intervals; three axes and two resolutions expose disagreement.
type OccupancyAxis struct {
	Rays, ValidRays, AmbiguousRays                                    int
	SourceVolume, OutputVolume, AddedVolume, MissingVolume, XORVolume float64
}
type OccupancyReport struct {
	Applicable                                                       bool
	Reason                                                           string
	Resolution                                                       int
	Axes                                                             [3]OccupancyAxis
	CoarseAxes                                                       [3]OccupancyAxis
	EstimatedAdded, EstimatedMissing, EstimatedXOR                   float64
	AxisXORSpread, ResolutionXORSpread, EquivalentDisplacement, Goal float64
}

func lineHits(t *tree, p, d Vec, eps float64) ([]float64, bool) {
	h := []float64{}
	var visit func(*node)
	visit = func(v *node) {
		if v == nil || !rayThicknessBox(p, d, v.box, math.Inf(1), eps) {
			return
		}
		if v.left != nil {
			visit(v.left)
			visit(v.right)
			return
		}
		for _, j := range v.triangles {
			a := rayThicknessTriangle(p, d, t.t[j], eps)
			if finite(a) {
				h = append(h, a)
			}
		}
	}
	visit(t.root)
	sort.Float64s(h)
	z := h[:0]
	for _, a := range h {
		if len(z) == 0 || a-z[len(z)-1] > eps*4 {
			z = append(z, a)
		}
	}
	return z, len(z)%2 == 0
}
func intervalDifference(a, b []float64) (src, out, added, missing float64) {
	i, j := 0, 0
	as, bs := false, false
	last := 0.
	for i < len(a) || j < len(b) {
		next := math.Inf(1)
		if i < len(a) {
			next = a[i]
		}
		if j < len(b) {
			next = min(next, b[j])
		}
		dl := next - last
		if as {
			src += dl
		}
		if bs {
			out += dl
		}
		if bs && !as {
			added += dl
		}
		if as && !bs {
			missing += dl
		}
		if i < len(a) && a[i] == next {
			as = !as
			i++
		}
		if j < len(b) && b[j] == next {
			bs = !bs
			j++
		}
		last = next
	}
	return
}
func sampleOccupancy(a, b *tree, lo, hi Vec, n int, scale float64) [3]OccupancyAxis {
	var r [3]OccupancyAxis
	diag := norm(sub(hi, lo))
	eps := max(1e-10, diag*1e-9)
	for axis := 0; axis < 3; axis++ {
		j, k := (axis+1)%3, (axis+2)%3
		dy, dz := (hi[j]-lo[j])/float64(n), (hi[k]-lo[k])/float64(n)
		if dy <= 0 || dz <= 0 {
			continue
		}
		d := Vec{}
		d[axis] = 1
		for y := 0; y < n; y++ {
			for z := 0; z < n; z++ {
				// Deterministic off-center samples avoid aligned vertices and edges.
				fy := .2 + .6*math.Mod(float64(y*7919+z*104729+axis*17)*.618033988749895, 1)
				fz := .2 + .6*math.Mod(float64(z*1543+y*7919+axis*19)*.414213562373095, 1)
				p := lo
				p[axis] -= max(1, diag*.01)
				p[j] += dy * (float64(y) + fy)
				p[k] += dz * (float64(z) + fz)
				x, xok := lineHits(a, p, d, eps)
				q, qok := lineHits(b, p, d, eps)
				r[axis].Rays++
				if !xok || !qok {
					r[axis].AmbiguousRays++
					continue
				}
				r[axis].ValidRays++
				s, o, add, miss := intervalDifference(x, q)
				w := dy * dz * scale * scale * scale
				r[axis].SourceVolume += s * w
				r[axis].OutputVolume += o * w
				r[axis].AddedVolume += add * w
				r[axis].MissingVolume += miss * w
			}
		}
		r[axis].XORVolume = r[axis].AddedVolume + r[axis].MissingVolume
	}
	return r
}

// CompareOccupancy samples three orthogonal ray grids twice. Caller must
// supply topology and crossing validity through volume.Applicable.
func CompareOccupancy(s Scan, m Mesh, tr CoordinateTransform, volume VolumeReport, n int) OccupancyReport {
	return compareOccupancyWithCache(s, m, tr, volume, n, nil)
}

func compareOccupancyWithCache(s Scan, m Mesh, tr CoordinateTransform, volume VolumeReport, n int, cache *treeCache) OccupancyReport {
	stageInc(scCompareOccupancy)
	r := OccupancyReport{Resolution: n, Reason: "closed valid meshes required"}
	if !volume.Applicable || n < 8 || n > 256 {
		return r
	}
	a, b := cache.get(s.Position, s.Index), cache.get(m.Position, m.Index)
	if a.root == nil || b.root == nil {
		return r
	}
	lo, hi := a.root.box.Lo, a.root.box.Hi
	for i := 0; i < 3; i++ {
		lo[i] = min(lo[i], b.root.box.Lo[i])
		hi[i] = max(hi[i], b.root.box.Hi[i])
	}
	scale := tr.Scale
	if scale <= 0 {
		scale = 1
	}
	r.Axes = sampleOccupancy(a, b, lo, hi, n, scale)
	r.CoarseAxes = sampleOccupancy(a, b, lo, hi, n/2, scale)
	vals := make([]float64, 3)
	coarse := make([]float64, 3)
	for i := 0; i < 3; i++ {
		x, y := r.Axes[i], r.CoarseAxes[i]
		if x.ValidRays == 0 || y.ValidRays == 0 || x.AmbiguousRays > int(.01*float64(x.Rays)) || y.AmbiguousRays > int(.01*float64(y.Rays)) {
			r.Reason = "too many ambiguous ray intersections"
			return r
		}
		vals[i] = x.XORVolume
		coarse[i] = y.XORVolume
		r.EstimatedAdded += x.AddedVolume / 3
		r.EstimatedMissing += x.MissingVolume / 3
	}
	sort.Float64s(vals)
	sort.Float64s(coarse)
	r.Applicable = true
	r.Reason = "sampled diagnostic; not an exact boolean gate"
	r.EstimatedXOR = r.EstimatedAdded + r.EstimatedMissing
	r.AxisXORSpread = vals[2] - vals[0]
	r.ResolutionXORSpread = math.Abs(vals[1] - coarse[1])
	r.Goal = volume.Goal
	r.EquivalentDisplacement = r.EstimatedXOR / volume.InputSurfaceArea
	return r
}

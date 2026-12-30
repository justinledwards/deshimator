package solver

import (
	"fmt"
	"math"
	"sort"
)

// UnionOccupancyReport compares the occupied intervals of the mathematical
// union of separate source solids against a candidate solid. This is a sampled
// witness, not a proof of exact Boolean equivalence. Deliberately discarded
// interior surfaces do not count as geometric error.
type UnionOccupancyReport struct {
	RaysPerAxis    int
	Axes           [3]UnionAxisOccupancy
	BoundsMaxDelta float64
}
type UnionAxisOccupancy struct {
	OddRays                                            int
	SourceVolume, OutputVolume, XORVolume, XORFraction float64
}
type occupiedInterval struct{ lo, hi float64 }

func sampleSolidRays(s Scan, axis, n int, lo, hi Vec) [][]float64 {
	u, v := (axis+1)%3, (axis+2)%3
	du, dv := (hi[u]-lo[u])/float64(n), (hi[v]-lo[v])/float64(n)
	rays := make([][]float64, n*n)
	point := func(i int) Vec { return Vec{s.Position[3*i], s.Position[3*i+1], s.Position[3*i+2]} }
	sample := func(k int, step, start, offset float64) float64 { return start + (float64(k)+offset)*step }
	for i := 0; i < len(s.Index); i += 3 {
		a, b, c := point(s.Index[i]), point(s.Index[i+1]), point(s.Index[i+2])
		d, e := sub(b, a), sub(c, a)
		det := d[u]*e[v] - d[v]*e[u]
		if det == 0 {
			continue
		}
		i0 := max(0, int(math.Ceil((min(a[u], b[u], c[u])-lo[u])/du-.371)))
		i1 := min(n-1, int(math.Floor((max(a[u], b[u], c[u])-lo[u])/du-.371)))
		j0 := max(0, int(math.Ceil((min(a[v], b[v], c[v])-lo[v])/dv-.613)))
		j1 := min(n-1, int(math.Floor((max(a[v], b[v], c[v])-lo[v])/dv-.613)))
		for i := i0; i <= i1; i++ {
			for j := j0; j <= j1; j++ {
				x, y := sample(i, du, lo[u], .371)-a[u], sample(j, dv, lo[v], .613)-a[v]
				f, g := (x*e[v]-y*e[u])/det, (d[u]*y-d[v]*x)/det
				if f >= 0 && g >= 0 && f+g <= 1 {
					k := i*n + j
					rays[k] = append(rays[k], a[axis]+f*d[axis]+g*e[axis])
				}
			}
		}
	}
	return rays
}
func rayIntervals(hits []float64) ([]occupiedInterval, bool) {
	if len(hits)%2 != 0 {
		return nil, false
	}
	sort.Float64s(hits)
	out := make([]occupiedInterval, 0, len(hits)/2)
	for i := 0; i < len(hits); i += 2 {
		out = append(out, occupiedInterval{hits[i], hits[i+1]})
	}
	return out, true
}
func unionIntervals(s []occupiedInterval) []occupiedInterval {
	sort.Slice(s, func(i, j int) bool { return s[i].lo < s[j].lo })
	out := s[:0]
	for _, q := range s {
		if len(out) > 0 && q.lo <= out[len(out)-1].hi {
			out[len(out)-1].hi = max(out[len(out)-1].hi, q.hi)
		} else {
			out = append(out, q)
		}
	}
	return out
}
func intervalMeasure(s []occupiedInterval) float64 {
	var v float64
	for _, q := range s {
		v += q.hi - q.lo
	}
	return v
}
func intersectionMeasure(a, b []occupiedInterval) float64 {
	v := 0.
	i, j := 0, 0
	for i < len(a) && j < len(b) {
		v += max(0, min(a[i].hi, b[j].hi)-max(a[i].lo, b[j].lo))
		if a[i].hi < b[j].hi {
			i++
		} else {
			j++
		}
	}
	return v
}

// MeasureUnionOccupancy requires individually closed outward source solids
// and independently topology-verified output. Odd ray parity is reported,
// never silently treated as proof of success.
func MeasureUnionOccupancy(parts []Scan, output Scan, n int) (UnionOccupancyReport, error) {
	var r UnionOccupancyReport
	if len(parts) < 2 || len(parts) > 256 || n < 16 || n > 256 {
		return r, fmt.Errorf("invalid union occupancy sample bounds")
	}
	if err := sourceValidateScan(output); err != nil {
		return r, err
	}
	lo, hi := Vec{math.Inf(1), math.Inf(1), math.Inf(1)}, Vec{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	total := 0
	for _, p := range parts {
		if err := sourceValidateScan(p); err != nil {
			return r, err
		}
		a, b, ok := referencedBounds(p.Position, p.Index)
		if !ok {
			return r, fmt.Errorf("invalid source bounds")
		}
		for k := range lo {
			lo[k] = min(lo[k], a[k])
			hi[k] = max(hi[k], b[k])
		}
		total += len(p.Index) / 3
	}
	if total > 1_000_000 {
		return r, fmt.Errorf("too many input faces")
	}
	a, b, ok := referencedBounds(output.Position, output.Index)
	if !ok {
		return r, fmt.Errorf("invalid output bounds")
	}
	for k := range lo {
		if !(hi[k] > lo[k]) {
			return r, fmt.Errorf("zero source extent")
		}
		r.BoundsMaxDelta = max(r.BoundsMaxDelta, math.Abs(a[k]-lo[k]), math.Abs(b[k]-hi[k]))
	}
	r.RaysPerAxis = n * n
	for axis := 0; axis < 3; axis++ {
		// Merge each source's intervals incrementally instead of retaining all
		// per-part hits. This bounds memory independently of part count.
		expected := make([][]occupiedInterval, n*n)
		invalid := make([]bool, n*n)
		for _, part := range parts {
			for i, hits := range sampleSolidRays(part, axis, n, lo, hi) {
				x, ok := rayIntervals(hits)
				if !ok {
					invalid[i] = true
					continue
				}
				expected[i] = unionIntervals(append(expected[i], x...))
			}
		}
		z := &r.Axes[axis]
		area := (hi[(axis+1)%3] - lo[(axis+1)%3]) * (hi[(axis+2)%3] - lo[(axis+2)%3]) / float64(n*n)
		for i, hits := range sampleSolidRays(output, axis, n, lo, hi) {
			got, ok := rayIntervals(hits)
			if !ok || invalid[i] {
				z.OddRays++
				continue
			}
			x, y := intervalMeasure(expected[i]), intervalMeasure(got)
			z.SourceVolume += x * area
			z.OutputVolume += y * area
			z.XORVolume += max(0, x+y-2*intersectionMeasure(expected[i], got)) * area
		}
		if z.SourceVolume <= 0 {
			return r, fmt.Errorf("union occupancy has no source volume witnesses")
		}
		z.XORFraction = z.XORVolume / z.SourceVolume
	}
	return r, nil
}

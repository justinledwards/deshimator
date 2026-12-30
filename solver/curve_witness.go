package solver

import (
	"fmt"
	"math"
	"sort"
)

type curveSegment2 struct{ a, b [2]float64 }
type curvePlane struct {
	offset   float64
	segments []curveSegment2
}

// Rasterize section parity along both coordinate directions. Odd crossing
// counts are abstentions, not invented closures. Half-open edge rules avoid
// double counting section vertices; the second direction checks consistency.
func rasterCurvePlane(p curvePlane, origin [2]float64, dims [2]int, step float64) []float32 {
	n := dims[0] * dims[1]
	combined := make([]float32, n)
	nan := float32(math.NaN())
	for i := range combined {
		combined[i] = nan
	}
	for direction := 0; direction < 2; direction++ {
		u, v := direction, 1-direction
		hits := make([]float64, 0, 32)
		for j := 0; j < dims[v]; j++ {
			row := origin[v] + float64(j)*step
			hits = hits[:0]
			for _, seg := range p.segments {
				a, b := seg.a, seg.b
				if (a[v] > row) == (b[v] > row) {
					continue
				}
				hits = append(hits, a[u]+(row-a[v])*(b[u]-a[u])/(b[v]-a[v]))
			}
			sort.Float64s(hits)
			reliable := len(hits)%2 == 0
			for i := 0; i < dims[u]; i++ {
				index := i + j*dims[0]
				if direction == 1 {
					index = j + i*dims[0]
				}
				s := nan
				if reliable {
					x := origin[u] + float64(i)*step
					at := sort.SearchFloat64s(hits, x)
					magnitude := 3 * step
					if at > 0 {
						magnitude = min(magnitude, math.Abs(x-hits[at-1]))
					}
					if at < len(hits) {
						magnitude = min(magnitude, math.Abs(x-hits[at]))
					}
					magnitude = max(magnitude, .00001*step)
					if at%2 == 1 {
						magnitude = -magnitude
					}
					s = float32(magnitude)
				}
				if direction == 0 {
					combined[index] = s
					continue
				}
				old := combined[index]
				if math.IsNaN(float64(old)) {
					combined[index] = s
					continue
				}
				if math.IsNaN(float64(s)) {
					continue
				}
				if (old < 0) != (s < 0) {
					combined[index] = nan
					continue
				}
				if math.Abs(float64(s)) < math.Abs(float64(old)) {
					combined[index] = s
				}
			}
		}
	}
	return combined
}

// InferCurveWitness derives a temporary occupancy mask using only the
// quantized planar section curves and spline MLS. No mesh, original occupancy
// bits, triangles, or measured distances are needed or persisted.
// At least two axes are required. Planes need not be composed of a single
// closed curve: measured arcs share endpoints and parity integrates them.
func InferCurveWitness(r Recipe, c Config) (*SignWitness, error) {
	return inferCurveWitness(r, c, nil)
}

func inferCurveWitness(r Recipe, c Config, audit *SignAudit) (*SignWitness, error) {
	if c.SignWitness != nil {
		return nil, fmt.Errorf("curve inference expects no stored witness")
	}
	d, e := validateSignWitnessRecipe(r, c)
	if e != nil {
		return nil, e
	}
	n, e := witnessSize(d)
	if e != nil {
		return nil, e
	}
	var lo Vec
	var groups [3]map[float64]*curvePlane
	for k := range 3 {
		lo[k] = r.Lo[k] - c.Step*(.9+c.Offset[k])
		groups[k] = map[float64]*curvePlane{}
	}
	sampleBudget := 0.
	for _, g := range r.Curves {
		sampleBudget += max(4, math.Ceil(g.Length/min(.2, c.SampleStep))+1)
		if sampleBudget > 4000000 {
			return nil, fmt.Errorf("curve raster sample budget exceeded")
		}
		a := g.Axis
		// Exact section endpoints are fixed during curve fitting. Interior
		// control vertices can drift from the section plane due to the
		// regularized fit; parity uses only their in-plane coordinates.
		for _, p := range []Vec{g.Controls[0], g.Controls[len(g.Controls)-1]} {
			if math.Abs(p[a]/r.Scale-g.Offset) > .005 {
				return nil, fmt.Errorf("curve witness requires axis-aligned planar section curves")
			}
		}
		p := groups[a][g.Offset]
		if p == nil {
			p = &curvePlane{offset: g.Offset}
			groups[a][g.Offset] = p
		}
		b := newBuilder(min(.2, c.SampleStep), 0)
		b.add(g, r.Scale, r.NormalScale)
		u, v := (a+1)%3, (a+2)%3
		for i := 1; i < len(b.points); i++ {
			x, y := b.points[i-1].p, b.points[i].p
			p.segments = append(p.segments, curveSegment2{[2]float64{x[u], x[v]}, [2]float64{y[u], y[v]}})
		}
	}
	votes := make([]int8, n)
	counts := make([]uint8, n)
	axes := 0
	for a := range 3 {
		if len(groups[a]) == 0 {
			continue
		}
		axes++
		var ps []*curvePlane
		for _, p := range groups[a] {
			ps = append(ps, p)
		}
		sort.Slice(ps, func(i, j int) bool { return ps[i].offset < ps[j].offset })
		u, v := (a+1)%3, (a+2)%3
		dim2 := [2]int{d[u], d[v]}
		if len(ps)*dim2[0]*dim2[1] > 32000000 {
			return nil, fmt.Errorf("curve section raster budget exceeded")
		}
		raster := make([][]float32, len(ps))
		for i, p := range ps {
			raster[i] = rasterCurvePlane(*p, [2]float64{lo[u], lo[v]}, dim2, c.Step)
		}
		for z := 0; z < d[a]; z++ {
			x := lo[a] + float64(z)*c.Step
			if x < r.Lo[a] || x > r.Hi[a] {
				continue
			}
			at := sort.Search(len(ps), func(i int) bool { return ps[i].offset >= x })
			l, h := max(0, at-1), min(len(ps)-1, at)
			weight := 0.
			span := ps[h].offset - ps[l].offset
			if span > 0 {
				weight = max(0, min(1, (x-ps[l].offset)/span))
			}
			if math.Min(math.Abs(ps[l].offset-x), math.Abs(ps[h].offset-x)) > 2*c.Support {
				continue
			}
			for j := 0; j < d[v]; j++ {
				for i := 0; i < d[u]; i++ {
					k := i + j*d[u]
					f, g := float64(raster[l][k]), float64(raster[h][k])
					value := f*(1-weight) + g*weight
					if math.IsNaN(f) {
						value = g
					}
					if math.IsNaN(g) {
						value = f
					}
					if !finite(value) {
						continue
					}
					var coord [3]int
					coord[a] = z
					coord[u] = i
					coord[v] = j
					index := coord[0] + d[0]*(coord[1]+d[1]*coord[2])
					if value < 0 {
						votes[index]--
					} else {
						votes[index]++
					}
					counts[index]++
				}
			}
		}
	}
	if axes < 2 {
		return nil, fmt.Errorf("need sections on at least two axes")
	}
	w := &SignWitness{Dims: d, Bits: make([]byte, (n+7)/8)}
	// On inconsistent axes, the local oriented fit is complementary evidence.
	// Interior/exterior far from the curves use section parity, not unsupported
	// MLS values. All exterior grid points are forced outside.
	spatial := newSpatial(r, samples(r, c.SampleStep), c.Support)
	var work scratch
	for i := 0; i < n; i++ {
		x, y, z := i%d[0], (i/d[0])%d[1], i/(d[0]*d[1])
		p := Vec{lo[0] + float64(x)*c.Step, lo[1] + float64(y)*c.Step, lo[2] + float64(z)*c.Step}
		outside := false
		for k := range 3 {
			if p[k] < r.Lo[k] || p[k] > r.Hi[k] {
				outside = true
			}
		}
		if outside {
			continue
		}
		inside := votes[i] < 0
		if int(counts[i]) != axes || int(math.Abs(float64(votes[i]))) != axes {
			if audit != nil {
				audit.Disagreement++
				if votes[i] == 0 {
					audit.Tied++
				}
			}
			val, dist := spatial.query(p, &work)
			if finite(val) && ((math.Abs(val) < c.Step*.8 && dist < c.Support*.7) || votes[i] == 0) {
				if audit != nil {
					audit.OrientedDecisions++
					if inside != (val < 0) {
						audit.Changed++
						if len(audit.Examples) < 6 {
							audit.Examples = append(audit.Examples, [3]int{x, y, z})
						}
					}
				}
				inside = val < 0
			}
		}
		if inside {
			w.Bits[i>>3] |= 1 << uint(i&7)
		}
	}
	c.SignWitness = w
	if e = ValidateSignWitnessArtifact(r, c); e != nil {
		return nil, e
	}
	return w, nil
}

package solver

import "math"

// Dimensions are original-coordinate units. Both extrema and span are
// required: a translation preserves span but not placement; oppositely
// displaced extrema can each be near tolerance while span exceeds it.
type DimensionReport struct {
	Applicable, Passed               bool
	InputMin, InputMax, InputSpan    Vec
	OutputMin, OutputMax, OutputSpan Vec
	MinDelta, MaxDelta, SpanDelta    Vec
	MaxError, Goal                   float64
}

func referencedBounds(p []float64, idx []int) (Vec, Vec, bool) {
	lo, hi := Vec{math.Inf(1), math.Inf(1), math.Inf(1)}, Vec{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	if len(idx) == 0 {
		return lo, hi, false
	}
	for _, j := range idx {
		if j < 0 || 3*j+2 >= len(p) {
			return lo, hi, false
		}
		for a := 0; a < 3; a++ {
			v := p[3*j+a]
			if !finite(v) {
				return lo, hi, false
			}
			lo[a] = min(lo[a], v)
			hi[a] = max(hi[a], v)
		}
	}
	return lo, hi, true
}
func CompareDimensions(s Scan, m Mesh, tr CoordinateTransform, goalNormalized float64) DimensionReport {
	var r DimensionReport
	scale := tr.Scale
	if scale <= 0 {
		scale = 1
	}
	r.Goal = goalNormalized * scale
	a, b, ok := referencedBounds(s.Position, s.Index)
	c, d, valid := referencedBounds(m.Position, m.Index)
	if !ok || !valid || goalNormalized <= 0 {
		return r
	}
	r.Applicable = true
	r.InputMin = add(mul(a, scale), tr.Center)
	r.InputMax = add(mul(b, scale), tr.Center)
	r.OutputMin = add(mul(c, scale), tr.Center)
	r.OutputMax = add(mul(d, scale), tr.Center)
	r.InputSpan = mul(sub(b, a), scale)
	r.OutputSpan = mul(sub(d, c), scale)
	r.MinDelta = mul(sub(c, a), scale)
	r.MaxDelta = mul(sub(d, b), scale)
	r.SpanDelta = sub(r.OutputSpan, r.InputSpan)
	for j := 0; j < 3; j++ {
		r.MaxError = max(r.MaxError, math.Abs(r.MinDelta[j]), math.Abs(r.MaxDelta[j]), math.Abs(r.SpanDelta[j]))
	}
	r.Passed = r.MaxError <= r.Goal+1e-12*scale
	return r
}

type VolumeReport struct {
	Applicable, Passed                                                 bool
	InputVolume, OutputVolume, Delta, RelativeChangePercent            float64
	InputSurfaceArea, EquivalentDisplacement, Goal, AllowedVolumeError float64
	Reason                                                             string
}

func closedForVolume(t Topology) bool {
	return t.Triangles > 0 && t.Boundary == 0 && t.NonManifold == 0 && t.Degenerate == 0 && t.DuplicateFaces == 0
}
func signedVolumeArea(p []float64, idx []int) (v, a float64) {
	lo, hi, ok := referencedBounds(p, idx)
	if !ok {
		return math.NaN(), math.NaN()
	}
	center := mul(add(lo, hi), .5)
	// Work around the bounding center to avoid cancellation for translated solids.
	for i := 0; i < len(idx); i += 3 {
		p0, p1, p2 := sub(Vec(p[3*idx[i]:3*idx[i]+3]), center), sub(Vec(p[3*idx[i+1]:3*idx[i+1]+3]), center), sub(Vec(p[3*idx[i+2]:3*idx[i+2]+3]), center)
		v += dot(p0, cross(p1, p2)) / 6
		a += norm(cross(sub(p1, p0), sub(p2, p0))) * .5
	}
	return
}

// CompareVolume provides a conditional signed-volume metric for closed,
// consistently wound meshes. Self-intersections must be checked separately
// by the caller. Nested negative shells contribute as cavities.
func CompareVolume(s Scan, m Mesh, in, out Topology, sourceFans, sourceWinding, outputFans, outputWinding, crossings int, tr CoordinateTransform, goalNormalized float64) VolumeReport {
	r := VolumeReport{Reason: "volume requires closed, consistently wound, non-intersecting solids"}
	if !closedForVolume(in) || !closedForVolume(out) || sourceFans != 0 || sourceWinding != 0 || outputFans != 0 || outputWinding != 0 || crossings != 0 || goalNormalized <= 0 {
		return r
	}
	vi, a := signedVolumeArea(s.Position, s.Index)
	vo, _ := signedVolumeArea(m.Position, m.Index)
	if !finite(vi) || !finite(vo) || !finite(a) || vi <= 0 || vo <= 0 || a <= 0 {
		r.Reason = "non-positive signed volume or invalid orientation"
		return r
	}
	scale := tr.Scale
	if scale <= 0 {
		scale = 1
	}
	r.Applicable = true
	r.Reason = ""
	r.InputVolume = vi * scale * scale * scale
	r.OutputVolume = vo * scale * scale * scale
	r.Delta = (vo - vi) * scale * scale * scale
	r.RelativeChangePercent = 100 * (vo - vi) / vi
	r.InputSurfaceArea = a * scale * scale
	r.EquivalentDisplacement = math.Abs(vo-vi) / a * scale
	r.Goal = goalNormalized * scale
	r.AllowedVolumeError = r.InputSurfaceArea * r.Goal
	r.Passed = math.Abs(r.Delta) <= r.AllowedVolumeError+1e-12*scale*scale*scale
	return r
}

// IntrinsicExtent is twice the farthest referenced vertex distance from the
// area-weighted surface centroid. Unlike an axis-aligned box it is invariant
// under rigid orientations and homogeneous scales. It is an enclosing-sphere
// diameter, not a minimum enclosing sphere or exact maximum point-to-point span.
func IntrinsicExtent(s Scan) float64 {
	var center Vec
	total := 0.
	// Accumulate about a referenced vertex to avoid losing the centroid
	// on translated models. No triangle/BVH allocation for this scale query.
	if len(s.Index) == 0 {
		return 0
	}
	point := func(i int) Vec { return Vec(s.Position[3*i : 3*i+3]) }
	origin := point(s.Index[0])
	for i := 0; i < len(s.Index); i += 3 {
		a, b, c := point(s.Index[i]), point(s.Index[i+1]), point(s.Index[i+2])
		area := norm(cross(sub(b, a), sub(c, a))) * .5
		if area > 0 {
			center = add(center, mul(add(add(sub(a, origin), sub(b, origin)), sub(c, origin)), area/3))
			total += area
		}
	}
	if total <= 0 {
		return 0
	}
	center = mul(center, 1/total)
	r := 0.
	for _, j := range s.Index {
		p := Vec(s.Position[j*3 : j*3+3])
		r = max(r, norm(sub(sub(p, origin), center)))
	}
	return 2 * r
}

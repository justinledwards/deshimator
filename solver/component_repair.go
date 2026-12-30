package solver

import "math"

// componentCorrespondenceBound proves a two-way segment/triangle displacement
// bound by an identical face sequence and bijective vertex correspondence.
// For any point on a triangle, the same barycentric combination differs by
// no more than the maximum displacement of its three vertices. Unlike a
// sampled P95 this bound covers the entire original and repaired surfaces.
func componentCorrespondenceBound(src Scan, dst Mesh, goal float64) (float64, bool) {
	if len(src.Index) != len(dst.Index) || len(src.Position) != len(dst.Position) || len(src.Index) == 0 || goal <= 0 {
		return 0, false
	}
	n := len(src.Position) / 3
	aToB, bToA := make([]int, n), make([]int, n)
	for i := range aToB {
		aToB[i] = -1
		bToA[i] = -1
	}
	bound := 0.
	for i, a := range src.Index {
		b := dst.Index[i]
		if a < 0 || a >= n || b < 0 || b >= n {
			return 0, false
		}
		if (aToB[a] != -1 && aToB[a] != b) || (bToA[b] != -1 && bToA[b] != a) {
			return 0, false
		}
		if aToB[a] == -1 {
			p, q := seamPoint(src.Position, a), seamPoint(dst.Position, b)
			for k := range p {
				if !finite(p[k]) || !finite(q[k]) {
					return 0, false
				}
			}
			// The L1 sum bounds Euclidean distance from above. Round
			// each positive difference and addition outwards to avoid
			// understating the bound through floating-point rounding.
			d := 0.
			for k := range p {
				if p[k] != q[k] {
					delta := math.Nextafter(math.Abs(p[k]-q[k]), math.Inf(1))
					d = math.Nextafter(d+delta, math.Inf(1))
				}
			}
			if !finite(d) || d > goal {
				return 0, false
			}
			bound = max(bound, d)
			aToB[a] = b
			bToA[b] = a
		}
	}
	for i := range aToB {
		if aToB[i] < 0 || bToA[i] < 0 {
			return 0, false
		}
	}
	// Round upward rather than report a deceptively rounded-down bound.
	if bound > 0 {
		bound = math.Nextafter(bound, math.Inf(1))
	}
	return bound, bound <= goal
}

// componentRawMetrics is an independent re-measurement against the original
// reference for a repaired candidate, not against the repaired input alone.
func componentRawMetrics(src Scan, dst Mesh, goal float64, samples int) (DetailReport, DimensionReport, float64, bool) {
	raw, tr, err := Normalize(src)
	if err != nil {
		return DetailReport{}, DimensionReport{}, 0, false
	}
	m := dst
	m.Position = append([]float64(nil), dst.Position...)
	for i, v := range m.Position {
		m.Position[i] = (v - tr.Center[i%3]) / tr.Scale
	}
	d := ValidateDetail(raw, m, samples)
	tol := goal / tr.Scale
	dim := CompareDimensions(raw, m, tr, tol)
	local := 0.
	if len(d.WorstBins) > 0 {
		local = d.WorstBins[0].Stats.P95
	}
	ok := dim.Applicable && dim.Passed && d.Area.N > 0 && d.ReverseArea.N > 0 && max(d.Area.P95, d.ReverseArea.P95, d.HighCurvature.P95, local) <= tol
	return d, dim, tr.Scale, ok
}

// verifiedComponentRepair combines the whole-surface correspondence witness
// with the usual raw-reference distance/axis measurement. Callers separately
// require the exact final closed-STL contact audit and unchanged topology.
func verifiedComponentRepair(src Scan, dst Mesh, goal float64, samples int) (float64, bool) {
	bound, ok := componentCorrespondenceBound(src, dst, goal)
	if !ok {
		return 0, false
	}
	_, _, _, fit := componentRawMetrics(src, dst, goal, samples)
	return bound, fit
}

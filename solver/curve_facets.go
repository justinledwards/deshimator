package solver

import (
	"fmt"
	"math"
	"sort"
)

// BezierSpan is one cubic polynomial span of a curve. A B-spline can be
// represented by its cubic Bezier spans without changing its geometry.
type BezierSpan [4]Vec
type CurveFacetGoal struct {
	MaxChord, MaxDeviation float64
}
type CurveFacetPlan struct {
	// Stations are common parameters across all supplied spans, preserving
	// row correspondences. They are not claims about unknown CAD parameters.
	Stations                    []float64
	Rows                        [][]Vec
	MaxChord, MaxDeviationBound []float64
	Segments                    int
	BudgetMet                   bool
}

func chordDistance(p, a, b Vec) float64 {
	d := sub(b, a)
	sq := dot(d, d)
	if sq == 0 {
		return norm(sub(p, a))
	}
	t := max(0, min(1, dot(sub(p, a), d)/sq))
	return norm(sub(p, add(a, mul(d, t))))
}
func splitBezier(s BezierSpan) (BezierSpan, BezierSpan) {
	a, b, c := mul(add(s[0], s[1]), .5), mul(add(s[1], s[2]), .5), mul(add(s[2], s[3]), .5)
	d, e := mul(add(a, b), .5), mul(add(b, c), .5)
	f := mul(add(d, e), .5)
	return BezierSpan{s[0], a, d, f}, BezierSpan{f, e, c, s[3]}
}

// PlanBezierFacets performs simultaneous adaptive subdivision of adjacent
// curves. The distance to a segment is convex: the maximum control-point
// distance bounds every point on the cubic. This is a bound for the fitted
// curve, not for the original mesh; callers still verify source residuals.
func PlanBezierFacets(spans []BezierSpan, goals []CurveFacetGoal, maxSegments, budget int) (CurveFacetPlan, error) {
	var out CurveFacetPlan
	if len(spans) == 0 || len(spans) != len(goals) || len(spans) > 128 || maxSegments < 1 || maxSegments > 65536 || budget < 0 {
		return out, fmt.Errorf("invalid curve facet parameters")
	}
	out.Rows = make([][]Vec, len(spans))
	out.MaxChord = make([]float64, len(spans))
	out.MaxDeviationBound = make([]float64, len(spans))
	out.Stations = []float64{0}
	for i, s := range spans {
		g := goals[i]
		if !finite(g.MaxChord) || !finite(g.MaxDeviation) || g.MaxChord < 0 || g.MaxDeviation < 0 || g.MaxChord == 0 && g.MaxDeviation == 0 {
			return out, fmt.Errorf("curve %d has no valid cap", i)
		}
		for _, p := range s {
			for _, x := range p {
				if !finite(x) {
					return out, fmt.Errorf("nonfinite cubic control")
				}
			}
		}
		out.Rows[i] = []Vec{s[0]}
	}
	var walk func([]BezierSpan, float64, float64, int) error
	walk = func(row []BezierSpan, t0, t1 float64, depth int) error {
		fail := false
		lengths := make([]float64, len(row))
		dev := make([]float64, len(row))
		for i, s := range row {
			lengths[i] = norm(sub(s[3], s[0]))
			dev[i] = max(chordDistance(s[1], s[0], s[3]), chordDistance(s[2], s[0], s[3]))
			if !finite(lengths[i]) || !finite(dev[i]) {
				return fmt.Errorf("nonfinite facet measurement")
			}
			g := goals[i]
			if (g.MaxChord > 0 && lengths[i] > g.MaxChord) || (g.MaxDeviation > 0 && dev[i] > g.MaxDeviation) {
				fail = true
			}
		}
		if fail {
			if depth >= 20 || out.Segments >= maxSegments {
				return fmt.Errorf("curve caps cannot be met within subdivision bound")
			}
			a, b := make([]BezierSpan, len(row)), make([]BezierSpan, len(row))
			for i, s := range row {
				a[i], b[i] = splitBezier(s)
			}
			mid := .5 * (t0 + t1)
			if err := walk(a, t0, mid, depth+1); err != nil {
				return err
			}
			return walk(b, mid, t1, depth+1)
		}
		if out.Segments >= maxSegments {
			return fmt.Errorf("curve facet count exceeds limit")
		}
		out.Segments++
		out.Stations = append(out.Stations, t1)
		for i, s := range row {
			out.Rows[i] = append(out.Rows[i], s[3])
			out.MaxChord[i] = math.Max(out.MaxChord[i], lengths[i])
			out.MaxDeviationBound[i] = math.Max(out.MaxDeviationBound[i], dev[i])
		}
		return nil
	}
	if err := walk(spans, 0, 1, 0); err != nil {
		return CurveFacetPlan{}, err
	}
	out.BudgetMet = budget == 0 || out.Segments*len(spans) <= budget
	return out, nil
}

// PlanSplineFacets applies the same facet constraints to the existing clamped
// cubic B-spline controls, with the union of the original knot intervals.
// Each common knot interval is a cubic polynomial, converted without fitting
// to a Bezier span by evaluating at four distinct parameters.
func PlanSplineFacets(curves [][]Vec, goals []CurveFacetGoal, maxSegments, budget int) (CurveFacetPlan, error) {
	var out CurveFacetPlan
	if len(curves) == 0 || len(curves) != len(goals) || len(curves) > 128 || maxSegments < 1 || maxSegments > 65536 || budget < 0 {
		return out, fmt.Errorf("invalid spline plan")
	}
	type frac struct{ a, b int }
	knotSet := map[frac]bool{{0, 1}: true, {1, 1}: true}
	for _, c := range curves {
		if len(c) < 4 || len(c) > 1024 {
			return out, fmt.Errorf("invalid cubic spline control count")
		}
		n := len(c) - 3
		for j := 1; j < n; j++ {
			g := facetGCD(j, n)
			knotSet[frac{j / g, n / g}] = true
		}
	}
	knots := make([]float64, 0, len(knotSet))
	for f := range knotSet {
		knots = append(knots, float64(f.a)/float64(f.b))
	}
	sort.Float64s(knots)
	if len(knots)-1 > maxSegments {
		return out, fmt.Errorf("original knot count exceeds limit")
	}
	out.Rows = make([][]Vec, len(curves))
	out.MaxChord = make([]float64, len(curves))
	out.MaxDeviationBound = make([]float64, len(curves))
	out.Stations = []float64{0}
	for i, c := range curves {
		out.Rows[i] = []Vec{spline(c, 0)}
	}
	for k := 1; k < len(knots); k++ {
		a, b := knots[k-1], knots[k]
		h := b - a
		spans := make([]BezierSpan, len(curves))
		for i, c := range curves {
			p0, p1, p2, p3 := spline(c, a), spline(c, a+h/3), spline(c, a+2*h/3), spline(c, b)
			// 12B+6C=27P(1/3)-8A-D; 6B+12C=27P(2/3)-A-8D.
			x := sub(sub(mul(p1, 27), mul(p0, 8)), p3)
			y := sub(sub(mul(p2, 27), p0), mul(p3, 8))
			spans[i] = BezierSpan{p0, mul(sub(mul(x, 2), y), 1./18), mul(sub(mul(y, 2), x), 1./18), p3}
		}
		p, e := PlanBezierFacets(spans, goals, maxSegments-out.Segments, 0)
		if e != nil {
			return CurveFacetPlan{}, e
		}
		out.Segments += p.Segments
		for _, t := range p.Stations[1:] {
			out.Stations = append(out.Stations, a+h*t)
		}
		for i := range curves {
			out.Rows[i] = append(out.Rows[i], p.Rows[i][1:]...)
			out.MaxChord[i] = max(out.MaxChord[i], p.MaxChord[i])
			out.MaxDeviationBound[i] = max(out.MaxDeviationBound[i], p.MaxDeviationBound[i])
		}
	}
	out.BudgetMet = budget == 0 || out.Segments*len(curves) <= budget
	return out, nil
}

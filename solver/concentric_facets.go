package solver

import (
	"fmt"
	"math"
	"sort"
)

// CircularFacetGoal describes a detected ring; limits are source units.
// Phase is radians; a caller must separately certify shared trim witnesses.
type CircularFacetGoal struct {
	Radius, MaxChord, MaxSagitta float64
}
type CircularFacetAllocation struct {
	Minimum, Segments int
	Chord, Sagitta    float64
}
type ConcentricFacetPlan struct {
	Rings                                   []CircularFacetAllocation
	CommonSegments, TotalSegments, Symmetry int
	Phase                                   float64
	BudgetMet                               bool
}

// PlanConcentricFacets chooses a shared angular lattice. Every selected ring
// count divides the final lattice and every successive count is a multiple
// of the previous count (sorted by minimum requirement). A repeated feature
// count, e.g. five spokes, is preserved exactly by the symmetry multiple.
// Minimize total segment count, not a potentially unbounded LCM.
func PlanConcentricFacets(goals []CircularFacetGoal, symmetry int, phase float64, maxSegments, budget int) (ConcentricFacetPlan, error) {
	var out ConcentricFacetPlan
	if len(goals) == 0 || len(goals) > 128 || symmetry < 1 || maxSegments < 3 || maxSegments > 16384 || symmetry > maxSegments || budget < 0 || !finite(phase) {
		return out, fmt.Errorf("invalid concentric planning bounds")
	}
	type ring struct{ index, min int }
	ordered := make([]ring, len(goals))
	out.Rings = make([]CircularFacetAllocation, len(goals))
	out.Symmetry = symmetry
	out.Phase = math.Mod(phase, 2*math.Pi)
	if out.Phase < 0 {
		out.Phase += 2 * math.Pi
	}
	for i, g := range goals {
		if !finite(g.Radius) || g.Radius <= 0 || !finite(g.MaxChord) || g.MaxChord < 0 || !finite(g.MaxSagitta) || g.MaxSagitta < 0 || g.MaxChord == 0 && g.MaxSagitta == 0 {
			return out, fmt.Errorf("ring %d needs positive radius and a chord or sagitta cap", i)
		}
		limit := func(n int) bool {
			a := math.Pi / float64(n)
			// Stable sagitta, avoiding cancellation for tiny angular steps.
			return (g.MaxChord == 0 || 2*g.Radius*math.Sin(a) <= g.MaxChord) && (g.MaxSagitta == 0 || 2*g.Radius*math.Pow(math.Sin(a/2), 2) <= g.MaxSagitta)
		}
		if !limit(maxSegments) {
			return out, fmt.Errorf("ring %d cap requires more than %d segments", i, maxSegments)
		}
		lo, hi := 3, maxSegments
		for lo < hi {
			m := (lo + hi) / 2
			if limit(m) {
				hi = m
			} else {
				lo = m + 1
			}
		}
		need := ((lo + symmetry - 1) / symmetry) * symmetry
		if need > maxSegments {
			return out, fmt.Errorf("ring %d symmetry-adjusted count exceeds limit", i)
		}
		ordered[i] = ring{i, need}
		out.Rings[i].Minimum = need
	}
	sort.SliceStable(ordered, func(i, j int) bool { return ordered[i].min < ordered[j].min })
	const inf = int(^uint(0)>>1) / 4
	prev := make([]int, maxSegments+1)
	for i := range prev {
		prev[i] = inf
	}
	parent := make([][]int, len(ordered))
	for n := ordered[0].min; n <= maxSegments; n += symmetry {
		prev[n] = n
	}
	for i := 1; i < len(ordered); i++ {
		next := make([]int, maxSegments+1)
		parent[i] = make([]int, maxSegments+1)
		for j := range next {
			next[j] = inf
		}
		for p := ordered[i-1].min; p <= maxSegments; p += symmetry {
			if prev[p] == inf {
				continue
			}
			start := ((ordered[i].min + p - 1) / p) * p
			for n := start; n <= maxSegments; n += p {
				if v := prev[p] + n; v < next[n] || (v == next[n] && (parent[i][n] == 0 || p < parent[i][n])) {
					next[n] = v
					parent[i][n] = p
				}
			}
		}
		prev = next
	}
	best, cost := 0, inf
	for n := ordered[len(ordered)-1].min; n <= maxSegments; n += symmetry {
		if prev[n] < cost {
			best, cost = n, prev[n]
		}
	}
	if best == 0 {
		return out, fmt.Errorf("no compatible angular lattice within cap")
	}
	out.CommonSegments, out.TotalSegments = best, cost
	out.BudgetMet = budget == 0 || cost <= budget
	for i := len(ordered) - 1; i >= 0; i-- {
		k := ordered[i].index
		g := goals[k]
		r := &out.Rings[k]
		r.Segments = best
		a := math.Pi / float64(best)
		r.Chord = 2 * g.Radius * math.Sin(a)
		r.Sagitta = 2 * g.Radius * math.Pow(math.Sin(a/2), 2)
		if i > 0 {
			best = parent[i][best]
		}
	}
	return out, nil
}

func facetGCD(a, b int) int {
	for b != 0 {
		a, b = b, a%b
	}
	return a
}

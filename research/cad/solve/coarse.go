package solve

import (
	"fmt"
	"math"
	"sort"
	"strings"

	ir "deshimator/research/cadir"
)

// defaultCoarseStations is the recorded fidelity baseline for the coarse
// whole-body fallback. The compact 9-station alternative is preserved through
// the generic Options.CoarseStations budget.
const defaultCoarseStations = 17

type coarseLevel struct {
	level   float64
	hull    []V
	own     []V
	single  bool
	islands int
	holes   int
}

func interpolateLoops(a, b []V, f float64) []V {
	out := make([]V, len(a))
	for i := range a {
		out[i] = add(a[i], mul(sub(b[i], a[i]), f))
	}
	return out
}

// coarseHullLoft is the explicit whole-body fallback. It keeps one measured
// outer hull per coarse station, ignores holes and secondary material islands
// (all flagged in graph questions), and builds one editable multi-profile
// native loft from simplified section sketches. It is deliberately a candidate
// generator: the independent audit still decides candidate versus verified.
func (p *part) coarseHullBase() (coarseBase, error) {
	axes := p.localAxes()
	if len(axes) == 0 {
		return coarseBase{}, fmt.Errorf("coarse hull needs a measured support axis")
	}
	ax := axes[0]
	if len(ax.levels) < 2 {
		return coarseBase{}, fmt.Errorf("coarse hull needs at least two measured levels")
	}
	ulp := 0.
	for _, x := range p.m.Pos {
		v := float32(math.Abs(x))
		ulp = max(ulp, float64(math.Nextafter32(v, 0)-v)*-1)
	}
	eps := max(p.scale*1e-4, 64*ulp)
	flat := max(p.scale*2e-8, 2*ulp)
	u, v := basis(ax.direction)
	coarseTol := p.scale * 5e-3
	simplifyTol := coarseTol
	stationCount := p.coarseStations
	if stationCount < 2 {
		stationCount = defaultCoarseStations
	}

	var levels []coarseLevel
	failed := 0
	multiLevels, holeLevels, extraIslands, totalHoles := 0, 0, 0, 0
	multiLo, multiHi := math.Inf(1), math.Inf(-1)
	holeLo, holeHi := math.Inf(1), math.Inf(-1)
	measured, err := p.measureSections(ax.direction, ax.levels, eps, flat)
	if err != nil {
		return coarseBase{}, err
	}
	for _, sample := range measured {
		lev, islands, err := sample.Level, sample.Islands, sample.Err
		if err != nil || len(islands) == 0 {
			failed++
			continue
		}
		best, bestArea := 0, -1.
		holes := 0
		for i, isl := range islands {
			a := math.Abs(loopArea(isl.outer, u, v))
			if a > bestArea {
				best, bestArea = i, a
			}
			holes += len(isl.holes)
		}
		extra := len(islands) - 1
		if extra > 0 {
			multiLevels++
			extraIslands += extra
			multiLo, multiHi = min(multiLo, lev), max(multiHi, lev)
		}
		if holes > 0 {
			holeLevels++
			totalHoles += holes
			holeLo, holeHi = min(holeLo, lev), max(holeHi, lev)
		}
		levels = append(levels, coarseLevel{
			level: lev, hull: islands[best].outer, own: islands[best].outer,
			single: len(islands) == 1, islands: len(islands), holes: holes,
		})
	}
	if len(levels) < 2 {
		return coarseBase{}, fmt.Errorf("coarse hull has fewer than two valid section levels")
	}
	// Fragmented end levels borrow the nearest single-island hull in the same
	// plane direction. If no single-island level exists, keep the largest
	// island and let the graph questions report the omission.
	var single []int
	for i := range levels {
		if levels[i].single {
			single = append(single, i)
		}
	}
	proxyLevels := 0
	for i := range levels {
		if levels[i].single || len(single) == 0 {
			continue
		}
		best, bestDist := -1, math.Inf(1)
		for _, j := range single {
			d := math.Abs(levels[j].level - levels[i].level)
			if d < bestDist-1e-12 {
				best, bestDist = j, d
			}
		}
		if best >= 0 {
			levels[i].hull = atLevel(levels[best].own, ax.direction, levels[i].level)
			proxyLevels++
		}
	}
	// Balanced coarse stations: choose the measured level nearest each
	// uniform position between the two valid extremes. The measured feature
	// levels preserve curvature/seam boundaries while guaranteeing full-body
	// coverage instead of concentrating the budget in one hotspot.
	count := min(stationCount, len(levels))
	var stations []int
	if count == len(levels) {
		for i := range levels {
			stations = append(stations, i)
		}
	} else {
		used := map[int]bool{}
		addTarget := func(target float64) {
			best, bestDist := -1, math.Inf(1)
			for i := range levels {
				if used[i] {
					continue
				}
				if d := math.Abs(levels[i].level - target); d < bestDist {
					best, bestDist = i, d
				}
			}
			if best >= 0 {
				used[best] = true
				stations = append(stations, best)
			}
		}
		addTarget(levels[0].level)
		for k := 1; k < count-1; k++ {
			addTarget(levels[0].level + (levels[len(levels)-1].level-levels[0].level)*float64(k)/float64(count-1))
		}
		addTarget(levels[len(levels)-1].level)
		sort.Ints(stations)
	}
	if len(stations) < 2 {
		return coarseBase{}, fmt.Errorf("coarse hull selected fewer than two stations")
	}
	// Simplify and resample all station hulls to one common point count;
	// align each profile to the previous one so the native loft has a local
	// geometric correspondence.
	simplified := make([][]V, len(stations))
	pointCount := 0
	for i, idx := range stations {
		q := normalizeLoopOrientation(simplifyClosedLoop(levels[idx].hull, simplifyTol, u, v), u, v)
		if len(q) < 3 {
			return coarseBase{}, fmt.Errorf("coarse station %.6g simplified to a degenerate hull", levels[idx].level)
		}
		simplified[i] = q
		pointCount = max(pointCount, len(q))
	}
	profiles := make([][]V, len(stations))
	for i, q := range simplified {
		resampled := resampleClosedLoop(q, pointCount, u, v)
		if resampled == nil {
			return coarseBase{}, fmt.Errorf("coarse station resampling failed")
		}
		// Each resampled loop is already anchored at the measured in-plane
		// extreme, which keeps the same landmark coincident across stations.
		// A global RMS cyclic shift can move that landmark to a different
		// feature and fold the ruled interpolation, so it is not used here.
		profiles[i] = resampled
	}
	// Evaluate the worst geometric midpoint between adjacent selected coarse
	// stations for the question flag and for later hotspot refinement.
	worstMid, worstLo, worstHi := 0., 0., 0.
	hotspots := 0
	for i := 0; i+1 < len(stations); i++ {
		ia, ib := stations[i], stations[i+1]
		if ib <= ia+1 {
			continue
		}
		mid := (levels[ia].level + levels[ib].level) / 2
		k := ia + 1
		for m := ia + 1; m < ib; m++ {
			if math.Abs(levels[m].level-mid) < math.Abs(levels[k].level-mid) {
				k = m
			}
		}
		lo, hi, _, err := geometricLoopPair(levels[ia].hull, levels[ib].hull, u, v, simplifyTol)
		if err != nil {
			continue
		}
		frac := (levels[k].level - levels[ia].level) / (levels[ib].level - levels[ia].level)
		e := loopHausdorff(interpolateLoops(lo, hi, frac), levels[k].hull, u, v)
		if e > coarseTol {
			hotspots++
		}
		if e > worstMid {
			worstMid, worstLo, worstHi = e, levels[ia].level, levels[ib].level
		}
	}
	b := newBuilder(p, "coarse-hull-loft")
	profileIDs := make([]ID, 0, len(profiles))
	for i, q := range profiles {
		profileIDs = append(profileIDs, b.polygon(fmt.Sprintf("coarse-%d", i), q))
	}
	hull := b.loft("hull", profileIDs, true, 0)
	summary := fmt.Sprintf(
		"coarse outer-hull loft from %d measured stations of %d valid levels along axis %v (range %.6g..%.6g); %d-point simplified sections, simplification budget %.4g, geometric midpoint deviation up to %.4g over %.6g..%.6g (%d intervals exceed the coarse target). The independent audit must decide candidate versus verified.",
		len(stations), len(levels), ax.direction, levels[0].level, levels[len(levels)-1].level,
		pointCount, simplifyTol, worstMid, worstLo, worstHi, hotspots)
	if multiLevels > 0 {
		summary += fmt.Sprintf(" Ignored %d extra material islands on %d levels spanning %.6g..%.6g.",
			extraIslands, multiLevels, multiLo, multiHi)
	}
	if holeLevels > 0 {
		summary += fmt.Sprintf(" Ignored %d interior holes on %d levels spanning %.6g..%.6g.",
			totalHoles, holeLevels, holeLo, holeHi)
	}
	if failed > 0 {
		summary += fmt.Sprintf(" %d measured levels had no usable section.", failed)
	}
	if proxyLevels > 0 {
		summary += fmt.Sprintf(" %d fragmented levels used a nearest single-island proxy.", proxyLevels)
	}
	summary += " Detected planar/curved parent patches and projected profiles remain independent evidence and are not fully consumed."
	keys := make([]string, 0, len(p.ops))
	for k := range p.ops {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var evidence []string
	for _, k := range keys {
		evidence = append(evidence, fmt.Sprintf("%s=%d", k, p.ops[k]))
	}
	stationLevels := make([]float64, len(stations))
	for i, idx := range stations {
		stationLevels[i] = levels[idx].level
	}
	return coarseBase{
		b: b, solid: hull, summary: summary, axis: ax.direction,
		stationLevels: stationLevels, profiles: profiles,
		evidence: fmt.Sprintf("Coarse hull uses measured section sketches and lofts; detected evidence counts %s remain unconsumed.", strings.Join(evidence, ", ")),
	}, nil
}

// coarseBase is the reusable measured hull before any local refinement.
// stationLevels and profiles are the exact ruled-loft station data, so the
// coarse solid's interior can be tested analytically without running a kernel.
type coarseBase struct {
	b             *builder
	solid         ID
	summary       string
	evidence      string
	axis          V
	stationLevels []float64
	profiles      [][]V
}

// profileAt interpolates the adjacent station profiles at an axis level.
// Holes and secondary islands were already omitted from the fallback.
func (b coarseBase) profileAt(t float64) ([]V, bool) {
	n := len(b.profiles)
	if n < 2 || len(b.stationLevels) != n {
		return nil, false
	}
	if t < b.stationLevels[0]-1e-9 || t > b.stationLevels[n-1]+1e-9 {
		return nil, false
	}
	i := sort.SearchFloat64s(b.stationLevels, t) - 1
	if i < 0 {
		i = 0
	}
	if i >= n-1 {
		i = n - 2
	}
	lo, hi := b.stationLevels[i], b.stationLevels[i+1]
	f := 0.
	if hi > lo {
		f = min(1, max(0, (t-lo)/(hi-lo)))
	}
	poly := make([]V, len(b.profiles[i]))
	for k := range poly {
		poly[k] = add(b.profiles[i][k], mul(sub(b.profiles[i+1][k], b.profiles[i][k]), f))
	}
	return poly, true
}

// contains tests a point against the measured ruled hull's outer polygon.
func (b coarseBase) contains(q V) bool {
	poly, ok := b.profileAt(dot(q, b.axis))
	if !ok {
		return false
	}
	u, v := basis(b.axis)
	return polygonContains2D(q, poly, u, v)
}

// signedMargin is the signed section-plane distance from q to the coarse
// hull's interpolated outer polygon (positive outside). It is a local error
// estimate for ranking patches, not the authoritative 3D audit metric.
func (b coarseBase) signedMargin(q V) float64 {
	poly, ok := b.profileAt(dot(q, b.axis))
	if !ok {
		return 0
	}
	u, v := basis(b.axis)
	best := math.Inf(1)
	for i := range poly {
		a, bb := poly[i], poly[(i+1)%len(poly)]
		if d := pointSegment2D(q, a, bb, u, v); d < best {
			best = d
		}
	}
	if math.IsInf(best, 1) {
		return 0
	}
	if polygonContains2D(q, poly, u, v) {
		return -best
	}
	return best
}

func (p *part) coarseHullLoft() (ir.Graph, error) {
	base, err := p.coarseHullBase()
	if err != nil {
		return ir.Graph{}, err
	}
	g := base.b.finish(base.solid, p.scale*1e-5, .05)
	g.Questions = append(g.Questions, ir.Question{
		ID: p.id + "-coarse", Feature: base.solid, Status: "ambiguous", Summary: base.summary,
	}, ir.Question{
		ID: p.id + "-coarse-evidence", Status: "ambiguous", Summary: base.evidence,
	})
	return g, nil
}

package solver

import (
	"bytes"
	"fmt"
	"math"
	"strings"
	"time"
)

// roundTripSourceMesh applies the exact float32 precision and coordinate
// welding used by binary STL, then returns normalized and physical meshes.
func roundTripSourceMesh(m Mesh, t CoordinateTransform) (Mesh, Mesh) {
	p := make([]Vec, 0, m.Vertices)
	idx := make([][3]int, 0, m.Triangles)
	lookup := map[Vec]int{}
	for i := 0; i < len(m.Index); i += 3 {
		var f [3]int
		for j := 0; j < 3; j++ {
			v := m.Index[i+j]
			var q Vec
			for k := range q {
				q[k] = float64(float32(float64(m.Position[3*v+k]*t.Scale) + t.Center[k]))
			}
			id, ok := lookup[q]
			if !ok {
				id = len(p)
				lookup[q] = id
				p = append(p, q)
			}
			f[j] = id
		}
		idx = append(idx, f)
	}
	physical := compact(p, idx)
	normalized := physical
	normalized.Position = append([]float64(nil), physical.Position...)
	for i, x := range normalized.Position {
		normalized.Position[i] = (x - t.Center[i%3]) / t.Scale
	}
	return normalized, physical
}

// sourceDetailPrep holds immutable per-input preparation shared by the direct
// reduction and the repair-first decision. It is keyed to one normalized,
// cleaned input revision; nothing in it is mutated by reduction.
type sourceDetailPrep struct {
	o               BuildOptions
	s               Scan
	tr              CoordinateTransform
	original        Topology
	q               Scan
	ref             Topology
	refFans         int
	refWinding      int
	sourceCrossings int
}

func prepareSourceDetail(input Scan, o BuildOptions) (sourceDetailPrep, error) {
	return prepareSourceDetailCached(input, o, nil)
}

func prepareSourceDetailCached(input Scan, o BuildOptions, cache *treeCache) (sourceDetailPrep, error) {
	var prep sourceDetailPrep
	if !finite(o.SourceCircularMaxFlat) || !finite(o.SourceCircularFlatPercent) || o.SourceCircularMaxFlat < 0 || o.SourceCircularFlatPercent < 0 {
		return prep, fmt.Errorf("invalid circular flat target")
	}
	if o.SourceCircularMaxFlat > 0 || o.SourceCircularFlatPercent > 0 {
		o.SourceCoaxialFillets = true
	}
	if o.SourcePrimitiveRoute {
		if !finite(o.SourcePrimitiveTolerance) || !finite(o.SourcePrimitiveChordPercent) || o.SourcePrimitiveTolerance < 0 || o.SourcePrimitiveTolerance > .05 || o.SourcePrimitiveChordPercent < 0 || o.SourcePrimitiveChordPercent > 50 {
			return prep, fmt.Errorf("invalid primitive route tolerance or chord settings")
		}
	}
	if o.SourceCircularSelect && o.SourceCircularMaxFlat == 0 && o.SourceCircularFlatPercent == 0 {
		return prep, fmt.Errorf("circular per-feature selection requires -source-circular-max-flat or -source-circular-flat-percent")
	}
	if o.SourceMixedTrim {
		var conflicts []string
		for _, c := range []struct {
			on   bool
			name string
		}{
			{o.SourcePlanarRegions, "source-planar-regions"},
			{o.SourcePlanarNear, "source-planar-near"},
			{o.SourceCircularFillets, "source-circular-fillets"},
			{o.SourceCircularFilletBands, "source-circular-fillet-bands"},
			{o.SourceCoaxialFillets, "source-coaxial-fillets/circular flat target"},
			{o.SourceCircularStructured, "source-circular-structured"},
			{o.SourceCircularSelect, "source-circular-select"},
			{o.SourceFeatureGraph, "source-feature-graph"},
			{o.SourcePrimitiveRoute, "source-primitive-route"},
		} {
			if c.on {
				conflicts = append(conflicts, c.name)
			}
		}
		if len(conflicts) > 0 {
			return prep, fmt.Errorf("source-mixed-trim is an independent fixed-trim mode and cannot be combined with: %s", strings.Join(conflicts, ", "))
		}
	}
	sourceWorkingSetBoundary()
	s, tr, e := Normalize(input)
	if e != nil {
		return prep, e
	}
	original := TopologyOf(s.Position, s.Index)
	q := CleanSourceSurface(s)
	ref := TopologyOf(q.Position, q.Index)
	if ref.Triangles == 0 {
		return prep, fmt.Errorf("source has no valid surface triangles")
	}
	if o.Target == 0 {
		o.Target = min(100000, max(12, ref.Triangles/8))
	}
	o.Target = min(o.Target, ref.Triangles)
	if o.SourceCollapseError == 0 {
		o.SourceCollapseError = .045
	}
	if o.SourceFeatureAngle == 0 {
		o.SourceFeatureAngle = 28
	}
	if o.DetailSamples == 0 {
		o.DetailSamples = 20000
	}
	if o.Tolerance == 0 {
		o.Tolerance = .5
	}
	if o.AbsoluteTolerance > 0 {
		o.Tolerance = o.AbsoluteTolerance / tr.Scale
	}
	for _, v := range []float64{o.Tolerance, o.AbsoluteTolerance, o.SourceCollapseError, o.SourceFeatureAngle, o.SourceFeatureWeight, o.SourceRepairLimit} {
		if !finite(v) {
			return prep, fmt.Errorf("non-finite source-detail settings")
		}
	}
	if o.Target < 1 || o.Target > 2000000 || o.DetailSamples < 1000 || o.DetailSamples > 100000 || o.Tolerance <= 0 || o.Tolerance > 100 || o.AbsoluteTolerance < 0 || o.SourceCollapseError < .001 || o.SourceCollapseError > 1 || o.SourceFeatureAngle < 1 || o.SourceFeatureAngle > 179 || o.SourceFeatureWeight < 0 || o.SourceFeatureWeight > 20 || o.SourceRepairLimit < 0 || o.SourceRepairLimit > .5 {
		return prep, fmt.Errorf("source-detail settings outside supported range")
	}
	// For large invalid inputs, don't launch costly repair on arbitrary holes.
	// Keep their topology visible as provisional rather than inventing geometry.
	refFans, refWinding := ManifoldFans(q.Index, len(q.Position)/3)
	sourceCrossings := -1
	if closedForVolume(original) && refFans == 0 && refWinding == 0 {
		sourceCrossings = cache.get(s.Position, s.Index).crossings()
	}
	prep = sourceDetailPrep{o: o, s: s, tr: tr, original: original, q: q, ref: ref, refFans: refFans, refWinding: refWinding, sourceCrossings: sourceCrossings}
	return prep, nil
}

func sourcePreview(s Scan, tr CoordinateTransform, original Topology) *Mesh {
	// Indexed source preview; keep the browser response bounded.
	if original.Triangles > 250000 {
		return nil
	}
	p := append([]float64(nil), s.Position...)
	for i, x := range p {
		p[i] = x*tr.Scale + tr.Center[i%3]
	}
	return &Mesh{Position: p, Index: s.Index, Vertices: len(p) / 3, Triangles: len(s.Index) / 3}
}

// BuildSourceFallback uses the public build options and validation
// gates. Only the automatic route may retry a failed reduction of a
// verified repair or retain that repair with an unmet budget.
func BuildSourceFallback(input Scan, o BuildOptions) (BuildResult, error) {
	o.SourceDetail = true
	o.sourceFallback = true
	return Build(input, o)
}

// BuildSourceDetail is intentionally separate from the DSHM2 curve-only
// reconstruction. It simplifies the input surface, not a sampled field.
func BuildSourceDetail(input Scan, o BuildOptions) (BuildResult, error) {
	stageInc(scBuildSourceDetail)
	start := time.Now()
	prepCache := &treeCache{}
	prep, err := prepareSourceDetailCached(input, o, prepCache)
	if err != nil {
		return BuildResult{}, err
	}
	// Only closed inputs with evidence of defects are candidates for the
	// verified repair-first path. Intentional open surfaces, clean inputs,
	// opt-out callers, and ordinary spline packs use the direct path once.
	suspect := prep.original.NonManifold > 0 || prep.original.Degenerate > 0 || prep.original.DuplicateFaces > 0 || prep.sourceCrossings > 0 || prep.refFans > 0 || prep.refWinding > 0
	// The fast normalized crossing scan excludes shared vertices and
	// coplanar contacts. Audit apparently clean closed inputs in the
	// original coordinates before deciding to bypass repair.
	if !suspect && prep.original.Boundary == 0 {
		hits := seamPairs(makeTree(input.Position, input.Index), seamPairLimit+1, 0)
		if len(hits) != 0 {
			prep.sourceCrossings = len(hits)
			suspect = true
		}
	}
	if o.SkipSourceUnfold || prep.original.Boundary != 0 || !suspect {
		return buildSourceDetailPrepared(prep.o, prep, prepCache)
	}
	prepCache = nil
	// Build the direct original-input candidate only if the verified repair
	// path is refused or fails a gate, preserving the old refusal report.
	var direct BuildResult
	directBuilt, directErr := false, error(nil)
	getDirect := func() (BuildResult, error) {
		if !directBuilt {
			direct, directErr = buildSourceDetailPrepared(prep.o, prep, &treeCache{})
			directBuilt = true
		}
		return direct, directErr
	}
	refuse := func(reason string, foldsReport *SourceRepairReport) (BuildResult, error) {
		d, e := getDirect()
		if e != nil {
			return d, e
		}
		info := &d.Report
		if foldsReport != nil {
			info.SourceUnfold = foldsReport
		}
		info.Passed = false
		info.Validation.Passed = false
		info.GeometryPassed = false
		info.Accepted = false
		info.ReferenceDefective = true
		info.ElapsedMS = float64(time.Since(start)) / 1e6
		info.Warnings = append(info.Warnings, "Automatic bounded unfolding refused; source-detail candidate is diagnostic only. "+reason)
		return d, nil
	}
	fixed, e := RepairSourceFolds(input, min(20000, prep.o.DetailSamples))
	if e != nil {
		return refuse(e.Error(), nil)
	}
	if fixed.Report.Folds == nil {
		return refuse("No verification record.", &fixed.Report)
	}
	if !fixed.Report.Folds.Verified {
		return refuse(fixed.Report.Folds.Rejection, &fixed.Report)
	}
	// Reuse the same verified reference across attempts. The candidate
	// must pass the repaired AND original checks, including after a retry.
	ref := Scan{Position: fixed.Mesh.Position, Index: fixed.Mesh.Index}
	prepared, err := prepareSourceDetail(ref, o)
	if err != nil {
		return refuse(err.Error(), &fixed.Report)
	}
	configs := []BuildOptions{prepared.o}
	if o.sourceFallback && prepared.o.Target < fixed.Mesh.Triangles {
		if !o.SourceHeapSimplify || !o.SourceOptimalQEM {
			retry := prepared.o
			retry.SourceHeapSimplify = true
			retry.SourceOptimalQEM = true
			configs = append(configs, retry)
		}
		// No optional remodeling on the final, unreduced attempt.
		keep := BuildOptions{SourceDetail: true, Target: fixed.Mesh.Triangles, Tolerance: prepared.o.Tolerance,
			DetailSamples: prepared.o.DetailSamples, SourceFeatureAngle: prepared.o.SourceFeatureAngle, SourceCollapseError: prepared.o.SourceCollapseError}
		configs = append(configs, keep)
	}
	var failures []string
	for i, cfg := range configs {
		if i > 0 {
			sourceWorkingSetBoundary()
		}
		candidate, err := buildSourceDetailPrepared(cfg, prepared, &treeCache{})
		if err != nil {
			return refuse(err.Error(), &fixed.Report)
		}
		p := &candidate.Report
		if !p.GeometryPassed {
			failures = append(failures, fmt.Sprintf("Rejected reduction attempt %d at %d triangles. Geometry checks failed (intersection or contact evidence %d).", i+1, p.Output.Triangles, p.Validation.Crossings))
			continue
		}
		d, dim, ok := checkOriginalFit(prep, candidate.Mesh)
		if !ok {
			failures = append(failures, fmt.Sprintf("Rejected reduction attempt %d at %d triangles. Original surface or axis error exceeded tolerance.", i+1, p.Output.Triangles))
			continue
		}
		p.SourceUnfold = &fixed.Report
		p.OriginalDetail = &d
		p.OriginalDimensions = &dim
		p.Input = prep.original
		p.SourceInputCrossings = prep.sourceCrossings
		p.ReferenceDefective = true
		p.SourceUnitsP95 = d.Area.P95 * prep.tr.Scale
		p.ElapsedMS = float64(time.Since(start)) / 1e6
		p.Warnings = append(p.Warnings, failures...)
		if i > 0 {
			p.Attempts += i
			if cfg.Target == fixed.Mesh.Triangles {
				p.TriangleGoal = prepared.o.Target
				p.Warnings = append(p.Warnings, "Retained the verified repair without simplification. The requested reduction failed validation.")
			} else {
				p.Warnings = append(p.Warnings, "Automatic retry used incremental priority and optimal QEM placement with the same tolerance and triangle target.")
			}
		}
		p.Warnings = append(p.Warnings, "Bounded source repair verified. Geometry and volume assessed against the repaired surface. Independent original-surface and axis checks passed. Defective original, strict acceptance withheld. No DSH.")
		candidate.Source = sourcePreview(prep.s, prep.tr, prep.original)
		finalizeBuildFlags(&candidate)
		return candidate, nil
	}
	return refuse(strings.Join(failures, " "), &fixed.Report)
}

func checkOriginalFit(prep sourceDetailPrep, mesh Mesh) (DetailReport, DimensionReport, bool) {
	raw, tr := prep.s, prep.tr
	normalized := mesh
	normalized.Position = append([]float64(nil), mesh.Position...)
	for i, v := range normalized.Position {
		normalized.Position[i] = (v - tr.Center[i%3]) / tr.Scale
	}
	tol := prep.o.Tolerance
	d := ValidateDetail(raw, normalized, prep.o.DetailSamples)
	dim := CompareDimensions(raw, normalized, tr, tol)
	local := 0.
	if len(d.WorstBins) > 0 {
		local = d.WorstBins[0].Stats.P95
	}
	return d, dim, dim.Applicable && dim.Passed && max(d.Area.P95, d.ReverseArea.P95, d.HighCurvature.P95, local) <= tol
}

func buildSourceDetail(input Scan, o BuildOptions) (BuildResult, error) {
	return buildSourceDetailCached(input, o, nil)
}

func buildSourceDetailCached(input Scan, o BuildOptions, cache *treeCache) (BuildResult, error) {
	if cache == nil {
		cache = &treeCache{}
	}
	prep, err := prepareSourceDetailCached(input, o, cache)
	if err != nil {
		return BuildResult{}, err
	}
	return buildSourceDetailPrepared(prep.o, prep, cache)
}

func buildSourceDetailPrepared(o BuildOptions, prep sourceDetailPrep, cache *treeCache) (BuildResult, error) {
	stageInc(scBuildSourceDetailDirect)
	start := time.Now()
	var out BuildResult
	tr := prep.tr
	original := prep.original
	q := prep.q
	ref := prep.ref
	refFans, refWinding := prep.refFans, prep.refWinding
	sourceCrossings := prep.sourceCrossings
	s := prep.s
	base := Mesh{Position: q.Position, Index: q.Index, Vertices: len(q.Position) / 3, Triangles: len(q.Index) / 3}
	var planarStats *PlanarRegionStats
	var filletReport *CircularFilletReport
	var locked []bool
	var featureGraph *FeatureGraphReport
	var primitiveRoute *PrimitiveRouteReport
	primitiveApplied := false
	if o.SourcePrimitiveRoute {
		pr := tryPrimitiveRoute(base, o)
		primitiveRoute = &pr.Report
		if pr.Applied {
			base = pr.Mesh
			locked = pr.Locks
			planarStats = pr.Planar
			featureGraph = pr.Graph
			primitiveApplied = true
		}
	}
	var mixedReport *MixedTrimReport
	mixedApplied := false
	if !primitiveApplied && o.SourceMixedTrim {
		mr := tryMixedTrimRoute(base, o)
		mixedReport = mr.Report
		if mr.Applied {
			base = mr.Mesh
			locked = mr.Locks
			mixedApplied = true
		}
	}
	var planarLocks []bool
	var guards []circularFaceGuard
	preStructuredBase := base
	preStructuredLocked := append([]bool(nil), locked...)
	structuredChanged := false
	buildFG := func() *FeatureGraphReport {
		if !o.SourceFeatureGraph {
			return nil
		}
		return buildFeatureGraph(base, planarStats, filletReport, o.Target, o.SourceCollapseError, o.Tolerance)
	}
	if !primitiveApplied {
		if o.SourcePlanarRegions || o.SourceFeatureGraph {
			if o.SourcePlanarNear {
				base = SimplifyPlanarNear(base, min(.01, o.SourceCollapseError/4))
			} else {
				base = SimplifyPlanarExact(base)
			}
		}
		planarLocks = base.planarLocks
		planarStats = base.Planar
		if o.SourceCircularFillets || o.SourceCircularFilletBands || o.SourceCoaxialFillets || o.SourceCircularStructured || o.SourceFeatureGraph || o.SourceCircularSelect {
			var r CircularFilletReport
			bands := o.SourceCircularFilletBands || o.SourceCoaxialFillets || o.SourceCircularStructured || o.SourceFeatureGraph || o.SourceCircularSelect
			expand := o.SourceCoaxialFillets || o.SourceCircularStructured || o.SourceFeatureGraph || o.SourceCircularSelect
			locked, r = circularFilletLocksConfigured(base, bands, max(0, o.Target/8), expand, o.SourceCircularMaxFlat/tr.Scale, o.SourceCircularFlatPercent)
			filletReport = &r
		}
		if o.SourceFeatureGraph && len(planarLocks) > 0 {
			for i := 0; i < len(planarLocks) && i < len(locked); i++ {
				if planarLocks[i] {
					locked[i] = true
				}
			}
		}
		preStructuredBase = base
		preStructuredLocked = append([]bool(nil), locked...)
		structuredChanged = false
		if (o.SourceCircularStructured || o.SourceFeatureGraph || o.SourceCircularSelect) && filletReport != nil {
			var sb Mesh
			var sl []bool
			var sr *StructuredFilletReport
			if o.sourceCircularMask != nil {
				sb, sl, sr = structuredCircularTessellateMasked(base, filletReport, locked, o.SourceCircularProfileTolerance/tr.Scale, o.sourceCircularMask, o.SourceConcentricFacets)
			} else {
				sb, sl, sr = structuredCircularTessellateMasked(base, filletReport, locked, o.SourceCircularProfileTolerance/tr.Scale, nil, o.SourceConcentricFacets)
			}
			filletReport.Structured = sr
			locked = sl
			if sr != nil && sr.Replaced > 0 {
				base = sb
				structuredChanged = true
			}
		}
		guards = circularFaceGuards(base, filletReport)
		featureGraph = buildFG()
	}
	weights := []float64{0}
	if o.SourceFeatureWeight > 0 && !primitiveApplied {
		weights = append(weights, o.SourceFeatureWeight)
	}
	type reduceResult struct {
		best           Mesh
		bd             DetailReport
		bv             Validation
		bt             Topology
		bestPass       bool
		bestFans       int
		bestWinding    int
		bestDimensions DimensionReport
		bestVolume     VolumeReport
		before         int
		maxMove        float64
		selected       float64
		solveMS        float64
		attempts       int
	}
	reduce := func(rbase Mesh, rlocked []bool, rguards []circularFaceGuard) reduceResult {
		var rr reduceResult
		bestScore := math.Inf(1)
		for _, w := range weights {
			tic := time.Now()
			cfg := SimplifyConfig{Rounds: 180, MaxTriangles: o.Target, MaxError: o.SourceCollapseError, MaxEdge: 40, MinDot: .92, FeatureAngle: o.SourceFeatureAngle, FeatureWeight: w, Optimal: o.SourceOptimalQEM, LockVertices: rlocked, CircularFaceGuards: rguards}
			var m Mesh
			if o.SourceHeapSimplify || o.SourceCircularFillets || o.SourceCircularFilletBands || o.SourceCoaxialFillets || o.SourceCircularStructured || o.SourceFeatureGraph || o.SourceCircularSelect || primitiveApplied {
				m = SimplifyHeap(rbase, cfg)
			} else {
				m = Simplify(rbase, cfg)
			}
			if m.Triangles == 0 {
				continue
			}
			sourceWorkingSetBoundary()
			old := makeTree(m.Position, m.Index).crossings()
			move := 0.
			if old > 0 && old <= 128 && o.SourceRepairLimit > 0 {
				adjusted, _, _, d := UntangleLocal(Scan{Position: m.Position, Index: m.Index}, min(o.SourceRepairLimit, o.Tolerance))
				m.Position = adjusted.Position
				move = d
			}
			duration := float64(time.Since(tic)) / 1e6
			normMesh, physical := roundTripSourceMesh(m, tr)
			normMesh.Placement, physical.Placement = m.Placement, m.Placement
			normMesh.Heap, physical.Heap = m.Heap, m.Heap
			if o.OnCandidate != nil && physical.Triangles <= 250000 {
				o.OnCandidate(physical)
			}
			v := validateWithCache(s, nil, normMesh, cache)
			t := TopologyOf(normMesh.Position, normMesh.Index)
			if t.Triangles == 0 {
				continue
			}
			d := validateDetailWithCache(s, normMesh, o.DetailSamples, cache)
			local := 0.
			if len(d.WorstBins) > 0 {
				local = d.WorstBins[0].Stats.P95
			}
			fans, winding := ManifoldFans(normMesh.Index, normMesh.Vertices)
			boundaryOK := t.Boundary == ref.Boundary
			if !boundaryOK && o.SourcePrimitiveRoute && primitiveApplied {
				// A validated canonical primitive replay can change the number of
				// boundary edges while preserving the exact boundary loops/Euler.
				boundaryOK = sourceBoundaryLoopCount(Scan{Position: normMesh.Position, Index: normMesh.Index}) ==
					sourceBoundaryLoopCount(Scan{Position: q.Position, Index: q.Index})
			}
			if !boundaryOK && planarStats != nil && (o.SourcePlanarRegions || o.SourceFeatureGraph || (o.SourceMixedTrim && mixedApplied)) {
				// The opt-in planar fast path may collapse verified exact collinear or
				// tolerance-bounded free-boundary chains; boundary loop count, Euler,
				// components and all manifold/crossing gates still must match.
				boundaryOK = sourceBoundaryLoopCount(Scan{Position: normMesh.Position, Index: normMesh.Index}) ==
					sourceBoundaryLoopCount(Scan{Position: q.Position, Index: q.Index})
			}
			topologyOK := fans == 0 && winding == 0 && refFans == 0 && refWinding == 0 && ref.NonManifold == 0 && ref.Degenerate == 0 && ref.DuplicateFaces == 0 && t.NonManifold == 0 && t.Degenerate == 0 && t.DuplicateFaces == 0 && v.Crossings == 0 && t.Components == ref.Components && t.Euler == ref.Euler && boundaryOK
			if original.Boundary == 0 && ref.Boundary != 0 {
				topologyOK = false
			}
			// Check the actual float32 output (including illegal contacts at
			// shared vertices and edges) on direct and repaired paths alike.
			if topologyOK && len(seamPairs(makeTree(physical.Position, physical.Index), 1, 0)) > 0 {
				v.Crossings++
				topologyOK = false
			}
			dim := CompareDimensions(s, normMesh, tr, o.Tolerance)
			vol := CompareVolume(s, normMesh, original, t, refFans, refWinding, fans, winding, max(0, sourceCrossings)+v.Crossings, tr, o.Tolerance)
			accuracy := dim.Applicable && dim.Passed && (!vol.Applicable || vol.Passed) && d.Area.P95 <= o.Tolerance && d.ReverseArea.P95 <= o.Tolerance && d.HighCurvature.P95 <= o.Tolerance && local <= o.Tolerance
			pass := topologyOK && accuracy
			v.Passed = pass
			score := d.Area.P95 + d.ReverseArea.P95 + d.HighCurvature.P95 + local + dim.MaxError/tr.Scale
			if vol.Applicable {
				score += vol.EquivalentDisplacement / tr.Scale
			}
			if !topologyOK {
				score += 100 + float64(t.NonManifold+t.Degenerate+t.DuplicateFaces+v.Crossings)*10 + float64(absInt(t.Boundary-ref.Boundary))
			}
			rr.attempts++
			if (pass && !rr.bestPass) || (pass == rr.bestPass && score < bestScore) {
				bestScore = score
				rr.bestFans, rr.bestWinding = fans, winding
				rr.bestDimensions, rr.bestVolume = dim, vol
				rr.best, rr.bd, rr.bv, rr.bt, rr.bestPass, rr.before, rr.maxMove, rr.selected, rr.solveMS = physical, d, v, t, pass, old, move, w, duration
			}
		}
		return rr
	}
	rr := reduce(base, locked, guards)
	wholeModelFallback := false
	if structuredChanged && (rr.best.Triangles == 0 || rr.best.Triangles > o.Target || !rr.bestPass) {
		// Accept only a validated whole-model structured candidate; otherwise
		// restore the pre-structured base and rerun the established guarded path.
		wholeModelFallback = true
		base = preStructuredBase
		locked = preStructuredLocked
		if filletReport.Structured != nil {
			fr := &StructuredFilletReport{Strips: append([]StructuredStripReport(nil), filletReport.Structured.Strips...), InputTriangles: base.Triangles,
				OutputTriangles: base.Triangles, Fallback: true, FallbackReason: "whole-model target or geometry gate failed; reverted to pre-structured base"}
			for i := range fr.Strips {
				if fr.Strips[i].Accepted {
					fr.Strips[i].Accepted = false
					fr.Strips[i].Reason = "reverted by whole-model validation"
				}
				fr.Rejected++
			}
			fr.Replaced = 0
			filletReport.Structured = fr
		}
		guards = circularFaceGuards(base, filletReport)
		featureGraph = buildFG()
		rr = reduce(base, locked, guards)
	}
	_ = wholeModelFallback
	best := rr.best
	bd := rr.bd
	bv := rr.bv
	bt := rr.bt
	bestPass := rr.bestPass
	bestFans, bestWinding := rr.bestFans, rr.bestWinding
	bestDimensions := rr.bestDimensions
	bestVolume := rr.bestVolume
	before := rr.before
	maxMove, selected, solveMS := rr.maxMove, rr.selected, rr.solveMS
	attempts := rr.attempts
	if best.Triangles == 0 {
		return out, fmt.Errorf("no source-detail surface")
	}
	normBest := best
	normBest.Position = append([]float64(nil), best.Position...)
	for i := range normBest.Position {
		normBest.Position[i] = (normBest.Position[i] - tr.Center[i%3]) / tr.Scale
	}
	occupancy := compareOccupancyWithCache(s, normBest, tr, bestVolume, 32, cache)
	if featureGraph != nil {
		finalizeFeatureGraph(featureGraph, s, normBest, bd.Area.P95, bd.HighCurvature.P95, o.Target, bestPass)
	}
	var stl bytes.Buffer
	if e := WriteSTL(&stl, best); e != nil {
		return out, e
	}
	if filletReport != nil {
		finishCircularFlatAudit(filletReport, normBest, o.SourceCircularMaxFlat/tr.Scale, o.SourceCircularFlatPercent)
	}
	warnings := []string{"Source-detail simplification preserves source triangles rather than reconstructing splines; STL export only, no DSH curve recipe."}
	if filletReport != nil && filletReport.FlatRequested && !filletReport.FlatTargetMet {
		warnings = append(warnings, "Requested circular flat length was not verified on every detected feature; this candidate is provisional for that constraint.")
	}
	if original != ref {
		warnings = append(warnings, "Input exact duplicates and collinear seam defects were cleaned; topology is compared to cleaned input and distance to original.")
	}
	if bestFans > 0 || bestWinding > 0 {
		warnings = append(warnings, "Disconnected vertex fans or inconsistent winding remain; touching solids may need separation or a finite-width connection.")
	}
	if !bestDimensions.Passed {
		warnings = append(warnings, "Source/output axis bounds or spans exceed the declared error goal.")
	}
	if bestVolume.Applicable && !bestVolume.Passed {
		warnings = append(warnings, "Enclosed volume drift exceeds the declared surface-equivalent tolerance.")
	}
	if !bestPass {
		warnings = append(warnings, "Provisional: topology or surface-error gate failed. Inspect before use.")
	}
	if ref.Boundary > 0 {
		warnings = append(warnings, "Source has open boundaries. No automatic cap or hole fill was applied.")
	}
	if best.Triangles > o.Target {
		warnings = append(warnings, "Collapse guards stopped above the triangle target.")
	}
	out = BuildResult{Mesh: best, STL: stl.Bytes(), Report: BuildReport{SourcePlacement: best.Placement, SourceHeap: best.Heap, SourcePlanar: planarStats, SourceCircularFillets: filletReport, SourceFeatureGraph: featureGraph, SourcePrimitiveRoute: primitiveRoute, SourceMixedTrim: mixedReport, SourceInputCrossings: sourceCrossings, Dimensions: bestDimensions, Volume: bestVolume, Occupancy: occupancy, Mode: "source-detail", Input: original, Output: bt, Validation: bv, Detail: bd, Passed: bestPass, Warnings: warnings, Transform: tr, SourceUnitsP95: bd.Area.P95 * tr.Scale, NormalizedTolerance: o.Tolerance, Attempts: attempts, SolveMS: solveMS, ElapsedMS: float64(time.Since(start)) / 1e6, STLBytes: stl.Len(), TriangleGoal: o.Target, SourceUnitGoal: o.Tolerance * tr.Scale, MeasurementTopology: ref, Options: o, SourcePinchedVertices: refFans, SourceWindingErrors: refWinding, OutputPinchedVertices: bestFans, OutputWindingErrors: bestWinding, SourceCrossingsBefore: before, SourceRepairMaxMove: maxMove * tr.Scale, SourceSelectedWeight: selected}}
	finalizeBuildFlags(&out)
	out.Source = sourcePreview(s, tr, original)
	// For an actual feature-route change, compare the old guarded source path
	// using the SAME prepared/repaired source, not a second repair pass.
	if !primitiveApplied && !o.sourceSkipFeatureComparison && (o.SourceCircularStructured || o.SourceFeatureGraph || o.SourceCircularSelect) && (structuredChanged || (o.SourceFeatureGraph && planarStats != nil && planarStats.ReplacedComponents > 0) || (o.SourceCircularSelect && filletReport != nil && len(filletReport.Rings)+len(filletReport.Coaxial) > 0)) {
		baselineO := o
		baselineO.SourceCircularStructured = false
		baselineO.SourceConcentricFacets = false
		baselineO.SourceFeatureGraph = false
		baselineO.SourceCircularSelect = false
		baselineO.sourceCircularMask = nil
		baselineO.sourceSkipFeatureComparison = false
		// Both experimental modes activate existing circular detection and heap
		// guards; preserve those for the comparison.
		baselineO.SourceCoaxialFillets = true
		baselineO.SourceCircularFilletBands = true
		baseline, err := buildSourceDetailPrepared(baselineO, prep, cache)
		if err == nil {
			if o.SourceCircularSelect {
				buildHybrid := func(mask map[string]bool) (BuildResult, error) {
					ho := o
					ho.SourceCircularSelect = false
					ho.SourceCircularStructured = true
					ho.sourceCircularMask = mask
					ho.sourceSkipFeatureComparison = true
					return buildSourceDetailPrepared(ho, prep, cache)
				}
				chosen, selection := runCircularSelection(o, tr, preStructuredBase, out, baseline, filletReport, o.Tolerance*tr.Scale, buildHybrid)
				chosen.Report.SourceCircularSelection = selection
				chosen.Report.ElapsedMS = float64(time.Since(start)) / 1e6
				return chosen, nil
			}
			cand, guard := featureCandidateMetrics(out.Report), featureCandidateMetrics(baseline.Report)
			use, why := preferFeatureCandidate(cand, guard, o.Tolerance*tr.Scale)
			sel := "feature"
			if !use {
				sel = "guarded"
			}
			compare := &SourceFeatureComparison{Selected: sel, Reason: why, Candidate: cand, Guarded: guard}
			if !use {
				baseline.Report.Options = o
				baseline.Report.Warnings = append(baseline.Report.Warnings, "Feature candidate reverted to guarded source-detail output: "+why)
				baseline.Report.SourceFeatureComparison = compare
				baseline.Report.ElapsedMS = float64(time.Since(start)) / 1e6
				baseline.Report.Attempts += out.Report.Attempts
				return baseline, nil
			}
			out.Report.SourceFeatureComparison = compare
			out.Report.ElapsedMS = float64(time.Since(start)) / 1e6
			out.Report.Attempts += baseline.Report.Attempts
		}
	}
	// A primitive route is a new opt-in candidate, never a replacement for the
	// established path. Compare it against the same prepared source with the
	// primitive switch off and keep the guarded result unless the primitive
	// candidate passes the existing geometry/target gates without regressing
	// measured whole-mesh error.
	if primitiveApplied && primitiveRoute != nil {
		baselineO := o
		baselineO.SourcePrimitiveRoute = false
		baseline, err := buildSourceDetailPrepared(baselineO, prep, cache)
		if err == nil {
			cand, guard := featureCandidateMetrics(out.Report), featureCandidateMetrics(baseline.Report)
			use, why := preferFeatureCandidate(cand, guard, o.Tolerance*tr.Scale)
			sel := "feature"
			if !use {
				sel = "guarded"
			}
			compare := &SourceFeatureComparison{Selected: sel, Reason: why, Candidate: cand, Guarded: guard}
			if !use {
				primitiveRoute.Applied = false
				primitiveRoute.Fallback = true
				primitiveRoute.FallbackReason = "whole-model comparison selected guarded path: " + why
				for i := range primitiveRoute.Selections {
					primitiveRoute.Selections[i].Selected = false
					if primitiveRoute.Selections[i].Note != "" {
						primitiveRoute.Selections[i].Note += "; "
					}
					primitiveRoute.Selections[i].Note += "reverted by whole-model comparison"
				}
				baseline.Report.Options = o
				baseline.Report.SourcePrimitiveRoute = primitiveRoute
				baseline.Report.Warnings = append(baseline.Report.Warnings, "Primitive route reverted to guarded source-detail output: "+why)
				baseline.Report.SourceFeatureComparison = compare
				baseline.Report.ElapsedMS = float64(time.Since(start)) / 1e6
				baseline.Report.Attempts += out.Report.Attempts
				return baseline, nil
			}
			out.Report.SourceFeatureComparison = compare
			out.Report.ElapsedMS = float64(time.Since(start)) / 1e6
			out.Report.Attempts += baseline.Report.Attempts
		}
	}
	// The mixed-surface fixed-trim route is an independent candidate. Compare
	// it with the same prepared source and the mixed switch off; only keep the
	// candidate when the existing target/geometry and whole-model gates agree.
	if mixedApplied && mixedReport != nil && !o.sourceSkipFeatureComparison {
		baselineO := o
		baselineO.SourceMixedTrim = false
		baselineO.sourceSkipFeatureComparison = true
		baseline, err := buildSourceDetailPrepared(baselineO, prep, cache)
		if err == nil {
			cand, guard := featureCandidateMetrics(out.Report), featureCandidateMetrics(baseline.Report)
			use, why := preferFeatureCandidate(cand, guard, o.Tolerance*tr.Scale)
			sel := "feature"
			if !use {
				sel = "guarded"
			}
			compare := &SourceFeatureComparison{Selected: sel, Reason: why, Candidate: cand, Guarded: guard}
			if !use {
				mixedReport.Applied = false
				mixedReport.Fallback = true
				mixedReport.FallbackReason = "whole-model comparison selected guarded path: " + why
				baseline.Report.Options = o
				baseline.Report.SourceMixedTrim = mixedReport
				baseline.Report.Warnings = append(baseline.Report.Warnings, "Mixed-trim candidate reverted to guarded source-detail output: "+why)
				baseline.Report.SourceFeatureComparison = compare
				baseline.Report.ElapsedMS = float64(time.Since(start)) / 1e6
				baseline.Report.Attempts += out.Report.Attempts
				return baseline, nil
			}
			out.Report.SourceMixedTrim = mixedReport
			out.Report.SourceFeatureComparison = compare
			out.Report.ElapsedMS = float64(time.Since(start)) / 1e6
			out.Report.Attempts += baseline.Report.Attempts
		}
	}
	return out, nil
}

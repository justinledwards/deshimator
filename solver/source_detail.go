package solver

import (
	"bytes"
	"fmt"
	"math"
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
				q[k] = float64(float32(m.Position[3*v+k]*t.Scale + t.Center[k]))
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

// BuildSourceDetail is intentionally separate from the DSHM2 curve-only
// reconstruction. It simplifies the input surface, not a sampled field.
func BuildSourceDetail(input Scan, o BuildOptions) (BuildResult, error) {
	start := time.Now()
	direct, err := buildSourceDetail(input, o)
	if err != nil || o.SkipSourceUnfold {
		return direct, err
	}
	info := &direct.Report
	// Only investigate closed inputs with evidence of defects. Intentional
	// open surfaces, clean inputs, and ordinary spline packs are unchanged.
	suspect := info.ReferenceDefective || info.Input.NonManifold > 0 || info.SourcePinchedVertices > 0 || info.SourceWindingErrors > 0
	if info.Input.Boundary != 0 || !suspect {
		return direct, nil
	}
	refuse := func(reason string) (BuildResult, error) {
		info.Passed = false
		info.Validation.Passed = false
		info.GeometryPassed = false
		info.Accepted = false
		info.ReferenceDefective = true
		info.ElapsedMS = float64(time.Since(start)) / 1e6
		info.Warnings = append(info.Warnings, "Automatic bounded unfolding refused; source-detail candidate is diagnostic only. "+reason)
		return direct, nil
	}
	fixed, e := RepairSourceFolds(input, min(20000, info.Options.DetailSamples))
	if e != nil {
		return refuse(e.Error())
	}
	info.SourceUnfold = &fixed.Report
	if fixed.Report.Folds == nil {
		return refuse("No verification record.")
	}
	if !fixed.Report.Folds.Verified {
		return refuse(fixed.Report.Folds.Rejection)
	}
	// Read the repaired mesh as a new measured reference. Preserve the user's
	// original tolerance and all independent gates; never claim raw validity.
	candidate, e := buildSourceDetail(Scan{Position: fixed.Mesh.Position, Index: fixed.Mesh.Index}, o)
	if e != nil {
		return refuse(e.Error())
	}
	if !candidate.Report.GeometryPassed {
		return refuse("Reduction of the verified repair did not meet its geometry gates.")
	}
	// Validate the final written-coordinate mesh with the stronger intersection
	// predicate too, including illegal contacts at shared vertices/edges.
	if len(seamPairs(makeTree(candidate.Mesh.Position, candidate.Mesh.Index), 1, 0)) != 0 {
		return refuse("Reduced candidate has an illegal exact intersection or contact.")
	}
	raw, tr, e := Normalize(input)
	if e != nil {
		return refuse(e.Error())
	}
	normalized := candidate.Mesh
	normalized.Position = append([]float64(nil), candidate.Mesh.Position...)
	for i, v := range normalized.Position {
		normalized.Position[i] = (v - tr.Center[i%3]) / tr.Scale
	}
	tol := info.SourceUnitGoal / tr.Scale
	d := ValidateDetail(raw, normalized, info.Options.DetailSamples)
	dim := CompareDimensions(raw, normalized, tr, tol)
	local := 0.
	if len(d.WorstBins) > 0 {
		local = d.WorstBins[0].Stats.P95
	}
	if !dim.Applicable || !dim.Passed || max(d.Area.P95, d.ReverseArea.P95, d.HighCurvature.P95, local) > tol {
		return refuse("Reduction did not meet the original surface/axis error gates.")
	}
	p := &candidate.Report
	p.SourceUnfold = &fixed.Report
	p.OriginalDetail = &d
	p.OriginalDimensions = &dim
	p.Input = info.Input
	p.SourceInputCrossings = info.SourceInputCrossings
	p.ReferenceDefective = true
	p.SourceUnitsP95 = d.Area.P95 * tr.Scale
	p.ElapsedMS = float64(time.Since(start)) / 1e6
	p.Warnings = append(p.Warnings, "Automatic bounded unfolding verified before source-detail reduction. Geometry and volume assessed against repaired reference; independent original-surface and axis errors also pass. Original reference was defective, no strict raw-reference acceptance or DSH.")
	candidate.Source = direct.Source
	finalizeBuildFlags(&candidate)
	return candidate, nil
}

func buildSourceDetail(input Scan, o BuildOptions) (BuildResult, error) {
	start := time.Now()
	var out BuildResult
	s, tr, e := Normalize(input)
	if e != nil {
		return out, e
	}
	original := TopologyOf(s.Position, s.Index)
	q := CleanSourceSurface(s)
	ref := TopologyOf(q.Position, q.Index)
	if ref.Triangles == 0 {
		return out, fmt.Errorf("source has no valid surface triangles")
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
			return out, fmt.Errorf("non-finite source-detail settings")
		}
	}
	if o.Target < 1 || o.Target > 2000000 || o.DetailSamples < 1000 || o.DetailSamples > 100000 || o.Tolerance <= 0 || o.Tolerance > 100 || o.AbsoluteTolerance < 0 || o.SourceCollapseError < .001 || o.SourceCollapseError > 1 || o.SourceFeatureAngle < 1 || o.SourceFeatureAngle > 179 || o.SourceFeatureWeight < 0 || o.SourceFeatureWeight > 20 || o.SourceRepairLimit < 0 || o.SourceRepairLimit > .5 {
		return out, fmt.Errorf("source-detail settings outside supported range")
	}
	// For large invalid inputs, don't launch costly repair on arbitrary holes.
	// Keep their topology visible as provisional rather than inventing geometry.
	refFans, refWinding := ManifoldFans(q.Index, len(q.Position)/3)
	sourceCrossings := -1
	if closedForVolume(original) && refFans == 0 && refWinding == 0 {
		sourceCrossings = makeTree(s.Position, s.Index).crossings()
	}
	base := Mesh{Position: q.Position, Index: q.Index, Vertices: len(q.Position) / 3, Triangles: len(q.Index) / 3}
	weights := []float64{0}
	if o.SourceFeatureWeight > 0 {
		weights = append(weights, o.SourceFeatureWeight)
	}
	bestScore := math.Inf(1)
	var best Mesh
	var bd DetailReport
	var bv Validation
	var bt Topology
	var bestPass bool
	var bestFans, bestWinding int
	var bestDimensions DimensionReport
	var bestVolume VolumeReport
	var before int
	var maxMove, selected, solveMS float64
	attempts := 0
	for _, w := range weights {
		tic := time.Now()
		m := Simplify(base, SimplifyConfig{Rounds: 180, MaxTriangles: o.Target, MaxError: o.SourceCollapseError, MaxEdge: 40, MinDot: .92, FeatureAngle: o.SourceFeatureAngle, FeatureWeight: w})
		if m.Triangles == 0 {
			continue
		}
		old := makeTree(m.Position, m.Index).crossings()
		move := 0.
		if old > 0 && old <= 128 && o.SourceRepairLimit > 0 {
			adjusted, _, _, d := UntangleLocal(Scan{Position: m.Position, Index: m.Index}, min(o.SourceRepairLimit, o.Tolerance))
			m.Position = adjusted.Position
			move = d
		}
		duration := float64(time.Since(tic)) / 1e6
		normMesh, physical := roundTripSourceMesh(m, tr)
		v := Validate(s, nil, normMesh)
		t := TopologyOf(normMesh.Position, normMesh.Index)
		if t.Triangles == 0 {
			continue
		}
		d := ValidateDetail(s, normMesh, o.DetailSamples)
		local := 0.
		if len(d.WorstBins) > 0 {
			local = d.WorstBins[0].Stats.P95
		}
		fans, winding := ManifoldFans(normMesh.Index, normMesh.Vertices)
		topologyOK := fans == 0 && winding == 0 && refFans == 0 && refWinding == 0 && ref.NonManifold == 0 && ref.Degenerate == 0 && ref.DuplicateFaces == 0 && t.NonManifold == 0 && t.Degenerate == 0 && t.DuplicateFaces == 0 && v.Crossings == 0 && t.Components == ref.Components && t.Euler == ref.Euler && t.Boundary == ref.Boundary
		// A source that appeared closed before cleanup may not be treated as an
		// intentional open surface if unresolved holes are exposed.
		if original.Boundary == 0 && ref.Boundary != 0 {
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
		attempts++
		if (pass && !bestPass) || (pass == bestPass && score < bestScore) {
			bestScore = score
			bestFans, bestWinding = fans, winding
			bestDimensions, bestVolume = dim, vol
			best, bd, bv, bt, bestPass, before, maxMove, selected, solveMS = physical, d, v, t, pass, old, move, w, duration
		}
	}
	if best.Triangles == 0 {
		return out, fmt.Errorf("no source-detail surface")
	}
	normBest := best
	normBest.Position = append([]float64(nil), best.Position...)
	for i := range normBest.Position {
		normBest.Position[i] = (normBest.Position[i] - tr.Center[i%3]) / tr.Scale
	}
	occupancy := CompareOccupancy(s, normBest, tr, bestVolume, 32)
	var stl bytes.Buffer
	if e = WriteSTL(&stl, best); e != nil {
		return out, e
	}
	warnings := []string{"Source-detail simplification preserves source triangles rather than reconstructing splines; STL export only, no DSH curve recipe."}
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
	out = BuildResult{Mesh: best, STL: stl.Bytes(), Report: BuildReport{SourceInputCrossings: sourceCrossings, Dimensions: bestDimensions, Volume: bestVolume, Occupancy: occupancy, Mode: "source-detail", Input: original, Output: bt, Validation: bv, Detail: bd, Passed: bestPass, Warnings: warnings, Transform: tr, SourceUnitsP95: bd.Area.P95 * tr.Scale, NormalizedTolerance: o.Tolerance, Attempts: attempts, SolveMS: solveMS, ElapsedMS: float64(time.Since(start)) / 1e6, STLBytes: stl.Len(), TriangleGoal: o.Target, SourceUnitGoal: o.Tolerance * tr.Scale, MeasurementTopology: ref, Options: o, SourcePinchedVertices: refFans, SourceWindingErrors: refWinding, OutputPinchedVertices: bestFans, OutputWindingErrors: bestWinding, SourceCrossingsBefore: before, SourceRepairMaxMove: maxMove * tr.Scale, SourceSelectedWeight: selected}}
	finalizeBuildFlags(&out)
	// Indexed source preview; keep the browser response bounded.
	if original.Triangles <= 250000 {
		p := append([]float64(nil), s.Position...)
		for i, x := range p {
			p[i] = x*tr.Scale + tr.Center[i%3]
		}
		out.Source = &Mesh{Position: p, Index: s.Index, Vertices: len(p) / 3, Triangles: len(s.Index) / 3}
	}
	return out, nil
}

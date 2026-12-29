package solver

import (
	"bytes"
	"compress/gzip"
	"fmt"
	"io"
	"strings"
	"time"
)

// ComponentReport records independent per-component reconstruction and
// validation status. Distances and bounds in Dimensions/Volume/Detail are
// physical source units; topology/validation counts are exact for the decoded
// component.
type ComponentReport struct {
	Index                 int
	InputTriangles        int
	OutputTriangles       int
	Target                int
	InputShare            float64
	Mode                  string
	SubRecipeMagic        string
	SubRecipeBytes        int
	Transform             RigidTransform
	Input, Output         Topology
	Dimensions            DimensionReport
	Volume                VolumeReport
	Validation            Validation
	Detail                DetailReport
	SourcePinchedVertices int
	SourceWindingErrors   int
	OutputPinchedVertices int
	OutputWindingErrors   int
	SourceCrossings       int
	OutputCrossings       int
	SourceUnitsP95        float64
	WorstLocalP95         float64
	SourceUnitGoal        float64
	GeometryPassed        bool
	TargetMet             bool
	Reduced               bool
	Accepted              bool
	Warnings              []string
	ComponentMS           float64
}

// ComponentSummary reports whole-model independent-component gates, summed
// signed volume and cross-component checks.
type ComponentSummary struct {
	Count                       int
	InputTriangles              int
	OutputTriangles             int
	RequestedTarget             int
	AllocatedTargetSum          int
	TargetAllocationFeasible    bool
	AllComponentsGeometryPassed bool
	CombinedGeometryPassed      bool
	ComponentCountMatched       bool
	InputComponents             int
	OutputComponents            int
	InputEuler                  int
	OutputEuler                 int
	InputBoundsMin              Vec
	InputBoundsMax              Vec
	OutputBoundsMin             Vec
	OutputBoundsMax             Vec
	SummedInputVolume           float64
	SummedOutputVolume          float64
	VolumeDelta                 float64
	VolumeRelativeChangePercent float64
	CrossComponentCrossings     int
	CombinedCrossings           int
	WorstComponentLocalP95      float64
	CombinedWorstLocalP95       float64
	MaxComponentBoundsError     float64
}

type componentMetrics struct {
	InputTopology       Topology
	OutputTopology      Topology
	Dimensions          DimensionReport
	Volume              VolumeReport
	Validation          Validation
	Detail              DetailReport
	SourceFans          int
	SourceWinding       int
	OutputFans          int
	OutputWinding       int
	SourceCrossings     int
	OutputCrossings     int
	SourceUnitsP95      float64
	WorstLocalP95       float64
	NormalizedTolerance float64
	GeometryPassed      bool
}

type componentBuildOutcome struct {
	SubRecipeBytes []byte
	Mode           string
	Magic          string
	Warnings       []string
	Attempts       int
	Curves         int
	Controls       int
	Metrics        componentMetrics
	ComponentMS    float64
}

// roundTripPhysicalMesh models the exact float32 precision and exact-position
// welding used by binary STL output/loading, then maps the rounded physical
// mesh into tr's normalized coordinate frame.
func roundTripPhysicalMesh(m Mesh, tr CoordinateTransform) (Mesh, Mesh, error) {
	if tr.Scale <= 0 || !finite(tr.Scale) {
		return Mesh{}, Mesh{}, fmt.Errorf("invalid coordinate transform")
	}
	p := make([]Vec, 0, len(m.Position)/3)
	idx := make([]int, 0, len(m.Index))
	lookup := map[Vec]int{}
	for i := 0; i < len(m.Index); i += 3 {
		for j := 0; j < 3; j++ {
			v := m.Index[i+j]
			if v < 0 || 3*v+2 >= len(m.Position) {
				return Mesh{}, Mesh{}, fmt.Errorf("invalid mesh index")
			}
			var q Vec
			for k := 0; k < 3; k++ {
				q[k] = float64(float32(m.Position[3*v+k]))
			}
			id, ok := lookup[q]
			if !ok {
				id = len(p)
				lookup[q] = id
				p = append(p, q)
			}
			idx = append(idx, id)
		}
	}
	phys := Mesh{Position: make([]float64, 0, 3*len(p)), Index: idx, Vertices: len(p), Triangles: len(idx) / 3}
	for _, q := range p {
		phys.Position = append(phys.Position, q[0], q[1], q[2])
	}
	norm := phys
	norm.Position = append([]float64(nil), phys.Position...)
	for i, x := range norm.Position {
		norm.Position[i] = (x - tr.Center[i%3]) / tr.Scale
	}
	return norm, phys, nil
}

// evaluateComponent independently validates a reconstructed component mesh
// (physical world coordinates) against the original raw component scan.
func evaluateComponent(raw Scan, physical Mesh, detailSamples int, absoluteGoal float64) (componentMetrics, error) {
	var out componentMetrics
	cs, ctr, e := Normalize(raw)
	if e != nil {
		return out, e
	}
	cnorm, _, e := roundTripPhysicalMesh(physical, ctr)
	if e != nil {
		return out, e
	}
	if !finite(absoluteGoal) || absoluteGoal <= 0 {
		return out, fmt.Errorf("invalid component absolute tolerance")
	}
	cTol := absoluteGoal / ctr.Scale
	out.NormalizedTolerance = cTol
	out.InputTopology = TopologyOf(cs.Position, cs.Index)
	out.OutputTopology = TopologyOf(cnorm.Position, cnorm.Index)
	out.SourceFans, out.SourceWinding = ManifoldFans(cs.Index, len(cs.Position)/3)
	out.OutputFans, out.OutputWinding = ManifoldFans(cnorm.Index, cnorm.Vertices)
	out.SourceCrossings = makeTree(cs.Position, cs.Index).crossings()
	out.Validation = Validate(cs, nil, cnorm)
	out.OutputCrossings = out.Validation.Crossings
	out.Detail = ValidateDetail(cs, cnorm, detailSamples)
	out.Dimensions = CompareDimensions(cs, cnorm, ctr, cTol)
	out.Volume = CompareVolume(cs, cnorm, out.InputTopology, out.OutputTopology, out.SourceFans, out.SourceWinding, out.OutputFans, out.OutputWinding, out.Validation.Crossings, ctr, cTol)
	worst := 0.
	for _, bin := range out.Detail.WorstBins {
		worst = max(worst, bin.Stats.P95)
	}
	out.SourceUnitsP95 = out.Detail.Area.P95 * ctr.Scale
	out.WorstLocalP95 = worst * ctr.Scale
	topologyOK := out.InputTopology.Components == 1 && out.InputTopology.Boundary == 0 && out.InputTopology.NonManifold == 0 && out.InputTopology.Degenerate == 0 && out.InputTopology.DuplicateFaces == 0 &&
		out.OutputTopology.Components == 1 && out.OutputTopology.Euler == out.InputTopology.Euler && out.OutputTopology.Boundary == 0 && out.OutputTopology.NonManifold == 0 && out.OutputTopology.Degenerate == 0 && out.OutputTopology.DuplicateFaces == 0 &&
		out.SourceFans == 0 && out.SourceWinding == 0 && out.OutputFans == 0 && out.OutputWinding == 0 && out.SourceCrossings == 0 && out.OutputCrossings == 0
	accuracyOK := out.Dimensions.Applicable && out.Dimensions.Passed && out.Volume.Applicable && out.Volume.Passed &&
		out.Detail.Area.P95 <= cTol && out.Detail.ReverseArea.P95 <= cTol && out.Detail.HighCurvature.P95 <= cTol && worst <= cTol
	out.GeometryPassed = topologyOK && accuracyOK
	return out, nil
}

func translateScan(s Scan, delta Vec) Scan {
	out := Scan{Position: append([]float64(nil), s.Position...), Index: append([]int(nil), s.Index...)}
	if len(s.Normals) > 0 {
		out.Normals = append([]float64(nil), s.Normals...)
	}
	for i := 0; i+2 < len(out.Position); i += 3 {
		out.Position[i] += delta[0]
		out.Position[i+1] += delta[1]
		out.Position[i+2] += delta[2]
	}
	return out
}

func gunzipRecipe(data []byte) ([]byte, error) {
	gz, e := gzip.NewReader(bytes.NewReader(data))
	if e != nil {
		return nil, e
	}
	defer gz.Close()
	return io.ReadAll(gz)
}

func buildOneComponent(local, rawComp Scan, tr RigidTransform, target int, absGoal float64, detailSamples int, globalOpts BuildOptions) (componentBuildOutcome, error) {
	start := time.Now()
	op := globalOpts
	op.AutoStructural = false
	op.SourceDetail = false
	op.CurvatureOnly = false
	op.Target = target
	op.AbsoluteTolerance = absGoal
	op.RelativeTolerance = 0
	op.Tolerance = 0
	op.DetailSamples = detailSamples
	if op.Attempts == 0 {
		op.Attempts = 4
	}
	var failures []string
	tryCandidate := func(mode string, res BuildResult, buildErr error) (componentBuildOutcome, bool) {
		if buildErr != nil {
			failures = append(failures, mode+": "+buildErr.Error())
			return componentBuildOutcome{}, false
		}
		world := tr.ApplyToMesh(res.Mesh)
		met, e := evaluateComponent(rawComp, world, detailSamples, absGoal)
		if e != nil {
			failures = append(failures, mode+": "+e.Error())
			return componentBuildOutcome{}, false
		}
		if !met.GeometryPassed {
			failures = append(failures, mode+": candidate failed independent component geometry gates")
			return componentBuildOutcome{}, false
		}
		rawSub, e := gunzipRecipe(res.DSH)
		if e != nil {
			failures = append(failures, mode+": "+e.Error())
			return componentBuildOutcome{}, false
		}
		if !allowedSubRecipeMagic(rawSub) {
			failures = append(failures, mode+": unsupported stored sub-recipe magic")
			return componentBuildOutcome{}, false
		}
		warnings := append([]string(nil), res.Report.Warnings...)
		return componentBuildOutcome{
			SubRecipeBytes: rawSub,
			Mode:           res.Report.Mode,
			Magic:          subRecipeMagicName(rawSub),
			Warnings:       warnings,
			Attempts:       res.Report.Attempts,
			Curves:         res.Report.Curves,
			Controls:       res.Report.Controls,
			Metrics:        met,
			ComponentMS:    float64(time.Since(start).Microseconds()) / 1000,
		}, true
	}
	structurals := []struct {
		name  string
		build func(Scan, BuildOptions) (BuildResult, error)
	}{
		{"straight-extrusion", BuildStraightExtrusion},
		{"stepped-prismatic", BuildSteppedPrismatic},
		{"surface-of-revolution", BuildSurfaceOfRevolution},
		{"curved-sweep", BuildCurvedSweep},
		{"variable-sweep", BuildVariableSweep},
	}
	sourceTriangles := len(local.Index) / 3
	for _, fam := range structurals {
		res, e := fam.build(local, op)
		// Sweep builders enforce the requested budget as part of their own
		// acceptance. In component mode a geometry-valid component must still
		// be reportable when the allocated budget is too low (TargetMet=false),
		// so retry a failed sweep geometry-first without changing the overall
		// target gates.
		if e != nil && op.Target < sourceTriangles && (fam.name == "curved-sweep" || fam.name == "variable-sweep") {
			rop := op
			rop.Target = max(op.Target, sourceTriangles)
			if r2, e2 := fam.build(local, rop); e2 == nil {
				res, e = r2, e2
			}
		}
		if out, ok := tryCandidate(fam.name, res, e); ok {
			return out, nil
		}
	}
	// General curve-field fallback per component; it still stores only a
	// source-free DSHM2/DSHM3 curve recipe.
	op.AutoStructural = false
	res, e := Build(local, op)
	if out, ok := tryCandidate("curve-field", res, e); ok {
		return out, nil
	}
	return componentBuildOutcome{}, fmt.Errorf("no verified source-free reconstruction passed independent gates (%s)", strings.Join(failures, "; "))
}

// BuildIndependentComponents detects disjoint closed components and returns a
// composite source-free DSHC1 reconstruction. Single-component input should
// continue through the normal Build path unchanged.
func BuildIndependentComponents(input Scan, o BuildOptions) (BuildResult, error) {
	analysis := AnalyzeConnectedComponents(input)
	if analysis.Count <= 1 {
		return BuildResult{}, fmt.Errorf("independent component reconstruction requires multiple components")
	}
	return buildIndependentComponents(input, o, analysis)
}

func buildIndependentComponents(input Scan, o BuildOptions, analysis ComponentAnalysis) (BuildResult, error) {
	start := time.Now()
	var out BuildResult
	if !analysis.Supported {
		return out, fmt.Errorf("%s", analysis.Rejection)
	}
	n := len(analysis.Components)
	if n < 2 {
		return out, fmt.Errorf("independent component reconstruction requires multiple components")
	}
	if o.SourceDetail {
		return out, fmt.Errorf("independent components do not support source-detail mode")
	}
	if o.CurvatureOnly {
		return out, fmt.Errorf("independent components require structural or curve-field reconstruction")
	}
	if !finite(o.RelativeTolerance) || o.RelativeTolerance < 0 || !finite(o.AbsoluteTolerance) || o.AbsoluteTolerance < 0 {
		return out, fmt.Errorf("invalid component tolerance")
	}
	if o.RelativeTolerance > 0 && o.AbsoluteTolerance == 0 {
		o.AbsoluteTolerance = o.RelativeTolerance * IntrinsicExtent(input)
		if o.AbsoluteTolerance <= 0 {
			return out, fmt.Errorf("cannot determine intrinsic extent for component goal")
		}
	}
	gscan, gtr, e := Normalize(input)
	if e != nil {
		return out, e
	}
	if o.Tolerance == 0 {
		o.Tolerance = .5
	}
	if !finite(o.Tolerance) || o.Tolerance <= 0 || o.Tolerance > 10 {
		return out, fmt.Errorf("invalid component tolerance")
	}
	var globalTolNorm float64
	if o.AbsoluteTolerance > 0 {
		globalTolNorm = o.AbsoluteTolerance / gtr.Scale
	} else {
		globalTolNorm = o.Tolerance
	}
	globalAbsGoal := globalTolNorm * gtr.Scale
	if !finite(globalAbsGoal) || globalAbsGoal <= 0 || !finite(globalTolNorm) {
		return out, fmt.Errorf("invalid component absolute goal")
	}
	if o.DetailSamples == 0 {
		o.DetailSamples = 20000
	}
	if o.DetailSamples < 1000 || o.DetailSamples > 100000 {
		return out, fmt.Errorf("invalid component detail sample count")
	}
	totalInput := len(input.Index) / 3
	if o.Target <= 0 {
		o.Target = min(10000, max(4, totalInput/8))
	}
	if o.Target < 1 || o.Target > 2000000 {
		return out, fmt.Errorf("invalid component triangle target")
	}
	for _, v := range []float64{o.Spacing, o.Grid, o.Support, o.Tolerance, o.AbsoluteTolerance, o.FitTolerance, o.Quantization, o.Padding, o.CollapseError, o.MinDot, o.AngleX, o.AngleY, o.AngleZ, o.AngleStep, o.PairResidual, o.PairSeparation, o.PairWorsening, o.PairStrength, o.RepairPerimeter, o.TinyComponent, o.PlanarBand, o.PlanarMinArea, o.PlanarMaxEdge, o.PlanarMaxError, o.PlanarGoalUnits} {
		if !finite(v) {
			return out, fmt.Errorf("non-finite component settings")
		}
	}
	weights := make([]int, n)
	weightSum := 0
	for i, info := range analysis.Components {
		weights[i] = info.Triangles
		weightSum += info.Triangles
	}
	targets, allocErr := AllocateComponentTargets(o.Target, weights)
	allocationFeasible := allocErr == nil
	warnings := []string{}
	if allocErr != nil {
		targets = make([]int, n)
		for i := range targets {
			targets[i] = 4
		}
		warnings = append(warnings, fmt.Sprintf("Requested triangle target %d is below the minimum 4 per component for %d components; using the 4-per-component geometry floor (%d total) and reporting TargetMet=false.", o.Target, n, 4*n))
	}
	entries := make([]componentRecipeEntry, n)
	reports := make([]ComponentReport, n)
	var sumCurves, sumControls, sumAttempts int
	var sumSolveMS float64
	for i, info := range analysis.Components {
		anchor := mul(add(info.Bounds.Lo, info.Bounds.Hi), .5)
		local := translateScan(info.Scan, mul(anchor, -1))
		tr := IdentityRigidTransform(anchor)
		target := targets[i]
		outcome, ce := buildOneComponent(local, info.Scan, tr, target, globalAbsGoal, o.DetailSamples, o)
		if ce != nil {
			return out, fmt.Errorf("component %d: %v", i, ce)
		}
		entries[i] = componentRecipeEntry{Transform: tr, SubRecipe: outcome.SubRecipeBytes}
		sumCurves += outcome.Curves
		sumControls += outcome.Controls
		sumAttempts += outcome.Attempts
		sumSolveMS += outcome.ComponentMS
		share := 0.
		if weightSum > 0 {
			share = float64(info.Triangles) / float64(weightSum)
		}
		rep := ComponentReport{
			Index:                 i,
			InputTriangles:        outcome.Metrics.InputTopology.Triangles,
			OutputTriangles:       outcome.Metrics.OutputTopology.Triangles,
			Target:                target,
			InputShare:            share,
			Mode:                  outcome.Mode,
			SubRecipeMagic:        outcome.Magic,
			SubRecipeBytes:        len(outcome.SubRecipeBytes),
			Transform:             tr,
			Input:                 outcome.Metrics.InputTopology,
			Output:                outcome.Metrics.OutputTopology,
			Dimensions:            outcome.Metrics.Dimensions,
			Volume:                outcome.Metrics.Volume,
			Validation:            outcome.Metrics.Validation,
			Detail:                outcome.Metrics.Detail,
			SourcePinchedVertices: outcome.Metrics.SourceFans,
			SourceWindingErrors:   outcome.Metrics.SourceWinding,
			OutputPinchedVertices: outcome.Metrics.OutputFans,
			OutputWindingErrors:   outcome.Metrics.OutputWinding,
			SourceCrossings:       outcome.Metrics.SourceCrossings,
			OutputCrossings:       outcome.Metrics.OutputCrossings,
			SourceUnitsP95:        outcome.Metrics.SourceUnitsP95,
			WorstLocalP95:         outcome.Metrics.WorstLocalP95,
			SourceUnitGoal:        globalAbsGoal,
			GeometryPassed:        outcome.Metrics.GeometryPassed,
			Warnings:              outcome.Warnings,
			ComponentMS:           outcome.ComponentMS,
		}
		reports[i] = rep
	}
	raw, e := encodeComponentContainerRaw(entries)
	if e != nil {
		return out, e
	}
	decoded, componentMeshes, _, e := decodeComponentContainerRaw(raw)
	if e != nil {
		return out, fmt.Errorf("composite recipe self-decode failed: %v", e)
	}
	if len(componentMeshes) != n {
		return out, fmt.Errorf("composite recipe self-decode returned %d components, expected %d", len(componentMeshes), n)
	}
	// Re-evaluate every component from the exact decoded world mesh used for
	// pack output and report those final numbers.
	maxComponentBoundsError := 0.
	worstComponentLocalP95 := 0.
	for i := range reports {
		met, me := evaluateComponent(analysis.Components[i].Scan, componentMeshes[i], o.DetailSamples, globalAbsGoal)
		if me != nil {
			return out, fmt.Errorf("component %d: %v", i, me)
		}
		if !met.GeometryPassed {
			return out, fmt.Errorf("component %d failed independent validation after composite decode", i)
		}
		r := &reports[i]
		r.Input = met.InputTopology
		r.Output = met.OutputTopology
		r.OutputTriangles = met.OutputTopology.Triangles
		r.Dimensions = met.Dimensions
		r.Volume = met.Volume
		r.Validation = met.Validation
		r.Detail = met.Detail
		r.SourcePinchedVertices = met.SourceFans
		r.SourceWindingErrors = met.SourceWinding
		r.OutputPinchedVertices = met.OutputFans
		r.OutputWindingErrors = met.OutputWinding
		r.SourceCrossings = met.SourceCrossings
		r.OutputCrossings = met.OutputCrossings
		r.SourceUnitsP95 = met.SourceUnitsP95
		r.WorstLocalP95 = met.WorstLocalP95
		r.GeometryPassed = met.GeometryPassed
		r.TargetMet = r.OutputTriangles <= r.Target
		r.Reduced = r.OutputTriangles < r.InputTriangles
		r.Accepted = r.GeometryPassed && r.TargetMet && r.Reduced
		maxComponentBoundsError = max(maxComponentBoundsError, r.Dimensions.MaxError)
		worstComponentLocalP95 = max(worstComponentLocalP95, r.WorstLocalP95)
	}
	// Combined exact validation on the decoded merged STL-precision mesh.
	gNorm, _, e := roundTripPhysicalMesh(decoded.Mesh, gtr)
	if e != nil {
		return out, e
	}
	gInputTopo := TopologyOf(gscan.Position, gscan.Index)
	gOutputTopo := TopologyOf(gNorm.Position, gNorm.Index)
	gsf, gsw := ManifoldFans(gscan.Index, len(gscan.Position)/3)
	gof, gow := ManifoldFans(gNorm.Index, gNorm.Vertices)
	gv := Validate(gscan, nil, gNorm)
	gd := ValidateDetail(gscan, gNorm, o.DetailSamples)
	gdim := CompareDimensions(gscan, gNorm, gtr, globalTolNorm)
	gvol := CompareVolume(gscan, gNorm, gInputTopo, gOutputTopo, gsf, gsw, gof, gow, gv.Crossings, gtr, globalTolNorm)
	worstCombinedNorm := 0.
	for _, bin := range gd.WorstBins {
		worstCombinedNorm = max(worstCombinedNorm, bin.Stats.P95)
	}
	worstCombinedP95 := worstCombinedNorm * gtr.Scale
	crossComponentCrossings := 0
	for i := 0; i < n; i++ {
		for j := i + 1; j < n; j++ {
			crossComponentCrossings += crossingsBetweenScans(
				Scan{Position: componentMeshes[i].Position, Index: componentMeshes[i].Index},
				Scan{Position: componentMeshes[j].Position, Index: componentMeshes[j].Index})
		}
	}
	summedIn, summedOut, summedInArea := 0., 0., 0.
	for i, info := range analysis.Components {
		vi, ai := signedVolumeArea(info.Scan.Position, info.Scan.Index)
		vo, _ := signedVolumeArea(componentMeshes[i].Position, componentMeshes[i].Index)
		summedIn += vi
		summedInArea += ai
		summedOut += vo
	}
	allCompGeom := true
	allCompTarget := true
	for _, r := range reports {
		allCompGeom = allCompGeom && r.GeometryPassed
		allCompTarget = allCompTarget && r.TargetMet
	}
	combinedTopoOK := gInputTopo.Components == n && gOutputTopo.Components == n && gOutputTopo.Euler == gInputTopo.Euler &&
		gOutputTopo.Boundary == 0 && gOutputTopo.NonManifold == 0 && gOutputTopo.Degenerate == 0 && gOutputTopo.DuplicateFaces == 0 &&
		gof == 0 && gow == 0 && gv.Crossings == 0 && crossComponentCrossings == 0 &&
		gsf == 0 && gsw == 0 && gInputTopo.Boundary == 0 && gInputTopo.NonManifold == 0 && gInputTopo.Degenerate == 0 && gInputTopo.DuplicateFaces == 0
	combinedAccuracy := gdim.Applicable && gdim.Passed && gvol.Applicable && gvol.Passed &&
		gd.Area.P95 <= globalTolNorm && gd.ReverseArea.P95 <= globalTolNorm && gd.HighCurvature.P95 <= globalTolNorm && worstCombinedNorm <= globalTolNorm
	combinedGeom := combinedTopoOK && combinedAccuracy
	geometryPassed := allCompGeom && combinedGeom
	// Summed-volume cross-check uses the same physical surface-equivalent
	// allowance as the combined CompareVolume gate.
	volumeGoalPhysical := globalAbsGoal
	summedVolumeOK := finite(summedIn) && finite(summedOut) && summedIn > 0 && summedOut > 0 && summedInArea > 0
	if summedVolumeOK {
		allowed := summedInArea * volumeGoalPhysical
		summedVolumeOK = absFloat(summedOut-summedIn) <= allowed+1e-12*summedInArea
	}
	geometryPassed = geometryPassed && summedVolumeOK
	occupancy := CompareOccupancy(gscan, gNorm, gtr, gvol, 32)
	var stl bytes.Buffer
	if e = WriteSTL(&stl, decoded.Mesh); e != nil {
		return out, e
	}
	var dsh bytes.Buffer
	gz, _ := gzip.NewWriterLevel(&dsh, gzip.BestCompression)
	if _, e = gz.Write(raw); e != nil {
		return out, e
	}
	if e = gz.Close(); e != nil {
		return out, e
	}
	summary := ComponentSummary{
		Count:                       n,
		InputTriangles:              gInputTopo.Triangles,
		OutputTriangles:             gOutputTopo.Triangles,
		RequestedTarget:             o.Target,
		AllocatedTargetSum:          sumInts(targets),
		TargetAllocationFeasible:    allocationFeasible,
		AllComponentsGeometryPassed: allCompGeom,
		CombinedGeometryPassed:      combinedGeom && summedVolumeOK,
		ComponentCountMatched:       gOutputTopo.Components == n && gInputTopo.Components == n,
		InputComponents:             gInputTopo.Components,
		OutputComponents:            gOutputTopo.Components,
		InputEuler:                  gInputTopo.Euler,
		OutputEuler:                 gOutputTopo.Euler,
		InputBoundsMin:              gdim.InputMin,
		InputBoundsMax:              gdim.InputMax,
		OutputBoundsMin:             gdim.OutputMin,
		OutputBoundsMax:             gdim.OutputMax,
		SummedInputVolume:           summedIn,
		SummedOutputVolume:          summedOut,
		VolumeDelta:                 summedOut - summedIn,
		CrossComponentCrossings:     crossComponentCrossings,
		CombinedCrossings:           gv.Crossings,
		WorstComponentLocalP95:      worstComponentLocalP95,
		CombinedWorstLocalP95:       worstCombinedP95,
		MaxComponentBoundsError:     maxComponentBoundsError,
	}
	if summedIn != 0 {
		summary.VolumeRelativeChangePercent = 100 * (summedOut - summedIn) / summedIn
	}
	targetMet := decoded.Mesh.Triangles <= o.Target && allCompTarget && allocationFeasible
	reduced := decoded.Mesh.Triangles < totalInput
	if !targetMet {
		warnings = append(warnings, "Independent-component reconstruction preserves geometry but does not meet the strict total/per-component triangle target.")
	}
	if !reduced {
		warnings = append(warnings, "Independent-component reconstruction is not smaller than the input triangle mesh.")
	}
	rep := BuildReport{
		Mode:                  "analytic-components",
		Input:                 gInputTopo,
		Output:                gOutputTopo,
		Dimensions:            gdim,
		Volume:                gvol,
		Validation:            gv,
		Detail:                gd,
		Occupancy:             occupancy,
		Passed:                geometryPassed,
		Warnings:              warnings,
		Transform:             gtr,
		SourceUnitsP95:        gd.Area.P95 * gtr.Scale,
		WorstLocalP95:         worstCombinedP95,
		NormalizedTolerance:   globalTolNorm,
		Curves:                sumCurves,
		Controls:              sumControls,
		Attempts:              sumAttempts,
		SolveMS:               sumSolveMS,
		ElapsedMS:             float64(time.Since(start).Microseconds()) / 1000,
		RecipeBytes:           dsh.Len(),
		STLBytes:              stl.Len(),
		TriangleGoal:          o.Target,
		SourceUnitGoal:        globalAbsGoal,
		SourcePinchedVertices: gsf,
		SourceWindingErrors:   gsw,
		OutputPinchedVertices: gof,
		OutputWindingErrors:   gow,
		SourceInputCrossings:  makeTree(gscan.Position, gscan.Index).crossings(),
		MeasurementTopology:   gInputTopo,
		Options:               o,
		Components:            reports,
		ComponentSummary:      &summary,
	}
	out = BuildResult{Mesh: decoded.Mesh, Report: rep, DSH: dsh.Bytes(), STL: stl.Bytes(), Config: Config{OutputScale: gtr.Scale, OutputCenter: gtr.Center}}
	finalizeBuildFlags(&out)
	// Override TargetMet/Accepted to include per-component strict targets,
	// exact total target and reduction; finalizeBuildFlags computes the same
	// total-output and reduction checks for the combined mesh.
	out.Report.TargetMet = targetMet
	out.Report.Reduced = reduced
	out.Report.Accepted = geometryPassed && targetMet && reduced
	out.Report.SourceFree = len(out.DSH) > 0 && out.Report.Mode != "source-detail"
	if len(input.Index)/3 <= 150000 {
		out.Source = &Mesh{Position: input.Position, Index: input.Index, Vertices: len(input.Position) / 3, Triangles: len(input.Index) / 3}
	}
	return out, nil
}

func absFloat(v float64) float64 {
	if v < 0 {
		return -v
	}
	return v
}

func sumInts(v []int) int {
	s := 0
	for _, x := range v {
		s += x
	}
	return s
}

package solver

import (
	"bytes"
	"compress/gzip"
	"fmt"
	"math"
	"time"
)

// Topology counts unique mesh edges and connected components, and guards
// closed-shell Euler characteristics so the reconstruction cannot quietly
// fill a handle (e.g. a torus) and still pass the topology test.
type Topology struct{ Vertices, Triangles, Edges, Boundary, NonManifold, Degenerate, DuplicateFaces, Components, Euler int }

func TopologyOf(p []float64, idx []int) Topology {
	v := Topology{Triangles: len(idx) / 3}
	n := len(p) / 3
	par := make([]int, n)
	used := make([]bool, n)
	for i := range par {
		par[i] = i
	}
	root := func(i int) int {
		for par[i] != i {
			par[i] = par[par[i]]
			i = par[i]
		}
		return i
	}
	es := map[edgeKey]int{}
	fs := map[[3]int]bool{}
	point := func(i int) Vec { return Vec{p[3*i], p[3*i+1], p[3*i+2]} }
	for i := 0; i < len(idx); i += 3 {
		f := [3]int{idx[i], idx[i+1], idx[i+2]}
		a, b, c := point(f[0]), point(f[1]), point(f[2])
		if norm(cross(sub(b, a), sub(c, a))) < 1e-7 {
			v.Degenerate++
		}
		k := f
		if k[0] > k[1] {
			k[0], k[1] = k[1], k[0]
		}
		if k[1] > k[2] {
			k[1], k[2] = k[2], k[1]
		}
		if k[0] > k[1] {
			k[0], k[1] = k[1], k[0]
		}
		if fs[k] {
			v.DuplicateFaces++
		}
		fs[k] = true
		for j, a := range f {
			b := f[(j+1)%3]
			used[a] = true
			es[edge(a, b)]++
			par[root(a)] = root(b)
		}
	}
	components := map[int]bool{}
	for i, u := range used {
		if u {
			v.Vertices++
			components[root(i)] = true
		}
	}
	v.Components = len(components)
	v.Edges = len(es)
	for _, n := range es {
		if n == 1 {
			v.Boundary++
		}
		if n > 2 {
			v.NonManifold++
		}
	}
	v.Euler = v.Vertices - v.Edges + v.Triangles
	return v
}

type CoordinateTransform struct {
	Scale  float64
	Center Vec
}

func Normalize(s Scan) (Scan, CoordinateTransform, error) {
	if len(s.Position) < 9 || len(s.Index) < 3 {
		return Scan{}, CoordinateTransform{}, fmt.Errorf("empty mesh")
	}
	lo, hi := Vec{s.Position[0], s.Position[1], s.Position[2]}, Vec{s.Position[0], s.Position[1], s.Position[2]}
	for i, v := range s.Position {
		if !finite(v) {
			return Scan{}, CoordinateTransform{}, fmt.Errorf("non-finite position")
		}
		k := i % 3
		lo[k] = min(lo[k], v)
		hi[k] = max(hi[k], v)
	}
	ext := max(hi[0]-lo[0], hi[1]-lo[1], hi[2]-lo[2])
	if ext <= 0 || !finite(ext) {
		return Scan{}, CoordinateTransform{}, fmt.Errorf("mesh has no extent")
	}
	tr := CoordinateTransform{ext / 100, mul(add(lo, hi), .5)}
	// Weld identical vertex positions (STL, OBJ attribute seams). No
	// epsilon welding or silent merging of nearby distinct features.
	result := Scan{}
	lookup := map[Vec]int{}
	remap := make([]int, len(s.Position)/3)
	for i := range remap {
		p := Vec{s.Position[3*i], s.Position[3*i+1], s.Position[3*i+2]}
		p = mul(sub(p, tr.Center), 1/tr.Scale)
		j, ok := lookup[p]
		if !ok {
			j = len(result.Position) / 3
			lookup[p] = j
			result.Position = append(result.Position, p[:]...)
		}
		remap[i] = j
	}
	for _, i := range s.Index {
		if i < 0 || i >= len(remap) {
			return Scan{}, tr, fmt.Errorf("invalid face index")
		}
		result.Index = append(result.Index, remap[i])
	}
	// Orient each connected closed shell by signed volume. This is not a
	// general winding repair: inconsistently wound surfaces remain suspect.
	n := len(result.Position) / 3
	par := make([]int, n)
	for i := range par {
		par[i] = i
	}
	root := func(i int) int {
		for par[i] != i {
			par[i] = par[par[i]]
			i = par[i]
		}
		return i
	}
	for i := 0; i < len(result.Index); i += 3 {
		a, b, c := result.Index[i], result.Index[i+1], result.Index[i+2]
		par[root(b)] = root(a)
		par[root(c)] = root(a)
	}
	vol := map[int]float64{}
	edges := map[edgeKey]int{}
	point := func(i int) Vec { return Vec{result.Position[3*i], result.Position[3*i+1], result.Position[3*i+2]} }
	for i := 0; i < len(result.Index); i += 3 {
		a, b, c := result.Index[i], result.Index[i+1], result.Index[i+2]
		vol[root(a)] += dot(point(a), cross(point(b), point(c))) / 6
		for _, k := range [3]edgeKey{edge(a, b), edge(b, c), edge(c, a)} {
			edges[k]++
		}
	}
	open := map[int]bool{}
	for e, n := range edges {
		if n != 2 {
			open[root(e[0])] = true
		}
	}
	for i := 0; i < len(result.Index); i += 3 {
		k := root(result.Index[i])
		if len(vol) == 1 && !open[k] && vol[k] < 0 {
			result.Index[i+1], result.Index[i+2] = result.Index[i+2], result.Index[i+1]
		}
	}
	return result, tr, nil
}
func RestoreCoordinates(m *Mesh, c Config) {
	if c.OutputScale == 0 {
		return
	}
	for i, v := range m.Position {
		m.Position[i] = v*c.OutputScale + c.OutputCenter[i%3]
	}
}

type BuildOptions struct {
	BoundaryTrim      bool    // experimental source-free measured open-boundary trim
	AutoStructural    bool    // try verified analytic structure before generic field
	RelativeTolerance float64 // fraction of rotation-invariant intrinsic extent; absolute argument wins

	ThinAware, CompleteCells, CurvatureOnly                                         bool
	CurvatureSeeds                                                                  int // experimental additional connected-surface guide budget
	SourceDetail                                                                    bool
	SourceCollapseError, SourceFeatureAngle, SourceFeatureWeight, SourceRepairLimit float64
	Target                                                                          int
	Spacing, Grid, Support, Tolerance                                               float64
	Attempts                                                                        int
	DetailSamples                                                                   int
	AbsoluteTolerance, FitTolerance, Quantization, Padding, CollapseError, MinDot   float64
	AngleX, AngleY, AngleZ, AngleStep                                               float64
	AngleSearch, HermiteQEF, Slab, CleanSource                                      bool
	PairMode                                                                        int
	PairResidual, PairSeparation, PairWorsening, PairStrength                       float64
	RepairHoles                                                                     bool
	RepairPerimeter, TinyComponent                                                  float64
	PlanarOptimize                                                                  bool
	PlanarBand, PlanarMinArea, PlanarMaxEdge, PlanarMaxError, PlanarGoalUnits       float64
	PlanarReserve                                                                   int
}
type BuildReport struct {
	Geometry                                                            *GeometryAudit `json:",omitempty"`
	BoundaryTrimApplied                                                 bool
	SourceBoundaryLoops, OutputBoundaryLoops, OutputBoundaryBadVertices int
	SourceInputCrossings                                                int // -1 if invalid topology precludes a solid-volume check
	Occupancy                                                           OccupancyReport
	Dimensions                                                          DimensionReport
	Volume                                                              VolumeReport
	Mode                                                                string
	SourcePinchedVertices, SourceWindingErrors                          int
	OutputPinchedVertices, OutputWindingErrors                          int
	SourceCrossingsBefore                                               int
	SourceRepairMaxMove                                                 float64
	SourceSelectedWeight                                                float64
	Input, Output                                                       Topology
	Validation                                                          Validation
	Detail                                                              DetailReport
	Passed                                                              bool // legacy geometry-only gate
	GeometryPassed, TargetMet, Reduced, Accepted, SourceFree            bool
	Warnings                                                            []string
	Transform                                                           CoordinateTransform
	SourceUnitsP95                                                      float64
	NormalizedTolerance                                                 float64
	Curves, Controls, Attempts                                          int
	CurvatureGuides                                                     int
	Thickness                                                           ThicknessReport
	MeasurementMS, SolveMS, ElapsedMS                                   float64
	RecipeBytes, STLBytes                                               int
	TriangleGoal                                                        int
	SourceUnitGoal                                                      float64
	SelectedAngles                                                      Vec
	Parallel                                                            ParallelReport
	MeasurementTopology                                                 Topology
	Options                                                             BuildOptions
	PlanarRegions                                                       []PlaneRegion
	PlanarRegionErrors                                                  []map[string]DistStats
	PlanarTrianglesReallocated                                          int
	Revolution                                                          *RevolutionReport `json:"revolution,omitempty"`
	WorstLocalP95                                                       float64
	Components                                                          []ComponentReport
	ComponentSummary                                                    *ComponentSummary
}
type BuildResult struct {
	Mesh   Mesh        `json:"mesh"`
	Source *Mesh       `json:"source,omitempty"`
	Report BuildReport `json:"report"`
	DSH    []byte      `json:"dsh"`
	STL    []byte      `json:"stl"`
	Config Config      `json:"config"`
}

// finalizeBuildFlags separates geometry validation and requested budget.
// The legacy Passed field remains geometry-only for compatibility.
func finalizeBuildFlags(r *BuildResult) {
	p := &r.Report
	p.GeometryPassed = p.Passed
	p.TargetMet = p.TriangleGoal > 0 && p.Output.Triangles <= p.TriangleGoal
	p.Reduced = p.Output.Triangles < p.Input.Triangles
	p.SourceFree = len(r.DSH) > 0 && p.Mode != "source-detail"
	p.Accepted = p.GeometryPassed && p.TargetMet && p.Reduced
}
func Build(input Scan, o BuildOptions) (result BuildResult, retErr error) {
	var componentRejectionWarning string
	defer func() {
		if retErr != nil && componentRejectionWarning != "" {
			retErr = fmt.Errorf("%s; %v", componentRejectionWarning, retErr)
		}
	}()
	if !finite(o.RelativeTolerance) || o.RelativeTolerance < 0 {
		return BuildResult{}, fmt.Errorf("invalid relative tolerance")
	}
	if o.RelativeTolerance > 0 && o.AbsoluteTolerance == 0 {
		o.AbsoluteTolerance = o.RelativeTolerance * IntrinsicExtent(input)
		if o.AbsoluteTolerance <= 0 {
			return BuildResult{}, fmt.Errorf("cannot determine intrinsic extent")
		}
	}
	if o.CurvatureSeeds < 0 || o.CurvatureSeeds > 2048 {
		return BuildResult{}, fmt.Errorf("curvature seed budget outside supported range")
	}
	if o.SourceDetail {
		r, e := BuildSourceDetail(input, o)
		if e == nil && o.BoundaryTrim {
			r.Report.Warnings = append(r.Report.Warnings, "Measured open-boundary trim not used in source-detail mode.")
		}
		return r, e
	}
	var structuralWarning string
	if o.AutoStructural && !o.CurvatureOnly {
		components := SplitConnectedScans(input)
		if len(components) > 1 {
			analysis := analyzeConnectedScans(components)
			r, compErr := buildIndependentComponents(input, o, analysis)
			if compErr == nil {
				if o.BoundaryTrim {
					r.Report.Warnings = append(r.Report.Warnings, "Measured open-boundary trim not applicable to verified closed independent components.")
				}
				return r, nil
			}
			componentSkip := "multi-component input declined before single-shell decomposition"
			structuralWarning = "Independent component reconstruction rejected: " + compErr.Error() +
				"; Structural extrusion candidate rejected: " + componentSkip +
				"; stepped prismatic candidate rejected: " + componentSkip +
				"; curved sweep candidate rejected: " + componentSkip +
				"; variable sweep candidate rejected: " + componentSkip +
				"; Surface of revolution candidate rejected: " + componentSkip +
				"; trying general curve field."
			componentRejectionWarning = structuralWarning
			// Do not let single-shell structural detectors silently merge,
			// cap or reinterpret rejected multi-component input.
			goto generic
		}
		r, err := BuildStraightExtrusion(input, o)
		if err == nil {
			if o.BoundaryTrim {
				r.Report.Warnings = append(r.Report.Warnings, "Measured open-boundary trim not applicable to verified closed analytic extrusion.")
			}
			return r, nil
		}
		r, steppedErr := BuildSteppedPrismatic(input, o)
		if steppedErr == nil {
			if o.BoundaryTrim {
				r.Report.Warnings = append(r.Report.Warnings, "Measured open-boundary trim not applicable to verified closed stepped solid.")
			}
			return r, nil
		}
		r, revErr := BuildSurfaceOfRevolution(input, o)
		if revErr == nil {
			if o.BoundaryTrim {
				r.Report.Warnings = append(r.Report.Warnings, "Measured open-boundary trim not applicable to verified closed revolution.")
			}
			return r, nil
		}
		r, sweepErr := BuildCurvedSweep(input, o)
		if sweepErr == nil {
			if o.BoundaryTrim {
				r.Report.Warnings = append(r.Report.Warnings, "Measured open-boundary trim not applicable to verified closed sweep.")
			}
			return r, nil
		}
		r, variableErr := BuildVariableSweep(input, o)
		if variableErr == nil {
			if o.BoundaryTrim {
				r.Report.Warnings = append(r.Report.Warnings, "Measured open-boundary trim not applicable to verified closed variable sweep.")
			}
			return r, nil
		}
		structuralWarning = "Structural extrusion candidate rejected: " + err.Error() + "; stepped prismatic candidate rejected: " + steppedErr.Error() + "; curved sweep candidate rejected: " + sweepErr.Error() + "; variable sweep candidate rejected: " + variableErr.Error() + "; Surface of revolution candidate rejected: " + revErr.Error() + "; trying general curve field."
	}
generic:
	start := time.Now()
	var out BuildResult
	s, tr, e := Normalize(input)
	if e != nil {
		return out, e
	}
	in := TopologyOf(s.Position, s.Index)
	measurementSource := s
	if o.CleanSource {
		measurementSource = CleanMeasurement(s)
	}
	refTopo := TopologyOf(measurementSource.Position, measurementSource.Index)
	refFans, refWinding := ManifoldFans(measurementSource.Index, len(measurementSource.Position)/3)
	sourceCrossings := -1
	if closedForVolume(in) && refFans == 0 && refWinding == 0 {
		sourceCrossings = makeTree(s.Position, s.Index).crossings()
	}
	if o.RepairHoles && refTopo.Boundary > 0 {
		return out, fmt.Errorf("bounded closure repair is only available when the measurement reference is closed")
	}

	if o.Target <= 0 {
		o.Target = min(10000, max(500, in.Triangles/8))
	}
	if o.Spacing == 0 {
		o.Spacing = 2
	}
	if o.Grid == 0 {
		o.Grid = 1.3
	}
	if o.Support == 0 {
		o.Support = max(2.8, o.Spacing*1.3)
	}
	if o.Tolerance == 0 {
		o.Tolerance = .5
	}
	if o.AbsoluteTolerance > 0 {
		o.Tolerance = o.AbsoluteTolerance / tr.Scale
	}
	if o.FitTolerance == 0 {
		o.FitTolerance = .14
	}
	if o.Quantization == 0 {
		o.Quantization = 128
	}
	if o.CollapseError == 0 {
		o.CollapseError = .11
	}
	if o.MinDot == 0 {
		o.MinDot = .65
	}
	if o.AngleStep == 0 {
		o.AngleStep = 15
	}
	if o.PairMode > 0 {
		if o.PairResidual == 0 {
			o.PairResidual = .09
		}
		if o.PairSeparation == 0 {
			o.PairSeparation = 3
		}
		if o.PairWorsening == 0 {
			o.PairWorsening = .015
		}
		if o.PairStrength == 0 {
			o.PairStrength = 1
		}
	}
	if o.RepairHoles && o.RepairPerimeter == 0 {
		o.RepairPerimeter = 6
	}
	if o.PlanarOptimize {
		if o.PlanarBand == 0 {
			o.PlanarBand = .2
		}
		if o.PlanarMinArea == 0 {
			o.PlanarMinArea = .02
		}
		if o.PlanarMaxEdge == 0 {
			o.PlanarMaxEdge = 27
		}
		if o.PlanarMaxError == 0 {
			o.PlanarMaxError = .014
		}
	}
	var thickness ThicknessReport
	var thinWarning string
	if o.ThinAware {
		if refTopo.Boundary == 0 && refTopo.NonManifold == 0 {
			thickness = MeasureThickness(measurementSource, 4096)
			if thickness.OpposedHits >= int(.8*float64(thickness.Samples)) && thickness.P10 > 0 {
				if .44*thickness.P10 < .24 {
					thinWarning = "Estimated thin walls require a lattice below the supported minimum; accuracy is not guaranteed."
				}
				step := max(.24, .44*thickness.P10)
				if step < o.Grid {
					o.Grid = step
					o.Spacing = min(o.Spacing, max(.25, .42*thickness.P10))
					o.Support = min(o.Support, max(.24, 1.26*thickness.P10))
					o.FitTolerance = min(o.FitTolerance, max(.005, min(.05*thickness.P10, .6*o.Tolerance)))
					o.CollapseError = min(o.CollapseError, max(.001, .6*o.Tolerance))
					o.Quantization = max(o.Quantization, min(2048, math.Pow(2, math.Ceil(math.Log2(16/o.Tolerance)))))
					// A small default voxel-margin clips supported contours at the
					// extremal surfaces. Keep the entire local field inside the grid.
					o.Padding = max(o.Padding, 1.1*o.Support)
					o.Slab = true
				}
			} else {
				thinWarning = "Thickness estimate was inconclusive; unchanged lattice."
			}
		} else {
			thinWarning = "Thickness estimate skipped for non-closed or non-manifold source."
		}
	}
	if o.Attempts == 0 {
		o.Attempts = 4
	}
	if o.DetailSamples == 0 {
		o.DetailSamples = 20000
	}
	for _, v := range []float64{o.Spacing, o.Grid, o.Support, o.Tolerance, o.AbsoluteTolerance, o.FitTolerance, o.Quantization, o.Padding, o.CollapseError, o.MinDot, o.AngleX, o.AngleY, o.AngleZ, o.AngleStep, o.PairResidual, o.PairSeparation, o.PairWorsening, o.PairStrength, o.RepairPerimeter, o.TinyComponent, o.PlanarBand, o.PlanarMinArea, o.PlanarMaxEdge, o.PlanarMaxError, o.PlanarGoalUnits} {
		if !finite(v) {
			return out, fmt.Errorf("non-finite settings")
		}
	}
	if o.Target < 1 || o.Target > 2000000 || o.Spacing < .25 || o.Spacing > 12 || o.Grid < .24 || o.Grid > 10 || o.Support <= 0 || o.Support > 20 || o.Tolerance <= 0 || o.Tolerance > 10 || o.AbsoluteTolerance < 0 || o.Attempts < 1 || o.Attempts > 12 || o.DetailSamples < 1000 || o.DetailSamples > 100000 || o.FitTolerance < .005 || o.FitTolerance > 1 || o.Quantization < 32 || o.Quantization > 2048 || o.Padding < 0 || o.Padding > 5 || o.CollapseError < .001 || o.CollapseError > 1 || o.MinDot < .1 || o.MinDot > .999 || o.AngleStep < 1 || o.AngleStep > 45 || math.Abs(o.AngleX) > 180 || math.Abs(o.AngleY) > 180 || math.Abs(o.AngleZ) > 180 || o.PairMode < 0 || o.PairMode > 3 || o.PairResidual < 0 || o.PairResidual > 1 || o.PairSeparation < 0 || o.PairSeparation > 12 || o.PairWorsening < 0 || o.PairWorsening > .2 || o.PairStrength < 0 || o.PairStrength > 1 || o.RepairPerimeter < 0 || o.RepairPerimeter > 20 || o.TinyComponent < 0 || o.TinyComponent > 2 {
		return out, fmt.Errorf("settings outside supported range")
	}
	if o.PlanarOptimize && (o.PlanarBand < .01 || o.PlanarBand > 2 || o.PlanarMinArea < .002 || o.PlanarMinArea > .5 || o.PlanarMaxEdge < 1 || o.PlanarMaxEdge > 100 || o.PlanarMaxError < .001 || o.PlanarMaxError > 1 || o.PlanarGoalUnits < 0 || o.PlanarReserve < 0 || o.PlanarReserve > o.Target/4) {
		return out, fmt.Errorf("invalid planar optimization parameters")
	}
	measurementMesh := RefineForMeasurement(measurementSource, max(2.5, o.Spacing*1.5))
	cfg := Config{Step: o.Grid, Support: o.Support, SampleStep: min(.45, o.Grid*.45), HermiteQEF: o.HermiteQEF, CompleteCells: o.CompleteCells, Padding: o.Padding, Slab: o.Slab, Repair: RepairConfig{Enabled: o.RepairHoles, MaxPerimeter: o.RepairPerimeter, TinyComponent: o.TinyComponent}, Simplify: SimplifyConfig{Rounds: 32, MaxTriangles: o.Target, MaxError: o.CollapseError, MaxEdge: o.Grid * 2.6, MinDot: o.MinDot}}
	var boundaryWarning string
	if o.BoundaryTrim {
		if refTopo.Boundary == 0 {
			boundaryWarning = "Measured boundary trim skipped: input has no open boundary."
		} else if refTopo.NonManifold != 0 || refFans != 0 || refWinding != 0 {
			boundaryWarning = "Measured boundary trim skipped: input is not a clean oriented open surface."
		} else {
			cfg.BoundaryTrim, e = measureBoundary(measurementSource, min(o.FitTolerance, .25*o.Tolerance), o.Quantization)
			if e != nil {
				boundaryWarning = "Measured boundary trim skipped: " + e.Error()
				cfg.BoundaryTrim = nil
			} else {
				cfg.Simplify.BoundaryError = min(.10, .15*o.Tolerance)
				cfg.Simplify.Rounds = 64
			}
		}
	}
	if o.PlanarOptimize {
		cfg.Simplify.Planes = DetectPlanarRegions(measurementSource, o.PlanarBand, o.PlanarMinArea, .97)
		cfg.Simplify.PlanarPost = true
		cfg.Simplify.PlanarMaxEdge = o.PlanarMaxEdge
		cfg.Simplify.PlanarMaxError = o.PlanarMaxError
		cfg.Simplify.PlanarReserve = o.PlanarReserve
	}
	area := 0.
	for _, t := range triangleList(s.Position, s.Index) {
		area += norm(cross(sub(t.b, t.a), sub(t.c, t.a))) / 2
	}
	edgeLimit := max(o.Grid*2.6, min(18., 2.5*math.Sqrt(area/float64(o.Target))))
	var measure float64
	var guidance []Curve
	if o.CurvatureOnly && o.CurvatureSeeds == 0 {
		o.CurvatureSeeds = 72
	}
	if o.CurvatureSeeds > 0 {
		ms := time.Now()
		g, err := DiscoverCurvatureGuides(measurementSource, o.CurvatureSeeds, .00025)
		if err != nil {
			return out, err
		}
		for _, c := range g.Guides {
			guidance = append(guidance, Curve{Axis: 3, Length: c.Length, Controls: c.Controls, Normals: c.NormalControls, Closed: c.Termination[0] == "closed" || c.Termination[1] == "closed"})
		}
		measure += float64(time.Since(ms)) / 1e6
	}
	offsets := []Vec{{.2, .4, .6}, {0, 0, 0}, {.6, .2, .4}, {.4, .65, .2}}
	base := Vec{o.AngleX, o.AngleY, o.AngleZ}
	frames := []Vec{base}
	if o.AngleSearch {
		a := o.AngleStep
		for _, v := range []Vec{{a, a, a}, {2 * a, 2 * a, 2 * a}, {a, 0, 0}, {0, a, 0}, {0, 0, a}, {0, 0, 2 * a}, {0, 2 * a, 0}, {2 * a, 0, 0}, {0, 0, 3 * a}} {
			frames = append(frames, add(base, v))
		}
	}
	sourceLoops, sourceBadBoundary := 0, 0
	if cfg.BoundaryTrim != nil {
		sourceLoops, sourceBadBoundary = BoundaryLoopTopology(measurementSource.Index)
	}
	bestScore := math.Inf(1)
	var best Result
	var bestCfg Config
	var bestRecipe Recipe
	var bestAngles Vec
	var bv Validation
	var bt Topology
	var bd DetailReport
	var bestPair ParallelReport
	var bestFans, bestWinding int
	var bestDimensions DimensionReport
	var bestVolume VolumeReport
	var pass, strictPass bool
	tries := 0
	var lastErr error
	cachedFrame := Vec{math.Inf(1), 0, 0}
	var r Recipe
	var held []Vec
	var paired Recipe
	var pairReport ParallelReport
	for i := 0; i < o.Attempts; i++ {
		j := i
		usePair := false
		if o.PairMode > 0 {
			if o.Attempts == 1 {
				usePair = true
			} else {
				j = i / 2
				usePair = i%2 == 1
			}
		}
		angles := frames[j%len(frames)]
		if angles != cachedFrame {
			ms := time.Now()
			if o.CurvatureOnly {
				if len(guidance) == 0 {
					return out, fmt.Errorf("no intrinsic guide curves fit")
				}
				r = Recipe{}
				r.Lo = Vec{math.Inf(1), math.Inf(1), math.Inf(1)}
				r.Hi = Vec{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
				for i, v := range measurementSource.Position {
					k := i % 3
					r.Lo[k] = min(r.Lo[k], v)
					r.Hi[k] = max(r.Hi[k], v)
				}
				held = nil
				e = nil
			} else {
				r, held, e = MeasureOriented(measurementMesh, o.Spacing, o.FitTolerance, angles)
			}
			measure += float64(time.Since(ms)) / 1e6
			if e != nil {
				lastErr = e
				continue
			}
			r.Curves = append(r.Curves, guidance...)
			cachedFrame = angles
			paired = Recipe{}
			pairReport = ParallelReport{}
		}
		if usePair && len(paired.Curves) == 0 {
			ms := time.Now()
			paired, pairReport = CoupleParallel(r, s, ParallelOptions{MaxResidual: o.PairResidual, MaxSeparation: o.PairSeparation, MaxWorsening: o.PairWorsening, Strength: o.PairStrength, PartialStraight: o.PairMode >= 2, NormalCoupling: o.PairMode >= 3})
			measure += float64(time.Since(ms)) / 1e6
		}
		chosen := r
		pr := ParallelReport{}
		if usePair {
			chosen = paired
			pr = pairReport
		}
		chosen = QuantizeRecipe(chosen, o.Quantization, o.Quantization*4)
		if o.AngleSearch {
			cfg.Offset = offsets[(j/len(frames)+2)%len(offsets)]
			cfg.Step = o.Grid
		} else {
			cfg.Offset = offsets[j%len(offsets)]
			cfg.Step = o.Grid * math.Pow(.88, float64(j/len(offsets)))
		}
		cfg.SampleStep = min(.45, cfg.Step*.45)
		cfg.Simplify.MaxEdge = edgeLimit
		if e = validateGrid(chosen, cfg); e != nil {
			lastErr = e
			continue
		}
		m := Solve(chosen, cfg)
		if m.Mesh.Triangles == 0 {
			continue
		}
		tries++
		v := Validate(s, held, m.Mesh)
		t := TopologyOf(m.Mesh.Position, m.Mesh.Index)
		d := ValidateDetail(s, m.Mesh, o.DetailSamples)
		fans, winding := ManifoldFans(m.Mesh.Index, m.Mesh.Vertices)
		topologyOK := fans == 0 && winding == 0 && t.NonManifold == 0 && t.Degenerate == 0 && t.DuplicateFaces == 0 && v.Crossings == 0 && t.Components == refTopo.Components
		if refTopo.Boundary == 0 {
			topologyOK = topologyOK && t.Boundary == 0 && t.Euler == refTopo.Euler
		} else {
			topologyOK = topologyOK && t.Boundary > 0
		}
		if cfg.BoundaryTrim != nil {
			loops, bad := BoundaryLoopTopology(m.Mesh.Index)
			topologyOK = topologyOK && sourceBadBoundary == 0 && bad == 0 && loops == sourceLoops && t.Euler == refTopo.Euler
		}
		local := 0.
		if len(d.WorstBins) > 0 {
			local = d.WorstBins[0].Stats.P95
		}
		dim := CompareDimensions(s, m.Mesh, tr, o.Tolerance)
		vol := CompareVolume(s, m.Mesh, in, t, refFans, refWinding, fans, winding, max(0, sourceCrossings)+v.Crossings, tr, o.Tolerance)
		accuracy := dim.Applicable && dim.Passed && (!vol.Applicable || vol.Passed) && d.Area.P95 <= o.Tolerance && d.ReverseArea.P95 <= o.Tolerance && d.HighCurvature.P95 <= o.Tolerance && local <= o.Tolerance
		candidatePass := topologyOK && accuracy && refTopo.NonManifold == 0 && refTopo.Degenerate == 0 && refTopo.DuplicateFaces == 0 && refFans == 0 && refWinding == 0
		score := d.Area.P95 + d.ReverseArea.P95 + d.HighCurvature.P95 + local + dim.MaxError/tr.Scale
		if vol.Applicable {
			score += vol.EquivalentDisplacement / tr.Scale
		}
		if !topologyOK {
			score += 100 + float64(t.NonManifold+t.Degenerate+t.DuplicateFaces+v.Crossings+fans+winding)*10 + float64(absInt(t.Components-refTopo.Components))*10
			if o.AngleSearch || o.RepairHoles || o.PairMode > 0 {
				score += .005 * float64(t.Boundary)
			}
		}
		candidateStrict := candidatePass && t.Triangles <= o.Target && t.Triangles < in.Triangles
		if (candidateStrict && !strictPass) || (candidateStrict == strictPass && ((candidatePass && !pass) || (candidatePass == pass && score < bestScore))) {
			strictPass = candidateStrict
			bestScore = score
			bestFans, bestWinding = fans, winding
			bestDimensions, bestVolume = dim, vol
			best, bestCfg, bestRecipe, bestAngles, bv, bt, bd, bestPair, pass = m, cfg, chosen, angles, v, t, d, pr, candidatePass
		}
		if strictPass && !o.AngleSearch && o.PairMode == 0 {
			break
		}
	}
	if best.Mesh.Triangles == 0 && lastErr != nil {
		return out, lastErr
	}
	if best.Mesh.Triangles == 0 {
		return out, fmt.Errorf("no reconstructed surface; try finer section spacing or a larger support")
	}
	var planarErrors []map[string]DistStats
	planarGoal := o.Tolerance
	if o.PlanarGoalUnits > 0 {
		planarGoal = o.PlanarGoalUnits / tr.Scale
	}
	planarPass := true
	for _, p := range bestCfg.Simplify.Planes {
		q := PlaneRegionDistances(s, best.Mesh, p.Normal, p.Offset, p.Band*2)
		if q["source-cap"].N == 0 || q["reverse-cap"].N == 0 || q["source-cap"].P95 > planarGoal || q["reverse-cap"].P95 > planarGoal {
			planarPass = false
		}
		for k, v := range q {
			v.P95 *= tr.Scale
			v.Mean *= tr.Scale
			v.Max *= tr.Scale
			q[k] = v
		}
		planarErrors = append(planarErrors, q)
	}
	if o.PlanarOptimize && !planarPass {
		pass = false
	}

	// Original dimensions and location are restored when decoding the DSH file.
	bestCfg.OutputScale = tr.Scale
	bestCfg.OutputCenter = tr.Center
	var dsh, stl bytes.Buffer
	gz, _ := gzip.NewWriterLevel(&dsh, gzip.BestCompression)
	if e = EncodeDeshimator(gz, bestRecipe, bestCfg); e != nil {
		return out, e
	}
	if e = gz.Close(); e != nil {
		return out, e
	}
	occupancy := CompareOccupancy(s, best.Mesh, tr, bestVolume, 32)
	RestoreCoordinates(&best.Mesh, bestCfg)
	if e = WriteSTL(&stl, best.Mesh); e != nil {
		return out, e
	}
	count := 0
	for _, c := range bestRecipe.Curves {
		count += len(c.Controls)
	}
	warnings := []string{}
	if boundaryWarning != "" {
		warnings = append(warnings, boundaryWarning)
	}
	if structuralWarning != "" {
		warnings = append(warnings, structuralWarning)
	}
	if thinWarning != "" {
		warnings = append(warnings, thinWarning)
	}
	if o.PlanarOptimize && len(bestCfg.Simplify.Planes) == 0 {
		warnings = append(warnings, "No sufficiently large near-planar source regions found.")
	}
	if o.PlanarOptimize && !planarPass {
		warnings = append(warnings, "Planar-region P95 failed its source-distance goal.")
	}
	if !bestDimensions.Passed {
		warnings = append(warnings, "Source/output axis bounds or spans exceed the declared error goal.")
	}
	if bestVolume.Applicable && !bestVolume.Passed {
		warnings = append(warnings, "Enclosed volume drift exceeds the declared surface-equivalent tolerance.")
	}
	if !pass {
		warnings = append(warnings, "Provisional: at least one topology or surface-error gate failed. Inspect before use.")
	}
	if in.Boundary > 0 {
		if cfg.BoundaryTrim != nil {
			warnings = append(warnings, "Measured open-boundary trim is experimental; loop count and Euler are checked, not exact pointwise boundary correspondence.")
		} else {
			warnings = append(warnings, "Input is open. The solver does not guarantee exact boundary-loop correspondence.")
		}
	}
	if in.NonManifold > 0 || in.DuplicateFaces > 0 || in.Degenerate > 0 {
		if o.CleanSource && refTopo.NonManifold == 0 && refTopo.Degenerate == 0 && refTopo.DuplicateFaces == 0 {
			warnings = append(warnings, "Opt-in measurement cleanup removed invalid faces; topology is compared to the cleaned reference, distances to original.")
		} else {
			warnings = append(warnings, "Input contains invalid topology; it was not silently treated as a valid shell.")
		}
	}
	if o.RepairHoles {
		warnings = append(warnings, "Bounded repair is experimental; inspect intentional openings and small components.")
	}
	if o.PairMode > 0 && bestPair.AcceptedPairs == 0 {
		warnings = append(warnings, "Parallel candidate search retained the uncoupled solution or found no safe pairs.")
	}

	if best.Mesh.Triangles >= in.Triangles {
		warnings = append(warnings, "The reconstruction is not smaller than this input triangle mesh.")
	}
	if best.Mesh.Triangles > o.Target {
		warnings = append(warnings, "The local collapse guards stopped above the requested triangle target.")
	}
	out = BuildResult{Mesh: best.Mesh, Report: BuildReport{SourceInputCrossings: sourceCrossings, Dimensions: bestDimensions, Volume: bestVolume, Occupancy: occupancy, Input: in, Output: bt, SourcePinchedVertices: refFans, SourceWindingErrors: refWinding, OutputPinchedVertices: bestFans, OutputWindingErrors: bestWinding, Validation: bv, Detail: bd, Passed: pass, Warnings: warnings, Transform: tr, SourceUnitsP95: bd.Area.P95 * tr.Scale, NormalizedTolerance: o.Tolerance, Curves: len(bestRecipe.Curves), CurvatureGuides: len(guidance), Thickness: thickness, Controls: count, Attempts: tries, MeasurementMS: measure, SolveMS: best.TotalMS, ElapsedMS: float64(time.Since(start)) / 1e6, RecipeBytes: dsh.Len(), STLBytes: stl.Len(), TriangleGoal: o.Target, SourceUnitGoal: o.Tolerance * tr.Scale, SelectedAngles: bestAngles, Parallel: ParallelReport{Curves: bestPair.Curves, CandidatePairs: bestPair.CandidatePairs, AcceptedPairs: bestPair.AcceptedPairs, TranslationPairs: bestPair.TranslationPairs, OffsetPairs: bestPair.OffsetPairs, StraightPairs: bestPair.StraightPairs, NormalPairs: bestPair.NormalPairs, MatchedControls: bestPair.MatchedControls}, MeasurementTopology: refTopo, Options: o, PlanarRegions: bestCfg.Simplify.Planes, PlanarRegionErrors: planarErrors, PlanarTrianglesReallocated: best.Mesh.PlanarCollapsed * 2}, DSH: dsh.Bytes(), STL: stl.Bytes(), Config: bestCfg}
	if o.CurvatureOnly {
		out.Report.Mode = "intrinsic-only"
	} else {
		out.Report.Mode = "curve-field"
	}
	if bestCfg.BoundaryTrim != nil {
		out.Report.BoundaryTrimApplied = true
		out.Report.SourceBoundaryLoops = sourceLoops
		out.Report.OutputBoundaryLoops, out.Report.OutputBoundaryBadVertices = BoundaryLoopTopology(best.Mesh.Index)
	}
	finalizeBuildFlags(&out)
	if in.Triangles <= 150000 {
		out.Source = &Mesh{Position: input.Position, Index: input.Index, Vertices: len(input.Position) / 3, Triangles: len(input.Index) / 3}
	}
	return out, nil
}
func absInt(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

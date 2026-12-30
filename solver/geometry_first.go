package solver

import (
	"bytes"
	"fmt"
	"math"
	"time"
)

// GeometryOptions applies only to the closed, source-free research path.
// A target of zero defers reduction. A positive target is a request, never
// permission to replace passing geometry with a failed candidate.
type GeometryOptions struct {
	Target                                int
	RelativeGoal, AbsoluteGoal, Tolerance float64
	Detail                                int
	NoReduce                              bool
}
type SignAudit struct {
	Disagreement, Tied, OrientedDecisions, Changed int
	Examples                                       [][3]int
	CrossingEdges, ExtractedQuads, TransientBytes  int
}
type GeometryTrial struct {
	WorstShellError                                               float64
	Residual                                                      ResidualAudit
	Stage, Failure                                                string
	Step                                                          float64
	Output                                                        Topology
	Pinched, Winding, Crossings, BoundaryLoops, BadBoundary       int
	Area, Reverse, High, Local, Bounds, VolumeEquivalent, Maximum float64 // source units
	TopologyOK, GeometryOK                                        bool
	ParentCount, Moved, Joint, Requested, ProtectedCells          int
}
type GeometryAudit struct {
	WeldedVertices                  int
	ReorientedShell                 bool
	Status, Reason, TrimRejection   string
	Source                          SourceDiagnosis
	Regions, Seams, EligibleParents int
	AreaUnresolved                  float64
	BudgetDeferred                  bool
	Lattices                        []SignAudit
	Trials                          []GeometryTrial
	Selected                        int
}
type geometryCandidate struct {
	mesh       Mesh
	plan       geometryPlan
	recipe     Recipe
	trial      GeometryTrial
	validation Validation
	detail     DetailReport
	dimensions DimensionReport
	volume     VolumeReport
	index      int
}

// Assess the actual float32 STL, with exact vertex welding in facet order.
// Never report a pass on a higher precision mesh that won't be delivered.
func emittedGeometry(m Mesh, tr CoordinateTransform) (Mesh, error) {
	result := Mesh{Triangles: len(m.Index) / 3, Index: make([]int, len(m.Index))}
	ids := make(map[Vec]int, m.Vertices)
	for i, j := range m.Index {
		v := patchPoint(m.Position, j)
		for k := range 3 {
			v[k] = float64(float32(v[k]*tr.Scale + tr.Center[k]))
			if !finite(v[k]) {
				return Mesh{}, fmt.Errorf("output overflows float32")
			}
		}
		id, ok := ids[v]
		if !ok {
			id = result.Vertices
			ids[v] = id
			result.Vertices++
			for k := range 3 {
				result.Position = append(result.Position, (v[k]-tr.Center[k])/tr.Scale)
			}
		}
		result.Index[i] = id
	}
	return result, nil
}

func (b *geometryCandidate) check(s Scan, p *BuildReport, n int, src *tree) {
	t := &b.trial
	t.Step = b.plan.Step
	t.ParentCount = len(b.plan.Parents)
	t.Requested = b.plan.Reduction
	t.ProtectedCells = len(b.plan.Hot)
	m, e := emittedGeometry(b.mesh, p.Transform)
	if e != nil {
		t.Failure = e.Error()
		return
	}
	if len(m.Index) == 0 {
		t.Failure = "empty output"
		return
	}
	dst := makeTree(m.Position, m.Index)
	v := validateTrees(s, nil, m, src, dst)
	b.validation = v
	t.Output = TopologyOf(m.Position, m.Index)
	t.BoundaryLoops, t.BadBoundary = BoundaryLoopTopology(m.Index)
	t.Pinched, t.Winding, t.Crossings = v.Pinched, v.Winding, v.Crossings
	t.TopologyOK = closedForVolume(t.Output) && v.Pinched == 0 && v.Winding == 0 && v.Crossings == 0 && t.Output.Euler == p.Input.Euler && t.Output.Components == p.Input.Components && t.BadBoundary == 0 && t.BoundaryLoops == 0
	if t.TopologyOK && p.Input.Components > 1 {
		d, err := DiagnoseSourceTopology(Scan{Position: m.Position, Index: m.Index})
		placement, matched := shellPlacement(p.Geometry.Source, d)
		t.TopologyOK = err == nil && d.TotalCrossings == 0 && validateWitnessShellNesting(d) == nil && matched
		t.WorstShellError = placement * p.Transform.Scale
	}
	b.detail = detailTrees(s, src, dst, n)
	t.Residual = auditResiduals(src, dst, p.Transform.Scale)
	b.dimensions = CompareDimensions(s, m, p.Transform, p.NormalizedTolerance)
	b.volume = CompareVolume(s, m, p.Input, t.Output, p.SourcePinchedVertices, p.SourceWindingErrors, v.Pinched, v.Winding, v.Crossings+p.SourceInputCrossings, p.Transform, p.NormalizedTolerance)
	sc := p.Transform.Scale
	t.Area = b.detail.Area.P95 * sc
	t.Reverse = b.detail.ReverseArea.P95 * sc
	t.High = b.detail.HighCurvature.P95 * sc
	t.Maximum = max(b.detail.Area.Max, b.detail.ReverseArea.Max, b.detail.HighCurvature.Max) * sc
	t.Bounds = b.dimensions.MaxError
	t.VolumeEquivalent = b.volume.EquivalentDisplacement
	for _, cell := range b.detail.WorstBins {
		t.Local = max(t.Local, cell.Stats.P95*sc)
	}
	switch {
	case !t.TopologyOK:
		t.Failure = "topology, orientation or intersection"
	case t.WorstShellError > p.SourceUnitGoal:
		t.Failure = "per-shell bounds or volume"
	case !b.dimensions.Passed:
		t.Failure = "axis extrema or span"
	case !b.volume.Applicable || !b.volume.Passed:
		t.Failure = "signed volume"
	case t.Area > p.SourceUnitGoal:
		t.Failure = "area P95"
	case t.Reverse > p.SourceUnitGoal:
		t.Failure = "reverse P95"
	case t.High > p.SourceUnitGoal:
		t.Failure = "high curvature P95"
	case t.Local > p.SourceUnitGoal:
		t.Failure = "local P95"
	default:
		t.GeometryOK = true
	}
}
func shellPlacement(src, dst SourceDiagnosis) (float64, bool) {
	worst := 0.
	if len(src.Shells) != len(dst.Shells) {
		return 0, false
	}
	// Match material orientation and Euler per shell, plus placement. A lost
	// island compensated by a new speck elsewhere must not pass global counts.
	used := make([]bool, len(dst.Shells))
	for _, a := range src.Shells {
		best := -1
		cost := math.Inf(1)
		for i, b := range dst.Shells {
			if used[i] || a.Topology.Euler != b.Topology.Euler || a.SignedVolume*b.SignedVolume <= 0 || !overlap(a.Bounds, b.Bounds) {
				continue
			}
			d := norm(sub(a.Bounds.Lo, b.Bounds.Lo)) + norm(sub(a.Bounds.Hi, b.Bounds.Hi))
			if d < cost {
				cost = d
				best = i
			}
		}
		if best < 0 {
			return 0, false
		}
		used[best] = true
		b := dst.Shells[best]
		if a.SurfaceArea <= 0 {
			return 0, false
		}
		worst = max(worst, math.Abs(a.SignedVolume-b.SignedVolume)/a.SurfaceArea)
		for k := range 3 {
			lo, hi := a.Bounds.Lo[k]-b.Bounds.Lo[k], a.Bounds.Hi[k]-b.Bounds.Hi[k]
			worst = max(worst, math.Abs(lo), math.Abs(hi), math.Abs(hi-lo))
		}
	}
	return worst, true
}
func (t GeometryTrial) loss() float64 {
	return max(t.Area, t.Reverse, t.High, t.Local, t.Bounds, t.VolumeEquivalent) + .25*(t.Area+t.Reverse+t.High+t.Local+t.Bounds+t.VolumeEquivalent)
}
func (b geometryCandidate) better(a geometryCandidate) bool {
	if !b.trial.TopologyOK {
		return false
	}
	if !a.trial.TopologyOK {
		return true
	}
	if a.trial.GeometryOK != b.trial.GeometryOK {
		return b.trial.GeometryOK
	}
	if b.trial.GeometryOK && (b.plan.Reduction > 0 || a.plan.Reduction > 0) && a.mesh.Triangles != b.mesh.Triangles {
		return b.mesh.Triangles < a.mesh.Triangles
	}
	return b.trial.loss() < a.trial.loss()
}
func (a *GeometryAudit) reject(reason string) error {
	a.Status = "refused"
	a.Reason = reason
	return fmt.Errorf("geometry-first: %s", reason)
}

// BuildGeometryFirst returns a diagnosis even on refusal. A topology-safe
// accuracy miss can be inspected as provisional and is never reduced.
func BuildGeometryFirst(input Scan, o GeometryOptions) (result BuildResult, err error) {
	start := time.Now()
	p := &result.Report
	a := &GeometryAudit{BudgetDeferred: o.NoReduce || o.Target == 0, Selected: -1}
	p.Geometry = a
	p.Mode = "closed-curve-field"
	p.TriangleGoal = o.Target
	defer func() { p.ElapsedMS = float64(time.Since(start)) / 1e6 }()
	if o.Target < 0 || o.Target > 1000000 || o.Detail < 0 || o.Detail > 1000000 {
		return result, a.reject("invalid target or detail count")
	}
	for _, t := range []float64{o.RelativeGoal, o.AbsoluteGoal, o.Tolerance} {
		if !finite(t) || t < 0 {
			return result, a.reject("invalid geometry goal")
		}
	}
	if err = sourceValidateScan(input); err != nil {
		return result, a.reject(err.Error())
	}
	s, tr, e := Normalize(input)
	if e != nil {
		return result, a.reject(e.Error())
	}
	if !finite(tr.Scale) || tr.Scale <= 0 || !finite(norm(tr.Center)) {
		return result, a.reject("invalid coordinate transform")
	}
	if err = sourceValidateScan(s); err != nil {
		return result, a.reject(err.Error())
	}
	a.WeldedVertices = (len(input.Position) - len(s.Position)) / 3
	if a.WeldedVertices > 0 {
		raw := make(map[Vec]bool, len(s.Position)/3)
		for i := 0; i < len(input.Position); i += 3 {
			raw[Vec(input.Position[i:i+3])] = true
		}
		if len(raw) != len(s.Position)/3 {
			return result, a.reject("coordinate normalization merged distinct input vertices")
		}
	}
	// Normalize may reverse one entirely inverted closed shell. Compare
	// the ordered first face to record that decision despite exact welding.
	before := patchPoint(input.Position, input.Index[1])
	normalized := mul(sub(before, tr.Center), 1/tr.Scale)
	a.ReorientedShell = normalized != patchPoint(s.Position, s.Index[1])
	p.Transform = tr
	p.Input = TopologyOf(s.Position, s.Index)
	p.MeasurementTopology = p.Input
	goal := o.Tolerance
	if goal == 0 {
		goal = .5
	}
	if o.RelativeGoal > 0 {
		goal = o.RelativeGoal * IntrinsicExtent(s)
	}
	if o.AbsoluteGoal > 0 {
		goal = o.AbsoluteGoal / tr.Scale
	}
	if !finite(goal) || !finite(goal*tr.Scale) || goal <= 0 {
		return result, a.reject("invalid normalized goal")
	}
	p.NormalizedTolerance = goal
	p.SourceUnitGoal = goal * tr.Scale
	if p.Input.Components > 256 {
		return result, a.reject("more than 256 components")
	}
	a.Source, e = DiagnoseSourceTopology(s)
	if e != nil {
		return result, a.reject(e.Error())
	}
	p.SourcePinchedVertices = a.Source.FanErrors
	p.SourceWindingErrors = a.Source.WindingErrors
	p.SourceInputCrossings = a.Source.TotalCrossings
	p.SourceBoundaryLoops, _ = BoundaryLoopTopology(s.Index)
	if p.Input.Boundary != 0 {
		return result, a.reject("open boundary: parity requires closed shells, use the separate measured open-boundary path for intentional sheets")
	}
	if !closedForVolume(p.Input) || p.SourcePinchedVertices != 0 || p.SourceWindingErrors != 0 || p.SourceInputCrossings != 0 {
		return result, a.reject("defective or intersecting reference, inspect source findings")
	}
	if e = validateWitnessShellNesting(a.Source); e != nil {
		return result, a.reject(e.Error())
	}
	src, e := witnessReferenceTree(s)
	if e != nil {
		return result, a.reject(e.Error())
	}
	graph, e := extractPatches(s, tr)
	if e != nil {
		return result, a.reject(e.Error())
	}
	parents := graph.constraints()
	a.Regions = len(graph.Regions)
	a.Seams = len(graph.Seams)
	a.AreaUnresolved = graph.UnresolvedAreaFraction
	a.EligibleParents = len(parents)
	var measured Scan
	var best geometryCandidate
	consider := func(b *geometryCandidate) {
		b.check(s, p, max(25000, o.Detail), src)
		b.index = len(a.Trials)
		a.Trials = append(a.Trials, b.trial)
		if b.better(best) {
			best = *b
		}
	}
	atlas, trimErr := graph.analyticTrim()
	if trimErr == nil {
		t := time.Now()
		var m Mesh
		m, trimErr = atlas.solve()
		p.SolveMS += float64(time.Since(t)) / 1e6
		if trimErr == nil {
			plan := geometryPlan{Transform: tr, Trim: atlas}
			consider(&geometryCandidate{mesh: m, plan: plan, trial: GeometryTrial{Stage: "analytic-trims"}})
			if best.trial.GeometryOK && !a.BudgetDeferred && m.Triangles > o.Target && len(atlas.Bands) > 0 {
				plan.Trim = atlas.coarser(goal, o.Target, m.Triangles)
				small, err := plan.Trim.solve()
				if err != nil {
					a.Trials = append(a.Trials, GeometryTrial{Stage: "chord-budget", Failure: err.Error()})
				} else if small.Triangles < m.Triangles {
					b := geometryCandidate{mesh: small, plan: plan, trial: GeometryTrial{Stage: "chord-budget"}}
					b.check(s, p, max(25000, o.Detail), src)
					b.index = len(a.Trials)
					a.Trials = append(a.Trials, b.trial)
					if b.trial.GeometryOK {
						best = b
					}
				}
			}
		}
	}
	if trimErr != nil {
		a.TrimRejection = trimErr.Error()
	}
	if !best.trial.GeometryOK {
		measured = RefineForMeasurement(s, 2.5)
	}
	// First try the original section density. Re-measure once at higher
	// resolution only when a full geometry gate has failed.
	for _, step := range []float64{.65, .47} {
		if best.trial.GeometryOK {
			break
		}
		t0 := time.Now()
		plan := geometryPlan{Transform: tr, Step: step}
		r, _, e := MeasureOriented(measured, .9*(step/.65), .045*(step/.65), Vec{})
		if e != nil {
			a.Trials = append(a.Trials, GeometryTrial{Stage: "measurement", Step: step, Failure: e.Error()})
			continue
		}
		r = QuantizeRecipe(r, 512, 2048)
		p.MeasurementMS += float64(time.Since(t0)) / 1e6
		audit := SignAudit{}
		t0 = time.Now()
		raw, e := geometryField(r, plan.config(), &audit)
		p.SolveMS += float64(time.Since(t0)) / 1e6
		a.Lattices = append(a.Lattices, audit)
		if e != nil {
			a.Trials = append(a.Trials, GeometryTrial{Stage: "field", Step: step, Failure: e.Error()})
			continue
		}
		base := geometryCandidate{mesh: raw, recipe: r, plan: plan, trial: GeometryTrial{Stage: "sections"}}
		consider(&base)
		if len(parents) > 0 || !base.dimensions.Passed {
			plan.Parents = parents
			plan.MatchBounds = !base.dimensions.Passed
			m, moved, joint, e := plan.constrain(raw, r)
			if e != nil {
				a.Trials = append(a.Trials, GeometryTrial{Stage: "constraints", Step: step, Failure: e.Error()})
			} else if moved > 0 || plan.MatchBounds {
				consider(&geometryCandidate{mesh: m, recipe: r, plan: plan, trial: GeometryTrial{Stage: "constraints", Moved: moved, Joint: joint}})
			}
		}
		if best.trial.GeometryOK {
			break
		}
	}
	if !best.trial.TopologyOK {
		return result, a.reject("no complete topology-preserving reconstruction")
	}
	if best.plan.Trim == nil && best.trial.GeometryOK && !a.BudgetDeferred && best.mesh.Triangles > o.Target {
		reduceVerified(&best, o.Target, p, consider)
	}
	a.Selected = best.index
	p.Attempts = len(a.Trials)
	p.Passed = best.trial.GeometryOK
	p.Output = best.trial.Output
	p.Validation = best.validation
	p.Detail = best.detail
	p.Dimensions = best.dimensions
	p.Volume = best.volume
	p.SourceUnitsP95 = best.trial.Area
	p.WorstLocalP95 = best.trial.Local
	p.OutputBoundaryLoops = best.trial.BoundaryLoops
	p.OutputBoundaryBadVertices = best.trial.BadBoundary
	p.OutputPinchedVertices = best.trial.Pinched
	p.OutputWindingErrors = best.trial.Winding
	p.Curves = len(best.recipe.Curves)
	for _, q := range best.recipe.Curves {
		p.Controls += len(q.Controls)
	}
	if len(best.plan.Parents) > 0 {
		p.Mode = "closed-curve-patches"
	}
	if best.plan.Trim != nil {
		p.Mode = "analytic-trim-graph"
	}
	result.Config = best.plan.config()
	result.DSH, e = encodeGeometry(best.plan, best.recipe)
	if e != nil {
		return result, a.reject(e.Error())
	}
	result.Mesh = best.mesh
	RestoreCoordinates(&result.Mesh, result.Config)
	var buf bytes.Buffer
	if e = WriteStableSTL(&buf, result.Mesh); e != nil {
		return result, a.reject(e.Error())
	}
	result.STL = buf.Bytes()
	p.STLBytes = buf.Len()
	p.RecipeBytes = len(result.DSH)
	finalizeBuildFlags(&result)
	if a.BudgetDeferred {
		p.Accepted = false
	}
	switch {
	case !p.GeometryPassed:
		a.Status = "provisional"
		a.Reason = best.trial.Failure
	case a.BudgetDeferred:
		a.Status = "geometry passed, budget deferred"
	case p.Accepted:
		a.Status = "accepted"
	case !p.TargetMet:
		a.Status = "geometry passed, target unmet"
	default:
		a.Status = "geometry passed, no input reduction"
	}
	if !p.Accepted {
		p.Warnings = append(p.Warnings, a.Status+" "+a.Reason)
	}
	return result, nil
}

// Keep the smallest passing result. An unsuccessful attempt can influence
// the next proposal's density, never the input geometry for that proposal.
func reduceVerified(winner *geometryCandidate, target int, p *BuildReport, consider func(*geometryCandidate)) {
	base := *winner
	goal := p.NormalizedTolerance
	try := func(input Mesh, plan geometryPlan, stage string) geometryCandidate {
		t := time.Now()
		m := plan.reduceStage(input)
		p.SolveMS += float64(time.Since(t)) / 1e6
		b := geometryCandidate{mesh: m, recipe: base.recipe, plan: plan, trial: GeometryTrial{Stage: stage}}
		consider(&b)
		return b
	}
	plan := base.plan
	plan.Reduction = max(4, target)
	first := try(base.mesh, plan, "reduction")
	protect := func(threshold float64) {
		for _, bin := range first.detail.WorstBins {
			if len(plan.Hot) >= 12 || bin.Stats.P95 < threshold*goal {
				break
			}
			plan.Hot = append(plan.Hot, bin.Bounds)
		}
	}
	if !first.trial.GeometryOK {
		plan.Guarded = true
		protect(.65)
		safe := try(base.mesh, plan, "local-protection")
		if !safe.trial.GeometryOK && safe.mesh.Triangles < base.mesh.Triangles {
			plan.Reduction = min(1000000, (base.mesh.Triangles+3*safe.mesh.Triangles)/4)
			if plan.Reduction > safe.mesh.Triangles {
				try(base.mesh, plan, "intermediate")
			}
		}
		return
	}
	if first.mesh.Triangles <= plan.Reduction {
		return
	}
	// Estimate available error for proposing a step. The measured residual
	// of the complete candidate is authoritative, even if just one more
	// collapse is needed. Also guard the sampled tails against regressions.
	t := first.trial
	used := max(t.Area, t.Reverse, t.High, t.Local) / p.Transform.Scale
	spare := math.Sqrt(max(0, goal*goal-used*used))
	if spare <= 0 {
		return
	}
	plan.Allowance = min(.16, .55*spare)
	protect(.82)
	for _, continuation := range []bool{true, false} {
		plan.Continue = continuation
		input, stage := base.mesh, "budget-feedback"
		if continuation {
			input, stage = first.mesh, "progressive"
		}
		previous := *winner
		alt := try(input, plan, stage)
		if winner.index == alt.index && (alt.trial.Maximum > max(1.25*t.Maximum, 1.5*p.SourceUnitGoal) || alt.trial.Residual.AbsoluteP99 > max(1.25*t.Residual.AbsoluteP99, p.SourceUnitGoal)) {
			p.Geometry.Trials[alt.index].Failure = "tail regression, retained previous result"
			*winner = previous
		}
		if winner.mesh.Triangles <= target {
			return
		}
	}
}

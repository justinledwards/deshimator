package solver

import (
	"math"
	"testing"
)

// recessMesh builds an open sheet: a 20x20 flat plate with a 2x2 square
// recess 0.05 deep. The recess rim and floor are split into unit segments so
// the shared edges are conforming, and every shared edge is used in opposite
// directions.
func recessMesh() Mesh {
	const depth = .05
	var b testMeshBuilder
	for y := 0; y < 20; y++ {
		for x := 0; x < 20; x++ {
			if x >= 8 && x < 10 && y >= 8 && y < 10 {
				continue
			}
			x0, y0 := float64(x), float64(y)
			x1, y1 := x0+1, y0+1
			b.quad([3]float64{x0, y0, 0}, [3]float64{x1, y0, 0}, [3]float64{x1, y1, 0}, [3]float64{x0, y1, 0})
		}
	}
	corners := [][2]float64{{8, 8}, {10, 8}, {10, 10}, {8, 10}}
	for y := 8; y < 10; y++ {
		for x := 8; x < 10; x++ {
			x0, y0 := float64(x), float64(y)
			b.quad([3]float64{x0, y0, -depth}, [3]float64{x0 + 1, y0, -depth}, [3]float64{x0 + 1, y0 + 1, -depth}, [3]float64{x0, y0 + 1, -depth})
		}
	}
	for k := 0; k < 4; k++ {
		a, c := corners[k], corners[(k+1)%4]
		mid := [2]float64{(a[0] + c[0]) / 2, (a[1] + c[1]) / 2}
		for _, seg := range [][2][2]float64{{a, mid}, {mid, c}} {
			p0, p1 := seg[0], seg[1]
			b.quad([3]float64{p0[0], p0[1], 0}, [3]float64{p1[0], p1[1], 0}, [3]float64{p1[0], p1[1], -depth}, [3]float64{p0[0], p0[1], -depth})
		}
	}
	return Mesh{Position: append([]float64(nil), b.s.Position...), Index: append([]int(nil), b.s.Index...), Vertices: len(b.s.Position) / 3, Triangles: len(b.s.Index) / 3}
}

func TestAllocateFeatureOptionsRanksTrueError(t *testing.T) {
	opts := []AllocationOption{
		{StableID: "planar-0", Kind: "planar-exact", MinFaces: 10, TrueError: 0, Tolerance: 0, ConstraintOK: true},
		{StableID: "circular-0", Kind: "circular-strip-cap", MinFaces: 100, TrueError: .005, Tolerance: .005, ConstraintOK: true},
		{StableID: "circular-fine", Kind: "circular-strip-coaxial", MinFaces: 50, TrueError: .02, Tolerance: .02, ConstraintOK: true, ExtraIncrement: 10, ExtraTrueError: .01},
		{StableID: "generic-qem", Kind: "generic-qem", MinFaces: 20, TrueError: .02, Tolerance: .045, ConstraintOK: true, ExtraIncrement: 40, ExtraTrueError: .005},
	}
	_, plan := AllocateFeatureOptions(opts, 140)
	// Target 140 is below the 180-face minimum: the plan must report the
	// shortfall instead of silently over-allocating.
	if !plan.Infeasible || plan.RequiredMinimum != 180 || plan.TotalAllocated != 180 || plan.Shortfall != 40 {
		t.Fatalf("unexpected infeasible plan: %+v", plan)
	}
	if plan.ReclaimedToGeneric != 0 {
		t.Fatalf("infeasible plan reclaimed budget: %+v", plan)
	}
	// Target 200: the 10-face fine option has the better true-error gain per
	// face and is funded first; the remaining 10 faces go back to generic.
	opts2 := []AllocationOption{
		{StableID: "planar-0", Kind: "planar-exact", MinFaces: 10, TrueError: 0, Tolerance: 0, ConstraintOK: true},
		{StableID: "circular-0", Kind: "circular-strip-cap", MinFaces: 100, TrueError: .005, Tolerance: .005, ConstraintOK: true},
		{StableID: "circular-fine", Kind: "circular-strip-coaxial", MinFaces: 50, TrueError: .02, Tolerance: .02, ConstraintOK: true, ExtraIncrement: 10, ExtraTrueError: .01},
		{StableID: "generic-qem", Kind: "generic-qem", MinFaces: 20, TrueError: .02, Tolerance: .045, ConstraintOK: true, ExtraIncrement: 40, ExtraTrueError: .005},
	}
	choices, plan := AllocateFeatureOptions(opts2, 200)
	if plan.Infeasible || plan.RequiredMinimum != 180 || plan.TotalAllocated != 200 || plan.ReclaimedToGeneric != 10 || plan.Shortfall != 0 {
		t.Fatalf("unexpected feasible plan: %+v", plan)
	}
	alloc := map[string]int{}
	rank := map[string]int{}
	for _, c := range choices {
		alloc[c.StableID] = c.AllocatedFaces
		rank[c.StableID] = c.Rank
	}
	if alloc["circular-fine"] != 60 || alloc["generic-qem"] != 30 || alloc["planar-0"] != 10 {
		t.Fatalf("unexpected allocation: %+v", alloc)
	}
	if rank["generic-qem"] >= rank["planar-0"] {
		t.Fatalf("generic should outrank zero-error planar region by true error per face: %+v", rank)
	}
}

func TestLocalWitnessRecessNotHidden(t *testing.T) {
	m := recessMesh()
	src := CleanSourceSurface(Scan{Position: m.Position, Index: m.Index})
	// Flattened output: the recess is replaced by the top plane.
	wrong := planarGridMesh(20, nil, 0)
	box := Box{Vec{7.9, 7.9, -.06}, Vec{10.1, 10.1, .001}}
	w := LocalWitnessError(src, wrong, box, 600)
	if !w.Covered || w.ForwardMax < .04 || w.ForwardP95 < .04 {
		t.Fatalf("local witness did not expose the flattened recess: %+v", w)
	}
	// The same error is invisible to the global area P95 because the recess is
	// less than five percent of the surface.
	d := ValidateDetail(src, wrong, 4000)
	global := max(d.Area.P95, d.ReverseArea.P95)
	if global >= w.ForwardMax/2 {
		t.Fatalf("global P95 %.6g not below half local max %.6g", global, w.ForwardMax)
	}
}

func TestFeatureGraphRecessBuildAndWitness(t *testing.T) {
	m := recessMesh()
	o := BuildOptions{SourceDetail: true, Target: 120, Tolerance: .5, DetailSamples: 4000,
		SourceFeatureGraph: true, SourceHeapSimplify: true, SourceOptimalQEM: true, SourceCollapseError: .045}
	out, err := BuildSourceDetail(Scan{Position: m.Position, Index: m.Index}, o)
	if err != nil {
		t.Fatal(err)
	}
	if !out.Report.GeometryPassed || !out.Report.TargetMet || out.Report.Output.Triangles > o.Target {
		t.Fatalf("feature graph fixture gate failed: geom=%v target=%v tris=%d goal=%d",
			out.Report.GeometryPassed, out.Report.TargetMet, out.Report.Output.Triangles, o.Target)
	}
	if out.Report.Output.Triangles >= m.Triangles {
		t.Fatalf("feature graph did not reduce the fixture: %d -> %d", m.Triangles, out.Report.Output.Triangles)
	}
	fg := out.Report.SourceFeatureGraph
	if fg == nil {
		t.Fatal("missing feature graph report")
	}
	hasGeneric := false
	for _, r := range fg.Regions {
		if r.Kind == "generic-qem" && r.SourceFaces > 0 {
			hasGeneric = true
		}
	}
	if !hasGeneric {
		t.Fatalf("expected a generic region: %+v", fg.Regions)
	}
	if len(fg.Boundaries) == 0 {
		t.Fatal("expected immutable feature boundaries")
	}
	for _, b := range fg.Boundaries {
		if !b.Locked || !b.Immutable || len(b.OwnerRegions) < 2 {
			t.Fatalf("boundary not locked/immutable with shared owners: %+v", b)
		}
	}
	if len(fg.LocalWitness) == 0 {
		t.Fatal("expected local witnesses")
	}
	covered := 0
	for _, w := range fg.LocalWitness {
		if w.Covered {
			covered++
		}
	}
	if covered == 0 {
		t.Fatalf("no local witness covered: %+v", fg.LocalWitness)
	}
	minZ := math.Inf(1)
	for i := 2; i < len(out.Mesh.Position); i += 3 {
		minZ = min(minZ, out.Mesh.Position[i])
	}
	if minZ > -.045 {
		t.Fatalf("feature graph flattened the recess: minZ=%g", minZ)
	}
	if fg.Plan.Target != o.Target || fg.Plan.TotalAllocated != out.Report.Output.Triangles {
		t.Fatalf("plan does not describe the actual budget: %+v", fg.Plan)
	}
}

func TestEvaluateAdaptiveCurvatureDensity(t *testing.T) {
	m := filletFixture("round", 120, 16, 20, 2, 30, true)
	high, energy := EvaluateAdaptiveCurvatureDensity(m, .1)
	low, _ := EvaluateAdaptiveCurvatureDensity(m, .5)
	if energy <= 0 || low <= 0 || high <= low || high > m.Triangles {
		t.Fatalf("unexpected curvature estimate: high=%d low=%d energy=%g tris=%d", high, low, energy, m.Triangles)
	}
}

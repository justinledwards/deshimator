package solver

import (
	"math"
	"testing"
)

func TestOptimalQuadricRanks(t *testing.T) {
	plane := func(n Vec, d float64) quadric {
		pl := [4]float64{n[0], n[1], n[2], d}
		var q quadric
		for j, ij := range qi {
			q[j] = pl[ij[0]] * pl[ij[1]]
		}
		return q
	}
	// Planes x=0, y=0, z=0 meet at origin; anchor away from origin.
	var q3 quadric
	for _, pl := range [][2]interface{}{{Vec{1, 0, 0}, 0.0}, {Vec{0, 1, 0}, 0.0}, {Vec{0, 0, 1}, 0.0}} {
		n := pl[0].(Vec)
		d := pl[1].(float64)
		p := plane(n, d)
		for i := range q3 {
			q3[i] += p[i]
		}
	}
	p, ok := optimalQuadricPoint(q3, Vec{5, 6, 7}, 40, .75)
	if !ok || norm(p) > 1e-9 {
		t.Fatalf("rank3 optimum = %+v ok=%v", p, ok)
	}
	// Rank2 line x=0,y=0: closest point to anchor on z axis.
	var q2 quadric
	for _, n := range []Vec{{1, 0, 0}, {0, 1, 0}} {
		p := plane(n, 0)
		for i := range q2 {
			q2[i] += p[i]
		}
	}
	p, ok = optimalQuadricPoint(q2, Vec{4, 5, 7}, 10, 2)
	if !ok || math.Abs(p[0]) > 1e-9 || math.Abs(p[1]) > 1e-9 || math.Abs(p[2]-7) > 1e-9 {
		t.Fatalf("rank2 optimum = %+v ok=%v", p, ok)
	}
	// Rank1 plane z=3: closest point to anchor with same x/y.
	var q1 quadric
	for i := range q1 {
		q1[i] = 0
	}
	z3 := plane(Vec{0, 0, 1}, -3)
	for i := range q1 {
		q1[i] = z3[i]
	}
	p, ok = optimalQuadricPoint(q1, Vec{4, 5, 7}, 10, 2)
	if !ok || math.Abs(p[0]-4) > 1e-9 || math.Abs(p[1]-5) > 1e-9 || math.Abs(p[2]-3) > 1e-9 {
		t.Fatalf("rank1 optimum = %+v ok=%v", p, ok)
	}
	// Trust region clamps a far rank1 anchor displacement.
	p, ok = optimalQuadricPoint(q1, Vec{4, 5, 7}, 1, .5)
	if !ok || norm(sub(p, Vec{4, 5, 7})) > .5+1e-12 {
		t.Fatalf("trust clamp failed: %+v", p)
	}
	// Zero quadric has no usable rank.
	if _, ok := optimalQuadricPoint(quadric{}, Vec{}, 1, .75); ok {
		t.Fatal("zero quadric accepted")
	}
}

func TestOptimalPlacementDeterministic(t *testing.T) {
	a := [3][3]float64{{4, 1, 2}, {1, 3, 0.5}, {2, 0.5, 5}}
	e1, e2 := eigSym3Jacobi(a), eigSym3Jacobi(a)
	if e1 != e2 {
		t.Fatalf("eigen not deterministic: %v vs %v", e1, e2)
	}
	for _, e := range e1 {
		// Check A v = lambda v and unit norm.
		av := Vec{
			a[0][0]*e.vec[0] + a[0][1]*e.vec[1] + a[0][2]*e.vec[2],
			a[1][0]*e.vec[0] + a[1][1]*e.vec[1] + a[1][2]*e.vec[2],
			a[2][0]*e.vec[0] + a[2][1]*e.vec[1] + a[2][2]*e.vec[2],
		}
		if norm(sub(av, mul(e.vec, e.val))) > 1e-11 || math.Abs(norm(e.vec)-1) > 1e-12 {
			t.Fatalf("bad eigenpair %+v av=%+v", e, av)
		}
	}
}

func testGridMesh(n int) Mesh {
	// n x n planar grid, each cell split into two triangles.
	var pos []float64
	var idx []int
	for y := 0; y <= n; y++ {
		for x := 0; x <= n; x++ {
			pos = append(pos, float64(x), float64(y), 0)
		}
	}
	id := func(x, y int) int { return y*(n+1) + x }
	for y := 0; y < n; y++ {
		for x := 0; x < n; x++ {
			a, b, c, d := id(x, y), id(x+1, y), id(x+1, y+1), id(x, y+1)
			idx = append(idx, a, b, c, a, c, d)
		}
	}
	return Mesh{Position: pos, Index: idx, Vertices: (n + 1) * (n + 1), Triangles: 2 * n * n}
}

func TestSimplifyOptimalPlanarGrid(t *testing.T) {
	m := testGridMesh(8)
	cfg := SimplifyConfig{Rounds: 180, MaxTriangles: 20, MaxError: .5, MaxEdge: 100, MinDot: .6}
	def := Simplify(m, cfg)
	if def.Placement != nil {
		t.Fatal("default run should not emit optimal placement stats")
	}
	cfg.Optimal = true
	opt := Simplify(m, cfg)
	if opt.Placement == nil || opt.Placement.OptimalUsed == 0 {
		t.Fatalf("optimal placement unused: %+v", opt.Placement)
	}
	if opt.Triangles > def.Triangles || opt.Triangles == 0 {
		t.Fatalf("unexpected triangle count def=%d opt=%d", def.Triangles, opt.Triangles)
	}
	for i := 0; i < len(opt.Position); i += 3 {
		if opt.Position[i+2] != 0 {
			t.Fatalf("planar grid left plane at z=%g", opt.Position[i+2])
		}
	}
	topo := TopologyOf(opt.Position, opt.Index)
	if topo.Boundary == 0 || topo.NonManifold != 0 || topo.Degenerate != 0 || topo.DuplicateFaces != 0 {
		t.Fatalf("bad planar grid topology: %+v", topo)
	}
	if opt.Placement.MaxMoveAbsolute > 0 && opt.Placement.MaxMoveRelative <= 0 {
		t.Fatalf("relative displacement missing: %+v", opt.Placement)
	}
}

func TestSourceDetailOptimalPlacementOptIn(t *testing.T) {
	s, err := Demo("torus")
	if err != nil {
		t.Fatal(err)
	}
	base := BuildOptions{SourceDetail: true, Target: 8000, Tolerance: .5, DetailSamples: 5000, SourceRepairLimit: .05}
	a, err := Build(s, base)
	if err != nil || !a.Report.GeometryPassed || a.Report.SourcePlacement != nil {
		t.Fatalf("baseline failed or leaked stats: %v %+v", err, a.Report.SourcePlacement)
	}
	opt := base
	opt.SourceOptimalQEM = true
	b, err := Build(s, opt)
	if err != nil || !b.Report.GeometryPassed || b.Report.SourcePlacement == nil || b.Report.SourcePlacement.OptimalUsed == 0 {
		t.Fatalf("optimal source-detail failed: %v %+v", err, b.Report.SourcePlacement)
	}
	if b.Report.Output.Boundary != a.Report.Output.Boundary || b.Report.Output.Euler != a.Report.Output.Euler || b.Report.Output.NonManifold != 0 || b.Report.Output.Degenerate != 0 {
		t.Fatalf("topology mismatch opt=%+v base=%+v", b.Report.Output, a.Report.Output)
	}
	if b.Report.Detail.Area.P95 > a.Report.Detail.Area.P95*1.05 || b.Report.Detail.HighCurvature.P95 > a.Report.Detail.HighCurvature.P95*1.05 {
		t.Fatalf("optimal placement worsened gates: base area=%g high=%g opt area=%g high=%g", a.Report.Detail.Area.P95, a.Report.Detail.HighCurvature.P95, b.Report.Detail.Area.P95, b.Report.Detail.HighCurvature.P95)
	}
	c, err := Build(s, opt)
	if err != nil || string(b.STL) != string(c.STL) {
		t.Fatal("optimal source-detail output not deterministic")
	}
}

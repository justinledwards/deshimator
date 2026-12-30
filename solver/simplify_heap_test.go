package solver

import (
	"slices"
	"testing"
)

func TestSimplifyHeapBasicAndDeterministic(t *testing.T) {
	m := testGridMesh(8)
	cfg := SimplifyConfig{Rounds: 180, MaxTriangles: 20, MaxError: .5, MaxEdge: 100, MinDot: .6}
	def := Simplify(m, cfg)
	a := SimplifyHeap(m, cfg)
	b := SimplifyHeap(m, cfg)
	if a.Triangles != b.Triangles || !slices.Equal(a.Position, b.Position) || !slices.Equal(a.Index, b.Index) {
		t.Fatal("heap simplification not deterministic")
	}
	if a.Heap == nil || a.Heap.Fallback || a.Heap.Accepted == 0 {
		t.Fatalf("missing heap stats: %+v", a.Heap)
	}
	if a.Heap.Accepted == 0 || a.Triangles > def.Triangles+2 {
		t.Fatalf("unexpected result tris=%d def=%d stats=%+v", a.Triangles, def.Triangles, a.Heap)
	}
	topo := TopologyOf(a.Position, a.Index)
	if topo.Boundary == 0 || topo.NonManifold != 0 || topo.Degenerate != 0 || topo.DuplicateFaces != 0 {
		t.Fatalf("bad topology: %+v", topo)
	}
	for i := 0; i < len(a.Position); i += 3 {
		if a.Position[i+2] != 0 {
			t.Fatalf("planar grid left plane: %g", a.Position[i+2])
		}
	}
	// Unsupported legacy modes must fall back rather than silently diverge.
	cfg.Planes = []PlaneRegion{{Normal: Vec{0, 0, 1}, Offset: 0, Band: 1, MinDot: .9}}
	fb := SimplifyHeap(m, cfg)
	if fb.Heap == nil || !fb.Heap.Fallback {
		t.Fatalf("expected fallback stats: %+v", fb.Heap)
	}
}

func TestSimplifyHeapWithOptimal(t *testing.T) {
	m := testGridMesh(8)
	cfg := SimplifyConfig{Rounds: 180, MaxTriangles: 20, MaxError: .5, MaxEdge: 100, MinDot: .6, Optimal: true}
	a := SimplifyHeap(m, cfg)
	if a.Heap == nil || a.Placement == nil || a.Placement.OptimalUsed == 0 {
		t.Fatalf("heap+optimal stats missing heap=%+v place=%+v", a.Heap, a.Placement)
	}
	if topo := TopologyOf(a.Position, a.Index); topo.NonManifold != 0 || topo.Degenerate != 0 || topo.DuplicateFaces != 0 {
		t.Fatalf("bad heap+optimal topology: %+v", topo)
	}
}

func TestSourceDetailHeapOptIn(t *testing.T) {
	s, err := Demo("torus")
	if err != nil {
		t.Fatal(err)
	}
	base := BuildOptions{SourceDetail: true, Target: 8000, Tolerance: .5, DetailSamples: 5000, SourceRepairLimit: .05}
	a, err := Build(s, base)
	if err != nil || !a.Report.GeometryPassed || a.Report.SourceHeap != nil {
		t.Fatalf("baseline heap leaked or failed: %v %+v", err, a.Report.SourceHeap)
	}
	opt := base
	opt.SourceHeapSimplify = true
	b, err := Build(s, opt)
	if err != nil || !b.Report.GeometryPassed || b.Report.SourceHeap == nil || b.Report.SourceHeap.Accepted == 0 {
		t.Fatalf("heap source-detail failed: %v %+v", err, b.Report.SourceHeap)
	}
	if b.Report.Output.Boundary != a.Report.Output.Boundary || b.Report.Output.Euler != a.Report.Output.Euler || b.Report.Output.NonManifold != 0 || b.Report.Output.Degenerate != 0 {
		t.Fatalf("heap topology mismatch: opt=%+v base=%+v", b.Report.Output, a.Report.Output)
	}
	c, err := Build(s, opt)
	if err != nil || string(b.STL) != string(c.STL) {
		t.Fatal("heap source-detail output not deterministic")
	}
	// Combined heap + optimal must also be valid.
	both := opt
	both.SourceOptimalQEM = true
	d, err := Build(s, both)
	if err != nil || !d.Report.GeometryPassed || d.Report.SourceHeap == nil || d.Report.SourcePlacement == nil || d.Report.SourcePlacement.OptimalUsed == 0 {
		t.Fatalf("heap+optimal source-detail failed: %v %+v %+v", err, d.Report.SourceHeap, d.Report.SourcePlacement)
	}
}

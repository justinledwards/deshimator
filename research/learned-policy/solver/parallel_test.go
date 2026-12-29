package solver

import "testing"

func TestParallelTranslationAndPartialLine(t *testing.T) {
	// Two nearby coplanar traces with almost identical profiles, plus a
	// crossing trace that must not be coupled. Measurement plane z=0.
	line := func(x, y, length, wiggle float64) Curve {
		return Curve{Axis: 2, Length: length, Controls: []Vec{{x, y, 0}, {x + length/3, y + wiggle, 0}, {x + 2*length/3, y - wiggle, 0}, {x + length, y, 0}}, Normals: []Vec{{0, 0, 1}, {0, 0, 1}, {0, 0, 1}, {0, 0, 1}}}
	}
	a, b, c := line(0, 0, 6, .01), line(.3, 1, 5.5, -.01), line(10, 1, 3, 0)
	s := Scan{Position: []float64{-2, -2, 0, 20, -2, 0, 20, 8, 0, -2, 8, 0}, Index: []int{0, 1, 2, 0, 2, 3}}
	r := Recipe{Curves: []Curve{a, b, c}}
	out, pr := CoupleParallel(r, s, ParallelOptions{MaxResidual: .09, MaxSeparation: 3, MaxWorsening: .015, Strength: 1, PartialStraight: true})
	if pr.AcceptedPairs != 1 || pr.StraightPairs != 1 {
		t.Fatalf("expected partial parallel pair: %+v", pr)
	}
	if pr.Pairs[0].ResidualAfter > 1e-8 || out.Curves[2].Controls[0] != c.Controls[0] {
		t.Fatal("parallel fit or unmatched data changed incorrectly")
	}
}
func TestBoundedRepair(t *testing.T) {
	// Tetrahedron missing one face: simple closure, no intersections.
	m := Mesh{Position: []float64{0, 0, 0, 1, 0, 0, 0, 1, 0, 0, 0, 1}, Index: []int{0, 2, 1, 0, 1, 3, 1, 2, 3}, Vertices: 4, Triangles: 3}
	q := BoundedRepair(m, RepairConfig{Enabled: true, MaxPerimeter: 5})
	top := TopologyOf(q.Position, q.Index)
	if top.Boundary != 0 || top.NonManifold != 0 || top.Components != 1 || top.Euler != 2 {
		t.Fatalf("unexpected repaired topology %+v", top)
	}
}

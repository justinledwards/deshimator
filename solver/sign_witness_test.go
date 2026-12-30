package solver

import (
	"reflect"
	"testing"
)

func TestSignWitnessClosedBox(t *testing.T) {
	scan := steppedTestBox(-3, 3, -2, 2, -1, 1, false)
	r := Recipe{Lo: Vec{-3, -2, -1}, Hi: Vec{3, 2, 1}}
	c := Config{Step: .5, Support: 1.5, SampleStep: .225, Offset: Vec{.2, .4, .6}, OutputScale: 1, Slab: true, CompleteCells: true, Simplify: SimplifyConfig{MaxTriangles: 1000000, MaxError: .11, MaxEdge: 1.7, MinDot: .65}}
	r.Curves = []Curve{{Length: 6, Controls: []Vec{{-3, 0, 1}, {-1, 0, 1}, {1, 0, 1}, {3, 0, 1}}, Normals: []Vec{{0, 0, 1}, {0, 0, 1}, {0, 0, 1}, {0, 0, 1}}}}
	r = QuantizeRecipe(r, 512, 2048)
	w, e := MeasureSignWitness(scan, r, c, true)
	if e != nil {
		t.Fatal(e)
	}
	w2, e := MeasureSignWitness(scan, r, c, true)
	if e != nil || !reflect.DeepEqual(w, w2) {
		t.Fatal("non-repeatable measurement", e)
	}
	c.SignWitness = w
	if e = ValidateSignWitnessArtifact(r, c); e != nil {
		t.Fatal(e)
	}
	m := Solve(r, c).Mesh
	top := TopologyOf(m.Position, m.Index)
	if top.Boundary != 0 || top.NonManifold != 0 || top.Degenerate != 0 || top.Euler != 2 || top.Components != 1 {
		t.Fatalf("bad witness box topology %+v", top)
	}
	if !reflect.DeepEqual(m, Solve(r, c).Mesh) {
		t.Fatal("non-repeatable replay")
	}
	bad := *w
	bad.Bits = append([]byte(nil), w.Bits...)
	bad.Bits[0] |= 1
	c.SignWitness = &bad
	if ValidateSignWitnessArtifact(r, c) == nil {
		t.Fatal("accepted exterior inside sign")
	}
	bad = *w
	bad.Magnitudes = bad.Magnitudes[:len(bad.Magnitudes)-1]
	c.SignWitness = &bad
	if ValidateSignWitnessArtifact(r, c) == nil {
		t.Fatal("accepted truncated distances")
	}
	c.SignWitness = w
	c.Support = .000000001
	if ValidateSignWitnessArtifact(r, c) == nil {
		t.Fatal("accepted unbounded spatial grid")
	}
	scan.Index = scan.Index[:len(scan.Index)-3]
	if _, e = MeasureSignWitness(scan, r, c, false); e == nil {
		t.Fatal("accepted open reference")
	}
}

func TestPreserveBoundsCollapse(t *testing.T) {
	scan := RefineForMeasurement(steppedTestBox(-3, 3, -2, 2, -1, 1, false), .4)
	m := Mesh{Position: scan.Position, Index: scan.Index, Vertices: len(scan.Position) / 3, Triangles: len(scan.Index) / 3}
	r := Simplify(m, SimplifyConfig{MaxTriangles: 16, MaxEdge: 5, PreserveBounds: true})
	if r.Triangles >= m.Triangles {
		t.Fatalf("expected simplification, %d to %d", m.Triangles, r.Triangles)
	}
	bounds := func(m Mesh) (lo, hi Vec) {
		for k := range 3 {
			lo[k] = m.Position[k]
			hi[k] = m.Position[k]
		}
		for i, v := range m.Position {
			k := i % 3
			lo[k] = min(lo[k], v)
			hi[k] = max(hi[k], v)
		}
		return
	}
	alo, ahi := bounds(m)
	blo, bhi := bounds(r)
	if alo != blo || ahi != bhi {
		t.Fatalf("bounds changed %v,%v to %v,%v", alo, ahi, blo, bhi)
	}
}

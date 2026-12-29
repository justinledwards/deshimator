package solver

import (
	"math"
	"testing"
)

func TestBoundsVolumeAndOccupancy(t *testing.T) {
	s, _ := Demo("cube")
	m := Mesh{Position: append([]float64(nil), s.Position...), Index: s.Index, Vertices: len(s.Position) / 3, Triangles: len(s.Index) / 3}
	top := TopologyOf(s.Position, s.Index)
	tr := CoordinateTransform{Scale: .1, Center: Vec{100, 200, 300}}
	d := CompareDimensions(s, m, tr, .5)
	v := CompareVolume(s, m, top, top, 0, 0, 0, 0, 0, tr, .5)
	if !d.Passed || !v.Applicable || !v.Passed || math.Abs(v.InputVolume-1000) > 1e-8 {
		t.Fatalf("identity dims %+v volume %+v", d, v)
	}
	for i := 0; i < len(m.Position); i += 3 {
		m.Position[i] += 5
	}
	d = CompareDimensions(s, m, tr, .5)
	v = CompareVolume(s, m, top, top, 0, 0, 0, 0, 0, tr, .5)
	if d.Passed || !v.Passed || math.Abs(v.Delta) > 1e-6 {
		t.Fatalf("translation incorrectly counted: %+v %+v", d, v)
	}
	o := CompareOccupancy(s, m, tr, v, 32)
	// 10x10x10 mm cube translated by .5 mm: each side differs by 50 mm3.
	if !o.Applicable || math.Abs(o.EstimatedAdded-50) > 8 || math.Abs(o.EstimatedMissing-50) > 8 {
		t.Fatalf("expected 50mm³ added/missing: %+v", o)
	}
	m.Index = m.Index[:len(m.Index)-3]
	top2 := TopologyOf(m.Position, m.Index)
	if CompareVolume(s, m, top, top2, 0, 0, 0, 0, 0, tr, .5).Applicable {
		t.Fatal("open volume must be inapplicable")
	}
}

func TestIntrinsicExtentRotationTranslationScale(t *testing.T) {
	s, _ := Demo("cube")
	base := IntrinsicExtent(s)
	q := s
	q.Position = append([]float64(nil), s.Position...)
	for i := 0; i < len(q.Position); i += 3 {
		x, y, z := q.Position[i], q.Position[i+1], q.Position[i+2]
		q.Position[i] = .02*(.8*x-.6*y) + 137
		q.Position[i+1] = .02*(.6*x+.8*y) - 41
		q.Position[i+2] = .02*z + 23
	}
	if math.Abs(IntrinsicExtent(q)-base*.02) > 1e-10 {
		t.Fatalf("intrinsic extent changed after transform: %g vs %g", IntrinsicExtent(q), base*.02)
	}
}

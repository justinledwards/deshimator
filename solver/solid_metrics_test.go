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

func TestVolumeCavityAndIndependentSpanGate(t *testing.T) {
	outer, _ := Demo("cube")
	s := Scan{Position: append([]float64(nil), outer.Position...), Index: append([]int(nil), outer.Index...)}
	n := len(s.Position) / 3
	for _, x := range outer.Position {
		s.Position = append(s.Position, x*.5)
	}
	for i := 0; i < len(outer.Index); i += 3 {
		s.Index = append(s.Index, outer.Index[i]+n, outer.Index[i+2]+n, outer.Index[i+1]+n)
	}
	fill := Mesh{Position: outer.Position, Index: outer.Index, Vertices: len(outer.Position) / 3, Triangles: len(outer.Index) / 3}
	a, b := TopologyOf(s.Position, s.Index), TopologyOf(fill.Position, fill.Index)
	tr := CoordinateTransform{Scale: .1}
	v := CompareVolume(s, fill, a, b, 0, 0, 0, 0, 0, tr, .5)
	if !v.Applicable || v.Passed || math.Abs(v.InputVolume-875) > 1e-8 || math.Abs(v.Delta-125) > 1e-8 {
		t.Fatalf("lost internal cavity not detected: %+v", v)
	}
	o := CompareOccupancy(s, fill, tr, v, 32)
	if !o.Applicable || math.Abs(o.EstimatedAdded-125) > 8 || o.EstimatedMissing > 1e-7 {
		t.Fatalf("incorrect cavity occupancy %+v", o)
	}
	// A small tip/stray vertex referenced by an existing triangle invalidates
	// the max-axis extent even if few samples would find the protrusion.
	m := Mesh{Position: append([]float64(nil), outer.Position...), Index: outer.Index}
	for i := 0; i < len(m.Position); i += 3 {
		if m.Position[i] > 0 {
			m.Position[i] += 0.4
		} else {
			m.Position[i] -= 0.4
		}
	}
	d := CompareDimensions(outer, m, tr, .5)
	if !d.Applicable || d.Passed || math.Abs(d.SpanDelta[0]-.08) > 1e-8 {
		t.Fatalf("independent span tolerance not enforced %+v", d)
	}
	// Removing an unreferenced stray point must not change the bounding box.
	m.Position = append(append([]float64(nil), outer.Position...), 999, 999, 999)
	d = CompareDimensions(outer, m, tr, .5)
	if !d.Passed || d.MaxError != 0 {
		t.Fatalf("unused vertex affected bounds: %+v", d)
	}
}

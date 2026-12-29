package solver

import "testing"

func TestValidateMultipleComponentsAndUnusedVertices(t *testing.T) {
	a, _ := Demo("cube")
	s := a
	n := len(s.Position) / 3
	for i, v := range a.Position {
		if i%3 == 0 {
			v += 200
		}
		s.Position = append(s.Position, v)
	}
	for _, j := range a.Index {
		s.Index = append(s.Index, j+n)
	}
	m := Mesh{Position: append(append([]float64(nil), s.Position...), 999, 999, 999), Index: s.Index, Vertices: len(s.Position)/3 + 1, Triangles: len(s.Index) / 3}
	v := Validate(s, nil, m)
	if v.Components != 2 || !v.Passed {
		t.Fatalf("valid two-component identity rejected: %+v", v)
	}
	m.Index = m.Index[:len(m.Index)-3]
	m.Triangles--
	v = Validate(s, nil, m)
	if v.Passed || v.Boundary == 0 {
		t.Fatalf("open output accepted %+v", v)
	}
}

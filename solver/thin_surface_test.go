package solver

import (
	"math"
	"testing"
)

func TestThicknessDetectsThinClosedSheet(t *testing.T) {
	s, _ := Demo("cube")
	for i := 2; i < len(s.Position); i += 3 {
		s.Position[i] *= .02
	}
	for _, scale := range []float64{.01, 1, 100} {
		a := s
		a.Position = append([]float64(nil), s.Position...)
		for i := 0; i < len(a.Position); i += 3 {
			x, y, z := a.Position[i], a.Position[i+1], a.Position[i+2]
			a.Position[i], a.Position[i+1], a.Position[i+2] = scale*(.6*x+.8*z), scale*y, scale*(-.8*x+.6*z)
		}
		r := MeasureThickness(a, 2048)
		if r.OpposedHits != r.Samples || math.Abs(r.Median-2*scale) > 1e-7*scale {
			t.Fatalf("wrong thickness %+v at scale %.3g", r, scale)
		}
	}
}

package meshfeatures

import (
	"math"
	"testing"
)

func TestSweepCircleScale(t *testing.T) {
	for _, s := range []float64{.001, 1, 1000} {
		var p []Vec
		for i := 0; i <= 20; i++ {
			a := 1.2 * float64(i) / 20
			p = append(p, Vec{s * (2 + .2*math.Cos(a)), 0, s * (3 + .2*math.Sin(a))})
		}
		q, ok := fitSweepCircle(p, Vec{0, 1, 0})
		if !ok || math.Abs(q.Radius/s-.2) > 1e-10 || q.RelativeP95 > .001 {
			t.Fatalf("scale %g fit %v %v", s, q, ok)
		}
	}
}
func TestSweepCircleRejectCollinear(t *testing.T) {
	p := []Vec{{0, 0, 0}, {0, 0, 1}, {0, 0, 2}, {0, 0, 3}, {0, 0, 4}}
	if _, ok := fitSweepCircle(p, Vec{0, 1, 0}); ok {
		t.Fatal("straight strip passed as circle")
	}
}

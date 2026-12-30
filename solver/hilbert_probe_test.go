package solver

import (
	"math"
	"testing"
)

func TestHilbertContinuousUnique(t *testing.T) {
	for b := 1; b <= 5; b++ {
		n := 1 << b
		for _, p := range []func(int) probeCoord{func(i int) probeCoord { return hilbertPoint(i, b) }, func(i int) probeCoord { return serpentPoint(i, n, 0) }, func(i int) probeCoord { return serpentPoint(i, n, 1) }, func(i int) probeCoord { return serpentPoint(i, n, 2) }} {
			seen := map[probeCoord]bool{}
			a := p(0)
			seen[a] = true
			for i := 1; i < n*n*n; i++ {
				q := p(i)
				if seen[q] {
					t.Fatal("duplicate", b, i)
				}
				seen[q] = true
				d := 0.
				for j := range 3 {
					if q[j] < 0 || q[j] >= n {
						t.Fatal("outside", q)
					}
					d += math.Abs(float64(q[j] - a[j]))
				}
				if d != 1 {
					t.Fatal("noncontiguous", b, i, a, q)
				}
				a = q
			}
		}
	}
}
func TestHilbertProbeBox(t *testing.T) {
	r, e := HilbertProbe(steppedTestBox(-3, 3, -2, 2, -1, 1, false), 3, 1000)
	if e != nil {
		t.Fatal(e)
	}
	for _, p := range r.Paths[:4] {
		if p.Segments != 511 || p.Intersections == 0 || p.SourceEdgeComponentsTouched != 1 {
			t.Fatalf("invalid walk %+v", p)
		}
	}
	if r.Paths[4].Segments != 3*8*8*7 {
		t.Fatal("full path count")
	}
}

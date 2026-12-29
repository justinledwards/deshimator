package meshfeatures

import (
	"math"
	"testing"
)

func TestSharpApex(t *testing.T) {
	// Open base. Only the apex has a complete fan.
	s := fixture{[]float64{-1, -1, 0, 1, -1, 0, 1, 1, 0, -1, 1, 0, 0, 0, 2}, []int{0, 1, 4, 1, 2, 4, 2, 3, 4, 3, 0, 4}}
	for _, kind := range []string{"convex_apex", "concave_pit"} {
		r := s.detect(t)
		if len(r.Corners) != 1 || r.Corners[0].Vertex != 4 || r.Corners[0].Kind != kind {
			t.Fatalf("bad %s %+v", kind, r.Corners)
		}
		for i := 0; i < len(s.idx); i += 3 {
			s.idx[i], s.idx[i+1] = s.idx[i+1], s.idx[i]
		}
	}
}

func TestSignedCylinder(t *testing.T) {
	for _, test := range []struct {
		q      [][2]float64
		shape  string
		lo, hi float64
	}{
		{[][2]float64{{2, 0}, {2, 5}}, "ridge", 0, .5},
		{[][2]float64{{2, 5}, {2, 0}}, "trough", -.5, 0},
	} {
		r := revolution(test.q, 36, false).detect(t)
		for _, c := range r.Curvature {
			if c.Shape != test.shape {
				t.Fatalf("got %s, want %s", c.Shape, test.shape)
			}
			near(t, float64(c.Min), test.lo, 1e-5)
			near(t, float64(c.Max), test.hi, 1e-5)
		}
	}
}
func TestLocalBending(t *testing.T) {
	// Analytic Hessian at the origin is diag(.6, .6*sign). The graph
	// faces up, so dN has the opposite sign. No analytic surface priors.
	for _, test := range []struct {
		sx, sy float64
		shape  string
	}{
		{1, -1, "saddle"}, {-1, -1, "convex_cap"}, {1, 1, "concave_bowl"},
	} {
		var s fixture
		const n = 25
		for i := range n {
			for j := range n {
				x, y := float64(j-n/2)*.06, float64(i-n/2)*.06
				s.vertex(Vec{x, y, .3 * (test.sx*x*x + test.sy*y*y)})
				if i > 0 && j > 0 {
					k := i*n + j
					s.quad(k-n-1, k-n, k, k-1)
				}
			}
		}
		r := s.detect(t)
		var ok int
		for _, c := range r.Curvature {
			if c.Shape == test.shape {
				ok++
			}
		}
		if ok*100 < r.Triangles*90 {
			t.Fatalf("only %d/%d %s", ok, r.Triangles, test.shape)
		}
		c := r.Curvature[2*(n/2*(n-1)+n/2)]
		near(t, math.Abs(float64(c.Min)), .6, .10)
		near(t, math.Abs(float64(c.Max)), .6, .10)
	}
}
func TestSignedTorus(t *testing.T) {
	var q [][2]float64
	for i := range 32 {
		a := 2 * math.Pi * float64(i) / 32
		q = append(q, [2]float64{4 + math.Cos(a), math.Sin(a)})
	}
	r := revolution(q, 48, true).detect(t)
	outer, inner := r.Curvature[0], r.Curvature[16*48*2]
	if outer.Shape != "convex_cap" || inner.Shape != "saddle" || inner.Min >= 0 || inner.Max <= 0 {
		t.Fatalf("outer %+v inner %+v", outer, inner)
	}
}

func TestDisjointFans(t *testing.T) {
	// Two cones touch at their tips. Every incident edge has two faces,
	// but adding the two angle sums would invent a saddle at the contact.
	s := fixture{p: []float64{0, 0, 0}}
	for _, z := range []float64{-1, 1} {
		b := len(s.p) / 3
		for k := range 8 {
			a := math.Pi * float64(k) / 4
			s.vertex(Vec{2 * math.Cos(a), 2 * math.Sin(a), z})
			s.idx = append(s.idx, 0, b+k, b+(k+1)%8)
		}
	}
	if got := s.detect(t).Corners; len(got) != 0 {
		t.Fatalf("contact point is not a single vertex fan: %v", got)
	}
}

func TestSharpSaddle(t *testing.T) {
	s := fixture{p: []float64{0, 0, 0, 1, 0, 1, 0, 1, -1, -1, 0, 1, 0, -1, -1},
		idx: []int{0, 1, 2, 0, 2, 3, 0, 3, 4, 0, 4, 1}}
	corners := s.detect(t).Corners
	if len(corners) != 1 || corners[0].Kind != "saddle" || corners[0].Vertex != 0 {
		t.Fatalf("missing central saddle: %v", corners)
	}
	near(t, corners[0].Deficit, -120, 1e-7)
}

package solver

import (
	"bytes"
	"math"

	"testing"
)

func TestGuideDistanceRespectsConnectedSurface(t *testing.T) {
	// Two nearly coincident faces are connected only by an extended fold.
	f := []curvatureFace{
		{center: Vec{0, 0, 0}, normal: Vec{0, 0, 1}, adj: [3]int{1, -1, -1}},
		{center: Vec{10, 0, 0}, normal: Vec{0, 0, 1}, adj: [3]int{0, 2, -1}},
		{center: Vec{0, 0, .001}, normal: Vec{0, 0, 1}, adj: [3]int{1, -1, -1}},
	}
	d := []float64{100, 100, 100}
	updateGuideDistances(f, []int{0, 0, 0}, 0, d, .8)
	if d[2] < 19.9 {
		t.Fatalf("shortcut across thin surface: %v", d)
	}
	updateGuideDistances(f, []int{0, 0, 0}, 2, d, .8)
	if d[0] != 0 || d[2] != 0 || d[1] < 9.99 {
		t.Fatalf("wrong incremental distance: %v", d)
	}
}

func TestGuideParallelTransport(t *testing.T) {
	a := Vec{0, 0, 1}
	b := Vec{0, math.Sin(.5), math.Cos(.5)}
	d := unit(Vec{.3, .8, 0})
	q := transportGuideDirection(d, a, b)
	if math.Abs(dot(q, b)) > 1e-12 || math.Abs(q[0]-d[0]) > 1e-12 || math.Abs(norm(q)-1) > 1e-12 {
		t.Fatalf("bad transport: %v", q)
	}
	if norm(sub(transportGuideDirection(q, b, a), d)) > 1e-12 {
		t.Fatal("transport is not reversible")
	}
}

func TestCylinderGuideDiscovery(t *testing.T) {
	const n = 72
	const levels = 20
	var s Scan
	for j := 0; j <= levels; j++ {
		for k := 0; k < n; k++ {
			a := 2 * math.Pi * float64(k) / n
			s.Position = append(s.Position, 10*math.Cos(a), 10*math.Sin(a), float64(j))
		}
	}
	for j := 0; j < levels; j++ {
		for k := 0; k < n; k++ {
			a, b := j*n+k, j*n+(k+1)%n
			c, d := a+n, b+n
			s.Index = append(s.Index, a, b, c, b, d, c)
		}
	}
	for _, scale := range []float64{1, .01, 100} {
		a := s
		a.Position = append([]float64(nil), s.Position...)
		for i := 0; i < len(a.Position); i += 3 {
			x, y, z := a.Position[i], a.Position[i+1], a.Position[i+2]
			a.Position[i], a.Position[i+1], a.Position[i+2] = scale*(.8*x+.6*z), scale*y, scale*(-.6*x+.8*z)
		}
		r, e := DiscoverCurvatureGuides(a, 24, .001)
		if e != nil || len(r.Guides) < 8 {
			t.Fatalf("scale %v, guides %v, error %v", scale, len(r.Guides), e)
		}
		long, round := 0, 0
		for _, g := range r.Guides {
			if g.HeldoutP95 > r.FitTolerance || len(g.Controls) != len(g.NormalControls) {
				t.Fatalf("invalid fit")
			}
			lo, hi := math.Inf(1), math.Inf(-1)
			for _, p := range g.Points {
				z := (.6*p[0] + .8*p[2]) / scale
				lo = min(lo, z)
				hi = max(hi, z)
			}
			if hi-lo > 19 {
				long++
			}

			if hi-lo < 1 && g.Length/scale > 10 {
				if g.Length/scale > 65 {
					t.Fatalf("repeated circuit: %.3f", g.Length/scale)
				}
				round++
			}
		}
		t.Logf("scale %.3g: %d guides; axial %d, circular %d", scale, len(r.Guides), long, round)
		if long == 0 || round == 0 {
			t.Fatalf("did not detect both curvature families")
		}
	}
}

func TestIntrinsicGuideBinaryRecipe(t *testing.T) {
	r := Recipe{Lo: Vec{-2, -2, -2}, Hi: Vec{2, 2, 2}, Curves: []Curve{{Axis: 3, Length: 2, Controls: []Vec{{-1, 0, 0}, {-.3, .2, .2}, {.3, .2, -.2}, {1, 0, 0}}, Normals: []Vec{{0, 1, 0}, {0, 1, 0}, {0, 1, 0}, {0, 1, 0}}}}}
	r = QuantizeRecipe(r, 128, 512)
	var b bytes.Buffer
	if err := EncodeBinaryRecipe(&b, r); err != nil {
		t.Fatal(err)
	}
	_, p, s, e := ReadBinarySamples(&b, Config{Step: 1, Support: 2, SampleStep: .2})
	if e != nil || s.Curves != 1 || len(p) != 11 {
		t.Fatalf("intrinsic recipe did not replay: %v, %d samples", e, len(p))
	}
	for _, q := range p {
		if !finite(q.p[0]) || norm(q.n) < .99 {
			t.Fatalf("bad generated sample")
		}
	}
}

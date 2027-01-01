package solve

import (
	"math"
	"testing"
)

func TestMeasuredRailFeedback(t *testing.T) {
	// A sloped parent and narrow curved transitions at both ends;
	// the central face is not a single bulbous Bezier.
	for _, scale := range []float64{.1, 1, 100} {
		f := func(z float64) float64 {
			if z < .2 {
				return 2 + .35*math.Sin(math.Pi*z/.4)
			}
			if z <= .85 {
				return 2.35 - .1*(z-.2)
			}
			return 2.285 - .15*math.Pow((z-.85)/.15, 2)
		}
		var segs [][2]V
		for i := 0; i < 1000; i++ {
			a, b := float64(i)/1000, float64(i+1)/1000
			segs = append(segs, [2]V{{0, f(a) * scale, a * scale}, {0, f(b) * scale, b * scale}})
		}
		base := guide{[4]float64{2 * scale, 2.55 * scale, 2.55 * scale, 2.135 * scale}, [4]float64{0, .23 * scale, .85 * scale, scale}}
		out, ok, a, b := fitRail(base, segs, 10*scale)
		if !ok || b >= a*.5 {
			t.Fatalf("scale %g accepted %v baseline %g improved %g", scale, ok, a, b)
		}
		if out[0].w[0] != base.w[0] || out[2].z[3] != base.z[3] {
			t.Fatal("parent anchors moved")
		}
		for i := 1; i < 3; i++ {
			if out[i-1].w[3] != out[i].w[0] || out[i-1].z[3] != out[i].z[0] {
				t.Fatal("unshared transition")
			}
		}
		_, ok, _, _ = fitRail(base, segs[:70], 10*scale)
		if ok {
			t.Fatal("incomplete section was accepted")
		}
	}
}
func TestRailFallbackSubdivision(t *testing.T) {
	g := guide{[4]float64{2, 3, 3, 2.8}, [4]float64{0, .23, .85, 1}}
	spans := splitRail(g)
	knots := []float64{0, .25, .75, 1}
	for i, s := range spans {
		for j := 0; j <= 10; j++ {
			u := float64(j) / 10
			v := knots[i] + u*(knots[i+1]-knots[i])
			if math.Abs(evaluate(s.z, u)-evaluate(g.z, v)) > 1e-12 || math.Abs(evaluate(s.w, u)-evaluate(g.w, v)) > 1e-12 {
				t.Fatal("fallback changed geometry")
			}
		}
	}
}

func TestFixedTopologyRailFeedback(t *testing.T) {
	for _, scale := range []float64{.1, 1, 100} {
		// Generate a section from known monotonic cubic, then perturb the
		// same endpoint-preserving handles. Recovery may only change two poles.
		truth := guide{[4]float64{2 * scale, 2.65 * scale, 2.22 * scale, 2.15 * scale}, [4]float64{0, .04 * scale, .96 * scale, scale}}
		var segs [][2]V
		for i := 0; i < 512; i++ {
			a, b := float64(i)/512, float64(i+1)/512
			segs = append(segs, [2]V{{0, evaluate(truth.w, a), evaluate(truth.z, a)}, {0, evaluate(truth.w, b), evaluate(truth.z, b)}})
		}
		base := guide{[4]float64{2 * scale, 2.5 * scale, 2.5 * scale, 2.15 * scale}, [4]float64{0, .23 * scale, .85 * scale, scale}}
		g, ok, before, after := fitRailSingle(base, segs, 10*scale)
		if !ok || after >= before*.15 {
			t.Fatalf("scale %g before %g after %g accepted %v", scale, before, after, ok)
		}
		if g.w[0] != base.w[0] || g.w[3] != base.w[3] || g.z[0] != base.z[0] || g.z[3] != base.z[3] {
			t.Fatal("shared anchor changed")
		}
		if _, ok, _, _ := fitRailSingle(base, segs[:10], 10*scale); ok {
			t.Fatal("partial evidence accepted")
		}
	}
}

func TestRailRegularizationAnchors(t *testing.T) {
	var base, fit []station
	for i := 0; i < 9; i++ {
		var a, b station
		for k := range a {
			for j := 0; j < 7; j++ {
				p := V{float64(i), float64(k), float64(j)}
				q := p
				if j == 4 || j == 5 {
					q[1] += 1
				}
				a[k] = append(a[k], p)
				b[k] = append(b[k], q)
			}
		}
		base, fit = append(base, a), append(fit, b)
	}
	regularizeRailDeltas(base, fit, .5)
	for i, s := range base {
		for k, row := range s {
			for j, p := range row {
				want := float64(k)
				if j == 4 || j == 5 {
					want += .5 * min(1, float64(min(i, 8-i))/4)
				}
				if p != (V{float64(i), want, float64(j)}) {
					t.Fatalf("station %d side %d pole %d = %v", i, k, j, p)
				}
			}
		}
	}
}

package meshfeatures

import (
	"math"
	"os"
	"testing"
)

// The test is the only place with location or dimension priors. Use
// the original CreativeTools single-part STL, in its original orientation.
func TestBenchy(t *testing.T) {
	path := os.Getenv("BENCHY_STL")
	if path == "" {
		t.Skip("set BENCHY_STL to the original single-part 3DBenchy.stl")
	}
	r := loadFixture(t, path).detect(t)
	if r.Triangles != 225706 || r.Degenerate != 563 {
		t.Fatal("expected the original 225706-face mesh")
	}
	var unresolved float64
	for _, p := range matching(r, "unresolved") {
		unresolved += p.Area
	}
	if unresolved > .001*r.Area {
		t.Errorf("unresolved area %.4f", unresolved)
	}
	for _, test := range []struct {
		name           string
		center         Vec
		diameter, span float64
		role           string
	}{
		{"chimney inside", Vec{-4, 0, 42.5}, 3, 11, "bore"},
		{"chimney outside", Vec{-4, 0, 46.5}, 7, 0, "cylinder"},
		{"rear window", Vec{-6.64, 0, 27.26}, 9, 0, "bore"},
		{"rear flange", Vec{-7.64, 0, 27.24}, 12, 0, "cylinder"},
		{"left hawse", Vec{25.06, 5.43, 20.73}, 4, 0, "bore"},
		{"right hawse", Vec{25.06, -5.43, 20.73}, 4, 0, "bore"},
		{"rod holder", Vec{-26.01, 0, 8.64}, 2, 8, "bore"},
		{"shaft", Vec{-23.11, 0, 1.6}, 2, 0, "bore"},
		{"wheel recess", Vec{6.87, 0, 19.67}, 7, 0, "bore"},
		{"wheel", Vec{7.37, 0, 19.63}, 10, 0, "cylinder"},
		{"knob", Vec{6.87, 0, 19.67}, 2.5, 0, "cylinder"},
	} {
		t.Run(test.name, func(t *testing.T) {
			for _, f := range matching(r, test.role) {
				if f.Model.Origin.sub(test.center).length() > .1 || f.Model.Sweep < 359 || math.Abs(f.Model.Radius*2-test.diameter) > .01 {
					continue
				}
				if test.role == "bore" && (f.Prediction == nil || f.Prediction.Label != "bore") {
					t.Errorf("forest missed bore, got %v", f.Prediction)
				}
				if test.span > 0 {
					near(t, f.Model.Span, test.span, .01)
				}
				if test.name == "rod holder" {
					near(t, angle(math.Abs(f.Model.Axis[2])), 16.29, .03)
				}
				t.Logf("region %d, diameter %.5f", f.ID, 2*f.Model.Radius)
				return
			}
			t.Error("missing fitted cylinder or incorrect diameter")
		})
	}
	var roof, top, base, deck, floor, relief, letters bool
	var sides, ends, jambs, lintels []float64
	var windowRounds int
	var hull bool
	var boxRounds, stackRounds, arches int
	for _, p := range r.Regions {
		if p.Surface == "plane" {
			v := p.Model.Origin
			switch {
			case v[0] > 10 && v[0] < 14 && v[2] > 24 && v[2] < 35 && p.Area > 19 && p.Area < 23:
				if math.Abs(p.Model.Axis[1]) > .999 {
					jambs = append(jambs, v[1])
				}
				if math.Abs(p.Model.Axis[2]) > .999 {
					lintels = append(lintels, v[2])
				}
			case p.Area > 300 && v[2] > 38:
				roof = true
				near(t, angle(p.Model.Axis[2]), 5.5, .02)
			case p.Area > 60 && math.Abs(v[2]-15.5) < .01 && v[0] < -10:
				top = true
			case p.Area > 300 && math.Abs(v[2]) < .01:
				base = true
			case p.Area > 300 && math.Abs(v[2]-8.5) < .01:
				deck = true
			case math.Abs(v[2]-6.5) < .01 && p.Area > 50:
				floor = true
			case math.Abs(v[2]-11) < .01 && v[0] < -8 && p.Area > 60:
				if math.Abs(p.Model.Axis[0]) > .99 {
					ends = append(ends, v[0])
				}
				if math.Abs(p.Model.Axis[1]) > .99 {
					sides = append(sides, v[1])
				}
			}
		}
		if p.Area > 1500 && p.Surface == "freeform" && p.Prediction != nil && p.Prediction.Label == "freeform" {
			hull = true
		}
		if p.Feature == "fillet" && p.Min[0] > 10 && p.Min[2] > 24 && p.Max[2] < 35 && math.Abs(p.Model.Radius-.5) < .005 && math.Abs(p.Model.Axis[0]) > .999 {
			windowRounds++
		}
		if p.Feature == "fillet" && p.Min[0] < -16 && p.Min[2] >= 8.49 && p.Max[2] <= 15.51 && math.Abs(p.Model.Radius-1.284) < .015 {
			boxRounds++
		}
		if p.Feature == "fillet" && p.Surface == "torus" && p.Min[2] > 44 && math.Abs(p.Model.Radius-.3) < .005 {
			stackRounds++
		}
		if p.Surface == "cylinder" && math.Abs(p.Model.Radius-4.5) < .01 && math.Abs(p.Model.Sweep-180) < 10 {
			arches++
		}
		if p.Detail && p.Max[0] < -27 && p.Max[1]-p.Min[1] > 13.95 && math.Abs(p.Width-.1) < .01 {
			relief = true
		}
		if p.Detail && p.Max[2] < .31 && math.Abs(p.Width-.3) < .01 && p.Triangles > 40 {
			letters = true
		}
	}
	if !hull || len(matching(r, "bore")) != 7 {
		t.Errorf("main hull recognized=%t, bore count=%d", hull, len(matching(r, "bore")))
	}
	if len(jambs) != 2 || len(lintels) != 2 || windowRounds != 4 {
		t.Fatalf("front window supports %v %v and rounds %d", jambs, lintels, windowRounds)
	}
	near(t, math.Abs(jambs[0]-jambs[1]), 10.5, .01)
	near(t, math.Abs(lintels[0]-lintels[1]), 9.5, .01)
	if !roof || !top || !floor || !base || !deck || !letters || !relief {
		t.Errorf("roof=%t box=%t floor=%t bottom=%t deck=%t engraving=%t stern=%t", roof, top, floor, base, deck, letters, relief)
	}
	if len(ends) != 2 || len(sides) != 2 {
		t.Fatalf("box supports missing %v %v", ends, sides)
	}
	near(t, math.Abs(ends[0]-ends[1]), 7, .01)
	near(t, math.Abs(sides[0]-sides[1]), 8, .01)
	if boxRounds != 4 || stackRounds != 3 || arches != 2 {
		t.Errorf("box rounds=%d stack rounds=%d arches=%d", boxRounds, stackRounds, arches)
	}
}

func BenchmarkBenchy(b *testing.B) {
	path := os.Getenv("BENCHY_STL")
	if path == "" {
		b.Skip("set BENCHY_STL")
	}
	s := loadFixture(b, path)
	b.ResetTimer()
	for b.Loop() {
		if _, err := Analyze(s.p, s.idx, Options{}); err != nil {
			b.Fatal(err)
		}
	}
}

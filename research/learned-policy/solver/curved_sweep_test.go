package solver

import (
	"bytes"
	"math"
	"os"
	"reflect"
	"testing"
	"time"
)

// Fixture independently uses radian stations, cap fans, and arbitrary
// world transform. It does NOT invoke GenerateCurvedSweep.
func sweepFixture(profile [][2]float64, n int, arc, radius, scale, taper, twist, drift float64, rotate bool) Scan {
	var s Scan
	m := len(profile)
	addP := func(x, y, z float64) {
		if rotate {
			a, b := .71, -.48
			x, y = x*math.Cos(a)-y*math.Sin(a), x*math.Sin(a)+y*math.Cos(a)
			y, z = y*math.Cos(b)-z*math.Sin(b), y*math.Sin(b)+z*math.Cos(b)
		}
		s.Position = append(s.Position, x*scale+123.4, y*scale-98.7, z*scale+7.1)
	}
	for i := 0; i <= n; i++ {
		f := float64(i) / float64(n)
		a := arc * f
		for _, p := range profile {
			x, y := p[0], p[1]
			z := twist * f
			x, y = (x*math.Cos(z)-y*math.Sin(z))*(1+taper*f), (x*math.Sin(z)+y*math.Cos(z))*(1+taper*f)
			addP((radius+x)*math.Cos(a), (radius+x)*math.Sin(a), -y+drift*math.Pow(math.Sin(math.Pi*f), 2))
		}
		if i < n {
			for j := 0; j < m; j++ {
				k := (j + 1) % m
				a, b := i*m+j, i*m+k
				s.Index = append(s.Index, a, b, b+m, a, b+m, a+m)
			}
		}
	}
	for i := 0; i < 2; i++ {
		a := float64(i) * arc
		ci := len(s.Position) / 3
		addP(radius*math.Cos(a), radius*math.Sin(a), 0)
		for j := 0; j < m; j++ {
			k := (j + 1) % m
			if i == 0 {
				s.Index = append(s.Index, ci, k, j)
			} else {
				s.Index = append(s.Index, ci, n*m+j, n*m+k)
			}
		}
	}
	return s
}
func circleFixture(n int, r float64) [][2]float64 {
	p := make([][2]float64, n)
	for i := range p {
		a := 2 * math.Pi * float64(i) / float64(n)
		p[i] = [2]float64{r * math.Cos(a), r * math.Sin(a)}
	}
	return p
}
func TestCurvedSweepDiscovery(t *testing.T) {
	poly := [][2]float64{{-2, -1}, {2, -1}, {2, 1}, {-2, 1}}
	for _, c := range []struct {
		name                            string
		profile                         [][2]float64
		scale, taper, twist, drift, arc float64
		rotate, want                    bool
	}{
		{"round", circleFixture(96, 2), 1, 0, 0, 0, 1.57, false, true},
		{"rectangle", poly, 1, 0, 0, 0, 1.22, false, true},
		{"oblique-small", poly, .08, 0, 0, 0, 1.22, true, true},
		{"oblique-large", circleFixture(96, 2), 100, 0, 0, 0, 2.04, true, true},
		{"taper", poly, 1, .2, 0, 0, 1.57, true, false},
		{"twist", poly, 1, 0, .4, 0, 1.57, true, false},
		{"nonplanar", poly, 1, 0, 0, 2, 1.57, true, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			raw := sweepFixture(c.profile, 160, c.arc, 20, c.scale, c.taper, c.twist, c.drift, c.rotate)
			s, tr, e := Normalize(raw)
			if e != nil {
				t.Fatal(e)
			}
			start := time.Now()
			r, rep, e := DiscoverCurvedSweepBudget(s, .277, len(raw.Index)/10)
			elapsed := time.Since(start)
			if (e == nil) != c.want {
				t.Fatalf("wanted pass=%v; candidates=%d err=%v", c.want, rep.Candidates, e)
			}
			if e != nil {
				t.Logf("rejected candidates=%d elapsed=%v", rep.Candidates, elapsed)
				return
			}
			a, e := EncodeCurvedSweep(r)
			if e != nil {
				t.Fatal(e)
			}
			r2, e := DecodeCurvedSweep(a)
			if e != nil {
				t.Fatal(e)
			}
			b, _ := EncodeCurvedSweep(r2)
			m, e := GenerateCurvedSweep(r)
			if e != nil {
				t.Fatal(e)
			}
			m2, e := GenerateCurvedSweep(r2)
			if e != nil {
				t.Fatal(e)
			}
			if !bytes.Equal(a, b) || !reflect.DeepEqual(m, m2) {
				t.Fatal("non-deterministic recipe replay")
			}
			if !rep.Volume.Passed || !rep.Dimensions.Passed || rep.Crossings != 0 || !closedForVolume(rep.Topology) {
				t.Fatal(rep)
			}
			if !r.Profile.Circle && len(r.Profile.Polygon) != 4 {
				t.Fatalf("rectangle corner count %d", len(r.Profile.Polygon))
			}
			if math.Abs(r.Angle-c.arc) > 1e-7 || math.Abs(r.Radius*tr.Scale-20*c.scale) > 1e-6*max(1, c.scale) {
				t.Fatalf("wrong geometry: %.10f %.10f", r.Angle, r.Radius*tr.Scale)
			}
			worst := 0.
			for _, b := range rep.Detail.WorstBins {
				worst = max(worst, b.Stats.P95)
			}
			t.Logf("triangles %d → %d; circle %v; %d bytes; source/reverse/curv/worst P95 %.5f/%.5f/%.5f/%.5f (normalized); bounds %.5f; volume %.5f%%; angle %.6f; elapsed %v", len(raw.Index)/3, m.Triangles, r.Profile.Circle, len(a), rep.Detail.Area.P95, rep.Detail.ReverseArea.P95, rep.Detail.HighCurvature.P95, worst, rep.Dimensions.MaxError, rep.Volume.RelativeChangePercent, r.Angle, elapsed)
		})
	}
}

func sweepSTL(t *testing.T, m Mesh) (Scan, []byte) {
	t.Helper()
	f, e := os.CreateTemp(t.TempDir(), "*.stl")
	if e != nil {
		t.Fatal(e)
	}
	defer f.Close()
	if e = WriteSTL(f, m); e != nil {
		t.Fatal(e)
	}
	if _, e = f.Seek(0, 0); e != nil {
		t.Fatal(e)
	}
	s, e := readSTL(f)
	if e != nil {
		t.Fatal(e)
	}
	b, e := os.ReadFile(f.Name())
	if e != nil {
		t.Fatal(e)
	}
	return s, b
}

func TestCurvedSweepSTLPack(t *testing.T) {
	poly := [][2]float64{{-2, -1}, {2, -1}, {2, 1}, {-2, 1}}
	for _, c := range []struct {
		name         string
		profile      [][2]float64
		scale, arc   float64
		inward, want bool
	}{
		{"circle-oblique", circleFixture(96, 2), 1, 1.31, false, true},
		{"rectangle-oblique", poly, 1, 1.22, false, true},
		{"small-rotated", poly, .08, 1.72, false, true},
		{"reverse-bend", poly, 1, -1.58, false, true},
		{"inward-winding-normalized", poly, 1, 1.6, true, true},
		{"inconsistent-cap-winding", poly, 1, 1.6, false, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			raw := sweepFixture(c.profile, 160, c.arc, 20, c.scale, 0, 0, 0, true)
			if (c.arc < 0) != c.inward {
				for i := 0; i < len(raw.Index); i += 3 {
					raw.Index[i+1], raw.Index[i+2] = raw.Index[i+2], raw.Index[i+1]
				}
			}
			if c.name == "inconsistent-cap-winding" {
				i := len(raw.Index) - 3
				raw.Index[i+1], raw.Index[i+2] = raw.Index[i+2], raw.Index[i+1]
			}
			src, inputSTL := sweepSTL(t, Mesh{Position: raw.Position, Index: raw.Index, Vertices: len(raw.Position) / 3, Triangles: len(raw.Index) / 3})
			s, tr, e := Normalize(src)
			if e != nil {
				t.Fatal(e)
			}
			extent := IntrinsicExtent(src)
			goal := extent * .00277 / tr.Scale
			start := time.Now()
			r, rep, e := DiscoverCurvedSweepBudget(s, goal, len(src.Index)/10)
			if (e == nil) != c.want {
				t.Fatalf("want=%v candidates=%d err=%v", c.want, rep.Candidates, e)
			}
			if e != nil {
				t.Logf("rejected in %v", time.Since(start))
				return
			}
			bytes1, e := EncodeCurvedSweepPacket(r, tr)
			if e != nil {
				t.Fatal(e)
			}
			p, e := DecodeCurvedSweepPacket(bytes1)
			if e != nil {
				t.Fatal(e)
			}
			a, e := ReplayCurvedSweepPacket(p)
			if e != nil {
				t.Fatal(e)
			}
			b, e := ReplayCurvedSweepPacket(p)
			if e != nil {
				t.Fatal(e)
			}
			if !reflect.DeepEqual(a, b) {
				t.Fatal("nonidentical mesh replay")
			}
			output, bytes2 := sweepSTL(t, a)
			_, bytes3 := sweepSTL(t, b)
			if !bytes.Equal(bytes2, bytes3) {
				t.Fatal("nonidentical STL replay")
			}
			norm := Mesh{Position: append([]float64(nil), output.Position...), Index: output.Index, Vertices: len(output.Position) / 3, Triangles: len(output.Index) / 3}
			for i, x := range norm.Position {
				norm.Position[i] = (x - tr.Center[i%3]) / tr.Scale
			}
			d := ValidateDetail(s, norm, 12000)
			worst := 0.
			for _, q := range d.WorstBins {
				worst = max(worst, q.Stats.P95)
			}
			top, out := TopologyOf(s.Position, s.Index), TopologyOf(norm.Position, norm.Index)
			sf, sw := ManifoldFans(s.Index, len(s.Position)/3)
			of, ow := ManifoldFans(norm.Index, norm.Vertices)
			cross := makeTree(norm.Position, norm.Index).crossings()
			dims := CompareDimensions(s, norm, tr, goal)
			vol := CompareVolume(s, norm, top, out, sf, sw, of, ow, cross, tr, goal)
			if !vol.Passed || !dims.Passed || cross != 0 || of+ow != 0 || !closedForVolume(out) || out.Euler != 2 || out.Components != 1 || norm.Triangles > len(src.Index)/10 || max(d.Area.P95, d.ReverseArea.P95, d.HighCurvature.P95, worst) > goal {
				t.Fatalf("roundtrip gate failed: %+v %+v", dims, vol)
			}
			t.Logf("elapsed %v; %d→%d triangles (budget %d); STL %d→%d bytes; packet %d B; normalized goal %.5f; physical target %.6f, P95 fwd/rev/curv/worst %.6f/%.6f/%.6f/%.6f, bounds %.6f, volume %.5f%%", time.Since(start), len(src.Index)/3, norm.Triangles, len(src.Index)/10, len(inputSTL), len(bytes2), len(bytes1), goal, goal*tr.Scale, d.Area.P95*tr.Scale, d.ReverseArea.P95*tr.Scale, d.HighCurvature.P95*tr.Scale, worst*tr.Scale, dims.MaxError, vol.RelativeChangePercent)
		})
	}
}

func TestCurvedSweepBudget(t *testing.T) {
	raw := sweepFixture(circleFixture(96, 2), 160, 1.57, 20, 1, 0, 0, 0, true)
	s, _, e := Normalize(raw)
	if e != nil {
		t.Fatal(e)
	}
	if _, _, e = DiscoverCurvedSweepBudget(s, .277, 100); e == nil {
		t.Fatal("strict budget should reject")
	}
}

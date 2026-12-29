package solver

import (
	"bytes"
	"math"
	"reflect"
	"testing"
	"time"
)

// Independent generator uses an explicit world pose and station rings.
// It can also produce nonlinear taper and localized twist without changing caps.
func variableFixture(p [][2]float64, n int, arc, rad, worldScale, sx, sy, twist, drift, nonlinear float64) Scan {
	var s Scan
	m := len(p)
	point := func(x, y, z float64) {
		a, b := .27, -.81
		x, z = x*math.Cos(a)-z*math.Sin(a), x*math.Sin(a)+z*math.Cos(a)
		x, y = x*math.Cos(b)-y*math.Sin(b), x*math.Sin(b)+y*math.Cos(b)
		s.Position = append(s.Position, worldScale*x+5, worldScale*y-9, worldScale*z+11)
	}
	for i := 0; i <= n; i++ {
		f := float64(i) / float64(n)
		a := arc * f
		theta := twist * f
		w := math.Sin(math.Pi * f)
		for _, q := range p {
			x, y := q[0]*(1+f*(sx-1)+nonlinear*w*w), q[1]*(1+f*(sy-1))
			x, y = x*math.Cos(theta)-y*math.Sin(theta), x*math.Sin(theta)+y*math.Cos(theta)
			point((rad+x)*math.Cos(a), (rad+x)*math.Sin(a), -y+drift*w*w)
		}
		if i < n {
			for j := 0; j < m; j++ {
				k := (j + 1) % m
				a, b := i*m+j, i*m+k
				s.Index = append(s.Index, a, b, b+m, a, b+m, a+m)
			}
		}
	}
	for e := 0; e < 2; e++ {
		a := float64(e) * arc
		c := len(s.Position) / 3
		point(rad*math.Cos(a), rad*math.Sin(a), 0)
		for j := 0; j < m; j++ {
			k := (j + 1) % m
			if e == 0 {
				s.Index = append(s.Index, c, k, j)
			} else {
				s.Index = append(s.Index, c, n*m+j, n*m+k)
			}
		}
	}
	if arc < 0 {
		for j := 0; j < len(s.Index); j += 3 {
			s.Index[j+1], s.Index[j+2] = s.Index[j+2], s.Index[j+1]
		}
	}
	return s
}

func TestVariableSweepEvidence(t *testing.T) {
	rect := [][2]float64{{-2, -1}, {2, -1}, {2, 1}, {-2, 1}}
	for _, c := range []struct {
		name                                     string
		p                                        [][2]float64
		scale, arc, sx, sy, tw, drift, nonlinear float64
		want                                     bool
	}{
		{"round-taper", circleFixture(96, 2), 1, 1.45, 1.45, 1.45, 0, 0, 0, true},
		{"rectangular-differential-taper", rect, 1, 1.62, .65, 1.55, 0, 0, 0, true},
		{"rectangular-twist", rect, 1, 1.6, 1, 1, .7, 0, 0, true},
		{"reverse-bend-scaled", rect, .08, -1.45, .7, 1.3, .5, 0, 0, true},
		{"circle-to-ellipse", circleFixture(96, 2), 1, 1.38, 1.5, .75, 0, 0, 0, true},
		{"unsupported-asymmetric-cap-drift", [][2]float64{{-2, -1}, {2, -1}, {1, 1.4}, {-1, 1.4}}, 1, 1.48, .7, 1.4, .23, 0, 0, false},
		{"unsupported-drift", rect, 1, 1.6, 1.2, 1.3, .2, 2, 0, false},
		{"unsupported-nonlinear", rect, 1, 1.6, 1.2, 1.3, 0, 0, .8, false},
		{"constant-keeps-old-format", rect, 1, 1.6, 1, 1, 0, 0, 0, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			raw := variableFixture(c.p, 180, c.arc, 20, c.scale, c.sx, c.sy, c.tw, c.drift, c.nonlinear)
			src, _ := sweepSTL(t, Mesh{Position: raw.Position, Index: raw.Index, Vertices: len(raw.Position) / 3, Triangles: len(raw.Index) / 3})
			s, tr, e := Normalize(src)
			if e != nil {
				t.Fatal(e)
			}
			goal := IntrinsicExtent(src) * .00277 / tr.Scale
			target := len(s.Index) / 10
			start := time.Now()
			r, rep, e := DiscoverVariableSweep(s, goal, target)
			if (e == nil) != c.want {
				t.Fatalf("want=%v %v candidates=%d elapsed=%v", c.want, e, rep.Candidates, time.Since(start))
			}
			if e != nil {
				t.Logf("rejected %v; cap pairs %d cut rejects %d fit rejects %d const reject %d", time.Since(start), rep.CapPairs, rep.CutRejects, rep.SectionFitRejects, rep.ConstantRejected)
				return
			}
			buf, e := EncodeVariableSweepPacket(r, tr)
			if e != nil {
				t.Fatal(e)
			}
			packet, e := DecodeVariableSweepPacket(buf)
			if e != nil {
				t.Fatal(e)
			}
			m, e := ReplayVariableSweepPacket(packet)
			if e != nil {
				t.Fatal(e)
			}
			m2, e := ReplayVariableSweepPacket(packet)
			if e != nil {
				t.Fatal(e)
			}
			if !reflect.DeepEqual(m, m2) {
				t.Fatal("replay geometry mismatch")
			}
			out, b1 := sweepSTL(t, m)
			_, b2 := sweepSTL(t, m2)
			if !bytes.Equal(b1, b2) {
				t.Fatal("STL replay mismatch")
			}
			nm := Mesh{Position: out.Position, Index: out.Index, Vertices: len(out.Position) / 3, Triangles: len(out.Index) / 3}
			for i, x := range nm.Position {
				nm.Position[i] = (x - tr.Center[i%3]) / tr.Scale
			}
			d := ValidateDetail(s, nm, 20000)
			worst := 0.
			for _, q := range d.WorstBins {
				worst = max(worst, q.Stats.P95)
			}
			t0, top := TopologyOf(s.Position, s.Index), TopologyOf(nm.Position, nm.Index)
			rf, rw := ManifoldFans(s.Index, len(s.Position)/3)
			of, ow := ManifoldFans(nm.Index, nm.Vertices)
			x := makeTree(nm.Position, nm.Index).crossings()
			dims := CompareDimensions(s, nm, tr, goal)
			vol := CompareVolume(s, nm, t0, top, rf, rw, of, ow, x, tr, goal)
			if !vol.Passed || !dims.Passed || x != 0 || of+ow != 0 || !closedForVolume(top) || top.Euler != 2 || top.Components != 1 || nm.Triangles > target || max(d.Area.P95, d.ReverseArea.P95, d.HighCurvature.P95, worst) > goal {
				t.Fatal("STL validation failed")
			}
			t.Logf("triangles %d→%d target %d; scale %v twist %.5f; packet %d B; physical goal %.6f; fwd/rev/curv/worst P95 %.6f/%.6f/%.6f/%.6f; section train/held max %.6f/%.6f; dimensions %.6f; volume %.5f%%; elapsed %v", len(src.Index)/3, nm.Triangles, target, r.EndScale, r.EndTwist, len(buf), goal*tr.Scale, d.Area.P95*tr.Scale, d.ReverseArea.P95*tr.Scale, d.HighCurvature.P95*tr.Scale, worst*tr.Scale, rep.SectionMaxError*tr.Scale, rep.HeldSectionMaxError*tr.Scale, dims.MaxError, vol.RelativeChangePercent, time.Since(start))
		})
	}
}

package solver

import (
	"encoding/json"
	"math"
	"os"
	"testing"
)

// Diagnostic for a loft whose parent parameterization is already known.
// The fitter gets nearest-face observations and this parent, never the
// hidden deformation, mesh vertex correspondence or evaluation surface.
type probeLoft struct {
	frame SectionFrame
	scale float64
}

func (l probeLoft) parent(a, z float64) (Vec, Vec) {
	r := .74 - .08*math.Cos(2*math.Pi*z)
	d := l.frame.back(Vec{math.Cos(a), math.Sin(a), 0})
	p := l.frame.back(Vec{.12*math.Sin(4*z) + r*math.Cos(a), .85 * r * math.Sin(a), 2*z - 1})
	return mul(p, l.scale), d
}

type guideHeight func(float64, float64) float64

func (l probeLoft) tessellate(n, h int, phase float64, height guideHeight) Scan {
	var s Scan
	put := func(p Vec) { s.Position = append(s.Position, p[:]...) }
	for j := 0; j <= h; j++ {
		z := float64(j) / float64(h)
		for i := range n {
			a := 2 * math.Pi * (float64(i) + phase) / float64(n)
			p, d := l.parent(a, z)
			put(add(p, mul(d, height(a, z)*l.scale)))
		}
	}
	k := len(s.Position) / 3
	put(l.frame.back(mul(Vec{0, 0, -1}, l.scale)))
	put(l.frame.back(mul(Vec{.12 * math.Sin(4), 0, 1}, l.scale)))
	for i := range n {
		a, b := i, (i+1)%n
		s.Index = append(s.Index, k, b, a, k+1, a+h*n, b+h*n)
		for j := range h {
			if (i+j)%2 == 0 {
				s.Index = append(s.Index, a, b, b+n, a, b+n, a+n)
			} else {
				s.Index = append(s.Index, a, b, a+n, b, b+n, a+n)
			}
			a += n
			b += n
		}
	}
	return s
}

func TestShoulderProbe(t *testing.T) {
	if os.Getenv("DESHIMATOR_SHOULDERS") != "1" {
		t.Skip("optional loft guide experiment")
	}
	for index, kind := range []string{"untouched", "single", "paired", "drifting", "asymmetric"} {
		l := probeLoft{MakeSectionFrame(Vec{17 + float64(index), -31.65, 61.25}), []float64{1, 30, .05, 211, 2.1}[index]}
		truth := func(a, z float64) float64 {
			if kind == "untouched" {
				return 0
			}
			center := 5.93 + .08*math.Sin(math.Pi*z)
			if kind == "drifting" {
				center += .54 * math.Sin(5*z)
			}
			left, right := .36, .36
			if kind == "asymmetric" {
				left, right = .29+.06*z, .56-.09*z
			}
			g := func(c, w float64) float64 { return (LoftLobe{center + c, w, 1}).value(a) }
			r := -.052 * g(0, .124)
			if kind != "single" {
				r += .032*g(-left, .11) + .027*g(right, .12)
			}
			return r * math.Sin(math.Pi*z)
		}
		observation := l.tessellate(112, 37, .42, truth)
		reference, tr, e := Normalize(l.tessellate(179, 57, .23, truth))
		if e != nil {
			t.Fatal(e)
		}
		p := BuildReport{Input: TopologyOf(reference.Position, reference.Index), Transform: tr, NormalizedTolerance: .00277 * IntrinsicExtent(reference)}
		p.SourceUnitGoal = p.NormalizedTolerance * tr.Scale
		src, e := witnessReferenceTree(reference)
		if e != nil {
			t.Fatal(e)
		}
		record := struct {
			Shape             string
			Goal              float64
			SupportedStations int
			Trials            []GeometryTrial
		}{Shape: kind, Goal: p.SourceUnitGoal}
		for _, mode := range []struct {
			name          string
			count         int
			track, refine bool
		}{{"parent", 0, false, false}, {"one", 1, false, false}, {"up-to-three", 3, false, false}, {"tracked-three", 3, true, false}, {"refined-one", 1, true, true}, {"refined-three", 3, true, true}} {
			count := mode.count
			var guides LoftResidualGuides
			if count > 0 {
				guides, e = FitLoftResidualGuides(observation, l.parent, l.scale, LoftGuideOptions{count, mode.track, mode.refine})
				if e != nil {
					t.Fatal(e)
				}
			}
			if count == 3 {
				record.SupportedStations = guides.SupportedStations
			}
			h := guides.Fraction
			mesh := l.tessellate(128, 44, .17, h)
			for j, x := range mesh.Position {
				mesh.Position[j] = (x - tr.Center[j%3]) / tr.Scale
			}
			q := geometryCandidate{mesh: Mesh{Position: mesh.Position, Index: mesh.Index, Vertices: len(mesh.Position) / 3, Triangles: len(mesh.Index) / 3}, trial: GeometryTrial{Stage: mode.name}}
			q.check(reference, &p, 25000, src)
			record.Trials = append(record.Trials, q.trial)
		}
		b, e := json.Marshal(record)
		if e != nil {
			t.Fatal(e)
		}
		t.Logf("SHOULDERS %s", b)
	}
}

func TestLoftResidualGuideAPI(t *testing.T) {
	l := probeLoft{MakeSectionFrame(Vec{12, 18, -23}), 5.62}
	obs := l.tessellate(108, 32, .32, func(a, z float64) float64 {
		return .042 * math.Exp(-10*math.Pow(math.Remainder(a-.2, 2*math.Pi), 2)) * math.Sin(math.Pi*z)
	})
	g, e := FitLoftResidualGuides(obs, l.parent, l.scale, LoftGuideOptions{3, true, true})
	if e != nil {
		t.Fatal(e)
	}
	if g.SupportedStations != 0 || math.Abs(g.Fraction(.2, .5)-.042) > .003 || g.Fraction(.2, 0) != 0 || g.Fraction(.2, 1) != 0 {
		t.Fatal("invalid guide recovery")
	}
	if _, e := FitLoftResidualGuides(obs, l.parent, l.scale, LoftGuideOptions{2, true, true}); e == nil {
		t.Fatal("unexpected guide count accepted")
	}
}

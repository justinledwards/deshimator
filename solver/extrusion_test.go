package solver

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"math"
	"slices"
	"testing"
)

func annulusFixture(n int) Scan {
	s := Scan{}
	for _, z := range []float64{0, 3} {
		for _, r := range []float64{10, 4} {
			for i := 0; i < n; i++ {
				a := 2 * math.Pi * float64(i) / float64(n)
				s.Position = append(s.Position, r*math.Cos(a), r*math.Sin(a), z)
			}
		}
	}
	// indices: bottom outer, bottom inner, top outer, top inner
	for i := 0; i < n; i++ {
		j := (i + 1) % n
		a, b, c, d := i, j, 2*n+i, 2*n+j
		p, q, r, u := n+i, n+j, 3*n+i, 3*n+j
		s.Index = append(s.Index, a, b, c, b, d, c, p, r, q, q, r, u, a, p, b, b, p, q, c, d, r, d, u, r)
	}
	return s
}
func TestDetectedStraightExtrusionScaleRotationReplay(t *testing.T) {
	for _, kind := range []string{"cube", "annulus", "two-cubes"} {
		for _, scale := range []float64{.02, 1, 50} {
			raw, _ := Demo("cube")
			if kind == "annulus" {
				raw = annulusFixture(96)
			}
			if kind == "two-cubes" {
				base := raw
				raw.Position = append([]float64(nil), base.Position...)
				raw.Index = append([]int(nil), base.Index...)
				n := len(base.Position) / 3
				for i, v := range base.Position {
					if i%3 == 0 {
						v += 200
					}
					raw.Position = append(raw.Position, v)
				}
				for _, i := range base.Index {
					raw.Index = append(raw.Index, i+n)
				}
			}
			for i := 0; i < len(raw.Position); i += 3 {
				x, y, z := raw.Position[i], raw.Position[i+1], raw.Position[i+2]
				raw.Position[i] = scale*(.8*x-.6*y) + 17
				raw.Position[i+1] = scale*(.6*x+.8*y) - 3
				raw.Position[i+2] = scale*z + 9
			}
			s, tr, e := Normalize(raw)
			if e != nil {
				t.Fatal(e)
			}
			tol := IntrinsicExtent(raw) * .00277 / tr.Scale
			r, _, e := DiscoverStraightExtrusion(s, tol)
			if e != nil {
				t.Fatalf("%s %g: %v", kind, scale, e)
			}
			m, e := GenerateStraightExtrusion(r)
			if e != nil {
				t.Fatal(e)
			}
			v := Validate(s, nil, m)
			d := ValidateDetail(s, m, 5000)
			if !v.Passed || d.Area.P95 > tol || d.ReverseArea.P95 > tol {
				t.Fatalf("%s %g geometry failed %v %v", kind, scale, v, d.Area)
			}
			b, _ := json.Marshal(r)
			var rr ExtrusionRecipe
			json.Unmarshal(b, &rr)
			q, e := GenerateStraightExtrusion(rr)
			if e != nil || !slices.Equal(m.Index, q.Index) || !slices.Equal(m.Position, q.Position) {
				t.Fatal("recipe replay changed geometry")
			}
		}
	}
}

func TestAutoStructuralDshReplay(t *testing.T) {
	raw := annulusFixture(96)
	r, e := Build(raw, BuildOptions{AutoStructural: true, RelativeTolerance: .00277, Target: 360, DetailSamples: 5000})
	if e != nil || r.Report.Mode != "analytic-extrusion" || !r.Report.GeometryPassed || !r.Report.SourceFree {
		t.Fatalf("structural selection failed %v %+v", e, r.Report)
	}
	gz, e := gzip.NewReader(bytes.NewReader(r.DSH))
	if e != nil {
		t.Fatal(e)
	}
	defer gz.Close()
	q, _, e := SolveDeshimator(gz, nil)
	if e != nil {
		t.Fatal(e)
	}
	var stl bytes.Buffer
	if e = WriteSTL(&stl, q.Mesh); e != nil || !bytes.Equal(stl.Bytes(), r.STL) {
		t.Fatal("analytic DSH byte-for-byte STL replay failed")
	}
}

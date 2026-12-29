package solver

import (
	"bytes"
	"compress/gzip"
	"slices"
	"testing"
)

func TestGenericShapes(t *testing.T) {
	for _, kind := range []string{"sphere", "torus", "wavy", "cube"} {
		t.Run(kind, func(t *testing.T) {
			s, e := Demo(kind)
			if e != nil {
				t.Fatal(e)
			}
			r, e := Build(s, BuildOptions{Attempts: 3, DetailSamples: 10000})
			if e != nil {
				t.Fatal(e)
			}
			t.Logf("input %d output %d, P95 %.4f curvature %.4f, topology %+v, pass=%v, time %.0f ms", r.Report.Input.Triangles, r.Report.Output.Triangles, r.Report.Detail.Area.P95, r.Report.Detail.HighCurvature.P95, r.Report.Output, r.Report.Passed, r.Report.ElapsedMS)
			gz, e := gzip.NewReader(bytes.NewReader(r.DSH))
			if e != nil {
				t.Fatal(e)
			}
			defer gz.Close()
			q, _, e := SolveDeshimator(gz, nil)
			if e != nil {
				t.Fatal(e)
			}
			if !slices.Equal(q.Mesh.Position, r.Mesh.Position) || !slices.Equal(q.Mesh.Index, r.Mesh.Index) {
				t.Fatal("roundtrip changed mesh")
			}
			if kind == "sphere" || kind == "torus" || kind == "wavy" {
				if !r.Report.Passed {
					t.Fatal("smooth analytic test failed independent validation")
				}
				if r.Report.Output.Components != 1 || r.Report.Output.Euler != r.Report.Input.Euler || r.Report.Output.Boundary != 0 {
					t.Fatalf("source topology not retained")
				}
			}
		})
	}
}

func TestRestoresSourceCoordinates(t *testing.T) {
	s, _ := Demo("torus")
	for i, v := range s.Position {
		s.Position[i] = v*.01 + []float64{100, 250, -50}[i%3]
	}
	r, e := Build(s, BuildOptions{Target: 2500, Attempts: 2, DetailSamples: 10000})
	if e != nil {
		t.Fatal(e)
	}
	if !r.Report.Passed || r.Report.Transform.Scale < .0099 || r.Report.Transform.Scale > .0101 {
		t.Fatalf("scale or validation %v", r.Report.Transform)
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
	if !slices.Equal(q.Mesh.Position, r.Mesh.Position) || !slices.Equal(q.Mesh.Index, r.Mesh.Index) {
		t.Fatal("lost original transform")
	}
	var stl bytes.Buffer
	if e = WriteSTL(&stl, q.Mesh); e != nil {
		t.Fatal(e)
	}
	if !bytes.Equal(stl.Bytes(), r.STL) {
		t.Fatal("STL import changed bytes")
	}
}

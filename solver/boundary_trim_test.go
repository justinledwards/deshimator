package solver

import (
	"bytes"
	"compress/gzip"
	"io"
	"math"
	"testing"
)

func testOpenPatch(nx, ny int, lo, hi Vec) Scan {
	var s Scan
	for y := 0; y <= ny; y++ {
		for x := 0; x <= nx; x++ {
			u, v := float64(x)/float64(nx), float64(y)/float64(ny)
			s.Position = append(s.Position, lo[0]+(hi[0]-lo[0])*u, lo[1]+(hi[1]-lo[1])*v, lo[2]+(hi[2]-lo[2])*(.5+.5*math.Sin(2*math.Pi*u)*math.Sin(math.Pi*v)))
		}
	}
	for y := 0; y < ny; y++ {
		for x := 0; x < nx; x++ {
			a := y*(nx+1) + x
			b := a + 1
			c := a + nx + 1
			d := c + 1
			s.Index = append(s.Index, a, b, d, a, d, c)
		}
	}
	return s
}
func TestMeasuredBoundaryTrimsAndReplays(t *testing.T) {
	s := testOpenPatch(40, 30, Vec{-20, -15, -.5}, Vec{20, 15, .5})
	o := BuildOptions{BoundaryTrim: true, Target: 1000, AbsoluteTolerance: .5, Attempts: 4, DetailSamples: 5000}
	r, err := Build(s, o)
	if err != nil {
		t.Fatal(err)
	}
	if !r.Report.BoundaryTrimApplied || !r.Report.Accepted || r.Report.SourceBoundaryLoops != 1 || r.Report.OutputBoundaryLoops != 1 || r.Report.OutputBoundaryBadVertices != 0 || !r.Report.Dimensions.Passed || r.Report.Output.NonManifold != 0 || r.Report.Output.Degenerate != 0 || r.Report.Validation.Crossings != 0 || r.Report.Output.Components != 1 {
		t.Fatalf("trim geometry failed: dims=%+v, output=%+v crossings=%d", r.Report.Dimensions, r.Report.Output, r.Report.Validation.Crossings)
	}
	t.Logf("triangles %d, dimensions %.6f mm, accepted %v", r.Mesh.Triangles, r.Report.Dimensions.MaxError, r.Report.Accepted)
	gz, e := gzip.NewReader(bytes.NewReader(r.DSH))
	if e != nil {
		t.Fatal(e)
	}
	defer gz.Close()
	var h [8]byte
	if _, e = io.ReadFull(gz, h[:]); e != nil || h != containerMagic3 {
		t.Fatal("trim must use DSHM3")
	}
	gz.Close()
	gz, e = gzip.NewReader(bytes.NewReader(r.DSH))
	if e != nil {
		t.Fatal(e)
	}
	defer gz.Close()
	q, _, e := SolveDeshimator(gz, nil)
	if e != nil {
		t.Fatal(e)
	}
	var out bytes.Buffer
	if e = WriteSTL(&out, q.Mesh); e != nil {
		t.Fatal(e)
	}
	if !bytes.Equal(out.Bytes(), r.STL) {
		t.Fatal("trimmed recipe did not replay exactly")
	}
}
func TestBoundaryValidationRejectsMalformedRecipe(t *testing.T) {
	r := Recipe{Lo: Vec{-1, -1, -1}, Hi: Vec{1, 1, 1}}
	c := Config{BoundaryTrim: &MeasuredBoundary{Scale: 1, NormalScale: 1, Curves: []Curve{{Length: 1e12, Controls: make([]Vec, 4), Normals: make([]Vec, 4)}}}}
	if validateGrid(r, c) == nil {
		t.Fatal("unbounded trim recipe accepted")
	}
}

func TestBoundaryTrimSkipsClosedMesh(t *testing.T) {
	s, e := Demo("cube")
	if e != nil {
		t.Fatal(e)
	}
	for _, structural := range []bool{false, true} {
		r, e := Build(s, BuildOptions{BoundaryTrim: true, AutoStructural: structural, Target: 1000, AbsoluteTolerance: .5, Attempts: 1, DetailSamples: 1000})
		if e != nil {
			t.Fatalf("closed flag should not abort: %v", e)
		}
		if r.Report.BoundaryTrimApplied || r.Config.BoundaryTrim != nil {
			t.Fatal("trim applied to closed input")
		}
		if len(r.Report.Warnings) == 0 {
			t.Fatal("missing skip warning")
		}
	}
}

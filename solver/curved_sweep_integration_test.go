package solver

import (
	"bytes"
	"compress/gzip"
	"io"
	"os"
	"path/filepath"
	"testing"
)

func independentSweepCases() map[string]Scan {
	return map[string]Scan{
		"asymmetric-pentagon": sweepFixture([][2]float64{{-3, -1}, {1, -2}, {3, 0}, {1, 2}, {-2, 1}}, 180, 1.48, 27, 1, 0, 0, 0, true),
		"trapezoid-small":     sweepFixture([][2]float64{{-2, -1}, {2, -1}, {1, 1.5}, {-1, 1.5}}, 160, 2.12, 18, .11, 0, 0, 0, true),
		"circle":              sweepFixture(circleFixture(96, 2), 160, 1.31, 20, 1, 0, 0, 0, true),
	}
}
func TestAutoStructuralCurvedSweep(t *testing.T) {
	for name, raw := range independentSweepCases() {
		t.Run(name, func(t *testing.T) {
			src, _ := sweepSTL(t, Mesh{Position: raw.Position, Index: raw.Index, Vertices: len(raw.Position) / 3, Triangles: len(raw.Index) / 3})
			r, e := Build(src, BuildOptions{AutoStructural: true, RelativeTolerance: .00277, Target: len(src.Index) / 10, DetailSamples: 25000})
			if e != nil {
				t.Fatal(e)
			}
			if !r.Report.Accepted || r.Report.Mode != "analytic-curved-sweep" || !r.Report.Volume.Passed {
				t.Fatalf("curved sweep failed: mode=%s geometry=%v accepted=%v warnings=%v", r.Report.Mode, r.Report.GeometryPassed, r.Report.Accepted, r.Report.Warnings)
			}
			gz, e := gzip.NewReader(bytes.NewReader(r.DSH))
			if e != nil {
				t.Fatal(e)
			}
			var magic [8]byte
			if _, e = io.ReadFull(gz, magic[:]); e != nil || magic != sweepMagic {
				t.Fatal("invalid versioned sweep header")
			}
			gz.Close()
			gz, e = gzip.NewReader(bytes.NewReader(r.DSH))
			if e != nil {
				t.Fatal(e)
			}
			q, _, e := SolveDeshimator(gz, nil)
			gz.Close()
			if e != nil {
				t.Fatal(e)
			}
			var b bytes.Buffer
			WriteSTL(&b, q.Mesh)
			if !bytes.Equal(b.Bytes(), r.STL) {
				t.Fatal("normal unpack replay mismatch")
			}
			t.Logf("%d → %d triangles; %d-byte DSHS1; normalized/physical P95 %.6f/%.6f; max dims %.6f; goal %.6f", r.Report.Input.Triangles, r.Report.Output.Triangles, len(r.DSH), r.Report.Detail.Area.P95, r.Report.SourceUnitsP95, r.Report.Dimensions.MaxError, r.Report.SourceUnitGoal)
		})
	}
}
func TestWriteSweepCLIFixtures(t *testing.T) {
	dir := os.Getenv("DESHIMATOR_SWEEP_FIXTURES")
	if dir == "" {
		t.Skip("set fixture destination")
	}
	if e := os.MkdirAll(dir, 0755); e != nil {
		t.Fatal(e)
	}
	for id, s := range independentSweepCases() {
		var b bytes.Buffer
		if e := WriteSTL(&b, Mesh{Position: s.Position, Index: s.Index, Vertices: len(s.Position) / 3, Triangles: len(s.Index) / 3}); e != nil {
			t.Fatal(e)
		}
		if e := os.WriteFile(filepath.Join(dir, id+".stl"), b.Bytes(), 0644); e != nil {
			t.Fatal(e)
		}
	}
}

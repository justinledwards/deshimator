package solver

import (
	"bytes"
	"compress/gzip"
	"io"
	"testing"
)

func TestAutoStructuralVariableSweep(t *testing.T) {
	rect := [][2]float64{{-2, -1}, {2, -1}, {2, 1}, {-2, 1}}
	cases := map[string]Scan{
		"combined-taper-twist": variableFixture(rect, 180, 1.48, 24, 1, .7, 1.4, .23, 0, 0),
		"twisted-rectangle":    variableFixture(rect, 180, 1.62, 20, 1, 1, 1, .7, 0, 0),
		"round-to-ellipse":     variableFixture(circleFixture(96, 2), 180, 1.38, 20, .13, 1.5, .75, 0, 0, 0),
	}
	for name, raw := range cases {
		t.Run(name, func(t *testing.T) {
			src, _ := sweepSTL(t, Mesh{Position: raw.Position, Index: raw.Index, Vertices: len(raw.Position) / 3, Triangles: len(raw.Index) / 3})
			r, e := Build(src, BuildOptions{AutoStructural: true, RelativeTolerance: .00277, Target: len(src.Index) / 10, DetailSamples: 25000})
			if e != nil {
				t.Fatal(e)
			}
			if !r.Report.Accepted || r.Report.Mode != "analytic-variable-sweep" || !r.Report.Volume.Passed {
				t.Fatalf("mode=%s accepted=%v warnings=%v", r.Report.Mode, r.Report.Accepted, r.Report.Warnings)
			}
			gz, e := gzip.NewReader(bytes.NewReader(r.DSH))
			if e != nil {
				t.Fatal(e)
			}
			var magic [8]byte
			if _, e = io.ReadFull(gz, magic[:]); e != nil || magic != variableSweepMagic {
				t.Fatal("invalid variable sweep header")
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
			if e = WriteSTL(&b, q.Mesh); e != nil || !bytes.Equal(b.Bytes(), r.STL) {
				t.Fatal("normal unpack differs")
			}
			t.Logf("%d → %d triangles, %d bytes, worst region source units %.6f, goal %.6f, total %.1f ms", r.Report.Input.Triangles, r.Report.Output.Triangles, len(r.DSH), r.Report.Detail.WorstBins[0].Stats.P95*r.Report.Transform.Scale, r.Report.SourceUnitGoal, r.Report.ElapsedMS)
		})
	}
}

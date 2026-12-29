package solver

import "testing"

func TestBuildResultFlags(t *testing.T) {
	for _, tc := range []struct {
		geom            bool
		in, out, target int
		accepted        bool
	}{
		{true, 100, 40, 50, true}, {true, 100, 55, 50, false}, {true, 100, 100, 100, false}, {false, 100, 40, 50, false},
	} {
		r := BuildResult{Report: BuildReport{Passed: tc.geom, Input: Topology{Triangles: tc.in}, Output: Topology{Triangles: tc.out}, TriangleGoal: tc.target}, DSH: []byte{1}}
		finalizeBuildFlags(&r)
		if r.Report.GeometryPassed != tc.geom || r.Report.Accepted != tc.accepted || !r.Report.SourceFree {
			t.Fatalf("bad flags %+v", r.Report)
		}
		r.Report.Mode = "source-detail"
		r.DSH = nil
		finalizeBuildFlags(&r)
		if r.Report.SourceFree {
			t.Fatal("source detail mislabeled")
		}
	}
}

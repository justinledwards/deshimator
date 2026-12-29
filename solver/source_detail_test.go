package solver

import (
	"os"
	"testing"
)

func TestCleanSourceCollinearSeam(t *testing.T) {
	// Tetrahedron, one side split at midpoint of edge 0--1 but its
	// neighboring side still has a long edge. Collinear face encodes seam.
	s := Scan{Position: []float64{0, 0, 0, 10, 0, 0, 0, 10, 0, 0, 0, 10, 5, 0, 0}, Index: []int{
		0, 2, 1, 0, 4, 3, 4, 1, 3, 1, 2, 3, 2, 0, 3, 0, 1, 4, 0, 0, 1,
	}}
	q := CleanSourceSurface(s)
	topo := TopologyOf(q.Position, q.Index)
	if topo.Triangles != 6 || topo.Boundary != 0 || topo.NonManifold != 0 || topo.Degenerate != 0 || topo.Euler != 2 {
		t.Fatalf("bad cleaned seam %+v", topo)
	}
}
func TestSourceDetailMode(t *testing.T) {
	for _, kind := range []string{"cube", "torus"} {
		t.Run(kind, func(t *testing.T) {
			s, _ := Demo(kind)
			target := 8000
			if kind == "cube" {
				target = 12
			}
			r, e := Build(s, BuildOptions{SourceDetail: true, Target: target, Tolerance: .5, DetailSamples: 5000, SourceRepairLimit: .05})
			if e != nil {
				t.Fatal(e)
			}
			p := r.Report
			if !p.Passed || p.Mode != "source-detail" || len(r.DSH) > 0 || r.Mesh.Triangles > target || p.Output.Boundary != 0 || p.Output.Euler != p.MeasurementTopology.Euler || p.Validation.Crossings != 0 || len(r.STL) != 84+50*r.Mesh.Triangles {
				t.Fatalf("bad source-detail result: %+v", p)
			}
			file := t.TempDir() + "/out.stl"
			if e = os.WriteFile(file, r.STL, 0600); e != nil {
				t.Fatal(e)
			}
			raw, e := LoadScan(file, 1)
			if e != nil {
				t.Fatal(e)
			}
			raw, _, e = Normalize(raw)
			if e != nil {
				t.Fatal(e)
			}
			if topo := TopologyOf(raw.Position, raw.Index); topo != p.Output {
				t.Fatalf("STL topology differs: %+v vs %+v", topo, p.Output)
			}
		})
	}
}

func TestManifoldFansTouchingVertex(t *testing.T) {
	// Two tetrahedra with exactly one shared vertex. All edges have two
	// incident faces, but the shared vertex has two disconnected fans.
	idx := []int{0, 2, 1, 0, 1, 3, 1, 2, 3, 2, 0, 3, 0, 5, 4, 0, 4, 6, 4, 5, 6, 5, 0, 6}
	f, w := ManifoldFans(idx, 7)
	if f != 1 || w != 0 {
		t.Fatalf("fans=%d winding=%d", f, w)
	}
}

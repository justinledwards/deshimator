package solver

import (
	"bytes"
	"compress/gzip"
	"testing"
)

// Generate independent voxel-prism geometry, with one cap tile per occupied
// grid cell. No candidate triangulation or profile code is used to make input.
func gridPerforatedPlateFixture() Scan {
	const nx, ny = 24, 18
	occupied := func(x, y int) bool {
		return x >= 0 && x < nx && y >= 0 && y < ny && !(x >= 4 && x < 8 && y >= 3 && y < 8) && !(x >= 13 && x < 19 && y >= 7 && y < 12) && !(x >= 18 && y >= 15)
	}
	var s Scan
	vmap := map[[3]int]int{}
	at := func(x, y, z int) int {
		k := [3]int{x, y, z}
		if i, ok := vmap[k]; ok {
			return i
		}
		i := len(s.Position) / 3
		vmap[k] = i
		s.Position = append(s.Position, float64(x), float64(y), float64(z)*3)
		return i
	}
	for y := 0; y < ny; y++ {
		for x := 0; x < nx; x++ {
			if !occupied(x, y) {
				continue
			}
			corners := [4][2]int{{x, y}, {x + 1, y}, {x + 1, y + 1}, {x, y + 1}}
			var lo, hi [4]int
			for j, q := range corners {
				lo[j] = at(q[0], q[1], 0)
				hi[j] = at(q[0], q[1], 1)
			}
			s.Index = append(s.Index, lo[2], lo[1], lo[0], lo[3], lo[2], lo[0], hi[0], hi[1], hi[2], hi[0], hi[2], hi[3])
			for j, n := range [4][2]int{{x, y - 1}, {x + 1, y}, {x, y + 1}, {x - 1, y}} {
				if occupied(n[0], n[1]) {
					continue
				}
				k := (j + 1) % 4
				s.Index = append(s.Index, lo[j], lo[k], hi[k], lo[j], hi[k], hi[j])
			}
		}
	}
	return s
}
func TestIndependentGridPerforatedPlate(t *testing.T) {
	src := gridPerforatedPlateFixture()
	r, e := Build(src, BuildOptions{AutoStructural: true, AbsoluteTolerance: .05, Target: 300, DetailSamples: 5000})
	if e != nil {
		t.Fatal(e)
	}
	if r.Report.Mode != "analytic-extrusion" || !r.Report.Accepted || !r.Report.Volume.Passed {
		t.Fatalf("independent fixture rejected: mode=%s passed=%v target=%v warnings=%v", r.Report.Mode, r.Report.GeometryPassed, r.Report.TargetMet, r.Report.Warnings)
	}
	t.Logf("%d -> %d triangles, %d-byte recipe, volume %.9g -> %.9g", r.Report.Input.Triangles, r.Report.Output.Triangles, len(r.DSH), r.Report.Volume.InputVolume, r.Report.Volume.OutputVolume)
	gz, e := gzip.NewReader(bytes.NewReader(r.DSH))
	if e != nil {
		t.Fatal(e)
	}
	defer gz.Close()
	q, _, e := SolveDeshimator(gz, nil)
	if e != nil {
		t.Fatal(e)
	}
	var b bytes.Buffer
	WriteSTL(&b, q.Mesh)
	if !bytes.Equal(b.Bytes(), r.STL) {
		t.Fatal("replay mismatch")
	}
}

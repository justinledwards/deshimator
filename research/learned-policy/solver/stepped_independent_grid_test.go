package solver

import (
	"bytes"
	"compress/gzip"
	"math"
	"testing"
)

// Independent solid-cell exterior (no profile, cap or solver code in input).
func steppedGridFixture() Scan {
	occupied := func(x, y, z int) bool {
		if z < 0 || z >= 7 {
			return false
		}
		if z < 3 {
			return x >= 0 && x < 18 && y >= 0 && y < 14
		}
		if z < 5 {
			return x >= 3 && x < 15 && y >= 2 && y < 12
		}
		return x >= 5 && x < 13 && y >= 4 && y < 10
	}
	var s Scan
	vmap := map[[3]int]int{}
	at := func(v [3]int) int {
		if i, ok := vmap[v]; ok {
			return i
		}
		i := len(s.Position) / 3
		vmap[v] = i
		s.Position = append(s.Position, float64(v[0]), float64(v[1]), float64(v[2]))
		return i
	}
	// Each face CCW when seen from outside the occupied cell.
	dirs := [][3]int{{-1, 0, 0}, {1, 0, 0}, {0, -1, 0}, {0, 1, 0}, {0, 0, -1}, {0, 0, 1}}
	faces := [][4][3]int{
		{{0, 0, 0}, {0, 0, 1}, {0, 1, 1}, {0, 1, 0}}, {{1, 0, 0}, {1, 1, 0}, {1, 1, 1}, {1, 0, 1}},
		{{0, 0, 0}, {1, 0, 0}, {1, 0, 1}, {0, 0, 1}}, {{0, 1, 0}, {0, 1, 1}, {1, 1, 1}, {1, 1, 0}},
		{{0, 0, 0}, {0, 1, 0}, {1, 1, 0}, {1, 0, 0}}, {{0, 0, 1}, {1, 0, 1}, {1, 1, 1}, {0, 1, 1}},
	}
	for z := 0; z < 7; z++ {
		for y := 0; y < 14; y++ {
			for x := 0; x < 18; x++ {
				if !occupied(x, y, z) {
					continue
				}
				for j, d := range dirs {
					if occupied(x+d[0], y+d[1], z+d[2]) {
						continue
					}
					var q [4]int
					for k, v := range faces[j] {
						q[k] = at([3]int{x + v[0], y + v[1], z + v[2]})
					}
					s.Index = append(s.Index, q[0], q[1], q[2], q[0], q[2], q[3])
				}
			}
		}
	}
	return s
}
func TestIndependentSteppedGrid(t *testing.T) {
	for _, angle := range []float64{0, .61} {
		s := steppedGridFixture()
		if angle != 0 {
			for i := 0; i < len(s.Position); i += 3 {
				x, y, z := s.Position[i], s.Position[i+1], s.Position[i+2]
				c, d := math.Cos(angle), math.Sin(angle)
				s.Position[i], s.Position[i+1], s.Position[i+2] = x+37, c*y-d*z-22, d*y+c*z+16
			}
		}
		r, e := Build(s, BuildOptions{AutoStructural: true, AbsoluteTolerance: .05, Target: 300, DetailSamples: 5000})
		if e != nil {
			t.Fatal(e)
		}
		if !r.Report.Accepted || r.Report.Mode != "analytic-stepped" || !r.Report.Volume.Passed {
			t.Fatalf("independent stepped input rejected: %s %v %v", r.Report.Mode, r.Report.Accepted, r.Report.Warnings)
		}
		t.Logf("angle %.2f, %d -> %d triangles; %d byte recipe; volume %.8f to %.8f", angle, r.Report.Input.Triangles, r.Report.Output.Triangles, len(r.DSH), r.Report.Volume.InputVolume, r.Report.Volume.OutputVolume)
		gz, e := gzip.NewReader(bytes.NewReader(r.DSH))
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
			t.Fatal("replay mismatch")
		}
	}
}

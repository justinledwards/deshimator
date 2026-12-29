package solver

import (
	"math"
	"reflect"
	"testing"
)

func TestStraightFeatureChainAndPlanarBorder(t *testing.T) {
	// A box whose 4 mm lower edge is subdivided at x=2.
	// Flat internal diagonals are not creases.
	var p []Vec
	for _, z := range []float64{0, 3} {
		for _, y := range []float64{0, 3} {
			for _, x := range []float64{0, 2, 4} {
				p = append(p, Vec{x, y, z})
			}
		}
	}
	var f [][3]int
	quad := func(a, b, c, d int) { f = append(f, [3]int{a, b, c}, [3]int{a, c, d}) }
	for i := 0; i < 2; i++ {
		quad(i, i+3, i+4, i+1)
		quad(i+6, i+7, i+10, i+9)
		quad(i, i+1, i+7, i+6)
		quad(i+3, i+9, i+10, i+4)
	}
	quad(0, 6, 9, 3)
	quad(2, 5, 11, 8)
	m := triMesh{p: p, f: f}
	paths := straightFeaturePaths(m)
	if len(paths) != 12 {
		t.Fatalf("box expected 12 edges, got %d", len(paths))
	}
	for _, path := range paths {
		if math.Abs(path.Length-3) > 1e-10 && math.Abs(path.Length-4) > 1e-10 {
			t.Fatalf("unexpected diagonal: %v", path)
		}
	}
	plane := planarBorderPaths(m)
	if len(plane) != 12 {
		t.Fatalf("box expected 12 plane borders, got %d", len(plane))
	}
	var scan Scan
	for _, v := range p {
		scan.Position = append(scan.Position, v[:]...)
	}
	for _, v := range f {
		scan.Index = append(scan.Index, v[:]...)
	}
	prediction := PredictMirrorCreases(scan, MirrorPlane{Vec{0, 1, 0}, 1.5}, .025)
	if !prediction.ExactGeometryEqual || prediction.Predicted == 0 {
		t.Fatalf("directed crease prediction mismatch: %+v", prediction)
	}
	base := FeatureSearchParallelStudy(scan, 24, .1, 64, .64, 1)
	base.Milliseconds = 0
	for _, w := range []int{2, 3} {
		v := FeatureSearchParallelStudy(scan, 24, .1, 64, .64, w)
		v.Milliseconds = 0
		if !reflect.DeepEqual(base, v) {
			t.Fatalf("parallel changed output with %d workers", w)
		}
	}
	seeds := straightFeatureSeeds(paths, 128)
	if len(seeds) != 128 {
		t.Fatalf("budget %d", len(seeds))
	}
}

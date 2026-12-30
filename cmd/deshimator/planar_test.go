package main

import (
	"fmt"
	"math"
	"path/filepath"
	"testing"

	"deshimator/solver"
)

func planarTestScan(n int, holes func(x, y int) bool) solver.Scan {
	id := make([][]int, n+1)
	var pos []float64
	for y := 0; y <= n; y++ {
		id[y] = make([]int, n+1)
		for x := 0; x <= n; x++ {
			id[y][x] = len(pos) / 3
			pos = append(pos, float64(x), float64(y), 0)
		}
	}
	var idx []int
	for y := 0; y < n; y++ {
		for x := 0; x < n; x++ {
			if holes != nil && holes(x, y) {
				continue
			}
			a, b, c, d := id[y][x], id[y][x+1], id[y+1][x+1], id[y+1][x]
			idx = append(idx, a, b, c, a, c, d)
		}
	}
	return solver.Scan{Position: pos, Index: idx}
}

func TestCLIPlanarExactAndNearFlags(t *testing.T) {
	dir := t.TempDir()
	hole := func(x, y int) bool { return x >= 3 && x < 5 && y >= 3 && y < 5 }
	plate := planarTestScan(8, hole)
	in := writeCLIJSON(t, dir, "plate.json", plate)
	out := filepath.Join(dir, "out", "plate")
	pack([]string{"-in", in, "-source-detail", "-source-planar-regions", "-target", "16", "-detail", "2000", "-out", out}, false)
	rep := readCLIReport(t, out)
	pl, ok := rep["SourcePlanar"].(map[string]any)
	if !ok || pl["Mode"] != "exact" || pl["Holes"] != float64(1) {
		t.Fatalf("missing exact planar report: %v", rep["SourcePlanar"])
	}
	if rep["GeometryPassed"] != true {
		t.Fatalf("planar exact output failed geometry: %v", rep["Warnings"])
	}
	stl := readSTLCount(t, out+".stl")
	if stl == 0 || stl > 16 {
		t.Fatalf("planar exact output triangles %d", stl)
	}

	// Near mode CLI path on a rotated/noisy plane.
	base := planarTestScan(6, nil)
	cz, sz := math.Cos(.37), math.Sin(.37)
	cx, sx := math.Cos(.91), math.Sin(.91)
	for i := 0; i < len(base.Position); i += 3 {
		x, y, z := base.Position[i], base.Position[i+1], base.Position[i+2]
		u := x*cz - y*sz
		v := x*sz + y*cz
		v, z = v*cx-z*sx, v*sx+z*cx
		noise := math.Sin(float64(i/3)*1.7) * .002
		base.Position[i], base.Position[i+1], base.Position[i+2] = u+10, v-3, z+7+noise
	}
	nin := writeCLIJSON(t, dir, "near.json", base)
	nout := filepath.Join(dir, "out", "near")
	pack([]string{"-in", nin, "-source-detail", "-source-planar-regions", "-source-planar-near", "-target", "100", "-detail", "2000", "-out", nout}, false)
	nrep := readCLIReport(t, nout)
	npl, ok := nrep["SourcePlanar"].(map[string]any)
	if !ok || npl["Mode"] != "near" || npl["ReplacedComponents"] == float64(0) {
		t.Fatalf("missing near planar report: %v", nrep["SourcePlanar"])
	}
	if nrep["GeometryPassed"] != true {
		t.Fatalf("near planar output failed geometry: %v", nrep["Warnings"])
	}
	if nt := readSTLCount(t, nout+".stl"); nt >= len(base.Index)/3 {
		t.Fatalf("near planar output not reduced: %d", nt)
	}
}

func readSTLCount(t *testing.T, path string) int {
	t.Helper()
	f, err := solver.LoadScan(path, 1)
	if err != nil {
		t.Fatal(err)
	}
	return len(f.Index) / 3
}

func TestCLISourceDetailOptionsDefaultUnchanged(t *testing.T) {
	// Ensure the new opt-in flags are rejected quietly absent and defaults do
	// not emit new report fields.
	dir := t.TempDir()
	s := planarTestScan(4, nil)
	in := writeCLIJSON(t, dir, "p.json", s)
	out := filepath.Join(dir, "out", "p")
	pack([]string{"-in", in, "-source-detail", "-target", "100", "-detail", "2000", "-out", out}, false)
	rep := readCLIReport(t, out)
	if _, found := rep["SourcePlanar"]; found {
		t.Fatalf("default emitted SourcePlanar: %v", rep["SourcePlanar"])
	}
	if rep["GeometryPassed"] != true {
		t.Fatalf("default planar test failed: %v %v", rep["Warnings"], fmt.Sprint(rep["SourcePlanar"]))
	}
}

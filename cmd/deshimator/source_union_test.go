package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"deshimator/solver"
)

func cliAppendScans(a, b solver.Scan) solver.Scan {
	out := solver.Scan{Position: append([]float64(nil), a.Position...), Index: append([]int(nil), a.Index...)}
	off := len(a.Position) / 3
	out.Position = append(out.Position, b.Position...)
	for _, i := range b.Index {
		out.Index = append(out.Index, i+off)
	}
	return out
}

func cliBox(lo, hi [3]float64, reverse bool) solver.Scan {
	s := solver.Scan{Position: []float64{
		lo[0], lo[1], lo[2], hi[0], lo[1], lo[2], hi[0], hi[1], lo[2], lo[0], hi[1], lo[2],
		lo[0], lo[1], hi[2], hi[0], lo[1], hi[2], hi[0], hi[1], hi[2], lo[0], hi[1], hi[2],
	}}
	f := [][3]int{
		{0, 3, 2}, {0, 2, 1}, {4, 5, 6}, {4, 6, 7},
		{0, 1, 5}, {0, 5, 4}, {3, 7, 6}, {3, 6, 2},
		{0, 4, 7}, {0, 7, 3}, {1, 2, 6}, {1, 6, 5},
	}
	for _, t := range f {
		if reverse {
			s.Index = append(s.Index, t[0], t[2], t[1])
		} else {
			s.Index = append(s.Index, t[0], t[1], t[2])
		}
	}
	return s
}

func TestIntersectionsAndSourceUnionCommands(t *testing.T) {
	dir := t.TempDir()
	clean := cliBox([3]float64{0, 0, 0}, [3]float64{1, 1, 1}, false)
	cleanIn := writeCLIJSON(t, dir, "clean.json", clean)
	cleanOut := filepath.Join(dir, "ixclean")
	if code := intersectionsCommand([]string{"-in", cleanIn, "-out", cleanOut}); code != 0 {
		t.Fatalf("clean intersections exit=%d", code)
	}
	inter := cliAppendScans(
		cliBox([3]float64{0, 0, 0}, [3]float64{2, 2, 2}, false),
		cliBox([3]float64{1, 0.5, 0.5}, [3]float64{3, 1.5, 1.5}, false),
	)
	interIn := writeCLIJSON(t, dir, "inter.json", inter)
	o1 := filepath.Join(dir, "ix1")
	o2 := filepath.Join(dir, "ix2")
	if code := intersectionsCommand([]string{"-in", interIn, "-out", o1}); code != 2 {
		t.Fatalf("intersecting intersections exit=%d", code)
	}
	if code := intersectionsCommand([]string{"-in", interIn, "-out", o2}); code != 2 {
		t.Fatalf("repeat intersections exit=%d", code)
	}
	j1, _ := os.ReadFile(o1 + "-intersections.json")
	j2, _ := os.ReadFile(o2 + "-intersections.json")
	if string(j1) != string(j2) {
		t.Fatal("intersections CLI report not deterministic")
	}
	var ix map[string]any
	if err := json.Unmarshal(j1, &ix); err != nil {
		t.Fatal(err)
	}
	if ix["mode"] != "source-intersections" || ix["sourceDerived"] != true || ix["sourceFree"] != false || ix["recipeEmitted"] != false {
		t.Fatalf("intersection labels = %v", ix)
	}
	if _, err := os.Stat(o1 + ".dsh.gz"); err == nil {
		t.Fatal("intersections must not write DSH")
	}

	// Opt-in exact union on overlapping boxes.
	uOut := filepath.Join(dir, "union")
	if code := sourceCommand([]string{"-in", interIn, "-out", uOut, "-source-union"}); code != 0 {
		t.Fatalf("source-union exit=%d", code)
	}
	raw, err := os.ReadFile(uOut + "-report.json")
	if err != nil {
		t.Fatal(err)
	}
	var rep map[string]any
	if err := json.Unmarshal(raw, &rep); err != nil {
		t.Fatal(err)
	}
	if rep["mode"] != "source-union" || rep["sourceDerived"] != true || rep["sourceFree"] != false ||
		rep["recipeEmitted"] != false || rep["explicitOptIn"] != true || rep["exactUnion"] != true ||
		rep["approximate"] != false || rep["status"] != "exact" || rep["refused"] != false {
		t.Fatalf("union labels = %v", rep)
	}
	if _, err := os.Stat(uOut + ".stl"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(uOut + ".dsh.gz"); err == nil {
		t.Fatal("source-union must not write DSH")
	}

	// Refused ambiguous nested outward shells retain input and exit 2.
	nested := cliAppendScans(
		cliBox([3]float64{0, 0, 0}, [3]float64{3, 3, 3}, false),
		cliBox([3]float64{1, 1, 1}, [3]float64{2, 2, 2}, false),
	)
	nestedIn := writeCLIJSON(t, dir, "nested.json", nested)
	nOut := filepath.Join(dir, "nested")
	if code := sourceCommand([]string{"-in", nestedIn, "-out", nOut, "-source-union"}); code != 2 {
		t.Fatalf("refused union exit=%d want 2", code)
	}
	raw, err = os.ReadFile(nOut + "-report.json")
	if err != nil {
		t.Fatal(err)
	}
	var nr map[string]any
	if err := json.Unmarshal(raw, &nr); err != nil {
		t.Fatal(err)
	}
	if nr["status"] != "refused" || nr["refused"] != true || nr["retainedInput"] != true || nr["exactUnion"] != false {
		t.Fatalf("refused labels = %v", nr)
	}
}

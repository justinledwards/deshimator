package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"deshimator/solver"
)

func cliTestBox() solver.Scan {
	return solver.Scan{
		Position: []float64{
			0, 0, 0, 1, 0, 0, 1, 1, 0, 0, 1, 0,
			0, 0, 1, 1, 0, 1, 1, 1, 1, 0, 1, 1,
		},
		Index: []int{
			0, 3, 2, 0, 2, 1, 4, 5, 6, 4, 6, 7,
			0, 1, 5, 0, 5, 4, 3, 7, 6, 3, 6, 2,
			0, 4, 7, 0, 7, 3, 1, 2, 6, 1, 6, 5,
		},
	}
}

func writeCLIJSON(t *testing.T, dir, name string, s solver.Scan) string {
	t.Helper()
	raw, err := json.Marshal(s)
	if err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(dir, name)
	if err = os.WriteFile(p, raw, 0600); err != nil {
		t.Fatal(err)
	}
	return p
}

func readCLIReport(t *testing.T, prefix string) map[string]any {
	t.Helper()
	raw, err := os.ReadFile(prefix + "-report.json")
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err = json.Unmarshal(raw, &m); err != nil {
		t.Fatal(err)
	}
	if _, err = os.Stat(prefix + ".stl"); err != nil {
		t.Fatalf("missing STL output: %v", err)
	}
	if _, err = os.Stat(prefix + ".dsh.gz"); err == nil {
		t.Fatal("source repair must not emit a DSH recipe")
	}
	return m
}

func TestSourceCommandAndPackLabels(t *testing.T) {
	dir := t.TempDir()
	box := cliTestBox()
	in := writeCLIJSON(t, dir, "box.json", box)
	out := filepath.Join(dir, "out", "box")
	if code := sourceCommand([]string{"-in", in, "-out", out, "-detail", "64"}); code != 0 {
		t.Fatalf("clean source command exit=%d", code)
	}
	m := readCLIReport(t, out)
	if m["mode"] != "source-repair" || m["sourceDerived"] != true || m["sourceFree"] != false || m["status"] != "clean" {
		t.Fatalf("bad clean report labels: %v", m)
	}

	// Repaired duplicate face via pack -source-repair.
	dup := solver.Scan{Position: append([]float64(nil), box.Position...), Index: append(append([]int(nil), box.Index...), 0, 3, 2)}
	dupIn := writeCLIJSON(t, dir, "dup.json", dup)
	dupOut := filepath.Join(dir, "out", "dup")
	pack([]string{"-in", dupIn, "-source-repair", "-out", dupOut, "-source-detail-samples", "64"}, false)
	md := readCLIReport(t, dupOut)
	if md["status"] != "repaired" || md["mode"] != "source-repair" || md["sourceFree"] != false {
		t.Fatalf("bad repaired report: %v", md)
	}

	// Unsupported small open-boundary defect: exit status 2.
	missing := solver.Scan{Position: box.Position, Index: box.Index[3:]}
	missIn := writeCLIJSON(t, dir, "missing.json", missing)
	missOut := filepath.Join(dir, "out", "missing")
	if code := sourceCommand([]string{"-in", missIn, "-out", missOut, "-detail", "64"}); code != 2 {
		t.Fatalf("partial source command exit=%d want 2", code)
	}
	mm := readCLIReport(t, missOut)
	if mm["status"] != "partial" {
		t.Fatalf("bad partial report: %v", mm)
	}
}

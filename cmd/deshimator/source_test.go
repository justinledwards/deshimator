package main

import (
	"encoding/json"
	"net/url"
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

func TestSourceFallbackAndOutputCollision(t *testing.T) {
	box, err := solver.Demo("cube")
	if err != nil {
		t.Fatal(err)
	}
	opts := solver.BuildOptions{Target: 4, Attempts: 1, DetailSamples: 512, AbsoluteTolerance: .000001}
	v, e := webBuild(box, opts, url.Values{"safe-fallback": []string{"true"}})
	if e != nil {
		t.Fatal(e)
	}
	switch r := v.(type) {
	case solver.BuildResult:
		if r.Report.Mode != "source-detail" || !r.Report.GeometryPassed || r.Report.FallbackReason == "" || r.Report.SourceFree || len(r.DSH) != 0 || len(r.STL) == 0 {
			t.Fatal("invalid source-detail fallback")
		}
	case webSourceRepairResult:
		if r.SourceRepair.Status != "clean" || r.SourceRepair.FallbackReason == "" || r.SourceRepair.RecipeEmitted || r.SourceRepair.SourceFree || r.SourceRepair.Reduced || len(r.STL) == 0 {
			t.Fatal("invalid source repair fallback")
		}
	default:
		t.Fatal("unlabeled fallback")
	}

	dir := t.TempDir()
	prefix := filepath.Join(dir, "same")
	if e = os.WriteFile(prefix+".dsh.gz", []byte("existing recipe"), 0600); e != nil {
		t.Fatal(e)
	}
	if _, e = sourceFallbackOne(box, prefix, 128, "geometry gate failed"); e == nil {
		t.Fatal("overwrote stale recipe prefix")
	}
	b, e := os.ReadFile(prefix + ".dsh.gz")
	if e != nil || string(b) != "existing recipe" {
		t.Fatal("existing recipe changed")
	}
	if _, e = os.Stat(prefix + ".stl"); e == nil {
		t.Fatal("wrote new STL beside stale recipe")
	}
}
func TestWebSourcePartial(t *testing.T) {
	box := cliTestBox()
	box.Index = box.Index[3:]
	v, e := webBuild(box, solver.BuildOptions{DetailSamples: 128}, url.Values{"source-repair": []string{"true"}})
	if e != nil {
		t.Fatal(e)
	}
	r, ok := v.(webSourceRepairResult)
	if !ok || r.SourceRepair.Status != "partial" || r.SourceRepair.SourceFree || r.SourceRepair.RecipeEmitted || len(r.STL) == 0 {
		t.Fatal("partial not labeled")
	}
}

func TestWebSourceDetailUnfold(t *testing.T) {
	box := cliTestBox()
	box.Index = append(box.Index, box.Index[:3]...)
	o := solver.BuildOptions{SourceDetail: true, Target: 12, DetailSamples: 2000, AbsoluteTolerance: .05}
	v, e := webBuild(box, o, url.Values{})
	if e != nil {
		t.Fatal(e)
	}
	r, ok := v.(solver.BuildResult)
	if !ok || !r.Report.GeometryPassed || !r.Report.TargetMet || r.Report.Accepted || !r.Report.ReferenceDefective || r.Report.SourceUnfold == nil || r.Report.SourceUnfold.Folds == nil || !r.Report.SourceUnfold.Folds.Verified || len(r.DSH) != 0 {
		t.Fatalf("source-detail web result not validated or labeled: %+v", r.Report)
	}
	o.SourceDetail = false
	// Safe fallback is not allowed to accept a defective reference unless
	// the verified preprocessing and both sets of gates have succeeded.
	r, ok, _ = trySourceDetailFallback(box, o, "test reconstruction failure")
	if !ok || r.Report.SourceUnfold == nil || !r.Report.SourceUnfold.Folds.Verified || r.Report.OriginalDetail == nil || r.Report.FallbackReason == "" || r.Report.Accepted {
		t.Fatal("verified fallback not selected")
	}
}

// Preserve curve routing for clean inputs. A closed defective upload
// must use exactly the same verified route through browser and pack.
func TestRepairFirstDispatch(t *testing.T) {
	s := cliTestBox()
	if solver.ClosedSourceNeedsRepair(s) {
		t.Fatal("clean input sent to repair")
	}
	s.Index = append(s.Index, s.Index[:3]...)
	if !solver.ClosedSourceNeedsRepair(s) {
		t.Fatal("closed defect missed")
	}
	o := solver.BuildOptions{DetailSamples: 20000}
	v, e := webBuild(s, o, url.Values{"safe-fallback": {"true"}})
	if e != nil {
		t.Fatal(e)
	}
	r, ok := v.(solver.BuildResult)
	if !ok || r.Report.FallbackReason != repairFirstReason || !r.Report.GeometryPassed || r.Report.SourceUnfold == nil || !r.Report.SourceUnfold.Folds.Verified || r.Report.OriginalDetail == nil || r.Report.Accepted || r.Report.SourceFree || len(r.DSH) != 0 {
		t.Fatalf("automatic route failed or mislabeled: %T", v)
	}
	dir := t.TempDir()
	path := writeCLIJSON(t, dir, "dirty.json", s)
	prefix := filepath.Join(dir, "auto")
	pack([]string{"-in", path, "-out", prefix}, false)
	b, e := os.ReadFile(prefix + ".stl")
	if e != nil || string(b) != string(r.STL) {
		t.Fatal("browser/native repair route mismatch", e)
	}
	j := readCLIReport(t, prefix)
	if j["Accepted"] != false || j["ReferenceDefective"] != true || j["FallbackReason"] != repairFirstReason {
		t.Fatal("incorrect raw provenance")
	}
	// An existing explicit opt-out continues to use the ordinary solver.
	o.Attempts = 1
	v, e = webBuild(s, o, url.Values{"safe-fallback": {"false"}})
	if e == nil {
		if r, ok = v.(solver.BuildResult); !ok || r.Report.FallbackReason == repairFirstReason || r.Report.SourceUnfold != nil {
			t.Fatal("ignored opt-out")
		}
	}
}

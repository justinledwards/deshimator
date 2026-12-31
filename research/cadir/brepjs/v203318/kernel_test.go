package v203318_test

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"deshimator/research/cadir"
	v "deshimator/research/cadir/brepjs/v203318"
)

// Run this integration test with CADIR_BREPJS_NODE_MODULES pointing at the
// exactly pinned installation. Ordinary Go unit tests never download Node deps.
func TestNativeFixtureAndEdits(t *testing.T) {
	modules := os.Getenv("CADIR_BREPJS_NODE_MODULES")
	if modules == "" {
		t.Skip("set CADIR_BREPJS_NODE_MODULES for actual OCCT kernel execution")
	}
	modules, err := filepath.Abs(modules)
	if err != nil {
		t.Fatal(err)
	}
	a := v.Adapter{}
	base := cadir.Example(a.Target())
	type solid struct {
		ID     string  `json:"id"`
		Volume float64 `json:"volume"`
	}
	type report struct {
		Results []solid `json:"results"`
	}
	run := func(g cadir.Graph) (map[string]float64, []byte) {
		t.Helper()
		b, err := a.Compile(g)
		if err != nil {
			t.Fatal(err)
		}
		root := t.TempDir()
		for _, f := range b.Files {
			path := filepath.Join(root, f.Path)
			if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, f.Data, 0644); err != nil {
				t.Fatal(err)
			}
		}
		if err := os.Symlink(modules, filepath.Join(root, "node_modules")); err != nil {
			t.Fatal(err)
		}
		out := filepath.Join(root, "exports")
		cmd := exec.Command("node", filepath.Join(root, "run.mjs"), out)
		cmd.Dir = root
		if log, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("native kernel: %v\n%s", err, log)
		}
		data, err := os.ReadFile(filepath.Join(out, "native-report.json"))
		if err != nil {
			t.Fatal(err)
		}
		var r report
		if err := json.Unmarshal(data, &r); err != nil {
			t.Fatal(err)
		}
		volumes := map[string]float64{}
		for _, s := range r.Results {
			volumes[s.ID] = s.Volume
		}
		ring, err := os.ReadFile(filepath.Join(out, "placed-ring.stl"))
		if err != nil {
			t.Fatal(err)
		}
		return volumes, ring
	}
	volumes, ring := run(base)
	want := map[string]float64{"finished-block": 30*20*8 - math.Pi*3*3*8 - 8*(1-math.Pi/4), "placed-ring": math.Pi * (6*6 - 4*4) * 4, "tapered-solid": 10.0 * (144 + 64 + 96) / 3.0}
	for id, n := range want {
		if math.Abs(volumes[id]-n) > 1e-6 {
			t.Fatalf("%s: %v vs analytic %v", id, volumes[id], n)
		}
	}
	radius, err := base.SetParameter("edge-radius", .5)
	if err != nil {
		t.Fatal(err)
	}
	moved, err := radius.Graph.MoveHandle("loft-high", "a", cadir.Vec3{1.5, 37, 10})
	if err != nil {
		t.Fatal(err)
	}
	changed, otherRing := run(moved.Graph)
	if changed["finished-block"] == volumes["finished-block"] || changed["tapered-solid"] == volumes["tapered-solid"] {
		t.Fatal("geometry did not respond to edits")
	}
	if changed["placed-ring"] != volumes["placed-ring"] || !bytes.Equal(ring, otherRing) {
		t.Fatal("independent component changed")
	}
}

package v203318_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"deshimator/research/cadir"
	v "deshimator/research/cadir/brepjs/v203318"
	"deshimator/research/holdouts/source-detail-bench/qa/audit"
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

// A variable-width closure must remain closed at both mesh deflections,
// even after rotating the entire guide frame. The exact volume of this
// cubic width function with linear travel and height is 48 mm^3.
func TestNativeTrimmedClosure(t *testing.T) {
	modules := os.Getenv("CADIR_BREPJS_NODE_MODULES")
	if modules == "" {
		t.Skip("set CADIR_BREPJS_NODE_MODULES for actual OCCT kernel execution")
	}
	modules, err := filepath.Abs(modules)
	if err != nil {
		t.Fatal(err)
	}
	a := v.Adapter{Recovery: true}
	for _, rot := range []float64{0, 0.67} {
		for _, chord := range []float64{.02, .005} {
			skin := &cadir.Skin{Travel: cadir.Basis{Degree: 3, Knots: []float64{0, 1}, Multiplicities: []int{4, 4}}, Section: cadir.Basis{Degree: 1, Knots: []float64{0, 1}, Multiplicities: []int{2, 2}}}
			for side := range 2 {
				for j, w := range []float64{2, 1, 3, 2} {
					var row []cadir.Handle
					for k := range 2 {
						x, y, z := float64(j)*2, w*(2*float64(side)-1), float64(k)*2
						c, s := math.Cos(rot), math.Sin(rot)
						row = append(row, cadir.Handle{ID: cadir.ID(fmt.Sprintf("s%d-r%d-p%d", side, j, k)), Position: cadir.Vec3{x*c - z*s, y, x*s + z*c}})
					}
					skin.Sides[side] = append(skin.Sides[side], row)
				}
			}
			g := cadir.Graph{Name: "Variable width closure", Units: "mm", Target: a.Target(), Schema: cadir.RecoverySchema, Layers: []cadir.Layer{{ID: "part", Name: "Part"}}, Nodes: []cadir.Node{{ID: "shell", Layer: "part", Name: "Shell", Kind: cadir.SkinOp, Skin: skin}}, Outputs: []cadir.ID{"shell"}, Assembly: &cadir.Assembly{Parts: []cadir.Part{{ID: "part", Output: "shell", SourceArea: 100, Family: "skin", Chord: chord, Angle: .1}}}}
			bundle, err := a.Compile(g)
			if err != nil {
				t.Fatal(err)
			}
			root := t.TempDir()
			for _, f := range bundle.Files {
				p := filepath.Join(root, f.Path)
				if err := os.MkdirAll(filepath.Dir(p), 0755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(p, f.Data, 0644); err != nil {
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
				t.Fatalf("rot %g chord %g: %v\n%s", rot, chord, err, log)
			}
			for _, name := range []string{"shell.stl", "shell.readback.stl"} {
				p := filepath.Join(out, name)
				m, err := audit.Load(p)
				if err != nil {
					t.Fatal(err)
				}
				r := m.Check(p)
				if !r.SelfValid || r.Topology.GlobalSignedVolume <= 0 || math.Abs(r.Topology.GlobalSignedVolume-48) > .25 {
					t.Fatalf("rot %g chord %g %s: valid=%v volume=%g reasons=%v", rot, chord, name, r.SelfValid, r.Topology.GlobalSignedVolume, r.SelfReasons)
				}
			}
		}
	}
}

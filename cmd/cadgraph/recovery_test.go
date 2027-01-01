package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"deshimator/research/cad/solve"
	"deshimator/research/cadir"
	"deshimator/research/holdouts/source-detail-bench/qa/audit"
	"deshimator/solver"
)

// A non-axis-aligned, scaled, translated measurement with reversed triangle
// record order and cyclic corner permutations. Keep the float32 round trip.
func transformed(m *audit.Mesh) solver.Mesh {
	p := make([]float64, len(m.Pos))
	a, b := math.Sincos(.62)
	c, d := math.Sincos(-.41)
	for i := 0; i < len(m.Pos); i += 3 {
		x, y, z := m.Pos[i], m.Pos[i+1], m.Pos[i+2]
		u, v := b*x-a*y, a*x+b*y
		p[i], p[i+1], p[i+2] = 1.7*u-5, 1.7*(d*v-c*z)+8, 1.7*(c*v+d*z)+17
	}
	idx := make([]int, len(m.Idx))
	for i := range m.Triangles {
		j := (m.Triangles - 1 - i) * 3
		for k := range 3 {
			idx[3*i+k] = m.Idx[j+(k+1)%3]
		}
	}
	return solver.Mesh{Position: p, Index: idx, Vertices: len(p) / 3, Triangles: m.Triangles}
}
func save(t *testing.T, path string, m solver.Mesh) {
	t.Helper()
	f, e := os.Create(path)
	if e != nil {
		t.Fatal(e)
	}
	if e = solver.WriteSTL(f, m); e != nil {
		t.Fatal(e)
	}
	if e = f.Close(); e != nil {
		t.Fatal(e)
	}
}
func load(t *testing.T, path string) []byte {
	t.Helper()
	d, e := os.ReadFile(path)
	if e != nil {
		t.Fatal(e)
	}
	return d
}
func roundtrip(t *testing.T, src, dir string) solve.Report {
	t.Helper()
	return roundtripMode(t, src, dir, false)
}
func roundtripMode(t *testing.T, src, dir string, parentRail bool) solve.Report {
	t.Helper()
	fresh := filepath.Join(dir, "fresh")
	replay := filepath.Join(dir, "replay")
	runs := [][]string{
		{"discover", "-in", src, "-out", fresh},
		{"replay", "-in", filepath.Join(fresh, "graph.json"), "-out", replay},
	}
	suffixes := []string{".stl"}
	if parentRail {
		runs[0] = append(runs[0], "-parent-rail")
		runs[1] = append(runs[1], "-check-deflections")
		suffixes = append(suffixes, ".coarse.stl", ".readback.stl", ".fine.stl")
	}
	for _, args := range runs {
		if err := run(args); err != nil && !errors.Is(err, errPartial) {
			t.Fatal(err)
		}
	}
	graph := load(t, filepath.Join(fresh, "graph.json"))
	g, e := cadir.Decode(graph)
	if e != nil {
		t.Fatal(e)
	}
	if len(g.Outputs) == 0 {
		t.Fatal("no output")
	}
	if !bytes.Equal(graph, load(t, filepath.Join(replay, "graph.json"))) {
		t.Error("noncanonical replay")
	}
	for _, id := range g.Outputs {
		for _, suffix := range suffixes {
			f := filepath.Join("exports", string(id)+suffix)
			h := sha256.Sum256(load(t, filepath.Join(fresh, f)))
			if h != sha256.Sum256(load(t, filepath.Join(replay, f))) {
				t.Errorf("%s replay changed", f)
			}
			t.Logf("%s %x", f, h)
		}
	}
	var report solve.Report
	if err := json.Unmarshal(load(t, filepath.Join(fresh, "report.json")), &report); err != nil {
		t.Fatal(err)
	}
	for _, p := range report.Parts {
		if p.Status == "rejected" || p.Output != nil && !p.Output.SelfValid {
			t.Errorf("invalid native output %s", p.Part.ID)
		}
		if parentRail && p.Output != nil && len(p.Deflections) != 3 {
			t.Errorf("missing STEP checks for %s", p.Part.ID)
		}
	}
	return report
}

// Reuse one CLI qualification gate for local redistributable meshes.
// Large inputs and kernel packages are never included in the repository.
func TestRecoveryCorpus(t *testing.T) {
	src := os.Getenv("CADIR_CASE")
	if src == "" {
		t.Skip("set CADIR_CASE to qualify a local STL")
	}
	dir := os.Getenv("CADIR_RESULTS")
	if dir == "" {
		dir = t.TempDir()
	} else if err := os.Mkdir(dir, 0755); err != nil {
		t.Fatal(err)
	}
	if os.Getenv("CADIR_TRANSFORM") == "1" {
		m, e := audit.Load(src)
		if e != nil {
			t.Fatal(e)
		}
		src = filepath.Join(dir, "variant.stl")
		save(t, src, transformed(m))
	}
	r := roundtripMode(t, src, dir, os.Getenv("CADIR_PARENT_RAIL") == "1")
	t.Logf("accepted %d/%d, covered %.5f, verified %.5f", r.AcceptedComponents, len(r.Parts), r.NativeProximityFraction, r.VerifiedAreaFraction)
}
func TestSectionSolids(t *testing.T) {
	if os.Getenv("CADIR_BREPJS_NODE_MODULES") == "" {
		t.Skip("set CADIR_BREPJS_NODE_MODULES to exercise OCCT")
	}
	for _, taper := range []float64{1, .7} {
		dir := t.TempDir()
		p := []float64{0, 0, 0, 6, 0, 0, 6, 3, 0, 0, 3, 0, 0, 0, 5, 6 * taper, 0, 5, 6 * taper, 3 * taper, 5, 0, 3 * taper, 5}
		q := []int{0, 2, 1, 0, 3, 2, 4, 5, 6, 4, 6, 7}
		for i := range 4 {
			j := (i + 1) % 4
			q = append(q, i, j, j+4, i, j+4, i+4)
		}
		src := filepath.Join(dir, "solid.stl")
		save(t, src, transformed(audit.Indexed(p, q)))
		r := roundtrip(t, src, dir)
		if !r.WholeAssemblyCertified {
			t.Errorf("failed tilted section (taper %v)", taper)
		}
	}
}

// Generated sources are authored by the pinned native kernel, not by the
// discovery code under test. The source shapes have known analytic volume and
// mixed features: prism, cylindrical cut, round join, blind pocket and loft.
// Existing whole-part family routes may own some of these cases; the point is
// that every complete generated case must pass all independent gates.
func TestGeneratedMixedFeatureExamples(t *testing.T) {
	modules := os.Getenv("CADIR_BREPJS_NODE_MODULES")
	if modules == "" {
		t.Skip("set CADIR_BREPJS_NODE_MODULES to exercise generated native sources")
	}
	root := t.TempDir()
	evidence := os.Getenv("CADIR_EVIDENCE_DIR")
	if evidence != "" {
		if err := os.MkdirAll(evidence, 0755); err != nil {
			t.Fatal(err)
		}
	}
	example := filepath.Join(root, "example.json")
	if err := run([]string{"example", "-out", example}); err != nil {
		t.Fatal(err)
	}
	g, err := cadir.Decode(load(t, example))
	if err != nil {
		t.Fatal(err)
	}
	normal := cadir.Vec3{0, 0, 1}
	points := []cadir.Vec3{{4, 8, 6}, {8, 8, 6}, {8, 12, 6}, {4, 12, 6}}
	var handles []cadir.Handle
	var curves []cadir.Curve
	for i, p := range points {
		a := cadir.ID(string(rune('a' + i)))
		b := cadir.ID(string(rune('a' + (i+1)%len(points))))
		handles = append(handles, cadir.Handle{ID: a, Position: p})
		curves = append(curves, cadir.Curve{ID: "edge-" + a, Kind: cadir.LineCurve, Handles: []cadir.ID{a, b}})
	}
	g.Nodes = append(g.Nodes,
		cadir.Node{ID: "pocket-profile", Name: "Blind rectangular pocket profile", Layer: "block", Order: 6, Kind: cadir.SketchOp,
			Sketch: &cadir.Sketch{Handles: handles, Outer: cadir.Loop{ID: "outline", Curves: curves}}},
		cadir.Node{ID: "pocket-tool", Name: "Extrude the blind pocket tool", Layer: "block", Order: 7, Kind: cadir.ExtrudeOp,
			Extrude: &cadir.Extrude{Profile: "pocket-profile", Direction: normal, Distance: cadir.Lit(4)}},
		cadir.Node{ID: "pocketed-box", Name: "Base block with blind rectangular pocket", Layer: "block", Order: 8, Kind: cadir.CutOp,
			Boolean: &cadir.Boolean{Base: "base-solid", Tools: []cadir.ID{"pocket-tool"}}},
	)
	g.Outputs = append(g.Outputs, "pocketed-box")
	g.Layers = append(g.Layers, cadir.Layer{ID: "frame", Name: "Multi-island frame"})
	box := func(sketchID, solidID string, order int, x0, x1, y0, y1, z0, z1 float64) cadir.ID {
		pts := []cadir.Vec3{{x0, y0, z0}, {x1, y0, z0}, {x1, y1, z0}, {x0, y1, z0}}
		var hs []cadir.Handle
		var cs []cadir.Curve
		for i, p := range pts {
			a := cadir.ID(string(rune('a' + i)))
			b := cadir.ID(string(rune('a' + (i+1)%len(pts))))
			hs = append(hs, cadir.Handle{ID: a, Position: p})
			cs = append(cs, cadir.Curve{ID: "edge-" + a, Kind: cadir.LineCurve, Handles: []cadir.ID{a, b}})
		}
		g.Nodes = append(g.Nodes,
			cadir.Node{ID: cadir.ID(sketchID), Name: sketchID, Layer: "frame", Order: order, Kind: cadir.SketchOp,
				Sketch: &cadir.Sketch{Handles: hs, Outer: cadir.Loop{ID: "outline", Curves: cs}}},
			cadir.Node{ID: cadir.ID(solidID), Name: solidID, Layer: "frame", Order: order + 1, Kind: cadir.ExtrudeOp,
				Extrude: &cadir.Extrude{Profile: cadir.ID(sketchID), Direction: normal, Distance: cadir.Lit(z1 - z0)}},
		)
		return cadir.ID(solidID)
	}
	left := box("frame-left-profile", "frame-left-pillar", 0, 2, 6, 4, 16, 8, 18)
	right := box("frame-right-profile", "frame-right-pillar", 2, 24, 28, 4, 16, 8, 18)
	bridge := box("frame-bridge-profile", "frame-bridge", 4, 1, 29, 4, 16, 18, 22)
	g.Nodes = append(g.Nodes, cadir.Node{ID: "multi-island-frame", Name: "Frame with two-island middle", Layer: "frame", Order: 6, Kind: cadir.UnionOp,
		Boolean: &cadir.Boolean{Base: "base-solid", Tools: []cadir.ID{left, right, bridge}}})
	g.Outputs = append(g.Outputs, "multi-island-frame")
	if err := g.Validate(); err != nil {
		t.Fatal(err)
	}
	generated := filepath.Join(root, "generated.json")
	if err := writeGraph(generated, g); err != nil {
		t.Fatal(err)
	}
	emitted := filepath.Join(root, "emitted")
	if err := run([]string{"emit", "-in", generated, "-out", emitted}); err != nil {
		t.Fatal(err)
	}
	absolute, err := filepath.Abs(modules)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(absolute, filepath.Join(emitted, "node_modules")); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 180*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "node", "run.mjs", "exports")
	cmd.Dir = emitted
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("native example export: %v\n%s", err, out)
	}
	exports := filepath.Join(emitted, "exports")
	finished := 30*20*8 - math.Pi*9*8 - (1-math.Pi/4)*8
	cases := []struct {
		id                string
		volume            float64
		transformComplete bool
	}{
		{"finished-block", finished, true},
		{"pocketed-box", 30*20*8 - 4*4*2, false},
		{"tapered-solid", 10.0 / 3 * (12*12 + 8*8 + 12*8), true},
		{"multi-island-frame", 30*20*8 + 2*(4*12*10) + 28*12*4, true},
	}
	for _, c := range cases {
		t.Run(c.id, func(t *testing.T) {
			src := filepath.Join(exports, c.id+".stl")
			if evidence != "" {
				if b, err := os.ReadFile(src); err == nil {
					_ = os.WriteFile(filepath.Join(evidence, c.id+"-source.stl"), b, 0644)
				}
			}
			checkGeneratedCertified(t, src, c.volume, 1)
			if !c.transformComplete {
				return
			}
			m, err := audit.Load(src)
			if err != nil {
				t.Fatal(err)
			}
			variant := filepath.Join(t.TempDir(), "oblique.stl")
			save(t, variant, transformed(m))
			if evidence != "" {
				if b, err := os.ReadFile(variant); err == nil {
					_ = os.WriteFile(filepath.Join(evidence, c.id+"-oblique.stl"), b, 0644)
				}
			}
			checkGeneratedCertified(t, variant, c.volume, 1.7*1.7*1.7)
		})
	}
}

func checkGeneratedCertified(t *testing.T, src string, expectedVolume, scale float64) {
	t.Helper()
	report := roundtrip(t, src, t.TempDir())
	if len(report.Parts) != 1 || report.AcceptedComponents != 1 || !report.WholeAssemblyCertified {
		t.Fatalf("%s not certified: accepted=%d parts=%d whole=%v", src,
			report.AcceptedComponents, len(report.Parts), report.WholeAssemblyCertified)
	}
	c := report.Parts[0]
	if c.Status != "verified" || c.Output == nil || !c.Output.SelfValid {
		t.Fatalf("%s status=%s output invalid", src, c.Status)
	}
	top, conflicts := c.Output.Topology, c.Output.Conflicts
	if top.Components != 1 || top.Boundary != 0 || top.NonManifold != 0 || top.Degenerate != 0 ||
		top.DuplicateFaces != 0 || conflicts.ProperCrossings != 0 || conflicts.IllegalContactPairs != 0 ||
		!conflicts.CrossingsAndIllegalContactsOK {
		t.Errorf("%s topology comps=%d boundary=%d nonmanifold=%d degenerate=%d duplicate=%d crossings=%d illegal=%d",
			src, top.Components, top.Boundary, top.NonManifold, top.Degenerate, top.DuplicateFaces,
			conflicts.ProperCrossings, conflicts.IllegalContactPairs)
	}
	if c.Comparison == nil || !c.Comparison.GeometryPass || !c.Comparison.Volume.Applicable || !c.Comparison.Volume.Passed {
		t.Errorf("%s geometry/volume comparison gate not met", src)
	}
	want := expectedVolume * scale
	if math.Abs(c.StepMeshVolume-want) > .001*math.Abs(want) {
		t.Errorf("%s volume %.6f, known volume %.6f", src, c.StepMeshVolume, want)
	}
}

package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"math"
	"os"
	"path/filepath"
	"testing"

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
	fresh := filepath.Join(dir, "fresh")
	replay := filepath.Join(dir, "replay")
	for _, args := range [][]string{
		{"discover", "-in", src, "-out", fresh},
		{"replay", "-in", filepath.Join(fresh, "graph.json"), "-out", replay},
	} {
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
		f := filepath.Join("exports", string(id)+".stl")
		h := sha256.Sum256(load(t, filepath.Join(fresh, f)))
		if h != sha256.Sum256(load(t, filepath.Join(replay, f))) {
			t.Errorf("%s replay changed", id)
		}
		t.Logf("%s %x", id, h)
	}
	var report solve.Report
	if err := json.Unmarshal(load(t, filepath.Join(fresh, "report.json")), &report); err != nil {
		t.Fatal(err)
	}
	for _, p := range report.Parts {
		if p.Status == "rejected" || p.Output != nil && !p.Output.SelfValid {
			t.Errorf("invalid native output %s", p.Part.ID)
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
	r := roundtrip(t, src, dir)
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

package solver

import (
	"bytes"
	"encoding/json"
	"math"
	"slices"
	"testing"
)

// Push an interior fan center slightly through the adjacent roof facet.
// One version folds over a flat face, the other crosses a sloping ridge.
func foldedRoof(offset, angle, scale float64, ridge bool) Scan {
	s := testSourceBox(Vec{}, Vec{8, 8, 8}, false)
	z := 8.
	if ridge {
		s.Position[3*5+2] = 6
		s.Position[3*7+2] = 9
		z += offset * .19
	}
	s.Position = append(s.Position, 4-offset, 4, z)
	s.Index = append(s.Index[:6:6], s.Index[9:]...)
	s.Index = append(s.Index, 4, 5, 8, 5, 6, 8, 6, 4, 8)
	for i := 0; i < len(s.Position); i += 3 {
		x, y, z := s.Position[i], s.Position[i+1], s.Position[i+2]
		u, v := math.Sincos(angle)
		x, y = x*v-y*u, x*u+y*v
		u, v = math.Sincos(angle * 1.71)
		y, z = y*v-z*u, y*u+z*v
		for k, d := range []float64{x + 3, y - 7, z + 2} {
			s.Position[i+k] = float64(float32(d * scale))
		}
	}
	return s
}

func TestUnfoldRoof(t *testing.T) {
	for _, c := range []struct {
		ridge        bool
		angle, scale float64
	}{{false, 0, 1}, {true, 0, 1}, {true, .37, 1}, {true, -.64, .25}, {true, 1.9, 128}} {
		s := foldedRoof(.00008, c.angle, c.scale, c.ridge)
		orig := slices.Clone(s.Position)
		r, err := RepairSourceFolds(s, 512)
		if err != nil {
			t.Fatal(err)
		}
		a := r.Report.Folds
		if !a.Verified || len(a.Edits) == 0 || len(a.Initial) == 0 || len(a.Remaining) != 0 || !a.PrepassExact {
			t.Errorf("roof %+v: %+v", c, a)
			continue
		}
		if !r.Report.Verification.BoundsExact || a.MaxMove > a.Limit || a.MaxEdgeFraction > .45 || !slices.Equal(orig, s.Position) || r.Report.SourceFree || r.Report.RecipeEmitted || r.Report.Reduced {
			t.Fatal("unbounded, mutated or mislabeled")
		}
		if a.Prepass != r.Report.After.Topology || len(r.Mesh.Index) != len(s.Index) {
			t.Fatal("changed connectivity")
		}
		if _, err = json.Marshal(r.Report); err != nil {
			t.Fatal(err)
		}
		var first, second bytes.Buffer
		if err = WriteSTL(&first, r.Mesh); err != nil {
			t.Fatal(err)
		}
		repeat, err := RepairSourceFolds(s, 512)
		if err != nil {
			t.Fatal(err)
		}
		if err = WriteSTL(&second, repeat.Mesh); err != nil || !bytes.Equal(first.Bytes(), second.Bytes()) {
			t.Fatal("unstable output")
		}
		clean, err := RepairSourceFolds(Scan{Position: r.Mesh.Position, Index: r.Mesh.Index}, 512)
		if err != nil || clean.Report.Status != "clean" || !clean.Report.Folds.Verified || len(clean.Report.Folds.Edits) != 0 {
			t.Fatal("non-idempotent", err)
		}
	}
}

func TestUnfoldPreservationAndRefusal(t *testing.T) {
	b := testSourceBox(Vec{}, Vec{4, 4, 4}, false)
	sheet := Scan{Position: b.Position, Index: b.Index[:6]}
	lower := testSourceTetra([4]Vec{{0, 0, 0}, {4, 0, 0}, {0, 4, 0}, {0, 0, 4}})
	upper := testSourceTetra([4]Vec{{4, 4, 4}, {4, 4, 1}, {1, 4, 4}, {4, 1, 4}})
	dirty := testAppendScan(b, Scan{Position: b.Position, Index: []int{0, 3, 2, 0, 0, 1}})
	orphan := testAppendScan(b, Scan{Position: []float64{1, 1, 1, 2, 2, 2, 3, 3, 3}, Index: []int{0, 1, 2}})
	for _, tc := range []struct {
		name  string
		s     Scan
		valid bool
	}{
		{"box", b, true},
		{"duplicate_and_collapsed_edge", dirty, true},
		{"overlap_bounds_disjoint", testAppendScan(lower, upper), true},
		{"nested_cavity", testAppendScan(b, testSourceBox(Vec{1, 1, 1}, Vec{3, 3, 3}, true)), true},
		{"nested_wrong_sign", testAppendScan(b, testSourceBox(Vec{1, 1, 1}, Vec{3, 3, 3}, false)), false},
		{"open", sheet, false},
		{"orphan_interval", orphan, false},
		{"point_touch", testAppendScan(b, testSourceBox(Vec{4, 4, 4}, Vec{5, 5, 5}, false)), false},
		{"edge_touch", testAppendScan(b, testSourceBox(Vec{4, 4, 0}, Vec{5, 5, 4}, false)), false},
		{"face_touch", testAppendScan(b, testSourceBox(Vec{4, 0, 0}, Vec{5, 4, 4}, false)), false},
		{"intersection", testAppendScan(b, testSourceOcta(Vec{4, 2, 2}, 1)), false},
		{"deep_fold", foldedRoof(.08, 0, 1, true), false},
		{"unrepresentable", testSourceBox(Vec{}, Vec{1, 2, 3.14}, false), false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			base, e := RepairSourceTopology(tc.s)
			if e != nil {
				t.Fatal(e)
			}
			r, e := RepairSourceFolds(tc.s, 256)
			if e != nil {
				t.Fatal(e)
			}
			if r.Report.Folds.Verified != tc.valid || (!tc.valid && (r.Report.Folds.Rejection == "" || r.Report.Status != "partial")) {
				t.Fatalf("unexpected status %+v", r.Report.Folds)
			}
			if !slices.Equal(base.Mesh.Index, r.Mesh.Index) || !slices.Equal(base.Mesh.Position, r.Mesh.Position) {
				t.Fatal("unexpected alteration")
			}
			if base.Report.Folds != nil {
				t.Fatal("default path changed")
			}
		})
	}
}

func TestUnfoldMultipleIslands(t *testing.T) {
	left := foldedRoof(.00008, .37, 1, true)
	right := testSourceBox(Vec{20, 20, 20}, Vec{22, 22, 22}, false)
	s := testAppendScan(left, right)
	r, e := RepairSourceFolds(s, 512)
	if e != nil || !r.Report.Folds.Verified || len(r.Report.Folds.Edits) == 0 || r.Report.After.Topology.Components != 2 {
		t.Fatalf("%v %+v", e, r.Report.Folds)
	}
	for _, edit := range r.Report.Folds.Edits {
		if edit.From[0] >= 20 {
			t.Fatal("unrelated shell edited")
		}
	}
	// A deep fold elsewhere must roll back even a successful local edit.
	bad := foldedRoof(.08, .37, 1, true)
	for i := 0; i < len(bad.Position); i += 3 {
		bad.Position[i] += 32
		bad.Position[i] = float64(float32(bad.Position[i]))
	}
	bad = testAppendScan(left, bad)
	base, _ := RepairSourceTopology(bad)
	trial, e := RepairSourceFolds(bad, 512)
	if e != nil || trial.Report.Folds.Verified || len(trial.Report.Folds.Edits) == 0 || !slices.Equal(base.Mesh.Position, trial.Mesh.Position) {
		t.Fatalf("rollback failed: %v %+v", e, trial.Report.Folds)
	}
}

func TestFoldPairIncidence(t *testing.T) {
	triOf := func(p, q, r Vec) tri {
		pos := append(append(append([]float64{}, p[:]...), q[:]...), r[:]...)
		return triangleList(pos, []int{0, 1, 2})[0]
	}
	o, x, y := Vec{}, Vec{2, 0, 0}, Vec{0, 2, 0}
	a := triOf(o, x, y)
	for _, c := range []struct {
		b    tri
		kind string
	}{
		{triOf(x, o, Vec{1, -1, 0}), ""},
		{triOf(x, o, Vec{1, .5, 0}), "coplanar_overlap"},
		{triOf(x, o, Vec{1, .5, 1e-18}), ""},
		{triOf(o, Vec{.25, 1, 1}, Vec{1, .25, -1}), "crossing"},
		{triOf(o, Vec{-1, 0, 0}, Vec{0, -1, 0}), ""},
		{triOf(o, Vec{1, 0, 0}, Vec{0, -1, 0}), "contact"},
		{triOf(o, Vec{1, 0, 0}, Vec{0, 1, 0}), "coplanar_overlap"},
		{triOf(Vec{1, 0, 0}, Vec{1, -1, 0}, Vec{2, -1, 0}), "contact"},
		{triOf(Vec{.25, .25, 0}, Vec{3, 0, 0}, Vec{0, 3, 0}), "coplanar_overlap"},
		{triOf(Vec{1, .5, 1}, Vec{1, .5, -1}, Vec{1, 2, 0}), "crossing"},
		{triOf(x, y, o), "duplicate"},
	} {
		if got, rev := seamConflict(a, c.b), seamConflict(c.b, a); got != c.kind || rev != got {
			t.Errorf("pair %+v: %q, %q want %q", c.b, got, rev, c.kind)
		}
	}
}

func TestFoldCoverage(t *testing.T) {
	// Two separate cuts on the same long interval, with the second
	// represented by a collinear triangle spanning the first split.
	s := Scan{Position: []float64{0, 0, 0, 8, 0, 0, 0, 8, 0, 0, 0, 8, 2, 0, 0, 5, 0, 0}, Index: []int{0, 2, 1, 0, 4, 3, 4, 5, 3, 5, 1, 3, 1, 2, 3, 2, 0, 3, 0, 1, 4, 4, 1, 5}}
	r, err := RepairSourceFolds(s, 256)
	if err != nil || !r.Report.Folds.Verified || !r.Report.Folds.PrepassExact || r.Mesh.Triangles != 8 {
		t.Fatalf("%v %+v", err, r.Report.Folds)
	}
	// An off-line marker is not exact. Independently recognize its bounded
	// replacement only if all other faces have the same vertex sets.
	s = Scan{Position: []float64{0, 0, 0, 1, 0, 0, 0, 1, 0, 0, 0, 1, .375, 0, 1e-8}, Index: []int{0, 2, 1, 0, 4, 3, 4, 1, 3, 1, 2, 3, 2, 0, 3, 0, 1, 4}}
	mesh := Mesh{Position: s.Position, Index: []int{0, 2, 4, 4, 2, 1, 0, 4, 3, 4, 1, 3, 1, 2, 3, 2, 0, 3}, Triangles: 6, Vertices: 5}
	if seamCoverage(s, mesh) {
		t.Fatal("nonzero marker labeled exact")
	}
	if k, h := seamSwapCoverage(s, mesh); k != 1 || h != 1e-8 {
		t.Fatalf("lost bounded diagonal swap %d %g", k, h)
	}
	mesh.Index[0] = 3
	if k, _ := seamSwapCoverage(s, mesh); k != 0 {
		t.Fatal("unmatched surface")
	}
}

func TestSourceDetailAutomaticUnfold(t *testing.T) {
	o := BuildOptions{SourceDetail: true, Target: 100, Tolerance: .5, DetailSamples: 2000}
	clean := testSourceBox(Vec{}, Vec{8, 8, 8}, false)
	a, e := Build(clean, o)
	if e != nil || !a.Report.GeometryPassed || a.Report.SourceUnfold != nil {
		t.Fatalf("clean source unexpectedly unfolded: %v", e)
	}
	o.SkipSourceUnfold = true
	b, e := Build(clean, o)
	if e != nil || !bytes.Equal(a.STL, b.STL) {
		t.Fatal("clean source changed", e)
	}
	o.SkipSourceUnfold = false
	// Duplicate face ensures preflight identifies the otherwise largely local
	// fold. Real-world overlap/degenerate inputs must not be treated as clean.
	for _, tc := range []struct {
		offset   float64
		verified bool
	}{{.00008, true}, {.08, false}} {
		dirty := foldedRoof(tc.offset, .37, 1, true)
		dirty.Index = append(dirty.Index, dirty.Index[:3]...)
		r, e := Build(dirty, o)
		if e != nil {
			t.Fatal(e)
		}
		p := r.Report
		if p.SourceUnfold == nil || p.SourceUnfold.Folds == nil || p.SourceUnfold.Folds.Verified != tc.verified || p.Accepted || !p.ReferenceDefective || p.SourceFree || len(r.DSH) > 0 {
			t.Fatalf("wrong repair/provenance: %+v", p.SourceUnfold)
		}
		if p.GeometryPassed != tc.verified || (p.OriginalDetail != nil) != tc.verified {
			t.Fatalf("wrong geometry verdict %+v", p)
		}
	}
}

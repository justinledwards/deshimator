package solver

import (
	"bytes"
	"fmt"
	"math"
	"slices"
	"testing"
)

// Two near-collinear markers split the same original triangle in
// succession. The offsets and quarter turn are exactly encodable in STL.
func chainedSeam(scale float64) Scan {
	const h = 0x1p-34
	s := Scan{
		Position: []float64{0, 0, 0, 8, 0, 0, 0, 8, 0, 0, 0, 8, 2, 0, h, 5, 0, -h},
		Index:    []int{0, 2, 1, 0, 4, 3, 4, 5, 3, 5, 1, 3, 1, 2, 3, 2, 0, 3, 0, 1, 4, 4, 1, 5},
	}
	for i := 0; i < len(s.Position); i += 3 {
		x, y, z := s.Position[i], s.Position[i+1], s.Position[i+2]
		s.Position[i], s.Position[i+1], s.Position[i+2] = (-y+1024)*scale, (x-256)*scale, z*scale
	}
	return s
}

func TestScaleSafeSourceRepair(t *testing.T) {
	for _, exp := range []int{-96, -44, -12, 0, 12, 48, 96} {
		t.Run(fmt.Sprint(exp), func(t *testing.T) {
			scale := math.Ldexp(1, exp)
			for _, angle := range []float64{0, .37, -1.25} {
				for _, deep := range []bool{false, true} {
					offset := .00008
					if deep {
						offset = .08
					}
					s := foldedRoof(offset, angle, scale, true)
					original := slices.Clone(s.Position)
					r, err := RepairSourceFolds(s, 256)
					if err != nil {
						t.Fatal(err)
					}
					a := r.Report.Folds
					if a.Verified == deep || !slices.Equal(s.Position, original) {
						t.Fatalf("deep=%v angle=%g verified=%v reason=%q", deep, angle, a.Verified, a.Rejection)
					}
					if deep {
						if r.Report.Status != "partial" || a.Rejection == "" {
							t.Fatal("unsafe edit not refused")
						}
						continue
					}
					if r.Report.Before.Topology.Degenerate != 0 || !r.Report.Verification.BoundsExact || a.SurfaceBound > a.Limit || len(a.Remaining) > 0 || len(a.Edits) == 0 {
						t.Fatal("bad fold audit", a)
					}
					if len(seamPairs(makeTree(r.Mesh.Position, r.Mesh.Index), 1, 0)) != 0 {
						t.Fatal("residual fold")
					}
				}
			}
			s := chainedSeam(scale)
			if !ClosedSourceNeedsRepair(s) {
				t.Fatal("missed marker chain")
			}
			q := CleanSourceSurface(s)
			if !slices.Equal(q.Index, s.Index) {
				t.Fatal("approximate markers removed without proof")
			}
			strict, err := RepairSourceTopology(s)
			if err != nil || strict.Report.Status != "partial" || strict.Report.After.Topology.Degenerate != 2 {
				t.Fatalf("nonzero marker treated as exact: %v %+v", err, strict.Report.After.Topology)
			}
			r, err := RepairSourceFolds(s, 512)
			if err != nil {
				t.Fatal(err)
			}
			a := r.Report.Folds
			if !a.Verified || a.PrepassExact || a.PrepassSwaps != 2 || a.PrepassBound <= 0 || a.PrepassBound/scale > 0x1p-32 || a.SurfaceBound > a.Limit {
				t.Fatalf("incorrect two-way bound %+v", a)
			}
			if r.Report.Status != "repaired" || !r.Report.Verification.BoundsExact || !r.Report.Verification.SignedVolume.Preserved ||
				r.Report.After.Topology.Euler != 2 || !closedForVolume(r.Report.After.Topology) || len(r.Report.UnsupportedReasons) != 0 {
				t.Fatal("lost chain invariants")
			}
			// Removing a facet or substituting an unaccounted one invalidates
			// the proof even if the local marker swaps were explainable.
			bad := r.Mesh
			bad.Index = slices.Clone(bad.Index)
			bad.Index[0] = bad.Index[1]
			if k, _ := seamSwapCoverage(s, bad); k != 0 {
				t.Fatal("unmatched surface certified")
			}
			box := testSourceBox(Vec{-2 * scale, 7 * scale, -4 * scale}, Vec{3 * scale, 9 * scale, -3 * scale}, false)
			if ClosedSourceNeedsRepair(box) {
				t.Fatal("clean scaled box routed to repair")
			}
			fixed, e := RepairSourceFolds(box, 128)
			if e != nil || !fixed.Report.Folds.Verified || fixed.Report.Status != "clean" || !fixed.Report.Verification.CoordinatesUnchanged {
				t.Fatal("clean input changed", e)
			}
			var old, newBytes bytes.Buffer
			if err := WriteSTL(&old, Mesh{Position: box.Position, Index: box.Index, Triangles: 12}); err != nil {
				t.Fatal(err)
			}
			if err := WriteSTL(&newBytes, fixed.Mesh); err != nil || !bytes.Equal(old.Bytes(), newBytes.Bytes()) {
				t.Fatal("STL roundtrip changed geometry")
			}
		})
	}
}

func TestSkinnySurfaceIsNotAnOrphan(t *testing.T) {
	for _, scale := range []float64{0x1p-80, 1, 0x1p80} {
		for _, height := range []float64{0x1p-26, 0x1p-40} {
			s := Scan{Position: []float64{0, 0, 0, scale, 0, 0, scale / 2, height * scale, 0}, Index: []int{0, 1, 2}}
			q := CleanSourceSurface(s)
			r, e := RepairSourceTopology(s)
			if e != nil || !slices.Equal(s.Index, q.Index) || r.Mesh.Triangles != 1 || r.Report.After.Topology.Boundary != 3 || ClosedSourceNeedsRepair(s) {
				t.Fatal("nonzero open detail discarded", height, scale, e)
			}
			if height == 0x1p-26 && r.Report.After.Topology.Degenerate != 0 {
				t.Fatal("legitimate skinny triangle classified as collapsed")
			}
			if height == 0x1p-40 && r.Report.Status != "partial" {
				t.Fatal("tiny area quality warning suppressed")
			}
		}
		// Projecting onto the face interior must work in tiny units too.
		x := tri{a: Vec{}, b: Vec{scale, 0, 0}, c: Vec{0, scale, 0}}
		if d := triDistance(Vec{scale / 4, scale / 4, scale / 8}, x); d != scale*scale/64 {
			t.Fatal("bad squared distance", scale, d)
		}
	}
}

// Suppressing any link in the chain creates an exposed edge. An
// unrelated isolated remnant must not pay for that new hole.
func collapsedChain(n int) ([]Vec, [][3]int) {
	p := make([]Vec, n+6)
	for i := range p {
		p[i] = Vec{float64(i), 0, 0}
	}
	p[n+2][1] = 1
	f := [][3]int{{0, 1, n + 2}}
	for i := n - 1; i >= 0; i-- {
		f = append(f, [3]int{i, i + 1, i + 2})
	}
	f = append(f, [3]int{n + 3, n + 4, n + 5})
	return p, f
}
func TestCollapsedPropagationDoesNotTradeBoundaries(t *testing.T) {
	p, f := collapsedChain(16000)
	out, n := sourceRemoveCollapsed(p, f)
	if n != 1 || !slices.Equal(out, f[:len(f)-1]) {
		t.Fatal("created a new boundary or lost stable order", n)
	}
}

func BenchmarkCollapsedPropagation(b *testing.B) {
	for _, n := range []int{1000, 10000, 100000} {
		p, f := collapsedChain(n)
		b.Run(fmt.Sprint(n), func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				if _, k := sourceRemoveCollapsed(p, f); k != 1 {
					b.Fatal(k)
				}
			}
		})
	}
}

func TestJacobiRotationPortable(t *testing.T) {
	for i := -80; i <= 80; i++ {
		for j := -80; j <= 80; j++ {
			x, y := float64(i), float64(j)
			c, s := qemRotation(y, x)
			a := math.Atan2(y, x) / 2
			if math.Abs(c-math.Cos(a)) > 5e-16 || math.Abs(s-math.Sin(a)) > 5e-16 {
				t.Fatalf("rotation %d %d gives %.17g %.17g", i, j, c, s)
			}
		}
	}
}

// Exercise the secondary search directly. A deep fold cannot consume
// an arbitrary displacement even when the local face ordering is changed.
func TestStripProbeKeepsBounds(t *testing.T) {
	for _, tc := range []struct {
		offset float64
		want   bool
	}{{.00004, true}, {.08, false}} {
		s := foldedRoof(tc.offset, .37, 1, true)
		m := newSeam(s, seamFraction*IntrinsicExtent(s))
		conflicts := seamPairs(m.t, seamPairLimit, m.near)
		if len(conflicts) == 0 {
			t.Fatal("fixture lost fold")
		}
		left, steps := m.movePass(conflicts, m.stripMove)
		if !tc.want {
			if steps != 0 || !slices.Equal(s.Position, m.pos) {
				t.Fatal("deep fold moved")
			}
			continue
		}
		if steps == 0 || len(left) > 0 || len(seamPairs(makeTree(m.pos, s.Index), 1, m.near)) != 0 {
			t.Fatalf("no verified progress: %d steps, %d residual", steps, len(left))
		}
		for v := range m.star {
			if m.bound(v, m.point(v)) > m.limit {
				t.Fatal("slip outside bound")
			}
		}
	}
}

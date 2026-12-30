package solver

import (
	"math"
	"testing"
)

func TestZipperRowsUnequalCyclic(t *testing.T) {
	A := structuredRow{ids: []int{0, 1, 2}, angles: []float64{0, 2 * math.Pi / 3, 4 * math.Pi / 3}}
	B := structuredRow{ids: []int{10, 11, 12, 13, 14}, angles: []float64{0, .3, 2.0, 3.2, 5.0}}
	tris, ok := zipperRows(A, B)
	if !ok || len(tris) == 0 {
		t.Fatal("zipper failed")
	}
	edgeCount := map[edgeKey]int{}
	boundary := map[edgeKey]bool{}
	for _, r := range []structuredRow{A, B} {
		for i := range r.ids {
			a, b := r.ids[i], r.ids[(i+1)%len(r.ids)]
			boundary[edge(a, b)] = true
		}
	}
	for _, tr := range tris {
		for j := 0; j < 3; j++ {
			k := edge(tr[j], tr[(j+1)%3])
			edgeCount[k]++
		}
	}
	for k, n := range edgeCount {
		if boundary[k] {
			if n != 1 {
				t.Fatalf("boundary edge %v used %d", k, n)
			}
		} else if n != 2 {
			t.Fatalf("internal edge %v used %d", k, n)
		}
	}
	for k := range boundary {
		if edgeCount[k] != 1 {
			t.Fatalf("missing boundary edge %v", k)
		}
	}
	tris2, _ := zipperRows(A, B)
	for i := range tris {
		if tris[i] != tris2[i] {
			t.Fatal("zipper not deterministic")
		}
	}
}

func TestStructuredCircularRoundCap(t *testing.T) {
	m := filletFixture("round", 120, 16, 20, 2, 30, true)
	locks, r := circularFilletLocksConfigured(m, true, 1200, true, 0, 300)
	if len(r.Rings) != 1 {
		t.Fatalf("ring not detected: %+v", r)
	}
	before := TopologyOf(m.Position, m.Index)
	out, newLocks, sr := structuredCircularTessellate(m, &r, locks, 0)
	if sr == nil || sr.Replaced != 1 || sr.Fallback {
		t.Fatalf("structured candidate not accepted: %+v", sr)
	}
	if len(newLocks) != out.Vertices {
		t.Fatalf("lock length %d != vertices %d", len(newLocks), out.Vertices)
	}
	after := TopologyOf(out.Position, out.Index)
	if after.Boundary != 0 || after.NonManifold != 0 || after.Degenerate != 0 || after.DuplicateFaces != 0 || after.Components != before.Components || after.Euler != before.Euler {
		t.Fatalf("bad structured topology: %+v vs %+v", after, before)
	}
	if f, w := ManifoldFans(out.Index, out.Vertices); f != 0 || w != 0 {
		t.Fatalf("pinched=%d winding=%d", f, w)
	}
	if len(seamPairs(makeTree(out.Position, out.Index), 1, 0)) != 0 {
		t.Fatal("structured output has exact intersection/contact")
	}
	finishCircularFlatAudit(&r, out, 0, 300)
	if !r.FlatRequested || !r.FlatTargetMet {
		t.Fatalf("flat audit not met: %+v", r)
	}
	if out.Triangles >= m.Triangles {
		t.Fatalf("structured candidate did not reduce triangles: %d >= %d", out.Triangles, m.Triangles)
	}
	// Determinism.
	out2, _, sr2 := structuredCircularTessellate(m, &r, locks, 0)
	if sr2.Replaced != sr.Replaced || len(out2.Position) != len(out.Position) || len(out2.Index) != len(out.Index) {
		t.Fatal("structured output not deterministic")
	}
	for i := range out.Position {
		if out.Position[i] != out2.Position[i] {
			t.Fatal("structured coordinates not deterministic")
		}
	}
}

func TestStructuredCircularCoaxialAndNegatives(t *testing.T) {
	rounded := coaxFixture(true, true)
	locks, r := circularFilletLocksConfigured(rounded, true, 2000, true, 0, 300)
	if len(r.Rings) != 1 || len(r.Coaxial) != 2 {
		t.Fatalf("detection changed: %+v", r)
	}
	out, _, sr := structuredCircularTessellate(rounded, &r, locks, 0)
	if sr == nil || sr.Replaced < 2 || sr.Fallback {
		t.Fatalf("coaxial structured not accepted: %+v", sr)
	}
	before, after := TopologyOf(rounded.Position, rounded.Index), TopologyOf(out.Position, out.Index)
	if after.Boundary != 0 || after.NonManifold != 0 || after.Degenerate != 0 || after.DuplicateFaces != 0 || after.Euler != before.Euler || after.Components != before.Components {
		t.Fatalf("bad coaxial structured topology: %+v vs %+v", after, before)
	}
	if len(seamPairs(makeTree(out.Position, out.Index), 1, 0)) != 0 {
		t.Fatal("coaxial structured output has exact conflicts")
	}
	finishCircularFlatAudit(&r, out, 0, 300)
	if !r.FlatTargetMet {
		t.Fatalf("coaxial flat target missed: %+v", r)
	}
	// Negative cone shoulder must not invent coaxial features; only the real
	// rounded top cap (if any) may be structured.
	negative := coaxFixture(false, true)
	nl, nr := circularFilletLocksConfigured(negative, true, 2000, true, 0, 300)
	_, _, nsr := structuredCircularTessellate(negative, &nr, nl, 0)
	if len(nr.Coaxial) != 0 {
		t.Fatalf("negative cone shoulder invented coaxial arc: %+v", nr.Coaxial)
	}
	for _, s := range nsr.Strips {
		if s.Kind == "coaxial" && s.Accepted {
			t.Fatalf("negative cone shoulder accepted structured coaxial strip: %+v", s)
		}
	}
	chamfer := filletFixture("chamfer", 120, 16, 20, 2, 30, true)
	cl, cr := circularFilletLocksConfigured(chamfer, true, 1200, true, 0, 300)
	_, _, csr := structuredCircularTessellate(chamfer, &cr, cl, 0)
	if len(cr.Rings) != 0 || csr.Replaced != 0 || !csr.Fallback {
		t.Fatalf("chamfer negative produced structured features: %+v %+v", cr, csr)
	}
}

func TestStructuredCircularRejectsOverTightBoundary(t *testing.T) {
	m := filletFixture("round", 120, 16, 20, 2, 30, true)
	locks, r := circularFilletLocksConfigured(m, true, 1200, true, .05, 0)
	if len(r.Rings) != 1 {
		t.Fatalf("ring not detected: %+v", r)
	}
	out, _, sr := structuredCircularTessellate(m, &r, locks, 0)
	if sr == nil || sr.Replaced != 0 || !sr.Fallback || sr.Rejected == 0 {
		t.Fatalf("tight boundary should fall back: %+v", sr)
	}
	if out.Triangles != m.Triangles || len(out.Index) != len(m.Index) || len(out.Position) != len(m.Position) {
		t.Fatal("rejected structured candidate mutated mesh")
	}
}

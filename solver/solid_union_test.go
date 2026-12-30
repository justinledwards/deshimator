package solver

import "testing"

func TestSolidUnionRefusesUnsafeAndWrongBackend(t *testing.T) {
	a := testSourceBox(Vec{0, 0, 0}, Vec{4, 4, 4}, false)
	b := testSourceBox(Vec{2, 1, 1}, Vec{6, 5, 5}, false)
	calls := 0
	k := func(in []Scan) (Mesh, error) {
		calls++
		s := in[0]
		return Mesh{Position: s.Position, Index: s.Index, Vertices: len(s.Position) / 3, Triangles: len(s.Index) / 3}, nil
	}
	if _, e := MergeOverlappingSolids(testAppendScan(a, b), k); e == nil || calls != 1 {
		t.Fatalf("incorrect boolean accepted, calls=%d error=%v", calls, e)
	}
	for _, s := range []Scan{testSourceBox(Vec{5, 0, 0}, Vec{6, 1, 1}, false), testSourceBox(Vec{1, 1, 1}, Vec{2, 2, 2}, true), testSourceBox(Vec{4, 4, 4}, Vec{5, 5, 5}, false)} {
		calls = 0
		if _, e := MergeOverlappingSolids(testAppendScan(a, s), k); e == nil || calls != 0 {
			t.Fatalf("unsafe merge invoked kernel, calls=%d error=%v", calls, e)
		}
	}
}

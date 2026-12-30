package solver

import "testing"

func TestInspectAssemblyChoice(t *testing.T) {
	first := testSourceBox(Vec{0, 0, 0}, Vec{4, 4, 4}, false)
	for _, tc := range []struct {
		name                   string
		lo, hi                 Vec
		overlap, touch, nested int
	}{
		{"overlap", Vec{2, 1, 1}, Vec{6, 5, 5}, 1, 0, 0},
		{"disjoint", Vec{5, 0, 0}, Vec{6, 1, 1}, 0, 0, 0},
		{"point touch", Vec{4, 4, 4}, Vec{5, 5, 5}, 0, 1, 0},
		{"nested", Vec{1, 1, 1}, Vec{2, 2, 2}, 0, 0, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p, e := InspectAssembly(testAppendScan(first, testSourceBox(tc.lo, tc.hi, false)))
			if e != nil || p.Components != 2 || p.Overlaps != tc.overlap || p.Touches != tc.touch || p.Nested != tc.nested {
				t.Fatalf("preview %+v: %v", p, e)
			}
		})
	}
}

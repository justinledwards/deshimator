package solver

import (
	"slices"
	"testing"
)

func TestSplitConnectedScans(t *testing.T) {
	s := Scan{Position: []float64{0, 0, 0, 1, 0, 0, 0, 1, 0, 2, 0, 0, 3, 0, 0, 2, 1, 0, 0, 0, 1}, Index: []int{0, 1, 2, 3, 4, 5, 0, 2, 6}}
	q := SplitConnectedScans(s)
	if len(q) != 2 || len(q[0].Index) != 6 || len(q[1].Index) != 3 {
		t.Fatalf("incorrect components %+v", q)
	}
	if !slices.Equal(q[0].Index, []int{0, 1, 2, 0, 2, 3}) || !slices.Equal(q[1].Index, []int{0, 1, 2}) {
		t.Fatalf("non-deterministic remapping")
	}
}

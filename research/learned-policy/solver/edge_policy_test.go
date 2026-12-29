package solver

import (
	"math"
	"testing"
)

func TestSignedTriangleResidual(t *testing.T) {
	tree := makeTree([]float64{0, 0, 0, 1, 0, 0, 0, 1, 0}, []int{0, 1, 2})
	for _, z := range []float64{-.2, .4} {
		q, d := tree.nearestSigned(Vec{.2, .2, z})
		if d != z || math.Abs(q[2]) > 1e-12 {
			t.Fatalf("projection %v signed %v", q, d)
		}
	}
	q, d := tree.nearestSigned(Vec{.5, -.2, .1})
	if q != (Vec{.5, 0, 0}) || d != .1 {
		t.Fatal("edge projection", q, d)
	}
}
func TestBoundedMove(t *testing.T) {
	a, b := Vec{-1, 0, 0}, Vec{1, 0, 0}
	q := quadric{1, 0, 0, -2, 1, 0, 0, 1, 0, 4}
	p, x := relocateEdge(q, a, b, a, qerr(q, a))
	if x >= qerr(q, a) || norm(p) > .84+1e-12 {
		t.Fatal("failed bounded improvement", p, x)
	}
}

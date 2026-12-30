package main

import (
	"math"
	"testing"
)

func TestConeAndEdgeAxes(t *testing.T) {
	v := V{}
	a := Face{v, {2, 0, 0}, {0, 2, 0}}
	for _, c := range []struct {
		q    Face
		want string
	}{
		{Face{a[1], v, {1, -2, 0}}, ""},
		{Face{a[1], v, {1, .5, 0}}, "overlap"},
		{Face{a[1], v, {1, .5, float64(math.SmallestNonzeroFloat32)}}, ""},
		{Face{v, {1, 2, 1}, {2, 1, -1}}, "cross"},
		{Face{v, {0, -2, 1}, {-1, 0, -1}}, ""},
		{Face{v, {1, 0, 0}, {1, -1, 0}}, "contact"},
		{Face{{1, .1, 0}, {1, 2, 0}, {2, .1, 0}}, "overlap"},
		{Face{{1, 0, 0}, {1, -2, 0}, {3, -2, 0}}, "contact"},
		{Face{{1, 1, -1}, {0, 1, 1}, {2, 1, 1}}, "straddling"},
		{Face{{1, 2, -1}, {1.5, 2, 1}, {2, 1, 1}}, ""},
	} {
		if got := conflict(a, c.q); got != c.want || conflict(c.q, a) != got {
			t.Errorf("%v got %s want %s", c.q, got, c.want)
		}
	}
}
func TestExactIntegerFallback(t *testing.T) {
	v := V{1, 1, 0}
	w := V{2, 2, 1}
	p := V{3, 3, 0}
	if sign(v, V{}, w, V{}, p, V{}) != 0 {
		t.Fatal("lost coplanarity")
	}
	if sign(v, V{}, w, V{}, p, V{0, math.SmallestNonzeroFloat32, 0}) != 1 {
		t.Fatal("lost subnormal displacement")
	}
}

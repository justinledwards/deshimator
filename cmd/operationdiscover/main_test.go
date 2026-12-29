package main

import (
	"math"
	"testing"
)

func TestProjectedPlaneIntersections(t *testing.T) {
	a := Plane{V{1, 0, 0}, 2}
	b := Plane{V{0, 1, 0}, -3}
	c := Plane{V{0, 0, 1}, 7}
	p, d, ok := intersect2(a, b, V{9, 8, 5})
	if !ok || norm(sub(p, V{2, -3, 5})) > 1e-12 || math.Abs(dot(d, V{0, 0, 1})) < 1-1e-12 {
		t.Fatalf("line: %v %v %v", p, d, ok)
	}
	q, ok := intersect3(a, b, c)
	if !ok || norm(sub(q, V{2, -3, 7})) > 1e-12 {
		t.Fatalf("corner: %v %v", q, ok)
	}
	if _, _, ok := intersect2(a, a, V{}); ok {
		t.Fatal("accepted parallel supports")
	}
	if _, ok := intersect3(a, b, b); ok {
		t.Fatal("accepted underdetermined corner")
	}
	// Rotation and uniform scale should transform the same recovered intersection.
	angle := .72
	rot := func(v V) V {
		return V{math.Cos(angle)*v[0] - math.Sin(angle)*v[1], math.Sin(angle)*v[0] + math.Cos(angle)*v[1], v[2]}
	}
	s := 1.7
	off := V{11, -19, 3}
	transform := func(v V) V { return add(mul(rot(v), s), off) }
	tp := func(p Plane) Plane { n := rot(p.N); return Plane{n, s*p.D + dot(n, off)} }
	q2, ok := intersect3(tp(a), tp(b), tp(c))
	if !ok || norm(sub(q2, transform(q))) > 1e-11 {
		t.Fatalf("transformed corner: %v %v", q2, ok)
	}
	p2, _, ok := intersect2(tp(a), tp(b), transform(V{9, 8, 5}))
	if !ok || norm(sub(p2, transform(p))) > 1e-11 {
		t.Fatalf("transformed line: %v %v", p2, ok)
	}
}

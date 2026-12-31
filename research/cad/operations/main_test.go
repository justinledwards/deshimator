package operations

import (
	"math"
	"os"
	"path/filepath"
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

func TestDiscoverShallowEngraving(t *testing.T) {
	pts := []V{{0, 0, 0}, {10, 0, 0}, {10, 10, 0}, {0, 10, 0}, {4, 4, 0}, {5, 4, 0}, {5, 5, 0}, {4, 5, 0}, {4, 4, -.01}, {5, 4, -.01}, {5, 5, -.01}, {4, 5, -.01}}
	var fs []Tri
	var labels []int
	addtri := func(a, b, c, r int) { fs = append(fs, Tri{a, b, c}); labels = append(labels, r) }
	for i := 0; i < 4; i++ {
		j := (i + 1) % 4
		addtri(i, j, 4+j, 1)
		addtri(i, 4+j, 4+i, 1)
		addtri(4+i, 4+j, 8+j, 2)
		addtri(4+i, 8+j, 8+i, 2)
	}
	addtri(8, 9, 10, 3)
	addtri(8, 10, 11, 3)
	reg := map[int]Region{1: {ID: 1, Surface: "plane", Area: 99, Model: &Model{Axis: V{0, 0, 1}}}, 2: {ID: 2, Surface: "freeform", Area: .04}, 3: {ID: 3, Surface: "plane", Area: 1, Model: &Model{Axis: V{0, 0, 1}, Origin: V{0, 0, -.01}}}}
	q := discoverReliefs(reg, pts, fs, labels, math.Sqrt(200))
	found := false
	for _, r := range q {
		if r.HostPlane == 1 && r.Kind == "engraving" && math.Abs(r.SignedDepth+.01) < 1e-9 && len(r.Loops) == 1 && len(r.Loops[0]) == 4 {
			found = true
		}
	}
	if !found {
		t.Fatalf("missing shallow feature: %+v", q)
	}
}

func TestParseASCIISTL(t *testing.T) {
	p := filepath.Join(t.TempDir(), "test.stl")
	data := "solid test\nfacet normal 0 0 1\nouter loop\nvertex 0 0 0\nvertex 1 0 0\nvertex 0 1 0\nendloop\nendfacet\nendsolid test\n"
	if e := os.WriteFile(p, []byte(data), 0600); e != nil {
		t.Fatal(e)
	}
	v, f, e := parseSTL(p)
	if e != nil || len(v) != 3 || len(f) != 1 {
		t.Fatalf("%v %v %v", v, f, e)
	}
	if e := os.WriteFile(p, []byte("solid test\nvertex 0 0 0\n"), 0600); e != nil {
		t.Fatal(e)
	}
	if _, _, e := parseSTL(p); e == nil {
		t.Fatal("accepted incomplete triangle")
	}
}

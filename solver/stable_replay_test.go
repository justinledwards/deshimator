package solver

import (
	"bytes"
	"testing"
)

func TestStableDiagonalTie(t *testing.T) {
	a, b, c, d := Vec{0, 0, 0}, Vec{1, 0, 0}, Vec{1, 1, 0}, Vec{0, 1, 0}
	if !stableDiagonal(a, b, c, d) {
		t.Fatal("tie must choose AC")
	}
	c[1] += 1e-10
	if !stableDiagonal(a, b, c, d) {
		t.Fatal("small arithmetic perturbation changed tie")
	}
	c[1] += 0.01
	if stableDiagonal(a, b, c, d) {
		t.Fatal("must choose shorter diagonal")
	}
}
func TestStableSTLRepeat(t *testing.T) {
	s := steppedTestBox(-3, 3, -2, 2, -1, 1, false)
	m := Mesh{Position: s.Position, Index: s.Index, Triangles: len(s.Index) / 3}
	var a, b bytes.Buffer
	if e := WriteStableSTL(&a, m); e != nil {
		t.Fatal(e)
	}
	if e := WriteStableSTL(&b, m); e != nil {
		t.Fatal(e)
	}
	if !bytes.Equal(a.Bytes(), b.Bytes()) || a.Len() != 84+50*m.Triangles {
		t.Fatal("bad stable binary STL")
	}
}

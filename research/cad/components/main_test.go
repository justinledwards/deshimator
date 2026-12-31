package main

import (
	"encoding/binary"
	"math"
	"os"
	"path/filepath"
	"testing"
)

func binarySTL(faces [][3][3]float32) []byte {
	b := make([]byte, 84+len(faces)*50)
	binary.LittleEndian.PutUint32(b[80:], uint32(len(faces)))
	for i, f := range faces {
		for j, v := range f {
			for k, x := range v {
				binary.LittleEndian.PutUint32(b[84+50*i+12+12*j+4*k:], math.Float32bits(x))
			}
		}
	}
	return b
}
func TestExactEdgePartitionPreservesRecords(t *testing.T) {
	a := [3][3]float32{{0, 0, 0}, {1, 0, 0}, {0, 1, 0}}
	b := [3][3]float32{{1, 0, 0}, {0, 0, 0}, {0, 0, 1}}
	c := [3][3]float32{{0, 0, 0}, {-2, 0, 0}, {0, -2, 0}}
	data := binarySTL([][3][3]float32{a, c, b})
	dir := t.TempDir()
	rows, err := split(data, dir)
	if err != nil || len(rows) != 2 || rows[0].Triangles != 2 || rows[1].Triangles != 1 {
		t.Fatalf("%v %v", rows, err)
	}
	expected := binarySTL([][3][3]float32{a, b})
	actual, err := os.ReadFile(filepath.Join(dir, rows[0].File))
	if err != nil || string(expected) != string(actual) {
		t.Fatalf("changed triangle bytes: %v", err)
	}
	if rows[0].Area != 1 || rows[1].Area != 2 {
		t.Fatal(rows)
	}
}
func TestRejectMalformed(t *testing.T) {
	for _, b := range [][]byte{nil, make([]byte, 83), make([]byte, 84), binarySTL([][3][3]float32{{{float32(math.NaN()), 0, 0}, {1, 0, 0}, {0, 1, 0}}})} {
		if _, err := split(b, t.TempDir()); err == nil {
			t.Fatal("accepted malformed input")
		}
	}
}

package solver

import (
	"bytes"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestLoadScanReaderMatchesFile(t *testing.T) {
	for _, tc := range []struct{ name, data string }{
		{"triangle.obj", "v 0 0 0\nv 1 0 0\nv 0 1 0\nf 1 2 3\n"},
		{"triangle.stl", "solid sample\nfacet normal 0 0 1\nouter loop\nvertex 0 0 0\nvertex 1 0 0\nvertex 0 1 0\nendloop\nendfacet\nendsolid sample\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d := []byte(tc.data)
			path := filepath.Join(t.TempDir(), tc.name)
			if e := os.WriteFile(path, d, 0600); e != nil {
				t.Fatal(e)
			}
			a, e := LoadScan(path, 1)
			if e != nil {
				t.Fatal(e)
			}
			b, e := LoadScanReader(tc.name, bytes.NewReader(d), 1)
			if e != nil {
				t.Fatal(e)
			}
			if !reflect.DeepEqual(a, b) {
				t.Fatalf("file and memory scans differ")
			}
		})
	}
	var raw bytes.Buffer
	m := Mesh{Position: []float64{0, 0, 0, 1, 0, 0, 0, 1, 0}, Index: []int{0, 1, 2}, Vertices: 3, Triangles: 1}
	if e := WriteSTL(&raw, m); e != nil {
		t.Fatal(e)
	}
	s, e := LoadScanReader("triangle.stl", bytes.NewReader(raw.Bytes()), 1)
	if e != nil {
		t.Fatal(e)
	}
	if len(s.Index) != 3 || len(s.Position) != 9 {
		t.Fatal("binary STL memory parse failed")
	}
}

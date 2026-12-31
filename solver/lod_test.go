package solver

import (
	"archive/zip"
	"bytes"
	"io"
	"math"
	"testing"
)

func lodTestRing() Scan {
	p := lodRevolveProfile{center: Vec{40, -7, 20}, axis: unit(Vec{.3, .8, .5})}
	p.u = unit(cross(p.axis, Vec{0, 0, 1}))
	p.v = unit(cross(p.axis, p.u))
	for i := range 96 {
		a := 2 * math.Pi * float64(i) / 96
		p.points = append(p.points, lodPoint2{35 + 10*math.Cos(a), 6 * math.Sin(a)})
	}
	m := p.mesh(72, 24, false)
	return Scan{Position: m.Position, Index: m.Index}
}
func TestLODProductionRing(t *testing.T) {
	s := lodTestRing()
	opts := LODOptions{Targets: []int{1200, 600, 300}, DetailSamples: 1000, Strategy: "revolve"}
	a, e := BuildLODSet(s, opts)
	if e != nil || !a.Complete || !a.ProfileDetected {
		t.Fatalf("ring solve: %#v %v", a, e)
	}
	b, e := BuildLODSet(s, opts)
	if e != nil || !b.Complete {
		t.Fatal(e)
	}
	var zipBytes bytes.Buffer
	if e = WriteLODZip(&zipBytes, a); e != nil {
		t.Fatal(e)
	}
	z, e := zip.NewReader(bytes.NewReader(zipBytes.Bytes()), int64(zipBytes.Len()))
	if e != nil || len(z.File) != 4 {
		t.Fatalf("bad archive: %v", e)
	}
	for i, l := range a.Levels {
		if l.Triangles > l.Target || l.Topology.Euler != 0 || l.Topology.Components != 1 || l.Stations < 8 || l.Triangles != 2*l.Stations*l.ProfilePoints {
			t.Fatalf("bad ring LOD %+v", l)
		}
		var x, y bytes.Buffer
		WriteSTL(&x, l.Mesh)
		WriteSTL(&y, b.Levels[i].Mesh)
		if !bytes.Equal(x.Bytes(), y.Bytes()) {
			t.Fatal("non-deterministic LOD")
		}
		f, e := z.File[i].Open()
		if e != nil {
			t.Fatal(e)
		}
		blob, e := io.ReadAll(f)
		f.Close()
		if e != nil || !bytes.Equal(blob, x.Bytes()) {
			t.Fatal("archive differs from checked mesh")
		}
	}
}
func TestLODProductionGenericAndRefusal(t *testing.T) {
	s, _ := Demo("cube")
	a, e := BuildLODSet(s, LODOptions{Targets: []int{12, 4}, DetailSamples: 1000})
	if e != nil || a.Levels[0].Triangles != 12 || a.ProfileDetected {
		t.Fatalf("cube: %v", e)
	}
	if a.Complete && a.Levels[1].Triangles > 4 {
		t.Fatal("overbudget")
	}
	s.Index = s.Index[:len(s.Index)-3]
	if _, e = BuildLODSet(s, LODOptions{Targets: []int{8}, DetailSamples: 1000}); e == nil {
		t.Fatal("open source should be refused")
	}
	s, _ = Demo("cube")
	if _, e = BuildLODSet(s, LODOptions{Targets: []int{8, 12}}); e == nil {
		t.Fatal("ascending budgets accepted")
	}
}
func TestLODProductionCappedPrimitive(t *testing.T) {
	for _, r1 := range []float64{5, 2} {
		m := primitiveControlMesh(5, r1, 12, 72, 8, Vec{37, 23, -18}, 2.2, true, true)
		s := primitiveScanOf(m)
		a, e := BuildLODSet(s, LODOptions{Targets: []int{600, 300, 80}, DetailSamples: 1000, Strategy: "revolve"})
		if e != nil || !a.Complete || a.PrimitiveDetected == "" {
			t.Fatalf("primitive %v: %v", r1, e)
		}
		for _, l := range a.Levels {
			if l.Triangles > l.Target || l.Topology.Euler != 2 || l.Stations < 3 {
				t.Fatalf("bad primitive %+v", l)
			}
		}
	}
}

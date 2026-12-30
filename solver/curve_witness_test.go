package solver

import (
	"math"
	"reflect"
	"testing"
)

func TestRasterCurveParityHole(t *testing.T) {
	p := curvePlane{}
	loop := func(a, b float64) {
		pts := [][2]float64{{a, a}, {a, b}, {b, b}, {b, a}, {a, a}}
		for i := 1; i < len(pts); i++ {
			p.segments = append(p.segments, curveSegment2{pts[i-1], pts[i]})
		}
	}
	loop(-3, 3)
	loop(-1, 1)
	v := rasterCurvePlane(p, [2]float64{-4.25, -4.25}, [2]int{18, 18}, .5)
	at := func(x, y int) float32 { return v[x+18*y] }
	if at(0, 0) < 0 || at(3, 8) >= 0 || at(8, 8) < 0 || math.IsNaN(float64(at(8, 8))) {
		t.Fatalf("unexpected exterior, solid, hole parity %v %v %v", at(0, 0), at(3, 8), at(8, 8))
	}
}

func TestCurveWitnessRebuild(t *testing.T) {
	scan := RefineForMeasurement(steppedTestBox(-3, 3, -2, 2, -1, 1, false), .4)
	r, _, e := MeasureSurfacePrecision(scan, .5, 110, .045)
	if e != nil {
		t.Fatal(e)
	}
	r = QuantizeRecipe(r, 512, 2048)
	c := Config{Step: .5, Support: 1.5, SampleStep: .225, Offset: Vec{.2, .4, .6}, OutputScale: 1, Slab: true, CompleteCells: true, Simplify: SimplifyConfig{MaxTriangles: 1000000, MaxError: .11, MaxEdge: 1.7, MinDot: .65}}
	w, e := InferCurveWitness(r, c)
	if e != nil {
		t.Fatal(e)
	}
	w2, e := InferCurveWitness(r, c)
	if e != nil || !reflect.DeepEqual(w, w2) {
		t.Fatal("nonrepeatable inference", e)
	}
	c.SignWitness = w
	m := Solve(r, c).Mesh
	top := TopologyOf(m.Position, m.Index)
	if top.Boundary != 0 || top.NonManifold != 0 || top.Components != 1 || top.Euler != 2 {
		t.Fatalf("invalid closed inferred box %+v", top)
	}
}

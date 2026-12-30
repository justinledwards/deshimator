package solver

import (
	"math"
	"testing"
)

// Rotational solids independent of Benchy. Vary pose and scale, close both
// caps, and use the same circular perimeter for rounded and chamfer controls.
func filletFixture(kind string, segments, rows int, radius, fillet, height float64, rotated bool) Mesh {
	type meridian struct{ r, z float64 }
	profile := []meridian{}
	switch kind {
	case "round":
		for i := 0; i <= rows; i++ {
			a := float64(i) * math.Pi / 2 / float64(rows)
			profile = append(profile, meridian{radius - fillet + fillet*math.Sin(a), height - fillet + fillet*math.Cos(a)})
		}
	case "chamfer":
		for i := 0; i <= rows; i++ {
			f := float64(i) / float64(rows)
			profile = append(profile, meridian{radius - fillet + fillet*f, height - fillet*f})
		}
	case "shallow":
		for i := 0; i <= rows; i++ {
			f := float64(i) / float64(rows)
			profile = append(profile, meridian{radius - fillet + fillet*f, height - fillet*.1*f})
		}
	case "sharp":
		profile = append(profile, meridian{radius, height})
	}
	profile = append(profile, meridian{radius, 0})
	P := []Vec{}
	for _, m := range profile {
		for i := 0; i < segments; i++ {
			a := float64(i) * 2 * math.Pi / float64(segments)
			P = append(P, Vec{m.r * math.Cos(a), m.r * math.Sin(a), m.z})
		}
	}
	top, bottom := len(P), len(P)+1
	P = append(P, Vec{0, 0, height}, Vec{0, 0, 0})
	F := [][3]int{}
	for a := 0; a < len(profile)-1; a++ {
		for i := 0; i < segments; i++ {
			j := (i + 1) % segments
			u, v, w, x := a*segments+i, a*segments+j, (a+1)*segments+i, (a+1)*segments+j
			F = append(F, [3]int{u, w, v}, [3]int{v, w, x})
		}
	}
	for i := 0; i < segments; i++ {
		j := (i + 1) % segments
		k := (len(profile) - 1) * segments
		F = append(F, [3]int{top, i, j}, [3]int{bottom, k + j, k + i})
	}
	if rotated {
		n := unit(Vec{.3, -.7, .5})
		u, v := extrusionFrame(n)
		for i, p := range P {
			P[i] = add(Vec{13, -5, 7}, add(add(mul(u, p[0]), mul(v, p[1])), mul(n, p[2])))
		}
	}
	return compact(P, F)
}

func TestCircularFilletDetection(t *testing.T) {
	for _, tc := range []struct {
		name      string
		seg, rows int
		r, f, h   float64
		rotate    bool
		expected  int
	}{
		{"round", 120, 16, 20, 2, 30, false, 1},
		{"round", 96, 14, 8, .6, 18, true, 1},
		{"round", 160, 20, 30, 6, 45, true, 1},
		{"sharp", 120, 16, 20, 2, 30, false, 0},
		{"chamfer", 120, 16, 20, 2, 30, true, 0},
		{"shallow", 120, 16, 20, 2, 30, true, 0},
	} {
		m := filletFixture(tc.name, tc.seg, tc.rows, tc.r, tc.f, tc.h, tc.rotate)
		_, r := circularFilletLocks(m)
		t.Logf("%s rot=%v rings=%+v loops=%d", tc.name, tc.rotate, r.Rings, r.CircularLoops)
		if len(r.Rings) != tc.expected {
			t.Errorf("%s: expected %d rings, got %+v", tc.name, tc.expected, r)
		}
		if tc.expected == 1 {
			if len(r.Rings) != 1 {
				continue
			}
			a := r.Rings[0]
			if math.Abs(a.FilletRadius-tc.f) > tc.f*.02 || r.ProtectedVertices != tc.seg {
				t.Errorf("incorrect measurement: %+v", r)
			}
		}
	}
}

func TestCircularFilletHeapPreservesLockedLoop(t *testing.T) {
	m := filletFixture("round", 120, 16, 20, 2, 30, true)
	locks, r := circularFilletLocks(m)
	if len(r.Rings) != 1 {
		t.Fatal(r)
	}
	cfg := SimplifyConfig{MaxTriangles: 1000, MaxError: .045, MaxEdge: 40, MinDot: .92, Optimal: true, LockVertices: locks}
	out := SimplifyHeap(m, cfg)
	points := map[Vec]bool{}
	for i := 0; i < len(out.Position); i += 3 {
		points[Vec{out.Position[i], out.Position[i+1], out.Position[i+2]}] = true
	}
	for i, lock := range locks {
		if lock && !points[Vec{m.Position[i*3], m.Position[i*3+1], m.Position[i*3+2]}] {
			t.Fatal("locked ring vertex vanished")
		}
	}
	a, b := TopologyOf(m.Position, m.Index), TopologyOf(out.Position, out.Index)
	if b.Triangles != 1000 || b.Boundary != 0 || b.NonManifold != 0 || b.Degenerate != 0 || b.Euler != a.Euler || b.Components != a.Components {
		t.Fatalf("topology changed: %+v -> %+v", a, b)
	}
	if p, w := ManifoldFans(out.Index, out.Vertices); p != 0 || w != 0 {
		t.Fatalf("pinches=%d winding=%d", p, w)
	}
	if overlap := seamPairs(makeTree(out.Position, out.Index), 1, 0); len(overlap) != 0 {
		t.Fatalf("self-intersection %+v", overlap)
	}
}

func TestCircularFilletBudgetAndDeterminism(t *testing.T) {
	m := filletFixture("round", 120, 16, 20, 2, 30, true)
	a, r := circularFilletLocksMode(m, true, 225)
	b, s := circularFilletLocksMode(m, true, 225)
	if len(r.Rings) != 1 || r.ProtectedVertices > 225 || r.ProtectedVertices <= 120 || s.ProtectedVertices != r.ProtectedVertices {
		t.Fatalf("budget or repeatability failed: %+v %+v", r, s)
	}
	for i := range a {
		if a[i] != b[i] {
			t.Fatalf("different lock set at %d", i)
		}
	}
	_, small := circularFilletLocksMode(m, true, 30)
	if small.ProtectedVertices != 0 || small.SkippedBudget != 1 {
		t.Fatalf("failed to refuse an over-budget tangent loop: %+v", small)
	}
	out := SimplifyHeap(m, SimplifyConfig{MaxTriangles: 1800, MaxError: .045, MaxEdge: 40, MinDot: .92, Optimal: true, LockVertices: a})
	topo := TopologyOf(out.Position, out.Index)
	if topo.Triangles != 1800 || topo.Boundary != 0 || topo.NonManifold != 0 || topo.Degenerate != 0 || topo.Components != 1 || topo.Euler != 2 {
		t.Fatalf("budget or topology regression: %+v", topo)
	}
}

// Independent coaxial fixture: circular top cap plus two opposing arcs
// joining cylinders; straight conical shoulder serves as a hard negative.
func coaxFixture(rounded, rotated bool) Mesh {
	const N = 120
	type meridian struct{ r, z float64 }
	r0, r1, H, base, rf, topF := 8., 12., 25., 7., 2.2, 1.2
	alpha := math.Acos(1 - (r1-r0)/(2*rf))
	end := base + 2*rf*math.Sin(alpha)
	prof := []meridian{{r0, 0}, {r0, base}}
	if rounded {
		for i := 1; i <= 16; i++ {
			a := alpha * float64(i) / 16
			prof = append(prof, meridian{r0 + rf*(1-math.Cos(a)), base + rf*math.Sin(a)})
		}
		for i := 1; i <= 16; i++ {
			a := alpha * (1 - float64(i)/16)
			prof = append(prof, meridian{r1 - rf*(1-math.Cos(a)), end - rf*math.Sin(a)})
		}
	} else {
		for i := 1; i <= 32; i++ {
			a := float64(i) / 32
			prof = append(prof, meridian{r0 + (r1-r0)*a, base + (end-base)*a})
		}
	}
	prof = append(prof, meridian{r1, H - topF})
	for i := 1; i <= 16; i++ {
		a := (math.Pi / 2) * (1 - float64(i)/16)
		prof = append(prof, meridian{r1 - topF + topF*math.Sin(a), H - topF + topF*math.Cos(a)})
	}
	P := []Vec{}
	F := [][3]int{}
	for i := len(prof) - 1; i >= 0; i-- {
		m := prof[i]
		for k := 0; k < N; k++ {
			a := float64(k) * 2 * math.Pi / N
			P = append(P, Vec{m.r * math.Cos(a), m.r * math.Sin(a), m.z})
		}
	}
	for a := 0; a < len(prof)-1; a++ {
		for i := 0; i < N; i++ {
			j := (i + 1) % N
			u, v, w, x := a*N+i, a*N+j, (a+1)*N+i, (a+1)*N+j
			F = append(F, [3]int{u, w, v}, [3]int{v, w, x})
		}
	}
	top, bottom := len(P), len(P)+1
	P = append(P, Vec{0, 0, H}, Vec{0, 0, 0})
	for i := 0; i < N; i++ {
		j := (i + 1) % N
		k := (len(prof) - 1) * N
		F = append(F, [3]int{top, i, j}, [3]int{bottom, k + j, k + i})
	}
	if rotated {
		n := unit(Vec{.3, -.7, .5})
		u, v := extrusionFrame(n)
		for i, p := range P {
			P[i] = add(Vec{13, -5, 7}, add(add(mul(u, p[0]), mul(v, p[1])), mul(n, p[2])))
		}
	}
	return compact(P, F)
}

func TestCoaxialFilletDetection(t *testing.T) {
	for _, tc := range []struct {
		rounded, rotated bool
		expected         int
	}{{true, false, 2}, {true, true, 2}, {false, true, 0}} {
		m := coaxFixture(tc.rounded, tc.rotated)
		locks, r := circularFilletLocksMode(m, true, 2000, true)
		t.Logf("rounded=%v rotated=%v report=%+v", tc.rounded, tc.rotated, r)
		if len(r.Rings) != 1 || len(r.Coaxial) != tc.expected {
			t.Errorf("expected 1 planar cap and %d coaxial arcs", tc.expected)
		}
		for _, a := range r.Coaxial {
			if math.Abs(a.Radius-2.2) > .08 {
				t.Errorf("coaxial radius wrong %+v", a)
			}
		}
		if r.ProtectedVertices > 2000 {
			t.Fatal("budget exceeded")
		}
		// Actual export-safe simplification topology, no hand-picked coordinates.
		out := SimplifyHeap(m, SimplifyConfig{MaxTriangles: 6000, MaxError: .045, MaxEdge: 40, MinDot: .92, Optimal: true, LockVertices: locks})
		a, b := TopologyOf(m.Position, m.Index), TopologyOf(out.Position, out.Index)
		if b.Boundary != 0 || b.NonManifold != 0 || b.Euler != a.Euler || b.Components != a.Components || b.Degenerate != 0 || b.Triangles > 6000 {
			t.Fatalf("coaxial reducer changed topology or missed budget: %+v", b)
		}
	}
}

func TestCircularFlatMeasuredAndLimit(t *testing.T) {
	if n := segmentsForChord(3.5, 2*math.Pi, .25); n != 88 {
		t.Fatalf("wrong angular count %d", n)
	}
	m := filletFixture("round", 120, 16, 20, 2, 30, true)
	locks, r := circularFilletLocksConfigured(m, true, 1200, true, .25, 0)
	if len(r.Rings) != 1 || r.Rings[0].Flat.Source.CompleteSections != 7 || r.Rings[0].Flat.Source.MaxChord < .9 {
		t.Fatalf("stock cross-section audit did not detect real facets: %+v", r)
	}
	out := SimplifyHeap(m, SimplifyConfig{MaxTriangles: 3000, MaxError: .045, MaxEdge: 40, MinDot: .92, Optimal: true, LockVertices: locks})
	finishCircularFlatAudit(&r, out, .25, 0)
	if !r.FlatRequested || r.FlatTargetMet {
		t.Fatalf("impossible flat goal incorrectly accepted: %+v", r)
	}
	_, p := circularFilletLocksConfigured(m, true, 1200, true, 0, 200)
	if len(p.Rings) != 1 || math.Abs(p.Rings[0].Flat.Requested-2*p.Rings[0].Flat.Source.MaxChord) > 1e-10 {
		t.Fatalf("stock-relative goal incorrect: %+v", p)
	}
}

func TestCircularAngularAllowanceDoesNotExcuseProfileDrift(t *testing.T) {
	g := circularFaceGuard{Origin: Vec{}, Axis: Vec{0, 0, 1}, Requested: .25, Limit: .25, CurveRadius: .3, FitTolerance: .0005, ProfileCenter: [2]float64{3.2, -.3}}
	// Points on the cylindrical tangent of the quarter round, all in
	// the same cross-section. The projected angular midpoint is exact.
	point := func(a, r, h float64) Vec { return Vec{r * math.Cos(a), r * math.Sin(a), h} }
	a, b, p := point(-.025, 3.5, -.3), point(.025, 3.5, -.3), point(0, 3.5, -.3)
	allowance := g.angularAllowance(a, b, p)
	want := 3.5 - math.Sqrt(3.5*3.5-.125*.125)
	if math.Abs(allowance-want) > 1e-12 {
		t.Fatalf("incorrect angular allowance %g want %g", allowance, want)
	}
	if g.angularAllowance(a, b, point(0, 3.525, -.3)) != 0 {
		t.Fatal("radius error received circular credit")
	}
	if g.angularAllowance(a, b, point(0, 3.5, -.27)) != 0 {
		t.Fatal("axial shift received circular credit")
	}
	if g.angularAllowance(a, point(.025, 3.5, -.25), p) != 0 {
		t.Fatal("meridional edge received circular credit")
	}
}

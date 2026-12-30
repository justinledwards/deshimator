package solver

import (
	"math"
	"strings"
	"testing"
)

func primitiveControlMesh(r0, r1, h float64, segments, rows int, angles Vec, scale float64, bottomCap, topCap bool) Mesh {
	f := MakeSectionFrame(angles)
	xform := func(p Vec) Vec { return add(mul(f.back(p), scale), Vec{4, 9, -2}) }
	var P []Vec
	var F [][3]int
	for j := 0; j <= rows; j++ {
		t := float64(j) / float64(rows)
		r := r0 + (r1-r0)*t
		for i := 0; i < segments; i++ {
			a := 2 * math.Pi * float64(i) / float64(segments)
			P = append(P, xform(Vec{r * math.Cos(a), r * math.Sin(a), h * t}))
		}
	}
	for j := 0; j < rows; j++ {
		for i := 0; i < segments; i++ {
			a := j*segments + i
			b := j*segments + (i+1)%segments
			c := a + segments
			d := b + segments
			F = append(F, [3]int{a, b, d}, [3]int{a, d, c})
		}
	}
	if bottomCap {
		b := len(P)
		P = append(P, xform(Vec{0, 0, 0}))
		for i := 0; i < segments; i++ {
			j := (i + 1) % segments
			F = append(F, [3]int{b, j, i})
		}
	}
	if topCap {
		t := len(P)
		P = append(P, xform(Vec{0, 0, h}))
		for i := 0; i < segments; i++ {
			j := (i + 1) % segments
			F = append(F, [3]int{t, rows*segments + i, rows*segments + j})
		}
	}
	return compact(P, F)
}

func primitiveOpenMesh(r0, r1, h float64, segments, rows int, span float64, angles Vec, scale float64) Mesh {
	f := MakeSectionFrame(angles)
	xform := func(p Vec) Vec { return add(mul(f.back(p), scale), Vec{4, 9, -2}) }
	ring := segments + 1
	var P []Vec
	var F [][3]int
	for j := 0; j <= rows; j++ {
		t := float64(j) / float64(rows)
		r := r0 + (r1-r0)*t
		for i := 0; i < ring; i++ {
			a := span * float64(i) / float64(segments)
			P = append(P, xform(Vec{r * math.Cos(a), r * math.Sin(a), h * t}))
		}
	}
	for j := 0; j < rows; j++ {
		for i := 0; i < segments; i++ {
			a := j*ring + i
			b := a + 1
			c := a + ring
			d := c + 1
			F = append(F, [3]int{a, b, d}, [3]int{a, d, c})
		}
	}
	return compact(P, F)
}

func primitiveScanOf(m Mesh) Scan { return Scan{Position: m.Position, Index: m.Index} }

func TestProductionPrimitiveDetectClosedControls(t *testing.T) {
	for _, tc := range []struct {
		name      string
		r0, r1, h float64
		angles    Vec
		scale     float64
		want      string
	}{
		{"cylinder", 5, 5, 12, Vec{}, 1, "cylinder"},
		{"cylinder-rotated", 5, 5, 12, Vec{37, 23, -18}, 2.2, "cylinder"},
		{"cone", 5, 2, 12, Vec{}, 1, "cone"},
		{"cone-rotated", 5, 2, 12, Vec{38, -52, 19}, .35, "cone"},
	} {
		m := primitiveControlMesh(tc.r0, tc.r1, tc.h, 72, 8, tc.angles, tc.scale, true, true)
		goal := IntrinsicExtent(primitiveScanOf(m)) * primitiveDefaultRelativeTolerance
		p := DetectAnalyticPrimitives(m, primitiveGroupAngleDeg, goal)
		assigned := p.PlaneArea + p.CylinderArea + p.ConeArea
		if assigned < p.TotalArea*.99 {
			t.Fatalf("%s: analytic coverage only %.3f of %.3f", tc.name, assigned, p.TotalArea)
		}
		found := false
		for _, r := range p.Regions {
			if r.Kind != tc.want {
				continue
			}
			found = true
			if r.Orientation != 1 || r.AngularCoverage < 330 || r.HeldOutVertexP95 > goal || r.MaxVertexError > 2*goal {
				t.Fatalf("%s: bad side fit: %+v goal=%g", tc.name, r, goal)
			}
		}
		if !found {
			t.Fatalf("%s: missing %s fit", tc.name, tc.want)
		}
		if tc.want == "cylinder" && p.CylinderArea < p.TotalArea*.6 {
			t.Fatalf("%s: cylinder area too small: %+v", tc.name, p)
		}
		if tc.want == "cone" && p.ConeArea < p.TotalArea*.6 {
			t.Fatalf("%s: cone area too small: %+v", tc.name, p)
		}
		out := tryPrimitiveRoute(m, BuildOptions{Target: 316, Tolerance: .5, SourceCollapseError: .045, SourcePrimitiveRoute: true})
		if !out.Applied || len(out.Report.Selections) != 1 {
			t.Fatalf("%s: canonical route did not validate: %+v", tc.name, out.Report)
		}
		sel := out.Report.Selections[0]
		if sel.Kind != tc.want || !sel.Caps || !sel.Closed || sel.CandidateTriangles != 316 {
			t.Fatalf("%s: bad canonical route selection: %+v", tc.name, sel)
		}
	}
}

func TestProductionPrimitiveOpenTrim(t *testing.T) {
	// 64 angular intervals over 354 degrees with two axial rows is 384 source
	// triangles, matching the documented open-cylinder holdout topology.
	m := primitiveOpenMesh(5, 5, 12, 64, 2, 354*math.Pi/180, Vec{}, 1)
	o := BuildOptions{Target: 400, Tolerance: .5, SourceCollapseError: .045, SourcePrimitiveRoute: true}
	out := tryPrimitiveRoute(m, o)
	if !out.Applied {
		t.Fatalf("open strip did not route: %s", out.Report.FallbackReason)
	}
	sel := out.Report.Selections[0]
	if sel.Caps || sel.Closed || math.Abs(sel.Span-354*math.Pi/180) > 1e-9 {
		t.Fatalf("open strip trim not preserved: %+v", sel)
	}
	if sel.CandidateTriangles >= m.Triangles {
		t.Fatalf("open strip did not reduce: %d -> %d", m.Triangles, sel.CandidateTriangles)
	}
	if out.Report.Graph == nil || len(out.Report.Graph.Boundaries) != 1 || out.Report.Graph.Boundaries[0].Kind != "primitive-trim" {
		t.Fatalf("missing immutable trim boundary: %+v", out.Report.Graph)
	}

	// The same true-seam trim logic is analytic-type agnostic: an open cone
	// strip with straight generators and a 354-degree interval is supported.
	cone := primitiveOpenMesh(5, 2, 12, 64, 4, 354*math.Pi/180, Vec{}, 1)
	coneOut := tryPrimitiveRoute(cone, BuildOptions{Target: 200, Tolerance: .5, SourceCollapseError: .045, SourcePrimitiveRoute: true})
	if !coneOut.Applied || len(coneOut.Report.Selections) != 1 || coneOut.Report.Selections[0].Kind != "cone" || coneOut.Report.Selections[0].Caps || coneOut.Report.Selections[0].Closed {
		t.Fatalf("open cone strip did not route as an open cone: %+v", coneOut.Report)
	}

	// A hole in the side is not a rectangular trim and must not be closed or
	// repaired as a primitive.
	bad := Mesh{Position: append([]float64(nil), m.Position...), Index: append([]int(nil), m.Index...), Vertices: m.Vertices, Triangles: m.Triangles}
	drop := 2 * (64 + 32)
	bad.Index = append(bad.Index[:drop*3], bad.Index[(drop+1)*3:]...)
	bad.Triangles = len(bad.Index) / 3
	badOut := tryPrimitiveRoute(bad, BuildOptions{Target: 400, Tolerance: .5, SourceCollapseError: .045, SourcePrimitiveRoute: true})
	if badOut.Applied || !badOut.Report.Fallback {
		t.Fatalf("irregular-trim strip was routed: %+v", badOut.Report)
	}

	// One end capped and one end open is a partial cylinder, not a closed
	// primitive; the cap must not be invented or the open end closed.
	oneCap := primitiveControlMesh(5, 5, 12, 64, 3, Vec{}, 1, true, false)
	oneOut := tryPrimitiveRoute(oneCap, BuildOptions{Target: 400, Tolerance: .5, SourceCollapseError: .045, SourcePrimitiveRoute: true})
	if oneOut.Applied || !oneOut.Report.Fallback {
		t.Fatalf("one-sided-cap cylinder was routed: %+v", oneOut.Report)
	}
}

func TestProductionPrimitiveNegatives(t *testing.T) {
	torus, err := Demo("torus")
	if err != nil {
		t.Fatal(err)
	}
	torusMesh := Mesh{Position: torus.Position, Index: torus.Index, Vertices: len(torus.Position) / 3, Triangles: len(torus.Index) / 3}
	goal := IntrinsicExtent(torus) * primitiveDefaultRelativeTolerance
	tp := DetectAnalyticPrimitives(torusMesh, primitiveGroupAngleDeg, goal)
	if tp.CylinderArea+tp.ConeArea > 0 {
		t.Fatalf("torus falsely fit as cylinder/cone: %+v", tp)
	}
	if out := tryPrimitiveRoute(torusMesh, BuildOptions{Target: 1000, Tolerance: .5, SourceCollapseError: .045, SourcePrimitiveRoute: true}); out.Applied {
		t.Fatal("torus was routed as an isolated primitive")
	}

	for _, kind := range []string{"chamfer", "round", "shallow"} {
		m := filletFixture(kind, 120, 16, 20, 2, 30, true)
		out := tryPrimitiveRoute(m, BuildOptions{Target: 2000, Tolerance: .5, SourceCollapseError: .045, SourcePrimitiveRoute: true})
		if out.Applied || !out.Report.Fallback {
			t.Fatalf("%s shoulder primitive was routed as isolated: %+v", kind, out.Report)
		}
	}

	// Mixed shell: a complete closed cylinder plus a torus in another
	// component is not an isolated primitive.
	cyl := primitiveControlMesh(5, 5, 12, 72, 8, Vec{}, 1, true, true)
	mixed := appendScanMesh(cyl, torusMesh)
	if out := tryPrimitiveRoute(mixed, BuildOptions{Target: 800, Tolerance: .5, SourceCollapseError: .045, SourcePrimitiveRoute: true}); out.Applied {
		t.Fatal("mixed two-shell model was routed as one primitive")
	}
}

func TestProductionPrimitiveTargetFallback(t *testing.T) {
	m := primitiveControlMesh(5, 5, 12, 72, 8, Vec{}, 1, true, true)
	out := tryPrimitiveRoute(m, BuildOptions{Target: 100, Tolerance: .5, SourceCollapseError: .045, SourcePrimitiveRoute: true})
	if out.Applied || !out.Report.Fallback || !strings.Contains(out.Report.FallbackReason, "exceeds target") {
		t.Fatalf("target-below-canonical did not fall back honestly: %+v", out.Report)
	}
}

func TestProductionPrimitiveBuildSelection(t *testing.T) {
	cases := []struct {
		name   string
		m      Mesh
		target int
		want   string
	}{
		{"cylinder", primitiveControlMesh(5, 5, 12, 72, 8, Vec{}, 1, true, true), 316, "cylinder"},
		{"open-cylinder", primitiveOpenMesh(5, 5, 12, 64, 2, 354*math.Pi/180, Vec{}, 1), 156, "cylinder"},
	}
	for _, tc := range cases {
		o := BuildOptions{SourceDetail: true, SourceHeapSimplify: true, SourceOptimalQEM: true, SourcePrimitiveRoute: true,
			Target: tc.target, RelativeTolerance: .00277, DetailSamples: 4000}
		r, err := Build(primitiveScanOf(tc.m), o)
		if err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		pr := r.Report.SourcePrimitiveRoute
		if pr == nil || !pr.Applied {
			t.Fatalf("%s: primitive route not selected: %+v", tc.name, pr)
		}
		if r.Report.SourceFeatureComparison == nil || r.Report.SourceFeatureComparison.Selected != "feature" {
			t.Fatalf("%s: guarded comparison did not select primitive: %+v", tc.name, r.Report.SourceFeatureComparison)
		}
		if !r.Report.GeometryPassed || !r.Report.TargetMet || r.Report.Output.Triangles > tc.target {
			t.Fatalf("%s: gates failed geom=%v target=%v tris=%d goal=%d", tc.name, r.Report.GeometryPassed, r.Report.TargetMet, r.Report.Output.Triangles, tc.target)
		}
		wantCaps := tc.name != "open-cylinder"
		if pr.Graph == nil || len(pr.Selections) != 1 || pr.Selections[0].Kind != tc.want || pr.Selections[0].Caps != wantCaps {
			t.Fatalf("%s: bad route/graph report: %+v", tc.name, pr)
		}
		if len(pr.Graph.LocalWitness) == 0 || !pr.Graph.LocalWitness[0].Covered {
			t.Fatalf("%s: missing covered local witness: %+v", tc.name, pr.Graph.LocalWitness)
		}
	}
}

func TestProductionPrimitivePlaneHoleAndOrientation(t *testing.T) {
	// Whole planar sheet with a square hole: canonical plane routing must use
	// the existing exact planar retriangulation and preserve both loops.
	plane := planarGridMesh(10, func(x, y int) bool { return x >= 4 && x < 6 && y >= 4 && y < 6 }, 0)
	out := tryPrimitiveRoute(plane, BuildOptions{Target: 200, Tolerance: .5, SourceCollapseError: .045, SourcePrimitiveRoute: true})
	if !out.Applied || len(out.Report.Selections) != 1 || out.Report.Selections[0].Kind != "plane" {
		t.Fatalf("planar hole primitive did not route: %+v", out.Report)
	}
	if out.Planar == nil || len(out.Planar.Regions) == 0 || out.Planar.Regions[0].Holes != 1 {
		t.Fatalf("planar hole not preserved in planar stats: %+v", out.Planar)
	}
	inLoops := sourceBoundaryLoopCount(primitiveScanOf(plane))
	outLoops := sourceBoundaryLoopCount(Scan{Position: out.Mesh.Position, Index: out.Mesh.Index})
	if inLoops != 2 || outLoops != inLoops {
		t.Fatalf("planar boundary loops changed: %d -> %d", inLoops, outLoops)
	}

	// Consistent inward orientation on an open strip must survive replay.
	outward := primitiveOpenMesh(5, 5, 12, 64, 2, 354*math.Pi/180, Vec{}, 1)
	inward := Mesh{Position: append([]float64(nil), outward.Position...), Index: append([]int(nil), outward.Index...), Vertices: outward.Vertices, Triangles: outward.Triangles}
	for i := 0; i < len(inward.Index); i += 3 {
		inward.Index[i+1], inward.Index[i+2] = inward.Index[i+2], inward.Index[i+1]
	}
	goal := IntrinsicExtent(primitiveScanOf(inward)) * primitiveDefaultRelativeTolerance
	probe := DetectAnalyticPrimitives(inward, primitiveGroupAngleDeg, goal)
	sawInward := false
	for _, r := range probe.Regions {
		if r.Kind == "cylinder" && r.Orientation == -1 {
			sawInward = true
		}
	}
	if !sawInward {
		t.Fatalf("inward open cylinder orientation not detected: %+v", probe)
	}
	inOut := tryPrimitiveRoute(inward, BuildOptions{Target: 400, Tolerance: .5, SourceCollapseError: .045, SourcePrimitiveRoute: true})
	if !inOut.Applied {
		t.Fatalf("inward open strip did not route: %s", inOut.Report.FallbackReason)
	}
	signed := func(m Mesh) float64 {
		sum := 0.
		for i := 0; i < len(m.Index); i += 3 {
			a := Vec(m.Position[3*m.Index[i] : 3*m.Index[i]+3])
			b := Vec(m.Position[3*m.Index[i+1] : 3*m.Index[i+1]+3])
			c := Vec(m.Position[3*m.Index[i+2] : 3*m.Index[i+2]+3])
			sum += dot(a, cross(b, c)) / 6
		}
		return sum
	}
	if math.Signbit(signed(inward)) != math.Signbit(signed(inOut.Mesh)) {
		t.Fatalf("inward orientation not preserved: source=%g replay=%g", signed(inward), signed(inOut.Mesh))
	}
}

func TestProductionPrimitiveRouteLeavesFeatureGraphOutputIdenticalOnMixed(t *testing.T) {
	m := filletFixture("chamfer", 120, 16, 20, 2, 30, true)
	base := BuildOptions{SourceDetail: true, SourceHeapSimplify: true, SourceOptimalQEM: true,
		SourceFeatureGraph: true, Target: 1800, RelativeTolerance: .00277, DetailSamples: 4000}
	a, err := Build(primitiveScanOf(m), base)
	if err != nil {
		t.Fatal(err)
	}
	withPrimitive := base
	withPrimitive.SourcePrimitiveRoute = true
	b, err := Build(primitiveScanOf(m), withPrimitive)
	if err != nil {
		t.Fatal(err)
	}
	if string(a.STL) != string(b.STL) {
		t.Fatal("adding the primitive switch changed mixed feature-graph output")
	}
	pr := b.Report.SourcePrimitiveRoute
	if pr == nil || pr.Probe == nil {
		t.Fatalf("primitive report missing with the feature graph enabled: %+v", pr)
	}
	if pr.Applied {
		t.Fatalf("chamfer/shoulder control was routed as an isolated primitive: %+v", pr)
	}
}

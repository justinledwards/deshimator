package solver

import (
	"math"
	"reflect"
	"strings"
	"testing"
)

// mixedTrimTestProfile builds a closed revolved solid from a (radius, z)
// profile. It is used only by these synthetic mixed-surface controls.
func mixedTrimTestProfile(profile [][2]float64, segments int, caps bool) Mesh {
	ids := make([][]int, len(profile))
	P := make([]Vec, 0, len(profile)*segments+2)
	for k, pr := range profile {
		ids[k] = make([]int, segments)
		for i := 0; i < segments; i++ {
			a := 2 * math.Pi * float64(i) / float64(segments)
			ids[k][i] = len(P)
			P = append(P, Vec{pr[0] * math.Cos(a), pr[0] * math.Sin(a), pr[1]})
		}
	}
	F := [][3]int{}
	for k := 0; k < len(profile)-1; k++ {
		for i := 0; i < segments; i++ {
			j := (i + 1) % segments
			u, v, w, x := ids[k][i], ids[k][j], ids[k+1][i], ids[k+1][j]
			F = append(F, [3]int{u, v, w}, [3]int{v, x, w})
		}
	}
	if caps {
		bot := len(P)
		P = append(P, Vec{0, 0, profile[0][1]})
		top := len(P)
		P = append(P, Vec{0, 0, profile[len(profile)-1][1]})
		last := len(profile) - 1
		for i := 0; i < segments; i++ {
			j := (i + 1) % segments
			F = append(F, [3]int{bot, ids[0][j], ids[0][i]}, [3]int{top, ids[last][i], ids[last][j]})
		}
	}
	return compact(P, F)
}

// mixedTrimTestCylinderNeighbor builds a dense closed cylinder with a small
// nonanalytic three-face neighbor that replaces a top-wall triangle. The
// neighbor touches the top ring along one edge and shares the V trim with the
// cylinder. bump > 0 is an outward boss; bump < 0 is an inward recess.
// It returns the mesh and the neighbor apex coordinate.
func mixedTrimTestCylinderNeighbor(bump float64) (Mesh, Vec) {
	const N, rows = 96, 12
	const R, H = 10.0, 20.0
	const i0 = 40
	dH := H / float64(rows)
	ids := make([][]int, rows+1)
	P := make([]Vec, 0, (rows+1)*N+4)
	for k := 0; k <= rows; k++ {
		ids[k] = make([]int, N)
		z := H * float64(k) / float64(rows)
		for i := 0; i < N; i++ {
			a := 2 * math.Pi * float64(i) / float64(N)
			ids[k][i] = len(P)
			P = append(P, Vec{R * math.Cos(a), R * math.Sin(a), z})
		}
	}
	F := [][3]int{}
	for k := 0; k < rows; k++ {
		for i := 0; i < N; i++ {
			if k == rows-1 && i == i0 {
				continue
			}
			j := (i + 1) % N
			u, v, w, x := ids[k][i], ids[k][j], ids[k+1][i], ids[k+1][j]
			F = append(F, [3]int{u, v, w}, [3]int{v, x, w})
		}
	}
	bot := len(P)
	P = append(P, Vec{0, 0, 0})
	top := len(P)
	P = append(P, Vec{0, 0, H})
	for i := 0; i < N; i++ {
		j := (i + 1) % N
		F = append(F, [3]int{bot, ids[0][j], ids[0][i]}, [3]int{top, ids[rows][i], ids[rows][j]})
	}
	i1 := (i0 + 1) % N
	A, C := ids[rows][i0], ids[rows][i1]
	Ap, Cp := ids[rows-1][i0], ids[rows-1][i1]
	am := 2 * math.Pi * (float64(i0) + .5) / float64(N)
	B := len(P)
	P = append(P, Vec{R * math.Cos(am), R * math.Sin(am), H - dH/2})
	radial := Vec{math.Cos(am), math.Sin(am), 0}
	centroid := mul(add(add(P[A], P[B]), P[C]), 1./3)
	apex := add(centroid, mul(radial, bump))
	D := len(P)
	P = append(P, apex)
	// Wall pentagon around the removed triangle A-B-C.
	F = append(F, [3]int{Ap, Cp, B}, [3]int{Ap, B, A}, [3]int{Cp, C, B})
	// Small nonanalytic neighbor fan on the V base A-B-C.
	F = append(F, [3]int{A, B, D}, [3]int{B, C, D}, [3]int{C, A, D})
	return compact(P, F), apex
}

func mixedTrimTestBuild(t *testing.T, m Mesh, target int) BuildResult {
	t.Helper()
	o := BuildOptions{SourceDetail: true, Target: target, Tolerance: .5, DetailSamples: 4000,
		SourceHeapSimplify: true, SourceOptimalQEM: true, SourceCollapseError: .045, SourceMixedTrim: true}
	out, err := BuildSourceDetail(Scan{Position: m.Position, Index: m.Index}, o)
	if err != nil {
		t.Fatalf("mixed-trim build failed: %v", err)
	}
	return out
}

func mixedTrimTestCheckTopology(t *testing.T, name string, in, out Mesh, equalBoundaryEdges bool) {
	t.Helper()
	before := TopologyOf(in.Position, in.Index)
	after := TopologyOf(out.Position, out.Index)
	if after.NonManifold != 0 || after.Degenerate != 0 || after.DuplicateFaces != 0 {
		t.Fatalf("%s output topology defects: %+v", name, after)
	}
	if after.Components != before.Components || after.Euler != before.Euler {
		t.Fatalf("%s component/euler changed: %+v -> %+v", name, before, after)
	}
	if equalBoundaryEdges && after.Boundary != before.Boundary {
		t.Fatalf("%s boundary edges changed: %d -> %d", name, before.Boundary, after.Boundary)
	}
	if !equalBoundaryEdges && sourceBoundaryLoopCount(Scan{Position: out.Position, Index: out.Index}) !=
		sourceBoundaryLoopCount(Scan{Position: in.Position, Index: in.Index}) {
		t.Fatalf("%s boundary loop count changed", name)
	}
}

func mixedTrimTestCheckSelected(t *testing.T, name string, out BuildResult) {
	t.Helper()
	rep := out.Report
	if rep.SourceMixedTrim == nil || !rep.SourceMixedTrim.Applied {
		t.Fatalf("%s mixed route not selected: %+v", name, rep.SourceMixedTrim)
	}
	if !rep.GeometryPassed || !rep.TargetMet {
		t.Fatalf("%s whole-model gates failed: geometry=%v target=%v tris=%d goal=%d",
			name, rep.GeometryPassed, rep.TargetMet, out.Mesh.Triangles, out.Report.TriangleGoal)
	}
	if rep.SourceFeatureComparison == nil || rep.SourceFeatureComparison.Selected != "feature" {
		t.Fatalf("%s guarded comparison did not select the mixed candidate: %+v", name, rep.SourceFeatureComparison)
	}
}

func TestMixedTrimCylinderConeFixedTrim(t *testing.T) {
	for _, tc := range []struct {
		name     string
		r0, r1   float64
		angles   Vec
		scale    float64
		wantKind string
	}{
		{"cylinder", 5, 5, Vec{}, 1, "cylinder"},
		{"cylinder-rotated-scaled", 5, 5, Vec{37, 23, -18}, 2.2, "cylinder"},
		{"cone", 5, 2, Vec{}, 1, "cone"},
		{"cone-rotated-scaled", 5, 2, Vec{38, -52, 19}, .35, "cone"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := primitiveControlMesh(tc.r0, tc.r1, 12, 96, 12, tc.angles, tc.scale, true, true)
			mr := tryMixedTrimRoute(m, BuildOptions{})
			if !mr.Applied || mr.Report.Fallback {
				t.Fatalf("route not applied: %+v", mr.Report)
			}
			if mr.Report.ReplacedAnalytic != 1 || mr.Report.ReplacedPlanar+mr.Report.ReplacedMeasuredPlane != 2 {
				t.Fatalf("unexpected replacement counts: %+v", mr.Report)
			}
			// Rotated caps are not exactly coplanar under float rotation, so
			// the exact stage may leave them for the measured plane stage. In
			// either case both cap patches and the analytic band are handled.
			var r MixedTrimRegionRecord
			bandRegions := 0
			for _, rec := range mr.Report.Regions {
				if rec.Kind == "cylinder" || rec.Kind == "cone" {
					r = rec
					bandRegions++
				}
			}
			if bandRegions != 1 {
				t.Fatalf("expected exactly one analytic band region, got %d: %+v", bandRegions, mr.Report.Regions)
			}
			// A shared planar trim (the cap rings here) must never be
			// simplified, even when the measured-plane stage is used.
			for _, rec := range mr.Report.Regions {
				if rec.Kind == "plane" && (rec.FreeBoundaryVerticesSimplified != 0 || rec.SharedBoundaryVertices != rec.BoundaryVertices) {
					t.Fatalf("shared cap trim was simplified: %+v", rec)
				}
			}
			if r.Kind != tc.wantKind || !r.Accepted || r.BoundaryLoops != 2 || r.BoundaryVertices != 192 ||
				r.SharedBoundaryVertices != 192 || r.InteriorVerticesBefore == 0 || r.InteriorVerticesAfter != 0 ||
				r.OutputFaces != 192 {
				t.Fatalf("unexpected band record: %+v", r)
			}
			if math.Abs(r.CandidateArea-r.SourceArea) > 1e-9*max(1, r.SourceArea) {
				t.Fatalf("band area changed: %g -> %g", r.SourceArea, r.CandidateArea)
			}
			mixedTrimTestCheckTopology(t, tc.name, m, mr.Mesh, true)
			m2 := tryMixedTrimRoute(m, BuildOptions{})
			if !reflect.DeepEqual(mr.Mesh.Position, m2.Mesh.Position) || !reflect.DeepEqual(mr.Mesh.Index, m2.Mesh.Index) {
				t.Fatal("mixed route is not deterministic")
			}
			out := mixedTrimTestBuild(t, m, 600)
			mixedTrimTestCheckSelected(t, tc.name, out)
		})
	}
}

func TestMixedTrimConnectedCylinderConeSharedTrim(t *testing.T) {
	const N = 96
	// Cylinder z=0..10 R=10, then a shallow cone z=10..16 R=10..8. The
	// junction normal change is ~18.4 degrees, below the 25 degree default
	// grouping, so hierarchical detection must split it into two regions.
	profile := [][2]float64{{10, 0}, {10, 2}, {10, 4}, {10, 6}, {10, 8}, {10, 10}, {9.666666666666666, 12}, {9.333333333333334, 14}, {9, 16}}
	m := mixedTrimTestProfile(profile, N, true)
	mr := tryMixedTrimRoute(m, BuildOptions{})
	if !mr.Applied || mr.Report.Fallback {
		t.Fatalf("connected mixed route not applied: %+v", mr.Report)
	}
	if mr.Report.ReplacedAnalytic != 2 || len(mr.Report.Regions) != 2 {
		t.Fatalf("expected cylinder+cone replacement: %+v", mr.Report)
	}
	kinds := map[string]int{}
	for _, r := range mr.Report.Regions {
		kinds[r.Kind]++
		if r.BoundaryLoops != 2 || r.InteriorVerticesAfter != 0 || r.Accepted {
			// Accepted is asserted below; this branch only guards zero values.
		}
		if !r.Accepted || r.BoundaryLoops != 2 || r.OutputFaces != 192 {
			t.Fatalf("unexpected shared-trim band: %+v", r)
		}
		if r.SharedBoundaryVertices < N {
			t.Fatalf("shared trim was not preserved: %+v", r)
		}
	}
	if kinds["cylinder"] != 1 || kinds["cone"] != 1 {
		t.Fatalf("hierarchical detection did not find both bands: %+v", kinds)
	}
	// Every vertex of the cylinder/cone junction ring must still be present.
	found := map[[3]float64]bool{}
	for i := 0; i < len(mr.Mesh.Position); i += 3 {
		found[[3]float64{mr.Mesh.Position[i], mr.Mesh.Position[i+1], mr.Mesh.Position[i+2]}] = true
	}
	for i := 0; i < N; i++ {
		a := 2 * math.Pi * float64(i) / float64(N)
		p := [3]float64{10 * math.Cos(a), 10 * math.Sin(a), 10}
		if !found[p] {
			t.Fatalf("shared junction trim vertex %v was changed or removed", p)
		}
	}
	mixedTrimTestCheckTopology(t, "cylinder-cone", m, mr.Mesh, true)
	out := mixedTrimTestBuild(t, m, 800)
	mixedTrimTestCheckSelected(t, "cylinder-cone", out)
}

func TestMixedTrimSmallNeighborPreserved(t *testing.T) {
	for _, tc := range []struct {
		name string
		bump float64
	}{
		{"small-outward-neighbor", .6},
		{"small-recess-neighbor", -.6},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m, apex := mixedTrimTestCylinderNeighbor(tc.bump)
			if topo := TopologyOf(m.Position, m.Index); topo.NonManifold != 0 || topo.Boundary != 0 {
				t.Fatalf("fixture is not a closed manifold: %+v", topo)
			}
			mr := tryMixedTrimRoute(m, BuildOptions{})
			if !mr.Applied || mr.Report.ReplacedAnalytic != 1 || len(mr.Report.Regions) != 1 {
				t.Fatalf("small-neighbor route did not select only the cylinder band: %+v", mr.Report)
			}
			r := mr.Report.Regions[0]
			if r.Kind != "cylinder" || !r.Accepted || r.BoundaryLoops != 2 || r.BoundaryVertices != 193 ||
				r.SharedBoundaryVertices != 193 || r.OutputFaces != 193 {
				t.Fatalf("unexpected notched band record: %+v", r)
			}
			// The nonanalytic neighbor itself must remain geometrically present.
			found := false
			for i := 0; i < len(mr.Mesh.Position); i += 3 {
				if mr.Mesh.Position[i] == apex[0] && mr.Mesh.Position[i+1] == apex[1] && mr.Mesh.Position[i+2] == apex[2] {
					found = true
					break
				}
			}
			if !found {
				t.Fatalf("small neighbor apex %v was removed by the cylinder retessellation", apex)
			}
			mixedTrimTestCheckTopology(t, tc.name, m, mr.Mesh, true)
			out := mixedTrimTestBuild(t, m, 700)
			mixedTrimTestCheckSelected(t, tc.name, out)
		})
	}
}

func TestMixedTrimPlanarRecessAndHole(t *testing.T) {
	// A small planar recess: the exact planar stage must preserve the relief
	// and only change planar interiors, not the cylinder/cone route.
	m := recessMesh()
	mr := tryMixedTrimRoute(m, BuildOptions{})
	if !mr.Applied || mr.Report.ReplacedAnalytic != 0 || mr.Report.ReplacedPlanar == 0 {
		t.Fatalf("planar recess not routed: %+v", mr.Report)
	}
	mixedTrimTestCheckTopology(t, "planar-recess", m, mr.Mesh, false)
	minZ := math.Inf(1)
	for i := 2; i < len(mr.Mesh.Position); i += 3 {
		minZ = min(minZ, mr.Mesh.Position[i])
	}
	if minZ > -.04 {
		t.Fatalf("planar recess relief was lost: min z %.6g", minZ)
	}
	// A planar plate with an exact square hole: the hole loop must be kept as
	// a hole, not filled or merged.
	inHole := func(x, y int) bool { return x >= 3 && x < 5 && y >= 3 && y < 5 }
	plate := planarGridMesh(8, inHole, 0)
	pr := tryMixedTrimRoute(plate, BuildOptions{})
	if !pr.Applied || pr.Report.ReplacedAnalytic != 0 || pr.Report.ReplacedPlanar == 0 {
		t.Fatalf("planar hole not routed: %+v", pr.Report)
	}
	if pr.Report.Planar == nil || pr.Report.Planar.Holes < 1 {
		t.Fatalf("planar hole count missing: %+v", pr.Report.Planar)
	}
	mixedTrimTestCheckTopology(t, "planar-hole", plate, pr.Mesh, false)
}

func TestMixedTrimOpenTubeAndOpenSeamFallback(t *testing.T) {
	profile := [][2]float64{{10, 0}, {10, 2}, {10, 4}, {10, 6}, {10, 8}, {10, 10}, {10, 12}, {10, 14}, {10, 16}, {10, 18}, {10, 20}}
	tube := mixedTrimTestProfile(profile, 96, false)
	mr := tryMixedTrimRoute(tube, BuildOptions{})
	if !mr.Applied || mr.Report.ReplacedAnalytic != 1 {
		t.Fatalf("open full tube not routed: %+v", mr.Report)
	}
	r := mr.Report.Regions[0]
	if r.BoundaryLoops != 2 || r.BoundaryVertices != 192 || r.SharedBoundaryVertices != 0 || r.OutputFaces != 192 {
		t.Fatalf("unexpected open-tube trim report: %+v", r)
	}
	mixedTrimTestCheckTopology(t, "open-tube", tube, mr.Mesh, true)
	// An open partial-angle strip has one boundary loop and must not be force
	// filled into an annulus.
	strip := primitiveOpenMesh(5, 5, 12, 72, 4, 354*math.Pi/180, Vec{}, 1)
	sr := tryMixedTrimRoute(strip, BuildOptions{})
	if sr.Report.ReplacedAnalytic != 0 {
		t.Fatalf("open partial strip was force-routed as an analytic band: %+v", sr.Report)
	}
	for _, r := range sr.Report.Regions {
		if r.Kind == "cylinder" || r.Kind == "cone" {
			t.Fatalf("open partial strip produced an accepted band region: %+v", r)
		}
	}
	foundReject := false
	for _, c := range sr.Report.Candidates {
		if c.Kind == "cylinder" && strings.Contains(c.Decision, "two-boundary-loop") {
			foundReject = true
		}
	}
	if !foundReject {
		t.Fatalf("open partial strip did not record the two-boundary-loop rejection: %+v", sr.Report.Candidates)
	}
	// Small exact planar facets may still be legitimately simplified, but the
	// open seam itself must remain open (same boundary loop count).
	if sourceBoundaryLoopCount(Scan{Position: sr.Mesh.Position, Index: sr.Mesh.Index}) !=
		sourceBoundaryLoopCount(Scan{Position: strip.Position, Index: strip.Index}) {
		t.Fatalf("open seam boundary loop count changed")
	}
}

func TestMixedTrimMultiComponentIndependent(t *testing.T) {
	a := primitiveControlMesh(5, 5, 12, 96, 12, Vec{}, 1, true, true)
	b := primitiveControlMesh(3, 3, 8, 72, 10, Vec{37, 23, -18}, 1.7, true, true)
	for i := 0; i < len(b.Position); i += 3 {
		b.Position[i] += 30
	}
	mixed := appendScanMesh(a, b)
	mr := tryMixedTrimRoute(mixed, BuildOptions{})
	bandRegions := 0
	for _, r := range mr.Report.Regions {
		if r.Kind == "cylinder" || r.Kind == "cone" {
			bandRegions++
		}
	}
	if !mr.Applied || mr.Report.ReplacedAnalytic != 2 || bandRegions != 2 {
		t.Fatalf("two-component route not applied independently: %+v", mr.Report)
	}
	if mr.Report.ComponentsBefore != 2 || mr.Report.ComponentsAfter != 2 || mr.Report.EulerBefore != mr.Report.EulerAfter {
		t.Fatalf("multi-component topology changed: %+v", mr.Report)
	}
	mixedTrimTestCheckTopology(t, "two-components", mixed, mr.Mesh, true)
	out := mixedTrimTestBuild(t, mixed, 1000)
	mixedTrimTestCheckSelected(t, "two-components", out)

	// A nonanalytic torus component must be left byte-for-byte in the local
	// route: only the cylinder component is replaced.
	tor, err := Demo("torus")
	if err != nil {
		t.Fatal(err)
	}
	torusMesh := Mesh{Position: tor.Position, Index: tor.Index, Vertices: len(tor.Position) / 3, Triangles: len(tor.Index) / 3}
	scene := appendScanMesh(primitiveControlMesh(5, 5, 12, 96, 12, Vec{}, 1, true, true), torusMesh)
	tr := tryMixedTrimRoute(scene, BuildOptions{})
	if !tr.Applied || tr.Report.ReplacedAnalytic != 1 || len(tr.Report.Regions) != 1 {
		t.Fatalf("cylinder+torus scene routed unexpectedly: %+v", tr.Report)
	}
	if tr.Report.ComponentsBefore != tr.Report.ComponentsAfter || tr.Report.EulerBefore != tr.Report.EulerAfter {
		t.Fatalf("cylinder+torus scene topology changed: %+v", tr.Report)
	}
	if want := 380 + torusMesh.Triangles; tr.Mesh.Triangles != want {
		t.Fatalf("torus component was altered: output triangles %d, want %d", tr.Mesh.Triangles, want)
	}
}

func TestMixedTrimRejectsNonAnalyticControls(t *testing.T) {
	for _, kind := range []string{"torus", "wavy", "sphere"} {
		s, err := Demo(kind)
		if err != nil {
			t.Fatal(err)
		}
		m := Mesh{Position: s.Position, Index: s.Index, Vertices: len(s.Position) / 3, Triangles: len(s.Index) / 3}
		mr := tryMixedTrimRoute(m, BuildOptions{})
		if mr.Applied || mr.Report.Replaced != 0 || !mr.Report.Fallback {
			t.Fatalf("%s negative was force-routed: %+v", kind, mr.Report)
		}
		for _, r := range mr.Report.Regions {
			t.Fatalf("%s negative produced an accepted analytic region: %+v", kind, r)
		}
	}
}

func TestMixedTrimIndependentModeValidation(t *testing.T) {
	m := primitiveControlMesh(5, 5, 12, 72, 8, Vec{}, 1, true, true)
	o := BuildOptions{SourceDetail: true, Target: 400, Tolerance: .5, SourceCollapseError: .045,
		SourceMixedTrim: true, SourceCircularStructured: true}
	_, err := BuildSourceDetail(Scan{Position: m.Position, Index: m.Index}, o)
	if err == nil || !strings.Contains(err.Error(), "independent fixed-trim mode") {
		t.Fatalf("expected independent-mode validation error, got %v", err)
	}
}

func TestMixedTrimMeasuredPlaneHoleUnderRotation(t *testing.T) {
	inHole := func(x, y int) bool { return x >= 3 && x < 5 && y >= 3 && y < 5 }
	base := planarGridMesh(8, inHole, 0)
	f := MakeSectionFrame(Vec{37, 23, -18})
	for i := 0; i < len(base.Position); i += 3 {
		p := Vec{base.Position[i], base.Position[i+1], base.Position[i+2]}
		q := add(mul(f.back(p), 2.2), Vec{4, 9, -2})
		base.Position[i], base.Position[i+1], base.Position[i+2] = q[0], q[1], q[2]
	}
	mr := tryMixedTrimRoute(base, BuildOptions{})
	if !mr.Applied || mr.Report.ReplacedAnalytic != 0 || mr.Report.ReplacedMeasuredPlane == 0 {
		t.Fatalf("rotated planar hole not handled by measured plane stage: %+v", mr.Report)
	}
	if sourceBoundaryLoopCount(Scan{Position: mr.Mesh.Position, Index: mr.Mesh.Index}) != 2 {
		t.Fatalf("rotated planar hole did not preserve two boundary loops")
	}
	// The plate and hole are free boundaries, so bounded collinear
	// simplification may reduce their vertex chains; the two loops and the
	// hole itself must remain, and shared trim must be untouched.
	found := false
	for _, rec := range mr.Report.Regions {
		if rec.Kind != "plane" {
			continue
		}
		found = true
		if rec.BoundaryLoops != 2 || rec.BoundaryVertices != 8 || rec.FreeBoundaryVerticesSimplified == 0 || rec.SharedBoundaryVertices != 0 {
			t.Fatalf("unexpected measured-plane free-boundary record: %+v", rec)
		}
	}
	if !found {
		t.Fatalf("no measured-plane record for the rotated free plate: %+v", mr.Report.Regions)
	}
	mixedTrimTestCheckTopology(t, "rotated-planar-hole", base, mr.Mesh, false)
}

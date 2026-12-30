package solver

import (
	"encoding/json"
	"math"
	"reflect"
	"testing"
)

func testSourceBox(lo, hi Vec, reverse bool) Scan {
	x0, y0, z0 := lo[0], lo[1], lo[2]
	x1, y1, z1 := hi[0], hi[1], hi[2]
	p := []float64{
		x0, y0, z0, x1, y0, z0, x1, y1, z0, x0, y1, z0,
		x0, y0, z1, x1, y0, z1, x1, y1, z1, x0, y1, z1,
	}
	f := [][3]int{
		{0, 3, 2}, {0, 2, 1}, {4, 5, 6}, {4, 6, 7},
		{0, 1, 5}, {0, 5, 4}, {3, 7, 6}, {3, 6, 2},
		{0, 4, 7}, {0, 7, 3}, {1, 2, 6}, {1, 6, 5},
	}
	idx := make([]int, 0, 36)
	for _, t := range f {
		if reverse {
			idx = append(idx, t[0], t[2], t[1])
		} else {
			idx = append(idx, t[0], t[1], t[2])
		}
	}
	return Scan{Position: p, Index: idx}
}

func testSourceTetra(verts [4]Vec) Scan {
	comb := [][3]int{{0, 1, 2}, {0, 1, 3}, {0, 2, 3}, {1, 2, 3}}
	interior := mul(add(add(verts[0], verts[1]), add(verts[2], verts[3])), .25)
	p := make([]float64, 0, 12)
	for _, v := range verts {
		p = append(p, v[:]...)
	}
	idx := make([]int, 0, 12)
	for _, f := range comb {
		a, b, c := f[0], f[1], f[2]
		n := cross(sub(verts[b], verts[a]), sub(verts[c], verts[a]))
		fc := mul(add(add(verts[a], verts[b]), verts[c]), 1.0/3.0)
		if dot(n, sub(fc, interior)) < 0 {
			b, c = c, b
		}
		idx = append(idx, a, b, c)
	}
	return Scan{Position: p, Index: idx}
}

func testSourceOcta(center Vec, r float64) Scan {
	verts := []Vec{
		{center[0] + r, center[1], center[2]},
		{center[0] - r, center[1], center[2]},
		{center[0], center[1] + r, center[2]},
		{center[0], center[1] - r, center[2]},
		{center[0], center[1], center[2] + r},
		{center[0], center[1], center[2] - r},
	}
	p := make([]float64, 0, 18)
	for _, v := range verts {
		p = append(p, v[:]...)
	}
	idx := []int{}
	for _, sx := range []int{0, 1} {
		for _, sy := range []int{2, 3} {
			for _, sz := range []int{4, 5} {
				a, b, c := sx, sy, sz
				n := cross(sub(verts[b], verts[a]), sub(verts[c], verts[a]))
				fc := mul(add(add(verts[a], verts[b]), verts[c]), 1.0/3.0)
				if dot(n, sub(fc, center)) < 0 {
					b, c = c, b
				}
				idx = append(idx, a, b, c)
			}
		}
	}
	return Scan{Position: p, Index: idx}
}

func testAppendScan(a, b Scan) Scan {
	out := Scan{Position: append([]float64(nil), a.Position...), Index: append([]int(nil), a.Index...)}
	off := len(a.Position) / 3
	out.Position = append(out.Position, b.Position...)
	for _, i := range b.Index {
		out.Index = append(out.Index, i+off)
	}
	return out
}

func TestSourceDiagnoseConnectivityAndLocalization(t *testing.T) {
	// Bowtie: vertex-connected, not edge-connected.
	bow := testAppendScan(
		testSourceTetra([4]Vec{{0, 0, 0}, {-2, 0, 0}, {0, -2, 0}, {0, 0, -2}}),
		testSourceTetra([4]Vec{{0, 0, 0}, {2, 0, 0}, {0, 2, 0}, {0, 0, 2}}),
	)
	d, err := DiagnoseSourceTopology(bow)
	if err != nil {
		t.Fatal(err)
	}
	if d.Connectivity.VertexConnectedComponents != 1 || d.Connectivity.EdgeConnectedComponents != 2 ||
		d.Connectivity.OrientedManifoldIslands != 2 || d.Connectivity.VertexEdgeMismatchComponents != 1 {
		t.Fatalf("bowtie connectivity = %+v", d.Connectivity)
	}
	fan := sourceFindFinding(t, d, SourceCodePinchedFan)
	if fan.Count != 1 || fan.Supported || len(fan.Samples) != 1 || fan.Samples[0].Vertex != 0 {
		t.Fatalf("bowtie pinched fan = %+v", fan)
	}

	// One flipped face: edge-connected but split into two oriented islands.
	cube := testSourceBox(Vec{0, 0, 0}, Vec{10, 10, 10}, false)
	flipped := cube
	flipped.Index = append([]int(nil), cube.Index...)
	flipped.Index[1], flipped.Index[2] = flipped.Index[2], flipped.Index[1]
	df, err := DiagnoseSourceTopology(flipped)
	if err != nil {
		t.Fatal(err)
	}
	if df.Connectivity.VertexConnectedComponents != 1 || df.Connectivity.EdgeConnectedComponents != 1 ||
		df.Connectivity.OrientedManifoldIslands != 2 || df.Connectivity.EdgeOrientedMismatchComponents != 1 {
		t.Fatalf("flipped connectivity = %+v", df.Connectivity)
	}
	wind := sourceFindFinding(t, df, SourceCodeWindingInconsistency)
	if wind.Count != 3 || wind.Supported || len(wind.Samples) != 3 {
		t.Fatalf("winding finding = %+v", wind)
	}
	if df.Topology.Edges != 18 || df.Topology.NonManifold != 0 {
		t.Fatalf("flipped topology = %+v", df.Topology)
	}

	// Duplicate / reversed duplicate / degenerate / T-junction localization.
	dup := testAppendScan(cube, Scan{Position: cube.Position, Index: []int{cube.Index[0], cube.Index[1], cube.Index[2]}})
	dd, _ := DiagnoseSourceTopology(dup)
	if f := sourceFindFinding(t, dd, SourceCodeDuplicateFace); f.Count != 1 || len(f.Samples) != 1 || f.Samples[0].Face != 12 {
		t.Fatalf("duplicate finding = %+v", f)
	}
	if _, ok := sourceFindCode(dd, SourceCodeReversedDuplicateFace); ok {
		t.Fatal("same-orientation duplicate mislabeled reversed")
	}
	rev := testAppendScan(cube, Scan{Position: cube.Position, Index: []int{cube.Index[0], cube.Index[2], cube.Index[1]}})
	dr, _ := DiagnoseSourceTopology(rev)
	if f := sourceFindFinding(t, dr, SourceCodeReversedDuplicateFace); f.Count != 1 || f.Samples[0].Face != 12 {
		t.Fatalf("reversed duplicate finding = %+v", f)
	}
	deg := testAppendScan(cube, Scan{Position: []float64{2, 2, 2, 4, 2, 2, 3, 2, 2}, Index: []int{0, 1, 2}})
	ddg, _ := DiagnoseSourceTopology(deg)
	if f := sourceFindFinding(t, ddg, SourceCodeDegenerateFace); f.Count != 1 {
		t.Fatalf("degenerate finding = %+v", f)
	}
	if _, ok := sourceFindCode(ddg, SourceCodeExactTJunction); ok {
		t.Fatal("isolated collinear face mislabeled T-junction")
	}

	A, B, C, D, M := Vec{0, 0, 0}, Vec{10, 0, 0}, Vec{0, 10, 0}, Vec{0, 0, 10}, Vec{5, 0, 0}
	tj := Scan{Position: []float64{
		A[0], A[1], A[2], B[0], B[1], B[2], C[0], C[1], C[2], D[0], D[1], D[2], M[0], M[1], M[2],
	}, Index: []int{0, 2, 1, 0, 4, 3, 4, 1, 3, 1, 2, 3, 2, 0, 3, 0, 1, 4}}
	dtj, _ := DiagnoseSourceTopology(tj)
	if f := sourceFindFinding(t, dtj, SourceCodeExactTJunction); f.Count != 1 || len(f.Samples) != 1 || f.Samples[0].Face != 5 {
		t.Fatalf("tj finding = %+v", f)
	}

	// Non-manifold edge with 3 incident faces, samples bounded/sorted and
	// deterministic across repeated runs.
	nm := testAppendScan(
		testSourceTetra([4]Vec{{0, 0, 0}, {4, 0, 0}, {0, 4, 0}, {0, 0, 4}}),
		Scan{Position: []float64{2, -2, 2}, Index: nil},
	)
	nm = Scan{Position: nm.Position, Index: append(nm.Index, 0, 1, 4)}
	dnm, err := DiagnoseSourceTopology(nm)
	if err != nil {
		t.Fatal(err)
	}
	nmf := sourceFindFinding(t, dnm, SourceCodeNonManifoldEdge)
	if nmf.Count != 1 || nmf.Supported || len(nmf.Samples) != 1 ||
		nmf.Samples[0].ID != "edge:0:1" || !reflect.DeepEqual(nmf.Samples[0].Edge, [2]int{0, 1}) {
		t.Fatalf("non-manifold finding = %+v", nmf)
	}
	if ob := sourceFindFinding(t, dnm, SourceCodeOpenBoundaryDefect); ob.Count != 2 || ob.Supported {
		t.Fatalf("open boundary finding = %+v", ob)
	}
	// Determinism and bounded sorting with many findings.
	many := testAppendScan(cube, Scan{Position: cube.Position, Index: nil})
	for i := 0; i < 20; i++ {
		f := cube.Index[0:3]
		many.Index = append(many.Index, f...)
	}
	dm1, _ := DiagnoseSourceTopology(many)
	dm2, _ := DiagnoseSourceTopology(many)
	b1, _ := json.Marshal(dm1)
	b2, _ := json.Marshal(dm2)
	if string(b1) != string(b2) {
		t.Fatal("diagnosis JSON is not deterministic")
	}
	f := sourceFindFinding(t, dm1, SourceCodeDuplicateFace)
	if f.Count != 20 || len(f.Samples) != sourceFindingSampleLimit {
		t.Fatalf("bounded sample count = %d/%d", f.Count, len(f.Samples))
	}
	for i := 1; i < len(f.Samples); i++ {
		if sourceSampleLess(f.Samples[i], f.Samples[i-1]) {
			t.Fatalf("samples not sorted: %+v", f.Samples)
		}
	}
	for _, fs := range []struct {
		d SourceDiagnosis
	}{{dnm}, {dd}, {dr}, {ddg}, {dtj}, {d}, {df}} {
		for _, finding := range fs.d.Findings {
			if finding.Code == "" || finding.Count <= 0 || len(finding.Samples) == 0 {
				t.Fatalf("finding missing code/count/sample: %+v", finding)
			}
			if len(finding.Samples) > sourceFindingSampleLimit {
				t.Fatalf("finding not bounded: %+v", finding)
			}
		}
	}
}

func sourceFindCode(d SourceDiagnosis, code string) (SourceFinding, bool) {
	for _, f := range d.Findings {
		if f.Code == code {
			return f, true
		}
	}
	return SourceFinding{}, false
}

func sourceFindFinding(t *testing.T, d SourceDiagnosis, code string) SourceFinding {
	t.Helper()
	f, ok := sourceFindCode(d, code)
	if !ok {
		t.Fatalf("missing finding %s in %+v", code, d.Findings)
	}
	return f
}

func sourceBoxPointCloudFixtureSoup(box Scan) Scan {
	// One fresh vertex ID per triangle corner, all at exact box positions.
	out := Scan{}
	for i := 0; i < len(box.Index); i += 3 {
		var f [3]int
		for j := 0; j < 3; j++ {
			v := box.Index[i+j]
			f[j] = len(out.Position) / 3
			out.Position = append(out.Position, box.Position[3*v:3*v+3]...)
		}
		out.Index = append(out.Index, f[0], f[1], f[2])
	}
	return out
}

func sourceMeshesEqual(a Mesh, b Mesh) bool {
	return reflect.DeepEqual(a.Position, b.Position) && reflect.DeepEqual(a.Index, b.Index)
}

func TestSourceRepairAdversarialTable(t *testing.T) {
	box := testSourceBox(Vec{0, 0, 0}, Vec{10, 10, 10}, false)
	boxtall := testSourceBox(Vec{0, 0, 0}, Vec{10, 20, 30}, false)
	tj := Scan{Position: []float64{0, 0, 0, 10, 0, 0, 0, 10, 0, 0, 0, 10, 5, 0, 0}, Index: []int{0, 2, 1, 0, 4, 3, 4, 1, 3, 1, 2, 3, 2, 0, 3, 0, 1, 4}}
	sheet := Scan{Position: []float64{0, 0, 0, 10, 0, 0, 10, 10, 0, 0, 10, 0}, Index: []int{0, 1, 2, 0, 2, 3}}
	bow := testAppendScan(
		testSourceTetra([4]Vec{{0, 0, 0}, {-2, 0, 0}, {0, -2, 0}, {0, 0, -2}}),
		testSourceTetra([4]Vec{{0, 0, 0}, {2, 0, 0}, {0, 2, 0}, {0, 0, 2}}),
	)
	nmTetra := testSourceTetra([4]Vec{{0, 0, 0}, {4, 0, 0}, {0, 4, 0}, {0, 0, 4}})
	nm := Scan{Position: append(append([]float64(nil), nmTetra.Position...), 2, -2, 2), Index: append(append([]int(nil), nmTetra.Index...), 0, 1, 4)}
	flipped := box
	flipped.Index = append([]int(nil), box.Index...)
	flipped.Index[1], flipped.Index[2] = flipped.Index[2], flipped.Index[1]
	touchCube := testSourceBox(Vec{0, 0, 0}, Vec{1, 1, 1}, false)
	touchTet := testSourceTetra([4]Vec{{1, 0.5, 0.5}, {2, 0.5, 0.5}, {1.8, 1.5, 0.5}, {1.8, 0.5, 1.5}})
	touch := testAppendScan(touchCube, touchTet)
	nested := testAppendScan(testSourceBox(Vec{0, 0, 0}, Vec{2, 2, 2}, false), testSourceBox(Vec{0.5, 0.5, 0.5}, Vec{1.5, 1.5, 1.5}, true))
	inter := testAppendScan(testSourceBox(Vec{0, 0, 0}, Vec{2, 2, 2}, false), testSourceBox(Vec{1, 0.5, 0.5}, Vec{3, 1.5, 1.5}, false))
	tiny := testAppendScan(box, testSourceTetra([4]Vec{{12, 0, 0}, {12.4, 0, 0}, {12, 0.4, 0}, {12, 0, 0.4}}))
	missing := box
	missing.Index = append([]int(nil), box.Index[3:]...)

	cases := []struct {
		name          string
		scan          Scan
		wantStatus    string
		wantOps       []string
		wantUnsup     []string
		wantPreserved []string
		wantTris      int
		unchanged     bool
		check         func(t *testing.T, r SourceRepairResult)
	}{
		{"clean_box", boxtall, "clean", nil, nil, nil, 12, true, nil},
		{"valid_closed_shell", testSourceOcta(Vec{0, 0, 0}, 10), "clean", nil, nil, nil, 8, true, nil},
		{"open_sheet", sheet, "clean", nil, nil, []string{SourceCodeOpenSheetPreserved}, 2, true, func(t *testing.T, r SourceRepairResult) {
			if r.Report.After.Topology.Boundary != 4 || r.Report.After.Topology.Triangles != 2 {
				t.Fatalf("open sheet changed/capped: %+v", r.Report.After.Topology)
			}
		}},
		{"clean_two_disjoint_boxes", testAppendScan(testSourceBox(Vec{0, 0, 0}, Vec{4, 4, 4}, false), testSourceBox(Vec{10, 0, 0}, Vec{14, 4, 4}, false)), "clean", nil, nil, nil, 24, true, func(t *testing.T, r SourceRepairResult) {
			if r.Report.After.Topology.Components != 2 {
				t.Fatalf("components lost: %+v", r.Report.After.Topology)
			}
		}},
		{"duplicate_face", testAppendScan(box, Scan{Position: box.Position, Index: box.Index[:3]}), "repaired", []string{"remove_duplicate_faces"}, nil, nil, 12, false, nil},
		{"reversed_duplicate", testAppendScan(box, Scan{Position: box.Position, Index: []int{box.Index[0], box.Index[2], box.Index[1]}}), "repaired", []string{"remove_reversed_duplicate_faces"}, nil, nil, 12, false, nil},
		{"degenerate_face", testAppendScan(box, Scan{Position: []float64{2, 2, 2, 4, 2, 2, 3, 2, 2}, Index: []int{0, 1, 2}}), "repaired", []string{"remove_degenerate_faces"}, nil, nil, 12, false, nil},
		{"exact_t_junction_seam", tj, "repaired", []string{"split_t_junction_edges"}, nil, nil, 6, false, func(t *testing.T, r SourceRepairResult) {
			if r.Report.After.Topology.Euler != 2 || r.Report.After.Topology.Boundary != 0 {
				t.Fatalf("T-junction not closed: %+v", r.Report.After.Topology)
			}
			if !r.Report.Verification.SignedVolume.Applicable || !r.Report.Verification.SignedVolume.Preserved {
				t.Fatalf("T-junction volume not preserved: %+v", r.Report.Verification.SignedVolume)
			}
		}},
		{"bowtie_pinched_vertex", bow, "partial", nil, []string{SourceCodePinchedFan}, nil, 8, true, nil},
		{"non_manifold_edge", nm, "partial", nil, []string{SourceCodeNonManifoldEdge, SourceCodePinchedFan, SourceCodeOpenBoundaryDefect}, nil, 5, true, nil},
		{"one_flipped_face_cube", flipped, "repaired", []string{"flip_faces_for_orientation_consistency"}, nil, nil, 12, false, func(t *testing.T, r SourceRepairResult) {
			if r.Report.After.Topology.Boundary != 0 || r.Report.After.Topology.NonManifold != 0 || r.Report.Verification.OutputWinding != 0 || r.Report.Verification.OutputFans != 0 {
				t.Fatalf("flipped cube not repaired: %+v %+v", r.Report.After.Topology, r.Report.Verification)
			}
			if r.Report.Verification.SignedVolume.OutputVolume <= 0 {
				t.Fatalf("flipped cube volume = %g", r.Report.Verification.SignedVolume.OutputVolume)
			}
		}},
		{"touching_shells", touch, "partial", nil, []string{SourceCodeShellTouching}, nil, 16, true, func(t *testing.T, r SourceRepairResult) {
			if len(r.Report.After.ShellPairs) != 1 || r.Report.After.ShellPairs[0].Relation != "touching" {
				t.Fatalf("touching relation = %+v", r.Report.After.ShellPairs)
			}
		}},
		{"nested_cavity_shell", nested, "clean", nil, nil, []string{SourceCodeNestedCavity}, 24, true, func(t *testing.T, r SourceRepairResult) {
			if len(r.Report.After.ShellPairs) != 1 || r.Report.After.ShellPairs[0].Relation != "nested_cavity" {
				t.Fatalf("nested relation = %+v", r.Report.After.ShellPairs)
			}
			if len(r.Report.After.Shells) != 2 || r.Report.After.Shells[1].SignedVolume >= 0 {
				t.Fatalf("cavity orientation/volume not preserved: %+v", r.Report.After.Shells)
			}
			if !r.Report.Verification.SignedVolume.Applicable || !r.Report.Verification.SignedVolume.Preserved {
				t.Fatalf("cavity signed volume not preserved: %+v", r.Report.Verification.SignedVolume)
			}
		}},
		{"intersecting_shells", inter, "partial", nil, []string{SourceCodeShellIntersecting}, nil, 24, true, func(t *testing.T, r SourceRepairResult) {
			if len(r.Report.After.ShellPairs) != 1 || r.Report.After.ShellPairs[0].Relation != "intersecting" || r.Report.After.ShellPairs[0].Crossings <= 0 {
				t.Fatalf("intersecting relation = %+v", r.Report.After.ShellPairs)
			}
		}},
		{"tiny_debris_island", tiny, "clean", nil, nil, []string{SourceCodeTinyComponentPreserved}, 16, true, func(t *testing.T, r SourceRepairResult) {
			if r.Report.After.Topology.Components != 2 {
				t.Fatalf("tiny island dropped: %+v", r.Report.After.Topology)
			}
		}},
		{"open_boundary_defect", missing, "partial", nil, []string{SourceCodeOpenBoundaryDefect}, nil, 11, true, func(t *testing.T, r SourceRepairResult) {
			if r.Report.After.Topology.Boundary != 3 {
				t.Fatalf("open boundary defect altered: %+v", r.Report.After.Topology)
			}
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			// STL loading welds exact duplicate positions; mirror that for the
			// programmatic fixture assemblies (except the explicit weld test).
			input, _ := canonicalizeSourceScan(tc.scan)
			r, err := RepairSourceTopologyWithOptions(input, SourceRepairOptions{NoReduce: true, DetailSamples: 256})
			if err != nil {
				t.Fatal(err)
			}
			rep := r.Report
			if rep.Mode != "source-repair" || !rep.SourceDerived || rep.SourceFree || rep.RecipeEmitted || rep.Reduced || !rep.NoReduce {
				t.Fatalf("labeling wrong: %+v", rep)
			}
			if rep.Status != tc.wantStatus {
				t.Fatalf("status=%s want %s unsupported=%v residual=%v", rep.Status, tc.wantStatus, rep.UnsupportedReasons, rep.Residual)
			}
			var gotOps []string
			for _, op := range rep.AppliedOperations {
				gotOps = append(gotOps, op.Operation)
			}
			if !reflect.DeepEqual(gotOps, tc.wantOps) {
				t.Fatalf("ops=%v want %v", gotOps, tc.wantOps)
			}
			if len(rep.UnsupportedReasons) != 0 || len(tc.wantUnsup) != 0 {
				if !reflect.DeepEqual(rep.UnsupportedReasons, tc.wantUnsup) {
					t.Fatalf("unsupported=%v want %v", rep.UnsupportedReasons, tc.wantUnsup)
				}
			}
			for _, code := range tc.wantPreserved {
				f, ok := sourceFindCode(rep.After, code)
				if !ok || !f.Supported {
					t.Fatalf("preserved finding %s missing/unsupported: %+v", code, rep.After.Findings)
				}
			}
			if r.Mesh.Triangles != tc.wantTris {
				t.Fatalf("output triangles=%d want %d", r.Mesh.Triangles, tc.wantTris)
			}
			v := rep.Verification
			if !v.BoundsExact || v.BoundsMaxDelta != 0 || !v.CoordinatesUnchanged {
				t.Fatalf("coordinates/bounds not exact: %+v", v)
			}
			if v.Errors.Applicable {
				for _, x := range []float64{v.Errors.ForwardP95, v.Errors.ReverseP95, v.Errors.HighCurvatureP95, v.Errors.WorstLocalP95, v.Errors.ForwardMax, v.Errors.ReverseMax, v.Errors.HighCurvatureMax, v.Errors.WorstLocalMax} {
					if x != 0 {
						t.Fatalf("topology-only error metric not zero: %+v", v.Errors)
					}
				}
			}
			if tc.unchanged {
				// Geometry (and for unchanged cases full index order) must be exact.
				if !reflect.DeepEqual(r.Mesh.Position, input.Position) || !reflect.DeepEqual(r.Mesh.Index, input.Index) {
					t.Fatalf("unchanged case geometry modified")
				}
			}
			if tc.wantStatus == "clean" || tc.wantStatus == "repaired" {
				if len(rep.UnsupportedReasons) != 0 {
					t.Fatalf("clean/repaired with unsupported reasons: %v", rep.UnsupportedReasons)
				}
			}
			if tc.check != nil {
				tc.check(t, r)
			}
			// JSON must marshal without NaN/Inf and preserve labels.
			raw, err := json.Marshal(rep)
			if err != nil {
				t.Fatalf("report JSON marshal: %v", err)
			}
			var decoded map[string]any
			if err = json.Unmarshal(raw, &decoded); err != nil {
				t.Fatal(err)
			}
			if decoded["mode"] != "source-repair" || decoded["sourceDerived"] != true || decoded["sourceFree"] != false {
				t.Fatalf("decoded labels wrong: %v %v %v", decoded["mode"], decoded["sourceDerived"], decoded["sourceFree"])
			}
			// Idempotence: repairing the repaired surface applies no further
			// operations and returns identical coordinates/indices.
			r2, err := RepairSourceTopologyWithOptions(Scan{Position: r.Mesh.Position, Index: r.Mesh.Index}, SourceRepairOptions{NoReduce: true, DetailSamples: 128})
			if err != nil {
				t.Fatal(err)
			}
			if len(r2.Report.AppliedOperations) != 0 {
				t.Fatalf("not idempotent: second ops=%+v", r2.Report.AppliedOperations)
			}
			if !sourceMeshesEqual(r.Mesh, r2.Mesh) {
				t.Fatalf("not idempotent geometry: tris %d vs %d", r.Mesh.Triangles, r2.Mesh.Triangles)
			}
			if r2.Report.Status == "repaired" {
				t.Fatalf("second run reported repaired without operations")
			}
		})
	}
}

func TestSourceRepairExactVertexWeldAndAmbiguousShells(t *testing.T) {
	box := testSourceBox(Vec{0, 0, 0}, Vec{10, 20, 30}, false)
	soup := sourceBoxPointCloudFixtureSoup(box)
	before, err := DiagnoseSourceTopology(soup)
	if err != nil {
		t.Fatal(err)
	}
	if f := sourceFindFinding(t, before, SourceCodeDuplicateVertexPositions); f.Count != 28 {
		t.Fatalf("duplicate vertex positions count=%d want 28", f.Count)
	}
	r, err := RepairSourceTopologyWithOptions(soup, SourceRepairOptions{NoReduce: true, DetailSamples: 128})
	if err != nil {
		t.Fatal(err)
	}
	if r.Report.Status != "repaired" || len(r.Report.AppliedOperations) != 1 || r.Report.AppliedOperations[0].Operation != "weld_exact_vertices" || r.Report.AppliedOperations[0].Count != 28 {
		t.Fatalf("weld repair = %+v ops=%+v", r.Report.Status, r.Report.AppliedOperations)
	}
	if r.Report.After.Topology != (Topology{Vertices: 8, Triangles: 12, Edges: 18, Components: 1, Euler: 2}) {
		t.Fatalf("welded topology = %+v", r.Report.After.Topology)
	}
	if !r.Report.Verification.BoundsExact || !r.Report.Verification.CoordinatesUnchanged {
		t.Fatalf("weld changed coordinates/bounds: %+v", r.Report.Verification)
	}
	r2, err := RepairSourceTopology(Scan{Position: r.Mesh.Position, Index: r.Mesh.Index})
	if err != nil {
		t.Fatal(err)
	}
	if r2.Report.Status != "clean" || len(r2.Report.AppliedOperations) != 0 {
		t.Fatalf("weld not idempotent: %+v", r2.Report)
	}

	// Two cubes sharing an exact face: reversed duplicate faces are ambiguous,
	// must not be deleted (which would open one solid), and must be reported.
	two := testAppendScan(testSourceBox(Vec{0, 0, 0}, Vec{1, 1, 1}, false), testSourceBox(Vec{1, 0, 0}, Vec{2, 1, 1}, false))
	twoWelded, _ := canonicalizeSourceScan(two)
	ra, err := RepairSourceTopologyWithOptions(twoWelded, SourceRepairOptions{NoReduce: true, DetailSamples: 128})
	if err != nil {
		t.Fatal(err)
	}
	if ra.Report.Status != "partial" || len(ra.Report.AppliedOperations) != 0 {
		t.Fatalf("face-sharing touching cubes were modified: status=%s ops=%+v unsupported=%v", ra.Report.Status, ra.Report.AppliedOperations, ra.Report.UnsupportedReasons)
	}
	if ra.Mesh.Triangles != 24 {
		t.Fatalf("shared-face triangle count changed: %d", ra.Mesh.Triangles)
	}
	if !containsString(ra.Report.UnsupportedReasons, SourceCodeNonManifoldEdge) && !containsString(ra.Report.UnsupportedReasons, SourceCodeDuplicateFace) {
		t.Fatalf("shared-face ambiguity not reported: %v", ra.Report.UnsupportedReasons)
	}
}

func containsString(xs []string, x string) bool {
	for _, v := range xs {
		if v == x {
			return true
		}
	}
	return false
}

func TestSourceVerificationFiniteNumbers(t *testing.T) {
	// Ensure paired reports never contain NaN/Inf in JSON.
	r, err := RepairSourceTopology(testSourceBox(Vec{0, 0, 0}, Vec{2, 2, 2}, false))
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(r.Report)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	var m map[string]any
	if err = json.Unmarshal(raw, &m); err != nil {
		t.Fatal(err)
	}
	for _, f := range []float64{r.Report.Verification.SignedVolume.InputVolume, r.Report.Verification.SignedVolume.OutputVolume, r.Report.Verification.BoundsMaxDelta, r.Report.Verification.Errors.ForwardP95} {
		if math.IsNaN(f) || math.IsInf(f, 0) {
			t.Fatalf("non-finite verification value %v", f)
		}
	}
}

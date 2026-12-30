package solver

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

func TestSourceUnionExactFixturesAndRefusals(t *testing.T) {
	box := func(lo, hi Vec) Scan { return testSourceBox(lo, hi, false) }
	cavity := func(outerLo, outerHi, inLo, inHi Vec) Scan {
		return testAppendScan(testSourceBox(outerLo, outerHi, false), testSourceBox(inLo, inHi, true))
	}
	checkExact := func(t *testing.T, name string, scan Scan, vol float64, surfaceComps, solidComps, euler int) SourceUnionResult {
		t.Helper()
		r, err := UnionSourceShells(scan, SourceUnionOptions{})
		if err != nil {
			t.Fatal(err)
		}
		rep := r.Report
		if rep.Mode != "source-union" || !rep.SourceDerived || rep.SourceFree || rep.RecipeEmitted || rep.Reduced ||
			!rep.ExplicitOptIn || !rep.ExactUnion || rep.Approximate || rep.Status != "exact" || rep.Refused || rep.RetainedInput {
			t.Fatalf("%s labels = %+v", name, rep)
		}
		v := rep.Validation
		if !v.Passed || !v.OutputTopology.OutputTopologyClosedForTest() || v.OutputTopology.Components != surfaceComps ||
			v.SolidComponents != solidComps || v.OutputTopology.Euler != euler || v.ExpectedBoundaryComponents != surfaceComps ||
			v.ExpectedSurfaceEuler != euler || v.ResidualProperCrossings != 0 || v.ResidualContacts != 0 || v.ResidualNearContacts != 0 {
			t.Fatalf("%s validation = %+v\nchecks=%+v", name, v, v.Checks)
		}
		if absF(v.OutputSignedVolume-vol) > 1e-9*max(1.0, vol) {
			t.Fatalf("%s volume = %g want %g", name, v.OutputSignedVolume, vol)
		}
		if !v.CoordinatesFromInput {
			t.Fatalf("%s coordinates not from input", name)
		}
		// Deterministic repeat: identical report JSON and mesh.
		r2, err := UnionSourceShells(scan, SourceUnionOptions{})
		if err != nil {
			t.Fatal(err)
		}
		rep1 := r.Report
		rep2 := r2.Report
		rep1.ElapsedMS, rep2.ElapsedMS = 0, 0
		j1, _ := json.Marshal(rep1)
		j2, _ := json.Marshal(rep2)
		if string(j1) != string(j2) {
			t.Fatalf("%s report JSON not deterministic", name)
		}
		if !reflect.DeepEqual(r.Mesh.Position, r2.Mesh.Position) || !reflect.DeepEqual(r.Mesh.Index, r2.Mesh.Index) {
			t.Fatalf("%s mesh not deterministic", name)
		}
		return r
	}
	checkRefused := func(t *testing.T, name string, scan Scan, reason string) {
		t.Helper()
		inputMesh := unionInputMesh(scan)
		r, err := UnionSourceShells(scan, SourceUnionOptions{})
		if err != nil {
			t.Fatal(err)
		}
		rep := r.Report
		if rep.Status != "refused" || !rep.Refused || !rep.RetainedInput || rep.ExactUnion || rep.Approximate || rep.Validation.Passed {
			t.Fatalf("%s labels = %+v", name, rep)
		}
		found := false
		for _, rsn := range rep.Reasons {
			if strings.Contains(rsn, reason) {
				found = true
			}
		}
		if !found {
			t.Fatalf("%s reasons = %v want %s", name, rep.Reasons, reason)
		}
		if !reflect.DeepEqual(r.Mesh.Position, inputMesh.Position) || !reflect.DeepEqual(r.Mesh.Index, inputMesh.Index) {
			t.Fatalf("%s refused output changed input", name)
		}
	}

	// Single box.
	checkExact(t, "single", box(Vec{0, 0, 0}, Vec{2, 1, 3}), 6, 1, 1, 2)
	// Two overlapping boxes.
	r := checkExact(t, "overlap",
		testAppendScan(box(Vec{0, 0, 0}, Vec{2, 2, 2}), box(Vec{1, 0.5, 0.5}, Vec{3, 1.5, 1.5})),
		9, 1, 1, 2)
	if r.Report.Before.ProperCrossings == 0 || r.Report.After.ProperCrossings != 0 {
		t.Fatalf("before/after crossings = %+v / %+v", r.Report.Before, r.Report.After)
	}
	// Disjoint control preserves two components.
	checkExact(t, "disjoint",
		testAppendScan(box(Vec{0, 0, 0}, Vec{1, 1, 1}), box(Vec{2, 2, 2}, Vec{3, 3, 3})),
		2, 2, 2, 4)
	// Full-face touching boxes: shared internal faces cancelled, one component.
	rt := checkExact(t, "touching-full-face",
		testAppendScan(box(Vec{0, 0, 0}, Vec{1, 1, 1}), box(Vec{1, 0, 0}, Vec{2, 1, 1})),
		2, 1, 1, 2)
	if rt.Report.RemovedInternalFaces != 4 || rt.Report.OutputTriangles != 20 {
		t.Fatalf("touching full face report = %+v", rt.Report)
	}
	// Partial-face touching boxes with no shared vertices.
	checkExact(t, "touching-partial-face",
		testAppendScan(box(Vec{0, 0, 0}, Vec{2, 2, 1}), box(Vec{0.5, 0.5, 1}, Vec{1.5, 1.5, 2})),
		5, 1, 1, 2)
	// Three-box chain.
	checkExact(t, "chain",
		testAppendScan(testAppendScan(box(Vec{0, 0, 0}, Vec{2, 2, 2}), box(Vec{1.5, 0, 0}, Vec{3.5, 2, 2})), box(Vec{3, 0, 0}, Vec{5, 2, 2})),
		20, 1, 1, 2)
	// Box with cavity: cavity preserved (two boundary surfaces).
	rc := checkExact(t, "cavity", cavity(Vec{0, 0, 0}, Vec{4, 4, 4}, Vec{1, 1, 1}, Vec{3, 3, 3}), 56, 2, 1, 4)
	if rc.Report.OutputShells != 2 {
		t.Fatalf("cavity output shells = %d", rc.Report.OutputShells)
	}
	// Cavity plus overlapping solid (does not touch cavity shell).
	checkExact(t, "cavity+overlap",
		testAppendScan(cavity(Vec{0, 0, 0}, Vec{4, 4, 4}, Vec{1, 1, 1}, Vec{3, 3, 3}),
			box(Vec{3.5, 0, 0}, Vec{5, 1, 1})),
		57, 2, 1, 4)
	// Overlap filling part of a cavity.
	checkExact(t, "cavity-filled",
		testAppendScan(cavity(Vec{0, 0, 0}, Vec{4, 4, 4}, Vec{1, 1, 1}, Vec{3, 3, 3}),
			box(Vec{2, 1.5, 1.5}, Vec{5, 2.5, 2.5})),
		58, 2, 1, 4)
	// Solid island inside a cavity (two material components, three surfaces).
	checkExact(t, "island-in-cavity",
		testAppendScan(cavity(Vec{0, 0, 0}, Vec{4, 4, 4}, Vec{1, 1, 1}, Vec{3, 3, 3}),
			box(Vec{1.5, 1.5, 1.5}, Vec{2.5, 2.5, 2.5})),
		57, 3, 2, 6)

	// Refused ambiguous/unsupported cases retain input unchanged.
	checkRefused(t, "nested-outward",
		testAppendScan(box(Vec{0, 0, 0}, Vec{3, 3, 3}), box(Vec{1, 1, 1}, Vec{2, 2, 2})),
		"nested_outward_shells_ambiguous")
	checkRefused(t, "edge-touch",
		testAppendScan(box(Vec{0, 0, 0}, Vec{1, 1, 1}), box(Vec{1, 1, 0}, Vec{2, 2, 1})),
		"net_shell_invalid")
	checkRefused(t, "duplicate-coincident",
		testAppendScan(box(Vec{0, 0, 0}, Vec{1, 1, 1}), box(Vec{0, 0, 0}, Vec{1, 1, 1})),
		"duplicate_same_orientation_faces_ambiguous")
	checkRefused(t, "inverted-no-parent", testSourceBox(Vec{0, 0, 0}, Vec{1, 1, 1}, true),
		"inverted_shell_without_containing_outer")
	checkRefused(t, "non-axis",
		testAppendScan(testSourceOcta(Vec{0, 0, 0}, 2), testSourceOcta(Vec{1, 0, 0}, 2)),
		"unsupported_non_axis_aligned_face")
	openBox := testSourceBox(Vec{0, 0, 0}, Vec{1, 1, 1}, false)
	openBox.Index = openBox.Index[3:]
	checkRefused(t, "open-shell", openBox, "open_or_inconsistently_oriented_surface")
}

func absF(x float64) float64 {
	if x < 0 {
		return -x
	}
	return x
}

// OutputTopologyClosedForTest is a tiny test helper on Topology.
func (topo Topology) OutputTopologyClosedForTest() bool {
	return topo.Triangles > 0 && topo.Boundary == 0 && topo.NonManifold == 0 &&
		topo.Degenerate == 0 && topo.DuplicateFaces == 0 && topo.Components > 0
}

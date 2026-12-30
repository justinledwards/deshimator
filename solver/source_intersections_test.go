package solver

import (
	"encoding/json"
	"math"
	"testing"
)

func TestSourceIntersectionsClassificationAndDeterminism(t *testing.T) {
	clean := testSourceBox(Vec{0, 0, 0}, Vec{1, 1, 1}, false)
	dc, err := DiagnoseSourceIntersections(clean)
	if err != nil {
		t.Fatal(err)
	}
	if dc.Counts.Total != 0 || dc.Repair.Status != "clean" || dc.Mode != "source-intersections" || !dc.SourceDerived || dc.SourceFree || dc.RecipeEmitted {
		t.Fatalf("clean diagnosis = %+v", dc)
	}

	// Two overlapping boxes: proper crossings plus triangulation-edge contacts.
	inter := testAppendScan(
		testSourceBox(Vec{0, 0, 0}, Vec{2, 2, 2}, false),
		testSourceBox(Vec{1, 0.5, 0.5}, Vec{3, 1.5, 1.5}, false),
	)
	di, err := DiagnoseSourceIntersections(inter)
	if err != nil {
		t.Fatal(err)
	}
	if di.Counts.ProperCrossings != 8 || di.Counts.EdgeOnEdge != 4 || di.Counts.Contacts != 4 || di.ShellPairCounts.ProperCrossings != 8 {
		t.Fatalf("intersecting counts = %+v pairs=%+v", di.Counts, di.Pairs)
	}
	if len(di.Samples) == 0 || len(di.Samples) > 16 {
		t.Fatalf("samples = %d", len(di.Samples))
	}
	for i := 1; i < len(di.Samples); i++ {
		if intersectionSampleLess(di.Samples[i], di.Samples[i-1]) {
			t.Fatalf("samples not sorted")
		}
	}
	if len(di.Pairs) != 1 || di.Pairs[0].Relation != "intersecting" {
		t.Fatalf("pair relation = %+v", di.Pairs)
	}

	// Vertex-on-face contact: apex strictly inside one cube face triangle.
	cube := testSourceBox(Vec{0, 0, 0}, Vec{1, 1, 1}, false)
	tetFace := testSourceTetra([4]Vec{{1, 0.25, 0.5}, {2, 0.25, 0.5}, {1.8, 1.25, 0.5}, {1.8, 0.25, 1.5}})
	df, err := DiagnoseSourceIntersections(testAppendScan(cube, tetFace))
	if err != nil {
		t.Fatal(err)
	}
	if df.Counts.ProperCrossings != 0 || df.Counts.VertexOnFace != 3 || df.Counts.Contacts != 3 {
		t.Fatalf("vertex-on-face counts = %+v samples=%+v", df.Counts, df.Samples)
	}
	// Apex on the cube face triangulation diagonal: vertex-on-edge contact.
	tetEdge := testSourceTetra([4]Vec{{1, 0.5, 0.5}, {2, 0.5, 0.5}, {1.8, 1.5, 0.5}, {1.8, 0.5, 1.5}})
	de, err := DiagnoseSourceIntersections(testAppendScan(cube, tetEdge))
	if err != nil {
		t.Fatal(err)
	}
	if de.Counts.ProperCrossings != 0 || de.Counts.VertexOnEdge != 6 || de.Counts.Contacts != 6 {
		t.Fatalf("vertex-on-edge counts = %+v", de.Counts)
	}

	// Coplanar partial face overlap.
	partial := testAppendScan(
		testSourceBox(Vec{0, 0, 0}, Vec{2, 2, 1}, false),
		testSourceBox(Vec{0.5, 0.5, 1}, Vec{1.5, 1.5, 2}, false),
	)
	dp, err := DiagnoseSourceIntersections(partial)
	if err != nil {
		t.Fatal(err)
	}
	if dp.Counts.ProperCrossings != 0 || dp.Counts.CoplanarOverlap < 1 {
		t.Fatalf("coplanar overlap counts = %+v", dp.Counts)
	}

	// Near contact requires the documented tolerance.
	near := testAppendScan(
		testSourceBox(Vec{0, 0, 0}, Vec{1, 1, 1}, false),
		testSourceBox(Vec{1.000001, 0, 0}, Vec{2.000001, 1, 1}, false),
	)
	dnDefault, _ := DiagnoseSourceIntersections(near)
	if dnDefault.Counts.NearContact != 0 {
		t.Fatalf("default near tolerance unexpectedly matched: %+v", dnDefault.Counts)
	}
	dnTol, _ := DiagnoseSourceIntersectionsWithOptions(near, SourceIntersectionOptions{NearTolerance: 2e-6})
	if dnTol.Counts.NearContact == 0 || dnTol.Counts.ProperCrossings != 0 || dnTol.Counts.Contacts != 0 {
		t.Fatalf("tolerant near contact counts = %+v", dnTol.Counts)
	}
	if dnTol.Repair.Status != "unsupported" {
		t.Fatalf("near contact assessment = %+v", dnTol.Repair)
	}

	// Determinism and JSON finiteness on repeated runs.
	a, _ := DiagnoseSourceIntersections(inter)
	b, _ := DiagnoseSourceIntersections(inter)
	ja, _ := json.Marshal(a)
	jb, _ := json.Marshal(b)
	if string(ja) != string(jb) {
		t.Fatal("diagnosis JSON not deterministic")
	}
	var m map[string]any
	if err := json.Unmarshal(ja, &m); err != nil {
		t.Fatal(err)
	}
	if m["mode"] != "source-intersections" || m["sourceDerived"] != true || m["sourceFree"] != false {
		t.Fatalf("labels = %v", m)
	}
	for _, v := range []float64{di.NearTolerance, di.ShellSummary[0].SignedVolume} {
		if math.IsNaN(v) || math.IsInf(v, 0) {
			t.Fatalf("non-finite %v", v)
		}
	}
}

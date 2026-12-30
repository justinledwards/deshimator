package solver

import (
	"bytes"
	"strings"
	"testing"
)

func TestComponentAssemblyDisjointAndIntersecting(t *testing.T) {
	for _, tc := range []struct {
		name               string
		secondLo, secondHi Vec
		joint              bool
	}{
		{"disjoint", Vec{10, 0, 0}, Vec{14, 4, 4}, true},
		{"overlapping", Vec{2, 1, 1}, Vec{6, 5, 5}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			input := testAppendScan(testSourceBox(Vec{0, 0, 0}, Vec{4, 4, 4}, false), testSourceBox(tc.secondLo, tc.secondHi, false))
			opts := ComponentAssemblyOptions{Target: 12, DetailSamples: 1000, AbsoluteTolerance: .01}
			r, err := BuildComponentAssembly(input, opts)
			if err != nil {
				t.Fatal(err)
			}
			if !r.Report.AllPartsValid || r.Report.ComponentCount != 2 || r.Report.ValidComponents != 2 || len(r.Parts) != 2 || r.Report.JointAssemblyValid != tc.joint || (len(r.JointSTL) > 0) != tc.joint {
				t.Fatalf("unexpected report %+v", r.Report)
			}
			if r.Report.TargetMet || r.Report.Reduced {
				t.Fatalf("box cannot meet a 12-triangle whole assembly target: %+v", r.Report)
			}
			for i, p := range r.Parts {
				if p.Index != i || !closedComponentSTL(p.Mesh, 1) {
					t.Fatalf("part %d not independently valid", i)
				}
			}
			again, err := BuildComponentAssembly(input, opts)
			if err != nil || !bytes.Equal(r.JointSTL, again.JointSTL) {
				t.Fatal("joint replay not deterministic")
			}
			for i, p := range r.Parts {
				if !bytes.Equal(p.STL, again.Parts[i].STL) {
					t.Fatal("part replay not deterministic")
				}
			}
		})
	}
}

func TestComponentAssemblyRefusesNestedAndOpen(t *testing.T) {
	nested := testAppendScan(testSourceBox(Vec{0, 0, 0}, Vec{10, 10, 10}, false), testSourceBox(Vec{2, 2, 2}, Vec{4, 4, 4}, true))
	r, err := BuildComponentAssembly(nested, ComponentAssemblyOptions{DetailSamples: 1000})
	if err == nil || !strings.Contains(err.Error(), "cavity") || len(r.Parts) != 0 {
		t.Fatalf("nested repair should refuse, got %+v %v", r.Report, err)
	}
	open := testSourceBox(Vec{10, 0, 0}, Vec{14, 4, 4}, false)
	open.Index = open.Index[:len(open.Index)-3]
	input := testAppendScan(testSourceBox(Vec{0, 0, 0}, Vec{4, 4, 4}, false), open)
	r, err = BuildComponentAssembly(input, ComponentAssemblyOptions{Target: 24, DetailSamples: 1000, AbsoluteTolerance: .01})
	if err != nil {
		t.Fatal(err)
	}
	if r.Report.AllPartsValid || r.Report.ValidComponents != 1 || r.Report.JointAssemblyValid || len(r.JointSTL) != 0 || len(r.Parts) != 1 || r.Parts[0].Index != 0 {
		t.Fatalf("open component must not be silently dropped or joined: %+v", r.Report)
	}
}

// Subdivide triangles without altering any original surface or topology.
func subdivideAssemblyBox(s Scan, rounds int) Scan {
	for round := 0; round < rounds; round++ {
		var out Scan
		for i := 0; i < len(s.Index); i += 3 {
			a, b, c := seamPoint(s.Position, s.Index[i]), seamPoint(s.Position, s.Index[i+1]), seamPoint(s.Position, s.Index[i+2])
			ab, bc, ca := mul(add(a, b), .5), mul(add(b, c), .5), mul(add(c, a), .5)
			for _, f := range [][3]Vec{{a, ab, ca}, {ab, b, bc}, {ca, bc, c}, {ab, bc, ca}} {
				for _, v := range f {
					out.Index = append(out.Index, len(out.Position)/3)
					out.Position = append(out.Position, v[:]...)
				}
			}
		}
		s = weldScan(out)
	}
	return s
}

func TestComponentAssemblyFourShellReduction(t *testing.T) {
	a := subdivideAssemblyBox(testSourceBox(Vec{0, 0, 0}, Vec{4, 4, 4}, false), 2)
	b := subdivideAssemblyBox(testSourceBox(Vec{2.27, 1.33, 1.41}, Vec{6.27, 5.33, 5.41}, false), 2)
	c := subdivideAssemblyBox(testSourceBox(Vec{10, 0, 0}, Vec{14, 4, 4}, false), 2)
	d := subdivideAssemblyBox(testSourceBox(Vec{20, 0, 0}, Vec{24, 4, 4}, false), 2)
	input := testAppendScan(testAppendScan(a, b), testAppendScan(c, d))
	r, err := BuildComponentAssembly(input, ComponentAssemblyOptions{Target: 128, DetailSamples: 1000, AbsoluteTolerance: .01})
	if err != nil {
		t.Fatal(err)
	}
	if !r.Report.AllPartsValid || r.Report.JointAssemblyValid || !r.Report.TargetMet || !r.Report.Reduced || r.Report.ReducedComponents != 4 || len(r.Report.OutputPairs) != 6 {
		t.Fatalf("expected all four reduced separate parts but no valid joint STL, got %+v", r.Report)
	}
	if r.Report.OutputTriangles >= r.Report.InputTriangles {
		t.Fatal("not reduced")
	}
	t.Logf("separate component reduction %d -> %d", r.Report.InputTriangles, r.Report.OutputTriangles)
}

func TestComponentAssemblyPointAndEdgeContacts(t *testing.T) {
	for _, tc := range []struct {
		name   string
		lo, hi Vec
	}{
		{"point", Vec{4, 4, 4}, Vec{8, 8, 8}},
		{"edge", Vec{4, 4, 0}, Vec{8, 8, 4}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			input := testAppendScan(testSourceBox(Vec{0, 0, 0}, Vec{4, 4, 4}, false), testSourceBox(tc.lo, tc.hi, false))
			r, err := BuildComponentAssembly(input, ComponentAssemblyOptions{Target: 24, DetailSamples: 1000, AbsoluteTolerance: .01})
			if err != nil {
				t.Fatal(err)
			}
			if r.Report.VertexConnectedComponents != 1 || r.Report.ComponentCount != 2 || !r.Report.AllPartsValid || r.Report.JointAssemblyValid || len(r.Report.SourcePairs) != 1 || r.Report.SourcePairs[0].Relation != "touching" {
				t.Fatalf("point or edge contact must yield two separately valid shells, not a valid joint STL: %+v", r.Report)
			}
		})
	}
}

func TestComponentCorrespondenceProof(t *testing.T) {
	s := testSourceBox(Vec{0, 0, 0}, Vec{4, 4, 4}, false)
	m := Mesh{Position: append([]float64(nil), s.Position...), Index: append([]int(nil), s.Index...), Vertices: len(s.Position) / 3, Triangles: len(s.Index) / 3}
	m.Position[0] += .001
	m.Position[1] += .002
	m.Position[2] += .003
	bound, ok := componentCorrespondenceBound(s, m, .01)
	if !ok || bound < .006 || bound > .00600000001 {
		t.Fatalf("expected conservative L1 bound, got %g %v", bound, ok)
	}
	if _, ok := componentCorrespondenceBound(s, m, .005); ok {
		t.Fatal("excessive motion accepted")
	}
	m.Index[0] = m.Index[1]
	if _, ok := componentCorrespondenceBound(s, m, .01); ok {
		t.Fatal("nonbijective changed face accepted")
	}
}

func TestComponentClearanceWitness(t *testing.T) {
	a := testSourceBox(Vec{0, 0, 0}, Vec{4, 4, 4}, false)
	b := testSourceBox(Vec{4.05, 0, 0}, Vec{8.05, 4, 4}, false)
	c := testSourceBox(Vec{4.03, 0, 0}, Vec{8.03, 4, 4}, false)
	good, ok := componentClearances([]Scan{a, b}, []Scan{a, b}, .02)
	if !ok || len(good) != 1 || good[0].SourceGap < .049 || good[0].SourceGap > .051 {
		t.Fatalf("expected measured gap: %+v %v", good, ok)
	}
	bad, ok := componentClearances([]Scan{a, b}, []Scan{a, c}, .02)
	if ok || len(bad) != 1 || bad[0].Passed {
		t.Fatalf("20-micron gap shrink missed: %+v", bad)
	}
}

func TestComponentAssemblyRelativeScale(t *testing.T) {
	for _, scale := range []float64{.00001, 1, 1000} {
		input := testAppendScan(testSourceBox(Vec{0, 0, 0}, Vec{4, 4, 4}, false), testSourceBox(Vec{10, 0, 0}, Vec{14, 4, 4}, false))
		for i := range input.Position {
			input.Position[i] *= scale
		}
		r, err := BuildComponentAssembly(input, ComponentAssemblyOptions{Target: 24, DetailSamples: 1000, RelativeTolerance: .00277})
		if err != nil || !r.Report.AllPartsValid || !r.Report.JointAssemblyValid {
			t.Fatalf("scale %g refused: %+v %v", scale, r.Report, err)
		}
		for _, p := range r.Report.Parts {
			if p.ReferenceDefective {
				t.Fatal("scale incorrectly changed source validity")
			}
		}
	}
}

func TestComponentAssemblyBoundedRepairAndRefusal(t *testing.T) {
	for _, tc := range []struct {
		name         string
		offset, goal float64
		valid        bool
	}{
		{"tiny-fold", .00008, .01, true},
		{"deep-fold-tight-goal", .08, .000001, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			input := foldedRoof(tc.offset, .37, 1, true)
			r, err := BuildComponentAssembly(input, ComponentAssemblyOptions{Target: len(input.Index) / 3, DetailSamples: 1000, AbsoluteTolerance: tc.goal})
			if err != nil {
				t.Fatal(err)
			}
			if r.Report.AllPartsValid != tc.valid || r.Report.JointAssemblyValid != tc.valid {
				t.Fatalf("unexpected bounded repair decision %+v", r.Report)
			}
			if tc.valid && (!r.Report.Parts[0].ReferenceDefective || !closedComponentSTL(r.Parts[0].Mesh, 1)) {
				t.Fatal("defective provenance lost or output not closed")
			}
			if !tc.valid && len(r.Parts) != 0 {
				t.Fatal("failed repair emitted a part")
			}
		})
	}
}

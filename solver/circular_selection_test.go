package solver

import (
	"encoding/json"
	"testing"
)

func TestCircularFeatureDecisionGates(t *testing.T) {
	base := circularFeatureMetrics{CorrectedP95: .004, CorrectedMax: .01, ResidualOK: true, CapMet: true}
	accepted := map[string]bool{"cap-0": true}
	if ok, why := circularFeatureDecision("cap-0", accepted, base,
		circularFeatureMetrics{CorrectedP95: .002, CorrectedMax: .008, ResidualOK: true, CapMet: true}); !ok {
		t.Fatalf("expected selection, denied: %s", why)
	}
	if ok, _ := circularFeatureDecision("cap-0", map[string]bool{}, base,
		circularFeatureMetrics{CorrectedP95: .002, CorrectedMax: .008, ResidualOK: true, CapMet: true}); ok {
		t.Fatal("unaccepted strip must not be selected")
	}
	if ok, _ := circularFeatureDecision("cap-0", accepted, base,
		circularFeatureMetrics{CorrectedP95: .002, CorrectedMax: .008, ResidualOK: false, CapMet: true}); ok {
		t.Fatal("incomplete corrected-residual audit must not be selected")
	}
	if ok, _ := circularFeatureDecision("cap-0", accepted, base,
		circularFeatureMetrics{CorrectedP95: .002, CorrectedMax: .008, ResidualOK: true, CapMet: false}); ok {
		t.Fatal("unmet flat cap must not be selected")
	}
	if ok, _ := circularFeatureDecision("cap-0", accepted, base,
		circularFeatureMetrics{CorrectedP95: .004, CorrectedMax: .008, ResidualOK: true, CapMet: true}); ok {
		t.Fatal("equal corrected P95 must not be selected")
	}
	if ok, _ := circularFeatureDecision("cap-0", accepted, base,
		circularFeatureMetrics{CorrectedP95: .002, CorrectedMax: .011, ResidualOK: true, CapMet: true}); ok {
		t.Fatal("worsened corrected max must not be selected")
	}
	// Guarded incomplete audit is also a refusal.
	if ok, _ := circularFeatureDecision("cap-0", accepted,
		circularFeatureMetrics{CorrectedP95: .004, CorrectedMax: .01, ResidualOK: false, CapMet: true},
		circularFeatureMetrics{CorrectedP95: .002, CorrectedMax: .008, ResidualOK: true, CapMet: true}); ok {
		t.Fatal("incomplete guarded audit must not be selected")
	}
}

func TestCircularSelectionReportJSONIsFinite(t *testing.T) {
	// Incomplete section audits are represented by ResidualOK=false and an
	// omitted value, never by a marshaled +Inf.
	r := &CircularSelectionReport{Units: "source units",
		Features: []CircularFeatureSelection{{StableID: "coax-0", Kind: "coaxial",
			GuardedCorrectedP95: 0, GuardedResidualOK: false, GuardedResidualSections: 2}}}
	b, err := json.Marshal(r)
	if err != nil {
		t.Fatalf("selection report must marshal with incomplete audits: %v", err)
	}
	var decoded map[string]any
	if err := json.Unmarshal(b, &decoded); err != nil {
		t.Fatal(err)
	}
	feature := decoded["features"].([]any)[0].(map[string]any)
	if _, present := feature["guardedCorrectedP95"]; present {
		t.Fatalf("unavailable corrected metric was serialized: %s", b)
	}
	if feature["guardedResidualOK"] != false {
		t.Fatalf("residual completeness flag missing: %s", b)
	}
}

func TestStructuredCircularMaskedSubsetPreservesTopology(t *testing.T) {
	rounded := coaxFixture(true, true)
	locks, r := circularFilletLocksConfigured(rounded, true, 2000, true, 0, 300)
	if len(r.Rings) != 1 || len(r.Coaxial) != 2 {
		t.Fatalf("detection changed: rings=%d coax=%d", len(r.Rings), len(r.Coaxial))
	}
	// Select one strip only. The masked path must reject the rest and rebuild
	// only the selected feature with the original shared boundary loops.
	mask := map[string]bool{"cap-0": true}
	out, newLocks, sr := structuredCircularTessellateMasked(rounded, &r, locks, 0, mask)
	if sr == nil {
		t.Fatal("missing masked structured report")
	}
	selected := 0
	for _, s := range sr.Strips {
		if s.StableID == "cap-0" {
			if !s.Accepted {
				t.Fatalf("selected cap not accepted: %+v", s)
			}
			selected++
		} else if s.Accepted || s.Reason == "" {
			t.Fatalf("unselected strip was not explicitly rejected: %+v", s)
		}
	}
	if selected != 1 || sr.Replaced != 1 {
		t.Fatalf("masked subset replaced %d strips, selected %d: %+v", sr.Replaced, selected, sr)
	}
	before, after := TopologyOf(rounded.Position, rounded.Index), TopologyOf(out.Position, out.Index)
	if after.Boundary != before.Boundary || after.NonManifold != 0 || after.Degenerate != 0 ||
		after.DuplicateFaces != 0 || after.Components != before.Components || after.Euler != before.Euler {
		t.Fatalf("masked subset topology changed: %+v vs %+v", after, before)
	}
	if len(newLocks) != out.Vertices {
		t.Fatalf("masked locks length %d != vertices %d", len(newLocks), out.Vertices)
	}
	// An empty mask must leave the mesh unchanged and replace nothing.
	same, _, none := structuredCircularTessellateMasked(rounded, &r, locks, 0, map[string]bool{})
	if none == nil || none.Replaced != 0 || len(same.Position) != len(rounded.Position) || len(same.Index) != len(rounded.Index) {
		t.Fatalf("empty mask changed the mesh: %+v", none)
	}
}

func TestCircularSelectionWholeModelGateMatchesMeasuredCandidate(t *testing.T) {
	// Floating-point tie breaks can make either path win on different
	// architectures. Verify the actual decision and final metrics, not a
	// specific platform's expected winner.
	m := filletFixture("round", 240, 60, 20, 2, 30, true)
	o := BuildOptions{SourceDetail: true, Target: 3000, Tolerance: .5, DetailSamples: 4000,
		SourceHeapSimplify: true, SourceOptimalQEM: true, SourceCollapseError: .045,
		SourceCircularFilletBands: true, SourceCoaxialFillets: true, SourceCircularFlatPercent: 300,
		SourceCircularSelect: true}
	out, err := BuildSourceDetail(Scan{Position: m.Position, Index: m.Index}, o)
	if err != nil {
		t.Fatal(err)
	}
	sel := out.Report.SourceCircularSelection
	if sel == nil || len(sel.Features) == 0 || len(sel.SelectedIDs) == 0 {
		t.Fatalf("missing improving selection report: %+v", sel)
	}
	preferred, _ := preferFeatureCandidate(sel.PerFeatureCandidate, sel.Guarded, out.Report.SourceUnitGoal)
	if sel.Applied && !preferred {
		t.Fatal("feature selected against the measured whole-model gate")
	}
	if sel.Applied == sel.Fallback {
		t.Fatal("inconsistent final selection and fallback flags")
	}
	if sel.Applied {
		if sel.Final != sel.PerFeatureCandidate || out.Mesh.Triangles != sel.Final.Triangles {
			t.Fatal("final candidate metrics do not match selected output")
		}
	} else if sel.Final != sel.Guarded || out.Mesh.Triangles != sel.Guarded.Triangles {
		t.Fatal("fallback changed guarded final metrics or triangle count")
	}
	for _, f := range sel.Features {
		if f.Applied && (!f.Selected || !f.FinalResidualOK || !f.FinalCapMet || !(f.FinalCorrectedP95 < f.GuardedCorrectedP95)) {
			t.Fatalf("invalid applied feature: %+v", f)
		}
		if !sel.Applied && f.Selected && f.FinalCorrectedP95 != f.GuardedCorrectedP95 {
			t.Fatalf("reverted feature reports changed final residual: %+v", f)
		}
	}
	// Exercise an unambiguous failing whole-model decision independently
	// from the mesh-dependent integration outcome above.
	g := SourceFeatureCandidateMetrics{Triangles: 3000, GeometryPassed: true, TargetMet: true, ForwardP95: .01, ReverseP95: .01, HighP95: .01, LocalP95: .01}
	c := g
	c.LocalP95 = .1
	if use, _ := preferFeatureCandidate(c, g, .1); use {
		t.Fatal("whole-model gate accepted clearly worse local error")
	}
}

func TestCircularFinalFeatureGateRequiresCompleteFinalWitnesses(t *testing.T) {
	g := circularFeatureMetrics{ResidualOK: true, CapMet: true, CorrectedP95: .004, CorrectedMax: .01}
	a := g
	a.CorrectedP95 = .002
	if ok, why := circularFinalFeatureGate(true, g, a); !ok {
		t.Fatal(why)
	}
	a.ResidualOK = false
	if ok, _ := circularFinalFeatureGate(true, g, a); ok {
		t.Fatal("incomplete final selected residual passed")
	}
	if ok, _ := circularFinalFeatureGate(false, g, a); ok {
		t.Fatal("incomplete final unselected residual passed")
	}
	a = g
	a.CapMet = false
	if ok, _ := circularFinalFeatureGate(false, g, a); ok {
		t.Fatal("unselected feature lost a verified cap")
	}
	a = g
	a.CorrectedP95 = .008
	if ok, _ := circularFinalFeatureGate(false, g, a); ok {
		t.Fatal("unselected feature worsened its true residual")
	}
}

package solver

import "testing"

func TestConcentricFacetCompatibleCounts(t *testing.T) {
	goals := []CircularFacetGoal{{Radius: 3, MaxChord: 1}, {Radius: 6, MaxChord: 1}, {Radius: 12, MaxChord: 1}}
	out, e := PlanConcentricFacets(goals, 5, .123, 200, 100)
	if e != nil {
		t.Fatal(e)
	}
	for i, r := range out.Rings {
		if r.Segments%5 != 0 || out.CommonSegments%r.Segments != 0 || r.Chord > goals[i].MaxChord {
			t.Fatalf("incompatible plan %+v", out)
		}
	}
	if out.Rings[0].Segments != 20 || out.Rings[1].Segments != 40 || out.Rings[2].Segments != 80 || out.TotalSegments != 140 || out.BudgetMet {
		t.Fatalf("unexpected optimum %+v", out)
	}
}
func TestConcentricFacetSagittaAndRefusal(t *testing.T) {
	p, e := PlanConcentricFacets([]CircularFacetGoal{{Radius: 2, MaxSagitta: .01}}, 1, -.3, 128, 0)
	if e != nil || p.Rings[0].Sagitta > .01 || p.Phase <= 0 || !p.BudgetMet {
		t.Fatalf("bad sagitta %+v %v", p, e)
	}
	if _, e := PlanConcentricFacets([]CircularFacetGoal{{Radius: 2, MaxChord: .0001}}, 5, 0, 100, 0); e == nil {
		t.Fatal("impossible chord accepted")
	}
}

func TestConcentricPlannerInStructuredStrip(t *testing.T) {
	m := filletFixture("round", 120, 16, 20, 2, 30, true)
	locks, r := circularFilletLocksConfigured(m, true, 1200, true, 0, 300)
	out, _, sr := structuredCircularTessellateMasked(m, &r, locks, 0, nil, true)
	if sr == nil || sr.Replaced != 1 || sr.Strips[0].Concentric == nil {
		t.Fatalf("no aligned structured candidate: %+v", sr)
	}
	if len(seamPairs(makeTree(out.Position, out.Index), 1, 0)) != 0 {
		t.Fatal("new topology contacts")
	}
	finishCircularFlatAudit(&r, out, 0, 300)
	if !r.FlatTargetMet {
		t.Fatal("missed actual circle cap")
	}
}

package solver

import (
	"bytes"
	"encoding/json"
	"os"
	"testing"
)

// This optional, reproducible comparison isolates regularized relocation
// at equal output counts. It uses the same base field, feature quadrics,
// pins, rounds, edge limit, tolerance and input for both policies.
func TestFeedbackAtEqualCounts(t *testing.T) {
	if os.Getenv("DESHIMATOR_ABLATION") != "1" {
		t.Skip("set DESHIMATOR_ABLATION=1 to run the full equal-count comparison")
	}
	for _, kind := range []string{"sphere", "torus", "wavy"} {
		input, _ := Demo(kind)
		s, tr, e := Normalize(input)
		if e != nil {
			t.Fatal(e)
		}
		raw, _, e := MeasureOriented(RefineForMeasurement(s, 2.5), .9, .045, Vec{})
		if e != nil {
			t.Fatal(e)
		}
		plan := geometryPlan{Step: .65, Transform: tr}
		m, e := geometryField(QuantizeRecipe(raw, 512, 2048), plan.config(), nil)
		if e != nil {
			t.Fatal(e)
		}
		src := makeTree(s.Position, s.Index)
		p := BuildReport{Input: TopologyOf(s.Position, s.Index), Transform: tr, NormalizedTolerance: .00277 * IntrinsicExtent(s)}
		p.SourceUnitGoal = p.NormalizedTolerance * tr.Scale
		base := geometryCandidate{mesh: m, plan: plan}
		base.check(s, &p, 25000, src)
		if !base.trial.GeometryOK {
			t.Fatalf("%s failed before reduction: %+v", kind, base.trial)
		}
		target := p.Input.Triangles * 3 / 10
		plan.Reduction = target
		c := SimplifyConfig{MaxTriangles: target, MaxEdge: 5, MaxError: .11, MinDot: .65, FeatureAngle: 25, FeatureWeight: .2, PreserveBounds: true, Rounds: 36}
		old := geometryCandidate{mesh: Simplify(m, c), trial: GeometryTrial{Stage: "endpoints-midpoint"}, plan: plan}
		new := geometryCandidate{mesh: plan.reduce(m), trial: GeometryTrial{Stage: "regularized-minimum"}, plan: plan}
		old.check(s, &p, 25000, src)
		new.check(s, &p, 25000, src)
		record := struct {
			Kind             string
			Goal             float64
			Before, Old, New GeometryTrial
		}{kind, p.SourceUnitGoal, base.trial, old.trial, new.trial}
		data, e := json.Marshal(record)
		if e != nil {
			t.Fatal(e)
		}
		t.Logf("ABLATION %s", data)
		if old.mesh.Triangles != new.mesh.Triangles {
			t.Errorf("%s unmatched counts %d, %d", kind, old.mesh.Triangles, new.mesh.Triangles)
		}
	}
}
func TestGeometrySectionReplay(t *testing.T) {
	if testing.Short() {
		t.Skip("full curve reconstruction and unpack")
	}
	s, _ := Demo("wavy")
	b, e := BuildGeometryFirst(s, GeometryOptions{Target: 1500, RelativeGoal: .00277})
	if e != nil {
		t.Fatal(e)
	}
	a := b.Report.Geometry
	if !b.Report.GeometryPassed || b.Report.Curves == 0 || len(a.Lattices) == 0 || a.Lattices[0].CrossingEdges != a.Lattices[0].ExtractedQuads {
		t.Fatalf("invalid curve solve: %+v", a.Trials)
	}
	raw := replayGF(t, b)
	for _, key := range []string{"SignWitness", "Position", "Index", "Magnitudes", "Bits"} {
		if bytes.Contains(raw, []byte(`"`+key+`"`)) {
			t.Fatalf("unexpected data: %s", key)
		}
	}
	for _, data := range [][]byte{raw[:len(raw)-1], append(raw, 0)} {
		if _, _, e := SolveDeshimator(bytes.NewReader(data), nil); e == nil {
			t.Fatal("accepted truncated or trailing GF1")
		}
	}
}

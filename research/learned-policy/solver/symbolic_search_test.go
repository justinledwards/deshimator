package solver

import "testing"

func trial(id string, e float64, b int, boundary int) symbolicTrial {
	return symbolicTrial{record: SymbolicCandidate{ID: id, Metrics: SymbolicMetrics{ForwardP95: e, ReverseP95: e, WorstCellP95: e, Bytes: b, Score: e, Topology: Topology{Boundary: boundary}}}}
}
func TestSymbolicFrontierKeepsTradeoffs(t *testing.T) {
	a := trial("cheap", .2, 10, 0)
	b := trial("accurate", .1, 20, 0)
	c := trial("dominated", .3, 30, 0)
	q := symbolicFrontier([]symbolicTrial{a, b, c})
	if len(q) != 2 || q[0].record.ID != "accurate" || q[1].record.ID != "cheap" {
		t.Fatal(q)
	}
	b.record.Metrics.WithinGoal = true
	a.record.Metrics.WithinGoal = true
	q = symbolicFrontier([]symbolicTrial{a, b, c})
	if q[0].record.ID != "cheap" {
		t.Fatal("smallest passing recipe should win")
	}
}
func TestSymbolicCompressionDoesNotTouchUnmeasuredCells(t *testing.T) {
	a := trial("a", .1, 10, 0)
	a.recipe = Recipe{Scale: 1, NormalScale: 1}
	mk := func(x float64) Curve {
		return Curve{Length: 1, Controls: []Vec{{x, 0, 0}, {x + .1, 0, 0}, {x + .2, 0, 0}, {x + .3, 0, 0}}}
	}
	for i := 0; i < 4; i++ {
		a.recipe.Curves = append(a.recipe.Curves, mk(1))
	}
	a.recipe.Curves = append(a.recipe.Curves, mk(30))
	a.cells = map[[3]int]DistStats{{0, 0, 0}: {N: 20, P95: .01}}
	r := symbolicMutation(a, a, SymbolicOptions{Cell: 10, GoalMM: .1}, 1, "compression")
	if len(r.Curves) != 4 || r.Curves[3].Controls[0][0] != 30 {
		t.Fatalf("unexpected pruning %v", r)
	}
	if len(a.recipe.Curves) != 5 {
		t.Fatal("modified parent")
	}
}
func TestSymbolicMigrationOnlyImportsLocallyBetter(t *testing.T) {
	a, b := trial("a", .2, 10, 0), trial("b", .1, 20, 0)
	c := Curve{Length: 1, Controls: []Vec{{1, 0, 0}, {1.1, 0, 0}, {1.2, 0, 0}, {1.3, 0, 0}}}
	a.recipe = Recipe{Scale: 1, NormalScale: 1, Curves: []Curve{c, c, c, c, c}}
	b.recipe = Recipe{Scale: 1, NormalScale: 1, Curves: []Curve{c}}
	a.cells = map[[3]int]DistStats{{0, 0, 0}: {N: 20, P95: .3}}
	b.cells = map[[3]int]DistStats{{0, 0, 0}: {N: 20, P95: .12}}
	r := symbolicMutation(a, b, SymbolicOptions{Cell: 10, GoalMM: .1}, 1, "residual-migration")
	if len(r.Curves) != 6 {
		t.Fatal("did not migrate useful constraint")
	}
	b.cells[[3]int{0, 0, 0}] = DistStats{N: 20, P95: .4}
	r = symbolicMutation(a, b, SymbolicOptions{Cell: 10, GoalMM: .1}, 1, "residual-migration")
	if len(r.Curves) != 5 {
		t.Fatal("migrated weaker evidence")
	}
}

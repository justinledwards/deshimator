package solver

import "testing"

func TestBezierFacetSharedStations(t *testing.T) {
	line := BezierSpan{{0, 0, 0}, {1, 0, 0}, {2, 0, 0}, {3, 0, 0}}
	arc := BezierSpan{{0, 1, 0}, {0, 4, 0}, {3, 4, 0}, {3, 1, 0}}
	p, e := PlanBezierFacets([]BezierSpan{line, arc}, []CurveFacetGoal{{MaxChord: 1, MaxDeviation: .02}, {MaxChord: 1, MaxDeviation: .02}}, 1024, 2)
	if e != nil {
		t.Fatal(e)
	}
	if p.BudgetMet || p.Segments < 4 || len(p.Rows[0]) != len(p.Stations) || len(p.Rows[1]) != len(p.Stations) {
		t.Fatalf("bad shared plan %+v", p)
	}
	for i := range p.Rows {
		if p.MaxChord[i] > 1 || p.MaxDeviationBound[i] > .02 {
			t.Fatalf("failed cap %+v", p)
		}
	}
	if p.Stations[0] != 0 || p.Stations[len(p.Stations)-1] != 1 {
		t.Fatal("lost endpoints")
	}
	if _, e := PlanBezierFacets([]BezierSpan{arc}, []CurveFacetGoal{{MaxChord: .01, MaxDeviation: .001}}, 2, 0); e == nil {
		t.Fatal("impossible cap accepted")
	}
}

func TestActualSplineFacets(t *testing.T) {
	a := []Vec{{0, 0, 0}, {1, 2, 0}, {3, 3, 0}, {4, 1, 0}, {5, 0, 0}}
	b := []Vec{{0, 0, 1}, {1, 0, 1}, {3, 3, 1}, {4, 1, 1}, {5, 0, 1}, {6, 0, 1}}
	p, e := PlanSplineFacets([][]Vec{a, b}, []CurveFacetGoal{{MaxChord: .5, MaxDeviation: .01}, {MaxChord: .5, MaxDeviation: .01}}, 1024, 0)
	if e != nil {
		t.Fatal(e)
	}
	for i, c := range [][]Vec{a, b} {
		for j := 1; j < len(p.Stations); j++ {
			t0, t1 := p.Stations[j-1], p.Stations[j]
			for k := 0; k <= 16; k++ {
				q := spline(c, t0+(t1-t0)*float64(k)/16)
				if chordDistance(q, p.Rows[i][j-1], p.Rows[i][j]) > .01000001 {
					t.Fatalf("actual spline violated bound")
				}
			}
		}
	}
}

package solver

import "testing"

func TestFeatureRouteDecisionMatches(t *testing.T) {
	s := RefineForMeasurement(steppedTestBox(-3, 3, -2, 2, -1, 1, false), .25)
	r, e := FeatureRouteDecision(s, 48, 4)
	if e != nil || !r.Supported || r.Queries == 0 || r.Mismatches != 0 {
		t.Fatalf("bad branch %+v %v", r, e)
	}
}

func TestRouteChainExact(t *testing.T) {
	g := routeGraph{p: make([]Vec, 4), adj: make([][]routeEdge, 4), strong: []bool{true, true, true, true}, featureComp: []int{0, 0, 0, 0}}
	add := func(a, b int, c float64) {
		g.adj[a] = append(g.adj[a], routeEdge{to: b, length: c, cost: c, strong: true})
		g.adj[b] = append(g.adj[b], routeEdge{to: a, length: c, cost: c, strong: true})
	}
	add(0, 1, 1)
	add(1, 2, 2)
	add(2, 3, 3)
	n, v := g.buildChains()
	if n != 1 || v != 4 {
		t.Fatal(n, v)
	}
	if d, ok := g.chainDistance(0, 3); !ok || d != 6 {
		t.Fatal(d, ok)
	}
	g.chains = nil
	add(3, 0, 2)
	n, v = g.buildChains()
	if n != 1 || v != 4 {
		t.Fatal(n, v)
	}
	if d, ok := g.chainDistance(0, 3); !ok || d != 2 {
		t.Fatal(d, ok)
	}
}
func TestFeatureRouteChainDecisionMatches(t *testing.T) {
	s := RefineForMeasurement(steppedTestBox(-3, 3, -2, 2, -1, 1, false), .25)
	r, e := FeatureRouteDecisionWithChains(s, 48, 0, true)
	if e != nil || !r.Supported || r.Queries == 0 || r.Mismatches != 0 {
		t.Fatalf("bad branch %+v %v", r, e)
	}
}

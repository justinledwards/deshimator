package cadir_test

import (
	"bytes"
	"math"
	"reflect"
	"slices"
	"strings"
	"testing"

	"deshimator/research/cadir"
	v "deshimator/research/cadir/brepjs/v203318"
)

func fixture() cadir.Graph { return cadir.Example(v.Adapter{}.Target()) }
func TestRoundTripAndCanonicalSchedule(t *testing.T) {
	g := fixture()
	b, e := g.Marshal()
	if e != nil {
		t.Fatal(e)
	}
	decoded, e := cadir.Decode(b)
	if e != nil {
		t.Fatal(e)
	}
	again, e := decoded.Marshal()
	if e != nil || !bytes.Equal(b, again) {
		t.Fatal("not canonical", e)
	}
	slices.Reverse(g.Nodes)
	reordered, e := g.Marshal()
	if e != nil || !bytes.Equal(b, reordered) {
		t.Fatal("input-order dependent graph", e)
	}
}
func TestTransactionsAndDownstream(t *testing.T) {
	g := fixture()
	r, e := g.SetParameter("edge-radius", .5)
	if e != nil {
		t.Fatal(e)
	}
	if g.Parameters[0].Value != 1 || r.Graph.Parameters[0].Value != .5 || !reflect.DeepEqual(r.Affected, []cadir.ID{"finished-block"}) {
		t.Fatalf("wrong edit: %+v", r.Affected)
	}
	if _, e = g.SetParameter("edge-radius", 99); e == nil {
		t.Fatal("out-of-range edit accepted")
	}
	r, e = g.MoveHandle("loft-high", "a", cadir.Vec3{1.5, 37, 10})
	if e != nil {
		t.Fatal(e)
	}
	if !reflect.DeepEqual(r.Affected, []cadir.ID{"loft-high", "tapered-solid"}) {
		t.Fatal(r.Affected)
	}
	if g.Nodes[10].Sketch.Handles[0].Position == r.Graph.Nodes[10].Sketch.Handles[0].Position {
		t.Fatal("edit mutated original or did not move handle")
	}
	a, e := g.Affected("base-profile")
	if e != nil || !reflect.DeepEqual(a, []cadir.ID{"base-profile", "base-solid", "drilled-block", "finished-block"}) {
		t.Fatal(a, e)
	}
	g.Nodes[0].Sketch.Handles[0].Locked = true
	if _, e = g.MoveHandle("base-profile", "a", cadir.Vec3{-1, 0, 0}); e == nil {
		t.Fatal("locked point moved")
	}
}
func TestInvalidGraphs(t *testing.T) {
	tests := []struct {
		name   string
		change func(*cadir.Graph)
	}{
		{"wrong schema", func(g *cadir.Graph) { g.Schema++ }},
		{"bad ID", func(g *cadir.Graph) { g.Nodes[0].ID = "../escape" }},
		{"duplicate", func(g *cadir.Graph) { g.Nodes = append(g.Nodes, g.Nodes[0]) }},
		{"missing dependency", func(g *cadir.Graph) { g.Nodes[1].Extrude.Profile = "missing" }},
		{"type mismatch", func(g *cadir.Graph) { g.Nodes[1].Extrude.Profile = "finished-block" }},
		{"cycle", func(g *cadir.Graph) { g.Nodes[5].Round.Body = "finished-block" }},
		{"ambiguous payload", func(g *cadir.Graph) { g.Nodes[0].Translate = &cadir.Translate{} }},
		{"nonfinite parameter", func(g *cadir.Graph) { g.Parameters[0].Value = math.NaN() }},
		{"open loop", func(g *cadir.Graph) { g.Nodes[0].Sketch.Outer.Curves[3].Handles[1] = "b" }},
		{"unknown handle", func(g *cadir.Graph) { g.Nodes[0].Sketch.Outer.Curves[0].Handles[0] = "unknown" }},
		{"wrong output type", func(g *cadir.Graph) { g.Outputs = []cadir.ID{"base-profile"} }},
		{"negative radius", func(g *cadir.Graph) { g.Nodes[5].Round.Radius = cadir.Lit(-1) }},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			g := fixture()
			tc.change(&g)
			if e := g.Validate(); e == nil {
				t.Fatal("invalid graph accepted")
			}
		})
	}
	b, _ := fixture().Marshal()
	if _, e := cadir.Decode(append(b, []byte("{}")...)); e == nil {
		t.Fatal("trailing JSON accepted")
	}
	if _, e := cadir.Decode([]byte(strings.Replace(string(b), "\"schema\": 1", "\"schema\": 1,\"invalidField\": true", 1))); e == nil {
		t.Fatal("unknown field accepted")
	}
}
func TestMissingRegionQuestion(t *testing.T) {
	g := fixture()
	g.Questions = append(g.Questions, cadir.Question{ID: "unassigned", Status: "missing", Summary: "Unknown boundary", Related: []cadir.ID{"finished-block"}})
	if e := g.Validate(); e != nil {
		t.Fatal(e)
	}
}
func TestRegistryRejectsUnknownVersionAndReorderedOutput(t *testing.T) {
	a := v.Adapter{}
	r := cadir.NewRegistry()
	if e := r.Register(a); e != nil {
		t.Fatal(e)
	}
	if e := r.Register(a); e == nil {
		t.Fatal("duplicate adapter registered")
	}
	g := fixture()
	b, e := r.Compile(g)
	if e != nil {
		t.Fatal(e)
	}
	slices.Reverse(g.Nodes)
	other, e := r.Compile(g)
	if e != nil {
		t.Fatal(e)
	}
	if !reflect.DeepEqual(b, other) {
		t.Fatal("adapter files not deterministic")
	}
	g.Target.EngineVersion = "99.0.0"
	if _, e = r.Compile(g); e == nil {
		t.Fatal("silent unsupported version fallback")
	}
}

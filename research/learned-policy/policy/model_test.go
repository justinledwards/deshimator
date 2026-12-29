package policy_test

import (
	"bytes"
	"compress/gzip"
	"fmt"
	"os"
	"slices"
	"testing"

	"deshimator/internal/lab"
	p "deshimator/policy"
	s "deshimator/solver"
)

func TestTrainOnly(t *testing.T) {
	rows, e := lab.Read("../results/train.jsonl")
	if e != nil {
		t.Fatal(e)
	}
	if len(rows) != 40 {
		t.Fatal("missing training parents")
	}
	for _, n := range []int{8, 19, 22} {
		m, e := lab.Fit(rows, n)
		if e != nil {
			t.Fatal(e)
		}
		b, e := m.MarshalBinary()
		if e != nil {
			t.Fatal(e)
		}
		original, e := os.ReadFile(fmt.Sprintf("policy-%02d.bin", n))
		if e != nil {
			t.Fatal(e)
		}
		if !bytes.Equal(b, original) {
			t.Fatalf("changed weights %d", n)
		}
		decoded, e := p.Decode(b)
		if e != nil {
			t.Fatal(e)
		}
		for _, r := range rows {
			y := r.Outcomes[0]
			if m.Rank(r.Context, y) != decoded.Rank(r.Context, y) {
				t.Fatal("roundtrip")
			}
		}
		for _, size := range []int{0, 1, 5, 8, len(b) - 1} {
			if _, e = p.Decode(b[:size]); e == nil {
				t.Fatalf("accepted short model of %d bytes", size)
			}
		}
		if _, e = p.Decode(append(b, 0)); e == nil {
			t.Fatal("accepted trailing data")
		}
	}
	rows[0].Split = "test"
	if _, e = lab.Fit(rows, p.Inputs); e == nil {
		t.Fatal("test leakage")
	}
}
func TestSourceGroups(t *testing.T) {
	seen := map[string]bool{}
	for _, g := range lab.Groups {
		for _, id := range g {
			if seen[id] {
				t.Fatalf("repeated generator %s", id)
			}
			seen[id] = true
		}
	}
}
func TestStrictGateAndFallback(t *testing.T) {
	yes := p.Outcome{Mode: "curve-field", Accepted: true, Safe: true, Exact: true, TargetMet: true, Reduced: true, Output: 20, TopologyOK: true, Geometry: true}
	c := p.Context{Target: 30, Source: s.Topology{Components: 1}}
	if !yes.Strict() || p.Eligible(c, yes) {
		t.Fatal("a valid strict pass must stop")
	}
	for _, change := range []func(*p.Outcome){
		func(v *p.Outcome) { v.Safe = false }, func(v *p.Outcome) { v.Exact = false }, func(v *p.Outcome) { v.Reduced = false }, func(v *p.Outcome) { v.Accepted = false }, func(v *p.Outcome) { v.TargetMet = false },
	} {
		v := yes
		change(&v)
		if v.Strict() || p.Better(c, v, yes) {
			t.Fatal("weakened gate")
		}
	}
	no := yes
	no.Accepted = false
	no.TargetMet = false
	no.Output = 31
	if !p.Eligible(c, no) {
		t.Fatal("no retry permitted")
	}
	c.Source.Components = 2
	if p.Eligible(c, no) {
		t.Fatal("retry attempted on disconnected input")
	}
	c.Source.Components = 1
	no.SourceCrossings = 1
	if p.Eligible(c, no) {
		t.Fatal("retry attempted on invalid input")
	}
}
func TestPolicyReplay(t *testing.T) {
	if os.Getenv("DSH_INTEGRATION") == "" {
		t.Skip("set DSH_INTEGRATION for actual DSH replay")
	}
	c := lab.Generate(0, 0, lab.Groups[0][0], 0)
	ctx, e := p.Prepare(c.Scan, c.Target, c.Goal)
	if e != nil {
		t.Fatal(e)
	}
	for _, action := range []int{0, 1, 2, 3, 4, 5, 6} {
		b, y := p.Try(c.Scan, ctx, action)
		if !y.Exact || !y.SourceFree || y.Seen == 0 {
			t.Fatalf("action %d: %s", action, y.Error)
		}
		rd, e := gzip.NewReader(bytes.NewReader(b.DSH))
		if e != nil {
			t.Fatal(e)
		}
		var magic [8]byte
		if _, e = rd.Read(magic[:]); e != nil {
			t.Fatal(e)
		}
		rd.Close()
		if bytes.HasPrefix(magic[:], []byte("DSHP1")) != (action != 0) {
			t.Fatal("missing replay version guard")
		}
	}
	m, e := p.Default()
	if e != nil {
		t.Fatal(e)
	}
	snapshot := slices.Clone(c.Scan.Position)
	b, d, e := m.Reconstruct(c.Scan, c.Target, c.Goal, 2)
	if e != nil || !b.Report.Accepted || !d.Tried[len(d.Tried)-1].Strict() {
		t.Fatalf("unexpected rejection: %v", e)
	}
	if !slices.Equal(snapshot, c.Scan.Position) {
		t.Fatal("edited input")
	}
	fail, d, e := m.Reconstruct(c.Scan, 1, c.Goal, 1)
	if e == nil || len(fail.STL) > 0 || len(fail.DSH) > 0 || len(d.Tried) != 1 {
		t.Fatal("returned a failed production mesh")
	}
}

var selection [p.Count - 1]int
var edgeScore float64

func BenchmarkRank(b *testing.B) {
	m, e := p.Default()
	if e != nil {
		b.Fatal(e)
	}
	rows, e := lab.Read("../results/train.jsonl")
	if e != nil {
		b.Fatal(e)
	}
	var active []p.Row
	for _, r := range rows {
		if p.Eligible(r.Context, r.Outcomes[0]) {
			active = append(active, r)
		}
	}
	b.ReportAllocs()
	i := 0
	for b.Loop() {
		r := &active[i]
		selection = m.Rank(r.Context, r.Outcomes[0])
		i = (i + 1) % len(active)
	}
}
func BenchmarkInnerProduct(b *testing.B) {
	w := p.EdgeWeights()
	b.ReportAllocs()
	for b.Loop() {
		edgeScore = w.Rank(w)
	}
}

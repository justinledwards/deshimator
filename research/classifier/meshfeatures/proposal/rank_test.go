package proposal_test

import (
	"bytes"
	"math"
	"os"
	"slices"
	"testing"

	"meshfeatures"
	"meshfeatures/forest"
	lab "meshfeatures/internal/proposallab"
	"meshfeatures/proposal"
)

func TestProbeRestoresHost(t *testing.T) {
	pos, idx, ids := lab.Sample(lab.Development, 4, 21, 0)
	p0, ix0 := slices.Clone(pos), slices.Clone(idx)
	probe, err := meshfeatures.NewPatchProbe(pos, idx, meshfeatures.Options{})
	if err != nil {
		t.Fatal(err)
	}
	first, err := probe.Measure(ids)
	if err != nil {
		t.Fatal(err)
	}
	original, err := meshfeatures.DescribePatch(pos, idx, ids, meshfeatures.Options{})
	if err != nil || !slices.Equal(original, first[:len(original)]) {
		t.Fatalf("role descriptor changed: %v", err)
	}
	for _, bad := range [][]int{nil, {-1}, {0, 1, 1}, {1, 0, len(ids)}} {
		if _, err := probe.Measure(bad); err == nil {
			t.Fatalf("accepted %v", bad)
		}
	}
	if _, err := probe.Measure(ids[:len(ids)/3]); err != nil {
		t.Fatal(err)
	}
	rev := slices.Clone(ids)
	slices.Reverse(rev)
	again, err := probe.Measure(rev)
	if err != nil || !slices.Equal(again, first) {
		t.Fatalf("changed after reuse: %v", err)
	}
	if !slices.Equal(p0, pos) || !slices.Equal(ix0, idx) || rev[0] != ids[len(ids)-1] {
		t.Fatal("modified source buffers")
	}
	fits, err := probe.MeasureFits(ids)
	if err != nil {
		t.Fatal(err)
	}
	rankedFits, err := proposal.Fits(first)
	if err != nil || fits != rankedFits {
		t.Fatalf("residuals differ: %v %v %v", fits, rankedFits, err)
	}
}

func TestPortableWeights(t *testing.T) {
	js, err := os.ReadFile("structural.json")
	if err != nil {
		t.Fatal(err)
	}
	model, err := forest.Load(js)
	if err != nil {
		t.Fatal(err)
	}
	m, err := forest.CompileCompact(model)
	if err != nil {
		t.Fatal(err)
	}
	encoded, err := forest.EncodeCompact(m)
	if err != nil {
		t.Fatal(err)
	}
	file, err := os.ReadFile("structural.mfc")
	if err != nil || !bytes.Equal(file, encoded) {
		t.Fatalf("compact weights differ: %v", err)
	}
	r, err := proposal.Default()
	if err != nil {
		t.Fatal(err)
	}
	for k := range proposal.Families {
		p, ix, ids := lab.Sample(lab.Development, k, 16, 0)
		probe, e := meshfeatures.NewPatchProbe(p, ix, meshfeatures.Options{})
		if e != nil {
			t.Fatal(e)
		}
		x, e := probe.Measure(ids)
		if e != nil {
			t.Fatal(e)
		}
		raw := slices.Clone(x)
		got, e := r.Inspect(probe, ids)
		if e != nil {
			t.Fatal(e)
		}
		normalized, e := proposal.Inputs(x)
		if e != nil || !slices.Equal(raw, x) {
			t.Fatalf("inputs: %v", e)
		}
		expected, e := model.Votes(normalized[:])
		if e != nil {
			t.Fatal(e)
		}
		var counts [proposal.Families]uint16
		if _, e = m.CountVotes(x, counts[:len(counts)-1]); e == nil {
			t.Fatal("accepted short destination")
		}
		n, e := m.CountVotes(normalized[:], counts[:])
		if e != nil || n != len(model.Trees) {
			t.Fatalf("trees %d: %v", n, e)
		}
		total, last := 0, n
		var seen [proposal.Families]bool
		for _, h := range got.Ranked {
			i := slices.Index(model.Classes, h.Family)
			if i < 0 || seen[i] || h.Votes != counts[i] || int(h.Votes) != expected[i] || int(h.Votes) > last || h.Share != float64(h.Votes)/float64(n) {
				t.Fatalf("bad ranking %+v vs %v", got, expected)
			}
			seen[i] = true
			last = int(h.Votes)
			total += last
		}
		if total != n {
			t.Fatalf("lost votes %d/%d", total, n)
		}
	}
}

// Construct leaf-only forests so thresholds and tie behavior can be
// exercised without relying on the decision boundaries of a trained model.
func TestPriorityIsAdvisory(t *testing.T) {
	for _, tc := range []struct {
		votes     []int
		triangles int
		planeRMS  float64
		family    string
		priority  bool
	}{
		{[]int{0, 0, 0, 0, 9}, 6, 0, "plane", true},
		{[]int{0, 0, 0, 0, 9}, 5, 0, "plane", false},
		{[]int{0, 0, 0, 0, 9}, 6, .021, "plane", false},
		{[]int{0, 0, 0, 9}, 20, 0, "plane", false},
		{[]int{0, 9}, 20, 0, "ambiguous", false},
		{[]int{8}, 20, 0, "freeform", false},
		{[]int{0, 7}, 20, .03, "loft", false},
		{[]int{6}, 20, .03, "ruled", true},
	} {
		f := &forest.Forest{Version: 1, Classes: proposal.Classes(), Features: meshfeatures.ProposalNames()}
		for _, k := range tc.votes {
			f.Trees = append(f.Trees, forest.Tree{{-1, 0, float64(k), 0}})
		}
		model, e := forest.CompileCompact(f)
		if e != nil {
			t.Fatal(e)
		}
		r, e := proposal.New(model)
		if e != nil {
			t.Fatal(e)
		}
		x := make([]float64, len(f.Features))
		x[5] = tc.planeRMS
		got, e := r.RankPatch(x, tc.triangles)
		if e != nil || tc.family != got.Ranked[0].Family || tc.priority != got.Prioritize {
			t.Fatalf("case %+v got %+v %v", tc, got, e)
		}
	}
}

func TestInvalidEvidence(t *testing.T) {
	if _, err := proposal.New(forest.DefaultCompact()); err == nil {
		t.Fatal("accepted role weights")
	}
	r, err := proposal.Default()
	if err != nil {
		t.Fatal(err)
	}
	v := proposal.Vector{}
	if _, err := r.RankPatch(v[:], 0); err == nil {
		t.Fatal("zero triangles")
	}
	if _, err := r.Rank(v[:28]); err == nil {
		t.Fatal("role inputs")
	}
	v[32] = math.NaN()
	if _, err := r.Rank(v[:]); err == nil {
		t.Fatal("nonfinite")
	}
	if _, err := r.Inspect(nil, []int{0}); err == nil {
		t.Fatal("nil probe")
	}
}

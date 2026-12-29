package proposallab

import (
	"encoding/json"
	"os"
	"reflect"
	"slices"
	"testing"

	"meshfeatures/proposal"
)

func TestFamilySeparation(t *testing.T) {
	laws := make(map[string]bool)
	ids := make(map[[32]byte]bool)
	for split := Training; split <= Challenge; split++ {
		for k := range K {
			for parent := 0; parent < 2; parent++ {
				s := create(split, k, parent)
				if s.law == "" || laws[s.law] || ids[s.key] {
					t.Fatalf("overlapping source %q", s.law)
				}
				laws[s.law] = true
				ids[s.key] = true
				if split == Training || split == Expansion {
					continue
				}
				p, ix := s.pose(0)
				q, jx := s.pose(3)
				if slices.Equal(p, q) || len(ix) != len(jx) || ix[1] != jx[2] || ix[2] != jx[1] {
					t.Fatal("mirror should share the parent and correct winding")
				}
			}
		}
	}
}

func TestStructuralCostAccounting(t *testing.T) {
	var c Counts
	c.add(9, 0)
	c.add(8, 6)
	c.add(6, 7)
	c.add(0, 9)
	c.add(9, 8)
	c.add(1, 1)
	if c.N != 6 || c.Correct != 1 || c.FalseSpecific != 2 || c.WrongFamily != 1 || c.Deferred != 1 || c.CommonCorrect != 4 {
		t.Fatalf("confusion accounting %+v", c)
	}
}

// Optional full replay. Dataset checks every generator and pre-augmentation
// parent fingerprint, including the two training partitions, for overlap.
func TestFrozenExperiment(t *testing.T) {
	if os.Getenv("PROPOSAL_STUDY") == "" {
		t.Skip("set PROPOSAL_STUDY to replay all four poses")
	}
	data, e := os.ReadFile("../../results/proposals/holdout.json")
	if e != nil {
		t.Fatal(e)
	}
	var saved struct{ Evaluation Results }
	if e = json.Unmarshal(data, &saved); e != nil {
		t.Fatal(e)
	}
	rows, manifest, e := Dataset(Challenge, true)
	if e != nil {
		t.Fatal(e)
	}
	if len(rows) != TestParents*K*len(views) || len(manifest) != 5 {
		t.Fatal("missing parent or transformed view")
	}
	lim, e := TuneResidual()
	if e != nil {
		t.Fatal(e)
	}
	m, e := proposal.Default()
	if e != nil {
		t.Fatal(e)
	}
	scored, e := Evaluate(rows, manifest, m, .002, lim)
	if e != nil {
		t.Fatal(e)
	}
	if !reflect.DeepEqual(*scored, saved.Evaluation) {
		t.Fatal("frozen metrics differ, compare proposalstudy holdout output with recorded metrics")
	}
}

func TestTessellationChanges(t *testing.T) {
	p := []float64{0, 0, 0, 1, 0, 0, 1, 1, 0, 0, 1, 0}
	ix := []int{0, 1, 2, 0, 2, 3}
	q, jx := subdivide(p, ix)
	if len(q) != 9*3 || len(jx) != 4*len(ix) {
		t.Fatal("expected shared diagonal midpoint")
	}
	flipped := swapDiagonals(ix)
	if !slices.Equal(flipped, []int{1, 2, 3, 1, 3, 0}) {
		t.Fatal("diagonal not changed")
	}
	for _, v := range [][]int{jx, flipped, permuteTriangles(ix, 3)} {
		area := 0.
		for j := 0; j < len(v); j += 3 {
			a, b, c := 3*v[j], 3*v[j+1], 3*v[j+2]
			d := (q[b]-q[a])*(q[c+1]-q[a+1]) - (q[c]-q[a])*(q[b+1]-q[a+1])
			if d <= 0 {
				t.Fatal("lost winding")
			}
			area += d * .5
		}
		if area != 1 {
			t.Fatal("changed planar area")
		}
	}
}

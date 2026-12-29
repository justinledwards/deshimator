package lab

import (
	p "deshimator/policy"
	"fmt"
	"os"
	"path/filepath"
)

type Forests struct{ Source, Unsigned, Full p.Model }

func Load(dir string) (Forests, error) {
	var f Forests
	for i, m := range []*p.Model{&f.Source, &f.Unsigned, &f.Full} {
		a := []int{8, 19, p.Inputs}[i]
		b, e := os.ReadFile(filepath.Join(dir, fmt.Sprintf("policy-%02d.bin", a)))
		if e != nil {
			return f, e
		}
		*m, e = p.Decode(b)
		if e != nil {
			return f, e
		}
	}
	return f, nil
}

// Choices never sees any unobserved outcome. Diagnostic-only oracle
// selection and stock replays are handled separately in Score.
func (f Forests) Choices(c p.Context, probe p.Outcome) map[string]int {
	choices := map[string]int{"probe": 0, "rule": p.Heuristic(c, probe), "source": f.Source.Rank(c, probe)[0], "unsigned": f.Unsigned.Rank(c, probe)[0], "learned": f.Full.Rank(c, probe)[0]}
	for i := 1; i < p.Count; i++ {
		a := 0
		if p.Eligible(c, probe) {
			a = i
		}
		choices["fixed-"+p.Names[i]] = a
	}
	return choices
}

type Selection struct {
	Action, Kept, Attempts int
	WallMS                 float64
	Late                   bool
}
type Comparison struct {
	ID   string
	Runs map[string]Selection
}

func Select(r p.Row, action int, capMS float64) Selection {
	y := r.Outcomes[0]
	result := Selection{Action: action, WallMS: r.Context.PrepMS + y.Cost(), Attempts: 1}
	if result.WallMS > capMS {
		result.Late = true
		result.Kept = -99
		return result
	}
	if action != 0 {
		z := r.Outcomes[action]
		result.Attempts++
		result.WallMS += z.Cost()
		result.Late = result.WallMS > capMS
		if !result.Late && p.Better(r.Context, z, y) {
			result.Kept = action
		}
	}
	return result
}
func (f Forests) Score(r p.Row, capMS float64) Comparison {
	c := Comparison{r.ID, map[string]Selection{}}
	x := r.Context
	y := r.Outcomes[0]
	for name, a := range f.Choices(x, y) {
		c.Runs[name] = Select(r, a, capMS)
	}
	best := Select(r, 0, capMS)
	for i, z := range r.Outcomes {
		if z.Action == -1 {
			a := Selection{Action: -1, Kept: i, Attempts: 1, WallMS: z.Cost()}
			if a.WallMS > capMS {
				a.Late = true
				a.Kept = -99
			}
			c.Runs["stock3"] = a
		} else if z.Action == -2 {
			c.Runs["qem"] = Selection{Action: -2, Kept: i, Attempts: 1, WallMS: z.Cost()}
		} else {
			a := Selection{Action: i, Kept: i, Attempts: 1, WallMS: z.Cost()}
			c.Runs["direct-"+p.Names[i]] = a
			if i != 0 && p.Eligible(x, y) {
				trial := Select(r, i, capMS)
				if !trial.Late && p.Better(x, z, r.Outcomes[best.Kept]) {
					best = trial
				}
			}
		}
	}
	c.Runs["oracle"] = best
	return c
}

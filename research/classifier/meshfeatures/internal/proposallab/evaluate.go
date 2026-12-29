package proposallab

import (
	"fmt"
	"slices"

	"meshfeatures/forest"
	"meshfeatures/proposal"
)

var labels = proposal.Classes()

const Other = proposal.Analytic
const Generic = K - 2

type Counts struct {
	N             int                       `json:"n"`
	Correct       int                       `json:"correct"`
	FalseSpecific int                       `json:"specializedOnFreeformOrAmbiguous"`
	WrongFamily   int                       `json:"wrongSpecialistOnStructured"`
	Deferred      int                       `json:"genericOnStructured"`
	Confusion     [K][K]int                 `json:"trueByFirst"`
	Common        [Other + 1][Other + 1]int `json:"commonTrueByFirst"`
	CommonCorrect int                       `json:"commonCorrect"`
	Macro         float64                   `json:"macroF1"`
	CommonMacro   float64                   `json:"commonMacroF1"`
}

func (c *Counts) add(y, z int) {
	c.N++
	c.Confusion[y][z]++
	a, b := min(y, Other), min(z, Other)
	c.Common[a][b]++
	if a == b {
		c.CommonCorrect++
	}
	switch {
	case y == z:
		c.Correct++
	case z < Generic && y >= Generic:
		c.FalseSpecific++
	case z < Generic:
		c.WrongFamily++
	case y < Generic:
		c.Deferred++
	}
}

func f1(n int, cell func(i, j int) int) float64 {
	f := 0.
	for i := range n {
		tot := 0
		for j := range n {
			tot += cell(i, j) + cell(j, i)
		}
		if tot > 0 {
			f += float64(2*cell(i, i)) / float64(tot)
		}
	}
	return f / float64(n)
}

func (c *Counts) finish() {
	c.Macro = f1(K, func(i, j int) int { return c.Confusion[i][j] })
	c.CommonMacro = f1(Other+1, func(i, j int) int { return c.Common[i][j] })
}

type Priority struct {
	Total         int `json:"prioritized"`
	Correct       int `json:"correct"`
	FalseSpecific int `json:"specializedOnFreeformOrAmbiguous"`
	WrongFamily   int `json:"wrongSpecialistOnStructured"`
}

type Summary struct {
	Tuned            Counts            `json:"tunedResidual"`
	PriorityThenFits Counts            `json:"priorityElseTunedResidual"`
	TunedWins        int               `json:"commonWinsVsTunedResidual"`
	TunedLosses      int               `json:"commonLossesVsTunedResidual"`
	PriorityByClass  [K][K]int         `json:"priorityConfusion"`
	TrialByClass     [K]int            `json:"topTwoByClass"`
	First            Counts            `json:"ranker"`
	Old              Counts            `json:"mappedOriginal"`
	Fits             Counts            `json:"residualFirst"`
	TopTwo           int               `json:"topTwo"`
	TopThree         int               `json:"topThree"`
	PerClassThree    [K]int            `json:"topThreeByClass"`
	Priority         Priority          `json:"priority"`
	CommonWins       int               `json:"commonWinsVsResidual"`
	CommonLosses     int               `json:"commonLossesVsResidual"`
	PriorityWins     int               `json:"priorityCommonWinsVsResidual"`
	PriorityLosses   int               `json:"priorityCommonLossesVsResidual"`
	Flips            int               `json:"changedFirstVsPrimary"`
	PriorityFlips    int               `json:"changedPriorityVsPrimary"`
	Law              map[string][K]int `json:"firstCountsByGenerator"`
}
type Results struct {
	Classes   []string            `json:"classes"`
	Common    []string            `json:"commonClasses"`
	Sources   []Manifest          `json:"sources"`
	Limits    [Other]float64      `json:"tunedRMSLimits"`
	Tolerance float64             `json:"normalizedResidualTolerance"`
	Views     map[string]*Summary `json:"views"`
}

// The original labels describe features and surfaces together. Map them to
// solver families using their most favorable available residuals.
func mapRole(role string, f [Other]float64, tol float64) int {
	switch role {
	case "bore":
		return 1
	case "chamfer":
		if f[0] <= f[2]+1e-8 {
			return 0
		}
		return 2
	case "fillet":
		if min(f[1], f[4]) > tol {
			return 5
		}
		if f[1] <= f[4]+1e-8 {
			return 1
		}
		return 4
	}
	return slices.Index(labels, role)
}
func Evaluate(rows []Row, ms []Manifest, r *proposal.Ranker, tol float64, limits [Other]float64) (*Results, error) {
	out := &Results{labels, append(slices.Clone(labels[:Other]), "other"), ms, limits, tol, map[string]*Summary{}}
	prior := forest.DefaultCompact()
	primary := map[uint64]proposal.Ranking{}
	for _, row := range rows {
		name := viewName(row.View)
		s := out.Views[name]
		if s == nil {
			s = &Summary{Law: map[string][K]int{}}
			out.Views[name] = s
		}
		rank, e := r.RankPatch(row.X, row.Triangles)
		if e != nil {
			return nil, e
		}
		y := row.Y
		z := slices.Index(labels, rank.Ranked[0].Family)
		f, e := proposal.Fits(row.X)
		if e != nil {
			return nil, e
		}
		res := slices.Index(labels, proposal.ResidualFirst(f, tol))
		v, e := prior.Predict(row.X[:len(prior.Features)])
		if e != nil {
			return nil, e
		}
		s.First.add(y, z)
		s.Old.add(y, mapRole(v.Label, f, tol))
		s.Fits.add(y, res)
		tuned := TunedResidual(f, limits)
		s.Tuned.add(y, tuned)
		if rank.Prioritize {
			s.PriorityThenFits.add(y, z)
			s.PriorityByClass[y][z]++
		} else {
			s.PriorityThenFits.add(y, tuned)
		}
		tunedOK := min(y, Other) == min(tuned, Other)
		l := s.Law[row.Law]
		l[z]++
		s.Law[row.Law] = l
		for i, h := range rank.Ranked[:3] {
			if h.Family == labels[y] && h.Votes > 0 {
				s.TopThree++
				s.PerClassThree[y]++
				if i < 2 {
					s.TopTwo++
					s.TrialByClass[y]++
				}
			}
		}
		ok, baseOK := min(y, Other) == min(z, Other), min(y, Other) == min(res, Other)
		if ok && !tunedOK {
			s.TunedWins++
		}
		if tunedOK && !ok {
			s.TunedLosses++
		}
		if ok && !baseOK {
			s.CommonWins++
		}
		if !ok && baseOK {
			s.CommonLosses++
		}
		if rank.Prioritize {
			s.Priority.Total++
			if z == y {
				s.Priority.Correct++
			} else if y >= Generic {
				s.Priority.FalseSpecific++
			} else {
				s.Priority.WrongFamily++
			}
			if ok && !baseOK {
				s.PriorityWins++
			}
			if !ok && baseOK {
				s.PriorityLosses++
			}
		}
		key := sourceID(row.Y, row.Parent)
		if row.View == 0 {
			primary[key] = rank
		} else {
			v, found := primary[key]
			if !found {
				return nil, fmt.Errorf("missing primary")
			}
			if v.Ranked[0].Family != rank.Ranked[0].Family {
				s.Flips++
			}
			if v.Prioritize != rank.Prioritize {
				s.PriorityFlips++
			}
		}
	}
	for _, s := range out.Views {
		s.First.finish()
		s.Old.finish()
		s.Fits.finish()
		s.Tuned.finish()
		s.PriorityThenFits.finish()
	}
	return out, nil
}

// TuneResidual uses only the development parents before any transformed
// repeats. Find the per-primitive cutoff maximizing its one-vs-rest F1.
// Ties choose the smaller cutoff. The input is always the same RMS vector
// available to the learned ranker, including its refined torus seed.
func TuneResidual() ([Other]float64, error) {
	var t [Other]float64
	rows, _, err := Dataset(Development, false)
	if err != nil {
		return t, err
	}
	var best [Other]float64
	for _, cut := range []float64{.00005, .0001, .0002, .0003, .0004, .0005, .0007, .001, .0015, .002, .003, .005, .007, .01, .015, .02, .03, .05} {
		var counts [Other]int
		var hit [Other]int
		for _, r := range rows {
			f, e := proposal.Fits(r.X)
			if e != nil {
				return t, e
			}
			z := slices.Index(labels, proposal.ResidualFirst(f, .99))
			if z < Other && f[z] <= cut {
				counts[z]++
				if z == r.Y {
					hit[z]++
				}
			}
		}
		for i := range Other {
			score := float64(2*hit[i]) / float64(DevParents+counts[i])
			if score > best[i] {
				best[i] = score
				t[i] = cut
			}
		}
	}
	return t, nil
}

func TunedResidual(x, limits [Other]float64) int {
	z := slices.Index(labels, proposal.ResidualFirst(x, .99))
	if z >= Other || x[z] > limits[z] {
		return Generic
	}
	return z
}

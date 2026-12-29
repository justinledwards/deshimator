// Package proposal orders structural surface hypotheses. It never approves,
// substitutes or edits geometry. A caller must independently fit and check
// every proposed family, retaining its measured fallback.
package proposal

import (
	"fmt"
	"math"
	"slices"

	"meshfeatures"
	"meshfeatures/forest"
)

const Families = 10
const Analytic = 5

var schema = meshfeatures.ProposalNames()

// Vector is the exact input to the structural forest, computed from the
// unmodified PatchProbe descriptor by Inputs. Preserve the original when
// comparing with the role classifier or the deterministic fits.
type Vector [54]float64

// Inputs suppresses poorly conditioned fits for classification only. The
// existing solver can abandon a divergent update in some tangent frames
// and return a large residual in others. Treat both as unsupported. On a
// flat patch the smallest normal eigenvector is not uniquely determined.
func Inputs(raw []float64) (Vector, error) {
	var x Vector
	if len(raw) != len(x) {
		return x, fmt.Errorf("expected %d proposal features", len(x))
	}
	for i, v := range raw {
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return x, fmt.Errorf("non-finite evidence")
		}
		x[i] = v
	}
	if x[9] > .02 {
		x[9] = 1
		x[27] = 0
	}
	if x[10] > .02 {
		x[10] = 1
	}
	if x[2] < 1e-7 && x[5] < 1e-7 {
		x[4], x[9], x[10], x[11], x[12] = 1, 1, 1, 1, 1
		x[23], x[25], x[26], x[27] = 0, 0, 0, 0
		for j := 28; j < len(x); j++ {
			x[j] = 0
		}
		x[32] = 1
	}
	return x, nil
}

func Classes() []string {
	return []string{"plane", "cylinder", "cone", "sphere", "torus", "rolling_fillet", "ruled", "loft", "freeform", "ambiguous"}
}

// Fits returns normalized, area-weighted vertex RMS in the order of the
// first five classes. A missing/singular or very poor fit is encoded as 1.
// These are diagnostics, never distance bounds or geometric certificates.
func Fits(x []float64) ([Analytic]float64, error) {
	return meshfeatures.ProposalFits(x)
}

type Hypothesis struct {
	Family string  `json:"family"`
	Votes  uint16  `json:"votes"`
	Share  float64 `json:"share"`
}
type Ranking struct {
	// False indicates insufficient evidence to prioritize a specialized fit.
	// Keep all hypotheses available in either case.
	Prioritize bool                 `json:"prioritize"`
	Ranked     [Families]Hypothesis `json:"ranked"`
}

// Ranker is immutable after construction and safe for concurrent inference.
type Ranker struct{ model *forest.CompactForest }

// New requires exact descriptor and label order. Treat model as read-only.
func New(model *forest.CompactForest) (*Ranker, error) {
	if model == nil || !slices.Equal(model.Classes, Classes()) || !slices.Equal(model.Features, schema) {
		return nil, fmt.Errorf("incompatible proposal model schema")
	}
	return &Ranker{model: model}, nil
}

// Rank sorts uncalibrated tree votes. Ties favor generic alternatives,
// then plausible primitives, then nonprimitive specialists. A primitive
// with a poor fit loses a tie but retains its votes and position in the list.
// Zero votes do not support a hypothesis.
func (r *Ranker) Rank(x []float64) (Ranking, error) {
	var result Ranking
	if r == nil || r.model == nil {
		return result, fmt.Errorf("no proposal model")
	}
	var counts [Families]uint16
	v, err := Inputs(x)
	if err != nil {
		return result, err
	}
	n, err := r.model.CountVotes(v[:], counts[:])
	if err != nil {
		return result, err
	}
	fits, _ := Fits(x)
	var order [Families]int
	k := 0
	for _, i := range [...]int{9, 8, 0, 1, 2, 3, 4, 5, 6, 7} {
		if i >= Analytic || fits[i] <= .02 {
			order[k] = i
			k++
		}
	}
	for i, d := range fits {
		if d > .02 {
			order[k] = i
			k++
		}
	}
	for pos, i := range order {
		v := counts[i]
		j := pos
		for j > 0 && result.Ranked[j-1].Votes < v {
			result.Ranked[j] = result.Ranked[j-1]
			j--
		}
		result.Ranked[j] = Hypothesis{r.model.Classes[i], v, float64(v) / float64(n)}
	}
	a := result.Ranked[0]
	i := slices.Index(r.model.Classes, a.Family)
	result.Prioritize = a.Share >= .8 && i < Families-2 && (i >= Analytic || fits[i] <= .02)
	return result, nil
}

// RankPatch also suppresses priority for patches with too few triangles
// for the curved hypotheses, leaving the vote counts unchanged.
func (r *Ranker) RankPatch(x []float64, triangles int) (Ranking, error) {
	if triangles < 1 {
		return Ranking{}, fmt.Errorf("expected positive patch size")
	}
	v, err := r.Rank(x)
	if triangles < 6 {
		v.Prioritize = false
	}
	return v, err
}

// ResidualFirst is a deterministic comparison. Among near-tied candidates
// it prefers a simpler fit. Distances are fractions of the patch RMS radius.
// The threshold controls ordering only, never solver acceptance.
func ResidualFirst(fit [Analytic]float64, tolerance float64) string {
	best := math.Inf(1)
	for _, d := range fit {
		best = min(best, d)
	}
	if best > tolerance {
		return "freeform"
	}
	for _, i := range []int{0, 3, 1, 2, 4} {
		if fit[i] <= best*1.12+1e-8 && fit[i] <= tolerance {
			return Classes()[i]
		}
	}
	return "freeform"
}

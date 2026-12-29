// Package forest provides standalone, dependency-free inference for the
// mesh patch classifier. It has no dependency on a particular mesher.
package forest

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"math"
	"slices"
	"sync"
)

// Node is [column, threshold, left, right]. A leaf is [-1,0,class,0].
type Node [4]float64
type Tree []Node

type Forest struct {
	Version  int      `json:"version"`
	Features []string `json:"features"`
	Classes  []string `json:"classes"`
	Trees    []Tree   `json:"trees"`
}

type Prediction struct {
	Label string `json:"label"`
	// Vote is the fraction of trees choosing Label, not a calibrated probability.
	Vote float64 `json:"vote"`
}

//go:embed model.json
var bundled []byte

// Default returns the bundled model. Callers must treat it as read-only.
func Default() *Forest { return loadDefault() }

var loadDefault = sync.OnceValue(func() *Forest {
	f, err := Load(bundled)
	if err != nil {
		panic(err)
	}
	return f
})

// Load decodes and validates an exported forest. Forward-only child
// indices guarantee prediction terminates even on an untrusted file.
func Load(data []byte) (*Forest, error) {
	var f Forest
	if err := json.Unmarshal(data, &f); err != nil {
		return nil, err
	}
	if err := f.Validate(); err != nil {
		return nil, err
	}
	return &f, nil
}

// Validate checks a model built in memory. Forests loaded by Load have
// already been checked. Treat a validated forest as immutable during use.
func (f *Forest) Validate() error {
	if f == nil || f.Version != 1 || len(f.Classes) < 2 || len(f.Features) == 0 || len(f.Trees) == 0 {
		return fmt.Errorf("unsupported or empty forest")
	}
	integer := func(x float64, lo, hi int) bool { return x >= float64(lo) && x < float64(hi) && math.Trunc(x) == x }
	for i, t := range f.Trees {
		if len(t) == 0 {
			return fmt.Errorf("empty tree %d", i)
		}
		for j, n := range t {
			if n[0] == -1 && integer(n[2], 0, len(f.Classes)) {
				continue
			}
			if math.IsNaN(n[1]) || math.IsInf(n[1], 0) || !integer(n[0], 0, len(f.Features)) || !integer(n[2], j+1, len(t)) || !integer(n[3], j+1, len(t)) {
				return fmt.Errorf("invalid tree %d node %d", i, j)
			}
		}
	}
	return nil
}

// Votes returns per-class vote counts, in the order specified by Classes.
func (f *Forest) Votes(features []float64) ([]int, error) {
	if len(features) != len(f.Features) {
		return nil, fmt.Errorf("expected %d features, got %d", len(f.Features), len(features))
	}
	for _, v := range features {
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return nil, fmt.Errorf("non-finite input")
		}
	}
	counts := make([]int, len(f.Classes))
	for _, tree := range f.Trees {
		i := 0
		for {
			n := tree[i]
			if n[0] < 0 {
				counts[int(n[2])]++
				break
			}
			i = int(n[2])
			if features[int(n[0])] > n[1] {
				i = int(n[3])
			}
		}
	}
	return counts, nil
}

func (f *Forest) Predict(features []float64) (Prediction, error) {
	v, err := f.Votes(features)
	if err != nil {
		return Prediction{}, err
	}
	best := slices.Max(v)
	return Prediction{Label: f.Classes[slices.Index(v, best)], Vote: float64(best) / float64(len(f.Trees))}, nil
}

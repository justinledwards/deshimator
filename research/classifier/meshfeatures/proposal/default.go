package proposal

import (
	_ "embed"
	"sync"

	"meshfeatures"
	"meshfeatures/forest"
)

//go:embed structural.mfc
var weights []byte

var load = sync.OnceValues(func() (*Ranker, error) {
	f, err := forest.LoadCompact(weights)
	if err != nil {
		return nil, err
	}
	return New(f)
})

// Default returns the independently trained structural proposer. Neither
// constructing nor using it changes meshfeatures.Analyze or the role model.
func Default() (*Ranker, error) { return load() }

type Evidence struct {
	Ranking
	// RMS order is plane, cylinder, cone, sphere, torus.
	RMS [Analytic]float64 `json:"normalizedRMS"`
}

// Inspect evaluates one patch against the shared mesh topology. A tiny
// patch keeps the suggestions without prioritizing a specialist.
func (r *Ranker) Inspect(probe *meshfeatures.PatchProbe, faces []int) (Evidence, error) {
	x, e := probe.Measure(faces)
	if e != nil {
		return Evidence{}, e
	}
	rank, e := r.RankPatch(x, len(faces))
	if e != nil {
		return Evidence{}, e
	}
	fits, e := Fits(x)
	return Evidence{rank, fits}, e
}

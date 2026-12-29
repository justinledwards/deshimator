package proposallab

import (
	"fmt"
	"math/rand/v2"
	"slices"

	"meshfeatures"
)

// The poses for the primary study are fixed. These are paired robustness
// checks with identical parent IDs, excluded from all training and tuning.
var stressViews = [...]string{"reordered", "diagonal_flip", "linear_subdivision"}

func viewName(i int) string {
	if i < len(views) {
		return views[i]
	}
	return stressViews[i-len(views)]
}

func permuteTriangles(idx []int, seed uint64) []int {
	ix := slices.Clone(idx)
	r := rand.New(rand.NewPCG(8137291, seed))
	r.Shuffle(len(ix)/3, func(i, j int) {
		for k := range 3 {
			a, b := 3*i+k, 3*j+k
			ix[a], ix[b] = ix[b], ix[a]
		}
	})
	return ix
}

// Only valid for the generator's paired triangles before reflection.
// The same samples now interpolate a slightly different curved surface.
func swapDiagonals(idx []int) []int {
	ix := make([]int, 0, len(idx))
	for i := 0; i < len(idx); i += 6 {
		a, b, c, d := idx[i], idx[i+1], idx[i+2], idx[i+5]
		ix = append(ix, b, c, d, b, d, a)
	}
	return ix
}

// Midpoints are shared, with no smoothing or projection back onto the
// continuous source. The piecewise linear surface is unchanged.
func subdivide(p []float64, idx []int) ([]float64, []int) {
	v := slices.Clone(p)
	ix := make([]int, 0, len(idx)*4)
	midpoints := make(map[[2]int]int)
	mid := func(a, b int) int {
		edge := [2]int{min(a, b), max(a, b)}
		if j, ok := midpoints[edge]; ok {
			return j
		}
		j := len(v) / 3
		for k := range 3 {
			v = append(v, .5*(p[3*a+k]+p[3*b+k]))
		}
		midpoints[edge] = j
		return j
	}
	for i := 0; i < len(idx); i += 3 {
		a, b, c := idx[i], idx[i+1], idx[i+2]
		ab, bc, ca := mid(a, b), mid(b, c), mid(c, a)
		ix = append(ix, a, ab, ca, ab, b, bc, ca, bc, c, ab, bc, ca)
	}
	return v, ix
}

func Stress() ([]Row, []Manifest, error) {
	base, ms, err := Dataset(Challenge, false)
	if err != nil {
		return nil, nil, err
	}
	n := len(base)
	rows := make([]Row, n*(1+len(stressViews)))
	copy(rows, base)
	errs := make([]error, n)
	parallel(n, func(i int) {
		b := base[i]
		p, idx, _ := Sample(Challenge, b.Y, b.Parent, 0)
		for j := range stressViews {
			q, ix := p, idx
			switch j {
			case 0:
				ix = permuteTriangles(idx, sourceID(b.Y, b.Parent))
			case 1:
				ix = swapDiagonals(idx)
			case 2:
				q, ix = subdivide(p, idx)
			}
			s, e := meshfeatures.NewPatchProbe(q, ix, meshfeatures.Options{})
			if e != nil {
				errs[i] = e
				return
			}
			ids := make([]int, len(ix)/3)
			for k := range ids {
				ids[k] = k
			}
			x, e := s.Measure(ids)
			if e != nil {
				errs[i] = fmt.Errorf("%s: %w", stressViews[j], e)
				return
			}
			rows[n*(j+1)+i] = Row{len(ids), x, b.Y, len(views) + j, b.Parent, b.Law}
		}
	})
	for i, e := range errs {
		if e != nil {
			return nil, nil, fmt.Errorf("stress row %d: %w", i, e)
		}
	}
	return rows, ms, nil
}

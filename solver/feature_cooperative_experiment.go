// Private experiment: use direct path results as a spatial exclusion prior
// for feature-point allocation. No suppression of source triangles or paths.
package solver

import (
	"math"
	"sort"
)

type indexedFeatureSegment [2]Vec
type featureSegmentIndex struct {
	cell float64
	seg  []indexedFeatureSegment
	grid map[[3]int][]int
}

func (s featureSegmentIndex) key(p Vec) [3]int {
	return [3]int{int(math.Floor(p[0] / s.cell)), int(math.Floor(p[1] / s.cell)), int(math.Floor(p[2] / s.cell))}
}
func (s featureSegmentIndex) dist2(p Vec) float64 {
	q := s.key(p)
	d := math.Inf(1)
	for i := -2; i <= 2; i++ {
		for j := -2; j <= 2; j++ {
			for k := -2; k <= 2; k++ {
				for _, v := range s.grid[[3]int{q[0] + i, q[1] + j, q[2] + k}] {
					e := s.seg[v]
					d = min(d, pointLineDistance2(p, e[0], e[1]))
				}
			}
		}
	}
	return d
}

// Chord representation only if every source vertex is within .025mm.
func compactFeaturePaths(paths []FeatureStraightPath) []FeatureStraightPath {
	out := make([]FeatureStraightPath, len(paths))
	for i, p := range paths {
		out[i] = p
		if len(p.Points) < 3 {
			continue
		}
		a, b := p.Points[0], p.Points[len(p.Points)-1]
		good := true
		for _, q := range p.Points {
			if pointLineDistance2(q, a, b) > .025*.025 {
				good = false
				break
			}
		}
		if good {
			out[i] = FeatureStraightPath{[]Vec{a, b}, norm(sub(b, a))}
		}
	}
	return out
}
func newFeatureSegmentIndex(paths []FeatureStraightPath, cell float64) featureSegmentIndex {
	s := featureSegmentIndex{cell: cell, grid: map[[3]int][]int{}}
	for _, p := range paths {
		for i := 1; i < len(p.Points); i++ {
			a, b := p.Points[i-1], p.Points[i]
			id := len(s.seg)
			s.seg = append(s.seg, indexedFeatureSegment{a, b})
			n := max(1, int(math.Ceil(norm(sub(b, a))/(cell*.5))))
			var prev [3]int
			for j := 0; j <= n; j++ {
				k := s.key(add(a, mul(sub(b, a), float64(j)/float64(n))))
				if j == 0 || k != prev {
					s.grid[k] = append(s.grid[k], id)
					prev = k
				}
			}
		}
	}
	return s
}
func residualFeatureSeeds(r *FeatureSearchResult, pools map[string][]FeatureSeed, budget int) {
	paths := append(compactFeaturePaths(r.StraightPaths), compactFeaturePaths(r.PlanePaths)...)
	ix := newFeatureSegmentIndex(paths, .25)
	for _, name := range []string{"dyadic", "linear"} {
		p := pools[name]
		// Evaluate each ranked candidate once against both direct detectors.
		near := make([]float64, len(p))
		for i, x := range p {
			near[i] = ix.dist2(x.P)
		}
		for _, tol := range []float64{.025, .10, .25} {
			tag := map[float64]string{.025: "025", .10: "10", .25: "25"}[tol]
			var uncovered, covered []FeatureSeed
			for i, x := range p {
				if near[i] > tol*tol {
					uncovered = append(uncovered, x)
				} else {
					covered = append(covered, x)
				}
			}
			// Preserve 10% of the highest-ranked covered candidates as a conservative
			// reserve for close separate features; expose hard-filter variant as well.
			for _, reserve := range []int{0, budget / 10} {
				name2 := name + "-residual-" + tag
				if reserve > 0 {
					name2 += "-reserve"
				}
				nc := min(reserve, len(covered))
				nu := min(budget-nc, len(uncovered))
				out := append([]FeatureSeed{}, uncovered[:nu]...)
				out = append(out, covered[:nc]...)
				if len(out) < budget {
					out = append(out, uncovered[nu:min(len(uncovered), nu+budget-len(out))]...)
				}
				if len(out) < budget {
					out = append(out, covered[nc:min(len(covered), nc+budget-len(out))]...)
				}
				sort.SliceStable(out, func(i, j int) bool { return out[i].Score > out[j].Score })
				r.Seeds[name2] = out
			}
		}
	}
}

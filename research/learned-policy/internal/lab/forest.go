package lab

import (
	"fmt"
	"math"
	"math/rand/v2"
	"slices"
	"sort"

	p "deshimator/policy"
)

type vector [p.Count - 1]float64

func value(c p.Context, y p.Outcome) float64 {
	if !y.Exact {
		return -4
	}
	v := 0.
	if y.TopologyOK {
		v += 1
	}
	if y.Safe {
		v += 3
	}
	if y.Strict() {
		v += 9
	}
	return v - 1.6*math.Log1p(min(15., p.Loss(c, y)))
}
func reward(r p.Row) vector {
	base := r.Outcomes[0]
	score := value(r.Context, base)
	var gains vector
	for i := range gains {
		y := r.Outcomes[i+1]
		// Only a measured improvement can replace the common reference.
		// Count work rather than teaching noisy host timings.
		gains[i] = max(0., value(r.Context, y)-score) - .022*math.Log1p(float64(y.Seen)/100000+float64(y.Controls)/2000)
	}
	return gains
}

// Multi-output regression trees share partitions between all six follow-ups.
// No IDs, generator names or future outcomes enter the inference vector.
func Fit(rows []p.Row, columns int) (p.Model, error) {
	var x []p.X
	var y []vector
	for _, r := range rows {
		if r.Split != "train" || len(r.Outcomes) != p.Count {
			return nil, fmt.Errorf("training rows only")
		}
		for i, v := range r.Outcomes {
			if v.Action != i {
				return nil, fmt.Errorf("missing action")
			}
		}
		if !p.Eligible(r.Context, r.Outcomes[0]) {
			continue
		}
		x = append(x, p.Evidence(r.Context, r.Outcomes[0]))
		y = append(y, reward(r))
	}
	if len(x) < 10 || columns < 1 || columns > p.Inputs {
		return nil, fmt.Errorf("insufficient experiment data")
	}
	const minleaf = 3
	model := make(p.Model, 48)
	for i := range model {
		rng := rand.New(rand.NewPCG(523781, uint64(i)))
		var t []p.Node
		var grow func([]int, int)
		grow = func(a []int, depth int) {
			var total vector
			for _, k := range a {
				for j, s := range y[k] {
					total[j] += s
				}
			}
			at := len(t)
			t = append(t, p.Node{Feature: 255})
			for j, v := range total {
				t[at].Values[j] = float32(v / float64(len(a)))
			}
			if depth == 4 || len(a) < minleaf*2 {
				return
			}
			best, col, cut := 1e-9, -1, float32(0)
			for _, f := range rng.Perm(columns)[:min(7, columns)] {
				sort.Slice(a, func(i, j int) bool { return x[a[i]][f] < x[a[j]][f] })
				var left vector
				for n := 1; n <= len(a)-minleaf; n++ {
					for j, s := range y[a[n-1]] {
						left[j] += s
					}
					low, high := x[a[n-1]][f], x[a[n]][f]
					if n < minleaf || low >= high {
						continue
					}
					diff := 0.
					for j, v := range left {
						l, r := float64(n), float64(len(a)-n)
						d := v/l - (total[j]-v)/r
						diff += l * r / (l + r) * d * d
					}
					if diff > best {
						best, col, cut = diff, f, low+(high-low)*.5
						if cut >= high {
							cut = low
						}
					}
				}
			}
			if col < 0 {
				return
			}
			mid := 0
			for j, k := range a {
				if x[k][col] <= cut {
					a[mid], a[j] = a[j], a[mid]
					mid++
				}
			}
			t[at] = p.Node{Feature: uint8(col), Cut: cut}
			grow(a[:mid], depth+1)
			t[at].Right = uint16(len(t))
			grow(a[mid:], depth+1)
		}
		idx := rng.Perm(len(x))[:len(x)*9/10]
		slices.Sort(idx)
		grow(idx, 0)
		model[i] = t
	}
	return model, nil
}

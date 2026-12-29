package proposallab

import (
	"crypto/sha256"
	"fmt"
	"math/rand/v2"
	"runtime"
	"slices"
	"sort"
	"sync"

	"meshfeatures"
	"meshfeatures/forest"
	"meshfeatures/proposal"
)

const K = proposal.Families

type Row struct {
	Triangles int
	X         []float64
	Y         int
	View      int
	Parent    int
	Law       string
}

type Manifest struct {
	Split   string   `json:"split"`
	Seed    uint64   `json:"seed"`
	Parents int      `json:"parents"`
	Laws    []string `json:"laws"`
	Digest  string   `json:"cleanParentDigest"`
}

func parallel(n int, fn func(int)) {
	work := make(chan int)
	var wg sync.WaitGroup
	for range min(runtime.GOMAXPROCS(0), 4) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range work {
				fn(i)
			}
		}()
	}
	for i := range n {
		work <- i
	}
	close(work)
	wg.Wait()
}

// Sample provides the exact indexed patch used for a given evaluation row.
func Sample(split Split, kind, parent, view int) ([]float64, []int, []int) {
	s := create(split, kind, parent)
	p, idx := s.pose(view)
	return p, idx, s.faces
}

// Dataset(Expansion) concatenates training sources, explicitly skipping
// all evaluation generators. Evaluations recreate earlier partitions only
// to check clean fingerprints. No features from those checks enter scoring.
func Dataset(split Split, transformed bool) ([]Row, []Manifest, error) {
	var rows []Row
	var manifests []Manifest
	seen := make(map[[32]byte]string)
	laws := map[string]bool{}
	for current := Training; current <= split; current++ {
		if split == Expansion && current != Training && current != Expansion {
			continue
		}
		n := [...]int{Parents, DevParents, TestParents, 600, TestParents}[current] * K
		name := [...]string{"training", "development", "holdout", "expansion", "challenge"}[current]
		m := Manifest{Split: name, Seed: seeds[current], Parents: n}
		for _, names := range lawNames {
			for _, law := range names[2*current : 2*current+2] {
				if laws[law] {
					return nil, nil, fmt.Errorf("reused generator %s", law)
				}
				laws[law] = true
				m.Laws = append(m.Laws, law)
			}
		}
		keys := make([][32]byte, n)
		errors := make([]error, n)
		count := 1
		if transformed && current != Training && current != Expansion {
			count = len(views)
		}
		emit := current == split || split == Expansion && current == Training
		base := len(rows)
		if emit {
			rows = append(rows, make([]Row, n*count)...)
		}
		parallel(n, func(i int) {
			s := create(current, i%K, i/K)
			keys[i] = s.key
			if !emit {
				return
			}
			for v := range count {
				p, idx := s.pose(v)
				probe, e := meshfeatures.NewPatchProbe(p, idx, meshfeatures.Options{})
				if e != nil {
					errors[i] = e
					return
				}
				x, e := probe.Measure(s.faces)
				if e != nil {
					errors[i] = e
					return
				}
				rows[base+v*n+i] = Row{len(s.faces), x, s.kind, v, s.parent, s.law}
			}
		})
		sum := sha256.New()
		for i, key := range keys {
			if errors[i] != nil {
				return nil, nil, fmt.Errorf("%s row %d: %w", name, i, errors[i])
			}
			if seen[key] != "" {
				return nil, nil, fmt.Errorf("duplicate parent %s %d, previous %s hash %x", name, i, seen[key], key)
			}
			seen[key] = fmt.Sprintf("%s %d", name, i)
			sum.Write(key[:])
		}
		m.Digest = fmt.Sprintf("%x", sum.Sum(nil))
		manifests = append(manifests, m)
	}
	return rows, manifests, nil
}

type Config struct {
	Trees   int    `json:"trees"`
	Depth   int    `json:"maxDepth"`
	Minimum int    `json:"minLeaf"`
	Columns int    `json:"columnsPerSplit"`
	Seed    uint64 `json:"seed"`
}

// Bootstrap CART with weighted Gini impurity. Give hard negatives more
// influence, since assigning a specialized solver to an ambiguous patch
// is more costly than proposing a generic fallback. Unweighted tree votes.
func Train(data []Row, c Config) (*forest.Forest, error) {
	schema := meshfeatures.ProposalNames()
	if len(data) == 0 || c.Trees < 1 || c.Trees > 65535 || c.Depth < 1 || c.Depth > 20 || c.Columns < 1 || c.Columns > len(schema) || c.Minimum < 1 {
		return nil, fmt.Errorf("bad CART configuration")
	}
	data = slices.Clone(data)
	for i, r := range data {
		x, e := proposal.Inputs(r.X)
		if e != nil {
			return nil, e
		}
		data[i].X = x[:]
	}
	var usable []int
	for col := range schema {
		for _, r := range data[1:] {
			if r.X[col] != data[0].X[col] {
				usable = append(usable, col)
				break
			}
		}
	}
	weights := [K]int{2, 2, 2, 2, 2, 2, 2, 2, 3, 4}
	model := &forest.Forest{Version: 1, Features: schema, Classes: proposal.Classes(), Trees: make([]forest.Tree, c.Trees)}
	parallel(c.Trees, func(i int) {
		rng := rand.New(rand.NewPCG(c.Seed, uint64(i)))
		rows := make([]int, len(data))
		for j := range rows {
			rows[j] = rng.IntN(len(data))
		}
		var t forest.Tree
		var grow func([]int, int) int
		grow = func(a []int, depth int) int {
			var weight [K]int
			total := 0
			for _, k := range a {
				y := data[k].Y
				weight[y] += weights[y]
				total += weights[y]
			}
			best := slices.Max(weight[:])
			id := len(t)
			t = append(t, forest.Node{-1, 0, float64(slices.Index(weight[:], best)), 0})
			if depth >= c.Depth || best == total || len(a) < 2*c.Minimum {
				return id
			}
			ss := 0
			for _, n := range weight {
				ss += n * n
			}
			gain := float64(ss) / float64(total)
			col, threshold := -1, 0.
			for _, k := range rng.Perm(len(usable))[:min(c.Columns, len(usable))] {
				j := usable[k]
				sort.Slice(a, func(l, r int) bool { return data[a[l]].X[j] < data[a[r]].X[j] })
				var left [K]int
				l, r, sw := 0, ss, 0
				for q := 1; q <= len(a)-c.Minimum; q++ {
					y := data[a[q-1]].Y
					w := weights[y]
					l += w * (2*left[y] + w)
					r += w * (w - 2*(weight[y]-left[y]))
					sw += w
					left[y] += w
					if q < c.Minimum {
						continue
					}
					x, z := data[a[q-1]].X[j], data[a[q]].X[j]
					if z-x < 1e-8 {
						continue
					}
					g := float64(l)/float64(sw) + float64(r)/float64(total-sw)
					if g > gain+1e-8 {
						gain = g
						col = j
						threshold = x + (z-x)/2
					}
				}
			}
			if col < 0 {
				return id
			}
			mid := 0
			for j, k := range a {
				if data[k].X[col] <= threshold {
					a[j], a[mid] = a[mid], a[j]
					mid++
				}
			}
			l, r := grow(a[:mid], depth+1), grow(a[mid:], depth+1)
			t[id] = forest.Node{float64(col), threshold, float64(l), float64(r)}
			return id
		}
		grow(rows, 0)
		model.Trees[i] = t
	})
	return model, model.Validate()
}

package main

import (
	"deshimator/solver"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

type Metric struct {
	N      int
	Within []float64
}
type Row struct {
	Key, Mode, Selection string
	Seeds, Probes        int
	MS                   float64
	Mean, Worst          []float64
	Groups               map[string]Metric
}

func main() {
	b, _ := os.ReadFile(os.Args[1])
	var refs map[string]map[string][]solver.Vec
	if e := json.Unmarshal(b, &refs); e != nil {
		panic(e)
	}
	paths, _ := filepath.Glob(filepath.Join(os.Args[2], "*.json"))
	var rows []Row
	radii := []float64{.5, 1, 1.5}
	cell := 1.5
	key := func(p solver.Vec) [3]int {
		return [3]int{int(math.Floor(p[0] / cell)), int(math.Floor(p[1] / cell)), int(math.Floor(p[2] / cell))}
	}
	for _, path := range paths {
		raw, _ := os.ReadFile(path)
		var result solver.FeatureSearchResult
		if e := json.Unmarshal(raw, &result); e != nil || len(result.Seeds) == 0 {
			continue
		}
		k := strings.TrimSuffix(filepath.Base(path), "-"+result.Mode+".json")
		ref := refs[k]
		if len(ref) == 0 {
			continue
		}
		for method, seeds := range result.Seeds {
			rows0 := Row{Key: k, Mode: result.Mode, Selection: method, Seeds: len(seeds), Probes: result.Evaluations, MS: result.Milliseconds, Mean: make([]float64, 3), Worst: []float64{1, 1, 1}, Groups: map[string]Metric{}}
			grid := map[[3]int][]solver.Vec{}
			for _, s := range seeds {
				q := key(s.P)
				grid[q] = append(grid[q], s.P)
			}
			counted := 0
			for name, points := range ref {
				m := Metric{N: len(points), Within: make([]float64, 3)}
				if len(points) == 0 {
					continue
				}
				for _, p := range points {
					q := key(p)
					best := math.Inf(1)
					for i := -1; i <= 1; i++ {
						for j := -1; j <= 1; j++ {
							for l := -1; l <= 1; l++ {
								for _, s := range grid[[3]int{q[0] + i, q[1] + j, q[2] + l}] {
									d := (s[0]-p[0])*(s[0]-p[0]) + (s[1]-p[1])*(s[1]-p[1]) + (s[2]-p[2])*(s[2]-p[2])
									best = min(best, d)
								}
							}
						}
					}
					for i, r := range radii {
						if best <= r*r {
							m.Within[i]++
						}
					}
				}
				for i := range radii {
					m.Within[i] /= float64(m.N)
				}
				rows0.Groups[name] = m
				if name == "all-sharp" {
					continue
				}
				counted++
				for i := range radii {
					rows0.Mean[i] += m.Within[i]
					rows0.Worst[i] = min(rows0.Worst[i], m.Within[i])
				}
			}
			for i := range radii {
				rows0.Mean[i] /= float64(counted)
			}
			rows = append(rows, rows0)
		}
	}
	sort.Slice(rows, func(i, j int) bool {
		a, b := rows[i], rows[j]
		if a.Key != b.Key {
			return a.Key < b.Key
		}
		if a.Mode != b.Mode {
			return a.Mode < b.Mode
		}
		return a.Selection < b.Selection
	})
	b, _ = json.MarshalIndent(rows, "", "  ")
	os.WriteFile(os.Args[3], b, 0644)
	fmt.Println(len(rows), "comparisons")
}

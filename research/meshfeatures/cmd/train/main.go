// Command train regenerates the random forest from independently labeled
// procedural meshes. No input files, network, GPU or Python are needed.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"math/rand/v2"
	"meshfeatures"
	"meshfeatures/forest"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"sort"
	"strings"
	"sync"
)

type row struct {
	x []float64
	y int
}

func parallel(n int, fn func(int)) {
	work := make(chan int)
	var wg sync.WaitGroup
	for range min(runtime.GOMAXPROCS(0), 8) {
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

func dataset(count int, seed uint64, held bool) []row {
	data := make([]row, len(classes)*count)
	parallel(len(data), func(i int) {
		y := i % len(classes)
		s := sample{rng: rand.New(rand.NewPCG(seed, uint64(i))), held: held}
		s.generate(classes[y])
		x, err := meshfeatures.DescribePatch(s.p, s.idx, s.faces, meshfeatures.Options{})
		if err != nil {
			log.Fatalf("sample %d %s: %v", i, classes[y], err)
		}
		data[i] = row{x, y}
	})
	return data
}

// CART with bootstrap sampling, random feature subsets and Gini splits.
func train(data []row, seed uint64, trees int) *forest.Forest {
	f := &forest.Forest{Version: 1, Features: meshfeatures.FeatureNames(), Classes: classes, Trees: make([]forest.Tree, trees)}
	parallel(trees, func(i int) {
		rng := rand.New(rand.NewPCG(seed, uint64(i)))
		rows := make([]row, len(data))
		for j := range rows {
			rows[j] = data[rng.IntN(len(data))]
		}
		var tree forest.Tree
		var grow func([]row, int) int
		grow = func(rows []row, depth int) int {
			counts := make([]int, len(classes))
			for _, r := range rows {
				counts[r.y]++
			}
			peak := slices.Max(counts)
			id := len(tree)
			tree = append(tree, forest.Node{-1, 0, float64(slices.Index(counts, peak)), 0})
			if depth >= 14 || peak == len(rows) || len(rows) < 6 {
				return id
			}
			var sumSq int
			for _, v := range counts {
				sumSq += v * v
			}
			best := float64(sumSq) / float64(len(rows))
			feature := -1
			var threshold float64
			for _, col := range rng.Perm(len(f.Features))[:6] {
				sort.Slice(rows, func(i, j int) bool { return rows[i].x[col] < rows[j].x[col] })
				left := make([]int, len(classes))
				l, r := 0, sumSq
				for j := 1; j < len(rows)-1; j++ {
					y := rows[j-1].y
					l += 2*left[y] + 1
					r += 1 - 2*(counts[y]-left[y])
					left[y]++
					a, b := rows[j-1].x[col], rows[j].x[col]
					if j < 2 || b-a < 1e-10 {
						continue
					}
					score := float64(l)/float64(j) + float64(r)/float64(len(rows)-j)
					if score > best+1e-9 {
						best = score
						feature = col
						threshold = a + (b-a)/2
					}
				}
			}
			if feature < 0 {
				return id
			}
			cut := 0
			for j, s := range rows {
				if s.x[feature] <= threshold {
					rows[cut], rows[j] = rows[j], rows[cut]
					cut++
				}
			}
			a, b := grow(rows[:cut], depth+1), grow(rows[cut:], depth+1)
			tree[id] = forest.Node{float64(feature), threshold, float64(a), float64(b)}
			return id
		}
		grow(rows, 0)
		f.Trees[i] = tree
	})
	return f
}

type stats struct {
	Seed      uint64   `json:"seed"`
	TestSeed  uint64   `json:"testSeed"`
	Training  int      `json:"trainingPatches"`
	HeldOut   int      `json:"heldOutPatches"`
	Trees     int      `json:"trees"`
	Accuracy  float64  `json:"accuracy"`
	MacroF1   float64  `json:"macroF1"`
	Classes   []string `json:"classes"`
	Confusion [][]int  `json:"trueByPredicted"`
}

func main() {
	seed := flag.Uint64("seed", 37291, "training seed")
	trainN := flag.Int("train", 950, "training shapes per class")
	testSeed := flag.Uint64("test-seed", 80473, "independent evaluation seed")
	testN := flag.Int("test", 300, "held-out shapes per class")
	trees := flag.Int("trees", 48, "decision trees")
	out := flag.String("out", "forest/model.json", "exported forest")
	score := flag.String("metrics", "forest/metrics.json", "held-out metrics")
	compactOut := flag.String("compact-out", "", "compact model output (default: JSON output stem + .mfc)")
	flag.Parse()
	if *trainN < 1 || *testN < 1 || *trees < 1 {
		log.Fatal("positive sample and tree counts required")
	}
	if *seed == *testSeed {
		log.Fatal("choose separate seeds for training and evaluation")
	}
	data := dataset(*trainN, *seed, false)
	fmt.Printf("Training %d trees on %d patches\n", *trees, len(data))
	f := train(data, *seed+1, *trees)
	js, err := json.Marshal(f)
	if err != nil {
		log.Fatal(err)
	}
	f, err = forest.Load(js)
	if err != nil {
		log.Fatal(err)
	}
	compactPath := *compactOut
	if compactPath == "" {
		compactPath = strings.TrimSuffix(*out, filepath.Ext(*out)) + ".mfc"
	}
	for _, x := range []string{*out, *score} {
		if filepath.Clean(x) == filepath.Clean(compactPath) {
			log.Fatal("compact output must be separate")
		}
	}
	c, err := forest.CompileCompact(f)
	if err != nil {
		log.Fatal(err)
	}
	packed, err := forest.EncodeCompact(c)
	if err != nil {
		log.Fatal(err)
	}
	held := dataset(*testN, *testSeed, true)
	result := stats{Seed: *seed, TestSeed: *testSeed, Training: len(data), HeldOut: len(held), Trees: *trees, Classes: classes}
	for range classes {
		result.Confusion = append(result.Confusion, make([]int, len(classes)))
	}
	for _, r := range held {
		pred, err := f.Predict(r.x)
		if err != nil {
			log.Fatal(err)
		}
		k := slices.Index(classes, pred.Label)
		result.Confusion[r.y][k]++
		if r.y == k {
			result.Accuracy++
		}
	}
	result.Accuracy /= float64(len(held))
	for i, c := range classes {
		n := 0
		for j := range classes {
			n += result.Confusion[j][i]
		}
		result.MacroF1 += float64(2*result.Confusion[i][i]) / float64(n+*testN) / float64(len(classes))
		fmt.Printf("%-10s %v\n", c, result.Confusion[i])
	}
	fmt.Printf("Held-out accuracy %.3f%%, macro F1 %.4f, model %d bytes\n", 100*result.Accuracy, result.MacroF1, len(js))
	metrics, err := json.MarshalIndent(result, "", "  ")
	if err != nil {
		log.Fatal(err)
	}
	if err = os.WriteFile(*out, append(js, '\n'), 0644); err != nil {
		log.Fatal(err)
	}
	if err = os.WriteFile(compactPath, packed, 0644); err != nil {
		log.Fatal(err)
	}
	if err = os.WriteFile(*score, append(metrics, '\n'), 0644); err != nil {
		log.Fatal(err)
	}
}

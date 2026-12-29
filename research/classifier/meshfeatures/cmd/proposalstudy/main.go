// Command proposalstudy fits a separate proposal-only forest or scores
// already frozen weights. Train never generates any evaluation examples.
package main

import (
	"crypto/sha256"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"os"
	"path/filepath"

	"meshfeatures/forest"
	lab "meshfeatures/internal/proposallab"
	"meshfeatures/proposal"
)

type training struct {
	Extra   *lab.Manifest `json:"extraData,omitempty"`
	Config  lab.Config    `json:"config"`
	Data    lab.Manifest  `json:"data"`
	Compact int           `json:"bytesCompact"`
	JSON    int           `json:"bytesJSON"`
}
type report struct {
	SHA         string       `json:"modelSHA256"`
	Train       *training    `json:"training,omitempty"`
	Performance *lab.Results `json:"evaluation,omitempty"`
}

func check(e error) {
	if e != nil {
		log.Fatal(e)
	}
}
func main() {
	log.SetFlags(0)
	var c lab.Config
	flag.IntVar(&c.Trees, "trees", 24, "training tree count")
	flag.IntVar(&c.Depth, "depth", 12, "training depth limit")
	flag.IntVar(&c.Minimum, "leaf", 6, "minimum training rows per leaf")
	flag.IntVar(&c.Columns, "columns", 9, "variable columns per split")
	c.Seed = 791339
	mode := flag.String("mode", "", "train | dev | holdout | stress | train-v1 | holdout-v1")
	path := flag.String("model", "", "compact model path, written only in train mode")
	dump := flag.String("json", "", "optional JSON weights path in train mode")
	flag.Parse()
	if *path == "" || filepath.Ext(*path) != ".mfc" {
		log.Fatal("provide -model path.mfc")
	}
	var result report
	var packed []byte
	var err error
	switch *mode {
	case "train", "train-v1":
		if *dump != "" && filepath.Ext(*dump) != ".json" {
			log.Fatal("expected a .json weights path")
		}
		split := lab.Expansion
		if *mode == "train-v1" {
			split = lab.Training
			c.Trees = 36
		}
		rows, ms, e := lab.Dataset(split, false)
		check(e)
		f, e := lab.Train(rows, c)
		check(e)
		model, e := forest.CompileCompact(f)
		check(e)
		packed, err = forest.EncodeCompact(model)
		check(err)
		js, e := json.Marshal(f)
		check(e)
		js = append(js, '\n')
		if *dump != "" {
			check(os.WriteFile(*dump, js, 0644))
		}
		check(os.WriteFile(*path, packed, 0644))
		result.Train = &training{nil, c, ms[0], len(packed), len(js)}
		if split == lab.Expansion {
			result.Train.Extra = &ms[1]
		}
	case "dev", "holdout", "holdout-v1", "stress":
		packed, err = os.ReadFile(*path)
		check(err)
		f, e := forest.LoadCompact(packed)
		check(e)
		r, e := proposal.New(f)
		check(e)
		limits, e := lab.TuneResidual()
		check(e)
		split := lab.Development
		if *mode == "holdout" {
			split = lab.Challenge
		}
		if *mode == "holdout-v1" {
			if fmt.Sprintf("%x", sha256.Sum256(packed)) != "6878823323f90f87b2d9e0158e39143227e49e984a987c6c52e9044ea49d380c" {
				log.Fatal("round one is reserved for its frozen model")
			}
			split = lab.Holdout
		}
		var rows []lab.Row
		var ms []lab.Manifest
		if *mode == "stress" {
			rows, ms, e = lab.Stress()
		} else {
			rows, ms, e = lab.Dataset(split, true)
		}
		check(e)
		result.Performance, err = lab.Evaluate(rows, ms, r, .002, limits)
		check(err)
		s := result.Performance.Views["primary"]
		fmt.Fprintf(os.Stderr, "primary %d, top 1/2/3 %d/%d/%d, macro F1 %.6f, priority %d/%d correct\n", s.First.N, s.First.Correct, s.TopTwo, s.TopThree, s.First.Macro, s.Priority.Correct, s.Priority.Total)
		fmt.Fprintf(os.Stderr, "six-way correct, original %d, residual %d, tuned %d, ranker %d, priority else tuned %d\n", s.Old.CommonCorrect, s.Fits.CommonCorrect, s.Tuned.CommonCorrect, s.First.CommonCorrect, s.PriorityThenFits.CommonCorrect)
	default:
		log.Fatal("provide -mode train, dev, holdout or stress")
	}
	result.SHA = fmt.Sprintf("%x", sha256.Sum256(packed))
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	check(enc.Encode(result))
}

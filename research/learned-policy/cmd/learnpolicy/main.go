package main

import (
	"crypto/sha256"
	"fmt"
	"log"
	"os"
	"path/filepath"

	"deshimator/internal/lab"
	p "deshimator/policy"
)

func main() {
	if len(os.Args) != 3 {
		log.Fatal("usage: learnpolicy results/train.jsonl output-dir")
	}
	rows, e := lab.Read(os.Args[1])
	if e != nil {
		log.Fatal(e)
	}
	// Three ablations with identical row masks, seed and tree budget.
	for _, c := range []int{8, 19, p.Inputs} {
		m, e := lab.Fit(rows, c)
		if e != nil {
			log.Fatal(e)
		}
		b, e := m.MarshalBinary()
		if e != nil {
			log.Fatal(e)
		}
		path := filepath.Join(os.Args[2], fmt.Sprintf("policy-%02d.bin", c))
		if _, e = p.Decode(b); e != nil {
			log.Fatal(e)
		}
		if e = os.WriteFile(path, b, 0644); e != nil {
			log.Fatal(e)
		}
		fmt.Printf("%x  %s (%d bytes)\n", sha256.Sum256(b), filepath.Base(path), len(b))
	}
}

package main

import (
	"deshimator/internal/lab"
	"encoding/json"
	"flag"
	"log"
	"os"
)

func main() {
	cap := flag.Float64("ms", 1e10, "paired time cap on recorded milliseconds")
	flag.Parse()
	if flag.NArg() != 1 {
		log.Fatal("usage: compare [-ms N] results/test.jsonl")
	}
	f, e := lab.Load("policy")
	if e != nil {
		log.Fatal(e)
	}
	r, e := lab.Read(flag.Arg(0))
	if e != nil {
		log.Fatal(e)
	}
	enc := json.NewEncoder(os.Stdout)
	for _, x := range r {
		if e = enc.Encode(f.Score(x, *cap)); e != nil {
			log.Fatal(e)
		}
	}
}

package main

import (
	"deshimator/solver"
	"encoding/json"
	"fmt"
	"os"
	"strconv"
	"time"
)

func main() {
	if len(os.Args) != 5 {
		panic("scan step rotation output")
	}
	s, e := solver.LoadScan(os.Args[1], 1)
	if e != nil {
		panic(e)
	}
	step, e := strconv.ParseFloat(os.Args[2], 64)
	if e != nil {
		panic(e)
	}
	rot, e := strconv.ParseFloat(os.Args[3], 64)
	if e != nil {
		panic(e)
	}
	start := time.Now()
	workers := 2
	if x := os.Getenv("FEATURE_WORKERS"); x != "" {
		w, e := strconv.Atoi(x)
		if e != nil || w < 1 || w > 3 {
			panic("FEATURE_WORKERS must be 1, 2 or 3")
		}
		workers = w
	}
	r := solver.FeatureSearchParallelStudy(s, 96, step, 1024, rot, workers)
	fmt.Println(len(r.StraightPaths), "straight paths", time.Since(start))
	for _, k := range []string{"dyadic-ranked", "normalized-half-ranked", "normalized-full-ranked"} {
		fmt.Println(k, r.ScaleCounts[k])
	}
	f, e := os.Create(os.Args[4])
	if e != nil {
		panic(e)
	}
	defer f.Close()
	if e = json.NewEncoder(f).Encode(r); e != nil {
		panic(e)
	}
}

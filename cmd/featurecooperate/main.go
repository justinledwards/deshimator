package main

import (
	"deshimator/solver"
	"encoding/json"
	"fmt"
	"os"
	"strconv"
)

func main() {
	if len(os.Args) != 5 {
		panic("scan step rotation output")
	}
	s, e := solver.LoadScan(os.Args[1], 1)
	if e != nil {
		panic(e)
	}
	step, _ := strconv.ParseFloat(os.Args[2], 64)
	rot, _ := strconv.ParseFloat(os.Args[3], 64)
	r := solver.FeatureSearchCooperativeStudy(s, 96, step, 1024, rot)
	fmt.Printf("%.1fms %d variants\n", r.Milliseconds, len(r.Seeds))
	f, e := os.Create(os.Args[4])
	if e != nil {
		panic(e)
	}
	defer f.Close()
	json.NewEncoder(f).Encode(r)
}

package main

import (
	"deshimator/solver"
	"encoding/json"
	"fmt"
	"os"
	"strconv"
)

func main() {
	if len(os.Args) != 4 {
		panic("scan step output")
	}
	s, e := solver.LoadScan(os.Args[1], 1)
	if e != nil {
		panic(e)
	}
	step, e := strconv.ParseFloat(os.Args[2], 64)
	if e != nil {
		panic(e)
	}
	r := solver.FeatureSearchWindows(s, "axis", 96, step, 1024)
	for k, v := range r.Windows {
		fmt.Println(k, len(v))
	}
	f, e := os.Create(os.Args[3])
	if e != nil {
		panic(e)
	}
	defer f.Close()
	if e = json.NewEncoder(f).Encode(r); e != nil {
		panic(e)
	}
}

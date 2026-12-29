package main

import (
	"deshimator/solver"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
)

func main() {
	if len(os.Args) != 6 {
		panic("featurelab scan refs.json key step output")
	}
	scan, e := solver.LoadScan(os.Args[1], 1)
	if e != nil {
		panic(e)
	}
	b, e := os.ReadFile(os.Args[2])
	if e != nil {
		panic(e)
	}
	var refs map[string]map[string][]solver.Vec
	if e = json.Unmarshal(b, &refs); e != nil {
		panic(e)
	}
	step, _ := strconv.ParseFloat(os.Args[4], 64)
	dir := os.Args[5]
	os.MkdirAll(dir, 0755)
	for _, mode := range []string{"axis", "axis-adaptive", "latitude", "golden", "mixed"} {
		rot, _ := strconv.ParseFloat(os.Getenv("FEATURE_ROTATION"), 64)
		r := solver.FeatureSearchRotated(scan, mode, 96, step, 1024, rot)
		raw, _ := json.Marshal(r)
		os.WriteFile(filepath.Join(dir, os.Args[3]+"-"+mode+".json"), raw, 0644)
		fmt.Printf("%s %s: %d planes %d probes %.0fms\n", os.Args[3], mode, r.Planes, r.Evaluations, r.Milliseconds)
	}
}

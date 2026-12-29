package main

import (
	"deshimator/solver"
	"encoding/json"
	"fmt"
	"os"
	"time"
)

func main() {
	if len(os.Args) != 4 {
		panic("scan mirror-report.json output")
	}
	s, e := solver.LoadScan(os.Args[1], 1)
	if e != nil {
		panic(e)
	}
	b, e := os.ReadFile(os.Args[2])
	if e != nil {
		panic(e)
	}
	var d struct{ Result solver.MirrorFeatureReport }
	if e = json.Unmarshal(b, &d); e != nil {
		panic(e)
	}
	var results []solver.MirrorPredictionReport
	for i := 0; i < 7; i++ {
		t := time.Now()
		r := solver.PredictMirrorCreases(s, d.Result.Plane, .025)
		fmt.Printf("graph %.2fms full trace %.2fms predicted+fallback %.2fms, %d/%d source predicted, fallback %d, exact=%v (%v)\n", r.GraphMS, r.FullTraceMS, r.PredictionMS+r.FallbackMS, r.Predicted, r.SourcePaths, r.FallbackCount, r.ExactGeometryEqual, time.Since(t))
		results = append(results, r)
	}
	f, e := os.Create(os.Args[3])
	if e != nil {
		panic(e)
	}
	defer f.Close()
	json.NewEncoder(f).Encode(results)
}

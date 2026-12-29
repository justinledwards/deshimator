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
		panic("feature search input JSON, native|rotated, output")
	}
	b, e := os.ReadFile(os.Args[1])
	if e != nil {
		panic(e)
	}
	var d solver.FeatureSearchResult
	if e = json.Unmarshal(b, &d); e != nil {
		panic(e)
	}
	if os.Args[2] == "rotated" {
		f := solver.MakeSectionFrame(solver.Vec{19, 31, 37})
		for _, ps := range [][]solver.FeatureStraightPath{d.StraightPaths, d.PlanePaths} {
			for i := range ps {
				for j, p := range ps[i].Points {
					for k := 0; k < 3; k++ {
						ps[i].Points[j][k] = f[0][k]*p[0] + f[1][k]*p[1] + f[2][k]*p[2] + float64(k+1)*4
					}
				}
			}
		}
	}
	t := time.Now()
	r := solver.FindFeatureReflection(d.StraightPaths, d.PlanePaths, .1)
	fmt.Printf("%v, %d pairs, %d strict, %.1f%% length, strict %.1f%%, %.2fms (%v)\n", r.Plane, len(r.Pairs), len(r.StrictPairs), 100*r.PairedLength/r.TotalLength, 100*r.StrictLength/r.TotalLength, r.Milliseconds, time.Since(t))
	f, e := os.Create(os.Args[3])
	if e != nil {
		panic(e)
	}
	defer f.Close()
	json.NewEncoder(f).Encode(struct {
		Result        solver.MirrorFeatureReport
		Crease, Plane []solver.FeatureStraightPath
	}{r, d.StraightPaths, d.PlanePaths})
}

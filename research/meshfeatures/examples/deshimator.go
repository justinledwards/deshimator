//go:build deshimator

// Run through check-deshimator.sh so Deshimator stays an optional dependency.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"os"

	"deshimator/solver"
	"meshfeatures"
)

func main() {
	in := flag.String("in", "", "input accepted by solver.LoadScan")
	tol := flag.Float64("tol", 0, "fit tolerance in mm (0 for automatic)")
	descriptors := flag.Bool("descriptors", false, "include forest input vectors in JSON")
	report := flag.Bool("json", false, "emit full report to stdout")
	flag.Parse()
	if *in == "" {
		log.Fatal("provide -in with a path to a mesh")
	}
	s, err := solver.LoadScan(*in, 1)
	if err != nil {
		log.Fatal(err)
	}
	r, err := meshfeatures.Analyze(s.Position, s.Index, meshfeatures.Options{Tolerance: *tol, KeepDescriptors: *descriptors})
	if err != nil {
		log.Fatal(err)
	}

	// For each original triangle i, look up its region and local shape.
	// The same indexing works for solver.Mesh before or after simplification.
	protected := 0
	for i, id := range r.FaceRegion {
		if id < 0 {
			continue
		}
		p := r.Regions[id]
		if p.Detail || p.Feature == "bore" || p.Feature == "fillet" || p.Feature == "chamfer" || r.Curvature[i].Shape == "saddle" {
			protected++
		}
	}
	fmt.Fprintf(os.Stderr, "%d triangles, %d regions, %d example preservation candidates\n", len(s.Index)/3, len(r.Regions), protected)
	for _, p := range r.Regions {
		if p.Feature == "bore" {
			fmt.Fprintf(os.Stderr, "#%d bore Ø%.4f mm, model %s (%.0f%% of votes)\n", p.ID, 2*p.Model.Radius, p.Prediction.Label, 100*p.Prediction.Vote)
		}
	}
	if *report {
		if err := json.NewEncoder(os.Stdout).Encode(r); err != nil {
			log.Fatal(err)
		}
	}
}

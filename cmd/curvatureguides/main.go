package main

import (
	"deshimator/solver"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"os"
)

func main() {
	in := flag.String("in", "", "raw input mesh")
	out := flag.String("out", "guides.json", "diagnostic and compact controls output")
	seeds := flag.Int("seeds", 48, "maximum interior seeds")
	tol := flag.Float64("tol", .00025, "relative spline held-out tolerance")
	flag.Parse()
	s, e := solver.LoadScan(*in, 1)
	if e != nil {
		log.Fatal(e)
	}
	r, e := solver.DiscoverCurvatureGuides(s, *seeds, *tol)
	if e != nil {
		log.Fatal(e)
	}
	b, e := json.Marshal(r)
	if e != nil {
		log.Fatal(e)
	}
	if e = os.WriteFile(*out, b, 0644); e != nil {
		log.Fatal(e)
	}
	fmt.Printf("%d guides from %d automatic seeds, %d smooth patches, %.1f ms\n", len(r.Guides), r.TracedSeeds, r.SmoothPatches, r.ElapsedMS)
}

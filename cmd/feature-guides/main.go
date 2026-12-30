package main

import (
	s "deshimator/solver"
	"encoding/json"
	"flag"
	"fmt"
	"os"
)

func main() {
	in := flag.String("in", "", "STL/OBJ/PLY/JSON scan")
	queries := flag.Int("queries", 0, "optional decision-branch queries (0 disables)")
	landmarks := flag.Int("landmarks", 0, "landmarks for optional decision branch")
	chains := flag.Bool("chains", false, "chain contraction for optional decision branch")
	router := flag.Bool("router", true, "enable bounded directional route-join stage")
	profile := flag.Bool("profile", false, "include wall-clock timing fields in JSON")
	pretty := flag.Bool("pretty", false, "indent JSON")
	flag.Parse()
	if *in == "" {
		fmt.Fprintln(os.Stderr, "-in is required")
		os.Exit(2)
	}
	m, e := s.LoadScan(*in, 1)
	if e != nil {
		fmt.Fprintln(os.Stderr, e)
		os.Exit(1)
	}
	cfg := s.DefaultFeatureRouteConfig()
	cfg.DisableRouter = !*router
	var r s.FeatureRoutesReport
	if *queries > 0 {
		r, e = s.ExtractFeatureGuidesWithDecision(m, cfg, *queries, *landmarks, *chains)
	} else {
		r, e = s.ExtractFeatureGuides(m, cfg)
	}
	if e != nil {
		fmt.Fprintln(os.Stderr, e)
		os.Exit(1)
	}
	if !*profile {
		// Deterministic geometry output: strip wall-clock timing fields.
		r.InputCheckMS, r.RouteGraphMS, r.ChainPrepMS = 0, 0, 0
		r.EvidenceMS, r.SectionMS, r.SmoothMS = 0, 0, 0
		r.RoutingMS, r.FitMS, r.TotalMS = 0, 0, 0
		if r.Decision != nil {
			d := *r.Decision
			d.InputCheckMS, d.GraphMS, d.LandmarkMS, d.ChainMS = 0, 0, 0, 0
			d.BaselineMS, d.BranchMS = 0, 0
			d.BaselineMedianUS, d.BranchMedianUS = 0, 0
			d.BaselineP95US, d.BranchP95US = 0, 0
			r.Decision = &d
		}
	}
	var enc *json.Encoder
	if *pretty {
		enc = json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
	} else {
		enc = json.NewEncoder(os.Stdout)
	}
	if e := enc.Encode(r); e != nil {
		fmt.Fprintln(os.Stderr, e)
		os.Exit(1)
	}
}

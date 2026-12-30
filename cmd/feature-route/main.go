package main

import (
	s "deshimator/solver"
	"encoding/json"
	"flag"
	"fmt"
	"os"
)

func main() {
	p := flag.String("in", "", "STL/OBJ")
	q := flag.Int("queries", 48, "candidate joins")
	l := flag.Int("landmarks", 4, "shared base-metric landmarks")
	c := flag.Bool("chains", false, "contract nonbranching strong components")
	flag.Parse()
	m, e := s.LoadScan(*p, 1)
	if e != nil {
		fmt.Fprintln(os.Stderr, e)
		os.Exit(1)
	}
	r, e := s.FeatureRouteDecisionWithChains(m, *q, *l, *c)
	if e != nil {
		fmt.Fprintln(os.Stderr, e)
		os.Exit(1)
	}
	if e = json.NewEncoder(os.Stdout).Encode(r); e != nil {
		fmt.Fprintln(os.Stderr, e)
		os.Exit(1)
	}
}

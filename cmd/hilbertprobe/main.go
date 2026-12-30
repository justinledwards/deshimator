package main

import (
	s "deshimator/solver"
	"encoding/json"
	"flag"
	"fmt"
	"os"
)

func main() {
	p := flag.String("in", "", "STL or OBJ")
	b := flag.Int("bits", 5, "grid log2 dimension (3..6)")
	n := flag.Int("samples", 10000, "reference area samples")
	flag.Parse()
	scan, e := s.LoadScan(*p, 1)
	if e != nil {
		fmt.Fprintln(os.Stderr, e)
		os.Exit(1)
	}
	r, e := s.HilbertProbe(scan, *b, *n)
	if e != nil {
		fmt.Fprintln(os.Stderr, e)
		os.Exit(1)
	}
	if e = json.NewEncoder(os.Stdout).Encode(r); e != nil {
		fmt.Fprintln(os.Stderr, e)
		os.Exit(1)
	}
}

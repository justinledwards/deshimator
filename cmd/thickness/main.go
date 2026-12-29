package main

import (
	"deshimator/solver"
	"encoding/json"
	"flag"
	"log"
	"os"
)

func main() {
	in := flag.String("in", "", "input mesh")
	flag.Parse()
	s, e := solver.LoadScan(*in, 1)
	if e != nil {
		log.Fatal(e)
	}
	r := solver.MeasureThickness(s, 4096)
	json.NewEncoder(os.Stdout).Encode(r)
}

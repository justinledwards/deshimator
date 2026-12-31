//go:build ignore

// Run against deshimator's newer primitive detector via the selected Go module.
package main

import (
	"deshimator/solver"
	"encoding/json"
	"math"
	"os"
)

func main() {
	s, e := solver.LoadScan(os.Args[1], 1)
	if e != nil {
		panic(e)
	}
	p := s.Position
	var d float64
	for i := 0; i < 3; i++ {
		lo, hi := p[i], p[i]
		for j := i; j < len(p); j += 3 {
			lo = math.Min(lo, p[j])
			hi = math.Max(hi, p[j])
		}
		d = math.Hypot(d, hi-lo)
	}
	g := solver.DetectAnalyticPrimitives(solver.Mesh{Position: p, Index: s.Index, Vertices: len(p) / 3, Triangles: len(s.Index) / 3}, 25, d*.00003)
	g.ElapsedMS = 0
	if err := json.NewEncoder(os.Stdout).Encode(g); err != nil {
		panic(err)
	}
}

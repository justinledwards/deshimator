package main

import (
	"deshimator/solver"
	"encoding/json"
	"fmt"
	"os"
)

func main() {
	b, _ := os.ReadFile(os.Args[1])
	var d struct {
		Vertices [][]float64
		Faces    [][]int
	}
	if e := json.Unmarshal(b, &d); e != nil {
		panic(e)
	}
	m := solver.Mesh{Vertices: len(d.Vertices), Triangles: len(d.Faces)}
	for _, p := range d.Vertices {
		m.Position = append(m.Position, p...)
	}
	for _, f := range d.Faces {
		m.Index = append(m.Index, f...)
	}
	s := solver.Scan{Position: m.Position, Index: m.Index}
	t := solver.TopologyOf(m.Position, m.Index)
	v := solver.Validate(s, nil, m)
	fmt.Printf("%+v intersections=%d\n", t, v.Crossings)
}

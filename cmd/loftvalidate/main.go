package main

import (
	"deshimator/solver"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"os"
	"time"
)

func main() {
	ref := flag.String("ref", "", "reference STL")
	in := flag.String("in", "", "candidate STL")
	out := flag.String("out", "loft-validation.json", "report")
	locations := flag.Bool("locations", false, "include crossing locations in source coordinates")
	full := flag.Bool("full", true, "intersection test")
	detail := flag.Int("detail", 25000, "independent distance samples")
	flag.Parse()
	t := time.Now()
	src, e := solver.LoadScan(*ref, 1)
	if e != nil {
		log.Fatal(e)
	}
	s, tr, e := solver.Normalize(src)
	if e != nil {
		log.Fatal(e)
	}
	m, e := solver.LoadScan(*in, 1)
	if e != nil {
		log.Fatal(e)
	}
	q := solver.Scan{Position: append([]float64(nil), m.Position...), Index: append([]int(nil), m.Index...)}
	for i := range q.Position {
		q.Position[i] = (q.Position[i] - tr.Center[i%3]) / tr.Scale
	}
	mesh := solver.Mesh{Position: q.Position, Index: q.Index, Vertices: len(q.Position) / 3, Triangles: len(q.Index) / 3}
	tp := solver.TopologyOf(mesh.Position, mesh.Index)
	fans, winding := solver.ManifoldFans(mesh.Index, mesh.Vertices)
	d := solver.ValidateDetail(s, mesh, *detail)
	var v solver.Validation
	if *full {
		v = solver.Validate(s, nil, mesh)
	}
	report := map[string]any{"input": solver.TopologyOf(s.Position, s.Index), "output": tp, "pinched": fans, "winding": winding, "crossings": v.Crossings, "crossingsChecked": *full, "areaP95": d.Area.P95 * tr.Scale, "reverseP95": d.ReverseArea.P95 * tr.Scale, "curvatureP95": d.HighCurvature.P95 * tr.Scale, "worstP95": d.WorstBins[0].Stats.P95 * tr.Scale, "elapsedMS": float64(time.Since(t).Microseconds()) / 1000}
	if *locations {
		report["crossingLocations"] = solver.CrossingLocations(m.Position, m.Index)
	}
	b, _ := json.MarshalIndent(report, "", "  ")
	fmt.Println(string(b))
	if err := os.WriteFile(*out, b, 0644); err != nil {
		log.Fatal(err)
	}
}

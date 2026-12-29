package main

import (
	"deshimator/solver"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"math"
	"os"
)

type recipe struct {
	Geometry  solver.ExtrusionRecipe
	Transform solver.CoordinateTransform
}

func main() {
	in := flag.String("in", "", "source STL (omit for recipe replay)")
	file := flag.String("recipe", "extrusion.json", "source-free recipe")
	out := flag.String("out", "extrusion.stl", "output STL")
	report := flag.String("report", "extrusion-validation.json", "report")
	relative := flag.Float64("relative", .00277, "intrinsic relative goal")
	absolute := flag.Float64("goal", 0, "absolute goal overrides")
	fraction := flag.Float64("fraction", .3, "triangle budget fraction")
	flag.Parse()
	var r recipe
	var ref solver.Scan
	var d solver.ExtrusionReport
	var e error
	tol := 0.
	if *in != "" {
		src, err := solver.LoadScan(*in, 1)
		if err != nil {
			log.Fatal(err)
		}
		goal := *absolute
		if goal == 0 {
			goal = solver.IntrinsicExtent(src) * *relative
		}
		ref, r.Transform, e = solver.Normalize(src)
		if e != nil {
			log.Fatal(e)
		}
		tol = goal / r.Transform.Scale
		r.Geometry, d, e = solver.DiscoverStraightExtrusion(ref, tol)
		if e != nil {
			log.Fatal(e)
		}
		b, _ := json.Marshal(r)
		if e = os.WriteFile(*file, b, 0644); e != nil {
			log.Fatal(e)
		}
	} else {
		b, err := os.ReadFile(*file)
		if err != nil {
			log.Fatal(err)
		}
		if e = json.Unmarshal(b, &r); e != nil {
			log.Fatal(e)
		}
	}
	m, e := solver.GenerateStraightExtrusion(r.Geometry)
	if e != nil {
		log.Fatal(e)
	}
	if *in != "" {
		a, b := solver.TopologyOf(ref.Position, ref.Index), solver.TopologyOf(m.Position, m.Index)
		vf, vw := solver.ManifoldFans(m.Index, m.Vertices)
		rf, rw := solver.ManifoldFans(ref.Index, len(ref.Position)/3)
		v := solver.Validate(ref, nil, m)
		dd := solver.ValidateDetail(ref, m, 25000)
		dim := solver.CompareDimensions(ref, m, r.Transform, tol)
		vol := solver.CompareVolume(ref, m, a, b, rf, rw, vf, vw, v.Crossings, r.Transform, tol)
		occ := solver.CompareOccupancy(ref, m, r.Transform, vol, 32)
		target := max(4, int(math.Ceil(float64(a.Triangles)**fraction)))
		geo := a.Components == b.Components && a.Euler == b.Euler && b.Boundary == 0 && b.NonManifold == 0 && b.Degenerate == 0 && b.DuplicateFaces == 0 && vf == 0 && vw == 0 && v.Crossings == 0 && dim.Passed && vol.Applicable && vol.Passed && dd.Area.P95 <= tol && dd.ReverseArea.P95 <= tol && dd.HighCurvature.P95 <= tol && dd.WorstBins[0].Stats.P95 <= tol
		reduced := b.Triangles < a.Triangles
		targetMet := b.Triangles <= target
		res := map[string]any{"geometryPass": geo, "reduced": reduced, "targetMet": targetMet, "accepted": geo && reduced && targetMet, "target": target, "goal": tol * r.Transform.Scale, "input": a, "output": b, "crossings": v.Crossings, "pinched": vf, "winding": vw, "areaP95": dd.Area.P95 * r.Transform.Scale, "reverseP95": dd.ReverseArea.P95 * r.Transform.Scale, "curvatureP95": dd.HighCurvature.P95 * r.Transform.Scale, "worstP95": dd.WorstBins[0].Stats.P95 * r.Transform.Scale, "dimensions": dim, "volume": vol, "occupancy": occ, "discovery": d}
		rb, _ := json.MarshalIndent(res, "", "  ")
		os.WriteFile(*report, rb, 0644)
		fmt.Printf("extrusion %d→%d, geometry=%v, target=%v, P95 %.6g, worst %.6g\n", a.Triangles, b.Triangles, geo, targetMet, dd.Area.P95*r.Transform.Scale, dd.WorstBins[0].Stats.P95*r.Transform.Scale)
	}
	solver.RestoreCoordinates(&m, solver.Config{OutputScale: r.Transform.Scale, OutputCenter: r.Transform.Center})
	f, e := os.Create(*out)
	if e != nil {
		log.Fatal(e)
	}
	defer f.Close()
	if e = solver.WriteSTL(f, m); e != nil {
		log.Fatal(e)
	}
}

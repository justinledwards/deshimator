package main

import (
	"compress/gzip"
	"encoding/json"
	"flag"
	"fmt"
	"meshfeatures"
	"os"
	"time"
)

func main() {
	in := flag.String("in", "", "STL")
	rp := flag.String("report", "", "existing gzipped JSON report, optional")
	out := flag.String("out", "", "output JSON")
	recipePath := flag.String("recipes", "", "optional regenerated arc spline recipes JSON")
	meshPath := flag.String("meshes", "", "optional regenerated arc strip meshes JSON")
	scale := flag.Float64("scale", 1, "scale all source and report geometry for test")
	flag.Parse()
	if *in == "" || *out == "" || *scale <= 0 {
		panic("in and out required")
	}
	f, e := os.Open(*in)
	if e != nil {
		panic(e)
	}
	p, idx, e := meshfeatures.ReadSTL(f)
	if e != nil {
		panic(e)
	}
	f.Close()
	for i := range p {
		p[i] *= *scale
	}
	var r *meshfeatures.Report
	if *rp != "" {
		f, e = os.Open(*rp)
		if e != nil {
			panic(e)
		}
		g, e := gzip.NewReader(f)
		if e != nil {
			panic(e)
		}
		r = &meshfeatures.Report{}
		if e = json.NewDecoder(g).Decode(r); e != nil {
			panic(e)
		}
		g.Close()
		f.Close()
		if *scale != 1 {
			r.Options.Tolerance *= *scale
			r.Options.ReliefDepth *= *scale
			for i := range r.Regions {
				r.Regions[i].Area *= *scale * *scale
			}
		}
	} else {
		r, e = meshfeatures.Analyze(p, idx, meshfeatures.Options{})
		if e != nil {
			panic(e)
		}
	}
	t := time.Now()
	a, e := meshfeatures.DetectSweptFillets(p, idx, r)
	if e != nil {
		panic(e)
	}
	fmt.Printf("%d measured chains in %v\n", len(a), time.Since(t))
	for _, s := range a {
		if s.ConstantRadiusCandidate || s.Region == 324 || s.Region == 322 {
			fmt.Printf("region %d support %d n=%d/%d r %.6g mad %.3f p90 %.3f fit %.4f accepted %v\n", s.Region, s.Support, s.Sections, s.Attempts, s.Radius, s.RadiusMAD, s.RadiusP90Relative, s.SectionP95Relative, s.ConstantRadiusCandidate)
		}
	}
	if *recipePath != "" {
		st := time.Now()
		rr, e := meshfeatures.BuildSweepRecipes(p, idx, r, a)
		if e != nil {
			panic(e)
		}
		b, e := json.Marshal(rr)
		if e != nil {
			panic(e)
		}
		if e = os.WriteFile(*recipePath, b, 0644); e != nil {
			panic(e)
		}
		fmt.Printf("%d arc sweep recipes in %v\n", len(rr), time.Since(st))
		if *meshPath != "" {
			type rec struct {
				Recipe meshfeatures.SweepRecipe
				Mesh   meshfeatures.SweepMesh
			}
			var mm []rec
			for _, x := range rr {
				m, e := meshfeatures.GenerateSweep(x, .035)
				if e != nil {
					panic(e)
				}
				mm = append(mm, rec{x, m})
			}
			b, e = json.Marshal(mm)
			if e != nil {
				panic(e)
			}
			if e = os.WriteFile(*meshPath, b, 0644); e != nil {
				panic(e)
			}
		}
	}
	b, e := json.MarshalIndent(a, "", "  ")
	if e != nil {
		panic(e)
	}
	if e = os.WriteFile(*out, b, 0644); e != nil {
		panic(e)
	}
}

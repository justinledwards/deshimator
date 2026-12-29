package main

import (
	"archive/zip"
	"deshimator/solver"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"math"
	"os"
	"time"
)

func main() {
	in := flag.String("in", "", "raw STL")
	out := flag.String("out", "component-trial", "prefix")
	rel := flag.Float64("relative", .00277, "fraction of whole extent")
	fraction := flag.Float64("fraction", .3, "target triangle fraction")
	flag.Parse()
	t := time.Now()
	raw, e := solver.LoadScan(*in, 1)
	if e != nil {
		log.Fatal(e)
	}
	src, tr, e := solver.Normalize(raw)
	if e != nil {
		log.Fatal(e)
	}
	goal := *rel * tr.Scale * 100
	components := solver.SplitConnectedScans(raw)
	var merged solver.Mesh
	var reports []solver.BuildReport
	var data [][]byte
	for i, c := range components {
		_, x, e := solver.Normalize(c)
		if e != nil {
			log.Fatal(e)
		}
		local := goal / x.Scale
		grid := math.Max(.32, math.Min(1.3, 4*local))
		target := max(100, int(math.Ceil(*fraction*float64(len(c.Index)/3))))
		o := solver.BuildOptions{Target: target, AbsoluteTolerance: goal, Attempts: 2, DetailSamples: 10000, ThinAware: true, Slab: true, Grid: grid, Spacing: math.Max(.25, .8*grid), Support: 2.65 * grid, Padding: 1.1 * 2.65 * grid, FitTolerance: math.Max(.005, math.Min(.14, .6*local)), CollapseError: math.Max(.001, math.Min(.11, .6*local)), Quantization: math.Max(128, math.Min(2048, math.Pow(2, math.Ceil(math.Log2(16/local)))))}
		r, e := solver.Build(c, o)
		if e != nil {
			log.Fatalf("component %d: %v", i, e)
		}
		off := len(merged.Position) / 3
		merged.Position = append(merged.Position, r.Mesh.Position...)
		for _, j := range r.Mesh.Index {
			merged.Index = append(merged.Index, j+off)
		}
		reports = append(reports, r.Report)
		data = append(data, r.DSH)
		fmt.Printf("component %d: %d -> %d, pass=%v P95 %.4g\n", i, r.Report.Input.Triangles, r.Report.Output.Triangles, r.Report.Passed, r.Report.SourceUnitsP95)
	}
	merged.Vertices = len(merged.Position) / 3
	merged.Triangles = len(merged.Index) / 3
	f, e := os.Create(*out + ".stl")
	if e != nil {
		log.Fatal(e)
	}
	if e = solver.WriteSTL(f, merged); e != nil {
		log.Fatal(e)
	}
	f.Close()
	// Preserve each independent DSH recipe with its inherent output transform.
	zf, e := os.Create(*out + ".zip")
	if e != nil {
		log.Fatal(e)
	}
	z := zip.NewWriter(zf)
	for i, b := range data {
		w, e := z.Create(fmt.Sprintf("component-%03d.dsh.gz", i))
		if e != nil {
			log.Fatal(e)
		}
		if _, e = w.Write(b); e != nil {
			log.Fatal(e)
		}
	}
	z.Close()
	zf.Close()
	for i := range merged.Position {
		merged.Position[i] = (merged.Position[i] - tr.Center[i%3]) / tr.Scale
	}
	sourceTopology := solver.TopologyOf(src.Position, src.Index)
	top := solver.TopologyOf(merged.Position, merged.Index)
	fans, wind := solver.ManifoldFans(merged.Index, merged.Vertices)
	v := solver.Validate(src, nil, merged)
	d := solver.ValidateDetail(src, merged, 25000)
	report := map[string]any{"input": sourceTopology, "output": top, "components": reports, "elapsedMS": float64(time.Since(t).Microseconds()) / 1000, "goal": goal, "areaP95": d.Area.P95 * tr.Scale, "reverseP95": d.ReverseArea.P95 * tr.Scale, "curvatureP95": d.HighCurvature.P95 * tr.Scale, "worstP95": d.WorstBins[0].Stats.P95 * tr.Scale, "crossings": v.Crossings, "pinched": fans, "winding": wind}
	b, _ := json.MarshalIndent(report, "", "  ")
	os.WriteFile(*out+"-report.json", b, 0644)
	fmt.Printf("whole %+v, area %.4g, worst %.4g, crossings %d\n", top, d.Area.P95*tr.Scale, d.WorstBins[0].Stats.P95*tr.Scale, v.Crossings)
}

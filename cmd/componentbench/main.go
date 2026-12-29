package main

import (
	"deshimator/solver"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"math"
	"os"
	"time"
)

// componentbench is a thin research wrapper around the production solver.
// Independent-component reconstruction now lives in solver.Build behind
// -auto-structural, so this command writes the same normal .dsh.gz/.stl/report
// artifacts as cmd/deshimator instead of hand-rolling per-component options or
// a zip of separate recipes.
func main() {
	in := flag.String("in", "", "raw STL")
	out := flag.String("out", "component-trial", "output prefix")
	rel := flag.Float64("relative", .00277, "fraction of whole axis extent")
	fraction := flag.Float64("fraction", .3, "target triangle fraction")
	detail := flag.Int("detail", 10000, "independent detail samples")
	flag.Parse()
	if *in == "" {
		log.Fatal("-in is required")
	}
	t := time.Now()
	raw, e := solver.LoadScan(*in, 1)
	if e != nil {
		log.Fatal(e)
	}
	lo, hi := math.Inf(1), math.Inf(-1)
	for i := 0; i < len(raw.Position); i += 3 {
		for k := 0; k < 3; k++ {
			lo = math.Min(lo, raw.Position[i+k])
			hi = math.Max(hi, raw.Position[i+k])
		}
	}
	extent := hi - lo
	if extent <= 0 {
		log.Fatal("mesh has no extent")
	}
	goal := *rel * extent
	tolNorm := goal / (extent / 100)
	grid := math.Max(.32, math.Min(1.3, 4*tolNorm))
	analysis := solver.AnalyzeConnectedComponents(raw)
	n := max(1, analysis.Count)
	total := len(raw.Index) / 3
	target := max(4*n, int(math.Ceil(*fraction*float64(total))))
	o := solver.BuildOptions{
		AutoStructural:    true,
		AbsoluteTolerance: goal,
		Target:            target,
		Attempts:          2,
		DetailSamples:     *detail,
		ThinAware:         true,
		Slab:              true,
		Grid:              grid,
		Spacing:           math.Max(.25, .8*grid),
		Support:           2.65 * grid,
		Padding:           1.1 * 2.65 * grid,
		FitTolerance:      math.Max(.005, math.Min(.14, .6*tolNorm)),
		CollapseError:     math.Max(.001, math.Min(.11, .6*tolNorm)),
		Quantization:      math.Max(128, math.Min(2048, math.Pow(2, math.Ceil(math.Log2(16/tolNorm))))),
	}
	r, e := solver.Build(raw, o)
	if e != nil {
		log.Fatal(e)
	}
	if e = os.WriteFile(*out+".stl", r.STL, 0644); e != nil {
		log.Fatal(e)
	}
	if e = os.WriteFile(*out+".dsh.gz", r.DSH, 0644); e != nil {
		log.Fatal(e)
	}
	b, _ := json.MarshalIndent(r.Report, "", "  ")
	if e = os.WriteFile(*out+"-report.json", b, 0644); e != nil {
		log.Fatal(e)
	}
	fmtReport(r.Report, *out, len(r.DSH), time.Since(t))
}

func fmtReport(rep solver.BuildReport, out string, recipeBytes int, elapsed time.Duration) {
	// Keep output compact: one line per component plus the combined status.
	for _, c := range rep.Components {
		fmt.Printf("%s: component %d %s %s %d -> %d target %d geometry %v targetMet %v\n", out, c.Index, c.Mode, c.SubRecipeMagic, c.InputTriangles, c.OutputTriangles, c.Target, c.GeometryPassed, c.TargetMet)
	}
	fmt.Printf("%s: %d -> %d triangles; %d-byte recipe; %s; geometry-passed=%v; target-met=%v; accepted=%v; %.1f ms\n", out, rep.Input.Triangles, rep.Output.Triangles, recipeBytes, rep.Mode, rep.GeometryPassed, rep.TargetMet, rep.Accepted, float64(elapsed.Microseconds())/1000)
}

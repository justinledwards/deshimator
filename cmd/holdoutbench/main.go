// holdoutbench evaluates raw STL inputs with explicit scale-relative targets.
// It never promotes a failed candidate and distinguishes mesh-only modes.
package main

import (
	"deshimator/solver"
	"encoding/json"
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type row struct {
	Dimensions                                                    solver.DimensionReport
	Volume                                                        solver.VolumeReport
	Occupancy                                                     solver.OccupancyReport
	Model, Mode, Error                                            string
	Extent, RelativeGoal, Goal, ElapsedMS                         float64
	Target, InputTriangles, OutputTriangles, RecipeBytes          int
	GeometryPass, TargetPass, SizeReduction, Accepted, SourceFree bool
	AreaP95, ReverseP95, CurvatureP95, WorstP95                   float64
	Input, Output                                                 solver.Topology
	Crossings, Pinched, Winding                                   int
	Options                                                       solver.BuildOptions
}

func run(path, mode string, relative, fraction float64, cap, attempts, detail int, intrinsic bool) (row, error) {
	r := row{Model: filepath.Base(path), Mode: mode, RelativeGoal: relative}
	t := time.Now()
	s, e := solver.LoadScan(path, 1)
	if e != nil {
		return r, e
	}
	_, tr, e := solver.Normalize(s)
	if e != nil {
		return r, e
	}
	r.Extent = tr.Scale * 100
	if intrinsic {
		r.Extent = solver.IntrinsicExtent(s)
	}
	r.Goal = r.Extent * relative
	r.InputTriangles = len(s.Index) / 3
	r.Target = min(cap, max(4, int(math.Ceil(fraction*float64(r.InputTriangles)))))
	o := solver.BuildOptions{Target: r.Target, AbsoluteTolerance: r.Goal, Attempts: attempts, DetailSamples: detail}
	switch mode {
	case "baseline":
	case "thin-aware":
		o.ThinAware = true
	case "auto-structural":
		o.AutoStructural = true
	case "source-detail":
		o.SourceDetail = true
	case "precision-search":
		// Candidate resolution follows requested normalized error, and never
		// substitutes a source-preserving decimator for a source-free solve.
		o.ThinAware = true
		o.Slab = true
		o.Grid = math.Max(.32, math.Min(1.3, 4*(r.Goal/tr.Scale)))
		o.Spacing = math.Max(.25, o.Grid*.80)
		o.Support = o.Grid * 2.65
		o.Padding = o.Support * 1.1
		o.FitTolerance = math.Max(.005, math.Min(.14, .60*r.Goal/tr.Scale))
		o.CollapseError = math.Max(.001, math.Min(.11, .60*r.Goal/tr.Scale))
		o.Quantization = math.Max(128, math.Min(2048, math.Pow(2, math.Ceil(math.Log2(16/(r.Goal/tr.Scale))))))
	default:
		return r, fmt.Errorf("unknown mode %q", mode)
	}
	q, e := solver.Build(s, o)
	if e != nil {
		return r, e
	}
	d := q.Report
	scale := d.Transform.Scale
	r.SourceFree = len(q.DSH) > 0 && !o.SourceDetail
	r.Options = d.Options
	r.Dimensions = d.Dimensions
	r.Volume = d.Volume
	r.Occupancy = d.Occupancy
	r.Input = d.Input
	r.Output = d.Output
	r.OutputTriangles = d.Output.Triangles
	r.RecipeBytes = len(q.DSH)
	r.AreaP95 = d.Detail.Area.P95 * scale
	r.ReverseP95 = d.Detail.ReverseArea.P95 * scale
	r.CurvatureP95 = d.Detail.HighCurvature.P95 * scale
	if len(d.Detail.WorstBins) > 0 {
		r.WorstP95 = d.Detail.WorstBins[0].Stats.P95 * scale
	}
	r.Crossings = d.Validation.Crossings
	r.Pinched, r.Winding = solver.ManifoldFans(q.Mesh.Index, q.Mesh.Vertices)
	r.GeometryPass = d.Passed
	r.TargetPass = r.OutputTriangles <= r.Target
	r.SizeReduction = r.OutputTriangles < r.InputTriangles
	r.Accepted = r.GeometryPass && r.TargetPass && r.SizeReduction
	r.ElapsedMS = float64(time.Since(t).Microseconds()) / 1000
	return r, nil
}
func main() {
	in := flag.String("in", "", "path to directory of STL files (recursively searched)")
	modes := flag.String("modes", "baseline,thin-aware,precision-search,source-detail", "comma-separated modes")
	intrinsic := flag.Bool("intrinsic", false, "use rotation-invariant intrinsic extent for relative error")
	rel := flag.Float64("relative", .00277, "goal as fraction of the largest bounding extent")
	frac := flag.Float64("fraction", .3, "target fraction of input triangles")
	cap := flag.Int("cap", 30000, "max triangle target")
	attempts := flag.Int("attempts", 2, "candidate attempts")
	detail := flag.Int("detail", 25000, "independent distance samples")
	out := flag.String("out", "holdout-report.json", "report")
	flag.Parse()
	if *in == "" || *rel <= 0 || *frac <= 0 || *cap <= 0 {
		fmt.Fprintln(os.Stderr, "invalid settings")
		os.Exit(2)
	}
	var files []string
	filepath.WalkDir(*in, func(p string, d os.DirEntry, e error) error {
		if e == nil && !d.IsDir() && strings.EqualFold(filepath.Ext(p), ".stl") {
			files = append(files, p)
		}
		return e
	})
	if len(files) == 0 {
		fmt.Fprintln(os.Stderr, "no STL files")
		os.Exit(2)
	}
	var rows []row
	for _, f := range files {
		for _, m := range strings.Split(*modes, ",") {
			r, e := run(f, strings.TrimSpace(m), *rel, *frac, *cap, *attempts, *detail, *intrinsic)
			r.Model, _ = filepath.Rel(*in, f)
			if e != nil {
				r.Error = e.Error()
			}
			fmt.Printf("%s %-16s accepted=%v geo=%v %d->%d goal=%.5g worst=%.5g err=%s\n", r.Model, r.Mode, r.Accepted, r.GeometryPass, r.InputTriangles, r.OutputTriangles, r.Goal, r.WorstP95, r.Error)
			rows = append(rows, r)
			b, _ := json.MarshalIndent(rows, "", "  ")
			if e := os.WriteFile(*out, b, 0644); e != nil {
				panic(e)
			}
		}
	}
}

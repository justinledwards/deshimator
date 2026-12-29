package main

import (
	"deshimator/internal/lab"
	s "deshimator/solver"
	"fmt"
	"os"
	"strconv"
	"time"
)

func main() {
	for _, x := range os.Args[1:] {
		k, _ := strconv.Atoi(x)
		c := lab.Generate(0, k, lab.Groups[0][k], 1)
		for i, o := range []s.BuildOptions{{AutoStructural: true}, {Spacing: 1.4, FitTolerance: .045, Quantization: 512, Grid: 1.45, Support: 2.28, Padding: 2.6, CollapseError: .17, AngleY: 23, AngleX: -11}, {Grid: 1.85, Spacing: 1.65, Support: 2.8, FitTolerance: .035, Quantization: 512, CollapseError: .25, HermiteQEF: true}, {Grid: 1.08, Spacing: 1.25, Support: 1.97, FitTolerance: .032, Quantization: 512, CollapseError: .19, CurvatureSeeds: 24, AngleZ: 31}} {
			o.Attempts = 1
			o.DetailSamples = 25000
			o.BoundaryTrim = true
			o.Target = c.Target
			o.RelativeTolerance = c.Goal
			t := time.Now()
			r, e := s.Build(c.Scan, o)
			if e != nil {
				fmt.Println(e)
				continue
			}
			p := r.Report
			d := p.Detail
			w := 0.
			if len(d.WorstBins) > 0 {
				w = d.WorstBins[0].Stats.P95
			}
			fmt.Printf("%s %d %.2fs %s ok=%v %v %d/%d top=%d/%d/%d/%d err=%.3f %.3f %.3f %.3f %.3f tol=%.3f\n", c.ID, i, time.Since(t).Seconds(), p.Mode, p.GeometryPassed, p.Accepted, p.Output.Triangles, c.Target, p.Output.Boundary, p.Output.NonManifold, p.Output.Euler, p.Validation.Crossings, d.Area.P95, d.ReverseArea.P95, d.HighCurvature.P95, w, p.Dimensions.MaxError/p.Transform.Scale, p.NormalizedTolerance)
		}
	}
}

// Research command. No changes to the production mesh-building path.
package main

import (
	"compress/gzip"
	"deshimator/solver"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
)

func must(e error) {
	if e != nil {
		panic(e)
	}
}
func main() {
	o := solver.SymbolicOptions{}
	flag.Float64Var(&o.GoalMM, "goal", .1, "sampled P95 target in source mm")
	flag.Float64Var(&o.Spacing, "spacing", 1.5, "normalized section spacing")
	flag.Float64Var(&o.Grid, "grid", .85, "normalized field step")
	flag.Float64Var(&o.Cell, "cell", 12, "normalized residual cell size")
	flag.Float64Var(&o.CurveTolerance, "curve-tol", .14, "normalized fitting tolerance")
	flag.IntVar(&o.Workers, "workers", 2, "parallel proposal workers")
	flag.IntVar(&o.Rounds, "rounds", 2, "mutation generations")
	flag.IntVar(&o.Beam, "beam", 3, "parents retained per generation")
	flag.IntVar(&o.Samples, "samples", 12000, "training samples")
	flag.IntVar(&o.Triangles, "triangles", 8000, "triangle target")
	flag.BoolVar(&o.Repair, "repair", false, "enable existing conservative source-free hole repair")
	flag.Parse()
	if flag.NArg() != 2 {
		panic("symbolicsearch [flags] source.stl output-directory")
	}
	s, e := solver.LoadScan(flag.Arg(0), 1)
	must(e)
	r, e := solver.SymbolicSearch(s, o)
	must(e)
	dir := flag.Arg(1)
	must(os.MkdirAll(dir, 0755))
	b, e := json.MarshalIndent(r, "", "  ")
	must(e)
	must(os.WriteFile(filepath.Join(dir, "ledger.json"), b, 0644))
	f, e := os.Create(filepath.Join(dir, "winner.dsh.gz"))
	must(e)
	g := gzip.NewWriter(f)
	must(solver.EncodeDeshimator(g, r.Recipe, r.Config))
	must(g.Close())
	must(f.Close())
	for id, recipe := range r.FrontierRecipes {
		f, e = os.Create(filepath.Join(dir, "frontier-"+id+".dsh.gz"))
		must(e)
		g = gzip.NewWriter(f)
		must(solver.EncodeDeshimator(g, recipe, r.Config))
		must(g.Close())
		must(f.Close())
	}
	m := r.Mesh
	solver.RestoreCoordinates(&m, r.Config)
	f, e = os.Create(filepath.Join(dir, "winner.stl"))
	must(e)
	must(solver.WriteSTL(f, m))
	must(f.Close())
	for _, c := range r.Candidates {
		fmt.Printf("%s %s fwd %.4f rev %.4f worst %.4f bytes %d coverage %.2f%% boundary %d %s\n", c.ID, c.Specialist, c.Metrics.ForwardP95, c.Metrics.ReverseP95, c.Metrics.WorstCellP95, c.Metrics.Bytes, 100*c.Metrics.Coverage, c.Metrics.Topology.Boundary, c.Error)
	}
	fmt.Printf("winner %s stages=%d overall %.4f reverse %.4f goal-pass=%v wall=%.1fms\n", r.Winner, len(r.Candidates), r.Test.Area.P95, r.Test.ReverseArea.P95, r.GoalPassed, r.ElapsedMS)
}

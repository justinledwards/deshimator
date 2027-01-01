// cadgraph is the research CLI for validation and versioned CAD adapter output.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"strconv"
	"strings"

	"deshimator/research/cad/solve"
	"deshimator/research/cadir"
	brepjs "deshimator/research/cadir/brepjs/v203318"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "cadgraph:", err)
		if errors.Is(err, errPartial) {
			os.Exit(2)
		}
		os.Exit(1)
	}
}

var errPartial = errors.New("incomplete assembly, inspect report.json and graph questions")

func usage() error {
	return fmt.Errorf("usage: cadgraph compare -in source.stl -before run-dir -after run-dir -sections projected-travel,... -out new-dir | preflight -in source.stl -out new-dir | discover -in source.stl -out new-dir | replay -in graph.json -out new-dir | example -out graph.json | validate -in graph.json | emit -in graph.json -out new-dir | affected -in graph.json feature... | set -in graph.json -out edited.json parameter value | move -in graph.json -out edited.json feature handle x y z")
}
func run(args []string) error {
	if len(args) == 0 {
		return usage()
	}
	f := flag.NewFlagSet(args[0], flag.ContinueOnError)
	in := f.String("in", "", "input graph or original STL for discover")
	modules := f.String("modules", os.Getenv("CADIR_BREPJS_NODE_MODULES"), "directory containing pinned brepjs and occt-wasm")
	out := f.String("out", "", "output path (must not exist)")
	before := f.String("before", "", "baseline discovery directory for compare")
	after := f.String("after", "", "candidate discovery directory for compare")
	stations := f.String("sections", "", "comma-separated projections on the detected travel axis, comparison only")
	coarseStations := f.Int("coarse-stations", 17, "measured stations for the coarse whole-body fallback (9 is the recorded compact alternative)")
	localPatches := f.Int("local-patches", 0, "maximum measured local patch slabs conformed onto the coarse fallback (0 keeps the plain coarse candidate)")
	checkDeflections := f.Bool("check-deflections", false, "audit independent coarse, nominal and fine STEP tessellations")
	parentRail := f.Bool("parent-rail", false, "recover connected parent tangencies and fit the swept rail and side (research)")
	measuredRail := f.Bool("measured-rail", false, "experimental fixed-topology section-derived rail fitting")
	railStrength := f.Float64("rail-strength", .5, "fraction of locally fitted rail deltas after longitudinal regularization; 0 uses raw fit")
	segmentedRail := f.Bool("segmented-rail", false, "experimental multi-span rail fitting, not topology-qualified")
	subtypePatches := f.Int("subtype-patches", 0, "maximum frozen surface-subtype charts trimmed to their parent boundary and composed onto the coarse fallback")
	if err := f.Parse(args[1:]); err != nil {
		return err
	}
	a := brepjs.Adapter{}
	if args[0] == "compare" {
		var levels []float64
		for _, value := range strings.Split(*stations, ",") {
			x, e := strconv.ParseFloat(strings.TrimSpace(value), 64)
			if e != nil {
				return e
			}
			levels = append(levels, x)
		}
		return solve.CompareWritten(*in, *before, *after, *out, levels)
	}
	if args[0] == "discover" || args[0] == "replay" || args[0] == "preflight" {
		report, e := solve.RunWithOptions(context.Background(), args[0], *in, *out, *modules, solve.Options{CheckDeflections: *checkDeflections, CoarseStations: *coarseStations, LocalPatches: *localPatches, SubtypePatches: *subtypePatches, ParentRail: *parentRail, MeasuredRail: *measuredRail, SegmentedRail: *segmentedRail, RailStrength: *railStrength})
		if e != nil {
			return e
		}
		for _, p := range report.Parts {
			if p.Status == "rejected" || p.Status == "missing" || p.Status == "candidate" {
				return errPartial
			}
		}
		return nil
	}
	if args[0] == "example" {
		if *out == "" {
			return usage()
		}
		g := cadir.Example(a.Target())
		return writeGraph(*out, g)
	}
	if *in == "" {
		return usage()
	}
	data, e := os.ReadFile(*in)
	if e != nil {
		return e
	}
	g, e := cadir.Decode(data)
	if e != nil {
		return e
	}
	switch args[0] {
	case "validate":
		order, e := g.Ordered()
		if e != nil {
			return e
		}
		fmt.Printf("schema %d: %d valid operation nodes, %d outputs, %d review questions\n", g.Schema, len(order), len(g.Outputs), len(g.Questions))
		return nil
	case "emit":
		if *out == "" {
			return usage()
		}
		if e := os.Mkdir(*out, 0755); e != nil {
			return e
		}
		return solve.Emit(g, *out)
	case "affected":
		if f.NArg() == 0 {
			return usage()
		}
		var ids []cadir.ID
		for _, x := range f.Args() {
			ids = append(ids, cadir.ID(x))
		}
		a, e := g.Affected(ids...)
		if e != nil {
			return e
		}
		return json.NewEncoder(os.Stdout).Encode(a)
	case "set":
		if *out == "" || f.NArg() != 2 {
			return usage()
		}
		v, e := strconv.ParseFloat(f.Arg(1), 64)
		if e != nil {
			return e
		}
		edit, e := g.SetParameter(cadir.ID(f.Arg(0)), v)
		if e != nil {
			return e
		}
		return saveEdit(*out, edit)
	case "move":
		if *out == "" || f.NArg() != 5 {
			return usage()
		}
		var v cadir.Vec3
		for i := range v {
			v[i], e = strconv.ParseFloat(f.Arg(i+2), 64)
			if e != nil {
				return e
			}
		}
		edit, e := g.MoveHandle(cadir.ID(f.Arg(0)), cadir.ID(f.Arg(1)), v)
		if e != nil {
			return e
		}
		return saveEdit(*out, edit)
	default:
		return usage()
	}
}
func saveEdit(path string, edit cadir.EditResult) error {
	if e := writeGraph(path, edit.Graph); e != nil {
		return e
	}
	return json.NewEncoder(os.Stdout).Encode(edit.Affected)
}
func writeGraph(path string, g cadir.Graph) error {
	b, e := g.Marshal()
	if e != nil {
		return e
	}
	f, e := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0644)
	if e != nil {
		return e
	}
	_, we := f.Write(append(b, '\n'))
	ce := f.Close()
	if we != nil {
		return we
	}
	return ce
}

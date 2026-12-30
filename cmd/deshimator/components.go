package main

import (
	"bytes"
	"deshimator/solver"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
)

// componentsCommand intentionally writes a new directory, never overwrites
// source files or promises a printable union of intersecting components.
func componentsCommand(args []string) int {
	f := flag.NewFlagSet("components", flag.ContinueOnError)
	in := f.String("in", "", "input mesh (STL/OBJ/PLY/JSON)")
	out := f.String("out", "", "new output directory (must not exist)")
	target := f.Int("target", 0, "whole-model triangle target (0 = automatic)")
	relative := f.Float64("relative-goal", .00277, "fraction of intrinsic part extent; absolute overrides")
	absolute := f.Float64("goal-units", 0, "absolute source-unit geometry goal")
	detail := f.Int("detail", 10000, "per-component surface sample count")
	if err := f.Parse(args); err != nil {
		return 1
	}
	if *in == "" || *out == "" {
		fmt.Fprintln(os.Stderr, "-in and a new -out directory are required")
		return 1
	}
	if _, err := os.Lstat(*out); !os.IsNotExist(err) {
		fmt.Fprintln(os.Stderr, "output directory already exists or is unavailable")
		return 1
	}
	s, err := solver.LoadScan(*in, 1)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	r, err := solver.BuildComponentAssembly(s, solver.ComponentAssemblyOptions{Target: *target, DetailSamples: *detail, RelativeTolerance: *relative, AbsoluteTolerance: *absolute})
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	if err = os.Mkdir(*out, 0755); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	write := func(name string, data []byte) error {
		return os.WriteFile(filepath.Join(*out, name), data, 0644)
	}
	for _, p := range r.Parts {
		if err = write(fmt.Sprintf("component-%03d.stl", p.Index), p.STL); err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 1
		}
	}
	if r.Report.AllPartsValid {
		var b bytes.Buffer
		if err = solver.WriteSeparateAssembly3MF(&b, r.Parts); err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 1
		}
		if err = write("assembly-separate.3mf", b.Bytes()); err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 1
		}
	}
	if len(r.JointSTL) > 0 {
		if err = write("assembly.stl", r.JointSTL); err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 1
		}
	}
	raw, err := json.MarshalIndent(r.Report, "", "  ")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	if err = write("report.json", raw); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	p := r.Report
	fmt.Printf("verified %d/%d separate closed components; reduced %d; %d -> %d triangles; target-met=%v; joint-assembly-valid=%v\n", p.ValidComponents, p.ComponentCount, p.ReducedComponents, p.InputTriangles, p.OutputTriangles, p.TargetMet, p.JointAssemblyValid)
	if !p.AllPartsValid {
		return 2
	}
	return 0
}

package main

import (
	"deshimator/solver"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

func lodCommand(args []string) int {
	f := flag.NewFlagSet("lod", flag.ContinueOnError)
	in := f.String("in", "", "input STL/OBJ/PLY")
	out := f.String("out", "", "output ZIP (new file)")
	targets := f.String("targets", "", "descending comma-separated triangle budgets; default halves to 300")
	strategy := f.String("strategy", "auto", "auto, qem, or revolve")
	samples := f.Int("samples", 12000, "surface measurement samples")
	if f.Parse(args) != nil || *in == "" || *out == "" {
		f.Usage()
		return 2
	}
	var budgets []int
	if strings.TrimSpace(*targets) != "" {
		for _, part := range strings.Split(*targets, ",") {
			n, e := strconv.Atoi(strings.TrimSpace(part))
			if e != nil {
				fmt.Fprintln(os.Stderr, "invalid target:", part)
				return 2
			}
			budgets = append(budgets, n)
		}
	}
	s, e := solver.LoadScan(*in, 1)
	if e != nil {
		fmt.Fprintln(os.Stderr, e)
		return 1
	}
	set, e := solver.BuildLODSet(s, solver.LODOptions{Targets: budgets, Strategy: *strategy, DetailSamples: *samples})
	if e != nil {
		fmt.Fprintln(os.Stderr, e)
		return 1
	}
	if e = os.MkdirAll(filepath.Dir(*out), 0755); e != nil {
		fmt.Fprintln(os.Stderr, e)
		return 1
	}
	file, e := os.OpenFile(*out, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0644)
	if e != nil {
		fmt.Fprintln(os.Stderr, e)
		return 1
	}
	e = solver.WriteLODZip(file, set)
	ce := file.Close()
	if e != nil || ce != nil {
		os.Remove(*out)
		fmt.Fprintln(os.Stderr, e, ce)
		return 1
	}
	for _, l := range set.Levels {
		fmt.Printf("target %d: %d triangles; %s; %s; P95 %.5g%% of extent\n", l.Target, l.Triangles, l.Status, l.Method, l.ExtentPercent)
	}
	fmt.Printf("LOD set: %s (%.0f ms)\n", *out, set.ElapsedMS)
	if !set.Complete {
		return 1
	}
	return 0
}

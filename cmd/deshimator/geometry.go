package main

import (
	"deshimator/solver"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"os"
	"path/filepath"
)

func graphCommand(args []string) {
	f := flag.NewFlagSet("graph", flag.ExitOnError)
	in := f.String("in", "", "mesh input")
	out := f.String("out", "patches.json", "surface hypotheses and shared chains in normalized coordinates")
	f.Parse(args)
	if *in == "" {
		log.Fatal("-in required")
	}
	s, e := solver.LoadScan(*in, 1)
	if e != nil {
		log.Fatal(e)
	}
	g, e := solver.ExtractPatchGraph(s)
	if e != nil {
		log.Fatal(e)
	}
	if e = os.MkdirAll(filepath.Dir(*out), 0755); e != nil {
		log.Fatal(e)
	}
	file, e := os.Create(*out)
	if e != nil {
		log.Fatal(e)
	}
	if e = json.NewEncoder(file).Encode(g); e != nil {
		log.Fatal(e)
	}
	if e = file.Close(); e != nil {
		log.Fatal(e)
	}
	fmt.Printf("%d regions, %d chains, %d ambiguous edges, %.2f%% unresolved area -> %s\n", len(g.Regions), len(g.Seams), g.AmbiguousEdges, 100*g.UnresolvedAreaFraction, *out)
}

func packGeometry(in, out string, batch bool, o solver.GeometryOptions) int {
	if batch {
		files, e := os.ReadDir(in)
		if e != nil {
			log.Print(e)
			return 1
		}
		status := 0
		for _, f := range files {
			if !f.IsDir() && supported(f.Name()) {
				code := packGeometry(filepath.Join(in, f.Name()), filepath.Join(out, f.Name()), false, o)
				if status != 1 && code != 0 {
					status = code
				}
			}
		}
		return status
	}
	s, e := solver.LoadScan(in, 1)
	if e != nil {
		log.Print(e)
		return 1
	}
	result, e := solver.BuildGeometryFirst(s, o)
	if e != nil {
		log.Print(e)
		// A refused attempt has a distinct report name. Existing artifacts at
		// this prefix are neither deleted nor claimed by this attempt.
		if err := os.MkdirAll(filepath.Dir(out), 0755); err != nil {
			log.Print(err)
			return 1
		}
		b, err := json.MarshalIndent(result.Report, "", " ")
		if err == nil {
			err = os.WriteFile(out+"-refused.json", b, 0644)
		}
		if err != nil {
			log.Print(err)
			return 1
		}
		return 1
	}
	if e = output(out, result); e != nil {
		log.Print(e)
		return 1
	}
	fmt.Printf("%s  %s  %s\n", result.Report.Mode, result.Report.Geometry.Status, result.Report.Geometry.Reason)
	if !result.Report.GeometryPassed {
		return 2
	}
	return 0
}

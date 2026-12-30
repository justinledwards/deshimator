package main

import (
	"bytes"
	"deshimator/solver"
	"fmt"
	"net/url"
)

type webAssemblyResult struct {
	Mesh        solver.Mesh                    `json:"mesh"`
	Source      *solver.Mesh                   `json:"source,omitempty"`
	Assembly    solver.ComponentAssemblyReport `json:"assembly"`
	Parts       []webAssemblyPart              `json:"parts"`
	STL         []byte                         `json:"stl,omitempty"`
	Assembly3MF []byte                         `json:"assembly3mf,omitempty"`
}
type webAssemblyPart struct {
	Index int    `json:"index"`
	STL   []byte `json:"stl"`
}

func webComponentAssembly(s solver.Scan, o solver.BuildOptions, q url.Values) (webAssemblyResult, error) {
	var out webAssemblyResult
	if q.Get("assembly-choice") != "keep" {
		return out, fmt.Errorf("choose keep-separate explicitly; union is not available in this build")
	}
	// This route is source-derived and uses its own verified criteria.
	// Use the same explicit absolute or intrinsic relative goal when set.
	r, err := solver.BuildComponentAssembly(s, solver.ComponentAssemblyOptions{
		Target: o.Target, DetailSamples: o.DetailSamples,
		RelativeTolerance: o.RelativeTolerance, AbsoluteTolerance: o.AbsoluteTolerance,
	})
	if err != nil {
		return out, err
	}
	out.Assembly = r.Report
	if len(s.Index)/3 <= 250000 {
		out.Source = &solver.Mesh{Position: s.Position, Index: s.Index, Vertices: len(s.Position) / 3, Triangles: len(s.Index) / 3}
	}
	// Preview only: concatenating indexes does NOT make intersecting parts a
	// valid joint STL. Export the joint file only if the verifier supplied it.
	for _, part := range r.Parts {
		n := len(out.Mesh.Position) / 3
		out.Mesh.Position = append(out.Mesh.Position, part.Mesh.Position...)
		for _, i := range part.Mesh.Index {
			out.Mesh.Index = append(out.Mesh.Index, i+n)
		}
		out.Parts = append(out.Parts, webAssemblyPart{Index: part.Index, STL: part.STL})
	}
	out.Mesh.Vertices = len(out.Mesh.Position) / 3
	out.Mesh.Triangles = len(out.Mesh.Index) / 3
	out.STL = r.JointSTL
	if r.Report.AllPartsValid {
		var b bytes.Buffer
		if err := solver.WriteSeparateAssembly3MF(&b, r.Parts); err != nil {
			return out, err
		}
		out.Assembly3MF = b.Bytes()
	}
	if len(out.Parts) == 0 {
		return out, fmt.Errorf("no closed component was verified; original preserved")
	}
	return out, nil
}

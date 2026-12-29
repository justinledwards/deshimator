// Command propose emits one structural ranking per patch in source order.
// STL uses the existing segmentation. JSON may supply an array of patches
// with source triangle IDs, bypassing segmentation entirely.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"strings"

	"meshfeatures"
	"meshfeatures/proposal"
)

type input struct {
	Position []float64 `json:"position"`
	Index    []int     `json:"index"`
	Patches  [][]int   `json:"patches"`
}
type record struct {
	ID        int    `json:"id"`
	Triangles int    `json:"triangles"`
	Surface   string `json:"fittedSurface,omitempty"`
	proposal.Evidence
}
type report struct {
	Source   string   `json:"patchSource"`
	RMSOrder []string `json:"normalizedRMSOrder"`
	Records  []record `json:"patches"`
}

func main() {
	in := flag.String("in", "", "STL or indexed JSON with optional patches")
	tol := flag.Float64("tol", 0, "tolerance for automatic segmentation, in mesh units")
	whole := flag.Bool("whole", false, "treat the input as a single patch")
	flag.Parse()
	if err := run(*in, *whole, *tol, os.Stdout); err != nil {
		log.Fatal(err)
	}
}

func run(path string, whole bool, tol float64, w io.Writer) error {
	if path == "" {
		return fmt.Errorf("usage: propose -in part.stl [-tol value] [-whole]")
	}
	f, e := os.Open(path)
	if e != nil {
		return e
	}
	defer f.Close()
	var m input
	switch strings.ToLower(filepath.Ext(path)) {
	case ".stl":
		m.Position, m.Index, e = meshfeatures.ReadSTL(f)
	case ".json":
		e = json.NewDecoder(f).Decode(&m)
	default:
		return fmt.Errorf("expected STL or JSON mesh")
	}
	if e != nil {
		return e
	}
	ranker, e := proposal.Default()
	if e != nil {
		return e
	}
	options := meshfeatures.Options{Tolerance: tol}
	probe, e := meshfeatures.NewPatchProbe(m.Position, m.Index, options)
	if e != nil {
		return e
	}
	var analysis *meshfeatures.Report
	source := "supplied"
	switch {
	case whole && m.Patches != nil:
		return fmt.Errorf("choose -whole or supply patches")
	case whole:
		source = "whole"
		all := make([]int, len(m.Index)/3)
		for i := range all {
			all[i] = i
		}
		m.Patches = [][]int{all}
	case m.Patches == nil:
		source = "segmented"
		analysis, e = meshfeatures.Analyze(m.Position, m.Index, options)
		if e != nil {
			return e
		}
		m.Patches = make([][]int, len(analysis.Regions))
		for i, k := range analysis.FaceRegion {
			if k >= 0 {
				m.Patches[k] = append(m.Patches[k], i)
			}
		}
	case len(m.Patches) == 0:
		return fmt.Errorf("no patches")
	}
	out := report{source, proposal.Classes()[:proposal.Analytic], make([]record, len(m.Patches))}
	for i, ids := range m.Patches {
		ev, e := ranker.Inspect(probe, ids)
		if e != nil {
			return fmt.Errorf("patch %d: %w", i, e)
		}
		p := record{ID: i, Triangles: len(ids), Evidence: ev}
		if analysis != nil {
			p.Surface = analysis.Regions[i].Surface
		}
		out.Records[i] = p
	}
	return json.NewEncoder(w).Encode(out)
}

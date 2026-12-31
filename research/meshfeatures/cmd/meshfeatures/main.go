// Command meshfeatures analyzes an STL or Deshimator-style indexed JSON mesh.
package main

import (
	"compress/gzip"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log"
	"meshfeatures"
	"meshfeatures/forest"
	"meshfeatures/viewer"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

func main() {
	log.SetFlags(0)
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	var opts meshfeatures.Options
	in := flag.String("in", "", "input .stl or indexed .json mesh")
	out := flag.String("out", "", "report .json or .json.gz (use - for stdout)")
	view := flag.String("view", "", "standalone HTML viewer")
	units := flag.String("units", "units", "display units, e.g. mm (no rescaling)")
	weights := flag.String("model", "", "custom forest JSON or .mfc (default uses embedded compact model)")
	flag.BoolVar(&opts.KeepDescriptors, "descriptors", false, "include model input vectors in JSON")
	flag.BoolVar(&opts.DisablePatternEvidence, "no-pattern", false, "disable triangle-pattern split/merge/ranking (geometry-only baseline)")
	flag.Float64Var(&opts.Tolerance, "tol", 0, "maximum vertex residual in input units (0 = automatic)")
	flag.Float64Var(&opts.SharpAngle, "sharp", 0, "crease angle in degrees (0 = 32)")
	flag.Float64Var(&opts.ReliefDepth, "relief", 0, "fine-detail depth in input units (0 = automatic)")
	flag.Parse()
	if *in == "" || flag.NArg() != 0 {
		return fmt.Errorf("usage: meshfeatures -in mesh.stl [-out features.json.gz] [-view features.html]")
	}
	f, err := os.Open(*in)
	if err != nil {
		return err
	}
	var mesh struct {
		Position []float64
		Index    []int
	}
	switch strings.ToLower(filepath.Ext(*in)) {
	case ".stl":
		mesh.Position, mesh.Index, err = meshfeatures.ReadSTL(f)
	case ".json":
		err = json.NewDecoder(f).Decode(&mesh)
	default:
		err = fmt.Errorf("expected .stl or .json input")
	}
	f.Close()
	if err != nil {
		return err
	}
	if *view != "" && (!strings.EqualFold(filepath.Ext(*view), ".html") || filepath.Clean(*view) == filepath.Clean(*out)) {
		return fmt.Errorf("-view requires a separate .html file")
	}
	for _, path := range []string{*out, *view} {
		if path != "" && path != "-" {
			if *weights != "" && samePath(*weights, path) {
				return fmt.Errorf("output would overwrite model %s", path)
			}
			if samePath(*in, path) {
				return fmt.Errorf("output would overwrite input %s", path)
			}
		}
	}
	var r *meshfeatures.Report
	if *weights == "" {
		r, err = meshfeatures.Analyze(mesh.Position, mesh.Index, opts)
	} else {
		data, e := os.ReadFile(*weights)
		if e != nil {
			return e
		}
		if strings.HasSuffix(strings.ToLower(*weights), ".mfc") {
			model, e := forest.LoadCompact(data)
			if e != nil {
				return e
			}
			r, err = meshfeatures.AnalyzeWithCompactForest(mesh.Position, mesh.Index, opts, model)
		} else {
			model, e := forest.Load(data)
			if e != nil {
				return e
			}
			r, err = meshfeatures.AnalyzeWithForest(mesh.Position, mesh.Index, opts, model)
		}
	}
	if err != nil {
		return err
	}
	if *out != "" {
		err = write(*out, func(w io.Writer) error {
			if strings.HasSuffix(*out, ".gz") {
				z := gzip.NewWriter(w)
				if err := json.NewEncoder(z).Encode(r); err != nil {
					return err
				}
				return z.Close()
			}
			return json.NewEncoder(w).Encode(r)
		})
		if err != nil {
			return err
		}
	}
	if *view != "" {
		err = write(*view, func(w io.Writer) error {
			return viewer.Write(w, filepath.Base(*in), *units, mesh.Position, mesh.Index, r)
		})
		if err != nil {
			return err
		}
	}
	summary(os.Stderr, r)
	return nil
}

func samePath(a, b string) bool {
	x, _ := filepath.Abs(a)
	y, _ := filepath.Abs(b)
	if x == y {
		return true
	}
	s, e := os.Stat(x)
	t, f := os.Stat(y)
	return e == nil && f == nil && os.SameFile(s, t)
}

// Write beside the destination so an interrupted export cannot truncate
// a previously useful result.
func write(path string, fn func(io.Writer) error) error {
	if path == "-" {
		return fn(os.Stdout)
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".meshfeatures-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	err = fn(f)
	if e := f.Close(); err == nil {
		err = e
	}
	if err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}

func summary(w io.Writer, r *meshfeatures.Report) {
	fmt.Fprintf(w, "%d input triangles, %d degenerate, %d duplicates, %d regions, tolerance %.6g\n", r.Triangles, r.Degenerate, r.Duplicates, len(r.Regions), r.Options.Tolerance)
	type count struct {
		regions, triangles int
		area               float64
	}
	groups := map[string]count{}
	roles := map[string]int{}
	for _, p := range r.Regions {
		c := groups[p.Surface]
		c.area += p.Area
		c.regions++
		c.triangles += p.Triangles
		groups[p.Surface] = c
		if p.Feature != "" {
			roles[p.Feature]++
		}
		if p.Detail {
			roles["fine detail"]++
		}
	}
	fmt.Fprintln(w, "Surface       Regions   Triangles      Area")
	var names []string
	for name := range groups {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		c := groups[name]
		fmt.Fprintf(w, "%-13s %7d %11d %8.3f%%\n", name, c.regions, c.triangles, 100*c.area/r.Area)
	}
	edges := map[string]int{}
	for _, e := range r.Edges {
		edges[e.Kind]++
	}
	fmt.Fprintf(w, "Region tags %v\nEdges %v\n", roles, edges)
	if ps := r.PatternStats; ps != nil {
		g0, g1, shiftSeams := 0, 0, 0
		for _, s := range r.Seams {
			if s.Continuity == "G0_crease" {
				g0++
			} else {
				g1++
			}
			if s.PatternShiftFraction >= 0.35 || s.AreaRatio >= 2.2 || s.AspectRatioJump >= 2.0 {
				shiftSeams++
			}
		}
		fmt.Fprintf(w, "Pattern evidence enabled=%t stripRecovered=%d patternSplits=%d stitchBands=%d arrangements=%v seams(G0=%d G1=%d patternShift=%d)\n",
			ps.Enabled, ps.StripRecoveredRegions, ps.PatternSplitRegions, ps.StitchBandRegions, ps.ArrangementCounts, g0, g1, shiftSeams)
	}
	if ss := r.SubtypeStats; ss != nil && ss.FreeformArea > 0 {
		fmt.Fprintf(w, "Freeform subtypes: %.2f%% of freeform area classified (%d subpatches)\n", 100*ss.ClassifiedFreeformFrac, ss.SubpatchCount)
		var stNames []string
		for k := range ss.AreaFractionBySubtype {
			stNames = append(stNames, k)
		}
		sort.Strings(stNames)
		for _, k := range stNames {
			fmt.Fprintf(w, "  %-22s %6.2f%% of freeform (%6.2f%% of mesh)\n", k, 100*ss.AreaFractionBySubtype[k], 100*ss.AreaBySubtype[k]/r.Area)
		}
	}
}

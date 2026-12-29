// revolutionbench runs the opt-in source-free closed-surface-of-revolution
// candidate directly for independent fixture validation (including negative
// controls that the normal CLI's candidate order would otherwise route to
// straight extrusion first). Normal end-user integration remains
// `deshimator pack -auto-structural`, and regenerated files use the ordinary
// `deshimator unpack` path (DSHR1 source-free recipe container).
package main

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"deshimator/solver"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"math"
	"os"
	"time"
)

func main() {
	in := flag.String("in", "", "source mesh STL/OBJ/PLY/JSON")
	out := flag.String("out", "", "optional reconstructed binary STL")
	report := flag.String("report", "revolution-validation.json", "per-fixture validation report")
	relative := flag.Float64("relative", .00277, "intrinsic relative geometry goal")
	goal := flag.Float64("goal", 0, "absolute goal in source units (overrides relative)")
	targetFlag := flag.Int("target", 0, "triangle budget (0 = fraction of input)")
	fraction := flag.Float64("fraction", .75, "fraction of input triangles when -target=0")
	detail := flag.Int("detail", 20000, "independent detail sample count")
	flag.Parse()
	if *in == "" {
		fmt.Fprintln(os.Stderr, "-in required")
		os.Exit(2)
	}
	src, e := solver.LoadScan(*in, 1)
	if e != nil {
		fmt.Fprintln(os.Stderr, e)
		os.Exit(2)
	}
	target := *targetFlag
	if target <= 0 {
		target = max(4, int(math.Ceil(*fraction*float64(len(src.Index)/3))))
	}
	start := time.Now()
	r, e := solver.BuildSurfaceOfRevolution(src, solver.BuildOptions{
		RelativeTolerance: *relative,
		AbsoluteTolerance: *goal,
		Target:            target,
		DetailSamples:     *detail,
	})
	elapsed := float64(time.Since(start).Microseconds()) / 1000
	if e != nil {
		outMap := map[string]any{
			"declined":       true,
			"error":          e.Error(),
			"inputTriangles": len(src.Index) / 3,
			"elapsedMS":      elapsed,
		}
		raw, _ := json.MarshalIndent(outMap, "", "  ")
		_ = os.WriteFile(*report, raw, 0644)
		fmt.Printf("revolution declined: %v\n", e)
		os.Exit(2)
	}
	// Independent DSH replay audit: the normal solver unpack path must
	// reproduce the emitted STL byte-for-byte from the source-free recipe.
	gz, e := gzip.NewReader(bytes.NewReader(r.DSH))
	if e != nil {
		fmt.Fprintln(os.Stderr, e)
		os.Exit(1)
	}
	u, _, e := solver.SolveDeshimator(gz, nil)
	gz.Close()
	if e != nil {
		fmt.Fprintln(os.Stderr, e)
		os.Exit(1)
	}
	var replaySTL bytes.Buffer
	if e = solver.WriteSTL(&replaySTL, u.Mesh); e != nil {
		fmt.Fprintln(os.Stderr, e)
		os.Exit(1)
	}
	packHash := sha256.Sum256(r.STL)
	replayHash := sha256.Sum256(replaySTL.Bytes())
	match := bytes.Equal(r.STL, replaySTL.Bytes())
	outMap := map[string]any{
		"declined":             false,
		"mode":                 r.Report.Mode,
		"model":                r.Report.Revolution.Model,
		"geometryPassed":       r.Report.GeometryPassed,
		"targetMet":            r.Report.TargetMet,
		"reduced":              r.Report.Reduced,
		"accepted":             r.Report.Accepted,
		"sourceFree":           r.Report.SourceFree,
		"warnings":             r.Report.Warnings,
		"input":                r.Report.Input,
		"output":               r.Report.Output,
		"inputTriangles":       r.Report.Input.Triangles,
		"outputTriangles":      r.Report.Output.Triangles,
		"target":               r.Report.TriangleGoal,
		"goal":                 r.Report.SourceUnitGoal,
		"normalizedTolerance":  r.Report.NormalizedTolerance,
		"recipeBytes":          len(r.DSH),
		"stlBytes":             len(r.STL),
		"elapsedMS":            r.Report.ElapsedMS,
		"wallMS":               elapsed,
		"dimensions":           r.Report.Dimensions,
		"volume":               r.Report.Volume,
		"occupancy":            r.Report.Occupancy,
		"detailAreaP95":        r.Report.Detail.Area.P95,
		"detailReverseAreaP95": r.Report.Detail.ReverseArea.P95,
		"detailCurvatureP95":   r.Report.Detail.HighCurvature.P95,
		"detailWorstBinP95": func() float64 {
			if len(r.Report.Detail.WorstBins) == 0 {
				return 0
			}
			return r.Report.Detail.WorstBins[0].Stats.P95
		}(),
		"crossings":  r.Report.Validation.Crossings,
		"revolution": r.Report.Revolution,
		"replay": map[string]any{
			"byteIdentical": match,
			"packSHA256":    hex.EncodeToString(packHash[:]),
			"replaySHA256":  hex.EncodeToString(replayHash[:]),
			"triangles":     u.Mesh.Triangles,
		},
	}
	raw, _ := json.MarshalIndent(outMap, "", "  ")
	if e = os.WriteFile(*report, raw, 0644); e != nil {
		fmt.Fprintln(os.Stderr, e)
		os.Exit(1)
	}
	if *out != "" {
		if e = os.WriteFile(*out, r.STL, 0644); e != nil {
			fmt.Fprintln(os.Stderr, e)
			os.Exit(1)
		}
	}
	fmt.Printf("revolution %s %s: %d → %d triangles; recipe %d bytes; geometry=%v; target=%v; reduced=%v; accepted=%v; replay-identical=%v; %.1f ms\n",
		r.Report.Mode, r.Report.Revolution.Model, r.Report.Input.Triangles, r.Report.Output.Triangles,
		len(r.DSH), r.Report.GeometryPassed, r.Report.TargetMet, r.Report.Reduced, r.Report.Accepted, match, elapsed)
}

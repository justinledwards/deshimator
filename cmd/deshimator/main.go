package main

import (
	"bufio"
	"bytes"
	"compress/gzip"
	"deshimator"
	"deshimator/solver"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"log"
	"mime"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

type options struct{ solver.BuildOptions }

func opts(f *flag.FlagSet) *options {
	o := &options{}
	f.BoolVar(&o.BoundaryTrim, "boundary-trim", false, "experimental measured open-boundary trim")
	f.BoolVar(&o.AutoStructural, "auto-structural", false, "try verified analytical extrusion before the generic curve field")
	f.BoolVar(&o.SourceDetail, "source-detail", false, "simplify original surface with bounded defect repair when needed (STL only)")
	f.BoolVar(&o.SkipSourceUnfold, "skip-source-unfold", false, "skip automatic bounded repair in source-detail mode")
	f.BoolVar(&o.SourceOptimalQEM, "source-optimal-qem", false, "experimental analytic optimal 3D QEM placement in source-detail")
	f.Float64Var(&o.SourceCircularMaxFlat, "source-circular-max-flat", 0, "experimental max sampled circumferential chord in source units (0 auto/off)")
	f.Float64Var(&o.SourceCircularFlatPercent, "source-circular-flat-percent", 0, "experimental max sampled chord as percent of each stock circle (0 off)")
	f.BoolVar(&o.SourceCoaxialFillets, "source-coaxial-fillets", false, "research: also preserve coaxial shoulder fillets on measured axes")
	f.BoolVar(&o.SourceCircularFilletBands, "source-circular-fillet-bands", false, "research: preserve circular tangent loops and curvature-adaptive source samples")
	f.BoolVar(&o.SourceCircularFillets, "source-circular-fillets", false, "research: preserve detected circular fillet tangent loops (heap reducer)")
	f.BoolVar(&o.SourceConcentricFacets, "source-concentric-facets", false, "research: compatible angular lattice on measured circular strips; requires structured")
	f.BoolVar(&o.SourceCircularStructured, "source-circular-structured", false, "research: independently retessellate detected circular/toric strips with shared exact boundaries")
	f.BoolVar(&o.SourceCircularSelect, "source-circular-select", false, "experimental: score and select circular/toric strips independently using final corrected residual and the requested flat cap (requires a flat target)")
	f.Float64Var(&o.SourceCircularProfileTolerance, "source-circular-profile-tol", 0, "with structured strips: max meridional/profile sagitta in source units (0 auto)")
	f.BoolVar(&o.SourceFeatureGraph, "source-feature-graph", false, "experimental integrated feature graph: planar -> circular strips -> generic heap with deterministic budget allocation")
	f.BoolVar(&o.SourcePrimitiveRoute, "source-primitive-route", false, "experimental: detect isolated plane/cylinder/cone primitives and replay canonical geometry with held-out gates")
	f.BoolVar(&o.SourceMixedTrim, "source-mixed-trim", false, "experimental: fixed-trim retessellation of connected planar and cylindrical/conic regions with unchanged shared boundaries")
	f.Float64Var(&o.SourcePrimitiveTolerance, "source-primitive-tol", 0, "primitive fit/replay tolerance as a fraction of rotation-invariant intrinsic extent (0 auto .00085)")
	f.Float64Var(&o.SourcePrimitiveChordPercent, "source-primitive-chord-percent", 0, "primitive replay maximum chord as percent of maximum radius (0 auto 8)")
	f.BoolVar(&o.SourceHeapSimplify, "source-heap-simplify", false, "experimental persistent-heap incremental simplifier in source-detail")
	f.BoolVar(&o.SourcePlanarRegions, "source-planar-regions", false, "experimental exact coplanar region fast path before source-detail QEM")
	f.BoolVar(&o.SourcePlanarNear, "source-planar-near", false, "with -source-planar-regions: separate tolerance-bounded near-planar mode")
	f.Float64Var(&o.SourceCollapseError, "source-collapse-error", .045, "normalized source-detail collapse error")
	f.Float64Var(&o.SourceFeatureAngle, "source-feature-angle", 28, "crease angle used for optional feature weighting")
	f.Float64Var(&o.SourceFeatureWeight, "source-feature-weight", 0, "optional alternate crease-weighted candidate; compared against baseline")
	f.Float64Var(&o.SourceRepairLimit, "source-repair-limit", .05, "normalized maximum local untangle move (0 disables)")
	f.IntVar(&o.Target, "target", 0, "triangle target (0=automatic)")
	f.Float64Var(&o.Spacing, "spacing", 2, "normalized section spacing")
	f.Float64Var(&o.Grid, "grid", 1.3, "normalized lattice spacing")
	f.Float64Var(&o.Support, "support", 0, "normalized field support (0=automatic)")
	f.Float64Var(&o.Tolerance, "tolerance", .5, "normalized area/local P95 target")
	f.Float64Var(&o.RelativeTolerance, "relative-goal", 0, "fraction of rotation-invariant intrinsic extent (0 off; goal-units overrides)")
	f.Float64Var(&o.AbsoluteTolerance, "goal-units", 0, "absolute P95 target in input units, overrides tolerance (0=off)")
	f.Float64Var(&o.FitTolerance, "fit-tolerance", .14, "normalized spline fitting tolerance")
	f.Float64Var(&o.Quantization, "quantization", 128, "position control quantization steps per normalized unit")
	f.Float64Var(&o.Padding, "padding", 0, "additional normalized lattice padding")
	f.Float64Var(&o.CollapseError, "collapse-error", .11, "quadric collapse maximum error")
	f.Float64Var(&o.MinDot, "min-dot", .65, "minimum normal dot for contraction")
	f.Float64Var(&o.AngleX, "angle-x", 0, "section frame rotation X degrees")
	f.Float64Var(&o.AngleY, "angle-y", 0, "section frame rotation Y degrees")
	f.Float64Var(&o.AngleZ, "angle-z", 0, "section frame rotation Z degrees")
	f.Float64Var(&o.AngleStep, "angle-step", 15, "angle search step degrees")
	f.BoolVar(&o.AngleSearch, "angle-search", false, "evaluate candidate section frames")
	f.BoolVar(&o.HermiteQEF, "hermite", false, "experimental Hermite corner solve")
	f.BoolVar(&o.Slab, "slab", false, "force rolling lattice and allow larger bounded grid")
	f.BoolVar(&o.CleanSource, "clean-source", false, "remove degenerate/duplicate measurement faces")
	f.IntVar(&o.PairMode, "pair-mode", 0, "0 off, 1 translated/offset, 2 overlapping straight, 3 plus normals")
	f.Float64Var(&o.PairResidual, "pair-residual", .09, "max normalized pair residual")
	f.Float64Var(&o.PairSeparation, "pair-separation", 3, "max normalized pair separation")
	f.Float64Var(&o.PairWorsening, "pair-worsening", .015, "max allowed per-sample source error increase")
	f.Float64Var(&o.PairStrength, "pair-strength", 1, "pair constraint strength")
	f.BoolVar(&o.RepairHoles, "repair", false, "experimental bounded simple hole fan repair")
	f.Float64Var(&o.RepairPerimeter, "repair-perimeter", 6, "max normalized boundary-loop perimeter")
	f.Float64Var(&o.TinyComponent, "tiny-component", 0, "max normalized span of small detached components (0 off)")
	f.BoolVar(&o.PlanarOptimize, "planar-optimize", false, "reserve triangles and coarsen near-planar interiors")
	f.Float64Var(&o.PlanarBand, "planar-band", .2, "normalized planar detection band")
	f.Float64Var(&o.PlanarMinArea, "planar-min-area", .02, "minimum fraction of total source area")
	f.Float64Var(&o.PlanarMaxEdge, "planar-max-edge", 27, "normalized planar maximum edge")
	f.Float64Var(&o.PlanarMaxError, "planar-max-error", .014, "normalized planar collapse error")
	f.Float64Var(&o.PlanarGoalUnits, "planar-goal-units", 0, "absolute planar P95 goal, 0 uses general goal")
	f.IntVar(&o.PlanarReserve, "planar-reserve", 0, "triangle reserve before planar simplification (0 auto)")

	f.IntVar(&o.Attempts, "attempts", 4, "max reconstruction candidates")
	f.IntVar(&o.DetailSamples, "detail", 20000, "independent surface samples")
	return o
}
func (o *options) build() solver.BuildOptions { return o.BuildOptions }
func output(prefix string, r solver.BuildResult) error {
	if len(r.DSH) == 0 {
		for _, suffix := range []string{".dsh", ".dsh.gz"} {
			if _, e := os.Stat(prefix + suffix); e == nil {
				return fmt.Errorf("output prefix already has a DSH recipe; choose a new prefix for STL-only output")
			} else if !errors.Is(e, os.ErrNotExist) {
				return e
			}
		}
	}
	if e := os.MkdirAll(filepath.Dir(prefix), 0755); e != nil {
		return e
	}
	for _, f := range []struct {
		path string
		data []byte
	}{{prefix + ".dsh.gz", r.DSH}, {prefix + ".stl", r.STL}} {
		if len(f.data) == 0 {
			continue
		}
		if e := os.WriteFile(f.path, f.data, 0644); e != nil {
			return e
		}
	}
	raw, e := json.MarshalIndent(r.Report, "", "  ")
	if e != nil {
		return e
	}
	if e = os.WriteFile(prefix+"-report.json", raw, 0644); e != nil {
		return e
	}
	if r.Report.Mode == "source-detail" {
		fmt.Printf("%s: %d -> %d triangles; area P95 %.5g source units; source-detail STL only; geometry-passed=%v; target-met=%v; accepted=%v\n", prefix, r.Report.Input.Triangles, r.Report.Output.Triangles, r.Report.SourceUnitsP95, r.Report.GeometryPassed, r.Report.TargetMet, r.Report.Accepted)
		if c := r.Report.SourceCircularFillets; c != nil && c.FlatRequested {
			fmt.Printf("circular features=%d; sampled-flat-target-met=%v\n", len(c.Rings)+len(c.Coaxial), c.FlatTargetMet)
		}
	} else {
		fmt.Printf("%s: %d -> %d triangles; area P95 %.5g source units; %d-byte recipe; geometry-passed=%v; target-met=%v; accepted=%v\n", prefix, r.Report.Input.Triangles, r.Report.Output.Triangles, r.Report.SourceUnitsP95, len(r.DSH), r.Report.GeometryPassed, r.Report.TargetMet, r.Report.Accepted)
	}
	return nil
}
func supported(name string) bool {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".obj", ".stl", ".ply", ".json":
		return true
	}
	return false
}
func writeSourceRepairOutput(prefix string, r solver.SourceRepairResult) error {
	for _, suffix := range []string{".dsh", ".dsh.gz"} {
		if _, e := os.Stat(prefix + suffix); e == nil {
			return fmt.Errorf("output prefix already has a DSH recipe; choose a new prefix for STL-only repair")
		} else if !errors.Is(e, os.ErrNotExist) {
			return e
		}
	}
	if e := os.MkdirAll(filepath.Dir(prefix), 0755); e != nil {
		return e
	}
	var stl bytes.Buffer
	if e := solver.WriteSTL(&stl, r.Mesh); e != nil {
		return e
	}
	if r.Report.Folds != nil {
		clear(stl.Bytes()[:80])
		label := "diagnostic only"
		if r.Report.Folds.Verified {
			label = "verified"
		}
		copy(stl.Bytes(), "Deshimator source-derived unfold "+label)
	}
	if e := os.WriteFile(prefix+".stl", stl.Bytes(), 0644); e != nil {
		return e
	}
	raw, e := json.MarshalIndent(r.Report, "", "  ")
	if e != nil {
		return e
	}
	if e = os.WriteFile(prefix+"-report.json", raw, 0644); e != nil {
		return e
	}
	p := r.Report
	fmt.Printf("%s: mode=%s source-derived=%v source-free=%v recipe-emitted=%v status=%s; %d -> %d triangles; no-reduce=%v; %d operations; unsupported=%v; elapsed=%.1f ms; STL=%d bytes; report=%s-report.json\n",
		prefix, p.Mode, p.SourceDerived, p.SourceFree, p.RecipeEmitted, p.Status, p.InputTriangles, p.OutputTriangles, p.NoReduce, len(p.AppliedOperations), p.UnsupportedReasons, p.ElapsedMS, stl.Len(), prefix)
	for _, f := range p.Residual {
		fmt.Printf("  residual %s: count=%d supported=%v\n", f.Code, f.Count, f.Supported)
	}
	return nil
}

func sourceRepairOne(s solver.Scan, prefix string, detail int) (partial bool, err error) {
	r, e := solver.RepairSourceTopologyWithOptions(s, solver.SourceRepairOptions{NoReduce: true, DetailSamples: detail})
	if e != nil {
		return false, e
	}
	if e = writeSourceRepairOutput(prefix, r); e != nil {
		return false, e
	}
	return r.Report.Status == "partial", nil
}

func sourceCommand(args []string) int {
	f := flag.NewFlagSet("source", flag.ExitOnError)
	in := f.String("in", "", "input mesh file (STL/OBJ/PLY/JSON)")
	out := f.String("out", "source-repaired", "output prefix")
	noReduce := f.Bool("no-reduce", true, "repair topology without triangle reduction (only supported mode; output = repaired input)")
	detail := f.Int("detail", 4096, "verification surface samples")
	unfold := f.Bool("unfold", false, "experimental source-derived repair of local folded slivers in closed binary STL")
	f.Parse(args)
	if *in == "" {
		log.Fatal("-in is required")
	}
	if *unfold {
		if !*noReduce {
			log.Fatal("-unfold requires -no-reduce")
		}
		src, e := os.Stat(*in)
		if e != nil {
			log.Fatal(e)
		}
		for _, suffix := range []string{".stl", "-report.json"} {
			if dst, err := os.Stat(*out + suffix); err == nil && os.SameFile(src, dst) {
				log.Fatal("choose a different output prefix to preserve the source")
			}
		}
		scan, e := solver.LoadScan(*in, 1)
		if e != nil {
			log.Fatal(e)
		}
		r, e := solver.RepairSourceFolds(scan, *detail)
		if e != nil {
			log.Fatal(e)
		}
		if e = writeSourceRepairOutput(*out, r); e != nil {
			log.Fatal(e)
		}
		a := r.Report.Folds
		fmt.Printf("  verified=%v checked=%v conflicts=%d remaining=%d trial-vertices=%d max-move=%.12g reason=%q\n", a.Verified, a.PairsChecked, len(a.Initial), len(a.Remaining), len(a.Edits), a.MaxMove, a.Rejection)
		if !a.Verified {
			return 2
		}
		return 0
	}
	if !*noReduce {
		log.Fatal("source repair currently supports only -no-reduce topology repair; triangle reduction is not implemented")
	}
	s, e := solver.LoadScan(*in, 1)
	if e != nil {
		log.Fatal(e)
	}
	partial, e := sourceRepairOne(s, *out, *detail)
	if e != nil {
		log.Fatal(e)
	}
	if partial {
		return 2
	}
	return 0
}

func sourceFallbackOne(s solver.Scan, prefix string, detail int, reason string) (bool, error) {
	r, e := solver.RepairSourceTopologyWithOptions(s, solver.SourceRepairOptions{NoReduce: true, DetailSamples: detail})
	if e != nil {
		return false, e
	}
	r.Report.FallbackReason = reason
	r.Report.Warnings = append(r.Report.Warnings, "Source-only fallback without reduction or a DSH recipe. "+reason)
	if e = writeSourceRepairOutput(prefix, r); e != nil {
		return false, e
	}
	return r.Report.Status == "partial", nil
}

// Try the already established source-detail simplifier before retaining the
// original surface. Its full geometry gate remains unchanged. Neither
// fallback may advertise a source-free recipe.
func trySourceDetailFallback(s solver.Scan, o solver.BuildOptions, reason string) (solver.BuildResult, bool, string) {
	if o.SourceDetail {
		return solver.BuildResult{}, false, reason
	}
	// Automatic simplification requires an independently comparable original
	// reference or an explicitly verified bounded preprocessing repair.
	w, _, err := solver.Normalize(s)
	if err != nil {
		return solver.BuildResult{}, false, reason + "; source reference: " + err.Error()
	}
	t := solver.TopologyOf(w.Position, w.Index)
	fans, winding := solver.ManifoldFans(w.Index, len(w.Position)/3)
	rawDefective := t.NonManifold != 0 || t.Degenerate != 0 || t.DuplicateFaces != 0 || fans != 0 || winding != 0
	if t.Components > 256 || (rawDefective && (t.Boundary != 0 || o.SkipSourceUnfold)) {
		return solver.BuildResult{}, false, reason + "; original source topology is defective or ambiguous"
	}
	o.DetailSamples = max(25000, o.DetailSamples)
	r, e := solver.BuildSourceFallback(s, o)
	if e != nil {
		return solver.BuildResult{}, false, reason + "; source-detail: " + e.Error()
	}
	if !r.Report.GeometryPassed || len(r.DSH) != 0 {
		return solver.BuildResult{}, false, reason + "; source-detail geometry gate failed"
	}
	verifiedUnfold := r.Report.SourceUnfold != nil && r.Report.SourceUnfold.Folds != nil && r.Report.SourceUnfold.Folds.Verified && r.Report.OriginalDetail != nil && r.Report.OriginalDimensions != nil
	if !verifiedUnfold {
		if rawDefective {
			return solver.BuildResult{}, false, reason + "; original defects lack verified repair"
		}
		diag, err := solver.DiagnoseSourceTopology(w)
		if err != nil || diag.TotalCrossings != 0 || solver.SourceNestedOrientationAmbiguous(diag) {
			return solver.BuildResult{}, false, reason + "; original source has unresolved geometric intersections or ambiguous nesting"
		}
		for _, finding := range diag.Findings {
			if finding.Code == solver.SourceCodeShellTouching || finding.Code == solver.SourceCodeShellIntersecting || finding.Code == solver.SourceCodeInvertedShell {
				return solver.BuildResult{}, false, reason + "; original source has ambiguous shell relations"
			}
		}
	}
	r.Report.FallbackReason = reason
	r.Report.Warnings = append(r.Report.Warnings, "Selected independently validated source-detail STL. No DSH recipe was emitted.")
	return r, true, reason
}

const repairFirstReason = "Closed input has topology defects. Skipped curve reconstruction to verify a bounded source repair before reduction"

// Both native pack and the browser use this dispatcher. A nonempty
// reason requests the existing diagnostic, unreduced source fallback.
// Explicit source mode, user opt-outs and valid curve inputs are preserved.
func buildForExport(s solver.Scan, o solver.BuildOptions, repairFirst, fallback bool) (solver.BuildResult, string, error) {
	reason := repairFirstReason
	if !repairFirst || o.SourceDetail || o.SkipSourceUnfold || !solver.ClosedSourceNeedsRepair(s) {
		r, err := solver.Build(s, o)
		if !fallback || (err == nil && r.Report.GeometryPassed) {
			return r, "", err
		}
		reason = "geometry gate failed"
		if err != nil {
			reason = err.Error()
		}
	}
	r, ok, why := trySourceDetailFallback(s, o, reason)
	if ok {
		return r, "", nil
	}
	return solver.BuildResult{}, why, nil
}

func packOne(s solver.Scan, o solver.BuildOptions, prefix string, detail int, repairFirst, fallback bool) (bool, error) {
	r, reason, err := buildForExport(s, o, repairFirst, fallback)
	if err != nil {
		return false, err
	}
	if reason != "" {
		return sourceFallbackOne(s, prefix, detail, reason)
	}
	if r.Report.FallbackReason != "" {
		fmt.Println("Source-detail route:", r.Report.FallbackReason)
	}
	return false, output(prefix, r)
}

func pack(args []string, batch bool) {
	f := flag.NewFlagSet("pack", flag.ExitOnError)
	in := f.String("in", "", "input mesh file or folder")
	out := f.String("out", "result", "output prefix or batch folder")
	o := opts(f)
	safeFallback := f.Bool("safe-fallback", false, "also try validated source fallback on curve failure. Closed defective inputs route to repair first by default. Set false explicitly to disable both")
	sourceRepair := f.Bool("source-repair", false, "source-derived topology repair only: no triangle reduction, no DSH curve recipe, labeled report")
	noReduce := f.Bool("no-reduce", true, "with -source-repair: topology repair without triangle reduction (only supported mode)")
	sourceDetail := f.Int("source-detail-samples", 4096, "with -source-repair: verification surface samples")
	f.Parse(args)
	// Preserve the curve-only default for clean inputs. Explicit false
	// disables even preflight routing, including in batch mode.
	repairFirst := true
	f.Visit(func(f *flag.Flag) {
		if f.Name == "safe-fallback" {
			repairFirst = *safeFallback
		}
	})

	if *in == "" {
		log.Fatal("-in is required")
	}
	if *sourceRepair {
		if o.SourceDetail {
			log.Fatal("choose source repair or source-detail, not both")
		}
		if !*noReduce {
			log.Fatal("source repair currently supports only -no-reduce topology repair; triangle reduction is not implemented")
		}
		if batch {
			entries, e := os.ReadDir(*in)
			if e != nil {
				log.Fatal(e)
			}
			fail, partial := 0, false
			for _, v := range entries {
				if v.IsDir() || !supported(v.Name()) {
					continue
				}
				p := filepath.Join(*in, v.Name())
				s, e := solver.LoadScan(p, 1)
				if e == nil {
					var part bool
					part, e = sourceRepairOne(s, filepath.Join(*out, v.Name()), *sourceDetail)
					partial = partial || part
				}
				if e != nil {
					log.Printf("%s: %v", p, e)
					fail++
				}
			}
			if fail > 0 {
				os.Exit(1)
			}
			if partial {
				os.Exit(2)
			}
			return
		}
		s, e := solver.LoadScan(*in, 1)
		if e != nil {
			log.Fatal(e)
		}
		partial, e := sourceRepairOne(s, *out, *sourceDetail)
		if e != nil {
			log.Fatal(e)
		}
		if partial {
			os.Exit(2)
		}
		return
	}
	if batch {
		entries, e := os.ReadDir(*in)
		if e != nil {
			log.Fatal(e)
		}
		fail := 0
		partialFallback := false
		for _, v := range entries {
			if v.IsDir() || !supported(v.Name()) {
				continue
			}
			p := filepath.Join(*in, v.Name())
			s, e := solver.LoadScan(p, 1)
			if e == nil {
				var partial bool
				partial, e = packOne(s, o.build(), filepath.Join(*out, v.Name()), *sourceDetail, repairFirst, *safeFallback)
				partialFallback = partialFallback || partial
			}
			if e != nil {
				log.Printf("%s: %v", p, e)
				fail++
			}
		}
		if fail > 0 {
			os.Exit(1)
		}
		if partialFallback {
			os.Exit(2)
		}
		return
	}
	s, e := solver.LoadScan(*in, 1)
	if e != nil {
		log.Fatal(e)
	}
	partial, e := packOne(s, o.build(), *out, *sourceDetail, repairFirst, *safeFallback)
	if e != nil {
		log.Fatal(e)
	}
	if partial {
		os.Exit(2)
	}
}
func demo(args []string) {
	f := flag.NewFlagSet("demo", flag.ExitOnError)
	kind := f.String("kind", "torus", "sphere, torus, wavy, cube")
	out := f.String("out", "demo", "output prefix")
	o := opts(f)
	f.Parse(args)
	s, e := solver.Demo(*kind)
	if e != nil {
		log.Fatal(e)
	}
	r, e := solver.Build(s, o.build())
	if e != nil {
		log.Fatal(e)
	}
	if e = output(*out, r); e != nil {
		log.Fatal(e)
	}
}
func readDSH(in io.Reader) (solver.Result, solver.Config, error) {
	b := bufio.NewReader(in)
	h, e := b.Peek(2)
	if e != nil {
		return solver.Result{}, solver.Config{}, e
	}
	if h[0] == 0x1f && h[1] == 0x8b {
		gz, e := gzip.NewReader(b)
		if e != nil {
			return solver.Result{}, solver.Config{}, e
		}
		defer gz.Close()
		return solver.SolveDeshimator(gz, nil)
	}
	return solver.SolveDeshimator(b, nil)
}
func unpack(args []string) {
	f := flag.NewFlagSet("unpack", flag.ExitOnError)
	in := f.String("in", "", "self-contained Deshimator")
	out := f.String("out", "reconstructed.stl", "STL output")
	f.Parse(args)
	if *in == "" {
		log.Fatal("-in required")
	}
	file, e := os.Open(*in)
	if e != nil {
		log.Fatal(e)
	}
	defer file.Close()
	r, _, e := readDSH(file)
	if e != nil {
		log.Fatal(e)
	}
	w, e := os.Create(*out)
	if e != nil {
		log.Fatal(e)
	}
	if e = solver.WriteSTL(w, r.Mesh); e != nil {
		log.Fatal(e)
	}
	w.Close()
	fmt.Printf("Regenerated %d triangles in %.1f ms -> %s\n", r.Mesh.Triangles, r.TotalMS, *out)
}
func queryOptions(q url.Values) (solver.BuildOptions, error) {
	o := solver.BuildOptions{}
	for k, v := range map[string]*float64{"source-circular-max-flat": &o.SourceCircularMaxFlat, "source-circular-flat-percent": &o.SourceCircularFlatPercent, "source-circular-profile-tol": &o.SourceCircularProfileTolerance, "source-primitive-tol": &o.SourcePrimitiveTolerance, "source-primitive-chord-percent": &o.SourcePrimitiveChordPercent, "source-collapse-error": &o.SourceCollapseError, "source-feature-angle": &o.SourceFeatureAngle, "source-feature-weight": &o.SourceFeatureWeight, "source-repair-limit": &o.SourceRepairLimit, "spacing": &o.Spacing, "grid": &o.Grid, "support": &o.Support, "tolerance": &o.Tolerance, "goal-units": &o.AbsoluteTolerance, "relative-goal": &o.RelativeTolerance, "fit-tolerance": &o.FitTolerance, "quantization": &o.Quantization, "padding": &o.Padding, "collapse-error": &o.CollapseError, "min-dot": &o.MinDot, "angle-x": &o.AngleX, "angle-y": &o.AngleY, "angle-z": &o.AngleZ, "angle-step": &o.AngleStep, "pair-residual": &o.PairResidual, "pair-separation": &o.PairSeparation, "pair-worsening": &o.PairWorsening, "pair-strength": &o.PairStrength, "repair-perimeter": &o.RepairPerimeter, "tiny-component": &o.TinyComponent, "planar-band": &o.PlanarBand, "planar-min-area": &o.PlanarMinArea, "planar-max-edge": &o.PlanarMaxEdge, "planar-max-error": &o.PlanarMaxError, "planar-goal-units": &o.PlanarGoalUnits} {
		if s := q.Get(k); s != "" {
			n, e := strconv.ParseFloat(s, 64)
			if e != nil {
				return o, e
			}
			*v = n
		}
	}
	for k, v := range map[string]*int{"target": &o.Target, "attempts": &o.Attempts, "detail": &o.DetailSamples, "pair-mode": &o.PairMode, "planar-reserve": &o.PlanarReserve} {
		if s := q.Get(k); s != "" {
			n, e := strconv.Atoi(s)
			if e != nil {
				return o, e
			}
			*v = n
		}
	}
	for k, v := range map[string]*bool{"boundary-trim": &o.BoundaryTrim, "auto-structural": &o.AutoStructural, "source-detail": &o.SourceDetail, "skip-source-unfold": &o.SkipSourceUnfold, "source-optimal-qem": &o.SourceOptimalQEM, "source-heap-simplify": &o.SourceHeapSimplify, "source-circular-fillets": &o.SourceCircularFillets, "source-circular-fillet-bands": &o.SourceCircularFilletBands, "source-coaxial-fillets": &o.SourceCoaxialFillets, "source-circular-structured": &o.SourceCircularStructured, "source-concentric-facets": &o.SourceConcentricFacets, "source-circular-select": &o.SourceCircularSelect, "source-feature-graph": &o.SourceFeatureGraph, "source-primitive-route": &o.SourcePrimitiveRoute, "source-mixed-trim": &o.SourceMixedTrim, "source-planar-regions": &o.SourcePlanarRegions, "source-planar-near": &o.SourcePlanarNear, "angle-search": &o.AngleSearch, "hermite": &o.HermiteQEF, "slab": &o.Slab, "clean-source": &o.CleanSource, "repair": &o.RepairHoles, "planar-optimize": &o.PlanarOptimize} {
		if raw := q.Get(k); raw != "" {
			b, e := strconv.ParseBool(raw)
			if e != nil {
				return o, e
			}
			*v = b
		}
	}

	return o, nil
}

type webSourceRepairResult struct {
	Mesh         solver.Mesh               `json:"mesh"`
	Source       *solver.Mesh              `json:"source,omitempty"`
	SourceRepair solver.SourceRepairReport `json:"sourceRepair"`
	STL          []byte                    `json:"stl"`
}

func buildWebSourceRepair(scan solver.Scan, detail int) (webSourceRepairResult, error) {
	r, e := solver.RepairSourceTopologyWithOptions(scan, solver.SourceRepairOptions{NoReduce: true, DetailSamples: detail})
	if e != nil {
		return webSourceRepairResult{}, e
	}
	var stl bytes.Buffer
	if e = solver.WriteSTL(&stl, r.Mesh); e != nil {
		return webSourceRepairResult{}, e
	}
	out := webSourceRepairResult{Mesh: r.Mesh, SourceRepair: r.Report, STL: stl.Bytes()}
	if len(scan.Index)/3 <= 250000 {
		out.Source = &solver.Mesh{Position: scan.Position, Index: scan.Index, Vertices: len(scan.Position) / 3, Triangles: len(scan.Index) / 3}
	}
	return out, nil
}
func webBuild(scan solver.Scan, o solver.BuildOptions, q url.Values) (any, error) {
	if raw := q.Get("source-repair"); raw != "" {
		repair, e := strconv.ParseBool(raw)
		if e != nil {
			return nil, e
		}
		if repair {
			if o.SourceDetail {
				return nil, fmt.Errorf("choose source repair or source-detail, not both")
			}
			return buildWebSourceRepair(scan, o.DetailSamples)
		}
	}
	fallback := false
	if raw := q.Get("safe-fallback"); raw != "" {
		var err error
		fallback, err = strconv.ParseBool(raw)
		if err != nil {
			return nil, err
		}
	}
	r, reason, err := buildForExport(scan, o, fallback, fallback)
	if err != nil {
		return nil, err
	}
	if reason == "" {
		return r, nil
	}
	f, err := buildWebSourceRepair(scan, o.DetailSamples)
	if err != nil {
		return nil, err
	}
	f.SourceRepair.FallbackReason = reason
	f.SourceRepair.Warnings = append(f.SourceRepair.Warnings, "Source-only fallback without reduction or a DSH recipe. "+reason)
	return f, nil
}
func serve(args []string) {
	f := flag.NewFlagSet("serve", flag.ExitOnError)
	port := f.Int("port", 48921, "local port")
	helper := f.String("union-helper", defaultUnionHelper(), "explicit native union backend (experimental)")
	f.Parse(args)
	address := fmt.Sprintf("127.0.0.1:%d", *port)
	mime.AddExtensionType(".mjs", "text/javascript")
	mime.AddExtensionType(".js", "text/javascript")
	static, _ := fs.Sub(deshimator.Assets, "web")
	mux := http.NewServeMux()
	mux.Handle("/", http.FileServer(http.FS(static)))
	slot := make(chan struct{}, 1)
	handle := func(fn func(http.ResponseWriter, *http.Request) error) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			if r.Method != "POST" {
				http.Error(w, "POST required", 405)
				return
			}
			if o := r.Header.Get("Origin"); o != "" {
				u, e := url.Parse(o)
				if e != nil || u.Scheme != "http" || u.Host != r.Host {
					http.Error(w, "same origin only", 403)
					return
				}
			}
			select {
			case slot <- struct{}{}:
				defer func() { <-slot }()
			case <-r.Context().Done():
				return
			}
			defer func() {
				if e := recover(); e != nil {
					log.Printf("job panic: %v", e)
					http.Error(w, "mesh processing failed", 422)
				}
			}()
			if e := fn(w, r); e != nil {
				http.Error(w, e.Error(), 422)
			}
		}
	}
	send := func(w http.ResponseWriter, v any) error {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		return json.NewEncoder(w).Encode(v)
	}
	mux.HandleFunc("/api/demo", handle(func(w http.ResponseWriter, r *http.Request) error {
		o, e := queryOptions(r.URL.Query())
		if e != nil {
			return e
		}
		s, e := solver.Demo(r.URL.Query().Get("kind"))
		if e != nil {
			return e
		}
		q, e := webBuild(s, o, r.URL.Query())
		if e != nil {
			return e
		}
		return send(w, q)
	}))
	mux.HandleFunc("/api/reconstruct", handle(func(w http.ResponseWriter, r *http.Request) error {
		name := r.URL.Query().Get("name")
		if !supported(name) {
			return errors.New("supported input: OBJ, STL, ASCII PLY, or indexed mesh JSON")
		}
		o, e := queryOptions(r.URL.Query())
		if e != nil {
			return e
		}
		tmp, e := os.CreateTemp("", "deshimator-*"+strings.ToLower(filepath.Ext(name)))
		if e != nil {
			return e
		}
		defer os.Remove(tmp.Name())
		_, e = io.Copy(tmp, http.MaxBytesReader(w, r.Body, 128<<20))
		tmp.Close()
		if e != nil {
			return e
		}
		s, e := solver.LoadScan(tmp.Name(), 1)
		if e != nil {
			return e
		}
		if r.URL.Query().Get("lod") == "true" {
			result, err := buildWebLOD(s, r.URL.Query(), nil)
			if err != nil {
				return err
			}
			return send(w, result)
		}
		if r.URL.Query().Get("mesh-preview") == "true" {
			if len(s.Index)/3 > 350000 {
				return fmt.Errorf("input preview limit is 350,000 triangles; you can still run the native solver")
			}
			return send(w, map[string]any{"mesh": solver.Mesh{Position: s.Position, Index: s.Index, Vertices: len(s.Position) / 3, Triangles: len(s.Index) / 3}})
		}
		if r.URL.Query().Get("assembly-inspect") == "true" {
			p, err := solver.InspectAssembly(s)
			if err != nil {
				return err
			}
			out := map[string]any{"preview": p, "mergeAvailable": *helper != ""}
			if p.Components > 1 && len(s.Index)/3 <= 350000 {
				out["mesh"] = solver.Mesh{Position: s.Position, Index: s.Index, Vertices: len(s.Position) / 3, Triangles: len(s.Index) / 3}
			}
			return send(w, out)
		}
		if r.URL.Query().Get("assembly-choice") == "merge" {
			u, err := webUnion(r.Context(), s, *helper)
			if err != nil {
				return err
			}
			return send(w, u)
		}
		if r.URL.Query().Get("assembly-choice") != "" {
			a, err := webComponentAssembly(s, o, r.URL.Query())
			if err != nil {
				return err
			}
			return send(w, a)
		}
		q, e := webBuild(s, o, r.URL.Query())
		if e != nil {
			return e
		}
		return send(w, q)
	}))
	mux.HandleFunc("/api/import", handle(func(w http.ResponseWriter, r *http.Request) error {
		q, c, e := readDSH(http.MaxBytesReader(w, r.Body, 64<<20))
		if e != nil {
			return e
		}
		var stl bytes.Buffer
		if e = solver.WriteSTL(&stl, q.Mesh); e != nil {
			return e
		}
		return send(w, map[string]any{"mesh": q.Mesh, "stl": stl.Bytes(), "config": c, "imported": true, "solveMs": q.TotalMS, "stream": q.Stream})
	}))
	guard := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Host != address && r.Host != fmt.Sprintf("localhost:%d", *port) {
			http.Error(w, "local host only", 403)
			return
		}
		w.Header().Set("X-Content-Type-Options", "nosniff")
		mux.ServeHTTP(w, r)
	})
	log.Printf("Deshimator: http://%s/ (local only)", address)
	server := &http.Server{Addr: address, Handler: guard, ReadHeaderTimeout: 5 * time.Second, IdleTimeout: 30 * time.Second}
	log.Fatal(server.ListenAndServe())
}
func nativeMain() {
	if len(os.Args) == 1 {
		serve(nil)
		return
	}
	args := os.Args[2:]
	switch os.Args[1] {
	case "serve":
		serve(args)
	case "pack":
		pack(args, false)
	case "batch":
		pack(args, true)
	case "demo":
		demo(args)
	case "unpack":
		unpack(args)
	case "merge":
		if code := mergeCommand(args); code != 0 {
			os.Exit(code)
		}
	case "components":
		if code := componentsCommand(args); code != 0 {
			os.Exit(code)
		}
	case "lod":
		if code := lodCommand(args); code != 0 {
			os.Exit(code)
		}
	case "source":
		if code := sourceCommand(args); code != 0 {
			os.Exit(code)
		}
	case "help", "-h", "--help":
		fmt.Println("deshimator [serve | pack | batch | demo | unpack | source | components | merge | lod]")
	default:
		log.Fatal("unknown command; use 'help'")
	}
}

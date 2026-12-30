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
	f.BoolVar(&o.AutoStructural, "auto-structural", false, "try verified extrusion, stepped solids, constant/variable arc sweeps or revolution before the generic curve field")
	f.BoolVar(&o.SourceDetail, "source-detail", false, "simplify original surface with exact seam cleanup (STL only)")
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
	f.BoolVar(&o.CompleteCells, "complete-cells", false, "experimental keep all finite sign-crossing edges")
	f.BoolVar(&o.ThinAware, "thin-aware", false, "experimental measured-thickness lattice sizing")
	f.BoolVar(&o.CurvatureOnly, "curvature-only", false, "experimental guide-only reconstruction, no planar sections")
	f.IntVar(&o.CurvatureSeeds, "curvature-seeds", 0, "experimental additional intrinsic surface-guide seed budget (0 off)")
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
	} else {
		fmt.Printf("%s: %d -> %d triangles; area P95 %.5g source units; %d-byte recipe; geometry-passed=%v; target-met=%v; accepted=%v\n", prefix, r.Report.Input.Triangles, r.Report.Output.Triangles, r.Report.SourceUnitsP95, len(r.DSH), r.Report.GeometryPassed, r.Report.TargetMet, r.Report.Accepted)
	}
	for _, c := range r.Report.Components {
		fmt.Printf("  %s component %d: %s (%s); %d -> %d triangles; target %d; geometry-passed=%v; target-met=%v\n", prefix, c.Index, c.Mode, c.SubRecipeMagic, c.InputTriangles, c.OutputTriangles, c.Target, c.GeometryPassed, c.TargetMet)
	}
	if s := r.Report.ComponentSummary; s != nil {
		fmt.Printf("  %s combined: components %d->%d; Euler %d->%d; summed volume %.6g -> %.6g (%.4f%%); cross-component crossings=%d; worst local P95 %.5g source units\n", prefix, s.InputComponents, s.OutputComponents, s.InputEuler, s.OutputEuler, s.SummedInputVolume, s.SummedOutputVolume, s.VolumeRelativeChangePercent, s.CrossComponentCrossings, s.CombinedWorstLocalP95)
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
	sourceUnion := f.Bool("source-union", false, "explicit opt-in exact source-derived union experiment for axis-aligned orthogonal shells (NOT default; ambiguous cases retain input unchanged)")
	f.Parse(args)
	if *in == "" {
		log.Fatal("-in is required")
	}
	if *unfold {
		if *sourceUnion || !*noReduce {
			log.Fatal("-unfold requires -no-reduce and cannot be combined with -source-union")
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
	if *sourceUnion {
		s, e := solver.LoadScan(*in, 1)
		if e != nil {
			log.Fatal(e)
		}
		refused, e := sourceUnionOne(s, *out)
		if e != nil {
			log.Fatal(e)
		}
		if refused {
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

func sourceUnionOne(s solver.Scan, prefix string) (refused bool, err error) {
	r, e := solver.UnionSourceShells(s, solver.SourceUnionOptions{})
	if e != nil {
		return false, e
	}
	if e = os.MkdirAll(filepath.Dir(prefix), 0755); e != nil {
		return false, e
	}
	var stl bytes.Buffer
	if e = solver.WriteSTL(&stl, r.Mesh); e != nil {
		return false, e
	}
	if e = os.WriteFile(prefix+".stl", stl.Bytes(), 0644); e != nil {
		return false, e
	}
	raw, e := json.MarshalIndent(r.Report, "", "  ")
	if e != nil {
		return false, e
	}
	if e = os.WriteFile(prefix+"-report.json", raw, 0644); e != nil {
		return false, e
	}
	p := r.Report
	fmt.Printf("%s: mode=%s source-derived=%v source-free=%v recipe-emitted=%v explicit-opt-in=%v exact-union=%v approximate=%v status=%s refused=%v retained-input=%v; %d -> %d triangles; shells %d -> %d (net=%d); removed-internal-faces=%d; validation-passed=%v; union-volume=%.12g; elapsed=%.1f ms; STL=%d bytes; report=%s-report.json\n",
		prefix, p.Mode, p.SourceDerived, p.SourceFree, p.RecipeEmitted, p.ExplicitOptIn, p.ExactUnion, p.Approximate, p.Status, p.Refused, p.RetainedInput, p.InputTriangles, p.OutputTriangles, p.Before.VertexComponents, p.OutputShells, p.InputNetShells, p.RemovedInternalFaces, p.Validation.Passed, p.Validation.OutputSignedVolume, p.ElapsedMS, stl.Len(), prefix)
	for _, reason := range p.Reasons {
		fmt.Printf("  refused reason: %s\n", reason)
	}
	if p.Validation.Passed {
		fmt.Printf("  validation: boundary=%d nonManifold=%d components=%d expectedComponents=%d euler=%d expectedEuler=%d volumeDelta=%g residualCrossings=%d\n",
			p.Validation.OutputTopology.Boundary, p.Validation.OutputTopology.NonManifold, p.Validation.OutputTopology.Components, p.Validation.ExpectedBoundaryComponents, p.Validation.OutputTopology.Euler, p.Validation.ExpectedSurfaceEuler, p.Validation.VolumeDelta, p.Validation.ResidualProperCrossings+p.Validation.ResidualContacts+p.Validation.ResidualNearContacts)
	}
	return p.Refused, nil
}

func intersectionsCommand(args []string) int {
	f := flag.NewFlagSet("intersections", flag.ExitOnError)
	in := f.String("in", "", "input mesh file (STL/OBJ/PLY/JSON)")
	out := f.String("out", "intersections", "output prefix (writes <out>-intersections.json)")
	nearTol := f.Float64("near-tol", 0, "near-contact tolerance in input units (0 = max(1e-12, extent*1e-9))")
	samples := f.Int("samples", 16, "max sorted samples per list (capped at 16)")
	f.Parse(args)
	if *in == "" {
		log.Fatal("-in is required")
	}
	s, e := solver.LoadScan(*in, 1)
	if e != nil {
		log.Fatal(e)
	}
	d, e := solver.DiagnoseSourceIntersectionsWithOptions(s, solver.SourceIntersectionOptions{NearTolerance: *nearTol, SampleLimit: *samples})
	if e != nil {
		log.Fatal(e)
	}
	raw, e := json.MarshalIndent(d, "", "  ")
	if e != nil {
		log.Fatal(e)
	}
	if e = os.MkdirAll(filepath.Dir(*out), 0755); e != nil {
		log.Fatal(e)
	}
	path := *out + "-intersections.json"
	if e = os.WriteFile(path, raw, 0644); e != nil {
		log.Fatal(e)
	}
	c := d.Counts
	fmt.Printf("%s: mode=%s source-derived=%v source-free=%v recipe-emitted=%v; triangles=%d shells=%d; properCrossings=%d (self=%d, shellPair=%d); contacts=%d; nearContact=%d; degenerateSkipped=%d; repairStatus=%s; report=%s\n",
		*out, d.Mode, d.SourceDerived, d.SourceFree, d.RecipeEmitted, d.Triangles, d.Shells, c.ProperCrossings, d.SelfCounts.ProperCrossings, d.ShellPairCounts.ProperCrossings, c.Contacts, c.NearContact, d.DegenerateSkipped, d.Repair.Status, path)
	if d.Repair.Status == "unsupported" || d.Counts.NearContact > 0 {
		return 2
	}
	return 0
}

func pack(args []string, batch bool) {
	f := flag.NewFlagSet("pack", flag.ExitOnError)
	in := f.String("in", "", "input mesh file or folder")
	out := f.String("out", "result", "output prefix or batch folder")
	o := opts(f)
	organic := f.Bool("organic", false, "explicit original organic curve field, combine with -boundary-trim for measured open charts")
	geometryFirst := f.Bool("geometry-first", false, "experimental closed-shell GF1, target 0 defers reduction, positive targets enable validated feedback")
	sourceRepair := f.Bool("source-repair", false, "source-derived topology repair only: no triangle reduction, no DSH curve recipe, labeled report")
	noReduce := f.Bool("no-reduce", true, "explicitly defer reduction with -geometry-first, required with -source-repair")
	sourceDetail := f.Int("source-detail-samples", 4096, "with -source-repair: verification surface samples")
	f.Parse(args)
	if *in == "" {
		log.Fatal("-in is required")
	}
	if *organic && (*geometryFirst || *sourceRepair || o.AutoStructural || o.SourceDetail) {
		log.Fatal("-organic requires the original curve pathway")
	}
	if *geometryFirst {
		var deferBudget bool
		f.Visit(func(v *flag.Flag) {
			switch v.Name {
			case "geometry-first", "in", "out", "target", "detail", "tolerance", "goal-units", "relative-goal":
			case "no-reduce":
				deferBudget = *noReduce
			default:
				log.Fatalf("-%s cannot be combined with -geometry-first", v.Name)
			}
		})
		code := packGeometry(*in, *out, batch, solver.GeometryOptions{Target: o.Target, RelativeGoal: o.RelativeTolerance, AbsoluteGoal: o.AbsoluteTolerance, Tolerance: o.Tolerance, Detail: o.DetailSamples, NoReduce: deferBudget})
		if code != 0 {
			os.Exit(code)
		}
		return
	}
	if *sourceRepair {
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
		for _, v := range entries {
			if v.IsDir() || !supported(v.Name()) {
				continue
			}
			p := filepath.Join(*in, v.Name())
			s, e := solver.LoadScan(p, 1)
			if e == nil {
				var r solver.BuildResult
				r, e = buildSelected(s, o, *organic)
				if e == nil {
					e = output(filepath.Join(*out, v.Name()), r)
				}
			}
			if e != nil {
				log.Printf("%s: %v", p, e)
				fail++
			}
		}
		if fail > 0 {
			os.Exit(1)
		}
		return
	}
	s, e := solver.LoadScan(*in, 1)
	if e != nil {
		log.Fatal(e)
	}
	r, e := buildSelected(s, o, *organic)
	if e != nil {
		log.Fatal(e)
	}
	if e = output(*out, r); e != nil {
		log.Fatal(e)
	}
}
func buildSelected(s solver.Scan, o *options, organic bool) (solver.BuildResult, error) {
	r, e := solver.Build(s, o.build())
	if e == nil && organic {
		r.Report.Mode = "organic-" + r.Report.Mode
	}
	return r, e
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
	if e = r.WriteSTL(w); e != nil {
		log.Fatal(e)
	}
	w.Close()
	fmt.Printf("Regenerated %d triangles in %.1f ms -> %s\n", r.Mesh.Triangles, r.TotalMS, *out)
}
func queryOptions(q url.Values) (solver.BuildOptions, error) {
	o := solver.BuildOptions{}
	for k, v := range map[string]*float64{"source-collapse-error": &o.SourceCollapseError, "source-feature-angle": &o.SourceFeatureAngle, "source-feature-weight": &o.SourceFeatureWeight, "source-repair-limit": &o.SourceRepairLimit, "spacing": &o.Spacing, "grid": &o.Grid, "support": &o.Support, "tolerance": &o.Tolerance, "goal-units": &o.AbsoluteTolerance, "relative-goal": &o.RelativeTolerance, "fit-tolerance": &o.FitTolerance, "quantization": &o.Quantization, "padding": &o.Padding, "collapse-error": &o.CollapseError, "min-dot": &o.MinDot, "angle-x": &o.AngleX, "angle-y": &o.AngleY, "angle-z": &o.AngleZ, "angle-step": &o.AngleStep, "pair-residual": &o.PairResidual, "pair-separation": &o.PairSeparation, "pair-worsening": &o.PairWorsening, "pair-strength": &o.PairStrength, "repair-perimeter": &o.RepairPerimeter, "tiny-component": &o.TinyComponent, "planar-band": &o.PlanarBand, "planar-min-area": &o.PlanarMinArea, "planar-max-edge": &o.PlanarMaxEdge, "planar-max-error": &o.PlanarMaxError, "planar-goal-units": &o.PlanarGoalUnits} {
		if s := q.Get(k); s != "" {
			n, e := strconv.ParseFloat(s, 64)
			if e != nil {
				return o, e
			}
			*v = n
		}
	}
	for k, v := range map[string]*int{"target": &o.Target, "attempts": &o.Attempts, "detail": &o.DetailSamples, "pair-mode": &o.PairMode, "planar-reserve": &o.PlanarReserve, "curvature-seeds": &o.CurvatureSeeds} {
		if s := q.Get(k); s != "" {
			n, e := strconv.Atoi(s)
			if e != nil {
				return o, e
			}
			*v = n
		}
	}
	for k, v := range map[string]*bool{"boundary-trim": &o.BoundaryTrim, "auto-structural": &o.AutoStructural, "source-detail": &o.SourceDetail, "angle-search": &o.AngleSearch, "hermite": &o.HermiteQEF, "slab": &o.Slab, "clean-source": &o.CleanSource, "repair": &o.RepairHoles, "planar-optimize": &o.PlanarOptimize, "thin-aware": &o.ThinAware, "complete-cells": &o.CompleteCells, "curvature-only": &o.CurvatureOnly} {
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
func serve(args []string) {
	f := flag.NewFlagSet("serve", flag.ExitOnError)
	port := f.Int("port", 48921, "local port")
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
		q, e := solver.Build(s, o)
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
		q, e := solver.Build(s, o)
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
		if e = q.WriteSTL(&stl); e != nil {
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
func main() {
	if len(os.Args) == 1 {
		serve(nil)
		return
	}
	args := os.Args[2:]
	switch os.Args[1] {
	case "serve":
		serve(args)
	case "graph":
		graphCommand(args)
	case "pack":
		pack(args, false)
	case "batch":
		pack(args, true)
	case "demo":
		demo(args)
	case "unpack":
		unpack(args)
	case "source":
		if code := sourceCommand(args); code != 0 {
			os.Exit(code)
		}
	case "source-union":
		if code := sourceCommand(append([]string{"-source-union"}, args...)); code != 0 {
			os.Exit(code)
		}
	case "intersections":
		if code := intersectionsCommand(args); code != 0 {
			os.Exit(code)
		}
	case "help", "-h", "--help":
		fmt.Println("deshimator [serve | pack | graph | batch | demo | unpack | source | source-union | intersections]")
	default:
		log.Fatal("unknown command; use 'help'")
	}
}

package solve

import (
	"context"
	ir "deshimator/research/cadir"
	backend "deshimator/research/cadir/brepjs/v203318"
	"deshimator/research/holdouts/source-detail-bench/qa/audit"
	"deshimator/solver"
	"encoding/json"
	"fmt"
	"math"
	mf "meshfeatures"
	"os"
	"os/exec"
	"path/filepath"
	"time"
)

type Component struct {
	regions                     *mf.Report
	Measures                    *Measures `json:",omitempty"`
	Part                        ir.Part
	DetectedRegions, Primitives int
	Detection                   map[string]int          `json:",omitempty"`
	Patterns                    *PatternDiagnostic      `json:",omitempty"`
	Pattern                     *PatternEvidence        `json:",omitempty"`
	Shell                       *ShellEvidence          `json:",omitempty"`
	Source                      *audit.SelfReport       `json:",omitempty"`
	OriginalComparison          *audit.ComparisonReport `json:",omitempty"`
	Output                      *audit.SelfReport       `json:",omitempty"`
	Comparison                  *audit.ComparisonReport `json:",omitempty"`
	StepMeshVolume              float64                 `json:",omitempty"`
	Accepted                    bool
	Status, Reason              string
}
type Report struct {
	Action                                                                                         string
	Preflight                                                                                      *InputPreflight `json:",omitempty"`
	Parts                                                                                          []Component
	AcceptedComponents                                                                             int
	DetectedAreaFraction, NativeProximityFraction, CandidatePartAreaFraction, VerifiedAreaFraction float64
	WholeAssemblyCertified                                                                         bool
	Seconds                                                                                        float64
}
type nativeReport struct {
	Results []struct {
		ID           ID
		StepReadback bool
	}
}

func write(path string, data any) error {
	d, e := json.MarshalIndent(data, "", "  ")
	if e != nil {
		return e
	}
	return os.WriteFile(path, append(d, '\n'), 0644)
}
func registry() *ir.Registry {
	r := ir.NewRegistry()
	_ = r.Register(backend.Adapter{})
	_ = r.Register(backend.Adapter{Recovery: true})
	return r
}
func Emit(g ir.Graph, dir string) error {
	b, e := registry().Compile(g)
	if e != nil {
		return e
	}
	for _, f := range b.Files {
		path := filepath.Join(dir, f.Path)
		if e = os.MkdirAll(filepath.Dir(path), 0755); e != nil {
			return e
		}
		if e = os.WriteFile(path, f.Data, 0644); e != nil {
			return e
		}
	}
	return nil
}

// All geometry decisions are in Go. Node executes the version-pinned
// operation modules emitted from the same graph the editor receives.
func rebuild(ctx context.Context, g ir.Graph, dir, modules string) error {
	if err := Emit(g, dir); err != nil {
		return err
	}
	if len(g.Outputs) == 0 {
		return nil
	}
	if modules == "" {
		return fmt.Errorf("provide -modules or CADIR_BREPJS_NODE_MODULES for pinned brepjs and occt-wasm")
	}
	modules, e := filepath.Abs(modules)
	if e != nil {
		return e
	}
	link := filepath.Join(dir, "node_modules")
	if e = os.Symlink(modules, link); e != nil {
		return e
	}
	defer os.Remove(link)
	log, e := os.Create(filepath.Join(dir, "kernel.log"))
	if e != nil {
		return e
	}
	defer log.Close()
	ctx, cancel := context.WithTimeout(ctx, 180*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "node", "run.mjs", "exports")
	cmd.Dir = dir
	cmd.Stdout = log
	cmd.Stderr = log
	if e = cmd.Run(); e != nil {
		return fmt.Errorf("kernel %w, see %s/kernel.log", e, dir)
	}
	data, e := os.ReadFile(filepath.Join(dir, "exports", "native-report.json"))
	if e != nil {
		return e
	}
	var report nativeReport
	if e = json.Unmarshal(data, &report); e != nil {
		return e
	}
	if len(report.Results) != len(g.Outputs) {
		return fmt.Errorf("incomplete native results")
	}
	for i, x := range report.Results {
		if x.ID != g.Outputs[i] || !x.StepReadback {
			return fmt.Errorf("invalid STEP round trip for %s", x.ID)
		}
	}
	return nil
}
func (p *part) discover() (ir.Graph, error) {
	var e error
	p.report, e = mf.Analyze(p.m.Pos, p.m.Idx, mf.Options{})
	if e != nil {
		return ir.Graph{}, e
	}
	p.probe = solver.DetectAnalyticPrimitives(solver.Mesh{Position: p.m.Pos, Index: p.m.Idx, Triangles: p.m.Triangles, Vertices: len(p.m.Pos) / 3}, 25, p.m.Diag*3e-5)
	if g, ok := p.turned(); ok {
		return g, nil
	}
	if g, e := p.radial(); e == nil {
		return g, nil
	} else if p.polar != nil {
		p.polar.Reason = e.Error()
	}
	if g, ok := p.prismatic(); ok {
		return g, nil
	}
	return p.other()
}
func appendGraph(g *ir.Graph, c ir.Graph) {
	g.Layers = append(g.Layers, c.Layers...)
	g.Parameters = append(g.Parameters, c.Parameters...)
	g.Nodes = append(g.Nodes, c.Nodes...)
	g.Outputs = append(g.Outputs, c.Outputs...)
	g.Questions = append(g.Questions, c.Questions...)
	g.Assembly.Parts = append(g.Assembly.Parts, c.Assembly.Parts...)
}
func inspect(dir string, c *Component, ref *mesh) error {
	if c.Part.Output == "" {
		return nil
	}
	path := filepath.Join(dir, "exports", string(c.Part.Output)+".stl")
	m, e := audit.Load(path)
	if e != nil {
		return e
	}
	out := m.Check(path)
	out.Mesh.Path = filepath.Base(path)
	c.Output = &out
	checkPath := filepath.Join(dir, "exports", string(c.Part.Output)+".readback.stl")
	check, e := audit.Load(checkPath)
	if e != nil {
		return e
	}
	c.StepMeshVolume = check.Volume()
	if e = os.Remove(checkPath); e != nil {
		return e
	}
	if math.Abs(c.StepMeshVolume-m.Volume()) > .002*m.Volume() {
		c.Status = "rejected"
		c.Reason = "STEP readback volume differs from written mesh"
	}
	if !out.SelfValid || out.Topology.Components != 1 || out.Topology.GlobalSignedVolume <= 0 {
		c.Status = "rejected"
		c.Reason = "written solid failed independent topology checks"
	}
	if ref == nil {
		if c.Status != "rejected" {
			c.Status = "replayed"
		}
		return nil
	}
	rel := .00015334
	if c.Part.Family == "radial-pocket" {
		rel = .00136
	}
	cmp := ref.Compare(m, rel, c.Source.Topology, out.Topology)
	c.Comparison = &cmp
	if err := measure(dir, c, ref, m); err != nil {
		return err
	}
	if c.Status == "rejected" {
		return nil
	}
	c.Status = "candidate"
	if !c.Source.SelfValid {
		c.Reason = "source topology is defective, original fidelity remains unverified"
	} else if !cmp.GeometryPass || !cmp.Volume.Applicable || c.Source.Topology.Euler != out.Topology.Euler {
		c.Reason = "geometry, volume or Euler gate missed"
	} else if max(cmp.Errors.SourceToOutput.Max, cmp.Errors.OutputToSource.Max) > cmp.GoalSourceUnits {
		c.Reason = "sampled peak error exceeds goal"
	} else {
		c.Status = "verified"
		c.Accepted = true
	}
	return nil
}
func summarize(r *Report) {
	total, proposed, verified, close, detected := 0., 0., 0., 0., 0.
	for _, c := range r.Parts {
		total += c.Part.SourceArea
		if c.regions != nil {
			for _, v := range c.regions.Regions {
				if v.Model != nil {
					detected += v.Area
				}
			}
		}
		if c.Output != nil && c.Output.SelfValid && c.Status != "rejected" {
			proposed += c.Part.SourceArea
			if c.Measures != nil {
				close += c.Part.SourceArea * c.Measures.Forward.Coverage
			}
		}
		if c.Accepted {
			r.AcceptedComponents++
			verified += c.Part.SourceArea
		}
		fmt.Printf("%s  %s  %s  %s\n", c.Part.ID, c.Part.Family, c.Status, c.Reason)
	}
	if total > 0 {
		r.VerifiedAreaFraction = verified / total
		r.CandidatePartAreaFraction = proposed / total
		r.DetectedAreaFraction = detected / total
		r.NativeProximityFraction = close / total
	}
	r.WholeAssemblyCertified = len(r.Parts) == 1 && r.AcceptedComponents == 1
	if p := r.Preflight; p != nil && (p.Selected == "original" || p.PairWarning != "" || (p.ExactRepair != nil && p.ExactRepair.Status == "partial" && p.Selected != "bounded-unfold")) {
		r.WholeAssemblyCertified = false
	}
}

// Options controls generic reconstruction budgets. Zero values select the
// recorded fidelity defaults; the compact coarse preset can be requested with
// CoarseStations: 9.
type Options struct {
	CoarseStations int
	LocalPatches   int
	SubtypePatches int
	MeasuredRail   bool
	SegmentedRail  bool
	RailStrength   float64
}

func Run(ctx context.Context, action, src, out, modules string) (Report, error) {
	return RunWithOptions(ctx, action, src, out, modules, Options{})
}

func RunWithOptions(ctx context.Context, action, src, out, modules string, opt Options) (Report, error) {
	start := time.Now()
	r := Report{Action: action}
	if opt.MeasuredRail && opt.SegmentedRail {
		return r, fmt.Errorf("choose one experimental rail fitting mode")
	}
	if math.IsNaN(opt.RailStrength) || opt.RailStrength < 0 || opt.RailStrength > 1 {
		return r, fmt.Errorf("rail strength must be between 0 and 1")
	}
	var g ir.Graph
	if src == "" || out == "" {
		return r, fmt.Errorf("both -in and -out are required")
	}
	if err := os.Mkdir(out, 0755); err != nil {
		return r, err
	}
	var refs, originalRefs []*mesh
	if action == "discover" || action == "preflight" {
		raw, e := audit.Load(src)
		if e != nil {
			return r, e
		}
		preflight, prepared, originals, e := prepareCADInput(raw)
		r.Preflight = &preflight
		refs, originalRefs = prepared, originals
		if e != nil {
			_ = write(filepath.Join(out, "report.json"), r)
			return r, e
		}
		fmt.Printf("source preflight: %s, %d -> %d triangles, %d components\n", preflight.Selected, preflight.RawTriangles, preflight.WorkingTriangles, preflight.Parts)
		if action == "preflight" {
			r.Seconds = time.Since(start).Seconds()
			return r, write(filepath.Join(out, "report.json"), r)
		}
		g = blank()
		if preflight.Selected == "original" {
			g.Questions = append(g.Questions, ir.Question{ID: "source-repair-review", Summary: preflight.Reason, Status: "suspected-source-artifact"})
		}
		if preflight.ExactRepair != nil && preflight.ExactRepair.Status == "partial" && preflight.Selected != "bounded-unfold" {
			g.Questions = append(g.Questions, ir.Question{ID: "source-residual-review", Status: "suspected-source-artifact", Summary: fmt.Sprintf("Initial repair reported remaining ambiguity: %v. See source preflight and independent per-part audit; a clean output does not establish an originally valid source.", preflight.ExactRepair.UnsupportedReasons)})
		}
		if preflight.PairWarning != "" {
			g.Questions = append(g.Questions, ir.Question{ID: "source-pair-review", Summary: preflight.PairWarning, Status: "ambiguous"})
		}
		for i, pair := range preflight.SourcePairs {
			if pair.Relation != "disjoint" {
				g.Questions = append(g.Questions, ir.Question{ID: ID(fmt.Sprintf("source-pair-%04d", i)), Status: "ambiguous", Summary: fmt.Sprintf("Source components %d and %d: %s; preserved separately, no automatic union or cavity interpretation.", pair.A, pair.B, pair.Relation)})
			}
		}
		for i, m := range refs {
			report := *preflight.PartReports[i].Working
			id := ID(fmt.Sprintf("part-%04d", i))
			p := &part{m: m, id: id, area: report.Topology.SurfaceArea, scale: m.ExtentDiameter(), coarseStations: opt.CoarseStations, localPatches: opt.LocalPatches, subtypePatches: opt.SubtypePatches, measuredRail: opt.MeasuredRail, segmentedRail: opt.SegmentedRail, railStrength: opt.RailStrength}
			fmt.Printf("measure %s, %d faces\n", id, m.Triangles)
			var cg ir.Graph
			var err error
			if p.area <= 0 || p.scale <= 0 {
				err = fmt.Errorf("isolated zero-area source record, no physical solid")
			} else {
				cg, err = p.discover()
			}
			c := Component{Status: "missing", Source: &report, Pattern: p.polar, Shell: p.shell, Detection: p.ops}
			if p.report != nil {
				c.regions = p.report
				c.DetectedRegions = len(p.report.Regions)
				c.Primitives = len(p.probe.Regions)
				c.Patterns = summarizePatterns(p.report)
			}
			if err != nil {
				cg = blank()
				c.Reason = err.Error()
				cg.Assembly.Parts = []ir.Part{{ID: id, Family: "unresolved", SourceArea: p.area}}
				cg.Questions = []ir.Question{{ID: id + "-review", Summary: c.Reason, Status: "missing", Evidence: &ir.Evidence{BoundsMin: V(m.Lo), BoundsMax: V(m.Hi), Area: p.area}}}
			}
			c.Part = cg.Assembly.Parts[0]
			if !report.SelfValid {
				cg.Questions = append(cg.Questions, ir.Question{ID: id + "-source-defects", Status: "suspected-source-artifact", Summary: fmt.Sprintf("Unresolved source defects: %v", report.SelfReasons), Evidence: &ir.Evidence{BoundsMin: V(m.Lo), BoundsMax: V(m.Hi), Area: p.area}})
			}
			appendGraph(&g, cg)
			r.Parts = append(r.Parts, c)
		}
	} else {
		data, e := os.ReadFile(src)
		if e != nil {
			return r, e
		}
		g, e = ir.Decode(data)
		if e != nil {
			return r, e
		}
		if g.Assembly == nil {
			return r, fmt.Errorf("replay requires a recovery graph, use emit for legacy graphs")
		}
		for _, p := range g.Assembly.Parts {
			r.Parts = append(r.Parts, Component{Part: p, Status: "missing"})
		}
	}
	if e := rebuild(ctx, g, out, modules); e != nil {
		_ = write(filepath.Join(out, "report.json"), r)
		return r, e
	}
	for i := range r.Parts {
		c := &r.Parts[i]
		var ref *mesh
		if refs != nil {
			ref = refs[i]
		}
		if e := inspect(out, c, ref); e != nil {
			return r, e
		}
		if ref != nil && c.Output != nil {
			if originalRefs[i] != nil {
				original := originalRefs[i]
				native, err := audit.Load(filepath.Join(out, "exports", string(c.Part.Output)+".stl"))
				if err != nil {
					return r, err
				}
				cmp := original.Compare(native, c.Comparison.RelativeGoal, r.Preflight.PartReports[i].BeforeLocalRepair.Topology, c.Output.Topology)
				c.OriginalComparison = &cmp
				if c.Accepted && (!cmp.FitPass || !cmp.AxisPass || max(cmp.Errors.SourceToOutput.Max, cmp.Errors.OutputToSource.Max) > cmp.GoalSourceUnits) {
					c.Accepted = false
					c.Status, c.Reason = "candidate", "Reconstruction passes repaired reference but misses original-surface check."
				}
			}
			cmp := c.Comparison
			summary := c.Reason
			if c.Accepted {
				summary = "Native STEP readback and independent written-surface gates passed."
				if c.OriginalComparison != nil {
					summary += " Raw surface and bounds checked separately after bounded repair."
				}
			}
			g.Questions = append(g.Questions, ir.Question{ID: c.Part.ID + "-audit", Feature: c.Part.Output, Summary: summary, Status: map[string]string{"verified": "solved", "candidate": "candidate", "rejected": "rejected"}[c.Status],
				Evidence: &ir.Evidence{Area: c.Part.SourceArea, BoundsMin: V(ref.Lo), BoundsMax: V(ref.Hi), ForwardP95: cmp.Errors.SourceToOutput.P95, ReverseP95: cmp.Errors.OutputToSource.P95, MaxError: max(cmp.Errors.SourceToOutput.Max, cmp.Errors.OutputToSource.Max)}})
		}
	}
	if refs != nil {
		data, e := g.Marshal()
		if e != nil {
			return r, e
		}
		if e = os.WriteFile(filepath.Join(out, "graph.json"), append(data, '\n'), 0644); e != nil {
			return r, e
		}
	}
	summarize(&r)
	r.Seconds = time.Since(start).Seconds()
	return r, write(filepath.Join(out, "report.json"), r)
}

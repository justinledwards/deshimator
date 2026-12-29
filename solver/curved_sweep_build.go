package solver

import (
	"bytes"
	"compress/gzip"
	"fmt"
	"io"
	"time"
)

var sweepMagic = [8]byte{'D', 'S', 'H', 'S', '1', 0, 0, 0}
var variableSweepMagic = [8]byte{'D', 'S', 'H', 'S', '2', 0, 0, 0}

// BuildCurvedSweep is a proposed analytic family, never a privileged bypass
// of our validation framework. Recheck physical float32 STL geometry after
// the normalized detector, including material volume and independent error.
func BuildCurvedSweep(input Scan, o BuildOptions) (BuildResult, error) {
	return buildAnalyticSweep(input, o, false)
}
func BuildVariableSweep(input Scan, o BuildOptions) (BuildResult, error) {
	return buildAnalyticSweep(input, o, true)
}
func buildAnalyticSweep(input Scan, o BuildOptions, variable bool) (BuildResult, error) {
	start := time.Now()
	var out BuildResult
	if !finite(o.RelativeTolerance) || o.RelativeTolerance < 0 || !finite(o.AbsoluteTolerance) || o.AbsoluteTolerance < 0 {
		return out, fmt.Errorf("invalid sweep tolerance")
	}
	if o.RelativeTolerance > 0 && o.AbsoluteTolerance == 0 {
		o.AbsoluteTolerance = o.RelativeTolerance * IntrinsicExtent(input)
	}
	s, tr, e := Normalize(input)
	if e != nil {
		return out, e
	}
	t0 := TopologyOf(s.Position, s.Index)
	if o.Target <= 0 {
		o.Target = min(10000, max(4, t0.Triangles/8))
	}
	if o.DetailSamples == 0 {
		o.DetailSamples = 20000
	}
	if o.Tolerance == 0 {
		o.Tolerance = .5
	}
	if o.AbsoluteTolerance > 0 {
		o.Tolerance = o.AbsoluteTolerance / tr.Scale
	}
	if o.DetailSamples < 1000 || o.DetailSamples > 100000 || o.Target < 1 || o.Target > 2000000 || !finite(o.Tolerance) || o.Tolerance <= 0 {
		return out, fmt.Errorf("invalid sweep target or detail samples")
	}
	tstart := time.Now()
	var m Mesh
	var dr CurvedSweepReport
	var packet []byte
	magic, mode := sweepMagic, "analytic-curved-sweep"
	warning := "Verified bounded planar circular-arc sweep of a constant solid profile; not an arbitrary variable-profile sweep."
	if variable {
		r, vr, err := DiscoverVariableSweep(s, o.Tolerance, o.Target)
		if err != nil {
			return out, err
		}
		dr = vr.CurvedSweepReport
		m, e = GenerateVariableSweep(r)
		if e == nil {
			packet, e = EncodeVariableSweepPacket(r, tr)
		}
		magic, mode = variableSweepMagic, "analytic-variable-sweep"
		warning = "Verified bounded planar circular-arc sweep with linear two-axis section scale and twist; arbitrary centerlines and nonlinear changes are unsupported."
	} else {
		r, cr, err := DiscoverCurvedSweepBudget(s, o.Tolerance, o.Target)
		if err != nil {
			return out, err
		}
		dr = cr
		m, e = GenerateCurvedSweep(r)
		if e == nil {
			packet, e = EncodeCurvedSweepPacket(r, tr)
		}
	}
	if e != nil {
		return out, e
	}
	nm, pm := roundTripSourceMesh(m, tr)
	t := TopologyOf(nm.Position, nm.Index)
	f, w := ManifoldFans(nm.Index, nm.Vertices)
	rf, rw := ManifoldFans(s.Index, len(s.Position)/3)
	v := Validate(s, nil, nm)
	d := ValidateDetail(s, nm, o.DetailSamples)
	dim := CompareDimensions(s, nm, tr, o.Tolerance)
	vol := CompareVolume(s, nm, t0, t, rf, rw, f, w, v.Crossings, tr, o.Tolerance)
	worst := 0.
	for _, bin := range d.WorstBins {
		worst = max(worst, bin.Stats.P95)
	}
	if !closedForVolume(t) || t.Components != 1 || t.Euler != 2 || f+w != 0 || v.Crossings != 0 || !dim.Passed || !vol.Applicable || !vol.Passed || max(d.Area.P95, d.ReverseArea.P95, d.HighCurvature.P95, worst) > o.Tolerance || t.Triangles > o.Target || t.Triangles >= t0.Triangles {
		return out, fmt.Errorf("curved sweep failed physical STL validation")
	}
	solveMs := float64(time.Since(tstart)) / 1e6
	var packed, stl bytes.Buffer
	gz, _ := gzip.NewWriterLevel(&packed, gzip.BestCompression)
	if _, e = gz.Write(magic[:]); e != nil {
		return out, e
	}
	if _, e = gz.Write(packet); e != nil {
		return out, e
	}
	if e = gz.Close(); e != nil {
		return out, e
	}
	if e = WriteSTL(&stl, pm); e != nil {
		return out, e
	}
	occ := CompareOccupancy(s, nm, tr, vol, 32)
	cfg := Config{OutputScale: tr.Scale, OutputCenter: tr.Center}
	out = BuildResult{Mesh: pm, Config: cfg, DSH: packed.Bytes(), STL: stl.Bytes(), Report: BuildReport{Mode: mode, Input: t0, Output: t, Dimensions: dim, Volume: vol, Occupancy: occ, Validation: v, Detail: d, Passed: true, Transform: tr, SourceUnitsP95: d.Area.P95 * tr.Scale, NormalizedTolerance: o.Tolerance, Curves: 1, Controls: dr.ProfileParameters + 11, Attempts: dr.Candidates, SolveMS: solveMs, ElapsedMS: float64(time.Since(start)) / 1e6, RecipeBytes: packed.Len(), STLBytes: stl.Len(), TriangleGoal: o.Target, SourceUnitGoal: o.Tolerance * tr.Scale, MeasurementTopology: t0, Options: o, Warnings: []string{warning}}}
	finalizeBuildFlags(&out)
	if len(input.Index)/3 <= 150000 {
		out.Source = &Mesh{Position: input.Position, Index: input.Index, Vertices: len(input.Position) / 3, Triangles: len(input.Index) / 3}
	}
	return out, nil
}

func solveCurvedSweepContainer(in io.Reader, variable bool) (Result, Config, error) {
	start := time.Now()
	var cfg Config
	data, e := io.ReadAll(io.LimitReader(in, (1<<20)+1))
	if e != nil {
		return Result{}, cfg, e
	}
	var m Mesh
	var tr CoordinateTransform
	if variable {
		p, err := DecodeVariableSweepPacket(data)
		if err != nil {
			return Result{}, cfg, err
		}
		m, e = GenerateVariableSweep(p.Recipe)
		tr = p.Transform
	} else {
		p, err := DecodeCurvedSweepPacket(data)
		if err != nil {
			return Result{}, cfg, err
		}
		m, e = GenerateCurvedSweep(p.Recipe)
		tr = p.Transform
	}
	if e != nil {
		return Result{}, cfg, e
	}
	_, physical := roundTripSourceMesh(m, tr)
	cfg.OutputScale = tr.Scale
	cfg.OutputCenter = tr.Center
	return Result{Mesh: physical, TotalMS: float64(time.Since(start)) / 1e6}, cfg, nil
}

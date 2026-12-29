package solver

import (
	"bytes"
	"compress/gzip"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"time"
)

var extrusionMagic = [8]byte{'D', 'S', 'H', 'X', '1', 0, 0, 0}
var steppedMagic = [8]byte{'D', 'S', 'H', 'X', '2', 0, 0, 0}

type extrusionContainer struct {
	Recipe    *ExtrusionRecipe `json:",omitempty"`
	Stepped   *SteppedRecipe   `json:",omitempty"`
	Transform CoordinateTransform
}

func validateExtrusionRecipe(r ExtrusionRecipe) error {
	if !finite(r.Lower) || !finite(r.Upper) || r.Upper <= r.Lower || len(r.Profiles) == 0 || len(r.Profiles) > 10000 {
		return fmt.Errorf("invalid extrusion bounds or profile count")
	}
	for _, q := range []Vec{r.Axis, r.U, r.V} {
		if !finite(q[0]) || !finite(q[1]) || !finite(q[2]) || math.Abs(norm(q)-1) > 1e-6 {
			return fmt.Errorf("invalid extrusion frame")
		}
	}
	if math.Abs(dot(r.Axis, r.U)) > 1e-6 || math.Abs(dot(r.Axis, r.V)) > 1e-6 || math.Abs(dot(r.U, r.V)) > 1e-6 {
		return fmt.Errorf("invalid extrusion frame")
	}
	total := 0
	for i, p := range r.Profiles {
		if p.Parent < -1 || p.Parent >= len(r.Profiles) || p.Parent == i {
			return fmt.Errorf("invalid extrusion profile containment")
		}
		if p.Circle {
			if !finite(p.Radius) || !finite(p.Center[0]) || !finite(p.Center[1]) || p.Radius <= 0 || p.Segments < 3 || p.Segments > 100000 {
				return fmt.Errorf("invalid extrusion circle")
			}
			total += p.Segments
		} else {
			if len(p.Polygon) < 3 {
				return fmt.Errorf("invalid extrusion polygon")
			}
			for _, q := range p.Polygon {
				if !finite(q[0]) || !finite(q[1]) {
					return fmt.Errorf("invalid extrusion point")
				}
			}
			total += len(p.Polygon)
		}
		if p.Parent >= 0 && r.Profiles[p.Parent].Parent != -1 {
			return fmt.Errorf("unsupported nested extrusion hole")
		}
	}
	if total > 1000000 {
		return fmt.Errorf("extrusion vertex budget exceeded")
	}
	return nil
}
func encodeExtrusion(w io.Writer, r ExtrusionRecipe, t CoordinateTransform) error {
	if e := validateExtrusionRecipe(r); e != nil {
		return e
	}
	raw, e := json.Marshal(extrusionContainer{Recipe: &r, Transform: t})
	if e != nil {
		return e
	}
	if len(raw) > 8_000_000 {
		return fmt.Errorf("extrusion recipe too large")
	}
	if _, e = w.Write(extrusionMagic[:]); e != nil {
		return e
	}
	if e = binary.Write(w, binary.LittleEndian, uint32(len(raw))); e != nil {
		return e
	}
	_, e = w.Write(raw)
	return e
}
func solveExtrusionContainer(in io.Reader) (Result, Config, error) {
	var cfg Config
	start := time.Now()
	var n uint32
	if e := binary.Read(in, binary.LittleEndian, &n); e != nil || n == 0 || n > 8_000_000 {
		return Result{}, cfg, fmt.Errorf("invalid extrusion recipe length")
	}
	b := make([]byte, n)
	if _, e := io.ReadFull(in, b); e != nil {
		return Result{}, cfg, e
	}
	var r extrusionContainer
	if e := json.Unmarshal(b, &r); e != nil {
		return Result{}, cfg, e
	}
	if !finite(r.Transform.Scale) || r.Transform.Scale <= 0 {
		return Result{}, cfg, fmt.Errorf("invalid extrusion transform")
	}
	for _, v := range r.Transform.Center {
		if !finite(v) {
			return Result{}, cfg, fmt.Errorf("invalid extrusion transform")
		}
	}
	if (r.Recipe == nil) == (r.Stepped == nil) {
		return Result{}, cfg, fmt.Errorf("invalid structural recipe")
	}
	var m Mesh
	var e error
	if r.Stepped != nil {
		if e = validateSteppedRecipe(*r.Stepped); e == nil {
			m, e = GenerateSteppedPrismatic(*r.Stepped)
		}
	} else {
		if e = validateExtrusionRecipe(*r.Recipe); e == nil {
			m, e = GenerateStraightExtrusion(*r.Recipe)
		}
	}
	if e != nil {
		return Result{}, cfg, e
	}
	_, physical := roundTripSourceMesh(m, r.Transform)
	cfg.OutputScale = r.Transform.Scale
	cfg.OutputCenter = r.Transform.Center
	return Result{Mesh: physical, TotalMS: float64(time.Since(start).Microseconds()) / 1000}, cfg, nil
}

// BuildStraightExtrusion is an opt-in structural candidate: only returns a
// verified source-free construction. An impossible reduction is reported
// independently instead of degrading the model to satisfy a triangle budget.
func BuildStraightExtrusion(input Scan, o BuildOptions) (BuildResult, error) {
	start := time.Now()
	var out BuildResult
	if o.RelativeTolerance > 0 && o.AbsoluteTolerance == 0 {
		o.AbsoluteTolerance = o.RelativeTolerance * IntrinsicExtent(input)
	}
	s, tr, e := Normalize(input)
	if e != nil {
		return out, e
	}
	t0 := TopologyOf(s.Position, s.Index)
	rf, rw := ManifoldFans(s.Index, len(s.Position)/3)
	if rf != 0 || rw != 0 {
		return out, fmt.Errorf("source has invalid vertex fans/winding")
	}
	if makeTree(s.Position, s.Index).crossings() != 0 {
		return out, fmt.Errorf("source has surface intersections")
	}
	if o.Tolerance == 0 {
		o.Tolerance = .5
	}
	if o.AbsoluteTolerance > 0 {
		o.Tolerance = o.AbsoluteTolerance / tr.Scale
	}
	if o.Tolerance <= 0 || !finite(o.Tolerance) {
		return out, fmt.Errorf("invalid extrusion goal")
	}
	if o.Target <= 0 {
		o.Target = min(10000, max(4, t0.Triangles/8))
	}
	if o.DetailSamples == 0 {
		o.DetailSamples = 20000
	}
	if o.DetailSamples < 1000 || o.DetailSamples > 100000 || o.Target < 1 || o.Target > 2000000 {
		return out, fmt.Errorf("invalid extrusion detail samples or triangle target")
	}
	r, d, e := DiscoverStraightExtrusion(s, o.Tolerance)
	if e != nil {
		return out, e
	}
	candidates := []ExtrusionRecipe{r}
	// Try budget-constrained circle sampling as a distinct candidate. Reject it
	// if any silhouette/dimension/volume/reference gate fails.
	if len(r.Profiles) == 2 && r.Profiles[0].Circle && r.Profiles[1].Circle && (r.Profiles[0].Parent == 1 || r.Profiles[1].Parent == 0) {
		n := max(12, min(r.Profiles[0].Segments, o.Target/8))
		if n < r.Profiles[0].Segments {
			q := r
			q.Profiles = append([]ExtrusionProfile(nil), r.Profiles...)
			q.Profiles[0].Segments = n
			q.Profiles[1].Segments = n
			candidates = append([]ExtrusionRecipe{q}, candidates...)
		}
	}
	for _, q := range candidates {
		m, e := GenerateStraightExtrusion(q)
		if e != nil {
			continue
		}
		nm, pm := roundTripSourceMesh(m, tr)
		t := TopologyOf(nm.Position, nm.Index)
		f, w := ManifoldFans(nm.Index, nm.Vertices)
		v := Validate(s, nil, nm)
		dd := ValidateDetail(s, nm, o.DetailSamples)
		dim := CompareDimensions(s, nm, tr, o.Tolerance)
		vol := CompareVolume(s, nm, t0, t, rf, rw, f, w, v.Crossings, tr, o.Tolerance)
		worst := 0.
		if len(dd.WorstBins) > 0 {
			worst = dd.WorstBins[0].Stats.P95
		}
		if t.Components != t0.Components || t.Euler != t0.Euler || t.Boundary != 0 || t.NonManifold != 0 || t.Degenerate != 0 || t.DuplicateFaces != 0 || f != 0 || w != 0 || v.Crossings != 0 || !dim.Passed || !vol.Applicable || !vol.Passed || dd.Area.P95 > o.Tolerance || dd.ReverseArea.P95 > o.Tolerance || dd.HighCurvature.P95 > o.Tolerance || worst > o.Tolerance {
			continue
		}
		occ := CompareOccupancy(s, nm, tr, vol, 32)
		var packed, stl bytes.Buffer
		gz, _ := gzip.NewWriterLevel(&packed, gzip.BestCompression)
		if e = encodeExtrusion(gz, q, tr); e != nil {
			return out, e
		}
		if e = gz.Close(); e != nil {
			return out, e
		}
		if e = WriteSTL(&stl, pm); e != nil {
			return out, e
		}
		warnings := []string{}
		if pm.Triangles > o.Target {
			warnings = append(warnings, "Verified straight extrusion preserves geometry but exceeds the requested triangle budget.")
		}
		if pm.Triangles >= t0.Triangles {
			warnings = append(warnings, "Input already has minimal or nearly minimal extrusion tessellation; no triangle reduction.")
		}
		cfg := Config{OutputScale: tr.Scale, OutputCenter: tr.Center}
		out = BuildResult{Mesh: pm, DSH: packed.Bytes(), STL: stl.Bytes(), Config: cfg, Report: BuildReport{Mode: "analytic-extrusion", Input: t0, Output: t, Dimensions: dim, Volume: vol, Occupancy: occ, Validation: v, Detail: dd, Passed: true, Warnings: warnings, Transform: tr, SourceUnitsP95: dd.Area.P95 * tr.Scale, NormalizedTolerance: o.Tolerance, Curves: len(q.Profiles), Controls: d.ProfileParameters, Attempts: len(candidates), ElapsedMS: float64(time.Since(start).Microseconds()) / 1000, RecipeBytes: packed.Len(), STLBytes: stl.Len(), TriangleGoal: o.Target, SourceUnitGoal: o.Tolerance * tr.Scale, MeasurementTopology: t0, Options: o}}
		finalizeBuildFlags(&out)
		// Use the same preview as other methods.
		if len(input.Index)/3 <= 150000 {
			out.Source = &Mesh{Position: input.Position, Index: input.Index, Vertices: len(input.Position) / 3, Triangles: len(input.Index) / 3}
		}
		return out, nil
	}
	return out, fmt.Errorf("extrusion detected but no candidate passed independent validation")
}

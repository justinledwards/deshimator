package solver

import (
	"bytes"
	"compress/gzip"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"sort"
	"time"
)

func encodeStepped(w io.Writer, r SteppedRecipe, t CoordinateTransform) error {
	if e := validateSteppedRecipe(r); e != nil {
		return e
	}
	raw, e := json.Marshal(extrusionContainer{Stepped: &r, Transform: t})
	if e != nil {
		return e
	}
	if len(raw) > 8_000_000 {
		return fmt.Errorf("stepped recipe too large")
	}
	if _, e = w.Write(steppedMagic[:]); e != nil {
		return e
	}
	if e = binary.Write(w, binary.LittleEndian, uint32(len(raw))); e != nil {
		return e
	}
	_, e = w.Write(raw)
	return e
}

// BuildSteppedPrismatic is an opt-in structural candidate for stepped or
// prismatic solids. It only returns a source-free construction that passes the
// same independent geometry, volume, bounds and topology gates as straight
// extrusion replay.
func BuildSteppedPrismatic(input Scan, o BuildOptions) (BuildResult, error) {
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
		return out, fmt.Errorf("invalid stepped prismatic goal")
	}
	if o.Target <= 0 {
		o.Target = min(10000, max(4, t0.Triangles/8))
	}
	if o.DetailSamples == 0 {
		o.DetailSamples = 20000
	}
	if o.DetailSamples < 1000 || o.DetailSamples > 100000 || o.Target < 1 || o.Target > 2000000 {
		return out, fmt.Errorf("invalid stepped detail or target")
	}
	r, d, e := DiscoverSteppedPrismatic(s, o.Tolerance)
	if e != nil {
		return out, e
	}
	// Circle tessellation is a candidate, not a fixed oversampling rule. Try
	// the smallest budget-directed profile, then denser profiles; reject each
	// independently if it loses volume, dimensions, topology, or local detail.
	maxSeg := 0
	for _, tier := range r.Tiers {
		if tier.Profile.Circle {
			maxSeg = max(maxSeg, tier.Profile.Segments)
		}
	}
	candidates := []SteppedRecipe{r}
	if maxSeg > 0 {
		baseMesh, err := GenerateSteppedPrismatic(r)
		if err != nil {
			return out, err
		}
		counts := []int{max(12, min(maxSeg, int(math.Floor(float64(maxSeg)*float64(o.Target)/float64(baseMesh.Triangles))))), max(12, int(float64(maxSeg)*.65)), max(12, int(float64(maxSeg)*.8)), max(12, int(float64(maxSeg)*.9)), maxSeg, min(4096, int(float64(maxSeg)*1.25)), min(4096, int(float64(maxSeg)*1.5))}
		sort.Ints(counts)
		prev := 0
		candidates = nil
		for _, n := range counts {
			if n == prev {
				continue
			}
			prev = n
			q := r
			q.Tiers = append([]SteppedTier(nil), r.Tiers...)
			for i, t := range q.Tiers {
				if t.Profile.Circle {
					q.Tiers[i].Profile.Segments = n
				}
			}
			candidates = append(candidates, q)
		}
	}
	for attempt, r := range candidates {
		m, e := GenerateSteppedPrismatic(r)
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
		if e = encodeStepped(gz, r, tr); e != nil {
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
			warnings = append(warnings, "Verified stepped prismatic construction preserves geometry but exceeds the requested triangle budget.")
		}
		if pm.Triangles >= t0.Triangles {
			warnings = append(warnings, "Input already has minimal or nearly minimal stepped prismatic tessellation; no triangle reduction.")
		}
		cfg := Config{OutputScale: tr.Scale, OutputCenter: tr.Center}
		out = BuildResult{Mesh: pm, DSH: packed.Bytes(), STL: stl.Bytes(), Config: cfg, Report: BuildReport{Mode: "analytic-stepped", Input: t0, Output: t, Dimensions: dim, Volume: vol, Occupancy: occ, Validation: v, Detail: dd, Passed: true, Warnings: warnings, Transform: tr, SourceUnitsP95: dd.Area.P95 * tr.Scale, NormalizedTolerance: o.Tolerance, Curves: len(r.Tiers), Controls: d.ProfileParameters, Attempts: attempt + 1, ElapsedMS: float64(time.Since(start).Microseconds()) / 1000, RecipeBytes: packed.Len(), STLBytes: stl.Len(), TriangleGoal: o.Target, SourceUnitGoal: o.Tolerance * tr.Scale, MeasurementTopology: t0, Options: o}}
		finalizeBuildFlags(&out)
		if len(input.Index)/3 <= 150000 {
			out.Source = &Mesh{Position: input.Position, Index: input.Index, Vertices: len(input.Position) / 3, Triangles: len(input.Index) / 3}
		}
		return out, nil
	}
	return out, fmt.Errorf("stepped prismatic detected but no candidate passed independent validation")
}

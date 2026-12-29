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

var revolutionMagic = [8]byte{'D', 'S', 'H', 'R', '1', 0, 0, 0}

type revolutionContainer struct {
	Recipe    RevolutionRecipe
	Transform CoordinateTransform
}

func encodeRevolution(w io.Writer, r RevolutionRecipe, t CoordinateTransform) error {
	if e := validateRevolutionRecipe(r); e != nil {
		return e
	}
	raw, e := json.Marshal(revolutionContainer{r, t})
	if e != nil {
		return e
	}
	if len(raw) > 8_000_000 {
		return fmt.Errorf("revolution recipe too large")
	}
	if _, e = w.Write(revolutionMagic[:]); e != nil {
		return e
	}
	if e = binary.Write(w, binary.LittleEndian, uint32(len(raw))); e != nil {
		return e
	}
	_, e = w.Write(raw)
	return e
}

func solveRevolutionContainer(in io.Reader) (Result, Config, error) {
	var cfg Config
	start := time.Now()
	var n uint32
	if e := binary.Read(in, binary.LittleEndian, &n); e != nil || n == 0 || n > 8_000_000 {
		return Result{}, cfg, fmt.Errorf("invalid revolution recipe length")
	}
	b := make([]byte, n)
	if _, e := io.ReadFull(in, b); e != nil {
		return Result{}, cfg, e
	}
	var r revolutionContainer
	if e := json.Unmarshal(b, &r); e != nil {
		return Result{}, cfg, e
	}
	if !finite(r.Transform.Scale) || r.Transform.Scale <= 0 {
		return Result{}, cfg, fmt.Errorf("invalid revolution transform")
	}
	for _, v := range r.Transform.Center {
		if !finite(v) {
			return Result{}, cfg, fmt.Errorf("invalid revolution transform")
		}
	}
	if e := validateRevolutionRecipe(r.Recipe); e != nil {
		return Result{}, cfg, e
	}
	m, e := GenerateSurfaceOfRevolution(r.Recipe)
	if e != nil {
		return Result{}, cfg, e
	}
	_, physical := roundTripSourceMesh(m, r.Transform)
	cfg.OutputScale = r.Transform.Scale
	cfg.OutputCenter = r.Transform.Center
	return Result{Mesh: physical, TotalMS: float64(time.Since(start).Microseconds()) / 1000}, cfg, nil
}

func revAngularSegments(rmax, eps float64) int {
	if rmax <= 1e-9 || eps <= 0 {
		return 12
	}
	ratio := eps / rmax
	if ratio >= 1 {
		return 6
	}
	ang := math.Acos(max(-1., min(1., 1-ratio)))
	if ang <= 1e-7 {
		return 4096
	}
	n := int(math.Ceil(math.Pi / ang))
	if n < 12 {
		n = 12
	}
	if n > 4096 {
		n = 4096
	}
	return n
}

func revProfileSegmentsForCurve(radius, eps float64) int {
	if radius <= 1e-9 || eps <= 0 {
		return 3
	}
	ratio := eps / radius
	if ratio >= 1 {
		return 3
	}
	ang := math.Acos(max(-1., min(1., 1-ratio)))
	if ang <= 1e-7 {
		return 4096
	}
	n := int(math.Ceil(math.Pi / ang))
	if n < 3 {
		n = 3
	}
	if n > 4096 {
		n = 4096
	}
	return n
}

// tessellateRevolution chooses deterministic angular/profile tessellation
// from the geometry goal. angFactor and profFactor are fractions of the
// normalized tolerance allowed for angular and meridional chord error.
func tessellateRevolution(base RevolutionRecipe, tolerance, angFactor, profFactor float64) (RevolutionRecipe, int, error) {
	r := base
	epsAng := tolerance * angFactor
	epsProf := tolerance * profFactor
	// Obtain max radius and profile size using the model's profile.
	var rmax float64
	switch r.Model {
	case "sphere":
		rmax = r.Radius
	case "torus":
		rmax = r.MajorRadius + r.MinorRadius
	case "cylinder", "cone", "frustum":
		rmax = max(r.RadiusLo, r.RadiusHi)
	case "spline":
		// Temporarily set profile tolerance so we can measure profile samples.
		r.ProfileTolerance = max(1e-5, epsProf)
		pts, _, err := revolutionProfile(r)
		if err != nil {
			return r, 0, err
		}
		for _, p := range pts {
			rmax = max(rmax, p[1])
		}
	default:
		return r, 0, fmt.Errorf("unknown revolution model")
	}
	r.AngularSegments = revAngularSegments(rmax, epsAng)
	switch r.Model {
	case "sphere":
		// Latitude bands span a half-meridian (polar angle pi), so the
		// chord half-angle is pi/(2*L), half the full-circle sampling count.
		r.LatitudeSegments = (revProfileSegmentsForCurve(r.Radius, epsProf) + 1) / 2
		if r.LatitudeSegments < 2 {
			r.LatitudeSegments = 2
		}
		if r.LatitudeSegments > 4096 {
			r.LatitudeSegments = 4096
		}
	case "torus":
		r.TubeSegments = revProfileSegmentsForCurve(r.MinorRadius, epsProf)
		if r.TubeSegments < 3 {
			r.TubeSegments = 3
		}
		if r.TubeSegments > 4096 {
			r.TubeSegments = 4096
		}
	case "spline":
		r.ProfileTolerance = max(1e-5, epsProf)
	}
	if e := validateRevolutionRecipe(r); e != nil {
		return r, 0, e
	}
	pts, closed, e := revolutionProfile(r)
	if e != nil {
		return r, 0, e
	}
	tris := 0
	if closed {
		tris = 2 * r.AngularSegments * len(pts)
	} else if len(pts) >= 3 {
		tris = 2 * r.AngularSegments * (len(pts) - 2)
	}
	return r, tris, nil
}

// coarsenRevolution reduces a tessellation to approximately a triangle target
// while keeping the same source-free profile. It never changes the fitted
// model, so replay stays exact; failed geometry is rejected by the normal gates.
func coarsenRevolution(cons RevolutionRecipe, target int) (RevolutionRecipe, bool) {
	if target <= 0 {
		return cons, false
	}
	pts, closed, e := revolutionProfile(cons)
	if e != nil {
		return cons, false
	}
	cur := 0
	if closed {
		cur = 2 * cons.AngularSegments * len(pts)
	} else if len(pts) >= 3 {
		cur = 2 * cons.AngularSegments * (len(pts) - 2)
	}
	if cur <= target || cur <= 0 {
		return cons, false
	}
	f := math.Sqrt(float64(target)/float64(cur)) * 0.97
	if f >= .999 {
		f = .95
	}
	if f < 0.05 {
		f = 0.05
	}
	r := cons
	n := max(12, int(float64(r.AngularSegments)*f))
	if n >= r.AngularSegments {
		n = max(12, r.AngularSegments-1)
	}
	switch r.Model {
	case "sphere":
		l := max(2, int(float64(r.LatitudeSegments)*f))
		if l >= r.LatitudeSegments {
			l = max(2, r.LatitudeSegments-1)
		}
		r.LatitudeSegments = l
	case "torus":
		m := max(3, int(float64(r.TubeSegments)*f))
		if m >= r.TubeSegments {
			m = max(3, r.TubeSegments-1)
		}
		r.TubeSegments = m
	case "spline":
		// Increase flattening tolerance to roughly match sqrt-count scaling.
		eps := r.ProfileTolerance / max(.01, f*f)
		if eps > 1e3*r.ProfileTolerance {
			eps = 1e3 * r.ProfileTolerance
		}
		r.ProfileTolerance = eps
	}
	r.AngularSegments = n
	if r.AngularSegments == cons.AngularSegments && r.LatitudeSegments == cons.LatitudeSegments &&
		r.TubeSegments == cons.TubeSegments && r.ProfileTolerance == cons.ProfileTolerance {
		return cons, false
	}
	if e := validateRevolutionRecipe(r); e != nil {
		return cons, false
	}
	return r, true
}

// Budget candidates derive the angular count from the actual regenerated
// meridian count, rather than scaling both counts by the same square root.
// Probe multiple allocations because a wide torus and a tall shaft need
// different resolution distributions.
func budgetRevolutions(base RevolutionRecipe, target int) []RevolutionRecipe {
	if target < 4 {
		return nil
	}
	var out []RevolutionRecipe
	seen := map[[3]int]bool{}
	scales := []float64{.6, .8, 1, 1.25, 1.6}
	for _, a := range scales {
		r := base
		switch r.Model {
		case "sphere":
			r.LatitudeSegments = max(2, int(math.Sqrt(float64(target)/4)*a))
		case "torus":
			r.TubeSegments = max(3, int(math.Sqrt(float64(target)*float64(base.TubeSegments)/float64(max(1, base.AngularSegments))/2)*a))
		case "spline":
			r.ProfileTolerance = max(1e-5, base.ProfileTolerance*a*a*4)
		}
		points, closed, err := revolutionProfile(r)
		if err != nil {
			continue
		}
		bands := len(points)
		if !closed {
			bands -= 2
		}
		if bands < 1 {
			continue
		}
		r.AngularSegments = min(4096, target/(2*bands))
		if r.AngularSegments < 12 {
			continue
		}
		key := [3]int{r.AngularSegments, r.LatitudeSegments + r.TubeSegments, bands}
		if seen[key] {
			continue
		}
		seen[key] = true
		if validateRevolutionRecipe(r) == nil {
			out = append(out, r)
		}
	}
	return out
}

func revBestDetailsWithinTol(dd DetailReport, tol float64) bool {
	if dd.Area.P95 > tol || dd.ReverseArea.P95 > tol || dd.HighCurvature.P95 > tol {
		return false
	}
	for _, bin := range dd.WorstBins {
		if bin.Stats.P95 > tol {
			return false
		}
	}
	return true
}

func validateRevolutionCandidate(s Scan, tr CoordinateTransform, t0 Topology, rf, rw int, r RevolutionRecipe, o BuildOptions, base *RevolutionReport, attempts int) (BuildResult, error) {
	start := time.Now()
	m, e := GenerateSurfaceOfRevolution(r)
	if e != nil {
		return BuildResult{}, e
	}
	nm, pm := roundTripSourceMesh(m, tr)
	t := TopologyOf(nm.Position, nm.Index)
	f, w := ManifoldFans(nm.Index, nm.Vertices)
	v := Validate(s, nil, nm)
	dd := ValidateDetail(s, nm, o.DetailSamples)
	dim := CompareDimensions(s, nm, tr, o.Tolerance)
	vol := CompareVolume(s, nm, t0, t, rf, rw, f, w, v.Crossings, tr, o.Tolerance)
	if t.Components != t0.Components || t.Euler != t0.Euler || t.Boundary != 0 || t.NonManifold != 0 || t.Degenerate != 0 || t.DuplicateFaces != 0 || f != 0 || w != 0 || v.Crossings != 0 ||
		!dim.Passed || !vol.Applicable || !vol.Passed || !revBestDetailsWithinTol(dd, o.Tolerance) {
		return BuildResult{}, fmt.Errorf("revolution candidate failed independent validation")
	}
	occ := CompareOccupancy(s, nm, tr, vol, 32)
	var packed, stl bytes.Buffer
	gz, _ := gzip.NewWriterLevel(&packed, gzip.BestCompression)
	if e = encodeRevolution(gz, r, tr); e != nil {
		return BuildResult{}, e
	}
	if e = gz.Close(); e != nil {
		return BuildResult{}, e
	}
	if e = WriteSTL(&stl, pm); e != nil {
		return BuildResult{}, e
	}
	warnings := []string{}
	if pm.Triangles > o.Target {
		warnings = append(warnings, "Verified surface of revolution preserves geometry but exceeds the requested triangle budget.")
	}
	if pm.Triangles >= t0.Triangles {
		warnings = append(warnings, "Input already has minimal or nearly minimal revolution tessellation; no triangle reduction.")
	}
	cfg := Config{OutputScale: tr.Scale, OutputCenter: tr.Center}
	rep := *base
	rep.AngularSegments = r.AngularSegments
	rep.Model = r.Model
	controls := 3
	switch r.Model {
	case "sphere":
		controls = 3
	case "torus":
		controls = 4
	case "cylinder", "cone", "frustum":
		controls = 4
	case "spline":
		controls = len(r.Segments) * 8
		rep.ProfileSegments = len(r.Segments)
	default:
		controls = 0
	}
	out := BuildResult{Mesh: pm, DSH: packed.Bytes(), STL: stl.Bytes(), Config: cfg, Report: BuildReport{
		Mode: "analytic-revolution", Input: t0, Output: t, Dimensions: dim, Volume: vol, Occupancy: occ,
		Validation: v, Detail: dd, Passed: true, Warnings: warnings, Transform: tr,
		SourceUnitsP95: dd.Area.P95 * tr.Scale, NormalizedTolerance: o.Tolerance,
		Curves: rep.ProfileSegments, Controls: controls, Attempts: attempts,
		ElapsedMS:   float64(time.Since(start).Microseconds()) / 1000,
		RecipeBytes: packed.Len(), STLBytes: stl.Len(), TriangleGoal: o.Target,
		SourceUnitGoal: o.Tolerance * tr.Scale, MeasurementTopology: t0, Options: o,
		Revolution: &rep,
	}}
	finalizeBuildFlags(&out)
	return out, nil
}

// BuildSurfaceOfRevolution is an opt-in structural candidate: it detects a
// rotation axis from arbitrary mesh orientation, fits an analytic primitive
// or compact spline meridian profile, ranks candidates by held-out residuals,
// and accepts only a construction that passes the existing independent
// geometry/dimension/volume/topology gates. It never reads or stores source
// triangles in the recipe.
func BuildSurfaceOfRevolution(input Scan, o BuildOptions) (BuildResult, error) {
	start := time.Now()
	var out BuildResult
	if !finite(o.RelativeTolerance) || o.RelativeTolerance < 0 || !finite(o.AbsoluteTolerance) || o.AbsoluteTolerance < 0 {
		return out, fmt.Errorf("invalid revolution tolerance")
	}
	s, tr, e := Normalize(input)
	if e != nil {
		return out, e
	}
	t0 := TopologyOf(s.Position, s.Index)
	if t0.Boundary != 0 || t0.NonManifold != 0 || t0.Degenerate != 0 || t0.DuplicateFaces != 0 || t0.Components != 1 {
		return out, fmt.Errorf("revolution requires a clean single-component closed source")
	}
	rf, rw := ManifoldFans(s.Index, len(s.Position)/3)
	if rf != 0 || rw != 0 {
		return out, fmt.Errorf("source has invalid vertex fans/winding for revolution")
	}
	if makeTree(s.Position, s.Index).crossings() != 0 {
		return out, fmt.Errorf("source has surface intersections for revolution")
	}
	if o.Tolerance == 0 {
		o.Tolerance = .5
	}
	if o.RelativeTolerance > 0 && o.AbsoluteTolerance == 0 {
		o.AbsoluteTolerance = o.RelativeTolerance * IntrinsicExtent(input)
		if o.AbsoluteTolerance <= 0 {
			return out, fmt.Errorf("cannot determine intrinsic extent for revolution goal")
		}
	}
	if o.AbsoluteTolerance > 0 {
		o.Tolerance = o.AbsoluteTolerance / tr.Scale
	}
	if o.Tolerance <= 0 || !finite(o.Tolerance) {
		return out, fmt.Errorf("invalid revolution goal")
	}
	if o.Target <= 0 {
		o.Target = min(10000, max(4, t0.Triangles/8))
	}
	if o.DetailSamples == 0 {
		o.DetailSamples = 20000
	}
	if o.DetailSamples < 1000 || o.DetailSamples > 100000 || o.Target < 1 || o.Target > 2000000 {
		return out, fmt.Errorf("invalid revolution target or detail samples")
	}
	axes, centroid := revolutionAxes(s)
	if len(axes) == 0 {
		return out, fmt.Errorf("no candidate revolution axis found")
	}
	// Scale of the reference for plane tolerances (Normalize normally makes
	// the largest axis span about 100).
	lo, hi, _ := referencedBounds(s.Position, s.Index)
	extent := 0.
	for k := 0; k < 3; k++ {
		extent = max(extent, hi[k]-lo[k])
	}
	eps := max(1e-7, extent*1e-6)
	var lastErr error
	axesTried := 0
	modelsTried := 0
	for _, axis := range axes {
		fr, e := revolutionFrameFor(s, axis, centroid)
		if e != nil {
			lastErr = e
			continue
		}
		meridian, closed, e := extractMeridian(s, fr, eps)
		if e != nil {
			lastErr = e
			continue
		}
		if e := validateRevolutionProfile(meridian, closed); e != nil {
			lastErr = e
			continue
		}
		axesTried++
		var rep RevolutionReport
		rep.Axis, rep.Origin = axis, centroid
		base, ranked, e := fitRevolutionModels(s, fr, meridian, closed, o.Tolerance, &rep)
		if e != nil {
			lastErr = e
			continue
		}
		modelsTried += len(ranked)
		if len(ranked) > 0 && ranked[0].HeldOut.P95 > o.Tolerance*1.25 {
			lastErr = fmt.Errorf("held-out residual %.6g exceeds tolerance %.6g", ranked[0].HeldOut.P95, o.Tolerance)
			continue
		}
		if len(ranked) > 0 && ranked[0].Vertex.Max > o.Tolerance*1.5 {
			lastErr = fmt.Errorf("source vertices are not axisymmetric (max meridian residual %.6g, tolerance %.6g)", ranked[0].Vertex.Max, o.Tolerance)
			continue
		}
		// Conservative tolerance-derived candidate first.
		cons, consTris, e := tessellateRevolution(base, o.Tolerance, .20, .15)
		if e != nil {
			lastErr = e
			continue
		}
		bestRes, e := validateRevolutionCandidate(s, tr, t0, rf, rw, cons, o, &rep, modelsTried+axesTried)
		if e == nil {
			bestRes.Report.Attempts = modelsTried
			if consTris > o.Target {
				// Test target-respecting angular/meridian allocations first.
				for _, candidate := range budgetRevolutions(cons, o.Target) {
					cr, ce := validateRevolutionCandidate(s, tr, t0, rf, rw, candidate, o, &rep, modelsTried+axesTried)
					if ce == nil && cr.Report.Accepted {
						bestRes = cr
						break
					}
				}
				if !bestRes.Report.Accepted {
					if coarse, ok := coarsenRevolution(cons, o.Target); ok {
						if cr, ce := validateRevolutionCandidate(s, tr, t0, rf, rw, coarse, o, &rep, modelsTried+axesTried); ce == nil {
							cr.Report.Attempts = modelsTried
							bestRes = cr
						}
					}
				}
				// If the goal is impossible, retain the smallest passing
				// geometry found at intermediate budgets (never an invalid STL).
				if !bestRes.Report.Accepted {
					for _, frac := range []float64{.45, .60, .75, .9} {
						budget := max(o.Target, int(float64(t0.Triangles)*frac))
						if budget >= bestRes.Report.Output.Triangles {
							continue
						}
						for _, candidate := range budgetRevolutions(cons, budget) {
							cr, ce := validateRevolutionCandidate(s, tr, t0, rf, rw, candidate, o, &rep, modelsTried+axesTried)
							if ce == nil && cr.Report.Output.Triangles < bestRes.Report.Output.Triangles {
								bestRes = cr
								break
							}
						}
					}
				}
			}
			bestRes.Report.ElapsedMS = float64(time.Since(start).Microseconds()) / 1000
			if len(input.Index)/3 <= 150000 {
				bestRes.Source = &Mesh{Position: input.Position, Index: input.Index, Vertices: len(input.Position) / 3, Triangles: len(input.Index) / 3}
			}
			// Recompute elapsed from overall build start.
			bestRes.Report.ElapsedMS = float64(time.Since(start).Microseconds()) / 1000
			return bestRes, nil
		}
		lastErr = e
		// If the conservative tessellation failed, try a slightly finer model
		// sampling before moving on to the next axis.
		if fin, finTris, fe := tessellateRevolution(base, o.Tolerance, .10, .08); fe == nil && finTris != consTris {
			if fr2, ferr := validateRevolutionCandidate(s, tr, t0, rf, rw, fin, o, &rep, modelsTried+axesTried); ferr == nil {
				fr2.Report.Attempts = modelsTried
				fr2.Report.ElapsedMS = float64(time.Since(start).Microseconds()) / 1000
				if len(input.Index)/3 <= 150000 {
					fr2.Source = &Mesh{Position: input.Position, Index: input.Index, Vertices: len(input.Position) / 3, Triangles: len(input.Index) / 3}
				}
				// Recompute elapsed from overall build start.
				fr2.Report.ElapsedMS = float64(time.Since(start).Microseconds()) / 1000
				return fr2, nil
			}
		}
	}
	if lastErr == nil {
		lastErr = fmt.Errorf("no axisymmetric revolution profile passed independent validation")
	}
	return out, fmt.Errorf("no verified closed surface of revolution candidate: %v", lastErr)
}

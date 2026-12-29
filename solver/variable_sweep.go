package solver

import (
	"encoding/json"
	"fmt"
	"math"
)

// VariableSweepRecipe augments the constant DSHS1 sweep with linearly varying
// radial/binormal scales and twist about its transported tangent. DSHS1 remains
// unchanged. All control values are measured in its own local frame.
type VariableSweepRecipe struct {
	Base     CurvedSweepRecipe
	EndScale [2]float64
	EndTwist float64
}
type VariableSweepReport struct {
	CurvedSweepReport
	CapPairs, CutRejects, SectionFitRejects, ConstantRejected int
	SectionMaxError                                           float64
	SectionCount                                              int
	HeldSectionMaxError                                       float64
}

func profileAt(p [][2]float64, scale [2]float64, angle float64) [][2]float64 {
	q := make([][2]float64, len(p))
	c, s := math.Cos(angle), math.Sin(angle)
	for i, x := range p {
		u, v := x[0]*scale[0], x[1]*scale[1]
		q[i] = [2]float64{u*c - v*s, u*s + v*c}
	}
	return q
}

func GenerateVariableSweep(r VariableSweepRecipe) (Mesh, error) {
	var m Mesh
	if _, e := GenerateCurvedSweep(r.Base); e != nil {
		return m, e
	}
	for _, v := range r.EndScale {
		if !finite(v) || v <= 0 || v > 8 {
			return m, fmt.Errorf("invalid profile scale")
		}
	}
	if !finite(r.EndTwist) || math.Abs(r.EndTwist) > math.Pi/2 {
		return m, fmt.Errorf("invalid profile twist")
	}
	b := r.Base
	p := extrusionProfilePoints(b.Profile)
	n := len(p)
	caps, e := triangulateCap2(p, nil)
	if e != nil {
		return m, e
	}
	tangent := cross(b.Axis, b.Radial)
	for i := 0; i <= b.Stations; i++ {
		f := float64(i) / float64(b.Stations)
		a := b.Angle * f
		radial := add(mul(b.Radial, math.Cos(a)), mul(tangent, math.Sin(a)))
		q := profileAt(p, [2]float64{1 + f*(r.EndScale[0]-1), 1 + f*(r.EndScale[1]-1)}, f*r.EndTwist)
		for _, u := range q {
			if b.Radius+u[0] <= 0 {
				return Mesh{}, fmt.Errorf("variable section crosses bend axis")
			}
			point := add(b.Center, add(mul(radial, b.Radius+u[0]), mul(b.Axis, -u[1])))
			m.Position = append(m.Position, point[:]...)
		}
		if i < b.Stations {
			for j := 0; j < n; j++ {
				k := (j + 1) % n
				a, z := i*n+j, i*n+k
				m.Index = append(m.Index, a, z, a+n, z, z+n, a+n)
			}
		}
	}
	for _, t := range caps {
		m.Index = append(m.Index, t[2], t[1], t[0], b.Stations*n+t[0], b.Stations*n+t[1], b.Stations*n+t[2])
	}
	m.Vertices = len(m.Position) / 3
	m.Triangles = len(m.Index) / 3
	return m, nil
}

// Slice actual source triangles (not nearest source vertices) on a cross-plane
// of the recovered arc. Existing indexed cut helper preserves edge connectivity.
func variableSection(mesh triMesh, faces []int, b CurvedSweepRecipe, f float64) ([][2]float64, bool) {
	a := f * b.Angle
	t := cross(b.Axis, b.Radial)
	radial := add(mul(b.Radial, math.Cos(a)), mul(t, math.Sin(a)))
	tangent := cross(b.Axis, radial)
	k := triMesh{p: make([]Vec, len(mesh.p)), n: make([]Vec, len(mesh.p)), f: mesh.f}
	for i, p := range mesh.p {
		d := sub(p, b.Center)
		k.p[i] = Vec{dot(d, tangent), dot(d, radial) - b.Radius, -dot(d, b.Axis)}
	}
	paths := cut(k, 0, 0, faces)
	if len(paths) != 1 || len(paths[0]) < 4 {
		return nil, false
	}
	a0, z := paths[0][0].p, paths[0][len(paths[0])-1].p
	if norm(sub(a0, z)) > 1e-6 {
		return nil, false
	}
	p := make([][2]float64, len(paths[0])-1)
	for i, x := range paths[0][:len(p)] {
		p[i] = [2]float64{x.p[1], x.p[2]}
	}
	p = simplifyCollinear2(p, 1e-5)
	return p, len(p) >= 3
}

// Sample along both boundaries. Source fractions are independent of the
// tessellated output; error is point-to-segment rather than ordinal vertex match.
func profileFitError(p, q [][2]float64) float64 {
	return max(sweepBoundaryDist(p, q), sweepBoundaryDist(q, p))
}

// Fit one law jointly across measured stations. A coarse bracket followed by
// deterministic local coordinate search avoids indexing assumptions and
// chooses orientation using intermediate sections, not just ambiguous caps.
func fitVariableLaw(p [][2]float64, sections []struct {
	f float64
	q [][2]float64
}, circle bool) ([2]float64, float64, float64) {
	score := func(px, py, tw float64) float64 {
		if px < .12 || py < .12 || px > 4 || py > 4 || math.Abs(tw) > math.Pi/2 {
			return math.Inf(1)
		}
		z := 0.
		for _, a := range sections {
			q := profileAt(p, [2]float64{1 + a.f*(px-1), 1 + a.f*(py-1)}, a.f*tw)
			e := profileFitError(q, a.q)
			z += e * e
		}
		return z / float64(len(sections))
	}
	// End extent provides a data-driven starting scale from area ratio. Section
	// area is rotation invariant; the angular search disambiguates oriented shape.
	a := math.Sqrt(math.Abs(polygonArea2(sections[len(sections)-1].q) / polygonArea2(p)))
	best := [3]float64{a, a, 0}
	loss := score(best[0], best[1], best[2])
	for j := -4; j <= 4; j++ {
		for _, x := range []float64{.75, 1, 1.33} {
			q := [3]float64{a * x, a / x, float64(j) * math.Pi / 8}
			e := score(q[0], q[1], q[2])
			if e < loss {
				best, loss = q, e
			}
		}
	}
	step := [3]float64{.2, .2, .2}
	for it := 0; it < 100; it++ {
		improved := false
		for k := 0; k < 3; k++ {
			for _, sign := range []float64{-1, 1} {
				q := best
				q[k] += sign * step[k]
				e := score(q[0], q[1], q[2])
				if e < loss {
					best, loss = q, e
					improved = true
				}
			}
		}
		if !improved {
			for k := range step {
				step[k] *= .5
			}
		}
		if step[0] < 1e-5 {
			break
		}
	}
	// For isotropic scales of a circular profile twist is unidentifiable.
	// Prefer zero twist if no meaningful fitting evidence for it.
	if circle {
		q := [3]float64{best[0], best[1], 0}
		if score(q[0], q[1], 0) <= loss+1e-5 {
			best[2] = 0
		}
	}
	return [2]float64{best[0], best[1]}, best[2], math.Sqrt(loss)
}

// DiscoverVariableSweep uses a held-out set of interior cuts and independently
// sampled complete surface checks; unsupported deformations are rejected.
func DiscoverVariableSweep(s Scan, tol float64, target int) (VariableSweepRecipe, VariableSweepReport, error) {
	var report VariableSweepReport
	if !finite(tol) || tol <= 0 || target < 4 {
		return VariableSweepRecipe{}, report, fmt.Errorf("invalid goal")
	}
	top := TopologyOf(s.Position, s.Index)
	fans, wind := ManifoldFans(s.Index, len(s.Position)/3)
	if !closedForVolume(top) || top.Components != 1 || top.Euler != 2 || fans+wind != 0 {
		return VariableSweepRecipe{}, report, fmt.Errorf("input not closed solid")
	}
	mesh := meshFromScan(s)
	faces := make([]int, len(mesh.f))
	for i := range faces {
		faces[i] = i
	}
	caps := sweepCaps(s)
	// Each hypothesis slices every source triangle eight times. Bound the
	// worst-case number of expensive section fits on unrelated meshes.
	fitBudget := min(128, max(4, 2_000_000/max(1, len(mesh.f))))
	fits := 0
	for i, a := range caps {
		for j, z := range caps {
			if j == i {
				continue
			}
			t0, t1 := mul(a.norm, -1), z.norm
			ax := cross(t0, t1)
			angle := math.Atan2(norm(ax), dot(t0, t1))
			if angle < .12 || angle > math.Pi-.08 {
				continue
			}
			ax = unit(ax)
			r0, r1 := cross(t0, ax), cross(t1, ax)
			chord, dr := sub(z.center, a.center), sub(r1, r0)
			rad := dot(chord, dr) / dot(dr, dr)
			if rad <= 0 || norm(sub(chord, mul(dr, rad))) > max(1e-5, tol*.1) {
				continue
			}
			report.CapPairs++
			p, q := sweepSection(a, r0, mul(ax, -1)), sweepSection(z, r1, mul(ax, -1))
			if !loopSimple2(p) || !loopSimple2(q) {
				continue
			}
			b := CurvedSweepRecipe{Center: sub(a.center, mul(r0, rad)), Axis: ax, Radial: r0, Radius: rad, Angle: angle, Profile: ExtrusionProfile{Polygon: p, Parent: -1}}
			if c, r, e, ok := fitCircle2(p); ok && e < tol*.1 {
				seg := max(32, int(math.Ceil(math.Pi/math.Sqrt(tol*.12/r))))
				b.Profile = ExtrusionProfile{Circle: true, Center: c, Radius: r, Segments: seg, Parent: -1}
			} else if len(p) > 48 {
				continue
			}
			fitp := extrusionProfilePoints(b.Profile)
			if fits >= fitBudget {
				return VariableSweepRecipe{}, report, fmt.Errorf("variable sweep section-fit budget exhausted without a validated candidate")
			}
			fits++
			// Non-grid station fractions avoid exact source ring-plane coincidences.
			type section = struct {
				f float64
				q [][2]float64
			}
			var train, test []section
			good := true
			for j, f := range []float64{.113, .217, .331, .437, .547, .659, .771, .889} {
				sec, ok := variableSection(mesh, faces, b, f)
				if !ok {
					good = false
					break
				}
				if j%2 == 0 {
					train = append(train, section{f, sec})
				} else {
					test = append(test, section{f, sec})
				}
			}
			if !good {
				report.CutRejects++
				continue
			}
			train = append(train, section{1, q})
			sc, tw, _ := fitVariableLaw(fitp, train, b.Profile.Circle)
			// Constant profiles are correctly represented by DSHS1; do not upgrade.
			if max(math.Abs(sc[0]-1), math.Abs(sc[1]-1)) < .015 && math.Abs(tw) < .03 {
				report.ConstantRejected++
				continue
			}
			trainMax, testMax := 0., 0.
			for _, data := range train {
				u := profileAt(fitp, [2]float64{1 + data.f*(sc[0]-1), 1 + data.f*(sc[1]-1)}, data.f*tw)
				trainMax = max(trainMax, profileFitError(u, data.q))
			}
			for _, data := range test {
				u := profileAt(fitp, [2]float64{1 + data.f*(sc[0]-1), 1 + data.f*(sc[1]-1)}, data.f*tw)
				testMax = max(testMax, profileFitError(u, data.q))
			}
			if max(trainMax, testMax) > tol*.6 {
				report.SectionFitRejects++
				continue
			}
			maxrad := rad
			for _, u := range fitp {
				d := math.Hypot(u[0]*max(1., sc[0]), u[1]*max(1., sc[1]))
				maxrad = max(maxrad, rad+d)
			}
			// More conservative arc spacing for twisted/nonconstant profile. The
			// independently sampled validation remains authoritative.
			b.Stations = max(3, int(math.Ceil((angle+math.Abs(tw))/math.Sqrt(tol/maxrad))))
			r := VariableSweepRecipe{Base: b, EndScale: sc, EndTwist: tw}
			report.Candidates++
			m, e := GenerateVariableSweep(r)
			if e != nil || m.Triangles > target || m.Triangles >= top.Triangles {
				continue
			}
			detail := ValidateDetail(s, m, 16000)
			worst := 0.
			for _, x := range detail.WorstBins {
				worst = max(worst, x.Stats.P95)
			}
			if max(detail.Area.P95, detail.ReverseArea.P95, detail.HighCurvature.P95, worst) > tol {
				continue
			}
			d := CompareDimensions(s, m, CoordinateTransform{Scale: 1}, tol)
			if !d.Passed {
				continue
			}
			out := TopologyOf(m.Position, m.Index)
			of, ow := ManifoldFans(m.Index, m.Vertices)
			crossings := makeTree(m.Position, m.Index).crossings()
			if !closedForVolume(out) || out.Components != 1 || out.Euler != 2 || of+ow != 0 || crossings != 0 {
				continue
			}
			vol := CompareVolume(s, m, top, out, fans, wind, of, ow, crossings, CoordinateTransform{Scale: 1}, tol)
			if !vol.Passed || makeTree(s.Position, s.Index).crossings() != 0 {
				continue
			}
			report.Detail, report.Dimensions, report.Volume, report.Topology, report.Crossings = detail, d, vol, out, crossings
			report.SectionMaxError, report.HeldSectionMaxError, report.SectionCount = trainMax, testMax, len(train)+len(test)
			report.ProfileParameters = 2*len(p) + 3
			if b.Profile.Circle {
				report.ProfileParameters = 6
			}
			return r, report, nil
		}
	}
	return VariableSweepRecipe{}, report, fmt.Errorf("no validated linear variable-section sweep")
}

type VariableSweepPacket struct {
	Magic     string
	Transform CoordinateTransform
	Recipe    VariableSweepRecipe
}

func EncodeVariableSweepPacket(r VariableSweepRecipe, t CoordinateTransform) ([]byte, error) {
	if _, e := GenerateVariableSweep(r); e != nil {
		return nil, e
	}
	if !finite(t.Scale) || t.Scale <= 0 {
		return nil, fmt.Errorf("invalid transform")
	}
	for _, x := range t.Center {
		if !finite(x) {
			return nil, fmt.Errorf("invalid transform")
		}
	}
	return json.Marshal(VariableSweepPacket{"DSHS2", t, r})
}
func DecodeVariableSweepPacket(data []byte) (VariableSweepPacket, error) {
	var p VariableSweepPacket
	if len(data) > 1<<20 {
		return p, fmt.Errorf("oversized packet")
	}
	if e := json.Unmarshal(data, &p); e != nil {
		return p, e
	}
	if p.Magic != "DSHS2" {
		return p, fmt.Errorf("unsupported variable sweep packet")
	}
	if _, e := EncodeVariableSweepPacket(p.Recipe, p.Transform); e != nil {
		return p, e
	}
	return p, nil
}
func ReplayVariableSweepPacket(p VariableSweepPacket) (Mesh, error) {
	m, e := GenerateVariableSweep(p.Recipe)
	if e != nil {
		return m, e
	}
	for i, v := range m.Position {
		m.Position[i] = v*p.Transform.Scale + p.Transform.Center[i%3]
	}
	return m, nil
}

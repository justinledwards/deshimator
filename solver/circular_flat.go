package solver

import (
	"math"
	"sort"
)

// CircularFlatMeasure describes the largest circumferential straight chord
// observed across a fixed sequence of off-grid cross sections. It is not an
// analytic guarantee for every possible section or a mesh-edge-length limit.
type CircularFlatMeasure struct {
	Sections, CompleteSections int
	MaxChord                   float64
	A, B                       Vec
}
type CircularFlatAudit struct {
	Source, Output CircularFlatMeasure
	Requested      float64
	TargetMet      bool
}
type circularFlatSlice struct{ H, R float64 }
type circularSectionSegment struct {
	a, b        [2]float64
	start, turn float64
}

func circleSectionFlat(P []Vec, F [][3]int, c, n Vec, h, r, band float64) (float64, Vec, Vec, bool) {
	u, v := extrusionFrame(n)
	segs := []circularSectionSegment{}
	for _, f := range F {
		var hts [3]float64
		for i, id := range f {
			hts[i] = dot(sub(P[id], c), n) - h
		}
		if min(hts[0], hts[1], hts[2]) >= 0 || max(hts[0], hts[1], hts[2]) <= 0 {
			continue
		}
		var points [2][2]float64
		count := 0
		for i := 0; i < 3; i++ {
			j := (i + 1) % 3
			if hts[i]*hts[j] >= 0 {
				continue
			}
			t := hts[i] / (hts[i] - hts[j])
			p := sub(add(P[f[i]], mul(sub(P[f[j]], P[f[i]]), t)), c)
			if count < 2 {
				points[count] = [2]float64{dot(p, u), dot(p, v)}
			}
			count++
		}
		if count != 2 {
			continue
		}
		a, b := points[0], points[1]
		if math.Abs(math.Hypot(a[0], a[1])-r) > band || math.Abs(math.Hypot(b[0], b[1])-r) > band {
			continue
		}
		t := math.Atan2(a[0]*b[1]-a[1]*b[0], a[0]*b[0]+a[1]*b[1])
		if math.Abs(t) < 1e-9 || math.Abs(t) > .8 {
			continue
		}
		if t < 0 {
			a, b = b, a
			t = -t
		}
		phi := math.Atan2(a[1], a[0])
		if phi < 0 {
			phi += 2 * math.Pi
		}
		segs = append(segs, circularSectionSegment{a, b, phi, t})
	}
	if len(segs) < 8 {
		return 0, Vec{}, Vec{}, false
	}
	sort.Slice(segs, func(i, j int) bool {
		if segs[i].start != segs[j].start {
			return segs[i].start < segs[j].start
		}
		return segs[i].turn < segs[j].turn
	})
	total := 0.
	for _, s := range segs {
		total += s.turn
	}
	if math.Abs(total-2*math.Pi) > .035 {
		return 0, Vec{}, Vec{}, false
	}
	// Consecutive collinear pieces arise where a polygonal wall face is
	// divided into multiple triangles. Merge them, rather than counting the
	// triangle diagonal as extra circular resolution.
	var maxLen float64
	var ends [2][2]float64
	for i, s := range segs {
		a, b := s.a, s.b
		dx, dy := b[0]-a[0], b[1]-a[1]
		l := math.Hypot(dx, dy)
		if l == 0 {
			continue
		}
		for t := 1; t < len(segs); t++ {
			next := segs[(i+t)%len(segs)]
			if dist2(b, next.a) > max(1e-7*r, 2e-7) {
				break
			}
			x, y := next.b[0]-next.a[0], next.b[1]-next.a[1]
			z := math.Hypot(x, y)
			if z == 0 || (dx*x+dy*y)/(l*z) < .999999 {
				break
			}
			b = next.b
		}
		if w := dist2(a, b); w > maxLen {
			maxLen = w
			ends = [2][2]float64{a, b}
		}
	}
	make3 := func(p [2]float64) Vec { return add(add(add(c, mul(n, h)), mul(u, p[0])), mul(v, p[1])) }
	return maxLen, make3(ends[0]), make3(ends[1]), true
}
func flatMeasure(P []Vec, F [][3]int, c, n Vec, slices []circularFlatSlice, band float64) CircularFlatMeasure {
	out := CircularFlatMeasure{Sections: len(slices)}
	for _, s := range slices {
		chord, a, b, ok := circleSectionFlat(P, F, c, n, s.H, s.R, band)
		if !ok {
			continue
		}
		out.CompleteSections++
		if chord > out.MaxChord {
			out.MaxChord = chord
			out.A = a
			out.B = b
		}
	}
	return out
}

var circularFlatFractions = []float64{.0033, .0167, .131, .317, .503, .731, .971}

func capFlatMeasure(P []Vec, F [][3]int, f CircularFillet) CircularFlatMeasure {
	rows := make([]circularFlatSlice, 0, len(circularFlatFractions))
	for _, x := range circularFlatFractions {
		h := x * f.FilletRadius
		q := math.Sqrt(max(0, 2*f.FilletRadius*h-h*h))
		rows = append(rows, circularFlatSlice{-h, f.RingRadius + float64(f.RadialSign)*q})
	}
	return flatMeasure(P, F, f.Center, f.Axis, rows, .24*f.FilletRadius)
}
func coaxFlatMeasure(P []Vec, F [][3]int, f CoaxialFillet) CircularFlatMeasure {
	rows := make([]circularFlatSlice, 0, len(circularFlatFractions))
	sign := 1.
	if (f.Start[0]+f.End[0])/2 < f.ArcCenter[0] {
		sign = -1
	}
	for _, x := range circularFlatFractions {
		h := f.Start[1] + (f.End[1]-f.Start[1])*x
		r := f.ArcCenter[0] + sign*math.Sqrt(max(0, f.Radius*f.Radius-(h-f.ArcCenter[1])*(h-f.ArcCenter[1])))
		rows = append(rows, circularFlatSlice{h, r})
	}
	return flatMeasure(P, F, f.AxisOrigin, f.Axis, rows, .24*f.Radius)
}
func flatGoal(stock CircularFlatMeasure, absolute, percent float64) float64 {
	goal := absolute
	if percent > 0 && stock.CompleteSections == stock.Sections && stock.MaxChord > 0 {
		v := stock.MaxChord * percent / 100
		if goal <= 0 || v < goal {
			goal = v
		}
	}
	return goal
}

// segmentsForChord returns the number of equal angular intervals required
// for a chord not exceeding maximum. The caller still has to verify the
// emitted mesh: source anchors and triangle budgets can limit resolution.
func segmentsForChord(radius, sweep, maximum float64) int {
	if maximum <= 0 || radius <= 0 {
		return 0
	}
	step := 2 * math.Asin(min(1, maximum/(2*radius)))
	if step <= 0 || sweep/step > 1e6 {
		return 1000000
	}
	return int(math.Ceil(sweep / step))
}
func finishCircularFlatAudit(r *CircularFilletReport, m Mesh, absolute, percent float64) {
	P := make([]Vec, len(m.Position)/3)
	for i := range P {
		copy(P[i][:], m.Position[i*3:i*3+3])
	}
	F := make([][3]int, len(m.Index)/3)
	for i := range F {
		copy(F[i][:], m.Index[i*3:i*3+3])
	}
	r.FlatRequested = absolute > 0 || percent > 0
	r.FlatTargetMet = len(r.Rings)+len(r.Coaxial) > 0
	check := func(a *CircularFlatAudit, out CircularFlatMeasure) {
		a.Output = out
		a.TargetMet = a.Requested > 0 && a.Source.CompleteSections == a.Source.Sections && out.CompleteSections == out.Sections && out.MaxChord <= a.Requested*(1+1e-6)
		if !a.TargetMet {
			r.FlatTargetMet = false
		}
	}
	for i := range r.Rings {
		f := &r.Rings[i]
		check(&f.Flat, capFlatMeasure(P, F, *f))
	}
	for i := range r.Coaxial {
		f := &r.Coaxial[i]
		check(&f.Flat, coaxFlatMeasure(P, F, *f))
	}
}

type circularFaceGuard struct {
	Origin, Axis                                Vec
	Limit, Requested, CurveRadius, FitTolerance float64
	ProfileChordLimit, ProfileShapeLimit        float64
	ProfileCenter                               [2]float64
}

func (g circularFaceGuard) width(f [3]Vec) float64 {
	if g.Limit <= 0 {
		return 0
	}
	var q [3]Vec
	var r [3]float64
	for i, p := range f {
		d := sub(p, g.Origin)
		q[i] = sub(d, mul(g.Axis, dot(d, g.Axis)))
		r[i] = norm(q[i])
		if r[i] <= 1e-12 {
			return math.Inf(1)
		}
	}
	total := 0.
	for i := 0; i < 3; i++ {
		j := (i + 1) % 3
		cs := max(-1, min(1, dot(q[i], q[j])/(r[i]*r[j])))
		total = max(total, max(r[i], r[j])*math.Sqrt(max(0, 2-2*cs)))
	}
	return total
}

// Each measured circular strip face gets an immutable guard on its angular
// width. Reject contractions which create longer facets on the strip,
// independently of area-weighted QEM. The final sampled section audit still
// decides whether the user-requested flat length was actually achieved.
func circularFaceGuards(m Mesh, r *CircularFilletReport, lean ...bool) []circularFaceGuard {
	if r == nil {
		return nil
	}
	gs := make([]circularFaceGuard, len(m.Index)/3)
	type feature struct {
		g       circularFaceGuard
		belongs func(Vec) bool
	}
	fs := []feature{}
	for _, f := range r.Rings {
		if f.Flat.Requested <= 0 {
			continue
		}
		ff := f
		fs = append(fs, feature{circularFaceGuard{Origin: f.Center, Axis: f.Axis, Limit: f.Flat.Requested, Requested: f.Flat.Requested, CurveRadius: f.FilletRadius, FitTolerance: max(3*f.ProfileMaxResidual, .001*f.FilletRadius), ProfileCenter: [2]float64{f.RingRadius, -f.FilletRadius}}, func(p Vec) bool {
			d := sub(p, ff.Center)
			h := -dot(d, ff.Axis)
			q := norm(add(d, mul(ff.Axis, h))) - ff.RingRadius
			rf := ff.FilletRadius
			return h >= -.006*rf && h <= 1.015*rf && q*float64(ff.RadialSign) >= -.006*rf && math.Abs(math.Hypot(q, h-rf)-rf) <= max(.025*rf, .00035*ff.RingRadius)
		}})
	}
	for _, f := range r.Coaxial {
		if f.Flat.Requested <= 0 {
			continue
		}
		ff := f
		fs = append(fs, feature{circularFaceGuard{Origin: f.AxisOrigin, Axis: f.Axis, Limit: f.Flat.Requested, Requested: f.Flat.Requested, CurveRadius: f.Radius, FitTolerance: max(3*f.Residual, .001*f.Radius), ProfileCenter: f.ArcCenter}, func(p Vec) bool {
			d := sub(p, ff.AxisOrigin)
			h := dot(d, ff.Axis)
			rad := norm(sub(d, mul(ff.Axis, h)))
			return h >= min(ff.Start[1], ff.End[1])-.004*ff.Radius && h <= max(ff.Start[1], ff.End[1])+.004*ff.Radius && math.Abs(math.Hypot(rad-ff.ArcCenter[0], h-ff.ArcCenter[1])-ff.Radius) <= max(.025*ff.Radius, 2*ff.Residual)
		}})
	}
	if len(fs) == 0 {
		return nil
	}
	for i := range gs {
		var p [3]Vec
		for j := 0; j < 3; j++ {
			id := m.Index[i*3+j]
			copy(p[j][:], m.Position[3*id:3*id+3])
		}
		for _, a := range fs {
			if !a.belongs(p[0]) || !a.belongs(p[1]) || !a.belongs(p[2]) {
				continue
			}
			// No claim to refine an already too-coarse source. Preserve it without
			// increasing its original angular width; final target remains unverified.
			g := a.g
			if len(lean) > 0 && lean[0] {
				g.Limit *= .65
				// Separate the other principal direction: a permitted circumferential
				// flat must not license a coarser meridional arc or radial drift.
				errorBudget := min(.005*g.CurveRadius, max(.001*g.CurveRadius, g.FitTolerance))
				chord := 2 * math.Sqrt(max(0, 2*g.CurveRadius*errorBudget-errorBudget*errorBudget))
				originalChord, originalResidual := g.profileMetrics(p)
				g.ProfileChordLimit = max(chord, originalChord)
				g.ProfileShapeLimit = max(g.FitTolerance, originalResidual)
			}
			g.Limit = max(g.Limit, g.width(p))
			if gs[i].Limit == 0 || g.Limit < gs[i].Limit {
				gs[i] = g
			}
		}
	}
	return gs
}

// Sagitta-aware ranking does not relax the QEM acceptance threshold. A
// contraction may only borrow the predicted circular-faceting allowance if
// both incident faces agree on the measured parent and the chosen point
// still fits the meridian, with negligible axial/profile travel.
func (g circularFaceGuard) angularAllowance(a, b, p Vec) float64 {
	if g.Requested <= 0 || g.CurveRadius <= 0 || g.FitTolerance <= 0 {
		return 0
	}
	coordinates := func(p Vec) (r, h float64) {
		d := sub(p, g.Origin)
		h = dot(d, g.Axis)
		r = norm(sub(d, mul(g.Axis, h)))
		return
	}
	ra, ha := coordinates(a)
	rb, hb := coordinates(b)
	rp, hp := coordinates(p)
	rr := min(ra, rb, rp)
	if rr <= 0 {
		return 0
	}
	ds := norm(sub(a, b))
	mer := math.Hypot(ra-rb, ha-hb)
	if ds <= 0 || mer > .15*ds || math.Abs(hp-(ha+hb)/2) > math.Abs(ha-hb)/2+g.FitTolerance {
		return 0
	}
	for _, q := range [][2]float64{{ra, ha}, {rb, hb}, {rp, hp}} {
		if math.Abs(math.Hypot(q[0]-g.ProfileCenter[0], q[1]-g.ProfileCenter[1])-g.CurveRadius) > g.FitTolerance {
			return 0
		}
	}
	x := min(.5*g.Requested, rr*.9)
	// Stable form of R-sqrt(R²-x²).
	return x * x / (rr + math.Sqrt(rr*rr-x*x))
}

func (g circularFaceGuard) profileMetrics(f [3]Vec) (width, residual float64) {
	if g.CurveRadius <= 0 {
		return
	}
	var q [3][2]float64
	for i, p := range f {
		d := sub(p, g.Origin)
		h := dot(d, g.Axis)
		r := norm(sub(d, mul(g.Axis, h)))
		q[i] = [2]float64{r - g.ProfileCenter[0], h - g.ProfileCenter[1]}
		residual = max(residual, math.Abs(math.Hypot(q[i][0], q[i][1])-g.CurveRadius))
	}
	for i := 0; i < 3; i++ {
		j := (i + 1) % 3
		width = max(width, math.Hypot(q[i][0]-q[j][0], q[i][1]-q[j][1]))
	}
	return
}

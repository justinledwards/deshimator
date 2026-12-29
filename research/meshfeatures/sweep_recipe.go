// Source-independent constant-radius strips from detected contact curves.
// Uses local arc evidence to define a shared start guide, radius, and sweep.
// Unresolved sections split runs rather than invent geometry across gaps.
package meshfeatures

import (
	"fmt"
	"math"
	"sort"
)

type SweepKnot struct {
	S                      float64
	Guide, Radial, Tangent Vec
	Angle                  float64 // signed radians
}
type SweepRecipe struct {
	Region, Support, Chain, Run    int
	Radius                         float64
	Knots                          []SweepKnot
	InputStations, HeldoutStations int
	SectionDeviationP95Relative    float64
}
type SweepMesh struct {
	Position []Vec    `json:"position"`
	Faces    [][3]int `json:"faces"`
}

func sNorm(v Vec, t Vec) Vec { return v.reject(t).unit() }
func knotFrom(s SweepSection, radius, arcPos float64) (SweepKnot, bool) {
	t := s.Tangent.unit()
	a := sNorm(s.ArcStart.sub(s.Center), t)
	b := sNorm(s.ArcEnd.sub(s.Center), t)
	if a.length() == 0 || b.length() == 0 {
		return SweepKnot{}, false
	}
	theta := math.Atan2(t.dot(a.cross(b)), a.dot(b))
	if math.Abs(theta) < .35 || math.Abs(theta) > math.Pi*1.1 {
		return SweepKnot{}, false
	}
	// Anchor to the measured shared boundary. Preserve a radius only when
	// projected end is supported; no silent arbitrary snapping.
	end := s.Point.add(a.mul(-radius)).add(b.mul(radius))
	if end.sub(s.ArcEnd).length() > radius*.13 {
		return SweepKnot{}, false
	}
	return SweepKnot{S: arcPos, Guide: s.Point, Radial: a, Tangent: t, Angle: theta}, true
}
func hvec(a, b, m, n Vec, t, w float64) Vec {
	return a.mul(2*t*t*t - 3*t*t + 1).add(m.mul((t*t*t - 2*t*t + t) * w)).add(b.mul(-2*t*t*t + 3*t*t)).add(n.mul((t*t*t - t*t) * w))
}
func sweepLocate(kn []SweepKnot, s float64) (i, a, b int, t, w float64) {
	i = max(0, min(len(kn)-2, sort.Search(len(kn), func(i int) bool { return kn[i].S > s })-1))
	a = max(0, i-1)
	b = min(len(kn)-1, i+2)
	w = kn[i+1].S - kn[i].S
	t = max(0, min(1, (s-kn[i].S)/w))
	return
}
func sweepInterp(kn []SweepKnot, s float64) SweepKnot {
	i, a, b, t, w := sweepLocate(kn, s)
	get := func(f func(SweepKnot) Vec) Vec {
		v0, v1 := f(kn[i]), f(kn[i+1])
		m := v1.sub(f(kn[a])).mul(1 / (kn[i+1].S - kn[a].S))
		n := f(kn[b]).sub(v0).mul(1 / (kn[b].S - kn[i].S))
		return hvec(v0, v1, m, n, t, w)
	}
	guide := get(func(k SweepKnot) Vec { return k.Guide })
	// The smooth guide's actual derivative defines the normal section plane.
	// Derivative via analytic cubic Hermite relation.
	g0, g1 := kn[i].Guide, kn[i+1].Guide
	m := g1.sub(kn[a].Guide).mul(1 / (kn[i+1].S - kn[a].S))
	n := kn[b].Guide.sub(g0).mul(1 / (kn[b].S - kn[i].S))
	tan := g0.mul(6*t*t - 6*t).add(m.mul((3*t*t - 4*t + 1) * w)).add(g1.mul(-6*t*t + 6*t)).add(n.mul((3*t*t - 2*t) * w)).unit()
	if tan.length() == 0 {
		tan = kn[i].Tangent
	}
	if tan.dot(kn[i].Tangent) < 0 {
		tan = tan.mul(-1)
	}
	rad := sNorm(get(func(k SweepKnot) Vec { return k.Radial }), tan)
	theta := get(func(k SweepKnot) Vec { return Vec{k.Angle, 0, 0} })[0]
	if theta*kn[i].Angle < 0 {
		theta = (1-t)*kn[i].Angle + t*kn[i+1].Angle
	}
	return SweepKnot{S: s, Guide: guide, Radial: rad, Tangent: tan, Angle: theta}
}
func sweepEval(k SweepKnot, r, u float64) Vec {
	q := k.Angle * u
	n := k.Tangent.cross(k.Radial).unit()
	return k.Guide.add(k.Radial.mul(r * (math.Cos(q) - 1))).add(n.mul(r * math.Sin(q)))
}
func sweepKnotError(a, b SweepKnot, r float64) float64 {
	err := 0.
	for j := 0; j <= 8; j++ {
		u := float64(j) / 8
		err = max(err, sweepEval(a, r, u).sub(sweepEval(b, r, u)).length())
	}
	return err
}
func fitSweepKnots(all []SweepKnot, r float64) ([]SweepKnot, int, float64) {
	// Odd stations are independent geometry evidence, not spline controls.
	// Reduce even-station set by deterministic worst-residual insertion.
	n := len(all)
	train := []SweepKnot{}
	held := []SweepKnot{}
	for i, k := range all {
		if i%2 == 0 || i == n-1 {
			train = append(train, k)
		} else {
			held = append(held, k)
		}
	}
	if len(train) < 2 {
		return all, 0, 0
	}
	selected := map[int]bool{0: true, len(train) - 1: true}
	for len(selected) < len(train) {
		kn := []SweepKnot{}
		for i, k := range train {
			if selected[i] {
				kn = append(kn, k)
			}
		}
		e, at := 0., -1
		for i, k := range train {
			if selected[i] {
				continue
			}
			d := sweepKnotError(k, sweepInterp(kn, k.S), r)
			if d > e {
				e = d
				at = i
			}
		}
		if e <= .035*r || at < 0 {
			break
		}
		selected[at] = true
	}
	kn := []SweepKnot{}
	for i, k := range train {
		if selected[i] {
			kn = append(kn, k)
		}
	}
	err := []float64{}
	for _, k := range held {
		err = append(err, sweepKnotError(k, sweepInterp(kn, k.S), r)/r)
	}
	if len(err) == 0 {
		return kn, 0, 0
	}
	return kn, len(held), sweepQuantile(err, .95)
}
func GenerateSweep(r SweepRecipe, relativeSagitta float64) (SweepMesh, error) {
	if len(r.Knots) < 2 || r.Radius <= 0 || relativeSagitta <= 0 {
		return SweepMesh{}, fmt.Errorf("invalid sweep recipe")
	}
	// Adaptive longitudinal intervals compare entire arc at midpoint to
	// endpoint chord. Shared cross-section vertices across all neighboring strips.
	S := []float64{r.Knots[0].S}
	var split func(float64, float64, int)
	split = func(a, b float64, depth int) {
		A, B := sweepInterp(r.Knots, a), sweepInterp(r.Knots, b)
		m := (a + b) / 2
		M := sweepInterp(r.Knots, m)
		err := 0.
		for i := 0; i <= 6; i++ {
			u := float64(i) / 6
			err = max(err, sweepEval(M, r.Radius, u).sub(sweepEval(A, r.Radius, u).add(sweepEval(B, r.Radius, u)).mul(.5)).length())
		}
		turn := max(angle(A.Tangent.dot(B.Tangent)), angle(A.Radial.dot(B.Radial)), angle(A.Radial.dot(M.Radial)), angle(B.Radial.dot(M.Radial)))
		if depth < 14 && (err > r.Radius*relativeSagitta || turn > 8) {
			split(a, m, depth+1)
			split(m, b, depth+1)
		} else {
			S = append(S, b)
		}
	}
	for i := 1; i < len(r.Knots); i++ {
		split(r.Knots[i-1].S, r.Knots[i].S, 0)
	}
	theta := 0.
	for _, k := range r.Knots {
		theta = max(theta, math.Abs(k.Angle))
	}
	n := max(2, int(math.Ceil(theta/min(8*math.Pi/180, 2*math.Acos(max(-1, 1-relativeSagitta))))))
	out := SweepMesh{}
	for _, x := range S {
		k := sweepInterp(r.Knots, x)
		for j := 0; j <= n; j++ {
			out.Position = append(out.Position, sweepEval(k, r.Radius, float64(j)/float64(n)))
		}
	}
	for i := 0; i < len(S)-1; i++ {
		for j := 0; j < n; j++ {
			a := i*(n+1) + j
			b := a + 1
			c := a + n + 1
			d := c + 1
			out.Faces = append(out.Faces, [3]int{a, b, c}, [3]int{b, d, c})
		}
	}
	return out, nil
}
func BuildSweepRecipes(position []float64, index []int, report *Report, ev []SweepEvidence) ([]SweepRecipe, error) {
	m, e := newMesh(position, index, report.Options)
	if e != nil {
		return nil, e
	}
	m.Report = report
	groups := make([][]int, len(report.Regions))
	for i, r := range report.FaceRegion {
		if r >= 0 {
			groups[r] = append(groups[r], i)
		}
	}
	// Robust existing evidence median per region. Share near-equal measured
	// families via relative clustering, not absolute radius thresholds.
	rr := map[int][]float64{}
	for _, v := range ev {
		if v.ConstantRadiusCandidate {
			rr[v.Region] = append(rr[v.Region], v.Radius)
		}
	}
	rad := map[int]float64{}
	ids := []int{}
	for id, r := range rr {
		rad[id] = sweepQuantile(r, .5)
		ids = append(ids, id)
	}
	sort.Ints(ids)
	for _, id := range ids {
		close := []float64{}
		for _, j := range ids {
			if math.Abs(rad[j]/rad[id]-1) < .025 {
				close = append(close, rad[j])
			}
		}
		if len(close) > 1 {
			rad[id] = sweepQuantile(close, .5)
		}
	}
	var out []SweepRecipe
	for _, v := range ev {
		if !v.ConstantRadiusCandidate {
			continue
		}
		g := map[int][]int{}
		L := 0.
		for _, i := range groups[v.Region] {
			f := m.f[i]
			for k, j := range f.adj {
				if j < 0 || report.FaceRegion[j] != v.Support {
					continue
				}
				a, b := f.v[k], f.v[(k+1)%3]
				g[a] = append(g[a], b)
				g[b] = append(g[b], a)
				L += m.p[a].sub(m.p[b]).length()
			}
		}
		chains := traceSweepGraph(g)
		if v.Chain >= len(chains) {
			continue
		}
		p := []Vec{}
		for _, j := range chains[v.Chain] {
			p = append(p, m.p[j])
		}
		ss, extent := sweepPath(p)
		radius := rad[v.Region]
		width := report.Regions[v.Region].Area / max(L, 1e-30)
		n := min(512, max(8, int(math.Ceil(extent/(3*radius)))))
		run := []SweepKnot{}
		runID := 0
		flush := func() {
			if len(run) >= 5 {
				kn, hn, err := fitSweepKnots(run, radius)
				if hn >= 2 && err <= .25 {
					out = append(out, SweepRecipe{Region: v.Region, Support: v.Support, Chain: v.Chain, Run: runID, Radius: radius, Knots: kn, InputStations: len(run), HeldoutStations: hn, SectionDeviationP95Relative: err})
					runID++
				}
			}
			run = nil
		}
		for j := 0; j < n; j++ {
			at := extent * (float64(j) + .5) / float64(n)
			h := min(width*.4, extent/float64(n)*.4)
			q := sweepAt(p, ss, at)
			t := sweepAt(p, ss, at+h).sub(sweepAt(p, ss, at-h)).unit()
			s, ok := sweepSectionFor(m, groups[v.Region], q, t, width)
			if !ok || math.Abs(s.Radius/radius-1) > .10 {
				flush()
				continue
			}
			k, ok := knotFrom(s, radius, at)
			if !ok {
				flush()
				continue
			}
			if len(run) > 0 && k.Angle*run[len(run)-1].Angle < 0 {
				flush()
			}
			run = append(run, k)
		}
		flush()
	}
	return out, nil
}

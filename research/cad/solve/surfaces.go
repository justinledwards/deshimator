package solve

import (
	"fmt"
	"math"
	"slices"
	"sort"

	ops "deshimator/research/cad/operations"
	ir "deshimator/research/cadir"
	mf "meshfeatures"
)

// Parent data and diagnostics are deliberately separate from replay handles.
type ShellEvidence struct {
	Transverse                           []wallReturn     `json:",omitempty"`
	InsideFits                           []insideEvidence `json:",omitempty"`
	Walls                                []wallEvidence   `json:",omitempty"`
	SideFits                             []sideEvidence   `json:",omitempty"`
	Fits                                 []railEvidence   `json:",omitempty"`
	Basis                                [3]V
	Origin                               V
	Outer, Base                          int
	Inside                               []int
	Deck                                 []Bend
	Sections                             []Station
	RefinedGuides                        int
	RefinedRails                         int
	InitialRailP95Sum, FinalRailP95Sum   float64
	InitialGuideP95Sum, FinalGuideP95Sum float64
}
type Bend struct {
	Sharp, Center, From, To           V
	Slope, Intercept, Radius, Holdout float64
}
type Station struct {
	X, Floor float64
	Sides    [2]Rail
}
type Rail struct {
	Lip, OuterLip                       V
	Foot, Shoulder, InnerLow, InnerHigh V
}
type hull struct {
	frame
	*ShellEvidence
	op                         ops.Result
	enc                        ops.Enclosure
	outer, liner, rim, returns []facet
}
type facet [3]V

func (p *part) operations() ops.Result {
	r := ops.Report{FaceRegion: p.report.FaceRegion}
	for _, a := range p.report.Regions {
		b := ops.Region{ID: a.ID, Surface: a.Surface, Feature: a.Feature, Area: a.Area, Neighbors: a.Neighbors, Supports: a.Supports}
		if m := a.Model; m != nil {
			b.Model = &ops.Model{Origin: ops.V(m.Origin), Axis: ops.V(m.Axis), Radius: m.Radius, Span: m.Span, RMS: m.RMS, SweepDegrees: m.Sweep, Slope: m.Slope, MajorRadius: m.MajorRadius, Inward: m.Inward}
		}
		r.Regions = append(r.Regions, b)
	}
	v := make([]ops.V, len(p.m.Pos)/3)
	for i := range v {
		v[i] = ops.V(point(p.m, i))
	}
	tri := make([]ops.Tri, p.m.Triangles)
	for i := range tri {
		tri[i] = ops.Tri(p.m.Idx[3*i : 3*i+3])
	}
	return ops.Discover(v, tri, r)
}
func (p *part) other() (ir.Graph, error) {
	d := p.operations()
	p.ops = d.Summary
	var prior error
	for _, e := range d.Enclosures {
		if !e.Valid {
			continue
		}
		h, err := p.parents(d, e)
		if err != nil {
			prior = err
			continue
		}
		p.shell = h.ShellEvidence
		g, err := p.construct(h)
		if err == nil {
			return g, nil
		}
		prior = err
		p.shell = nil
	}
	// A whole-part hull must win when it succeeds. Otherwise compose local
	// support slabs and keep the prior whole-part diagnostic if that also
	// cannot produce a measured solid.
	var localErr error
	if g, err := p.localComposition(d); err == nil {
		return g, nil
	} else {
		localErr = err
	}
	// Frozen surface-subtype charts are the preferred local route: use the
	// accepted measured frames/coefficients and trim to parent boundaries.
	if p.subtypePatches > 0 {
		if g, err := p.subtypePatchHullLoft(); err == nil {
			return g, nil
		}
	}
	// The optional local patch route conforms measured local charts on top of
	// the coarse measured hull. It is gated by an explicit budget so the
	// audited coarse candidate remains the default fallback.
	if p.localPatches > 0 {
		if g, err := p.patchHullLoft(); err == nil {
			return g, nil
		}
	}
	// The coarse hull route is the last-resort whole-body representation.
	// It flags omitted holes, secondary islands and unresolved stations in
	// graph questions rather than turning an incomplete body into "missing".
	if g, err := p.coarseHullLoft(); err == nil {
		return g, nil
	}
	if prior != nil {
		return ir.Graph{}, prior
	}
	return ir.Graph{}, localErr
}

// Recover the travel direction from the measured dihedral across the first
// tangent cylinder. A transverse plane is perpendicular to the edge itself.
func (p *part) parents(d ops.Result, e ops.Enclosure) (hull, error) {
	r := p.report.Regions
	base := r[e.BasePlane]
	fail := func(msg string) (hull, error) { return hull{}, fmt.Errorf("deck: %s", msg) }
	if base.Model == nil {
		return fail("missing planar support")
	}
	up := unit(V(base.Model.Axis))
	var long V
	best := 0.
	for _, f := range d.Fillets {
		if !f.Accepted || !slices.Contains(f.Parents[:], base.ID) {
			continue
		}
		other := r[f.Parents[0]+f.Parents[1]-base.ID]
		if other.Model == nil || other.Surface != "plane" || dot(V(other.Model.Axis), up) < .3 {
			continue
		}
		dir := sub(V(f.SharpPoint), V(base.Model.Origin))
		dir = sub(dir, mul(up, dot(dir, up)))
		if other.Area > best {
			long = unit(cross(V(f.SharpDirection), up))
			if dot(long, dir) < 0 {
				long = mul(long, -1)
			}
			best = other.Area
		}
	}
	if best == 0 {
		return fail("no measured tangent progression")
	}
	side := unit(cross(up, long))
	var bottom, outer mf.Region
	for _, a := range r {
		if a.Model != nil && a.Surface == "plane" && dot(V(a.Model.Axis), up) < -.9999 && a.Area > bottom.Area && dot(sub(V(a.Model.Origin), V(base.Model.Origin)), up) < -p.scale*.01 {
			bottom = a
		}
		if a.Surface == "freeform" && a.Area > outer.Area {
			outer = a
		}
	}
	if bottom.Model == nil || outer.Area <= base.Area {
		return fail("no opposed bottom and exterior")
	}
	center := V(bottom.Model.Origin)
	// A plane normal perpendicular to travel often comes in opposed pairs.
	// Use the wall midpoints to center our measuring frame, without mirroring.
	var pts []V
	for _, a := range e.BaseCorners {
		pts = append(pts, V(a))
	}
	center = add(center, mul(side, dot(side, sub(mean(pts), center))))
	h := hull{frame: frame{center, long, side, up}, ShellEvidence: &ShellEvidence{Basis: [3]V{long, side, up}, Origin: center, Outer: outer.ID, Base: bottom.ID}, op: d, enc: e}
	planes := []mf.Region{base}
	for len(planes) < 8 {
		prev := planes[len(planes)-1]
		var bind *Bend
		var next mf.Region
		for _, b := range d.Fillets {
			if !b.Accepted {
				continue
			}
			a, c := r[b.Parents[0]], r[b.Parents[1]]
			if a.Model == nil || c.Model == nil {
				continue
			}
			if dot(V(c.Model.Axis), V(prev.Model.Axis)) > dot(V(a.Model.Axis), V(prev.Model.Axis)) {
				a, c = c, a
				b.TangentA, b.TangentB = b.TangentB, b.TangentA
			}
			if dot(V(a.Model.Axis), V(prev.Model.Axis)) < .999999 || math.Abs(dot(sub(V(a.Model.Origin), V(prev.Model.Origin)), V(prev.Model.Axis))) > p.scale*.0001 {
				continue
			}
			n := V(c.Model.Axis)
			if dot(n, up) < .3 || math.Abs(dot(n, side)) > .002 || c.Surface != "plane" {
				continue
			}
			sharp := h.local(V(b.SharpPoint))
			if len(h.Deck) > 0 && sharp[0] <= h.Deck[len(h.Deck)-1].Sharp[0]+p.scale*.0002 {
				continue
			}
			if h.local(V(c.Model.Origin))[0] < sharp[0] {
				continue
			}
			if bind != nil && bind.Holdout <= b.HoldoutP95 {
				continue
			}
			slope := -dot(n, long) / dot(n, up)
			o := h.local(V(c.Model.Origin))
			bind = &Bend{sharp, h.local(V(b.RollingCenter)), h.local(V(b.TangentA)), h.local(V(b.TangentB)), slope, o[2] - slope*o[0], b.Radius, b.HoldoutP95}
			next = c
		}
		if bind == nil {
			break
		}
		planes = append(planes, next)
		h.Deck = append(h.Deck, *bind)
	}
	if len(h.Deck) == 0 {
		return fail("missing projected wall junctions")
	}
	// An inner liner pair shares the blend rings around both the deck and rim.
	var liners []int
	for _, a := range r {
		if a.ID == outer.ID || a.Surface != "freeform" || a.Area < outer.Area*.06 || a.Feature == "blend" {
			continue
		}
		liners = append(liners, a.ID)
	}
	for j, i := range liners {
		for _, k := range liners[:j] {
			common := 0
			for _, l := range r[i].Neighbors {
				if slices.Contains(r[k].Neighbors, l) {
					common++
				}
			}
			if common >= 2 && len(h.Inside) == 0 {
				h.Inside = []int{i, k}
			}
		}
	}
	if len(h.Inside) == 0 {
		return fail("unpaired inner walls")
	}
	// Follow the shared fillet at the upper (non-floor) end of the two
	// liners. Straight strips of the lip can be separate plane regions.
	rim := -1
	for _, j := range r[h.Inside[0]].Neighbors {
		if slices.Contains(r[h.Inside[1]].Neighbors, j) && !slices.Contains(r[j].Neighbors, base.ID) && r[j].Surface == "freeform" && (rim < 0 || r[j].Area > r[rim].Area) {
			rim = j
		}
	}
	if rim < 0 {
		return fail("upper rail is unobserved")
	}
	lo, hi := math.Inf(1), math.Inf(-1)
	for i, label := range p.report.FaceRegion {
		if label != outer.ID && !slices.Contains(h.Inside, label) && label != rim && !slices.Contains(r[rim].Neighbors, label) {
			continue
		}
		var a facet
		for k, j := range p.m.Idx[3*i : 3*i+3] {
			a[k] = h.local(point(p.m, j))
		}
		if label == rim {
			h.rim = append(h.rim, a)
		} else if label == outer.ID {
			h.outer = append(h.outer, a)
			for _, q := range a {
				lo = min(lo, q[0])
				hi = max(hi, q[0])
			}
		} else if slices.Contains(h.Inside, label) {
			h.liner = append(h.liner, a)
		} else {
			h.returns = append(h.returns, a)
		}
	}
	floor := h.local(V(base.Model.Origin))[2]
	for i := 0; i <= 72; i++ {
		x := lo + (hi-lo)*(.004+.992*(.5-.5*math.Cos(math.Pi*float64(i)/72)))
		s := Station{X: x, Floor: h.height(x, floor)}
		A := sliceAt(h.outer, x)
		B := sliceAt(h.liner, x)
		C := sliceAt(h.rim, x)
		D := sliceAt(h.returns, x)
		for k := range s.Sides {
			for _, v := range C[k] {
				if math.Abs(v[1]) > math.Abs(s.Sides[k].OuterLip[1]) {
					s.Sides[k].OuterLip = v
				}
				if v[2] > s.Sides[k].Lip[2] {
					s.Sides[k].Lip = v
				}
			}
			a, b := A[k], B[k]
			if len(a) > 0 {
				s.Sides[k].Foot = a[0]
				s.Sides[k].Shoulder = a[len(a)-1]
				for _, v := range D[k] {
					if v[2] >= s.Sides[k].Shoulder[2] && v[2] <= s.Sides[k].Lip[2] && math.Abs(v[1]) > math.Abs(s.Sides[k].OuterLip[1]) && math.Abs(v[1]-s.Sides[k].Shoulder[1]) < p.scale*.02 {
						s.Sides[k].OuterLip = v
					}
				}
			}
			if len(b) > 0 {
				s.Sides[k].InnerLow = b[0]
				s.Sides[k].InnerHigh = b[len(b)-1]
			}
		}
		h.Sections = append(h.Sections, s)
	}
	return h, nil
}
func (h hull) height(x, z float64) float64 {
	for _, b := range h.Deck {
		if x < b.From[0] {
			break
		}
		if x < b.To[0] {
			return b.Center[2] + math.Copysign(math.Sqrt(max(0, b.Radius*b.Radius-math.Pow(x-b.Center[0], 2))), b.From[2]-b.Center[2])
		}
		z = b.Slope*x + b.Intercept
	}
	return z
}
func sliceAt(f []facet, x float64) [2][]V {
	var q [2][]V
	for _, t := range f {
		for j, a := range t {
			b := t[(j+1)%3]
			if (a[0] > x) == (b[0] > x) {
				continue
			}
			v := add(a, mul(sub(b, a), (x-a[0])/(b[0]-a[0])))
			k := 0
			if v[1] > 0 {
				k = 1
			}
			q[k] = append(q[k], v)
		}
	}
	for _, r := range q {
		sort.Slice(r, func(i, j int) bool {
			if r[i][2] != r[j][2] {
				return r[i][2] < r[j][2]
			}
			return math.Abs(r[i][1]) < math.Abs(r[j][1])
		})
	}
	return q
}

package solve

import (
	"fmt"
	"math"
	"slices"
	"strings"

	ops "deshimator/research/cad/operations"
	ir "deshimator/research/cadir"
)

func points(a []ops.V) []V {
	v := make([]V, len(a))
	for i, q := range a {
		v[i] = V(q)
	}
	return v
}
func shifted(a []V, d V) []V {
	v := make([]V, len(a))
	for i, q := range a {
		v[i] = add(q, d)
	}
	return v
}

// Continue each generator rather than translating a drafted profile.
func extended(a, b []V, distance float64) []V {
	v := make([]V, len(a))
	for i, q := range a {
		v[i] = add(q, mul(unit(sub(q, b[i])), distance))
	}
	return v
}
func (b *builder) ruled(name string, a, c []V) ID {
	return b.loft(name, []ID{b.polygon(name+"-start", a), b.polygon(name+"-end", c)}, true, b.scale*1e-7)
}
func (b *builder) roundEdges(key string, body ID, a, c []V, r float64) ID {
	if r <= 0 || len(a) == 0 {
		return body
	}
	var w []ir.EdgeWitness
	for i, v := range a {
		w = append(w, ir.EdgeWitness{Start: v, End: c[i], Tolerance: b.scale * 2e-5})
	}
	return b.push(key, ir.Node{Kind: ir.FilletOp, Round: &ir.Round{Body: body, Edges: w, Radius: b.param(key+"-radius", r)}})
}

func (b *builder) rim(key string, body ID, radius float64, profiles ...[]V) ID {
	if radius <= 0 {
		return body
	}
	var witnesses []ir.EdgeWitness
	for _, p := range profiles {
		for i, a := range p {
			z := p[(i+1)%len(p)]
			witnesses = append(witnesses, ir.EdgeWitness{Start: add(a, mul(sub(z, a), .35)), End: add(a, mul(sub(z, a), .65)), Subspan: true, Tolerance: b.scale * 6e-5})
		}
	}
	return b.push(key, ir.Node{Kind: ir.FilletOp, Round: &ir.Round{Body: body, Radius: b.param(key+"-radius", radius), Edges: witnesses}})
}

func (b *builder) enclosed(h hull, shell ID) ID {
	e := h.enc
	var roof *ops.RoofPlate
	var core *ops.Cavity
	for i, r := range h.op.RoofPlates {
		if r.Valid && r.CeilingPlane == e.CeilingPlane {
			roof = &h.op.RoofPlates[i]
			break
		}
	}
	for i, c := range h.op.Cavities {
		if c.Valid && c.BasePlane == e.BasePlane && c.CeilingPlane == e.CeilingPlane {
			core = &h.op.Cavities[i]
			break
		}
	}
	if roof == nil || core == nil || len(roof.HostTopCorners) != len(e.BaseCorners) {
		return shell
	}
	pad := b.scale * .002
	a, c := points(e.BaseCorners), points(roof.HostTopCorners)
	a = extended(a, c, pad)
	c = extended(c, a, pad)
	housing := b.ruled("enclosure", a, c)
	var radii []float64
	for _, r := range e.Rounds {
		if r.Accepted {
			radii = append(radii, r.Radius)
		}
	}
	if len(radii) == len(a) {
		housing = b.roundEdges("wall-rounds", housing, a, c, median(radii))
	}
	u, v := points(roof.BottomCorners), points(roof.TopCorners)
	roofID := b.ruled("cap", u, v)
	roofID = b.roundEdges("cap-rounds", roofID, u, v, roof.CornerRadius)
	roofID = b.rim("cap-rims", roofID, roof.EdgeRadius, u, v)
	housing = b.boolean("covered", ir.UnionOp, housing, roofID)
	housing = b.rim("junction", housing, roof.JunctionRadius, points(roof.HostTopCorners))
	base, step := points(core.BaseCorners), points(core.LowerStepCorners)
	start := extended(base, step, 2*pad)
	// A rising outside support can continue into the empty interior if
	// the enclosure is hollowed before its union with the deck. Where a
	// common planar floor was measured, trim the joined parents instead.
	trimJoined := b.parentRail && len(h.Deck) > 0 && core.BasePlane == e.BasePlane
	if trimJoined {
		// Bound the cutter's overtravel by the planar fitting uncertainty
		// to avoid coincident trim faces at the measured floor.
		start = shifted(base, mul(h.n, -b.scale*8e-6))
	}
	lower := b.ruled("lower-cavity", start, step)
	upper := b.ruled("upper-cavity", points(core.UpperStepCorners), points(core.CeilingCorners))
	if !trimJoined {
		housing = b.boolean("hollow", ir.CutOp, housing, lower, upper)
	}
	housing = b.openings(h, housing)
	body := b.boolean("assembly", ir.UnionOp, shell, housing)
	if trimJoined {
		body = b.boolean("hollow", ir.CutOp, body, lower, upper)
	}
	body = b.raised(h, body)
	body = b.attachments(h, body, roof.TopPlane, *core)
	body = b.ports(h, body)
	body = b.relief(body, h.op.Reliefs, append(slices.Clone(e.InnerWalls), h.Base))
	return body
}

// Only use apertures with an independently detected opposite support. The
// paired observation on the other side must not result in a second cut.
func (b *builder) openings(h hull, body ID) ID {
	inner := h.enc.InnerWalls
	pad := b.scale * .004
	for i, t := range h.op.Trims {
		if t.Valid && t.Opening == nil {
			if id, ok := b.archSurround(fmt.Sprintf("surround-%d", i), h, t, pad); ok {
				body = b.boolean(fmt.Sprintf("surround-%d-join", i), ir.UnionOp, body, id)
			}
			continue
		}
		if !t.Valid || t.Opening == nil || t.Opening.StopPlane == nil || !slices.Contains(inner, *t.Opening.StopPlane) {
			continue
		}
		key := fmt.Sprintf("rim-%d", i)
		ext := V(t.Extrusion)
		d := add(ext, mul(unit(ext), pad))
		o := t.OuterProfile
		var ring ID
		if o.CylinderRadius > 0 {
			center := V(o.CylinderOrigin)
			n := unit(ext)
			center = add(center, mul(n, dot(n, sub(V(t.Opening.CylinderStart), center))))
			ring = b.cylinder(key, center, d, o.CylinderRadius)
		} else if len(o.Corners) == 4 {
			corners := points(o.Corners)
			ring = b.extrude(key, b.polygon(key+"-profile", corners), d)
			if len(o.Rounds) == len(corners) {
				ring = b.roundEdges(key+"-round", ring, corners, shifted(corners, d), o.Rounds[0].Radius)
			}
		} else {
			continue
		}
		body = b.boolean(key+"-join", ir.UnionOp, body, ring)
	}
	for i, t := range h.op.Cuts {
		if !t.Accepted || !strings.Contains(t.Kind, "through_cut") || t.StopPlane == nil || !slices.Contains(inner, t.Plane) {
			continue
		}
		key := fmt.Sprintf("through-%d", i)
		var tool ID
		if t.CylinderRadius > 0 {
			from, to := V(t.CylinderStart), V(t.CylinderEnd)
			d := mul(unit(sub(to, from)), pad)
			tool = b.cylinder(key, sub(from, d), add(sub(to, from), mul(d, 2)), t.CylinderRadius)
		} else if len(t.Corners) >= 3 && len(t.Corners) == len(t.StopCorners) {
			a, c := points(t.Corners), points(t.StopCorners)
			a, c = extended(a, c, pad), extended(c, a, pad)
			tool = b.ruled(key, a, c)
			if len(t.Rounds) == len(a) {
				tool = b.roundEdges(key+"-round", tool, a, c, t.Rounds[0].Radius)
			}
		} else {
			continue
		}
		body = b.boolean(key+"-cut", ir.CutOp, body, tool)
	}
	for i, t := range h.op.OpenCuts {
		if !t.Valid || !slices.Contains(inner, t.Plane) || t.BasePlane != h.enc.BasePlane {
			continue
		}
		key := fmt.Sprintf("arch-%d", i)
		d := unit(V(t.Arch.Axis))
		x, y := dot(V(t.BaseStart), d), dot(V(t.OppositeBaseStart), d)
		lo, hi := min(x, y)-pad, max(x, y)+pad
		project := func(q ops.V) V { return add(V(q), mul(d, lo-dot(V(q), d))) }
		a, c, o := project(t.Arch.Start), project(t.Arch.End), project(t.Arch.Center)
		u := unit(sub(a, o))
		v := cross(d, u)
		angle := .5 * t.Arch.SweepRadians
		mid := add(o, mul(add(mul(u, math.Cos(angle)), mul(v, math.Sin(angle))), t.Arch.Radius))
		// Continue both legs past the foot so they pierce the entire wall.
		base := extended([]V{project(t.BaseStart), project(t.BaseEnd)}, []V{a, c}, 2*pad)
		var path path
		path.start(base[0])
		path.line(a)
		path.segment(ir.ArcCurve, 0, mid, c)
		path.line(base[1])
		path.line(base[0])
		tool := b.extrude(key, b.sketch(key+"-profile", &path), mul(d, hi-lo))
		body = b.boolean(key+"-cut", ir.CutOp, body, tool)
	}
	return body
}

// Some outer profiles are non-convex rings with an open bottom. Their
// projected sharp vertices may be far outside the object. Recover the
// blank from the larger arc and its two observed legs, and use the same
// aperture through the host and rim. The reflected case has its own axis.
func (b *builder) archSurround(key string, h hull, t ops.Trim, pad float64) (ID, bool) {
	o := t.OuterProfile
	var inner *ops.OpenCut
	for i, q := range h.op.OpenCuts {
		if q.Valid && q.OppositePlane == t.Plane && slices.Contains(h.enc.InnerWalls, q.Plane) {
			inner = &h.op.OpenCuts[i]
			break
		}
	}
	if inner == nil || len(o.Corners) < 5 {
		return "", false
	}
	n := unit(V(o.PlaneNormal))
	at := func(v ops.V) V { return add(V(v), mul(n, o.PlaneOffset-dot(n, V(v)))) }
	for _, r := range o.Rounds {
		if r.Radius < inner.Arch.Radius+t.Offset || math.Abs(r.SweepRadians) < math.Pi*.7 {
			continue
		}
		i := r.CornerIndex
		m := len(o.Corners)
		if i < 0 || i >= m {
			continue
		}
		x, y := at(o.Corners[(i+m-1)%m]), at(o.Corners[(i+1)%m])
		a, c := at(r.Start), at(r.End)
		mid := add(V(r.Center), mul(unit(sub(V(r.Start), V(r.Center))), r.Radius*math.Cos(.5*r.SweepRadians)))
		mid = at(ops.V(add(mid, mul(cross(unit(V(r.Axis)), unit(sub(V(r.Start), V(r.Center)))), r.Radius*math.Sin(.5*r.SweepRadians)))))
		if max(norm(sub(x, a)), norm(sub(y, c))) > b.scale || dot(sub(mid, a), sub(a, x)) < 0 {
			continue
		}
		base := extended([]V{x, y}, []V{a, c}, pad)
		var s path
		s.start(base[0])
		s.line(a)
		s.segment(ir.ArcCurve, 0, mid, c)
		s.line(base[1])
		s.line(base[0])
		ext := V(t.Extrusion)
		return b.extrude(key, b.sketch(key+"-outline", &s), add(ext, mul(unit(ext), pad))), true
	}
	return "", false
}

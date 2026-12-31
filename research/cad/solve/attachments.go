package solve

import (
	ops "deshimator/research/cad/operations"
	ir "deshimator/research/cadir"
	"fmt"
	"math"
	"slices"
)

type axialFrame struct{ origin, d, r V }

func axial(o, d ops.V) axialFrame {
	axis := unit(V(d))
	r, _ := basis(axis)
	return axialFrame{V(o), axis, r}
}
func (m axialFrame) at(z, r float64) V    { return add(m.origin, add(mul(m.d, z), mul(m.r, r))) }
func (m axialFrame) point(p [2]float64) V { return m.at(p[0], p[1]) }
func (b *builder) spindle(key string, body ID, m axialFrame, path *path, lo, hi, r float64) ID {
	feature := b.revolve(key, b.sketch(key+"-meridian", path), m.origin, m.d)
	body = b.boolean(key+"-join", ir.UnionOp, body, feature)
	if r > 0 {
		bore := b.cylinder(key+"-bore", m.at(lo, 0), mul(m.d, hi-lo+b.scale*.002), r)
		body = b.boolean(key+"-drill", ir.CutOp, body, bore)
	}
	return body
}
func (b *builder) attachments(h hull, body ID, cap int, core ops.Cavity) ID {
	for i, q := range h.op.Revolved {
		if !q.Valid || len(q.Profile) < 3 || !slices.Contains(q.AttachmentRegions, core.StepPlane) {
			continue
		}
		m := axial(q.Origin, q.Axis)
		var s path
		x := m.point(q.Profile[0])
		s.start(x)
		for _, a := range q.Profile[1:] {
			s.line(m.point(a))
		}
		s.line(x)
		body = b.spindle(fmt.Sprintf("boss-%d", i), body, m, &s, 0, 0, 0)
	}
	for i, q := range h.op.AxialStacks {
		if !q.Valid || len(q.Segments) == 0 || q.AttachmentPlane == nil || *q.AttachmentPlane != cap {
			continue
		}
		m := axial(q.Origin, q.Axis)
		var s path
		s.start(m.at(q.Base, 0))
		s.line(m.point(q.Segments[0].Start))
		for _, a := range q.Segments {
			if a.Kind == "arc" {
				s.segment(ir.ArcCurve, 0, m.point(a.Mid), m.point(a.End))
			} else {
				s.line(m.point(a.End))
			}
		}
		s.line(m.at(q.Top, 0))
		s.line(m.at(q.Base, 0))
		body = b.spindle(fmt.Sprintf("stack-%d", i), body, m, &s, q.BoreMin, q.BoreMax, q.BoreRadius)
	}
	for i, q := range h.op.Sockets {
		// A partial circular lip on a revolved stack is the same bore.
		// Do not generate a second sleeve over that independently fitted rim.
		if slices.ContainsFunc(h.op.AxialStacks, func(s ops.AxialStack) bool {
			return s.Valid && s.BoreRegion == q.BoreRegion && s.AttachmentPlane != nil && *s.AttachmentPlane == cap
		}) {
			continue
		}
		if !q.Valid || q.LipRadius <= 0 || q.OuterBase >= q.LipStart {
			continue
		}
		m := axial(q.Origin, q.Axis)
		var s path
		s.start(m.at(q.OuterBase, 0))
		s.line(m.at(q.OuterBase, q.OuterRadius))
		s.line(m.at(q.LipStart, q.OuterRadius))
		step := q.LipRadius / math.Sqrt2
		s.segment(ir.ArcCurve, 0, m.at(q.LipStart+step, q.LipTopRadius+step), m.at(q.BoreMax, q.LipTopRadius))
		s.line(m.at(q.BoreMax, 0))
		s.line(m.at(q.OuterBase, 0))
		body = b.spindle(fmt.Sprintf("socket-%d", i), body, m, &s, q.BoreMin, q.BoreMax, q.BoreRadius)
	}
	return body
}
func (b *builder) ports(h hull, body ID) ID {
	for _, r := range b.report.Regions {
		m := r.Model
		if r.Feature != "bore" || m == nil || m.Radius <= 0 || m.Span <= 0 {
			continue
		}
		key := fmt.Sprintf("port-%d", r.ID)
		var from, to V
		if slices.ContainsFunc(h.Inside, func(j int) bool { return slices.Contains(r.Neighbors, j) }) {
			// Confine the cutter to the observed wall. If the inferred tool
			// could reach the opposite liner it is not an isolated opening.
			o, d := V(m.Origin), unit(V(m.Axis))
			reach := m.Span*.5 + 1.25*m.Radius
			if reach >= math.Abs(h.local(o)[1]) {
				continue
			}
			from, to = sub(o, mul(d, reach)), add(o, mul(d, reach))
		} else if slices.Contains(r.Neighbors, h.Outer) {
			for _, i := range r.Neighbors {
				end := b.report.Regions[i]
				if end.Surface != "plane" || end.Model == nil || len(end.Neighbors) != 1 {
					continue
				}
				n := unit(V(end.Model.Axis))
				d := unit(V(m.Axis))
				if math.Abs(dot(d, n)) < .999 {
					continue
				}
				from = add(V(m.Origin), mul(d, dot(sub(V(end.Model.Origin), V(m.Origin)), n)/dot(d, n)))
				to = add(from, mul(n, m.Span+m.Radius*2))
				break
			}
		}
		if norm(sub(to, from)) > 0 {
			body = b.boolean(key+"-cut", ir.CutOp, body, b.cylinder(key, from, sub(to, from), m.Radius))
		}
	}
	return body
}
func (b *builder) raised(h hull, body ID) ID {
	for i, r := range h.op.Raised {
		if !r.Valid || r.BasePlane != h.enc.BasePlane || len(r.BaseCorners) < 3 || len(r.TopCorners) != len(r.BaseCorners) || len(r.TransitionCorners) != len(r.BaseCorners) {
			continue
		}
		key := fmt.Sprintf("raised-%d", i)
		pad := b.scale * .002
		a, c, d := points(r.BaseCorners), points(r.TransitionCorners), points(r.TopCorners)
		a = extended(a, c, pad)
		for j, f := range r.TopWalls {
			if j >= len(a) || !slices.ContainsFunc(h.enc.OuterPlaneGroups, func(g []int) bool { return slices.Contains(g, f) }) {
				continue
			}
			// The projected wall is also the host. Carry its two contacting
			// corners slightly inside the host along the adjacent generators.
			for _, p := range [][]V{a, c, d} {
				n := len(p)
				prev := (j + n - 1) % n
				p[j] = add(p[j], mul(unit(sub(p[j], p[(j+1)%n])), pad))
				p[prev] = add(p[prev], mul(unit(sub(p[prev], p[(j+n-2)%n])), pad))
			}
		}
		blank := b.loft(key, []ID{b.polygon(key+"-base", a), b.polygon(key+"-transition", c), b.polygon(key+"-rim", d)}, true, b.scale*1e-7)
		var starts, ends []V
		var radii []float64
		fit := func(x, y []V, walls []int, rounds []ops.Fillet) {
			if len(walls) != len(x) {
				return
			}
			for j, w := range walls {
				for _, f := range rounds {
					if f.Accepted && slices.Contains(f.Parents[:], w) && slices.Contains(f.Parents[:], walls[(j+1)%len(walls)]) {
						starts = append(starts, x[j])
						ends = append(ends, y[j])
						radii = append(radii, f.Radius)
						break
					}
				}
			}
		}
		fit(a, c, r.LowerWalls, r.LowerRounds)
		fit(c, d, r.TopWalls, r.TopRounds)
		blank = b.roundEdges(key+"-round", blank, starts, ends, median(radii))
		body = b.boolean(key+"-join", ir.UnionOp, body, blank)
		for _, t := range h.op.Cuts {
			if t.Accepted && t.Plane == r.TopPlane && t.StopPlane != nil && r.HoleStopPlane != nil && *r.HoleStopPlane == *t.StopPlane && len(t.Corners) > 2 && len(t.StopCorners) == len(t.Corners) {
				start, end := points(t.Corners), points(t.StopCorners)
				tool := b.ruled(key+"-pocket", extended(start, end, pad), end)
				body = b.boolean(key+"-cut", ir.CutOp, body, tool)
				break
			}
		}
	}
	return body
}

package solve

import (
	ir "deshimator/research/cadir"
	"fmt"
	"math"
	mf "meshfeatures"
	"slices"
)

// turned requires a closed, parallel-cap revolution. Eccentric through drills
// require independent agreement from the held-out primitive detector.
func (p *part) turned() (ir.Graph, bool) {
	var caps, sides, bores, outer []mf.Region
	for _, r := range p.report.Regions {
		if r.Model == nil || r.Model.MaxError > p.scale*2e-5 {
			return ir.Graph{}, false
		}
		switch r.Surface {
		case "plane":
			caps = append(caps, r)
		case "cone", "cylinder":
			sides = append(sides, r)
			if r.Feature == "bore" {
				bores = append(bores, r)
			} else {
				outer = append(outer, r)
			}
		default:
			return ir.Graph{}, false
		}
	}
	if len(outer) != 1 || len(caps) != 2 {
		return ir.Graph{}, false
	}
	m := outer[0].Model
	d, o := unit(V(m.Axis)), V(m.Origin)
	for _, r := range p.report.Regions {
		if math.Abs(dot(d, V(r.Model.Axis))) < .999999 {
			return ir.Graph{}, false
		}
	}
	for _, r := range sides {
		if len(r.Neighbors) != 2 || !slices.Contains(r.Neighbors, caps[0].ID) || !slices.Contains(r.Neighbors, caps[1].ID) {
			return ir.Graph{}, false
		}
	}
	pos := func(c mf.Region) float64 { n := V(c.Model.Axis); return dot(sub(V(c.Model.Origin), o), n) / dot(d, n) }
	l, h := pos(caps[0]), pos(caps[1])
	if l > h {
		l, h = h, l
	}
	r, s := m.Radius+l*m.Slope, m.Radius+h*m.Slope
	if min(r, s) <= 0 || h-l < p.scale*1e-5 {
		return ir.Graph{}, false
	}
	a, z := add(o, mul(d, l)), add(o, mul(d, h))
	u, _ := basis(d)
	b := newBuilder(p, "turned")
	id := b.revolve("body", b.polygon("meridian", []V{a, add(a, mul(u, r)), add(z, mul(u, s)), z}), a, d)
	pad := p.scale * .004
	var centers []V
	for i, q := range bores {
		v := V(q.Model.Origin)
		radius := q.Model.Radius
		ok := false
		for _, c := range p.probe.Regions {
			if c.Kind != "cylinder" || c.HeldOutVertexP95 > p.scale*2e-5 {
				continue
			}
			if math.Abs(dot(d, V(c.Axis))) > .999999 && math.Abs(c.RadiusAtOrigin-radius) < p.scale*2e-5 && norm(cross(sub(V(c.Origin), v), d)) < p.scale*2e-5 {
				ok = true
				break
			}
		}
		pt := add(v, mul(d, dot(sub(a, v), d)))
		if !ok || norm(sub(pt, a))+radius >= min(r, s) {
			return ir.Graph{}, false
		}
		for j, c := range centers {
			if norm(sub(pt, c)) <= radius+bores[j].Model.Radius {
				return ir.Graph{}, false
			}
		}
		centers = append(centers, pt)
		k := fmt.Sprintf("drill-%d", i)
		tool := b.cylinder(k, sub(pt, mul(d, pad)), mul(d, h-l+2*pad), radius)
		id = b.boolean("cut-"+k, ir.CutOp, id, tool)
	}
	return b.finish(id, p.scale*.00001, .04), true
}

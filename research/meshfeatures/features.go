package meshfeatures

import (
	"cmp"
	"math"
	"slices"
)

// Aggregate contacts by shared edge length, not by tessellation density.
// Direction is the sum of oriented boundary segments. A straight side
// has length-sized direction, a complete circular rim has zero direction.
type contact struct {
	id                        int
	length, turn, axial       float64
	direction, normal, center Vec
}
type border struct {
	length   float64
	contacts []contact
}

func (m *mesh) borders() []border {
	borders := make([]border, len(m.Regions))
	lookup := map[[2]int]int{}
	for i, f := range m.f {
		a := m.FaceRegion[i]
		if a < 0 {
			continue
		}
		b := &borders[a]
		for k, j := range f.adj {
			if j >= 0 && m.FaceRegion[j] == a {
				continue
			}
			u, v := m.edge(i, k)
			d := v.sub(u)
			l := d.length()
			b.length += l
			if j < 0 {
				continue
			}
			other := m.FaceRegion[j]
			key := [2]int{a, other}
			index, ok := lookup[key]
			if !ok {
				index = len(b.contacts)
				lookup[key] = index
				b.contacts = append(b.contacts, contact{id: other})
			}
			c := &b.contacts[index]
			n := m.f[j].normal
			c.length += l
			c.normal = c.normal.add(n.mul(l))
			c.center = c.center.add(u.add(v).mul(.5 * l))
			c.direction = c.direction.add(d)
			c.turn += l * angle(f.normal.dot(n))
			if model := m.Regions[a].Model; model != nil {
				c.axial += math.Abs(d.dot(model.Axis))
			}
		}
	}
	for i, b := range borders {
		for k := range b.contacts {
			c := &b.contacts[k]
			c.normal = c.normal.mul(1 / c.length)
			c.center = c.center.mul(1 / c.length)
			c.turn /= c.length
			c.axial /= c.length
		}
		slices.SortFunc(b.contacts, func(a, b contact) int {
			if a.length == b.length {
				return cmp.Compare(a.id, b.id)
			}
			return cmp.Compare(b.length, a.length)
		})
		for _, c := range b.contacts {
			m.Regions[i].Neighbors = append(m.Regions[i].Neighbors, c.id)
		}
	}
	return borders
}

// A flat bevel lies between (and cuts across) its supports. The long
// boundaries must oppose one another and both face normals must turn
// toward the bevel. An ordinary inclined wall should fail these tests.
func (m *mesh) chamfer(r *Region, a, b contact) bool {
	if a.turn < 15 || a.turn > 76 || b.turn < 15 || b.turn > 76 {
		return false
	}
	u, v := m.Regions[a.id], m.Regions[b.id]
	if min(u.Area, v.Area) < r.Area*1.1 {
		return false
	}
	switch r.Surface {
	case "plane":
		if u.Surface != "plane" || v.Surface != "plane" || a.direction.dot(b.direction) > -.96*a.length*b.length {
			return false
		}
		n := r.Model.Axis
		if a.normal.reject(n).unit().dot(b.normal.reject(n).unit()) > -.96 {
			return false
		}
		width := math.Abs(b.center.sub(a.center).dot(n.cross(a.direction.unit())))
		if width < 4*m.Options.Tolerance || width > .55*min(a.length, b.length) {
			return false
		}
		r.Width = width
	case "cone":
		if u.Surface == "cylinder" {
			u, v = v, u
		}
		if u.Surface != "plane" || v.Surface != "cylinder" || r.Model.Sweep < 300 {
			return false
		}
		z := r.Model.Axis
		if math.Abs(u.Model.Axis.dot(z)) < .995 || math.Abs(v.Model.Axis.dot(z)) < .995 || v.Model.Origin.sub(r.Model.Origin).reject(z).length() > 4*m.Options.Tolerance {
			return false
		}
		width := r.Model.Span * math.Hypot(1, r.Model.Slope)
		if width > r.Model.Radius*.6 {
			return false
		}
		r.Width = width
	default:
		return false
	}
	return true
}

func (m *mesh) blend(r *Region, a, b contact) bool {
	limit := 13.
	// Strong model or strip-pattern evidence allows slightly coarser tangent
	// sampling. Both contacts and a supported geometric fit are still required.
	if r.Prediction != nil && r.Prediction.Label == "fillet" && r.Prediction.Vote >= .65 {
		limit = 18
	} else if !m.Options.DisablePatternEvidence && r.Pattern != nil &&
		r.Pattern.OrientationCoherence >= .72 && r.Pattern.BoundaryContrast >= .45 &&
		(r.Pattern.Arrangement == "structured_strip" || r.Pattern.Arrangement == "periodic_band") {
		limit = 18
	}
	if max(a.turn, b.turn) > limit {
		return false
	}
	switch r.Surface {
	case "cylinder":
		// Both contacts must run along generators and be tangent at
		// opposite ends of the observed arc, not across its end caps.
		if max(m.Regions[a.id].Area, m.Regions[b.id].Area) < .25*r.Area {
			return false
		}
		if r.Model.Sweep > 165 || min(a.axial, b.axial) < .88 || a.direction.unit().dot(b.direction.unit()) > -.90 {
			return false
		}
		if math.Abs(angle(a.normal.unit().dot(b.normal.unit()))-r.Model.Sweep) > 20 {
			return false
		}
		r.Width = r.Model.Radius * r.Model.Sweep * deg
	case "torus":
		if max(a.axial, b.axial) > .15 || r.Model.MajorRadius < r.Model.Radius*1.2 {
			return false
		}
		width := 2 * r.Area / (a.length + b.length)
		if width > math.Pi*r.Model.Radius {
			return false
		}
		r.Width = width
	case "sphere":
		if len(r.Neighbors) < 3 || r.Area > 2*math.Pi*r.Model.Radius*r.Model.Radius {
			return false
		}
	case "freeform":
		// A high-curvature ribbon without a single analytic axis is kept
		// distinct from a verified constant-radius fillet.
		if r.LocalRadius == 0 || a.normal.unit().dot(b.normal.unit()) > .87 {
			return false
		}
		if min(a.length, b.length) < 2*r.LocalRadius {
			return false
		}
		width := 2 * r.Area / (a.length + b.length)
		if width > 9*r.LocalRadius {
			return false
		}
		r.Width = width
	default:
		return false
	}
	return true
}

func (m *mesh) describe() {
	borders := m.borders()
	m.relief(borders)
	for i, border := range borders {
		r := &m.Regions[i]
		if r.Detail {
			continue
		}
		if r.Surface == "cylinder" && r.Model.Sweep == 360 && r.Model.Inward {
			r.Feature = "bore"
			continue
		}
		type cand struct {
			feature string
			width   float64
			a, b    int
			score   float64
		}
		var best *cand
		for k, a := range border.contacts {
			if a.length < .08*border.length {
				break
			}
			for _, b := range border.contacts[k+1:] {
				if b.length < .045*border.length || b.length < .12*a.length {
					break
				}
				oldW := r.Width
				feat := ""
				if m.chamfer(r, a, b) {
					feat = "chamfer"
				} else if m.blend(r, a, b) {
					feat = "fillet"
					if r.Surface == "freeform" {
						feat = "blend"
					}
				} else {
					r.Width = oldW
					continue
				}
				w := r.Width
				r.Width = oldW
				if m.Options.DisablePatternEvidence {
					r.Feature = feat
					r.Width = w
					r.Supports = []int{a.id, b.id}
					best = nil
					break
				}
				// Rank competing support pairs by contact length and down-rank
				// narrow stitch-band neighbors in favor of primary parent surfaces.
				score := (a.length + b.length) / max(1e-9, border.length)
				if pa := m.Regions[a.id].Pattern; pa != nil {
					score *= 1 - 0.5*pa.StitchScore
				}
				if pb := m.Regions[b.id].Pattern; pb != nil {
					score *= 1 - 0.5*pb.StitchScore
				}
				if best == nil || score > best.score {
					best = &cand{feature: feat, width: w, a: a.id, b: b.id, score: score}
				}
			}
			if r.Feature != "" {
				break
			}
		}
		if r.Feature == "" && best != nil {
			r.Feature = best.feature
			r.Width = best.width
			r.Supports = []int{best.a, best.b}
		}
	}
}

// Narrow steps between similarly oriented faces indicate raised or
// recessed detail, even on a slightly curved host. Mark the walls and
// any small islands bounded predominantly by those walls, never the
// entire supporting surface.
func (m *mesh) relief(borders []border) {
	limit := m.Options.ReliefDepth
	walls := make([]bool, len(borders))
	for i, border := range borders {
		r := &m.Regions[i]
		if r.Feature != "" || 2*r.Area > limit*border.length {
			continue
		}
		for k, a := range border.contacts {
			if walls[i] || a.length < .1*border.length {
				break
			}
			if math.Abs(a.turn-90) > 18 {
				continue
			}
			for _, b := range border.contacts[k+1:] {
				if b.length < .5*a.length {
					break
				}
				if math.Abs(b.turn-90) > 18 || a.normal.dot(b.normal) < .94 {
					continue
				}
				depth := math.Abs(a.center.sub(b.center).dot(a.normal.add(b.normal).unit()))
				if depth < 2*m.Options.Tolerance || depth > limit {
					continue
				}
				expected := (a.length + b.length) * .5 * depth
				if expected < .30*r.Area || expected > 1.8*r.Area {
					continue
				}
				walls[i] = true
				r.Detail = true
				r.Width = depth
				break
			}
		}
	}
	for i, border := range borders {
		r := &m.Regions[i]
		if r.Detail || r.Area > limit*limit*150 || r.Feature != "" {
			continue
		}
		covered := 0.
		for _, c := range border.contacts {
			if walls[c.id] {
				covered += c.length
			}
		}
		if covered > .4*border.length {
			r.Detail = true
		}
	}
}

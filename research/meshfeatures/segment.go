package meshfeatures

import (
	"cmp"
	"math"
	"slices"
)

func (m *mesh) segment() {
	// First consider whole connected smooth patches. In particular, testing
	// this *before* growing planes keeps a faceted cylinder in one piece.
	m.components(func(ids []int) {
		p := m.patch(ids)
		if kind, model := p.fit(); model != nil && (m.Options.DisablePatternEvidence || kind != "torus" || !m.hasStrongInternalSeam(ids)) {
			m.assign(ids, kind, model)
		} else if len(ids) >= 3 {
			m.trimmedCylinder(p)
			m.planes(ids)
			m.densePlanes(ids)
		}
	})
	if !m.Options.DisablePatternEvidence {
		m.recoverStripSurfaces()
	}
	m.components(func(ids []int) {
		if kind, model := m.patch(ids).fit(); model != nil && (m.Options.DisablePatternEvidence || kind != "torus" || !m.hasStrongInternalSeam(ids)) {
			m.assign(ids, kind, model)
		} else if len(ids) >= 16 {
			m.rounds(ids)
			if !m.Options.DisablePatternEvidence {
				m.patternRounds(ids)
			}
		}
	})
	m.components(func(ids []int) {
		if kind, model := m.patch(ids).fit(); model != nil {
			m.assign(ids, kind, model)
		}
	})
	m.splitBlends()
	if !m.Options.DisablePatternEvidence {
		m.splitMixedFreeform()
	}
	m.consolidate()
}

func (m *mesh) components(visit func([]int)) {
	seen := make([]bool, len(m.f))
	var buf []int
	for i := range m.f {
		if seen[i] || m.FaceRegion[i] != unassigned {
			continue
		}
		buf = m.flood(buf, i, nil)
		for _, j := range buf {
			seen[j] = true
		}
		visit(buf)
	}
}

func (m *mesh) planes(ids []int) {
	// Grow from the best-conditioned faces first. A fixed hypothesis tests
	// every vertex, preventing gradual normal drift over curved surfaces.
	slices.SortStableFunc(ids, func(i, j int) int { return cmp.Compare(m.f[j].area, m.f[i].area) })
	var buf []int
	floor := m.size * m.size * 2e-5
	for _, seed := range ids {
		f := m.f[seed]
		if f.area < floor*.35 {
			break
		}
		if m.FaceRegion[seed] != unassigned {
			continue
		}
		test := &Model{Origin: m.p[f.v[0]], Axis: f.normal}
		for pass := range 2 {
			buf = m.flood(buf, seed, func(i int) bool {
				t := m.f[i]
				if t.normal.dot(test.Axis) < .9994 {
					return false
				}
				for _, v := range t.v {
					if math.Abs(m.p[v].sub(test.Origin).dot(test.Axis)) > m.Options.Tolerance {
						return false
					}
				}
				return true
			})
			if len(buf) < 2 {
				break
			}
			p := m.patch(buf)
			test = p.plane()
			if pass == 0 || !p.verify(test) {
				continue
			}
			// Suppress individual strips on a smoothly tessellated surface.
			// A tangent support must have appreciable area and width.
			if p.area < 3*floor || p.area < .012*p.scale*p.scale || test.NormalRMS > .45 {
				break
			}
			if f.area < 5*floor && p.area < 80*floor && (test.NormalRMS > .035 || p.area < 15*floor) {
				break
			}
			if m.isFacet(buf) {
				break
			}
			m.assign(buf, "plane", test)
		}
	}
}

// Uniformly subdivided flats may have no large seed triangle. Give
// each unassigned triangle one trial in a much tighter normal cluster.
func (m *mesh) densePlanes(ids []int) {
	if len(ids) < 12 {
		return
	}
	seen := make(map[int]bool)
	var group []int
	for _, i := range ids {
		if seen[i] || m.FaceRegion[i] != unassigned {
			continue
		}
		n := m.f[i].normal
		group = m.flood(group, i, func(j int) bool {
			return !seen[j] && n.dot(m.f[j].normal) > .999998
		})
		for _, j := range group {
			seen[j] = true
		}
		if len(group) < 12 {
			continue
		}
		p := m.patch(group)
		if p.area < .025*p.scale*p.scale || p.area < 1e-5*m.size*m.size {
			continue
		}
		model := p.plane()
		if p.verify(model) {
			m.assign(group, "plane", model)
		}
	}
}

// Two long, parallel contacts with a continuous change of normal
// indicate one facet of a curved wall, even if it is perfectly flat.
func (m *mesh) isFacet(ids []int) bool {
	if len(ids) > 8 {
		return false
	}
	var edges []Vec
	for _, i := range ids {
		f := m.f[i]
		for k, j := range f.adj {
			if j < 0 || m.f[j].area < .12*f.area || slices.Contains(ids, j) || f.normal.dot(m.f[j].normal) <= m.sharpCos {
				continue
			}
			a, b := m.edge(i, k)
			d := b.sub(a).unit()
			for _, e := range edges {
				if e.dot(d) < -.98 {
					return true
				}
			}
			edges = append(edges, d)
		}
	}
	return false
}

// Where a cylindrical or conical wall blends into another surface,
// large facets are often on the straight generators. Try several area
// cuts as seeds, then recover the entire connected support geometrically.
func (m *mesh) rounds(ids []int) {
	areas := make([]float64, len(ids))
	for k, i := range ids {
		areas[k] = m.f[i].area
	}
	slices.Sort(areas)
	tried := make(map[int]int)
	var part, whole []int
	// A large gap in the area distribution often separates a wall
	// from the short chords around a rolled lip.
	var cuts []float64
	for i := len(areas) / 2; i < len(areas)-8; i++ {
		if areas[i] > 1.5*areas[i-1] {
			cuts = append(cuts, math.Sqrt(areas[i]*areas[i-1]))
		}
	}
	for _, fraction := range []float64{.98, .95, .85, .65, .45} {
		cuts = append(cuts, areas[int(float64(len(ids)-1)*fraction)]*.97)
	}
	for pass, cutoff := range cuts {
		for _, i := range ids {
			if m.FaceRegion[i] != unassigned || m.f[i].area < cutoff || tried[i] == pass+1 {
				continue
			}
			part = m.flood(part, i, func(j int) bool { return m.f[j].area >= cutoff })
			for _, j := range part {
				tried[j] = pass + 1
			}
			if len(part) < 8 || len(part) == len(ids) {
				continue
			}
			kind, model := m.patch(part).fit()
			if kind != "cylinder" && kind != "cone" && kind != "sphere" {
				continue
			}
			for _, trial := range []float64{.45, 1} {
				whole = m.flood(whole, i, func(j int) bool {
					f := m.f[j]
					var mid Vec
					for _, v := range f.v {
						q := m.p[v]
						d, _ := model.residual(q)
						if math.Abs(d) > m.Options.Tolerance*trial {
							return false
						}
						mid = mid.add(q)
					}
					_, n := model.residual(mid.mul(1. / 3))
					if trial < 1 && math.Abs(math.Abs(f.normal.dot(model.Axis))-math.Abs(n.dot(model.Axis))) > .025 {
						return false
					}
					return math.Abs(f.normal.dot(n)) > .98
				})
				if len(whole) < len(part) {
					continue
				}
				if name, fit := m.patch(whole).fit(); fit != nil && name == kind {
					m.assign(whole, kind, fit)
					break
				}
			}
		}
	}
}

// Normal variation integrated along an interior edge is its signed
// dihedral times length, split equally between the incident triangles.
// Smooth the area density over the dual graph, excluding sharp edges and
// previously fitted regions. This keeps creases out of the blend estimate.
func (m *mesh) curvature() []float64 {
	k := make([]float64, len(m.f))
	tmp := make([]float64, len(k))
	for i, f := range m.f {
		if m.FaceRegion[i] != unassigned {
			continue
		}
		for side, j := range f.adj {
			if j <= i || m.FaceRegion[j] != unassigned {
				continue
			}
			g := m.f[j]
			d := f.normal.dot(g.normal)
			if d <= m.sharpCos {
				continue
			}
			a, b := m.edge(i, side)
			e := b.sub(a)
			turn := .5 * e.length() * math.Copysign(angle(d)*deg, e.dot(f.normal.cross(g.normal)))
			k[i] += turn / f.area
			k[j] += turn / g.area
		}
	}
	for range 5 {
		for i, f := range m.f {
			if m.FaceRegion[i] != unassigned {
				continue
			}
			sum, w := k[i]*f.area, f.area
			for _, j := range f.adj {
				if j < 0 || m.FaceRegion[j] != unassigned || f.normal.dot(m.f[j].normal) <= m.sharpCos {
					continue
				}
				sum += k[j] * m.f[j].area
				w += m.f[j].area
			}
			tmp[i] = sum / w
		}
		k, tmp = tmp, k
	}
	return k
}

func (m *mesh) splitBlends() {
	k := m.curvature()
	limit := 80 / m.size
	tried := make([]bool, len(k))
	var ids []int
	for i := range m.f {
		if tried[i] || m.FaceRegion[i] != unassigned || math.Abs(k[i]) < limit {
			continue
		}
		sign := math.Copysign(1, k[i])
		ids = m.flood(ids, i, func(j int) bool { return sign*k[j] >= limit*.65 })
		// Every seed of this sign reaches the same component, even when
		// its area is too small to retain. Visit that component only once.
		for _, j := range ids {
			tried[j] = true
		}
		if len(ids) < 10 {
			continue
		}
		p := m.patch(ids)
		if p.area < m.size*m.size*1e-5 {
			continue
		}
		if kind, model := p.fit(); model != nil {
			m.assign(ids, kind, model)
		} else {
			m.assign(ids, "freeform", nil)
			var integral float64
			for _, j := range ids {
				integral += m.f[j].area * k[j]
			}
			m.Regions[len(m.Regions)-1].LocalRadius = p.area / math.Abs(integral)
		}
	}
	m.components(func(ids []int) {
		if kind, model := m.patch(ids).fit(); model != nil {
			m.assign(ids, kind, model)
			return
		}
		kind := "freeform"
		if len(ids) < 3 {
			kind = "unresolved"
		}
		m.assign(ids, kind, nil)
	})
}

// Discard small outlier triangles from an otherwise cylindrical patch.
// Refit each connected piece from scratch and enforce the original
// maximum distance bound on every retained vertex.
func (m *mesh) trimmedCylinder(p patch) {
	if len(p.ids) < 20 {
		return
	}
	axes, v := p.axes()
	if v[0] > .005 || v[1] < .003 || math.Abs(p.normal.dot(axes[0])) > .04 {
		return
	}
	seed := p.revolved(axes[0], false)
	if seed == nil {
		return
	}
	inlier := func(i int) bool {
		for _, v := range m.f[i].v {
			d, _ := seed.residual(m.p[v])
			if math.Abs(d) > m.Options.Tolerance {
				return false
			}
		}
		return true
	}
	largest := -1
	area := 0.
	for _, i := range p.ids {
		if inlier(i) {
			area += m.f[i].area
			if largest < 0 || m.f[i].area > m.f[largest].area {
				largest = i
			}
		}
	}
	if area < .9*p.area || largest < 0 {
		return
	}
	ids := m.flood(nil, largest, inlier)
	if len(ids) < len(p.ids) && len(ids) >= 8 {
		if kind, model := m.patch(ids).fit(); kind == "cylinder" {
			m.assign(ids, kind, model)
		}
	}
}

// Neighboring seeds may discover two parts of the same primitive.
// Only combine patches whose union passes a fresh fit, including the
// angular and maximum-residual checks. No disconnected merging.
func (m *mesh) consolidate() {
	sets := make([][]int, len(m.Regions))
	for i, id := range m.FaceRegion {
		if id >= 0 {
			sets[id] = append(sets[id], i)
		}
	}
	for id, r := range m.Regions {
		if len(sets[id]) == 0 || r.Model == nil {
			continue
		}
		seen := map[int]bool{id: true}
		for k := 0; k < len(sets[id]); k++ {
			i := sets[id][k]
			for _, j := range m.f[i].adj {
				if j < 0 || m.f[i].normal.dot(m.f[j].normal) < m.sharpCos {
					continue
				}
				other := m.FaceRegion[j]
				if seen[other] {
					continue
				}
				seen[other] = true
				s := m.Regions[other]
				if s.Surface != r.Surface || math.Abs(r.Model.Axis.dot(s.Model.Axis)) < .999 {
					continue
				}
				if math.Abs(r.Model.Radius-s.Model.Radius) > max(5*m.Options.Tolerance, .05*r.Model.Radius) {
					continue
				}
				joined := append(sets[id], sets[other]...)
				kind, model := m.patch(joined).fit()
				if kind != r.Surface {
					continue
				}
				for _, f := range sets[other] {
					m.FaceRegion[f] = id
				}
				r.Model = model
				m.Regions[id] = r
				sets[id] = joined
				sets[other] = nil
			}
		}
	}
	old := m.Regions
	m.Regions = nil
	for i, ids := range sets {
		if len(ids) == 0 {
			continue
		}
		m.assign(ids, old[i].Surface, old[i].Model)
		m.Regions[len(m.Regions)-1].LocalRadius = old[i].LocalRadius
	}
}

package meshfeatures

import "math"

// Curvature gives signed principal curvatures in inverse input units.
// With outward winding convex bending is positive. Unresolved entries
// are not estimates of zero curvature.
type Curvature struct {
	Shape string  `json:"shape"`
	Min   float32 `json:"min"`
	Max   float32 `json:"max"`
}

// Corner is a discrete vertex singularity, independent of a world up
// direction. Vertex references the first matching input position.
type Corner struct {
	Vertex  int     `json:"vertex"`
	Kind    string  `json:"kind"`
	Deficit float64 `json:"deficitDegrees"`
}

func (m *mesh) curvatureMap() {
	m.Curvature = make([]Curvature, len(m.f))
	for i, region := range m.FaceRegion {
		if region < 0 || m.Regions[region].Surface == "unresolved" {
			m.Curvature[i].Shape = "unresolved"
			continue
		}
		model := m.Regions[region].Model
		var a, b float64
		if model == nil {
			var ok bool
			a, b, ok = m.localBending(i)
			if !ok {
				m.Curvature[i].Shape = "unresolved"
				continue
			}
		} else if model.Radius > 0 {
			q := m.mid(i).sub(model.Origin)
			switch {
			case model.Axis == (Vec{}):
				a, b = 1/model.Radius, 1/model.Radius
			case model.MajorRadius > 0:
				d := q.reject(model.Axis)
				n := q.sub(d.unit().mul(model.MajorRadius)).unit()
				a = 1 / model.Radius
				b = n.dot(d.unit()) / d.length()
			default:
				a = 1 / ((model.Radius + model.Slope*q.dot(model.Axis)) * math.Hypot(1, model.Slope))
			}
			if model.Inward {
				a, b = -a, -b
			}
		}
		m.Curvature[i] = shape(a, b, .15/m.size)
	}
	m.corners()
}
func shape(a, b, noise float64) Curvature {
	if a > b {
		a, b = b, a
	}
	peak := max(math.Abs(a), math.Abs(b))
	threshold := max(noise, peak*.10)
	c := Curvature{Min: float32(a), Max: float32(b)}
	switch {
	case !finite(peak) || peak > math.MaxFloat32:
		return Curvature{Shape: "unresolved"}
	case peak <= noise:
		c.Shape = "flat"
	case a < -threshold && b > threshold:
		c.Shape = "saddle"
	case a > threshold:
		c.Shape = "convex_cap"
	case b < -threshold:
		c.Shape = "concave_bowl"
	case b > threshold:
		c.Shape = "ridge"
	default:
		c.Shape = "trough"
	}
	return c
}

func (m *mesh) mid(i int) Vec {
	v := m.f[i].v
	return m.p[v[0]].add(m.p[v[1]]).add(m.p[v[2]]).mul(1. / 3)
}

// Fit the symmetric derivative of the normal in a tangent frame. A
// three-ring patch is bounded by both creases and region boundaries.
// The intercept is removed by centering on weighted local means.
func (m *mesh) localBending(i int) (float64, float64, bool) {
	var ids [22]int // 1 + 3 + 6 + 12
	ids[0] = i
	m.pass++
	m.stamp[i] = m.pass
	head, end := 0, 1
	for range 3 {
		stop := end
		for ; head < stop; head++ {
			f := &m.f[ids[head]]
			for _, j := range f.adj {
				if j < 0 || m.stamp[j] == m.pass || m.FaceRegion[i] != m.FaceRegion[j] || m.f[i].normal.dot(m.f[j].normal) < .7 || f.normal.dot(m.f[j].normal) <= m.sharpCos {
					continue
				}
				ids[end] = j
				end++
				m.stamp[j] = m.pass
			}
		}
	}
	if end < 5 {
		return 0, 0, false
	}
	u, v := m.f[i].normal.basis()
	var center, normal Vec
	var total float64
	for _, j := range ids[:end] {
		f := &m.f[j]
		w := math.Sqrt(f.area)
		center = center.add(m.mid(j).mul(w))
		normal = normal.add(f.normal.mul(w))
		total += w
	}
	center = center.mul(1 / total)
	normal = normal.mul(1 / total)
	var sys leastSquares
	for _, j := range ids[:end] {
		f := &m.f[j]
		w := math.Sqrt(f.area) / total
		q, n := m.mid(j).sub(center), f.normal.sub(normal)
		x, y := q.dot(u), q.dot(v)
		sys.add([]float64{x, y, 0}, n.dot(u), w)
		sys.add([]float64{0, x, y}, n.dot(v), w)
	}
	coef, ok := sys.solve(3)
	h := (coef[0] + coef[2]) * .5
	d := math.Hypot(.5*(coef[0]-coef[2]), coef[1])
	return h - d, h + d, ok
}

// Angle deficit distinguishes sharp apex/pit vertices from a cylindrical
// fold. The signed edge turns distinguish convex from concave. Exposed
// and nonmanifold fans have no reliable full angle and are excluded.
func (m *mesh) corners() {
	type fan struct {
		sum, turn, total float64
		open             bool
		start, count     int
	}
	fans := make([]fan, len(m.p))
	for i, f := range m.f {
		if f.area == 0 {
			continue
		}
		for k, a := range f.v {
			b, c := f.v[(k+1)%3], f.v[(k+2)%3]
			d := m.p[b].sub(m.p[a])
			fans[a].start = i
			fans[a].count++
			fans[a].sum += angle(d.unit().dot(m.p[c].sub(m.p[a]).unit()))
			j := f.adj[k]
			if j < 0 {
				fans[a].open = true
				fans[b].open = true
				continue
			}
			if j < i {
				continue
			}
			g := m.f[j]
			turn := math.Copysign(angle(f.normal.dot(g.normal)), d.dot(f.normal.cross(g.normal)))
			for _, v := range [2]int{a, b} {
				fans[v].turn += turn
				fans[v].total += math.Abs(turn)
			}
		}
	}
	for i, f := range fans {
		if f.open || f.total == 0 {
			continue
		}
		d := 360 - f.sum
		c := Corner{Vertex: m.original[i], Deficit: d}
		switch {
		case d < -12:
			c.Kind = "saddle"
		case d > 12 && f.turn > .7*f.total:
			c.Kind = "convex_apex"
		case d > 12 && f.turn < -.7*f.total:
			c.Kind = "concave_pit"
		default:
			continue
		}
		// Two otherwise closed shells may touch at one vertex. Check
		// for a single connected fan before interpreting the deficit.
		count := 0
		for face := f.start; ; {
			v := m.f[face].v
			k := 0
			for v[k] != i {
				k++
			}
			face = m.f[face].adj[k]
			count++
			if face == f.start || face < 0 || count > f.count {
				break
			}
		}
		if count == f.count {
			m.Corners = append(m.Corners, c)
		}
	}
}

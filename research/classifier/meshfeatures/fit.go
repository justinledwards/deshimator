package meshfeatures

import (
	"cmp"
	"math"
	"slices"
)

// patch holds area-weighted first moments. Centering at a nearby vertex
// protects the fits on parts far away from world zero.
type patch struct {
	*mesh
	ids            []int
	center, normal Vec
	area, scale    float64
}

func (m *mesh) patch(ids []int) patch {
	p := patch{mesh: m, ids: ids}
	anchor := m.p[m.f[ids[0]].v[0]]
	var r2 float64
	for _, i := range ids {
		f := &m.f[i]
		p.area += f.area
		p.normal = p.normal.add(f.normal.mul(f.area))
		for _, v := range f.v {
			q := m.p[v].sub(anchor)
			r2 = max(r2, q.dot(q))
			p.center = p.center.add(q.mul(f.area / 3))
		}
	}
	p.scale = math.Sqrt(r2)
	p.normal = p.normal.mul(1 / p.area)
	p.center = anchor.add(p.center.mul(1 / p.area))
	return p
}
func (p patch) samples(fn func(Vec, float64)) {
	for _, i := range p.ids {
		f := &p.f[i]
		w := f.area / (3 * p.area)
		for _, v := range f.v {
			fn(p.p[v].sub(p.center).mul(1/p.scale), w)
		}
	}
}
func (p patch) axes() (matrix, Vec) {
	var normals matrix
	for _, i := range p.ids {
		f := &p.f[i]
		normals.outer(f.normal.sub(p.normal), f.area/p.area)
	}
	return normals.eigen()
}

func (p patch) plane() *Model {
	var scatter matrix
	p.samples(func(q Vec, w float64) { scatter.outer(q, w) })
	axes, _ := scatter.eigen()
	axis := axes[0]
	if axis.dot(p.normal) < 0 {
		axis = axis.mul(-1)
	}
	return &Model{Origin: p.center, Axis: axis}
}

func (p patch) sphere() *Model {
	var fit leastSquares
	p.samples(func(q Vec, w float64) { fit.add([]float64{2 * q[0], 2 * q[1], 2 * q[2], 1}, q.dot(q), w) })
	x, ok := fit.solve(4)
	if !ok {
		return nil
	}
	c := Vec(x[:3])
	r2 := x[3] + c.dot(c)
	if r2 <= 0 {
		return nil
	}
	return &Model{Origin: p.center.add(c.mul(p.scale)), Radius: math.Sqrt(r2) * p.scale}
}

// The axis minimizes the variance of n·axis. A cone has constant,
// non-zero n·axis. The axial slope is only initialized from normals,
// since facet normals may be biased by angular discretization.
func (p patch) revolved(axis Vec, cone bool) *Model {
	u, v := axis.basis()
	var fit leastSquares
	h := p.normal.dot(axis)
	if math.Abs(h) > .99 {
		return nil
	}
	slope := 0.
	if cone {
		slope = -h / math.Sqrt(1-h*h)
	}
	// For cones subtract the quadratic term in z. The remaining linear
	// term also estimates radius times slope for the two possible senses.
	p.samples(func(q Vec, w float64) {
		a, b, z := q.dot(u), q.dot(v), q.dot(axis)
		row := [4]float64{2 * a, 2 * b, 1, 2 * z}
		cols := 3
		if cone {
			cols = 4
		}
		fit.add(row[:cols], a*a+b*b-slope*slope*z*z, w)
	})
	cols := 3
	if cone {
		cols = 4
	}
	x, ok := fit.solve(cols)
	if !ok {
		return nil
	}
	c := u.mul(x[0]).add(v.mul(x[1]))
	r2 := x[2] + c.dot(c)
	if r2 <= 0 {
		return nil
	}
	radius := math.Sqrt(r2)
	if cone {
		slope = x[3] / radius
	}
	// Refine the line, radius and optional slope using geometric radial
	// distance. Two translations and two rotations remove the line gauge.
	for range 6 {
		var system leastSquares
		p.samples(func(q Vec, w float64) {
			b := q.sub(c)
			z := b.dot(axis)
			d := b.reject(axis)
			l := d.length()
			if l < 1e-10 {
				return
			}
			a, beta := d.dot(u)/l, d.dot(v)/l
			lever := z + slope*l
			row := [6]float64{a, beta, 1, a * lever, beta * lever, z}
			system.add(row[:cols+2], l-radius-slope*z, w)
		})
		dx, ok := system.solve(cols + 2)
		if !ok {
			break
		}
		if math.Abs(dx[3])+math.Abs(dx[4]) > .5 {
			return nil
		}
		c = c.add(u.mul(dx[0])).add(v.mul(dx[1]))
		axis = axis.add(u.mul(dx[3])).add(v.mul(dx[4])).unit()
		radius += dx[2]
		slope += dx[5]
		u, v = axis.basis()
		if math.Abs(dx[0])+math.Abs(dx[1])+math.Abs(dx[2])+math.Abs(dx[3])+math.Abs(dx[4])+math.Abs(dx[5]) < 1e-9 {
			break
		}
	}
	if radius <= 0 || radius > 10 || math.Abs(slope) > 6 {
		return nil
	}
	lo, hi := math.Inf(1), math.Inf(-1)
	p.samples(func(q Vec, w float64) { z := q.sub(c).dot(axis); lo = min(lo, z); hi = max(hi, z) })
	mid := (lo + hi) / 2
	return &Model{Origin: p.center.add(c.add(axis.mul(mid)).mul(p.scale)), Axis: axis, Radius: (radius + slope*mid) * p.scale, Slope: slope, Span: (hi - lo) * p.scale}
}

// Fit a circle in (distance to axis, axial coordinate) space. Axis may
// come from a neighboring coaxial surface, even for a trimmed torus.
func (p patch) torus(origin, axis Vec) *Model {
	c := origin.sub(p.center).reject(axis).mul(1 / p.scale)
	var fit leastSquares
	p.samples(func(q Vec, w float64) {
		t := q.sub(c)
		z := t.dot(axis)
		r := t.reject(axis).length()
		fit.add([]float64{2 * r, 2 * z, 1}, r*r+z*z, w)
	})
	x, ok := fit.solve(3)
	if !ok {
		return nil
	}
	r2 := x[2] + x[0]*x[0] + x[1]*x[1]
	if r2 <= 0 || x[0] <= math.Sqrt(r2) {
		return nil
	}
	return &Model{Origin: p.center.add(c.add(axis.mul(x[1])).mul(p.scale)), Axis: axis, Radius: math.Sqrt(r2) * p.scale, MajorRadius: x[0] * p.scale}
}

// residual returns the signed orthogonal distance and analytic outward
// normal. Plane, sphere, torus, cone and cylinder share one scoring path.
func (m *Model) residual(x Vec) (float64, Vec) {
	q := x.sub(m.Origin)
	if m.Radius == 0 {
		return q.dot(m.Axis), m.Axis
	}
	if m.Axis == (Vec{}) {
		return q.length() - m.Radius, q.unit()
	}
	d := q.reject(m.Axis)
	if m.MajorRadius > 0 {
		b := q.sub(d.unit().mul(m.MajorRadius))
		return b.length() - m.Radius, b.unit()
	}
	return (d.length() - m.Radius - m.Slope*q.dot(m.Axis)) / math.Sqrt(1+m.Slope*m.Slope), d.unit().sub(m.Axis.mul(m.Slope)).unit()
}

func (p patch) verify(model *Model) bool {
	if model == nil || !finite(model.Radius) || model.Radius < 0 || model.Radius > p.size*10 {
		return false
	}
	var err2, worst, n2, sign float64
	for _, i := range p.ids {
		f := &p.f[i]
		var mid Vec
		for _, v := range f.v {
			q := p.p[v]
			d, _ := model.residual(q)
			worst = max(worst, math.Abs(d))
			if worst > p.Options.Tolerance {
				return false
			}
			err2 += f.area * d * d / 3
			mid = mid.add(q)
		}
		_, n := model.residual(mid.mul(1. / 3))
		dot := n.dot(f.normal)
		sign += f.area * dot
		n2 += f.area * math.Pow(angle(math.Abs(dot)), 2)
	}
	model.Inward = sign < 0
	model.RMS = math.Sqrt(err2 / p.area)
	model.MaxError = worst
	model.NormalRMS = math.Sqrt(n2 / p.area)
	if !finite(model.RMS) || !finite(model.NormalRMS) || math.Abs(sign) < .965*p.area {
		return false
	}
	if model.Radius == 0 {
		return sign > 0 && model.NormalRMS < 2
	}
	if model.NormalRMS > 10 || model.Radius < 2*p.Options.Tolerance {
		return false
	}
	if model.Axis == (Vec{}) && p.area < .1*model.Radius*model.Radius {
		return false
	}
	if model.Slope != 0 && model.Span*math.Abs(model.Slope) < 3*p.Options.Tolerance {
		return false
	}
	if model.Axis != (Vec{}) {
		model.Sweep = p.sweep(model)
		if model.Sweep < 18 {
			return false
		}
		if model.MajorRadius == 0 {
			// Very sparse samples at opposite ends of a large arc can
			// interpolate a spurious cone with a low vertex residual.
			band := model.Radius * model.Sweep * deg * model.Span * math.Hypot(1, model.Slope)
			if p.area < .15*band {
				return false
			}
			if model.Span < p.Options.Tolerance*2 || model.Radius-math.Abs(model.Slope)*model.Span/2 < -p.Options.Tolerance {
				return false
			}
			// A nearly flat arc provides no reliable radius measurement.
			if model.Radius*(1-math.Cos(min(180, model.Sweep)*deg/2)) < p.Options.Tolerance*2 {
				return false
			}
		}
	}
	return true
}

// Union the short azimuthal arcs actually covered by mesh edges. Looking
// only at sample spacing mistakes narrow slots for complete bores when
// facets elsewhere on the wall are coarser than the missing sector.
func (p patch) sweep(m *Model) float64 {
	u, v := m.Axis.basis()
	const tau = 2 * math.Pi
	type interval struct{ a, b float64 }
	arcs := make([]interval, 0, len(p.ids))
	for _, i := range p.ids {
		var angles [3]float64
		n := 0
		for _, id := range p.f[i].v {
			q := p.p[id].sub(m.Origin).reject(m.Axis)
			if q.length() > 1e-10*p.scale {
				angles[n] = math.Atan2(q.dot(u), q.dot(v)) + math.Pi
				n++
			}
		}
		if n < 2 {
			continue
		}
		slices.Sort(angles[:n])
		if angles[n-1]-angles[0] <= math.Pi {
			arcs = append(arcs, interval{angles[0], angles[n-1]})
			continue
		}
		// Crosses the azimuth seam. Split at the large internal gap.
		cut := 1
		if n == 3 && angles[2]-angles[1] > angles[1]-angles[0] {
			cut = 2
		}
		arcs = append(arcs, interval{0, angles[cut-1]}, interval{angles[cut], tau})
	}
	if len(arcs) == 0 {
		return 0
	}
	slices.SortFunc(arcs, func(a, b interval) int { return cmp.Compare(a.a, b.a) })
	end, gap := arcs[0].b, 0.
	for _, a := range arcs[1:] {
		gap = max(gap, a.a-end)
		end = max(end, a.b)
	}
	gap = max(gap, arcs[0].a+tau-end)
	if gap/deg < 1e-5 {
		return 360
	}
	return 360 - gap/deg
}

func (p patch) fit() (string, *Model) {
	if len(p.ids) >= 2 && p.normal.length() > .998 {
		if m := p.plane(); p.verify(m) {
			return "plane", m
		}
	}
	if len(p.ids) < 6 {
		return "", nil
	}
	axes, varN := p.axes()
	if varN[1] < 1e-5 || varN[2] < .003 {
		return "", nil
	}
	if varN[0] < .004 {
		if m := p.revolved(axes[0], false); p.verify(m) {
			return "cylinder", m
		}
		if math.Abs(p.normal.dot(axes[0])) > .002 {
			if m := p.revolved(axes[0], true); m != nil && math.Abs(m.Slope) > .002 && p.verify(m) {
				return "cone", m
			}
		}
	}
	if varN[0] > 1e-4 && len(p.ids) >= 12 {
		if m := p.sphere(); p.verify(m) {
			return "sphere", m
		}
		if len(p.ids) >= 24 {
			var a matrix
			p.samples(func(q Vec, w float64) { a.outer(q, w) })
			v, _ := a.eigen()
			if m := p.torus(p.center, v[0]); p.verify(m) {
				return "torus", m
			}
		}
	}
	return "", nil
}

package solve

import (
	"math"

	"deshimator/solver"
)

// The deck and the straight continuation of the liner intersect at
// Sharp. Radius is apparent in this particular section. It need not be
// the normal-section radius of a rolling tool on an inclined deck.
type insideEvidence struct {
	X                              float64
	Side                           int
	Sharp, Radius, Holdout, Before float64
}

type wallArc struct {
	sharp, slope, radius float64
}

func (a wallArc) center() float64 {
	return a.sharp - a.radius*(math.Hypot(1, a.slope)-a.slope)
}
func (a wallArc) rise() float64 {
	return a.radius * (1 - a.slope/math.Hypot(1, a.slope))
}
func (a wallArc) at(z float64) float64 {
	if z >= a.rise() {
		return a.sharp + a.slope*z
	}
	return a.center() + math.Sqrt(z*(2*a.radius-z))
}

// Find the bottom tangency by intersecting a continuation of the liner
// with the floor. Independent rays across the empty side of the corner
// check the trim instead of trusting a region boundary at face value.
func (p *part) insideCorner(h hull, rays solver.SurfaceProbe, s Station, k int, raw []V) (wallArc, bool) {
	v := s.Sides[k]
	low, high := v.InnerLow, v.InnerHigh
	rise := low[2] - s.Floor
	if rise <= p.scale*1e-5 || high[2]-low[2] < rise || len(raw) < 2 {
		return wallArc{}, false
	}
	dz := min(.4*rise, .2*(high[2]-low[2]))
	slope := (widthAt(raw, low[2]+dz) - math.Abs(low[1])) / dz
	arc := wallArc{slope: slope, sharp: math.Abs(low[1]) - slope*rise, radius: 1}
	if math.Abs(slope) > 1.25 || arc.sharp < 2*rise {
		return wallArc{}, false
	}
	sign := float64(2*k - 1)
	dir := mul(h.v, sign)
	var train, test [][2]float64
	for i := range 16 {
		d := rise * (float64(i) + .5) / 16
		y := arc.sharp - 2*rise
		q := h.at(s.X, sign*y, s.Floor+d)
		dist, face := rays.First(solver.Vec(q), solver.Vec(dir), 4*rise, rise*1e-8)
		if face < 0 || dot(V(p.m.Normals[face]), dir) > -.07 {
			continue
		}
		point := [2]float64{d, y + dist}
		if i%2 == 0 {
			train = append(train, point)
		} else {
			test = append(test, point)
		}
	}
	if len(train) < 6 || len(test) < 6 {
		return wallArc{}, false
	}
	loss := func(a wallArc, points [][2]float64) float64 {
		var sum float64
		for _, q := range points {
			d := a.at(q[0]) - q[1]
			sum += d * d
		}
		return math.Sqrt(sum / float64(len(points)))
	}
	best := math.Inf(1)
	r := rise / arc.rise()
	for i := -16; i <= 16; i++ {
		a := arc
		a.radius = r * (1 + float64(i)/50)
		if e := loss(a, train); e < best {
			arc.radius, best = a.radius, e
		}
	}
	before := loss(wallArc{sharp: arc.sharp, slope: slope}, test)
	holdout := loss(arc, test)
	if holdout > min(.09*rise, .4*before) || arc.center() < rise*.3 {
		return wallArc{}, false
	}
	h.InsideFits = append(h.InsideFits, insideEvidence{s.X, k, arc.sharp, arc.radius, holdout, before})
	return arc, true
}

func bisectWall(c []V, t float64) []V {
	out := make([]V, 7)
	for d := range 3 {
		a, b := splitBezier(guide{w: [4]float64{c[0][d], c[1][d], c[2][d], c[3][d]}}, t)
		for i := range 4 {
			out[i][d], out[i+3][d] = a.w[i], b.w[i]
		}
	}
	return out
}

// Match each foot to its own measured blend. Subdivide unsupported
// profiles exactly so a common knot vector does not require inventing
// circular data across missing, trimmed or occluded sections.
func (p *part) blendInside(h hull, rays solver.SurfaceProbe, rows []station, seeds []Station) bool {
	net := make([]station, len(rows))
	for i, s := range seeds {
		raw := sliceAt(h.liner, s.X)
		for k, c := range rows[i] {
			low, high := h.local(c[0]), h.local(c[3])
			height := high[2] - low[2]
			a, ok := p.insideCorner(h, rays, s, k, raw[k])
			t := max(.1, min(.4, (s.Sides[k].InnerLow[2]-low[2])/height))
			if !ok {
				net[i][k] = bisectWall(c, t)
				continue
			}
			t = a.rise() / height
			v := bisectWall(c, t)
			sign := float64(2*k - 1)
			place := func(y, z float64) V {
				return h.at(low[0]+(high[0]-low[0])*z/height, sign*y, z+low[2])
			}
			cos := 1 / math.Hypot(1, a.slope)
			sin := a.slope * cos
			handle := 4. / 3 * a.radius * math.Tan(math.Atan2(cos, sin)/4)
			y, z := a.at(a.rise()), a.rise()
			v[0] = place(a.center(), 0)
			// Leave a regular derivative where opposed sides share a cap.
			v[1] = place(a.center()+handle, .015*handle)
			v[2] = place(y-handle*sin, z-handle*cos)
			v[3] = place(y, z)
			v[4] = place(y+a.slope*(height-z)/3, z+(height-z)/3)
			net[i][k] = v
		}
	}
	if len(h.InsideFits) < len(rows)/2 {
		return false
	}
	copy(rows, net)
	return true
}

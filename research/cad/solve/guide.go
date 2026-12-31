package solve

import "math"

func lipControl(a, peak, b float64) float64 {
	// A cubic with identical interior values has a single interior
	// maximum. Its derivative vanishes at the ratio of square roots.
	lo, hi := peak, peak+max(peak-a, peak-b)
	for range 26 {
		c := (lo + hi) * .5
		x, y := math.Sqrt(c-a), math.Sqrt(c-b)
		if x+y == 0 {
			return peak
		}
		if evaluate([4]float64{a, c, c, b}, x/(x+y)) > peak {
			hi = c
		} else {
			lo = c
		}
	}
	return .5 * (lo + hi)
}

// A guide lives in (width, elevation) coordinates. Rotating the fitting
// direction avoids the vertical-graph singularity around an upturned foot.
// Every candidate has exactly two free Bernstein controls. The rail and
// floor endpoints remain shared with adjacent faces.
type guide struct{ w, z [4]float64 }

func evaluate(c [4]float64, t float64) float64 {
	u := 1 - t
	return u*u*(u*c[0]+3*t*c[1]) + t*t*(3*u*c[2]+t*c[3])
}
func (g guide) check(at func(float64) float64) (float64, float64) {
	// Interleave held-out elevations with equal parameter samples. Compare
	// in the normal direction instead of rewarding steeper parameterizations.
	var losses []float64
	for i := range 27 {
		u := (float64(i) + .5) / 27
		target := g.z[0] + (g.z[3]-g.z[0])*u
		lo, hi := 0., 1.
		for range 26 {
			t := (lo + hi) * .5
			if evaluate(g.z, t) < target {
				lo = t
			} else {
				hi = t
			}
		}
		for _, t := range []float64{(lo + hi) * .5, u} {
			w, z := evaluate(g.w, t), evaluate(g.z, t)
			dw := evaluate(g.w, t+.0001) - evaluate(g.w, t-.0001)
			dz := evaluate(g.z, t+.0001) - evaluate(g.z, t-.0001)
			losses = append(losses, math.Abs((at(z)-w)*dz/math.Hypot(dw, dz)))
		}
	}
	return quantile(losses, .95), quantile(losses, 1)
}
func (g guide) improve(at func(float64) float64) (guide, float64, float64) {
	best := g
	score, peak := g.check(at)
	original := score
	height := g.z[3] - g.z[0]
	for _, slope := range []float64{0, .2, .4, .6, .8, 1, 1.25, 1.5, 2} {
		span := height + slope*(g.w[3]-g.w[0])
		if span <= 0 {
			continue
		}
		var xx, yy, xy, xb, yb float64
		for i := 1; i < 24; i++ {
			t := float64(i) / 24
			lo, hi := g.z[0], g.z[3]
			for range 28 {
				z := .5 * (lo + hi)
				if z-g.z[0]+slope*(at(z)-g.w[0]) < t*span {
					lo = z
				} else {
					hi = z
				}
			}
			u := 1 - t
			x, y := 3*u*u*t, 3*u*t*t
			b := at(.5*(lo+hi)) - u*u*u*g.w[0] - t*t*t*g.w[3]
			xx += x * x
			yy += y * y
			xy += x * y
			xb += x * b
			yb += y * b
		}
		q := g
		q.w[1], q.w[2] = (xb*yy-yb*xy)/(xx*yy-xy*xy), (yb*xx-xb*xy)/(xx*yy-xy*xy)
		for i := 1; i <= 2; i++ {
			q.z[i] = g.z[0] + span*float64(i)/3 - slope*(q.w[i]-g.w[0])
		}
		eps := height * .005
		if q.z[1] < g.z[0]+eps || q.z[2] < q.z[1]+eps || q.z[2] > g.z[3]-eps || min(q.w[1], q.w[2]) <= 0 {
			continue
		}
		p, m := q.check(at)
		if p < score && m <= peak {
			best, score, peak = q, p, m
		}
	}
	return best, original, score
}

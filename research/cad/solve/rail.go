package solve

import "math"

func railSegments(f []facet, x float64, k int) [][2]V {
	var segs [][2]V
	for _, tri := range f {
		var hits []V
		for i, a := range tri {
			b := tri[(i+1)%3]
			if (a[0] > x) == (b[0] > x) {
				continue
			}
			hits = append(hits, add(a, mul(sub(b, a), (x-a[0])/(b[0]-a[0]))))
		}
		if len(hits) != 2 {
			continue
		}
		if (hits[0][1]+hits[1][1])*float64(2*k-1) < 0 {
			continue
		}
		segs = append(segs, [2]V{hits[0], hits[1]})
	}
	return segs
}
func outerAt(segs [][2]V, z float64) (float64, bool) {
	w := 0.
	ok := false
	for _, s := range segs {
		a, b := s[0], s[1]
		if a[2] > b[2] {
			a, b = b, a
		}
		if z < a[2] || z > b[2] {
			continue
		}
		if b[2]-a[2] < 1e-10 {
			w = max(w, math.Abs(a[1]), math.Abs(b[1]))
			ok = true
			continue
		}
		y := a[1] + (b[1]-a[1])*(z-a[2])/(b[2]-a[2])
		w = max(w, math.Abs(y))
		ok = true
	}
	return w, ok
}

// splitBezier splits an existing curve without changing its shape. A fallback
// can therefore use the same number of spans as a measured rail.
func splitBezier(g guide, t float64) (guide, guide) {
	split := func(c [4]float64) ([4]float64, [4]float64) {
		a, b, d := (1-t)*c[0]+t*c[1], (1-t)*c[1]+t*c[2], (1-t)*c[2]+t*c[3]
		e, f := (1-t)*a+t*b, (1-t)*b+t*d
		h := (1-t)*e + t*f
		return [4]float64{c[0], a, e, h}, [4]float64{h, f, d, c[3]}
	}
	w0, w1 := split(g.w)
	z0, z1 := split(g.z)
	return guide{w0, z0}, guide{w1, z1}
}
func splitRail(g guide) [3]guide {
	a, b := splitBezier(g, .25)
	c, d := splitBezier(b, 2./3)
	return [3]guide{a, c, d}
}

// fitRail uses actual section segments, not the maximum-width point alone.
// It separates a lower transition, a central parent, and an upper transition.
// The vertical and lower-parent anchors are preserved; top width can move
// only with supporting evidence.
// Fit and validation samples are interleaved, and incomplete evidence rejects
// a candidate instead of extending an unrelated surface into the rail.
func fitRail(base guide, segs [][2]V, scale float64) ([3]guide, bool, float64, float64) {
	fallback := splitRail(base)
	height := base.z[3] - base.z[0]
	at := func(t float64) (float64, bool) { return outerAt(segs, base.z[0]+height*t) }
	if height <= 0 {
		return fallback, false, 0, 0
	}
	// The central parent is normally straight or gently sloped. Find its
	// measured extent using agreement with a line through the middle.
	a, ok := at(.4)
	b, ok2 := at(.65)
	if !ok || !ok2 {
		return fallback, false, 0, 0
	}
	slope := (b - a) / .25
	tol := max(scale*2e-5, height*.008)
	left, right := .4, .65
	for i := 39; i >= 5; i-- {
		t := float64(i) / 100
		w, yes := at(t)
		if !yes || math.Abs(w-(a+slope*(t-.4))) > tol {
			break
		}
		left = t
	}
	for i := 66; i <= 95; i++ {
		t := float64(i) / 100
		w, yes := at(t)
		if !yes || math.Abs(w-(a+slope*(t-.4))) > tol {
			break
		}
		right = t
	}
	if right-left < .25 {
		return fallback, false, 0, 0
	}
	bounds := [4]float64{0, left, right, 1}
	var candidate [3]guide
	var widths [4]float64
	widths[0], widths[3] = base.w[0], base.w[3]
	// Use a near-top probe only when it agrees with the end anchor. Do not
	// chase an isolated point on a top horizontal return.
	if v, yes := at(.995); yes && math.Abs(v-widths[3]) < .35*height {
		widths[3] = v
	}
	for i := 1; i < 3; i++ {
		v, yes := at(bounds[i])
		if !yes {
			return fallback, false, 0, 0
		}
		widths[i] = v
	}
	for i := range candidate {
		lo, hi := bounds[i], bounds[i+1]
		g := guide{}
		for j := 0; j < 4; j++ {
			g.z[j] = base.z[0] + height*(lo+(hi-lo)*float64(j)/3)
		}
		g.z[0], g.z[3] = base.z[0]+height*lo, base.z[0]+height*hi
		g.w[0], g.w[3] = widths[i], widths[i+1]
		var xx, yy, xy, xb, yb float64
		count := 0
		for j := 1; j < 24; j++ {
			u := float64(j) / 24
			v, yes := at(lo + (hi-lo)*u)
			if !yes {
				continue
			}
			s := 1 - u
			x, y := 3*s*s*u, 3*s*u*u
			r := v - s*s*s*g.w[0] - u*u*u*g.w[3]
			xx += x * x
			yy += y * y
			xy += x * y
			xb += x * r
			yb += y * r
			count++
		}
		det := xx*yy - xy*xy
		if count < 20 || det < 1e-9 {
			return fallback, false, 0, 0
		}
		g.w[1], g.w[2] = (xb*yy-yb*xy)/det, (yb*xx-xb*xy)/det
		if min(g.w[1], g.w[2]) <= 0 || max(math.Abs(g.w[1]-g.w[0]), math.Abs(g.w[2]-g.w[3])) > height*2 {
			return fallback, false, 0, 0
		}
		candidate[i] = g
	}
	// Compare aligned elevations for both candidates. The actual surface
	// metric and topology are checked independently after native replay.
	score := func(gs [3]guide) (float64, float64, int) {
		var errs []float64
		for i := 0; i < 97; i++ {
			t := (float64(i) + .5) / 97
			w, yes := at(t)
			if !yes {
				continue
			}
			z := base.z[0] + height*t
			for _, g := range gs {
				if z < g.z[0] || z > g.z[3] {
					continue
				}
				l, r := 0., 1.
				for range 24 {
					m := (l + r) * .5
					if evaluate(g.z, m) < z {
						l = m
					} else {
						r = m
					}
				}
				errs = append(errs, math.Abs(w-evaluate(g.w, (l+r)*.5)))
				break
			}
		}
		return quantile(errs, .95), quantile(errs, 1), len(errs)
	}
	before, peak, n := score(fallback)
	after, peak2, m := score(candidate)
	if n < 85 || m != n || after >= before*.90 || peak2 > peak+tol {
		return fallback, false, before, before
	}
	return candidate, true, before, after
}

// fitRailSingle keeps the original native patch topology while adapting
// vertical control positions to the observed transition widths.
func fitRailSingle(base guide, segs [][2]V, scale float64) (guide, bool, float64, float64) {
	height := base.z[3] - base.z[0]
	if height <= 0 {
		return base, false, 0, 0
	}
	at := func(t float64) (float64, bool) { return outerAt(segs, base.z[0]+height*t) }
	param := func(g guide, z float64) float64 {
		lo, hi := 0., 1.
		for range 23 {
			m := (lo + hi) * .5
			if evaluate(g.z, m) < z {
				lo = m
			} else {
				hi = m
			}
		}
		return (lo + hi) * .5
	}
	type probe struct{ z, w float64 }
	var train, check []probe
	for i := 0; i < 96; i++ {
		q := (float64(i) + .5) / 96.
		w, ok := at(q)
		if !ok {
			continue
		}
		p := probe{base.z[0] + height*q, w}
		if i%2 == 0 {
			train = append(train, p)
		} else {
			check = append(check, p)
		}
	}
	if len(train) < 42 || len(check) < 42 {
		return base, false, 0, 0
	}
	score := func(g guide) (float64, float64, float64) {
		errs := make([]float64, 0, len(check))
		s := 0.
		for _, p := range check {
			e := math.Abs(p.w - evaluate(g.w, param(g, p.z)))
			errs = append(errs, e)
			s += e * e
		}
		return quantile(errs, .95), quantile(errs, 1), s
	}
	best := base
	original, peak, loss := score(base)
	best95 := original
	for _, l := range []float64{.005, .04, .10, .18, .25, .33, .4} {
		for _, r := range []float64{.6, .72, .83, .9, .96, .995} {
			g := base
			g.z[1] = base.z[0] + l*height
			g.z[2] = base.z[0] + r*height
			var xx, yy, xy, xb, yb float64
			for _, p := range train {
				t := param(g, p.z)
				u := 1 - t
				x, y := 3*u*u*t, 3*u*t*t
				b := p.w - u*u*u*g.w[0] - t*t*t*g.w[3]
				xx += x * x
				yy += y * y
				xy += x * y
				xb += x * b
				yb += y * b
			}
			det := xx*yy - xy*xy
			if det < 1e-9 {
				continue
			}
			g.w[1], g.w[2] = (xb*yy-yb*xy)/det, (yb*xx-xb*xy)/det
			if min(g.w[1], g.w[2]) <= 0 || max(math.Abs(g.w[1]-g.w[0]), math.Abs(g.w[2]-g.w[3])) > height*2 {
				continue
			}
			p, m, s := score(g)
			if p < best95 && m <= peak+scale*2e-5 && s < loss {
				best, best95, loss = g, p, s
			}
		}
	}
	return best, best != base, original, best95
}

// regularizeRailDeltas makes a locally good fit a coherent surface guide.
// A per-section winner can jump abruptly at a neighboring station. Keep
// parent and rim anchors fixed, average only the interior rail corrections,
// and fade the correction at the end closures.
func regularizeRailDeltas(base, fitted []station, strength float64) {
	if len(base) != len(fitted) || len(base) < 5 {
		return
	}
	for i := range fitted {
		for k := 0; k < 2; k++ {
			if len(base[i][k]) != 7 || len(fitted[i][k]) != 7 {
				return
			}
		}
	}
	deltas := make([][2][2]V, len(fitted))
	for i := range fitted {
		for k := 0; k < 2; k++ {
			for j := 4; j <= 5; j++ {
				var d V
				total := 0.
				for q := max(i-2, 0); q <= min(i+2, len(fitted)-1); q++ {
					w := float64(3 - int(math.Abs(float64(q-i))))
					d = add(d, mul(sub(fitted[q][k][j], base[q][k][j]), w))
					total += w
				}
				taper := min(1, float64(min(i, len(fitted)-1-i))/4)
				// Store the delta separately; do not feed already smoothed values
				// into the next neighborhood.
				deltas[i][k][j-4] = mul(d, strength*taper/total)
			}
		}
	}
	for i := range base {
		for k := 0; k < 2; k++ {
			for j := 4; j <= 5; j++ {
				base[i][k][j] = add(base[i][k][j], deltas[i][k][j-4])
			}
		}
	}
}

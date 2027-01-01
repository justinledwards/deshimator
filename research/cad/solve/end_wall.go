package solve

import (
	"math"

	"deshimator/research/holdouts/source-detail-bench/qa/audit"
	"deshimator/solver"
)

type wallEvidence struct {
	End, Hits                             int
	Intercept, Slope, BeforeP95, AfterP95 float64
	Applied                               bool
}

// When an inner end narrows to a ridge, an extension along travel must
// also follow the taper. Compare widths at the same height, to avoid
// confusing the draft of the wall with longitudinal convergence.
func (p *part) taperInside(h hull, tree *audit.BVH, rows []station) {
	for _, i := range []int{0, len(rows) - 1} {
		s := rows[i]
		x := h.local(s[0][0])[0]
		d := h.local(s[0][3])[0] - x
		if math.Max(math.Abs(h.local(s[0][0])[1]), math.Abs(h.local(s[1][0])[1])) >= 2*math.Abs(d) {
			continue
		}
		a, b := sliceAt(h.liner, x), sliceAt(h.liner, x-d)
		for k, c := range s {
			if len(a[k]) < 2 || len(b[k]) < 2 {
				continue
			}
			low := max(a[k][0][2], b[k][0][2])
			high := min(a[k][len(a[k])-1][2], b[k][len(b[k])-1][2])
			if high <= low {
				continue
			}
			var widths []float64
			for j := range 11 {
				z := low + (high-low)*(float64(j)+.5)/11
				widths = append(widths, widthAt(b[k], z)-widthAt(a[k], z))
			}
			taper := median(widths)
			if taper <= 0 || quantile(widths, .1) < .5*taper {
				continue
			}
			errors := func(row []V) []float64 {
				var residual []float64
				for j := range 31 {
					q := cubic(row, (float64(j)+.5)/31)
					if z := h.local(q)[2]; z < low || z > high {
						continue
					}
					dist, _, _ := tree.Nearest(audit.V(q))
					residual = append(residual, dist)
				}
				return residual
			}
			base := errors(c)
			if len(base) < 8 {
				continue
			}
			best := quantile(base, .95)
			var candidate []V
			for _, f := range []float64{1, .75, .5, .25} {
				trial := make([]V, 4)
				for j, v := range c {
					q := h.local(v)
					w := math.Abs(q[1]) - f*taper*(q[0]-x)/d
					trial[j] = h.at(q[0], math.Copysign(max(w, .1*math.Abs(q[1])), q[1]), q[2])
				}
				next := errors(trial)
				if level := quantile(next, .95); len(next) == len(base) && level < best && quantile(next, 1) < quantile(base, 1) {
					best, candidate = level, trial
				}
			}
			if candidate != nil {
				copy(c, candidate)
			}
		}
	}
}

// A cross-wall may have its own patch between two rounded corners. The
// side labels then end short of the real wall. Cast from the cavity, in
// both travel directions, and require matching evidence on both halves.
// The trial plane must explain independent heights and remain inside the
// observed outer end. A narrow tip has no broad support for this model.
func (p *part) fitEndWalls(h hull, outer, inner []station, rays solver.SurfaceProbe) {
	for end := range 2 {
		sign := float64(2*end - 1)
		dir := mul(h.u, sign)
		rows := inner[end*(len(inner)-1)]
		tip := outer[end*(len(outer)-1)]
		foot := h.local(rows[0][0])
		top := h.local(rows[0][3])
		height := top[2] - foot[2]
		width := min(math.Abs(foot[1]), math.Abs(h.local(rows[1][0])[1]))
		if height <= 0 || width < height {
			continue
		}
		type hit struct{ z, x float64 }
		var train, test []hit
		var slopes []float64
		var support [2]int
		for i := range 10 {
			z := height * (.14 + .06*float64(i))
			for k := range 2 {
				for j := range 7 {
					y := float64(2*k-1) * width * (.18 + .105*float64(j))
					start := h.at(foot[0]-.5*sign*height, y, foot[2]+z)
					d, face := rays.First(solver.Vec(start), solver.Vec(dir), height*1.2, height*1e-9)
					if face < 0 {
						continue
					}
					n := V(p.m.Normals[face])
					if dot(n, dir) > -.8 || math.Abs(dot(n, h.v)) > .15 {
						continue
					}
					q := hit{z, foot[0] + sign*(d-.5*height)}
					if i%2 == 0 {
						train = append(train, q)
						slopes = append(slopes, -dot(n, h.n)/dot(n, h.u))
					} else {
						test = append(test, q)
						support[k]++
					}
				}
			}
		}
		if len(train) < 35 || min(support[0], support[1]) < 18 {
			continue
		}
		r := wallEvidence{End: end, Hits: len(test) + len(train), Slope: median(slopes)}
		var offsets, before, after []float64
		for _, q := range train {
			offsets = append(offsets, q.x-r.Slope*q.z)
		}
		r.Intercept = median(offsets)
		for _, q := range test {
			before = append(before, math.Abs(foot[0]+(top[0]-foot[0])*q.z/height-q.x))
			after = append(after, math.Abs(r.Intercept+r.Slope*q.z-q.x))
		}
		r.BeforeP95, r.AfterP95 = quantile(before, .95), quantile(after, .95)
		r.Applied = r.AfterP95 < min(height*.04, r.BeforeP95*.6) && quantile(after, 1) < quantile(before, 1)
		for k, row := range rows {
			for _, v := range row {
				a := h.local(v)
				x := r.Intercept + r.Slope*(a[2]-foot[2])
				if sign*(x-a[0]) < 0 || math.Abs(x-a[0]) > .4*height || sign*(h.local(tip[k][3])[0]-x) < height*.1 {
					r.Applied = false
				}
			}
		}
		h.Walls = append(h.Walls, r)
		if r.Applied {
			for _, row := range rows {
				for j, v := range row {
					a := h.local(v)
					row[j] = h.at(r.Intercept+r.Slope*(a[2]-foot[2]), a[1], a[2])
				}
			}
		}
	}
}

// At a broad return the sweep turns across travel. Independently
// section that parent, without borrowing the height or angle of a side
// lip. Only an agreed profile on both halves may shape the shared cap.
func (p *part) transverseRail(h hull, tree *audit.BVH, rows []station) {
	f := frame{h.o, h.v, h.u, h.n}
	for end := range 2 {
		pair := rows[end*(len(rows)-1)]
		foot, top := h.local(pair[0][3]), h.local(pair[0][15])
		width := min(math.Abs(foot[1]), math.Abs(h.local(pair[1][3])[1]))
		height := top[2] - foot[2]
		run := top[0] - foot[0]
		if width < height || height <= 0 || math.Abs(run) < height*.05 {
			continue
		}
		seed := Rail{Lip: top, Shoulder: foot, OuterLip: V{0, top[0], top[2]}}
		var levels []float64
		for j := -4; j <= 4; j++ {
			if j != 0 {
				levels = append(levels, dot(h.o, h.v)+width*float64(j)/5)
			}
		}
		cuts, e := sectionBatch(p.m, h.v, levels)
		if e != nil {
			continue
		}
		var fits []railFit
		var support [2]int
		for i, cut := range cuts {
			if cut.Err != nil {
				continue
			}
			fit, ok := parentRail(traceWall(f, cut.Traces, seed, end), height)
			if !ok {
				continue
			}
			fits = append(fits, fit)
			support[i/4]++
		}
		if min(support[0], support[1]) < 2 {
			continue
		}
		// The terminal anchor represents the outer extremum. The end
		// of the top blend has already turned inward, so normalizing
		// to that endpoint would push the wall beyond the measured rim.
		var controls [13]V
		spread := 0.
		for j := range controls {
			var x, z []float64
			for _, fit := range fits {
				q := fit.Poles
				delta := sub(q[12], q[0])
				for _, v := range q {
					delta[1] = max(delta[1], v[1]-q[0][1])
				}
				if delta[1] <= .05*height || delta[2] <= .5*height {
					spread = math.Inf(1)
					break
				}
				x = append(x, (q[j][1]-q[0][1])/delta[1])
				z = append(z, (q[j][2]-q[0][2])/delta[2])
			}
			spread = max(spread, quantile(x, 1)-quantile(x, 0), quantile(z, 1)-quantile(z, 0))
			controls[j] = V{median(x), 0, median(z)}
		}
		if spread > .1 {
			continue
		}
		type change struct {
			at           *V
			start, delta V
		}
		var edits []change
		// Preserve the longitudinal variation in height and width.
		// Reparametrize the transverse profile on the existing trim
		// heights. Do not double back into the top closure.
		for _, s := range rows {
			for _, c := range s {
				a, b := h.local(c[3]), h.local(c[15])
				if (b[0]-a[0])*run <= 0 || b[2] <= a[2] {
					continue
				}
				progress := 0.
				for j := 4; j <= 14; j++ {
					v := h.local(c[j])
					t := (v[2] - a[2]) / (b[2] - a[2])
					for i := 1; i < len(controls); i++ {
						q, r := controls[i-1], controls[i]
						if t >= q[2] && t <= r[2] && r[2] > q[2] {
							progress = max(progress, q[0]+(t-q[2])/(r[2]-q[2])*(r[0]-q[0]))
						}
					}
					dx := a[0] + progress*(b[0]-a[0]) - v[0]
					edits = append(edits, change{&c[j], c[j], mul(h.u, dx)})
				}
			}
		}
		// A transverse fit in the middle can bulge at the two corners.
		// Limit the correction using the actual tensor surface there as
		// well as intermediate positions on the full ruled return.
		apply := func(gain float64) {
			for _, e := range edits {
				*e.at = add(e.start, mul(e.delta, gain))
			}
		}
		check := wallReturn{End: end, Profiles: len(fits), Spread: spread}
		for _, gain := range []float64{0, .25, .5, .75, 1} {
			apply(gain)
			err := railEndErrors(rows, end, tree)
			p95, peak := quantile(err, .95), quantile(err, 1)
			if gain == 0 {
				check.BeforeP95, check.BeforePeak = p95, peak
			} else if p95 >= check.BeforeP95 || peak >= check.BeforePeak || p95+peak >= check.AfterP95+check.AfterPeak {
				continue
			}
			check.Gain, check.AfterP95, check.AfterPeak = gain, p95, peak
		}
		apply(check.Gain)
		h.Transverse = append(h.Transverse, check)
	}
}

type wallReturn struct {
	End, Profiles                                            int
	Spread, Gain, BeforeP95, AfterP95, BeforePeak, AfterPeak float64
}

func railEndErrors(rows []station, end int, tree *audit.BVH) []float64 {
	n := len(rows)
	var errors []float64
	probe := func(q V) {
		d, _, _ := tree.Nearest(audit.V(q))
		errors = append(errors, d)
	}
	for j := 3; j < 15; j += 3 {
		for l := range 12 {
			v := (float64(l) + .5) / 12
			pair := rows[end*(n-1)]
			a, b := cubic(pair[0][j:], v), cubic(pair[1][j:], v)
			for i := range 21 {
				probe(add(a, mul(sub(b, a), float64(i)/20)))
			}
			for i := range 15 {
				u := (float64(i) + .5) / (5 * float64(n-3))
				if end == 1 {
					u = 1 - u
				}
				basis := cubicBasis(u, n)
				for k := range 2 {
					var q V
					for b, w := range basis.w {
						q = add(q, mul(cubic(rows[basis.first+b][k][j:], v), w))
					}
					probe(q)
				}
			}
		}
	}
	return errors
}

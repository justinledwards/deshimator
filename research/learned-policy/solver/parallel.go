package solver

import (
	"math"
	"sort"
)

// ParallelOptions are expressed in normalized model units. Each accepted pair
// must match tangents, outward normals (same or opposite), length, and global
// displacement over its entire sampled profile. Positional changes are then
// independently checked against the original source triangles.
type ParallelOptions struct {
	NormalCoupling                                     bool
	MaxResidual, MaxSeparation, MaxWorsening, Strength float64
	PartialStraight                                    bool
}
type ParallelPair struct {
	A, B                                                                              int
	Reversed                                                                          bool
	Kind                                                                              string
	Separation, ResidualBefore, ResidualAfter, MaxMovement, SourceBefore, SourceAfter float64
}
type ParallelReport struct {
	CandidatePairs, AcceptedPairs, TranslationPairs, OffsetPairs, StraightPairs, NormalPairs, Curves, MatchedControls int
	Pairs                                                                                                             []ParallelPair
}
type pairShape struct {
	p, n      [17]Vec
	center    Vec
	length    float64
	dir       Vec
	deviation float64
}
type pairCandidate struct {
	a, b                            int
	reverse                         bool
	kind                            string
	shift                           Vec
	direction                       Vec
	thickness, residual, separation float64
}

func pairSample(c Curve) pairShape {
	var x pairShape
	x.length = c.Length
	for i := range x.p {
		t := float64(i) / 16
		x.p[i] = spline(c.Controls, t)
		x.n[i] = unit(spline(c.Normals, t))
		x.center = add(x.center, mul(x.p[i], 1./17))
	}
	x.dir = unit(sub(x.p[16], x.p[0]))
	for _, p := range x.p {
		d := sub(p, x.center)
		x.deviation = max(x.deviation, norm(sub(d, mul(x.dir, dot(d, x.dir)))))
	}
	return x
}
func matchingPair(a, b pairShape, reverse bool, o ParallelOptions) (pairCandidate, bool) {
	var p pairCandidate
	p.reverse = reverse
	if math.Abs(a.length-b.length) > max(.12, .035*max(a.length, b.length)) {
		return p, false
	}
	at := func(i int) int {
		if reverse {
			return 16 - i
		}
		return i
	}
	var d [17]Vec
	normalSign := 1.
	if dot(a.n[8], b.n[8]) < 0 {
		normalSign = -1
	}
	var mean Vec
	var thick float64
	// Normal-varying offsets are supported only when the measured separation is
	// actually along the surface normal, not merely a similar-looking line.
	for i := range d {
		j := at(i)
		d[i] = sub(b.p[j], a.p[i])
		mean = add(mean, mul(d[i], 1./17))
		if dot(a.n[i], mul(b.n[j], normalSign)) < .965 {
			return p, false
		}
		thick += dot(d[i], a.n[i]) / 17
	}
	for i := 0; i < 16; i++ {
		u, v := unit(sub(a.p[i+1], a.p[i])), unit(sub(b.p[at(i+1)], b.p[at(i)]))
		if norm(u) > 0 && norm(v) > 0 && dot(u, v) < .985 {
			return p, false
		}
		// Avoid matching two fragments merely because they are on the same line.
		// Their displacement must mostly cross the tangent rather than follow it.
		if math.Abs(dot(d[i], u)) > .22*norm(d[i])+.04 {
			return p, false
		}
	}
	sep := 0.
	translation, offset := 0., 0.
	maxT, maxO := 0., 0.
	for i, v := range d {
		sep += norm(v) / 17
		dt := norm(sub(v, mean))
		dr := norm(sub(v, mul(a.n[i], thick)))
		translation += dt * dt / 17
		offset += dr * dr / 17
		maxT = max(maxT, dt)
		maxO = max(maxO, dr)
	}
	if sep < .06 || sep > o.MaxSeparation {
		return p, false
	}
	p.shift = mean
	p.thickness = thick
	p.separation = sep
	if maxT <= o.MaxResidual && (maxT <= maxO || math.Abs(thick) < .05) {
		p.kind = "translation"
		p.residual = math.Sqrt(translation)
		return p, true
	}
	if maxO <= o.MaxResidual && math.Abs(thick) > .05 {
		p.kind = "normal-offset"
		p.residual = math.Sqrt(offset)
		return p, true
	}
	return p, false
}

// Straight partial-overlap pairing solves common direction, not common
// endpoint parameterization. This captures extruded flat faces and rails
// whose arbitrary measurement fragments start/end in different places.
func matchingLine(a, b pairShape, o ParallelOptions) (pairCandidate, bool) {
	var p pairCandidate
	if a.length < 1.5 || b.length < 1.5 || a.deviation > o.MaxResidual*.6 || b.deviation > o.MaxResidual*.6 {
		return p, false
	}
	sign := 1.
	if dot(a.dir, b.dir) < 0 {
		sign = -1
		p.reverse = true
	}
	if dot(a.dir, mul(b.dir, sign)) < .998 {
		return p, false
	}
	if math.Abs(dot(a.n[8], b.n[8])) < .98 {
		return p, false
	}
	for i := range a.n {
		if math.Abs(dot(a.n[i], a.n[8])) < .98 || math.Abs(dot(b.n[i], b.n[8])) < .98 {
			return p, false
		}
	}
	dir := unit(add(mul(a.dir, a.length), mul(b.dir, sign*b.length)))
	d := sub(b.center, a.center)
	normOffset := sub(d, mul(dir, dot(d, dir)))
	sep := norm(normOffset)
	if sep < .10 || sep > o.MaxSeparation {
		return p, false
	}
	endpoints := func(c pairShape) (float64, float64) {
		a, b := dot(c.p[0], dir), dot(c.p[16], dir)
		return min(a, b), max(a, b)
	}
	a0, a1 := endpoints(a)
	b0, b1 := endpoints(b)
	overlap := min(a1, b1) - max(a0, b0)
	if overlap < .45*min(a1-a0, b1-b0) {
		return p, false
	}
	err, maxerr := 0., 0.
	for _, c := range []pairShape{a, b} {
		for _, pt := range c.p {
			v := sub(pt, c.center)
			d := norm(sub(v, mul(dir, dot(v, dir))))
			err += d * d / 34
			maxerr = max(maxerr, d)
		}
	}
	if maxerr > o.MaxResidual*.7 {
		return p, false
	}
	p.kind = "parallel-line"
	p.direction = dir
	p.separation = sep
	p.residual = math.Sqrt(err)
	return p, true
}

// CoupleParallel aligns paired splines by an explicit geometric relation.
// It returns an independent expanded recipe; DSH remains compatible and
// stores full controls until a separate compact pair codec is implemented.
func CoupleParallel(r Recipe, reference Scan, o ParallelOptions) (Recipe, ParallelReport) {
	if r.Scale != 0 {
		panic("CoupleParallel expects unquantized physical controls")
	}
	if o.MaxResidual <= 0 {
		o.MaxResidual = .12
	}
	if o.MaxSeparation <= 0 {
		o.MaxSeparation = 3
	}
	if o.MaxWorsening == 0 {
		o.MaxWorsening = .004
	}
	if o.Strength <= 0 || o.Strength > 1 {
		o.Strength = 1
	}
	out := r
	out.Curves = append([]Curve(nil), r.Curves...)
	report := ParallelReport{Curves: len(r.Curves)}
	data := make([]pairShape, len(r.Curves))
	type key [4]int
	bin := o.MaxSeparation
	cell := func(p Vec, axis int) key {
		return key{int(math.Floor(p[0] / bin)), int(math.Floor(p[1] / bin)), int(math.Floor(p[2] / bin)), axis}
	}
	grid := map[key][]int{}
	for i, c := range r.Curves {
		if c.Axis == 3 {
			continue
		}
		data[i] = pairSample(c)
		k := cell(data[i].center, c.Axis)
		grid[k] = append(grid[k], i)
	}
	var candidates []pairCandidate
	for i, c := range r.Curves {
		if c.Axis == 3 {
			continue
		}
		a := data[i]
		k := cell(a.center, c.Axis)
		for x := -1; x <= 1; x++ {
			for y := -1; y <= 1; y++ {
				for z := -1; z <= 1; z++ {
					for _, j := range grid[key{k[0] + x, k[1] + y, k[2] + z, k[3]}] {
						if j <= i || c.Closed != r.Curves[j].Closed {
							continue
						}
						if norm(sub(a.center, data[j].center)) > o.MaxSeparation*1.6 {
							continue
						}
						if o.PartialStraight {
							p, ok := matchingLine(a, data[j], o)
							if ok {
								p.a = i
								p.b = j
								candidates = append(candidates, p)
							}
						}
						if len(c.Controls) != len(r.Curves[j].Controls) {
							continue
						}
						// Fixed orientation is determined from end tangents and the fit residual.
						for _, rev := range []bool{false, true} {
							p, ok := matchingPair(a, data[j], rev, o)
							if !ok {
								continue
							}
							p.a = i
							p.b = j
							candidates = append(candidates, p)
						}
					}
				}
			}
		}
	}
	report.CandidatePairs = len(candidates)
	// Choose closest, most translated/offset-like pairs first, deterministic ties.
	sort.Slice(candidates, func(i, j int) bool {
		a, b := candidates[i], candidates[j]
		sa, sb := a.residual+.003*a.separation, b.residual+.003*b.separation
		if sa != sb {
			return sa < sb
		}
		if a.a != b.a {
			return a.a < b.a
		}
		return a.b < b.b
	})
	tree := makeTree(reference.Position, reference.Index)
	used := make([]bool, len(r.Curves))
	for _, p := range candidates {
		if used[p.a] || used[p.b] {
			continue
		}
		a, b := r.Curves[p.a], r.Curves[p.b]
		n := len(a.Controls)
		ac, bc := make([]Vec, n), make([]Vec, len(b.Controls))
		if p.kind == "parallel-line" {
			for i, v := range a.Controls {
				d := sub(v, data[p.a].center)
				q := add(data[p.a].center, mul(p.direction, dot(d, p.direction)))
				ac[i] = add(v, mul(sub(q, v), o.Strength))
			}
			for i, v := range b.Controls {
				d := sub(v, data[p.b].center)
				q := add(data[p.b].center, mul(p.direction, dot(d, p.direction)))
				bc[i] = add(v, mul(sub(q, v), o.Strength))
			}
		} else if p.kind == "translation" {
			// Closed-form constrained joint least-squares for equal cubic bases.
			for i, v := range a.Controls {
				j := i
				if p.reverse {
					j = n - 1 - i
				}
				common := mul(add(v, sub(b.Controls[j], p.shift)), .5)
				ac[i] = add(v, mul(sub(common, v), o.Strength))
				q := add(common, p.shift)
				bc[j] = add(b.Controls[j], mul(sub(q, b.Controls[j]), o.Strength))
			}
		} else {
			// Joint centerline + signed normal-offset fit. Retain each side's actual
			// normals rather than averaging oppositely oriented walls together.
			ptsA, ptsB := make([]Vec, 65), make([]Vec, 65)
			ts := make([]float64, 65)
			for i := range ts {
				t := float64(i) / 64
				u := t
				if p.reverse {
					u = 1 - t
				}
				ts[i] = t
				q1, q2 := spline(a.Controls, t), spline(b.Controls, u)
				off := mul(unit(spline(a.Normals, t)), p.thickness)
				mean := mul(add(q1, sub(q2, off)), .5)
				ptsA[i] = add(q1, mul(sub(mean, q1), o.Strength))
				j := i
				if p.reverse {
					j = 64 - i
				}
				ptsB[j] = add(q2, mul(sub(add(mean, off), q2), o.Strength))
			}
			ac = fit(ptsA, ts, n, false)
			bc = fit(ptsB, ts, n, false)
		}
		// Dense source validation, distinct from equal-spacing matching samples.
		before, after, movement := 0., 0., 0.
		valid := true
		for j := 0; j < 65; j++ {
			t := (float64(j) + .29) / 65
			for _, q := range [][2][]Vec{{a.Controls, ac}, {b.Controls, bc}} {
				x, y := spline(q[0], t), spline(q[1], t)
				e1, e2 := tree.distance(x), tree.distance(y)
				before += e1 / 130
				after += e2 / 130
				movement = max(movement, norm(sub(x, y)))
				if e2 > e1+o.MaxWorsening || movement > o.MaxResidual*.8 {
					valid = false
					break
				}
			}
			if !valid {
				break
			}
		}
		if !valid || after > before+o.MaxWorsening*.25 {
			continue
		}
		a.Controls, b.Controls = ac, bc
		if o.NormalCoupling {
			// Fit a common outward direction for same/opposite-facing pairs;
			// limit the change to measured near-parallel normals (< 2°).
			an, bn := append([]Vec(nil), a.Normals...), append([]Vec(nil), b.Normals...)
			sign := 1.
			if dot(data[p.a].n[8], data[p.b].n[8]) < 0 {
				sign = -1
			}
			if p.kind == "parallel-line" {
				var common Vec
				for i := range data[p.a].n {
					common = add(common, add(data[p.a].n[i], mul(data[p.b].n[i], sign)))
				}
				common = unit(common)
				for i := range an {
					an[i] = common
				}
				for i := range bn {
					bn[i] = mul(common, sign)
				}
			} else {
				for i, v := range an {
					j := i
					if p.reverse {
						j = len(bn) - 1 - i
					}
					common := mul(add(v, mul(bn[j], sign)), .5)
					an[i] = common
					bn[j] = mul(common, sign)
				}
			}
			ok := true
			for i := 0; i <= 32; i++ {
				t := float64(i) / 32
				if dot(unit(spline(an, t)), unit(spline(a.Normals, t))) < .99939 || dot(unit(spline(bn, t)), unit(spline(b.Normals, t))) < .99939 {
					ok = false
					break
				}
			}
			if ok {
				a.Normals, b.Normals = an, bn
				report.NormalPairs++
			}
		}

		ax, bx := pairSample(a), pairSample(b)
		afterResidual := 0.
		if p.kind == "parallel-line" {
			for _, c := range []pairShape{ax, bx} {
				for _, v := range c.p {
					d := sub(v, c.center)
					e := norm(sub(d, mul(p.direction, dot(d, p.direction))))
					afterResidual += e * e / 34
				}
			}
		} else {
			for i, v := range ax.p {
				j := i
				if p.reverse {
					j = 16 - i
				}
				want := p.shift
				if p.kind == "normal-offset" {
					want = mul(ax.n[i], p.thickness)
				}
				err := norm(sub(sub(bx.p[j], v), want))
				afterResidual += err * err / 17
			}
		}
		afterResidual = math.Sqrt(afterResidual)
		if afterResidual > p.residual+1e-7 {
			continue
		}
		out.Curves[p.a], out.Curves[p.b] = a, b
		used[p.a], used[p.b] = true, true
		report.AcceptedPairs++
		if p.kind == "translation" {
			report.MatchedControls += n
		}
		if p.kind == "parallel-line" {
			report.StraightPairs++
		} else if p.kind == "translation" {
			report.TranslationPairs++
		} else {
			report.OffsetPairs++
		}
		report.Pairs = append(report.Pairs, ParallelPair{p.a, p.b, p.reverse, p.kind, p.separation, p.residual, afterResidual, movement, before, after})
	}
	return out, report
}

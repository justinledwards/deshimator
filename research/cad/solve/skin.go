package solve

import (
	ir "deshimator/research/cadir"
	"deshimator/solver"
	"fmt"
	"math"
)

// Every station is one cross-section of the original part. Use a pair of
// cubic curves per side. The first follows the measured parent; the second
// is the short return around the rail. Keep the two sides independent.
type station [2][]V

// A rounded return can extend past the last station with two visible
// parents. Anchor the end of the rail to that return, leaving the lower
// transom and bow independent. Require a bounded gap and a measured pair
// of sides. Both end faces continue to share their control polygons.
func (h hull) anchorEnds(outer, inside []station, d float64) {
	for _, sign := range []float64{-1, 1} {
		for layer, faces := range [][]facet{h.rim, h.liner} {
			rows := outer
			if layer == 1 {
				rows = inside
			}
			end := 0
			if sign > 0 {
				end = len(rows) - 1
			}
			x := h.local(rows[end][0][0])[0]
			limit := [2]float64{}
			for _, f := range faces {
				for _, v := range f {
					k := 0
					if v[1] > 0 {
						k = 1
					}
					limit[k] = max(limit[k], sign*(v[0]-x))
				}
			}
			delta := min(limit[0], limit[1])
			taper := layer == 1 && math.Abs(h.local(rows[end][0][0])[1]) < 2*delta
			if delta <= 0 || delta > d*.024 {
				continue
			}
			for _, pair := range rows {
				// Distribute extension over a neighborhood so the derivative
				// cannot spike at closely spaced terminal knots.
				a := math.Abs(h.local(pair[0][0])[0]-x) / (3 * delta)
				if a >= 1 {
					continue
				}
				falloff := 1 - a*a*(3-2*a)
				// An inward taper needs only its last section extended.
				// Changing the neighboring sections widens the bore landing.
				if taper && a > 0 {
					continue
				}
				for _, row := range pair {
					for j := range row {
						t := float64(j) / 3
						if layer == 0 && len(row) > 7 {
							t = 1 + float64(j-3)/float64(len(row)-4)
						}
						if layer == 0 {
							t = max(0, t-1)
							t = 1 - math.Pow(1-t, 3)
						}
						row[j] = add(row[j], mul(h.u, sign*t*delta*falloff))
					}
				}
			}
		}
	}
}

func widthAt(points []V, z float64) float64 {
	if len(points) == 0 {
		return 0
	}
	a := points[0]
	for _, b := range points[1:] {
		if z <= b[2] && b[2] > a[2] {
			t := max(0, (z-a[2])/(b[2]-a[2]))
			return math.Abs(a[1] + t*(b[1]-a[1]))
		}
		a = b
	}
	return math.Abs(a[1])
}
func (h hull) sample(s Station, inner bool, d float64, measuredRail, segmentedRail bool) (station, bool) {
	var row station
	data := h.outer
	if inner {
		data = h.liner
	}
	raw := sliceAt(data, s.X)
	for k, r := range s.Sides {
		if len(raw[k]) < 2 || r.Lip[2] <= r.Foot[2] || r.OuterLip[1] == 0 {
			return station{}, false
		}
		sign := float64(2*k - 1)
		low, high := r.Foot[2], r.Shoulder[2]
		if inner {
			low, high = r.InnerLow[2], r.InnerHigh[2]
		}
		if high-low < d*1e-4 {
			return station{}, false
		}
		start, stop := low, high
		if inner {
			start = s.Floor
			stop = max(high, r.Lip[2]) + d*.01
			if low-start > .7*(high-low) {
				// A port or trim has removed most of this parent section.
				// Bridge between supported neighbors instead of extending
				// its top sliver through the opposite wall.
				return station{}, false
			}
		}
		if stop <= start {
			return station{}, false
		}
		// Extrapolate only on the short uncovered ends of a measured profile.
		w0, w1 := widthAt(raw[k], low), widthAt(raw[k], high)
		at := func(z float64) float64 {
			if z < low {
				return w0 + (z-low)*(widthAt(raw[k], low+.35*(high-low))-w0)/(.35*(high-low))
			}
			if z > high {
				return w1 + (z-high)*(w1-widthAt(raw[k], high-.35*(high-low)))/(.35*(high-low))
			}
			return widthAt(raw[k], z)
		}
		// Lagrange interpolation at the interior thirds converted to Bernstein.
		a, b := at(start), at(stop)
		if inner {
			b = w1
		}
		c, e := at((2*start+stop)/3), at((start+2*stop)/3)
		y := [4]float64{a, 3*c - 1.5*e - 5*a/6 + b/3, 3*e - 1.5*c - 5*b/6 + a/3, b}
		g := guide{y, [4]float64{start, (2*start + stop) / 3, (start + 2*stop) / 3, stop}}
		if !inner {
			chosen, before, after := g.improve(at)
			if chosen != g {
				h.RefinedGuides++
			}
			h.InitialGuideP95Sum += before
			h.FinalGuideP95Sum += after
			g = chosen
		}
		for j, w := range g.w {
			w = max(w, d*.00035)
			z := g.z[j]
			row[k] = append(row[k], h.at(s.X, w*sign, z))
		}
		if !inner {
			z := max(stop+d*.0002, r.Lip[2])
			rmax := math.Abs(r.OuterLip[1])
			if rmax < w1 {
				rmax = w1
			}
			// Preserve a positive vertical derivative up to the shared end
			// caps. A horizontal final tangent collapses their Jacobian.
			// Solve a common pair of poles so the cubic reaches the
			// observed maximum width without bulging outside the envelope.
			control := lipControl(w1, rmax, rmax-.10*(z-stop))
			if !measuredRail && !segmentedRail {
				row[k] = append(row[k], h.at(s.X, sign*control, stop+.23*(z-stop)), h.at(s.X, sign*control, stop+.85*(z-stop)), h.at(s.X, sign*(rmax-.10*(z-stop)), z))
			} else {
				baseline := guide{[4]float64{g.w[3], control, control, rmax - .10*(z-stop)}, [4]float64{stop, stop + .23*(z-stop), stop + .85*(z-stop), z}}
				segs := append(railSegments(h.outer, s.X, k), railSegments(h.returns, s.X, k)...)
				segs = append(segs, railSegments(h.rim, s.X, k)...)
				var spans []guide
				var accepted bool
				var before, after float64
				if segmentedRail {
					q, ok, a, b := fitRail(baseline, segs, d)
					spans, accepted, before, after = q[:], ok, a, b
				} else {
					q, ok, a, b := fitRailSingle(baseline, segs, d)
					spans, accepted, before, after = []guide{q}, ok, a, b
				}
				if accepted {
					h.RefinedRails++
				}
				h.InitialRailP95Sum += before
				h.FinalRailP95Sum += after
				for _, span := range spans {
					for j := 1; j <= 3; j++ {
						row[k] = append(row[k], h.at(s.X, sign*span.w[j], span.z[j]))
					}
				}
			}
		}
	}
	return row, true
}

// Clamped longitudinal basis. The common control polygon on each side
// maintains monotone station order even at a steep transom or rising bow.
func smoothBasis(n int) ir.Basis {
	b := ir.Basis{Degree: 3}
	for i := 0; i <= n-3; i++ {
		m := 1
		if i == 0 || i == n-3 {
			m = 4
		}
		b.Knots = append(b.Knots, float64(i)/float64(n-3))
		b.Multiplicities = append(b.Multiplicities, m)
	}
	return b
}
func (b *builder) skin(key string, rows []station, section ir.Basis) ID {
	s := &ir.Skin{Travel: smoothBasis(len(rows)), Section: section}
	for i, row := range rows {
		for k, v := range row {
			var controls []ir.Handle
			for j, x := range v {
				controls = append(controls, ir.Handle{ID: ID(fmt.Sprintf("s%d-r%d-p%d", k, i, j)), Position: x})
			}
			s.Sides[k] = append(s.Sides[k], controls)
		}
	}
	return b.push(key, ir.Node{Kind: ir.SkinOp, Skin: s})
}
func sideBasis() ir.Basis {
	b := smoothBasis(sideControls)
	for i := range b.Knots {
		b.Knots[i] *= .8
	}
	b.Multiplicities[len(b.Knots)-1] = 3
	b.Knots = append(b.Knots, .825, .85, .975, 1)
	b.Multiplicities = append(b.Multiplicities, 3, 3, 3, 4)
	return b
}
func (p *part) construct(h hull) (ir.Graph, error) {
	var outer, inside, original []station
	var seeds, linerSeeds []Station
	for _, s := range h.Sections {
		if q, ok := h.sample(s, false, p.scale, p.measuredRail, p.segmentedRail); ok {
			outer = append(outer, q)
			seeds = append(seeds, s)
			if p.measuredRail && !p.segmentedRail && p.railStrength > 0 {
				// The baseline is computed using the same measured profile.
				// Do not double-count guide statistics.
				evidence := *h.ShellEvidence
				temp := h
				temp.ShellEvidence = &evidence
				if base, ok := temp.sample(s, false, p.scale, false, false); ok {
					original = append(original, base)
				}
			}
		}
		if q, ok := h.sample(s, true, p.scale, false, false); ok {
			inside = append(inside, q)
			linerSeeds = append(linerSeeds, s)
		}
	}
	if len(outer) < 12 || len(inside) < 8 {
		return ir.Graph{}, fmt.Errorf("insufficient paired sections (%d, %d)", len(outer), len(inside))
	}
	if p.measuredRail && !p.segmentedRail && p.railStrength > 0 && len(original) == len(outer) {
		regularizeRailDeltas(original, outer, p.railStrength)
		outer = original
	}
	b := newBuilder(p, "measured-shell")
	h.anchorEnds(outer, inside, p.scale)
	linerBasis := smoothBasis(4)
	section := ir.Basis{Degree: 3, Knots: []float64{0, .8, 1}, Multiplicities: []int{4, 3, 4}}
	if p.parentRail && p.fitBands(h, outer, seeds) {
		rays := solver.ProbeSurface(p.m.Pos, p.m.Idx)
		tree := p.m.Tree()
		p.transverseRail(h, tree, outer)
		p.fitEndWalls(h, outer, inside, rays)
		p.taperInside(h, tree, inside)
		if p.blendInside(h, rays, inside, linerSeeds) {
			linerBasis = ir.Basis{Degree: 3, Knots: []float64{0, .25, 1}, Multiplicities: []int{4, 3, 4}}
		}
		for k := range 2 {
			h.SideFits = append(h.SideFits, p.fitSide(h, tree, outer, k))
		}
		section = sideBasis()
	}
	if p.segmentedRail {
		section = ir.Basis{Degree: 3, Knots: []float64{0, .8, .85, .95, 1}, Multiplicities: []int{4, 3, 3, 3, 4}}
	}
	a := b.skin("outer", outer, section)
	tool := b.skin("inner", inside, linerBasis)
	body := b.boolean("shell", ir.CutOp, a, tool)
	body = b.enclosed(h, body)
	b.g.Questions = append(b.g.Questions, ir.Question{ID: p.id + "-rail", Feature: body, Status: "ambiguous", Summary: "Inspect the closures at both ends of the rail and the deck contact."})
	return b.finish(body, p.scale*1.5e-4, .20), nil
}

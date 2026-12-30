package solver

import (
	"math"
	"sort"
)

// CoaxialFillet is a source-measured meridional arc, distinct from the
// planar-cap tangent detector. Center's components are radius and axial
// coordinate relative to the seed axis. It represents an inferred surface
// of revolution, not a claim about the original CAD operation.
type CoaxialFillet struct {
	Flat                                         CircularFlatAudit
	AxisOrigin, Axis                             Vec
	ArcCenter                                    [2]float64
	Radius, Residual, SweepDegrees               float64
	Start, End                                   [2]float64
	Rows, StartVertices, EndVertices, NewAnchors int
	BudgetSkipped                                bool
}
type coaxSample struct {
	id          int
	h, r, angle float64
}
type coaxRing struct {
	h, r float64
	ids  []int
}

// fitOpenCircle does not close the measured arc as fitCircle2 does for a
// closed planar contour. The angular span and uniform direction checks
// prevent collinear runs from turning into effectively infinite-radius arcs.
func fitOpenCircle(p [][2]float64) (c [2]float64, r, e, turn float64, ok bool) {
	if len(p) < 5 {
		return
	}
	for _, a := range p {
		c[0] += a[0] / float64(len(p))
		c[1] += a[1] / float64(len(p))
	}
	var xx, xy, yy, bx, by, mean float64
	for _, a := range p {
		x, y := a[0]-c[0], a[1]-c[1]
		mean += (x*x + y*y) / float64(len(p))
	}
	for _, a := range p {
		x, y := a[0]-c[0], a[1]-c[1]
		z := (x*x + y*y - mean) / 2
		xx += x * x
		xy += x * y
		yy += y * y
		bx += x * z
		by += y * z
	}
	det := xx*yy - xy*xy
	if det <= 1e-10*xx*yy {
		return
	}
	dx, dy := (yy*bx-xy*by)/det, (xx*by-xy*bx)/det
	c[0] += dx
	c[1] += dy
	r = math.Sqrt(mean + dx*dx + dy*dy)
	if !finite(r) || r <= 0 {
		return
	}
	for i, a := range p {
		e = max(e, math.Abs(math.Hypot(a[0]-c[0], a[1]-c[1])-r))
		if i == 0 {
			continue
		}
		b := p[i-1]
		x, y, X, Y := b[0]-c[0], b[1]-c[1], a[0]-c[0], a[1]-c[1]
		dt := math.Atan2(x*Y-y*X, x*X+y*Y)
		if math.Abs(dt) < .005 || math.Abs(dt) > .65 || turn*dt < 0 {
			return
		}
		turn += dt
	}
	ok = true
	return
}

// coaxialFillets seeks complete, actually connected circular mesh rows on
// already discovered axes, then fits piecewise circular meridian arcs.
// This stage can discover cylinder-to-cylinder shoulder blends. It cannot
// discover an entirely unseeded axis or a non-revolution blend.
func coaxialFillets(P []Vec, F [][3]int, adj [][]int, seeds, coveredRings []CircularFillet, locked []bool, maxPins int, maxFlat, flatPercent float64, lean bool) ([]CoaxialFillet, int) {
	var out []CoaxialFillet
	count := 0
	for _, l := range locked {
		if l {
			count++
		}
	}
	for si, seed := range seeds {
		duplicate := false
		for _, a := range seeds[:si] {
			d := sub(seed.Center, a.Center)
			if math.Abs(dot(a.Axis, seed.Axis)) > .999999 && norm(sub(d, mul(a.Axis, dot(d, a.Axis)))) < .002*seed.RingRadius {
				duplicate = true
				break
			}
		}
		if duplicate {
			continue
		}
		// Bound cost even for huge models. This is deliberately source-structured.
		if len(P) > 600000 || si >= 24 {
			break
		}
		n := seed.Axis
		u, v := extrusionFrame(n)
		origin := seed.Center
		r0 := seed.RingRadius
		epsH, epsR := .0002*r0, .001*r0
		pts := make([]coaxSample, 0)
		for id, p := range P {
			d := sub(p, origin)
			x, y, h := dot(d, u), dot(d, v), dot(d, n)
			r := math.Hypot(x, y)
			if r > .12*r0 && r < 1.8*r0 {
				a := math.Atan2(y, x)
				if a < 0 {
					a += 2 * math.Pi
				}
				pts = append(pts, coaxSample{id, h, r, a})
			}
		}
		sort.Slice(pts, func(i, j int) bool {
			if pts[i].h != pts[j].h {
				return pts[i].h < pts[j].h
			}
			return pts[i].id < pts[j].id
		})
		rings := []coaxRing{}
		ringOf := make([]int, len(P))
		for i := range ringOf {
			ringOf[i] = -1
		}
		for i := 0; i < len(pts); {
			j := i + 1
			for j < len(pts) && pts[j].h-pts[i].h <= epsH {
				j++
			}
			row := pts[i:j]
			i = j
			if len(row) < 24 {
				continue
			}
			sort.Slice(row, func(i, j int) bool {
				if row[i].r != row[j].r {
					return row[i].r < row[j].r
				}
				return row[i].id < row[j].id
			})
			for a := 0; a < len(row); {
				b := a + 1
				for b < len(row) && row[b].r-row[a].r <= epsR {
					b++
				}
				cluster := row[a:b]
				a = b
				if len(cluster) < 24 {
					continue
				}
				sort.Slice(cluster, func(i, j int) bool {
					if cluster[i].angle != cluster[j].angle {
						return cluster[i].angle < cluster[j].angle
					}
					return cluster[i].id < cluster[j].id
				})
				gap := 0.
				for k, p := range cluster {
					q := cluster[(k+1)%len(cluster)]
					d := q.angle - p.angle
					if d < 0 {
						d += 2 * math.Pi
					}
					gap = max(gap, d)
				}
				if gap > .25 {
					continue
				}
				mark := map[int]bool{}
				for _, p := range cluster {
					mark[p.id] = true
				}
				supported := 0
				for _, p := range cluster {
					for _, q := range adj[p.id] {
						if mark[q] {
							supported++
							break
						}
					}
				}
				if supported*10 < len(cluster)*9 {
					continue
				}
				rg := coaxRing{}
				for _, p := range cluster {
					rg.h += p.h / float64(len(cluster))
					rg.r += p.r / float64(len(cluster))
					rg.ids = append(rg.ids, p.id)
					ringOf[p.id] = len(rings)
				}
				rings = append(rings, rg)
			}
		}
		if len(rings) > 10000 {
			continue
		}
		// A meridian chain follows source mesh adjacency instead of jumping to an
		// adjacent but disconnected cylinder. Require a unique dominant link.
		forward, backward := make([]int, len(rings)), make([]int, len(rings))
		for i := range rings {
			forward[i] = -1
			backward[i] = -1
		}
		for i, a := range rings {
			hist := map[int]int{}
			for _, p := range a.ids {
				seen := map[int]bool{}
				for _, q := range adj[p] {
					j := ringOf[q]
					if j < 0 || j == i || math.Abs(a.h-rings[j].h) <= epsH || seen[j] {
						continue
					}
					seen[j] = true
					hist[j]++
				}
			}
			bf, bb, sf, sb := 0, 0, 0, 0
			for j, k := range hist {
				if k*2 < min(len(a.ids), len(rings[j].ids)) {
					continue
				}
				if rings[j].h > a.h {
					if k > bf {
						sf = bf
						bf = k
						forward[i] = j
					} else {
						sf = max(sf, k)
					}
				} else {
					if k > bb {
						sb = bb
						bb = k
						backward[i] = j
					} else {
						sb = max(sb, k)
					}
				}
			}
			if sf*5 >= bf*4 {
				forward[i] = -1
			}
			if sb*5 >= bb*4 {
				backward[i] = -1
			}
		}
		for i := range rings {
			if forward[i] >= 0 && backward[forward[i]] != i {
				forward[i] = -1
			}
		}
		for i := range rings {
			if backward[i] >= 0 && forward[backward[i]] != i {
				backward[i] = -1
			}
		}
		for first := range rings {
			if backward[first] >= 0 {
				continue
			}
			chain := []int{}
			for i := first; i >= 0; i = forward[i] {
				chain = append(chain, i)
			}
			if len(chain) < 5 {
				continue
			}
			p := make([][2]float64, len(chain))
			for i, j := range chain {
				p[i] = [2]float64{rings[j].r, rings[j].h}
			}
			for i := 0; i+5 <= len(chain); {
				bestEnd := -1
				var bc [2]float64
				var br, be, bt float64
				// First five points establish a local hypothesis; progressively extend
				// until curvature changes, preserving distinct adjacent arc segments.
				for j := i + 5; j <= len(chain) && j <= i+96; j++ {
					c, r, e, t, ok := fitOpenCircle(p[i:j])
					if !ok || r < .001*r0 || r > .7*r0 || e > max(.006*r, .00035*r0) {
						break
					}
					if math.Abs(t) >= .6 && math.Abs(t) <= 2.1 {
						bestEnd = j
						bc, br, be, bt = c, r, e, t
					}
				}
				if bestEnd < 0 {
					i++
					continue
				}
				// Planar-cap blend already represented by the first detector: do not
				// register it a second time or allocate duplicate anchors.
				aa, zz := p[i], p[bestEnd-1]
				covered := false
				for _, s := range coveredRings {
					delta := sub(s.Center, origin)
					if math.Abs(dot(s.Axis, n)) < .999999 || norm(sub(delta, mul(n, dot(delta, n)))) > .002*r0 {
						continue
					}
					h := dot(delta, n)
					if math.Abs(zz[1]-h) < .05*s.FilletRadius && math.Abs(zz[0]-s.RingRadius) < .05*s.FilletRadius {
						covered = true
						break
					}
					if math.Abs(aa[1]-h) < .05*s.FilletRadius && math.Abs(aa[0]-s.RingRadius) < .05*s.FilletRadius {
						covered = true
						break
					}
				}
				if !covered {
					a, b := rings[chain[i]], rings[chain[bestEnd-1]]
					f := CoaxialFillet{AxisOrigin: origin, Axis: n, ArcCenter: bc, Radius: br, Residual: be, SweepDegrees: math.Abs(bt) * 180 / math.Pi, Start: aa, End: zz, Rows: bestEnd - i, StartVertices: len(a.ids), EndVertices: len(b.ids)}
					f.Flat.Source = coaxFlatMeasure(P, F, f)
					f.Flat.Requested = flatGoal(f.Flat.Source, maxFlat, flatPercent)
					ids := map[int]bool{}
					for _, rr := range []coaxRing{a, b} {
						for _, id := range rr.ids {
							if !locked[id] {
								ids[id] = true
							}
						}
					}
					// Preserve angularly regular source stations inside confirmed arcs.
					cols := max(16, min(96, int(math.Ceil(math.Pi/math.Acos(1-.0015*r0/max(a.r, b.r))))))
					steps := max(3, min(8, int(math.Ceil(math.Abs(bt)/(2*math.Acos(1-min(.0015*r0/br, .95)))))))
					cols = max(cols, segmentsForChord(max(a.r, b.r), 2*math.Pi, f.Flat.Requested))
					cols = min(256, cols)
					if lean {
						cols = max(16, cols/3)
					}
					steps = max(steps, segmentsForChord(br, math.Abs(bt), f.Flat.Requested))
					steps = min(16, steps)
					remaining := maxPins - count - len(ids)
					cols = min(cols, remaining/max(1, steps-1))
					if cols >= 12 {
						for k := 1; k < steps; k++ {
							j := i + int(math.Round(float64(bestEnd-1-i)*float64(k)/float64(steps)))
							rr := rings[chain[j]]
							// ring ids follow sorted azimuth; use actual circular angle to choose stations
							for m := 0; m < cols; m++ {
								id := rr.ids[int(float64(m)*float64(len(rr.ids))/float64(cols))]
								if !locked[id] {
									ids[id] = true
								}
							}
						}
					}
					if count+len(ids) <= maxPins {
						for id := range ids {
							locked[id] = true
						}
						f.NewAnchors = len(ids)
						count += len(ids)
					} else {
						f.BudgetSkipped = true
					}
					out = append(out, f)
				}
				i = bestEnd - 1 // allow adjoining arcs to share the transition ring
			}
		}
	}
	return out, count
}

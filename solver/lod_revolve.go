package solver

import (
	"math"
	"sort"
)

type lodPoint2 [2]float64

func lodSub2(a, b lodPoint2) lodPoint2    { return lodPoint2{a[0] - b[0], a[1] - b[1]} }
func lodCross2(a, b lodPoint2) float64    { return a[0]*b[1] - a[1]*b[0] }
func lodDistance2(a, b lodPoint2) float64 { d := lodSub2(a, b); return d[0]*d[0] + d[1]*d[1] }

type lodRevolveProfile struct {
	center, axis, u, v Vec
	points             []lodPoint2
	spread             float64
}

// A complete ring-like shell is eligible only if many independent radial
// sections support one star-shaped cross-section. This is a candidate, not a
// classifier-authorized replacement; the exported solid must win measured fit.
func lodFindRevolve(s Scan) *lodRevolveProfile {
	var center Vec
	sum := 0.
	for i := 0; i < len(s.Index); i += 3 {
		a, b, c := Vec(s.Position[3*s.Index[i]:3*s.Index[i]+3]), Vec(s.Position[3*s.Index[i+1]:3*s.Index[i+1]+3]), Vec(s.Position[3*s.Index[i+2]:3*s.Index[i+2]+3])
		w := norm(cross(sub(b, a), sub(c, a)))
		center = add(center, mul(add(add(a, b), c), w/3))
		sum += w
	}
	if sum <= 0 {
		return nil
	}
	center = mul(center, 1/sum)
	var cov [3][3]float64
	for i := 0; i < len(s.Index); i += 3 {
		a, b, c := Vec(s.Position[3*s.Index[i]:3*s.Index[i]+3]), Vec(s.Position[3*s.Index[i+1]:3*s.Index[i+1]+3]), Vec(s.Position[3*s.Index[i+2]:3*s.Index[i+2]+3])
		w := norm(cross(sub(b, a), sub(c, a)))
		for _, p := range []Vec{a, b, c} {
			d := sub(p, center)
			for j := range 3 {
				for k := range 3 {
					cov[j][k] += w * d[j] * d[k]
				}
			}
		}
	}
	eig := eigSym3Jacobi(cov)
	if eig[0].val <= 0 {
		return nil
	}
	candidates := []int{2, 0}
	var best *lodRevolveProfile
	for _, k := range candidates {
		j, l := (k+1)%3, (k+2)%3
		if math.Abs(eig[j].val-eig[l].val) > .18*max(eig[j].val, eig[l].val) {
			continue
		}
		axis := eig[k].vec
		u := eig[j].vec
		v := unit(cross(axis, u))
		if p := lodReadProfile(s, center, axis, u, v); p != nil && (best == nil || p.spread < best.spread) {
			best = p
		}
	}
	return best
}
func lodReadProfile(s Scan, center, axis, u, v Vec) *lodRevolveProfile {
	const sections = 24
	const dirs = 96
	zlo, zhi, rlo, rhi := math.Inf(1), math.Inf(-1), math.Inf(1), 0.
	local := make([]Vec, len(s.Position)/3)
	for i := range local {
		d := sub(Vec(s.Position[3*i:3*i+3]), center)
		q := Vec{dot(d, u), dot(d, v), dot(d, axis)}
		local[i] = q
		r := math.Hypot(q[0], q[1])
		rlo = min(rlo, r)
		rhi = max(rhi, r)
		zlo = min(zlo, q[2])
		zhi = max(zhi, q[2])
	}
	if rlo < .04*rhi || zhi-zlo < 1e-6 || rhi-rlo < 1e-6 {
		return nil
	}
	origin := lodPoint2{(rlo + rhi) / 2, (zlo + zhi) / 2}
	samples := make([][]float64, dirs)
	for k := range sections {
		angle := 2 * math.Pi * (float64(k) + .371) / sections
		ca, sa := math.Cos(angle), math.Sin(angle)
		side := make([]float64, len(local))
		rad := make([]float64, len(local))
		for i, q := range local {
			side[i] = -sa*q[0] + ca*q[1]
			rad[i] = ca*q[0] + sa*q[1]
		}
		var segments [][2]lodPoint2
		for i := 0; i < len(s.Index); i += 3 {
			var hit [3]lodPoint2
			n := 0
			for j := 0; j < 3; j++ {
				a, b := s.Index[i+j], s.Index[i+(j+1)%3]
				da, db := side[a], side[b]
				if (da > 0) == (db > 0) {
					continue
				}
				f := da / (da - db)
				hit[n] = lodPoint2{rad[a] + f*(rad[b]-rad[a]), local[a][2] + f*(local[b][2]-local[a][2])}
				n++
			}
			if n == 2 && hit[0][0] > 0 && hit[1][0] > 0 && lodDistance2(hit[0], hit[1]) > 1e-16 {
				segments = append(segments, [2]lodPoint2{hit[0], hit[1]})
			}
		}
		for j := range dirs {
			phi := 2 * math.Pi * float64(j) / dirs
			ray := lodPoint2{math.Cos(phi), math.Sin(phi)}
			var hits []float64
			for _, seg := range segments {
				a, b := lodSub2(seg[0], origin), lodSub2(seg[1], origin)
				d := lodSub2(b, a)
				den := lodCross2(ray, d)
				if math.Abs(den) < 1e-12 {
					continue
				}
				dist := lodCross2(a, d) / den
				t := lodCross2(a, ray) / den
				if dist > 0 && t >= -1e-9 && t <= 1+1e-9 {
					hits = append(hits, dist)
				}
			}
			// An isolated extra crossing on a tread groove may be tolerated, but
			// the median must have consistent support in the other sections.
			if len(hits) > 0 {
				sort.Float64s(hits)
				unique := hits[:1]
				for _, h := range hits[1:] {
					if h-unique[len(unique)-1] > 1e-7 {
						unique = append(unique, h)
					}
				}
				if len(unique)%2 == 1 && unique[len(unique)-1]-unique[0] < .6*(rhi-rlo) {
					samples[j] = append(samples[j], unique[len(unique)-1])
				}
			}
		}
	}
	p := &lodRevolveProfile{center: center, axis: axis, u: u, v: v}
	var spread []float64
	for j, h := range samples {
		if len(h) < sections/2 {
			return nil
		}
		sort.Float64s(h)
		d := h[len(h)/2]
		spread = append(spread, h[len(h)*9/10]-h[len(h)/10])
		a := 2 * math.Pi * float64(j) / dirs
		pt := lodPoint2{origin[0] + d*math.Cos(a), origin[1] + d*math.Sin(a)}
		if pt[0] <= 0 {
			return nil
		}
		p.points = append(p.points, pt)
	}
	sort.Float64s(spread)
	p.spread = spread[len(spread)*9/10] / (2 * rhi)
	if p.spread > .075 {
		return nil
	}
	return p
}
func lodProfileSimplify(points []lodPoint2, count int) []lodPoint2 {
	a := append([]lodPoint2(nil), points...)
	for len(a) > count {
		best := math.Inf(1)
		idx := 0
		for i, p := range a {
			prev, next := a[(i+len(a)-1)%len(a)], a[(i+1)%len(a)]
			q, d := lodSub2(p, prev), lodSub2(next, prev)
			n := d[0]*d[0] + d[1]*d[1]
			if n < 1e-15 {
				continue
			}
			t := max(0., min(1., (q[0]*d[0]+q[1]*d[1])/n))
			err := lodDistance2(p, lodPoint2{prev[0] + t*d[0], prev[1] + t*d[1]})
			if err < best {
				best = err
				idx = i
			}
		}
		a = append(a[:idx], a[idx+1:]...)
	}
	return a
}
func (p *lodRevolveProfile) mesh(stations, profile int, balanced bool) Mesh {
	curve := lodProfileSimplify(p.points, profile)
	factor := 1.0
	if balanced {
		factor = 2 / (1 + math.Cos(math.Pi/float64(stations)))
	}
	var P []Vec
	var F [][3]int
	for _, q := range curve {
		for i := range stations {
			a := 2 * math.Pi * float64(i) / float64(stations)
			P = append(P, add(p.center, add(mul(p.axis, q[1]), mul(add(mul(p.u, math.Cos(a)), mul(p.v, math.Sin(a))), q[0]*factor))))
		}
	}
	for j := range profile {
		for i := range stations {
			a, b := j*stations+i, j*stations+(i+1)%stations
			c, d := ((j+1)%profile)*stations+i, ((j+1)%profile)*stations+(i+1)%stations
			F = append(F, [3]int{a, b, d}, [3]int{a, d, c})
		}
	}
	m := compact(P, F)
	if vol, _ := signedVolumeArea(m.Position, m.Index); vol < 0 {
		for i := 0; i < len(m.Index); i += 3 {
			m.Index[i+1], m.Index[i+2] = m.Index[i+2], m.Index[i+1]
		}
	}
	return m
}

// A capped cylinder or cone may use the existing analytic recognizer. Require
// complete surface coverage, including the two measured caps, before replay.
type lodCappedPrimitive struct {
	side  PrimitiveRegion
	phase float64
}

func lodFindCappedPrimitive(base Mesh) *lodCappedPrimitive {
	s := Scan{Position: base.Position, Index: base.Index}
	goal := IntrinsicExtent(s) * primitiveDefaultRelativeTolerance
	if goal <= 0 {
		return nil
	}
	probe := DetectAnalyticPrimitives(base, primitiveGroupAngleDeg, goal)
	for _, side := range probe.Regions {
		if (side.Kind != "cylinder" && side.Kind != "cone") || side.Orientation != 1 || side.AngularCoverage < 330 {
			continue
		}
		caps, ok, _ := primClosedCaps(s, side, probe.Regions, goal)
		if !ok || side.Area+caps[0].Area+caps[1].Area < probe.TotalArea*(1-1e-7) {
			continue
		}
		phase, ok := primSeedPhase(s, side)
		if ok {
			return &lodCappedPrimitive{side, phase}
		}
	}
	return nil
}
func (p *lodCappedPrimitive) mesh(stations int, balanced bool) Mesh {
	if stations < 3 {
		return Mesh{}
	}
	side := p.side
	if balanced {
		factor := 2 / (1 + math.Cos(math.Pi/float64(stations)))
		side.RadiusAtOrigin *= factor
		side.Slope *= factor
	}
	r := primMaxRadius(side)
	a := math.Pi / (float64(stations) - .5)
	m, _, ok := primReplay(side, 2*r*math.Sin(a), r*(1-math.Cos(a)), true, p.phase, 2*math.Pi)
	if !ok {
		return Mesh{}
	}
	return m
}

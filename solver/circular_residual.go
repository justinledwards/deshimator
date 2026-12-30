package solver

import "math"

type circSeg struct {
	start, turn float64
	a, b        [2]float64
}

var circResidualFractions = []float64{.0033, .0167, .131, .317, .503, .731, .971}

func circDot2(a, b [2]float64) float64  { return a[0]*b[0] + a[1]*b[1] }
func circDist2(a, b [2]float64) float64 { return math.Hypot(a[0]-b[0], a[1]-b[1]) }

func circleSectionSegs(P []Vec, F [][3]int, c, n Vec, h, r, band float64) ([]circSeg, bool) {
	u, v := extrusionFrame(n)
	var segs []circSeg
	for _, f := range F {
		var ht [3]float64
		for i, id := range f {
			ht[i] = dot(sub(P[id], c), n) - h
		}
		if min(ht[0], ht[1], ht[2]) >= 0 || max(ht[0], ht[1], ht[2]) <= 0 {
			continue
		}
		var pts [2][2]float64
		cnt := 0
		for i := 0; i < 3; i++ {
			j := (i + 1) % 3
			if ht[i]*ht[j] >= 0 {
				continue
			}
			t := ht[i] / (ht[i] - ht[j])
			p := sub(add(P[f[i]], mul(sub(P[f[j]], P[f[i]]), t)), c)
			if cnt < 2 {
				pts[cnt] = [2]float64{dot(p, u), dot(p, v)}
			}
			cnt++
		}
		if cnt != 2 {
			continue
		}
		a, b := pts[0], pts[1]
		if math.Abs(math.Hypot(a[0], a[1])-r) > band || math.Abs(math.Hypot(b[0], b[1])-r) > band {
			continue
		}
		turn := math.Atan2(a[0]*b[1]-a[1]*b[0], a[0]*b[0]+a[1]*b[1])
		if math.Abs(turn) < 1e-9 || math.Abs(turn) > .8 {
			continue
		}
		if turn < 0 {
			a, b = b, a
			turn = -turn
		}
		phi := math.Atan2(a[1], a[0])
		if phi < 0 {
			phi += 2 * math.Pi
		}
		segs = append(segs, circSeg{phi, turn, a, b})
	}
	if len(segs) < 8 {
		return nil, false
	}
	// insertion sort deterministic
	for i := 1; i < len(segs); i++ {
		x := segs[i]
		j := i - 1
		for j >= 0 && (segs[j].start > x.start || segs[j].start == x.start && segs[j].turn > x.turn) {
			segs[j+1] = segs[j]
			j--
		}
		segs[j+1] = x
	}
	total := 0.0
	for _, s := range segs {
		total += s.turn
	}
	if math.Abs(total-2*math.Pi) > .035 {
		return nil, false
	}
	canMerge := func(a, b circSeg) bool {
		if circDist2(a.b, b.a) > max(1e-7*r, 2e-7) {
			return false
		}
		x := [2]float64{a.b[0] - a.a[0], a.b[1] - a.a[1]}
		y := [2]float64{b.b[0] - b.a[0], b.b[1] - b.a[1]}
		xd, yd := math.Hypot(x[0], x[1]), math.Hypot(y[0], y[1])
		return xd > 0 && yd > 0 && circDot2(x, y)/(xd*yd) > .999999
	}
	var merged []circSeg
	for _, s := range segs {
		if len(merged) > 0 && canMerge(merged[len(merged)-1], s) {
			merged[len(merged)-1].turn += s.turn
			merged[len(merged)-1].b = s.b
		} else {
			merged = append(merged, s)
		}
	}
	if len(merged) > 1 && canMerge(merged[len(merged)-1], merged[0]) {
		merged[len(merged)-1].turn += merged[0].turn
		merged[len(merged)-1].b = merged[0].b
		merged = merged[1:]
	}
	return merged, true
}

func circRadial(segs []circSeg, r, theta float64) (actual, predicted float64, ok bool) {
	hits := 0
	for _, s := range segs {
		t := math.Mod(theta-s.start, 2*math.Pi)
		if t < 0 {
			t += 2 * math.Pi
		}
		if t > s.turn+1e-9 {
			continue
		}
		ux, uy := math.Cos(theta), math.Sin(theta)
		dx, dy := s.b[0]-s.a[0], s.b[1]-s.a[1]
		det := dx*uy - dy*ux
		if math.Abs(det) < 1e-15 {
			continue
		}
		frac := (s.a[1]*ux - s.a[0]*uy) / det
		if frac < -1e-8 || frac > 1+1e-8 {
			continue
		}
		px, py := s.a[0]+frac*dx, s.a[1]+frac*dy
		actual = px*ux + py*uy
		expected := r * math.Cos(s.turn/2) / math.Cos(t-s.turn/2)
		predicted = expected - r
		hits++
		if hits > 1 {
			return 0, 0, false
		}
	}
	return actual, predicted, hits == 1
}

func circResidualP95(v []float64) float64 {
	if len(v) == 0 {
		return math.Inf(1)
	}
	cp := append([]float64(nil), v...)
	// small insertion sort deterministic
	for i := 1; i < len(cp); i++ {
		x := cp[i]
		j := i - 1
		for j >= 0 && cp[j] > x {
			cp[j+1] = cp[j]
			j--
		}
		cp[j+1] = x
	}
	return cp[int(math.Ceil(.95*float64(len(cp))))-1]
}

// circularResidualAudit measures independent signed chord-corrected residual
// between the source patch and the structured output candidate at the seven
// frozen section fractions. It returns complete section count, residual P95
// and max over covered rays (normalized coordinates).
func circularResidualAudit(P, Pout []Vec, F, FoutF [][3]int, kind string, f CircularFillet, cf CoaxialFillet) (complete int, resP95, resMax float64, ok bool) {
	origin := f.Center
	axis := f.Axis
	rf := f.FilletRadius
	if kind == "coaxial" {
		origin, axis, rf = cf.AxisOrigin, cf.Axis, cf.Radius
	}
	var allRes []float64
	resMax = 0
	for _, frac := range circResidualFractions {
		var h, r float64
		if kind == "cap" {
			hh := frac * rf
			h = -hh
			r = f.RingRadius + float64(f.RadialSign)*math.Sqrt(max(0, 2*rf*hh-hh*hh))
		} else {
			h = cf.Start[1] + (cf.End[1]-cf.Start[1])*frac
			sign := 1.0
			if (cf.Start[0]+cf.End[0])/2 < cf.ArcCenter[0] {
				sign = -1
			}
			r = cf.ArcCenter[0] + sign*math.Sqrt(max(0, rf*rf-(h-cf.ArcCenter[1])*(h-cf.ArcCenter[1])))
		}
		band := .24 * rf
		sSeg, okS := circleSectionSegs(P, F, origin, axis, h, r, band)
		oSeg, okO := circleSectionSegs(Pout, FoutF, origin, axis, h, r, band)
		if !okS || !okO {
			continue
		}
		complete++
		for i := 0; i < 720; i++ {
			th := (float64(i) + .317) * 2 * math.Pi / 720
			sa, sp, ok1 := circRadial(sSeg, r, th)
			oa, op, ok2 := circRadial(oSeg, r, th)
			if !ok1 || !ok2 {
				continue
			}
			diff := oa - sa
			pred := op - sp
			rv := math.Abs(diff - pred)
			allRes = append(allRes, rv)
			resMax = max(resMax, rv)
		}
	}
	if complete != len(circResidualFractions) || len(allRes) == 0 {
		return complete, math.Inf(1), math.Inf(1), false
	}
	resP95 = circResidualP95(allRes)
	return complete, resP95, resMax, true
}

package solve

import (
	"math"
	"sort"
)

// A cut through the original indexed surface. s increases along the
// contour, from the parent side towards the outer rim and across the top.
// Width is unsigned in the detected travel frame. No label ends a trace.
type runPoint struct {
	s    float64
	p    V
	face int
}
type profileRun []runPoint

func (q profileRun) at(s float64) V {
	i := sort.Search(len(q), func(i int) bool { return q[i].s >= s })
	if i == 0 {
		return q[0].p
	}
	if i == len(q) {
		return q[i-1].p
	}
	a, b := q[i-1], q[i]
	return add(a.p, mul(sub(b.p, a.p), (s-a.s)/(b.s-a.s)))
}
func (q profileRun) tangent(s, step float64) V {
	return unit(sub(q.at(s+step), q.at(s-step)))
}
func traceWall(f frame, traces []sectionTrace, seed Rail, k int) profileRun {
	height := seed.Lip[2] - seed.Shoulder[2]
	if height <= 0 {
		return nil
	}
	level := seed.Lip[2] - .5*height
	sign := float64(2*k - 1)
	var path sectionTrace
	var start int
	var pivot V
	dir := 1
	best := math.Inf(1)
	local := func(a V) V { v := f.local(a); return V{0, v[1] * sign, v[2]} }
	for _, tr := range traces {
		for i := range tr.Faces {
			j := (i + 1) % len(tr.Points)
			a, b := local(tr.Points[i]), local(tr.Points[j])
			if (a[2] > level) == (b[2] > level) {
				continue
			}
			v := add(a, mul(sub(b, a), (level-a[2])/(b[2]-a[2])))
			err := math.Abs(v[1] - sign*seed.OuterLip[1])
			if err >= best || err > height || v[1] <= 0 {
				continue
			}
			dir = 1
			start = i
			if a[2] > b[2] {
				dir = -1
				start = j
			}
			pivot, best, path = v, err, tr
		}
	}
	n := len(path.Points)
	if n < 3 {
		return nil
	}
	var q profileRun
	for _, advance := range []int{-1, 1} {
		p := pivot
		s := 0.
		for j := range n {
			idx := start + j*dir*advance
			if advance > 0 {
				idx += dir
			}
			if !path.Closed && (idx < 0 || idx >= n) {
				break
			}
			idx = (idx + n) % n
			a := local(path.Points[idx])
			ds := norm(sub(a, p))
			if ds <= height*1e-10 {
				continue
			}
			s += ds * float64(advance)
			face := idx
			if advance*dir > 0 {
				face = (idx + n - 1) % n
			}
			if face >= len(path.Faces) {
				break
			}
			q = append(q, runPoint{s, a, path.Faces[face]})
			p = a
			if math.Abs(s) > 3*height {
				break
			}
		}
	}
	sort.Slice(q, func(i, j int) bool { return q[i].s < q[j].s })
	return q
}

// The three sharp vertices are the intersections of the side, the ledge,
// the outer rail and the top. Limits are the measured tangent run ends.
// Work in section arc length so a ledge can be horizontal or even overhang.
type railFit struct {
	Sharp                     [3]V
	Limits                    [5]V
	Poles                     [13]V
	WallLength, HeldOut, Peak float64
	Triangles                 int
}

func intersection(a, u, b, v V) (V, bool) {
	det := u[1]*v[2] - u[2]*v[1]
	if math.Abs(det) < .05 {
		return V{}, false
	}
	return add(a, mul(u, ((b[1]-a[1])*v[2]-(b[2]-a[2])*v[1])/det)), true
}
func cubic(c []V, t float64) V {
	u := 1 - t
	return add(add(mul(c[0], u*u*u), mul(c[1], 3*t*u*u)), add(mul(c[2], 3*t*t*u), mul(c[3], t*t*t)))
}

// Tangent-constrained least squares. Control lengths are bounded by
// section arc length, never the size of the whole part.
func blend(q profileRun, a, b float64, u, v V) [4]V {
	x, y := q.at(a), q.at(b)
	var aa, ab, bb, al, bl float64
	for j := 1; j < 16; j++ {
		t := float64(j) / 16
		s := 1 - t
		left, right := mul(u, 3*s*s*t), mul(v, -3*s*t*t)
		r := sub(q.at(a+t*(b-a)), add(mul(x, s*s*(s+3*t)), mul(y, t*t*(t+3*s))))
		aa += dot(left, left)
		ab += dot(left, right)
		bb += dot(right, right)
		al += dot(left, r)
		bl += dot(right, r)
	}
	det := aa*bb - ab*ab
	bound := func(r float64) float64 { return min(.58*(b-a), max(.13*(b-a), r/det)) }
	return [4]V{x, add(x, mul(u, bound(al*bb-bl*ab))), sub(y, mul(v, bound(bl*aa-al*ab))), y}
}
func parentRail(q profileRun, height float64) (railFit, bool) {
	var fit railFit
	if len(q) < 8 || height <= 0 {
		return fit, false
	}
	step := height / 120
	tangent := func(i int) V { return q.tangent(float64(i)*step, 2*step) }
	pos := func(i int) V { return q.at(float64(i) * step) }
	// Group consecutive triangle crossings whose secants agree. A sustained
	// tangent is evidence even if the triangles belong to different labels.
	lo, hi := 0, 0
	for center := -18; center <= 32; center += 3 {
		d := tangent(center)
		if d[2] < .66 {
			continue
		}
		i, j := center, center
		for i > -106 && dot(tangent(i-1), d) > .9985 {
			i--
		}
		for j < 125 && dot(tangent(j+1), d) > .9985 {
			j++
		}
		if j-i > hi-lo {
			lo, hi = i, j
		}
	}
	if hi-lo < 31 || hi < 10 || lo > 15 {
		return fit, false
	}
	wall := unit(sub(pos(hi), pos(lo)))
	// The ledge lies between two curvature reversals. Find the run
	// nearest the first reversal and exclude the upper rim's return.
	peak := lo
	for j := lo - 1; j >= lo-58; j-- {
		if tangent(j)[1] > tangent(peak)[1] {
			peak = j
		}
	}
	if peak >= lo-2 || tangent(peak)[1] < .6 || dot(wall, tangent(peak)) > .91 {
		return fit, false
	}
	first, last := peak, peak
	for first > peak-24 && dot(tangent(first-1), tangent(peak)) > .997 {
		first--
	}
	for last < lo-2 && dot(tangent(last+1), tangent(peak)) > .997 {
		last++
	}
	mid := (first + last) / 2
	// Stable generator on the lower side. Use its continuation to the
	// ledge, rather than the last face in the initial freeform group.
	bottom := first - 3
	for bottom > first-45 && dot(tangent(bottom), tangent(bottom-6)) < .999 {
		bottom--
	}
	top := hi + 3
	for top < hi+60 && tangent(top)[1] > -.999 {
		top++
	}
	if bottom <= first-45 || top >= hi+60 || float64(top)*step > q[len(q)-1].s || float64(bottom)*step < q[0].s {
		return fit, false
	}
	side := tangent(bottom - 3)
	ledge := tangent(mid)
	if side[2] < .47 || dot(side, ledge) > .93 || tangent(top)[1] > -.99 {
		return fit, false
	}
	end := V{0, -1, 0}
	idx := [5]int{bottom, mid, lo, hi, top}
	for i, j := range idx {
		fit.Limits[i] = pos(j)
	}
	for i, pair := range [][2]int{{0, 1}, {1, 2}, {3, 4}} {
		dirs := [4]V{side, ledge, wall, end}
		a, b := fit.Limits[pair[0]], fit.Limits[pair[1]]
		sharp, ok := intersection(a, dirs[i], b, dirs[i+1])
		if !ok || norm(sub(a, sharp))+norm(sub(b, sharp)) > 2.5*norm(sub(a, b)) {
			return fit, false
		}
		fit.Sharp[i] = sharp
	}
	// Give the cap a small positive terminal derivative so the ruled end
	// closure remains regular. The end position is still on the trace.
	dirs := [5]V{side, ledge, wall, wall, unit(V{0, -1, .075})}
	var errors []float64
	for j := range 4 {
		a, b := float64(idx[j])*step, float64(idx[j+1])*step
		if b <= a+step {
			return fit, false
		}
		c := blend(q, a, b, dirs[j], dirs[j+1])
		if j == 2 {
			c[1] = add(c[0], mul(sub(c[3], c[0]), 1./3))
			c[2] = add(c[0], mul(sub(c[3], c[0]), 2./3))
		}
		copy(fit.Poles[j*3:], c[:])
		for i := range 16 {
			t := (float64(i) + .5) / 16
			errors = append(errors, norm(sub(cubic(c[:], t), q.at(a+(b-a)*t))))
		}
	}
	fit.HeldOut = quantile(errors, .95)
	fit.Peak = quantile(errors, 1)
	fit.WallLength = norm(sub(pos(hi), pos(lo)))
	faces := make(map[int]bool)
	for _, v := range q {
		if v.s >= float64(bottom)*step && v.s <= float64(top)*step {
			faces[v.face] = true
		}
	}
	fit.Triangles = len(faces)
	return fit, fit.HeldOut < height*.018 && fit.Peak < height*.04
}

// Embed the old return in the new basis exactly. Terminal x handles are
// subdivided as well, preserving the original closure carrier.
func fourSpans(old []V) []V {
	out := make([]V, 16)
	copy(out, old[:4])
	for k := range 3 {
		g := guide{w: [4]float64{old[3][k], old[4][k], old[5][k], old[6][k]}}
		x, y := splitBezier(g, .25)
		a, b := splitBezier(x, .5)
		c, d := splitBezier(y, 5./6)
		for j, v := range []guide{a, b, c, d} {
			for i, w := range v.w {
				out[3+3*j+i][k] = w
			}
		}
	}
	return out
}

func (p *part) fitBands(h hull, rows []station, seeds []Station) bool {
	n := len(rows)
	net := make([]station, n)
	confidence := make([][2]float64, n)
	levels := make([]float64, n)
	for i, s := range seeds {
		levels[i] = dot(h.o, h.u) + s.X
	}
	cuts, err := sectionBatch(p.m, h.u, levels)
	if err != nil {
		return false
	}
	supported := 0
	for i, s := range seeds {
		for k, r := range s.Sides {
			net[i][k] = fourSpans(rows[i][k])
			if cuts[i].Err != nil {
				continue
			}
			q := traceWall(h.frame, cuts[i].Traces, r, k)
			f, ok := parentRail(q, r.Lip[2]-r.Shoulder[2])
			if !ok {
				continue
			}
			h.Fits = append(h.Fits, railEvidence{X: s.X, Side: k, Fit: f})
			sign := float64(2*k - 1)
			c := net[i][k]
			for j, v := range f.Poles {
				a := h.local(c[j+3])
				c[j+3] = h.at(a[0], sign*v[1], v[2])
			}
			// The parent may have ended at a label boundary inside an otherwise
			// uninterrupted side. Continue its tangent to the measured trim.
			prev := rows[i][k]
			last := sub(prev[3], prev[2])
			dt := dot(sub(c[3], prev[3]), last) / max(1e-30, 3*dot(last, last))
			if math.Abs(dt) > .25 {
				continue
			}
			confidence[i][k] = 1
			supported++
			c[1] = add(prev[0], mul(sub(prev[1], prev[0]), 1+dt))
			c[2] = add(prev[2], mul(sub(prev[2], prev[1]), 2*dt))
		}
	}
	if supported < n/2 {
		return false
	}
	// Interpolate short gaps in a guide, but never cross a long unsupported
	// run. A confidence ramp recovers exactly the old terminal controls.
	for k := range 2 {
		for i := 1; i < n-1; i++ {
			if confidence[i][k] > 0 {
				continue
			}
			a, b := i-1, i+1
			for a > 0 && confidence[a][k] == 0 {
				a--
			}
			for b < n-1 && confidence[b][k] == 0 {
				b++
			}
			if b-a > 3 || confidence[a][k] == 0 || confidence[b][k] == 0 {
				continue
			}
			t := (seeds[i].X - seeds[a].X) / (seeds[b].X - seeds[a].X)
			for j := 3; j < len(net[i][k]); j++ {
				pt := add(mul(net[a][k][j], 1-t), mul(net[b][k][j], t))
				net[i][k][j] = pt
			}
			confidence[i][k] = 1
		}
		for i := range n {
			w := 0.
			for j := max(0, i-2); j <= min(n-1, i+2); j++ {
				w += confidence[j][k] * (3 - math.Abs(float64(j-i))) / 9
			}
			w *= confidence[i][k] * min(1, float64(min(i, n-1-i))/3)
			old := fourSpans(rows[i][k])
			for j := 1; j < len(old); j++ {
				old[j] = add(old[j], mul(sub(net[i][k][j], old[j]), w))
			}
			rows[i][k] = old
		}
	}
	h.followRim(rows)
	return true
}

// Fit longitudinal controls to the observed strip, not just the sections.
// An interior uniform cubic knot averages three rows with weights 1:4:1.
// Remove that bias along the transverse normal, in two bounded Jacobi steps.
func (h hull) followRim(rows []station) {
	n := len(rows)
	for k := range 2 {
		for j := 3; j < len(rows[0][k]); j++ {
			target := make([]V, n)
			for i, s := range rows {
				target[i] = s[k][j]
			}
			for range 2 {
				deltas := make([]V, n)
				for i := 2; i < n-2; i++ {
					a, b := target[i-1], target[i+1]
					x := target[i]
					s := sub(b, a)
					if dot(s, h.u) <= 0 {
						continue
					}
					mean := mul(add(add(rows[i-1][k][j], rows[i+1][k][j]), mul(rows[i][k][j], 4)), 1./6)
					diff := sub(x, mean)
					d := sub(diff, mul(s, dot(diff, h.u)/dot(s, h.u)))
					if norm(d) < .08*norm(s) {
						deltas[i] = d
					}
				}
				for i, d := range deltas {
					rows[i][k][j] = add(rows[i][k][j], d)
				}
			}
		}
	}
	// At a narrowing end the top can run beyond the side parent. Bound
	// the extension by the observed width of the returning strip. Never
	// shrink a broad end or collapse the last two rails to a single vertex.
	for _, end := range []int{0, n - 1} {
		x := h.local(rows[end][0][3])[0]
		xTip := h.local(rows[end][0][len(rows[end][0])-1])[0]
		// The outer envelope of a broad transom is not a longitudinal
		// guide. Its normal turns across travel, so applying that
		// envelope to every control makes the shared end cap fold.
		if math.Max(math.Abs(h.local(rows[end][0][3])[1]), math.Abs(h.local(rows[end][1][3])[1])) >= 2*math.Abs(xTip-x) {
			continue
		}
		for _, s := range rows {
			for j := 4; j < len(s[0]); j++ {
				xj := h.local(s[0][j])[0]
				if (xj-x)*(xTip-x) <= 0 {
					continue
				}
				cut := sliceAt(h.rim, x+.99*(xj-x))
				for k := range 2 {
					p := h.local(s[k][j])
					width := 0.
					for _, v := range cut[k] {
						width = max(width, math.Abs(v[1]))
					}
					if width > 0 && width < math.Abs(p[1]) {
						s[k][j] = h.at(p[0], math.Copysign(width, p[1]), p[2])
					}
				}
			}
		}
	}
}

type railEvidence struct {
	X    float64
	Side int
	Fit  railFit
}

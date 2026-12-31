package solve

import (
	"fmt"
	"math"
	"sort"
	"sync"

	ir "deshimator/research/cadir"
	"deshimator/solver"
	mf "meshfeatures"
)

type Score struct {
	Count       int
	RelativeRMS float64
}
type PatternEvidence struct {
	Axis, Origin   V
	Radius         float64
	Supports, Rows int
	Scores         []Score
	Ends           []Pocket
	Reason         string
}
type Pocket struct {
	Count        int
	Phase, Depth float64
}
type frame struct{ o, u, v, n V }

func (f frame) at(x, y, z float64) V {
	return add(f.o, add(mul(f.n, z), add(mul(f.u, x), mul(f.v, y))))
}
func (f frame) local(p V) V { q := sub(p, f.o); return V{dot(f.u, q), dot(f.v, q), dot(f.n, q)} }

func coaxial(r *mf.Report) (frame, int) {
	var rows []mf.Region
	for _, a := range r.Regions {
		if (a.Surface == "cylinder" || a.Surface == "cone") && a.Model != nil && a.Model.Sweep > 350 {
			rows = append(rows, a)
		}
	}
	sort.SliceStable(rows, func(i, j int) bool { return rows[i].Area > rows[j].Area })
	var best []mf.Region
	weight := 0.
	for _, a := range rows {
		var group []mf.Region
		total := 0.
		for _, b := range rows {
			d := V(a.Model.Axis)
			if math.Abs(dot(d, V(b.Model.Axis))) > .9999 && norm(cross(sub(V(a.Model.Origin), V(b.Model.Origin)), d)) <= a.Model.Radius*.006 {
				total += b.Area
				group = append(group, b)
			}
		}
		if total > weight {
			weight = total
			best = group
		}
	}
	if len(best) < 2 || weight < .1*r.Area {
		return frame{}, 0
	}
	d := V(best[0].Model.Axis)
	imax := 0
	for j := 1; j < 3; j++ {
		if math.Abs(d[j]) > math.Abs(d[imax]) {
			imax = j
		}
	}
	if d[imax] < 0 {
		d = mul(d, -1)
	}
	var o, n V
	for _, a := range best {
		x := V(a.Model.Axis)
		n = add(n, mul(x, math.Copysign(a.Area, dot(x, d))))
		o = add(o, mul(V(a.Model.Origin), a.Area/weight))
	}
	n = unit(n)
	u, v := basis(n)
	return frame{o, u, v, n}, len(best)
}

func interpolate(row []float64, t float64) float64 {
	j := int(math.Floor(t))
	f := t - float64(j)
	j %= len(row)
	return row[j]*(1-f) + row[(j+1)%len(row)]*f
}
func periodicity(depth [][]float64, r float64) ([]Score, int) {
	var varying [][]float64
	total := 0.
	for _, row := range depth {
		v := make([]float64, len(row))
		m := median(row)
		sum, sq := 0., 0.
		for j, x := range row {
			q := x - m
			v[j] = q
			sum += q
			sq += q * q
		}
		n := float64(len(v))
		if sq/n-sum*sum/(n*n) > math.Pow(.0033*r, 2) {
			varying = append(varying, v)
			total += sq
		}
	}
	if len(varying) == 0 {
		return nil, 0
	}
	var scores []Score
	for count := 2; count <= 16; count++ {
		e := 0.
		for _, v := range varying {
			shift := float64(len(v)) / float64(count)
			for j, x := range v {
				z := x - interpolate(v, float64(j)+shift)
				e += z * z
			}
		}
		scores = append(scores, Score{count, math.Sqrt(e / total)})
	}
	sort.SliceStable(scores, func(i, j int) bool { return scores[i].RelativeRMS < scores[j].RelativeRMS })
	return scores, len(varying)
}

type sector struct {
	shape                          [][]float64
	base                           []float64
	step, angle, phase, peak, x, y float64
}

func (s *sector) sample(x, y float64) float64 {
	r := math.Hypot(x, y)/s.step - .5
	i := int(math.Floor(r))
	if i < 0 || i >= len(s.shape)-1 {
		return 0
	}
	a := math.Mod(math.Atan2(y, x), s.angle)
	if a < 0 {
		a += s.angle
	}
	q := float64(len(s.shape[i])) * a / s.angle
	t := r - float64(i)
	return interpolate(s.shape[i], q)*(1-t) + interpolate(s.shape[i+1], q)*t
}
func fold(depth [][]float64, count int, radius float64) (sector, error) {
	n := len(depth[0])
	period := int(math.Round(float64(n) / float64(count)))
	s := sector{angle: 2 * math.Pi / float64(count), step: radius / float64(len(depth))}
	cs, sn, total := 0., 0., 0.
	for i, v := range depth {
		row := make([]float64, period)
		for j := range row {
			w := make([]float64, count)
			for k := range w {
				w[k] = interpolate(v, (float64(k)+float64(j)/float64(period))*float64(n)/float64(count))
			}
			row[j] = median(w)
		}
		base := quantile(row, .1)
		s.base = append(s.base, base)
		for j := range row {
			row[j] -= base
			weight := max(0, row[j]-.02*radius) * (float64(i) + .5)
			a := 2 * math.Pi * float64(j) / float64(period)
			cs += weight * math.Cos(a)
			sn += weight * math.Sin(a)
			total += weight
		}
		s.shape = append(s.shape, row)
	}
	if total <= 0 || math.Hypot(cs, sn) < .2*total {
		return s, fmt.Errorf("no isolated pocket in sector")
	}
	s.phase = math.Atan2(sn, cs) / float64(count)
	for i, row := range s.shape {
		for j, h := range row {
			a := s.angle * float64(j) / float64(period)
			a += s.angle * math.Round((s.phase-a)/s.angle)
			w := max(0, h-.02*radius) * math.Pow(float64(i)+.5, 2) * s.step / total
			s.x += w * math.Cos(a)
			s.y += w * math.Sin(a)
		}
	}
	s.peak = s.sample(s.x, s.y)
	if s.peak < .032*radius || s.peak >= .259*radius {
		return s, fmt.Errorf("unresolved pocket floor, possibly through")
	}
	return s, nil
}
func (s sector) contour(f frame, z, level float64, n int) ([]V, error) {
	var ps []V
	for k := 0; k < n; k++ {
		v, u := math.Sincos(2 * math.Pi * float64(k) / float64(n))
		lo, hi := 0., s.step*.25
		above := func(t float64) bool { return s.sample(s.x+u*t, s.y+v*t) > level }
		for hi < s.step*float64(len(s.shape))/2 && above(hi) {
			hi += s.step * .25
		}
		if above(hi) {
			return nil, fmt.Errorf("nonisolated pocket contour")
		}
		for range 16 {
			mid := (lo + hi) * .5
			if above(mid) {
				lo = mid
			} else {
				hi = mid
			}
		}
		ps = append(ps, f.at(s.x+lo*u, s.y+lo*v, z))
	}
	return ps, nil
}
func simplify(q []V, tol float64) []V {
	if len(q) <= 2 {
		return q
	}
	a := q[0]
	d := sub(q[len(q)-1], a)
	k, e := 0, 0.
	for i, x := range q[1 : len(q)-1] {
		w := sub(x, a)
		u := 0.
		if dot(d, d) > 0 {
			u = min(1, max(0, dot(w, d)/dot(d, d)))
		}
		if r := norm(sub(w, mul(d, u))); r > e {
			k, e = i+1, r
		}
	}
	if e <= tol {
		return []V{q[0], q[len(q)-1]}
	}
	left := simplify(q[:k+1], tol)
	return append(left[:len(left)-1], simplify(q[k:], tol)...)
}

// The meridian is the median exterior ray envelope between opposite ridges.
// End-face radial sections meet it at the actual measured profile endpoints.
func meridian(f frame, rays solver.SurfaceProbe, l, h, r float64, ends [2]sector) []V {
	const stations = 220
	var q []V
	for i := 0; i <= stations; i++ {
		z := l + (h-l)*float64(i)/stations
		var row []float64
		for j := 0; j < 72; j++ {
			s, c := math.Sincos(2 * math.Pi * float64(j) / 72)
			d := add(mul(f.u, c), mul(f.v, s))
			t, id := rays.First(solver.Vec(f.at(c*r*1.2, s*r*1.2, z)), solver.Vec(mul(d, -1)), 1.2*r, r*1e-9)
			if id >= 0 {
				row = append(row, 1.2*r-t)
			}
		}
		if len(row) > 36 {
			q = append(q, V{median(row), 0, z})
		}
	}
	if len(q) < stations*.8 {
		return nil
	}
	peak := func(a, b int) int {
		j := a
		for i := a; i < b; i++ {
			if q[i][0] > q[j][0] {
				j = i
			}
		}
		return j
	}
	left, right := peak(0, len(q)/2), peak(len(q)/2, len(q))
	side := simplify(q[left:right+1], .0032*r)
	var profiles [2][]V
	for e, s := range ends {
		z, sign, k := l, 1., left
		if e > 0 {
			z, sign, k = h, -1, right
		}
		rows := []V{{0, 0, z + sign*s.base[0]}}
		for j, x := range s.base {
			rho := s.step * (float64(j) + .5)
			if rho < q[k][0]-.0033*r {
				rows = append(rows, V{rho, 0, z + sign*x})
			}
		}
		profiles[e] = simplify(append(rows, q[k]), .0023*r)
	}
	all := append(profiles[0], side[1:]...)
	for j := len(profiles[1]) - 2; j >= 0; j-- {
		all = append(all, profiles[1][j])
	}
	flattenAxisPoles(all, r)
	for i, x := range all {
		all[i] = f.at(x[0], 0, x[2])
	}
	return all
}

// A tiny fitted slope at the axis creates a singular conical pole in OCCT's
// STL export. Prefer a flat cap only inside the chord budget. The slope must
// also be small relative to the first measured ring; a short ring makes a
// slope that is flat in absolute terms still steep relative to its radius,
// so both scales are checked.
func flattenAxisPoles(all []V, radius float64) {
	for _, i := range []int{0, len(all) - 1} {
		j := 1
		if i > 0 {
			j = i - 1
		}
		if delta := math.Abs(all[i][2] - all[j][2]); delta < .00025*radius && delta < .02*all[j][0] {
			all[i][2] = all[j][2]
		}
	}
}
func (p *part) radial() (ir.Graph, error) {
	f, count := coaxial(p.report)
	if count == 0 {
		return ir.Graph{}, fmt.Errorf("no dominant coaxial group")
	}
	l, h, r := math.Inf(1), math.Inf(-1), 0.
	for i := range len(p.m.Pos) / 3 {
		q := f.local(point(p.m, i))
		l = min(l, q[2])
		h = max(h, q[2])
		r = max(r, math.Hypot(q[0], q[1]))
	}
	ev := &PatternEvidence{Axis: f.n, Origin: f.o, Radius: r, Supports: count}
	p.polar = ev
	rays := solver.ProbeSurface(p.m.Pos, p.m.Idx)
	const nr, na = 96, 720
	depth := make([][]float64, 2*nr)
	var wg sync.WaitGroup
	for e := range 2 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			z, d := l, f.n
			if e > 0 {
				z, d = h, mul(f.n, -1)
			}
			for i := 0; i < nr; i++ {
				rho := r * (float64(i) + .5) / nr
				row := make([]float64, na)
				for j := range row {
					s, c := math.Sincos(2 * math.Pi * float64(j) / na)
					origin := sub(f.at(rho*c, rho*s, z), mul(d, .13*r))
					dist, _ := rays.First(solver.Vec(origin), solver.Vec(d), .39*r, r*1e-9)
					row[j] = max(0, dist-.13*r)
				}
				depth[e*nr+i] = row
			}
		}()
	}
	wg.Wait()
	ev.Scores, ev.Rows = periodicity(depth, r)
	if len(ev.Scores) < 2 || ev.Scores[0].RelativeRMS > .45 || ev.Scores[0].RelativeRMS > .65*ev.Scores[1].RelativeRMS {
		return ir.Graph{}, fmt.Errorf("ambiguous rotational correlation")
	}
	n := ev.Scores[0].Count
	var ends [2]sector
	for e := range ends {
		s, err := fold(depth[e*nr:(e+1)*nr], n, r)
		if err != nil {
			return ir.Graph{}, err
		}
		ends[e] = s
		ev.Ends = append(ev.Ends, Pocket{n, s.phase, s.peak})
	}
	profile := meridian(f, rays, l, h, r, ends)
	if len(profile) < 4 {
		return ir.Graph{}, fmt.Errorf("incomplete meridian")
	}
	b := newBuilder(p, "radial-pocket")
	base := b.revolve("revolve", b.polygon("meridian", profile), f.o, f.n)
	for e, s := range ends {
		z, sign := l, 1.
		if e > 0 {
			z, sign = h, -1
		}
		key := fmt.Sprintf("end-%d", e+1)
		var wires []ID
		for k, level := range []float64{-.08, .134, .57, .90, 1} {
			q, err := s.contour(f, z+sign*level*s.peak, min(.985, max(.017, level))*s.peak, 16)
			if err != nil {
				return ir.Graph{}, err
			}
			wires = append(wires, b.periodic(fmt.Sprintf("%s-section-%d", key, k), q, r*.00013))
		}
		tool := b.loft(key+"-tool", wires, false, r*.000013)
		base = b.push(key+"-array", ir.Node{Kind: ir.PatternCutOp, Pattern: &ir.CircularCut{Body: base, Tool: tool, Origin: f.o, Axis: f.n, Count: n, Tolerance: r * .000013}})
	}
	return b.finish(base, r*.001, .08), nil
}

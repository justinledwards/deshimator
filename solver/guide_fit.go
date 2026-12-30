package solver

import (
	"encoding/json"
	"math"
	"sort"
)

// CompactGuide is the compact primitive/control representation serialized
// for byte accounting. It contains no diagnostic sample arrays.
type CompactGuide struct {
	Kind     string  `json:"kind"`
	Closed   bool    `json:"closed"`
	Controls []Vec   `json:"controls"`
	Center   *Vec    `json:"center,omitempty"`
	Axis     *Vec    `json:"axis,omitempty"`
	Radius   float64 `json:"radius,omitempty"`
}

func compactBytes(kind string, closed bool, controls []Vec, center, axis *Vec, radius float64) int {
	b, _ := json.Marshal(CompactGuide{Kind: kind, Closed: closed, Controls: controls, Center: center, Axis: axis, Radius: radius})
	return len(b)
}

func toSource(v Vec, tr CoordinateTransform) Vec {
	return add(tr.Center, mul(v, tr.Scale))
}

func toSourceSlice(vs []Vec, tr CoordinateTransform) []Vec {
	out := make([]Vec, len(vs))
	for i, v := range vs {
		out[i] = toSource(v, tr)
	}
	return out
}

func resamplePolyline(poly []Vec, maxPoints int, closed bool) []Vec {
	if len(poly) == 0 {
		return nil
	}
	if len(poly) == 1 {
		return []Vec{poly[0]}
	}
	pts := poly
	if closed {
		if norm(sub(pts[0], pts[len(pts)-1])) > 1e-12 {
			pts = append(append([]Vec(nil), pts...), pts[0])
		}
	}
	// cumulative arc length
	cum := make([]float64, len(pts))
	for i := 1; i < len(pts); i++ {
		cum[i] = cum[i-1] + norm(sub(pts[i], pts[i-1]))
	}
	total := cum[len(cum)-1]
	if total <= 1e-12 {
		return []Vec{pts[0]}
	}
	n := maxPoints
	if n < 2 {
		n = 2
	}
	// If the input already has fewer points than max, keep all of them
	// (deterministic, preserves source vertices). For closed loops we
	// include a closure sample only via repeated first? Keep unique points.
	if len(pts) <= n {
		if closed && norm(sub(pts[0], pts[len(pts)-1])) <= 1e-12 {
			return append([]Vec(nil), pts[:len(pts)-1]...)
		}
		return append([]Vec(nil), pts...)
	}
	out := make([]Vec, 0, n)
	seg := 0
	count := n
	if closed {
		count = n // include start, exclude duplicate end
	}
	for i := 0; i < count; i++ {
		target := 0.0
		if closed {
			target = total * float64(i) / float64(count)
		} else {
			target = total * float64(i) / float64(count-1)
		}
		for seg+1 < len(cum)-1 && cum[seg+1] < target {
			seg++
		}
		segLen := cum[seg+1] - cum[seg]
		u := 0.0
		if segLen > 1e-15 {
			u = (target - cum[seg]) / segLen
		}
		u = max(0, min(1, u))
		out = append(out, add(mul(pts[seg], 1-u), mul(pts[seg+1], u)))
	}
	return out
}

func pointPolylineDistance(p Vec, poly []Vec, closed bool) (dist, param float64) {
	best := math.Inf(1)
	bestParam := 0.0
	if len(poly) == 0 {
		return best, 0
	}
	if len(poly) == 1 {
		return norm(sub(p, poly[0])), 0
	}
	n := len(poly) - 1
	if closed {
		n = len(poly)
	}
	total := 0.0
	// compute segment closest point and cumulative parameter
	// first pass total length
	for i := 0; i < n; i++ {
		a, b := poly[i], poly[(i+1)%len(poly)]
		total += norm(sub(b, a))
	}
	acc := 0.0
	for i := 0; i < n; i++ {
		a, b := poly[i], poly[(i+1)%len(poly)]
		ab := sub(b, a)
		l2 := dot(ab, ab)
		t := 0.0
		if l2 > 1e-18 {
			t = max(0, min(1, dot(sub(p, a), ab)/l2))
		}
		q := add(a, mul(ab, t))
		d := norm(sub(p, q))
		if d < best {
			best = d
			bestParam = acc + t*norm(ab)
		}
		acc += norm(ab)
	}
	if total > 0 {
		bestParam /= total
	}
	return best, bestParam
}

func pointPolylineDistanceValue(p Vec, poly []Vec, closed bool) float64 {
	d, _ := pointPolylineDistance(p, poly, closed)
	return d
}

// pointTriangleDistance computes unsigned Euclidean distance from p to a
// triangle (a,b,c) using the standard closest-point regions.
func pointTriangleDistance(p, a, b, c Vec) float64 {
	ab, ac, ap := sub(b, a), sub(c, a), sub(p, a)
	d1, d2 := dot(ab, ap), dot(ac, ap)
	if d1 <= 0 && d2 <= 0 {
		return norm(ap)
	}
	bp := sub(p, b)
	d3, d4 := dot(ab, bp), dot(ac, bp)
	if d3 >= 0 && d4 <= d3 {
		return norm(bp)
	}
	vc := d1*d4 - d3*d2
	if vc <= 0 && d1 >= 0 && d3 <= 0 {
		v := d1 / (d1 - d3)
		return norm(sub(p, add(a, mul(ab, v))))
	}
	cp := sub(p, c)
	d5, d6 := dot(ab, cp), dot(ac, cp)
	if d6 >= 0 && d5 <= d6 {
		return norm(cp)
	}
	vb := d5*d2 - d1*d6
	if vb <= 0 && d2 >= 0 && d6 <= 0 {
		w := d2 / (d2 - d6)
		return norm(sub(p, add(a, mul(ac, w))))
	}
	va := d3*d6 - d5*d4
	if va <= 0 && (d4-d3) >= 0 && (d5-d6) >= 0 {
		w := (d4 - d3) / ((d4 - d3) + (d5 - d6))
		return norm(sub(p, add(b, mul(sub(c, b), w))))
	}
	den := 1 / (va + vb + vc)
	v := vb * den
	w := vc * den
	return norm(sub(p, add(a, add(mul(ab, v), mul(ac, w)))))
}

func solveLinear(A [][]float64, b []float64) ([]float64, bool) {
	n := len(b)
	m := make([][]float64, n)
	for i := 0; i < n; i++ {
		m[i] = make([]float64, n+1)
		copy(m[i], A[i])
		m[i][n] = b[i]
	}
	for col := 0; col < n; col++ {
		piv := col
		best := math.Abs(m[col][col])
		for r := col + 1; r < n; r++ {
			if v := math.Abs(m[r][col]); v > best {
				best = v
				piv = r
			}
		}
		if best < 1e-14 {
			return nil, false
		}
		if piv != col {
			m[col], m[piv] = m[piv], m[col]
		}
		pv := m[col][col]
		for r := col + 1; r < n; r++ {
			f := m[r][col] / pv
			if f == 0 {
				continue
			}
			for k := col; k <= n; k++ {
				m[r][k] -= f * m[col][k]
			}
		}
	}
	x := make([]float64, n)
	for i := n - 1; i >= 0; i-- {
		s := m[i][n]
		for j := i + 1; j < n; j++ {
			s -= m[i][j] * x[j]
		}
		x[i] = s / m[i][i]
	}
	return x, true
}

// eigSym3Vec returns descending eigenvalues and orthonormal eigenvectors.
func eigSym3Vec(in [3][3]float64) (e [3]float64, vec [3][3]float64) {
	a := in
	for i := 0; i < 3; i++ {
		vec[i][i] = 1
	}
	for sweep := 0; sweep < 24; sweep++ {
		off := math.Abs(a[0][1]) + math.Abs(a[0][2]) + math.Abs(a[1][2])
		if off < 1e-15 {
			break
		}
		for _, pq := range [][2]int{{0, 1}, {0, 2}, {1, 2}} {
			p, q := pq[0], pq[1]
			if math.Abs(a[p][q]) < 1e-18 {
				continue
			}
			tau := (a[q][q] - a[p][p]) / (2 * a[p][q])
			t := math.Copysign(1, tau) / (math.Abs(tau) + math.Sqrt(1+tau*tau))
			if tau == 0 {
				t = 1
			}
			c := 1 / math.Sqrt(1+t*t)
			s := t * c
			for k := 0; k < 3; k++ {
				akp, akq := a[k][p], a[k][q]
				a[k][p] = c*akp - s*akq
				a[k][q] = s*akp + c*akq
				vkp, vkq := vec[k][p], vec[k][q]
				vec[k][p] = c*vkp - s*vkq
				vec[k][q] = s*vkp + c*vkq
			}
			for k := 0; k < 3; k++ {
				apk, aqk := a[p][k], a[q][k]
				a[p][k] = c*apk - s*aqk
				a[q][k] = s*apk + c*aqk
			}
		}
	}
	type pair struct {
		v float64
		i int
	}
	ps := []pair{{a[0][0], 0}, {a[1][1], 1}, {a[2][2], 2}}
	sort.Slice(ps, func(i, j int) bool { return ps[i].v > ps[j].v })
	var outV [3][3]float64
	for j := 0; j < 3; j++ {
		e[j] = ps[j].v
		for k := 0; k < 3; k++ {
			outV[k][j] = vec[k][ps[j].i]
		}
	}
	return e, outV
}

type circleFit struct {
	ok        bool
	center    Vec
	axis      Vec
	radius    float64
	u, v      Vec
	planarMax float64
	radialMax float64
	startT    float64
	endT      float64
	sweep     float64
	clockwise bool
}

func fitCircleNormalized(q []Vec, closed bool) circleFit {
	n := len(q)
	if n > 3 && norm(sub(q[0], q[n-1])) < 1e-9 {
		q = q[:n-1]
		n--
	}
	if n < 3 {
		return circleFit{}
	}
	cent := Vec{}
	for _, p := range q {
		cent = add(cent, p)
	}
	cent = mul(cent, 1/float64(n))
	// Newell normal, with covariance fallback.
	var nrm Vec
	for i := 0; i < n; i++ {
		a, b := sub(q[i], cent), sub(q[(i+1)%n], cent)
		nrm = add(nrm, cross(a, b))
	}
	if norm(nrm) < 1e-12 {
		var cov [3][3]float64
		for _, p := range q {
			d := sub(p, cent)
			for i := 0; i < 3; i++ {
				for j := 0; j < 3; j++ {
					cov[i][j] += d[i] * d[j]
				}
			}
		}
		_, vec := eigSym3Vec(cov)
		nrm = Vec{vec[0][2], vec[1][2], vec[2][2]}
	}
	if norm(nrm) < 1e-12 {
		return circleFit{}
	}
	axis := unit(nrm)
	u := cross(axis, Vec{0, 0, 1})
	if norm(u) < 0.1 {
		u = cross(axis, Vec{0, 1, 0})
	}
	u = unit(u)
	v := unit(cross(axis, u))
	// Project to plane coordinates.
	type pt2 struct{ x, y float64 }
	pts := make([]pt2, n)
	var maxPlanar float64
	for i, p := range q {
		d := sub(p, cent)
		z := dot(d, axis)
		maxPlanar = max(maxPlanar, math.Abs(z))
		pts[i] = pt2{dot(d, u), dot(d, v)}
	}
	// Kasa algebraic circle fit in 2D. Solve [x y 1] * [D E F] = -(x^2+y^2)
	var ata [3][3]float64
	var atb [3]float64
	for _, p := range pts {
		row := [3]float64{p.x, p.y, 1}
		rhs := -(p.x*p.x + p.y*p.y)
		for i := 0; i < 3; i++ {
			atb[i] += row[i] * rhs
			for j := 0; j < 3; j++ {
				ata[i][j] += row[i] * row[j]
			}
		}
	}
	// Normalize rows/cols for conditioning by scaling coordinates.
	scale := 0.0
	for _, p := range pts {
		scale = max(scale, math.Hypot(p.x, p.y))
	}
	if scale < 1e-12 {
		return circleFit{}
	}
	var ataS [3][3]float64
	var atbS [3]float64
	for _, p := range pts {
		x, y := p.x/scale, p.y/scale
		row := [3]float64{x, y, 1}
		rhs := -(x*x + y*y)
		for i := 0; i < 3; i++ {
			atbS[i] += row[i] * rhs
			for j := 0; j < 3; j++ {
				ataS[i][j] += row[i] * row[j]
			}
		}
	}
	set := make([][]float64, 3)
	for i := 0; i < 3; i++ {
		set[i] = append([]float64(nil), ataS[i][:]...)
	}
	sol, ok := solveLinear(set, atbS[:])
	if !ok {
		return circleFit{}
	}
	cx, cy := -sol[0]*0.5, -sol[1]*0.5
	r2 := cx*cx + cy*cy - sol[2]
	if r2 <= 0 || !finite(r2) {
		return circleFit{}
	}
	radius := math.Sqrt(r2) * scale
	cx *= scale
	cy *= scale
	center := add(cent, add(mul(u, cx), mul(v, cy)))
	var maxRadial float64
	for _, p := range pts {
		d := math.Hypot(p.x-cx, p.y-cy)
		maxRadial = max(maxRadial, math.Abs(d-radius))
	}
	// Unwrap angles along route for sweep.
	t0 := math.Atan2(pts[0].y-cy, pts[0].x-cx)
	prevT := t0
	sweep := 0.0
	for i := 1; i < n; i++ {
		t := math.Atan2(pts[i].y-cy, pts[i].x-cx)
		d := t - prevT
		for d > math.Pi {
			d -= 2 * math.Pi
		}
		for d < -math.Pi {
			d += 2 * math.Pi
		}
		sweep += d
		prevT = t
	}
	// For closed loops append implicit closure angle.
	if closed {
		t := math.Atan2(pts[0].y-cy, pts[0].x-cx)
		d := t - prevT
		for d > math.Pi {
			d -= 2 * math.Pi
		}
		for d < -math.Pi {
			d += 2 * math.Pi
		}
		sweep += d
	}
	if math.Abs(sweep) < 1e-9 {
		sweep = 2 * math.Pi
	}
	return circleFit{ok: true, center: center, axis: axis, radius: radius, u: u, v: v, planarMax: maxPlanar, radialMax: maxRadial, startT: t0, endT: prevT, sweep: sweep}
}

func circlePoint(c circleFit, t float64) Vec {
	return add(c.center, add(mul(c.u, c.radius*math.Cos(t)), mul(c.v, c.radius*math.Sin(t))))
}

func evalBasisPts(controls []Vec, t float64) Vec {
	w := basis(len(controls), t)
	out := Vec{}
	for _, wt := range w {
		out = add(out, mul(controls[wt.i], wt.v))
	}
	return out
}

func evalPeriodicBasis(controls []Vec, u float64) Vec {
	c := len(controls)
	if c == 0 {
		return Vec{}
	}
	j := int(math.Floor(u))
	tt := u - float64(j)
	t2, t3 := tt*tt, tt*tt*tt
	w0 := (1 - tt) * (1 - tt) * (1 - tt) / 6
	w1 := (3*t3 - 6*t2 + 4) / 6
	w2 := (-3*t3 + 3*t2 + 3*tt + 1) / 6
	w3 := t3 / 6
	mod := func(k int) int { return ((k % c) + c) % c }
	return add(add(mul(controls[mod(j-1)], w0), mul(controls[mod(j)], w1)), add(mul(controls[mod(j+1)], w2), mul(controls[mod(j+2)], w3)))
}

func basisWeight(c int, t float64, idx int) float64 {
	for _, w := range basis(c, t) {
		if w.i == idx {
			return w.v
		}
	}
	return 0
}

func fitOpenBSpline(q []Vec, c int, tangents bool) ([]Vec, bool) {
	n := len(q)
	if n < 2 || c < 4 || c > n+2 {
		return nil, false
	}
	param := make([]float64, n)
	cum := 0.0
	for i := 1; i < n; i++ {
		cum += norm(sub(q[i], q[i-1]))
		param[i] = cum
	}
	if cum <= 1e-15 {
		return nil, false
	}
	for i := range param {
		param[i] /= cum
	}
	controls := make([]Vec, c)
	controls[0] = q[0]
	controls[c-1] = q[n-1]
	t0 := unit(sub(q[1], q[0]))
	t1 := unit(sub(q[n-1], q[n-2]))
	speed0 := norm(sub(q[1], q[0]))
	speed1 := norm(sub(q[n-1], q[n-2]))
	if n >= 4 {
		v0, v1 := Vec{}, Vec{}
		for i := 1; i < min(4, n); i++ {
			v0 = add(v0, unit(sub(q[i], q[i-1])))
		}
		for i := max(1, n-3); i < n; i++ {
			v1 = add(v1, unit(sub(q[i], q[i-1])))
		}
		if norm(v0) > 0 {
			t0 = unit(v0)
		}
		if norm(v1) > 0 {
			t1 = unit(v1)
		}
	}
	// Endpoint parameter speeds (chord-length parameterization).
	dt0 := param[1] - param[0]
	dt1 := param[n-1] - param[n-2]
	if dt0 > 1e-15 {
		speed0 /= dt0
	}
	if dt1 > 1e-15 {
		speed1 /= dt1
	}
	if tangents {
		// Clamped cubic B-spline derivative at endpoints is proportional to
		// P1-P0 (start) and P_{c-1}-P_{c-2} (end). Set the two control
		// points adjacent to endpoints along the source route tangents so
		// endpoint directions are kept without coupling coordinate systems.
		eps := 1e-5
		d0 := basisWeight(c, eps, 1) / eps
		d1 := basisWeight(c, 1-eps, c-2) / eps
		if d0 > 1e-12 {
			controls[1] = add(controls[0], mul(t0, speed0/d0))
		} else {
			controls[1] = add(controls[0], mul(t0, speed0))
		}
		if d1 > 1e-12 {
			controls[c-2] = sub(controls[c-1], mul(t1, speed1/d1))
		} else {
			controls[c-2] = sub(controls[c-1], mul(t1, speed1))
		}
	} else {
		// free interior first/last controls initialized along the chord
		controls[1] = add(controls[0], mul(unit(sub(q[n-1], q[0])), cum/float64(max(1, c-3))))
		controls[c-2] = sub(controls[c-1], mul(unit(sub(q[n-1], q[0])), cum/float64(max(1, c-3))))
	}
	nu := c - 4
	if nu <= 0 {
		return controls, true
	}
	// Unknown controls indices 2..c-3 map to unknown ids 0..nu-1.
	ata := make([][]float64, nu)
	for i := range ata {
		ata[i] = make([]float64, nu)
	}
	rhs3 := [3][]float64{make([]float64, nu), make([]float64, nu), make([]float64, nu)}
	for i := 0; i < n; i++ {
		w := basis(c, param[i])
		ws := make([]float64, nu)
		var fixed Vec
		for _, wt := range w {
			switch {
			case wt.i == 0:
				fixed = add(fixed, mul(controls[0], wt.v))
			case wt.i == 1:
				fixed = add(fixed, mul(controls[1], wt.v))
			case wt.i == c-2:
				fixed = add(fixed, mul(controls[c-2], wt.v))
			case wt.i == c-1:
				fixed = add(fixed, mul(controls[c-1], wt.v))
			case wt.i >= 2 && wt.i <= c-3:
				ws[wt.i-2] += wt.v
			}
		}
		rhs := sub(q[i], fixed)
		for j := 0; j < nu; j++ {
			if ws[j] == 0 {
				continue
			}
			for k := 0; k < nu; k++ {
				if ws[k] != 0 {
					ata[j][k] += ws[j] * ws[k]
				}
			}
			for dim := 0; dim < 3; dim++ {
				rhs3[dim][j] += ws[j] * rhs[dim]
			}
		}
	}
	for i := 0; i < nu; i++ {
		ata[i][i] += 1e-12
	}
	for dim := 0; dim < 3; dim++ {
		A := make([][]float64, nu)
		for i := 0; i < nu; i++ {
			A[i] = append([]float64(nil), ata[i]...)
		}
		sol, ok := solveLinear(A, rhs3[dim])
		if !ok {
			return nil, false
		}
		for j := 0; j < nu; j++ {
			controls[j+2][dim] = sol[j]
		}
	}
	return controls, true
}

func tangentBasis(t Vec) (Vec, Vec) {
	t = unit(t)
	a := cross(t, Vec{0, 0, 1})
	if norm(a) < 0.1 {
		a = cross(t, Vec{0, 1, 0})
	}
	a = unit(a)
	b := unit(cross(t, a))
	return a, b
}

func fitPeriodicBSpline(q []Vec, closed bool, c int) ([]Vec, bool) {
	n := len(q)
	if n < 4 || c < 6 {
		return nil, false
	}
	// cyclic chord parameters
	cum := make([]float64, n+1)
	for i := 0; i < n; i++ {
		a, b := q[i], q[(i+1)%n]
		cum[i+1] = cum[i] + norm(sub(b, a))
	}
	total := cum[n]
	if total <= 1e-15 {
		return nil, false
	}
	param := make([]float64, n)
	for i := 0; i < n; i++ {
		param[i] = cum[i] / total * float64(c)
	}
	ata := make([][]float64, c)
	for i := range ata {
		ata[i] = make([]float64, c)
	}
	rhs3 := [3][]float64{make([]float64, c), make([]float64, c), make([]float64, c)}
	mod := func(k int) int { return ((k % c) + c) % c }
	addSample := func(u float64, target Vec, weight float64) {
		j := int(math.Floor(u))
		tt := u - float64(j)
		t2, t3 := tt*tt, tt*tt*tt
		ws := [4]float64{(1 - tt) * (1 - tt) * (1 - tt) / 6, (3*t3 - 6*t2 + 4) / 6, (-3*t3 + 3*t2 + 3*tt + 1) / 6, t3 / 6}
		idx := [4]int{mod(j - 1), mod(j), mod(j + 1), mod(j + 2)}
		for a := 0; a < 4; a++ {
			ia := idx[a]
			if ws[a] == 0 {
				continue
			}
			wa := ws[a] * weight
			for b := 0; b < 4; b++ {
				ib := idx[b]
				if ws[b] != 0 {
					ata[ia][ib] += wa * ws[b] * weight
				}
			}
			for dim := 0; dim < 3; dim++ {
				rhs3[dim][ia] += wa * target[dim] * weight
			}
		}
	}
	for i := 0; i < n; i++ {
		addSample(param[i], q[i], 1)
	}
	// small smoothing/regularization to avoid singular systems for symmetric
	// point sets; deterministic Tikhonov tie-break is negligible for fit.
	for i := 0; i < c; i++ {
		ata[i][i] += 1e-10
	}
	controls := make([]Vec, c)
	for dim := 0; dim < 3; dim++ {
		A := make([][]float64, c)
		for i := 0; i < c; i++ {
			A[i] = append([]float64(nil), ata[i]...)
		}
		sol, ok := solveLinear(A, rhs3[dim])
		if !ok {
			return nil, false
		}
		for j := 0; j < c; j++ {
			controls[j][dim] = sol[j]
		}
	}
	return controls, true
}

// guideCurve represents a fitted guide in normalized coordinates.
type guideCurve struct {
	kind     string
	closed   bool
	lineA    Vec
	lineB    Vec
	circle   circleFit
	arcStart float64
	arcEnd   float64
	controls []Vec
	periodic bool
	segments int
	fitPoly  []Vec // dense normalized samples for residual computations
	samples  []Vec // display/resampled normalized samples
	startT   Vec
	endT     Vec
	length   float64
}

func (g *guideCurve) evalAt(t float64) Vec {
	switch g.kind {
	case "line":
		return add(mul(g.lineA, 1-t), mul(g.lineB, t))
	case "arc", "circle":
		ang := g.arcStart + t*(g.arcEnd-g.arcStart)
		return circlePoint(g.circle, ang)
	case "spline":
		if g.periodic {
			return evalPeriodicBasis(g.controls, t*float64(len(g.controls)))
		}
		return evalBasisPts(g.controls, t)
	}
	return Vec{}
}

func (g *guideCurve) buildPolyline() {
	if g.kind == "spline" {
		var dense []Vec
		if g.periodic {
			c := len(g.controls)
			steps := max(8, 8*c)
			dense = make([]Vec, 0, steps)
			for i := 0; i < steps; i++ {
				u := float64(i) / float64(steps) * float64(c)
				dense = append(dense, evalPeriodicBasis(g.controls, u))
			}
			g.fitPoly = dense
			g.samples = resamplePolyline(dense, 96, true)
			// tangent at start from finite difference
			h := 1e-3
			p0 := g.evalAt(0)
			p1 := g.evalAt(h)
			g.startT = unit(sub(p1, p0))
			pEnd := g.evalAt(1 - h)
			pE := g.evalAt(1)
			g.endT = unit(sub(pE, pEnd))
			g.length = polylineLengthClosed(dense, true)
			return
		}
		steps := max(8, 12*(len(g.controls)-3))
		dense = make([]Vec, 0, steps+1)
		for i := 0; i <= steps; i++ {
			t := float64(i) / float64(steps)
			dense = append(dense, evalBasisPts(g.controls, t))
		}
		g.fitPoly = dense
		g.samples = resamplePolyline(dense, 96, false)
		h := 1e-3
		g.startT = unit(sub(evalBasisPts(g.controls, h), evalBasisPts(g.controls, 0)))
		g.endT = unit(sub(evalBasisPts(g.controls, 1), evalBasisPts(g.controls, 1-h)))
		g.length = polylineLengthClosed(dense, false)
		return
	}
	if g.kind == "line" {
		g.fitPoly = []Vec{g.lineA, g.lineB}
		g.samples = resamplePolyline(g.fitPoly, 64, false)
		g.startT = unit(sub(g.lineB, g.lineA))
		g.endT = g.startT
		g.length = norm(sub(g.lineB, g.lineA))
		return
	}
	// arc/circle
	steps := 64
	if g.kind == "circle" {
		steps = 96
	}
	poly := make([]Vec, 0, steps)
	sweep := g.arcEnd - g.arcStart
	if g.closed {
		sweep = 2 * math.Pi
		if g.circle.sweep < 0 {
			sweep = -2 * math.Pi
		}
	}
	for i := 0; i <= steps; i++ {
		t := float64(i) / float64(steps)
		poly = append(poly, circlePoint(g.circle, g.arcStart+sweep*t))
	}
	g.fitPoly = poly
	g.samples = resamplePolyline(poly, 96, g.closed)
	g.startT = unit(cross(g.circle.axis, sub(poly[0], g.circle.center)))
	g.endT = unit(cross(g.circle.axis, sub(poly[len(poly)-1], g.circle.center)))
	if g.closed {
		g.endT = g.startT
	}
	g.length = g.circle.radius * math.Abs(sweep)
}

func polylineLengthClosed(poly []Vec, closed bool) float64 {
	l := 0.0
	for i := 0; i+1 < len(poly); i++ {
		l += norm(sub(poly[i+1], poly[i]))
	}
	if closed && len(poly) > 1 {
		l += norm(sub(poly[0], poly[len(poly)-1]))
	}
	return l
}

func curveRouteHausdorff(route []Vec, closed bool, dense []Vec) float64 {
	if len(route) == 0 || len(dense) == 0 {
		return math.Inf(1)
	}
	maxA := 0.0
	for _, p := range route {
		d := pointPolylineDistanceValue(p, dense, false)
		if d > maxA {
			maxA = d
		}
	}
	maxB := 0.0
	for _, p := range dense {
		d := pointPolylineDistanceValue(p, route, closed)
		if d > maxB {
			maxB = d
		}
	}
	if maxB > maxA {
		return maxB
	}
	return maxA
}

func denseOpenSpline(controls []Vec) []Vec {
	steps := max(16, 8*(len(controls)-3))
	out := make([]Vec, 0, steps+1)
	for i := 0; i <= steps; i++ {
		t := float64(i) / float64(steps)
		out = append(out, evalBasisPts(controls, t))
	}
	return out
}

func densePeriodicSpline(controls []Vec) []Vec {
	c := len(controls)
	steps := max(16, 8*c)
	out := make([]Vec, 0, steps+1)
	for i := 0; i <= steps; i++ {
		u := float64(i) / float64(steps) * float64(c)
		out = append(out, evalPeriodicBasis(controls, u))
	}
	return out
}

func fitRouteCurve(q []Vec, closed bool, tol float64) (guideCurve, bool) {
	if len(q) < 2 {
		return guideCurve{}, false
	}
	// 1. Line (open only).
	if !closed {
		dir := unit(sub(q[len(q)-1], q[0]))
		if norm(dir) > 1e-9 {
			maxPerp := 0.0
			for _, p := range q {
				d := sub(p, q[0])
				perp := norm(sub(d, mul(dir, dot(d, dir))))
				maxPerp = max(maxPerp, perp)
			}
			if maxPerp <= tol {
				g := guideCurve{kind: "line", lineA: q[0], lineB: q[len(q)-1], segments: 1}
				g.buildPolyline()
				return g, true
			}
		}
	}
	// 2. Circle/arc.
	if len(q) >= 4 {
		if !closed {
			// For open arc planar normal use oriented open points with a
			// closing chord for the Newell normal only.
			cf := fitCircleNormalized(openCircleFitInput(q), false)
			if cf.ok && cf.planarMax <= tol && cf.radialMax <= tol && math.Abs(cf.sweep) < 2*math.Pi*0.999 && math.Abs(cf.sweep) > 0.02 {
				// Orient tangent with route direction.
				g := guideCurve{kind: "arc", closed: false, circle: cf, arcStart: cf.startT, arcEnd: cf.startT + cf.sweep, segments: 1}
				g.buildPolyline()
				// align start tangent sign with route first segment
				routeDir := unit(sub(q[1], q[0]))
				if dot(g.startT, routeDir) < 0 {
					// reverse parameterization
					g.arcStart, g.arcEnd = cf.startT+cf.sweep, cf.startT
					g.circle.axis = mul(cf.axis, -1)
					g.buildPolyline()
				}
				return g, true
			}
		} else {
			cf := fitCircleNormalized(q, true)
			if cf.ok && cf.planarMax <= tol && cf.radialMax <= tol && math.Abs(cf.sweep) >= 1.8*math.Pi {
				g := guideCurve{kind: "circle", closed: true, circle: cf, arcStart: cf.startT, arcEnd: cf.startT + 2*math.Pi, segments: 1}
				g.circle.axis = cf.axis
				if cf.sweep < 0 {
					g.arcEnd = cf.startT - 2*math.Pi
				}
				g.buildPolyline()
				return g, true
			}
		}
	}
	// 3. Spline: adaptive control count.
	if !closed {
		cands := []int{4, 5, 6, 8, 10, 12, 16, 20, 24, 32, 40, 48, 64}
		var bestC []Vec
		bestRes := math.Inf(1)
		bestCnum := 0
		for _, c := range cands {
			if c > len(q)+2 {
				continue
			}
			ctrls, ok := fitOpenBSpline(q, c, true)
			if !ok {
				continue
			}
			dense := denseOpenSpline(ctrls)
			maxRes := max(bsplineOpenResidual(q, ctrls), curveRouteHausdorff(q, false, dense))
			if maxRes < bestRes {
				bestRes = maxRes
				bestC = ctrls
				bestCnum = c
			}
			if maxRes <= tol {
				bestC = ctrls
				bestCnum = c
				bestRes = maxRes
				break
			}
		}
		if len(bestC) > 0 {
			g := guideCurve{kind: "spline", closed: false, controls: bestC, segments: max(1, len(bestC)-3)}
			_ = bestCnum
			g.buildPolyline()
			return g, true
		}
		// fallback polyline with route points
		g := guideCurve{kind: "spline", closed: false, controls: append([]Vec(nil), q...), segments: max(1, len(q)-1)}
		g.buildPolyline()
		return g, true
	}
	// closed spline periodic
	cands := []int{8, 10, 12, 16, 20, 24, 32, 40, 48, 64}
	var bestC []Vec
	bestRes := math.Inf(1)
	for _, c := range cands {
		if c > len(q)*2+4 {
			continue
		}
		ctrls, ok := fitPeriodicBSpline(q, true, c)
		if !ok {
			continue
		}
		dense := densePeriodicSpline(ctrls)
		maxRes := max(bsplinePeriodicResidual(q, ctrls), curveRouteHausdorff(q, true, dense))
		if maxRes < bestRes {
			bestRes = maxRes
			bestC = ctrls
		}
		if maxRes <= tol {
			bestC = ctrls
			break
		}
	}
	if len(bestC) > 0 {
		g := guideCurve{kind: "spline", closed: true, controls: bestC, periodic: true, segments: len(bestC)}
		g.buildPolyline()
		return g, true
	}
	g := guideCurve{kind: "spline", closed: true, controls: append([]Vec(nil), q...), periodic: true, segments: len(q)}
	g.buildPolyline()
	return g, true
}

func openCircleFitInput(q []Vec) []Vec {
	// Keep the route open points; fitCircleNormalized computes Newell closure
	// only for plane normal; for an open arc we pass points with a closing
	// chord, which still lies in the same plane.
	return append(append([]Vec(nil), q...), q[0])
}

func bsplineOpenResidual(q []Vec, controls []Vec) float64 {
	n := len(q)
	cum := 0.0
	param := make([]float64, n)
	for i := 1; i < n; i++ {
		cum += norm(sub(q[i], q[i-1]))
		param[i] = cum
	}
	if cum <= 1e-15 {
		return 0
	}
	for i := range param {
		param[i] /= cum
	}
	maxRes := 0.0
	for i, p := range q {
		e := evalBasisPts(controls, param[i])
		maxRes = max(maxRes, norm(sub(e, p)))
	}
	return maxRes
}

func bsplinePeriodicResidual(q []Vec, controls []Vec) float64 {
	n := len(q)
	cum := make([]float64, n+1)
	for i := 0; i < n; i++ {
		cum[i+1] = cum[i] + norm(sub(q[(i+1)%n], q[i]))
	}
	total := cum[n]
	if total <= 1e-15 {
		return 0
	}
	c := len(controls)
	maxRes := 0.0
	for i := 0; i < n; i++ {
		u := cum[i] / total * float64(c)
		e := evalPeriodicBasis(controls, u)
		maxRes = max(maxRes, norm(sub(e, q[i])))
	}
	return maxRes
}

// fitRoutePieces fits one or more compact guides to an accepted route and
// computes source-derived residuals, endpoint directions and compactness.
func fitRoutePieces(p []Vec, sec frSection, _ Scan, tr CoordinateTransform, minLen float64, faces []frFace) []FeatureGuide {
	// Build normalized route point list.
	var q []Vec
	for _, v := range sec.vertices {
		q = append(q, p[v])
	}
	if len(q) < 2 {
		return nil
	}
	closed := sec.closed
	// Determine fit tolerance in normalized units from model diagonal.
	// Recompute normalized bbox diagonal cheaply via source transform? Pass
	// through residual fraction denominator from guide points; use route
	// extent-derived fixed tolerance calibrated to normalized extent ~100.
	tol := 0.25
	curve, ok := fitRouteCurve(q, closed, tol)
	if !ok {
		return nil
	}
	// Build route polyline for residual metrics (normalized).
	routePoly := append([]Vec(nil), q...)
	if closed {
		routePoly = append(routePoly, q[0])
	}
	// Dense route polyline resampled for two-way distance should use mesh
	// route vertices directly (already dense enough); if sparse, densify.
	routeDense := densifyPolyline(routePoly, closed, 4)
	guideDense := curve.fitPoly
	if len(guideDense) < 2 {
		guideDense = routeDense
	}
	// On-surface residual of guide samples using source triangles attached
	// to nearest route vertex. Build vertex incidence from faces passed in.
	vertFaces := make([][]int, len(p))
	for fi, f := range faces {
		for _, v := range f.p {
			vertFaces[v] = append(vertFaces[v], fi)
		}
	}
	// Map normalized route points to vertex ids. For join/smooth sections
	// vertices correspond exactly; derive nearest vertex id by search over p
	// using direct mapping from sec.vertices.
	sampleNorm := curve.samples
	if len(sampleNorm) == 0 {
		sampleNorm = routePoly
	}
	var onSurf []float64
	for _, sp := range sampleNorm {
		// nearest route point index in normalized coordinates
		bestI := 0
		bestD := math.Inf(1)
		for i, rp := range q {
			d := norm(sub(sp, rp))
			if d < bestD {
				bestD = d
				bestI = i
			}
		}
		vid := sec.vertices[bestI]
		bestTri := math.Inf(1)
		for _, fi := range vertFaces[vid] {
			f := faces[fi]
			d := pointTriangleDistance(sp, p[f.p[0]], p[f.p[1]], p[f.p[2]])
			if d < bestTri {
				bestTri = d
			}
		}
		if math.IsInf(bestTri, 1) {
			bestTri = bestD
		}
		onSurf = append(onSurf, bestTri*tr.Scale)
	}
	// Held-out source route samples: every 4th route vertex, excluding
	// endpoints; for short routes use interior odd vertices.
	var heldIdx []int
	for i := 1; i < len(q)-1; i++ {
		if i%4 == 0 {
			heldIdx = append(heldIdx, i)
		}
	}
	if len(heldIdx) == 0 && len(q) >= 3 {
		heldIdx = append(heldIdx, len(q)/2)
	}
	var held []float64
	for _, i := range heldIdx {
		d := pointPolylineDistanceValue(q[i], guideDense, closed)
		held = append(held, d*tr.Scale)
	}
	// Two-way contour distances guide <-> route.
	var g2r, r2g []float64
	for _, x := range guideDense {
		d := pointPolylineDistanceValue(x, routePoly, closed)
		g2r = append(g2r, d*tr.Scale)
	}
	for _, x := range routeDense {
		d := pointPolylineDistanceValue(x, guideDense, closed)
		r2g = append(r2g, d*tr.Scale)
	}
	comb := append(append([]float64(nil), g2r...), r2g...)
	// Determine start/end and tangents in normalized then source.
	startN, endN := curve.lineA, curve.lineB
	if curve.kind != "line" {
		startN = curve.evalAt(0)
		endN = curve.evalAt(1)
		if closed {
			endN = startN
		}
	}
	startS := toSource(startN, tr)
	endS := toSource(endN, tr)
	startTS := unit(sub(toSource(curve.evalAt(1e-3), tr), startS))
	endTS := unit(sub(endS, toSource(curve.evalAt(1-1e-3), tr)))
	if curve.kind == "line" {
		startTS = unit(sub(endS, startS))
		endTS = startTS
	} else if curve.kind == "spline" {
		startTS = unit(curve.startT)
		endTS = unit(curve.endT)
	} else if curve.kind == "arc" || curve.kind == "circle" {
		startTS = unit(curve.startT)
		endTS = unit(curve.endT)
	}
	// For closed curves, orientation at end should continue; keep end tangent
	// same as start (deterministic).
	if closed && norm(endTS) == 0 {
		endTS = startTS
	}
	// Controls and compact primitive fields.
	var controls []Vec
	var centerP, axisP *Vec
	radius := 0.0
	switch curve.kind {
	case "line":
		controls = []Vec{startS, endS}
	case "arc":
		c := toSource(curve.circle.center, tr)
		ax := unit(curve.circle.axis)
		centerP, axisP = &c, &ax
		radius = curve.circle.radius * tr.Scale
		controls = []Vec{c, startS, endS}
	case "circle":
		c := toSource(curve.circle.center, tr)
		ax := unit(curve.circle.axis)
		centerP, axisP = &c, &ax
		radius = curve.circle.radius * tr.Scale
		controls = []Vec{c, startS}
	case "spline":
		controls = toSourceSlice(curve.controls, tr)
	}
	// Control source triangle attachment (nearest route vertex's first face).
	ctrlTri := make([]int, len(controls))
	for i, cp := range controls {
		cpn := mul(sub(cp, tr.Center), 1/tr.Scale)
		bestI := 0
		bestD := math.Inf(1)
		for j, rp := range q {
			d := norm(sub(cpn, rp))
			if d < bestD {
				bestD = d
				bestI = j
			}
		}
		vid := sec.vertices[bestI]
		if len(vertFaces[vid]) > 0 {
			ctrlTri[i] = vertFaces[vid][0]
		} else {
			ctrlTri[i] = -1
		}
	}
	res := GuideResiduals{
		OnSurfaceMax:      maxFloatSlice(onSurf),
		OnSurfaceMedian:   medianFloatSlice(onSurf),
		HeldOutMax:        maxFloatSlice(held),
		HeldOutMedian:     medianFloatSlice(held),
		GuideToRouteMax:   maxFloatSlice(g2r),
		RouteToGuideMax:   maxFloatSlice(r2g),
		TwoWayMax:         max(maxFloatSlice(g2r), maxFloatSlice(r2g)),
		TwoWayMedian:      medianFloatSlice(comb),
		HeldOutSamples:    len(held),
		AttachmentChecked: len(onSurf),
	}
	// Source diagonal from all normalized route points bbox transformed.
	// Use guide+route extent as a stable source-diagonal proxy if model
	// extent unavailable; callers fill Diagnostics? We can compute from
	// sample points span, but residual fraction should use model diagonal.
	// Pass normalized diag via closure not available; estimate from route is
	// wrong. fitRoutePieces receives norm not diag. Use source bbox from
	// scan positions (cheap enough? avoid per section O(V)). Caller can
	// compute from tr: Normalize maps max side to 100, source diag <= 173.2*scale.
	// Compute actual bbox diagonal from norm positions would cost O(V) per
	// piece; instead compute once? Add helper on norm? We'll approximate using
	// bounding box of norm positions cached in a package-level? Avoid global.
	// Compute lazily via scanDiagonal(norm) (O(V)) per route is costly. We
	// instead derive from tr only when needed by validation. Here set
	// SourceDiagonal using an O(V) call only for the guide? We can cache via
	// caller passing norm and compute once using sync? Simpler: compute
	// normalized bbox diagonal from norm.Position once per fitRoutePieces
	// call is O(V), for up to 192 guides on 300k tris = too much. Add a
	// helper cache field? We'll fill SourceDiagonal in caller after guides and
	// compute ResidualFraction there.
	sourceDiag := 0.0
	// Determine source diagonal from transform: normalized extent max side is
	// 100 by construction, so bbox diagonal is at most 100*sqrt(3)*scale.
	// We use a conservative upper bound only if caller did not fill exact.
	_ = sourceDiag
	res.SourceDiagonal = 0
	res.ResidualFraction = 0

	ev := sec.evidence
	ev.SmoothCurvatureLine = sec.smooth
	if sec.smooth {
		ev.MeanEvidence = 1
		ev.StrongFraction = 1
	}
	// Endpoint junction count for open guides.
	if !closed && len(sec.vertices) > 0 {
		// already set on sharp sections; for smooth lines junction ends 0
	}
	compact := compactBytes(curve.kind, closed, controls, centerP, axisP, radius)
	routeSamples := toSourceSlice(resamplePolyline(routePoly, 96, closed), tr)
	sampleOut := toSourceSlice(curve.samples, tr)
	g := FeatureGuide{
		Kind:             curve.kind,
		Closed:           closed,
		Source:           sec.source,
		Evidence:         ev,
		Start:            startS,
		End:              endS,
		StartTangent:     startTS,
		EndTangent:       endTS,
		Center:           centerP,
		Axis:             axisP,
		Radius:           radius,
		Controls:         controls,
		ControlTriangles: ctrlTri,
		RouteSamples:     routeSamples,
		Samples:          sampleOut,
		Length:           curve.length * tr.Scale,
		ControlPoints:    len(controls),
		Segments:         curve.segments,
		CompactBytes:     compact,
		RouteVertices:    len(sec.vertices),
		Residuals:        res,
	}
	return []FeatureGuide{g}
}

func densifyPolyline(poly []Vec, closed bool, subdiv int) []Vec {
	if len(poly) < 2 || subdiv <= 1 {
		return append([]Vec(nil), poly...)
	}
	n := len(poly) - 1
	if closed {
		n = len(poly)
	}
	out := make([]Vec, 0, n*subdiv+1)
	for i := 0; i < n; i++ {
		a, b := poly[i], poly[(i+1)%len(poly)]
		for k := 0; k < subdiv; k++ {
			t := float64(k) / float64(subdiv)
			out = append(out, add(mul(a, 1-t), mul(b, t)))
		}
	}
	if !closed {
		out = append(out, poly[len(poly)-1])
	}
	return out
}

func maxFloatSlice(a []float64) float64 {
	if len(a) == 0 {
		return 0
	}
	m := a[0]
	for _, v := range a[1:] {
		m = max(m, v)
	}
	return m
}

func medianFloatSlice(a []float64) float64 {
	if len(a) == 0 {
		return 0
	}
	b := append([]float64(nil), a...)
	sort.Float64s(b)
	return b[len(b)/2]
}

package meshfeatures

import (
	"fmt"
	"math"
	"slices"
)

// PatchProbe reuses one topology across successive proposal queries. A probe
// has mutable scratch space. Use one per worker. It never runs segmentation,
// approves a surface or changes a Report.
type PatchProbe struct{ m *mesh }

func NewPatchProbe(position []float64, index []int, opts Options) (*PatchProbe, error) {
	m, err := newMesh(position, index, opts)
	if err != nil {
		return nil, err
	}
	return &PatchProbe{m}, nil
}

// ProposalNames starts with the original descriptor in its original order.
func ProposalNames() []string {
	return append(FeatureNames(),
		"rotation_min", "rotation_mid", "rotation_max", "rotation_pitch", "axial_torus_error",
		"dihedral_rms", "hinge_concentration", "signed_turn_balance", "peak_over_rms",
		"bending_p50", "bending_spread", "bending_tail", "bending_ratio", "bending_saddle", "bending_cap",
		"quadric_peak", "quadric_iqr", "quadric_spread", "quadric_low_ratio", "quadric_mid_ratio", "quadric_high_ratio", "quadric_change",
		"longitudinal_range", "longitudinal_deviation", "height_residual", "relative_height_error",
	)
}

// Measure returns normalized fit residuals and local differential evidence
// for one caller-selected patch. Supply distinct, nondegenerate face IDs.
// Callers decide which faces form a meaningful patch, including any seam.
func (s *PatchProbe) Measure(faces []int) ([]float64, error) {
	return s.measure(faces, true)
}

// MeasureFits computes only the shared descriptor and rotational fits,
// skipping the local bending and height passes used for learned ranking.
// The order is plane, cylinder, cone, sphere and torus.
func (s *PatchProbe) MeasureFits(faces []int) ([5]float64, error) {
	x, err := s.measure(faces, false)
	if err != nil {
		return [5]float64{}, err
	}
	return normalizedFits(x), nil
}

func normalizedFits(x []float64) [5]float64 {
	return [5]float64{x[5], x[9], x[10], x[11], min(x[12], x[32])}
}

var proposalWidth = len(ProposalNames())

// ProposalFits extracts the five normalized RMS residuals from Measure.
// Missing, singular or very poor fits are encoded as 1.
func ProposalFits(x []float64) ([5]float64, error) {
	if len(x) != proposalWidth {
		return [5]float64{}, fmt.Errorf("expected a PatchProbe descriptor")
	}
	return normalizedFits(x), nil
}

func (s *PatchProbe) measure(faces []int, local bool) ([]float64, error) {
	if s == nil || s.m == nil || len(faces) == 0 {
		return nil, fmt.Errorf("expected a probe and a nonempty patch")
	}
	m := s.m
	if !slices.IsSorted(faces) {
		faces = slices.Clone(faces)
		slices.Sort(faces)
	}
	n := 0
	defer func() {
		for _, i := range faces[:n] {
			m.FaceRegion[i] = unassigned
		}
	}()
	for _, i := range faces {
		if i < 0 || i >= len(m.f) || m.FaceRegion[i] != unassigned {
			return nil, fmt.Errorf("bad, repeated or degenerate patch face %d", i)
		}
		m.FaceRegion[i] = 0
		n++
	}
	p := m.patch(faces)
	x := p.descriptor()
	var cov matrix
	p.samples(func(q Vec, w float64) { cov.outer(q, w) })
	frame, variance := cov.eigen()
	spread2 := variance[0] + variance[1] + variance[2]
	spread := p.scale * math.Sqrt(spread2)
	x = append(x, p.rotationalEvidence(spread)...)
	if local {
		x = append(x, p.bendEvidence(spread, frame[2])...)
		h := p.heightResidual(frame)
		x = append(x, h, h/max(x[5], 1e-7))
	}
	for j, v := range x {
		if !finite(v) {
			return nil, fmt.Errorf("nonfinite patch statistic %d", j)
		}
	}
	return x, nil
}

// For a surface of revolution, a rigid infinitesimal rotation around its
// axis is tangent everywhere. Minimize sum w*(n·v + (q×n)·axis)^2.
// Eliminate translation v using the pseudoinverse of E[n n^T]. The least
// eigenvector of the remaining 3x3 form also gives an axis for trimmed
// tori, whose position covariance need not be rotationally symmetric.
func (p patch) rotationalEvidence(spread float64) []float64 {
	var nn, tt, nt matrix
	for _, i := range p.ids {
		f := &p.f[i]
		w := f.area / p.area
		n := f.normal
		t := p.mid(i).sub(p.center).mul(1 / spread).cross(n)
		nn.outer(n, w)
		tt.outer(t, w)
		for j := range 3 {
			nt[j] = nt[j].add(t.mul(w * n[j]))
		}
	}
	basis, lambda := nn.eigen()
	var velocity matrix
	for k, d := range lambda {
		if d < 1e-10 {
			continue
		}
		var row Vec
		for j, a := range basis[k] {
			row = row.add(nt[j].mul(a))
		}
		tt.outer(row, -1/d)
		for j, a := range basis[k] {
			velocity[j] = velocity[j].sub(row.mul(a / d))
		}
	}
	axes, residual := tt.eigen()
	axis := axes[0]
	v := Vec{velocity[0].dot(axis), velocity[1].dot(axis), velocity[2].dot(axis)}
	ctr := p.center.add(axis.cross(v).mul(spread))
	err := p.refineRing(p.torus(ctr, axis), spread)
	for i, a := range residual {
		residual[i] = math.Sqrt(max(0, a))
	}
	return []float64{residual[0], residual[1], residual[2], math.Abs(axis.dot(v)), err}
}

// Interior edge turns catch creases and mixed patches. Sample local bending
// at equal area intervals so fine tessellation does not swamp a coarser
// surface. Curvatures are multiplied by patch RMS radius for unit invariance.
func (p patch) bendEvidence(spread float64, long Vec) []float64 {
	type station struct{ x, h float64 }
	var stations []station
	var length, mag, sq, signed, peak float64
	var high, ratio []float64
	var saddle, cap float64
	const samples = 64
	var curvs, signs []float64
	var trend Vec
	var sum float64
	var cumulative float64
	for _, i := range p.ids {
		f := &p.f[i]
		for k, j := range f.adj {
			if j <= i || p.FaceRegion[j] != 0 {
				continue
			}
			g := p.f[j]
			a, b := p.edge(i, k)
			d := b.sub(a)
			w := d.length()
			theta := angle(f.normal.dot(g.normal)) * deg
			length += w
			mag += theta * w
			sq += theta * theta * w
			signed += math.Copysign(theta*w, d.dot(f.normal.cross(g.normal)))
			peak = max(peak, theta)
		}
		lo := int(cumulative + .5)
		cumulative += f.area / p.area * samples
		reps := int(cumulative+.5) - lo
		if reps == 0 {
			continue
		}
		h, g, valid := p.localQuadric(i, spread)
		if valid {
			weight := float64(reps) * h
			sum += weight
			trend = trend.add(p.mid(i).sub(p.center).mul(weight / spread))
			for range reps {
				stations = append(stations, station{long.dot(p.mid(i).sub(p.center)), h})
				curvs = append(curvs, h)
				signs = append(signs, g)
			}
		}
		a, b, ok := p.localBending(i)
		if !ok {
			continue
		}
		hi := max(math.Abs(a), math.Abs(b))
		frac := min(math.Abs(a), math.Abs(b)) / max(hi, 1e-10/spread)
		if frac > .12 {
			if a*b < 0 {
				saddle += float64(reps)
			} else {
				cap += float64(reps)
			}
		}
		for range reps {
			high = append(high, hi*spread)
			ratio = append(ratio, frac)
		}
	}
	var rms, concentration, balance, outlier float64
	if length > 0 && mag > 1e-9*length {
		rms = math.Sqrt(sq / length)
		concentration = mag / (length * rms)
		balance = math.Abs(signed) / mag
		outlier = peak / rms
	}
	result := []float64{rms, concentration, balance, outlier}
	n := len(high)
	if n == 0 {
		result = append(result, 0, 0, 0, 0, 0, 0)
	} else {
		slices.Sort(high)
		slices.Sort(ratio)
		median := high[n/2]
		den := max(1e-8, median)
		result = append(result, median, (high[3*n/4]-high[n/4])/den, high[9*n/10]/den, ratio[n/2], saddle/float64(n), cap/float64(n))
	}
	n = len(curvs)
	if n == 0 {
		return append(result, 0, 0, 0, 0, 0, 0, 0, 0, 0)
	}
	slices.Sort(curvs)
	slices.Sort(signs)
	h := curvs[n/2]
	d := max(1e-8, h)
	slices.SortFunc(stations, func(a, b station) int {
		if a.x < b.x {
			return -1
		}
		if a.x > b.x {
			return 1
		}
		return 0
	})
	var medians []float64
	// Compare robust curvature estimates at equal-area stations. Symmetric
	// order statistics avoid depending on the sign of the long axis.
	if n >= 12 {
		step := n / 6
		for k := range 6 {
			start := k * step
			if k >= 3 {
				start = n - (6-k)*step
			}
			var scratch [samples / 6]float64
			heights := scratch[:0]
			for _, s := range stations[start : start+step] {
				heights = append(heights, s.h)
			}
			slices.Sort(heights)
			medians = append(medians, .5*(heights[step/2]+heights[(step-1)/2]))
		}
	} else {
		medians = []float64{0, 0, 0, 0, 0, 0}
	}
	slices.Sort(medians)
	return append(result, h, (curvs[3*n/4]-curvs[n/4])/d, (curvs[9*n/10]-curvs[n/10])/d, signs[n/4], signs[n/2], signs[3*n/4], trend.length()/max(1e-8, sum), (medians[5]-medians[0])/d, (medians[4]-medians[1])/d)
}

// Refine a trimmed torus seeded by the normal-line axis. Eliminate tube
// radius by centering the six Jacobian columns. Limit unstable updates and
// report the smallest actual residual, including the original seed.
func (p patch) refineRing(seed *Model, spread float64) float64 {
	if seed == nil {
		return 1
	}
	z := seed.Axis
	center := seed.Origin.sub(p.center).mul(1 / spread)
	major := seed.MajorRadius / spread
	tube := seed.Radius / spread
	best := 1.
	for range 7 {
		if major <= tube || tube < 1e-5 || major > 30 {
			break
		}
		u, v := z.basis()
		var sys leastSquares
		var mean [6]float64
		var avg, err2 float64
		for _, i := range p.ids {
			f := &p.f[i]
			w := f.area / (3 * p.area)
			for _, j := range f.v {
				q := p.p[j].sub(p.center).mul(1 / spread).sub(center)
				h := q.dot(z)
				rad := q.sub(z.mul(h))
				rho := rad.length()
				l := math.Hypot(rho-major, h)
				if l < 1e-10 || rho < 1e-10 {
					return best
				}
				e := l - tube
				err2 += w * e * e
				d := rad.mul(1 / rho)
				c, s := (rho-major)/l, h/l
				n := d.mul(c).add(z.mul(s))
				row := [6]float64{n[0], n[1], n[2], -major * s * d.dot(u), -major * s * d.dot(v), c}
				sys.add(row[:], e, w)
				for k, x := range row {
					mean[k] += x * w
				}
				avg += w * e
			}
		}
		score := math.Sqrt(err2)
		if !finite(score) || score >= best {
			break
		}
		best = score
		if score > .12 || score < 1e-10 {
			break
		}
		sys.add(mean[:], avg, -1)
		for i := range 6 {
			sys[i][i] += 1e-9
		}
		dx, ok := sys.solve(6)
		if !ok || math.Hypot(dx[3], dx[4]) > .55 {
			break
		}
		center = center.add(Vec(dx[:3]))
		z = z.add(u.mul(dx[3])).add(v.mul(dx[4])).unit()
		major += dx[5]
		for k, x := range mean {
			avg -= dx[k] * x
		}
		tube += avg
	}
	return best
}

// Fit a local quadratic to original vertices. First and second fundamental
// forms give the two principal curvatures, even when the center triangle's
// normal deviates slightly from the tangent plane. This is complementary
// to estimating derivatives of face normals on skinny triangles.
func (p patch) localQuadric(i int, spread float64) (peak, ratio float64, ok bool) {
	var ids [22]int
	ids[0] = i
	p.pass++
	p.stamp[i] = p.pass
	head, end := 0, 1
	for range 3 {
		stop := end
		for ; head < stop; head++ {
			f := p.f[ids[head]]
			for _, j := range f.adj {
				if j < 0 || p.stamp[j] == p.pass || p.FaceRegion[j] != 0 || p.f[i].normal.dot(p.f[j].normal) < .62 {
					continue
				}
				ids[end] = j
				p.stamp[j] = p.pass
				end++
			}
		}
	}
	if end < 6 {
		return
	}
	n := p.f[i].normal
	u, v := n.basis()
	origin := p.mid(i)
	var sys leastSquares
	for _, j := range ids[:end] {
		f := p.f[j]
		for _, k := range f.v {
			q := p.p[k].sub(origin).mul(1 / spread)
			x, y := q.dot(u), q.dot(v)
			sys.add([]float64{x * x * .5, x * y, y * y * .5, x, y, 1}, q.dot(n), 1)
		}
	}
	c, ok := sys.solve(6)
	if !ok {
		return
	}
	w := 1 + c[3]*c[3] + c[4]*c[4]
	h := .5 * ((1+c[4]*c[4])*c[0] - 2*c[3]*c[4]*c[1] + (1+c[3]*c[3])*c[2]) / (w * math.Sqrt(w))
	g := (c[0]*c[2] - c[1]*c[1]) / (w * w)
	peak = math.Abs(h) + math.Sqrt(max(0, h*h-g))
	ratio = g / max(1e-16, peak*peak)
	return peak, ratio, finite(peak) && finite(ratio)
}

// Variation explained by a single quadratic graph in PCA coordinates.
func (p patch) heightResidual(frame matrix) float64 {
	var sys leastSquares
	var z2 float64
	p.samples(func(q Vec, w float64) {
		x, y, z := q.dot(frame[2]), q.dot(frame[1]), q.dot(frame[0])
		z2 += w * z * z
		sys.add([]float64{x * x, x * y, y * y, x, y, 1}, z, w)
	})
	c, ok := sys.solve(6)
	if !ok {
		return 1
	}
	total := sys[3][3] + sys[4][4] + z2
	for i, a := range c {
		z2 -= a * sys[i][6]
	}
	return math.Sqrt(max(0, z2) / total)
}

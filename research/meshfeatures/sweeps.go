// Region-boundary-driven swept-fillet research detector.
// Every geometric decision is relative to the input patch dimensions.
// A radius is proposed, never substituted for the measured mesh.
package meshfeatures

import (
	"fmt"
	"math"
	"slices"
	"sort"
)

type SweepSection struct {
	ArcStart, ArcEnd                                   Vec
	Point, Tangent, Center                             Vec
	Radius, RelativeP95, TurnDegrees, BoundaryDistance float64
	Samples                                            int
}
type SweepEvidence struct {
	Region, Support, Chain                                           int
	Length, Radius, RadiusMAD, RadiusP90Relative, SectionP95Relative float64
	Sections, Attempts                                               int
	ConstantRadiusCandidate                                          bool
	Measurements                                                     []SweepSection
}
type sweepEdge [2]int

func sEdge(a, b int) sweepEdge { return sweepEdge{min(a, b), max(a, b)} }
func traceSweepGraph(g map[int][]int) [][]int {
	keys := make([]int, 0, len(g))
	for k := range g {
		keys = append(keys, k)
		sort.Ints(g[k])
	}
	sort.Slice(keys, func(i, j int) bool {
		a, b := keys[i], keys[j]
		if (len(g[a]) != 2) != (len(g[b]) != 2) {
			return len(g[a]) != 2
		}
		return a < b
	})
	seen := map[sweepEdge]bool{}
	var out [][]int
	for _, a := range keys {
		for _, b := range g[a] {
			if seen[sEdge(a, b)] {
				continue
			}
			path := []int{a}
			u, v := a, b
			for {
				seen[sEdge(u, v)] = true
				path = append(path, v)
				if v == a || len(g[v]) != 2 {
					break
				}
				next := -1
				for _, n := range g[v] {
					if !seen[sEdge(v, n)] {
						next = n
						break
					}
				}
				if next < 0 {
					break
				}
				u, v = v, next
			}
			out = append(out, path)
		}
	}
	return out
}
func sweepPath(p []Vec) ([]float64, float64) {
	a := make([]float64, len(p))
	for i := 1; i < len(p); i++ {
		a[i] = a[i-1] + p[i].sub(p[i-1]).length()
	}
	return a, a[len(a)-1]
}
func sweepAt(p []Vec, a []float64, t float64) Vec {
	t = max(0, min(t, a[len(a)-1]))
	i := sort.SearchFloat64s(a, t)
	if i <= 0 {
		return p[0]
	}
	if i >= len(p) {
		return p[len(p)-1]
	}
	if a[i] == a[i-1] {
		return p[i]
	}
	v := (t - a[i-1]) / (a[i] - a[i-1])
	return p[i-1].add(p[i].sub(p[i-1]).mul(v))
}
func sectionSweepPaths(m *mesh, faces []int, origin, tangent Vec) [][]Vec {
	// True edge IDs avoid a fixed world-space welding tolerance.
	node := []Vec{}
	index := map[sweepEdge]int{}
	g := map[int][]int{}
	at := func(a, b int, da, db float64) int {
		e := sEdge(a, b)
		if i, ok := index[e]; ok {
			return i
		}
		// an exactly coplanar vertex is canonical regardless of incident edge
		if da == 0 {
			e = sEdge(a, a)
		} else if db == 0 {
			e = sEdge(b, b)
		}
		if i, ok := index[e]; ok {
			return i
		}
		p := m.p[a].add(m.p[b].sub(m.p[a]).mul(da / (da - db)))
		i := len(node)
		node = append(node, p)
		index[e] = i
		return i
	}
	for _, id := range faces {
		f := m.f[id]
		var d [3]float64
		for k, v := range f.v {
			d[k] = m.p[v].sub(origin).dot(tangent)
		}
		var pair [2]int
		n := 0
		for k, a := range f.v {
			j := (k + 1) % 3
			b := f.v[j]
			if (d[k] < 0) != (d[j] < 0) {
				if n < 2 {
					pair[n] = at(a, b, d[k], d[j])
				}
				n++
			}
		}
		if n == 2 && pair[0] != pair[1] {
			a, b := pair[0], pair[1]
			if !slices.Contains(g[a], b) {
				g[a] = append(g[a], b)
				g[b] = append(g[b], a)
			}
		}
	}
	var out [][]Vec
	for _, path := range traceSweepGraph(g) {
		q := make([]Vec, len(path))
		for i, j := range path {
			q[i] = node[j]
		}
		out = append(out, q)
	}
	return out
}
func segmentD(p, a, b Vec) float64 {
	v := b.sub(a)
	d := v.dot(v)
	if d == 0 {
		return p.sub(a).length()
	}
	return p.sub(a.add(v.mul(max(0, min(1, p.sub(a).dot(v)/d))))).length()
}
func sweepQuantile(x []float64, q float64) float64 {
	sort.Float64s(x)
	return x[int(q*float64(len(x)-1))]
}

// Exact sample points are used to fit; chord midpoints independently assess
// whether the implied radius is represented by the faceting. Rank and angle
// gates reject straight strips or near-collinear under-resolved candidates.
func fitSweepCircle(path []Vec, t Vec) (SweepSection, bool) {
	if len(path) < 4 {
		return SweepSection{}, false
	}
	var center Vec
	for _, p := range path {
		center = center.add(p)
	}
	center = center.mul(1 / float64(len(path)))
	var scale float64
	for _, p := range path {
		scale = max(scale, p.sub(center).length())
	}
	if scale <= 0 {
		return SweepSection{}, false
	}
	u, v := t.basis()
	var sys leastSquares
	for _, p := range path {
		q := p.sub(center).mul(1 / scale)
		x, y := q.dot(u), q.dot(v)
		sys.add([]float64{2 * x, 2 * y, 1}, x*x+y*y, 1)
	}
	c, ok := sys.solve(3)
	if !ok {
		return SweepSection{}, false
	}
	r2 := c[2] + c[0]*c[0] + c[1]*c[1]
	if r2 <= 0 {
		return SweepSection{}, false
	}
	r := math.Sqrt(r2) * scale
	cen := center.add(u.mul(c[0] * scale)).add(v.mul(c[1] * scale))
	err := []float64{}
	turn := 0.
	for i, p := range path {
		d := p.sub(cen)
		if i > 0 {
			other := path[i-1].sub(cen)
			turn += angle(d.unit().dot(other.unit()))
			err = append(err, math.Abs(d.add(other).mul(.5).length()-r)/r)
		}
		err = append(err, math.Abs(d.length()-r)/r)
	}
	// A very short angular span is not enough to identify a reliable radius.
	p95 := sweepQuantile(err, .95)
	if turn < 24 || turn > 200 || p95 > .035 {
		return SweepSection{}, false
	}
	return SweepSection{Tangent: t, Center: cen, ArcStart: path[0], ArcEnd: path[len(path)-1], Radius: r, RelativeP95: p95, TurnDegrees: turn, Samples: len(path)}, true
}
func sweepSectionFor(m *mesh, faces []int, p, t Vec, width float64) (SweepSection, bool) {
	bestD := math.Inf(1)
	var best []Vec
	for _, q := range sectionSweepPaths(m, faces, p, t) {
		for i := 1; i < len(q); i++ {
			if d := segmentD(p, q[i-1], q[i]); d < bestD {
				bestD = d
				best = q
			}
		}
	}
	if len(best) < 4 || bestD > width*.20 {
		return SweepSection{}, false
	}
	// Orient towards the strip from the shared border; select the longest
	// validated initial arc, not a tiny circle cherry-picked anywhere.
	if best[len(best)-1].sub(p).length() < best[0].sub(p).length() {
		slices.Reverse(best)
	}
	if best[0].sub(p).length() > width*.25 {
		return SweepSection{}, false
	}
	var win SweepSection
	found := false
	for j := 4; j <= len(best); j++ {
		q := best[:j]
		s, ok := fitSweepCircle(q, t)
		if !ok {
			continue
		}
		if !found || s.TurnDegrees > win.TurnDegrees {
			win = s
			found = true
		}
	}
	if !found {
		return win, false
	}
	win.Point = p
	win.BoundaryDistance = bestD
	return win, true
}

// DetectSweptFillets runs generic strip-contact section fitting. It accepts
// the prior segmentation report to avoid reclassifying; source slot order
// must match its report. It leaves primitive and classifier labels unchanged.
func DetectSweptFillets(position []float64, index []int, report *Report) ([]SweepEvidence, error) {
	if report == nil {
		return nil, fmt.Errorf("segmentation required")
	}
	m, e := newMesh(position, index, report.Options)
	if e != nil {
		return nil, e
	}
	if len(m.f) != len(report.FaceRegion) {
		return nil, fmt.Errorf("report/source mismatch")
	}
	m.Report = report
	groups := make([][]int, len(report.Regions))
	type pair [2]int
	borders := map[pair]map[int][]int{}
	length := map[pair]float64{}
	for i, f := range m.f {
		a := report.FaceRegion[i]
		if a < 0 {
			continue
		}
		if a >= len(groups) {
			return nil, fmt.Errorf("invalid region")
		}
		groups[a] = append(groups[a], i)
		if report.Regions[a].Surface != "freeform" {
			continue
		}
		for k, j := range f.adj {
			if j < 0 {
				continue
			}
			b := report.FaceRegion[j]
			if b < 0 || b == a {
				continue
			}
			z := pair{a, b}
			g := borders[z]
			if g == nil {
				g = map[int][]int{}
				borders[z] = g
			}
			u, v := f.v[k], f.v[(k+1)%3]
			g[u] = append(g[u], v)
			g[v] = append(g[v], u)
			length[z] += m.p[u].sub(m.p[v]).length()
		}
	}
	keys := make([]pair, 0, len(borders))
	for q := range borders {
		r := report.Regions[q[0]]
		if length[q]*length[q] > 2*r.Area && len(groups[q[0]]) >= 10 {
			keys = append(keys, q)
		}
	}
	sort.Slice(keys, func(i, j int) bool {
		a, b := keys[i], keys[j]
		if a[0] != b[0] {
			return a[0] < b[0]
		}
		if length[a] != length[b] {
			return length[a] > length[b]
		}
		return a[1] < b[1]
	})
	var out []SweepEvidence
	last := -1
	num := 0
	for _, z := range keys {
		if z[0] != last {
			last = z[0]
			num = 0
		}
		num++
		if num > 3 {
			continue
		}
		r := report.Regions[z[0]]
		for chain, ids := range traceSweepGraph(borders[z]) {
			pp := make([]Vec, len(ids))
			for i, j := range ids {
				pp[i] = m.p[j]
			}
			a, L := sweepPath(pp)
			width := r.Area / max(length[z], 1e-30)
			if L < 3*width || len(pp) < 3 {
				continue
			}
			n := min(12, max(5, int(L/max(width, 1e-30))))
			ev := SweepEvidence{Region: z[0], Support: z[1], Chain: chain, Length: L, Attempts: n}
			for j := 0; j < n; j++ {
				at := L * (float64(j) + .5) / float64(n)
				h := min(width*.5, L/float64(n)*.35)
				p := sweepAt(pp, a, at)
				t := sweepAt(pp, a, at+h).sub(sweepAt(pp, a, at-h)).unit()
				if t.length() == 0 {
					continue
				}
				if s, ok := sweepSectionFor(m, groups[z[0]], p, t, width); ok {
					ev.Measurements = append(ev.Measurements, s)
				}
			}
			ev.Sections = len(ev.Measurements)
			if ev.Sections < 3 {
				continue
			}
			rad, errs := []float64{}, []float64{}
			for _, s := range ev.Measurements {
				rad = append(rad, s.Radius)
				errs = append(errs, s.RelativeP95)
			}
			ev.Radius = sweepQuantile(rad, .5)
			dev := make([]float64, len(rad))
			for i, x := range rad {
				dev[i] = math.Abs(x/ev.Radius - 1)
			}
			ev.RadiusMAD = sweepQuantile(dev, .5)
			ev.RadiusP90Relative = sweepQuantile(dev, .9)
			ev.SectionP95Relative = sweepQuantile(errs, .95)
			ev.ConstantRadiusCandidate = ev.Sections >= 5 && ev.Sections*2 >= ev.Attempts && ev.RadiusMAD < .07 && ev.RadiusP90Relative < .17
			out = append(out, ev)
		}
	}
	return out, nil
}

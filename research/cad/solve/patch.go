package solve

import (
	"errors"
	"fmt"
	"math"
	"sort"
	"strings"

	ir "deshimator/research/cadir"
)

// Local patch evidence. A measured region is not assumed to be a height field
// over a whole-model axis. Candidate tangent frames come from the connected
// triangle normals, normal-variation principal directions, the region's
// in-plane extent and its boundary trajectory direction. Every candidate is
// validated by cutting the actual measured surface into stations and comparing
// the resulting grid with held-out region samples.

type patchFrame struct {
	label   string
	origin  V
	normal  V
	travel  V
	section V
}

type patchGrid struct {
	frame      patchFrame
	rows       [][]V
	cols       int
	stationLo  float64
	stationHi  float64
	coverage   float64
	holdoutP95 float64
	holdoutMax float64
}

type patchRegion struct {
	id        int
	faces     []int
	area      float64
	origin    V
	normal    V
	coherence float64
	coherent  bool
	extent    [2]V
	boundary  V
	frameAnis float64
}

func region2D(local []V) bool { return len(local) >= 2 }

func eig2(xx, xy, yy float64) (float64, V, float64, V) {
	tr := xx + yy
	det := xx*yy - xy*xy
	disc := math.Sqrt(math.Max(0, tr*tr/4-det))
	l1, l2 := tr/2+disc, tr/2-disc
	var e1, e2 V
	if math.Abs(xy) > 1e-15*max(1, math.Abs(xx)+math.Abs(yy)) {
		e1 = unit(V{xy, l1 - xx, 0})
		e2 = unit(V{xy, l2 - xx, 0})
	} else if xx >= yy {
		e1, e2 = V{1, 0, 0}, V{0, 1, 0}
	} else {
		e1, e2 = V{0, 1, 0}, V{1, 0, 0}
	}
	return l1, e1, l2, e2
}

func patchRegionEvidence(p *part, region int) (patchRegion, error) {
	var faces []int
	for i := 0; i < p.m.Triangles; i++ {
		if i < len(p.report.FaceRegion) && p.report.FaceRegion[i] == region {
			faces = append(faces, i)
		}
	}
	return patchRegionFromFaces(p, region, faces)
}

func patchRegionFromFaces(p *part, region int, faces []int) (patchRegion, error) {
	out := patchRegion{id: region, faces: faces}
	var nsum V
	for _, i := range faces {
		w := p.m.Areas[i]
		if !(w > 0) {
			continue
		}
		a, b, c := p.m.Triangle(i)
		av, bv, cv := V(a), V(b), V(c)
		cent := mul(add(add(av, bv), cv), 1.0/3)
		out.area += w
		out.origin = add(out.origin, mul(cent, w))
		n := V(p.m.Normals[i])
		nsum = add(nsum, mul(n, w))
	}
	if out.area <= 0 || len(out.faces) < 4 {
		return out, fmt.Errorf("region %d is empty", region)
	}
	out.origin = mul(out.origin, 1/out.area)
	out.normal = unit(nsum)
	out.coherence = norm(nsum) / out.area
	out.coherent = norm(out.normal) >= .5 && out.coherence >= .25
	n := out.normal
	u, v := basis(n)
	var cuu, cuv, cvv float64
	for _, i := range out.faces {
		fn := V(p.m.Normals[i])
		d := sub(fn, mul(n, dot(fn, n)))
		du, dv := dot(d, u), dot(d, v)
		w := p.m.Areas[i]
		cuu += w * du * du
		cuv += w * du * dv
		cvv += w * dv * dv
	}
	curvTotal := cuu + cvv
	if curvTotal > 0 {
		_, e1, l2, e2 := eig2(cuu, cuv, cvv)
		out.extent = [2]V{unit(add(mul(u, e1[0]), mul(v, e1[1]))), unit(add(mul(u, e2[0]), mul(v, e2[1])))}
		_ = l2
		out.frameAnis = math.Abs(cuu-cvv) / curvTotal
		_ = l2
	}
	// Boundary trajectory: mesh edges used by exactly one region face.
	type ek [2]int
	edge := map[ek]int{}
	for _, i := range out.faces {
		for k := 0; k < 3; k++ {
			a := p.m.Idx[3*i+k]
			b := p.m.Idx[3*i+(k+1)%3]
			if a > b {
				a, b = b, a
			}
			edge[ek{a, b}]++
		}
	}
	var bxx, bxy, byy float64
	for key, count := range edge {
		if count != 1 {
			continue
		}
		pa := point(p.m, key[0])
		pb := point(p.m, key[1])
		d := sub(pb, pa)
		du, dv := dot(d, u), dot(d, v)
		bxx += du * du
		bxy += du * dv
		byy += dv * dv
	}
	if bxx+byy > 0 {
		_, e1, _, _ := eig2(bxx, bxy, byy)
		out.boundary = unit(add(mul(u, e1[0]), mul(v, e1[1])))
	}
	// In-plane extent from the measured region vertices, not the frame normal.
	var pxx, pxy, pyy float64
	for _, i := range out.faces {
		a, b, c := p.m.Triangle(i)
		for _, q := range []V{V(a), V(b), V(c)} {
			d := sub(q, out.origin)
			du, dv := dot(d, u), dot(d, v)
			pxx += du * du
			pxy += du * dv
			pyy += dv * dv
		}
	}
	if pxx+pyy > 0 {
		_, e1, _, _ := eig2(pxx, pxy, pyy)
		out.extent[1] = unit(add(mul(u, e1[0]), mul(v, e1[1])))
	}
	if norm(out.extent[0]) < .5 {
		out.extent[0] = u
	}
	if norm(out.extent[1]) < .5 {
		out.extent[1] = v
	}
	return out, nil
}

func (r patchRegion) candidates() []patchFrame {
	n := r.normal
	dirs := []struct {
		label string
		v     V
	}{
		{"principal-smooth", r.extent[0]},
		{"principal-curved", r.extent[1]},
		{"boundary", r.boundary},
	}
	// The extent direction is the dominant in-plane measured spread.
	cands := []patchFrame{}
	for _, d := range dirs {
		t := sub(d.v, mul(n, dot(d.v, n)))
		if norm(t) < .5 {
			continue
		}
		t = unit(t)
		s := unit(cross(n, t))
		if norm(s) < .5 {
			continue
		}
		duplicate := false
		for _, c := range cands {
			if math.Abs(dot(c.travel, t)) > .9999 {
				duplicate = true
				break
			}
		}
		if duplicate {
			continue
		}
		cands = append(cands, patchFrame{label: d.label, origin: r.origin, normal: n, travel: t, section: s})
	}
	return cands
}

// extractPatchGrid cuts the measured region with planes normal to travel.
// It requires each station to be one open boundary-to-boundary chain so the
// resulting grid is a single local chart; multi-chain or closed stations are
// reported as invalid rather than guessed.
func extractPatchGrid(p *part, r patchRegion, fr patchFrame, stations, cols int) (patchGrid, error) {
	if stations < 2 || cols < 2 {
		return patchGrid{}, fmt.Errorf("invalid patch grid resolution")
	}
	eps := p.scale * 1e-8
	lo, hi := math.Inf(1), math.Inf(-1)
	for _, i := range r.faces {
		a, b, c := p.m.Triangle(i)
		for _, q := range []V{V(a), V(b), V(c)} {
			d := dot(sub(q, fr.origin), fr.travel)
			lo, hi = min(lo, d), max(hi, d)
		}
	}
	if !(hi > lo) {
		return patchGrid{}, fmt.Errorf("degenerate travel extent")
	}
	var rows [][]V
	stationLo, stationHi := math.Inf(1), math.Inf(-1)
	for si := 0; si < stations; si++ {
		frac := .06 + .88*float64(si)/float64(stations-1)
		c := lo + (hi-lo)*frac
		// Keep the plane away from measured vertices; an on-plane vertex is a
		// non-generic section and would break the edge-keyed chain trace.
		for attempt := 0; attempt < 8; attempt++ {
			bad := false
			for _, i := range r.faces {
				a, b, cc := p.m.Triangle(i)
				for _, q := range []V{V(a), V(b), V(cc)} {
					if d := dot(sub(q, fr.origin), fr.travel) - c; math.Abs(d) < eps*8 {
						bad = true
						break
					}
				}
				if bad {
					break
				}
			}
			if !bad {
				break
			}
			c += eps * 23
			if c > hi {
				c = lo + (hi-lo)*frac + eps*3
			}
		}
		chain, err := regionSectionChain(p, r, fr, c, eps)
		if err != nil {
			return patchGrid{}, fmt.Errorf("station %g: %w", c, err)
		}
		row := resampleOpenChain(chain, cols)
		if row == nil {
			return patchGrid{}, fmt.Errorf("station %g resample failed", c)
		}
		if len(rows) > 0 {
			// Align the orientation to the previous station by its endpoints.
			if norm(sub(row[0], rows[len(rows)-1][0]))+norm(sub(row[len(row)-1], rows[len(rows)-1][cols-1])) >
				norm(sub(row[len(row)-1], rows[len(rows)-1][0]))+norm(sub(row[0], rows[len(rows)-1][cols-1])) {
				reverseV(row)
			}
		}
		rows = append(rows, row)
		stationLo, stationHi = min(stationLo, c), max(stationHi, c)
	}
	return patchGrid{frame: fr, rows: rows, cols: cols, stationLo: stationLo, stationHi: stationHi}, nil
}

func regionSectionChain(p *part, r patchRegion, fr patchFrame, c, eps float64) ([]V, error) {
	type ek [2]int
	points := map[ek]V{}
	adj := map[ek][]ek{}
	link := func(a, b ek) {
		adj[a] = append(adj[a], b)
		adj[b] = append(adj[b], a)
	}
	dist := func(q V) float64 { return dot(sub(q, fr.origin), fr.travel) - c }
	for _, i := range r.faces {
		a, b, cc := p.m.Triangle(i)
		ia, ib, ic := p.m.Idx[3*i], p.m.Idx[3*i+1], p.m.Idx[3*i+2]
		vs := [3]V{V(a), V(b), V(cc)}
		ids := [3]int{ia, ib, ic}
		ds := [3]float64{dist(V(a)), dist(V(b)), dist(V(cc))}
		pos, neg := false, false
		for _, d := range ds {
			if math.Abs(d) <= eps {
				return nil, fmt.Errorf("section plane through a vertex")
			}
			if d > 0 {
				pos = true
			} else {
				neg = true
			}
		}
		if !(pos && neg) {
			continue
		}
		var crossing []ek
		for k := 0; k < 3; k++ {
			m := (k + 1) % 3
			if (ds[k] > 0) == (ds[m] > 0) {
				continue
			}
			key := ek{ids[k], ids[m]}
			if key[0] > key[1] {
				key[0], key[1] = key[1], key[0]
			}
			if _, ok := points[key]; !ok {
				t := ds[k] / (ds[k] - ds[m])
				points[key] = add(vs[k], mul(sub(vs[m], vs[k]), t))
			}
			crossing = append(crossing, key)
		}
		if len(crossing) == 2 {
			link(crossing[0], crossing[1])
		}
	}
	if len(points) < 2 {
		return nil, fmt.Errorf("empty section")
	}
	endpoints := 0
	var start ek
	for k, v := range adj {
		if len(v) == 1 {
			endpoints++
			start = k
		}
	}
	if endpoints != 2 {
		return nil, &sectionChainError{endpoints: endpoints, closed: endpoints == 0, reason: fmt.Sprintf("section is not one open chain (%d endpoints)", endpoints)}
	}
	chain := []V{}
	prev := ek{-1, -1}
	cur := start
	for {
		chain = append(chain, points[cur])
		next := ek{-1, -1}
		for _, q := range adj[cur] {
			if q != prev {
				if next[0] >= 0 {
					return nil, fmt.Errorf("branching section chain")
				}
				next = q
			}
		}
		if next[0] < 0 {
			break
		}
		prev, cur = cur, next
		if len(chain) > len(points)+1 {
			return nil, fmt.Errorf("cyclic section chain")
		}
	}
	if len(chain) != len(points) {
		return nil, fmt.Errorf("section has extra chains")
	}
	if len(chain) < 2 {
		return nil, fmt.Errorf("short section")
	}
	// Orient by the measured section direction, not by whichever triangle
	// happened to start the trace.
	if dot(sub(chain[0], fr.origin), fr.section) > dot(sub(chain[len(chain)-1], fr.origin), fr.section) {
		reverseV(chain)
	}
	return chain, nil
}

type sectionChainError struct {
	endpoints int
	closed    bool
	reason    string
}

func (e *sectionChainError) Error() string { return e.reason }

func reverseV(v []V) {
	for i, j := 0, len(v)-1; i < j; i, j = i+1, j-1 {
		v[i], v[j] = v[j], v[i]
	}
}

func resampleOpenChain(points []V, n int) []V {
	if len(points) < 2 || n < 2 {
		return nil
	}
	cum := make([]float64, len(points))
	for i := 1; i < len(points); i++ {
		cum[i] = cum[i-1] + norm(sub(points[i], points[i-1]))
	}
	total := cum[len(cum)-1]
	if total <= 0 {
		return nil
	}
	out := make([]V, 0, n)
	for k := 0; k < n; k++ {
		s := total * float64(k) / float64(n-1)
		lo, hi := 0, len(points)-1
		for lo+1 < hi {
			mid := (lo + hi) / 2
			if cum[mid] <= s {
				lo = mid
			} else {
				hi = mid
			}
		}
		seg := cum[hi] - cum[lo]
		t := 0.
		if seg > 0 {
			t = (s - cum[lo]) / seg
		}
		out = append(out, add(points[lo], mul(sub(points[hi], points[lo]), t)))
	}
	return out
}

func pointTriangleDistance3(p, a, b, c V) float64 {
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
	v, w := vb*den, vc*den
	return norm(sub(p, add(a, add(mul(ab, v), mul(ac, w)))))
}

// validatePatchGrid compares the measured region with the grid surface at
// held-out triangle samples inside the station range.
func validatePatchGrid(p *part, r patchRegion, g patchGrid) (coverage, p95, maxErr float64, err error) {
	var tris [][3]V
	for i := 0; i+1 < len(g.rows); i++ {
		for j := 0; j+1 < g.cols; j++ {
			a, b := g.rows[i][j], g.rows[i][j+1]
			c, d := g.rows[i+1][j], g.rows[i+1][j+1]
			tris = append(tris, [3]V{a, b, c}, [3]V{b, d, c})
		}
	}
	if len(tris) == 0 {
		return 0, 0, 0, fmt.Errorf("empty grid surface")
	}
	step := max(1, len(r.faces)/800)
	var ds []float64
	inRange := 0
	total := 0
	for idx, i := range r.faces {
		if idx%step != 0 {
			continue
		}
		a, b, c := p.m.Triangle(i)
		cent := mul(add(add(V(a), V(b)), V(c)), 1.0/3)
		total++
		t := dot(sub(cent, g.frame.origin), g.frame.travel)
		if t < g.stationLo || t > g.stationHi {
			continue
		}
		inRange++
		best := math.Inf(1)
		for _, tr := range tris {
			if d := pointTriangleDistance3(cent, tr[0], tr[1], tr[2]); d < best {
				best = d
			}
		}
		ds = append(ds, best)
	}
	if len(ds) == 0 {
		return 0, 0, 0, fmt.Errorf("no held-out samples in the station range")
	}
	sort.Float64s(ds)
	coverage = float64(inRange) / float64(max(1, total))
	p95 = ds[int(math.Floor(float64(len(ds)-1)*.95))]
	maxErr = ds[len(ds)-1]
	return coverage, p95, maxErr, nil
}

type patchGridSplit struct {
	travel         V
	section        V
	splitBySection bool
	valid          bool
}

// choosePatchGridWithSplit tries the measured candidate frames and returns the
// best validated single-chart grid, or a split hint from the failing frames.
func choosePatchGridWithSplit(p *part, r patchRegion, stations, cols int) (patchGrid, patchGridSplit, error) {
	var best patchGrid
	bestScore := math.Inf(1)
	var frameErrs []string
	var split patchGridSplit
	for _, fr := range r.candidates() {
		g, err := extractPatchGrid(p, r, fr, stations, cols)
		if err != nil {
			var sc *sectionChainError
			closed := errors.As(err, &sc) && sc.closed
			if !split.valid {
				split = patchGridSplit{travel: fr.travel, section: fr.section, splitBySection: closed, valid: true}
			} else if closed && !split.splitBySection {
				split = patchGridSplit{travel: fr.travel, section: fr.section, splitBySection: true, valid: true}
			}
			frameErrs = append(frameErrs, fmt.Sprintf("%s: %v", fr.label, err))
			continue
		}
		cov, p95, maxErr, err := validatePatchGrid(p, r, g)
		if err != nil || cov < .5 {
			frameErrs = append(frameErrs, fmt.Sprintf("%s: held-out validation %v", fr.label, err))
			continue
		}
		g.coverage, g.holdoutP95, g.holdoutMax = cov, p95, maxErr
		if score := p95 + .15*maxErr; score < bestScore {
			bestScore = score
			best = g
		}
	}
	if bestScore == math.Inf(1) {
		return patchGrid{}, split, fmt.Errorf("no valid local frame: %v", frameErrs)
	}
	return best, split, nil
}

// choosePatchGrid tries the measured candidate frames and returns the best
// validated single-chart grid. The held-out error is the selection metric.
func choosePatchGrid(p *part, region, stations, cols int) (patchGrid, patchRegion, error) {
	r, err := patchRegionEvidence(p, region)
	if err != nil {
		return patchGrid{}, r, err
	}
	if !r.coherent {
		return patchGrid{}, r, fmt.Errorf("region %d normal frame is incoherent (%.3f)", region, r.coherence)
	}
	g, _, err := choosePatchGridWithSplit(p, r, stations, cols)
	return g, r, err
}

type patchChart struct {
	region    int
	faces     int
	area      float64
	coherence float64
	depth     int
	grid      patchGrid
	samples   []V
	mode      string
	outside   float64
	margin    float64
}

func samplePatchPoints(p *part, faces []int, limit int) []V {
	if len(faces) == 0 || limit <= 0 {
		return nil
	}
	step := max(1, len(faces)/limit)
	out := make([]V, 0, min(limit, len(faces)))
	for i := 0; i < len(faces); i += step {
		a, b, c := p.m.Triangle(faces[i])
		out = append(out, mul(add(add(V(a), V(b)), V(c)), 1.0/3))
	}
	return out
}

// classifyPatchChart uses the coarse ruled hull itself to decide whether the
// measured local surface is outside (fill) or inside (cut) it. Charts whose
// local normal follows the coarse sweep axis are end-cap-like and skipped.
func classifyPatchChart(base coarseBase, c *patchChart) bool {
	if len(c.samples) == 0 {
		return false
	}
	if math.Abs(dot(c.grid.frame.normal, base.axis)) > .9 {
		return false
	}
	out := 0
	margin := 0.
	for _, q := range c.samples {
		m := base.signedMargin(q)
		margin += m
		if m > 0 {
			out++
		}
	}
	c.outside = float64(out) / float64(len(c.samples))
	c.margin = margin / float64(len(c.samples))
	switch {
	case c.outside >= .65:
		c.mode = "fill"
	case c.outside <= .35:
		c.mode = "cut"
	default:
		return false
	}
	return true
}

// buildPatchCharts recursively cuts a measured region along the failing local
// frame until each piece validates as one open local chart. Cuts follow the
// measured travel (or section, for closed rings) direction and never invent
// geometry; unvalidated pieces are simply absent and can be reported.
func buildPatchCharts(p *part, region, stations, cols, maxDepth int) ([]patchChart, error) {
	var faces []int
	for i := 0; i < p.m.Triangles; i++ {
		if i < len(p.report.FaceRegion) && p.report.FaceRegion[i] == region {
			faces = append(faces, i)
		}
	}
	if len(faces) == 0 {
		return nil, fmt.Errorf("region %d is empty", region)
	}
	minArea := p.area * .002
	var charts []patchChart
	var walk func(faces []int, depth int, parent patchGridSplit)
	walk = func(faces []int, depth int, parent patchGridSplit) {
		r, err := patchRegionFromFaces(p, region, faces)
		if err != nil || r.area < minArea || len(faces) < 4 {
			return
		}
		var hint patchGridSplit
		if r.coherent {
			g, h, err := choosePatchGridWithSplit(p, r, stations, cols)
			if err == nil {
				charts = append(charts, patchChart{region: region, faces: len(faces), area: r.area, coherence: r.coherence, depth: depth, grid: g, samples: samplePatchPoints(p, faces, 256)})
				return
			}
			hint = h
		}
		if !hint.valid {
			hint = parent
		}
		if !hint.valid || depth >= maxDepth {
			return
		}
		split := func(dir V) ([]int, []int) {
			var pos, neg []int
			for _, i := range faces {
				a, b, c := p.m.Triangle(i)
				cent := mul(add(add(V(a), V(b)), V(c)), 1.0/3)
				if dot(sub(cent, r.origin), dir) >= 0 {
					pos = append(pos, i)
				} else {
					neg = append(neg, i)
				}
			}
			return pos, neg
		}
		dir := hint.travel
		if hint.splitBySection {
			dir = hint.section
		}
		pos, neg := split(dir)
		if len(pos) == 0 || len(neg) == 0 {
			dir = hint.section
			if hint.splitBySection {
				dir = hint.travel
			}
			pos, neg = split(dir)
		}
		if len(pos) == 0 || len(neg) == 0 {
			return
		}
		walk(pos, depth+1, hint)
		walk(neg, depth+1, hint)
	}
	walk(faces, 0, patchGridSplit{})
	sort.SliceStable(charts, func(i, j int) bool {
		if charts[i].area != charts[j].area {
			return charts[i].area > charts[j].area
		}
		return charts[i].grid.frame.label < charts[j].grid.frame.label
	})
	return charts, nil
}

// gridSkin emits a closed native solid between two same-shaped spline nets.
// The nets are the measured local surface and a normal-offset copy. Degree-one
// bases preserve the measured grid points as editable control vertices; they
// deliberately avoid claiming a smooth fit that the data does not support.
func linearBasis(n int) ir.Basis {
	b := ir.Basis{Degree: 1}
	for i := 0; i < n; i++ {
		b.Knots = append(b.Knots, float64(i))
		m := 1
		if i == 0 || i == n-1 {
			m = 2
		}
		b.Multiplicities = append(b.Multiplicities, m)
	}
	return b
}

func offsetGrid(grid [][]V, n V, d float64) [][]V {
	out := make([][]V, len(grid))
	for i := range grid {
		out[i] = make([]V, len(grid[i]))
		for j := range grid[i] {
			out[i][j] = add(grid[i][j], mul(n, d))
		}
	}
	return out
}

// offsetChartGrid offsets a measured chart along its measured outward normal.
// Cylinder and cone charts use their fitted axis/radius/inward sign so the slab
// follows the quadric instead of a single mean normal.
func offsetChartGrid(p *part, c patchChart, d float64) [][]V {
	base := c.grid.rows
	out := make([][]V, len(base))
	var axis, origin V
	var slope float64
	var useModel, inward bool
	if p.report != nil && c.region >= 0 && c.region < len(p.report.Regions) {
		reg := p.report.Regions[c.region]
		if reg.Model != nil && (reg.Surface == "cylinder" || reg.Surface == "cone") {
			m := reg.Model
			axis = unit(V(m.Axis))
			origin = V(m.Origin)
			slope = m.Slope
			inward = m.Inward
			useModel = m.Radius > 0 && norm(axis) > .5
		}
	}
	for i := range base {
		out[i] = make([]V, len(base[i]))
		for j, q := range base[i] {
			n := c.grid.frame.normal
			if useModel {
				v := sub(q, origin)
				radial := sub(v, mul(axis, dot(v, axis)))
				rh := unit(radial)
				if norm(rh) > .5 {
					n = rh
					if slope != 0 {
						n = unit(sub(n, mul(axis, slope)))
					}
					if inward {
						n = mul(n, -1)
					}
				}
			}
			out[i][j] = add(q, mul(n, d))
		}
	}
	return out
}

func (b *builder) gridSkin(key string, side0, side1 [][]V) ID {
	n, m := len(side0), len(side0[0])
	s := &ir.Skin{Travel: smoothBasis(n), Section: smoothBasis(m)}
	// The native skin outer/inner orientation follows side order; using
	// [outer, inner] here produced a negative-volume solid, so the measured
	// pair is passed as [second, first] to keep a positive tool volume.
	sides := [2][][]V{side1, side0}
	for k, net := range sides {
		rows := make([][]ir.Handle, n)
		for i := 0; i < n; i++ {
			rows[i] = make([]ir.Handle, m)
			for j := 0; j < m; j++ {
				rows[i][j] = ir.Handle{ID: ID(fmt.Sprintf("%s-s%d-%d-%d", key, k, i, j)), Position: net[i][j]}
			}
		}
		s.Sides[k] = rows
	}
	return b.push(key, ir.Node{Kind: ir.SkinOp, Skin: s})
}

// gridSkinLinear is gridSkin with degree-one travel and section bases. The
// measured grid points become interpolated control vertices, so the native
// patch passes through the fitted samples instead of only approximating them
// as a smooth cubic control net. The resulting polyhedral slab also trims
// cleanly and does not produce dense NURBS boolean tessellation.
func (b *builder) gridSkinLinear(key string, side0, side1 [][]V) ID {
	n, m := len(side0), len(side0[0])
	s := &ir.Skin{Travel: linearBasis(n), Section: linearBasis(m)}
	sides := [2][][]V{side1, side0}
	for k, net := range sides {
		rows := make([][]ir.Handle, n)
		for i := 0; i < n; i++ {
			rows[i] = make([]ir.Handle, m)
			for j := 0; j < m; j++ {
				rows[i][j] = ir.Handle{ID: ID(fmt.Sprintf("%s-s%d-%d-%d", key, k, i, j)), Position: net[i][j]}
			}
		}
		s.Sides[k] = rows
	}
	return b.push(key, ir.Node{Kind: ir.SkinOp, Skin: s})
}

// selectPatchCharts builds measured charts from the largest coherent regions
// and keeps the largest validated pieces. Smaller or unvalidated noise is not
// silently promoted to a native patch.
func (p *part) selectPatchCharts(base coarseBase, stations, cols, maxDepth int) ([]patchChart, int, error) {
	if p.report == nil {
		return nil, 0, fmt.Errorf("no measured regions")
	}
	ids := make([]int, len(p.report.Regions))
	for i := range ids {
		ids[i] = i
	}
	sort.SliceStable(ids, func(i, j int) bool {
		a, b := p.report.Regions[ids[i]], p.report.Regions[ids[j]]
		if a.Area != b.Area {
			return a.Area > b.Area
		}
		return ids[i] < ids[j]
	})
	var charts []patchChart
	used := 0
	for _, id := range ids {
		if p.report.Regions[id].Area < p.area*.005 || used >= 16 {
			break
		}
		// Quadric bands need an axis-aware analytic patch; a constant-normal
		// slab cut of a cylindrical wheel well is not a valid substitute.
		// Quadric charts need an axis-aware cut that stays valid natively;
		// the test radial shell cut still rejected, so they stay outside this
		// slab route for now.
		switch p.report.Regions[id].Surface {
		case "freeform", "plane":
		default:
			continue
		}
		cs, err := buildPatchCharts(p, id, stations, cols, maxDepth)
		if err == nil {
			for k := range cs {
				if classifyPatchChart(base, &cs[k]) && math.Abs(cs[k].margin) >= p.scale*.0005 {
					charts = append(charts, cs[k])
				}
			}
		}
		used++
	}
	// Rank by measured area, coverage and sign certainty. The signed section
	// margin is recorded as evidence and used as a near-coincidence filter, but
	// scoring by margin selected an invalid combination on the body, so it is
	// not the primary ranking.
	sort.SliceStable(charts, func(i, j int) bool {
		a := charts[i].area * charts[i].grid.coverage * math.Abs(2*charts[i].outside-1)
		b := charts[j].area * charts[j].grid.coverage * math.Abs(2*charts[j].outside-1)
		if a != b {
			return a > b
		}
		if charts[i].region != charts[j].region {
			return charts[i].region < charts[j].region
		}
		return charts[i].grid.frame.label < charts[j].grid.frame.label
	})
	return charts, used, nil
}

// patchHullLoft starts from the audited measured coarse hull and conforms
// selected measured charts using signed local normal slabs. Charts outside the
// coarse hull fill; charts inside it cut. Cylinder/cone charts use their fitted
// axis-aware normal field. Uncovered, mixed-sign and axis-aligned end-cap
// charts keep the coarse hull and remain flagged.
func (p *part) patchHullLoft() (ir.Graph, error) {
	if p.localPatches <= 0 {
		return ir.Graph{}, fmt.Errorf("local patch budget is zero")
	}
	base, err := p.coarseHullBase()
	if err != nil {
		return ir.Graph{}, err
	}
	charts, usedRegions, err := p.selectPatchCharts(base, 9, 9, 6)
	if err != nil {
		return ir.Graph{}, err
	}
	if len(charts) == 0 {
		return ir.Graph{}, fmt.Errorf("no validated local patch charts")
	}
	if len(charts) > p.localPatches {
		charts = charts[:p.localPatches]
	}
	thickness := p.scale * .08
	body := base.solid
	area := 0.
	var detail []string
	for i, c := range charts {
		grid := c.grid.rows
		switch c.mode {
		case "fill":
			inner := offsetChartGrid(p, c, -thickness)
			fill := base.b.gridSkin(fmt.Sprintf("patch-%d-fill-shape", i), inner, grid)
			body = base.b.boolean(fmt.Sprintf("patch-%d-fill", i), ir.UnionOp, body, fill)
		case "cut":
			lay := p.scale * .001
			inner := offsetChartGrid(p, c, -lay)
			outer := offsetChartGrid(p, c, thickness)
			trim := base.b.gridSkin(fmt.Sprintf("patch-%d-trim-shape", i), inner, outer)
			body = base.b.boolean(fmt.Sprintf("patch-%d-trim", i), ir.CutOp, body, trim)
		default:
			continue
		}
		area += c.area
		detail = append(detail, fmt.Sprintf("region%d/%s/%s/outside%.2f/margin%.3f/area%.1f/cover%.2f/holdoutP95%.3g", c.region, c.grid.frame.label, c.mode, c.outside, c.margin, c.area, c.grid.coverage, c.grid.holdoutP95))
	}
	base.b.g.Assembly.Parts[0].Family = "patch-hull-loft"
	if len(base.b.g.Layers) > 0 {
		base.b.g.Layers[0].Name = "patch-hull-loft"
	}
	g := base.b.finish(body, p.scale*1e-5, .05)
	summary := fmt.Sprintf("coarse measured hull refined by %d signed local patch slabs from %d largest measured regions; patch area %.1f, slab thickness %.4g. Each chart is classified against the coarse ruled hull by signed section margin: outside charts fill, inside charts cut, axis-aligned, mixed-sign and near-coincident charts are skipped. Quadric charts are excluded pending a valid axis-aware cut. Charts: %s.", len(charts), usedRegions, area, thickness, strings.Join(detail, ", "))
	g.Questions = append(g.Questions, ir.Question{
		ID: p.id + "-coarse", Feature: base.solid, Status: "ambiguous", Summary: base.summary,
	}, ir.Question{
		ID: p.id + "-patch-hull", Feature: body, Status: "ambiguous", Summary: summary,
	}, ir.Question{
		ID: p.id + "-patch-evidence", Status: "ambiguous", Summary: base.evidence,
	})
	return g, nil
}

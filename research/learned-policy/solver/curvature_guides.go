package solver

import (
	"container/heap"
	"fmt"
	"math"
	"sort"
	"time"
)

// CurvatureGuide is a fitted, nonplanar surface guide. Points are diagnostic
// traces, while Controls and NormalControls are the compact generating data.
type CurvatureGuide struct {
	Seed                             Vec
	Family, Patch                    int
	Length, Confidence, HeldoutP95   float64
	Termination                      [2]string
	Controls, NormalControls, Points []Vec
}
type CurvatureGuideReport struct {
	Guides                                                       []CurvatureGuide
	SourceTriangles, SmoothPatches, TracedSeeds, ConfidentFrames int
	SplitSpans, DuplicateSpans, RejectedSpans                    int
	Diagonal, FitTolerance, ElapsedMS                            float64
}
type curvatureFrame struct {
	a, b           Vec
	conf, strength float64
	ok             bool
}
type curvatureFace struct {
	center, normal Vec
	area           float64
	adj            [3]int
	edges          [3]Vec
}
type guideEdge [2]int

func canonicalGuideEdge(a, b int) guideEdge {
	if a > b {
		a, b = b, a
	}
	return guideEdge{a, b}
}
func tangentProjection(p, n Vec) Vec { return unit(sub(p, mul(n, dot(p, n)))) }
func estimateGuideFrame(f []curvatureFace, i int, diag float64, sharp float64) curvatureFrame {
	N := f[i].normal
	u := cross(N, Vec{0, 0, 1})
	if norm(u) < .1 {
		u = cross(N, Vec{0, 1, 0})
	}
	u = unit(u)
	v := unit(cross(N, u))
	// Estimate signed directional curvature on a connected smooth 3-ring.
	var ids [48]int
	ids[0] = i
	end, head := 1, 0
	for depth := 0; depth < 3; depth++ {
		stop := end
		for ; head < stop; head++ {
			for _, j := range f[ids[head]].adj {
				if j < 0 || dot(f[ids[head]].normal, f[j].normal) < sharp || dot(N, f[j].normal) < .65 {
					continue
				}
				exists := false
				for _, k := range ids[:end] {
					if k == j {
						exists = true
						break
					}
				}
				if exists || end == len(ids) {
					continue
				}
				ids[end] = j
				end++
			}
		}
	}
	if end < 5 {
		return curvatureFrame{}
	}
	// Integrated signed edge curvature. Weight by physical edge length
	// and dihedral angle, not the offset between skewed face centroids.
	// Triangulation diagonals on a cylinder contribute zero curvature.
	// Transport the shared edge to the seed tangent before accumulating.
	var s [3]float64
	area := 0.
	for _, j := range ids[:end] {
		area += f[j].area
		for k, q := range f[j].adj {
			if q < 0 || q < j || dot(f[j].normal, f[q].normal) < sharp || dot(N, f[q].normal) < .65 {
				continue
			}
			delta := sub(f[q].normal, f[j].normal)
			angle := math.Atan2(norm(cross(f[j].normal, f[q].normal)), dot(f[j].normal, f[q].normal))
			if angle < 1e-10 {
				continue
			}
			if dot(delta, sub(f[q].center, f[j].center)) < 0 {
				angle = -angle
			}
			edge := f[j].edges[k]
			t := transportGuideDirection(unit(edge), f[j].normal, N)
			co := unit(cross(N, t))
			x, y := dot(co, u), dot(co, v)
			w := angle * norm(edge)
			s[0] += w * x * x
			s[1] += w * x * y
			s[2] += w * y * y
		}
	}
	if area <= 0 {
		return curvatureFrame{}
	}
	for j := range s {
		s[j] *= diag / area
	}
	h := .5 * (s[0] + s[2])
	d := math.Hypot(.5*(s[0]-s[2]), s[1])
	lambda := h - d
	x, y := s[1], lambda-s[0]
	if math.Abs(x)+math.Abs(y) < 1e-14*max(1, math.Abs(h)) {
		x, y = lambda-s[2], s[1]
	}
	a := unit(add(mul(u, x), mul(v, y)))
	if norm(a) == 0 {
		a = u
	}
	b := unit(cross(N, a))
	high := max(math.Abs(h-d), math.Abs(h+d))
	if high < 1e-8 {
		return curvatureFrame{}
	}
	conf := math.Abs(math.Abs(h-d)-math.Abs(h+d)) / high
	return curvatureFrame{a, b, conf, high, true}
}
func guideBarycentric(p []Vec, f [3]int, x Vec) ([3]float64, bool) {
	a, b, c := p[f[0]], p[f[1]], p[f[2]]
	u, v, w := sub(b, a), sub(c, a), sub(x, a)
	aa, bb, cc := dot(u, u), dot(u, v), dot(v, v)
	de := aa*cc - bb*bb
	if de <= 1e-16*aa*cc {
		return [3]float64{}, false
	}
	s, t := (cc*dot(w, u)-bb*dot(w, v))/de, (aa*dot(w, v)-bb*dot(w, u))/de
	return [3]float64{1 - s - t, s, t}, true
}
func chooseGuideDirection(fr curvatureFrame, n, previous Vec) Vec {
	p := tangentProjection(previous, n)
	if !fr.ok || fr.conf < .14 {
		return p
	}
	a, b := fr.a, fr.b
	if dot(a, p) < 0 {
		a = mul(a, -1)
	}
	if dot(b, p) < 0 {
		b = mul(b, -1)
	}
	if dot(b, p) > dot(a, p) {
		a = b
	}
	w := .55 + .4*fr.conf
	return tangentProjection(add(mul(a, w), mul(p, 1-w)), n)
}

// Transport a tangent across a shared edge by the rotation carrying the
// old face normal onto the new one. Projection alone shrinks the crossing
// component and can send a trace backward into the same thin triangle.
func transportGuideDirection(d, n0, n1 Vec) Vec {
	v := cross(n0, n1)
	c := dot(n0, n1)
	if c <= -.999999 {
		return tangentProjection(d, n1)
	}
	return tangentProjection(add(add(d, cross(v, d)), mul(cross(v, cross(v, d)), 1/(1+c))), n1)
}

type guideDistance struct {
	face int
	d    float64
}
type guideHeap []guideDistance

func (h guideHeap) Len() int { return len(h) }
func (h guideHeap) Less(i, j int) bool {
	if h[i].d == h[j].d {
		return h[i].face < h[j].face
	}
	return h[i].d < h[j].d
}
func (h guideHeap) Swap(i, j int) { h[i], h[j] = h[j], h[i] }
func (h *guideHeap) Push(v any)   { *h = append(*h, v.(guideDistance)) }
func (h *guideHeap) Pop() any     { a := *h; v := a[len(a)-1]; *h = a[:len(a)-1]; return v }

// Incremental multi-source shortest distances on the connected face graph.
// Opposite sides of a thin solid are not neighbors merely because they are
// spatially close. Existing distances bound the new propagation.
func updateGuideDistances(f []curvatureFace, patch []int, seed int, dist []float64, sharp float64) {
	h := guideHeap{{seed, 0}}
	dist[seed] = 0
	for len(h) > 0 {
		a := heap.Pop(&h).(guideDistance)
		if a.d != dist[a.face] {
			continue
		}
		for _, j := range f[a.face].adj {
			if j < 0 || patch[j] != patch[seed] || dot(f[a.face].normal, f[j].normal) < sharp {
				continue
			}
			d := a.d + norm(sub(f[a.face].center, f[j].center))
			if d < dist[j] {
				dist[j] = d
				heap.Push(&h, guideDistance{j, d})
			}
		}
	}
}
func traceCurvatureGuide(m triMesh, f []curvatureFace, frames []curvatureFrame, patch []int, start int, dir Vec, diag, sharp float64) ([]sectionPoint, float64, string) {
	i := start
	point := f[i].center
	out := []sectionPoint{{point, f[i].normal}}
	visits := map[int]uint8{}
	L := 0.
	for step := 0; step < 6000; step++ {
		if visits[i] >= 1 {
			if i == start {
				// Only connect a return to the seed if its actual forward
				// ray meets the seed. Do not bridge a nearby spiral turn.
				d := chooseGuideDirection(frames[i], f[i].normal, dir)
				v := sub(f[i].center, point)
				t := dot(v, d)
				if t >= 0 && norm(sub(v, mul(d, t))) <= diag*1e-5 {
					out = append(out, sectionPoint{f[i].center, f[i].normal})
					return out, L + norm(v), "closed"
				}
			}
			return out, L, "revisit"
		}
		visits[i]++
		d := chooseGuideDirection(frames[i], f[i].normal, dir)
		if norm(d) < 1e-9 {
			return out, L, "unresolved"
		}
		bc, ok := guideBarycentric(m.p, m.f[i], point)
		if !ok {
			return out, L, "degenerate"
		}
		ds := diag * .001
		bd, ok := guideBarycentric(m.p, m.f[i], add(point, mul(d, ds)))
		if !ok {
			return out, L, "degenerate"
		}
		distance := math.Inf(1)
		k := -1
		for j := 0; j < 3; j++ {
			der := (bd[j] - bc[j]) / ds
			if der < -1e-12/diag {
				t := -bc[j] / der
				if t >= -diag*1e-8 && t < distance {
					distance = max(0, t)
					k = j
				}
			}
		}
		if k < 0 || !finite(distance) {
			return out, L, "unresolved step"
		}
		exit := add(point, mul(d, distance))
		if distance > diag*1e-9 {
			out = append(out, sectionPoint{exit, f[i].normal})
			L += distance
		}
		if L > 3*diag {
			return out, L, "length limit"
		}
		j := f[i].adj[(k+1)%3]
		if j < 0 || patch[j] != patch[start] || dot(f[i].normal, f[j].normal) < sharp {
			return out, L, "boundary"
		}
		point = add(mul(exit, 1-1e-7), mul(f[j].center, 1e-7))
		dir = transportGuideDirection(d, f[i].normal, f[j].normal)
		i = j
	}
	return out, L, "step limit"
}
func fitCurvatureTrace(p []sectionPoint, diag, tol float64) ([]Vec, []Vec, float64, bool) {
	// Fit in normalized coordinates so scale/rotation do not change the
	// spline regularizer. Endpoints pinned, held-out error explicit.
	if len(p) < 6 {
		return nil, nil, 0, false
	}
	pts, ns, ts := make([]Vec, len(p)), make([]Vec, len(p)), make([]float64, len(p))
	origin := p[0].p
	for i, q := range p {
		pts[i] = mul(sub(q.p, origin), 1/diag)
		ns[i] = q.n
		if i > 0 {
			ts[i] = ts[i-1] + norm(sub(pts[i], pts[i-1]))
		}
	}
	L := ts[len(ts)-1]
	if L < .004 {
		return nil, nil, 0, false
	}
	for i := range ts {
		ts[i] /= L
	}
	limit := min(64, len(pts)-1)
	if limit%2 != 0 {
		limit--
	}
	if limit < 4 {
		return nil, nil, 0, false
	}
	var e95 float64
	var c int
	var cp []Vec
	for c = 4; c <= limit; c += 2 {
		cp = fit(pts, ts, c, true)
		cp[0], cp[c-1] = pts[0], pts[len(pts)-1]
		e := []float64{}
		for i, q := range pts {
			if i%4 == 2 && i < len(pts)-1 {
				e = append(e, norm(sub(q, spline(cp, ts[i])))*diag)
			}
		}
		sort.Float64s(e)
		if len(e) == 0 {
			break
		}
		e95 = e[int(.95*float64(len(e)-1))]
		if e95 <= tol {
			break
		}
	}
	if e95 > tol {
		return nil, nil, e95, false
	}
	c = min(c, limit)
	cp = fit(pts, ts, c, false)
	cp[0], cp[c-1] = pts[0], pts[len(pts)-1]
	for i := range cp {
		cp[i] = add(origin, mul(cp[i], diag))
	}
	return cp, fit(ns, ts, c, false), e95, true
}

type guideSpan struct {
	path              []sectionPoint
	controls, normals []Vec
	error, length     float64
}

func traceArcLength(p []sectionPoint) float64 {
	l := 0.
	for i := 1; i < len(p); i++ {
		l += norm(sub(p[i].p, p[i-1].p))
	}
	return l
}

// Preserve difficult guides by splitting the fit into contiguous spans rather
// than dropping a long route wholesale when one kink exceeds tolerance.
func fitGuideSpans(path []sectionPoint, diag, tol float64, depth int) []guideSpan {
	l := traceArcLength(path)
	if l < diag*.004 || len(path) < 6 {
		return nil
	}
	cp, n, e, ok := fitCurvatureTrace(path, diag, tol)
	if ok {
		return []guideSpan{{path, cp, n, e, l}}
	}
	if depth <= 0 || len(path) < 14 {
		return nil
	}
	// Split near the arc midpoint (not triangle/sample count).
	mid, run := 0, 0.
	for i := 1; i < len(path); i++ {
		run += norm(sub(path[i].p, path[i-1].p))
		if run >= l*.5 {
			mid = i
			break
		}
	}
	mid = max(6, min(len(path)-7, mid))
	a := fitGuideSpans(path[:mid+1], diag, tol, depth-1)
	b := fitGuideSpans(path[mid:], diag, tol, depth-1)
	return append(a, b...)
}

type guideCoverKey [4]int
type guideCoverSample struct{ p, n Vec }

func guideCoverCell(p Vec, step float64, family int) guideCoverKey {
	return guideCoverKey{int(math.Floor(p[0] / step)), int(math.Floor(p[1] / step)), int(math.Floor(p[2] / step)), family}
}
func guideSpanCoverage(span guideSpan, family int, cover map[guideCoverKey][]guideCoverSample, step float64, record bool) float64 {
	hits, m := 0, max(4, int(math.Ceil(span.length/step)))
	for j := 0; j <= m; j++ {
		t := float64(j) / float64(m)
		p := spline(span.controls, t)
		n := unit(spline(span.normals, t))
		k := guideCoverCell(p, step, family)
		if record {
			cover[k] = append(cover[k], guideCoverSample{p, n})
			continue
		}
		matched := false
		for z := -1; z <= 1 && !matched; z++ {
			for y := -1; y <= 1 && !matched; y++ {
				for x := -1; x <= 1 && !matched; x++ {
					for _, q := range cover[guideCoverKey{k[0] + x, k[1] + y, k[2] + z, k[3]}] {
						if dot(n, q.n) > .95 && norm(sub(p, q.p)) <= step {
							matched = true
							break
						}
					}
				}
			}
		}
		if matched {
			hits++
		}
	}
	return float64(hits) / float64(m+1)
}

// DiscoverCurvatureGuides traces the two directional families without a
// supplied region ID, world section plane, or external classifier.
func DiscoverCurvatureGuides(scan Scan, maxSeeds int, relativeTolerance float64) (CurvatureGuideReport, error) {
	t0 := time.Now()
	m := meshFromScan(scan)
	R := CurvatureGuideReport{SourceTriangles: len(m.f)}
	if len(m.f) == 0 {
		return R, fmt.Errorf("empty mesh")
	}
	if maxSeeds <= 0 {
		maxSeeds = 48
	}
	if relativeTolerance <= 0 {
		relativeTolerance = .00025
	}
	lo, hi := m.p[0], m.p[0]
	for _, p := range m.p {
		for k := 0; k < 3; k++ {
			lo[k] = min(lo[k], p[k])
			hi[k] = max(hi[k], p[k])
		}
	}
	diag := norm(sub(hi, lo))
	if diag <= 0 {
		return R, fmt.Errorf("zero extent")
	}
	R.Diagonal = diag
	R.FitTolerance = diag * relativeTolerance
	sharp := math.Cos(36 * math.Pi / 180)
	f := make([]curvatureFace, len(m.f))
	type edgeRef struct{ i, k int }
	e := map[guideEdge][]edgeRef{}
	for i, t := range m.f {
		a, b, c := m.p[t[0]], m.p[t[1]], m.p[t[2]]
		n := cross(sub(b, a), sub(c, a))
		f[i] = curvatureFace{center: mul(add(add(a, b), c), 1./3), normal: unit(n), area: norm(n) * .5, adj: [3]int{-1, -1, -1}, edges: [3]Vec{sub(b, a), sub(c, b), sub(a, c)}}
		for k := 0; k < 3; k++ {
			q := canonicalGuideEdge(t[k], t[(k+1)%3])
			e[q] = append(e[q], edgeRef{i, k})
		}
	}
	for _, v := range e {
		if len(v) == 2 {
			a, b := v[0], v[1]
			f[a.i].adj[a.k] = b.i
			f[b.i].adj[b.k] = a.i
		}
	}
	patch := make([]int, len(f))
	for i := range patch {
		patch[i] = -1
	}
	type P struct {
		ids  []int
		area float64
	}
	var patches []P
	total := 0.
	for i := range f {
		if patch[i] >= 0 || f[i].area <= 0 {
			continue
		}
		id := len(patches)
		p := P{ids: []int{i}}
		patch[i] = id
		for j := 0; j < len(p.ids); j++ {
			k := p.ids[j]
			p.area += f[k].area
			for _, q := range f[k].adj {
				if q >= 0 && patch[q] < 0 && dot(f[k].normal, f[q].normal) >= sharp {
					patch[q] = id
					p.ids = append(p.ids, q)
				}
			}
		}
		total += p.area
		patches = append(patches, p)
	}
	type ranked struct {
		id   int
		area float64
	}
	rank := []ranked{}
	for i, p := range patches {
		if p.area >= total*.003 && len(p.ids) >= 18 {
			rank = append(rank, ranked{i, p.area})
		}
	}
	sort.SliceStable(rank, func(i, j int) bool { return rank[i].area > rank[j].area })
	R.SmoothPatches = len(rank)
	frames := make([]curvatureFrame, len(f))
	cover := map[guideCoverKey][]guideCoverSample{}
	budget := maxSeeds
	for _, p := range rank {
		if budget <= 0 {
			break
		}
		ids := patches[p.id].ids
		for _, i := range ids {
			frames[i] = estimateGuideFrame(f, i, diag, sharp)
			if frames[i].ok && frames[i].conf > .18 {
				R.ConfidentFrames++
			}
		}
		nSeed := min(budget, max(2, int(math.Round(float64(maxSeeds)*p.area/total))))
		dist := make([]float64, len(f))
		for j := range dist {
			dist[j] = 3 * diag
		}
		used := map[int]bool{}
		for ss := 0; ss < nSeed; ss++ {
			best := -1
			score := 0.
			for j, i := range ids {
				fr := frames[i]
				if used[i] || !fr.ok || fr.conf < .18 {
					continue
				}
				w := min(dist[i]/diag, 3) * (.3 + .7*fr.conf) * (.35 + .65*min(1, math.Sqrt(fr.strength)/4))
				if w > score {
					score = w
					best = j
				}
			}
			if best < 0 {
				break
			}
			seed := ids[best]
			used[seed] = true
			R.TracedSeeds++
			budget--
			updateGuideDistances(f, patch, seed, dist, sharp)
			for family, dir := range [2]Vec{frames[seed].a, frames[seed].b} {
				a, d1, t1 := traceCurvatureGuide(m, f, frames, patch, seed, mul(dir, -1), diag, sharp)
				b, d2, t2 := traceCurvatureGuide(m, f, frames, patch, seed, dir, diag, sharp)
				path := make([]sectionPoint, 0, len(a)+len(b))
				if t1 == "closed" {
					path = a
					d2 = 0
					t2 = "same circuit"
				} else if t2 == "closed" {
					path = b
					d1 = 0
					t1 = "same circuit"
				} else {
					for j := len(a) - 1; j > 0; j-- {
						path = append(path, a[j])
					}
					path = append(path, b...)
				}
				if d1+d2 < diag*.012 {
					continue
				}
				spans := fitGuideSpans(path, diag, R.FitTolerance, 3)
				if len(spans) == 0 {
					R.RejectedSpans++
					continue
				}
				if len(spans) > 1 {
					R.SplitSpans += len(spans)
				}
				for _, span := range spans {
					// Drop only geometrically and directionally duplicated
					// spans, never merely because omission improves the error.
					if guideSpanCoverage(span, family, cover, R.FitTolerance*1.5, false) > .97 {
						R.DuplicateSpans++
						continue
					}
					guideSpanCoverage(span, family, cover, R.FitTolerance*1.5, true)
					pts := make([]Vec, len(span.path))
					for j, x := range span.path {
						pts[j] = x.p
					}
					term := [2]string{t1, t2}
					if len(span.path) != len(path) {
						term = [2]string{"split", "split"}
					}
					R.Guides = append(R.Guides, CurvatureGuide{f[seed].center, family, p.id, span.length, frames[seed].conf, span.error, term, span.controls, span.normals, pts})
				}
			}
		}
	}
	R.ElapsedMS = float64(time.Since(t0).Microseconds()) / 1000
	return R, nil
}

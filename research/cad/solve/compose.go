package solve

import (
	"fmt"
	"math"
	"slices"
	"sort"

	ops "deshimator/research/cad/operations"
	ir "deshimator/research/cadir"
)

// support-slab recovery composes a part from measured planar support levels.
//
// A planar region whose normal is parallel to a build direction marks a
// genuine feature boundary: a cap, a step, a pocket floor or a boss top. The
// intervals between consecutive levels have constant cross-section topology.
// Each interval is built from its own measured outer loop and local holes,
// then all intervals are unioned. This deliberately does not require the
// whole part to be one global sweep, a single loop, or an analytic family.
type slabLoop struct {
	points []V
	area   float64
}
type slabSection struct {
	outer []V
	holes []slabLoop
}
type sectionIsland struct {
	outer []V
	holes []slabLoop
}
type slabAxis struct {
	direction   V
	levels      []float64
	supportArea float64
}
type loopPair struct {
	start, stop []V
}
type islandBuild struct {
	pairs    []loopPair
	complex  int
	residual float64
}
type slabBuild struct {
	islands  []islandBuild
	complex  int
	residual float64
}

func loopArea(points []V, u, v V) float64 {
	area := 0.
	for i, a := range points {
		b := points[(i+1)%len(points)]
		area += dot(a, u)*dot(b, v) - dot(b, u)*dot(a, v)
	}
	return area * .5
}
func polygonContains2D(p V, polygon []V, u, v V) bool {
	x, y := dot(p, u), dot(p, v)
	inside := false
	for i, a := range polygon {
		b := polygon[(i+1)%len(polygon)]
		ax, ay := dot(a, u), dot(a, v)
		bx, by := dot(b, u), dot(b, v)
		if (ay > y) != (by > y) {
			if x < ax+(y-ay)*(bx-ax)/(by-ay) {
				inside = !inside
			}
		}
	}
	return inside
}
func loopCentroid(points []V, u, v V) (float64, float64) {
	area, x, y := 0., 0., 0.
	for i, a := range points {
		b := points[(i+1)%len(points)]
		ax, ay := dot(a, u), dot(a, v)
		bx, by := dot(b, u), dot(b, v)
		c := ax*by - bx*ay
		area += c
		x += (ax + bx) * c
		y += (ay + by) * c
	}
	if math.Abs(area) < 1e-20 {
		for _, a := range points {
			x += dot(a, u)
			y += dot(a, v)
		}
		return x / float64(len(points)), y / float64(len(points))
	}
	return x / (3 * area), y / (3 * area)
}

// cleanLoop removes repeated section samples and only then simplifies
// collinear runs. Removing corners first can erase a dense smooth loop whose
// local chords are all below the tolerance; keeping the deduplicated loop is
// always the safer fallback.
func cleanLoop(points []V, tol float64) []V {
	var out []V
	for _, q := range points {
		if len(out) > 0 && norm(sub(q, out[len(out)-1])) <= tol {
			continue
		}
		out = append(out, q)
	}
	for len(out) > 1 && norm(sub(out[0], out[len(out)-1])) <= tol {
		out = out[:len(out)-1]
	}
	if len(out) < 3 {
		return nil
	}
	reduced := corners(out, tol)
	if len(reduced) >= 3 {
		return reduced
	}
	return out
}
func validLoop(points []V, tol float64) bool {
	if len(points) < 3 {
		return false
	}
	for i, a := range points {
		if norm(sub(points[(i+1)%len(points)], a)) <= tol {
			return false
		}
	}
	return true
}

func asSection(isl sectionIsland) slabSection {
	return slabSection{outer: isl.outer, holes: isl.holes}
}

func sectionIslandMetrics(isl sectionIsland, u, v V) (area, cx, cy float64, holes int) {
	area = math.Abs(loopArea(isl.outer, u, v))
	for _, h := range isl.holes {
		area -= math.Abs(loopArea(h.points, u, v))
	}
	cx, cy = loopCentroid(isl.outer, u, v)
	return area, cx, cy, len(isl.holes)
}

// assignMinimumCost solves the square minimum-cost assignment with the
// deterministic Hungarian algorithm. The caller has already fixed island
// ordering; the algorithm only resolves geometric correspondence.
func assignMinimumCost(cost [][]float64) []int {
	n := len(cost)
	if n == 0 {
		return nil
	}
	u := make([]float64, n+1)
	v := make([]float64, n+1)
	p := make([]int, n+1)
	way := make([]int, n+1)
	for i := 1; i <= n; i++ {
		p[0] = i
		j0 := 0
		minv := make([]float64, n+1)
		used := make([]bool, n+1)
		for j := 1; j <= n; j++ {
			minv[j] = math.Inf(1)
		}
		for {
			used[j0] = true
			i0 := p[j0]
			delta := math.Inf(1)
			j1 := 0
			for j := 1; j <= n; j++ {
				if used[j] {
					continue
				}
				cur := cost[i0-1][j-1] - u[i0] - v[j]
				if cur < minv[j] {
					minv[j] = cur
					way[j] = j0
				}
				if minv[j] < delta {
					delta = minv[j]
					j1 = j
				}
			}
			for j := 0; j <= n; j++ {
				if used[j] {
					u[p[j]] += delta
					v[j] -= delta
				} else {
					minv[j] -= delta
				}
			}
			j0 = j1
			if p[j0] == 0 {
				break
			}
		}
		for {
			j1 := way[j0]
			p[j0] = p[j1]
			j0 = j1
			if j0 == 0 {
				break
			}
		}
	}
	out := make([]int, n)
	for j := 1; j <= n; j++ {
		out[p[j]-1] = j - 1
	}
	return out
}

// matchIslandSets pairs material islands between two stations. Centroid and
// material-area distance drive the assignment; a large penalty keeps islands
// with different hole counts apart, and any residual hole-count mismatch is
// reported as a topology change rather than guessed.
func matchIslandSets(ref, candidate []sectionIsland, u, v V) ([]int, error) {
	if len(ref) != len(candidate) {
		return nil, fmt.Errorf("island count changed from %d to %d", len(ref), len(candidate))
	}
	n := len(ref)
	if n == 0 {
		return nil, nil
	}
	type metric struct {
		area, cx, cy float64
		holes        int
	}
	r := make([]metric, n)
	c := make([]metric, n)
	scale := 0.
	for i := range ref {
		area, cx, cy, holes := sectionIslandMetrics(ref[i], u, v)
		r[i] = metric{area, cx, cy, holes}
		area, cx, cy, holes = sectionIslandMetrics(candidate[i], u, v)
		c[i] = metric{area, cx, cy, holes}
		scale += math.Sqrt(math.Max(0, r[i].area))
	}
	scale /= float64(n)
	if scale <= 0 {
		scale = 1
	}
	cost := make([][]float64, n)
	for i := range n {
		cost[i] = make([]float64, n)
		for j := range n {
			cost[i][j] = math.Hypot(r[i].cx-c[j].cx, r[i].cy-c[j].cy) +
				math.Abs(math.Sqrt(math.Max(0, r[i].area))-math.Sqrt(math.Max(0, c[j].area)))
			if r[i].holes != c[j].holes {
				cost[i][j] += (10 + math.Abs(float64(r[i].holes-c[j].holes))) * scale
			}
		}
	}
	assign := assignMinimumCost(cost)
	for i, j := range assign {
		if r[i].holes != c[j].holes {
			return nil, fmt.Errorf("island hole count changed from %d to %d", r[i].holes, c[j].holes)
		}
	}
	return assign, nil
}

func midLinearityError(ref, mid, far slabSection) float64 {
	e := 0.
	for i, q := range ref.outer {
		e = max(e, norm(sub(mid.outer[i], mul(add(q, far.outer[i]), .5))))
	}
	for j, rh := range ref.holes {
		for i, q := range rh.points {
			e = max(e, norm(sub(mid.holes[j].points[i], mul(add(q, far.holes[j].points[i]), .5))))
		}
	}
	return e
}

func interpolateIsland(ref, far slabSection, f float64) sectionIsland {
	out := sectionIsland{outer: make([]V, len(ref.outer))}
	for i, q := range ref.outer {
		out.outer[i] = add(q, mul(sub(far.outer[i], q), f))
	}
	for j, rh := range ref.holes {
		pts := make([]V, len(rh.points))
		for i, q := range rh.points {
			pts[i] = add(q, mul(sub(far.holes[j].points[i], q), f))
		}
		out.holes = append(out.holes, slabLoop{points: pts})
	}
	return out
}

func extrapolateLoops(q, far []V, end bool) []V {
	out := make([]V, len(q))
	for i := range q {
		d := sub(far[i], q[i])
		if end {
			out[i] = add(q[i], mul(d, 1.5))
		} else {
			out[i] = add(q[i], mul(d, -.5))
		}
	}
	return out
}

func pointSegmentDistance3(p, a, b V) float64 {
	ab := sub(b, a)
	den := dot(ab, ab)
	t := 0.
	if den > 0 {
		t = dot(sub(p, a), ab) / den
		t = min(1, max(0, t))
	}
	return norm(sub(p, add(a, mul(ab, t))))
}

func dpOpen(points []V, tol float64) []V {
	if len(points) <= 2 {
		return points
	}
	idx, worst := 0, -1.
	for i := 1; i < len(points)-1; i++ {
		d := pointSegmentDistance3(points[i], points[0], points[len(points)-1])
		if d > worst {
			worst, idx = d, i
		}
	}
	if worst <= tol {
		return []V{points[0], points[len(points)-1]}
	}
	left := dpOpen(points[:idx+1], tol)
	right := dpOpen(points[idx:], tol)
	return append(left[:len(left)-1], right...)
}

// simplifyClosedLoop keeps a deterministic extremal anchor pair and simplifies
// the two chains between them. The removed-point deviation is bounded by tol,
// so the simplification error remains a reported, controlled local budget.
func simplifyClosedLoop(points []V, tol float64, u, v V) []V {
	n := len(points)
	if n < 4 || tol <= 0 {
		return points
	}
	i0, i1 := 0, 0
	for i := 1; i < n; i++ {
		if dot(points[i], u) > dot(points[i0], u) ||
			(dot(points[i], u) == dot(points[i0], u) && dot(points[i], v) > dot(points[i0], v)) {
			i0 = i
		}
		if dot(points[i], u) < dot(points[i1], u) ||
			(dot(points[i], u) == dot(points[i1], u) && dot(points[i], v) < dot(points[i1], v)) {
			i1 = i
		}
	}
	if i0 == i1 {
		best := -1.
		for i := range n {
			if d := norm(sub(points[i], points[i0])); d > best {
				best, i1 = d, i
			}
		}
	}
	if i0 == i1 {
		return points
	}
	walk := func(from, to int) []V {
		var out []V
		for {
			out = append(out, points[from])
			if from == to {
				break
			}
			from = (from + 1) % n
		}
		return out
	}
	a := dpOpen(walk(i0, i1), tol)
	b := dpOpen(walk(i1, i0), tol)
	if len(a) < 2 || len(b) < 2 {
		return points
	}
	out := append(append([]V{}, a[:len(a)-1]...), b[:len(b)-1]...)
	if len(out) < 3 {
		return points
	}
	return out
}

func normalizeLoopOrientation(points []V, u, v V) []V {
	if loopArea(points, u, v) < 0 {
		out := slices.Clone(points)
		slices.Reverse(out)
		return out
	}
	return points
}

func resampleClosedLoop(points []V, n int, u, v V) []V {
	m := len(points)
	if m < 3 || n < 3 {
		return nil
	}
	anchor := 0
	for i := 1; i < m; i++ {
		if dot(points[i], u) > dot(points[anchor], u) ||
			(dot(points[i], u) == dot(points[anchor], u) && dot(points[i], v) > dot(points[anchor], v)) {
			anchor = i
		}
	}
	pts := make([]V, m)
	for j := range m {
		pts[j] = points[(anchor+j)%m]
	}
	cum := make([]float64, m+1)
	for j := range m {
		cum[j+1] = cum[j] + norm(sub(pts[(j+1)%m], pts[j]))
	}
	total := cum[m]
	if total <= 0 {
		return nil
	}
	out := make([]V, 0, n)
	for k := 0; k < n; k++ {
		s := total * float64(k) / float64(n)
		lo, hi := 0, m
		for lo+1 < hi {
			mid := (lo + hi) / 2
			if cum[mid] <= s {
				lo = mid
			} else {
				hi = mid
			}
		}
		j := min(lo, m-1)
		seg := cum[j+1] - cum[j]
		t := 0.
		if seg > 0 {
			t = (s - cum[j]) / seg
		}
		a, b := pts[j], pts[(j+1)%m]
		out = append(out, add(a, mul(sub(b, a), t)))
	}
	return out
}

func alignResampledLoops(ref, candidate []V, u, v V) ([]V, float64) {
	n := len(ref)
	if n != len(candidate) || n < 3 {
		return nil, math.Inf(1)
	}
	best := []V(nil)
	bestErr := math.Inf(1)
	for shift := 0; shift < n; shift++ {
		sum := 0.
		for i := range n {
			d := sub(ref[i], candidate[(shift+i)%n])
			du, dv := dot(d, u), dot(d, v)
			sum += du*du + dv*dv
		}
		if sum < bestErr {
			bestErr = sum
			best = append(slices.Clone(candidate[shift:]), candidate[:shift]...)
		}
	}
	return best, math.Sqrt(bestErr / float64(n))
}

func geometricLoopPair(ref, far []V, u, v V, simplifyTol float64) ([]V, []V, float64, error) {
	r := normalizeLoopOrientation(simplifyClosedLoop(ref, simplifyTol, u, v), u, v)
	f := normalizeLoopOrientation(simplifyClosedLoop(far, simplifyTol, u, v), u, v)
	if len(r) < 3 || len(f) < 3 {
		return nil, nil, math.Inf(1), fmt.Errorf("degenerate geometric loop")
	}
	n := max(len(r), len(f))
	rr := resampleClosedLoop(r, n, u, v)
	ff := resampleClosedLoop(f, n, u, v)
	if rr == nil || ff == nil {
		return nil, nil, math.Inf(1), fmt.Errorf("loop resampling failed")
	}
	aligned, rms := alignResampledLoops(rr, ff, u, v)
	if aligned == nil {
		return nil, nil, math.Inf(1), fmt.Errorf("loop alignment failed")
	}
	return rr, aligned, rms, nil
}

func matchLoopSets(ref, candidate []slabLoop, u, v V) ([]int, error) {
	if len(ref) != len(candidate) {
		return nil, fmt.Errorf("hole count changed from %d to %d", len(ref), len(candidate))
	}
	n := len(ref)
	if n == 0 {
		return nil, nil
	}
	type metric struct{ area, cx, cy float64 }
	r := make([]metric, n)
	c := make([]metric, n)
	for i := range n {
		r[i].area = math.Abs(loopArea(ref[i].points, u, v))
		r[i].cx, r[i].cy = loopCentroid(ref[i].points, u, v)
		c[i].area = math.Abs(loopArea(candidate[i].points, u, v))
		c[i].cx, c[i].cy = loopCentroid(candidate[i].points, u, v)
	}
	cost := make([][]float64, n)
	for i := range n {
		cost[i] = make([]float64, n)
		for j := range n {
			cost[i][j] = math.Hypot(r[i].cx-c[j].cx, r[i].cy-c[j].cy) +
				math.Abs(math.Sqrt(math.Max(0, r[i].area))-math.Sqrt(math.Max(0, c[j].area)))
		}
	}
	return assignMinimumCost(cost), nil
}

func geometricSectionPair(ref, far slabSection, u, v V, simplifyTol float64) (slabSection, slabSection, float64, error) {
	ro, fo, residual, err := geometricLoopPair(ref.outer, far.outer, u, v, simplifyTol)
	if err != nil {
		return slabSection{}, slabSection{}, math.Inf(1), err
	}
	outR := slabSection{outer: ro}
	outF := slabSection{outer: fo}
	if len(ref.holes) != len(far.holes) {
		return slabSection{}, slabSection{}, math.Inf(1), fmt.Errorf("hole count changed")
	}
	match, err := matchLoopSets(ref.holes, far.holes, u, v)
	if err != nil {
		return slabSection{}, slabSection{}, math.Inf(1), err
	}
	for i, rh := range ref.holes {
		fh := far.holes[match[i]]
		rH, fH, r2, err := geometricLoopPair(rh.points, fh.points, u, v, simplifyTol)
		if err != nil {
			return slabSection{}, slabSection{}, math.Inf(1), err
		}
		outR.holes = append(outR.holes, slabLoop{points: rH})
		outF.holes = append(outF.holes, slabLoop{points: fH})
		residual = max(residual, r2)
	}
	return outR, outF, residual, nil
}

// measuredLoops converts exact source sections to the same ordered, cleaned
// contours used by the existing native composition path.
func measuredLoops(raw [][]V, n V, eps, flat float64) []slabLoop {
	u, v := basis(n)
	var loops []slabLoop
	for _, q := range raw {
		q = cleanLoop(q, flat)
		if len(q) < 3 {
			continue
		}
		area := math.Abs(loopArea(q, u, v))
		if area <= eps*eps {
			continue
		}
		loops = append(loops, slabLoop{points: q, area: area})
	}
	sort.SliceStable(loops, func(i, j int) bool {
		if loops[i].area != loops[j].area {
			return loops[i].area > loops[j].area
		}
		ax, ay := loopCentroid(loops[i].points, u, v)
		bx, by := loopCentroid(loops[j].points, u, v)
		if ax != bx {
			return ax < bx
		}
		return ay < by
	})
	return loops
}

func (p *part) rawSectionLoops(n V, h, eps, flat float64) ([]slabLoop, error) {
	loops := measuredLoops(section(p.m, n, h), n, eps, flat)
	if len(loops) == 0 {
		// Retry only the degeneracy at an exact tessellation seam.
		for _, f := range []float64{1e-6, -1e-6, 1e-5, -1e-5, 1e-4, -1e-4} {
			if q := measuredLoops(section(p.m, n, h+f*p.scale), n, eps, flat); len(q) > 0 {
				loops = q
				break
			}
		}
	}
	if len(loops) == 0 {
		return nil, fmt.Errorf("empty section")
	}
	return loops, nil
}

// classifyIslands uses containment depth to attach every hole to its immediate
// material parent. Nested material (depth two) remains a separate island so
// Boolean union can add it back after the enclosing hole is cut.
func classifyIslands(loops []slabLoop, u, v V) ([]sectionIsland, error) {
	depth := make([]int, len(loops))
	parent := make([]int, len(loops))
	for i, q := range loops {
		parent[i] = -1
		for j := 0; j < i; j++ {
			if polygonContains2D(q.points[0], loops[j].points, u, v) {
				depth[i]++
				parent[i] = j
			}
		}
	}
	at := map[int]int{}
	var out []sectionIsland
	for i, q := range loops {
		if depth[i]%2 == 0 {
			at[i] = len(out)
			out = append(out, sectionIsland{outer: q.points})
		}
	}
	for i, q := range loops {
		if depth[i]%2 == 0 {
			continue
		}
		pid := parent[i]
		if pid < 0 || depth[pid]%2 != 0 {
			return nil, fmt.Errorf("unparented section hole")
		}
		idx, ok := at[pid]
		if !ok {
			return nil, fmt.Errorf("section hole has no material parent")
		}
		out[idx].holes = append(out[idx].holes, q)
	}
	return out, nil
}

func (p *part) sectionIslands(n V, h, eps, flat float64) ([]sectionIsland, error) {
	loops, err := p.rawSectionLoops(n, h, eps, flat)
	if err != nil {
		return nil, err
	}
	u, v := basis(n)
	return classifyIslands(loops, u, v)
}

// sectionLoops classifies the closed source sections at one station. Loop
// depth uses containment, so nested islands are not silently treated as holes.
func (p *part) sectionLoops(n V, h, eps, flat float64) (slabSection, error) {
	islands, err := p.sectionIslands(n, h, eps, flat)
	if err != nil {
		return slabSection{}, err
	}
	if len(islands) != 1 {
		return slabSection{}, fmt.Errorf("section has %d material components", len(islands))
	}
	return slabSection{outer: islands[0].outer, holes: islands[0].holes}, nil
}

// alignSlabLoop finds the cyclic correspondence and orientation with the
// smallest in-plane RMS residual.
func alignSlabLoop(ref, candidate []V, u, v V) ([]V, float64) {
	if len(ref) != len(candidate) || len(ref) < 3 {
		return nil, math.Inf(1)
	}
	n := len(ref)
	best, bestErr := []V(nil), math.Inf(1)
	for _, flip := range []bool{false, true} {
		c := slices.Clone(candidate)
		if flip {
			slices.Reverse(c)
		}
		for shift := 0; shift < n; shift++ {
			var sum float64
			for j := range n {
				d := sub(ref[j], c[(shift+j)%n])
				du, dv := dot(d, u), dot(d, v)
				sum += du*du + dv*dv
			}
			if sum < bestErr {
				bestErr = sum
				best = append(slices.Clone(c[shift:]), c[:shift]...)
			}
		}
	}
	return best, math.Sqrt(bestErr / float64(n))
}
func (p *part) matchSection(ref slabSection, candidate slabSection, u, v V) (slabSection, error) {
	out := slabSection{}
	outer, outerErr := alignSlabLoop(ref.outer, candidate.outer, u, v)
	if outer == nil || math.IsInf(outerErr, 0) {
		return out, fmt.Errorf("outer loop changed topology")
	}
	out.outer = outer
	if len(ref.holes) != len(candidate.holes) {
		return out, fmt.Errorf("hole count changed from %d to %d", len(ref.holes), len(candidate.holes))
	}
	used := make([]bool, len(candidate.holes))
	for _, rh := range ref.holes {
		rx, ry := loopCentroid(rh.points, u, v)
		best, bestD := -1, math.Inf(1)
		for j, ch := range candidate.holes {
			if used[j] {
				continue
			}
			cx, cy := loopCentroid(ch.points, u, v)
			d := math.Hypot(cx-rx, cy-ry)
			if d < bestD {
				best, bestD = j, d
			}
		}
		if best < 0 {
			return out, fmt.Errorf("unmatched hole")
		}
		used[best] = true
		aligned, e := alignSlabLoop(rh.points, candidate.holes[best].points, u, v)
		if math.IsInf(e, 0) {
			return out, fmt.Errorf("hole loop changed point count")
		}
		out.holes = append(out.holes, slabLoop{points: aligned})
	}
	return out, nil
}

// localAxisEvidence derives candidate build directions only from measured
// planar or rotational supports. Repeated parallel planes are grouped by
// measured offset; the extremes of the part must be bounded by supports,
// because the method never extrapolates into unmeasured freeform ends.
func (p *part) localAxes() []slabAxis {
	minArea := p.area * .0004
	var dirs []V
	add := func(d V) {
		d = unit(d)
		if norm(d) == 0 {
			return
		}
		// Canonical sign keeps the candidate order independent of source
		// orientation and makes the tie-break below deterministic.
		m := 0
		for j := 1; j < 3; j++ {
			if math.Abs(d[j]) > math.Abs(d[m]) {
				m = j
			}
		}
		if d[m] < 0 {
			d = mul(d, -1)
		}
		for _, q := range dirs {
			if math.Abs(dot(d, q)) > .9995 {
				return
			}
		}
		dirs = append(dirs, d)
	}
	for _, r := range p.report.Regions {
		if r.Model == nil || r.Area < minArea {
			continue
		}
		switch r.Surface {
		case "plane":
			add(V(r.Model.Axis))
		case "cylinder", "cone":
			if r.Model.Span > 0 {
				add(V(r.Model.Axis))
			}
		}
	}
	ulp := 0.
	for _, x := range p.m.Pos {
		v := float32(math.Abs(x))
		ulp = max(ulp, float64(math.Nextafter32(v, 0)-v)*-1)
	}
	eps := max(p.scale*2e-6, 8*ulp)
	var out []slabAxis
	for _, d := range dirs {
		var supportLevels []float64
		supportArea := 0.
		for _, r := range p.report.Regions {
			if r.Model == nil || r.Surface != "plane" || r.Area < minArea {
				continue
			}
			n := unit(V(r.Model.Axis))
			if math.Abs(dot(n, d)) < .9995 {
				continue
			}
			supportLevels = append(supportLevels, dot(V(r.Model.Origin), d))
			supportArea += r.Area
		}
		if len(supportLevels) < 2 {
			continue
		}
		sort.Float64s(supportLevels)
		var grouped []float64
		for _, x := range supportLevels {
			if len(grouped) == 0 || x-grouped[len(grouped)-1] > eps {
				grouped = append(grouped, x)
			}
		}
		if len(grouped) < 2 {
			continue
		}
		lo, hi := math.Inf(1), math.Inf(-1)
		for i := range len(p.m.Pos) / 3 {
			z := dot(point(p.m, i), d)
			lo, hi = min(lo, z), max(hi, z)
		}
		endTol := max(p.scale*2e-4, 32*ulp)
		if grouped[0] > lo+endTol || grouped[len(grouped)-1] < hi-endTol {
			continue
		}
		// Extend the support boundaries with axial extents of measured
		// regions. A tooth bevel, boss or chamfer has no perpendicular cap
		// plane at each of its bands, but its region boundary still marks
		// where the local cross-section changes.
		loReg := map[int]float64{}
		hiReg := map[int]float64{}
		for i := range p.m.Triangles {
			r := p.report.FaceRegion[i]
			if r < 0 || r >= len(p.report.Regions) || p.report.Regions[r].Area < minArea {
				continue
			}
			for _, j := range p.m.Idx[3*i : 3*i+3] {
				z := dot(point(p.m, j), d)
				v, ok := loReg[r]
				if !ok || z < v {
					loReg[r] = z
				}
				v, ok = hiReg[r]
				if !ok || z > v {
					hiReg[r] = z
				}
			}
		}
		levels := slices.Clone(grouped)
		for r, v := range loReg {
			levels = append(levels, v, hiReg[r])
		}
		sort.Float64s(levels)
		var all []float64
		for _, x := range levels {
			if x < lo-eps || x > hi+eps {
				continue
			}
			if len(all) == 0 || x-all[len(all)-1] > eps {
				all = append(all, x)
			}
		}
		if len(all) < 2 {
			continue
		}
		out = append(out, slabAxis{direction: d, levels: all, supportArea: supportArea})
	}
	// Strongest measured support coverage first, then the simplest profile.
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].supportArea != out[j].supportArea {
			return out[i].supportArea > out[j].supportArea
		}
		if len(out[i].levels) != len(out[j].levels) {
			return len(out[i].levels) < len(out[j].levels)
		}
		return slices.Compare(out[i].direction[:], out[j].direction[:]) < 0
	})
	return out
}

func pointSegment2D(p, a, b, u, v V) float64 {
	px, py := dot(p, u), dot(p, v)
	ax, ay := dot(a, u), dot(a, v)
	bx, by := dot(b, u), dot(b, v)
	dx, dy := bx-ax, by-ay
	t := 0.
	if d := dx*dx + dy*dy; d > 1e-30 {
		t = ((px-ax)*dx + (py-ay)*dy) / d
		t = min(1, max(0, t))
	}
	return math.Hypot(px-ax-t*dx, py-ay-t*dy)
}
func loopHausdorff(a, b []V, u, v V) float64 {
	one := func(p, q []V) float64 {
		worst := 0.
		for i, x := range p {
			y := p[(i+1)%len(p)]
			for _, z := range []V{x, mul(add(x, y), .5)} {
				best := math.Inf(1)
				for j, s := range q {
					best = min(best, pointSegment2D(z, s, q[(j+1)%len(q)], u, v))
				}
				worst = max(worst, best)
			}
		}
		return worst
	}
	return max(one(a, b), one(b, a))
}
func sectionGeometryError(ref, candidate slabSection, u, v V) (float64, error) {
	if len(ref.holes) != len(candidate.holes) {
		return math.Inf(1), fmt.Errorf("hole count changed")
	}
	e := loopHausdorff(ref.outer, candidate.outer, u, v)
	used := make([]bool, len(candidate.holes))
	for _, rh := range ref.holes {
		rx, ry := loopCentroid(rh.points, u, v)
		best, bestD := -1, math.Inf(1)
		for j, ch := range candidate.holes {
			if used[j] {
				continue
			}
			cx, cy := loopCentroid(ch.points, u, v)
			if d := math.Hypot(cx-rx, cy-ry); d < bestD {
				best, bestD = j, d
			}
		}
		if best < 0 {
			return math.Inf(1), fmt.Errorf("unmatched hole")
		}
		used[best] = true
		e = max(e, loopHausdorff(rh.points, candidate.holes[best].points, u, v))
	}
	return e, nil
}
func atLevel(points []V, axis V, level float64) []V {
	out := make([]V, len(points))
	for i, q := range points {
		out[i] = add(q, mul(axis, level-dot(q, axis)))
	}
	return out
}
func (p *part) buildSlabIsland(axis V, a, b, eps, flat float64) (islandBuild, error) {
	h := b - a
	stations := []float64{h * .25, h * .5, h * .75}
	held := []float64{h * .125, h * .875}
	var secs []slabSection
	for _, t := range stations {
		s, err := p.sectionLoops(axis, a+t, eps, flat)
		if err != nil {
			return islandBuild{}, fmt.Errorf("station %g: %w", a+t, err)
		}
		secs = append(secs, s)
	}
	var holdSecs []slabSection
	for _, t := range held {
		s, err := p.sectionLoops(axis, a+t, eps, flat)
		if err != nil {
			return islandBuild{}, fmt.Errorf("held-out station %g: %w", a+t, err)
		}
		holdSecs = append(holdSecs, s)
	}
	u, v := basis(axis)
	geomTol := 2 * eps
	bld := islandBuild{}
	// Linear sweep: construction stations must share point topology and a
	// point correspondence, then the held-out profiles are compared
	// geometrically. This covers tapered and ruled slabs.
	mid, midErr := p.matchSection(secs[0], secs[1], u, v)
	far, farErr := p.matchSection(secs[0], secs[2], u, v)
	if midErr == nil && farErr == nil {
		// The mid section must lie at the midpoint of the two outer
		// construction sections under the same cyclic correspondence.
		linearity := 0.
		for i, q := range secs[0].outer {
			linearity = max(linearity, norm(sub(mid.outer[i], mul(add(q, far.outer[i]), .5))))
		}
		for j, rh := range secs[0].holes {
			for i, q := range rh.points {
				linearity = max(linearity, norm(sub(mid.holes[j].points[i], mul(add(q, far.holes[j].points[i]), .5))))
			}
		}
		if linearity <= eps {
			linear := true
			residual := linearity
			for i, t := range held {
				expected := slabSection{}
				expected.outer = make([]V, len(secs[0].outer))
				f := (t/h - .25) / .5
				for j, q := range secs[0].outer {
					expected.outer[j] = add(q, mul(sub(far.outer[j], q), f))
				}
				for j, rh := range secs[0].holes {
					expected.holes = append(expected.holes, slabLoop{points: make([]V, len(rh.points))})
					for k, q := range rh.points {
						expected.holes[j].points[k] = add(q, mul(sub(far.holes[j].points[k], q), f))
					}
				}
				e, err := sectionGeometryError(expected, holdSecs[i], u, v)
				if err != nil || e > geomTol {
					linear = false
					break
				}
				residual = max(residual, e)
			}
			if linear {
				bld.residual = residual
				bld.complex = len(secs[0].outer)
				for _, q := range secs[0].holes {
					bld.complex += len(q.points)
				}
				extrapolate := func(q, far []V, end bool) []V {
					out := make([]V, len(q))
					for i := range q {
						d := sub(far[i], q[i])
						if end {
							out[i] = add(q[i], mul(d, 1.5))
						} else {
							out[i] = add(q[i], mul(d, -.5))
						}
					}
					return out
				}
				bld.pairs = append(bld.pairs, loopPair{
					start: extrapolate(secs[0].outer, far.outer, false),
					stop:  extrapolate(secs[0].outer, far.outer, true),
				})
				for j, rh := range secs[0].holes {
					bld.pairs = append(bld.pairs, loopPair{
						start: extrapolate(rh.points, far.holes[j].points, false),
						stop:  extrapolate(rh.points, far.holes[j].points, true),
					})
				}
				valid := true
				for _, pair := range bld.pairs {
					if !validLoop(pair.start, flat) || !validLoop(pair.stop, flat) {
						valid = false
						break
					}
				}
				if valid {
					return bld, nil
				}
				bld = islandBuild{}
			}
		}
	}
	// Constant-section fallback: facet tessellation may use different
	// segment counts along a straight wall or bore. Compare geometry, not
	// point counts, and extrude one representative measured section.
	ref := secs[1]
	residual := 0.
	for i, s := range append(append([]slabSection{}, secs[0], secs[2]), holdSecs...) {
		e, err := sectionGeometryError(ref, s, u, v)
		if err != nil {
			return islandBuild{}, fmt.Errorf("constant section %d: %w", i, err)
		}
		if e > geomTol {
			return islandBuild{}, fmt.Errorf("section profile varies by %.6g", e)
		}
		residual = max(residual, e)
	}
	bld.residual = residual
	bld.complex = len(ref.outer)
	for _, q := range ref.holes {
		bld.complex += len(q.points)
	}
	loops := [][]V{atLevel(ref.outer, axis, a)}
	for _, q := range ref.holes {
		loops = append(loops, atLevel(q.points, axis, a))
	}
	for _, q := range loops {
		bld.pairs = append(bld.pairs, loopPair{
			start: q,
			stop:  atLevel(q, axis, b),
		})
	}
	for _, pair := range bld.pairs {
		if !validLoop(pair.start, flat) || !validLoop(pair.stop, flat) {
			return islandBuild{}, fmt.Errorf("degenerate constant profile")
		}
	}
	return bld, nil
}

// buildSlab tries the unchanged single-island path first to preserve all
// previously certified results, then falls back to material-island
// correspondence when the section is not single-component.
func (p *part) buildSlab(axis V, a, b, eps, flat float64) (slabBuild, error) {
	if one, err := p.buildSlabIsland(axis, a, b, eps, flat); err == nil {
		return slabBuild{islands: []islandBuild{one}, complex: one.complex, residual: one.residual}, nil
	}
	return p.buildSlabIslands(axis, a, b, eps, flat)
}

func (p *part) buildSlabIslands(axis V, a, b, eps, flat float64) (slabBuild, error) {
	h := b - a
	stations := []float64{h * .25, h * .5, h * .75}
	held := []float64{h * .125, h * .875}
	var secs [][]sectionIsland
	for _, t := range stations {
		s, err := p.sectionIslands(axis, a+t, eps, flat)
		if err != nil {
			return slabBuild{}, fmt.Errorf("station %g: %w", a+t, err)
		}
		secs = append(secs, s)
	}
	var holdSecs [][]sectionIsland
	for _, t := range held {
		s, err := p.sectionIslands(axis, a+t, eps, flat)
		if err != nil {
			return slabBuild{}, fmt.Errorf("held-out station %g: %w", a+t, err)
		}
		holdSecs = append(holdSecs, s)
	}
	n := len(secs[0])
	if n == 0 {
		return slabBuild{}, fmt.Errorf("empty island section")
	}
	u, v := basis(axis)
	geomTol := 2 * eps
	midMatch, midErr := matchIslandSets(secs[0], secs[1], u, v)
	farMatch, farErr := matchIslandSets(secs[0], secs[2], u, v)
	if midErr == nil && farErr == nil {
		linRef := make([]slabSection, n)
		linFar := make([]slabSection, n)
		linear := true
		residual := 0.
		for i := 0; i < n; i++ {
			ref := asSection(secs[0][i])
			mid, err := p.matchSection(ref, asSection(secs[1][midMatch[i]]), u, v)
			if err != nil {
				linear = false
				break
			}
			far, err := p.matchSection(ref, asSection(secs[2][farMatch[i]]), u, v)
			if err != nil {
				linear = false
				break
			}
			e := midLinearityError(ref, mid, far)
			residual = max(residual, e)
			if e > eps {
				linear = false
				break
			}
			linRef[i], linFar[i] = ref, far
		}
		if linear {
			for hi, hs := range holdSecs {
				if len(hs) != n {
					linear = false
					break
				}
				expected := make([]sectionIsland, n)
				f := (held[hi]/h - .25) / .5
				for i := range n {
					expected[i] = interpolateIsland(linRef[i], linFar[i], f)
				}
				match, err := matchIslandSets(expected, hs, u, v)
				if err != nil {
					linear = false
					break
				}
				for i := range n {
					e, err := sectionGeometryError(asSection(expected[i]), asSection(hs[match[i]]), u, v)
					if err != nil || e > geomTol {
						linear = false
						break
					}
					residual = max(residual, e)
				}
				if !linear {
					break
				}
			}
		}
		if linear {
			bld := slabBuild{residual: residual}
			valid := true
			for i := range n {
				ib := islandBuild{}
				ib.pairs = append(ib.pairs, loopPair{
					start: extrapolateLoops(linRef[i].outer, linFar[i].outer, false),
					stop:  extrapolateLoops(linRef[i].outer, linFar[i].outer, true),
				})
				ib.complex = len(linRef[i].outer)
				for j, rh := range linRef[i].holes {
					fh := linFar[i].holes[j]
					ib.pairs = append(ib.pairs, loopPair{
						start: extrapolateLoops(rh.points, fh.points, false),
						stop:  extrapolateLoops(rh.points, fh.points, true),
					})
					ib.complex += len(rh.points)
				}
				for _, pair := range ib.pairs {
					if !validLoop(pair.start, flat) || !validLoop(pair.stop, flat) {
						valid = false
						break
					}
				}
				if !valid {
					break
				}
				bld.islands = append(bld.islands, ib)
				bld.complex += ib.complex
			}
			if valid {
				return bld, nil
			}
		}
	}
	// Constant-section fallback with island correspondence.
	ref := secs[1]
	if len(ref) != n {
		return slabBuild{}, fmt.Errorf("island count changed across construction stations")
	}
	refSections := make([]slabSection, n)
	for i := range n {
		refSections[i] = asSection(ref[i])
	}
	residual := 0.
	all := [][]sectionIsland{secs[0], secs[2]}
	all = append(all, holdSecs...)
	for _, set := range all {
		match, err := matchIslandSets(ref, set, u, v)
		if err != nil {
			return slabBuild{}, fmt.Errorf("constant islands: %w", err)
		}
		for i := range n {
			e, err := sectionGeometryError(refSections[i], asSection(set[match[i]]), u, v)
			if err != nil {
				return slabBuild{}, fmt.Errorf("constant island %d: %w", i, err)
			}
			if e > geomTol {
				return slabBuild{}, fmt.Errorf("island profile varies by %.6g", e)
			}
			residual = max(residual, e)
		}
	}
	bld := slabBuild{residual: residual}
	for i := range n {
		ib := islandBuild{}
		loops := [][]V{atLevel(ref[i].outer, axis, a)}
		for _, q := range ref[i].holes {
			loops = append(loops, atLevel(q.points, axis, a))
		}
		for _, q := range loops {
			ib.pairs = append(ib.pairs, loopPair{start: q, stop: atLevel(q, axis, b)})
		}
		ib.complex = len(ref[i].outer)
		for _, q := range ref[i].holes {
			ib.complex += len(q.points)
		}
		for _, pair := range ib.pairs {
			if !validLoop(pair.start, flat) || !validLoop(pair.stop, flat) {
				return slabBuild{}, fmt.Errorf("degenerate constant island profile")
			}
		}
		bld.islands = append(bld.islands, ib)
		bld.complex += ib.complex
	}
	return bld, nil
}

func (p *part) localComposition(d ops.Result) (ir.Graph, error) {
	axes := p.localAxes()
	if len(axes) == 0 {
		return ir.Graph{}, fmt.Errorf("no planar support pair bounds the part")
	}
	ulp := 0.
	for _, x := range p.m.Pos {
		v := float32(math.Abs(x))
		ulp = max(ulp, float64(math.Nextafter32(v, 0)-v)*-1)
	}
	eps := max(p.scale*1e-4, 64*ulp)
	flat := max(p.scale*2e-8, 2*ulp)
	var best ir.Graph
	bestCost := math.MaxInt
	var bestErr error
	bestResidual, have := math.Inf(1), false
	for _, ax := range axes {
		b := newBuilder(p, "support-slab")
		var solid ID
		ok := true
		cost := 0
		residual := 0.
		var fail error
		for i := 0; i+1 < len(ax.levels); i++ {
			a, c := ax.levels[i], ax.levels[i+1]
			if c-a < eps*2 {
				ok, fail = false, fmt.Errorf("support levels too close")
				break
			}
			slab, err := p.buildSlab(ax.direction, a, c, eps, flat)
			if err != nil {
				ok, fail = false, err
				break
			}
			cost += slab.complex + 4
			residual = max(residual, slab.residual)
			key := fmt.Sprintf("slab-%d", i)
			pad := max(p.scale*2e-4, (c-a)*1e-4)
			overlap := p.scale * 2e-6
			buildProfiles := func(baseKey string, pair loopPair, loop int, tool bool) ID {
				start, stop := pair.start, pair.stop
				if i > 0 {
					start = shifted(start, mul(ax.direction, -overlap))
				}
				if i+2 < len(ax.levels) {
					stop = shifted(stop, mul(ax.direction, overlap))
				}
				if tool {
					start = shifted(start, mul(ax.direction, -pad))
					stop = shifted(stop, mul(ax.direction, pad))
				}
				loftKey := fmt.Sprintf("%s-loop-%d-loft", baseKey, loop)
				return b.loft(loftKey, []ID{
					b.polygon(loftKey+"-start", start),
					b.polygon(loftKey+"-end", stop),
				}, true, 0)
			}
			var slabSolid ID
			for k, island := range slab.islands {
				baseKey := key
				if k > 0 {
					baseKey = fmt.Sprintf("%s-island-%d", key, k)
				}
				block := buildProfiles(baseKey, island.pairs[0], 0, false)
				for j, pair := range island.pairs[1:] {
					tool := buildProfiles(baseKey, pair, j+1, true)
					block = b.boolean(fmt.Sprintf("%s-hole-%d", baseKey, j), ir.CutOp, block, tool)
				}
				if slabSolid == "" {
					slabSolid = block
				} else {
					slabSolid = b.boolean(fmt.Sprintf("%s-island-join-%d", key, k), ir.UnionOp, slabSolid, block)
				}
			}
			if slabSolid == "" {
				ok, fail = false, fmt.Errorf("empty slab composition")
				break
			}
			if solid == "" {
				solid = slabSolid
			} else {
				solid = b.boolean(key+"-join", ir.UnionOp, solid, slabSolid)
			}
		}
		if !ok {
			if bestErr == nil {
				bestErr = fail
			}
			continue
		}
		if !have || residual < bestResidual-eps*1e-9 || (math.Abs(residual-bestResidual) <= eps*1e-9 && cost < bestCost) {
			have = true
			bestResidual = residual
			bestCost = cost
			best = b.finish(solid, p.scale*1e-5, .05)
			best.Questions = append(best.Questions, p.localDetailReport(d))
		}
	}
	if bestCost == math.MaxInt {
		if bestErr == nil {
			bestErr = fmt.Errorf("no support interval produced a valid profile")
		}
		return ir.Graph{}, bestErr
	}
	return best, nil
}

// localDetailReport records which detected operation families were not
// consumed by the support-slab candidate. It is diagnostic evidence attached
// to the graph, never an acceptance gate.
func (p *part) localDetailReport(d ops.Result) ir.Question {
	q := ir.Question{ID: p.id + "-details", Status: "ambiguous", Summary: fmt.Sprintf(
		"support-slab composition uses measured planar supports and section loops; %d cuts, %d trims, %d fillets and %d reliefs remain independent evidence",
		len(d.Cuts), len(d.Trims), len(d.Fillets), len(d.Reliefs))}
	return q
}

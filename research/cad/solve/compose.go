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
type slabAxis struct {
	direction   V
	levels      []float64
	supportArea float64
}
type loopPair struct {
	start, stop []V
}
type slabBuild struct {
	pairs    []loopPair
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

// sectionLoops classifies the closed source sections at one station. Loop
// depth uses containment, so nested islands are not silently treated as holes.
func (p *part) sectionLoops(n V, h, eps, flat float64) (slabSection, error) {
	u, v := basis(n)
	collect := func(hh float64) []slabLoop {
		raw := section(p.m, n, hh)
		if raw == nil {
			return nil
		}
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
		return loops
	}
	loops := collect(h)
	if len(loops) == 0 {
		// A station can land exactly on a horizontal tessellation ring or
		// seam. The exact slice then contains only degenerate rings even
		// though the solid is healthy. Retry just off the seam.
		for _, f := range []float64{1e-6, -1e-6, 1e-5, -1e-5, 1e-4, -1e-4} {
			if q := collect(h + f*p.scale); len(q) > 0 {
				loops = q
				break
			}
		}
	}
	if len(loops) == 0 {
		return slabSection{}, fmt.Errorf("empty section")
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
	var out slabSection
	outers := 0
	for i, q := range loops {
		depth := 0
		for j := 0; j < i; j++ {
			if polygonContains2D(q.points[0], loops[j].points, u, v) {
				depth++
			}
		}
		if depth%2 == 0 {
			outers++
			out.outer = q.points
		} else {
			out.holes = append(out.holes, q)
		}
	}
	if outers != 1 {
		return slabSection{}, fmt.Errorf("section has %d material components", outers)
	}
	return out, nil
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
func (p *part) buildSlab(axis V, a, b, eps, flat float64) (slabBuild, error) {
	h := b - a
	stations := []float64{h * .25, h * .5, h * .75}
	held := []float64{h * .125, h * .875}
	var secs []slabSection
	for _, t := range stations {
		s, err := p.sectionLoops(axis, a+t, eps, flat)
		if err != nil {
			return slabBuild{}, fmt.Errorf("station %g: %w", a+t, err)
		}
		secs = append(secs, s)
	}
	var holdSecs []slabSection
	for _, t := range held {
		s, err := p.sectionLoops(axis, a+t, eps, flat)
		if err != nil {
			return slabBuild{}, fmt.Errorf("held-out station %g: %w", a+t, err)
		}
		holdSecs = append(holdSecs, s)
	}
	u, v := basis(axis)
	geomTol := 2 * eps
	bld := slabBuild{}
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
				bld = slabBuild{}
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
			return slabBuild{}, fmt.Errorf("constant section %d: %w", i, err)
		}
		if e > geomTol {
			return slabBuild{}, fmt.Errorf("section profile varies by %.6g", e)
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
			return slabBuild{}, fmt.Errorf("degenerate constant profile")
		}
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
			buildProfiles := func(pair loopPair, loop int, tool bool) ID {
				start, stop := pair.start, pair.stop
				if tool {
					start = shifted(start, mul(ax.direction, -pad))
					stop = shifted(stop, mul(ax.direction, pad))
				}
				baseKey := fmt.Sprintf("%s-loop-%d", key, loop)
				loftKey := baseKey + "-loft"
				return b.loft(loftKey, []ID{
					b.polygon(loftKey+"-start", start),
					b.polygon(loftKey+"-end", stop),
				}, true, 0)
			}
			block := buildProfiles(slab.pairs[0], 0, false)
			for j, pair := range slab.pairs[1:] {
				tool := buildProfiles(pair, j+1, true)
				block = b.boolean(fmt.Sprintf("%s-hole-%d", key, j), ir.CutOp, block, tool)
			}
			if solid == "" {
				solid = block
			} else {
				solid = b.boolean(key+"-join", ir.UnionOp, solid, block)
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

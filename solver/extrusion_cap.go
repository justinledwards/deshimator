package solver

import (
	"fmt"
	"math"
	"sort"
)

// The cap triangulator is a deterministic ear-clipping implementation for a
// simple outer loop with any number of disjoint simple hole loops. It links
// holes to the outer ring with visibility bridges (the same keyhole technique
// used by earcut), then clips ears from the resulting weakly-simple ring.
// Only original loop vertices are ever referenced: no Steiner points and no
// edge splits are introduced, so cap, wall and opposite-cap vertices stay
// shared without T-junctions.

type ecNode struct {
	i          int
	x, y       float64
	prev, next *ecNode
	steiner    bool
}

func ecArea(p, q, r *ecNode) float64 {
	return (q.y-p.y)*(r.x-q.x) - (q.x-p.x)*(r.y-q.y)
}
func ecEquals(a, b *ecNode) bool { return a.x == b.x && a.y == b.y }

func ecInsert(i int, x, y float64, last *ecNode) *ecNode {
	n := &ecNode{i: i, x: x, y: y}
	if last == nil {
		n.prev, n.next = n, n
		return n
	}
	n.next = last.next
	n.prev = last
	last.next.prev = n
	last.next = n
	return n
}

func ecRemove(p *ecNode) {
	p.prev.next = p.next
	p.next.prev = p.prev
}

func ecBuildRing(loop [][2]float64, base int, ccw bool) *ecNode {
	area := polygonArea2(loop)
	var last *ecNode
	if (area > 0) == ccw {
		for i, p := range loop {
			last = ecInsert(base+i, p[0], p[1], last)
		}
	} else {
		for i := len(loop) - 1; i >= 0; i-- {
			p := loop[i]
			last = ecInsert(base+i, p[0], p[1], last)
		}
	}
	if last != nil && ecEquals(last, last.next) {
		ecRemove(last)
		last = last.next
	}
	return last
}

func ecFilterPoints(start, end *ecNode) *ecNode {
	if start == nil {
		return start
	}
	if end == nil {
		end = start
	}
	p := start
	for {
		again := false
		if !p.steiner && ecEquals(p, p.next) {
			ecRemove(p)
			p = p.prev
			end = p
			if p == p.next {
				break
			}
			again = true
		} else {
			p = p.next
		}
		if !again && p == end {
			break
		}
	}
	return end
}

func ecGetLeftmost(start *ecNode) *ecNode {
	p, leftmost := start, start
	for {
		if p.x < leftmost.x || (p.x == leftmost.x && p.y < leftmost.y) {
			leftmost = p
		}
		p = p.next
		if p == start {
			break
		}
	}
	return leftmost
}

func ecPointInTriangle(ax, ay, bx, by, cx, cy, px, py float64) bool {
	return (cx-px)*(ay-py) >= (ax-px)*(cy-py) &&
		(ax-px)*(by-py) >= (bx-px)*(ay-py) &&
		(bx-px)*(cy-py) >= (cx-px)*(by-py)
}

func ecLocallyInside(a, b *ecNode) bool {
	if ecArea(a.prev, a, a.next) < 0 {
		return ecArea(a, b, a.next) >= 0 && ecArea(a, a.prev, b) >= 0
	}
	return ecArea(a, b, a.prev) < 0 || ecArea(a, a.next, b) < 0
}

func ecSectorContainsSector(m, p *ecNode) bool {
	return ecArea(m.prev, m, p.prev) < 0 && ecArea(p.next, m, m.next) < 0
}

func ecSplitPolygon(a, b *ecNode) *ecNode {
	a2 := &ecNode{i: a.i, x: a.x, y: a.y}
	b2 := &ecNode{i: b.i, x: b.x, y: b.y}
	an, bp := a.next, b.prev
	a.next = b
	b.prev = a
	a2.next = an
	an.prev = a2
	b2.next = a2
	a2.prev = b2
	bp.next = b2
	b2.prev = bp
	return b2
}

func ecFindHoleBridge(hole, outerNode *ecNode) *ecNode {
	p := outerNode
	hx, hy := hole.x, hole.y
	qx := math.Inf(-1)
	var m *ecNode
	for {
		if hy <= p.y && hy >= p.next.y && p.next.y != p.y {
			x := p.x + (hy-p.y)*(p.next.x-p.x)/(p.next.y-p.y)
			if x <= hx && x > qx {
				qx = x
				if p.x < p.next.x {
					m = p
				} else {
					m = p.next
				}
				if x == hx {
					return m
				}
			}
		}
		p = p.next
		if p == outerNode {
			break
		}
	}
	if m == nil {
		return nil
	}
	stop := m
	mx, my := m.x, m.y
	tanMin := math.Inf(1)
	p = m
	for {
		ax, cx := hx, qx
		if hy >= my {
			ax, cx = qx, hx
		}
		if hx >= p.x && p.x >= mx && hx != p.x &&
			ecPointInTriangle(ax, hy, mx, my, cx, hy, p.x, p.y) {
			tan := math.Abs(hy-p.y) / (hx - p.x)
			if ecLocallyInside(p, hole) && (tan < tanMin || (tan == tanMin && (p.x > m.x || (p.x == m.x && ecSectorContainsSector(m, p))))) {
				m = p
				tanMin = tan
			}
		}
		p = p.next
		if p == stop {
			break
		}
	}
	return m
}

func ecEliminateHole(hole, outerNode *ecNode) *ecNode {
	bridge := ecFindHoleBridge(hole, outerNode)
	if bridge == nil {
		return outerNode
	}
	bridgeReverse := ecSplitPolygon(bridge, hole)
	ecFilterPoints(bridgeReverse, bridgeReverse.next)
	return ecFilterPoints(bridge, bridge.next)
}

type ecHole struct {
	loop [][2]float64
	base int
	node *ecNode
}

func ecIsEar(ear *ecNode) bool {
	a, b, c := ear.prev, ear, ear.next
	if ecArea(a, b, c) >= 0 {
		return false
	}
	ax, ay, bx, by, cx, cy := a.x, a.y, b.x, b.y, c.x, c.y
	x0, y0 := math.Min(ax, math.Min(bx, cx)), math.Min(ay, math.Min(by, cy))
	x1, y1 := math.Max(ax, math.Max(bx, cx)), math.Max(ay, math.Max(by, cy))
	p := ear.next.next
	for p != ear.prev {
		if p.x >= x0 && p.x <= x1 && p.y >= y0 && p.y <= y1 &&
			ecPointInTriangle(ax, ay, bx, by, cx, cy, p.x, p.y) {
			// A second occurrence of a bridge endpoint has identical
			// coordinates to one of the triangle vertices and is harmless.
			// Every other vertex inside or on the candidate ear (including
			// collinear boundary vertices of other loops) blocks the clip so
			// no triangle edge can swallow a profile vertex or create a
			// T-junction.
			if !ecEquals(p, a) && !ecEquals(p, b) && !ecEquals(p, c) {
				return false
			}
		}
		p = p.next
	}
	return true
}

func ecSegmentsIntersect(p1x, p1y, q1x, q1y, p2x, p2y, q2x, q2y float64) bool {
	o1 := ecOrient(p1x, p1y, q1x, q1y, p2x, p2y)
	o2 := ecOrient(p1x, p1y, q1x, q1y, q2x, q2y)
	o3 := ecOrient(p2x, p2y, q2x, q2y, p1x, p1y)
	o4 := ecOrient(p2x, p2y, q2x, q2y, q1x, q1y)
	if o1*o2 < 0 && o3*o4 < 0 {
		return true
	}
	if o1 == 0 && ecOnSegment(p1x, p1y, q1x, q1y, p2x, p2y) {
		return true
	}
	if o2 == 0 && ecOnSegment(p1x, p1y, q1x, q1y, q2x, q2y) {
		return true
	}
	if o3 == 0 && ecOnSegment(p2x, p2y, q2x, q2y, p1x, p1y) {
		return true
	}
	if o4 == 0 && ecOnSegment(p2x, p2y, q2x, q2y, q1x, q1y) {
		return true
	}
	return false
}
func ecOrient(ax, ay, bx, by, cx, cy float64) int {
	v := (bx-ax)*(cy-ay) - (by-ay)*(cx-ax)
	if v > 0 {
		return 1
	}
	if v < 0 {
		return -1
	}
	return 0
}
func ecOnSegment(ax, ay, bx, by, px, py float64) bool {
	return math.Min(ax, bx) <= px && px <= math.Max(ax, bx) && math.Min(ay, by) <= py && py <= math.Max(ay, by)
}

func ecCureLocalIntersections(start *ecNode, tris *[][3]int) *ecNode {
	p := start
	for {
		a := p.prev
		b := p.next.next
		if !ecEquals(a, b) && ecSegmentsIntersect(a.x, a.y, p.x, p.y, p.next.x, p.next.y, b.x, b.y) &&
			ecLocallyInside(a, b) && ecLocallyInside(b, a) {
			*tris = append(*tris, [3]int{a.i, p.i, b.i})
			ecRemove(p)
			ecRemove(p.next)
			p = b
			start = b
		}
		p = p.next
		if p == start {
			break
		}
	}
	return ecFilterPoints(p, nil)
}

func ecEarClipLinked(ear *ecNode, tris *[][3]int, pass int) error {
	if ear == nil {
		return nil
	}
	stop := ear
	for ear.prev != ear.next {
		prev, next := ear.prev, ear.next
		if ecIsEar(ear) {
			*tris = append(*tris, [3]int{prev.i, ear.i, next.i})
			ecRemove(ear)
			ear = next.next
			stop = next.next
			continue
		}
		ear = next
		if ear == stop {
			if pass == 0 {
				if e := ecEarClipLinked(ecFilterPoints(ear, nil), tris, 1); e != nil {
					return e
				}
			} else if pass == 1 {
				ear = ecCureLocalIntersections(ecFilterPoints(ear, nil), tris)
				if e := ecEarClipLinked(ear, tris, 2); e != nil {
					return e
				}
			} else {
				return fmt.Errorf("cap triangulation stalled")
			}
			break
		}
	}
	return nil
}

func loopSimple2(p [][2]float64) bool {
	n := len(p)
	if n < 3 {
		return false
	}
	if math.Abs(polygonArea2(p)) <= 1e-30 {
		return false
	}
	seen := make(map[[2]float64]bool, n)
	for _, q := range p {
		if seen[q] {
			return false
		}
		seen[q] = true
	}
	for i := 0; i < n; i++ {
		a, b := p[i], p[(i+1)%n]
		for j := i + 1; j < n; j++ {
			if j == i || j == (i+1)%n || i == (j+1)%n {
				continue
			}
			c, d := p[j], p[(j+1)%n]
			if ecSegmentsIntersect(a[0], a[1], b[0], b[1], c[0], c[1], d[0], d[1]) {
				return false
			}
		}
	}
	return true
}

func pointsOnSegment2(a, b, q [2]float64) bool {
	cr := cross2(a, b, q)
	if math.Abs(cr) > 1e-12*max(1, dist2(a, b)) {
		return false
	}
	return q[0] >= math.Min(a[0], b[0])-1e-12 && q[0] <= math.Max(a[0], b[0])+1e-12 &&
		q[1] >= math.Min(a[1], b[1])-1e-12 && q[1] <= math.Max(a[1], b[1])+1e-12
}

func loopPointInside2(p [][2]float64, q [2]float64) (inside bool, boundary bool) {
	for i, a := range p {
		b := p[(i+1)%len(p)]
		if pointsOnSegment2(a, b, q) {
			return false, true
		}
		if (a[1] > q[1]) != (b[1] > q[1]) && q[0] < (b[0]-a[0])*(q[1]-a[1])/(b[1]-a[1])+a[0] {
			inside = !inside
		}
	}
	return inside, false
}

func loopsIntersect2(a, b [][2]float64) bool {
	for i := range a {
		ai, ai1 := a[i], a[(i+1)%len(a)]
		for j := range b {
			bj, bj1 := b[j], b[(j+1)%len(b)]
			if ecSegmentsIntersect(ai[0], ai[1], ai1[0], ai1[1], bj[0], bj[1], bj1[0], bj1[1]) {
				return true
			}
		}
	}
	return false
}

func validateCapLoops(outer [][2]float64, holes [][][2]float64) error {
	if !loopSimple2(outer) {
		return fmt.Errorf("invalid extrusion cap outer profile")
	}
	for i, h := range holes {
		if !loopSimple2(h) {
			return fmt.Errorf("invalid extrusion cap hole %d", i)
		}
		inside, boundary := loopPointInside2(outer, h[0])
		if !inside || boundary || loopsIntersect2(outer, h) {
			return fmt.Errorf("extrusion cap hole outside outer profile")
		}
		for j := 0; j < i; j++ {
			other := holes[j]
			if loopsIntersect2(h, other) {
				return fmt.Errorf("extrusion cap holes intersect")
			}
			bi, _ := loopPointInside2(other, h[0])
			bj, _ := loopPointInside2(h, other[0])
			if bi || bj {
				return fmt.Errorf("extrusion cap holes overlap")
			}
		}
	}
	return nil
}

// triangulateCap2 returns CCW (positive signed area) triangles covering the
// outer loop minus holes. Vertex ids are offsets into the concatenated loop
// order (outer first, then holes in the supplied order).
func triangulateCap2(outer [][2]float64, holes [][][2]float64) ([][3]int, error) {
	if err := validateCapLoops(outer, holes); err != nil {
		return nil, err
	}
	outerNode := ecBuildRing(outer, 0, true)
	if outerNode == nil || outerNode.next == outerNode.prev {
		return nil, fmt.Errorf("degenerate extrusion cap outer profile")
	}
	hs := make([]ecHole, len(holes))
	base := len(outer)
	for i, h := range holes {
		hs[i] = ecHole{loop: h, base: base, node: ecBuildRing(h, base, false)}
		base += len(h)
	}
	sort.SliceStable(hs, func(i, j int) bool {
		li, lj := ecGetLeftmost(hs[i].node), ecGetLeftmost(hs[j].node)
		if li.x != lj.x {
			return li.x < lj.x
		}
		return li.y < lj.y
	})
	for _, h := range hs {
		outerNode = ecEliminateHole(ecGetLeftmost(h.node), outerNode)
	}
	var tris [][3]int
	if err := ecEarClipLinked(outerNode, &tris, 0); err != nil {
		return nil, err
	}
	// Independent coverage check: total area must equal outer minus holes and
	// no triangle may be degenerate or reference an out-of-range vertex.
	all := make([][2]float64, 0, len(outer)+func() int {
		n := 0
		for _, h := range holes {
			n += len(h)
		}
		return n
	}())
	all = append(all, outer...)
	for _, h := range holes {
		all = append(all, h...)
	}
	want := math.Abs(polygonArea2(outer))
	for _, h := range holes {
		want -= math.Abs(polygonArea2(h))
	}
	got := 0.
	edgeCount := map[[2]int]int{}
	for _, t := range tris {
		for _, k := range t {
			if k < 0 || k >= len(all) {
				return nil, fmt.Errorf("cap triangulation produced invalid vertex")
			}
		}
		a := cross2(all[t[0]], all[t[1]], all[t[2]])
		if a <= 1e-18 {
			return nil, fmt.Errorf("cap triangulation produced degenerate triangle")
		}
		got += a * .5
		centroid := [2]float64{
			(all[t[0]][0] + all[t[1]][0] + all[t[2]][0]) / 3,
			(all[t[0]][1] + all[t[1]][1] + all[t[2]][1]) / 3,
		}
		if in, b := loopPointInside2(outer, centroid); !in || b {
			return nil, fmt.Errorf("cap triangulation leaves outer profile")
		}
		for _, h := range holes {
			if in, b := loopPointInside2(h, centroid); in || b {
				return nil, fmt.Errorf("cap triangulation enters hole profile")
			}
		}
		for k := 0; k < 3; k++ {
			u, v := t[k], t[(k+1)%3]
			if u > v {
				u, v = v, u
			}
			edgeCount[[2]int{u, v}]++
		}
	}
	if math.Abs(got-want) > max(1e-9, math.Abs(want)*1e-8) {
		return nil, fmt.Errorf("cap triangulation area mismatch %.12g != %.12g", got, want)
	}
	// Every original boundary edge (outer and holes) must be present exactly
	// once in the cap; every internal triangulation edge must be shared by
	// exactly two triangles. This rejects dropped boundary vertices and
	// T-junctions rather than silently emitting non-manifold caps.
	boundary := map[[2]int]bool{}
	base = 0
	for _, loop := range append([][][2]float64{outer}, holes...) {
		n := len(loop)
		for i := 0; i < n; i++ {
			u, v := base+i, base+(i+1)%n
			if u > v {
				u, v = v, u
			}
			boundary[[2]int{u, v}] = true
		}
		base += n
	}
	for e, n := range edgeCount {
		if boundary[e] {
			if n != 1 {
				return nil, fmt.Errorf("cap triangulation boundary edge used %d times", n)
			}
		} else if n != 2 {
			return nil, fmt.Errorf("cap triangulation internal edge used %d times", n)
		}
	}
	for e := range boundary {
		if edgeCount[e] != 1 {
			return nil, fmt.Errorf("cap triangulation missing profile boundary edge")
		}
	}
	return tris, nil
}

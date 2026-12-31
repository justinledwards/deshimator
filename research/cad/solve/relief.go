package solve

import (
	"fmt"
	"math"
	"slices"

	ops "deshimator/research/cad/operations"
	ir "deshimator/research/cadir"
)

// Approximate a measured outline with lines and arcs. An arc must follow
// monotone angle and predict the intermediate samples and chord midpoints.
// Sparse or inflected spans split at the worst line residual.
func outline(p *path, q []V, n V, tol float64) {
	a, c := q[0], q[len(q)-1]
	d := sub(c, a)
	best, k := 0., 0
	for i, x := range q[1 : len(q)-1] {
		t := min(1, max(0, dot(sub(x, a), d)/max(1e-30, dot(d, d))))
		if err := norm(sub(x, add(a, mul(d, t)))); err > best {
			best, k = err, i+1
		}
	}
	if best <= tol || k == 0 {
		p.line(c)
		return
	}
	if len(q) >= 5 {
		mid := q[len(q)/2]
		u := unit(d)
		v := cross(n, u)
		x, y := dot(sub(mid, a), u), dot(sub(mid, a), v)
		if math.Abs(y) > tol {
			offset := (x*x + y*y - x*norm(d)) / (2 * y)
			o := add(add(a, mul(d, .5)), mul(v, offset))
			r := norm(sub(a, o))
			good := true
			for i, z := range q[1:] {
				prev := q[i]
				if math.Abs(norm(sub(z, o))-r) > tol || math.Abs(norm(sub(mul(add(z, prev), .5), o))-r) > tol || dot(cross(sub(prev, o), sub(z, o)), n)*y >= 0 {
					good = false
					break
				}
			}
			// Tiny nearly tangent arcs can produce sub-resolution slivers
			// during export. Prefer the bounded line approximation there.
			if good && r > 48*tol {
				p.segment(ir.ArcCurve, 0, mid, c)
				return
			}
		}
	}
	outline(p, q[:k+1], n, tol)
	outline(p, q[k:], n, tol)
}
func (p *path) loop(q []V, n V, tol float64, hole int) bool {
	// Start from a stable extremum, with opposite orientation for holes.
	if len(q) < 3 || len(q) > 2048 {
		return false
	}
	area := 0.
	for i, a := range q {
		area += dot(n, cross(sub(a, q[0]), sub(q[(i+1)%len(q)], q[0])))
	}
	if math.Abs(area) < tol*tol {
		return false
	}
	if (area < 0) != (hole > 0) {
		slices.Reverse(q)
	}
	first := 0
	for i, a := range q {
		if slices.Compare(a[:], q[first][:]) < 0 {
			first = i
		}
	}
	q = append(slices.Clone(q[first:]), q[:first]...)
	k := 1
	for i, x := range q {
		if norm(sub(x, q[0])) > norm(sub(q[k], q[0])) {
			k = i
		}
	}
	var contour path
	contour.start(q[0])
	outline(&contour, q[:k+1], n, tol)
	outline(&contour, append(q[k:], q[0]), n, tol)
	// Scope curve and handle identifiers to the loop within this sketch.
	prefix := ID(fmt.Sprintf("loop-%d-", hole))
	loop := contour.s.Outer
	loop.ID = prefix + "outline"
	for _, h := range contour.s.Handles {
		h.ID = prefix + h.ID
		p.s.Handles = append(p.s.Handles, h)
	}
	for i, c := range loop.Curves {
		loop.Curves[i].ID = prefix + c.ID
		for j, h := range c.Handles {
			c.Handles[j] = prefix + h
		}
	}
	if hole == 0 {
		p.s.Outer = loop
	} else {
		p.s.Holes = append(p.s.Holes, loop)
	}
	return true
}
func (b *builder) relief(body ID, rs []ops.Relief, hosts []int) ID {
	var tools []ID
	for i, f := range rs {
		if f.SignedDepth >= 0 || !slices.Contains(hosts, f.HostPlane) || len(f.Loops) == 0 {
			continue
		}
		n := unit(V(f.Normal))
		depth := -f.SignedDepth
		clearance := min(.5*depth, b.scale*.0005)
		tol := min(depth*.05, b.scale*.000045)
		var shape path
		ok := true
		for j, l := range f.Loops {
			if !shape.loop(shifted(points(l), mul(n, clearance)), n, tol, j) {
				ok = false
				break
			}
		}
		if !ok {
			continue
		}
		key := fmt.Sprintf("relief-%d", i)
		tools = append(tools, b.extrude(key, b.sketch(key+"-outline", &shape), mul(n, -(depth+clearance))))
	}
	if len(tools) == 0 {
		return body
	}
	return b.boolean("engrave", ir.CutOp, body, tools...)
}

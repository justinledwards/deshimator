package solve

import (
	"deshimator/research/cad/connectivity"
	ir "deshimator/research/cadir"
	"fmt"
	"math"
	"slices"
	"sort"
)

type sectionEdge = connectivity.Edge

// section cuts the original indexed mesh by an interior plane. Crossings
// connect by original edge identity, including oblique and asymmetric parts.
func section(m *mesh, n V, h float64) [][]V {
	points := map[sectionEdge]V{}
	next := map[sectionEdge]sectionEdge{}
	for i := range m.Triangles {
		tri := m.Idx[3*i : 3*i+3]
		var e [2]sectionEdge
		count := 0
		for k, a := range tri {
			b := tri[(k+1)%3]
			v, w := point(m, a), point(m, b)
			x, y := dot(v, n)-h, dot(w, n)-h
			if (x > 0) == (y > 0) {
				continue
			}
			j := connectivity.Pair(a, b)
			points[j] = add(v, mul(sub(w, v), x/(x-y)))
			if x > 0 {
				e[0] = j
			} else {
				e[1] = j
			}
			count++
		}
		if count == 2 {
			if _, dup := next[e[0]]; dup {
				return nil
			}
			next[e[0]] = e[1]
		}
	}
	var paths [][]V
	for len(next) > 0 {
		var start sectionEdge
		found := false
		for k := range next {
			v, w := points[k], points[start]
			if !found || slices.Compare(v[:], w[:]) < 0 {
				start = k
				found = true
			}
		}
		var path []V
		for k := start; ; {
			v, ok := next[k]
			if !ok {
				return nil
			}
			path = append(path, points[k])
			delete(next, k)
			if v == start {
				break
			}
			k = v
		}
		if len(path) < 3 {
			return nil
		}
		paths = append(paths, path)
	}
	return paths
}
func corners(points []V, eps float64) []V {
	var q []V
	for i, b := range points {
		a, c := points[(i+len(points)-1)%len(points)], points[(i+1)%len(points)]
		if norm(cross(unit(sub(c, a)), sub(b, a))) > eps {
			q = append(q, b)
		}
	}
	return q
}

// Follow a section through the next one without imposing a rotation or
// reflection. Only constant topology and corresponding corners can loft.
func align(a, b []V) []V {
	if len(a) != len(b) || len(a) < 3 {
		return nil
	}
	best, k := math.Inf(1), 0
	for i := range b {
		score := 0.
		for j, q := range a {
			d := sub(q, b[(i+j)%len(a)])
			score += dot(d, d)
		}
		if score < best {
			best = score
			k = i
		}
	}
	return append(slices.Clone(b[k:]), b[:k]...)
}
func (p *part) prismatic() (ir.Graph, bool) {
	if p.m.Triangles > 50000 {
		return ir.Graph{}, false
	}
	var dirs []V
	for _, region := range p.report.Regions {
		if region.Model == nil || region.Surface != "plane" {
			continue
		}
		n := unit(V(region.Model.Axis))
		duplicate := false
		for _, x := range dirs {
			if math.Abs(dot(n, x)) > .99999999 {
				duplicate = true
				break
			}
		}
		if !duplicate {
			dirs = append(dirs, n)
		}
		if len(dirs) >= 20 {
			break
		}
	}
	best := math.MaxInt
	var result ir.Graph
	// Parallel stations far from the origin inherit the quantization of
	// the stored coordinates. This bounds fit uncertainty only. Vertex
	// identities and the validation reference are never moved or welded.
	ulp := 0.
	for _, x := range p.m.Pos {
		v := float32(math.Abs(x))
		ulp = max(ulp, float64(math.Nextafter32(v, 0)-v)*-1)
	}
	for _, n := range dirs {
		eps := max(p.scale*2e-6, 8*ulp)
		flat := max(eps*.06, 2*ulp)
		z := make([]float64, len(p.m.Pos)/3)
		for j := range z {
			z[j] = dot(point(p.m, j), n)
		}
		sort.Float64s(z)
		var levels []float64
		for i := 0; i < len(z); {
			j := i + 1
			for j < len(z) && z[j]-z[i] < eps {
				j++
			}
			levels = append(levels, (z[j-1]+z[i])*.5)
			i = j
			if len(levels) > 8 {
				break
			}
		}
		if len(levels) < 2 || len(levels) > 8 {
			continue
		}
		b := newBuilder(p, "section-sweep")
		var solid ID
		cost := 0
		ok := true
		for j, l := range levels[:len(levels)-1] {
			h := levels[j+1] - l
			if h < eps*2 {
				ok = false
				break
			}
			a := section(p.m, n, l+.25*h)
			z := section(p.m, n, l+.75*h)
			mid := section(p.m, n, l+.5*h)
			if len(a) != 1 || len(z) != 1 || len(mid) != 1 {
				ok = false
				break
			}
			x := corners(a[0], flat)
			y := align(x, corners(z[0], flat))
			witness := align(x, corners(mid[0], flat))
			if len(x) < 3 || len(x) > 192 || y == nil || witness == nil {
				ok = false
				break
			}
			var start, end []V
			var delta float64
			for k, u := range x {
				if norm(sub(mul(add(u, y[k]), .5), witness[k])) > eps {
					ok = false
					break
				}
				step := mul(sub(y[k], u), 2)
				delta = max(delta, norm(sub(step, mul(n, h))))
				start = append(start, sub(u, mul(step, .25)))
				end = append(end, add(y[k], mul(step, .25)))
			}
			if !ok {
				break
			}
			key := fmt.Sprintf("slab-%d", j)
			profile := b.polygon(key+"-profile", start)
			cost += len(x) + 4
			var block ID
			if delta <= eps {
				block = b.extrude(key, profile, mul(n, h))
			} else {
				cost += len(x)
				block = b.loft(key, []ID{profile, b.polygon(key+"-end", end)}, true, 0)
			}
			if j == 0 {
				solid = block
			} else {
				solid = b.boolean(key+"-join", ir.UnionOp, solid, block)
			}
		}
		if ok && cost < best {
			best = cost
			result = b.finish(solid, p.scale*1e-5, .05)
		}
	}
	return result, best < math.MaxInt
}

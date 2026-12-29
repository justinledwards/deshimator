package solver

import (
	"fmt"
	"math"
	"sort"
)

// MeasuredBoundary stores spline guides and their outward surface conormals.
// They trim the extrapolated implicit field, not the physical bounding box.
// Quantized control points keep the extra recipe compact and replayable.
type MeasuredBoundary struct {
	Curves      []Curve
	Scale       float64
	NormalScale float64
}

// measureBoundary follows directed single-face edges. It refuses branched or
// inconsistent boundaries rather than fabricating a loop over a scan defect.
func measureBoundary(s Scan, tolerance, quantization float64) (*MeasuredBoundary, error) {
	type rec struct {
		count, from, to int
		outward         Vec
	}
	edges := map[edgeKey]rec{}
	p := func(i int) Vec { return Vec(s.Position[3*i : 3*i+3]) }
	for i := 0; i < len(s.Index); i += 3 {
		f := s.Index[i : i+3]
		n := unit(cross(sub(p(f[1]), p(f[0])), sub(p(f[2]), p(f[0]))))
		for j, a := range f {
			b := f[(j+1)%3]
			k := edge(a, b)
			v := edges[k]
			v.count++
			if v.count == 1 {
				v.from, v.to = a, b
				v.outward = unit(cross(sub(p(b), p(a)), n))
			}
			edges[k] = v
		}
	}
	next, prev := map[int]rec{}, map[int]rec{}
	var starts []int
	for _, e := range edges {
		if e.count != 1 {
			continue
		}
		if _, ok := next[e.from]; ok {
			return nil, fmt.Errorf("branched boundary")
		}
		if _, ok := prev[e.to]; ok {
			return nil, fmt.Errorf("branched boundary")
		}
		if norm(e.outward) < .5 {
			return nil, fmt.Errorf("invalid boundary conormal")
		}
		next[e.from] = e
		prev[e.to] = e
		starts = append(starts, e.from)
	}
	if len(starts) == 0 {
		return nil, fmt.Errorf("no open boundary")
	}
	sort.Ints(starts)
	used := map[int]bool{}
	var guides []Curve
	// Split long paths and sharp turns. Fit each section separately, retaining
	// shared positions and conormals at its endpoints.
	var fitChunk func([]sectionPoint) error
	fitChunk = func(path []sectionPoint) error {
		if len(path) < 2 {
			return nil
		}
		dense := densifySection(path, .20)
		length := 0.
		for i := 1; i < len(path); i++ {
			length += norm(sub(path[i].p, path[i-1].p))
		}
		if length < 1e-7 {
			return nil
		}
		c, ok := fitSection(dense, 3, 0, tolerance)
		if !ok {
			a, b := path[0], path[len(path)-1]
			c = Curve{Axis: 3, Length: length, Controls: make([]Vec, 4), Normals: make([]Vec, 4)}
			for j := 0; j < 4; j++ {
				f := float64(j) / 3
				c.Controls[j] = add(a.p, mul(sub(b.p, a.p), f))
				c.Normals[j] = add(a.n, mul(sub(b.n, a.n), f))
			}
		}
		// Don't accept the ordinary fitter's held-out P95 alone at a trim;
		// every boundary point must be represented within the error budget.
		t := 0.
		worst := 0.
		for i, v := range path {
			if i > 0 {
				t += norm(sub(v.p, path[i-1].p))
			}
			worst = max(worst, norm(sub(v.p, spline(c.Controls, t/length))))
		}
		if worst > tolerance && len(path) > 2 {
			mid := len(path) / 2
			if err := fitChunk(path[:mid+1]); err != nil {
				return err
			}
			return fitChunk(path[mid:])
		}
		c.Normals[0] = path[0].n
		c.Normals[len(c.Normals)-1] = path[len(path)-1].n
		guides = append(guides, c)
		if len(guides) > 256 {
			return fmt.Errorf("boundary guide budget exceeded")
		}
		return nil
	}
	for _, start := range starts {
		if used[start] {
			continue
		}
		var path []sectionPoint
		cur := start
		for {
			if used[cur] {
				if cur != start {
					return nil, fmt.Errorf("boundary does not close")
				}
				break
			}
			e, ok := next[cur]
			b, bok := prev[cur]
			if !ok || !bok {
				return nil, fmt.Errorf("inconsistent boundary winding")
			}
			used[cur] = true
			n := unit(add(b.outward, e.outward))
			if norm(n) < .5 {
				n = e.outward
			}
			path = append(path, sectionPoint{p(cur), n})
			cur = e.to
		}
		path = append(path, path[0])
		first := 0
		length := 0.
		for i := 1; i < len(path); i++ {
			length += norm(sub(path[i].p, path[i-1].p))
			if length >= 8 || i == len(path)-1 || (i+1 < len(path) && dot(unit(sub(path[i].p, path[i-1].p)), unit(sub(path[i+1].p, path[i].p))) < .55) {
				if err := fitChunk(path[first : i+1]); err != nil {
					return nil, err
				}
				first = i
				length = 0
			}
		}
	}
	r := QuantizeRecipe(Recipe{Curves: guides}, quantization, quantization*4)
	controls := 0
	for _, c := range r.Curves {
		controls += len(c.Controls)
	}
	if controls > 1200 {
		return nil, fmt.Errorf("boundary control budget exceeded")
	}
	return &MeasuredBoundary{r.Curves, r.Scale, r.NormalScale}, nil
}

// trimMeasuredBoundary intersects the reconstructed triangles with a local
// signed domain inferred from the boundary guides. Shared crossing edges get
// one shared vertex. No axis-aligned coordinate clamping or source faces.
func trimMeasuredBoundary(m Mesh, b *MeasuredBoundary, support float64) Mesh {
	if b == nil || len(b.Curves) == 0 || m.Triangles == 0 {
		return m
	}
	if support == 0 {
		support = 2.8
	}
	radius := 1.4 * support
	type segment struct{ a, b sample }
	var segments []segment
	for _, c := range b.Curves {
		v := samples(Recipe{Curves: []Curve{c}, Scale: b.Scale, NormalScale: b.NormalScale}, .18)
		for i := 1; i < len(v); i++ {
			segments = append(segments, segment{v[i-1], v[i]})
		}
	}
	if len(segments) == 0 {
		return m
	}
	// A segment only influences vertices within radius. A compact spatial
	// index avoids scanning the entire guide network for every mesh vertex.
	cell := func(p Vec) [3]int {
		return [3]int{int(math.Floor(p[0] / radius)), int(math.Floor(p[1] / radius)), int(math.Floor(p[2] / radius))}
	}
	bins := map[[3]int][]int{}
	var largeSegments []int
	for i, e := range segments {
		lo, hi := Vec{}, Vec{}
		for k := range lo {
			lo[k] = min(e.a.p[k], e.b.p[k]) - radius
			hi[k] = max(e.a.p[k], e.b.p[k]) + radius
		}
		a, z := cell(lo), cell(hi)
		if z[0]-a[0] > 6 || z[1]-a[1] > 6 || z[2]-a[2] > 6 {
			largeSegments = append(largeSegments, i)
			continue
		}
		for x := a[0]; x <= z[0]; x++ {
			for y := a[1]; y <= z[1]; y++ {
				for zz := a[2]; zz <= z[2]; zz++ {
					k := [3]int{x, y, zz}
					bins[k] = append(bins[k], i)
				}
			}
		}
	}
	P := make([]Vec, len(m.Position)/3)
	sign := make([]float64, len(P))
	for i := range P {
		P[i] = Vec(m.Position[3*i : 3*i+3])
		p := P[i]
		best := radius * radius
		signed := -radius
		test := func(j int) {
			e := segments[j]
			d := sub(e.b.p, e.a.p)
			v := sub(p, e.a.p)
			den := dot(d, d)
			if den < 1e-15 {
				return
			}
			t := max(0., min(1., dot(v, d)/den))
			delta := sub(v, mul(d, t))
			q := dot(delta, delta)
			if q < best {
				best = q
				n := unit(add(e.a.n, mul(sub(e.b.n, e.a.n), t)))
				signed = dot(delta, n)
			}
		}
		for _, j := range bins[cell(p)] {
			test(j)
		}
		for _, j := range largeSegments {
			test(j)
		}
		// Limit the trim to a local neighborhood of the measured boundary.
		sign[i] = min(signed, radius-math.Sqrt(best))
		if best == radius*radius {
			sign[i] = -radius
		}
	}
	intersections := map[edgeKey]int{}
	var F [][3]int
	intersect := func(a, b int) int {
		k := edge(a, b)
		if i, ok := intersections[k]; ok {
			return i
		}
		t := sign[a] / (sign[a] - sign[b])
		if t < 1e-8 {
			return a
		}
		if t > 1-1e-8 {
			return b
		}
		i := len(P)
		P = append(P, add(P[a], mul(sub(P[b], P[a]), t)))
		intersections[k] = i
		return i
	}
	for i := 0; i < len(m.Index); i += 3 {
		f := m.Index[i : i+3]
		var poly []int
		for j, a := range f {
			b := f[(j+1)%3]
			inside := sign[a] <= 0
			nextInside := sign[b] <= 0
			if inside {
				poly = append(poly, a)
			}
			if inside != nextInside {
				v := intersect(a, b)
				if len(poly) == 0 || poly[len(poly)-1] != v {
					poly = append(poly, v)
				}
			}
		}
		if len(poly) > 1 && poly[0] == poly[len(poly)-1] {
			poly = poly[:len(poly)-1]
		}
		for j := 1; j+1 < len(poly); j++ {
			a, b, c := poly[0], poly[j], poly[j+1]
			if a != b && b != c && c != a && norm(cross(sub(P[b], P[a]), sub(P[c], P[a]))) > 1e-7 {
				F = append(F, [3]int{a, b, c})
			}
		}
	}
	out := compact(P, F)
	out.Samples = m.Samples
	out.Grid = m.Grid
	out.RollingSlabs = m.RollingSlabs
	out.LatticeBytes = m.LatticeBytes
	return out
}

// BoundaryLoopTopology counts disjoint simple boundary circuits. Any vertex
// with degree other than two invalidates the loop correspondence check.
func BoundaryLoopTopology(index []int) (loops, badVertices int) {
	counts := map[edgeKey]int{}
	for i := 0; i < len(index); i += 3 {
		for j := 0; j < 3; j++ {
			counts[edge(index[i+j], index[i+(j+1)%3])]++
		}
	}
	adj := map[int][]int{}
	for e, n := range counts {
		if n == 1 {
			a, b := e[0], e[1]
			adj[a] = append(adj[a], b)
			adj[b] = append(adj[b], a)
		}
	}
	seen := map[int]bool{}
	for a, neighbors := range adj {
		if len(neighbors) != 2 {
			badVertices++
		}
		if seen[a] {
			continue
		}
		loops++
		stack := []int{a}
		seen[a] = true
		for len(stack) > 0 {
			v := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			for _, b := range adj[v] {
				if !seen[b] {
					seen[b] = true
					stack = append(stack, b)
				}
			}
		}
	}
	return loops, badVertices
}

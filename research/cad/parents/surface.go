// Adapted from the triangle_groups, parent_merge and trimmed_handles probes.
// These routines use the recovered frame and never receive prior face labels.
package main

import (
	"fmt"
	"math"
	"sort"
)

type groupProbeFace struct {
	n      Vec
	area   float64
	edges  [3]float64
	center Vec
	ids    [3]int
}

func groupProbeFit(m [][]float64, b []float64) ([]float64, bool) {
	n := len(b)
	for i := 0; i < n; i++ {
		p := i
		for j := i + 1; j < n; j++ {
			if math.Abs(m[j][i]) > math.Abs(m[p][i]) {
				p = j
			}
		}
		if math.Abs(m[p][i]) < 1e-10 {
			return nil, false
		}
		m[i], m[p] = m[p], m[i]
		b[i], b[p] = b[p], b[i]
		div := m[i][i]
		for k := i; k < n; k++ {
			m[i][k] /= div
		}
		b[i] /= div
		for j := 0; j < n; j++ {
			if i == j {
				continue
			}
			f := m[j][i]
			for k := i; k < n; k++ {
				m[j][k] -= m[i][k] * f
			}
			b[j] -= b[i] * f
		}
	}
	return b, true
}

type groupModel struct {
	center, u, v, n Vec
	size            float64
	coef            []float64
}

func (m groupModel) residual(p Vec) (float64, Vec) {
	q := sub(p, m.center)
	x, y, z := dot(q, m.u)/m.size, dot(q, m.v)/m.size, dot(q, m.n)/m.size
	w := []float64{1, x, y, x * x, x * y, y * y, x * x * x, x * x * y, x * y * y, y * y * y, x * x * y * y, x * x * x * y, x * y * y * y, x * x * x * y * y, x * x * y * y * y, x * x * x * y * y * y}
	dx := []float64{0, 1, 0, 2 * x, y, 0, 3 * x * x, 2 * x * y, y * y, 0, 2 * x * y * y, 3 * x * x * y, y * y * y, 3 * x * x * y * y, 2 * x * y * y * y, 3 * x * x * y * y * y}
	dy := []float64{0, 0, 1, 0, x, 2 * y, 0, x * x, 2 * x * y, 3 * y * y, 2 * x * x * y, x * x * x, 3 * x * y * y, 2 * x * x * x * y, 3 * x * x * y * y, 3 * x * x * x * y * y}
	f, a, b := 0., 0., 0.
	for i, c := range m.coef {
		f += c * w[i]
		a += c * dx[i]
		b += c * dy[i]
	}
	return math.Abs(z-f) * m.size, unit(sub(sub(m.n, mul(m.u, a)), mul(m.v, b)))
}

type groupHypothesis struct {
	model groupModel
	faces []int
}

func fitGroupProbe(s Scan, faces []groupProbeFace, ids []int, center, normal Vec, degree int) (float64, float64, groupModel, bool) {
	axis := s.Frame[0]
	if math.Abs(dot(axis, normal)) > .8 {
		axis = s.Frame[1]
	}
	u := unit(cross(axis, normal))
	v := cross(normal, u)
	vert := map[int]bool{}
	var verts []int
	for _, i := range ids {
		for _, j := range faces[i].ids {
			if !vert[j] {
				vert[j] = true
				verts = append(verts, j)
			}
		}
	}
	sort.Ints(verts)
	size := 0.
	for _, i := range verts {
		q := sub(Vec(s.Position[3*i:3*i+3]), center)
		size = max(size, math.Abs(dot(q, u)), math.Abs(dot(q, v)))
	}
	if size <= 1e-10 || len(verts) < 10 {
		return 0, 0, groupModel{}, false
	}
	dim := (degree + 1) * (degree + 2) / 2
	if degree == 4 {
		dim = 16
	}
	if len(verts) < dim*4 {
		return 0, 0, groupModel{}, false
	}
	row := func(p Vec) ([]float64, float64) {
		q := sub(p, center)
		x, y, z := dot(q, u)/size, dot(q, v)/size, dot(q, normal)/size
		w := []float64{1, x, y, x * x, x * y, y * y, x * x * x, x * x * y, x * y * y, y * y * y, x * x * y * y, x * x * x * y, x * y * y * y, x * x * x * y * y, x * x * y * y * y, x * x * x * y * y * y}
		return w[:dim], z
	}
	mat := make([][]float64, dim)
	bb := make([]float64, dim)
	for i := range mat {
		mat[i] = make([]float64, dim)
	}
	for i, j := range verts {
		if i%5 == 2 {
			continue
		}
		w, z := row(Vec(s.Position[3*j : 3*j+3]))
		for a := range w {
			bb[a] += w[a] * z
			for b := range w {
				mat[a][b] += w[a] * w[b]
			}
		}
	}
	coef, ok := groupProbeFit(mat, bb)
	if !ok {
		return 0, 0, groupModel{}, false
	}
	err := func(p Vec) float64 {
		w, z := row(p)
		fit := 0.
		for i, k := range w {
			fit += k * coef[i]
		}
		return math.Abs(z-fit) * size
	}
	var errors []float64
	maxerr := 0.
	for i, j := range verts {
		e := err(Vec(s.Position[3*j : 3*j+3]))
		maxerr = max(maxerr, e)
		if i%5 == 2 {
			errors = append(errors, e)
		}
	}
	for _, i := range ids {
		e := err(faces[i].center)
		errors = append(errors, e)
		maxerr = max(maxerr, e)
	}
	sort.Float64s(errors)
	return errors[int(.95*float64(len(errors)-1))], maxerr, groupModel{center, u, v, normal, size, coef}, true
}

type parentCandidate struct {
	ids, faces     []int
	area           float64
	center, normal Vec
	model          groupModel
	p95, mx        float64
}

func regularizeParentMembership(f []groupProbeFace, adj [][]int, original []int) ([]int, int, float64, bool) {
	selected := make([]bool, len(f))
	incident := map[int][]int{}
	total := 0.
	for _, i := range original {
		selected[i] = true
		total += f[i].area
		for _, v := range f[i].ids {
			incident[v] = append(incident[v], i)
		}
	}
	vs := make([]int, 0, len(incident))
	for v := range incident {
		vs = append(vs, v)
	}
	sort.Ints(vs)
	for pass := 0; pass < 12; pass++ {
		changes := 0
		for _, v := range vs {
			local := map[int]bool{}
			for _, i := range incident[v] {
				if selected[i] {
					local[i] = true
				}
			}
			seen := map[int]bool{}
			var comps [][]int
			var areas []float64
			for _, i := range incident[v] {
				if !local[i] || seen[i] {
					continue
				}
				q := []int{i}
				seen[i] = true
				a := 0.
				for j := 0; j < len(q); j++ {
					k := q[j]
					a += f[k].area
					for _, l := range adj[k] {
						if local[l] && !seen[l] {
							seen[l] = true
							q = append(q, l)
						}
					}
				}
				comps = append(comps, q)
				areas = append(areas, a)
			}
			if len(comps) < 2 {
				continue
			}
			keep := 0
			for i, a := range areas {
				if a > areas[keep] {
					keep = i
				}
			}
			for i, q := range comps {
				if i != keep {
					for _, k := range q {
						if selected[k] {
							selected[k] = false
							changes++
						}
					}
				}
			}
		}
		if changes == 0 {
			break
		}
	}
	// Keep largest edge-connected remaining region only; disconnected scraps
	// are not pretended to be part of the same trim loop.
	seen := make([]bool, len(f))
	var best []int
	maxArea := 0.
	for _, a := range original {
		if !selected[a] || seen[a] {
			continue
		}
		q := []int{a}
		seen[a] = true
		area := 0.
		for j := 0; j < len(q); j++ {
			k := q[j]
			area += f[k].area
			for _, l := range adj[k] {
				if selected[l] && !seen[l] {
					seen[l] = true
					q = append(q, l)
				}
			}
		}
		if area > maxArea {
			maxArea = area
			best = q
		}
	}
	removed := total - maxArea
	if total <= 0 || removed > total*.005 {
		return original, 0, 0, false
	}
	return best, len(original) - len(best), removed, true
}

type trimmedHandles struct {
	Tolerance float64
	Control   [4][4]Vec
	Loops     [][][2]float64
}

func bern3(t float64) [4]float64 {
	q := 1 - t
	return [4]float64{q * q * q, 3 * t * q * q, 3 * t * t * q, t * t * t}
}
func (r trimmedHandles) at(p [2]float64) Vec {
	a, b := bern3(p[0]), bern3(p[1])
	v := Vec{}
	for i := 0; i < 4; i++ {
		for j := 0; j < 4; j++ {
			v = add(v, mul(r.Control[i][j], a[i]*b[j]))
		}
	}
	return v
}
func (m groupModel) world(x, y float64) Vec {
	w := []float64{1, x, y, x * x, x * y, y * y, x * x * x, x * x * y, x * y * y, y * y * y, x * x * y * y, x * x * x * y, x * y * y * y, x * x * x * y * y, x * x * y * y * y, x * x * x * y * y * y}
	h := 0.
	for i, k := range m.coef {
		h += w[i] * k
	}
	return add(m.center, mul(add(add(mul(m.u, x), mul(m.v, y)), mul(m.n, h)), m.size))
}

func makeTrimmedHandles(s Scan, f []groupProbeFace, h groupHypothesis) (trimmedHandles, error) {
	var r trimmedHandles
	type edge struct{ a, b int }
	counts := map[edge]int{}
	dirs := map[edge]edge{}
	lo, hi := [2]float64{math.Inf(1), math.Inf(1)}, [2]float64{math.Inf(-1), math.Inf(-1)}
	uv := func(id int) [2]float64 {
		q := sub(Vec(s.Position[id*3:id*3+3]), h.model.center)
		return [2]float64{dot(q, h.model.u) / h.model.size, dot(q, h.model.v) / h.model.size}
	}
	for _, i := range h.faces {
		t := f[i].ids
		for j := 0; j < 3; j++ {
			a, b := t[j], t[(j+1)%3]
			k := edge{min(a, b), max(a, b)}
			counts[k]++
			dirs[k] = edge{a, b}
			v := uv(a)
			for p := 0; p < 2; p++ {
				lo[p] = min(lo[p], v[p])
				hi[p] = max(hi[p], v[p])
			}
		}
	}
	if hi[0]-lo[0] < 1e-9 || hi[1]-lo[1] < 1e-9 {
		return r, fmt.Errorf("degenerate local domain")
	}
	next := map[int]int{}
	incoming := map[int]int{}
	var starts []int
	for k, count := range counts {
		if count == 1 {
			d := dirs[k]
			if _, ok := next[d.a]; ok {
				return r, fmt.Errorf("branching trim")
			}
			next[d.a] = d.b
			incoming[d.b]++
			starts = append(starts, d.a)
		} else if count != 2 {
			return r, fmt.Errorf("nonmanifold feature")
		}
	}
	sort.Ints(starts)
	visited := map[int]bool{}
	for _, start := range starts {
		if visited[start] {
			continue
		}
		var loop [][2]float64
		i := start
		for {
			if incoming[i] != 1 {
				return r, fmt.Errorf("open trim")
			}
			if visited[i] {
				if i != start {
					return r, fmt.Errorf("branching/repeated trim")
				}
				break
			}
			visited[i] = true
			p := uv(i)
			for k := 0; k < 2; k++ {
				p[k] = (p[k] - lo[k]) / (hi[k] - lo[k])
			}
			loop = append(loop, p)
			j, ok := next[i]
			if !ok {
				return r, fmt.Errorf("open trim")
			}
			i = j
		}
		if len(loop) < 3 {
			return r, fmt.Errorf("short trim")
		}
		r.Loops = append(r.Loops, loop)
	}
	if len(r.Loops) == 0 {
		return r, fmt.Errorf("no trim")
	}
	sort.Slice(r.Loops, func(i, j int) bool {
		return math.Abs(signedArea2Loop(r.Loops[i])) > math.Abs(signedArea2Loop(r.Loops[j]))
	})
	// Convert the degree <=3 polynomial graph to exact bicubic Bernstein
	// handles using tensor interpolation, first in u and then v.
	solve := func(v [4]Vec) [4]Vec {
		var res [4]Vec
		for k := 0; k < 3; k++ {
			m := make([][]float64, 4)
			b := make([]float64, 4)
			for i := 0; i < 4; i++ {
				a := bern3(float64(i) / 3)
				m[i] = append([]float64(nil), a[:]...)
				b[i] = v[i][k]
			}
			x, ok := groupProbeFit(m, b)
			if !ok {
				panic("bernstein interpolation")
			}
			for i := 0; i < 4; i++ {
				res[i][k] = x[i]
			}
		}
		return res
	}
	var tmp [4][4]Vec
	for j := 0; j < 4; j++ {
		var p [4]Vec
		for i := 0; i < 4; i++ {
			p[i] = h.model.world(lo[0]+(hi[0]-lo[0])*float64(i)/3, lo[1]+(hi[1]-lo[1])*float64(j)/3)
		}
		v := solve(p)
		for i := 0; i < 4; i++ {
			tmp[i][j] = v[i]
		}
	}
	for i := 0; i < 4; i++ {
		r.Control[i] = solve(tmp[i])
	}
	return r, nil
}

// Research trim simplification: RDP on actual model points, anchored at
// deterministic opposite points, independent from any patch interior mesh.
func simplifyHandleTrim(r trimmedHandles, tol float64) trimmedHandles {
	out := r
	out.Loops = nil
	for _, loop := range r.Loops {
		if len(loop) <= 3 {
			out.Loops = append(out.Loops, loop)
			continue
		}
		p := make([]Vec, len(loop))
		far := 1
		for i, q := range loop {
			p[i] = r.at(q)
			if norm(sub(p[i], p[0])) > norm(sub(p[far], p[0])) {
				far = i
			}
		}
		keep := make([]bool, len(loop))
		keep[0] = true
		keep[far] = true
		var chain func(a, b int)
		chain = func(a, b int) {
			if b-a < 2 {
				return
			}
			x, y := p[a%len(p)], p[b%len(p)]
			ab := sub(y, x)
			den := dot(ab, ab)
			worst := 0.
			idx := -1
			for i := a + 1; i < b; i++ {
				q := p[i%len(p)]
				t := 0.
				if den > 0 {
					t = math.Max(0, math.Min(1, dot(sub(q, x), ab)/den))
				}
				d := norm(sub(q, add(x, mul(ab, t))))
				if d > worst {
					worst = d
					idx = i
				}
			}
			if worst > tol && idx >= 0 {
				keep[idx%len(p)] = true
				chain(a, idx)
				chain(idx, b)
			}
		}
		chain(0, far)
		chain(far, len(loop))
		var l [][2]float64
		for i, q := range loop {
			if keep[i] {
				l = append(l, q)
			}
		}
		if len(l) < 3 {
			l = loop
		}
		out.Loops = append(out.Loops, l)
	}
	return out
}

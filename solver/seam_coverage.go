package solver

import (
	"slices"
	"sort"
)

// seamCoverage proves equality of the two point sets BEFORE any unfolding.
// Every original nonzero facet must either survive (modulo multiplicity and
// winding) or partition exactly into surviving facets by collinear edge
// splits. Each collapsed edge must still be covered by edges. This check is
// deliberately incomplete: even a different triangulation of a planar quad
// will be refused unless we can exhibit the partition.
func seamCoverage(input Scan, base Mesh) bool {
	stageInc(scSourceSeamCoverage)
	if slices.Equal(input.Position, base.Position) && slices.Equal(input.Index, base.Index) {
		return true
	}
	vertices := make(map[Vec]int, base.Vertices)
	for v := range base.Vertices {
		vertices[seamPoint(base.Position, v)] = v
	}
	indices := make([]int, len(input.Index))
	for i, x := range input.Index {
		v, ok := vertices[seamPoint(input.Position, x)]
		if !ok {
			return false
		}
		indices[i] = v
	}
	key := func(a, b, c int) [3]int { f := [3]int{a, b, c}; sort.Ints(f[:]); return f }
	dest := make(map[[3]int]bool, base.Triangles)
	next := make([][]int, base.Vertices)
	for i := 0; i < len(base.Index); i += 3 {
		a, b, c := base.Index[i], base.Index[i+1], base.Index[i+2]
		dest[key(a, b, c)] = false
		next[a] = append(next[a], b)
		next[b] = append(next[b], c)
		next[c] = append(next[c], a)
	}
	point := func(v int) Vec { return seamPoint(base.Position, v) }
	between := func(a, b, v int) bool {
		if v == a || v == b {
			return false
		}
		x, y, z := point(a), point(b), point(v)
		for i := range 3 {
			if z[i] < min(x[i], y[i]) || z[i] > max(x[i], y[i]) || seamOrient(x, y, z, i, (i+1)%3) != 0 {
				return false
			}
		}
		return true
	}
	var interval func(int, int, int) bool
	interval = func(a, b, depth int) bool {
		if a == b || slices.Contains(next[a], b) {
			return true
		}
		if depth == 0 {
			return false
		}
		for _, v := range next[a] {
			if between(a, b, v) {
				return interval(v, b, depth-1)
			}
		}
		return false
	}
	budget := 2 * (len(indices) + len(base.Index))
	var facet func([3]int, int) bool
	facet = func(f [3]int, depth int) bool {
		budget--
		if budget < 0 {
			return false
		}
		if _, ok := dest[f]; ok {
			dest[f] = true
			return true
		}
		if depth == 0 {
			return false
		}
		for i, a := range f {
			b, c := f[(i+1)%3], f[(i+2)%3]
			if a == b || between(a, c, b) {
				return interval(a, c, 64)
			}
		}
		for i, a := range f {
			b, c := f[(i+1)%3], f[(i+2)%3]
			for _, v := range next[a] {
				if between(a, b, v) {
					return facet(key(a, v, c), depth-1) && facet(key(v, b, c), depth-1)
				}
			}
		}
		return false
	}
	for i := 0; i < len(indices); i += 3 {
		if !facet(key(indices[i], indices[i+1], indices[i+2]), 64) {
			return false
		}
	}
	for _, seen := range dest {
		if !seen {
			return false
		}
	}
	return true
}

// Prove a sequence of thin diagonal swaps on the symmetric difference.
// Splitting the old diagonal at the projected apex and the new one at
// the apex itself gives two four-triangle fans with identical boundaries.
// Corresponding barycentric points differ by at most the apex height, in
// BOTH directions. A later swap may split a child again: accumulate along
// each ancestry path and take the largest bound over independent patches.
// Refuse unmatched changes, ambiguous diagonals or excessive work.
func seamSwapCoverage(input Scan, base Mesh) (int, float64) {
	if len(input.Index) != len(base.Index) {
		return 0, 0
	}
	ids := make(map[Vec]int, base.Vertices)
	for i := range base.Vertices {
		ids[seamPoint(base.Position, i)] = i
	}
	key := func(a, b, c int) [3]int { f := [3]int{a, b, c}; sort.Ints(f[:]); return f }
	added := make(map[[3]int]bool, base.Triangles)
	for i := 0; i < len(base.Index); i += 3 {
		added[key(base.Index[i], base.Index[i+1], base.Index[i+2])] = true
	}
	var removed [][3]int
	for i := 0; i < len(input.Index); i += 3 {
		var f [3]int
		for k := range 3 {
			j, ok := ids[seamPoint(input.Position, input.Index[i+k])]
			if !ok {
				return 0, 0
			}
			f[k] = j
		}
		k := key(f[0], f[1], f[2])
		if added[k] {
			delete(added, k)
		} else {
			removed = append(removed, f)
		}
	}
	if len(removed) != len(added) || len(removed) > seamPairLimit {
		return 0, 0
	}

	type piece struct {
		f       [3]int
		bound   float64
		retired bool
	}
	pieces := make([]piece, 0, 3*len(removed))
	inc := make(map[edgeKey][]int)
	push := func(f [3]int, h float64) {
		if added[f] {
			delete(added, f)
			return
		}
		id := len(pieces)
		pieces = append(pieces, piece{f, h, false})
		for j, a := range f {
			k := edge(a, f[(j+1)%3])
			inc[k] = append(inc[k], id)
		}
	}
	for _, f := range removed {
		push(key(f[0], f[1], f[2]), 0)
	}
	worst := 0.
	swaps := 0
	for i := 0; i < len(pieces); i++ {
		if pieces[i].retired {
			continue
		}
		f := pieces[i].f
		for k, a := range f {
			b, c := f[(k+1)%3], f[(k+2)%3]
			adj := inc[edge(a, b)]
			if len(adj) != 2 {
				continue
			}
			j := adj[0] + adj[1] - i
			if pieces[j].retired {
				continue
			}
			d := -1
			for _, v := range pieces[j].f {
				if v != a && v != b {
					d = v
				}
			}
			if d < 0 || d == c {
				continue
			}
			x, y := key(a, c, d), key(b, c, d)
			// Each step must explain at least one as-yet unmatched output facet.
			if !added[x] && !added[y] {
				continue
			}
			p := seamPoint(base.Position, a)
			u := sub(seamPoint(base.Position, b), p)
			for _, v := range [2]int{c, d} {
				w := sub(seamPoint(base.Position, v), p)
				t := dot(w, u) / dot(u, u)
				if !(t > 0 && t < 1) {
					continue
				}
				h := norm(sub(w, mul(u, t)))
				if h > .01*min(norm(w), norm(sub(w, u))) {
					continue
				}
				bound := max(pieces[i].bound, pieces[j].bound) + h
				worst = max(worst, bound)
				pieces[i].retired, pieces[j].retired = true, true
				for _, id := range [2]int{i, j} {
					old := pieces[id].f
					for l, u := range old {
						e := edge(u, old[(l+1)%3])
						list := inc[e]
						h := slices.Index(list, id)
						inc[e] = slices.Delete(list, h, h+1)
					}
				}
				swaps++
				push(x, bound)
				push(y, bound)
				break
			}
			if pieces[i].retired {
				break
			}
		}
	}
	if len(added) != 0 {
		return 0, 0
	}
	for _, p := range pieces {
		if !p.retired {
			return 0, 0
		}
	}
	return swaps, worst
}

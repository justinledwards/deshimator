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

// Some legacy T markers are nonzero, very thin triangles. Do not call
// their deletion exact. Recognize only disjoint two-face diagonal swaps.
// Splitting the OLD diagonal at the projection of the marker apex and
// the NEW one at the apex itself gives corresponding four-triangle fans
// (two new triangles have zero area). Their entire boundary is identical.
// Barycentric interpolation bounds both directional errors by the height.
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
	used := make([]bool, len(removed))
	worst := 0.
	for i, f := range removed {
		if used[i] {
			continue
		}
		paired := false
		for k, a := range f {
			b, c := f[(k+1)%3], f[(k+2)%3]
			for j, g := range removed {
				if j <= i || used[j] || !slices.Contains(g[:], a) || !slices.Contains(g[:], b) {
					continue
				}
				d := -1
				for _, v := range g {
					if v != a && v != b {
						d = v
					}
				}
				if d < 0 || d == c {
					continue
				}
				x, y := key(a, c, d), key(b, c, d)
				if !added[x] || !added[y] {
					continue
				}
				p, q := seamPoint(base.Position, a), seamPoint(base.Position, b)
				u := sub(q, p)
				for _, v := range []int{c, d} {
					w := sub(seamPoint(base.Position, v), p)
					t := dot(w, u) / dot(u, u)
					if t <= 0 || t >= 1 || norm(cross(u, w)) >= sourceDegenerateCrossEpsilon {
						continue
					}
					h := norm(sub(w, mul(u, t)))
					if h > .01*min(norm(w), norm(sub(w, u))) {
						continue
					}
					worst = max(worst, h)
					delete(added, x)
					delete(added, y)
					used[i], used[j] = true, true
					paired = true
					break
				}
				if paired {
					break
				}
			}
			if paired {
				break
			}
		}
		if !paired {
			return 0, 0
		}
	}
	if len(added) > 0 {
		return 0, 0
	}
	return len(removed) / 2, worst
}

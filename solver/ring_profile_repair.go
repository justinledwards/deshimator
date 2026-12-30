package solver

import (
	"math"
	"sort"
)

// repairCrossedCircularProfile is a narrowly scoped candidate, not a generic
// smoothing pass. It requires actual exact conflicts on four complete coaxial,
// evenly sampled rings forming an adjacency path with reversed axial order.
// End rings never move. The candidate must pass the raw whole-surface bound,
// exact serialized topology and full original-reference distance checks.
func repairCrossedCircularProfile(s Scan, goal float64, samples int) (Mesh, float64, bool) {
	var empty Mesh
	pairs := seamPairs(makeTree(s.Position, s.Index), 513, 0)
	if len(pairs) == 0 || len(pairs) > 512 {
		return empty, 0, false
	}
	set := map[int]bool{}
	for _, p := range pairs {
		for _, f := range []int{p.A, p.B} {
			for k := 0; k < 3; k++ {
				set[s.Index[3*f+k]] = true
			}
		}
	}
	affected := make([]int, 0, len(set))
	for i := range set {
		affected = append(affected, i)
	}
	sort.Ints(affected)
	if len(affected) < 48 || len(affected) > 2048 {
		return empty, 0, false
	}
	var center Vec
	for _, i := range affected {
		center = add(center, seamPoint(s.Position, i))
	}
	center = mul(center, 1/float64(len(affected)))
	var cov [3][3]float64
	for _, i := range affected {
		d := sub(seamPoint(s.Position, i), center)
		for a := range 3 {
			for b := range 3 {
				cov[a][b] += d[a] * d[b]
			}
		}
	}
	eig := eigSym3Jacobi(cov)
	if eig[0].val <= 0 || eig[1].val < .2*eig[0].val || eig[2].val > .2*eig[1].val {
		return empty, 0, false
	}
	axis := eig[2].vec
	dominant := 0
	for k := 1; k < 3; k++ {
		if math.Abs(axis[k]) > math.Abs(axis[dominant]) {
			dominant = k
		}
	}
	if axis[dominant] < 0 {
		axis = mul(axis, -1)
	}
	u := eig[1].vec
	w := cross(axis, u)
	lo, hi, ok := referencedBounds(s.Position, s.Index)
	if !ok {
		return empty, 0, false
	}
	extent := norm(sub(hi, lo))
	eps := extent * 1e-6
	if extent <= 0 {
		return empty, 0, false
	}
	h := func(i int) float64 { return dot(sub(seamPoint(s.Position, i), center), axis) }
	sort.SliceStable(affected, func(i, j int) bool { return h(affected[i]) < h(affected[j]) })
	var groups [][]int
	for _, i := range affected {
		if len(groups) == 0 || math.Abs(h(i)-h(groups[len(groups)-1][0])) > eps {
			groups = append(groups, []int{i})
		} else {
			groups[len(groups)-1] = append(groups[len(groups)-1], i)
		}
	}
	if len(groups) != 4 || len(groups[0]) < 12 {
		return empty, 0, false
	}
	var centers [4]Vec
	var heights [4]float64
	var phases [4]float64
	mem := map[int]int{}
	for j, g := range groups {
		if len(g) != len(groups[0]) {
			return empty, 0, false
		}
		for _, i := range g {
			centers[j] = add(centers[j], seamPoint(s.Position, i))
			heights[j] += h(i)
			mem[i] = j
		}
		centers[j] = mul(centers[j], 1/float64(len(g)))
		heights[j] /= float64(len(g))
		d := sub(centers[j], centers[0])
		if norm(sub(d, mul(axis, dot(d, axis)))) > eps {
			return empty, 0, false
		}
		angles := make([]float64, len(g))
		radii := make([]float64, len(g))
		r := 0.
		for k, i := range g {
			q := sub(seamPoint(s.Position, i), centers[j])
			radii[k] = norm(sub(q, mul(axis, dot(q, axis))))
			r += radii[k]
			angles[k] = normalizeAngle(math.Atan2(dot(q, w), dot(q, u)))
		}
		r /= float64(len(g))
		if r <= 0 {
			return empty, 0, false
		}
		variance := 0.
		for _, v := range radii {
			variance += (v - r) * (v - r)
		}
		if math.Sqrt(variance/float64(len(g)))/r > 1e-5 {
			return empty, 0, false
		}
		sort.Float64s(angles)
		step := 2 * math.Pi / float64(len(g))
		for k, v := range angles {
			next := angles[(k+1)%len(angles)]
			if k == len(angles)-1 {
				next += 2 * math.Pi
			}
			if math.Abs(next-v-step) > .01 {
				return empty, 0, false
			}
		}
		phases[j] = math.Mod(angles[0], step)
		if j > 0 && math.Abs(math.Remainder(phases[j]-phases[0], step)) > .01 {
			return empty, 0, false
		}
	}
	var adj [4][4]bool
	for i := 0; i < len(s.Index); i += 3 {
		mask := 0
		for k := 0; k < 3; k++ {
			if j, ok := mem[s.Index[i+k]]; ok {
				mask |= 1 << j
			}
		}
		for a := 0; a < 4; a++ {
			for b := a + 1; b < 4; b++ {
				if mask == (1<<a)|(1<<b) {
					adj[a][b] = true
					adj[b][a] = true
				}
			}
		}
	}
	ends := []int{}
	for i := 0; i < 4; i++ {
		d := 0
		for _, yes := range adj[i] {
			if yes {
				d++
			}
		}
		if d == 1 {
			ends = append(ends, i)
		} else if d != 2 {
			return empty, 0, false
		}
	}
	if len(ends) != 2 {
		return empty, 0, false
	}
	start := ends[0]
	if heights[ends[1]] < heights[start] {
		start = ends[1]
	}
	path := []int{start}
	seen := map[int]bool{start: true}
	for len(path) < 4 {
		next := -1
		for i, v := range adj[path[len(path)-1]] {
			if v && !seen[i] {
				if next >= 0 {
					return empty, 0, false
				}
				next = i
			}
		}
		if next < 0 {
			return empty, 0, false
		}
		seen[next] = true
		path = append(path, next)
	}
	old := [4]float64{heights[path[0]], heights[path[1]], heights[path[2]], heights[path[3]]}
	if old[0] >= old[3] || (old[0] <= old[1] && old[1] <= old[2] && old[2] <= old[3]) {
		return empty, 0, false
	}
	gap := max(extent*1e-5, extent*1e-10)
	mid := (old[1] + old[2]) / 2
	h1 := max(old[0]+gap, min(mid-gap/2, old[3]-2*gap))
	h2 := min(old[3]-gap, max(mid+gap/2, h1+gap))
	if !(old[0] < h1 && h1 < h2 && h2 < old[3]) {
		return empty, 0, false
	}
	m := Mesh{Position: append([]float64(nil), s.Position...), Index: append([]int(nil), s.Index...), Vertices: len(s.Position) / 3, Triangles: len(s.Index) / 3}
	for k, newH := range []float64{h1, h2} {
		j := path[k+1]
		delta := mul(axis, newH-old[k+1])
		for _, i := range groups[j] {
			for q := range 3 {
				m.Position[3*i+q] = float64(float32(m.Position[3*i+q] + delta[q]))
			}
		}
	}
	if !closedComponentSTL(m, 1) {
		return empty, 0, false
	}
	bound, fit := verifiedComponentRepair(s, m, goal, samples)
	if !fit {
		return empty, 0, false
	}
	return m, bound, true
}

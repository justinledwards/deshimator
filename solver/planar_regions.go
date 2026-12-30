package solver

import (
	"math"
	"sort"
)

// PlanarRegionStats describes the opt-in region-based planar fast path.
type PlanarRegionRecord struct {
	StableID         string `json:"stableId"`
	SourceFaces      int    `json:"sourceFaces"`
	OutputFaces      int    `json:"outputFaces"`
	Holes            int    `json:"holes"`
	BoundaryLoops    int    `json:"boundaryLoops"`
	BoundaryVertices int    `json:"boundaryVertices"`
	Bounds           Box    `json:"bounds"`
	Exact            bool   `json:"exact"`
}
type PlanarRegionStats struct {
	Regions                []PlanarRegionRecord `json:"regions,omitempty"`
	Mode                   string
	Band                   float64
	ExactComponents        int
	CoplanarFaces          int
	ReplacedComponents     int
	RejectedComponents     int
	RejectedNonManifold    int
	RejectedLoops          int
	RejectedTriangulation  int
	RejectedArea           int
	BoundaryVerticesBefore int
	BoundaryVerticesAfter  int
	CollinearRemoved       int
	Holes                  int
	InputTriangles         int
	OutputTriangles        int
	MaxPlaneError          float64
	MaxChordError          float64
}

func pointInSlice(v int, s []int) bool {
	for _, x := range s {
		if x == v {
			return true
		}
	}
	return false
}

func betweenExact2Point(ax, ay, bx, by, px, py float64) bool {
	inX := (ax <= px && px <= bx) || (bx <= px && px <= ax)
	inY := (ay <= py && py <= by) || (by <= py && py <= ay)
	return inX && inY
}

func collinearBetweenExact2(a, b, c [2]float64) bool {
	if a == b || b == c || a == c {
		return false
	}
	if orient2dExactSignDyadic(a[0], a[1], b[0], b[1], c[0], c[1]) != 0 {
		return false
	}
	return betweenExact2Point(a[0], a[1], c[0], c[1], b[0], b[1])
}

func projectLoop2(ids []int, P []Vec, u, v int) [][2]float64 {
	out := make([][2]float64, len(ids))
	for i, id := range ids {
		out[i] = [2]float64{P[id][u], P[id][v]}
	}
	return out
}

func signedArea2Loop(loop [][2]float64) float64 {
	a := 0.0
	for i, p := range loop {
		q := loop[(i+1)%len(loop)]
		a += p[0]*q[1] - q[0]*p[1]
	}
	return a
}

// simplifyExactLoop removes unlocked collinear boundary vertices that lie
// exactly on the chord of their kept neighbours. Anchoring at a locked vertex
// (or the deterministic minimum id for a fully free loop) makes the cyclic
// chain simplification deterministic; no tolerance or near-planar assumption
// is used.
func simplifyExactLoop(ids []int, loop2 [][2]float64, locked []bool, P []Vec, u, v int) ([]int, int, bool) {
	n := len(ids)
	if n <= 3 {
		return append([]int(nil), ids...), 0, true
	}
	anchor := -1
	minID := math.MaxInt
	minPos := 0
	for i, id := range ids {
		if locked[i] {
			anchor = i
			break
		}
		if id < minID {
			minID = id
			minPos = i
		}
	}
	if anchor < 0 {
		anchor = minPos
	}
	// Rotate so the anchor is neither popped nor duplicated.
	rotIDs := make([]int, n)
	rot2 := make([][2]float64, n)
	rotLocked := make([]bool, n)
	for i := 0; i < n; i++ {
		j := (anchor + i) % n
		rotIDs[i], rot2[i], rotLocked[i] = ids[j], loop2[j], locked[j]
	}
	rotLocked[0] = true
	stackIDs := make([]int, 0, n)
	stack2 := make([][2]float64, 0, n)
	stackLocked := make([]bool, 0, n)
	push := func(i int) {
		stackIDs = append(stackIDs, rotIDs[i])
		stack2 = append(stack2, rot2[i])
		stackLocked = append(stackLocked, rotLocked[i])
	}
	push(0)
	removed := 0
	for i := 1; i < n; i++ {
		cur := rot2[i]
		for len(stack2) >= 2 && !stackLocked[len(stackLocked)-1] &&
			collinearBetweenExact2(stack2[len(stack2)-2], stack2[len(stack2)-1], cur) {
			stackIDs = stackIDs[:len(stackIDs)-1]
			stack2 = stack2[:len(stack2)-1]
			stackLocked = stackLocked[:len(stackLocked)-1]
			removed++
		}
		push(i)
	}
	// Close the loop at the anchor.
	for len(stack2) >= 2 && !stackLocked[len(stackLocked)-1] &&
		collinearBetweenExact2(stack2[len(stack2)-2], stack2[len(stack2)-1], rot2[0]) {
		stackIDs = stackIDs[:len(stackIDs)-1]
		stack2 = stack2[:len(stack2)-1]
		stackLocked = stackLocked[:len(stackLocked)-1]
		removed++
	}
	if len(stackIDs) < 3 {
		return nil, removed, false
	}
	return stackIDs, removed, true
}

func exactCoplanarAcrossEdge(P []Vec, n1, n2 Vec, f1, f2 [3]int, k edgeKey) bool {
	if dot(n1, n2) <= 0 {
		return false
	}
	u, v := k[0], k[1]
	w1, w2 := -1, -1
	for _, x := range f1 {
		if x != u && x != v {
			w1 = x
		}
	}
	for _, x := range f2 {
		if x != u && x != v {
			w2 = x
		}
	}
	if w1 < 0 || w2 < 0 || w1 == w2 {
		return false
	}
	return orient3dExactSignDyadic(P[u], P[v], P[w1], P[w2]) == 0
}

// SimplifyPlanarExact is the exact-coplanar region fast path. It detects
// edge-connected exactly coplanar components using exact orientation
// predicates, simplifies only exactly collinear unlocked boundary chains,
// constrained-triangulates the patch with holes/islands (no Steiner points,
// no crossing diagonals), verifies projected coverage/area and replaces the
// patch only when it strictly reduces triangle count. On any ambiguity the
// original patch is kept unchanged.
func SimplifyPlanarExact(mesh Mesh) Mesh {
	stats := PlanarRegionStats{Mode: "exact"}
	P := make([]Vec, len(mesh.Position)/3)
	for i := range P {
		copy(P[i][:], mesh.Position[i*3:i*3+3])
	}
	F := make([][3]int, len(mesh.Index)/3)
	for i := range F {
		copy(F[i][:], mesh.Index[i*3:i*3+3])
	}
	stats.InputTriangles = len(F)
	if len(F) == 0 {
		out := mesh
		out.Planar = &stats
		return out
	}
	nf := len(F)
	normals := make([]Vec, nf)
	areas := make([]float64, nf)
	for i, f := range F {
		c := cross(sub(P[f[1]], P[f[0]]), sub(P[f[2]], P[f[0]]))
		areas[i] = norm(c) / 2
		normals[i] = unit(c)
	}
	efaces := make(map[edgeKey][]int, nf*2)
	vfaces := make([][]int, len(P))
	for fi, f := range F {
		for _, v := range f {
			vfaces[v] = append(vfaces[v], fi)
		}
		for j := 0; j < 3; j++ {
			k := edge(f[j], f[(j+1)%3])
			efaces[k] = append(efaces[k], fi)
		}
	}
	parent := make([]int, nf)
	for i := range parent {
		parent[i] = i
	}
	var find func(int) int
	find = func(x int) int {
		for parent[x] != x {
			parent[x] = parent[parent[x]]
			x = parent[x]
		}
		return x
	}
	union := func(a, b int) {
		ra, rb := find(a), find(b)
		if ra != rb {
			if ra < rb {
				parent[rb] = ra
			} else {
				parent[ra] = rb
			}
		}
	}
	for k, list := range efaces {
		if len(list) != 2 {
			continue
		}
		f1, f2 := list[0], list[1]
		if areas[f1] == 0 || areas[f2] == 0 {
			continue
		}
		if exactCoplanarAcrossEdge(P, normals[f1], normals[f2], F[f1], F[f2], k) {
			union(f1, f2)
		}
	}
	groups := map[int][]int{}
	for fi := 0; fi < nf; fi++ {
		r := find(fi)
		groups[r] = append(groups[r], fi)
	}
	roots := make([]int, 0, len(groups))
	for r, g := range groups {
		if len(g) >= 2 {
			roots = append(roots, r)
		}
	}
	sort.Ints(roots)
	inPatch := make([]bool, nf)
	lockStamp := make([]int, len(P))
	stamp := 0
	replacedFaces := make([]bool, nf)
	repl := map[int][][3]int{}
	lockOld := map[int]bool{}
	var patchInfos []int // root ids processed? stats only

	for _, root := range roots {
		comp := groups[root]
		stats.ExactComponents++
		stats.CoplanarFaces += len(comp)
		stats.RejectedComponents++
		for _, fi := range comp {
			inPatch[fi] = true
		}
		reject := func() {
			for _, fi := range comp {
				inPatch[fi] = false
			}
		}
		// Build local directed edge map and validate patch edge manifoldness.
		type dedge struct{ u, v int }
		localEdges := map[edgeKey][]dedge{}
		localCount := map[edgeKey]int{}
		for _, fi := range comp {
			f := F[fi]
			for j := 0; j < 3; j++ {
				a, b := f[j], f[(j+1)%3]
				k := edge(a, b)
				localEdges[k] = append(localEdges[k], dedge{a, b})
				localCount[k]++
			}
		}
		var boundaryEdges [][2]int
		bad := false
		for k, cnt := range localCount {
			global := efaces[k]
			interior := len(global) == 2 && inPatch[global[0]] && inPatch[global[1]]
			if interior {
				if cnt != 2 {
					bad = true
					break
				}
				ls := localEdges[k]
				if ls[0].u == ls[1].u && ls[0].v == ls[1].v {
					bad = true
					break
				}
				continue
			}
			if cnt != 1 {
				bad = true
				stats.RejectedNonManifold++
				break
			}
			de := localEdges[k][0]
			boundaryEdges = append(boundaryEdges, [2]int{de.u, de.v})
		}
		if bad || len(boundaryEdges) < 3 {
			if !bad {
				stats.RejectedLoops++
			}
			reject()
			continue
		}
		next := map[int]int{}
		indeg := map[int]int{}
		bad = false
		for _, e := range boundaryEdges {
			if _, ok := next[e[0]]; ok {
				bad = true
				break
			}
			next[e[0]] = e[1]
			indeg[e[1]]++
		}
		if bad {
			stats.RejectedLoops++
			reject()
			continue
		}
		for v := range next {
			if indeg[v] != 1 {
				bad = true
				break
			}
		}
		if bad || len(next) < 3 {
			stats.RejectedLoops++
			reject()
			continue
		}
		starts := make([]int, 0, len(next))
		for v := range next {
			starts = append(starts, v)
		}
		sort.Ints(starts)
		seen := map[int]bool{}
		var loopsIDs [][]int
		for _, st := range starts {
			if seen[st] {
				continue
			}
			loop := []int{}
			cur := st
			for !seen[cur] {
				seen[cur] = true
				loop = append(loop, cur)
				cur = next[cur]
			}
			if cur != st || len(loop) < 3 {
				bad = true
				break
			}
			loopsIDs = append(loopsIDs, loop)
		}
		if bad {
			stats.RejectedLoops++
			reject()
			continue
		}
		normal := normals[comp[0]]
		axis := dropAxis(normal)
		uAxis, vAxis := planeAxes(axis)
		signFactor := 1.0
		if normal[axis] < 0 {
			signFactor = -1
		}
		// Lock boundary vertices shared with any face outside this patch.
		stamp++
		firstFace := comp[0]
		for _, loop := range loopsIDs {
			for _, v := range loop {
				stats.BoundaryVerticesBefore++
				for _, fi := range vfaces[v] {
					if !inPatch[fi] {
						lockStamp[v] = stamp
						break
					}
				}
			}
		}
		// Simplify exact collinear boundary chains.
		simplifiedIDs := make([][]int, len(loopsIDs))
		simplified2 := make([][][2]float64, len(loopsIDs))
		ok := true
		for li, loop := range loopsIDs {
			l2 := projectLoop2(loop, P, uAxis, vAxis)
			locked := make([]bool, len(loop))
			for i, v := range loop {
				locked[i] = lockStamp[v] == stamp
			}
			sids, removed, good := simplifyExactLoop(loop, l2, locked, P, uAxis, vAxis)
			if !good {
				ok = false
				break
			}
			stats.CollinearRemoved += removed
			stats.BoundaryVerticesAfter += len(sids)
			simplifiedIDs[li] = sids
			simplified2[li] = projectLoop2(sids, P, uAxis, vAxis)
		}
		if !ok {
			stats.RejectedLoops++
			reject()
			continue
		}
		// Classify outer loop(s) and holes by signed projected area relative to normal.
		outerIdx := -1
		var holeIdx []int
		bad = false
		for li := range simplifiedIDs {
			ar := signedArea2Loop(simplified2[li]) * signFactor
			if ar > 0 {
				if outerIdx >= 0 {
					bad = true
					break
				}
				outerIdx = li
			} else if ar < 0 {
				holeIdx = append(holeIdx, li)
			} else {
				bad = true
				break
			}
		}
		if bad || outerIdx < 0 {
			stats.RejectedLoops++
			reject()
			continue
		}
		sort.Slice(holeIdx, func(i, j int) bool {
			mi, mj := math.MaxInt, math.MaxInt
			for _, v := range simplifiedIDs[holeIdx[i]] {
				if v < mi {
					mi = v
				}
			}
			for _, v := range simplifiedIDs[holeIdx[j]] {
				if v < mj {
					mj = v
				}
			}
			return mi < mj
		})
		outer := simplified2[outerIdx]
		holes := make([][][2]float64, len(holeIdx))
		allIDs := append([]int(nil), simplifiedIDs[outerIdx]...)
		for i, hi := range holeIdx {
			holes[i] = simplified2[hi]
			allIDs = append(allIDs, simplifiedIDs[hi]...)
		}
		tris2, err := triangulateCap2(outer, holes)
		if err != nil {
			stats.RejectedTriangulation++
			reject()
			continue
		}
		newFaces := make([][3]int, 0, len(tris2))
		good := true
		newArea := 0.0
		for _, t := range tris2 {
			a, b, c := allIDs[t[0]], allIDs[t[1]], allIDs[t[2]]
			if a == b || b == c || c == a {
				good = false
				break
			}
			n := cross(sub(P[b], P[a]), sub(P[c], P[a]))
			if dot(n, normal) < 0 {
				b, c = c, b
				n = cross(sub(P[b], P[a]), sub(P[c], P[a]))
			}
			if norm(n) < 1e-7 || dot(n, normal) <= 0 {
				good = false
				break
			}
			newArea += norm(n) / 2
			newFaces = append(newFaces, [3]int{a, b, c})
		}
		oldArea := 0.0
		for _, fi := range comp {
			oldArea += areas[fi]
		}
		if !good || math.Abs(newArea-oldArea) > max(1e-12, oldArea*1e-6) {
			stats.RejectedArea++
			reject()
			continue
		}
		if len(newFaces) >= len(comp) {
			// No reduction: keep original triangulation and winding.
			reject()
			continue
		}
		stats.ReplacedComponents++
		stats.Holes += len(holes)
		stats.RejectedComponents--
		{
			lo := Vec{math.Inf(1), math.Inf(1), math.Inf(1)}
			hi := Vec{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
			for _, fi := range comp {
				for _, id := range F[fi] {
					for k := 0; k < 3; k++ {
						lo[k] = min(lo[k], P[id][k])
						hi[k] = max(hi[k], P[id][k])
					}
				}
			}
			rec := PlanarRegionRecord{StableID: "planar-" + itoa(comp[0]), SourceFaces: len(comp), OutputFaces: len(newFaces),
				Holes: len(holes), BoundaryLoops: 1 + len(holes), BoundaryVertices: len(allIDs), Bounds: Box{lo, hi}, Exact: true}
			stats.Regions = append(stats.Regions, rec)
		}
		for _, f := range newFaces {
			for _, id := range f {
				lockOld[id] = true
			}
		}
		for _, loop := range simplifiedIDs {
			for _, id := range loop {
				lockOld[id] = true
			}
		}
		replacedFaces[comp[0]] = true
		for _, fi := range comp[1:] {
			replacedFaces[fi] = true
		}
		repl[firstFace] = newFaces
		// Unmark inPatch now; replaced faces remain marked via replacedFaces.
		for _, fi := range comp {
			inPatch[fi] = false
		}
		patchInfos = append(patchInfos, firstFace)
	}
	_ = patchInfos
	if stats.ReplacedComponents == 0 {
		out := mesh
		out.Planar = &stats
		return out
	}
	newFaces := make([][3]int, 0, len(F))
	for fi := 0; fi < nf; fi++ {
		if replacedFaces[fi] {
			if nf2, ok := repl[fi]; ok {
				newFaces = append(newFaces, nf2...)
			}
			continue
		}
		newFaces = append(newFaces, F[fi])
	}
	out := compact(P, newFaces)
	out.Grid = mesh.Grid
	out.RollingSlabs = mesh.RollingSlabs
	out.LatticeBytes = mesh.LatticeBytes
	out.Samples = mesh.Samples
	out.Collapsed = mesh.Collapsed
	stats.OutputTriangles = out.Triangles
	out.Planar = &stats
	if len(lockOld) > 0 {
		used := make([]bool, len(P))
		for _, f := range newFaces {
			for _, id := range f {
				used[id] = true
			}
		}
		remap := make([]int, len(P))
		idx := 0
		for i, u := range used {
			if u {
				remap[i] = idx
				idx++
			}
		}
		locks := make([]bool, idx)
		for old := range lockOld {
			if old < len(remap) && used[old] {
				locks[remap[old]] = true
			}
		}
		out.planarLocks = locks
	}
	return out
}

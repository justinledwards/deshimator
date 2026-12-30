package solver

import (
	"math"
	"sort"
)

func pointTriDistanceSq2(p Vec, a, b, c Vec) float64 {
	t := tri{a: a, b: b, c: c}
	return triDistance(p, t)
}

func pointInLoop2(loop [][2]float64, p [2]float64) (inside, boundary bool) {
	// Robust even-odd ray test with exact orientation checks for on-boundary.
	for i, a := range loop {
		b := loop[(i+1)%len(loop)]
		if orient2dExactSignDyadic(a[0], a[1], b[0], b[1], p[0], p[1]) == 0 &&
			betweenExact2Point(a[0], a[1], b[0], b[1], p[0], p[1]) {
			return false, true
		}
	}
	inside = false
	for i, a := range loop {
		b := loop[(i+1)%len(loop)]
		if (a[1] > p[1]) != (b[1] > p[1]) {
			x := a[0] + (b[0]-a[0])*(p[1]-a[1])/(b[1]-a[1])
			if p[0] < x {
				inside = !inside
			}
		}
	}
	return inside, false
}

func loopsProperCross2(a, b [2]float64, loop [][2]float64) bool {
	// Reject proper intersections with any loop edge; touching endpoints are
	// handled by the caller's endpoint exclusion via coordinate equality.
	for i, c := range loop {
		d := loop[(i+1)%len(loop)]
		if ecSegmentsIntersect(a[0], a[1], b[0], b[1], c[0], c[1], d[0], d[1]) {
			return true
		}
	}
	return false
}

type nearEdge struct{ a, b [2]float64 }

func chordAllowedNear(ai, bi [2]float64, pts [][2]float64, chordTol float64, loops2 [][][2]float64, outerIdx int, outerFirst bool) bool {
	// Bidirectional geometric admissibility: all skipped points within chordTol
	// of the chord, chord midpoint lies in the material region (or boundary),
	// and the chord does not cross the original boundary loops.
	for _, p := range pts {
		dx, dy := bi[0]-ai[0], bi[1]-ai[1]
		den := dx*dx + dy*dy
		if den <= 0 {
			return false
		}
		t := ((p[0]-ai[0])*dx + (p[1]-ai[1])*dy) / den
		t = max(0, min(1, t))
		qx, qy := ai[0]+t*dx, ai[1]+t*dy
		if math.Hypot(p[0]-qx, p[1]-qy) > chordTol {
			return false
		}
	}
	// Sample midpoints; allow boundary but not outside outer or inside a hole.
	for _, t := range []float64{.25, .5, .75} {
		p := [2]float64{ai[0] + (bi[0]-ai[0])*t, ai[1] + (bi[1]-ai[1])*t}
		in, on := pointInLoop2(loops2[outerIdx], p)
		if !in && !on {
			return false
		}
		if !on {
			for hi, h := range loops2 {
				if hi == outerIdx {
					continue
				}
				hin, hon := pointInLoop2(h, p)
				if hin && !hon {
					return false
				}
			}
		}
	}
	// Proper crossings with any loop edge, excluding edges sharing an endpoint
	// coordinate with the chord endpoints.
	for _, lp := range loops2 {
		for i, c := range lp {
			d := lp[(i+1)%len(lp)]
			if c == ai || c == bi || d == ai || d == bi {
				continue
			}
			o1 := orient2dExactSignDyadic(ai[0], ai[1], bi[0], bi[1], c[0], c[1])
			o2 := orient2dExactSignDyadic(ai[0], ai[1], bi[0], bi[1], d[0], d[1])
			if o1*o2 >= 0 {
				continue
			}
			o3 := orient2dExactSignDyadic(c[0], c[1], d[0], d[1], ai[0], ai[1])
			o4 := orient2dExactSignDyadic(c[0], c[1], d[0], d[1], bi[0], bi[1])
			if o3*o4 < 0 {
				return false
			}
		}
	}
	return true
}

// simplifyNearLoop uses deterministic anchored DAG dynamic programming on an
// open/anchored loop chain. It minimizes segment count among hard-admissible
// chords; no chords are pruned by a heuristic cap. Loops larger than the
// explicit experimental limit are left unchanged by the caller.
func simplifyNearLoop(ids []int, loop2 [][2]float64, locked []bool, chordTol float64, loops2 [][][2]float64, outerIdx int) ([]int, int, bool) {
	n := len(ids)
	if n <= 3 {
		return append([]int(nil), ids...), 0, true
	}
	anchor := -1
	minID, minPos := math.MaxInt, 0
	for i, id := range ids {
		if locked[i] {
			anchor = i
			break
		}
		if id < minID {
			minID, minPos = id, i
		}
	}
	if anchor < 0 {
		anchor = minPos
	}
	rotIDs := make([]int, n+1)
	rot2 := make([][2]float64, n+1)
	rotLocked := make([]bool, n+1)
	for i := 0; i <= n; i++ {
		j := (anchor + i) % n
		rotIDs[i], rot2[i], rotLocked[i] = ids[j], loop2[j], locked[j]
	}
	rotLocked[0] = true
	rotLocked[n] = true
	// Prefix count of locked vertices: skipping any locked intermediate vertex
	// is forbidden.
	pref := make([]int, n+2)
	for i := 0; i < n; i++ {
		pref[i+1] = pref[i]
		if rotLocked[i] {
			pref[i+1]++
		}
	}
	const inf = math.MaxInt / 4
	dp := make([]int, n+1)
	prev := make([]int, n+1)
	for i := range dp {
		dp[i] = inf
		prev[i] = -1
	}
	dp[0] = 0
	for i := 0; i < n; i++ {
		if dp[i] == inf {
			continue
		}
		for j := i + 1; j <= n; j++ {
			if pref[j]-pref[i+1] > 0 {
				continue
			}
			if j > i+1 {
				if !chordAllowedNear(rot2[i], rot2[j], rot2[i+1:j], chordTol, loops2, outerIdx, false) {
					continue
				}
			}
			if dp[i]+1 < dp[j] {
				dp[j] = dp[i] + 1
				prev[j] = i
			}
		}
	}
	if dp[n] == inf {
		return nil, 0, false
	}
	var path []int
	for cur := n; cur > 0; cur = prev[cur] {
		path = append(path, cur)
	}
	path = append(path, 0)
	for l, r := 0, len(path)-1; l < r; l, r = l+1, r-1 {
		path[l], path[r] = path[r], path[l]
	}
	out := make([]int, 0, len(path)-1)
	for _, idx := range path[:len(path)-1] {
		out = append(out, rotIDs[idx])
	}
	if len(out) < 3 {
		return nil, 0, false
	}
	return out, n - len(out), true
}

// SimplifyPlanarNear is the separate tolerance-bounded near-planar mode.
// Components are grown from a deterministic seed plane only when all vertices
// stay within band and face normals agree; boundary chains use hard-admissible
// bidirectional chords and anchored DAG DP; every replacement is validated
// against the original patch samples in both directions within band before the
// original faces are discarded. Ambiguous or curved patches are kept unchanged.
func SimplifyPlanarNear(mesh Mesh, band float64) Mesh {
	stats := PlanarRegionStats{Mode: "near", Band: band}
	if !(band > 0) || !finite(band) {
		out := mesh
		out.Planar = &stats
		return out
	}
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
	activeFaceKeys := make(map[[3]int]int, nf)
	vfaces := make([][]int, len(P))
	for fi, f := range F {
		activeFaceKeys[faceKey3(f)]++
		for _, v := range f {
			vfaces[v] = append(vfaces[v], fi)
		}
		for j := 0; j < 3; j++ {
			k := edge(f[j], f[(j+1)%3])
			efaces[k] = append(efaces[k], fi)
		}
	}
	compOf := make([]int, nf)
	for i := range compOf {
		compOf[i] = -1
	}
	var comps [][]int
	const nearMinDot = 0.995
	for seed := 0; seed < nf; seed++ {
		if compOf[seed] >= 0 || areas[seed] == 0 {
			continue
		}
		planeN := normals[seed]
		planeP := P[F[seed][0]]
		queue := []int{seed}
		compOf[seed] = len(comps)
		comp := []int{}
		for len(queue) > 0 {
			fi := queue[0]
			queue = queue[1:]
			comp = append(comp, fi)
			f := F[fi]
			for j := 0; j < 3; j++ {
				k := edge(f[j], f[(j+1)%3])
				list := efaces[k]
				if len(list) != 2 {
					continue
				}
				for _, nb := range list {
					if nb == fi || compOf[nb] >= 0 || areas[nb] == 0 {
						continue
					}
					if dot(normals[nb], planeN) < nearMinDot {
						continue
					}
					ok := true
					for _, v := range F[nb] {
						if math.Abs(dot(sub(P[v], planeP), planeN)) > band {
							ok = false
							break
						}
					}
					if ok {
						compOf[nb] = len(comps)
						queue = append(queue, nb)
					}
				}
			}
		}
		comps = append(comps, comp)
	}
	// Deterministic component order by first face id.
	sort.Slice(comps, func(i, j int) bool {
		mi, mj := math.MaxInt, math.MaxInt
		for _, f := range comps[i] {
			if f < mi {
				mi = f
			}
		}
		for _, f := range comps[j] {
			if f < mj {
				mj = f
			}
		}
		return mi < mj
	})
	for i, c := range comps {
		_ = i
		sort.Ints(c)
	}
	order := make([]int, len(comps))
	for i := range order {
		order[i] = i
	}
	replacedFaces := make([]bool, nf)
	repl := map[int][][3]int{}
	inPatch := make([]bool, nf)
	lockStamp := make([]int, len(P))
	stamp := 0
	// face->component index map updated after sorting
	faceComp := make([]int, nf)
	for ci, c := range comps {
		for _, f := range c {
			faceComp[f] = ci
		}
	}
	for ci := range comps {
		comp := comps[ci]
		stats.ExactComponents++
		stats.CoplanarFaces += len(comp)
		if len(comp) < 2 {
			continue
		}
		stats.RejectedComponents++
		for _, fi := range comp {
			inPatch[fi] = true
		}
		reject := func() {
			for _, fi := range comp {
				inPatch[fi] = false
			}
		}
		// Fit plane from area-weighted normal and centroid, then verify band.
		sumN, sumC := Vec{}, Vec{}
		totalA := 0.0
		for _, fi := range comp {
			sumN = add(sumN, mul(normals[fi], areas[fi]))
			c := mul(add(add(P[F[fi][0]], P[F[fi][1]]), P[F[fi][2]]), 1.0/3.0)
			sumC = add(sumC, mul(c, areas[fi]))
			totalA += areas[fi]
		}
		if totalA <= 0 {
			reject()
			continue
		}
		fn := unit(sumN)
		fp := mul(sumC, 1/totalA)
		maxPlane := 0.0
		for _, fi := range comp {
			for _, v := range F[fi] {
				d := math.Abs(dot(sub(P[v], fp), fn))
				if d > maxPlane {
					maxPlane = d
				}
				if dot(normals[fi], fn) < nearMinDot {
					reject()
					maxPlane = math.Inf(1)
					break
				}
			}
			if math.IsInf(maxPlane, 1) {
				break
			}
		}
		if math.IsInf(maxPlane, 1) || maxPlane > band {
			reject()
			continue
		}
		axis := dropAxis(fn)
		uAxis, vAxis := planeAxes(axis)
		signFactor := 1.0
		if fn[axis] < 0 {
			signFactor = -1
		}
		// Extract boundary loops as in exact mode.
		localEdges := map[edgeKey][][2]int{}
		localCount := map[edgeKey]int{}
		for _, fi := range comp {
			f := F[fi]
			for j := 0; j < 3; j++ {
				a, b := f[j], f[(j+1)%3]
				k := edge(a, b)
				localEdges[k] = append(localEdges[k], [2]int{a, b})
				localCount[k]++
			}
		}
		next := map[int]int{}
		origBoundaryDir := map[edgeKey][2]int{}
		bad := false
		for k, cnt := range localCount {
			global := efaces[k]
			interior := len(global) == 2 && inPatch[global[0]] && inPatch[global[1]]
			if interior {
				if cnt != 2 {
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
			e := localEdges[k][0]
			if _, exists := next[e[0]]; exists {
				bad = true
				break
			}
			next[e[0]] = e[1]
			origBoundaryDir[k] = [2]int{e[0], e[1]}
		}
		if bad {
			if !bad {
				stats.RejectedLoops++
			}
			reject()
			continue
		}
		inCount := map[int]int{}
		for _, v := range next {
			inCount[v]++
		}
		for v := range next {
			if inCount[v] != 1 {
				bad = true
				break
			}
		}
		if bad || len(next) < 3 || len(next) > 1024 {
			if !bad {
				stats.RejectedLoops++
			}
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
			var loop []int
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
		stamp++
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
		loops2 := make([][][2]float64, len(loopsIDs))
		loopLocked := make([][]bool, len(loopsIDs))
		for li, loop := range loopsIDs {
			loops2[li] = projectLoop2(loop, P, uAxis, vAxis)
			locked := make([]bool, len(loop))
			for i, v := range loop {
				locked[i] = lockStamp[v] == stamp
			}
			loopLocked[li] = locked
		}
		outerIdx := -1
		var holeIdx []int
		for li := range loops2 {
			ar := signedArea2Loop(loops2[li]) * signFactor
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
		// Simplify loops with hard-admissible anchored DP (chordTol = band).
		simplifiedIDs := make([][]int, len(loopsIDs))
		simplified2 := make([][][2]float64, len(loopsIDs))
		ok := true
		for li, loop := range loopsIDs {
			sids, removed, good := simplifyNearLoop(loop, loops2[li], loopLocked[li], band, loops2, outerIdx)
			if !good {
				ok = false
				break
			}
			simplifiedIDs[li] = sids
			simplified2[li] = projectLoop2(sids, P, uAxis, vAxis)
			stats.CollinearRemoved += removed
			stats.BoundaryVerticesAfter += len(sids)
		}
		if !ok {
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
		var newFaces [][3]int
		for _, t := range tris2 {
			a, b, c := allIDs[t[0]], allIDs[t[1]], allIDs[t[2]]
			if a == b || b == c || c == a {
				bad = true
				break
			}
			n := cross(sub(P[b], P[a]), sub(P[c], P[a]))
			if dot(n, fn) < 0 {
				b, c = c, b
				n = cross(sub(P[b], P[a]), sub(P[c], P[a]))
			}
			if norm(n) < 1e-7 || dot(n, fn) <= 0 {
				bad = true
				break
			}
			newFaces = append(newFaces, [3]int{a, b, c})
		}
		if bad || len(newFaces) >= len(comp) {
			stats.RejectedArea++
			reject()
			continue
		}
		// Local topology/orientation/existing-face collision checks: never
		// accept a replacement that duplicates an active face, makes a new
		// non-manifold edge, reverses an original boundary edge, or creates a
		// degenerate triangle under the output topology predicate.
		keyDelta := map[[3]int]int{}
		for _, fi := range comp {
			keyDelta[faceKey3(F[fi])]--
		}
		for _, f := range newFaces {
			keyDelta[faceKey3(f)]++
		}
		for k, d := range keyDelta {
			if activeFaceKeys[k]+d > 1 {
				bad = true
				break
			}
		}
		newEdgeCnt := map[edgeKey]int{}
		newEdgeDir := map[edgeKey][2]int{}
		for _, f := range newFaces {
			for j := 0; j < 3; j++ {
				a, b := f[j], f[(j+1)%3]
				k := edge(a, b)
				newEdgeCnt[k]++
				if newEdgeCnt[k] == 1 {
					newEdgeDir[k] = [2]int{a, b}
				} else if newEdgeCnt[k] == 2 {
					first := newEdgeDir[k]
					if first[0] == a && first[1] == b {
						bad = true
					}
				} else {
					bad = true
				}
			}
		}
		if !bad {
			for k, cnt := range newEdgeCnt {
				if cnt == 2 {
					for _, fi := range efaces[k] {
						if !inPatch[fi] {
							bad = true
							break
						}
					}
				} else {
					if dir, ok := origBoundaryDir[k]; ok {
						if dir != newEdgeDir[k] {
							bad = true
						}
					} else if len(efaces[k]) != 0 {
						bad = true
					}
				}
				if bad {
					break
				}
			}
		}
		if bad {
			stats.RejectedArea++
			reject()
			continue
		}
		// Independent bidirectional sample validation against original patch.
		samplesOld := make([]Vec, 0, len(comp)*4)
		for _, fi := range comp {
			f := F[fi]
			samplesOld = append(samplesOld, P[f[0]], P[f[1]], P[f[2]],
				mul(add(add(P[f[0]], P[f[1]]), P[f[2]]), 1.0/3))
		}
		samplesNew := make([]Vec, 0, len(newFaces)*4)
		for _, f := range newFaces {
			samplesNew = append(samplesNew, P[f[0]], P[f[1]], P[f[2]],
				mul(add(add(P[f[0]], P[f[1]]), P[f[2]]), 1.0/3))
		}
		if int64(len(samplesOld))*int64(len(newFaces)) > 4_000_000 || int64(len(samplesNew))*int64(len(comp)) > 4_000_000 {
			stats.RejectedComponents++
			stats.RejectedArea++
			reject()
			continue
		}
		maxDev := 0.0
		for _, p := range samplesOld {
			best := math.Inf(1)
			for _, f := range newFaces {
				d := pointTriDistanceSq2(p, P[f[0]], P[f[1]], P[f[2]])
				if d < best {
					best = d
				}
				if best <= band*band {
					break
				}
			}
			if math.Sqrt(best) > maxDev {
				maxDev = math.Sqrt(best)
			}
		}
		for _, p := range samplesNew {
			best := math.Inf(1)
			for _, fi := range comp {
				f := F[fi]
				d := pointTriDistanceSq2(p, P[f[0]], P[f[1]], P[f[2]])
				if d < best {
					best = d
				}
				if best <= band*band {
					break
				}
			}
			if math.Sqrt(best) > maxDev {
				maxDev = math.Sqrt(best)
			}
		}
		if !finite(maxDev) || maxDev > band {
			stats.RejectedArea++
			reject()
			continue
		}
		maxPlane = max(maxPlane, 0)
		stats.MaxPlaneError = max(stats.MaxPlaneError, maxPlane)
		stats.MaxChordError = max(stats.MaxChordError, maxDev)
		stats.ReplacedComponents++
		stats.RejectedComponents--
		stats.Holes += len(holes)
		replacedFaces[comp[0]] = true
		for _, fi := range comp[1:] {
			replacedFaces[fi] = true
		}
		repl[comp[0]] = newFaces
		for _, fi := range comp {
			oldK := faceKey3(F[fi])
			activeFaceKeys[oldK]--
			if activeFaceKeys[oldK] <= 0 {
				delete(activeFaceKeys, oldK)
			}
			inPatch[fi] = false
		}
		for _, f := range newFaces {
			activeFaceKeys[faceKey3(f)]++
		}
	}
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
	return out
}

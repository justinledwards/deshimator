package solver

import (
	"math"
	"sort"
)

// CircularFillet is a conservative measured hypothesis, not a recovered CAD
// history. Radii and positions are in normalized solver coordinates.
type CircularFillet struct {
	Center, Axis                                               Vec
	RingRadius, FilletRadius, RingFitError, ProfileMaxResidual float64
	RingVertices, ProfileSamples                               int
	RadialSign                                                 int
	TangentFraction                                            float64
	BandAnchors, BandColumns, BandRows                         int
	Flat                                                       CircularFlatAudit
}
type CircularFilletReport struct {
	PlanarPatches, CircularLoops, ProtectedVertices int
	SkippedBudget                                   int
	Rings                                           []CircularFillet
	Coaxial                                         []CoaxialFillet
	AxisSeeds                                       int
	FlatRequested, FlatTargetMet                    bool
}

type filletEdgeFaces struct{ a, b, count int }

// circularFilletLocks detects complete planar tangent circles with evidence of
// a rounded, not sharp or straight-beveled, adjacent meridian. The first
// conservative experiment locks observed tangent-loop vertices; it does not
// invent an analytic surface or change the source. No global axes required.
func circularFilletLocks(mesh Mesh) ([]bool, CircularFilletReport) {
	return circularFilletLocksMode(mesh, false, math.MaxInt)
}
func circularFilletLocksMode(mesh Mesh, bands bool, maxPins int, expand ...bool) ([]bool, CircularFilletReport) {
	return circularFilletLocksConfigured(mesh, bands, maxPins, len(expand) > 0 && expand[0], 0, 0)
}
func circularFilletLocksConfigured(mesh Mesh, bands bool, maxPins int, expand bool, maxFlat, flatPercent float64, lean ...bool) ([]bool, CircularFilletReport) {
	var report CircularFilletReport
	var seedAxes []CircularFillet
	nv, nf := len(mesh.Position)/3, len(mesh.Index)/3
	locked := make([]bool, nv)
	P := make([]Vec, nv)
	for i := range P {
		copy(P[i][:], mesh.Position[3*i:3*i+3])
	}
	F := make([][3]int, nf)
	N := make([]Vec, nf)
	A := make([]float64, nf)
	edges := make(map[edgeKey]filletEdgeFaces, nf*2)
	adj := make([][]int, nv)
	par := make([]int, nf)
	for i := range F {
		copy(F[i][:], mesh.Index[i*3:i*3+3])
		f := F[i]
		c := cross(sub(P[f[1]], P[f[0]]), sub(P[f[2]], P[f[0]]))
		A[i] = norm(c)
		N[i] = unit(c)
		par[i] = i
		for j, a := range f {
			b := f[(j+1)%3]
			k := edge(a, b)
			e := edges[k]
			if e.count == 0 {
				e.a = i
				adj[a] = append(adj[a], b)
				adj[b] = append(adj[b], a)
			} else if e.count == 1 {
				e.b = i
			}
			e.count++
			edges[k] = e
		}
	}
	find := func(i int) int {
		for par[i] != i {
			par[i] = par[par[i]]
			i = par[i]
		}
		return i
	}
	for _, e := range edges {
		if e.count != 2 || A[e.a] == 0 || A[e.b] == 0 || dot(N[e.a], N[e.b]) < .9999995 {
			continue
		}
		// Neighboring planes must agree at all vertices; the whole component
		// is subsequently checked against a single aggregate plane.
		a, b := find(e.a), find(e.b)
		if a != b {
			if a > b {
				a, b = b, a
			}
			par[b] = a
		}
	}
	groups := map[int][]int{}
	for i := range F {
		groups[find(i)] = append(groups[find(i)], i)
	}
	roots := make([]int, 0, len(groups))
	for k, g := range groups {
		if len(g) >= 12 {
			roots = append(roots, k)
		}
	}
	sort.Ints(roots)
	patchStamp := make([]int, nv)
	for _, root := range roots {
		g := groups[root]
		report.PlanarPatches++
		n := Vec{}
		for _, fi := range g {
			n = add(n, mul(N[fi], A[fi]))
		}
		n = unit(n)
		if norm(n) == 0 {
			continue
		}
		origin := P[F[g[0]][0]]
		d := dot(origin, n)
		next := map[int]int{}
		incoming := map[int]int{}
		outside := map[edgeKey]int{}
		bad := false
		stamp := root + 1
		for _, fi := range g {
			f := F[fi]
			for j, a := range f {
				patchStamp[a] = stamp
				if math.Abs(dot(P[a], n)-d) > 0.0001 {
					bad = true
				}
				b := f[(j+1)%3]
				k := edge(a, b)
				e := edges[k]
				if e.count != 2 {
					bad = true
					continue
				}
				other := e.a
				if other == fi {
					other = e.b
				}
				if find(other) == root {
					continue
				}
				if _, ok := next[a]; ok {
					bad = true
				}
				next[a] = b
				incoming[b]++
				outside[k] = other
			}
		}
		if bad {
			continue
		}
		ids := make([]int, 0, len(next))
		for a := range next {
			if incoming[a] != 1 {
				bad = true
			}
			ids = append(ids, a)
		}
		if bad {
			continue
		}
		sort.Ints(ids)
		seen := map[int]bool{}
		u, v := extrusionFrame(n)
		for _, start := range ids {
			if seen[start] {
				continue
			}
			loop := []int{}
			for a := start; !seen[a]; {
				seen[a] = true
				loop = append(loop, a)
				b, ok := next[a]
				if !ok {
					bad = true
					break
				}
				a = b
			}
			if bad || len(loop) < 16 || next[loop[len(loop)-1]] != start {
				continue
			}
			p2 := make([][2]float64, len(loop))
			for i, a := range loop {
				p2[i] = [2]float64{dot(P[a], u), dot(P[a], v)}
			}
			center, r, err, ok := fitCircle2(p2)
			if !ok || r <= 0 || err > .006*r {
				continue
			}
			// Closed circle, approximately uniform winding; reject partial arc,
			// islands/irregular loops, and poorly sampled polygonal lookalikes.
			turns := 0.
			for i, p := range p2 {
				q := p2[(i+1)%len(p2)]
				x, y := p[0]-center[0], p[1]-center[1]
				X, Y := q[0]-center[0], q[1]-center[1]
				a := math.Atan2(x*Y-y*X, x*X+y*Y)
				if math.Abs(a) > .25 || math.Abs(a) < 1e-7 {
					bad = true
					break
				}
				if turns != 0 && turns*a < 0 {
					bad = true
					break
				}
				turns += a
			}
			if bad || math.Abs(math.Abs(turns)-2*math.Pi) > .02 {
				bad = false
				continue
			}
			report.CircularLoops++
			c := add(add(mul(u, center[0]), mul(v, center[1])), mul(n, d))
			seedAxes = append(seedAxes, CircularFillet{Center: c, Axis: n, RingRadius: r, RingVertices: len(loop)})
			tangent := 0
			for i, a := range loop {
				b := loop[(i+1)%len(loop)]
				dp := dot(n, N[outside[edge(a, b)]])
				if dp > .9659258 && dp < .99999 {
					tangent++
				}
			}
			fraction := float64(tangent) / float64(len(loop))
			if fraction < .80 {
				continue
			}
			// Follow only connected non-cap vertices. A circle tangent to the
			// cap at (q,d)=(0,0) has q²+d²=2 R_f d. A bevel fails this
			// across several distinct profile levels. Check radial sign too.
			type sample struct{ q, h, rf float64 }
			samples := []sample{}
			visited := map[int]bool{}
			frontier := append([]int(nil), loop...)
			for _, a := range loop {
				visited[a] = true
			}
			for hop := 0; hop < 5 && len(frontier) > 0; hop++ {
				newFrontier := []int{}
				for _, a := range frontier {
					for _, b := range adj[a] {
						if visited[b] || patchStamp[b] == stamp {
							continue
						}
						visited[b] = true
						rel := sub(P[b], c)
						h := -dot(rel, n)
						q := norm(add(rel, mul(n, h))) - r
						if h <= .00004*r || h > .65*r || math.Abs(q) > .65*r {
							continue
						}
						rf := (q*q + h*h) / (2 * h)
						if rf > .002*r && rf < .8*r {
							samples = append(samples, sample{q, h, rf})
							newFrontier = append(newFrontier, b)
						}
					}
				}
				frontier = newFrontier
			}
			if len(samples) < len(loop)*2 {
				continue
			}
			radii := make([]float64, len(samples))
			for i, s := range samples {
				radii[i] = s.rf
			}
			sort.Float64s(radii)
			rf := radii[len(radii)/2]
			support, pos, neg, angleMask := 0, 0, 0, uint16(0)
			consistent, eligible := 0, 0
			maxErr := 0.
			for _, s := range samples {
				if math.Abs(s.q) > .18*rf {
					eligible++
					if math.Abs(s.rf-rf) <= .18*rf {
						consistent++
					}
				}
				err := math.Abs(math.Hypot(s.q, s.h-rf) - rf)
				// Only count points consistent with the approximately quarter-
				// circular segment, not continuation onto a parent cylinder.
				if err > max(.025*rf, .00025*r) || s.h > 1.08*rf {
					continue
				}
				if s.q > 0 {
					pos++
				} else {
					neg++
				}
				theta := math.Atan2(math.Abs(s.q), rf-s.h)
				if theta >= .08 && theta < 1.62 {
					angleMask |= 1 << min(15, int(theta/.10))
				}
				support++
				maxErr = max(maxErr, err)
			}
			levels := 0
			for a := angleMask; a != 0; a >>= 1 {
				levels += int(a & 1)
			}
			if support*5 < len(samples)*4 || levels < 3 || max(pos, neg)*10 < support*9 || eligible < len(loop) || consistent*5 < eligible*4 {
				continue
			}
			sign := 1
			if neg > pos {
				sign = -1
			}
			ring := CircularFillet{Center: c, Axis: n, RingRadius: r, FilletRadius: rf, RingFitError: err, ProfileMaxResidual: maxErr, RingVertices: len(loop), ProfileSamples: support, RadialSign: sign, TangentFraction: fraction}
			ring.Flat.Source = capFlatMeasure(P, F, ring)
			ring.Flat.Requested = flatGoal(ring.Flat.Source, maxFlat, flatPercent)
			if report.ProtectedVertices+len(loop) > maxPins {
				report.SkippedBudget++
				report.Rings = append(report.Rings, ring)
				continue
			}
			if bands {
				anchors, cols, rows := circularFilletBandAnchors(P, adj, loop, patchStamp, stamp, c, n, u, v, r, rf, sign, maxPins-report.ProtectedVertices-len(loop), ring.Flat.Requested, len(lean) > 0 && lean[0])
				ring.BandColumns = cols
				ring.BandRows = rows
				for _, a := range anchors {
					if !locked[a] {
						locked[a] = true
						report.ProtectedVertices++
						ring.BandAnchors++
					}
				}
			}
			report.Rings = append(report.Rings, ring)
			for _, a := range loop {
				if !locked[a] {
					locked[a] = true
					report.ProtectedVertices++
				}
			}
		}
	}
	if expand {
		report.AxisSeeds = len(seedAxes)
		// Largest trustworthy seed first on each coaxial family.
		sort.SliceStable(seedAxes, func(i, j int) bool { return seedAxes[i].RingRadius > seedAxes[j].RingRadius })
		report.Coaxial, report.ProtectedVertices = coaxialFillets(P, F, adj, seedAxes, report.Rings, locked, maxPins, maxFlat, flatPercent, len(lean) > 0 && lean[0])
	}
	return locked, report
}

// circularFilletBandAnchors selects source vertices near angularly uniform
// circumferential and meridional stations. It does not fabricate new vertices;
// sparse or incomplete bands are refused. Initial tangent row is deliberately
// closer to the top because horizontal cross-sections are sensitive there.
// This is a structured sampling guard, NOT a guaranteed strip tessellator.
func circularFilletBandAnchors(P []Vec, adj [][]int, loop []int, patches []int, stamp int, c, n, u, v Vec, r, rf float64, sign int, maxAnchors int, maxFlat float64, lean bool) ([]int, int, int) {
	tol := .0015 * r
	radius := max(r, r+float64(sign)*rf)
	cols := int(math.Ceil(math.Pi / math.Acos(1-tol/radius)))
	rows := int(math.Ceil((math.Pi / 2) / (2 * math.Acos(1-min(tol/rf, .95)))))
	cols = max(cols, segmentsForChord(radius, 2*math.Pi, maxFlat))
	rows = max(rows, segmentsForChord(rf, math.Pi/2, maxFlat))
	cols = min(len(loop), max(16, min(256, cols)))
	if lean {
		cols = max(16, cols/3)
	}
	rows = max(3, min(16, rows))
	// A tight whole-mesh budget must not turn pinning into an unreducible mesh.
	rows = min(rows, maxAnchors/12-1)
	if rows < 3 {
		return nil, 0, 0
	}
	cols = min(cols, maxAnchors/(rows+1))
	if cols < 12 {
		return nil, 0, 0
	}
	step := (math.Pi / 2) / float64(rows)
	levels := []float64{step / 3}
	for i := 1; i <= rows; i++ {
		levels = append(levels, step*float64(i))
	}
	type best struct {
		id int
		e  float64
	}
	grid := make([][]best, len(levels))
	for i := range grid {
		grid[i] = make([]best, cols)
		for j := range grid[i] {
			grid[i][j] = best{-1, math.Inf(1)}
		}
	}
	seen := map[int]bool{}
	frontier := append([]int(nil), loop...)
	for _, id := range loop {
		seen[id] = true
	}
	phaseRel := sub(P[loop[0]], c)
	phase := math.Atan2(dot(phaseRel, v), dot(phaseRel, u))
	for hop := 0; hop < 64 && len(frontier) > 0; hop++ {
		next := []int{}
		for _, a := range frontier {
			for _, b := range adj[a] {
				if seen[b] || patches[b] == stamp {
					continue
				}
				seen[b] = true
				rel := sub(P[b], c)
				h := -dot(n, rel)
				q := float64(sign) * (norm(add(rel, mul(n, h))) - r)
				if q < 0 || h <= 0 || h > 1.025*rf || math.Abs(math.Hypot(q, h-rf)-rf) > max(.025*rf, .00025*r) {
					continue
				}
				next = append(next, b)
				theta := math.Atan2(q, rf-h)
				phi := math.Mod(math.Atan2(dot(rel, v), dot(rel, u))-phase+2*math.Pi, 2*math.Pi)
				x := phi * float64(cols) / (2 * math.Pi)
				j := int(math.Round(x)) % cols
				azerr := math.Abs(x - math.Round(x))
				for i, t := range levels {
					d := math.Abs(theta-t) / step
					if d > .35 {
						continue
					}
					e := d*d + azerr*azerr*.25
					if e < grid[i][j].e || (e == grid[i][j].e && b < grid[i][j].id) {
						grid[i][j] = best{b, e}
					}
				}
			}
		}
		frontier = next
	}
	result := []int{}
	goodRows := 0
	for _, row := range grid {
		filled := 0
		for _, b := range row {
			if b.id >= 0 {
				filled++
			}
		}
		if filled*10 < cols*9 {
			continue
		}
		goodRows++
		for _, b := range row {
			if b.id >= 0 {
				result = append(result, b.id)
			}
		}
	}
	if goodRows < 3 {
		return nil, cols, goodRows
	}
	sort.Ints(result)
	return result, cols, goodRows
}

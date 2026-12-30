package solver

import (
	"math"
	"slices"
)

type PlaneRegion struct {
	Normal               Vec
	Offset, Band, MinDot float64
	AreaFraction         float64
}
type SimplifyConfig struct {
	FeatureAngle, FeatureWeight   float64
	Rounds, MaxTriangles          int
	MaxError, MaxEdge, MinDot     float64
	Planes                        []PlaneRegion
	PlanarOnly                    bool
	PlanarPost                    bool
	PlanarReserve                 int
	BoundaryError                 float64 `json:",omitempty"`
	PlanarMaxEdge, PlanarMaxError float64
	Optimal                       bool
	OptimalTrustRel               float64
	LockVertices                  []bool `json:"-"`
	CircularAllocation            bool
	CircularFaceGuards            []circularFaceGuard `json:"-"`
}
type quadric [10]float64

var qi = [10][2]int{{0, 0}, {0, 1}, {0, 2}, {0, 3}, {1, 1}, {1, 2}, {1, 3}, {2, 2}, {2, 3}, {3, 3}}

func qerr(q quadric, p Vec) float64 {
	a := [4]float64{p[0], p[1], p[2], 1}
	v := 0.
	for k, ij := range qi {
		mul := 1.
		if ij[0] != ij[1] {
			mul = 2
		}
		v += q[k] * a[ij[0]] * a[ij[1]] * mul
	}
	return math.Max(0, v)
}
func contains(a []int, b int) bool {
	for _, x := range a {
		if x == b {
			return true
		}
	}
	return false
}
func addUnique(a []int, b int) []int {
	if contains(a, b) {
		return a
	}
	return append(a, b)
}

type edgeKey [2]int

func edge(a, b int) edgeKey {
	if a > b {
		a, b = b, a
	}
	return edgeKey{a, b}
}

type edgeInfo struct {
	key   edgeKey
	count int
}
type candidate struct {
	a, b    int
	p       Vec
	q       quadric
	e       float64
	alt     Vec
	altE    float64
	hasAlt  bool
	optimal bool
}

func Simplify(mesh Mesh, c SimplifyConfig) Mesh {
	stageInc(scSimplify)
	if c.Rounds == 0 {
		c.Rounds = 23
	}
	if c.MaxTriangles == 0 {
		c.MaxTriangles = 3800
	}
	if c.MaxError == 0 {
		c.MaxError = .085
	}
	if c.MaxEdge == 0 {
		c.MaxEdge = 3.5
	}
	if c.MinDot == 0 {
		c.MinDot = .65
	}
	P := make([]Vec, len(mesh.Position)/3)
	for i := range P {
		copy(P[i][:], mesh.Position[i*3:i*3+3])
	}
	F := make([][3]int, len(mesh.Index)/3)
	for i := range F {
		copy(F[i][:], mesh.Index[i*3:i*3+3])
	}
	Q := make([]quadric, len(P))
	collapsed := 0
	var placement *SimplifyPlacementStats
	if c.Optimal {
		placement = &SimplifyPlacementStats{}
	}
	for _, f := range F {
		a, b, c := P[f[0]], P[f[1]], P[f[2]]
		v := cross(sub(b, a), sub(c, a))
		area, n := norm(v)/2, unit(v)
		plane := [4]float64{n[0], n[1], n[2], -dot(n, a)}
		for _, i := range f {
			for j, ix := range qi {
				Q[i][j] += area * plane[ix[0]] * plane[ix[1]]
			}
		}
	}
	if c.FeatureWeight > 0 && c.FeatureAngle > 0 {
		// Crease quadrics constrain vertices to the intersection line of
		// adjacent planes. Scale by edge length squared so constraints do
		// not depend merely on triangle area.
		type faceEdge struct {
			n     Vec
			count int
		}
		edgeFaces := map[edgeKey]faceEdge{}
		addPlane := func(i int, n Vec, p Vec, w float64) {
			pl := [4]float64{n[0], n[1], n[2], -dot(n, p)}
			for j, ij := range qi {
				Q[i][j] += w * pl[ij[0]] * pl[ij[1]]
			}
		}
		for _, f := range F {
			n := unit(cross(sub(P[f[1]], P[f[0]]), sub(P[f[2]], P[f[0]])))
			for j, a := range f {
				b := f[(j+1)%3]
				k := edge(a, b)
				prev := edgeFaces[k]
				if prev.count == 1 && dot(prev.n, n) < math.Cos(c.FeatureAngle*math.Pi/180) {
					u := sub(P[b], P[a])
					l := norm(u)
					if l > 0 {
						w := c.FeatureWeight * l * l
						for _, fn := range []Vec{n, prev.n} {
							v := unit(cross(u, fn))
							addPlane(a, v, P[a], w)
							addPlane(b, v, P[a], w)
						}
					}
				}
				edgeFaces[k] = faceEdge{n, prev.count + 1}
			}
		}
	}
	edges := make([]edgeInfo, 0, len(F)*2)
	lookup := make(map[edgeKey]int, len(F)*2)
	adj, inc := make([][]int, len(P)), make([][]int, len(P))
	adjBacking, incBacking := make([]int, len(P)*8), make([]int, len(P)*8)
	for i := range P {
		adj[i] = adjBacking[i*8 : i*8 : i*8+8]
		inc[i] = incBacking[i*8 : i*8 : i*8+8]
	}
	ext, used := make([]bool, len(P)), make([]bool, len(P))
	var boundaryAdj [][]int
	if c.BoundaryError > 0 {
		boundaryAdj = make([][]int, len(P))
	}
	drop := make([]int, len(P))
	candidates := make([]candidate, 0, len(F)*2)
	order := make([]int, 0, len(F)*2)
	for round := 0; round < c.Rounds && len(F) > c.MaxTriangles; round++ {
		stageInc(scSimplifyRounds)
		edges = edges[:0]
		clear(lookup)
		clear(ext)
		for i := range boundaryAdj {
			boundaryAdj[i] = boundaryAdj[i][:0]
		}
		clear(used)
		for i := range P {
			adj[i] = adj[i][:0]
			inc[i] = inc[i][:0]
			drop[i] = i
		}
		candidates = candidates[:0]
		order = order[:0]
		for i, f := range F {
			for j, a := range f {
				b := f[(j+1)%3]
				k := edge(a, b)
				if at, ok := lookup[k]; ok {
					edges[at].count++
				} else {
					lookup[k] = len(edges)
					edges = append(edges, edgeInfo{k, 1})
				}
				adj[a] = addUnique(adj[a], b)
				adj[b] = addUnique(adj[b], a)
				inc[a] = append(inc[a], i)
			}
		}
		// A vertex belongs to a planar interior only if every incident
		// triangle belongs to the same measured near-planar patch.
		var planeID []int
		if len(c.Planes) > 0 {
			facePlane := make([]int, len(F))
			for i, f := range F {
				n := unit(cross(sub(P[f[1]], P[f[0]]), sub(P[f[2]], P[f[0]])))
				for j, pl := range c.Planes {
					if dot(n, pl.Normal) < pl.MinDot {
						continue
					}
					ok := true
					for _, v := range f {
						if math.Abs(dot(P[v], pl.Normal)-pl.Offset) > pl.Band {
							ok = false
							break
						}
					}
					if ok {
						facePlane[i] = j + 1
						break
					}
				}
			}
			planeID = make([]int, len(P))
			for i, list := range inc {
				if len(list) == 0 {
					continue
				}
				id := facePlane[list[0]]
				if id == 0 {
					continue
				}
				ok := true
				for _, j := range list {
					if facePlane[j] != id {
						ok = false
						break
					}
				}
				if ok {
					planeID[i] = id
				}
			}
		}
		for _, v := range edges {
			if v.count != 2 {
				ext[v.key[0]] = true
				ext[v.key[1]] = true
				if v.count == 1 && len(boundaryAdj) > 0 {
					a, b := v.key[0], v.key[1]
					boundaryAdj[a] = append(boundaryAdj[a], b)
					boundaryAdj[b] = append(boundaryAdj[b], a)
				}
			}
		}

		stageAdd(scSimplifyEdges, int64(len(edges)))
		for _, v := range edges {
			boundary := v.count == 1 && len(boundaryAdj) > 0
			if v.count != 2 && !boundary {
				continue
			}
			a, b := v.key[0], v.key[1]
			if boundary && (len(boundaryAdj[a]) != 2 || len(boundaryAdj[b]) != 2) {
				continue
			}
			planar := len(planeID) > 0 && planeID[a] > 0 && planeID[a] == planeID[b]
			if c.PlanarOnly && !planar {
				continue
			}
			limit, tolerance := c.MaxEdge, c.MaxError
			if planar {
				if c.PlanarMaxEdge > 0 {
					limit = c.PlanarMaxEdge
				}
				if c.PlanarMaxError > 0 {
					tolerance = c.PlanarMaxError
				}
			}
			if (!boundary && (ext[a] || ext[b])) || norm(sub(P[a], P[b])) > limit {
				continue
			}
			common := 0
			for _, i := range adj[a] {
				if contains(adj[b], i) {
					common++
				}
			}
			if (!boundary && common != 2) || (boundary && common != 1) {
				continue
			}
			var q quadric
			for j := range q {
				q[j] = Q[a][j] + Q[b][j]
			}
			mid := mul(add(P[a], P[b]), .5)
			p := P[a]
			e := qerr(q, p)
			if boundary {
				// Collapse only to an existing boundary point, and only when the
				// deleted point is very close to its replacement chord.
				// This preserves sampled extrema and avoids moving a sharp corner.
				next := func(a, b int) int {
					if boundaryAdj[a][0] == b {
						return boundaryAdj[a][1]
					}
					return boundaryAdj[a][0]
				}
				fits := func(keep, drop int) bool {
					j := next(drop, keep)
					if j == keep {
						return false
					}
					a, b := P[keep], P[j]
					d := sub(b, a)
					den := dot(d, d)
					if den < 1e-15 {
						return false
					}
					v := sub(P[drop], a)
					t := max(0., min(1., dot(v, d)/den))
					return norm(sub(v, mul(d, t))) <= c.BoundaryError
				}
				fa, fb := fits(a, b), fits(b, a)
				if !fa && !fb {
					continue
				}
				eb := qerr(q, P[b])
				if !fa || (fb && eb < e) {
					p = P[b]
					e = eb
				}
			} else {
				for _, opt := range [2]Vec{P[b], mid} {
					if x := qerr(q, opt); x < e {
						e = x
						p = opt
					}
				}
			}
			errLimit := tolerance * tolerance * math.Max(1, q[0]+q[4]+q[7])
			alt := Vec{}
			altE := 0.0
			hasAlt, optimal := false, false
			if !boundary && c.Optimal {
				placement.OptimalComputed++
				edgeLen := norm(sub(P[a], P[b]))
				if pOpt, ok := optimalQuadricPoint(q, mid, edgeLen, c.OptimalTrustRel); ok {
					if eOpt, okE := quadricScore(q, pOpt); okE && eOpt <= e && eOpt <= errLimit {
						alt, altE, hasAlt = p, e, e <= errLimit
						p, e, optimal = pOpt, eOpt, true
					} else {
						placement.OptimalFallback++
					}
				} else {
					placement.OptimalFallback++
				}
			}
			if e <= errLimit {
				stageInc(scSimplifyCandidates)
				candidates = append(candidates, candidate{a: a, b: b, p: p, q: q, e: e, alt: alt, altE: altE, hasAlt: hasAlt, optimal: optimal})
			}
		}
		for i := range candidates {
			order = append(order, i)
		}
		// Sort compact integer handles, retaining insertion order on exact ties.
		slices.SortFunc(order, func(i, j int) int {
			a, b := candidates[i].e, candidates[j].e
			if a < b {
				return -1
			}
			if a > b {
				return 1
			}
			return i - j
		})
		change := 0
		facesRemoved := 0
		for _, ci := range order {
			v := candidates[ci]
			a, b, p := v.a, v.b, v.p
			if used[a] || used[b] {
				continue
			}
			// Faces containing both vertices disappear. Other incident faces may not flip.
			checkPoint := func(point Vec) bool {
				ok := true
				check := func(list []int) {
					for _, i := range list {
						stageInc(scSimplifyFaceChecks)
						f := F[i]
						hasA, hasB := false, false
						var old, neu [3]Vec
						for j, k := range f {
							old[j] = P[k]
							neu[j] = P[k]
							if k == a {
								hasA = true
								neu[j] = point
							}
							if k == b {
								hasB = true
								neu[j] = point
							}
						}
						if hasA && hasB {
							continue
						}
						n := cross(sub(neu[1], neu[0]), sub(neu[2], neu[0]))
						o := cross(sub(old[1], old[0]), sub(old[2], old[0]))
						if norm(n) < 1e-7 || dot(unit(n), unit(o)) < c.MinDot {
							ok = false
							return
						}
					}
				}
				check(inc[a])
				if ok {
					check(inc[b])
				}
				return ok
			}
			if !checkPoint(p) {
				if !v.hasAlt || !checkPoint(v.alt) {
					continue
				}
				p = v.alt
				if v.optimal {
					placement.OptimalAlternative++
				}
			} else if v.optimal {
				placement.OptimalUsed++
				edgeLen := norm(sub(P[a], P[b]))
				moveAbs := max(norm(sub(p, P[a])), norm(sub(p, P[b])))
				placement.MaxMoveAbsolute = max(placement.MaxMoveAbsolute, moveAbs)
				if edgeLen > 0 {
					placement.MaxMoveRelative = max(placement.MaxMoveRelative, moveAbs/edgeLen)
				}
			}
			drop[b] = a
			P[a] = p
			Q[a] = v.q
			used[a] = true
			used[b] = true
			for _, i := range adj[a] {
				used[i] = true
			}
			for _, i := range adj[b] {
				used[i] = true
			}
			stageInc(scSimplifyAccepted)
			change++
			collapsed++
			facesRemoved += 2
			if len(boundaryAdj) > 0 && ext[a] && ext[b] {
				facesRemoved--
			}
			if len(F)-facesRemoved <= c.MaxTriangles {
				break
			}
		}
		if change == 0 {
			break
		}
		next := F[:0]
		for _, f := range F {
			for j, i := range f {
				f[j] = drop[i]
			}
			if f[0] != f[1] && f[0] != f[2] && f[1] != f[2] {
				next = append(next, f)
			}
		}
		F = next
	}
	m := compact(P, F)
	m.Grid = mesh.Grid
	m.RollingSlabs = mesh.RollingSlabs
	m.LatticeBytes = mesh.LatticeBytes
	m.Samples = mesh.Samples
	m.Collapsed = collapsed
	if c.Optimal {
		m.Placement = placement
	}
	return m
}

// SimplifyBudget reserves triangles for curved areas, then spends only the
// near-planar region's redundant interior triangles to reach the requested
// global count. The same routine is used on DSH regeneration.
func SimplifyBudget(m Mesh, c SimplifyConfig) Mesh {
	if !c.PlanarPost || len(c.Planes) == 0 {
		return Simplify(m, c)
	}
	base := c
	base.Planes = nil
	base.PlanarPost = false
	base.PlanarOnly = false
	reserve := c.PlanarReserve
	if reserve <= 0 {
		area := 0.
		for _, p := range c.Planes {
			area += p.AreaFraction
		}
		reserve = int(float64(c.MaxTriangles) * min(.2, area*.55))
	}
	reserve = max(2, min(c.MaxTriangles/4, reserve))
	base.MaxTriangles = c.MaxTriangles + reserve
	q := Simplify(m, base)
	post := c
	post.PlanarOnly = true
	post.PlanarPost = false
	post.Rounds = max(post.Rounds, 64)
	r := Simplify(q, post)
	r.PlanarCollapsed = r.Collapsed
	r.Collapsed += q.Collapsed
	return r
}

package solver

import (
	"fmt"
	"math"
	"sort"
)

// revolutionFrame is an axis line in normalized coordinates.
type revolutionFrame struct {
	Axis, U, V, Origin Vec
}

// RevolutionCandidateReport records held-out meridional residuals for model
// ranking. Residuals are measured from deterministic source surface area
// samples to the ideal (profile) surface of revolution, in normalized units.
type RevolutionCandidateReport struct {
	Model       string
	FitResidual float64
	HeldOut     DistStats
	Vertex      DistStats
	Score       float64
	Selected    bool
}

// RevolutionReport is the optional structural report attached to analytic
// revolution builds.
type RevolutionReport struct {
	Model           string
	Axis            Vec
	Origin          Vec
	Closed          bool
	ProfileSegments int
	MeridianSamples int
	AngularSegments int
	Candidates      []RevolutionCandidateReport
}

type revAxesCandidate struct {
	axis Vec
}

// symEigen3 returns eigenvalues and orthonormal eigenvectors (columns) of a
// symmetric 3x3 matrix using cyclic Jacobi rotations.
func symEigen3(m [3][3]float64) ([3]float64, [3]Vec) {
	a := m
	v := [3][3]float64{{1, 0, 0}, {0, 1, 0}, {0, 0, 1}}
	for sweep := 0; sweep < 64; sweep++ {
		off := 0.
		for p := 0; p < 3; p++ {
			for q := p + 1; q < 3; q++ {
				off = max(off, math.Abs(a[p][q]))
			}
		}
		if off < 1e-14 {
			break
		}
		for p := 0; p < 3; p++ {
			for q := p + 1; q < 3; q++ {
				apq := a[p][q]
				if math.Abs(apq) < 1e-18 {
					continue
				}
				theta := .5 * (a[q][q] - a[p][p]) / apq
				t := 1 / (math.Abs(theta) + math.Sqrt(theta*theta+1))
				if theta < 0 {
					t = -t
				}
				c := 1 / math.Sqrt(t*t+1)
				s := t * c
				tau := s / (1 + c)
				h := t * apq
				a[p][p] -= h
				a[q][q] += h
				a[p][q], a[q][p] = 0, 0
				for k := 0; k < 3; k++ {
					if k == p || k == q {
						continue
					}
					g, hh := a[k][p], a[k][q]
					a[k][p] = g - s*(hh+g*tau)
					a[k][q] = hh + s*(g-hh*tau)
					a[p][k], a[q][k] = a[k][p], a[k][q]
				}
				for k := 0; k < 3; k++ {
					g, hh := v[k][p], v[k][q]
					v[k][p] = g - s*(hh+g*tau)
					v[k][q] = hh + s*(g-hh*tau)
				}
			}
		}
	}
	vals := [3]float64{a[0][0], a[1][1], a[2][2]}
	vecs := [3]Vec{
		{v[0][0], v[1][0], v[2][0]},
		{v[0][1], v[1][1], v[2][1]},
		{v[0][2], v[1][2], v[2][2]},
	}
	return vals, vecs
}

func canonicalDirection(v Vec) (Vec, bool) {
	n := norm(v)
	if n < .5 || !finite(n) {
		return Vec{}, false
	}
	v = mul(v, 1/n)
	for k := 0; k < 3; k++ {
		if math.Abs(v[k]) > 1e-9 {
			if v[k] < 0 {
				v = mul(v, -1)
			}
			break
		}
	}
	return v, true
}

// revolutionAxes proposes rotation-axis directions from symmetric second
// moments. For an axisymmetric surface the true axis is an eigenvector of
// both the area-weighted normal tensor and the area/vertex covariance
// tensors. Spheres and isotropic shapes yield arbitrary candidate axes, which
// are later checked by held-out residuals instead of trusting the axis.
func revolutionAxes(s Scan) ([]Vec, Vec) {
	tris := triangleList(s.Position, s.Index)
	totalArea := 0.
	var centroid Vec
	var normalTensor [3][3]float64
	m := meshFromScan(s)
	for i := 0; i < len(s.Index); i += 3 {
		a := Vec{s.Position[3*s.Index[i]], s.Position[3*s.Index[i]+1], s.Position[3*s.Index[i]+2]}
		b := Vec{s.Position[3*s.Index[i+1]], s.Position[3*s.Index[i+1]+1], s.Position[3*s.Index[i+1]+2]}
		c := Vec{s.Position[3*s.Index[i+2]], s.Position[3*s.Index[i+2]+1], s.Position[3*s.Index[i+2]+2]}
		w := cross(sub(b, a), sub(c, a))
		area := norm(w) / 2
		if area <= 1e-15 {
			continue
		}
		nrm := unit(w)
		cent := mul(add(add(a, b), c), 1./3)
		totalArea += area
		centroid = add(centroid, mul(cent, area))
		for r := 0; r < 3; r++ {
			for c2 := 0; c2 < 3; c2++ {
				normalTensor[r][c2] += area * nrm[r] * nrm[c2]
			}
		}
	}
	if totalArea <= 0 {
		return nil, Vec{}
	}
	centroid = mul(centroid, 1/totalArea)
	var faceCov [3][3]float64
	// Area-weighted face-centroid covariance.
	for _, t := range tris {
		w := cross(sub(t.b, t.a), sub(t.c, t.a))
		area := norm(w) / 2
		if area <= 1e-15 {
			continue
		}
		d := sub(t.center, centroid)
		for r := 0; r < 3; r++ {
			for c2 := 0; c2 < 3; c2++ {
				faceCov[r][c2] += area * d[r] * d[c2]
			}
		}
	}
	// Unweighted referenced-vertex covariance (different weighting breaks
	// coincidental degeneracies between area tensors).
	used := make([]bool, len(s.Position)/3)
	for _, id := range s.Index {
		if id >= 0 && id < len(used) {
			used[id] = true
		}
	}
	var mean Vec
	nv := 0
	for i, ok := range used {
		if !ok {
			continue
		}
		mean = add(mean, Vec{s.Position[3*i], s.Position[3*i+1], s.Position[3*i+2]})
		nv++
	}
	var vertCov [3][3]float64
	if nv > 0 {
		mean = mul(mean, 1/float64(nv))
		for i, ok := range used {
			if !ok {
				continue
			}
			d := sub(Vec{s.Position[3*i], s.Position[3*i+1], s.Position[3*i+2]}, mean)
			for r := 0; r < 3; r++ {
				for c2 := 0; c2 < 3; c2++ {
					vertCov[r][c2] += d[r] * d[c2]
				}
			}
		}
	}
	// Unit-normal unweighted tensor as another orientation signal.
	var unitNormTensor [3][3]float64
	for i := 0; i < len(s.Index); i += 3 {
		a := Vec{s.Position[3*s.Index[i]], s.Position[3*s.Index[i]+1], s.Position[3*s.Index[i]+2]}
		b := Vec{s.Position[3*s.Index[i+1]], s.Position[3*s.Index[i+1]+1], s.Position[3*s.Index[i+1]+2]}
		c := Vec{s.Position[3*s.Index[i+2]], s.Position[3*s.Index[i+2]+1], s.Position[3*s.Index[i+2]+2]}
		w := cross(sub(b, a), sub(c, a))
		if norm(w) <= 1e-15 {
			continue
		}
		nrm := unit(w)
		for r := 0; r < 3; r++ {
			for c2 := 0; c2 < 3; c2++ {
				unitNormTensor[r][c2] += nrm[r] * nrm[c2]
			}
		}
	}
	_ = m
	type scoredAxis struct {
		v     Vec
		score float64
	}
	var scored []scoredAxis
	add := func(v Vec, score float64) {
		q, ok := canonicalDirection(v)
		if !ok {
			return
		}
		for i, e := range scored {
			if dot(q, e.v) > 1-1e-10 {
				if score > e.score {
					scored[i].score = score
				}
				return
			}
		}
		scored = append(scored, scoredAxis{q, score})
	}
	for _, tensor := range [][3][3]float64{normalTensor, unitNormTensor, faceCov, vertCov} {
		vals, vecs := symEigen3(tensor)
		trace := math.Abs(vals[0]) + math.Abs(vals[1]) + math.Abs(vals[2])
		if trace <= 1e-18 {
			continue
		}
		order := []int{0, 1, 2}
		distinct := func(i int) float64 {
			d := math.Inf(1)
			for j := 0; j < 3; j++ {
				if j != i {
					d = min(d, math.Abs(vals[i]-vals[j]))
				}
			}
			if math.IsInf(d, 1) {
				return 0
			}
			return d / trace
		}
		sort.SliceStable(order, func(a, b int) bool { return distinct(order[a]) > distinct(order[b]) })
		for _, idx := range order {
			add(vecs[idx], distinct(idx))
		}
	}
	// Safety fallback if all tensors are degenerate/zero: fixed directions.
	for _, v := range []Vec{{1, 0, 0}, {0, 1, 0}, {0, 0, 1}, unit(Vec{1, 2, 3}), unit(Vec{-2, 1, 4}), unit(Vec{3, -4, 2})} {
		add(v, 0)
	}
	sort.SliceStable(scored, func(i, j int) bool {
		if scored[i].score != scored[j].score {
			return scored[i].score > scored[j].score
		}
		for k := 0; k < 3; k++ {
			if scored[i].v[k] != scored[j].v[k] {
				return scored[i].v[k] < scored[j].v[k]
			}
		}
		return false
	})
	out := make([]Vec, len(scored))
	for i, e := range scored {
		out[i] = e.v
	}
	return out, centroid
}

// revolutionFrameFor constructs a deterministic frame whose U points at the
// first off-axis vertex so the meridian cut tends to follow a mesh spoke.
func revolutionFrameFor(s Scan, axis Vec, centroid Vec) (revolutionFrame, error) {
	u0, v0 := extrusionFrame(axis)
	u, v := u0, v0
	// Align U with the largest-radius early vertex's angular projection.
	bestR := -1.
	var chosen Vec
	for i := 0; i < len(s.Position)/3; i++ {
		p := Vec{s.Position[3*i], s.Position[3*i+1], s.Position[3*i+2]}
		q := sub(p, centroid)
		z := dot(q, axis)
		perp := sub(q, mul(axis, z))
		r := norm(perp)
		if r > bestR+1e-12 {
			bestR = r
			chosen = perp
		}
	}
	if bestR > 1e-9 {
		u = unit(chosen)
		v = unit(cross(axis, u))
		if norm(v) < .5 {
			u, v = u0, v0
		}
	}
	return revolutionFrame{Axis: axis, U: u, V: v, Origin: centroid}, nil
}

type revNodeKey struct {
	kind, a, b int
}

// extractMeridian intersects the mesh with the half-plane (r>=0, v=0) through
// the rotation axis and returns an ordered (z,r) profile polyline. Mesh edges
// are cached so shared triangle intersections weld exactly.
func extractMeridian(s Scan, fr revolutionFrame, eps float64) ([][2]float64, bool, error) {
	axis, u, v, origin := fr.Axis, fr.U, fr.V, fr.Origin
	nodes := map[revNodeKey]int{}
	coords := [][2]float64{}
	addNode := func(key revNodeKey, p Vec) int {
		if id, ok := nodes[key]; ok {
			return id
		}
		id := len(coords)
		nodes[key] = id
		z := dot(sub(p, origin), axis)
		r := dot(sub(p, origin), u)
		if math.Abs(r) <= eps {
			r = 0
		}
		coords = append(coords, [2]float64{z, r})
		return id
	}
	vertexNode := func(i int) int {
		p := Vec{s.Position[3*i], s.Position[3*i+1], s.Position[3*i+2]}
		return addNode(revNodeKey{kind: 0, a: i}, p)
	}
	edgeNode := func(i, j int, di, dj float64) int {
		a, b := i, j
		da, db := di, dj
		if a > b {
			a, b = b, a
			da, db = db, da
		}
		key := revNodeKey{kind: 1, a: a, b: b}
		if id, ok := nodes[key]; ok {
			return id
		}
		pa := Vec{s.Position[3*a], s.Position[3*a+1], s.Position[3*a+2]}
		pb := Vec{s.Position[3*b], s.Position[3*b+1], s.Position[3*b+2]}
		t := da / (da - db)
		p := add(pa, mul(sub(pb, pa), t))
		return addNode(key, p)
	}
	type revSeg struct{ a, b int }
	segments := map[[2]int]bool{}
	addSeg := func(a, b int) {
		if a == b {
			return
		}
		if a > b {
			a, b = b, a
		}
		segments[[2]int{a, b}] = true
	}
	for fi := 0; fi < len(s.Index); fi += 3 {
		var ids [3]int
		var p [3]Vec
		var d [3]float64
		for k := 0; k < 3; k++ {
			ids[k] = s.Index[fi+k]
			p[k] = Vec{s.Position[3*ids[k]], s.Position[3*ids[k]+1], s.Position[3*ids[k]+2]}
			d[k] = dot(sub(p[k], origin), v)
		}
		var sign [3]int
		for k := 0; k < 3; k++ {
			if d[k] > eps {
				sign[k] = 1
			} else if d[k] < -eps {
				sign[k] = -1
			} else {
				sign[k] = 0
			}
		}
		nzero, npos, nneg := 0, 0, 0
		for k := 0; k < 3; k++ {
			switch sign[k] {
			case 0:
				nzero++
			case 1:
				npos++
			case -1:
				nneg++
			}
		}
		if npos == 3 || nneg == 3 || nzero == 3 {
			continue
		}
		var pts []int
		if nzero == 2 {
			for k := 0; k < 3; k++ {
				if sign[k] == 0 {
					pts = append(pts, vertexNode(ids[k]))
				}
			}
		} else if nzero == 1 {
			if npos > 0 && nneg > 0 {
				zidx, a1, a2 := -1, -1, -1
				for k := 0; k < 3; k++ {
					if sign[k] == 0 {
						zidx = k
					} else if a1 < 0 {
						a1 = k
					} else {
						a2 = k
					}
				}
				pts = append(pts, vertexNode(ids[zidx]), edgeNode(ids[a1], ids[a2], d[a1], d[a2]))
			} else {
				continue
			}
		} else {
			if npos == 0 || nneg == 0 {
				continue
			}
			// one vertex on each side of the plane and the third opposite:
			// crossings occur on the two mixed-sign edges.
			for k := 0; k < 3; k++ {
				j := (k + 1) % 3
				if sign[k]*sign[j] < 0 {
					pts = append(pts, edgeNode(ids[k], ids[j], d[k], d[j]))
				}
			}
		}
		if len(pts) == 2 && pts[0] != pts[1] {
			addSeg(pts[0], pts[1])
		}
	}
	if len(segments) == 0 {
		return nil, false, fmt.Errorf("rotation-axis meridian plane did not intersect the surface")
	}
	// Clip each segment to the r>=0 half-plane and weld clipping points on
	// the axis deterministically.
	type clippedSeg struct{ a, b int }
	var csegs []clippedSeg
	for seg := range segments {
		a, b := coords[seg[0]], coords[seg[1]]
		ra, rb := a[1], b[1]
		if ra < -eps && rb < -eps {
			continue
		}
		if ra < -eps || rb < -eps {
			t := ra / (ra - rb)
			zc := a[0] + t*(b[0]-a[0])
			key := revNodeKey{kind: 2, a: int(math.Round(zc / max(eps, 1e-7))), b: 0}
			id, ok := nodes[key]
			if !ok {
				id = len(coords)
				nodes[key] = id
				coords = append(coords, [2]float64{zc, 0})
			}
			pos := seg[0]
			if ra < -eps {
				pos = seg[1]
			}
			if id != pos {
				if id < pos {
					csegs = append(csegs, clippedSeg{id, pos})
				} else {
					csegs = append(csegs, clippedSeg{pos, id})
				}
			}
			continue
		}
		csegs = append(csegs, clippedSeg{seg[0], seg[1]})
	}
	if len(csegs) == 0 {
		return nil, false, fmt.Errorf("meridian profile lies off the r>=0 half-plane")
	}
	adj := map[int][]int{}
	for _, e := range csegs {
		if e.a == e.b {
			continue
		}
		adj[e.a] = append(adj[e.a], e.b)
		adj[e.b] = append(adj[e.b], e.a)
	}
	if len(adj) == 0 {
		return nil, false, fmt.Errorf("empty meridian profile")
	}
	// Remove duplicate adjacency entries.
	for k, list := range adj {
		sort.Ints(list)
		uniq := list[:0]
		for _, x := range list {
			if len(uniq) == 0 || uniq[len(uniq)-1] != x {
				uniq = append(uniq, x)
			}
		}
		adj[k] = uniq
	}
	// Find connected components; only one meridian profile is supported.
	seen := map[int]bool{}
	var comps [][]int
	for id := range adj {
		if seen[id] {
			continue
		}
		var stack []int
		stack = append(stack, id)
		seen[id] = true
		var comp []int
		for len(stack) > 0 {
			cur := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			comp = append(comp, cur)
			for _, nb := range adj[cur] {
				if !seen[nb] {
					seen[nb] = true
					stack = append(stack, nb)
				}
			}
		}
		comps = append(comps, comp)
	}
	if len(comps) != 1 {
		return nil, false, fmt.Errorf("multiple meridian profiles are not supported")
	}
	deg1 := []int{}
	for id := range adj {
		d := len(adj[id])
		if d == 1 {
			deg1 = append(deg1, id)
		} else if d != 2 {
			return nil, false, fmt.Errorf("meridian profile has a branch or singularity")
		}
	}
	// Deterministic node order helper.
	lessNode := func(a, b int) bool {
		if coords[a][0] != coords[b][0] {
			return coords[a][0] < coords[b][0]
		}
		if coords[a][1] != coords[b][1] {
			return coords[a][1] < coords[b][1]
		}
		return a < b
	}
	sort.Slice(deg1, func(i, j int) bool { return lessNode(deg1[i], deg1[j]) })
	var order []int
	closed := false
	if len(deg1) == 2 {
		cur := deg1[0]
		prev := -1
		for {
			order = append(order, cur)
			next := -1
			for _, nb := range adj[cur] {
				if nb != prev {
					next = nb
					break
				}
			}
			if next < 0 {
				break
			}
			prev, cur = cur, next
			if cur == deg1[1] {
				order = append(order, cur)
				break
			}
			if len(order) > len(adj)+2 {
				return nil, false, fmt.Errorf("meridian profile trace did not terminate")
			}
		}
		if len(order) != len(adj) || order[len(order)-1] != deg1[1] {
			return nil, false, fmt.Errorf("incomplete meridian profile trace")
		}
	} else if len(deg1) == 0 {
		closed = true
		// Start at deterministic extreme node.
		start := -1
		for id := range adj {
			if start < 0 || lessNode(id, start) {
				start = id
			}
		}
		cur, prev := start, -1
		for {
			order = append(order, cur)
			var next int = -1
			for _, nb := range adj[cur] {
				if nb != prev {
					next = nb
					break
				}
			}
			if next < 0 {
				return nil, false, fmt.Errorf("broken meridian loop")
			}
			prev, cur = cur, next
			if cur == start {
				break
			}
			if len(order) > len(adj) {
				return nil, false, fmt.Errorf("meridian loop trace did not close")
			}
		}
		if len(order) < 3 {
			return nil, false, fmt.Errorf("degenerate meridian loop")
		}
	} else {
		return nil, false, fmt.Errorf("open meridian profile has %d endpoints", len(deg1))
	}
	pts := make([][2]float64, len(order))
	for i, id := range order {
		pts[i] = coords[id]
		if math.Abs(pts[i][1]) <= eps {
			pts[i][1] = 0
		}
	}
	// Remove consecutive duplicate points.
	clean := make([][2]float64, 0, len(pts))
	for _, p := range pts {
		if len(clean) > 0 {
			q := clean[len(clean)-1]
			if math.Abs(p[0]-q[0]) <= eps*0.01 && math.Abs(p[1]-q[1]) <= eps*0.01 {
				continue
			}
		}
		clean = append(clean, p)
	}
	if !closed {
		// For an open profile from a closed solid, both endpoints must touch
		// the rotation axis. Anything else is an open shell or unsupported.
		axisTol := max(1e-5, eps*10)
		if math.Abs(clean[0][1]) > axisTol || math.Abs(clean[len(clean)-1][1]) > axisTol {
			return nil, false, fmt.Errorf("open meridian profile endpoints do not lie on the rotation axis")
		}
		clean[0][1] = 0
		clean[len(clean)-1][1] = 0
	}
	if len(clean) < (map[bool]int{true: 3, false: 2}[closed]) {
		return nil, false, fmt.Errorf("too few meridian profile samples")
	}
	return clean, closed, nil
}

func circleFitAlgebraic(pts [][2]float64) (center [2]float64, radius float64, ok bool) {
	if len(pts) < 5 {
		return
	}
	n := float64(len(pts))
	for _, p := range pts {
		center[0] += p[0] / n
		center[1] += p[1] / n
	}
	var xx, xy, yy, bx, by, mean float64
	for _, p := range pts {
		x, y := p[0]-center[0], p[1]-center[1]
		mean += (x*x + y*y) / n
	}
	for _, p := range pts {
		x, y := p[0]-center[0], p[1]-center[1]
		z := (x*x + y*y - mean) / 2
		xx += x * x
		xy += x * y
		yy += y * y
		bx += x * z
		by += y * z
	}
	det := xx*yy - xy*xy
	if det <= 1e-18*(xx*yy+1) {
		return
	}
	dx, dy := (yy*bx-xy*by)/det, (xx*by-xy*bx)/det
	center[0] += dx
	center[1] += dy
	r2 := mean + dx*dx + dy*dy
	if r2 <= 0 || !finite(r2) {
		return
	}
	radius = math.Sqrt(r2)
	ok = true
	return
}

func fitSphereProfile(pts [][2]float64) (centerZ, radius float64, ok bool) {
	// Minimize sum (r^2 + z^2 - A z - B)^2 with A=2*centerZ,
	// B=radius^2-centerZ^2; every meridian sphere point satisfies this.
	var szz, sz, sy, szy, n float64
	for _, p := range pts {
		z, r := p[0], p[1]
		y := z*z + r*r
		szz += z * z
		sz += z
		n++
		sy += y
		szy += z * y
	}
	det := szz*n - sz*sz
	if math.Abs(det) <= 1e-18*float64(len(pts)+1) {
		return
	}
	A := (szy*n - sz*sy) / det
	B := (szz*sy - sz*szy) / det
	centerZ = A / 2
	rad2 := B + centerZ*centerZ
	if rad2 <= 1e-16 || !finite(rad2) {
		return
	}
	radius = math.Sqrt(rad2)
	ok = finite(centerZ) && radius > 0
	return
}

func fitTorusProfile(pts [][2]float64) (centerZ, major, minor float64, ok bool) {
	c, r, good := circleFitAlgebraic(pts)
	if !good {
		return
	}
	centerZ, major, minor = c[0], c[1], r
	if minor <= 0 || major <= minor || !finite(major) || !finite(minor) || !finite(centerZ) {
		return 0, 0, 0, false
	}
	return centerZ, major, minor, true
}

func fitFrustumProfile(pts [][2]float64) (kind string, zlo, zhi, rlo, rhi float64, ok bool) {
	if len(pts) < 2 {
		return
	}
	zlo, zhi = math.Inf(1), math.Inf(-1)
	for _, p := range pts {
		zlo = min(zlo, p[0])
		zhi = max(zhi, p[0])
	}
	h := zhi - zlo
	if h <= 1e-8 || !finite(h) {
		return
	}
	tolZ := max(1e-5, h*2e-5)
	for _, p := range pts {
		if math.Abs(p[0]-zlo) <= tolZ {
			rlo = max(rlo, p[1])
		}
		if math.Abs(p[0]-zhi) <= tolZ {
			rhi = max(rhi, p[1])
		}
	}
	scale := max(1., max(rlo, rhi))
	if rlo <= 1e-9*scale {
		rlo = 0
	}
	if rhi <= 1e-9*scale {
		rhi = 0
	}
	if rlo == 0 && rhi == 0 {
		return
	}
	if rlo > 0 && rhi > 0 {
		if math.Abs(rlo-rhi) <= 1e-9*scale {
			avg := (rlo + rhi) / 2
			rlo, rhi = avg, avg
			kind = "cylinder"
		} else {
			kind = "frustum"
		}
	} else {
		kind = "cone"
	}
	ok = true
	return
}

// fitSplineProfile adaptively fits C0 cubic Hermite spans to the ordered
// meridian points. A span is split at the worst parametric residual until the
// declared fit tolerance is met. Straight collinear spans stay exact lines.
func fitSplineProfile(pts [][2]float64, closed bool, fitTol float64) ([]RevolutionSegment, float64, error) {
	if closed {
		if len(pts) < 3 {
			return nil, 0, fmt.Errorf("closed spline profile needs at least 3 samples")
		}
	} else {
		if len(pts) < 2 {
			return nil, 0, fmt.Errorf("open spline profile needs at least 2 samples")
		}
	}
	work := make([][2]float64, 0, len(pts)+1)
	for _, p := range pts {
		if len(work) > 0 {
			q := work[len(work)-1]
			if math.Abs(p[0]-q[0]) <= 1e-12 && math.Abs(p[1]-q[1]) <= 1e-12 {
				continue
			}
		}
		work = append(work, p)
	}
	if closed {
		if len(work) > 1 {
			first, last := work[0], work[len(work)-1]
			if math.Abs(first[0]-last[0]) <= 1e-8 && math.Abs(first[1]-last[1]) <= 1e-8 {
				work = work[:len(work)-1]
			}
		}
		if len(work) < 3 {
			return nil, 0, fmt.Errorf("degenerate closed spline profile")
		}
		if !closed {
			// unreachable
		}
	} else {
		work[0][1] = 0
		work[len(work)-1][1] = 0
	}
	total := len(work)
	if closed {
		total++ // repeat first point to close chord parameterization
	}
	P := make([][2]float64, total)
	for i := 0; i < len(work); i++ {
		P[i] = work[i]
	}
	if closed {
		P[total-1] = P[0]
	}
	s := make([]float64, total)
	for i := 1; i < total; i++ {
		s[i] = s[i-1] + math.Hypot(P[i][0]-P[i-1][0], P[i][1]-P[i-1][1])
	}
	if s[total-1] <= 1e-9 {
		return nil, 0, fmt.Errorf("degenerate zero-length spline profile")
	}
	var segs []RevolutionSegment
	maxFit := 0.
	const maxSegments = 512
	hermite := func(seg RevolutionSegment, u float64) [2]float64 {
		u2 := u * u
		u3 := u2 * u
		h00 := 2*u3 - 3*u2 + 1
		h10 := u3 - 2*u2 + u
		h01 := -2*u3 + 3*u2
		h11 := u3 - u2
		return [2]float64{
			h00*seg.P0[0] + h10*seg.M0[0] + h01*seg.P1[0] + h11*seg.M1[0],
			h00*seg.P0[1] + h10*seg.M0[1] + h01*seg.P1[1] + h11*seg.M1[1],
		}
	}
	var fitSpan func(i, j int) error
	fitSpan = func(i, j int) error {
		if len(segs) >= maxSegments {
			return fmt.Errorf("revolution spline exceeds %d segments", maxSegments)
		}
		p0, p1 := P[i], P[j]
		den := s[j] - s[i]
		if den <= 1e-12 {
			return nil
		}
		xy := [2]float64{p1[0] - p0[0], p1[1] - p0[1]}
		// Collinear span: exact line with Hermite derivatives equal to chord.
		maxPerp := 0.
		cl := math.Hypot(xy[0], xy[1])
		if cl > 1e-12 {
			for k := i + 1; k < j; k++ {
				cr := math.Abs((P[k][0]-p0[0])*xy[1]-(P[k][1]-p0[1])*xy[0]) / cl
				maxPerp = max(maxPerp, cr)
			}
		}
		if j-i <= 1 || (cl > 1e-12 && maxPerp <= max(1e-10, fitTol*1e-4)) {
			seg := RevolutionSegment{P0: p0, P1: p1, M0: xy, M1: xy}
			segs = append(segs, seg)
			return nil
		}
		var A00, A01, A11, bx0, bx1, by0, by1 float64
		for k := i + 1; k < j; k++ {
			u := (s[k] - s[i]) / den
			u2 := u * u
			u3 := u2 * u
			h00 := 2*u3 - 3*u2 + 1
			h10 := u3 - 2*u2 + u
			h01 := -2*u3 + 3*u2
			h11 := u3 - u2
			a, b := h10, h11
			rx := P[k][0] - h00*p0[0] - h01*p1[0]
			ry := P[k][1] - h00*p0[1] - h01*p1[1]
			A00 += a * a
			A01 += a * b
			A11 += b * b
			bx0 += a * rx
			bx1 += b * rx
			by0 += a * ry
			by1 += b * ry
		}
		det := A00*A11 - A01*A01
		var m0, m1 [2]float64
		if math.Abs(det) <= 1e-20*(A00*A11+1) {
			m0, m1 = xy, xy
		} else {
			m0[0] = (A11*bx0 - A01*bx1) / det
			m1[0] = (A00*bx1 - A01*bx0) / det
			m0[1] = (A11*by0 - A01*by1) / det
			m1[1] = (A00*by1 - A01*by0) / det
			if !finite(m0[0]) || !finite(m0[1]) || !finite(m1[0]) || !finite(m1[1]) {
				m0, m1 = xy, xy
			}
		}
		seg := RevolutionSegment{P0: p0, P1: p1, M0: m0, M1: m1}
		worst, worstK := 0., -1
		for k := i + 1; k < j; k++ {
			u := (s[k] - s[i]) / den
			q := hermite(seg, u)
			e := math.Hypot(q[0]-P[k][0], q[1]-P[k][1])
			if e > worst {
				worst = e
				split := k
				if split <= i {
					split = i + 1
				}
				if split >= j {
					split = j - 1
				}
				worstK = split
			}
		}
		// Check interior points along each source chord as well. Without this,
		// a free cubic can pass through sparse vertices while looping away
		// from the actual meridian polyline between them.
		for k := i; k < j; k++ {
			for _, frac := range []float64{.25, .5, .75} {
				ss := s[k] + frac*(s[k+1]-s[k])
				u := (ss - s[i]) / den
				q := hermite(seg, u)
				src := [2]float64{
					P[k][0] + frac*(P[k+1][0]-P[k][0]),
					P[k][1] + frac*(P[k+1][1]-P[k][1]),
				}
				e := math.Hypot(q[0]-src[0], q[1]-src[1])
				if e > worst {
					worst = e
					split := k
					if frac > .5 {
						split = k + 1
					}
					if split <= i {
						split = i + 1
					}
					if split >= j {
						split = j - 1
					}
					worstK = split
				}
			}
		}
		maxFit = max(maxFit, worst)
		if worst <= fitTol {
			segs = append(segs, seg)
			return nil
		}
		split := worstK
		if split <= i || split >= j {
			split = (i + j) / 2
		}
		if split <= i || split >= j {
			segs = append(segs, seg)
			return nil
		}
		if err := fitSpan(i, split); err != nil {
			return err
		}
		return fitSpan(split, j)
	}
	if err := fitSpan(0, total-1); err != nil {
		return nil, 0, err
	}
	// Ensure exact endpoint continuity and, for open curves, exact axis
	// endpoints. The fit endpoints already come from P, but copy explicitly.
	for i := range segs {
		if i > 0 {
			segs[i].P0 = segs[i-1].P1
		}
	}
	if !closed {
		segs[0].P0[1] = 0
		segs[len(segs)-1].P1[1] = 0
	}
	return segs, maxFit, nil
}

func modelRecipeFromProfile(kind string, closed bool, pts [][2]float64, fitTol float64) (RevolutionRecipe, float64, error) {
	r := RevolutionRecipe{Model: kind, Closed: closed}
	switch kind {
	case "sphere":
		if closed {
			return r, 0, fmt.Errorf("sphere profile must be open")
		}
		cz, rad, ok := fitSphereProfile(pts)
		if !ok {
			return r, 0, fmt.Errorf("sphere fit failed")
		}
		r.CenterZ, r.Radius = cz, rad
		maxErr := 0.
		for _, p := range pts {
			maxErr = max(maxErr, math.Abs(math.Hypot(p[0]-cz, p[1])-rad))
		}
		return r, maxErr, nil
	case "torus":
		if !closed {
			return r, 0, fmt.Errorf("torus profile must be closed")
		}
		cz, major, minor, ok := fitTorusProfile(pts)
		if !ok {
			return r, 0, fmt.Errorf("torus fit failed")
		}
		r.CenterZ, r.MajorRadius, r.MinorRadius = cz, major, minor
		maxErr := 0.
		for _, p := range pts {
			maxErr = max(maxErr, math.Abs(math.Hypot(p[0]-cz, p[1]-major)-minor))
		}
		return r, maxErr, nil
	case "cylinder", "cone", "frustum":
		if closed {
			return r, 0, fmt.Errorf("frustum profile must be open")
		}
		k, zlo, zhi, rlo, rhi, ok := fitFrustumProfile(pts)
		if !ok || k != kind {
			return r, 0, fmt.Errorf("%s fit failed", kind)
		}
		r.ZLo, r.ZHi, r.RadiusLo, r.RadiusHi = zlo, zhi, rlo, rhi
		poly, _, _ := revolutionProfile(RevolutionRecipe{Model: kind, ZLo: zlo, ZHi: zhi, RadiusLo: rlo, RadiusHi: rhi})
		maxErr := 0.
		for _, p := range pts {
			maxErr = max(maxErr, distanceToPolyline2(p, poly, false))
		}
		return r, maxErr, nil
	case "spline":
		segs, _, err := fitSplineProfile(pts, closed, fitTol)
		if err != nil {
			return r, 0, err
		}
		r.Segments = segs
		r.Closed = closed
		r.ProfileTolerance = max(1e-5, fitTol)
		// Measure actual sampled profile residual to the meridian samples.
		eval, _, err := revolutionProfile(r)
		if err != nil {
			return r, 0, err
		}
		maxErr := 0.
		for _, p := range pts {
			maxErr = max(maxErr, distanceToPolyline2(p, eval, closed))
		}
		return r, maxErr, nil
	}
	return r, 0, fmt.Errorf("unknown model kind")
}

func distanceToSegment2(p, a, b [2]float64) float64 {
	vx, vy := b[0]-a[0], b[1]-a[1]
	den := vx*vx + vy*vy
	t := 0.
	if den > 0 {
		t = ((p[0]-a[0])*vx + (p[1]-a[1])*vy) / den
		t = max(0., min(1., t))
	}
	qx, qy := a[0]+t*vx, a[1]+t*vy
	return math.Hypot(p[0]-qx, p[1]-qy)
}

func distanceToPolyline2(p [2]float64, poly [][2]float64, closed bool) float64 {
	if len(poly) == 0 {
		return math.Inf(1)
	}
	best := math.Inf(1)
	n := len(poly)
	segs := n - 1
	if closed {
		segs = n
	}
	for i := 0; i < segs; i++ {
		a, b := poly[i], poly[(i+1)%n]
		best = min(best, distanceToSegment2(p, a, b))
	}
	return best
}

// revolutionModelDistance returns the exact distance from a (z,r) point in
// the half-plane to the ideal revolution profile of the recipe.
func revolutionModelDistance(r RevolutionRecipe, p [2]float64, evalTol float64) float64 {
	switch r.Model {
	case "sphere":
		return math.Abs(math.Hypot(p[0]-r.CenterZ, p[1]) - r.Radius)
	case "torus":
		return math.Abs(math.Hypot(p[0]-r.CenterZ, p[1]-r.MajorRadius) - r.MinorRadius)
	case "cylinder", "cone", "frustum":
		poly := [][2]float64{{r.ZLo, 0}}
		if r.RadiusLo > 0 {
			poly = append(poly, [2]float64{r.ZLo, r.RadiusLo})
		}
		if r.RadiusHi > 0 {
			poly = append(poly, [2]float64{r.ZHi, r.RadiusHi}, [2]float64{r.ZHi, 0})
		} else {
			poly = append(poly, [2]float64{r.ZHi, 0})
		}
		return distanceToPolyline2(p, poly, false)
	case "spline":
		rr := r
		rr.ProfileTolerance = evalTol
		poly, _, err := revolutionProfile(rr)
		if err != nil || len(poly) == 0 {
			return math.Inf(1)
		}
		return distanceToPolyline2(p, poly, r.Closed)
	}
	return math.Inf(1)
}

// revolutionDistanceFunc prepares the profile once and returns a distance
// evaluator; this avoids re-flattening a spline for every sampled point.
func revolutionDistanceFunc(r RevolutionRecipe, evalTol float64) func([2]float64) float64 {
	if r.Model == "spline" {
		rr := r
		rr.ProfileTolerance = evalTol
		poly, _, err := revolutionProfile(rr)
		if err != nil || len(poly) == 0 {
			return func([2]float64) float64 { return math.Inf(1) }
		}
		closed := r.Closed
		return func(p [2]float64) float64 { return distanceToPolyline2(p, poly, closed) }
	}
	return func(p [2]float64) float64 { return revolutionModelDistance(r, p, evalTol) }
}

func projectToMeridian(fr revolutionFrame, p Vec) [2]float64 {
	q := sub(p, fr.Origin)
	z := dot(q, fr.Axis)
	perp := sub(q, mul(fr.Axis, z))
	return [2]float64{z, norm(perp)}
}

// fitRevolutionModels builds and ranks primitive and spline candidates for a
// candidate axis. It returns the ranked candidates and the selected recipe.
func fitRevolutionModels(s Scan, fr revolutionFrame, meridian [][2]float64, closed bool, tolerance float64, report *RevolutionReport) (RevolutionRecipe, []RevolutionCandidateReport, error) {
	if tolerance <= 0 || !finite(tolerance) {
		return RevolutionRecipe{}, nil, fmt.Errorf("invalid revolution tolerance")
	}
	fitTol := max(tolerance*.12, 1e-5)
	samples := areaPoints(triangleList(s.Position, s.Index), 1024, 911)
	projected := make([][2]float64, len(samples))
	for i, sp := range samples {
		projected[i] = projectToMeridian(fr, sp.p)
	}
	used := make([]bool, len(s.Position)/3)
	for _, id := range s.Index {
		if id >= 0 && id < len(used) {
			used[id] = true
		}
	}
	var vertexMeridian [][2]float64
	for i, ok := range used {
		if ok {
			vertexMeridian = append(vertexMeridian, projectToMeridian(fr, Vec{s.Position[3*i], s.Position[3*i+1], s.Position[3*i+2]}))
		}
	}
	var cands []RevolutionCandidateReport
	var recipes []RevolutionRecipe
	try := func(kind string) {
		r, fitErr, err := modelRecipeFromProfile(kind, closed, meridian, fitTol)
		if err != nil {
			return
		}
		r.Axis, r.U, r.V, r.Origin = fr.Axis, fr.U, fr.V, fr.Origin
		evalTol := max(1e-5, tolerance*.01)
		dist := revolutionDistanceFunc(r, evalTol)
		d := make([]float64, len(projected))
		for i, p := range projected {
			d[i] = dist(p)
		}
		st := stats(d)
		tier := 0.
		if kind == "spline" {
			tier = 1.
		}
		// Held-out residual is primary; the spline pays a compactness
		// preference of 0.35*tolerance so an exact analytic primitive wins
		// over a spline that merely splits the source tessellation error.
		score := st.P95 + .05*st.Max + tolerance*.35*tier
		cands = append(cands, RevolutionCandidateReport{Model: kind, FitResidual: fitErr, HeldOut: st, Score: score})
		recipes = append(recipes, r)
	}
	try("sphere")
	if closed {
		try("torus")
	} else {
		// Determine which frustum subtype the meridian supports, then test it.
		if _, _, _, _, _, ok := fitFrustumProfile(meridian); ok {
			if k, _, _, _, _, _ := fitFrustumProfile(meridian); k != "" {
				try(k)
			}
		}
	}
	try("spline")
	if len(cands) == 0 {
		return RevolutionRecipe{}, nil, fmt.Errorf("no revolution profile model could be fitted")
	}
	// Rank by held-out residual with a small preference for simpler analytic
	// primitives. A spline must beat a primitive by a clear residual margin.
	order := make([]int, len(cands))
	for i := range order {
		order[i] = i
	}
	sort.SliceStable(order, func(a, b int) bool {
		if cands[order[a]].Score != cands[order[b]].Score {
			return cands[order[a]].Score < cands[order[b]].Score
		}
		return cands[order[a]].Model < cands[order[b]].Model
	})
	ranked := make([]RevolutionCandidateReport, 0, len(cands))
	rankedRecipes := make([]RevolutionRecipe, 0, len(cands))
	for _, idx := range order {
		ranked = append(ranked, cands[idx])
		rankedRecipes = append(rankedRecipes, recipes[idx])
	}
	ranked[0].Selected = true
	// Axisymmetry check over every referenced source vertex, computed once
	// for the selected model (cheap compared with per-model re-evaluation).
	{
		evalTol := max(1e-5, tolerance*.01)
		dist := revolutionDistanceFunc(rankedRecipes[0], evalTol)
		vd := make([]float64, len(vertexMeridian))
		for i, p := range vertexMeridian {
			vd[i] = dist(p)
		}
		ranked[0].Vertex = stats(vd)
	}
	if report != nil {
		report.Candidates = ranked
		report.Model = ranked[0].Model
		report.Closed = closed
		report.MeridianSamples = len(meridian)
		report.ProfileSegments = 1
		if ranked[0].Model == "spline" {
			report.ProfileSegments = len(rankedRecipes[0].Segments)
		}
	}
	return rankedRecipes[0], ranked, nil
}

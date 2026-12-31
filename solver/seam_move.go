package solver

import (
	"math"
	"slices"
	"sort"
)

type seamMove struct {
	v, w  int
	p, q  Vec
	delta int
	dist  float64
	pairs []FoldPair
}

// Keep the original BVH immutable. Each modified facet is tested separately
// so a stale bounding box cannot hide a new intersection.
func (m *seamState) neighbors(b Box, ignore []int) []int {
	stageInc(scSeamNeighborCalls)
	for j := range 3 {
		b.Lo[j] -= m.near
		b.Hi[j] += m.near
	}
	var out []int
	var visit func(n *node)
	visit = func(n *node) {
		if n == nil || !overlap(b, n.box) {
			return
		}
		stageInc(scSeamNeighborVisits)
		if n.left != nil {
			visit(n.left)
			visit(n.right)
			return
		}
		for _, i := range n.triangles {
			stageInc(scSeamNeighborTriTests)
			if !m.changed[i] && overlap(b, m.t.t[i].box) && !slices.Contains(ignore, i) {
				out = append(out, i)
			}
		}
	}
	visit(m.t.root)
	for i := range m.changed {
		stageInc(scSeamNeighborTriTests)
		if overlap(b, m.t.t[i].box) && !slices.Contains(ignore, i) {
			out = append(out, i)
		}
	}
	sort.Ints(out)
	stageAdd(scSeamNeighborResults, int64(len(out)))
	return out
}

func seamOutside(p FoldPair, faces []int) bool {
	return !slices.Contains(faces, p.A) && !slices.Contains(faces, p.B)
}

func (m *seamState) affected(v, w int) []int {
	if w < 0 {
		return m.star[v]
	}
	a := slices.Clone(m.star[v])
	for _, j := range m.star[w] {
		if !slices.Contains(a, j) {
			a = append(a, j)
		}
	}
	return a
}

func (m *seamState) bound(v int, p Vec) float64 {
	if v < 0 {
		return 0
	}
	orig := Vec(m.orig[3*v : 3*v+3])
	dist := norm(sub(orig, p))
	if dist > m.domain(v).limit {
		return math.Inf(1)
	}
	for _, i := range m.star[v] {
		for _, u := range m.t.t[i].ids {
			if u != v && dist > 0.45*norm(sub(orig, Vec(m.orig[3*u:3*u+3]))) {
				return math.Inf(1)
			}
		}
	}
	return dist
}

// Proposals are provisional. Require a strict subset of the incident
// conflicts and a decrease in the energy of severely reversed dihedrals.
// Never rotate an initially unfolded triangle by more than 60 degrees.
func (m *seamState) attempt(v, w int, p, q Vec, pairs []FoldPair) seamMove {
	stageInc(scSeamAttemptCalls)
	m.attempts++
	dist := max(m.bound(v, p), m.bound(w, q))
	if dist == 0 || dist > m.limit {
		stageInc(scSeamAttemptRejected)
		return seamMove{}
	}
	star := m.affected(v, w)
	allow := 0
	for _, pr := range pairs {
		if !seamOutside(pr, star) {
			allow++
		}
	}
	if allow == 0 {
		stageInc(scSeamAttemptRejected)
		return seamMove{}
	}
	stageAdd(scSeamStarTriangles, int64(len(star)))
	tris := make([]tri, len(star))
	orig := m.point(v)
	copy(m.pos[v*3:], p[:])
	defer copy(m.pos[v*3:], orig[:])
	if w >= 0 {
		other := m.point(w)
		copy(m.pos[w*3:], q[:])
		defer copy(m.pos[w*3:], other[:])
	}
	gain := 0.
	for k, i := range star {
		old := m.t.t[i]
		f := m.face(old.ids)
		if smallArea(seamCross(f), m.areaFloor) {
			return seamMove{}
		}
		folded := false
		for l, u := range old.ids {
			j, _ := m.across(u, old.ids[(l+1)%3])
			if j < 0 {
				return seamMove{}
			}
			if seamBend(old, m.t.t[j]) > 0 {
				folded = true
			}
		}
		if !folded && dot(unit(seamCross(f)), unit(seamCross(old))) < .5 {
			return seamMove{}
		}
		tris[k] = f
	}
	var out []FoldPair
	for k, i := range star {
		a := tris[k]
		old := m.t.t[i]
		for l, j := range star[:k] {
			if kind := seamCheck(a, tris[l], m.near); kind != "" {
				out = append(out, FoldPair{min(i, j), max(i, j), kind})
			}
		}
		for _, j := range m.neighbors(a.box, star) {
			x := m.t.t[j]
			if x.a == p || x.b == p || x.c == p || w >= 0 && (x.a == q || x.b == q || x.c == q) {
				return seamMove{}
			}
			if kind := seamCheck(a, x, m.near); kind != "" {
				out = append(out, FoldPair{min(i, j), max(i, j), kind})
			}
		}
		if len(out) >= allow {
			return seamMove{}
		}
		for l, u := range a.ids {
			j, _ := m.across(u, a.ids[(l+1)%3])
			if j < 0 {
				return seamMove{}
			}
			other := m.t.t[j]
			before := seamBend(old, other)
			if h := slices.Index(star, j); h >= 0 {
				if j < i {
					continue
				}
				other = tris[h]
			}
			after := seamBend(a, other)
			if before < .01 && after > .16 {
				return seamMove{}
			}
			gain += before - after
		}
	}
	for _, pr := range out {
		if !slices.Contains(pairs, pr) {
			return seamMove{}
		}
	}
	if gain < 1e-5 {
		return seamMove{}
	}
	return seamMove{v, w, p, q, allow - len(out), dist, out}
}

// Project the apex onto a small positive altitude in the neighboring
// tangent frame. Split the shift with the closest endpoint as a second
// proposal. All candidates are tested AFTER rounding to STL precision.
func (m *seamState) best(i int, pairs []FoldPair) seamMove {
	stageInc(scSeamBestCalls)
	f := m.t.t[i]
	var normals []Vec
	n := unit(seamCross(f))
	avg := Vec{}
	for k := range 3 {
		j, _ := m.across(f.ids[k], f.ids[(k+1)%3])
		if j < 0 {
			return seamMove{}
		}
		adj := unit(seamCross(m.t.t[j]))
		avg = add(avg, adj)
		if dot(adj, n) < -0.25 {
			normals = append(normals, adj)
		}
	}
	if len(normals) == 0 {
		return seamMove{}
	}
	normals = append(normals, unit(avg), mul(n, -1))
	best := seamMove{}
	for k, v := range f.ids {
		a, b := m.point(f.ids[(k+1)%3]), m.point(f.ids[(k+2)%3])
		p := m.point(v)
		e := unit(sub(b, a))
		limit := m.domain(v).limit
		if norm(cross(e, sub(p, a))) > limit*1.5 {
			continue
		}
		if len(m.star[v]) > 96 {
			continue
		}
		for _, target := range normals {
			d := unit(cross(target, e))
			h := dot(d, sub(p, a))
			for _, frac := range []float64{0.04, 0.1, 0.2, 0.4, 0.6} {
				shift := mul(d, -h+limit*frac)
				for _, ratio := range []float64{1, 0.5} {
					if m.attempts >= seamTrials {
						return best
					}
					w := -1
					q := m.round(v, add(p, mul(shift, ratio)))
					var r Vec
					if ratio != 1 {
						w = f.ids[(k+1)%3]
						if norm(sub(p, b)) < norm(sub(p, a)) {
							w = f.ids[(k+2)%3]
						}
						if len(m.star[w]) > 96 {
							continue
						}
						r = m.round(w, add(m.point(w), mul(shift, ratio-1)))
					}
					g := m.attempt(v, w, q, r, pairs)
					if g.delta > best.delta || g.delta > 0 && g.delta == best.delta && g.dist < best.dist {
						best = g
					}
				}
			}
		}
	}
	return best
}

func (m *seamState) round(v int, q Vec) Vec {
	p := m.point(v)
	box := m.domain(v).box
	for l, x := range q {
		lo, hi := box.Lo[l], box.Hi[l]
		q[l] = max(lo, min(hi, float64(float32(x))))
		if p[l] == lo || p[l] == hi {
			q[l] = p[l]
		}
	}
	return q
}

func (m *seamState) movePass(pairs []FoldPair, propose func(int, []FoldPair) seamMove) ([]FoldPair, int) {
	stageInc(scSeamMovePasses)
	count := 0
	halo := m.halo(pairs)
	stageAdd(scSeamHaloFaces, int64(len(halo)))
	for _, i := range halo {
		g := propose(i, pairs)
		if m.attempts >= seamTrials {
			break
		}
		if g.delta == 0 {
			continue
		}
		copy(m.pos[3*g.v:], g.p[:])
		if g.w >= 0 {
			copy(m.pos[3*g.w:], g.q[:])
		}
		star := m.affected(g.v, g.w)
		for _, j := range star {
			m.t.t[j] = m.face(m.t.t[j].ids)
			m.changed[j] = true
		}
		next := pairs[:0]
		for _, p := range pairs {
			if seamOutside(p, star) {
				next = append(next, p)
			}
		}
		pairs = append(next, g.pairs...)
		stageInc(scSeamMoveSteps)
		count++
	}
	return pairs, count
}

// A row of nearly collinear folds may have contradictory adjacent
// normals. Once projection stalls, probe the normal plane of the long
// edge. Moving both supports together can clear a strip where moving
// only its apex would introduce a different crossing. This is proposal
// generation only: attempt still enforces the full one-ring checks,
// strict conflict reduction and cumulative bounds after STL rounding.
func (m *seamState) stripMove(i int, pairs []FoldPair) seamMove {
	f := m.t.t[i]
	longest := 0.
	var a, b, v int
	folded := false
	for k, u := range f.ids {
		w := f.ids[(k+1)%3]
		j, _ := m.across(u, w)
		if j < 0 || len(m.star[u]) > 96 {
			return seamMove{}
		}
		if seamBend(f, m.t.t[j]) > 0 {
			folded = true
		}
		if l := norm(sub(m.point(u), m.point(w))); l > longest {
			a, b, v = u, w, f.ids[(k+2)%3]
			longest = l
		}
	}
	limit := m.domain(v).limit
	if !folded || longest == 0 || norm(seamCross(f)) > 1.5*limit*longest {
		return seamMove{}
	}
	n := unit(seamCross(f))
	tangent := unit(cross(n, sub(m.point(b), m.point(a))))
	best := seamMove{}
	for _, frac := range []float64{.02, .08, .25, .5} {
		for _, d := range [8]Vec{tangent, n, add(tangent, n), sub(tangent, n), mul(tangent, -1), mul(n, -1), sub(n, tangent), mul(add(n, tangent), -1)} {
			shift := mul(unit(d), frac*limit)
			for _, ids := range [4][2]int{{v, -1}, {a, -1}, {b, -1}, {a, b}} {
				if m.attempts >= seamTrials {
					return best
				}
				x, y := ids[0], ids[1]
				p := m.round(x, add(m.point(x), shift))
				q := Vec{}
				if y >= 0 {
					q = m.round(y, add(m.point(y), shift))
				}
				g := m.attempt(x, y, p, q, pairs)
				if g.delta > best.delta || g.delta > 0 && g.delta == best.delta && g.dist < best.dist {
					best = g
				}
			}
		}
		if best.delta == len(pairs) {
			break
		}
	}
	return best
}

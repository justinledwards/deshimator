package solver

import "math"

// VertexEvent is a discrete curvature extremum, not a CAD operation.
// Defect is the angle deficit in radians. Turn sums oriented edge turns.
// Both are dimensionless. The graph retains the exact welded index.
type VertexEvent struct {
	Vertex       int
	Point        Vec
	Kind         string
	Defect, Turn float64
}

// Look for signed Gaussian curvature extrema on closed, consistently
// oriented one-rings. Reject contacts with multiple independent fans.
func vertexEvents(s Scan) []VertexEvent {
	type wedge struct {
		a, b   int
		normal Vec
	}
	rings := make([][]wedge, len(s.Position)/3)
	p := func(i int) Vec { return patchPoint(s.Position, i) }
	for j := 0; j < len(s.Index); j += 3 {
		f := [3]int(s.Index[j : j+3])
		n := unit(cross(sub(p(f[1]), p(f[0])), sub(p(f[2]), p(f[0]))))
		for k, id := range f {
			rings[id] = append(rings[id], wedge{f[(k+1)%3], f[(k+2)%3], n})
		}
	}
	scores := make([]float64, len(rings))
	turns := make([]float64, len(rings))
	for i, ws := range rings {
		if len(ws) < 3 || len(ws) > 256 {
			continue
		}
		next := make(map[int]int, len(ws))
		for j, w := range ws {
			next[w.a] = j
		}
		if len(next) != len(ws) {
			continue
		}
		defect, turn := 2*math.Pi, 0.
		id := 0
		ok := true
		for k := range ws {
			w := ws[id]
			a, b := sub(p(w.a), p(i)), sub(p(w.b), p(i))
			if norm(w.normal) < .9 || w.a == w.b {
				ok = false
				break
			}
			defect -= math.Atan2(norm(cross(a, b)), dot(a, b))
			var found bool
			id, found = next[w.b]
			if !found || (id == 0) != (k == len(ws)-1) {
				ok = false
				break
			}
			n := ws[id].normal
			turn += math.Atan2(dot(unit(b), cross(n, w.normal)), dot(n, w.normal))
		}
		if ok {
			scores[i] = defect
			turns[i] = turn
		}
	}
	var events []VertexEvent
	for i, d := range scores {
		if math.Abs(d) < 1e-4 {
			continue
		}
		stronger := false
		for _, w := range rings[i] {
			other := scores[w.a]
			if other*d <= 0 {
				continue
			}
			gap := math.Abs(other) - math.Abs(d)
			if gap > 1e-10 || math.Abs(gap) <= 1e-10 && w.a < i {
				stronger = true
				break
			}
		}
		if stronger {
			continue
		}
		kind := "convex-apex"
		if d < 0 {
			kind = "saddle"
		} else if turns[i] < 0 {
			kind = "concave-trough"
		}
		events = append(events, VertexEvent{i, p(i), kind, d, turns[i]})
	}
	return events
}

// TransitionProposal describes one supported interpretation of a band.
// ParentPoint + t*Direction is the extrapolated *untrimmed* intersection.
// The construction intent cannot be inferred from geometry alone.
type TransitionProposal struct {
	Kind                                string
	Region                              int
	Parents, ContactSeams               [2]int
	ParentPoint, Direction              Vec
	Radius, ContactError, ContactLength float64
}

func (g PatchGraph) proposeTransitions() []TransitionProposal {
	type contact struct{ id, parent int }
	contacts := make([][]contact, len(g.Regions))
	for i, s := range g.Seams {
		if s.Curve != "line" || s.Regions[1] < 0 || s.Length == 0 {
			continue
		}
		for k, id := range s.Regions {
			j := s.Regions[1-k]
			if g.Regions[j].Model == "plane" {
				contacts[id] = append(contacts[id], contact{i, j})
			}
		}
	}
	var result []TransitionProposal
	for id, r := range g.Regions {
		cs := contacts[id]
		if len(cs) < 2 || len(cs) > 32 || (r.Model != "plane" && r.Model != "cylinder") {
			continue
		}
		f := r.Hypotheses[0]
		for i, x := range cs {
			for _, y := range cs[i+1:] {
				if x.parent == y.parent {
					continue
				}
				a, b := g.Regions[x.parent].Hypotheses[0], g.Regions[y.parent].Hypotheses[0]
				dir := cross(a.Axis, b.Axis)
				d2 := dot(dir, dir)
				if d2 < .04 {
					continue
				}
				// Closest point on the common supporting line to the origin.
				center := mul(add(mul(cross(b.Axis, dir), dot(a.Axis, a.Origin)), mul(cross(dir, a.Axis), dot(b.Axis, b.Origin))), 1/d2)
				dir = unit(dir)
				s, t := g.Seams[x.id], g.Seams[y.id]
				span := func(q PatchSeam) (float64, float64) {
					u, v := dot(dir, q.Controls[0]), dot(dir, q.Controls[1])
					return min(u, v), max(u, v)
				}
				l, h := span(s)
				lo, hi := span(t)
				common := min(h, hi) - max(l, lo)
				if common < .65*min(s.Length, t.Length) || (h-l) < .999*s.Length || (hi-lo) < .999*t.Length {
					continue
				}
				q := TransitionProposal{Region: id, Parents: [2]int{x.parent, y.parent}, ContactSeams: [2]int{x.id, y.id}, ParentPoint: center, Direction: dir, ContactLength: common}
				if r.Model == "plane" {
					// The intervening plane must truncate the corner. A parallel
					// offset, or a broad end face between two sides, is insufficient.
					ca, cb, ab := dot(f.Axis, a.Axis), dot(f.Axis, b.Axis), dot(a.Axis, b.Axis)
					if min(ca-cb*ab, cb-ca*ab) < .03 || max(ca, cb) > .997 || math.Abs(dot(f.Axis, dir)) > .002 {
						continue
					}
					if r.AreaFraction >= min(g.Regions[x.parent].AreaFraction, g.Regions[y.parent].AreaFraction) {
						continue
					}
					setback := math.Abs(dot(f.Axis, sub(center, f.Origin)))
					if setback < .0001 || setback > .4*common {
						continue
					}
					q.Kind = "chamfer-candidate"
					q.ContactError = max(s.MaxError, t.MaxError, f.MaxError, a.MaxError, b.MaxError)
				} else {
					if math.Abs(dot(dir, f.Axis)) < .99999 || min(s.MeanNormalDot, t.MeanNormalDot) < .97 {
						continue
					}
					// Test both predicted tangency lines, including axis offset.
					side := 1.
					if f.NormalAgreement < 0 {
						side = -1
					}
					for j, seam := range [2]PatchSeam{s, t} {
						parent := [2]SurfaceFit{a, b}[j]
						contactPoint := add(f.Origin, mul(parent.Axis, side*f.Radius))
						q.ContactError = max(q.ContactError, math.Abs(dot(parent.Axis, sub(contactPoint, parent.Origin))))
						for _, v := range seam.Controls {
							q.ContactError = max(q.ContactError, norm(cross(sub(v, contactPoint), dir)))
						}
					}
					if q.ContactError > max(.0001, .004*f.Radius) {
						continue
					}
					q.Kind = "constant-radius-fillet-candidate"
					q.Radius = f.Radius
				}
				result = append(result, q)
			}
		}
	}
	return result
}

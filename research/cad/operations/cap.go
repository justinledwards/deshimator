package operations

import (
	"math"
	"slices"
	"sort"
)

// A rounded edge occasionally fragments into several regions after
// quantization. Project the uninterrupted supports of a convex rim only
// when an independently measured blind aperture fixes its inside. Still
// require the draft, transition and base tests in discoverRaised.
func projectCap(reg map[int]Region, pts []V, vertices map[int][]int, hole Cut) *Cut {
	r := reg[hole.Plane]
	if r.Model == nil || r.Area <= 0 || len(hole.Corners) < 3 {
		return nil
	}
	cap := plane(r)
	o := r.Model.Origin
	u, v := basis(cap.N)
	type support struct {
		id    int
		angle float64
		plane Plane
	}
	var supports []support
	for _, i := range r.Neighbors {
		q := reg[i]
		if q.Surface != "plane" || q.Model == nil || slices.Contains(hole.Walls, i) || q.Area < r.Area*.02 {
			continue
		}
		f := plane(q)
		if math.Abs(dot(cap.N, f.N)) > .35 {
			continue
		}
		if dot(o, f.N) > f.D {
			f.N = mul(f.N, -1)
			f.D = -f.D
		}
		maxOff := math.Inf(-1)
		for _, j := range vertices[r.ID] {
			maxOff = math.Max(maxOff, dot(f.N, pts[j])-f.D)
		}
		if math.Abs(maxOff) > math.Sqrt(r.Area)*.001 {
			continue
		}
		supports = append(supports, support{i, math.Atan2(dot(f.N, v), dot(f.N, u)), f})
	}
	if len(supports) < 3 || len(supports) > 12 {
		return nil
	}
	sort.Slice(supports, func(i, j int) bool { return supports[i].angle < supports[j].angle })
	out := &Cut{Plane: r.ID, Role: "outer", Reason: "virtual sharp support polygon, corner treatment uncertain"}
	area := 0.
	for i, a := range supports {
		c := supports[(i+1)%len(supports)]
		q, ok := intersect3(cap, a.plane, c.plane)
		if !ok {
			return nil
		}
		for _, p := range supports {
			if dot(q, p.plane.N) > p.plane.D+math.Sqrt(r.Area)*1e-6 {
				return nil
			}
		}
		out.Corners = append(out.Corners, q)
		out.Walls = append(out.Walls, a.id)
	}
	for i, a := range out.Corners {
		area += dot(cap.N, cross(sub(a, o), sub(out.Corners[(i+1)%len(supports)], o)))
	}
	projected := math.Abs(area * .5)
	if projected < .995*(r.Area+hole.Area) || projected > 1.08*(r.Area+hole.Area) {
		return nil
	}
	return out
}

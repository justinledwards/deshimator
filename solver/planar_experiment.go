package solver

import "math"

// PlaneRegionDistances samples both the flat cap and the curved transition
// independently (area-weighted) instead of hiding local error in whole-model P95.
func PlaneRegionDistances(src Scan, m Mesh, n Vec, offset, band float64) map[string]DistStats {
	s, d := makeTree(src.Position, src.Index), makeTree(m.Position, m.Index)
	out := map[string]DistStats{}
	for _, task := range []struct {
		name     string
		from, to *tree
	}{{"source", s, d}, {"reverse", d, s}} {
		for _, cap := range []bool{true, false} {
			name := task.name + "-rim"
			if cap {
				name = task.name + "-cap"
			}
			var ts []tri
			for _, t := range task.from.t {
				if math.Abs(dot(t.center, n)-offset) > band {
					continue
				}
				normal := unit(cross(sub(t.b, t.a), sub(t.c, t.a)))
				isCap := dot(normal, n) > .93
				if isCap == cap {
					ts = append(ts, t)
				}
			}
			if len(ts) == 0 {
				continue
			}
			points := areaPoints(ts, 10000, 9871)
			ds := make([]float64, len(points))
			for i, q := range points {
				ds[i] = task.to.distance(q.p)
			}
			out[name] = stats(ds)
		}
	}
	return out
}

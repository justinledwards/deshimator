package solver

import (
	"math"
	"sort"
)

// ResidualAudit uses a separate set of area probes. The sign is that
// of (output - source) dotted with the nearest oriented source face.
// At a sharp crease this is local evidence only, not a winding test.
// Do not cancel opposing lobes when measuring error.
type ResidualAudit struct {
	Samples, Inward, Outward                    int
	InwardP95, OutwardP95, AbsoluteP99, Maximum float64
}

func auditResiduals(src, dst *tree, scale float64) ResidualAudit {
	points := areaPoints(dst.t, 4096, 53003)
	all := make([]float64, 0, len(points))
	var inside, outside []float64
	for _, q := range points {
		d, i := src.nearestFace(q.p)
		if i < 0 {
			continue
		}
		t := src.t[i]
		d *= scale
		all = append(all, d)
		s := dot(sub(q.p, t.a), cross(sub(t.b, t.a), sub(t.c, t.a)))
		if s > 0 {
			outside = append(outside, d)
		} else if s < 0 {
			inside = append(inside, d)
		}
	}
	sort.Float64s(all)
	if len(all) == 0 {
		return ResidualAudit{}
	}
	return ResidualAudit{Samples: len(all), Inward: len(inside), Outward: len(outside), InwardP95: stats(inside).P95, OutwardP95: stats(outside).P95, AbsoluteP99: all[int(math.Floor(.99*float64(len(all)-1)))], Maximum: all[len(all)-1]}
}

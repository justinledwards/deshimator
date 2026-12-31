package operations

import (
	"math"
	"sort"
)

// Once the underside of the roof has been recovered as an independent
// support, locate the shared concave junction rounds that could not be
// recognized from fragmented adjacent classifier regions alone.
func discoverRoofJunctions(roof []RoofPlate, enclosures []Enclosure, reg map[int]Region, diag float64) []RoofPlate {
	for i := range roof {
		p := &roof[i]
		if !p.Valid {
			continue
		}
		var e *Enclosure
		for k := range enclosures {
			if enclosures[k].CeilingPlane == p.CeilingPlane && enclosures[k].Valid {
				e = &enclosures[k]
				break
			}
		}
		if e == nil {
			continue
		}
		type candidate struct {
			region, wall            int
			r, roofError, wallError float64
		}
		var cs []candidate
		for id, r := range reg {
			if r.Surface != "cylinder" || r.Model == nil || r.Model.Radius <= 0 || r.Area < diag*diag*.00015 {
				continue
			}
			R := r.Model.Radius
			d := unit(r.Model.Axis)
			o := r.Model.Origin
			if R < diag*.0008 || R > diag*.04 || math.Abs(dot(d, p.TopNormal)) > .01 {
				continue
			}
			roofE := math.Abs(math.Abs(dot(o, p.TopNormal)-p.BottomOffset) - R)
			if roofE > diag*.0004 {
				continue
			}
			best := math.Inf(1)
			wall := -1
			for _, g := range e.OuterPlaneGroups {
				for _, j := range g {
					s := reg[j]
					if s.Model == nil || s.Surface != "plane" {
						continue
					}
					w := plane(s)
					if math.Abs(dot(w.N, d)) > .01 {
						continue
					}
					err := math.Abs(math.Abs(dot(w.N, o)-w.D) - R)
					if err < best {
						best = err
						wall = j
					}
				}
			}
			if wall >= 0 && best < diag*.00005 {
				cs = append(cs, candidate{id, wall, R, roofE, best})
			}
		}
		if len(cs) < 2 {
			continue
		}
		var radii []float64
		for _, c := range cs {
			radii = append(radii, c.r)
		}
		med := median(radii)
		var accepted []float64
		for _, c := range cs {
			if math.Abs(c.r-med) < diag*.00012 {
				accepted = append(accepted, c.r)
				p.JunctionRegions = append(p.JunctionRegions, c.region)
			}
		}
		if len(accepted) >= 2 {
			p.JunctionRadius = median(accepted)
			sort.Ints(p.JunctionRegions)
		}
	}
	return roof
}

package solver

import (
	"math"
	"sort"
)

// DetectPlanarRegions finds area-dominant near-planar surfaces in the
// measurement mesh. It never replaces a patch with an ideal mathematical
// plane: the plane is only a constraint used to allocate triangle density.
func DetectPlanarRegions(s Scan, band, minFraction, minDot float64) []PlaneRegion {
	if band <= 0 {
		band = .2
	}
	if minFraction <= 0 {
		minFraction = .005
	}
	if minDot <= 0 {
		minDot = .97
	}
	type face struct {
		center, normal Vec
		area           float64
	}
	faces := make([]face, 0, len(s.Index)/3)
	total := 0.
	for _, t := range triangleList(s.Position, s.Index) {
		v := cross(sub(t.b, t.a), sub(t.c, t.a))
		a := norm(v) / 2
		if a < 1e-10 {
			continue
		}
		faces = append(faces, face{t.center, unit(v), a})
		total += a
	}
	type key [4]int
	type aggregate struct {
		area           float64
		normal, center Vec
	}
	bins := map[key]aggregate{}
	for _, f := range faces {
		k := key{int(math.Round(f.normal[0] * 20)), int(math.Round(f.normal[1] * 20)), int(math.Round(f.normal[2] * 20)), 0}
		n := unit(Vec{float64(k[0]), float64(k[1]), float64(k[2])})
		k[3] = int(math.Round(dot(n, f.center) / (band * 2)))
		v := bins[k]
		v.area += f.area
		v.normal = add(v.normal, mul(f.normal, f.area))
		v.center = add(v.center, mul(f.center, f.area))
		bins[k] = v
	}
	keys := make([]key, 0, len(bins))
	for k, v := range bins {
		if v.area >= total*minFraction*.12 {
			keys = append(keys, k)
		}
	}
	sort.Slice(keys, func(i, j int) bool {
		a, b := bins[keys[i]], bins[keys[j]]
		if a.area != b.area {
			return a.area > b.area
		}
		for k := 0; k < 4; k++ {
			if keys[i][k] != keys[j][k] {
				return keys[i][k] < keys[j][k]
			}
		}
		return false
	})
	var out []PlaneRegion
	for _, k := range keys[:min(len(keys), 48)] {
		v := bins[k]
		n := unit(v.normal)
		d := dot(n, mul(v.center, 1/v.area))
		var a float64
		for pass := 0; pass < 3; pass++ {
			sumN, sumP := Vec{}, Vec{}
			a = 0
			for _, f := range faces {
				if dot(f.normal, n) < minDot || math.Abs(dot(f.center, n)-d) > band*1.5 {
					continue
				}
				sumN = add(sumN, mul(f.normal, f.area))
				sumP = add(sumP, mul(f.center, f.area))
				a += f.area
			}
			if a <= 0 {
				break
			}
			n = unit(sumN)
			d = dot(n, mul(sumP, 1/a))
		}
		if a < total*minFraction {
			continue
		}
		// Verify area against the final fitted band, not the wider discovery band.
		a = 0
		for _, f := range faces {
			if dot(f.normal, n) >= minDot && math.Abs(dot(f.center, n)-d) <= band {
				a += f.area
			}
		}
		if a < total*minFraction {
			continue
		}
		duplicate := false
		for _, p := range out {
			if dot(p.Normal, n) > .998 && math.Abs(p.Offset-d) < band*2 {
				duplicate = true
				break
			}
		}
		if !duplicate {
			out = append(out, PlaneRegion{Normal: n, Offset: d, Band: band, MinDot: minDot, AreaFraction: a / total})
		}
		if len(out) >= 12 {
			break
		}
	}
	return out
}

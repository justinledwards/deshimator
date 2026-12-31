package solver

import (
	"math"
	"sort"
)

type RegionDetail struct {
	Name  string
	Stats DistStats
}
type LocalDetail struct {
	Bounds Vec
	Stats  DistStats
}
type DetailReport struct {
	Area, HighCurvature, ReverseArea DistStats
	Regions                          []RegionDetail
	WorstBins                        []LocalDetail
	SampleCount                      int
}

func halton(i, b int) float64 {
	f, v := 1., 0.
	for i > 0 {
		f /= float64(b)
		v += f * float64(i%b)
		i /= b
	}
	return v
}

type areaPoint struct {
	p        Vec
	triangle int
}

func areaPoints(t []tri, n int, shift int) []areaPoint {
	cdf := make([]float64, len(t))
	sum := 0.
	for i, a := range t {
		sum += norm(cross(sub(a.b, a.a), sub(a.c, a.a))) / 2
		cdf[i] = sum
	}
	out := make([]areaPoint, 0, n)
	for j := 1; j <= n; j++ {
		i := j + shift
		v := halton(i, 2) * sum
		k := sort.SearchFloat64s(cdf, v)
		if k >= len(t) {
			k = len(t) - 1
		}
		a := t[k]
		u, w := math.Sqrt(halton(i, 3)), halton(i, 5)
		p := add(mul(a.a, 1-u), add(mul(a.b, u*(1-w)), mul(a.c, u*w)))
		out = append(out, areaPoint{p, k})
	}
	return out
}
func ValidateDetail(scan Scan, mesh Mesh, n int) DetailReport {
	return validateDetailWithCache(scan, mesh, n, nil)
}

func validateDetailWithCache(scan Scan, mesh Mesh, n int, cache *treeCache) DetailReport {
	return validateDetailGrid(scan, mesh, n, cache, Vec{}, 10)
}

// Normalized callers use the original ten-unit cells. Repair verifies
// physical coordinates directly, with a translated, scale-relative grid.
func validateDetailGrid(scan Scan, mesh Mesh, n int, cache *treeCache, origin Vec, width float64) DetailReport {
	stageInc(scValidateDetail)
	stageAdd(scDetailSamples, int64(n))
	src, dst := cache.get(scan.Position, scan.Index), cache.get(mesh.Position, mesh.Index)
	m := meshFromScan(scan)
	curvature := make([]float64, len(src.t))
	for i, t := range src.t {
		a, b, c := m.n[t.ids[0]], m.n[t.ids[1]], m.n[t.ids[2]]
		curvature[i] = 1 - min(dot(a, b), dot(b, c), dot(c, a))
	}
	points := areaPoints(src.t, n, 1777)
	all, rank := make([]float64, len(points)), make([]int, len(points))
	bins := map[[3]int][]float64{}
	for i, q := range points {
		p := q.p
		v := dst.distance(p)
		all[i] = v
		rank[i] = i
		var k [3]int
		for axis := range p {
			k[axis] = int(math.Floor((p[axis] - origin[axis]) / width))
		}
		bins[k] = append(bins[k], v)
	}
	sort.Slice(rank, func(i, j int) bool { return curvature[points[rank[i]].triangle] > curvature[points[rank[j]].triangle] })
	hard := make([]float64, max(1, len(rank)/20))
	for i := range hard {
		hard[i] = all[rank[i]]
	}
	revPoints := areaPoints(dst.t, n/2, 2813)
	rev := make([]float64, len(revPoints))
	for i, p := range revPoints {
		rev[i] = src.distance(p.p)
	}
	r := DetailReport{Area: stats(all), HighCurvature: stats(hard), ReverseArea: stats(rev), SampleCount: n}
	for k, v := range bins {
		if len(v) < 20 {
			continue
		}
		r.WorstBins = append(r.WorstBins, LocalDetail{add(origin, mul(Vec{float64(k[0]), float64(k[1]), float64(k[2])}, width)), stats(v)})
	}
	sort.Slice(r.WorstBins, func(i, j int) bool {
		a, b := r.WorstBins[i], r.WorstBins[j]
		if a.Stats.P95 != b.Stats.P95 {
			return a.Stats.P95 > b.Stats.P95
		}
		for axis := range 3 {
			if a.Bounds[axis] != b.Bounds[axis] {
				return a.Bounds[axis] < b.Bounds[axis]
			}
		}
		return false
	})
	if len(r.WorstBins) > 20 {
		r.WorstBins = r.WorstBins[:20]
	}
	return r
}

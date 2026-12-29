// Research: recover reflective symmetry in measured paths without mirroring input.
package solver

import (
	"math"
	"sort"
	"time"
)

type MirrorPlane struct {
	Normal Vec
	Offset float64
}
type MirroredFeaturePair struct {
	A, B             int
	MaxError, Length float64
}
type MirrorFeatureReport struct {
	Plane                                                 MirrorPlane
	Pairs, StrictPairs                                    []MirroredFeaturePair
	TotalLength, PairedLength, StrictLength, Milliseconds float64
	Hypotheses                                            int
}
type mirrorPath struct {
	FeatureStraightPath
	midpoint Vec
	family   int
}

func reflectFeature(p Vec, plane MirrorPlane) Vec {
	return sub(p, mul(plane.Normal, 2*(dot(p, plane.Normal)-plane.Offset)))
}
func canonicalPlane(n Vec, d float64) MirrorPlane {
	i := 0
	for j := 1; j < 3; j++ {
		if math.Abs(n[j]) > math.Abs(n[i]) {
			i = j
		}
	}
	if n[i] < 0 {
		n = mul(n, -1)
		d = -d
	}
	return MirrorPlane{n, d}
}
func mirrorPathPoint(p FeatureStraightPath, t float64) Vec {
	t *= p.Length
	for i := 1; i < len(p.Points); i++ {
		a, b := p.Points[i-1], p.Points[i]
		l := norm(sub(b, a))
		if t <= l || i == len(p.Points)-1 {
			return add(a, mul(sub(b, a), max(0, min(1, t/max(l, 1e-12)))))
		}
		t -= l
	}
	return p.Points[len(p.Points)-1]
}
func pointLineDistance2(p, a, b Vec) float64 {
	v := sub(b, a)
	t := max(0, min(1, dot(sub(p, a), v)/max(dot(v, v), 1e-20)))
	q := sub(p, add(a, mul(v, t)))
	return dot(q, q)
}
func pointPolylineDistance2(p Vec, q []Vec) float64 {
	d := math.Inf(1)
	for j := 1; j < len(q); j++ {
		d = min(d, pointLineDistance2(p, q[j-1], q[j]))
	}
	return d
}
func mirrorError(a, b mirrorPath, plane MirrorPlane, tol float64) float64 {
	// Reject distinct length / endpoint shapes first. Check both directions,
	// including original vertices plus regular samples so mismatched interior
	// arcs cannot pass on endpoints alone.
	if math.Abs(a.Length-b.Length) > max(.03*a.Length, 2*tol) {
		return math.Inf(1)
	}
	x, y := reflectFeature(a.Points[0], plane), reflectFeature(a.Points[len(a.Points)-1], plane)
	u, v := b.Points[0], b.Points[len(b.Points)-1]
	if min(max(norm(sub(x, u)), norm(sub(y, v))), max(norm(sub(x, v)), norm(sub(y, u)))) > tol {
		return math.Inf(1)
	}
	err := 0.
	check := func(p, q mirrorPath) bool {
		for _, x := range p.Points {
			d := pointPolylineDistance2(reflectFeature(x, plane), q.Points)
			if d > tol*tol {
				return false
			}
			err = max(err, d)
		}
		n := max(3, int(math.Ceil(p.Length/.10)))
		for i := 1; i < n; i++ {
			d := pointPolylineDistance2(reflectFeature(mirrorPathPoint(p.FeatureStraightPath, float64(i)/float64(n)), plane), q.Points)
			if d > tol*tol {
				return false
			}
			err = max(err, d)
		}
		return true
	}
	if !check(a, b) || !check(b, a) {
		return math.Inf(1)
	}
	return math.Sqrt(err)
}
func pathSide(p mirrorPath, plane MirrorPlane, tol float64) int {
	lo, hi := math.Inf(1), math.Inf(-1)
	for _, x := range p.Points {
		d := dot(x, plane.Normal) - plane.Offset
		lo = min(lo, d)
		hi = max(hi, d)
	}
	if lo >= -tol && hi > 2*tol {
		return 1
	}
	if hi <= tol && lo < -2*tol {
		return -1
	}
	return 0
}
func FindFeatureReflection(crease, planes []FeatureStraightPath, tol float64) MirrorFeatureReport {
	t := time.Now()
	if tol <= 0 {
		tol = .1
	}
	var paths []mirrorPath
	for family, ps := range [][]FeatureStraightPath{crease, planes} {
		for _, p := range ps {
			if len(p.Points) < 2 || p.Length <= 0 {
				continue
			}
			paths = append(paths, mirrorPath{p, mirrorPathPoint(p, .5), family})
		}
	}
	result := MirrorFeatureReport{}
	if len(paths) == 0 {
		return result
	}
	key := func(p Vec) [3]int {
		return [3]int{int(math.Floor(p[0] / tol)), int(math.Floor(p[1] / tol)), int(math.Floor(p[2] / tol))}
	}
	grid := map[[3]int][]int{}
	lo, hi := Vec{1e99, 1e99, 1e99}, Vec{-1e99, -1e99, -1e99}
	for i, p := range paths {
		grid[key(p.midpoint)] = append(grid[key(p.midpoint)], i)
		result.TotalLength += p.Length
		for _, x := range p.Points {
			for k := 0; k < 3; k++ {
				lo[k] = min(lo[k], x[k])
				hi[k] = max(hi[k], x[k])
			}
		}
	}
	match := func(plane MirrorPlane) ([]MirroredFeaturePair, float64) {
		side := make([]int, len(paths))
		for i, p := range paths {
			side[i] = pathSide(p, plane, tol)
		}
		var p2 []MirroredFeaturePair
		for i, p := range paths {
			if side[i] != 1 {
				continue
			}
			q := key(reflectFeature(p.midpoint, plane))
			for a := -1; a <= 1; a++ {
				for b := -1; b <= 1; b++ {
					for c := -1; c <= 1; c++ {
						for _, j := range grid[[3]int{q[0] + a, q[1] + b, q[2] + c}] {
							if side[j] != -1 || paths[j].family != p.family {
								continue
							}
							err := mirrorError(p, paths[j], plane, tol)
							if err <= tol {
								p2 = append(p2, MirroredFeaturePair{i, j, err, min(p.Length, paths[j].Length)})
							}
						}
					}
				}
			}
		}
		sort.SliceStable(p2, func(i, j int) bool {
			if p2[i].MaxError != p2[j].MaxError {
				return p2[i].MaxError < p2[j].MaxError
			}
			if p2[i].A != p2[j].A {
				return p2[i].A < p2[j].A
			}
			return p2[i].B < p2[j].B
		})
		used := make([]bool, len(paths))
		out := []MirroredFeaturePair{}
		length := 0.
		for _, p := range p2 {
			if used[p.A] || used[p.B] {
				continue
			}
			used[p.A] = true
			used[p.B] = true
			out = append(out, p)
			length += 2 * p.Length
		}
		return out, length
	}
	candidates := []MirrorPlane{}
	for j := 0; j < 3; j++ {
		n := Vec{}
		n[j] = 1
		candidates = append(candidates, MirrorPlane{n, (lo[j] + hi[j]) * .5})
	}
	// Orientation-independent hypotheses from similarly sized long paths.
	// Quantize plane orientation/offset for quick voting; retain representative
	// exact hypothesis from highest-quality (longest, endpoint consistent) pair.
	type bin struct {
		weight, best float64
		plane        MirrorPlane
	}
	bins := map[[4]int]bin{}
	order := make([]int, len(paths))
	for i := range order {
		order[i] = i
	}
	sort.SliceStable(order, func(i, j int) bool { return paths[order[i]].Length > paths[order[j]].Length })
	for ii, i := range order[:min(100, len(order))] {
		a := paths[i]
		for _, j := range order[ii+1:] {
			b := paths[j]
			if b.Length < a.Length*.97 {
				break
			}
			if a.family != b.family {
				continue
			}
			delta := sub(a.midpoint, b.midpoint)
			if norm(delta) < 2*tol {
				continue
			}
			n := unit(delta)
			p := canonicalPlane(n, dot(n, mul(add(a.midpoint, b.midpoint), .5)))
			if pathSide(a, p, tol)*pathSide(b, p, tol) != -1 {
				continue
			}
			x, y := reflectFeature(a.Points[0], p), reflectFeature(a.Points[len(a.Points)-1], p)
			u, v := b.Points[0], b.Points[len(b.Points)-1]
			err := min(max(norm(sub(x, u)), norm(sub(y, v))), max(norm(sub(x, v)), norm(sub(y, u))))
			if err > tol*2 {
				continue
			}
			k := [4]int{int(math.Round(p.Normal[0] / .02)), int(math.Round(p.Normal[1] / .02)), int(math.Round(p.Normal[2] / .02)), int(math.Round(p.Offset / tol))}
			z := bins[k]
			w := min(a.Length, b.Length)
			z.weight += w
			quality := w / (.005 + err)
			if quality > z.best {
				z.best = quality
				z.plane = p
			}
			bins[k] = z
		}
	}
	keys := make([][4]int, 0, len(bins))
	for k := range bins {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool {
		if bins[keys[i]].weight != bins[keys[j]].weight {
			return bins[keys[i]].weight > bins[keys[j]].weight
		}
		for k := 0; k < 4; k++ {
			if keys[i][k] != keys[j][k] {
				return keys[i][k] < keys[j][k]
			}
		}
		return false
	})
	for _, k := range keys[:min(10, len(keys))] {
		candidates = append(candidates, bins[k].plane)
	}
	result.Hypotheses = len(candidates)
	for _, p := range candidates {
		pairs, length := match(p)
		if length > result.PairedLength {
			result.Plane = p
			result.Pairs = pairs
			result.PairedLength = length
		}
	}
	// Refine offset and normal from weighted, mutually paired 3D midpoints.
	if len(result.Pairs) > 1 {
		n := Vec{}
		d := 0.
		w := 0.
		for _, pair := range result.Pairs {
			a, b := paths[pair.A], paths[pair.B]
			v := unit(sub(a.midpoint, b.midpoint))
			if dot(v, result.Plane.Normal) < 0 {
				v = mul(v, -1)
			}
			if dot(v, result.Plane.Normal) < .995 {
				continue
			}
			n = add(n, mul(v, pair.Length))
			w += pair.Length
		}
		if w > 0 {
			n = unit(n)
			for _, pair := range result.Pairs {
				d += dot(n, mul(add(paths[pair.A].midpoint, paths[pair.B].midpoint), .5)) * pair.Length
			}
			w = 0.
			for _, pair := range result.Pairs {
				w += pair.Length
			}
			p := canonicalPlane(n, d/w)
			pairs, length := match(p)
			if length > result.PairedLength {
				result.Plane = p
				result.Pairs = pairs
				result.PairedLength = length
			}
		}
	}
	for _, p := range result.Pairs {
		if p.MaxError <= .025 && certifyMirror(paths[p.A], paths[p.B], result.Plane, .025) {
			result.StrictPairs = append(result.StrictPairs, p)
			result.StrictLength += 2 * p.Length
		}
	}
	result.Milliseconds = float64(time.Since(t).Microseconds()) / 1000
	return result
}

// Conservative continuous bound, not just sampled distances: if both endpoints
// lie within tolerance of the same target convex segment, the entire segment
// lies within its tolerance capsule. Otherwise recursively cover the interval.
// Fail closed at depth limit, and certify both directions.
func certifyMirror(a, b mirrorPath, plane MirrorPlane, tol float64) bool {
	check := func(p, q mirrorPath) bool {
		lim := tol * tol
		var segmentOK func(Vec, Vec, int) bool
		segmentOK = func(x, y Vec, depth int) bool {
			bestX, bestY := math.Inf(1), math.Inf(1)
			for i := 1; i < len(q.Points); i++ {
				u, v := q.Points[i-1], q.Points[i]
				dx := pointLineDistance2(x, u, v)
				dy := pointLineDistance2(y, u, v)
				if dx <= lim && dy <= lim {
					return true
				}
				bestX = min(bestX, dx)
				bestY = min(bestY, dy)
			}
			if bestX > lim || bestY > lim || depth >= 24 {
				return false
			}
			if max(math.Sqrt(bestX), math.Sqrt(bestY))+.5*norm(sub(y, x)) <= tol {
				return true
			}
			z := mul(add(x, y), .5)
			return segmentOK(x, z, depth+1) && segmentOK(z, y, depth+1)
		}
		for i := 1; i < len(p.Points); i++ {
			if !segmentOK(reflectFeature(p.Points[i-1], plane), reflectFeature(p.Points[i], plane), 0) {
				return false
			}
		}
		return true
	}
	return check(a, b) && check(b, a)
}

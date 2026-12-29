// Research only: equal-plane-budget feature discovery; does not change Build.
package solver

import (
	"math"
	"sort"
	"time"
)

type FeatureSeed struct {
	P     Vec
	Score float64
}
type FeatureWindow struct {
	Axis   int
	Scale  int
	Points []Vec
}
type FeatureSearchResult struct {
	Windows                    map[string][]FeatureWindow `json:",omitempty"`
	ScaleCounts                map[string]map[int]int     `json:",omitempty"`
	PlanePaths                 []FeatureStraightPath      `json:",omitempty"`
	StraightPaths              []FeatureStraightPath      `json:",omitempty"`
	Mode                       string
	Planes, Paths, Evaluations int
	Milliseconds               float64
	Seeds                      map[string][]FeatureSeed
}
type featureFrame [3]Vec

func featureFrames(mode string) []featureFrame {
	var ds []Vec
	if mode == "axis" || mode == "axis-adaptive" || mode == "axis-scale-study" || mode == "axis-cooperative-study" {
		ds = []Vec{{1, 0, 0}, {0, 1, 0}, {0, 0, 1}}
	} else {
		if mode == "mixed" {
			ds = []Vec{{1, 0, 0}, {0, 1, 0}, {0, 0, 1}}
		}
		count := 12 - len(ds)
		for i := 0; i < count; i++ {
			z := (float64(i) + .5) / float64(count)
			a := float64(i) * math.Pi * (3 - math.Sqrt(5))
			if mode == "latitude" {
				z = (float64(i/4) + .5) / 3
				a = 2*math.Pi*float64(i%4)/4 + float64(i/4)*math.Pi/6
			}
			r := math.Sqrt(1 - z*z)
			ds = append(ds, Vec{r * math.Cos(a), r * math.Sin(a), z})
		}
	}
	var out []featureFrame
	for _, n := range ds {
		u := Vec{0, 0, 1}
		if math.Abs(dot(n, u)) > .9 {
			u = Vec{0, 1, 0}
		}
		v := unit(cross(n, u))
		out = append(out, featureFrame{n, v, cross(n, v)})
	}
	return out
}
func (f featureFrame) to(p Vec) Vec { return Vec{dot(p, f[0]), dot(p, f[1]), dot(p, f[2])} }
func (f featureFrame) back(p Vec) Vec {
	return add(add(mul(f[0], p[0]), mul(f[1], p[1])), mul(f[2], p[2]))
}

// Equal arc-length resampling (not per-edge subdivision).
func featureResample(path []sectionPoint, step float64) []sectionPoint {
	out := []sectionPoint{path[0]}
	remaining := step
	for i := 1; i < len(path); i++ {
		a, b := path[i-1], path[i]
		d := norm(sub(b.p, a.p))
		for d >= remaining && d > 1e-10 {
			t := remaining / d
			a = sectionPoint{add(a.p, mul(sub(b.p, a.p), t)), add(a.n, mul(sub(b.n, a.n), t))}
			out = append(out, a)
			d = norm(sub(b.p, a.p))
			remaining = step
		}
		remaining -= d
	}
	return out
}
func FeatureSearch(scan Scan, mode string, planeBudget int, step float64, budget int) FeatureSearchResult {
	return FeatureSearchRotated(scan, mode, planeBudget, step, budget, 0)
}
func FeatureSearchRotated(scan Scan, mode string, planeBudget int, step float64, budget int, rotation float64) FeatureSearchResult {
	return featureSearch(scan, mode, planeBudget, step, budget, rotation, false, 1)
}

// FeatureSearchWindows exposes exact resampled section neighborhoods of selected seeds, for research visualization only.
func FeatureSearchWindows(scan Scan, mode string, planeBudget int, step float64, budget int) FeatureSearchResult {
	return featureSearch(scan, mode, planeBudget, step, budget, 0, true, 1)
}

// FeatureSearchParallelStudy runs the private scale study with one, two, or
// three independent detector workers. The source mesh is read-only and results
// are merged in exactly the same fixed order as the sequential baseline.
func FeatureSearchParallelStudy(scan Scan, planeBudget int, step float64, budget int, rotation float64, workers int) FeatureSearchResult {
	return featureSearch(scan, "axis-scale-study", planeBudget, step, budget, rotation, false, workers)
}

// FeatureSearchCooperativeStudy allows direct-path information to suppress redundant point candidates.
func FeatureSearchCooperativeStudy(scan Scan, planeBudget int, step float64, budget int, rotation float64) FeatureSearchResult {
	return featureSearch(scan, "axis-cooperative-study", planeBudget, step, budget, rotation, false, 2)
}
func featureSearch(scan Scan, mode string, planeBudget int, step float64, budget int, rotation float64, inspect bool, workers int) FeatureSearchResult {
	t := time.Now()
	m := meshFromScan(scan)
	fms := featureFrames(mode)
	r := FeatureSearchResult{Mode: mode, Seeds: map[string][]FeatureSeed{}}
	scales := map[string][]int{"single": {4}, "dyadic": {1, 2, 4, 8}, "phi": {2, 3, 5, 8}, "linear": {2, 4, 6, 8}}
	study := mode == "axis-scale-study" || mode == "axis-cooperative-study"
	cooperate := mode == "axis-cooperative-study"
	var straightC, planeC chan []FeatureStraightPath
	if study && workers >= 2 {
		straightC = make(chan []FeatureStraightPath, 1)
		planeC = make(chan []FeatureStraightPath, 1)
		if workers == 2 {
			go func() { straightC <- straightFeaturePaths(m); planeC <- planarBorderPaths(m) }()
		} else {
			go func() { straightC <- straightFeaturePaths(m) }()
			go func() { planeC <- planarBorderPaths(m) }()
		}
	}

	if study {
		scales["normalized-half"] = []int{1, 2, 4, 8}
		scales["normalized-full"] = []int{1, 2, 4, 8}
		for _, h := range []int{1, 2, 4, 8} {
			scales["radius-"+string(rune('0'+h))] = []int{h}
		}
	}
	scaleOf := map[string]map[Vec]int{}
	if study {
		for name := range scales {
			scaleOf[name] = map[Vec]int{}
		}
	}
	pools := map[string][]FeatureSeed{}
	windows := map[string]map[Vec]FeatureWindow{}
	if inspect {
		for name := range scales {
			windows[name] = map[Vec]FeatureWindow{}
		}
	}
	for axis, frame := range fms {
		for i, v := range frame {
			// Rotate all search directions, not the scan or labels.
			ca, sa := math.Cos(rotation), math.Sin(rotation)
			v = Vec{v[0]*ca - v[1]*sa, v[0]*sa + v[1]*ca, v[2]}
			cb, sb := math.Cos(rotation*.61), math.Sin(rotation*.61)
			frame[i] = Vec{v[0], v[1]*cb - v[2]*sb, v[1]*sb + v[2]*cb}
		}
		fm := triMesh{p: make([]Vec, len(m.p)), n: make([]Vec, len(m.n)), f: m.f}
		lo, hi := math.Inf(1), math.Inf(-1)
		for i, p := range m.p {
			fm.p[i] = frame.to(p)
			fm.n[i] = frame.to(m.n[i])
			lo = min(lo, fm.p[i][0])
			hi = max(hi, fm.p[i][0])
		}
		count := planeBudget / len(fms)
		if hi-lo < 1e-8 {
			continue
		}
		values := make([]float64, count)
		for i := range values {
			values[i] = lo + (float64(i)+.5)*(hi-lo)/float64(count)
		}
		if mode == "axis-adaptive" {
			// Half the planes maintain guaranteed coverage. Half follow an
			// independent geometry-only bending histogram, with no feature labels.
			const bins = 256
			hist := make([]float64, bins)
			for _, f := range m.f {
				a, b, c := m.p[f[0]], m.p[f[1]], m.p[f[2]]
				normal := cross(sub(b, a), sub(c, a))
				area := norm(normal) * .5
				if area < 1e-10 {
					continue
				}
				normal = unit(normal)
				bend := 0.
				for _, i := range f {
					bend += math.Sqrt(max(0, 2-2*dot(normal, m.n[i])))
				}
				x := (fm.p[f[0]][0] + fm.p[f[1]][0] + fm.p[f[2]][0]) / 3
				j := min(bins-1, max(0, int((x-lo)/(hi-lo)*bins)))
				hist[j] += math.Sqrt(area) * bend
			}
			sum := 0.
			for _, v := range hist {
				sum += v
			}
			half := count / 2
			for i := 0; i < half; i++ {
				values[i] = lo + (float64(i)+.5)*(hi-lo)/float64(half)
			}
			if sum > 0 {
				// Mix uniform mass with bend mass, preventing fine detail from
				// exhausting the search in one small, noisy component.
				for i := range hist {
					hist[i] += .35 * sum / bins
				}
				sum *= 1.35
				cum := 0.
				j := 0
				for i := half; i < count; i++ {
					target := (float64(i-half) + .5) * sum / float64(count-half)
					for j < bins-1 && cum+hist[j] < target {
						cum += hist[j]
						j++
					}
					fraction := (target - cum) / max(1e-12, hist[j])
					values[i] = lo + (float64(j)+fraction)*(hi-lo)/bins
				}
			}
		}
		sort.Float64s(values)
		faceBins := make([][]int, count)
		for i, f := range fm.f {
			a, b, c := fm.p[f[0]][0], fm.p[f[1]][0], fm.p[f[2]][0]
			first := sort.SearchFloat64s(values, min(a, b, c))
			last := sort.SearchFloat64s(values, max(a, b, c))
			for j := first; j < last; j++ {
				faceBins[j] = append(faceBins[j], i)
			}
		}
		for i, faces := range faceBins {
			r.Planes++
			for _, path := range cut(fm, 0, values[i], faces) {
				p := featureResample(path, step)
				r.Paths++
				r.Evaluations += len(p)
				// Compare geometric curvature extrema over physical arc lengths. No labels.
				// Closed cuts wrap, open cuts do not hallucinate missing ends.
				closed := norm(sub(path[0].p, path[len(path)-1].p)) < 1e-7
				kAt := func(j int) int {
					if closed {
						return (j + len(p)) % len(p)
					}
					return max(0, min(len(p)-1, j))
				}
				for name, hs := range scales {
					if len(p) < 2*hs[0]+3 {
						continue
					}
					scores := make([]float64, len(p))
					var best []int
					if inspect || study {
						best = make([]int, len(p))
					}
					for j, q := range p {
						for _, h := range hs {
							if len(p) < 2*h+3 || (!closed && (j < h || j+h >= len(p))) {
								continue
							}
							a, b := p[kAt(j-h)], p[kAt(j+h)]
							// Normal component of chord sag, insensitive to tessellation spacing.
							// 3D angle term also catches sharp CAD corners with averaged normals.
							sag := math.Abs(dot(sub(q.p, mul(add(a.p, b.p), .5)), unit(q.n)))
							u, v := unit(sub(q.p, a.p)), unit(sub(b.p, q.p))
							bend := math.Sqrt(max(0, 2-2*dot(u, v))) / float64(h) / step
							s := max(2*sag/(float64(h*h)*step*step), .65*bend)
							if name == "normalized-half" {
								s *= math.Sqrt(float64(h))
							}
							if name == "normalized-full" {
								s *= float64(h)
							}
							if (inspect || study) && s > scores[j] {
								best[j] = h
							}
							scores[j] = max(scores[j], s)
						}
					}
					for j, s := range scores {
						if s < .055 {
							continue
						}
						if s >= scores[kAt(j-1)] && s > scores[kAt(j+1)] {
							seed := frame.back(p[j].p)
							pools[name] = append(pools[name], FeatureSeed{seed, s})
							if study {
								scaleOf[name][seed] = best[j]
							}
							if inspect {
								h := best[j]
								pts := make([]Vec, 0, 2*h+1)
								for k := -h; k <= h; k++ {
									pts = append(pts, frame.back(p[kAt(j+k)].p))
								}
								windows[name][seed] = FeatureWindow{Axis: axis, Scale: h, Points: pts}
							}
						}
					}
				}
			}
		}
	}
	var residualPools map[string][]FeatureSeed
	if cooperate {
		residualPools = map[string][]FeatureSeed{}
	}
	for name, pool := range pools {
		// Deduplicate nearly coincident discoveries across orientations.
		sort.SliceStable(pool, func(i, j int) bool { return pool[i].Score > pool[j].Score })
		cell := step * 1.5
		seen := map[[3]int]bool{}
		c := make([]FeatureSeed, 0, len(pool))
		for _, s := range pool {
			key := [3]int{int(math.Floor(s.P[0] / cell)), int(math.Floor(s.P[1] / cell)), int(math.Floor(s.P[2] / cell))}
			if !seen[key] {
				seen[key] = true
				c = append(c, s)
			}
		}
		r.Seeds[name+"-ranked"] = append([]FeatureSeed{}, c[:min(budget, len(c))]...)
		if cooperate && (name == "dyadic" || name == "linear") {
			residualPools[name] = c
		}
		for _, order := range []string{"hilbert", "morton"} {
			x := append([]FeatureSeed{}, c...)
			lo, hi := Vec{1e99, 1e99, 1e99}, Vec{-1e99, -1e99, -1e99}
			for _, s := range x {
				for j := 0; j < 3; j++ {
					lo[j] = min(lo[j], s.P[j])
					hi[j] = max(hi[j], s.P[j])
				}
			}
			span := max(hi[0]-lo[0], hi[1]-lo[1], hi[2]-lo[2], 1e-9)
			code := func(s FeatureSeed) uint64 {
				var a [3]uint32
				for j := 0; j < 3; j++ {
					a[j] = uint32(min(1023, max(0, math.Floor((s.P[j]-lo[j])/span*1023))))
				}
				if order == "hilbert" {
					return hilbert3(a, 10)
				}
				return interleave3(a, 10)
			}
			type keyed struct {
				seed FeatureSeed
				key  uint64
			}
			ks := make([]keyed, len(x))
			for i, s := range x {
				ks[i] = keyed{s, code(s)}
			}
			sort.SliceStable(ks, func(i, j int) bool { return ks[i].key < ks[j].key })
			b := min(budget, len(ks))
			for i := 0; i < b; i++ {
				first, last := i*len(ks)/b, (i+1)*len(ks)/b
				best := ks[first].seed
				for _, q := range ks[first:last] {
					if q.seed.Score > best.Score {
						best = q.seed
					}
				}
				r.Seeds[name+"-"+order] = append(r.Seeds[name+"-"+order], best)
			}
		}
	}
	// A small-feature stream and a spatial coverage stream share the budget.
	// Quotas are fixed independently of reference data.
	for _, fraction := range []int{25, 50, 75} {
		wide, fine := r.Seeds["linear-morton"], r.Seeds["dyadic-ranked"]
		used := map[[3]int]bool{}
		out := []FeatureSeed{}
		take := func(s FeatureSeed) {
			key := [3]int{int(math.Floor(s.P[0] / (step * 1.5))), int(math.Floor(s.P[1] / (step * 1.5))), int(math.Floor(s.P[2] / (step * 1.5)))}
			if !used[key] && len(out) < budget {
				used[key] = true
				out = append(out, s)
			}
		}
		quota := min(len(fine), budget*fraction/100)
		for _, seed := range fine[:quota] {
			take(seed)
		}
		nq := min(budget-quota, len(wide))
		for i := 0; i < nq; i++ {
			take(wide[(2*i+1)*len(wide)/(2*nq)])
		}
		for _, seed := range wide {
			take(seed)
		}
		for _, seed := range fine {
			take(seed)
		}
		name := "hybrid-half"
		if fraction == 25 {
			name = "hybrid-quarter"
		}
		if fraction == 75 {
			name = "hybrid-threequarter"
		}
		r.Seeds[name] = out
	}
	if study {
		r.ScaleCounts = map[string]map[int]int{}
		for name := range scales {
			for _, sel := range []string{"ranked", "morton"} {
				variant := name + "-" + sel
				hist := map[int]int{}
				for _, s := range r.Seeds[variant] {
					hist[scaleOf[name][s.P]]++
				}
				r.ScaleCounts[variant] = hist
			}
		}
		var straight, planes []FeatureStraightPath
		if workers >= 2 {
			straight = <-straightC
			planes = <-planeC
		} else {
			straight = straightFeaturePaths(m)
			planes = planarBorderPaths(m)
		}
		combineFeatureStudy(&r, straight, planes, step, budget)
		if cooperate {
			residualFeatureSeeds(&r, residualPools, budget)
		}
	}
	if inspect {
		r.Windows = map[string][]FeatureWindow{}
		for _, variant := range []string{"single-ranked", "dyadic-ranked", "linear-morton"} {
			name := variant[:len(variant)-7]
			if variant == "linear-morton" {
				name = "linear"
			}
			for _, seed := range r.Seeds[variant] {
				if w, ok := windows[name][seed.P]; ok {
					r.Windows[variant] = append(r.Windows[variant], w)
				}
			}
		}
	}
	r.Milliseconds = float64(time.Since(t).Microseconds()) / 1000
	return r
}
func interleave3(a [3]uint32, bits int) uint64 {
	var code uint64
	for i := bits - 1; i >= 0; i-- {
		for j := 0; j < 3; j++ {
			code = code<<1 | uint64((a[j]>>i)&1)
		}
	}
	return code
}

// Skilling transpose algorithm, 3D Hilbert ordering.
func hilbert3(a [3]uint32, bits int) uint64 {
	for q := uint32(1) << uint(bits-1); q > 1; q >>= 1 {
		p := q - 1
		for i := 0; i < 3; i++ {
			if a[i]&q != 0 {
				a[0] ^= p
			} else {
				t := (a[0] ^ a[i]) & p
				a[0] ^= t
				a[i] ^= t
			}
		}
	}
	for i := 1; i < 3; i++ {
		a[i] ^= a[i-1]
	}
	var t uint32
	for q := uint32(1) << uint(bits-1); q > 1; q >>= 1 {
		if a[2]&q != 0 {
			t ^= q - 1
		}
	}
	for i := 0; i < 3; i++ {
		a[i] ^= t
	}
	return interleave3(a, bits)
}

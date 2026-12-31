package operations

import (
	"math"
	"sort"
)

// Socket is a coaxial blind bore with a partially exposed outer sleeve
// and a rolling lip. The positive sleeve and negative bore are distinct
// operations, because the bore may continue below the surrounding deck.
type Socket struct {
	BoreRegion, StopPlane                                                                           int
	OuterRegions, LipRegions, AttachmentRegions                                                     []int
	Origin, Axis                                                                                    V
	BoreRadius, OuterRadius, BoreMin, BoreMax, OuterBase, LipStart, LipRadius, LipTopRadius, LipP95 float64
	LipSamples                                                                                      int
	Valid                                                                                           bool
	Reason                                                                                          string
}

func discoverSockets(reg map[int]Region, pts []V, fs []Tri, labels []int, diag float64) []Socket {
	by := map[int]map[int]bool{}
	for i, f := range fs {
		r := labels[i]
		if by[r] == nil {
			by[r] = map[int]bool{}
		}
		for _, p := range f {
			by[r][p] = true
		}
	}
	var out []Socket
	for id, r := range reg {
		if r.Model == nil || r.Surface != "cylinder" || !r.Model.Inward || r.Model.SweepDegrees < 300 {
			continue
		}
		o, d := r.Model.Origin, unit(r.Model.Axis)
		br := r.Model.Radius
		lo, hi := math.Inf(1), math.Inf(-1)
		for k := range by[id] {
			t := dot(sub(pts[k], o), d)
			lo = math.Min(lo, t)
			hi = math.Max(hi, t)
		}
		stop := -1
		stopT := 0.
		for _, j := range r.Neighbors {
			s, ok := reg[j]
			if !ok || s.Model == nil || s.Surface != "plane" || math.Abs(dot(unit(s.Model.Axis), d)) < .999 {
				continue
			}
			p := plane(s)
			t := (p.D - dot(p.N, o)) / dot(p.N, d)
			if math.Min(math.Abs(t-lo), math.Abs(t-hi)) < diag*.0002 {
				stop = j
				stopT = t
				break
			}
		}
		if stop < 0 {
			continue
		}
		if math.Abs(stopT-hi) < math.Abs(stopT-lo) {
			d = mul(d, -1)
			lo, hi = -hi, -lo
			stopT = -stopT
		}
		if hi-stopT < br*2 {
			continue
		}
		// A coaxial outside cylinder must be linked by the physical region
		// adjacency graph, rather than simply sharing an axis elsewhere.
		reach := map[int]int{id: 0}
		queue := []int{id}
		for k := 0; k < len(queue); k++ {
			j := queue[k]
			if reach[j] >= 3 {
				continue
			}
			for _, n := range reg[j].Neighbors {
				if _, ok := reach[n]; !ok {
					reach[n] = reach[j] + 1
					queue = append(queue, n)
				}
			}
		}
		var outer []int
		var rr []float64
		for j, s := range reg {
			dep, ok := reach[j]
			if !ok || dep < 1 || dep > 3 || s.Model == nil || s.Surface != "cylinder" || s.Model.Inward || s.Model.Radius <= br*1.1 || s.Model.Radius > br*5 {
				continue
			}
			if math.Abs(dot(unit(s.Model.Axis), d)) < .9997 || distLine(s.Model.Origin, o, d) > diag*.00004 {
				continue
			}
			mx := math.Inf(-1)
			for k := range by[j] {
				mx = math.Max(mx, dot(sub(pts[k], o), d))
			}
			if mx > hi+diag*.0002 || hi-mx > s.Model.Radius-br {
				continue
			}
			outer = append(outer, j)
			rr = append(rr, s.Model.Radius)
		}
		if len(outer) == 0 {
			continue
		}
		or := median(rr)
		sort.Ints(outer)
		var validOuter []int
		var heights []float64
		outerMin := math.Inf(1)
		for _, j := range outer {
			s := reg[j]
			if math.Abs(s.Model.Radius-or) > diag*.00006 {
				continue
			}
			validOuter = append(validOuter, j)
			for k := range by[j] {
				t := dot(sub(pts[k], o), d)
				heights = append(heights, t)
				outerMin = math.Min(outerMin, t)
			}
		}
		if len(heights) < 12 {
			continue
		}
		sort.Float64s(heights)
		top := heights[int(.95*float64(len(heights)-1))]
		// Recover the open end from the independent bore ring rather than a
		// maximum outlier. Only the vertices of that ring vote.
		var open []float64
		for k := range by[id] {
			t := dot(sub(pts[k], o), d)
			if hi-t < diag*.0001 {
				open = append(open, t)
			}
		}
		if len(open) < 8 {
			continue
		}
		openT := median(open)
		lr := openT - top
		if lr <= diag*.000015 || lr > (or-br)*.8 {
			continue
		}
		tr := or - lr
		// Neighboring lip evidence is constrained by actual annular coordinates.
		// Compare independently measured near-lip region points to the union
		// of straight outer wall, circular quarter blend and planar top.
		ids := map[int]bool{}
		for _, j := range validOuter {
			for _, k := range reg[j].Neighbors {
				if k != id {
					ids[k] = true
				}
			}
		}
		for _, j := range r.Neighbors {
			if j != stop {
				ids[j] = true
			}
		}
		var lip []int
		var errors []float64
		var attach []int
		for j := range ids {
			var er []float64
			total := 0
			for k := range by[j] {
				q := sub(pts[k], o)
				t := dot(q, d)
				rad := norm(sub(q, mul(d, t)))
				if t < top-lr*.3 || t > openT+diag*.0001 || rad < br-diag*.00005 || rad > or+diag*.0001 {
					continue
				}
				total++
				angle := math.Atan2(t-top, rad-tr)
				angle = math.Max(0, math.Min(math.Pi/2, angle))
				aT := top + lr*math.Sin(angle)
				aR := tr + lr*math.Cos(angle)
				e := math.Hypot(t-aT, rad-aR)
				if rad <= tr {
					e = math.Min(e, math.Abs(t-openT))
				}
				if t <= top {
					e = math.Min(e, math.Abs(rad-or))
				}
				er = append(er, e)
			}
			if total >= 8 && p95(append([]float64{}, er...)) < diag*.0001 {
				lip = append(lip, j)
				errors = append(errors, er...)
			} else {
				attach = append(attach, j)
			}
		}
		if len(errors) < 20 {
			continue
		}
		sort.Ints(lip)
		sort.Ints(attach)
		err := p95(errors)
		out = append(out, Socket{BoreRegion: id, StopPlane: stop, OuterRegions: validOuter, LipRegions: lip, AttachmentRegions: attach, Origin: o, Axis: d, BoreRadius: br, OuterRadius: or, BoreMin: stopT, BoreMax: openT, OuterBase: outerMin - or*.06, LipStart: top, LipRadius: lr, LipTopRadius: tr, LipP95: err, LipSamples: len(errors), Valid: err < diag*.00007, Reason: "coaxial partial sleeve, independently measured blind stop, rounded lip and deferred parent trim"})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].BoreRegion < out[j].BoreRegion })
	return out
}

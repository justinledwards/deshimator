package audit

import (
	"math"
	"sort"
)

// --- independent BVH point-to-triangle distance ---

type bvhTri struct {
	a, b, c V
	lo, hi  V
	center  V
}

type bvhNode struct {
	lo, hi      V
	left, right *bvhNode
	ids         []int
}

type BVH struct {
	m    *Mesh
	tris []bvhTri
	root *bvhNode
}

func newBVH(m *Mesh) *BVH {
	b := &BVH{m: m, tris: make([]bvhTri, m.Triangles)}
	for i := range b.tris {
		a, bb, c := m.tri(i)
		tr := bvhTri{a: a, b: bb, c: c}
		tr.lo, tr.hi = triBox(a, bb, c)
		tr.center = mul(add(add(a, bb), c), 1.0/3.0)
		b.tris[i] = tr
	}
	ids := make([]int, len(b.tris))
	for i := range ids {
		ids[i] = i
	}
	var build func([]int) *bvhNode
	build = func(ids []int) *bvhNode {
		if len(ids) == 0 {
			return nil
		}
		n := &bvhNode{lo: b.tris[ids[0]].lo, hi: b.tris[ids[0]].hi}
		for _, i := range ids[1:] {
			n.lo = vmin(n.lo, b.tris[i].lo)
			n.hi = vmax(n.hi, b.tris[i].hi)
		}
		if len(ids) <= 8 {
			n.ids = append([]int(nil), ids...)
			return n
		}
		ext := sub(n.hi, n.lo)
		axis := 0
		if ext[1] > ext[axis] {
			axis = 1
		}
		if ext[2] > ext[axis] {
			axis = 2
		}
		sort.Slice(ids, func(i, j int) bool {
			a, bb := b.tris[ids[i]].center[axis], b.tris[ids[j]].center[axis]
			if a == bb {
				return ids[i] < ids[j]
			}
			return a < bb
		})
		mid := len(ids) / 2
		n.left = build(ids[:mid])
		n.right = build(ids[mid:])
		return n
	}
	b.root = build(ids)
	return b
}

func boxDistSq(p V, lo, hi V) float64 {
	d := 0.0
	for k := 0; k < 3; k++ {
		if p[k] < lo[k] {
			x := lo[k] - p[k]
			d += x * x
		} else if p[k] > hi[k] {
			x := p[k] - hi[k]
			d += x * x
		}
	}
	return d
}

func closestPointTri(p, a, b, c V) (V, float64) {
	ab, ac, ap := sub(b, a), sub(c, a), sub(p, a)
	d1, d2 := dot(ab, ap), dot(ac, ap)
	if d1 <= 0 && d2 <= 0 {
		return a, dot(ap, ap)
	}
	bp := sub(p, b)
	d3, d4 := dot(ab, bp), dot(ac, bp)
	if d3 >= 0 && d4 <= d3 {
		return b, dot(bp, bp)
	}
	vc := d1*d4 - d3*d2
	if vc <= 0 && d1 >= 0 && d3 <= 0 {
		v := d1 / (d1 - d3)
		q := add(a, mul(ab, v))
		d := sub(p, q)
		return q, dot(d, d)
	}
	cp := sub(p, c)
	d5, d6 := dot(ab, cp), dot(ac, cp)
	if d6 >= 0 && d5 <= d6 {
		return c, dot(cp, cp)
	}
	vb := d5*d2 - d1*d6
	if vb <= 0 && d2 >= 0 && d6 <= 0 {
		w := d2 / (d2 - d6)
		q := add(a, mul(ac, w))
		d := sub(p, q)
		return q, dot(d, d)
	}
	va := d3*d6 - d5*d4
	if va <= 0 && (d4-d3) >= 0 && (d5-d6) >= 0 {
		w := (d4 - d3) / ((d4 - d3) + (d5 - d6))
		q := add(b, mul(sub(c, b), w))
		d := sub(p, q)
		return q, dot(d, d)
	}
	den := 1.0 / (va + vb + vc)
	v := vb * den
	w := vc * den
	q := add(a, add(mul(ab, v), mul(ac, w)))
	d := sub(p, q)
	return q, dot(d, d)
}

func (b *BVH) nearest(p V) (float64, int, V) {
	best := math.Inf(1)
	bestTri := -1
	var bestPt V
	var visit func(n *bvhNode)
	visit = func(n *bvhNode) {
		if n == nil || boxDistSq(p, n.lo, n.hi) >= best {
			return
		}
		if n.left == nil {
			for _, i := range n.ids {
				if boxDistSq(p, b.tris[i].lo, b.tris[i].hi) < best {
					t := b.tris[i]
					q, dsq := closestPointTri(p, t.a, t.b, t.c)
					if dsq < best {
						best = dsq
						bestTri = i
						bestPt = q
					}
				}
			}
			return
		}
		dl := boxDistSq(p, n.left.lo, n.left.hi)
		dr := boxDistSq(p, n.right.lo, n.right.hi)
		if dl <= dr {
			visit(n.left)
			visit(n.right)
		} else {
			visit(n.right)
			visit(n.left)
		}
	}
	visit(b.root)
	return math.Sqrt(best), bestTri, bestPt
}

// --- deterministic area-weighted sampling ---

func halton(i, base int) float64 {
	f, v := 1.0, 0.0
	for i > 0 {
		f /= float64(base)
		v += f * float64(i%base)
		i /= base
	}
	return v
}

type samplePoint struct {
	p   V
	tri int
}

func areaSamples(m *Mesh, triIDs []int, n, shift int) []samplePoint {
	if n <= 0 {
		return nil
	}
	ids := triIDs
	if ids == nil {
		ids = make([]int, m.Triangles)
		for i := range ids {
			ids[i] = i
		}
	}
	cdf := make([]float64, len(ids))
	sum := 0.0
	for k, id := range ids {
		sum += m.Areas[id]
		cdf[k] = sum
	}
	if sum <= 0 {
		return nil
	}
	out := make([]samplePoint, 0, n)
	for j := 1; j <= n; j++ {
		i := j + shift
		v := halton(i, 2) * sum
		k := sort.SearchFloat64s(cdf, v)
		if k >= len(ids) {
			k = len(ids) - 1
		}
		id := ids[k]
		a, b, c := m.tri(id)
		u, w := math.Sqrt(halton(i, 3)), halton(i, 5)
		p := add(mul(a, 1-u), add(mul(b, u*(1-w)), mul(c, u*w)))
		out = append(out, samplePoint{p: p, tri: id})
	}
	return out
}

func faceIDsInBox(m *Mesh, lo, hi V) ([]int, int, float64) {
	var ids []int
	area := 0.0
	for f := 0; f < m.Triangles; f++ {
		a, b, c := m.tri(f)
		cen := mul(add(add(a, b), c), 1.0/3.0)
		if cen[0] < lo[0] || cen[0] > hi[0] || cen[1] < lo[1] || cen[1] > hi[1] || cen[2] < lo[2] || cen[2] > hi[2] {
			continue
		}
		ids = append(ids, f)
		area += m.Areas[f]
	}
	return ids, len(ids), area
}

// --- comparisons ---

type AxisReport struct {
	InputMin              [3]float64 `json:"inputMin"`
	InputMax              [3]float64 `json:"inputMax"`
	InputSpan             [3]float64 `json:"inputSpan"`
	OutputMin             [3]float64 `json:"outputMin"`
	OutputMax             [3]float64 `json:"outputMax"`
	OutputSpan            [3]float64 `json:"outputSpan"`
	MinDeltaAbs           [3]float64 `json:"minDeltaAbs"`
	MaxDeltaAbs           [3]float64 `json:"maxDeltaAbs"`
	SpanDeltaAbs          [3]float64 `json:"spanDeltaAbs"`
	MinDeltaRel           [3]float64 `json:"minDeltaRel"`
	MaxDeltaRel           [3]float64 `json:"maxDeltaRel"`
	SpanDeltaRel          [3]float64 `json:"spanDeltaRel"`
	ExtremaAbsErrors      [6]float64 `json:"extremaAbsErrors"`
	ExtremaRelErrors      [6]float64 `json:"extremaRelErrors"`
	MaxAbsError           float64    `json:"maxAbsError"`
	MaxRelError           float64    `json:"maxRelError"`
	Goal                  float64    `json:"goal"`
	MaxErrorOverGoal      float64    `json:"maxErrorOverGoal"`
	MaxErrorOverBBoxDiag  float64    `json:"maxErrorOverBBoxDiag"`
	Passed                bool       `json:"passed"`
}

func axisCompare(ref, out *Mesh, goal float64) AxisReport {
	inMin := [3]float64{ref.Lo[0], ref.Lo[1], ref.Lo[2]}
	inMax := [3]float64{ref.Hi[0], ref.Hi[1], ref.Hi[2]}
	outMin := [3]float64{out.Lo[0], out.Lo[1], out.Lo[2]}
	outMax := [3]float64{out.Hi[0], out.Hi[1], out.Hi[2]}
	r := AxisReport{InputMin: inMin, InputMax: inMax, OutputMin: outMin, OutputMax: outMax, Goal: goal}
	for k := 0; k < 3; k++ {
		r.InputSpan[k] = inMax[k] - inMin[k]
		r.OutputSpan[k] = outMax[k] - outMin[k]
		r.MinDeltaAbs[k] = outMin[k] - inMin[k]
		r.MaxDeltaAbs[k] = outMax[k] - inMax[k]
		r.SpanDeltaAbs[k] = r.OutputSpan[k] - r.InputSpan[k]
		rel := func(x float64) float64 {
			if r.InputSpan[k] == 0 {
				return 0
			}
			return math.Abs(x) / r.InputSpan[k]
		}
		r.MinDeltaRel[k], r.MaxDeltaRel[k], r.SpanDeltaRel[k] = rel(r.MinDeltaAbs[k]), rel(r.MaxDeltaAbs[k]), rel(r.SpanDeltaAbs[k])
		r.ExtremaAbsErrors[k] = math.Abs(r.MinDeltaAbs[k])
		r.ExtremaAbsErrors[3+k] = math.Abs(r.MaxDeltaAbs[k])
		r.ExtremaRelErrors[k] = r.MinDeltaRel[k]
		r.ExtremaRelErrors[3+k] = r.MaxDeltaRel[k]
		r.MaxAbsError = math.Max(r.MaxAbsError, math.Max(r.ExtremaAbsErrors[k], math.Max(r.ExtremaAbsErrors[3+k], math.Abs(r.SpanDeltaAbs[k]))))
		r.MaxRelError = math.Max(r.MaxRelError, math.Max(r.ExtremaRelErrors[k], math.Max(r.ExtremaRelErrors[3+k], r.SpanDeltaRel[k])))
	}
	if goal > 0 {
		r.MaxErrorOverGoal = r.MaxAbsError / goal
	}
	if ref.Diag > 0 {
		r.MaxErrorOverBBoxDiag = r.MaxAbsError / ref.Diag
	}
	r.Passed = r.MaxAbsError <= goal+1e-12*ref.Scale
	return r
}

type VolumeCompareReport struct {
	Applicable               bool    `json:"applicable"`
	Passed                   bool    `json:"passed"`
	EquivalentWithinGoal     bool    `json:"equivalentDisplacementWithinGoal"`
	Reason                   string  `json:"reason"`
	InputVolume              float64 `json:"inputVolume"`
	OutputVolume             float64 `json:"outputVolume"`
	Delta                    float64 `json:"delta"`
	RelativeChangePercent    float64 `json:"relativeChangePercent"`
	InputSurfaceArea         float64 `json:"inputSurfaceArea"`
	EquivalentDisplacement   float64 `json:"equivalentDisplacement"`
	VolumeDriftPerSourceArea float64 `json:"volumeDriftPerSourceArea"`
	Goal                     float64 `json:"goal"`
	AllowedVolumeError       float64 `json:"allowedVolumeError"`
}

func volumeCompare(ref, out *Mesh, goal float64, refTopo, outTopo TopologyReport) VolumeCompareReport {
	vi, ai := ref.signedVolumeArea()
	vo, _ := out.signedVolumeArea()
	r := VolumeCompareReport{
		Reason: "applicable only when both meshes are closed, consistently wound (0 pinched/winding) and positive signed volume; raw delta is always reported",
		Goal: goal,
	}
	if finite64(vi) && finite64(vo) && finite64(ai) {
		r.InputVolume, r.OutputVolume, r.InputSurfaceArea = vi, vo, ai
		r.Delta = vo - vi
		if vi != 0 {
			r.RelativeChangePercent = 100 * (vo - vi) / vi
		}
		if ai > 0 {
			r.EquivalentDisplacement = math.Abs(vo-vi) / ai
			r.VolumeDriftPerSourceArea = r.Delta / ai
		}
		r.AllowedVolumeError = ai * goal
		r.EquivalentWithinGoal = r.EquivalentDisplacement <= goal+1e-12*ref.Scale
	}
	closedWound := refTopo.Closed && refTopo.PinchedVertices == 0 && refTopo.WindingErrors == 0 && outTopo.Closed && outTopo.PinchedVertices == 0 && outTopo.WindingErrors == 0
	if closedWound && vi > 0 && vo > 0 && ai > 0 && goal > 0 {
		r.Applicable = true
		r.Reason = ""
		r.Passed = math.Abs(r.Delta) <= r.AllowedVolumeError+1e-12*ref.Scale*ref.Scale*ref.Scale
	}
	return r
}

type LocalBin struct {
	OriginNormalized [3]float64 `json:"originNormalized"`
	BoundsNormalized [3]float64 `json:"boundsNormalized"`
	Stats            Stats      `json:"stats"`
}

type ErrorReport struct {
	ForwardPeak         [2]V      `json:"forwardPeakPair"`
	ReversePeak         [2]V      `json:"reversePeakPair"`
	ReferencePath       string    `json:"referencePath"`
	ReferenceSHA256     string    `json:"referenceSha256"`
	GoalSourceUnits     float64   `json:"goalSourceUnits"`
	IntrinsicExtentRef  float64   `json:"intrinsicExtentReference"`
	BBoxDiagonalRef     float64   `json:"sourceBBoxDiagonal"`
	SourceToOutput      Stats     `json:"sourceToOutput"`
	OutputToSource      Stats     `json:"outputToSource"`
	HighCurvatureTop5   Stats     `json:"highCurvatureTop5SourceSamples"`
	LocalWorstP95       float64   `json:"localWorstP95"`
	LocalWorstP95Norm   float64   `json:"localWorstP95NormBBoxDiag"`
	LocalWorstBin       *LocalBin `json:"localWorstBin,omitempty"`
	LocalWorstBins      []LocalBin `json:"localWorstBins"`
	LocalEligibleBins   int       `json:"localEligibleBins"`
	LocalMinBinSamples  int       `json:"localMinBinSamples"`
	ForwardSamples      int       `json:"forwardSamples"`
	ReverseSamples      int       `json:"reverseSamples"`
	SamplingProtocol    string    `json:"samplingProtocol"`
	FitPass             bool      `json:"fitPass"`
}

func errorCompare(ref, out *Mesh, refPath, refSHA string, goal, relGoal float64, fwdN, revN int) ErrorReport {
	refTree := newBVH(ref)
	outTree := newBVH(out)
	srcPts := areaSamples(ref, nil, fwdN, 1777)
	fwd := make([]float64, len(srcPts))
	fwdPts := make([]V, len(srcPts))
	fwdTri := make([]int, len(srcPts))
	var forwardPeak, reversePeak [2]V
	var forwardMax, reverseMax float64
	for i, q := range srcPts {
		d, _, near := outTree.nearest(q.p)
		if d > forwardMax {
			forwardMax, forwardPeak = d, [2]V{q.p, near}
		}
		fwd[i] = d
		fwdPts[i] = q.p
		fwdTri[i] = q.tri
	}
	// high-curvature top 5% using area-weighted vertex normals.
	vn := make([]V, len(ref.Pos)/3)
	for f := 0; f < ref.Triangles; f++ {
		a, b, c := ref.tri(f)
		n := cross(sub(b, a), sub(c, a))
		for _, id := range []int{ref.Idx[3*f], ref.Idx[3*f+1], ref.Idx[3*f+2]} {
			vn[id] = add(vn[id], n)
		}
	}
	for i := range vn {
		vn[i] = unit(vn[i])
	}
	curv := make([]float64, ref.Triangles)
	for f := 0; f < ref.Triangles; f++ {
		a, b, c := vn[ref.Idx[3*f]], vn[ref.Idx[3*f+1]], vn[ref.Idx[3*f+2]]
		curv[f] = 1 - math.Min(dot(a, b), math.Min(dot(b, c), dot(c, a)))
	}
	rank := make([]int, len(srcPts))
	for i := range rank {
		rank[i] = i
	}
	sort.SliceStable(rank, func(i, j int) bool {
		ci, cj := curv[fwdTri[rank[i]]], curv[fwdTri[rank[j]]]
		if ci == cj {
			return rank[i] < rank[j]
		}
		return ci > cj
	})
	hardN := len(rank) / 20
	if hardN < 1 {
		hardN = 1
	}
	high := make([]float64, hardN)
	for i := 0; i < hardN; i++ {
		high[i] = fwd[rank[i]]
	}
	// local 10-unit bins in normalized reference frame, >=20 samples.
	center := mul(add(ref.Lo, ref.Hi), 0.5)
	scale := ref.Scale
	bins := map[[3]int][]float64{}
	for i, p := range fwdPts {
		nx := (p[0] - center[0]) / scale
		ny := (p[1] - center[1]) / scale
		nz := (p[2] - center[2]) / scale
		k := [3]int{int(math.Floor(nx / 10)), int(math.Floor(ny / 10)), int(math.Floor(nz / 10))}
		bins[k] = append(bins[k], fwd[i])
	}
	type binEntry struct {
		key [3]int
		st  Stats
	}
	var eligible []binEntry
	for k, vals := range bins {
		if len(vals) < 20 {
			continue
		}
		eligible = append(eligible, binEntry{k, statsOf(vals, ref.Diag, goal)})
	}
	sort.Slice(eligible, func(i, j int) bool {
		if eligible[i].st.P95 != eligible[j].st.P95 {
			return eligible[i].st.P95 > eligible[j].st.P95
		}
		for k := 0; k < 3; k++ {
			if eligible[i].key[k] != eligible[j].key[k] {
				return eligible[i].key[k] < eligible[j].key[k]
			}
		}
		return false
	})
	localWorstP95 := 0.0
	localBins := make([]LocalBin, 0, 10)
	for i, e := range eligible {
		if i == 0 {
			localWorstP95 = e.st.P95
		}
		if i < 10 {
			localBins = append(localBins, LocalBin{
				OriginNormalized: [3]float64{float64(e.key[0]) * 10, float64(e.key[1]) * 10, float64(e.key[2]) * 10},
				BoundsNormalized: [3]float64{float64(e.key[0]) * 10, float64(e.key[1]) * 10, float64(e.key[2]) * 10},
				Stats:            e.st,
			})
		}
	}
	var worstBin *LocalBin
	if len(localBins) > 0 {
		b := localBins[0]
		worstBin = &b
	}
	revPts := areaSamples(out, nil, revN, 2813)
	rev := make([]float64, len(revPts))
	for i, q := range revPts {
		d, _, near := refTree.nearest(q.p)
		if d > reverseMax {
			reverseMax, reversePeak = d, [2]V{q.p, near}
		}
		rev[i] = d
	}
	fwdStats := statsOf(fwd, ref.Diag, goal)
	revStats := statsOf(rev, ref.Diag, goal)
	highStats := statsOf(high, ref.Diag, goal)
	fit := fwdStats.P95 <= goal && revStats.P95 <= goal && highStats.P95 <= goal && localWorstP95 <= goal
	return ErrorReport{
		ForwardPeak: forwardPeak, ReversePeak: reversePeak,
		ReferencePath: refPath, ReferenceSHA256: refSHA,
		GoalSourceUnits: goal, IntrinsicExtentRef: ref.intrinsicExtent(), BBoxDiagonalRef: ref.Diag,
		SourceToOutput: fwdStats, OutputToSource: revStats, HighCurvatureTop5: highStats,
		LocalWorstP95: localWorstP95, LocalWorstP95Norm: localWorstP95 / maxFloat(ref.Diag, 1e-300),
		LocalWorstBin: worstBin, LocalWorstBins: localBins, LocalEligibleBins: len(eligible), LocalMinBinSamples: 20,
		ForwardSamples: len(fwd), ReverseSamples: len(rev),
		SamplingProtocol: "Deterministic area-weighted Halton samples on triangles: forward ref->output (bases 2/3/5, sqrt barycentric, shift 1777), reverse output->ref (shift 2813); percentiles use sorted[(n-1)*q] lower-rank; high-curvature top 5% by 1-min(area-weighted vertex-normal dot); local bins floor(normalized coordinate/10) in ref frame (scale=Extent/100, bbox center), eligible >=20 samples; distances normalized by ref AABB diagonal and by absolute goal = relative_goal * ref intrinsic extent (goal computed from primary raw source in driver).",
		FitPass: fit,
	}
}

func maxFloat(a, b float64) float64 {
	if a > b {
		return a
	}
	return b
}

type RegionReport struct {
	Name             string             `json:"name"`
	Description      string             `json:"description"`
	Min              [3]float64         `json:"boxMin"`
	Max              [3]float64         `json:"boxMax"`
	ReportOnlyCombined bool             `json:"reportOnlyCombined"`
	FaceSelection    string             `json:"faceSelection"`
	SourceTriangles  int                `json:"sourceTriangles"`
	SourceArea       float64            `json:"sourceArea"`
	OutputTriangles  int                `json:"outputTriangles"`
	OutputArea       float64            `json:"outputArea"`
	AreaRatioOutOverSource float64      `json:"areaRatioOutOverSource"`
	Forward          Stats              `json:"forwardRegionSamplesToFullOutput"`
	Reverse          Stats              `json:"reverseOutputRegionSamplesToFullSource"`
	NormalDeviation  SimpleStats        `json:"normalDeviationDegrees"`
	ReliefHeightRMS  float64            `json:"reliefHeightRMS"`
	ReliefSignedMean float64            `json:"reliefSignedMean"`
	ForwardSamples   int                `json:"forwardSamples"`
	ReverseSamples   int                `json:"reverseSamples"`
	NormalMethod     string             `json:"normalMethod"`
}

type RegionConfig struct {
	Name               string     `json:"name"`
	Description        string     `json:"description"`
	Min                [3]float64 `json:"min"`
	Max                [3]float64 `json:"max"`
	ReportOnlyCombined bool       `json:"reportOnlyCombined,omitempty"`
	Disjoint           *bool      `json:"disjoint,omitempty"`
}

type RegionsConfig struct {
	Source     string       `json:"source"`
	Regions    []RegionConfig `json:"regions"`
	Provenance string       `json:"provenance"`
}

func regionCompare(ref, out *Mesh, refTree, outTree *BVH, goal float64, cfg RegionsConfig, nSamples int) []RegionReport {
	var reports []RegionReport
	for ri, reg := range cfg.Regions {
		lo := V{reg.Min[0], reg.Min[1], reg.Min[2]}
		hi := V{reg.Max[0], reg.Max[1], reg.Max[2]}
		srcIDs, srcCount, srcArea := faceIDsInBox(ref, lo, hi)
		outIDs, outCount, outArea := faceIDsInBox(out, lo, hi)
		rr := RegionReport{
			Name: reg.Name, Description: reg.Description, Min: reg.Min, Max: reg.Max,
			ReportOnlyCombined: reg.ReportOnlyCombined,
			FaceSelection: "triangle area-weighted centroid inside axis-aligned box (inclusive); restricted samples are drawn only from faces in the box and measured to the full opposite mesh",
			SourceTriangles: srcCount, SourceArea: srcArea,
			OutputTriangles: outCount, OutputArea: outArea,
			NormalMethod: "angle between unit normal of the source region triangle carrying the area-weighted sample and unit normal of the nearest output triangle returned by the QA BVH; relief = dot(nearestOutputPoint - samplePoint, sourceTriangleNormal), RMS over forward region samples",
			ForwardSamples: nSamples, ReverseSamples: nSamples,
		}
		if srcArea > 0 {
			rr.AreaRatioOutOverSource = outArea / srcArea
		}
		if srcCount > 0 && srcArea > 0 {
			srcPts := areaSamples(ref, srcIDs, nSamples, 4001+ri*131)
			fwd := make([]float64, len(srcPts))
			angles := make([]float64, len(srcPts))
			reliefSq := 0.0
			reliefSum := 0.0
			for i, q := range srcPts {
				d, tri, closest := outTree.nearest(q.p)
				fwd[i] = d
				nrmS := ref.Normals[q.tri]
				if tri >= 0 {
					nrmO := out.Normals[tri]
					if vlen(nrmS) > 0 && vlen(nrmO) > 0 {
						cs := dot(nrmS, nrmO)
						if cs > 1 {
							cs = 1
						}
						if cs < -1 {
							cs = -1
						}
						angles[i] = math.Acos(cs) * 180 / math.Pi
					}
					sv := dot(sub(closest, q.p), nrmS)
					reliefSq += sv * sv
					reliefSum += sv
				}
			}
			rr.Forward = statsOf(fwd, ref.Diag, goal)
			rr.NormalDeviation = simpleStatsOf(angles)
			if len(srcPts) > 0 {
				rr.ReliefHeightRMS = math.Sqrt(reliefSq / float64(len(srcPts)))
				rr.ReliefSignedMean = reliefSum / float64(len(srcPts))
			}
		}
		if outCount > 0 && outArea > 0 {
			outPts := areaSamples(out, outIDs, nSamples, 8001+ri*137)
			rev := make([]float64, len(outPts))
			for i, q := range outPts {
				d, _, _ := refTree.nearest(q.p)
				rev[i] = d
			}
			rr.Reverse = statsOf(rev, ref.Diag, goal)
		}
		reports = append(reports, rr)
	}
	return reports
}

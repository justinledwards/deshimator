package solver

import (
	"fmt"
	"math"
	"sort"
	"time"
)

const (
	mixedTrimGroupAngleDeg     = 25.0
	mixedTrimRelativeFit       = .00085
	mixedTrimChordPercent      = 8.0
	mixedTrimJointPolicy       = "shared trim vertices and edges are immutable; no joint shared-boundary simplification was attempted"
	mixedTrimFullBandMaxGapRad = math.Pi / 4
)

// MixedTrimCandidate records one area-weighted analytic candidate from the
// measured detector. Planes are handled by exact and measured-fit planar
// fixed-trim stages; cylindrical and conic candidates are routed only after
// the fixed-trim local gates pass.
type MixedTrimCandidate struct {
	StableID          string  `json:"stableId"`
	Kind              string  `json:"kind"`
	Faces             int     `json:"faces"`
	Area              float64 `json:"area"`
	AreaFraction      float64 `json:"areaFraction"`
	HeldOutVertices   int     `json:"heldOutVertices"`
	HeldOutVertexP95  float64 `json:"heldOutVertexP95"`
	MaxVertexError    float64 `json:"maxVertexError"`
	NormalP95         float64 `json:"normalP95"`
	FitTolerance      float64 `json:"fitTolerance"`
	DetectionAngleDeg float64 `json:"detectionAngleDeg"`
	Decision          string  `json:"decision"`
}

// MixedTrimRegionRecord records one fixed-trim analytic interior replacement.
// Boundary edges are the original shared/free trim edges; the replacement uses
// only those vertices inside the patch and no new boundary vertices.
type MixedTrimRegionRecord struct {
	StableID                       string  `json:"stableId"`
	Kind                           string  `json:"kind"`
	SourceFaces                    int     `json:"sourceFaces"`
	OutputFaces                    int     `json:"outputFaces"`
	BoundaryLoops                  int     `json:"boundaryLoops"`
	BoundaryEdges                  int     `json:"boundaryEdges"`
	BoundaryVerticesBefore         int     `json:"boundaryVerticesBefore"`
	BoundaryVertices               int     `json:"boundaryVertices"`
	FreeBoundaryVerticesSimplified int     `json:"freeBoundaryVerticesSimplified"`
	SharedBoundaryVertices         int     `json:"sharedBoundaryVertices"`
	InteriorVerticesBefore         int     `json:"interiorVerticesBefore"`
	InteriorVerticesAfter          int     `json:"interiorVerticesAfter"`
	BandAngularCoverageDeg         float64 `json:"bandAngularCoverageDeg"`
	SourceArea                     float64 `json:"sourceArea"`
	CandidateArea                  float64 `json:"candidateArea"`
	SourceCentroidMaxError         float64 `json:"sourceCentroidMaxError"`
	CandidateCentroidMaxError      float64 `json:"candidateCentroidMaxError"`
	SourceNormalMaxDegrees         float64 `json:"sourceNormalMaxDegrees"`
	CandidateNormalMaxDegrees      float64 `json:"candidateNormalMaxDegrees"`
	Accepted                       bool    `json:"accepted"`
	Reason                         string  `json:"reason,omitempty"`
}

// MixedTrimReport is the opt-in connected mixed-surface fixed-trim route
// report. It records the measured detector candidates, local replacement
// gates, trim preservation, and the whole-model guarded comparison.
type MixedTrimReport struct {
	Mode                  string                  `json:"mode"`
	Units                 string                  `json:"units"`
	AngleDeg              float64                 `json:"angleDeg"`
	DetectionAnglesDeg    []float64               `json:"detectionAnglesDeg,omitempty"`
	FitTolerance          float64                 `json:"fitTolerance"`
	ChordPercent          float64                 `json:"chordPercent"`
	TotalArea             float64                 `json:"totalArea"`
	PlaneArea             float64                 `json:"planeArea"`
	CylinderArea          float64                 `json:"cylinderArea"`
	ConeArea              float64                 `json:"coneArea"`
	Candidates            []MixedTrimCandidate    `json:"candidates,omitempty"`
	Regions               []MixedTrimRegionRecord `json:"regions,omitempty"`
	Planar                *PlanarRegionStats      `json:"planar,omitempty"`
	ReplacedPlanar        int                     `json:"replacedPlanar"`
	ReplacedMeasuredPlane int                     `json:"replacedMeasuredPlane"`
	ReplacedAnalytic      int                     `json:"replacedAnalytic"`
	Replaced              int                     `json:"replaced"`
	Rejected              int                     `json:"rejected"`
	ComponentsBefore      int                     `json:"componentsBefore"`
	ComponentsAfter       int                     `json:"componentsAfter"`
	EulerBefore           int                     `json:"eulerBefore"`
	EulerAfter            int                     `json:"eulerAfter"`
	JointBoundaryPolicy   string                  `json:"jointBoundaryPolicy"`
	JointSimplified       int                     `json:"jointSharedBoundarySimplified"`
	SourceTriangles       int                     `json:"sourceTriangles"`
	OutputTriangles       int                     `json:"outputTriangles"`
	Applied               bool                    `json:"applied"`
	Fallback              bool                    `json:"fallback"`
	FallbackReason        string                  `json:"fallbackReason,omitempty"`
	ElapsedMS             float64                 `json:"elapsedMs"`
}

type mixedTrimOutcome struct {
	Mesh    Mesh
	Locks   []bool
	Report  *MixedTrimReport
	Applied bool
}

type mixedTrimRing struct {
	loop []int
	row  structuredRow
}

func mixedAnalyticRadial(r PrimitiveRegion, p Vec) (h, rad, expected float64) {
	rel := sub(p, r.Origin)
	h = dot(rel, r.Axis)
	radial := sub(rel, mul(r.Axis, h))
	rad = norm(radial)
	expected = r.RadiusAtOrigin + r.Slope*h
	return h, rad, expected
}

// mixedAnalyticFit measures the actual source/candidate analytic fit at face
// centroids. It is a local measured witness, not a global error guarantee.
func mixedAnalyticFit(P []Vec, faces [][3]int, r PrimitiveRegion) (centroidMax, normalMaxDeg float64) {
	normScale := math.Sqrt(1 + r.Slope*r.Slope)
	for _, f := range faces {
		a, b, c := P[f[0]], P[f[1]], P[f[2]]
		n := unit(cross(sub(b, a), sub(c, a)))
		if !(norm(cross(sub(b, a), sub(c, a))) > 0) {
			continue
		}
		center := mul(add(add(a, b), c), 1./3)
		h, rad, expected := mixedAnalyticRadial(r, center)
		if expected <= 0 {
			return math.Inf(1), 180
		}
		err := math.Abs(rad-expected) / normScale
		centroidMax = max(centroidMax, err)
		rel := sub(center, r.Origin)
		radial := sub(rel, mul(r.Axis, h))
		if norm(radial) > 1e-15 {
			analytic := unit(sub(unit(radial), mul(r.Axis, r.Slope)))
			d := math.Abs(dot(analytic, n))
			normalMaxDeg = max(normalMaxDeg, math.Acos(max(-1., min(1., d)))*180/math.Pi)
		}
	}
	return centroidMax, normalMaxDeg
}

// mixedPlaneFit measures face-centroid deviation from the measured plane and
// face-normal deviation from the fitted normal. Plane centroids are the
// natural analogue of the cylinder/cone centroid witness.
func mixedPlaneFit(P []Vec, faces [][3]int, r PrimitiveRegion) (centroidMax, normalMaxDeg float64) {
	for _, f := range faces {
		a, b, c := P[f[0]], P[f[1]], P[f[2]]
		n := cross(sub(b, a), sub(c, a))
		if norm(n) <= 0 {
			continue
		}
		normal := unit(n)
		center := mul(add(add(a, b), c), 1./3)
		centroidMax = max(centroidMax, math.Abs(dot(sub(center, r.Origin), r.Axis)))
		normalMaxDeg = max(normalMaxDeg, math.Acos(max(-1., min(1., math.Abs(dot(normal, r.Axis)))))*180/math.Pi)
	}
	return centroidMax, normalMaxDeg
}

// mixedTrimValidateReplacement is the shared fixed-trim gate: every original
// boundary edge must appear exactly once, every interior edge exactly twice,
// no face may be degenerate or duplicated, and the new winding must agree
// with the original region boundary (all match in one direction).
func mixedTrimValidateReplacement(P []Vec, faces [][3]int, boundary map[edgeKey][2]int) bool {
	edgeCount := map[edgeKey]int{}
	edgeDir := map[edgeKey][2]int{}
	faceSeen := map[[3]int]bool{}
	for _, t := range faces {
		if t[0] == t[1] || t[1] == t[2] || t[0] == t[2] || faceSeen[faceKey3(t)] {
			return false
		}
		faceSeen[faceKey3(t)] = true
		pa, pb, pc := P[t[0]], P[t[1]], P[t[2]]
		if norm(cross(sub(pb, pa), sub(pc, pa))) < 1e-7 {
			return false
		}
		for j := 0; j < 3; j++ {
			a, b := t[j], t[(j+1)%3]
			k := edge(a, b)
			edgeCount[k]++
			if edgeCount[k] == 1 {
				edgeDir[k] = [2]int{a, b}
			} else if edgeCount[k] == 2 {
				if edgeDir[k] == [2]int{a, b} {
					return false
				}
			} else {
				return false
			}
		}
	}
	for k := range boundary {
		if edgeCount[k] != 1 {
			return false
		}
	}
	for k, cnt := range edgeCount {
		_, isBoundary := boundary[k]
		if isBoundary && cnt != 1 || !isBoundary && cnt != 2 {
			return false
		}
	}
	match, mismatch := 0, 0
	for k, srcDir := range boundary {
		d := edgeDir[k]
		if d == srcDir {
			match++
		} else if d[0] == srcDir[1] && d[1] == srcDir[0] {
			mismatch++
		} else {
			return false
		}
	}
	if match > 0 && mismatch > 0 {
		return false
	}
	if mismatch > 0 {
		for i := range faces {
			faces[i][1], faces[i][2] = faces[i][2], faces[i][1]
		}
	}
	return true
}

func mixedTrimPointSegment2(p, a, b [2]float64) (float64, bool) {
	dx, dy := b[0]-a[0], b[1]-a[1]
	l2 := dx*dx + dy*dy
	if l2 <= 0 {
		return math.Hypot(p[0]-a[0], p[1]-a[1]), false
	}
	t := ((p[0]-a[0])*dx + (p[1]-a[1])*dy) / l2
	if t < 0 || t > 1 {
		return math.Hypot(p[0]-a[0], p[1]-a[1]), false
	}
	qx, qy := a[0]+t*dx, a[1]+t*dy
	return math.Hypot(p[0]-qx, p[1]-qy), true
}

// mixedTrimSimplifyLoop removes only unlocked free-boundary vertices that lie
// within tol of the chord between their current neighbors. Shared trim
// vertices are locked. It is deterministic and keeps at least three vertices.
func mixedTrimSimplifyLoop(ids []int, l2 [][2]float64, locked []bool, tol float64) ([]int, [][2]float64, int) {
	if len(ids) <= 3 {
		return ids, l2, 0
	}
	cur := make([]int, len(ids))
	for i := range cur {
		cur[i] = i
	}
	removed := 0
	for len(cur) > 3 {
		found := -1
		n := len(cur)
		for k, idx := range cur {
			if locked[idx] {
				continue
			}
			prev, next := cur[(k-1+n)%n], cur[(k+1)%n]
			if d, inside := mixedTrimPointSegment2(l2[idx], l2[prev], l2[next]); inside && d <= tol {
				found = k
				break
			}
		}
		if found < 0 {
			break
		}
		cur = append(cur[:found], cur[found+1:]...)
		removed++
	}
	if removed == 0 {
		return ids, l2, 0
	}
	outIDs := make([]int, len(cur))
	out2 := make([][2]float64, len(cur))
	for i, k := range cur {
		outIDs[i], out2[i] = ids[k], l2[k]
	}
	return outIDs, out2, removed
}

// mixedTrimPlaneCandidate builds a measured-fit planar fixed-trim
// triangulation. It supports one outer loop and any number of hole loops,
// preserves every original shared trim vertex/edge, may remove only free
// boundary vertices that are collinear within a small fraction of the
// measured fit tolerance, uses no Steiner points, and rejects multiple outer
// loops or ambiguous loop classification.
func mixedTrimPlaneCandidate(P []Vec, F [][3]int, r PrimitiveRegion, loops [][]int,
	boundary map[edgeKey][2]int, shared map[int]bool, boundaryEdges int, goal float64) ([][3]int, MixedTrimRegionRecord, bool, string) {
	reject := func(reason string) ([][3]int, MixedTrimRegionRecord, bool, string) {
		return nil, MixedTrimRegionRecord{}, false, reason
	}
	axis := dropAxis(r.Axis)
	u, v := planeAxes(axis)
	sign := 1.0
	if r.Axis[axis] < 0 {
		sign = -1
	}
	tol := max(goal*1e-4, 1e-12)
	simplifiedLoops := make([][]int, len(loops))
	simplified2 := make([][][2]float64, len(loops))
	removedFree := 0
	for li, loop := range loops {
		locked := make([]bool, len(loop))
		for i, id := range loop {
			locked[i] = shared[id]
		}
		l2 := projectLoop2(loop, P, u, v)
		sids, s2, removed := mixedTrimSimplifyLoop(loop, l2, locked, tol)
		simplifiedLoops[li], simplified2[li] = sids, s2
		removedFree += removed
	}
	// The new boundary uses the simplified free chains and every original
	// shared edge. Verify the shared edges explicitly.
	triBoundary := map[edgeKey][2]int{}
	for _, loop := range simplifiedLoops {
		for k, a := range loop {
			b := loop[(k+1)%len(loop)]
			triBoundary[edge(a, b)] = [2]int{a, b}
		}
	}
	for k, dir := range boundary {
		if shared[dir[0]] && shared[dir[1]] {
			if nd, ok := triBoundary[k]; !ok || nd != dir {
				return reject("shared boundary edge changed by free-boundary simplification")
			}
		}
	}
	outerIdx := -1
	var holeIdx []int
	for li := range simplifiedLoops {
		ar := signedArea2Loop(simplified2[li]) * sign
		if ar > 0 {
			if outerIdx >= 0 {
				return reject("multiple planar outer trim loops")
			}
			outerIdx = li
		} else if ar < 0 {
			holeIdx = append(holeIdx, li)
		} else {
			return reject("zero-area planar trim loop")
		}
	}
	if outerIdx < 0 {
		return reject("no positive outer planar trim loop")
	}
	sort.SliceStable(holeIdx, func(i, j int) bool {
		mi, mj := math.MaxInt, math.MaxInt
		for _, id := range simplifiedLoops[holeIdx[i]] {
			mi = min(mi, id)
		}
		for _, id := range simplifiedLoops[holeIdx[j]] {
			mj = min(mj, id)
		}
		return mi < mj
	})
	outer := simplified2[outerIdx]
	holes := make([][][2]float64, len(holeIdx))
	allIDs := append([]int(nil), simplifiedLoops[outerIdx]...)
	for i, hi := range holeIdx {
		holes[i] = simplified2[hi]
		allIDs = append(allIDs, simplifiedLoops[hi]...)
	}
	tris, err := triangulateCap2(outer, holes)
	if err != nil {
		return reject("planar constrained triangulation failed")
	}
	newFaces := make([][3]int, 0, len(tris))
	for _, t := range tris {
		a, b, c := allIDs[t[0]], allIDs[t[1]], allIDs[t[2]]
		if a == b || b == c || c == a {
			return reject("planar triangulation produced a repeated vertex")
		}
		n := cross(sub(P[b], P[a]), sub(P[c], P[a]))
		if norm(n) < 1e-7 {
			return reject("planar triangulation produced a degenerate face")
		}
		if dot(n, r.Axis) < 0 {
			b, c = c, b
		}
		newFaces = append(newFaces, [3]int{a, b, c})
	}
	if len(newFaces) >= len(r.faceIDs) {
		return reject("measured planar candidate does not reduce the region triangle count")
	}
	if !mixedTrimValidateReplacement(P, newFaces, triBoundary) {
		return reject("fixed-trim planar local topology, boundary or orientation gate failed")
	}
	sourceArea, candidateArea := 0.0, 0.0
	for _, fi := range r.faceIDs {
		f := F[fi]
		sourceArea += norm(cross(sub(P[f[1]], P[f[0]]), sub(P[f[2]], P[f[0]]))) / 2
	}
	for _, t := range newFaces {
		candidateArea += norm(cross(sub(P[t[1]], P[t[0]]), sub(P[t[2]], P[t[0]]))) / 2
	}
	if math.Abs(candidateArea-sourceArea) > .02*max(sourceArea, 1e-12) {
		return reject("measured planar fixed-trim area changed by more than 2%")
	}
	srcFaces := make([][3]int, 0, len(r.faceIDs))
	for _, fi := range r.faceIDs {
		srcFaces = append(srcFaces, F[fi])
	}
	srcCentroidMax, srcNormalMax := mixedPlaneFit(P, srcFaces, r)
	candCentroidMax, candNormalMax := mixedPlaneFit(P, newFaces, r)
	if !finite(candCentroidMax) || candCentroidMax > srcCentroidMax*2+4*goal {
		return reject("candidate planar centroid fit regressed beyond the local bound")
	}
	origBoundarySet := map[int]bool{}
	for _, loop := range loops {
		for _, id := range loop {
			origBoundarySet[id] = true
		}
	}
	boundarySet := map[int]bool{}
	for _, loop := range simplifiedLoops {
		for _, id := range loop {
			boundarySet[id] = true
		}
	}
	interiorSeen := map[int]bool{}
	for _, fi := range r.faceIDs {
		for _, id := range F[fi] {
			if !origBoundarySet[id] {
				interiorSeen[id] = true
			}
		}
	}
	rec := MixedTrimRegionRecord{StableID: r.StableID, Kind: "plane", SourceFaces: len(r.faceIDs),
		OutputFaces: len(newFaces), BoundaryLoops: len(loops), BoundaryEdges: len(triBoundary),
		BoundaryVerticesBefore: len(origBoundarySet), BoundaryVertices: len(boundarySet),
		FreeBoundaryVerticesSimplified: removedFree, SharedBoundaryVertices: len(shared),
		InteriorVerticesBefore: len(interiorSeen), InteriorVerticesAfter: 0,
		SourceArea: sourceArea, CandidateArea: candidateArea,
		SourceCentroidMaxError: srcCentroidMax, CandidateCentroidMaxError: candCentroidMax,
		SourceNormalMaxDegrees: srcNormalMax, CandidateNormalMaxDegrees: candNormalMax,
		Accepted: true}
	return newFaces, rec, true, ""
}

func mixedTrimAngularCoverage(loops [][]int, P []Vec, r PrimitiveRegion) (coverageDeg, maxGapDeg float64) {
	u, v := extrusionFrame(r.Axis)
	var angles []float64
	for _, loop := range loops {
		for _, id := range loop {
			rel := sub(P[id], r.Origin)
			angles = append(angles, normalizeAngle(math.Atan2(dot(rel, v), dot(rel, u))))
		}
	}
	if len(angles) < 2 {
		return 0, 360
	}
	sort.Float64s(angles)
	gap := 2*math.Pi - angles[len(angles)-1] + angles[0]
	for i := 1; i < len(angles); i++ {
		gap = max(gap, angles[i]-angles[i-1])
	}
	maxGapDeg = gap * 180 / math.Pi
	return 360 - maxGapDeg, maxGapDeg
}

func mixedTrimCompactWithLocks(base Mesh, P []Vec, F [][3]int, locks []bool) (Mesh, []bool) {
	used := make([]bool, len(P))
	for _, f := range F {
		for _, id := range f {
			used[id] = true
		}
	}
	remap := make([]int, len(P))
	next := 0
	for i, u := range used {
		if u {
			remap[i] = next
			next++
		}
	}
	out := compact(P, F)
	out.Grid = base.Grid
	out.RollingSlabs = base.RollingSlabs
	out.LatticeBytes = base.LatticeBytes
	out.Samples = base.Samples
	out.Collapsed = base.Collapsed
	out.Heap = base.Heap
	out.Planar = base.Planar
	newLocks := make([]bool, next)
	for i, u := range used {
		if u && i < len(locks) && locks[i] {
			newLocks[remap[i]] = true
		}
	}
	out.planarLocks = newLocks
	return out, newLocks
}

func mixedTrimReject(report *MixedTrimReport, rec *MixedTrimCandidate, reason string) {
	rec.Decision = "rejected: " + reason
	report.Rejected++
}

type mixedTrimDetected struct {
	region PrimitiveRegion
	angle  float64
}

// mixedTrimDetect runs the measured, area-weighted detector at a small
// hierarchy of normal-grouping angles. Coarser valid regions are accepted
// first; finer angles are tried only for faces still unaccounted for, so a
// gently joined cylinder and cone can be split without fragmenting valid
// coarse cylinders. The 25 degree level is the established detector default.
func mixedTrimDetect(work Mesh, goal float64, nfaces int) ([]mixedTrimDetected, PrimitiveProbe, []float64) {
	levels := []float64{25, 16, 10, 6}
	covered := make([]bool, nfaces)
	coveredArea := 0.0
	var out []mixedTrimDetected
	var first PrimitiveProbe
	var used []float64
	for li, angle := range levels {
		probe := DetectAnalyticPrimitives(work, angle, goal)
		if li == 0 {
			first = probe
		}
		used = append(used, angle)
		if probe.TotalArea <= 0 {
			break
		}
		for _, r := range probe.Regions {
			if r.Kind != "plane" && r.Kind != "cylinder" && r.Kind != "cone" {
				continue
			}
			overlap := false
			for _, fi := range r.faceIDs {
				if fi < 0 || fi >= nfaces || covered[fi] {
					overlap = true
					break
				}
			}
			if overlap {
				continue
			}
			out = append(out, mixedTrimDetected{region: r, angle: angle})
			for _, fi := range r.faceIDs {
				covered[fi] = true
			}
			coveredArea += r.Area
		}
		if probe.TotalArea-coveredArea <= max(.02*probe.TotalArea, 1e-12) {
			break
		}
	}
	return out, first, used
}

// tryMixedTrimRoute applies the exact planar stage and then replaces the
// interior of verified full-azimuth cylindrical/conic bands while preserving
// every original boundary vertex and edge. Planar and band replacements never
// modify adjoining faces; shared trim is therefore solved once and unchanged.
func tryMixedTrimRoute(base Mesh, o BuildOptions) mixedTrimOutcome {
	start := time.Now()
	report := &MixedTrimReport{Mode: "mixed-fixed-trim", Units: "normalized solver units",
		AngleDeg: mixedTrimGroupAngleDeg, ChordPercent: mixedTrimChordPercent,
		JointBoundaryPolicy: mixedTrimJointPolicy, SourceTriangles: base.Triangles}
	outcome := mixedTrimOutcome{Report: report}
	fallback := func(reason string) mixedTrimOutcome {
		report.Applied = false
		report.Fallback = true
		report.FallbackReason = reason
		report.ElapsedMS = float64(time.Since(start)) / 1e6
		return outcome
	}
	if len(base.Index) == 0 || len(base.Position) == 0 {
		return fallback("empty source mesh")
	}
	src := weldScan(Scan{Position: base.Position, Index: base.Index})
	extent := IntrinsicExtent(src)
	goal := extent * mixedTrimRelativeFit
	report.FitTolerance = goal
	if extent <= 0 || goal <= 0 {
		return fallback("invalid intrinsic extent or fit tolerance")
	}
	beforeTopo := TopologyOf(base.Position, base.Index)
	report.ComponentsBefore, report.EulerBefore = beforeTopo.Components, beforeTopo.Euler
	report.ComponentsAfter, report.EulerAfter = beforeTopo.Components, beforeTopo.Euler

	// Planar patches are handled by the exact-coplanar constrained
	// triangulator, which preserves holes/relief, keeps boundary vertices
	// shared with adjoining faces, and only replaces when it reduces faces.
	work := SimplifyPlanarExact(base)
	if work.Planar != nil {
		report.Planar = work.Planar
		report.ReplacedPlanar = work.Planar.ReplacedComponents
	}
	P, F := circularMeshArrays(work)
	if len(F) == 0 {
		return fallback("planar stage produced no faces")
	}
	locks := make([]bool, len(P))
	if len(work.planarLocks) > 0 {
		copy(locks, work.planarLocks)
	}
	efaces := make(map[edgeKey][]int, len(F)*3)
	for fi, f := range F {
		for j := 0; j < 3; j++ {
			k := edge(f[j], f[(j+1)%3])
			efaces[k] = append(efaces[k], fi)
		}
	}
	detected, probe, usedAngles := mixedTrimDetect(work, goal, len(F))
	report.TotalArea = probe.TotalArea
	report.PlaneArea = probe.PlaneArea
	report.CylinderArea = probe.CylinderArea
	report.ConeArea = probe.ConeArea
	report.DetectionAnglesDeg = usedAngles

	regionStamp := make([]int, len(F))
	claimed := make([]bool, len(F))
	stamp := 0
	replacedFaces := make([]bool, len(F))
	replacements := map[int][][3]int{}
	replacedAnalytic := 0
	replacedMeasuredPlane := 0

	for ri := range detected {
		r := detected[ri].region
		cand := MixedTrimCandidate{StableID: r.StableID, Kind: r.Kind, Faces: r.Faces, Area: r.Area,
			AreaFraction: r.AreaFraction, HeldOutVertices: r.HeldOutVertices,
			HeldOutVertexP95: r.HeldOutVertexP95, MaxVertexError: r.MaxVertexError,
			NormalP95: r.NormalP95, FitTolerance: goal, DetectionAngleDeg: detected[ri].angle}
		report.Candidates = append(report.Candidates, cand)
		ci := len(report.Candidates) - 1
		if r.Kind != "plane" && r.Kind != "cylinder" && r.Kind != "cone" {
			mixedTrimReject(report, &report.Candidates[ci], "not a plane/cylinder/cone candidate")
			continue
		}
		if len(r.faceIDs) == 0 {
			mixedTrimReject(report, &report.Candidates[ci], "candidate has no face ids")
			continue
		}
		stamp++
		valid := true
		areaCheck := 0.0
		for _, fi := range r.faceIDs {
			if fi < 0 || fi >= len(F) || claimed[fi] || regionStamp[fi] == stamp {
				valid = false
				break
			}
			regionStamp[fi] = stamp
			f := F[fi]
			areaCheck += norm(cross(sub(P[f[1]], P[f[0]]), sub(P[f[2]], P[f[0]]))) / 2
		}
		if !valid {
			mixedTrimReject(report, &report.Candidates[ci], "face region maps ambiguously to the current mesh")
			continue
		}
		if math.Abs(areaCheck-r.Area) > 1e-6*max(1., r.Area) {
			mixedTrimReject(report, &report.Candidates[ci], "measured face area does not match the fitted region")
			continue
		}
		// Extract the region boundary with the original directed edges.
		boundary := map[edgeKey][2]int{}
		boundaryEdges := 0
		sharedBoundaryVertices := map[int]bool{}
		bad := false
		for _, fi := range r.faceIDs {
			f := F[fi]
			for j := 0; j < 3; j++ {
				a, b := f[j], f[(j+1)%3]
				k := edge(a, b)
				list := efaces[k]
				inside := 0
				for _, other := range list {
					if regionStamp[other] == stamp {
						inside++
					}
				}
				if len(list) == 2 && inside == 2 {
					continue
				}
				if inside != 1 || len(list) > 2 {
					bad = true
					break
				}
				if _, exists := boundary[k]; exists {
					bad = true
					break
				}
				boundary[k] = [2]int{a, b}
				boundaryEdges++
				if len(list) == 2 {
					sharedBoundaryVertices[a] = true
					sharedBoundaryVertices[b] = true
				}
			}
			if bad {
				break
			}
		}
		if bad {
			mixedTrimReject(report, &report.Candidates[ci], "non-manifold or ambiguous region boundary")
			continue
		}
		loops, ok := boundaryLoopsFromMap(boundary)
		if !ok || len(loops) == 0 {
			mixedTrimReject(report, &report.Candidates[ci], "invalid region boundary loops")
			continue
		}
		if r.Kind == "plane" {
			newFaces, rec, ok, reason := mixedTrimPlaneCandidate(P, F, r, loops, boundary, sharedBoundaryVertices, boundaryEdges, goal)
			if !ok {
				mixedTrimReject(report, &report.Candidates[ci], reason)
				continue
			}
			anchor := r.faceIDs[0]
			for _, fi := range r.faceIDs {
				claimed[fi] = true
				replacedFaces[fi] = true
			}
			replacements[anchor] = newFaces
			for _, loop := range loops {
				for _, id := range loop {
					locks[id] = true
				}
			}
			report.Regions = append(report.Regions, rec)
			report.Candidates[ci].Decision = "replaced with measured planar fixed trim"
			replacedMeasuredPlane++
			continue
		}
		if r.AngularCoverage < 300 {
			mixedTrimReject(report, &report.Candidates[ci], "angular coverage is not a full band")
			continue
		}
		if len(loops) != 2 {
			mixedTrimReject(report, &report.Candidates[ci], "region is not a two-boundary-loop full band")
			continue
		}
		coverage, maxGap := mixedTrimAngularCoverage(loops, P, r)
		if maxGap > mixedTrimFullBandMaxGapRad*180/math.Pi {
			mixedTrimReject(report, &report.Candidates[ci], "boundary loops do not cover a full azimuth band")
			continue
		}
		rings := make([]mixedTrimRing, 0, 2)
		valid = true
		for _, loop := range loops {
			row, ok := structuredLoopRow(loop, P, r.Origin, r.Axis)
			if !ok {
				valid = false
				break
			}
			rings = append(rings, mixedTrimRing{loop: loop, row: row})
		}
		if !valid {
			mixedTrimReject(report, &report.Candidates[ci], "boundary loop is not a star-shaped azimuth row")
			continue
		}
		sort.SliceStable(rings, func(i, j int) bool {
			hi := 0.0
			for _, id := range rings[i].loop {
				hh, _, _ := mixedAnalyticRadial(r, P[id])
				hi += hh
			}
			hj := 0.0
			for _, id := range rings[j].loop {
				hh, _, _ := mixedAnalyticRadial(r, P[id])
				hj += hh
			}
			hi /= float64(len(rings[i].loop))
			hj /= float64(len(rings[j].loop))
			if hi != hj {
				return hi < hj
			}
			return rings[i].row.ids[0] < rings[j].row.ids[0]
		})
		// Boundary vertices must lie on the measured analytic surface.
		normScale := math.Sqrt(1 + r.Slope*r.Slope)
		fitMax := 0.0
		for _, ring := range rings {
			for _, id := range ring.loop {
				_, rad, expected := mixedAnalyticRadial(r, P[id])
				if expected <= 0 {
					valid = false
					break
				}
				fitMax = max(fitMax, math.Abs(rad-expected)/normScale)
			}
			if !valid {
				break
			}
		}
		if !valid || fitMax > 2*goal+1e-12*max(1, extent) {
			mixedTrimReject(report, &report.Candidates[ci], "boundary vertex fit exceeds the measured fit tolerance")
			continue
		}
		// Local source fit (measured at face centroids).
		srcFaces := make([][3]int, 0, len(r.faceIDs))
		for _, fi := range r.faceIDs {
			srcFaces = append(srcFaces, F[fi])
		}
		srcCentroidMax, srcNormalMax := mixedAnalyticFit(P, srcFaces, r)
		newFaces, ok := zipperRows(rings[0].row, rings[1].row)
		if !ok || len(newFaces) < 2 {
			mixedTrimReject(report, &report.Candidates[ci], "zipper triangulation failed")
			continue
		}
		if len(newFaces) >= len(r.faceIDs) {
			mixedTrimReject(report, &report.Candidates[ci], "candidate does not reduce the region triangle count")
			continue
		}
		if !mixedTrimValidateReplacement(P, newFaces, boundary) {
			mixedTrimReject(report, &report.Candidates[ci], "fixed-trim local topology, boundary or orientation gate failed")
			continue
		}
		// Area preservation and measured source/candidate analytic fit.
		candidateArea, sourceArea := 0.0, 0.0
		for _, t := range newFaces {
			candidateArea += norm(cross(sub(P[t[1]], P[t[0]]), sub(P[t[2]], P[t[0]]))) / 2
		}
		for _, fi := range r.faceIDs {
			f := F[fi]
			sourceArea += norm(cross(sub(P[f[1]], P[f[0]]), sub(P[f[2]], P[f[0]]))) / 2
		}
		if math.Abs(candidateArea-sourceArea) > .02*max(sourceArea, 1e-12) {
			mixedTrimReject(report, &report.Candidates[ci], "fixed-trim band area changed by more than 2%")
			continue
		}
		candCentroidMax, candNormalMax := mixedAnalyticFit(P, newFaces, r)
		if !finite(candCentroidMax) || candCentroidMax > srcCentroidMax*2+4*goal {
			mixedTrimReject(report, &report.Candidates[ci], "candidate analytic centroid fit regressed beyond the local bound")
			continue
		}
		boundarySet := map[int]bool{}
		for _, loop := range loops {
			for _, id := range loop {
				boundarySet[id] = true
			}
		}
		interiorSeen := map[int]bool{}
		for _, fi := range r.faceIDs {
			for _, id := range F[fi] {
				if !boundarySet[id] {
					interiorSeen[id] = true
				}
			}
		}
		interiorBefore := len(interiorSeen)
		// Record and stage the replacement.
		anchor := r.faceIDs[0]
		for _, fi := range r.faceIDs {
			claimed[fi] = true
			replacedFaces[fi] = true
		}
		replacements[anchor] = newFaces
		replacedAnalytic++
		for _, loop := range loops {
			for _, id := range loop {
				locks[id] = true
			}
		}
		report.Regions = append(report.Regions, MixedTrimRegionRecord{
			StableID: r.StableID, Kind: r.Kind, SourceFaces: len(r.faceIDs), OutputFaces: len(newFaces),
			BoundaryLoops: len(loops), BoundaryEdges: boundaryEdges, BoundaryVerticesBefore: len(boundarySet),
			BoundaryVertices: len(boundarySet), SharedBoundaryVertices: len(sharedBoundaryVertices), InteriorVerticesBefore: interiorBefore,
			InteriorVerticesAfter: 0, BandAngularCoverageDeg: coverage,
			SourceArea: sourceArea, CandidateArea: candidateArea,
			SourceCentroidMaxError: srcCentroidMax, CandidateCentroidMaxError: candCentroidMax,
			SourceNormalMaxDegrees: srcNormalMax, CandidateNormalMaxDegrees: candNormalMax,
			Accepted: true,
		})
		report.Candidates[ci].Decision = "replaced with fixed original trim"
	}
	if replacedAnalytic == 0 && replacedMeasuredPlane == 0 {
		if report.ReplacedPlanar == 0 {
			report.Replaced = 0
			report.OutputTriangles = work.Triangles
			report.Applied = false
			report.Fallback = true
			report.FallbackReason = "no planar or cylindrical/conic fixed-trim region passed local gates"
			report.ElapsedMS = float64(time.Since(start)) / 1e6
			return outcome
		}
		// Planar-only candidate: the exact planar stage already preserved
		// shared boundaries and locked the replacement vertices.
		afterTopo := TopologyOf(work.Position, work.Index)
		report.ComponentsAfter, report.EulerAfter = afterTopo.Components, afterTopo.Euler
		if afterTopo.Components != beforeTopo.Components || afterTopo.Euler != beforeTopo.Euler {
			report.Replaced = 0
			report.Applied = false
			report.Fallback = true
			report.FallbackReason = fmt.Sprintf("planar-only component/euler gate failed: components %d->%d euler %d->%d",
				beforeTopo.Components, afterTopo.Components, beforeTopo.Euler, afterTopo.Euler)
			report.ElapsedMS = float64(time.Since(start)) / 1e6
			return outcome
		}
		report.OutputTriangles = work.Triangles
		report.Replaced = report.ReplacedPlanar
		report.Applied = true
		report.Fallback = false
		report.FallbackReason = ""
		report.ElapsedMS = float64(time.Since(start)) / 1e6
		outcome.Mesh, outcome.Locks, outcome.Applied = work, locks, true
		return outcome
	}
	// Build the final face list, preserving every untouched (adjoining) face.
	newFaces := make([][3]int, 0, len(F))
	for fi, f := range F {
		if replacedFaces[fi] {
			if nf, ok := replacements[fi]; ok {
				newFaces = append(newFaces, nf...)
			}
			continue
		}
		newFaces = append(newFaces, f)
	}
	mesh, finalLocks := mixedTrimCompactWithLocks(work, P, newFaces, locks)
	afterTopo := TopologyOf(mesh.Position, mesh.Index)
	report.ComponentsAfter, report.EulerAfter = afterTopo.Components, afterTopo.Euler
	report.OutputTriangles = mesh.Triangles
	if afterTopo.Components != beforeTopo.Components || afterTopo.Euler != beforeTopo.Euler {
		report.Replaced = 0
		report.Applied = false
		report.Fallback = true
		report.FallbackReason = fmt.Sprintf("component/euler gate failed: components %d->%d euler %d->%d",
			beforeTopo.Components, afterTopo.Components, beforeTopo.Euler, afterTopo.Euler)
		report.ElapsedMS = float64(time.Since(start)) / 1e6
		return outcome
	}
	report.ReplacedAnalytic = replacedAnalytic
	report.ReplacedMeasuredPlane = replacedMeasuredPlane
	report.Replaced = replacedAnalytic + replacedMeasuredPlane + report.ReplacedPlanar
	report.JointSimplified = 0
	report.Applied = true
	report.Fallback = false
	report.FallbackReason = ""
	report.ElapsedMS = float64(time.Since(start)) / 1e6
	outcome.Mesh, outcome.Locks, outcome.Applied = mesh, finalLocks, true
	return outcome
}

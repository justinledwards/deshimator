package meshfeatures

import (
	"fmt"
	"math"
	"math/rand/v2"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"testing"
	"time"
)

type labeledMesh struct {
	name      string
	p         []float64
	idx       []int
	trueSurf  []string // per-triangle ground-truth surface ("plane", "cylinder", "cone", "freeform")
	trueFeat  []string // per-triangle ground-truth feature ("", "fillet", "chamfer", "bore")
	truePatch []int    // per-triangle ground-truth CAD face ID (for boundary F1)
}

func (l *labeledMesh) addVert(v Vec) int {
	l.p = append(l.p, v[:]...)
	return len(l.p)/3 - 1
}

func (l *labeledMesh) addTri(a, b, c int, surf, feat string, patchID int) {
	l.idx = append(l.idx, a, b, c)
	l.trueSurf = append(l.trueSurf, surf)
	l.trueFeat = append(l.trueFeat, feat)
	l.truePatch = append(l.truePatch, patchID)
}

func (l *labeledMesh) addQuad(a, b, c, d int, surf, feat string, patchID int) {
	l.addTri(a, b, c, surf, feat, patchID)
	l.addTri(a, c, d, surf, feat, patchID)
}

// buildSubdividedFilletWalls constructs two planar walls joined by a 90-degree
// cylindrical fillet whose longitudinal strips are each subdivided into zSegs
// quads (mimicking subdivided CAD curved strips that bypass 8-face facet checks).
func buildSubdividedFilletWalls(arcSegs, zSegs int) labeledMesh {
	var m labeledMesh
	m.name = fmt.Sprintf("subdivided-fillet-walls(arc=%d,z=%d)", arcSegs, zSegs)
	const R = 2.0
	const span = 14.0
	// Build profile points: wall A (x=R, y=-8..0), arc (0..pi/2), wall B (x=0..-8, y=R).
	type ptInfo struct {
		p     Vec
		surf  string
		feat  string
		patch int
	}
	var pts []ptInfo
	for k := 0; k < 4; k++ {
		y := -8.0 + 8.0*float64(k)/4.0
		pts = append(pts, ptInfo{Vec{R, y, 0}, "plane", "", 0})
	}
	for k := 0; k <= arcSegs; k++ {
		a := (math.Pi / 2) * float64(k) / float64(arcSegs)
		pts = append(pts, ptInfo{Vec{R * math.Cos(a), R * math.Sin(a), 0}, "cylinder", "fillet", 1})
	}
	for k := 1; k <= 4; k++ {
		x := -8.0 * float64(k) / 4.0
		pts = append(pts, ptInfo{Vec{x, R, 0}, "plane", "", 2})
	}
	// Extrude along Z in zSegs strips.
	grid := make([][]int, len(pts))
	for i, pt := range pts {
		grid[i] = make([]int, zSegs+1)
		for j := 0; j <= zSegs; j++ {
			z := span * float64(j) / float64(zSegs)
			grid[i][j] = m.addVert(pt.p.add(Vec{0, 0, z}))
		}
	}
	for i := 0; i < len(pts)-1; i++ {
		surf, feat, pid := pts[i].surf, pts[i].feat, pts[i].patch
		if i < 4 {
			surf, feat, pid = "plane", "", 0
		} else if i < 4+arcSegs {
			surf, feat, pid = "cylinder", "fillet", 1
		} else {
			surf, feat, pid = "plane", "", 2
		}
		for j := 0; j < zSegs; j++ {
			m.addQuad(grid[i][j], grid[i+1][j], grid[i+1][j+1], grid[i][j+1], surf, feat, pid)
		}
	}
	return m
}

// buildFineRibbonCoarseParents builds two coarse flat walls joined by a
// densely tessellated cylindrical fillet (strong density & aspect jump across
// the tangent seam).
func buildFineRibbonCoarseParents() labeledMesh {
	var m labeledMesh
	m.name = "fine-ribbon-coarse-parents"
	const R = 1.8
	const span = 16.0
	const arcSegs = 20
	const zSegs = 12

	// Coarse wall A (single subdivided strip along Z, wide in Y)
	wallA := make([][2]int, zSegs+1)
	for j := 0; j <= zSegs; j++ {
		z := span * float64(j) / float64(zSegs)
		wallA[j][0] = m.addVert(Vec{R, -12, z})
		wallA[j][1] = m.addVert(Vec{R, 0, z})
	}
	for j := 0; j < zSegs; j++ {
		m.addQuad(wallA[j][0], wallA[j][1], wallA[j+1][1], wallA[j+1][0], "plane", "", 0)
	}

	// Fine cylindrical arc along Z
	arc := make([][]int, arcSegs+1)
	for i := 0; i <= arcSegs; i++ {
		a := (math.Pi / 2) * float64(i) / float64(arcSegs)
		arc[i] = make([]int, zSegs+1)
		for j := 0; j <= zSegs; j++ {
			z := span * float64(j) / float64(zSegs)
			if i == 0 {
				arc[i][j] = wallA[j][1]
			} else {
				arc[i][j] = m.addVert(Vec{R * math.Cos(a), R * math.Sin(a), z})
			}
		}
	}
	for i := 0; i < arcSegs; i++ {
		for j := 0; j < zSegs; j++ {
			m.addQuad(arc[i][j], arc[i+1][j], arc[i+1][j+1], arc[i][j+1], "cylinder", "fillet", 1)
		}
	}

	// Coarse wall B
	wallB := make([]int, zSegs+1)
	for j := 0; j <= zSegs; j++ {
		z := span * float64(j) / float64(zSegs)
		wallB[j] = m.addVert(Vec{-12, R, z})
	}
	for j := 0; j < zSegs; j++ {
		m.addQuad(arc[arcSegs][j], wallB[j], wallB[j+1], arc[arcSegs][j+1], "plane", "", 2)
	}
	return m
}

// buildRevolvedFanCapAndChamfer builds a closed revolved solid with a radial
// fan cap (pole valence 36), cylindrical wall, 45-degree conical chamfer, and
// tapered conical frustum.
func buildRevolvedFanCapAndChamfer(n int) labeledMesh {
	var m labeledMesh
	m.name = fmt.Sprintf("revolved-fan-cap-chamfer(n=%d)", n)
	rings := []struct {
		r, z float64
	}{
		{5.0, 0.0},
		{5.0, 7.0},
		{4.3, 7.7},
		{2.5, 12.0},
	}
	bottomCenter := m.addVert(Vec{0, 0, 0})
	topCenter := m.addVert(Vec{0, 0, 12.0})
	vRing := make([][]int, len(rings))
	for ri, rg := range rings {
		vRing[ri] = make([]int, n)
		for k := range n {
			a := 2 * math.Pi * float64(k) / float64(n)
			vRing[ri][k] = m.addVert(Vec{rg.r * math.Cos(a), rg.r * math.Sin(a), rg.z})
		}
	}
	for k := range n {
		kn := (k + 1) % n
		// Bottom planar fan cap (outward -Z)
		m.addTri(bottomCenter, vRing[0][kn], vRing[0][k], "plane", "", 0)
		// Cylinder wall
		m.addQuad(vRing[0][k], vRing[0][kn], vRing[1][kn], vRing[1][k], "cylinder", "", 1)
		// Conical chamfer / bevel transition
		m.addQuad(vRing[1][k], vRing[1][kn], vRing[2][kn], vRing[2][k], "cone", "", 2)
		// Tapered cone
		m.addQuad(vRing[2][k], vRing[2][kn], vRing[3][kn], vRing[3][k], "cone", "", 3)
		// Top planar fan cap (outward +Z)
		m.addTri(topCenter, vRing[3][k], vRing[3][kn], "plane", "", 4)
	}
	return m
}

// buildMixedFreeformSeam builds two smoothly joined non-analytic undulating
// patches with a sharp density jump across their shared G1 seam (x=0).
func buildMixedFreeformSeam() labeledMesh {
	var m labeledMesh
	m.name = "mixed-freeform-seam"
	height := func(x, y float64) float64 {
		// Smooth C1 across x=0 (both value and dx=0 at x=0), opposite curvature signs.
		if x < 0 {
			return 0.08*x*x*(1+0.25*math.Sin(0.5*y)) + 0.15*math.Cos(0.35*y)
		}
		return -0.07*x*x*(1+0.20*math.Cos(0.45*y)) + 0.15*math.Cos(0.35*y)
	}
	// Left patch: coarse grid (8 x 12) for x in [-10, 0], y in [-8, 8].
	// Right patch: dense grid (24 x 12) for x in [0, 10], y in [-8, 8] -> 3x density jump across x=0.
	const ny = 12
	const nxL = 8
	const nxR = 24
	xs := make([]float64, 0, nxL+nxR+1)
	for i := 0; i <= nxL; i++ {
		xs = append(xs, -10.0+10.0*float64(i)/float64(nxL))
	}
	for i := 1; i <= nxR; i++ {
		xs = append(xs, 10.0*float64(i)/float64(nxR))
	}
	grid := make([][]int, len(xs))
	for i, x := range xs {
		grid[i] = make([]int, ny+1)
		for j := 0; j <= ny; j++ {
			y := -8.0 + 16.0*float64(j)/float64(ny)
			grid[i][j] = m.addVert(Vec{x, y, height(x, y)})
		}
	}
	for i := 0; i < len(xs)-1; i++ {
		pid := 0
		if i >= nxL {
			pid = 1
		}
		for j := 0; j < ny; j++ {
			m.addQuad(grid[i][j], grid[i+1][j], grid[i+1][j+1], grid[i][j+1], "freeform", "", pid)
		}
	}
	return m
}

// buildSmoothFreeformNegative creates a uniform smooth undulating freeform
// sheet with NO analytic faces and NO abrupt pattern seams (false-positive test).
func buildSmoothFreeformNegative() labeledMesh {
	var m labeledMesh
	m.name = "smooth-freeform-negative"
	const nx, ny = 24, 24
	grid := make([][]int, nx+1)
	for i := 0; i <= nx; i++ {
		x := -10.0 + 20.0*float64(i)/float64(nx)
		grid[i] = make([]int, ny+1)
		for j := 0; j <= ny; j++ {
			y := -10.0 + 20.0*float64(j)/float64(ny)
			z := 1.4*math.Sin(0.32*x)*math.Cos(0.29*y) + 0.55*math.Cos(0.41*x+0.27*y)
			grid[i][j] = m.addVert(Vec{x, y, z})
		}
	}
	for i := 0; i < nx; i++ {
		for j := 0; j < ny; j++ {
			m.addQuad(grid[i][j], grid[i+1][j], grid[i+1][j+1], grid[i][j+1], "freeform", "", 0)
		}
	}
	return m
}

// transformLabeled applies a deterministic non-axis rotation, uniform scale,
// translation, triangle shuffle, and cyclic vertex permutation.
func transformLabeled(src labeledMesh, seed uint64) labeledMesh {
	rng := rand.New(rand.NewPCG(seed, 0x9e3779b97f4a7c15))
	z := Vec{0.41, -0.67, 0.62}.unit()
	x, y := z.basis()
	const scale = 1.73
	off := Vec{37.5, -19.25, 53.1}

	out := labeledMesh{
		name:      src.name + "/transformed",
		p:         make([]float64, len(src.p)),
		idx:       make([]int, len(src.idx)),
		trueSurf:  make([]string, len(src.trueSurf)),
		trueFeat:  make([]string, len(src.trueFeat)),
		truePatch: make([]int, len(src.truePatch)),
	}
	for i := 0; i < len(src.p); i += 3 {
		v := Vec(src.p[i : i+3])
		q := x.mul(v[0]).add(y.mul(v[1])).add(z.mul(v[2])).mul(scale).add(off)
		copy(out.p[i:], q[:])
	}
	nTri := len(src.idx) / 3
	perm := rng.Perm(nTri)
	for i, srcI := range perm {
		rot := rng.IntN(3)
		for k := range 3 {
			out.idx[3*i+k] = src.idx[3*srcI+(k+rot)%3]
		}
		out.trueSurf[i] = src.trueSurf[srcI]
		out.trueFeat[i] = src.trueFeat[srcI]
		out.truePatch[i] = src.truePatch[srcI]
	}
	return out
}

// irregularRetessellate performs deterministic non-uniform 1-to-3 centroid
// splits on ~45% of triangles (preserving exact surface geometry on planes
// and destroying uniform quad-strip regularity) to verify graceful degradation.
func irregularRetessellate(src labeledMesh, seed uint64) labeledMesh {
	rng := rand.New(rand.NewPCG(seed, 0x517cc1b727220a95))
	out := labeledMesh{
		name: src.name + "/irregular-retess",
		p:    slices.Clone(src.p),
	}
	nTri := len(src.idx) / 3
	for i := range nTri {
		a, b, c := src.idx[3*i], src.idx[3*i+1], src.idx[3*i+2]
		va := Vec(out.p[3*a : 3*a+3])
		vb := Vec(out.p[3*b : 3*b+3])
		vc := Vec(out.p[3*c : 3*c+3])
		// Split ~45% of planar faces at skewed barycentric coordinates (stays exact
		// on plane while creating irregular densities/aspect ratios without T-junctions).
		if src.trueSurf[i] == "plane" && rng.Float64() < 0.45 {
			w1 := 0.15 + 0.5*rng.Float64()
			w2 := 0.15 + (0.7-w1)*rng.Float64()
			w3 := 1 - w1 - w2
			mid := va.mul(w1).add(vb.mul(w2)).add(vc.mul(w3))
			m := out.addVert(mid)
			out.addTri(a, b, m, src.trueSurf[i], src.trueFeat[i], src.truePatch[i])
			out.addTri(b, c, m, src.trueSurf[i], src.trueFeat[i], src.truePatch[i])
			out.addTri(c, a, m, src.trueSurf[i], src.trueFeat[i], src.truePatch[i])
			continue
		}
		out.addTri(a, b, c, src.trueSurf[i], src.trueFeat[i], src.truePatch[i])
	}
	return out
}

type evalScore struct {
	surfAccArea  float64 // area-weighted surface class accuracy
	analyticPrec float64 // area-weighted analytic precision
	analyticRec  float64 // area-weighted analytic recall
	filletRec    float64 // area-weighted fillet/curved recall
	boundPrec    float64 // length-weighted CAD seam precision
	boundRec     float64 // length-weighted CAD seam recall
	boundF1      float64
	falsePosArea float64 // area fraction falsely labeled analytic on freeform
	regions      int
	elapsedMS    float64
}

func evaluateLabeled(t *testing.T, lm labeledMesh, disablePattern bool) (evalScore, *Report) {
	t.Helper()
	start := time.Now()
	r, err := Analyze(lm.p, lm.idx, Options{DisablePatternEvidence: disablePattern})
	elapsed := float64(time.Since(start).Microseconds()) / 1000.0
	if err != nil {
		t.Fatalf("%s (disablePattern=%t): Analyze failed: %v", lm.name, disablePattern, err)
	}
	checkReport(t, r)

	nTri := len(lm.idx) / 3
	var totalArea, surfMatch, trueAnalytic, predAnalytic, tpAnalytic, falsePos float64
	var trueFillet, tpFillet float64
	for i := range nTri {
		a, b, c := Vec(lm.p[3*lm.idx[3*i]:3*lm.idx[3*i]+3]), Vec(lm.p[3*lm.idx[3*i+1]:3*lm.idx[3*i+1]+3]), Vec(lm.p[3*lm.idx[3*i+2]:3*lm.idx[3*i+2]+3])
		area := b.sub(a).cross(c.sub(a)).length() * 0.5
		if area <= 0 {
			continue
		}
		totalArea += area
		rid := r.FaceRegion[i]
		predSurf := "unresolved"
		predFeat := ""
		if rid >= 0 {
			predSurf = r.Regions[rid].Surface
			predFeat = r.Regions[rid].Feature
		}
		if predSurf == lm.trueSurf[i] {
			surfMatch += area
		}
		isTrueAn := lm.trueSurf[i] != "freeform"
		isPredAn := predSurf != "freeform" && predSurf != "unresolved"
		if isTrueAn {
			trueAnalytic += area
		}
		if isPredAn {
			predAnalytic += area
			if isTrueAn && predSurf == lm.trueSurf[i] {
				tpAnalytic += area
			}
			if !isTrueAn {
				falsePos += area
			}
		}
		if lm.trueFeat[i] == "fillet" {
			trueFillet += area
			if predFeat == "fillet" || predSurf == "cylinder" {
				tpFillet += area
			}
		}
	}

	// Length-weighted interior CAD seam boundary precision/recall/F1.
	type eKey [2]int
	weld := map[Vec]int{}
	remap := make([]int, len(lm.p)/3)
	for i := range remap {
		v := Vec(lm.p[3*i : 3*i+3])
		id, ok := weld[v]
		if !ok {
			id = len(weld)
			weld[v] = id
		}
		remap[i] = id
	}
	inc := map[eKey][]int{}
	for i := range nTri {
		for k := range 3 {
			u, v := remap[lm.idx[3*i+k]], remap[lm.idx[3*i+(k+1)%3]]
			ek := eKey{min(u, v), max(u, v)}
			inc[ek] = append(inc[ek], i)
		}
	}
	var trueSeamLen, predSeamLen, tpSeamLen float64
	for ek, fs := range inc {
		if len(fs) != 2 {
			continue
		}
		f0, f1 := fs[0], fs[1]
		// Edge length from first matching vertex coords
		var p0, p1 Vec
		for _, k := range []int{0, 1, 2} {
			vi := lm.idx[3*f0+k]
			if remap[vi] == ek[0] {
				p0 = Vec(lm.p[3*vi : 3*vi+3])
			} else if remap[vi] == ek[1] {
				p1 = Vec(lm.p[3*vi : 3*vi+3])
			}
		}
		el := p1.sub(p0).length()
		isTrueSeam := lm.truePatch[f0] != lm.truePatch[f1]
		isPredSeam := r.FaceRegion[f0] != r.FaceRegion[f1]
		if isTrueSeam {
			trueSeamLen += el
		}
		if isPredSeam {
			predSeamLen += el
		}
		if isTrueSeam && isPredSeam {
			tpSeamLen += el
		}
	}
	div := func(a, b float64) float64 {
		if b > 0 {
			return a / b
		}
		return 1
	}
	bPrec := div(tpSeamLen, predSeamLen)
	bRec := div(tpSeamLen, trueSeamLen)
	bF1 := 0.
	if bPrec+bRec > 0 {
		bF1 = 2 * bPrec * bRec / (bPrec + bRec)
	}
	if trueSeamLen == 0 && predSeamLen == 0 {
		bF1 = 1
	}
	return evalScore{
		surfAccArea:  div(surfMatch, totalArea),
		analyticPrec: div(tpAnalytic, predAnalytic),
		analyticRec:  div(tpAnalytic, trueAnalytic),
		filletRec:    div(tpFillet, trueFillet),
		boundPrec:    bPrec,
		boundRec:     bRec,
		boundF1:      bF1,
		falsePosArea: falsePos / max(1e-12, totalArea),
		regions:      len(r.Regions),
		elapsedMS:    elapsed,
	}, r
}

func TestPatternSyntheticLabeledBenchmark(t *testing.T) {
	cases := []struct {
		mesh                  labeledMesh
		wantPatternGain       bool
		wantMinSurfAcc        float64
		wantMinBoundF1        float64
		wantZeroFalseAnalytic bool
	}{
		{
			mesh:            buildSubdividedFilletWalls(12, 10),
			wantPatternGain: true,
			wantMinSurfAcc:  0.99,
			wantMinBoundF1:  0.99,
		},
		{
			mesh:           buildFineRibbonCoarseParents(),
			wantMinSurfAcc: 0.99,
			wantMinBoundF1: 0.99,
		},
		{
			mesh:           buildRevolvedFanCapAndChamfer(36),
			wantMinSurfAcc: 0.99,
			wantMinBoundF1: 0.99,
		},
		{
			mesh:           buildMixedFreeformSeam(),
			wantMinSurfAcc: 0.99,
			wantMinBoundF1: 0.95,
		},
		{
			mesh:                  buildSmoothFreeformNegative(),
			wantMinSurfAcc:        0.99,
			wantMinBoundF1:        0.99,
			wantZeroFalseAnalytic: true,
		},
	}

	t.Log("Case | Mode | SurfAcc | AnPrec | AnRec | FilletRec | BoundP | BoundR | BoundF1 | FalsePos | Regions | Time(ms)")
	for _, tc := range cases {
		t.Run(tc.mesh.name, func(t *testing.T) {
			base, _ := evaluateLabeled(t, tc.mesh, true)
			pat, rPat := evaluateLabeled(t, tc.mesh, false)
			t.Logf("%-34s | base | %.4f | %.4f | %.4f | %.4f | %.4f | %.4f | %.4f | %.4f | %3d | %.2f",
				tc.mesh.name, base.surfAccArea, base.analyticPrec, base.analyticRec, base.filletRec,
				base.boundPrec, base.boundRec, base.boundF1, base.falsePosArea, base.regions, base.elapsedMS)
			t.Logf("%-34s | pat  | %.4f | %.4f | %.4f | %.4f | %.4f | %.4f | %.4f | %.4f | %3d | %.2f",
				tc.mesh.name, pat.surfAccArea, pat.analyticPrec, pat.analyticRec, pat.filletRec,
				pat.boundPrec, pat.boundRec, pat.boundF1, pat.falsePosArea, pat.regions, pat.elapsedMS)

			if pat.surfAccArea < tc.wantMinSurfAcc {
				for _, reg := range rPat.Regions {
					t.Logf("  region %d: surf=%s feat=%s tris=%d area=%.2f", reg.ID, reg.Surface, reg.Feature, reg.Triangles, reg.Area)
				}
				t.Errorf("surface accuracy %.4f < %.4f", pat.surfAccArea, tc.wantMinSurfAcc)
			}
			if pat.boundF1 < tc.wantMinBoundF1 {
				t.Errorf("boundary F1 %.4f < %.4f", pat.boundF1, tc.wantMinBoundF1)
			}
			if tc.wantZeroFalseAnalytic && pat.falsePosArea > 1e-6 {
				t.Errorf("false analytic area %.4f on smooth freeform negative", pat.falsePosArea)
			}
			if tc.wantPatternGain && pat.boundF1 <= base.boundF1 {
				t.Errorf("expected pattern-aware boundary F1 (%.4f) to improve over geometry-only baseline (%.4f)", pat.boundF1, base.boundF1)
			}
			if rPat.PatternStats == nil || !rPat.PatternStats.Enabled {
				t.Fatal("missing enabled PatternStats")
			}
		})
	}
}

func TestPatternTransformAndRetessellationInvariance(t *testing.T) {
	// 1. Transform/scale/reorder invariance on subdivided fillet walls & revolved fan cap.
	for _, baseMesh := range []labeledMesh{
		buildSubdividedFilletWalls(12, 10),
		buildRevolvedFanCapAndChamfer(36),
		buildMixedFreeformSeam(),
	} {
		t.Run(baseMesh.name+"/transform-invariance", func(t *testing.T) {
			s0, r0 := evaluateLabeled(t, baseMesh, false)
			xm := transformLabeled(baseMesh, 20261231)
			s1, r1 := evaluateLabeled(t, xm, false)

			if math.Abs(s0.surfAccArea-s1.surfAccArea) > 1e-4 || math.Abs(s0.boundF1-s1.boundF1) > 1e-4 || s0.regions != s1.regions {
				t.Errorf("transform variance: canonical=(acc=%.4f f1=%.4f regs=%d) vs transformed=(acc=%.4f f1=%.4f regs=%d)",
					s0.surfAccArea, s0.boundF1, s0.regions, s1.surfAccArea, s1.boundF1, s1.regions)
			}
			// Compare sorted arrangement maps and normalized pattern signatures.
			if fmt.Sprint(r0.PatternStats.ArrangementCounts) != fmt.Sprint(r1.PatternStats.ArrangementCounts) {
				t.Errorf("arrangement counts changed under rigid+scale+reorder transform: %v vs %v",
					r0.PatternStats.ArrangementCounts, r1.PatternStats.ArrangementCounts)
			}
			// Check fan_cap detection on revolved fan cap mesh.
			if baseMesh.name == "revolved-fan-cap-chamfer(n=36)" && r1.PatternStats.ArrangementCounts["fan_cap"] < 2 {
				t.Errorf("expected 2 fan_cap regions on transformed revolved part, got %v", r1.PatternStats.ArrangementCounts)
			}
		})
	}

	// 2. Irregular retessellation & coarse decimated variants must degrade
	// gracefully without introducing false positives.
	t.Run("irregular-retessellation", func(t *testing.T) {
		orig := buildSubdividedFilletWalls(12, 10)
		irreg := irregularRetessellate(orig, 20261231)
		base, _ := evaluateLabeled(t, irreg, true)
		pat, _ := evaluateLabeled(t, irreg, false)
		t.Logf("irregular retess: base(acc=%.4f f1=%.4f regs=%d) pat(acc=%.4f f1=%.4f regs=%d)",
			base.surfAccArea, base.boundF1, base.regions, pat.surfAccArea, pat.boundF1, pat.regions)
		if pat.surfAccArea < 0.99 || pat.boundF1 < 0.99 {
			t.Errorf("pattern evidence degraded on irregular retessellation: acc=%.4f f1=%.4f", pat.surfAccArea, pat.boundF1)
		}
	})

	t.Run("coarse-decimated-cylinder-fillet", func(t *testing.T) {
		// Coarse 6-segment fillet (15 deg per strip) + 2 longitudinal bands.
		coarse := buildSubdividedFilletWalls(6, 2)
		base, _ := evaluateLabeled(t, coarse, true)
		pat, _ := evaluateLabeled(t, coarse, false)
		t.Logf("coarse decimated: base(acc=%.4f f1=%.4f regs=%d) pat(acc=%.4f f1=%.4f regs=%d)",
			base.surfAccArea, base.boundF1, base.regions, pat.surfAccArea, pat.boundF1, pat.regions)
		if pat.surfAccArea < 0.99 || pat.falsePosArea > 1e-6 {
			t.Errorf("coarse decimated degraded: acc=%.4f fp=%.4f", pat.surfAccArea, pat.falsePosArea)
		}
	})
}

// largestConnectedComponent splits an STL by exact shared vertex coordinates
// and returns the largest edge-connected component (e.g. Trenchy body, not wheels).
func largestConnectedComponent(pos []float64, idx []int) ([]float64, []int, int) {
	nTri := len(idx) / 3
	weld := map[Vec]int{}
	remap := make([]int, len(pos)/3)
	for i := range remap {
		v := Vec(pos[3*i : 3*i+3])
		id, ok := weld[v]
		if !ok {
			id = len(weld)
			weld[v] = id
		}
		remap[i] = id
	}
	parent := make([]int, nTri)
	for i := range parent {
		parent[i] = i
	}
	var find func(int) int
	find = func(i int) int {
		for parent[i] != i {
			parent[i] = parent[parent[i]]
			i = parent[i]
		}
		return i
	}
	edges := make(map[[2]int]int, nTri*3/2)
	for i := range nTri {
		for k := range 3 {
			a, b := remap[idx[3*i+k]], remap[idx[3*i+(k+1)%3]]
			if a == b {
				continue
			}
			ek := [2]int{min(a, b), max(a, b)}
			if first, ok := edges[ek]; ok {
				ra, rb := find(i), find(first)
				if ra != rb {
					parent[ra] = rb
				}
			} else {
				edges[ek] = i
			}
		}
	}
	groups := map[int][]int{}
	for i := range nTri {
		r := find(i)
		groups[r] = append(groups[r], i)
	}
	if len(groups) == 1 {
		return pos, idx, 1
	}
	var lists [][]int
	for _, g := range groups {
		lists = append(lists, g)
	}
	sort.Slice(lists, func(i, j int) bool {
		if len(lists[i]) != len(lists[j]) {
			return len(lists[i]) > len(lists[j])
		}
		return lists[i][0] < lists[j][0]
	})
	best := lists[0]
	vmap := map[int]int{}
	var outP []float64
	outI := make([]int, 0, len(best)*3)
	for _, fi := range best {
		for k := range 3 {
			vi := idx[3*fi+k]
			nv, ok := vmap[vi]
			if !ok {
				nv = len(vmap)
				vmap[vi] = nv
				outP = append(outP, pos[3*vi:3*vi+3]...)
			}
			outI = append(outI, nv)
		}
	}
	return outP, outI, len(lists)
}

// TestPublicFixturesPatternBenchmark runs an apples-to-apples geometry-only
// vs pattern-aware benchmark on local public fixtures when CADIR_FIXTURES_DIR
// is supplied (e.g. .dsh-scratch/agy-regression/fixtures). Skips cleanly when
// unset so clean git exports need no external fixture files.
func TestPublicFixturesPatternBenchmark(t *testing.T) {
	dir := os.Getenv("CADIR_FIXTURES_DIR")
	if dir == "" {
		t.Skip("set CADIR_FIXTURES_DIR to benchmark public STL fixtures")
	}
	targets := []struct {
		file     string
		bodyOnly bool
	}{
		{"3DTrenchy.stl", true},
		{"LowPoly_Trenchy.stl", true},
		{"3DBenchy.stl", false},
		{"simple-gear-wheel.stl", false},
		{"ceramic-pot.stl", false},
		{"utah-teapot-solid.stl", false},
		{"spacer.stl", false},
	}

	t.Log("Fixture | Mode | Tris | Regions | Planes | Cyls | Cones | Fillets | Blends | Bores | Freeform% | Analytic% | StitchBands | ShiftSeams | Time(ms)")
	for _, tc := range targets {
		path := filepath.Join(dir, tc.file)
		if _, err := os.Stat(path); err != nil {
			t.Logf("skipping missing fixture %s", path)
			continue
		}
		f, err := os.Open(path)
		if err != nil {
			t.Fatal(err)
		}
		pos, idx, err := ReadSTL(f)
		f.Close()
		if err != nil {
			t.Fatal(err)
		}
		label := tc.file
		if tc.bodyOnly {
			var nComp int
			pos, idx, nComp = largestConnectedComponent(pos, idx)
			label = fmt.Sprintf("%s[body/%d]", tc.file, nComp)
		}
		for _, disable := range []bool{true, false} {
			mode := "pat "
			if disable {
				mode = "base"
			}
			t0 := time.Now()
			r, err := Analyze(pos, idx, Options{DisablePatternEvidence: disable})
			ms := float64(time.Since(t0).Microseconds()) / 1000.0
			if err != nil {
				t.Fatalf("%s (%s): %v", label, mode, err)
			}
			checkReport(t, r)
			var planes, cyls, cones, fillets, blends, bores, shiftSeams int
			var ffArea, anArea float64
			for _, reg := range r.Regions {
				switch reg.Surface {
				case "plane":
					planes++
					anArea += reg.Area
				case "cylinder":
					cyls++
					anArea += reg.Area
				case "cone":
					cones++
					anArea += reg.Area
				case "sphere", "torus":
					anArea += reg.Area
				case "freeform":
					ffArea += reg.Area
				}
				switch reg.Feature {
				case "fillet":
					fillets++
				case "blend":
					blends++
				case "bore":
					bores++
				}
			}
			for _, s := range r.Seams {
				if s.PatternShiftFraction >= 0.35 || s.AreaRatio >= 2.2 || s.AspectRatioJump >= 2.0 {
					shiftSeams++
				}
			}
			stitch := 0
			if r.PatternStats != nil {
				stitch = r.PatternStats.StitchBandRegions
			}
			t.Logf("%-28s | %s | %6d | %4d | %3d | %3d | %2d | %2d | %2d | %2d | %6.2f%% | %6.2f%% | %3d | %4d | %7.1f",
				label, mode, r.Triangles, len(r.Regions), planes, cyls, cones, fillets, blends, bores,
				100*ffArea/r.Area, 100*anArea/r.Area, stitch, shiftSeams, ms)
		}
	}
}

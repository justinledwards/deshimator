package meshfeatures

import (
	"fmt"
	"math"
	"math/rand"
	"os"
	"path/filepath"
	"sort"
	"testing"
	"time"
)

type subtypeLabeledMesh struct {
	name            string
	pos             []float64
	idx             []int
	faceSubtypeWant []string // expected subtype per triangle ("analytic", "near_planar", ..., "unresolved_freeform")
	expectedKind    string   // expected dominant freeform subtype
	maxSubpatches   int      // upper bound on subpatches to verify no oversegmentation
	isNegative      bool     // true => must stay unresolved_freeform with zero false positives
}

// buildHeightSheet constructs a watertight extruded-back thin solid whose top
// face is the exact parametric height surface z(u, v) on u, v in [-1, 1] scaled
// by halfSpan, and whose bottom/side faces are strictly planar ("analytic").
// Using a watertight closed box-bottom prevents open boundary artifacts while
// keeping the curved top face cleanly isolated by sharp >= 60° side walls.
func buildHeightSheet(name, wantKind string, halfSpan, baseZ float64, nx, ny int, fn func(u, v float64) float64, irregular bool, seed int64) subtypeLabeledMesh {
	var pos []float64
	var idx []int
	var labels []string
	addV := func(x, y, z float64) int {
		id := len(pos) / 3
		pos = append(pos, x, y, z)
		return id
	}
	addT := func(a, b, c int, lbl string) {
		idx = append(idx, a, b, c)
		labels = append(labels, lbl)
	}

	// Top grid vertices (nx+1) x (ny+1).
	top := make([][]int, nx+1)
	for i := 0; i <= nx; i++ {
		top[i] = make([]int, ny+1)
		u := -1 + 2*float64(i)/float64(nx)
		for j := 0; j <= ny; j++ {
			v := -1 + 2*float64(j)/float64(ny)
			top[i][j] = addV(u*halfSpan, v*halfSpan, fn(u, v))
		}
	}
	// Bottom grid vertices along the perimeter only? Using full bottom grid keeps
	// exact watertight edge sharing with side walls cleanly.
	bot := make([][]int, nx+1)
	for i := 0; i <= nx; i++ {
		bot[i] = make([]int, ny+1)
		u := -1 + 2*float64(i)/float64(nx)
		for j := 0; j <= ny; j++ {
			v := -1 + 2*float64(j)/float64(ny)
			bot[i][j] = addV(u*halfSpan, v*halfSpan, baseZ)
		}
	}

	rng := rand.New(rand.NewSource(seed))
	// Top curved surface: either structured quad diagonal or irregular 1-to-4
	// asymmetric interior split evaluated ON the exact mathematical surface fn(u, v).
	for i := 0; i < nx; i++ {
		u0 := -1 + 2*float64(i)/float64(nx)
		u1 := -1 + 2*float64(i+1)/float64(nx)
		for j := 0; j < ny; j++ {
			v0 := -1 + 2*float64(j)/float64(ny)
			v1 := -1 + 2*float64(j+1)/float64(ny)
			a, b, c, d := top[i][j], top[i+1][j], top[i+1][j+1], top[i][j+1]
			if irregular && (i+j)%2 == 0 {
				// Skewed interior point strictly inside cell, evaluated on exact fn(u, v).
				fu := 0.25 + 0.5*rng.Float64()
				fv := 0.25 + 0.5*rng.Float64()
				um := u0 + fu*(u1-u0)
				vm := v0 + fv*(v1-v0)
				mid := addV(um*halfSpan, vm*halfSpan, fn(um, vm))
				addT(a, b, mid, wantKind)
				addT(b, c, mid, wantKind)
				addT(c, d, mid, wantKind)
				addT(d, a, mid, wantKind)
			} else if irregular {
				// Alternate diagonal orientation.
				addT(a, b, d, wantKind)
				addT(b, c, d, wantKind)
			} else {
				addT(a, b, c, wantKind)
				addT(a, c, d, wantKind)
			}
		}
	}
	// Planar bottom face (outward normal -Z).
	for i := 0; i < nx; i++ {
		for j := 0; j < ny; j++ {
			addT(bot[i][j], bot[i+1][j+1], bot[i+1][j], "analytic")
			addT(bot[i][j], bot[i][j+1], bot[i+1][j+1], "analytic")
		}
	}
	// Four planar side walls.
	for i := 0; i < nx; i++ {
		// y = -halfSpan (normal -Y)
		addT(bot[i][0], bot[i+1][0], top[i+1][0], "analytic")
		addT(bot[i][0], top[i+1][0], top[i][0], "analytic")
		// y = +halfSpan (normal +Y)
		addT(bot[i+1][ny], bot[i][ny], top[i][ny], "analytic")
		addT(bot[i+1][ny], top[i][ny], top[i+1][ny], "analytic")
	}
	for j := 0; j < ny; j++ {
		// x = -halfSpan (normal -X)
		addT(bot[0][j+1], bot[0][j], top[0][j], "analytic")
		addT(bot[0][j+1], top[0][j], top[0][j+1], "analytic")
		// x = +halfSpan (normal +X)
		addT(bot[nx][j], bot[nx][j+1], top[nx][j+1], "analytic")
		addT(bot[nx][j], top[nx][j+1], top[nx][j], "analytic")
	}
	return subtypeLabeledMesh{
		name:            name,
		pos:             pos,
		idx:             idx,
		faceSubtypeWant: labels,
		expectedKind:    wantKind,
		maxSubpatches:   2,
	}
}

// buildRevolvedSolid constructs a closed 360° surface of revolution around Z
// with non-cylindrical/non-conical/non-spherical cubic meridian r(t), capped
// cleanly by two planar end discs.
func buildRevolvedSolid(name string, nTheta, nZ int, height float64, rFn func(t float64) float64, irregular bool, seed int64) subtypeLabeledMesh {
	var pos []float64
	var idx []int
	var labels []string
	addV := func(x, y, z float64) int {
		id := len(pos) / 3
		pos = append(pos, x, y, z)
		return id
	}
	addT := func(a, b, c int, lbl string) {
		idx = append(idx, a, b, c)
		labels = append(labels, lbl)
	}

	ring := make([][]int, nZ+1)
	for iz := 0; iz <= nZ; iz++ {
		t := -1 + 2*float64(iz)/float64(nZ)
		z := 0.5 * height * t
		r := rFn(t)
		ring[iz] = make([]int, nTheta)
		for it := 0; it < nTheta; it++ {
			th := 2 * math.Pi * float64(it) / float64(nTheta)
			ring[iz][it] = addV(r*math.Cos(th), r*math.Sin(th), z)
		}
	}
	rng := rand.New(rand.NewSource(seed))
	for iz := 0; iz < nZ; iz++ {
		t0 := -1 + 2*float64(iz)/float64(nZ)
		t1 := -1 + 2*float64(iz+1)/float64(nZ)
		for it := 0; it < nTheta; it++ {
			it1 := (it + 1) % nTheta
			a, b, c, d := ring[iz][it], ring[iz][it1], ring[iz+1][it1], ring[iz+1][it]
			if irregular && (iz+it)%2 == 0 {
				ft := 0.25 + 0.5*rng.Float64()
				fa := 0.25 + 0.5*rng.Float64()
				tm := t0 + ft*(t1-t0)
				th := 2 * math.Pi * (float64(it) + fa) / float64(nTheta)
				rm := rFn(tm)
				mid := addV(rm*math.Cos(th), rm*math.Sin(th), 0.5*height*tm)
				addT(a, b, mid, "axisymmetric")
				addT(b, c, mid, "axisymmetric")
				addT(c, d, mid, "axisymmetric")
				addT(d, a, mid, "axisymmetric")
			} else {
				addT(a, b, c, "axisymmetric")
				addT(a, c, d, "axisymmetric")
			}
		}
	}
	// Bottom & top planar end caps.
	cBot := addV(0, 0, -0.5*height)
	cTop := addV(0, 0, 0.5*height)
	for it := 0; it < nTheta; it++ {
		it1 := (it + 1) % nTheta
		addT(cBot, ring[0][it1], ring[0][it], "analytic")
		addT(cTop, ring[nZ][it], ring[nZ][it1], "analytic")
	}
	return subtypeLabeledMesh{
		name:            name,
		pos:             pos,
		idx:             idx,
		faceSubtypeWant: labels,
		expectedKind:    "axisymmetric",
		maxSubpatches:   2,
	}
}

// buildNarrowBlendSheet builds two perpendicular strictly planar walls joined
// tangentially by a classic CAD variable-radius fillet r(y) = 2.0 + 1.8*sin(pi*s).
// Neither wall is curved, and the blend cannot be fit by a plane, cylinder, cone,
// or 1D extrusion, testing blend_ribbon detection across all tessellations.
func buildNarrowBlendSheet(name string, nArc, nLen int, irregular bool, seed int64) subtypeLabeledMesh {
	var pos []float64
	var idx []int
	var labels []string
	addV := func(x, y, z float64) int {
		id := len(pos) / 3
		pos = append(pos, x, y, z)
		return id
	}
	addT := func(a, b, c int, lbl string) {
		idx = append(idx, a, b, c)
		labels = append(labels, lbl)
	}
	rad := func(s float64) float64 { return 0.9 + 0.7*math.Sin(math.Pi*s) }
	evalArc := func(s, th float64) (float64, float64, float64) {
		r := rad(s)
		return -r + r*math.Cos(th), 40 * s, -r + r*math.Sin(th)
	}

	grid := make([][]int, nLen+1)
	nProf := 4 + nArc + 4 + 1
	for iy := 0; iy <= nLen; iy++ {
		s := float64(iy) / float64(nLen)
		y := 40 * s
		r := rad(s)
		grid[iy] = make([]int, nProf)
		col := 0
		// Strictly planar top wall: z = 0, x in [-22, -r(s)]
		for i := 0; i <= 4; i++ {
			x := -22 + (22-r)*float64(i)/4
			grid[iy][col] = addV(x, y, 0)
			col++
		}
		// Variable-radius tangent blend arc: th from pi/2 down to 0
		for i := 1; i < nArc; i++ {
			th := 0.5 * math.Pi * float64(nArc-i) / float64(nArc)
			x, yy, z := evalArc(s, th)
			grid[iy][col] = addV(x, yy, z)
			col++
		}
		// Strictly planar side wall: x = 0, z in [-r(s), -22]
		for i := 0; i <= 4; i++ {
			z := -r - (22-r)*float64(i)/4
			grid[iy][col] = addV(0, y, z)
			col++
		}
	}
	rng := rand.New(rand.NewSource(seed))
	for iy := 0; iy < nLen; iy++ {
		s0 := float64(iy) / float64(nLen)
		s1 := float64(iy+1) / float64(nLen)
		for ip := 0; ip < nProf-1; ip++ {
			lbl := "analytic"
			isBlend := ip >= 4 && ip < 4+nArc
			if isBlend {
				lbl = "blend_ribbon"
			}
			a, b, c, d := grid[iy][ip], grid[iy][ip+1], grid[iy+1][ip+1], grid[iy+1][ip]
			if irregular && isBlend && (iy+ip)%2 == 0 {
				th0 := 0.5 * math.Pi * float64(nArc-(ip-4)) / float64(nArc)
				th1 := 0.5 * math.Pi * float64(nArc-(ip-3)) / float64(nArc)
				thm := th0 + (0.25+0.5*rng.Float64())*(th1-th0)
				sm := s0 + (0.25+0.5*rng.Float64())*(s1-s0)
				mx, my, mz := evalArc(sm, thm)
				mid := addV(mx, my, mz)
				addT(a, b, mid, lbl)
				addT(b, c, mid, lbl)
				addT(c, d, mid, lbl)
				addT(d, a, mid, lbl)
			} else {
				addT(a, b, c, lbl)
				addT(a, c, d, lbl)
			}
		}
	}
	return subtypeLabeledMesh{
		name:            name,
		pos:             pos,
		idx:             idx,
		faceSubtypeWant: labels,
		expectedKind:    "blend_ribbon",
		maxSubpatches:   2,
	}
}

// buildCompoundMultiParent builds a single C1-smooth freeform shell joining a
// quadratic elliptic parent (u < -0.1) and a flared cubic parent (u > 0.1)
// across a smooth transition band (u in [-0.1, 0.1]) with zero sharp creases,
// testing subpatch decomposition without Benchy-specific assumptions.
func buildCompoundMultiParent(name string, nx, ny int, irregular bool, seed int64) subtypeLabeledMesh {
	fn := func(u, v float64) float64 {
		// Smooth C1 Hermite blend weight w(u) over u in [-0.15, 0.15].
		t := clamp01((u + 0.15) / 0.30)
		w := t * t * (3 - 2*t)
		// Parent A (left): elliptic quadratic dome zA(u, v).
		zA := 2.4 * ((u+0.5)*(u+0.5) + 0.55*v*v)
		// Parent B (right): distinct flared cubic zB(u, v), matched in value/slope at u=0.
		uB := u - 0.5
		zB := 0.6 + 2.4*0.55*v*v + 3.2*(uB*uB*uB+0.6*uB*uB*v-0.45*uB*v*v+0.4*v*v*v+0.125)
		return (1-w)*zA + w*zB
	}
	lm := buildHeightSheet(name, "compound", 22.0, -14.0, nx, ny, fn, irregular, seed)
	lm.maxSubpatches = 6
	return lm
}

func transformSubtypeLabeled(lm subtypeLabeledMesh, seed int64) subtypeLabeledMesh {
	rng := rand.New(rand.NewSource(seed))
	// Non-axis-aligned rigid rotation + non-unit scale (2.37) + translation +
	// vertex & triangle order shuffle.
	ax, ay, az := 0.67, -1.13, 0.89
	cx, sx := math.Cos(ax), math.Sin(ax)
	cy, sy := math.Cos(ay), math.Sin(ay)
	cz, sz := math.Cos(az), math.Sin(az)
	rot := func(v Vec) Vec {
		// Rx then Ry then Rz
		y1, z1 := cx*v[1]-sx*v[2], sx*v[1]+cx*v[2]
		x2, z2 := cy*v[0]+sy*z1, -sy*v[0]+cy*z1
		return Vec{cz*x2 - sz*y1, sz*x2 + cz*y1, z2}
	}
	scale := 2.37
	shift := Vec{41.5, -28.2, 17.9}

	nV := len(lm.pos) / 3
	vPerm := rng.Perm(nV)
	invV := make([]int, nV)
	newPos := make([]float64, len(lm.pos))
	for newID, oldID := range vPerm {
		invV[oldID] = newID
		p := rot(Vec{lm.pos[3*oldID], lm.pos[3*oldID+1], lm.pos[3*oldID+2]}).mul(scale).add(shift)
		newPos[3*newID], newPos[3*newID+1], newPos[3*newID+2] = p[0], p[1], p[2]
	}

	nT := len(lm.idx) / 3
	tPerm := rng.Perm(nT)
	newIdx := make([]int, len(lm.idx))
	newLbl := make([]string, nT)
	for newT, oldT := range tPerm {
		shiftCorner := rng.Intn(3)
		for k := range 3 {
			newIdx[3*newT+k] = invV[lm.idx[3*oldT+(k+shiftCorner)%3]]
		}
		newLbl[newT] = lm.faceSubtypeWant[oldT]
	}
	return subtypeLabeledMesh{
		name:            lm.name + "/xform",
		pos:             newPos,
		idx:             newIdx,
		faceSubtypeWant: newLbl,
		expectedKind:    lm.expectedKind,
		maxSubpatches:   lm.maxSubpatches,
		isNegative:      lm.isNegative,
	}
}

func checkSubtypeInvariants(t *testing.T, r *Report) {
	t.Helper()
	if len(r.SubtypeNames) == 0 {
		t.Fatal("missing SubtypeNames")
	}
	if len(r.FaceSubtype) != r.Triangles {
		t.Fatalf("FaceSubtype len=%d != Triangles=%d", len(r.FaceSubtype), r.Triangles)
	}
	for i, code := range r.FaceSubtype {
		if code < 0 || code >= len(r.SubtypeNames) {
			t.Fatalf("FaceSubtype[%d]=%d out of range [0,%d)", i, code, len(r.SubtypeNames))
		}
	}
	for _, reg := range r.Regions {
		if reg.Surface != "freeform" {
			if reg.Subtype != nil {
				t.Errorf("strict region %d (%s) unexpectedly has Subtype=%v", reg.ID, reg.Surface, reg.Subtype.Kind)
			}
			continue
		}
		if reg.Subtype == nil {
			t.Errorf("freeform region %d missing Subtype", reg.ID)
			continue
		}
		stored := map[int]bool{}
		for _, sp := range reg.Subtype.Subpatches {
			stored[sp.ID] = true
		}
		for _, sp := range reg.Subtype.Subpatches {
			for _, adj := range sp.AdjacentSubpatches {
				if !stored[adj] {
					t.Errorf("region %d subpatch %d references non-stored adjacent subpatch %d", reg.ID, sp.ID, adj)
				}
			}
		}
	}
}

type subtypeEval struct {
	ffAccArea    float64 // accuracy across all ground-truth curved faces
	ffSubAccArea float64 // subtype accuracy conditioned on faces segmented as freeform
	allAccArea   float64
	falsePosArea float64
	predKind     string
	subpatches   int
	p95Rel       float64
	na           float64
	elapsedMS    float64
}

func evalSubtypeLabeled(t *testing.T, lm subtypeLabeledMesh) (subtypeEval, *Report) {
	t.Helper()
	t0 := time.Now()
	r, err := Analyze(lm.pos, lm.idx, Options{})
	ms := float64(time.Since(t0).Microseconds()) / 1000.0
	if err != nil {
		t.Fatalf("%s: Analyze failed: %v", lm.name, err)
	}
	checkReport(t, r)
	checkSubtypeInvariants(t, r)

	var totalArea, allMatch, ffTotal, ffMatch, ffSegTotal, ffSegMatch, falsePos float64
	ffKindArea := map[string]float64{}
	nT := len(lm.idx) / 3
	for i := range nT {
		a := Vec(lm.pos[3*lm.idx[3*i] : 3*lm.idx[3*i]+3])
		b := Vec(lm.pos[3*lm.idx[3*i+1] : 3*lm.idx[3*i+1]+3])
		c := Vec(lm.pos[3*lm.idx[3*i+2] : 3*lm.idx[3*i+2]+3])
		area := 0.5 * b.sub(a).cross(c.sub(a)).length()
		totalArea += area
		want := lm.faceSubtypeWant[i]
		got := r.SubtypeNames[r.FaceSubtype[i]]
		if got == want {
			allMatch += area
		}
		if want != "analytic" {
			ffTotal += area
			ffKindArea[got] += area
			if got == want {
				ffMatch += area
			}
			rid := r.FaceRegion[i]
			if rid >= 0 && r.Regions[rid].Surface == "freeform" {
				ffSegTotal += area
				if got == want {
					ffSegMatch += area
				}
			}
			if want == "unresolved_freeform" && got != "unresolved_freeform" && got != "unresolved" && got != "analytic" {
				falsePos += area
			}
		}
	}
	predKind := "none"
	bestA := -1.0
	for k, a := range ffKindArea {
		if a > bestA {
			bestA = a
			predKind = k
		}
	}
	var p95Rel, na float64
	var subs int
	var maxFFArea float64
	for _, reg := range r.Regions {
		if reg.Surface == "freeform" && reg.Subtype != nil {
			subs += len(reg.Subtype.Subpatches)
			if reg.Area > maxFFArea {
				maxFFArea = reg.Area
				if reg.Subtype.Winner != nil {
					p95Rel = reg.Subtype.Winner.RelHeldOutP95
					na = reg.Subtype.Winner.NormalAgreement
				}
			}
		}
	}
	return subtypeEval{
		ffAccArea:    ffMatch / max(1e-12, ffTotal),
		ffSubAccArea: ffSegMatch / max(1e-12, ffSegTotal),
		allAccArea:   allMatch / max(1e-12, totalArea),
		falsePosArea: falsePos / max(1e-12, ffTotal),
		predKind:     predKind,
		subpatches:   subs,
		p95Rel:       p95Rel,
		na:           na,
		elapsedMS:    ms,
	}, r
}

func TestFreeformSubtypeSyntheticSuite(t *testing.T) {
	const halfSpan = 20.0
	const baseZ = -12.0

	// Oblique rotation helper for 1D extruded & ruled surfaces (tests non-axis alignment).
	rotUV := func(u, v, deg float64) (float64, float64) {
		c, s := math.Cos(deg*math.Pi/180), math.Sin(deg*math.Pi/180)
		return c*u + s*v, -s*u + c*v
	}

	makeCase := func(kind string, nx, ny int, irregular bool, seed int64) subtypeLabeledMesh {
		switch kind {
		case "near_planar":
			// Subtle multi-wave warp: max height ~0.020mm (> strict 0.002mm plane tol,
			// < 0.05mm near-planar goal), periodic so poly2 gives <2x gain over poly1.
			return buildHeightSheet("near_planar", "near_planar", halfSpan, baseZ, nx, ny, func(u, v float64) float64 {
				return 0.015 * (math.Sin(3*math.Pi*u) + math.Cos(3*math.Pi*v))
			}, irregular, seed)
		case "quadratic_elliptic":
			return buildHeightSheet("quadratic_elliptic", "quadratic_elliptic", halfSpan, baseZ, nx, ny, func(u, v float64) float64 {
				return 2.8 * (u*u + 0.62*v*v)
			}, irregular, seed)
		case "quadratic_hyperbolic":
			return buildHeightSheet("quadratic_hyperbolic", "quadratic_hyperbolic", halfSpan, baseZ, nx, ny, func(u, v float64) float64 {
				return 2.6 * (u*u - 0.85*v*v)
			}, irregular, seed)
		case "quadratic_parabolic":
			return buildHeightSheet("quadratic_parabolic", "quadratic_parabolic", halfSpan, baseZ, nx, ny, func(u, v float64) float64 {
				ur, _ := rotUV(u, v, 29)
				return 2.8 * ur * ur
			}, irregular, seed)
		case "extruded_profile":
			return buildHeightSheet("extruded_profile", "extruded_profile", halfSpan, baseZ, nx, ny, func(u, v float64) float64 {
				ur, _ := rotUV(u, v, 33)
				return 3.4 * (ur*ur*ur + 0.25*ur*ur - 0.55*ur)
			}, irregular, seed)
		case "ruled_loft":
			return buildHeightSheet("ruled_loft", "ruled_loft", halfSpan, baseZ, nx, ny, func(u, v float64) float64 {
				ur, vr := rotUV(u, v, 27)
				return 2.2 * ((ur*ur*ur - 0.45*ur) + vr*(0.85*ur*ur*ur-0.6*ur*ur+0.5*ur+0.2))
			}, irregular, seed)
		case "cubic":
			return buildHeightSheet("cubic", "cubic", halfSpan, baseZ, nx, ny, func(u, v float64) float64 {
				return 2.2 * (0.9*u*u*u + 0.7*u*u*v - 0.5*u*v*v + 0.65*v*v*v + 0.25*u*u)
			}, irregular, seed)
		case "axisymmetric":
			// Non-conical cubic meridian with strictly non-zero curvature everywhere.
			return buildRevolvedSolid("axisymmetric", max(20, nx*2), max(12, ny), 30.0, func(t float64) float64 {
				return 13.0 + 1.4*t - 3.6*t*t + 0.7*t*t*t
			}, irregular, seed)
		case "blend_ribbon":
			return buildNarrowBlendSheet("blend_ribbon", max(14, nx), max(8, ny/2), irregular, seed)
		case "unresolved_freeform":
			m := buildHeightSheet("unresolved_freeform", "unresolved_freeform", halfSpan, baseZ, nx, ny, func(u, v float64) float64 {
				return 2.6*math.Sin(2.2*math.Pi*u)*math.Cos(1.9*math.Pi*v) + 1.4*math.Sin(3.1*math.Pi*u+2.4*math.Pi*v)
			}, irregular, seed)
			m.isNegative = true
			m.maxSubpatches = 0
			return m
		default:
			panic("unknown kind " + kind)
		}
	}

	kinds := []string{
		"near_planar",
		"quadratic_elliptic",
		"quadratic_hyperbolic",
		"quadratic_parabolic",
		"extruded_profile",
		"ruled_loft",
		"cubic",
		"axisymmetric",
		"blend_ribbon",
		"unresolved_freeform",
	}

	t.Log("Case | Variant | Expected | Predicted | FFSubAcc | FFAcc | AllAcc | FP | Subs | P95Rel | NA | Time(ms)")
	for _, kind := range kinds {
		variants := []struct {
			label string
			mesh  subtypeLabeledMesh
		}{
			{"structured", makeCase(kind, 24, 24, false, 101)},
			{"irregular ", makeCase(kind, 20, 20, true, 202)},
			{"xform     ", transformSubtypeLabeled(makeCase(kind, 22, 22, false, 303), 20261231)},
			{"decimated ", makeCase(kind, 12, 12, false, 404)},
		}
		for _, vr := range variants {
			t.Run(kind+"/"+vr.label, func(t *testing.T) {
				ev, r := evalSubtypeLabeled(t, vr.mesh)
				t.Logf("%-21s | %-10s | %-20s | %-20s | %.4f | %.4f | %.4f | %.4f | %3d | %.5f | %.3f | %6.2f",
					kind, vr.label, vr.mesh.expectedKind, ev.predKind,
					ev.ffSubAccArea, ev.ffAccArea, ev.allAccArea, ev.falsePosArea, ev.subpatches, ev.p95Rel, ev.na, ev.elapsedMS)

				if vr.mesh.isNegative {
					if ev.falsePosArea > 1e-6 {
						for _, reg := range r.Regions {
							if reg.Surface == "freeform" && reg.Subtype != nil && reg.Subtype.Kind != "unresolved_freeform" {
								t.Logf("  FP R%d tris=%d area=%.2f kind=%s", reg.ID, reg.Triangles, reg.Area, reg.Subtype.Kind)
							}
						}
						t.Errorf("false positive classified area=%.4f on smooth unresolved negative (pred=%s subs=%d)",
							ev.falsePosArea, ev.predKind, ev.subpatches)
					}
					if ev.subpatches > 0 {
						t.Errorf("oversegmented smooth negative into %d subpatches", ev.subpatches)
					}
					return
				}
				if ev.predKind != vr.mesh.expectedKind {
					t.Errorf("dominant subtype mismatch: want=%s got=%s", vr.mesh.expectedKind, ev.predKind)
				}
				// Conditioned on faces segmented as freeform, subtype accuracy must be >= 0.95.
				if ev.ffSubAccArea < 0.95 {
					for _, reg := range r.Regions {
						if reg.Surface == "freeform" && reg.Subtype != nil {
							arr := ""
							if reg.Pattern != nil {
								arr = reg.Pattern.Arrangement
							}
							t.Logf("  FF R%d tris=%d area=%.2f feat=%q locR=%.3f arr=%s kind=%s cov=%.2f subs=%d",
								reg.ID, reg.Triangles, reg.Area, reg.Feature, reg.LocalRadius, arr, reg.Subtype.Kind, reg.Subtype.CoveredFrac, len(reg.Subtype.Subpatches))
							for _, h := range reg.Subtype.Hypotheses {
								t.Logf("    hyp %-20s acc=%v p95Rel=%.5f na=%.3f gain=%.2f %s",
									h.Kind, h.Accepted, h.RelHeldOutP95, h.NormalAgreement, h.SimplerGain, h.Reason)
							}
						}
					}
					t.Errorf("freeform-conditioned subtype accuracy %.4f < 0.95 (want=%s got=%s)", ev.ffSubAccArea, vr.mesh.expectedKind, ev.predKind)
				}
				if ev.subpatches > vr.mesh.maxSubpatches {
					t.Errorf("oversegmentation: subpatches=%d > max=%d", ev.subpatches, vr.mesh.maxSubpatches)
				}
			})
		}
	}

	// Compound C1-smooth multi-parent shell (quadratic elliptic + flared cubic
	// joined seamlessly across a smooth transition zone) across variants.
	t.Run("compound_multi_parent", func(t *testing.T) {
		for _, tc := range []struct {
			label string
			mesh  subtypeLabeledMesh
		}{
			{"structured", buildCompoundMultiParent("compound", 32, 24, false, 505)},
			{"irregular ", buildCompoundMultiParent("compound", 26, 20, true, 606)},
			{"xform     ", transformSubtypeLabeled(buildCompoundMultiParent("compound", 28, 22, false, 707), 20261231)},
			{"decimated ", buildCompoundMultiParent("compound", 16, 12, false, 808)},
		} {
			t.Run(tc.label, func(t *testing.T) {
				t0 := time.Now()
				r, err := Analyze(tc.mesh.pos, tc.mesh.idx, Options{})
				ms := float64(time.Since(t0).Microseconds()) / 1000.0
				if err != nil {
					t.Fatalf("Analyze: %v", err)
				}
				checkReport(t, r)
				checkSubtypeInvariants(t, r)
				st := r.SubtypeStats
				t.Logf("compound/%-10s classified=%.2f%% of ff subpatches=%d breakdown=%v (%.1f ms)",
					tc.label, 100*st.ClassifiedFreeformFrac, st.SubpatchCount, st.AreaFractionBySubtype, ms)
				if st.ClassifiedFreeformFrac < 0.80 {
					for _, reg := range r.Regions {
						if reg.Surface == "freeform" {
							t.Logf("  compound FF R%d tris=%d area=%.2f (%.1f%%)", reg.ID, reg.Triangles, reg.Area, 100*reg.Area/r.Area)
						}
					}
					t.Errorf("compound freeform classified %.2f%% < 80%%", 100*st.ClassifiedFreeformFrac)
				}
				if st.SubpatchCount > 8 {
					t.Errorf("oversegmented compound shell into %d subpatches", st.SubpatchCount)
				}
			})
		}
	})
}

func TestPublicFixturesSubtypeBenchmark(t *testing.T) {
	dir := os.Getenv("CADIR_FIXTURES_DIR")
	if dir == "" {
		t.Skip("set CADIR_FIXTURES_DIR to inspect public STL freeform subtypes")
	}
	targets := []struct {
		file     string
		bodyOnly bool
	}{
		{"3DTrenchy.stl", true},
		{"LowPoly_Trenchy.stl", true},
		{"3DBenchy.stl", false},
		{"ceramic-pot.stl", false},
		{"utah-teapot-solid.stl", false},
		{"simple-gear-wheel.stl", false},
		{"spacer.stl", false},
	}

	for _, tc := range targets {
		path := filepath.Join(dir, tc.file)
		if _, err := os.Stat(path); err != nil {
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
		t0 := time.Now()
		r, err := Analyze(pos, idx, Options{})
		ms := float64(time.Since(t0).Microseconds()) / 1000.0
		if err != nil {
			t.Fatalf("%s: %v", label, err)
		}
		checkReport(t, r)
		checkSubtypeInvariants(t, r)
		st := r.SubtypeStats
		if st == nil {
			t.Fatalf("%s: nil SubtypeStats", label)
		}
		t.Logf("=== %s (tris=%d, ff=%.2f%%, classified=%.2f%% of ff, subpatches=%d, %.1f ms) ===",
			label, r.Triangles, 100*st.FreeformArea/r.Area, 100*st.ClassifiedFreeformFrac, st.SubpatchCount, ms)
		if st.FreeformArea == 0 {
			continue
		}
		keys := make([]string, 0, len(st.AreaBySubtype))
		for k := range st.AreaBySubtype {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			a := st.AreaBySubtype[k]
			t.Logf("  %-22s %6.2f%% of ff (%5.2f%% of mesh)", k, 100*a/st.FreeformArea, 100*a/r.Area)
		}

		// Inspect top 6 largest freeform regions for diagnostic visibility.
		var ffRegs []Region
		for _, reg := range r.Regions {
			if reg.Surface == "freeform" {
				ffRegs = append(ffRegs, reg)
			}
		}
		sort.Slice(ffRegs, func(i, j int) bool { return ffRegs[i].Area > ffRegs[j].Area })
		for i := 0; i < min(6, len(ffRegs)); i++ {
			reg := ffRegs[i]
			sub := reg.Subtype
			if sub == nil {
				continue
			}
			arr := ""
			if reg.Pattern != nil {
				arr = reg.Pattern.Arrangement
			}
			var winStr string
			if sub.Winner != nil {
				winStr = fmt.Sprintf("p95Rel=%.5f max=%.4f na=%.3f %s", sub.Winner.RelHeldOutP95, sub.Winner.MaxError, sub.Winner.NormalAgreement, sub.Winner.Reason)
			}
			t.Logf("  TopFF R%-4d tris=%6d area=%5.2f%% arr=%-16s kind=%-20s cov=%.2f subs=%d | %s",
				reg.ID, reg.Triangles, 100*reg.Area/r.Area, arr, sub.Kind, sub.CoveredFrac, len(sub.Subpatches), winStr)
			for j := 0; j < min(5, len(sub.Subpatches)); j++ {
				sp := sub.Subpatches[j]
				var spInfo string
				if sp.Winner != nil {
					spInfo = fmt.Sprintf("p95Rel=%.5f na=%.3f gain=%.2f", sp.Winner.RelHeldOutP95, sp.Winner.NormalAgreement, sp.Winner.SimplerGain)
				}
				t.Logf("    sub#%d kind=%-20s faces=%5d areaFrac=%.3f conf=%.2f %s adjSub=%v adjReg=%d",
					sp.ID, sp.Kind, sp.Faces, sp.AreaFraction, sp.Confidence, spInfo, sp.AdjacentSubpatches, len(sp.AdjacentRegions))
			}
			if len(sub.Subpatches) == 0 && len(sub.Hypotheses) > 0 {
				for _, h := range sub.Hypotheses {
					t.Logf("    cand %-20s acc=%v p95Rel=%.5f na=%.3f params=%d %s",
						h.Kind, h.Accepted, h.RelHeldOutP95, h.NormalAgreement, h.Params, h.Reason)
				}
			}
		}
	}
}

// TestFreeformSubtypeRigidInvariance checks that discovery is coordinate
// invariant: a rigid rotation plus uniform scale, translation, vertex/triangle
// shuffle and corner rotation must return the same subtype distribution,
// subpatch count, top fitted chart families, held-out residuals and relative
// chart-frame geometry. No global axis is assumed by the detector.
func TestFreeformSubtypeRigidInvariance(t *testing.T) {
	const halfSpan = 20.0
	cases := []subtypeLabeledMesh{
		buildHeightSheet("quadratic_elliptic", "quadratic_elliptic", halfSpan, -12, 22, 22, func(u, v float64) float64 {
			return 2.8 * (u*u + 0.62*v*v)
		}, false, 111),
		buildHeightSheet("quadratic_parabolic", "quadratic_parabolic", halfSpan, -12, 22, 22, func(u, v float64) float64 {
			return 2.8 * u * u
		}, false, 112),
		buildHeightSheet("extruded_profile", "extruded_profile", halfSpan, -12, 22, 22, func(u, v float64) float64 {
			return 3.4 * (u*u*u + 0.25*u*u - 0.55*u)
		}, false, 113),
		buildHeightSheet("ruled_loft", "ruled_loft", halfSpan, -12, 22, 22, func(u, v float64) float64 {
			return 2.2 * ((u*u*u - 0.45*u) + v*(0.85*u*u*u-0.6*u*u+0.5*u+0.2))
		}, false, 114),
		buildHeightSheet("cubic", "cubic", halfSpan, -12, 22, 22, func(u, v float64) float64 {
			return 2.2 * (0.9*u*u*u + 0.7*u*u*v - 0.5*u*v*v + 0.65*v*v*v + 0.25*u*u)
		}, false, 115),
		buildRevolvedSolid("axisymmetric", 44, 22, 30.0, func(t float64) float64 {
			return 13.0 + 1.4*t - 3.6*t*t + 0.7*t*t*t
		}, false, 116),
	}
	type chartSig struct {
		kind string
		area float64
		rel  float64
	}
	collect := func(r *Report) []chartSig {
		var out []chartSig
		for _, reg := range r.Regions {
			if reg.Subtype == nil || len(reg.Subtype.Subpatches) != 0 || reg.Subtype.Winner == nil {
				continue
			}
			w := reg.Subtype.Winner
			out = append(out, chartSig{w.Kind, reg.Area / r.Area, w.RelHeldOutP95})
		}
		sort.SliceStable(out, func(i, j int) bool { return out[i].area > out[j].area })
		if len(out) > 5 {
			out = out[:5]
		}
		return out
	}
	for i, lm := range cases {
		t.Run(lm.name, func(t *testing.T) {
			x := transformSubtypeLabeled(lm, 20261231+int64(i))
			r1, err := Analyze(lm.pos, lm.idx, Options{})
			if err != nil {
				t.Fatal(err)
			}
			r2, err := Analyze(x.pos, x.idx, Options{})
			if err != nil {
				t.Fatal(err)
			}
			st1, st2 := r1.SubtypeStats, r2.SubtypeStats
			if st1 == nil || st2 == nil {
				t.Fatal("missing subtype stats")
			}
			if d := math.Abs(st1.ClassifiedFreeformFrac - st2.ClassifiedFreeformFrac); d > 0.02 {
				t.Errorf("classified freeform fraction differs by %.3f under rigid transform", d)
			}
			if d := st1.SubpatchCount - st2.SubpatchCount; d < -1 || d > 1 {
				t.Errorf("subpatch count differs under rigid transform: %d vs %d", st1.SubpatchCount, st2.SubpatchCount)
			}
			for k, v := range st1.AreaFractionBySubtype {
				if d := math.Abs(v - st2.AreaFractionBySubtype[k]); d > 0.03 {
					t.Errorf("subtype area fraction %s differs by %.3f under rigid transform", k, d)
				}
			}
			c1, c2 := collect(r1), collect(r2)
			if len(c1) != len(c2) {
				t.Fatalf("top-chart count differs under rigid transform: %d vs %d", len(c1), len(c2))
			}
			for k := range c1 {
				if c1[k].kind != c2[k].kind {
					t.Errorf("top chart %d kind differs under rigid transform: %s vs %s", k, c1[k].kind, c2[k].kind)
				}
				if d := math.Abs(c1[k].area-c2[k].area) / max(1e-12, c1[k].area); d > 0.05 {
					t.Errorf("top chart %d area differs by %.3f under rigid transform", k, d)
				}
				tol := max(2e-3, 0.25*c1[k].rel)
				if d := math.Abs(c1[k].rel - c2[k].rel); d > tol {
					t.Errorf("top chart %d held-out P95 relative differs by %.5f under rigid transform (%.5f vs %.5f)", k, d, c1[k].rel, c2[k].rel)
				}
			}
			// Relative chart-frame geometry: the sorted multiset of absolute
			// pairwise axis dot products and normalized chart scales must be
			// identical after a rigid transform, regardless of axis labels.
			frames := func(r *Report) (rel []float64, scales []float64) {
				var fr []*LocalFrame
				for _, reg := range r.Regions {
					if reg.Subtype == nil || len(reg.Subtype.Subpatches) != 0 {
						continue
					}
					if f := subtypeFrameOf(reg.Subtype); f != nil {
						fr = append(fr, f)
					}
					if len(fr) == 4 {
						break
					}
				}
				for a := 0; a < len(fr); a++ {
					for b := a + 1; b < len(fr); b++ {
						var dots []float64
						for _, x := range []Vec{fr[a].U, fr[a].V, fr[a].N} {
							for _, y := range []Vec{fr[b].U, fr[b].V, fr[b].N} {
								dots = append(dots, math.Abs(x.dot(y)))
							}
						}
						sort.Float64s(dots)
						rel = append(rel, dots...)
					}
					scales = append(scales, fr[a].Scale/math.Sqrt(max(1e-12, r.Area)))
				}
				sort.Float64s(scales)
				return rel, scales
			}
			rel1, sc1 := frames(r1)
			rel2, sc2 := frames(r2)
			if len(rel1) != len(rel2) {
				t.Fatalf("frame relation count differs: %d vs %d", len(rel1), len(rel2))
			}
			for k := range rel1 {
				if d := math.Abs(rel1[k] - rel2[k]); d > 0.02 {
					t.Errorf("relative chart-frame axis dot %d differs by %.4f under rigid transform", k, d)
				}
			}
			if len(sc1) == len(sc2) {
				for k := range sc1 {
					ratio := sc1[k] / max(1e-12, sc2[k])
					if ratio < 0.98 || ratio > 1.02 {
						t.Errorf("normalized chart scale %d differs: ratio %.4f", k, ratio)
					}
				}
			}
		})
	}
}

// subtypeFrameOf returns the winning frame of a whole-region subtype.
func subtypeFrameOf(st *SurfaceSubtype) *LocalFrame {
	if st == nil {
		return nil
	}
	if st.Winner != nil && st.Winner.Frame != nil {
		return st.Winner.Frame
	}
	return st.Frame
}

package solver

import (
	"bytes"
	"compress/gzip"
	"encoding/binary"
	"encoding/json"
	"io"
	"math"
	"slices"
	"strings"
	"testing"
)

type steppedTestTier struct {
	lower, upper float64
	loop         [][2]float64
}

func steppedTestCircleLoop(cx, cy, r float64, n int) [][2]float64 {
	p := make([][2]float64, n)
	for i := range p {
		a := 2 * math.Pi * float64(i) / float64(n)
		p[i] = [2]float64{cx + r*math.Cos(a), cy + r*math.Sin(a)}
	}
	return p
}

func steppedTestRectLoop(x0, x1, y0, y1 float64, sub int) [][2]float64 {
	corners := [][2]float64{{x0, y0}, {x1, y0}, {x1, y1}, {x0, y1}}
	var p [][2]float64
	for i, a := range corners {
		b := corners[(i+1)%4]
		for k := 0; k < sub; k++ {
			t := float64(k) / float64(sub)
			p = append(p, [2]float64{a[0] + t*(b[0]-a[0]), a[1] + t*(b[1]-a[1])})
		}
	}
	return p
}

func steppedTestContains(outer, inner [][2]float64) bool {
	for _, q := range inner {
		if !polygonContains2(outer, q) {
			return false
		}
	}
	return true
}

// steppedTestBuild constructs an independent clean source mesh: center-fan
// caps, split side-wall triangles, and radial transition annulus quads.
func steppedTestBuild(tiers []steppedTestTier) Scan {
	var s Scan
	addV := func(p Vec) int {
		i := len(s.Position) / 3
		s.Position = append(s.Position, p[:]...)
		return i
	}
	addF := func(a, b, c int) { s.Index = append(s.Index, a, b, c) }
	n := len(tiers[0].loop)
	loOff, upOff := make([]int, len(tiers)), make([]int, len(tiers))
	for i, t := range tiers {
		loOff[i] = len(s.Position) / 3
		for _, q := range t.loop {
			addV(Vec{q[0], q[1], t.lower})
		}
		upOff[i] = len(s.Position) / 3
		for _, q := range t.loop {
			addV(Vec{q[0], q[1], t.upper})
		}
		for j := 0; j < n; j++ {
			k := (j + 1) % n
			addF(loOff[i]+j, loOff[i]+k, upOff[i]+j)
			addF(loOff[i]+k, upOff[i]+k, upOff[i]+j)
		}
	}
	capFan := func(loop [][2]float64, z float64, off int, top bool) {
		cx, cy := 0., 0.
		for _, q := range loop {
			cx += q[0] / float64(n)
			cy += q[1] / float64(n)
		}
		c := addV(Vec{cx, cy, z})
		for j := 0; j < n; j++ {
			k := (j + 1) % n
			if top {
				addF(c, off+j, off+k)
			} else {
				addF(c, off+k, off+j)
			}
		}
	}
	capFan(tiers[0].loop, tiers[0].lower, loOff[0], false)
	capFan(tiers[len(tiers)-1].loop, tiers[len(tiers)-1].upper, upOff[len(tiers)-1], true)
	for i := 0; i+1 < len(tiers); i++ {
		a, b := tiers[i].loop, tiers[i+1].loop
		oo, io := upOff[i], loOff[i+1]
		flip := false
		if !steppedTestContains(a, b) {
			if !steppedTestContains(b, a) {
				panic("test fixture tiers must be nested")
			}
			oo, io = loOff[i+1], upOff[i]
			flip = true
		}
		for j := 0; j < n; j++ {
			k := (j + 1) % n
			tris := [][3]int{{oo + j, oo + k, io + k}, {oo + j, io + k, io + j}}
			for _, t := range tris {
				if flip {
					addF(t[0], t[2], t[1])
				} else {
					addF(t[0], t[1], t[2])
				}
			}
		}
	}
	return s
}

func steppedTestFrustum() Scan {
	b := [][2]float64{{-20, -15}, {20, -15}, {20, 15}, {-20, 15}}
	tp := [][2]float64{{-15, -10}, {15, -10}, {15, 10}, {-15, 10}}
	var s Scan
	add := func(x, y, z float64) int {
		i := len(s.Position) / 3
		s.Position = append(s.Position, x, y, z)
		return i
	}
	addF := func(a, b, c int) { s.Index = append(s.Index, a, b, c) }
	var lo, hi []int
	for _, q := range b {
		lo = append(lo, add(q[0], q[1], 0))
	}
	for _, q := range tp {
		hi = append(hi, add(q[0], q[1], 10))
	}
	addF(lo[0], lo[3], lo[2])
	addF(lo[0], lo[2], lo[1])
	addF(hi[0], hi[1], hi[2])
	addF(hi[0], hi[2], hi[3])
	for j := 0; j < 4; j++ {
		k := (j + 1) % 4
		addF(lo[j], lo[k], hi[k])
		addF(lo[j], hi[k], hi[j])
	}
	return s
}

func steppedTestBevel() Scan {
	b := [][2]float64{{-20, -15}, {20, -15}, {20, 15}, {-20, 15}}
	tp := [][2]float64{{-16, -11}, {16, -11}, {16, 11}, {-16, 11}}
	var s Scan
	add := func(q [2]float64, z float64) int {
		i := len(s.Position) / 3
		s.Position = append(s.Position, q[0], q[1], z)
		return i
	}
	addF := func(a, b, c int) { s.Index = append(s.Index, a, b, c) }
	var lo, mid, hi []int
	for _, q := range b {
		lo = append(lo, add(q, 0))
		mid = append(mid, add(q, 8))
	}
	for _, q := range tp {
		hi = append(hi, add(q, 10))
	}
	addF(lo[0], lo[3], lo[2])
	addF(lo[0], lo[2], lo[1])
	addF(hi[0], hi[1], hi[2])
	addF(hi[0], hi[2], hi[3])
	for j := 0; j < 4; j++ {
		k := (j + 1) % 4
		addF(lo[j], lo[k], mid[k])
		addF(lo[j], mid[k], mid[j])
		addF(mid[j], mid[k], hi[k])
		addF(mid[j], hi[k], hi[j])
	}
	return s
}

func steppedTestSphere() Scan {
	const rings, sectors = 12, 24
	const radius = 12.
	var s Scan
	add := func(x, y, z float64) int {
		i := len(s.Position) / 3
		s.Position = append(s.Position, x, y, z)
		return i
	}
	addF := func(a, b, c int) { s.Index = append(s.Index, a, b, c) }
	top := add(0, 0, radius)
	ring := func(r int) int { return 1 + (r-1)*sectors }
	for r := 1; r < rings; r++ {
		phi := math.Pi * float64(r) / rings
		for k := 0; k < sectors; k++ {
			th := 2 * math.Pi * float64(k) / sectors
			add(radius*math.Sin(phi)*math.Cos(th), radius*math.Sin(phi)*math.Sin(th), radius*math.Cos(phi))
		}
	}
	bottom := add(0, 0, -radius)
	for k := 0; k < sectors; k++ {
		kn := (k + 1) % sectors
		addF(top, ring(1)+k, ring(1)+kn)
	}
	for r := 1; r < rings-1; r++ {
		for k := 0; k < sectors; k++ {
			kn := (k + 1) % sectors
			a, b := ring(r)+k, ring(r+1)+k
			addF(a, b, ring(r)+kn)
			addF(ring(r)+kn, b, ring(r+1)+kn)
		}
	}
	for k := 0; k < sectors; k++ {
		kn := (k + 1) % sectors
		addF(ring(rings-1)+k, bottom, ring(rings-1)+kn)
	}
	return s
}

func steppedTestBox(x0, x1, y0, y1, z0, z1 float64, invert bool) Scan {
	var s Scan
	pts := [][3]float64{{x0, y0, z0}, {x1, y0, z0}, {x1, y1, z0}, {x0, y1, z0},
		{x0, y0, z1}, {x1, y0, z1}, {x1, y1, z1}, {x0, y1, z1}}
	for _, p := range pts {
		s.Position = append(s.Position, p[:]...)
	}
	q := [][4]int{{0, 3, 2, 1}, {4, 5, 6, 7}, {0, 1, 5, 4}, {2, 3, 7, 6}, {1, 2, 6, 5}, {3, 0, 4, 7}}
	for _, f := range q {
		if invert {
			s.Index = append(s.Index, f[0], f[2], f[1], f[0], f[3], f[2])
		} else {
			s.Index = append(s.Index, f[0], f[1], f[2], f[0], f[2], f[3])
		}
	}
	return s
}

func steppedTestHollow() Scan {
	a := steppedTestBox(-20, 20, -15, 15, -10, 10, false)
	b := steppedTestBox(-16, 16, -11, 11, -6, 6, true)
	n := len(a.Position) / 3
	out := Scan{Position: append([]float64(nil), a.Position...), Index: append([]int(nil), a.Index...)}
	out.Position = append(out.Position, b.Position...)
	for _, i := range b.Index {
		out.Index = append(out.Index, i+n)
	}
	return out
}

type steppedTestMat [3][3]float64

func steppedTestRotX(deg float64) steppedTestMat {
	a := deg * math.Pi / 180
	c, s := math.Cos(a), math.Sin(a)
	return steppedTestMat{{1, 0, 0}, {0, c, -s}, {0, s, c}}
}
func steppedTestRotY(deg float64) steppedTestMat {
	a := deg * math.Pi / 180
	c, s := math.Cos(a), math.Sin(a)
	return steppedTestMat{{c, 0, s}, {0, 1, 0}, {-s, 0, c}}
}
func steppedTestRotZ(deg float64) steppedTestMat {
	a := deg * math.Pi / 180
	c, s := math.Cos(a), math.Sin(a)
	return steppedTestMat{{c, -s, 0}, {s, c, 0}, {0, 0, 1}}
}
func (a steppedTestMat) mul(b steppedTestMat) steppedTestMat {
	var c steppedTestMat
	for i := 0; i < 3; i++ {
		for j := 0; j < 3; j++ {
			for k := 0; k < 3; k++ {
				c[i][j] += a[i][k] * b[k][j]
			}
		}
	}
	return c
}

func steppedTestTransform(s Scan, r steppedTestMat, scale float64, shift Vec) Scan {
	out := Scan{Position: append([]float64(nil), s.Position...), Index: append([]int(nil), s.Index...)}
	for i := 0; i < len(out.Position); i += 3 {
		p := Vec{out.Position[i] * scale, out.Position[i+1] * scale, out.Position[i+2] * scale}
		q := Vec{
			r[0][0]*p[0] + r[0][1]*p[1] + r[0][2]*p[2],
			r[1][0]*p[0] + r[1][1]*p[1] + r[1][2]*p[2],
			r[2][0]*p[0] + r[2][1]*p[1] + r[2][2]*p[2],
		}
		q = add(q, shift)
		out.Position[i], out.Position[i+1], out.Position[i+2] = q[0], q[1], q[2]
	}
	return out
}

func decodeSteppedTestContainer(t *testing.T, r BuildResult) extrusionContainer {
	t.Helper()
	gz, e := gzip.NewReader(bytes.NewReader(r.DSH))
	if e != nil {
		t.Fatal(e)
	}
	defer gz.Close()
	raw, e := io.ReadAll(gz)
	if e != nil {
		t.Fatal(e)
	}
	if len(raw) < 12 || !bytes.Equal(raw[:8], steppedMagic[:]) {
		t.Fatal("DSH is not a DSHX2 analytic container")
	}
	n := binary.LittleEndian.Uint32(raw[8:12])
	if int(n) != len(raw)-12 {
		t.Fatal("invalid DSHX1 payload length")
	}
	var c extrusionContainer
	if e = json.Unmarshal(raw[12:], &c); e != nil {
		t.Fatal(e)
	}
	if c.Stepped == nil || c.Recipe != nil {
		t.Fatal("expected a stepped source-free container only")
	}
	return c
}

func TestSteppedPrismaticDetectedVariantsAndReplay(t *testing.T) {
	n := 72
	shapes := []struct {
		name  string
		scan  Scan
		tiers int
	}{
		{"shoulder-block", steppedTestBuild([]steppedTestTier{
			{-10, 0, steppedTestRectLoop(-20, 20, -15, 15, 4)},
			{0, 10, steppedTestRectLoop(-12, 12, -9, 9, 4)},
		}), 2},
		{"stepped-flange", steppedTestBuild([]steppedTestTier{
			{0, 4, steppedTestCircleLoop(0, 0, 18, n)},
			{4, 12, steppedTestCircleLoop(0, 0, 9, n)},
			{12, 16, steppedTestCircleLoop(0, 0, 4, n)},
		}), 3},
		{"stacked-cylinders", steppedTestBuild([]steppedTestTier{
			{0, 4, steppedTestCircleLoop(0, 0, 5, n)},
			{4, 7, steppedTestCircleLoop(0, 0, 10, n)},
			{7, 10, steppedTestCircleLoop(0, 0, 4, n)},
		}), 3},
	}
	rot := steppedTestRotZ(37).mul(steppedTestRotY(-21)).mul(steppedTestRotX(19))
	rot2 := steppedTestRotX(-32).mul(steppedTestRotY(44)).mul(steppedTestRotZ(11))
	variants := []struct {
		name  string
		r     steppedTestMat
		scale float64
		shift Vec
	}{
		{"base", steppedTestMat{{1, 0, 0}, {0, 1, 0}, {0, 0, 1}}, 1, Vec{}},
		{"rot-scale-shift", rot, 3.7, Vec{123.4, -56.7, 89.1}},
		{"rot-tiny-scale-shift", rot2, .02, Vec{-7.3, 11.2, 3.1}},
		{"rot-huge-scale-shift", rot2, 50, Vec{17, -23, 9}},
	}
	for _, sh := range shapes {
		for _, v := range variants {
			t.Run(sh.name+"__"+v.name, func(t *testing.T) {
				raw := steppedTestTransform(sh.scan, v.r, v.scale, v.shift)
				r, e := BuildSteppedPrismatic(raw, BuildOptions{RelativeTolerance: .00277, Target: 800, DetailSamples: 5000})
				if e != nil {
					t.Fatalf("stepped build failed: %v", e)
				}
				rep := r.Report
				if rep.Mode != "analytic-stepped" || !rep.GeometryPassed || !rep.SourceFree || !rep.Passed {
					t.Fatalf("bad stepped report: mode=%s geo=%v srcfree=%v passed=%v warnings=%v", rep.Mode, rep.GeometryPassed, rep.SourceFree, rep.Passed, rep.Warnings)
				}
				if !rep.Dimensions.Applicable || !rep.Dimensions.Passed {
					t.Fatalf("dimension gate not passed: %+v", rep.Dimensions)
				}
				if !rep.Volume.Applicable || !rep.Volume.Passed {
					t.Fatalf("volume gate not passed: %+v", rep.Volume)
				}
				top := rep.Output
				if top.Boundary != 0 || top.NonManifold != 0 || top.Degenerate != 0 || top.DuplicateFaces != 0 || top.Components != rep.Input.Components || top.Euler != rep.Input.Euler {
					t.Fatalf("topology mismatch: input=%+v output=%+v", rep.Input, top)
				}
				if top.Components != 1 || top.Euler != 2 {
					t.Fatalf("unexpected solid topology %+v", top)
				}
				if top.Triangles >= rep.Input.Triangles {
					t.Fatalf("expected reduction %d -> %d", rep.Input.Triangles, top.Triangles)
				}
				if !rep.Reduced || !rep.TargetMet || !rep.Accepted {
					t.Fatalf("expected strict acceptance: reduced=%v targetMet=%v accepted=%v", rep.Reduced, rep.TargetMet, rep.Accepted)
				}
				goal := rep.NormalizedTolerance
				if rep.Detail.Area.P95 > goal || rep.Detail.ReverseArea.P95 > goal || rep.Detail.HighCurvature.P95 > goal || len(rep.Detail.WorstBins) == 0 || rep.Detail.WorstBins[0].Stats.P95 > goal {
					t.Fatalf("detail P95 gate failed (goal %g): area=%g reverse=%g curvature=%g worst=%v", goal, rep.Detail.Area.P95, rep.Detail.ReverseArea.P95, rep.Detail.HighCurvature.P95, rep.Detail.WorstBins)
				}
				if !rep.Validation.Passed || rep.Validation.Crossings != 0 || rep.Validation.Pinched != 0 || rep.Validation.Winding != 0 {
					t.Fatalf("validation gate failed: %+v", rep.Validation)
				}
				c := decodeSteppedTestContainer(t, r)
				if len(c.Stepped.Tiers) != sh.tiers {
					t.Fatalf("detected %d tiers, want %d", len(c.Stepped.Tiers), sh.tiers)
				}
				if c.Stepped.Tiers[0].Profile.Circle == (sh.name == "shoulder-block") {
					t.Fatalf("unexpected analytic profile representation: %+v", c.Stepped.Tiers[0].Profile)
				}
				// Exact recipe JSON roundtrip.
				m1, e := GenerateSteppedPrismatic(*c.Stepped)
				if e != nil {
					t.Fatal(e)
				}
				b, _ := json.Marshal(*c.Stepped)
				var rr SteppedRecipe
				if e = json.Unmarshal(b, &rr); e != nil {
					t.Fatal(e)
				}
				m2, e := GenerateSteppedPrismatic(rr)
				if e != nil || !slices.Equal(m1.Position, m2.Position) || !slices.Equal(m1.Index, m2.Index) {
					t.Fatal("stepped recipe replay changed geometry")
				}
				// Exact self-contained DSH replay matches pack STL byte-for-byte.
				gz, e := gzip.NewReader(bytes.NewReader(r.DSH))
				if e != nil {
					t.Fatal(e)
				}
				q, _, e := SolveDeshimator(gz, nil)
				gz.Close()
				if e != nil {
					t.Fatal(e)
				}
				var stl bytes.Buffer
				if e = WriteSTL(&stl, q.Mesh); e != nil || !bytes.Equal(stl.Bytes(), r.STL) {
					t.Fatal("stepped DSH byte-for-byte STL replay failed")
				}
			})
		}
	}
}

func TestSteppedNegativeControlsDeclined(t *testing.T) {
	cases := []struct {
		name string
		scan Scan
		want string
	}{
		{"draft", steppedTestFrustum(), "draft"},
		{"bevel", steppedTestBevel(), "bevel"},
		{"freeform", steppedTestSphere(), "freeform"},
		{"hidden-cavity", steppedTestHollow(), "cavity"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s, tr, e := Normalize(tc.scan)
			if e != nil {
				t.Fatal(e)
			}
			tol := IntrinsicExtent(tc.scan) * .00277 / tr.Scale
			r, _, e := DiscoverSteppedPrismatic(s, tol)
			if e == nil {
				t.Fatalf("negative control was mis-detected as stepped: %+v", r)
			}
			if !strings.Contains(strings.ToLower(e.Error()), tc.want) {
				t.Fatalf("error %q does not mention %q", e, tc.want)
			}
			if len(r.Tiers) != 0 {
				t.Fatal("negative control emitted a recipe")
			}
			out, e := BuildSteppedPrismatic(tc.scan, BuildOptions{RelativeTolerance: .00277, DetailSamples: 2000})
			if e == nil || len(out.DSH) != 0 || out.Mesh.Triangles != 0 {
				t.Fatalf("BuildSteppedPrismatic accepted negative control: err=%v bytes=%d tris=%d", e, len(out.DSH), out.Mesh.Triangles)
			}
		})
	}
}

func validSteppedTestRecipe() SteppedRecipe {
	return SteppedRecipe{
		Axis: Vec{0, 0, 1}, U: Vec{1, 0, 0}, V: Vec{0, 1, 0},
		Tiers: []SteppedTier{
			{Lower: -1, Upper: 0, Profile: SteppedProfile{Polygon: [][2]float64{{-2, -1}, {2, -1}, {2, 1}, {-2, 1}}}},
			{Lower: 0, Upper: 1, Profile: SteppedProfile{Circle: true, Center: [2]float64{0, 0}, Radius: .5, Segments: 24}},
		},
	}
}

func cloneSteppedTestRecipe(r SteppedRecipe) SteppedRecipe {
	out := r
	out.Tiers = append([]SteppedTier(nil), r.Tiers...)
	for i := range out.Tiers {
		out.Tiers[i].Profile.Polygon = append([][2]float64(nil), out.Tiers[i].Profile.Polygon...)
	}
	return out
}

func TestSteppedInvalidDegenerateRecipes(t *testing.T) {
	base := validSteppedTestRecipe()
	if m, e := GenerateSteppedPrismatic(base); e != nil || m.Triangles == 0 {
		t.Fatalf("valid recipe failed: %v", e)
	}
	cases := []struct {
		name   string
		mutate func(*SteppedRecipe)
		want   string
	}{
		{"no-tiers", func(r *SteppedRecipe) { r.Tiers = nil }, "tier count"},
		{"zero-frame", func(r *SteppedRecipe) { r.Axis = Vec{} }, "frame"},
		{"non-unit-frame", func(r *SteppedRecipe) { r.U = Vec{2, 0, 0} }, "frame"},
		{"non-orthogonal-frame", func(r *SteppedRecipe) { r.V = Vec{1, 1, 0} }, "frame"},
		{"left-handed-frame", func(r *SteppedRecipe) { r.V = Vec{0, -1, 0} }, "handedness"},
		{"bad-bounds", func(r *SteppedRecipe) { r.Tiers[0].Upper = r.Tiers[0].Lower }, "bounds"},
		{"non-contiguous", func(r *SteppedRecipe) { r.Tiers[1].Lower = .2 }, "non-contiguous"},
		{"zero-radius-circle", func(r *SteppedRecipe) { r.Tiers[1].Profile.Radius = 0 }, "circle"},
		{"too-few-circle-segments", func(r *SteppedRecipe) { r.Tiers[1].Profile.Segments = 2 }, "circle"},
		{"nan-circle-center", func(r *SteppedRecipe) { r.Tiers[1].Profile.Center[0] = math.NaN() }, "circle"},
		{"short-polygon", func(r *SteppedRecipe) { r.Tiers[0].Profile.Polygon = [][2]float64{{0, 0}, {1, 0}} }, "polygon"},
		{"collinear-polygon", func(r *SteppedRecipe) { r.Tiers[0].Profile.Polygon = [][2]float64{{0, 0}, {1, 0}, {2, 0}} }, "degenerate"},
		{"nan-point", func(r *SteppedRecipe) { r.Tiers[0].Profile.Polygon[1][0] = math.NaN() }, "point"},
		{"self-intersecting-polygon", func(r *SteppedRecipe) {
			r.Tiers[0].Profile.Polygon = [][2]float64{{0, 0}, {6, 0}, {0, 4}, {4, 4}}
		}, "self-intersecting"},
		{"duplicate-polygon-point", func(r *SteppedRecipe) {
			r.Tiers[0].Profile.Polygon = [][2]float64{{0, 0}, {1, 0}, {1, 0}, {0, 1}}
		}, "polygon"},
		{"non-nested-transition", func(r *SteppedRecipe) {
			r.Tiers[1].Profile.Center = [2]float64{4, 0}
			r.Tiers[1].Profile.Radius = 1.5
		}, "nested"},
		{"equal-adjacent-profiles", func(r *SteppedRecipe) {
			r.Tiers[1] = SteppedTier{Lower: 0, Upper: 1, Profile: r.Tiers[0].Profile}
		}, "nested"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := cloneSteppedTestRecipe(base)
			tc.mutate(&r)
			m, e := GenerateSteppedPrismatic(r)
			if e == nil {
				t.Fatalf("invalid recipe accepted: %+v", r)
			}
			if !strings.Contains(strings.ToLower(e.Error()), tc.want) {
				t.Fatalf("error %q does not contain %q", e, tc.want)
			}
			if m.Triangles != 0 || len(m.Position) != 0 {
				t.Fatal("invalid recipe emitted mesh data")
			}
		})
	}
	// Encoding rejects structurally invalid recipes before writing a container.
	for _, mutate := range []func(*SteppedRecipe){
		func(r *SteppedRecipe) { r.Tiers = nil },
		func(r *SteppedRecipe) { r.Tiers[1].Lower = .2 },
		func(r *SteppedRecipe) { r.Tiers[1].Profile.Radius = 0 },
	} {
		r := cloneSteppedTestRecipe(base)
		mutate(&r)
		var buf bytes.Buffer
		if e := encodeStepped(&buf, r, CoordinateTransform{Scale: 1}); e == nil || buf.Len() != 0 {
			t.Fatalf("encodeStepped accepted invalid recipe or wrote bytes: err=%v bytes=%d", e, buf.Len())
		}
	}
	// A non-nested recipe must be rejected during DSHX1 replay.
	bad := cloneSteppedTestRecipe(base)
	bad.Tiers[1].Profile.Center = [2]float64{4, 0}
	bad.Tiers[1].Profile.Radius = 1.5
	raw, _ := json.Marshal(extrusionContainer{Stepped: &bad, Transform: CoordinateTransform{Scale: 1}})
	var stream bytes.Buffer
	stream.Write(extrusionMagic[:])
	_ = binary.Write(&stream, binary.LittleEndian, uint32(len(raw)))
	stream.Write(raw)
	if _, _, e := SolveDeshimator(bytes.NewReader(stream.Bytes()), nil); e == nil || !strings.Contains(e.Error(), "nested") {
		t.Fatalf("invalid stepped container replay error = %v", e)
	}
	// Ambiguous containers with both recipe kinds are rejected.
	straight := ExtrusionRecipe{Axis: Vec{0, 0, 1}, U: Vec{1, 0, 0}, V: Vec{0, 1, 0}, Lower: 0, Upper: 1, Profiles: []ExtrusionProfile{{Polygon: [][2]float64{{0, 0}, {1, 0}, {0, 1}}}}}
	raw, _ = json.Marshal(extrusionContainer{Recipe: &straight, Stepped: &base, Transform: CoordinateTransform{Scale: 1}})
	stream.Reset()
	stream.Write(extrusionMagic[:])
	_ = binary.Write(&stream, binary.LittleEndian, uint32(len(raw)))
	stream.Write(raw)
	if _, _, e := SolveDeshimator(bytes.NewReader(stream.Bytes()), nil); e == nil {
		t.Fatal("ambiguous extrusion/stepped container was accepted")
	}
}

func TestAutoStructuralTriesSteppedAndFallsBack(t *testing.T) {
	raw := steppedTestBuild([]steppedTestTier{
		{-10, 0, steppedTestRectLoop(-20, 20, -15, 15, 4)},
		{0, 10, steppedTestRectLoop(-12, 12, -9, 9, 4)},
	})
	r, e := Build(raw, BuildOptions{AutoStructural: true, RelativeTolerance: .00277, Target: 128, DetailSamples: 5000, Attempts: 1})
	if e != nil {
		t.Fatal(e)
	}
	if r.Report.Mode != "analytic-stepped" || !r.Report.GeometryPassed || !r.Report.SourceFree || !r.Report.Accepted {
		t.Fatalf("auto-structural did not select stepped candidate: %+v", r.Report)
	}
	if len(r.Report.Warnings) != 0 {
		t.Fatalf("unexpected positive warnings: %v", r.Report.Warnings)
	}
	gz, e := gzip.NewReader(bytes.NewReader(r.DSH))
	if e != nil {
		t.Fatal(e)
	}
	q, _, e := SolveDeshimator(gz, nil)
	gz.Close()
	if e != nil {
		t.Fatal(e)
	}
	var stl bytes.Buffer
	if e = WriteSTL(&stl, q.Mesh); e != nil || !bytes.Equal(stl.Bytes(), r.STL) {
		t.Fatal("auto-structural stepped DSH replay failed")
	}

	neg, e := Build(steppedTestFrustum(), BuildOptions{AutoStructural: true, RelativeTolerance: .00277, Target: 600, DetailSamples: 2000, Attempts: 1})
	if e != nil {
		t.Fatal(e)
	}
	if neg.Report.Mode != "curve-field" || neg.Report.Mode == "source-detail" || !neg.Report.SourceFree {
		t.Fatalf("negative control did not fall back cleanly: mode=%s", neg.Report.Mode)
	}
	warn := strings.Join(neg.Report.Warnings, "\n")
	for _, want := range []string{"Structural extrusion candidate rejected", "stepped prismatic candidate rejected", "draft", "trying general curve field"} {
		if !strings.Contains(warn, want) {
			t.Fatalf("fallback warning missing %q: %s", want, warn)
		}
	}
}

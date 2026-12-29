package solver

import (
	"bytes"
	"compress/gzip"
	"encoding/binary"
	"encoding/json"
	"math"
	"os"
	"strings"
	"testing"
	"time"
)

// The fixtures below are independent tessellation generators: they build
// source triangles directly from analytic profiles and rigid transforms, and
// never call the revolution recipe/generator code.

func revFixtureRevolve(profile [][2]float64, closed bool, n int) Scan {
	var s Scan
	ring := func(z, r float64) int {
		base := len(s.Position) / 3
		for j := 0; j < n; j++ {
			a := 2 * math.Pi * float64(j) / float64(n)
			s.Position = append(s.Position, r*math.Cos(a), r*math.Sin(a), z)
		}
		return base
	}
	add := func(a, b, c int) { s.Index = append(s.Index, a, b, c) }
	if !closed {
		p0 := len(s.Position) / 3
		s.Position = append(s.Position, 0, 0, profile[0][0])
		var rings []int
		for _, p := range profile[1 : len(profile)-1] {
			rings = append(rings, ring(p[0], p[1]))
		}
		p1 := len(s.Position) / 3
		s.Position = append(s.Position, 0, 0, profile[len(profile)-1][0])
		for j := 0; j < n; j++ {
			k := (j + 1) % n
			add(p0, rings[0]+k, rings[0]+j)
		}
		for i := 0; i+1 < len(rings); i++ {
			for j := 0; j < n; j++ {
				k := (j + 1) % n
				a, b := rings[i]+j, rings[i]+k
				c, d := rings[i+1]+j, rings[i+1]+k
				add(a, b, c)
				add(b, d, c)
			}
		}
		last := rings[len(rings)-1]
		for j := 0; j < n; j++ {
			k := (j + 1) % n
			add(last+j, last+k, p1)
		}
	} else {
		m := len(profile)
		rings := make([]int, m)
		for i, p := range profile {
			rings[i] = ring(p[0], p[1])
		}
		for i := 0; i < m; i++ {
			ni := (i + 1) % m
			for j := 0; j < n; j++ {
				k := (j + 1) % n
				a, b := rings[i]+j, rings[i]+k
				c, d := rings[ni]+j, rings[ni]+k
				add(a, b, c)
				add(b, d, c)
			}
		}
	}
	// Fix orientation from signed volume.
	vol := 0.
	for i := 0; i < len(s.Index); i += 3 {
		a := Vec{s.Position[3*s.Index[i]], s.Position[3*s.Index[i]+1], s.Position[3*s.Index[i]+2]}
		b := Vec{s.Position[3*s.Index[i+1]], s.Position[3*s.Index[i+1]+1], s.Position[3*s.Index[i+1]+2]}
		c := Vec{s.Position[3*s.Index[i+2]], s.Position[3*s.Index[i+2]+1], s.Position[3*s.Index[i+2]+2]}
		vol += dot(a, cross(b, c)) / 6
	}
	if vol < 0 {
		for i := 0; i < len(s.Index); i += 3 {
			s.Index[i+1], s.Index[i+2] = s.Index[i+2], s.Index[i+1]
		}
	}
	return s
}

func revFixtureSphere(n, m int) Scan {
	var prof [][2]float64
	for k := 0; k <= m; k++ {
		a := math.Pi * float64(k) / float64(m)
		z := -50 * math.Cos(a)
		r := 50 * math.Sin(a)
		if k == 0 || k == m {
			r = 0
		}
		prof = append(prof, [2]float64{z, r})
	}
	return revFixtureRevolve(prof, false, n)
}

func revFixtureTorus(n, m int) Scan {
	var prof [][2]float64
	for j := 0; j < m; j++ {
		a := 2 * math.Pi * float64(j) / float64(m)
		prof = append(prof, [2]float64{15 * math.Sin(a), 35 + 15*math.Cos(a)})
	}
	return revFixtureRevolve(prof, true, n)
}

func revFixtureRoundShaft(n int) Scan {
	// Piecewise line + circular-arc meridional profile: a stepped shaft with
	// convex/concave fillet transitions and rounded end-cap corners.
	prof := [][2]float64{{-40, 0}, {-40, 10}}
	arc := func(cz, cr, rad, a0, a1 float64, steps int) {
		for i := 1; i <= steps; i++ {
			a := a0 + (a1-a0)*float64(i)/float64(steps)
			prof = append(prof, [2]float64{cz + rad*math.Cos(a), cr + rad*math.Sin(a)})
		}
	}
	arc(-36, 10, 4, math.Pi, math.Pi/2, 8)
	prof = append(prof, [2]float64{-27, 14})
	arc(-27, 11, 3, math.Pi/2, 0, 8)
	prof = append(prof, [2]float64{-24, 8})
	arc(-22, 8, 2, math.Pi, 3*math.Pi/2, 6)
	prof = append(prof, [2]float64{8, 6})
	arc(8, 8, 2, -math.Pi/2, 0, 6)
	prof = append(prof, [2]float64{10, 9})
	arc(13, 9, 3, math.Pi, math.Pi/2, 8)
	prof = append(prof, [2]float64{33, 12})
	arc(33, 9, 3, math.Pi/2, 0, 8)
	prof = append(prof, [2]float64{36, 0})
	return revFixtureRevolve(prof, false, n)
}

func revFixtureVase(n int) Scan {
	// Closed material shell with an open mouth and an inner wall: the
	// meridional profile starts at the outer bottom pole and ends at the
	// inner bottom pole.
	prof := [][2]float64{
		{0, 0}, {0, 25}, {6, 29}, {20, 32}, {38, 30}, {44, 27}, {44, 23},
		{38, 24}, {20, 25}, {8, 24}, {4, 20}, {4, 0},
	}
	return revFixtureRevolve(prof, false, n)
}

func revFixtureEllipsoid(n, m int, rz, rr float64) Scan {
	var prof [][2]float64
	for k := 0; k <= m; k++ {
		a := math.Pi * float64(k) / float64(m)
		z := -rz * math.Cos(a)
		r := rr * math.Sin(a)
		if k == 0 || k == m {
			r = 0
		}
		prof = append(prof, [2]float64{z, r})
	}
	return revFixtureRevolve(prof, false, n)
}

func revFixtureCylinder(n int) Scan {
	return revFixtureRevolve([][2]float64{{-40, 0}, {-40, 20}, {40, 20}, {40, 0}}, false, n)
}

func revFixtureCone(n int) Scan {
	return revFixtureRevolve([][2]float64{{-30, 0}, {-30, 20}, {35, 0}}, false, n)
}

func revFixtureFrustum(n int) Scan {
	return revFixtureRevolve([][2]float64{{-30, 0}, {-30, 20}, {30, 8}, {30, 0}}, false, n)
}

func revFixtureWavySphere(n, m int) Scan {
	var s Scan
	addP := func(x, y, z float64) int {
		i := len(s.Position) / 3
		s.Position = append(s.Position, x, y, z)
		return i
	}
	addF := func(a, b, c int) { s.Index = append(s.Index, a, b, c) }
	top := addP(0, 50, 0)
	for j := 1; j < m; j++ {
		v := math.Pi * float64(j) / float64(m)
		for i := 0; i < n; i++ {
			u := 2 * math.Pi * float64(i) / float64(n)
			r := 50 * (1 + .08*math.Sin(5*u)*math.Pow(math.Sin(v), 3) + .04*math.Cos(6*v))
			addP(r*math.Sin(v)*math.Cos(u), r*math.Cos(v), r*math.Sin(v)*math.Sin(u))
		}
	}
	bottom := addP(0, -50, 0)
	for i := 0; i < n; i++ {
		a, b := 1+i, 1+(i+1)%n
		addF(top, b, a)
	}
	for j := 0; j < m-2; j++ {
		for i := 0; i < n; i++ {
			a, b := 1+j*n+i, 1+j*n+(i+1)%n
			c, d := a+n, b+n
			addF(a, b, c)
			addF(b, d, c)
		}
	}
	for i := 0; i < n; i++ {
		a, b := 1+(m-2)*n+i, 1+(m-2)*n+(i+1)%n
		addF(a, b, bottom)
	}
	return s
}

func revFixtureDentSphere(n, m int) Scan {
	s := revFixtureSphere(n, m)
	d1 := Vec{1, 0, 0}
	d2 := Vec{0, 1, 0}
	for i := 0; i < len(s.Position); i += 3 {
		p := Vec{s.Position[i], s.Position[i+1], s.Position[i+2]}
		l := norm(p)
		if l == 0 {
			continue
		}
		u := mul(p, 1/l)
		// Two unequal localized side cavities break every rotational axis.
		f := 1 - .28*math.Exp(-(1-dot(u, d1))/.015) - .14*math.Exp(-(1-dot(u, d2))/.02)
		p = mul(u, l*f)
		s.Position[i], s.Position[i+1], s.Position[i+2] = p[0], p[1], p[2]
	}
	return s
}

func revFixtureOffAxisHoleDisk() Scan {
	// Circular disk with an eccentric (off-axis) through-hole, tessellated
	// independently with a same-parameter annular cap strip.
	const n = 96
	const z0, z1 = 0., 8.
	var s Scan
	vertex := func(x, y, z float64) int {
		i := len(s.Position) / 3
		s.Position = append(s.Position, x, y, z)
		return i
	}
	var ob, ot, ib, it [n]int
	for i := 0; i < n; i++ {
		a := 2 * math.Pi * float64(i) / float64(n)
		c, sn := math.Cos(a), math.Sin(a)
		ox, oy := 30*c, 30*sn
		ix, iy := 12+6*c, 6*sn
		ob[i] = vertex(ox, oy, z0)
		ot[i] = vertex(ox, oy, z1)
		ib[i] = vertex(ix, iy, z0)
		it[i] = vertex(ix, iy, z1)
	}
	tri := func(a, b, c int) { s.Index = append(s.Index, a, b, c) }
	for i := 0; i < n; i++ {
		j := (i + 1) % n
		// Outer wall outward, hole wall toward the hole.
		tri(ob[i], ob[j], ot[i])
		tri(ob[j], ot[j], ot[i])
		tri(ib[i], it[i], ib[j])
		tri(ib[j], it[i], it[j])
		// Top cap +Z, bottom cap -Z.
		tri(it[i], ot[i], ot[j])
		tri(it[i], ot[j], it[j])
		tri(ib[i], ob[j], ob[i])
		tri(ib[i], ib[j], ob[j])
	}
	// Orient by signed volume.
	vol := 0.
	for i := 0; i < len(s.Index); i += 3 {
		a := Vec{s.Position[3*s.Index[i]], s.Position[3*s.Index[i]+1], s.Position[3*s.Index[i]+2]}
		b := Vec{s.Position[3*s.Index[i+1]], s.Position[3*s.Index[i+1]+1], s.Position[3*s.Index[i+1]+2]}
		c := Vec{s.Position[3*s.Index[i+2]], s.Position[3*s.Index[i+2]+1], s.Position[3*s.Index[i+2]+2]}
		vol += dot(a, cross(b, c)) / 6
	}
	if vol < 0 {
		for i := 0; i < len(s.Index); i += 3 {
			s.Index[i+1], s.Index[i+2] = s.Index[i+2], s.Index[i+1]
		}
	}
	return s
}

func revFixtureOpenTube() Scan {
	const n = 64
	var s Scan
	for _, r := range []float64{12, 12} {
		for _, z := range []float64{-20, 20} {
			for i := 0; i < n; i++ {
				a := 2 * math.Pi * float64(i) / float64(n)
				s.Position = append(s.Position, r*math.Cos(a), r*math.Sin(a), z)
			}
		}
	}
	for i := 0; i < n; i++ {
		j := (i + 1) % n
		s.Index = append(s.Index, i, j, n+j, i, n+j, n+i)
	}
	return s
}

func revFixtureNestedSpheres() Scan {
	outer := revFixtureSphere(64, 32)
	inner := revFixtureSphere(48, 24)
	// Scale inner sphere to radius 20 concentric with outer.
	for i := 0; i < len(inner.Position); i++ {
		inner.Position[i] *= .4
	}
	n := len(outer.Position) / 3
	s := outer
	for _, p := range inner.Position {
		s.Position = append(s.Position, p)
	}
	for _, id := range inner.Index {
		s.Index = append(s.Index, id+n)
	}
	return s
}

func revFixtureRotateScale(s Scan, scale float64, R [3][3]float64, t Vec) Scan {
	out := Scan{}
	for i := 0; i < len(s.Position); i += 3 {
		p := Vec{s.Position[i], s.Position[i+1], s.Position[i+2]}
		q := Vec{
			R[0][0]*p[0] + R[0][1]*p[1] + R[0][2]*p[2],
			R[1][0]*p[0] + R[1][1]*p[1] + R[1][2]*p[2],
			R[2][0]*p[0] + R[2][1]*p[1] + R[2][2]*p[2],
		}
		q = add(mul(q, scale), t)
		out.Position = append(out.Position, q[0], q[1], q[2])
	}
	out.Index = append([]int(nil), s.Index...)
	return out
}

func revRot3(ax, ay, az float64) [3][3]float64 {
	cx, sx := math.Cos(ax), math.Sin(ax)
	cy, sy := math.Cos(ay), math.Sin(ay)
	cz, sz := math.Cos(az), math.Sin(az)
	return [3][3]float64{
		{cy * cz, -cy * sz, sy},
		{sx*sy*cz + cx*sz, -sx*sy*sz + cx*cz, -sx * cy},
		{-cx*sy*cz + sx*sz, cx*sy*sz + sx*cz, cx * cy},
	}
}

func checkRevolutionReplay(t *testing.T, name string, r BuildResult) {
	t.Helper()
	gz, e := gzip.NewReader(bytes.NewReader(r.DSH))
	if e != nil {
		t.Fatalf("%s DSH gzip: %v", name, e)
	}
	raw, e := readAll(gz)
	gz.Close()
	if e != nil {
		t.Fatalf("%s DSH read: %v", name, e)
	}
	if !bytes.HasPrefix(raw, revolutionMagic[:]) {
		t.Fatalf("%s is not a DSHR1 container", name)
	}
	// Source-free recipe: only frame/model/tessellation fields, no triangles.
	for _, forbidden := range []string{`"Position"`, `"Index"`, `"Triangles"`} {
		if bytes.Contains(raw, []byte(forbidden)) {
			t.Fatalf("%s recipe unexpectedly contains %s", name, forbidden)
		}
	}
	u, _, e := SolveDeshimator(bytes.NewReader(raw), nil)
	if e != nil {
		t.Fatalf("%s replay decode: %v", name, e)
	}
	var stl bytes.Buffer
	if e = WriteSTL(&stl, u.Mesh); e != nil {
		t.Fatalf("%s replay STL: %v", name, e)
	}
	if !bytes.Equal(stl.Bytes(), r.STL) {
		t.Fatalf("%s replay STL is not byte-identical", name)
	}
}

func readAll(r interface{ Read([]byte) (int, error) }) ([]byte, error) {
	var b bytes.Buffer
	_, e := b.ReadFrom(r)
	return b.Bytes(), e
}

func TestRevolutionIndependentPositiveFixtures(t *testing.T) {
	base := []struct {
		name  string
		raw   Scan
		model string
		euler int
	}{
		{"sphere", revFixtureSphere(72, 36), "sphere", 2},
		{"torus", revFixtureTorus(72, 36), "torus", 0},
		{"rounded-shaft", revFixtureRoundShaft(72), "spline", 2},
		{"vase-pot", revFixtureVase(96), "spline", 2},
		{"ellipsoid", revFixtureEllipsoid(72, 36, 50, 30), "spline", 2},
		{"cone", revFixtureCone(96), "cone", 2},
		{"frustum", revFixtureFrustum(96), "frustum", 2},
	}
	transforms := []struct {
		name  string
		scale float64
		R     [3][3]float64
		t     Vec
	}{
		{"base", 1, revRot3(0, 0, 0), Vec{}},
		{"rot-scale-small", .37, revRot3(.43, -.71, 1.13), Vec{12.5, -31.7, 8.9}},
		{"rot-scale-large", 22, revRot3(-1.2, .55, .88), Vec{-120.4, 77.2, -63.6}},
	}
	for _, c := range base {
		for _, tr := range transforms {
			name := c.name + "__" + tr.name
			raw := revFixtureRotateScale(c.raw, tr.scale, tr.R, tr.t)
			inTris := len(raw.Index) / 3
			start := time.Now()
			r, e := Build(raw, BuildOptions{AutoStructural: true, RelativeTolerance: .00277, Target: max(4, inTris*3/4), DetailSamples: 4000})
			elapsed := float64(time.Since(start).Microseconds()) / 1000
			if e != nil {
				t.Fatalf("%s build: %v", name, e)
			}
			if r.Report.Mode != "analytic-revolution" || r.Report.Revolution == nil {
				t.Fatalf("%s did not select revolution: mode=%s warnings=%v", name, r.Report.Mode, r.Report.Warnings)
			}
			if r.Report.Revolution.Model != c.model {
				t.Fatalf("%s model=%s want %s", name, r.Report.Revolution.Model, c.model)
			}
			if !r.Report.GeometryPassed || !r.Report.SourceFree || !r.Report.Reduced || !r.Report.TargetMet || !r.Report.Accepted {
				t.Fatalf("%s gates failed: geom=%v sourcefree=%v reduced=%v target=%v accepted=%v warnings=%v", name, r.Report.GeometryPassed, r.Report.SourceFree, r.Report.Reduced, r.Report.TargetMet, r.Report.Accepted, r.Report.Warnings)
			}
			if !r.Report.Dimensions.Passed || !r.Report.Volume.Applicable || !r.Report.Volume.Passed {
				t.Fatalf("%s dimensions/volume failed dim=%+v vol=%+v", name, r.Report.Dimensions, r.Report.Volume)
			}
			if r.Report.Input.Euler != c.euler || r.Report.Output.Euler != c.euler || r.Report.Output.Components != 1 || r.Report.Input.Components != 1 {
				t.Fatalf("%s topology mismatch in=%+v out=%+v", name, r.Report.Input, r.Report.Output)
			}
			if r.Report.Output.Boundary != 0 || r.Report.Output.NonManifold != 0 || r.Report.Output.Degenerate != 0 || r.Report.Output.DuplicateFaces != 0 || r.Report.Validation.Crossings != 0 {
				t.Fatalf("%s invalid output topology out=%+v crossings=%d", name, r.Report.Output, r.Report.Validation.Crossings)
			}
			checkRevolutionReplay(t, name, r)
			t.Logf("METRIC %s model=%s inputTris=%d outputTris=%d recipeBytes=%d runtimeMS=%.3f maxDimErr=%.6g volumeDelta=%.6g areaP95=%.6g", name, r.Report.Revolution.Model, inTris, r.Report.Output.Triangles, len(r.DSH), elapsed, r.Report.Dimensions.MaxError, r.Report.Volume.Delta, r.Report.Detail.Area.P95)
		}
	}
}

func TestRevolutionSTLFloat32AndReplay(t *testing.T) {
	R := revRot3(1.2, -.7, .9)
	shift := Vec{87.3, -41.2, 56.8}
	cases := []struct {
		name  string
		raw   Scan
		model string
	}{
		{"sphere", revFixtureRotateScale(revFixtureSphere(72, 36), .05, R, shift), "sphere"},
		{"torus", revFixtureRotateScale(revFixtureTorus(72, 36), 1.0, R, shift), "torus"},
		{"vase", revFixtureRotateScale(revFixtureVase(72), 1.0, R, shift), "spline"},
		{"shaft", revFixtureRotateScale(revFixtureRoundShaft(72), .8, R, shift), "spline"},
	}
	for _, c := range cases {
		m := Mesh{Position: c.raw.Position, Index: c.raw.Index, Vertices: len(c.raw.Position) / 3, Triangles: len(c.raw.Index) / 3}
		var buf bytes.Buffer
		if e := WriteSTL(&buf, m); e != nil {
			t.Fatal(e)
		}
		f, e := os.CreateTemp(t.TempDir(), "rev-*.stl")
		if e != nil {
			t.Fatal(e)
		}
		if _, e = f.Write(buf.Bytes()); e != nil {
			t.Fatal(e)
		}
		f.Close()
		load, e := LoadScan(f.Name(), 1)
		if e != nil {
			t.Fatal(e)
		}
		r, e := Build(load, BuildOptions{AutoStructural: true, RelativeTolerance: .00277, Target: 5000, DetailSamples: 4000})
		if e != nil {
			t.Fatalf("%s: %v", c.name, e)
		}
		if r.Report.Mode != "analytic-revolution" || r.Report.Revolution == nil || r.Report.Revolution.Model != c.model {
			t.Fatalf("%s wrong mode/model mode=%s warnings=%v", c.name, r.Report.Mode, r.Report.Warnings)
		}
		if !r.Report.GeometryPassed || !r.Report.SourceFree {
			t.Fatalf("%s float32 geometry failed", c.name)
		}
		checkRevolutionReplay(t, c.name, r)
		t.Logf("METRIC float32-%s model=%s inputTris=%d outputTris=%d recipeBytes=%d accepted=%v", c.name, r.Report.Revolution.Model, r.Report.Input.Triangles, r.Report.Output.Triangles, len(r.DSH), r.Report.Accepted)
	}
}

func TestRevolutionModelRankingAndHeldOutResiduals(t *testing.T) {
	cases := []struct {
		name  string
		raw   Scan
		model string
		check func(t *testing.T, rep *RevolutionReport, tol float64)
	}{
		{
			name: "sphere", raw: revFixtureRotateScale(revFixtureSphere(72, 36), .37, revRot3(.43, -.71, 1.13), Vec{12.5, -31.7, 8.9}), model: "sphere",
			check: func(t *testing.T, rep *RevolutionReport, tol float64) {
				if rep.Candidates[0].FitResidual > tol*1e-9 {
					t.Fatalf("sphere fit residual not exact: %g", rep.Candidates[0].FitResidual)
				}
				if rep.Candidates[0].HeldOut.P95 > tol {
					t.Fatalf("sphere held-out residual too large: %+v tol=%g", rep.Candidates[0].HeldOut, tol)
				}
			},
		},
		{
			name: "torus", raw: revFixtureRotateScale(revFixtureTorus(72, 36), .37, revRot3(.43, -.71, 1.13), Vec{12.5, -31.7, 8.9}), model: "torus",
			check: func(t *testing.T, rep *RevolutionReport, tol float64) {
				if rep.Candidates[0].FitResidual > tol*1e-9 {
					t.Fatalf("torus fit residual not exact: %g", rep.Candidates[0].FitResidual)
				}
			},
		},
		{
			name: "ellipsoid", raw: revFixtureEllipsoid(72, 36, 50, 30), model: "spline",
			check: func(t *testing.T, rep *RevolutionReport, tol float64) {
				var sphere, spline *RevolutionCandidateReport
				for i := range rep.Candidates {
					switch rep.Candidates[i].Model {
					case "sphere":
						sphere = &rep.Candidates[i]
					case "spline":
						spline = &rep.Candidates[i]
					}
				}
				if sphere == nil || spline == nil || sphere.HeldOut.P95 <= 10*spline.HeldOut.P95 || spline.HeldOut.P95 > tol {
					t.Fatalf("unexpected ellipsoid residuals sphere=%+v spline=%+v", sphere, spline)
				}
			},
		},
		{
			name: "rounded-shaft", raw: revFixtureRoundShaft(72), model: "spline",
			check: func(t *testing.T, rep *RevolutionReport, tol float64) {
				var frustum, spline *RevolutionCandidateReport
				for i := range rep.Candidates {
					switch rep.Candidates[i].Model {
					case "frustum", "cone", "cylinder":
						frustum = &rep.Candidates[i]
					case "spline":
						spline = &rep.Candidates[i]
					}
				}
				if spline == nil || frustum == nil || frustum.HeldOut.P95 < 2*tol || spline.HeldOut.P95 > tol {
					t.Fatalf("unexpected shaft residuals frustum=%+v spline=%+v tol=%g", frustum, spline, tol)
				}
			},
		},
		{
			name: "vase", raw: revFixtureVase(96), model: "spline",
			check: func(t *testing.T, rep *RevolutionReport, tol float64) {
				for _, c := range rep.Candidates[1:] {
					if c.HeldOut.P95 <= rep.Candidates[0].HeldOut.P95 {
						t.Fatalf("non-selected candidate has lower held-out residual: %+v vs %+v", c, rep.Candidates[0])
					}
				}
			},
		},
	}
	for _, c := range cases {
		r, e := BuildSurfaceOfRevolution(c.raw, BuildOptions{RelativeTolerance: .00277, Target: 6000, DetailSamples: 4000})
		if e != nil {
			t.Fatalf("%s: %v", c.name, e)
		}
		rep := r.Report.Revolution
		if rep == nil || rep.Model != c.model || len(rep.Candidates) < 2 {
			t.Fatalf("%s model/ranking missing: %+v", c.name, rep)
		}
		if !rep.Candidates[0].Selected {
			t.Fatalf("%s top candidate not selected", c.name)
		}
		for i := 1; i < len(rep.Candidates); i++ {
			if rep.Candidates[i].Score < rep.Candidates[i-1].Score-1e-12 {
				t.Fatalf("%s ranking not sorted: %+v", c.name, rep.Candidates)
			}
		}
		c.check(t, rep, r.Report.NormalizedTolerance)
		t.Logf("METRIC ranking-%s model=%s candidates=%d topHeldOutP95=%.6g topScore=%.6g tol=%.6g", c.name, rep.Model, len(rep.Candidates), rep.Candidates[0].HeldOut.P95, rep.Candidates[0].Score, r.Report.NormalizedTolerance)
	}

	// Exact primitives: cylinder direct revolution path (the normal CLI
	// structural order accepts straight extrusions earlier), cone and frustum.
	for _, c := range []struct {
		name  string
		raw   Scan
		model string
	}{
		{"cylinder", revFixtureRotateScale(revFixtureCylinder(96), .8, revRot3(.3, .5, -1.1), Vec{7, -8, 9}), "cylinder"},
		{"cone", revFixtureRotateScale(revFixtureCone(96), .8, revRot3(.3, .5, -1.1), Vec{7, -8, 9}), "cone"},
		{"frustum", revFixtureRotateScale(revFixtureFrustum(96), 1.2, revRot3(-.4, .2, .9), Vec{-3, 4, 2}), "frustum"},
	} {
		r, e := BuildSurfaceOfRevolution(c.raw, BuildOptions{RelativeTolerance: .00277, Target: 4000, DetailSamples: 3000})
		if e != nil {
			t.Fatalf("%s: %v", c.name, e)
		}
		if r.Report.Revolution.Model != c.model {
			t.Fatalf("%s model=%s want %s", c.name, r.Report.Revolution.Model, c.model)
		}
		if len(r.Report.Revolution.Candidates) > 0 && r.Report.Revolution.Candidates[0].HeldOut.P95 > r.Report.NormalizedTolerance {
			t.Fatalf("%s primitive held-out residual too large", c.name)
		}
	}
}

func TestRevolutionNegativeControlsAndAutoFallback(t *testing.T) {
	box, _ := Demo("cube")
	negatives := []struct {
		name string
		raw  Scan
		opts BuildOptions
	}{
		{"box-freeform", revFixtureRotateScale(box, 1.2, revRot3(.33, .51, -.77), Vec{5, -2, 9}), BuildOptions{RelativeTolerance: .00277, DetailSamples: 3000}},
		{"deformed-sphere", revFixtureWavySphere(48, 24), BuildOptions{RelativeTolerance: .00277, DetailSamples: 3000}},
		{"side-cavity", revFixtureDentSphere(72, 36), BuildOptions{RelativeTolerance: .00277, DetailSamples: 3000}},
		{"off-axis-hole", revFixtureOffAxisHoleDisk(), BuildOptions{RelativeTolerance: .00277, DetailSamples: 3000}},
		{"open-shell", revFixtureOpenTube(), BuildOptions{RelativeTolerance: .00277, DetailSamples: 3000}},
		{"nested-components", revFixtureNestedSpheres(), BuildOptions{RelativeTolerance: .00277, DetailSamples: 3000}},
		{"no-profile-passes-gate", revFixtureSphere(24, 12), BuildOptions{AbsoluteTolerance: 1e-4, DetailSamples: 3000}},
	}
	for _, c := range negatives {
		_, e := BuildSurfaceOfRevolution(c.raw, c.opts)
		if e == nil {
			t.Fatalf("%s unexpectedly accepted as revolution", c.name)
		}
		if !strings.Contains(e.Error(), "revolution") {
			t.Fatalf("%s error message is not clear: %v", c.name, e)
		}
		t.Logf("NEGATIVE %s declined: %v", c.name, e)
	}

	// Normal auto-structural order: extrusion is attempted first, then
	// revolution. When both decline, the explicit warning and generic
	// curve-field fallback must remain (no source-detail substitution).
	wavy := revFixtureRotateScale(revFixtureWavySphere(48, 24), .8, revRot3(.2, -.4, .7), Vec{3, -2, 5})
	r, e := Build(wavy, BuildOptions{AutoStructural: true, Target: 400, DetailSamples: 1000, Attempts: 1})
	if e != nil {
		t.Fatalf("generic fallback failed unexpectedly: %v", e)
	}
	if r.Report.Mode == "source-detail" || r.Report.Mode == "analytic-extrusion" || r.Report.Mode == "analytic-revolution" {
		t.Fatalf("unexpected fallback mode %s", r.Report.Mode)
	}
	found := false
	for _, w := range r.Report.Warnings {
		if strings.Contains(w, "Structural extrusion candidate rejected") &&
			strings.Contains(w, "Surface of revolution candidate rejected") &&
			strings.Contains(w, "trying general curve field") {
			found = true
		}
	}
	if !found {
		t.Fatalf("missing explicit structural fallback warning: %v", r.Report.Warnings)
	}
	t.Logf("fallback mode=%s warnings=%v", r.Report.Mode, r.Report.Warnings)
}

func TestRevolutionStrictTargetFlagIndependence(t *testing.T) {
	raw := revFixtureSphere(72, 36)
	// Impossible tiny budget: geometry still passes, target/accepted report false.
	r, e := Build(raw, BuildOptions{AutoStructural: true, RelativeTolerance: .00277, Target: 16, DetailSamples: 3000})
	if e != nil {
		t.Fatal(e)
	}
	if r.Report.Mode != "analytic-revolution" || r.Report.Revolution == nil {
		t.Fatalf("revolution not selected: mode=%s warnings=%v", r.Report.Mode, r.Report.Warnings)
	}
	if !r.Report.GeometryPassed || !r.Report.SourceFree || r.Report.TargetMet || r.Report.Accepted {
		t.Fatalf("gate independence failed: geom=%v target=%v accepted=%v out=%d goal=%d", r.Report.GeometryPassed, r.Report.TargetMet, r.Report.Accepted, r.Report.Output.Triangles, r.Report.TriangleGoal)
	}
	hasBudgetWarning := false
	for _, w := range r.Report.Warnings {
		if strings.Contains(w, "exceeds the requested triangle budget") {
			hasBudgetWarning = true
		}
	}
	if !hasBudgetWarning {
		t.Fatalf("missing triangle-budget warning: %v", r.Report.Warnings)
	}
	checkRevolutionReplay(t, "tiny-target", r)
}

func validRevolutionSphereRecipe() RevolutionRecipe {
	return RevolutionRecipe{
		Axis: Vec{0, 0, 1}, U: Vec{1, 0, 0}, V: Vec{0, 1, 0}, Origin: Vec{0, 0, 0},
		Model: "sphere", Radius: 10, CenterZ: 0, AngularSegments: 24, LatitudeSegments: 12,
	}
}

func TestRevolutionInvalidRecipes(t *testing.T) {
	base := validRevolutionSphereRecipe()
	bad := map[string]RevolutionRecipe{}
	mut := func(name string, f func(*RevolutionRecipe)) {
		r := base
		f(&r)
		bad[name] = r
	}
	mut("bad-frame-not-orthogonal", func(r *RevolutionRecipe) { r.U = Vec{1, 1, 0} })
	mut("bad-frame-norm", func(r *RevolutionRecipe) { r.Axis = Vec{0, 0, 2} })
	mut("nonfinite-origin", func(r *RevolutionRecipe) { r.Origin = Vec{math.NaN(), 0, 0} })
	mut("too-few-angular", func(r *RevolutionRecipe) { r.AngularSegments = 2 })
	mut("sphere-zero-radius", func(r *RevolutionRecipe) { r.Radius = 0 })
	mut("sphere-bad-latitude", func(r *RevolutionRecipe) { r.LatitudeSegments = 1 })
	mut("triangle-budget", func(r *RevolutionRecipe) { r.AngularSegments = 8192; r.LatitudeSegments = 8192 })
	mut("torus-spindle", func(r *RevolutionRecipe) {
		r.Model = "torus"
		r.MajorRadius = 5
		r.MinorRadius = 5
		r.TubeSegments = 16
	})
	mut("torus-bad-tube", func(r *RevolutionRecipe) {
		r.Model = "torus"
		r.MajorRadius = 10
		r.MinorRadius = 2
		r.TubeSegments = 2
	})
	mut("frustum-inverted", func(r *RevolutionRecipe) {
		r.Model = "frustum"
		r.ZLo, r.ZHi, r.RadiusLo, r.RadiusHi = 5, 5, 3, 4
	})
	mut("frustum-zero-radii", func(r *RevolutionRecipe) {
		r.Model = "frustum"
		r.ZLo, r.ZHi, r.RadiusLo, r.RadiusHi = 0, 10, 0, 0
	})
	mut("cylinder-mismatch", func(r *RevolutionRecipe) {
		r.Model = "cylinder"
		r.ZLo, r.ZHi, r.RadiusLo, r.RadiusHi = 0, 10, 3, 4
	})
	mut("cone-not-apex", func(r *RevolutionRecipe) {
		r.Model = "cone"
		r.ZLo, r.ZHi, r.RadiusLo, r.RadiusHi = 0, 10, 3, 4
	})
	mut("frustum-equal-radii", func(r *RevolutionRecipe) {
		r.Model = "frustum"
		r.ZLo, r.ZHi, r.RadiusLo, r.RadiusHi = 0, 10, 4, 4
	})
	mut("spline-empty", func(r *RevolutionRecipe) {
		r.Model = "spline"
		r.Segments = nil
		r.ProfileTolerance = .01
	})
	mut("spline-discontinuous", func(r *RevolutionRecipe) {
		r.Model = "spline"
		r.ProfileTolerance = .01
		r.Segments = []RevolutionSegment{
			{P0: [2]float64{0, 0}, P1: [2]float64{5, 5}, M0: [2]float64{5, 5}, M1: [2]float64{5, 5}},
			{P0: [2]float64{6, 5}, P1: [2]float64{10, 0}, M0: [2]float64{4, -5}, M1: [2]float64{4, -5}},
		}
	})
	mut("spline-open-endpoint-off-axis", func(r *RevolutionRecipe) {
		r.Model = "spline"
		r.ProfileTolerance = .01
		r.Segments = []RevolutionSegment{{P0: [2]float64{0, 2}, P1: [2]float64{10, 2}, M0: [2]float64{10, 0}, M1: [2]float64{10, 0}}}
	})
	mut("spline-open-internal-axis-touch", func(r *RevolutionRecipe) {
		r.Model = "spline"
		r.ProfileTolerance = .01
		r.Segments = []RevolutionSegment{
			{P0: [2]float64{0, 0}, P1: [2]float64{5, 0}, M0: [2]float64{5, 0}, M1: [2]float64{5, 0}},
			{P0: [2]float64{5, 0}, P1: [2]float64{10, 0}, M0: [2]float64{5, 0}, M1: [2]float64{5, 0}},
		}
	})
	mut("spline-closed-unclosed", func(r *RevolutionRecipe) {
		r.Model = "spline"
		r.Closed = true
		r.ProfileTolerance = .01
		r.Segments = []RevolutionSegment{
			{P0: [2]float64{0, 5}, P1: [2]float64{5, 10}, M0: [2]float64{5, 5}, M1: [2]float64{5, 5}},
			{P0: [2]float64{5, 10}, P1: [2]float64{0, 8}, M0: [2]float64{-5, -2}, M1: [2]float64{-5, -2}},
		}
	})
	mut("spline-closed-touches-axis", func(r *RevolutionRecipe) {
		r.Model = "spline"
		r.Closed = true
		r.ProfileTolerance = .01
		r.Segments = []RevolutionSegment{
			{P0: [2]float64{0, 0}, P1: [2]float64{5, 10}, M0: [2]float64{5, 10}, M1: [2]float64{5, 10}},
			{P0: [2]float64{5, 10}, P1: [2]float64{0, 0}, M0: [2]float64{-5, -10}, M1: [2]float64{-5, -10}},
		}
	})
	mut("spline-closed-self-intersect", func(r *RevolutionRecipe) {
		r.Model = "spline"
		r.Closed = true
		r.ProfileTolerance = .01
		pts := [][2]float64{{0, 10}, {10, 20}, {10, 10}, {0, 20}}
		var segs []RevolutionSegment
		for i := range pts {
			a, b := pts[i], pts[(i+1)%len(pts)]
			m := [2]float64{b[0] - a[0], b[1] - a[1]}
			segs = append(segs, RevolutionSegment{P0: a, P1: b, M0: m, M1: m})
		}
		r.Segments = segs
	})
	mut("spline-zero-area-loop", func(r *RevolutionRecipe) {
		r.Model = "spline"
		r.Closed = true
		r.ProfileTolerance = .01
		segs := []RevolutionSegment{
			{P0: [2]float64{0, 5}, P1: [2]float64{10, 5}, M0: [2]float64{10, 0}, M1: [2]float64{10, 0}},
			{P0: [2]float64{10, 5}, P1: [2]float64{0, 5}, M0: [2]float64{-10, 0}, M1: [2]float64{-10, 0}},
		}
		r.Segments = segs
	})
	mut("spline-bad-profile-tolerance", func(r *RevolutionRecipe) {
		r.Model = "spline"
		r.ProfileTolerance = 0
		r.Segments = []RevolutionSegment{{P0: [2]float64{0, 0}, P1: [2]float64{10, 5}, M0: [2]float64{10, 5}, M1: [2]float64{10, 5}}}
	})
	for name, r := range bad {
		if e := validateRevolutionRecipe(r); e == nil {
			t.Fatalf("%s: validateRevolutionRecipe unexpectedly accepted", name)
		}
		if _, e := GenerateSurfaceOfRevolution(r); e == nil {
			t.Fatalf("%s: GenerateSurfaceOfRevolution unexpectedly accepted", name)
		}
		var b bytes.Buffer
		if e := encodeRevolution(&b, r, CoordinateTransform{Scale: 1}); e == nil {
			t.Fatalf("%s: encodeRevolution unexpectedly accepted", name)
		}
		t.Logf("invalid-recipe %s rejected", name)
	}
	// Degenerate profile that passes the structural field checks but fails
	// generation (zero-radius frustum height / sub-1e-12 area spline).
	degenerate := base
	degenerate.Model = "spline"
	degenerate.ProfileTolerance = .01
	degenerate.Segments = []RevolutionSegment{{P0: [2]float64{0, 0}, P1: [2]float64{0, 0}, M0: [2]float64{0, 0}, M1: [2]float64{0, 0}}}
	degenerate.Segments[0].P1 = [2]float64{0, 0}
	if _, e := GenerateSurfaceOfRevolution(degenerate); e == nil {
		t.Fatalf("degenerate spline unexpectedly generated")
	}
}

func TestRevolutionContainerMalformed(t *testing.T) {
	valid := revolutionContainer{
		Recipe:    validRevolutionSphereRecipe(),
		Transform: CoordinateTransform{Scale: 1, Center: Vec{0, 0, 0}},
	}
	encode := func(c revolutionContainer) []byte {
		raw, e := json.Marshal(c)
		if e != nil {
			t.Fatal(e)
		}
		var b bytes.Buffer
		b.Write(revolutionMagic[:])
		binary.Write(&b, binary.LittleEndian, uint32(len(raw)))
		b.Write(raw)
		return b.Bytes()
	}
	validRaw := encode(valid)
	if _, _, e := solveRevolutionContainer(bytes.NewReader(validRaw[8:])); e != nil {
		t.Fatalf("valid container rejected: %v", e)
	}
	bad := map[string]revolutionContainer{}
	c := valid
	c.Transform.Scale = 0
	bad["bad-transform-scale"] = c
	c = valid
	c.Recipe.Radius = -1
	bad["bad-recipe-radius"] = c
	c = valid
	c.Recipe.AngularSegments = 1
	bad["bad-angular"] = c
	for name, c := range bad {
		raw := encode(c)
		if _, _, e := solveRevolutionContainer(bytes.NewReader(raw[8:])); e == nil {
			t.Fatalf("%s container unexpectedly accepted", name)
		}
	}
	// Truncated length prefix and unknown override.
	if _, _, e := solveRevolutionContainer(bytes.NewReader(nil)); e == nil {
		t.Fatalf("truncated container unexpectedly accepted")
	}
	// SolveDeshimator must decode the container, and overrides must be rejected.
	cfg := Config{}
	if _, _, e := SolveDeshimator(bytes.NewReader(validRaw), nil); e != nil {
		t.Fatalf("SolveDeshimator valid container: %v", e)
	}
	if _, _, e := SolveDeshimator(bytes.NewReader(validRaw), &cfg); e == nil {
		t.Fatalf("revolution container accepted field overrides")
	}
}

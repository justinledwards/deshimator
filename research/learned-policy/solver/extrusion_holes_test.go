package solver

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"io"
	"math"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func circleLoop(cx, cy, r float64, n int) [][2]float64 {
	p := make([][2]float64, n)
	for i := range p {
		a := 2 * math.Pi * float64(i) / float64(n)
		p[i] = [2]float64{cx + r*math.Cos(a), cy + r*math.Sin(a)}
	}
	return p
}

func rectLoop(x0, y0, x1, y1 float64) [][2]float64 {
	return [][2]float64{{x0, y0}, {x1, y0}, {x1, y1}, {x0, y1}}
}

// extrudedProfileFixture builds an independent closed source mesh for a
// profile-with-holes extrusion directly in the XY plane along +Z.
func extrudedProfileFixture(outer [][2]float64, holes [][][2]float64, lower, upper float64) Scan {
	loops := append([][][2]float64{outer}, holes...)
	offsets := make([]int, len(loops))
	counts := make([]int, len(loops))
	total := 0
	for i, l := range loops {
		offsets[i] = total
		counts[i] = len(l)
		total += len(l)
	}
	s := Scan{}
	for _, z := range []float64{lower, upper} {
		for _, l := range loops {
			for _, p := range l {
				s.Position = append(s.Position, p[0], p[1], z)
			}
		}
	}
	// Walls: outer loop outward, holes face into the hole.
	for i := range loops {
		off, n := offsets[i], counts[i]
		for j := 0; j < n; j++ {
			k := (j + 1) % n
			a, b := off+j, off+k
			c, d := off+total+j, off+total+k
			if i == 0 {
				s.Index = append(s.Index, a, b, c, b, d, c)
			} else {
				s.Index = append(s.Index, a, c, b, b, c, d)
			}
		}
	}
	tri, e := triangulateCap2(outer, holes)
	if e != nil {
		panic(e)
	}
	mapLocal := func(local int) int {
		for i, l := range loops {
			if local < len(l) {
				return offsets[i] + local
			}
			local -= len(l)
		}
		panic("bad cap vertex")
	}
	for _, t := range tri {
		a, b, c := mapLocal(t[0]), mapLocal(t[1]), mapLocal(t[2])
		// bottom faces -Z (reverse), top faces +Z
		s.Index = append(s.Index, c, b, a)
		s.Index = append(s.Index, a+total, b+total, c+total)
	}
	return s
}

func transformScan(raw Scan, scale, angle float64, tx, ty, tz float64) Scan {
	s := Scan{Position: append([]float64(nil), raw.Position...), Index: append([]int(nil), raw.Index...)}
	c, sn := math.Cos(angle), math.Sin(angle)
	for i := 0; i < len(s.Position); i += 3 {
		x, y, z := s.Position[i], s.Position[i+1], s.Position[i+2]
		s.Position[i] = scale*(c*x-sn*y) + tx
		s.Position[i+1] = scale*(sn*x+c*y) + ty
		s.Position[i+2] = scale*z + tz
	}
	return s
}

func checkExtrusionCase(t *testing.T, name string, raw Scan, relativeTol float64) {
	t.Helper()
	s, tr, e := Normalize(raw)
	if e != nil {
		t.Fatalf("%s normalize: %v", name, e)
	}
	tol := IntrinsicExtent(raw) * relativeTol / tr.Scale
	r, _, e := DiscoverStraightExtrusion(s, tol)
	if e != nil {
		t.Fatalf("%s discover: %v", name, e)
	}
	m, e := GenerateStraightExtrusion(r)
	if e != nil {
		t.Fatalf("%s generate: %v", name, e)
	}
	it := TopologyOf(s.Position, s.Index)
	ot := TopologyOf(m.Position, m.Index)
	sf, sw := ManifoldFans(s.Index, len(s.Position)/3)
	of, ow := ManifoldFans(m.Index, m.Vertices)
	v := Validate(s, nil, m)
	dd := ValidateDetail(s, m, 12000)
	dim := CompareDimensions(s, m, tr, tol)
	vol := CompareVolume(s, m, it, ot, sf, sw, of, ow, v.Crossings, tr, tol)
	if !v.Passed || v.Crossings != 0 || of != 0 || ow != 0 || sf != 0 || sw != 0 ||
		ot.Boundary != 0 || ot.NonManifold != 0 || ot.Degenerate != 0 || ot.DuplicateFaces != 0 ||
		ot.Components != it.Components || ot.Euler != it.Euler || ot.Vertices != len(m.Position)/3 {
		t.Fatalf("%s topology/validate failed: in=%+v out=%+v validation=%+v fans=%d/%d winding=%d/%d",
			name, it, ot, v, of, of, ow, ow)
	}
	if !dim.Passed {
		t.Fatalf("%s dimensions failed: %+v", name, dim)
	}
	if !vol.Applicable || !vol.Passed {
		t.Fatalf("%s volume failed: %+v", name, vol)
	}
	if dd.Area.P95 > tol || dd.ReverseArea.P95 > tol || dd.HighCurvature.P95 > tol {
		t.Fatalf("%s detail failed area=%+v reverse=%+v curvature=%+v tol=%g", name, dd.Area, dd.ReverseArea, dd.HighCurvature, tol)
	}
	for _, b := range dd.WorstBins {
		if b.Stats.P95 > tol {
			t.Fatalf("%s worst bin failed %+v tol=%g", name, b, tol)
		}
	}
	// Recipe JSON round trip and deterministic generation.
	b, _ := json.Marshal(r)
	var rr ExtrusionRecipe
	if e = json.Unmarshal(b, &rr); e != nil {
		t.Fatal(e)
	}
	q, e := GenerateStraightExtrusion(rr)
	if e != nil || !slices.Equal(m.Index, q.Index) || !slices.Equal(m.Position, q.Position) {
		t.Fatalf("%s recipe replay changed geometry (%v)", name, e)
	}
	// Source-free DSH replay is byte-identical for selected analytic builds.
	res, err := Build(raw, BuildOptions{AutoStructural: true, RelativeTolerance: relativeTol, DetailSamples: 12000})
	if err != nil || res.Report.Mode != "analytic-extrusion" || !res.Report.GeometryPassed || !res.Report.SourceFree {
		t.Fatalf("%s structural selection failed %v %+v", name, err, res.Report)
	}
	if !res.Report.Dimensions.Passed || !res.Report.Volume.Applicable || !res.Report.Volume.Passed ||
		res.Report.Output.Boundary != 0 || res.Report.Output.NonManifold != 0 ||
		res.Report.Output.Degenerate != 0 || res.Report.Output.DuplicateFaces != 0 ||
		res.Report.Output.Components != res.Report.Input.Components ||
		res.Report.Output.Euler != res.Report.Input.Euler ||
		res.Report.Validation.Crossings != 0 || res.Report.OutputPinchedVertices != 0 ||
		res.Report.OutputWindingErrors != 0 ||
		res.Report.Detail.Area.P95 > tol || res.Report.Detail.ReverseArea.P95 > tol ||
		len(res.Report.Detail.WorstBins) > 0 && res.Report.Detail.WorstBins[0].Stats.P95 > tol {
		t.Fatalf("%s build gates failed: report=%+v", name, res.Report)
	}
	gz, e := gzip.NewReader(bytes.NewReader(res.DSH))
	if e != nil {
		t.Fatal(e)
	}
	rawRecipe, e := io.ReadAll(gz)
	if e != nil {
		t.Fatal(e)
	}
	if !bytes.HasPrefix(rawRecipe, extrusionMagic[:]) {
		t.Fatalf("%s analytic recipe is not a DSHX1 container", name)
	}
	u, _, e := SolveDeshimator(bytes.NewReader(rawRecipe), nil)
	if e != nil {
		t.Fatal(e)
	}
	var stl bytes.Buffer
	if e = WriteSTL(&stl, u.Mesh); e != nil || !bytes.Equal(stl.Bytes(), res.STL) {
		t.Fatalf("%s analytic DSH byte-for-byte STL replay failed", name)
	}
}

func TestThroughHoleExtrusions(t *testing.T) {
	plateOuter := rectLoop(-40, -25, 40, 25)
	multiRound := [][][2]float64{
		circleLoop(-22, 0, 7, 72),
		circleLoop(0, 10, 5, 64),
		circleLoop(20, -8, 6, 80),
	}
	checkExtrusionCase(t, "plate-3-round-holes", extrudedProfileFixture(plateOuter, multiRound, 0, 8), .00277)

	mixedHoles := [][][2]float64{
		circleLoop(-20, 8, 6, 72),
		rectLoop(-5, -18, 12, -6),
		[][2]float64{{18, -14}, {32, -4}, {22, 14}, {14, 2}},
	}
	checkExtrusionCase(t, "plate-mixed-holes", extrudedProfileFixture(plateOuter, mixedHoles, -4, 4), .00277)

	// Concave L-shaped outer profile with circular and polygonal through-holes.
	lShape := [][2]float64{{-40, -30}, {40, -30}, {40, -5}, {0, -5}, {0, 30}, {-40, 30}}
	concaveHoles := [][][2]float64{
		circleLoop(-22, -17, 7, 72),
		rectLoop(15, -22, 30, -11),
		circleLoop(-22, 12, 6, 64),
	}
	checkExtrusionCase(t, "concave-l-mixed-holes", extrudedProfileFixture(lShape, concaveHoles, 0, 6), .00277)

	// Notched rectangle (U-shaped concave outer) with two holes.
	notched := [][2]float64{{-35, -25}, {35, -25}, {35, 25}, {12, 25}, {12, 5}, {-12, 5}, {-12, 25}, {-35, 25}}
	notchHoles := [][][2]float64{
		circleLoop(-23, -8, 6, 64),
		circleLoop(23, -8, 6, 64),
	}
	checkExtrusionCase(t, "notched-rect-two-holes", extrudedProfileFixture(notched, notchHoles, 0, 5), .00277)

	// Circular outer profile with multiple mixed through-holes.
	diskOuter := circleLoop(0, 0, 40, 96)
	diskHoles := [][][2]float64{
		circleLoop(-18, 0, 6, 72),
		rectLoop(8, -12, 22, 4),
		rectLoop(-8, 14, 4, 24),
	}
	checkExtrusionCase(t, "disk-mixed-holes", extrudedProfileFixture(diskOuter, diskHoles, 0, 5), .00277)
}

func TestThroughHolePolygonVolumeSubtractsMaterial(t *testing.T) {
	outer := rectLoop(-30, -20, 30, 20)
	holes := [][][2]float64{
		rectLoop(-20, -10, -8, 8),
		rectLoop(4, -12, 20, 2),
		{{-8, 12}, {6, 12}, {0, 18}},
	}
	const lower, upper = -3.0, 7.0
	raw := extrudedProfileFixture(outer, holes, lower, upper)
	s, tr, e := Normalize(raw)
	if e != nil {
		t.Fatal(e)
	}
	r, _, e := DiscoverStraightExtrusion(s, .1)
	if e != nil {
		t.Fatal(e)
	}
	m, e := GenerateStraightExtrusion(r)
	if e != nil {
		t.Fatal(e)
	}
	got, _ := signedVolumeArea(m.Position, m.Index)
	outerArea := math.Abs(polygonArea2(outer))
	holeArea := 0.
	for _, h := range holes {
		holeArea += math.Abs(polygonArea2(h))
	}
	want := ((outerArea - holeArea) * (upper - lower)) / (tr.Scale * tr.Scale * tr.Scale)
	outerVolume := outerArea * (upper - lower) / (tr.Scale * tr.Scale * tr.Scale)
	if math.Abs(got-want) > 1e-8*math.Abs(want) {
		t.Fatalf("signed material volume %.12g != expected %.12g (outer %.12g, holes subtract %.12g)", got, want, outerVolume, outerVolume-want)
	}
	if !(got < outerVolume) {
		t.Fatalf("holes did not subtract material: %g >= %g", got, outerVolume)
	}
}

func TestThroughHoleTransformedVariants(t *testing.T) {
	outer := rectLoop(-35, -22, 35, 22)
	holes := [][][2]float64{
		circleLoop(-18, 0, 6, 72),
		rectLoop(4, -10, 22, 10),
	}
	base := extrudedProfileFixture(outer, holes, 0, 7)
	variants := []struct {
		name       string
		scale      float64
		angle      float64
		tx, ty, tz float64
	}{
		{"rotz23", 1, 23 * math.Pi / 180, 0, 0, 0},
		{"scale0.02", .02, 0, 0, 0, 0},
		{"scale37", 37, 0, 0, 0, 0},
		{"shift", 1, 0, 123.4, -56.7, 89.1},
		{"rotscale-shift", 3.7, 73 * math.Pi / 180, -45, 18, -9},
	}
	for _, v := range variants {
		checkExtrusionCase(t, "variant-"+v.name, transformScan(base, v.scale, v.angle, v.tx, v.ty, v.tz), .00277)
	}
}

type testMeshBuilder struct {
	s     Scan
	verts map[[3]float64]int
}

func (b *testMeshBuilder) vertex(p [3]float64) int {
	if b.verts == nil {
		b.verts = map[[3]float64]int{}
	}
	if i, ok := b.verts[p]; ok {
		return i
	}
	i := len(b.s.Position) / 3
	b.s.Position = append(b.s.Position, p[0], p[1], p[2])
	b.verts[p] = i
	return i
}
func (b *testMeshBuilder) tri(a, c, d [3]float64) {
	b.s.Index = append(b.s.Index, b.vertex(a), b.vertex(c), b.vertex(d))
}
func (b *testMeshBuilder) quad(a, c, d, e [3]float64) {
	b.tri(a, c, d)
	b.tri(a, d, e)
}
func (b *testMeshBuilder) box(x0, y0, z0, x1, y1, z1 float64, invert bool) {
	if invert {
		b.quad([3]float64{x0, y0, z0}, [3]float64{x0, y1, z0}, [3]float64{x1, y1, z0}, [3]float64{x1, y0, z0})
		b.quad([3]float64{x0, y0, z1}, [3]float64{x1, y0, z1}, [3]float64{x1, y1, z1}, [3]float64{x0, y1, z1})
		b.quad([3]float64{x0, y0, z0}, [3]float64{x0, y0, z1}, [3]float64{x1, y0, z1}, [3]float64{x1, y0, z0})
		b.quad([3]float64{x1, y1, z0}, [3]float64{x1, y1, z1}, [3]float64{x0, y1, z1}, [3]float64{x0, y1, z0})
		b.quad([3]float64{x1, y0, z0}, [3]float64{x1, y0, z1}, [3]float64{x1, y1, z1}, [3]float64{x1, y1, z0})
		b.quad([3]float64{x0, y1, z0}, [3]float64{x0, y1, z1}, [3]float64{x0, y0, z1}, [3]float64{x0, y0, z0})
		return
	}
	b.quad([3]float64{x0, y0, z0}, [3]float64{x0, y1, z0}, [3]float64{x1, y1, z0}, [3]float64{x1, y0, z0})
	b.quad([3]float64{x0, y0, z1}, [3]float64{x1, y0, z1}, [3]float64{x1, y1, z1}, [3]float64{x0, y1, z1})
	b.quad([3]float64{x0, y0, z0}, [3]float64{x1, y0, z0}, [3]float64{x1, y0, z1}, [3]float64{x0, y0, z1})
	b.quad([3]float64{x1, y1, z0}, [3]float64{x0, y1, z0}, [3]float64{x0, y1, z1}, [3]float64{x1, y1, z1})
	b.quad([3]float64{x1, y0, z0}, [3]float64{x1, y1, z0}, [3]float64{x1, y1, z1}, [3]float64{x1, y0, z1})
	b.quad([3]float64{x0, y1, z0}, [3]float64{x0, y0, z0}, [3]float64{x0, y0, z1}, [3]float64{x0, y1, z1})
}

func negativeControlFixtures() map[string]Scan {
	out := map[string]Scan{}

	// Fully enclosed internal cavity (two closed shells).
	{
		var b testMeshBuilder
		b.box(-20, -15, -10, 20, 15, 10, false)
		b.box(-16, -11, -6, 16, 11, 6, true)
		out["enclosed-cavity"] = b.s
	}
	// Chamfered/beveled box: vertical sides plus a sloped top bevel band.
	{
		var b testMeshBuilder
		A, B, C, D := [3]float64{-20, -15, -10}, [3]float64{20, -15, -10}, [3]float64{20, 15, -10}, [3]float64{-20, 15, -10}
		E, F, G, H := [3]float64{-20, -15, 8}, [3]float64{20, -15, 8}, [3]float64{20, 15, 8}, [3]float64{-20, 15, 8}
		I, J, K, L := [3]float64{-17, -12, 10}, [3]float64{17, -12, 10}, [3]float64{17, 12, 10}, [3]float64{-17, 12, 10}
		b.quad(A, D, C, B)
		b.quad(A, B, F, E)
		b.quad(C, D, H, G)
		b.quad(B, C, G, F)
		b.quad(D, A, E, H)
		b.quad(E, F, J, I)
		b.quad(G, H, L, K)
		b.quad(F, G, K, J)
		b.quad(H, E, I, L)
		b.quad(I, J, K, L)
		out["chamfered-bevel"] = b.s
	}
	// Drafted/tapered frustum.
	{
		var b testMeshBuilder
		B0, B1, B2, B3 := [3]float64{-20, -15, -10}, [3]float64{20, -15, -10}, [3]float64{20, 15, -10}, [3]float64{-20, 15, -10}
		T0, T1, T2, T3 := [3]float64{-15, -10, 10}, [3]float64{15, -10, 10}, [3]float64{15, 10, 10}, [3]float64{-15, 10, 10}
		b.quad(B0, B3, B2, B1)
		b.quad(T0, T1, T2, T3)
		b.quad(B0, B1, T1, T0)
		b.quad(B2, B3, T3, T2)
		b.quad(B1, B2, T2, T1)
		b.quad(B3, B0, T0, T3)
		out["drafted"] = b.s
	}
	// Stepped block: base slab plus narrower upper boss.
	{
		var b testMeshBuilder
		A, B, C, D := [3]float64{-20, -15, -10}, [3]float64{20, -15, -10}, [3]float64{20, 15, -10}, [3]float64{-20, 15, -10}
		E, F, G, H := [3]float64{-20, -15, 0}, [3]float64{20, -15, 0}, [3]float64{20, 15, 0}, [3]float64{-20, 15, 0}
		I, J, K, L := [3]float64{-12, -9, 0}, [3]float64{12, -9, 0}, [3]float64{12, 9, 0}, [3]float64{-12, 9, 0}
		It, Jt, Kt, Lt := [3]float64{-12, -9, 10}, [3]float64{12, -9, 10}, [3]float64{12, 9, 10}, [3]float64{-12, 9, 10}
		b.quad(A, D, C, B)
		b.quad(A, B, F, E)
		b.quad(C, D, H, G)
		b.quad(B, C, G, F)
		b.quad(D, A, E, H)
		b.quad(E, F, J, I)
		b.quad(F, G, K, J)
		b.quad(G, H, L, K)
		b.quad(H, E, I, L)
		b.quad(I, J, Jt, It)
		b.quad(K, L, Lt, Kt)
		b.quad(J, K, Kt, Jt)
		b.quad(L, I, It, Lt)
		b.quad(It, Jt, Kt, Lt)
		out["stepped"] = b.s
	}
	// Open tube: walls only, source not closed.
	{
		var s Scan
		const n = 48
		for _, r := range []float64{20, 8} {
			for _, z := range []float64{0, 30} {
				for i := 0; i < n; i++ {
					a := 2 * math.Pi * float64(i) / n
					s.Position = append(s.Position, r*math.Cos(a), r*math.Sin(a), z)
				}
			}
		}
		for i := 0; i < n; i++ {
			j := (i + 1) % n
			s.Index = append(s.Index, i, j, n+j, i, n+j, n+i)
			s.Index = append(s.Index, 2*n+i, 3*n+j, 2*n+j, 2*n+i, 3*n+i, 3*n+j)
		}
		out["open-tube"] = s
	}
	return out
}

func TestRejectsNonExtrusions(t *testing.T) {
	fixtures := negativeControlFixtures()
	for name, raw := range fixtures {
		t.Run(name, func(t *testing.T) {
			s, tr, e := Normalize(raw)
			if e != nil {
				t.Fatalf("fixture normalize: %v", e)
			}
			topo := TopologyOf(s.Position, s.Index)
			if name != "open-tube" && (topo.Boundary != 0 || topo.NonManifold != 0 || topo.Degenerate != 0 || topo.DuplicateFaces != 0) {
				t.Fatalf("fixture is not clean closed source: %+v", topo)
			}
			tol := IntrinsicExtent(raw) * .00277 / tr.Scale
			if _, _, e = DiscoverStraightExtrusion(s, tol); e == nil {
				t.Fatalf("%s unexpectedly discovered as straight extrusion", name)
			}
			if _, e = BuildStraightExtrusion(raw, BuildOptions{RelativeTolerance: .00277, DetailSamples: 2000}); e == nil {
				t.Fatalf("%s unexpectedly built as analytic extrusion", name)
			}
		})
	}
}

func TestTriangulateCapWithHoles(t *testing.T) {
	cases := []struct {
		name  string
		outer [][2]float64
		holes [][][2]float64
	}{
		{"square-square", rectLoop(-10, -10, 10, 10), [][][2]float64{rectLoop(-4, -4, 4, 4)}},
		{"rect-grid-holes", rectLoop(-30, -20, 30, 20), [][][2]float64{
			rectLoop(-22, -12, -12, -2), rectLoop(-2, -12, 8, -2),
			rectLoop(-22, 2, -12, 12), rectLoop(-2, 2, 8, 12),
		}},
		{"concave-hole", rectLoop(-20, -20, 20, 20), [][][2]float64{
			{{-8, -8}, {8, -8}, {8, -2}, {-2, -2}, {-2, 8}, {-8, 8}},
		}},
		{"concave-outer-multiple", [][2]float64{{-30, -20}, {30, -20}, {30, 20}, {10, 20}, {10, 4}, {-10, 4}, {-10, 20}, {-30, 20}}, [][][2]float64{
			circleLoop(-20, -10, 5, 32),
			{{2, -14}, {20, -14}, {20, -4}, {8, -4}, {8, -9}, {2, -9}},
			circleLoop(20, 10, 5, 24),
		}},
		{"circle-outer-two-holes", circleLoop(0, 0, 25, 48), [][][2]float64{
			rectLoop(-12, -6, -2, 6),
			circleLoop(9, 0, 4, 24),
		}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			for _, variant := range []struct {
				name string
				rev  bool
			}{{"ccw", false}, {"cw-input", true}} {
				outer := append([][2]float64(nil), c.outer...)
				if variant.rev {
					reverse2(outer)
				}
				holes := make([][][2]float64, len(c.holes))
				for i, h := range c.holes {
					holes[i] = append([][2]float64(nil), h...)
					if variant.rev {
						reverse2(holes[i])
					}
				}
				tri, e := triangulateCap2(outer, holes)
				if e != nil {
					t.Fatalf("%s/%s: %v", c.name, variant.name, e)
				}
				v := len(outer)
				for _, h := range holes {
					v += len(h)
				}
				want := v + 2*len(holes) - 2
				if len(tri) != want {
					t.Fatalf("%s/%s: got %d triangles want %d", c.name, variant.name, len(tri), want)
				}
			}
		})
	}
}

func throughHoleCLIFixtures() map[string]Scan {
	out := map[string]Scan{}
	plateOuter := rectLoop(-40, -25, 40, 25)
	out["plate-3-round-holes"] = extrudedProfileFixture(plateOuter, [][][2]float64{
		circleLoop(-22, 0, 7, 72),
		circleLoop(0, 10, 5, 64),
		circleLoop(20, -8, 6, 80),
	}, 0, 8)
	mixed := extrudedProfileFixture(plateOuter, [][][2]float64{
		circleLoop(-20, 8, 6, 72),
		rectLoop(-5, -18, 12, -6),
		{{18, -14}, {32, -4}, {22, 14}, {14, 2}},
	}, -4, 4)
	out["plate-mixed-holes"] = mixed
	lShape := [][2]float64{{-40, -30}, {40, -30}, {40, -5}, {0, -5}, {0, 30}, {-40, 30}}
	out["concave-l-mixed-holes"] = extrudedProfileFixture(lShape, [][][2]float64{
		circleLoop(-22, -17, 7, 72),
		rectLoop(15, -22, 30, -11),
		circleLoop(-22, 12, 6, 64),
	}, 0, 6)
	notched := [][2]float64{{-35, -25}, {35, -25}, {35, 25}, {12, 25}, {12, 5}, {-12, 5}, {-12, 25}, {-35, 25}}
	out["notched-rect-two-holes"] = extrudedProfileFixture(notched, [][][2]float64{
		circleLoop(-23, -8, 6, 64),
		circleLoop(23, -8, 6, 64),
	}, 0, 5)
	out["plate-mixed-holes-rot23-scale3.7-shift"] = transformScan(mixed, 3.7, 23*math.Pi/180, 123.4, -56.7, 89.1)
	for name, raw := range negativeControlFixtures() {
		out["reject-"+name] = raw
	}
	return out
}

// TestWriteThroughHoleFixtures is a disabled-by-default fixture exporter used
// for CLI validation. Set DESHIMATOR_THROUGH_HOLE_FIXTURES to a directory to
// emit binary STL inputs for pack/unpack/extrudebench runs.
func TestWriteThroughHoleFixtures(t *testing.T) {
	dir := os.Getenv("DESHIMATOR_THROUGH_HOLE_FIXTURES")
	if dir == "" {
		t.Skip("set DESHIMATOR_THROUGH_HOLE_FIXTURES to export STL fixtures")
	}
	if e := os.MkdirAll(dir, 0755); e != nil {
		t.Fatal(e)
	}
	for name, raw := range throughHoleCLIFixtures() {
		m := Mesh{Position: raw.Position, Index: raw.Index, Vertices: len(raw.Position) / 3, Triangles: len(raw.Index) / 3}
		var b bytes.Buffer
		if e := WriteSTL(&b, m); e != nil {
			t.Fatal(e)
		}
		if e := os.WriteFile(filepath.Join(dir, name+".stl"), b.Bytes(), 0644); e != nil {
			t.Fatal(e)
		}
	}
}

func TestRejectsInvalidHoleRecipes(t *testing.T) {
	outer := rectLoop(-20, -20, 20, 20)
	baseProfile := func(holes ...ExtrusionProfile) ExtrusionRecipe {
		ps := []ExtrusionProfile{{Polygon: outer, Parent: -1}}
		for _, h := range holes {
			h.Parent = 0
			ps = append(ps, h)
		}
		return ExtrusionRecipe{Axis: Vec{0, 0, 1}, U: Vec{1, 0, 0}, V: Vec{0, 1, 0}, Lower: 0, Upper: 5, Profiles: ps}
	}
	bad := map[string]ExtrusionRecipe{
		"outside":     baseProfile(ExtrusionProfile{Polygon: rectLoop(25, -3, 30, 3)}),
		"overlap":     baseProfile(ExtrusionProfile{Polygon: rectLoop(-5, -5, 5, 5)}, ExtrusionProfile{Polygon: rectLoop(0, -5, 8, 5)}),
		"touch-outer": baseProfile(ExtrusionProfile{Polygon: rectLoop(-20, -5, -10, 5)}),
		"self-cross":  baseProfile(ExtrusionProfile{Polygon: [][2]float64{{-5, -5}, {5, 5}, {-5, 5}, {5, -5}}}),
		"nested": func() ExtrusionRecipe {
			r := baseProfile(ExtrusionProfile{Polygon: rectLoop(-15, -15, 15, 15)})
			r.Profiles = append(r.Profiles, ExtrusionProfile{Polygon: rectLoop(-5, -5, 5, 5), Parent: 1})
			return r
		}(),
	}
	for name, r := range bad {
		t.Run(name, func(t *testing.T) {
			if _, e := GenerateStraightExtrusion(r); e == nil {
				t.Fatalf("%s recipe unexpectedly generated", name)
			}
			if name == "nested" {
				if e := validateExtrusionRecipe(r); e == nil {
					t.Fatalf("nested hole recipe unexpectedly validated")
				}
			}
		})
	}
}

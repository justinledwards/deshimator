package solver

import (
	"math"
	"testing"
)

func planarGridMesh(n int, holes func(x, y int) bool, z float64) Mesh {
	// Full vertex grid with selected cells kept, +Z orientation.
	var pos []float64
	id := make([][]int, n+1)
	for y := 0; y <= n; y++ {
		id[y] = make([]int, n+1)
		for x := 0; x <= n; x++ {
			id[y][x] = len(pos) / 3
			pos = append(pos, float64(x), float64(y), z)
		}
	}
	var idx []int
	for y := 0; y < n; y++ {
		for x := 0; x < n; x++ {
			if holes != nil && holes(x, y) {
				continue
			}
			a, b, c, d := id[y][x], id[y][x+1], id[y+1][x+1], id[y+1][x]
			idx = append(idx, a, b, c, a, c, d)
		}
	}
	// Compact to referenced vertices so tests start with a clean indexed scan.
	return compact(toVecs(pos), toFaces(idx))
}

func toVecs(pos []float64) []Vec {
	out := make([]Vec, len(pos)/3)
	for i := range out {
		copy(out[i][:], pos[3*i:3*i+3])
	}
	return out
}

func toFaces(idx []int) [][3]int {
	out := make([][3]int, len(idx)/3)
	for i := range out {
		copy(out[i][:], idx[3*i:3*i+3])
	}
	return out
}

func TestPlanarExactDensePlateAndTransform(t *testing.T) {
	base := planarGridMesh(8, nil, 0)
	out := SimplifyPlanarExact(base)
	if out.Planar == nil || out.Planar.ReplacedComponents != 1 || out.Triangles != 2 {
		t.Fatalf("dense plate not reduced to 2 triangles: tris=%d stats=%+v", out.Triangles, out.Planar)
	}
	if topo := TopologyOf(out.Position, out.Index); topo.Boundary != 4 || topo.NonManifold != 0 || topo.Degenerate != 0 || topo.DuplicateFaces != 0 {
		t.Fatalf("bad plate topology: %+v", topo)
	}
	area := 0.0
	for _, f := range toFaces(out.Index) {
		P := toVecs(out.Position)
		area += norm(cross(sub(P[f[1]], P[f[0]]), sub(P[f[2]], P[f[0]]))) / 2
	}
	if math.Abs(area-64) > 1e-9 {
		t.Fatalf("plate area %g != 64", area)
	}
	// Rotate/permute vertex ids and translate/scale with exact binary shifts.
	m := planarGridMesh(5, nil, 3.5)
	P := toVecs(m.Position)
	n := len(P)
	perm := make([]int, n)
	for i := range perm {
		perm[i] = (i*7 + 3) % n
	}
	for i := range P {
		p := P[i]
		P[i] = Vec{p[0]*2 + 100, p[1]*2 - 50, p[2]}
	}
	// Rebuild positions in permuted order (inverse mapping) and remap faces.
	P2 := make([]Vec, n)
	for i, v := range P {
		P2[perm[i]] = v
	}
	Forig := toFaces(m.Index)
	for i := range Forig {
		for k := range Forig[i] {
			Forig[i][k] = perm[Forig[i][k]]
		}
	}
	trans := Mesh{Position: flattenVecs(P2), Index: flattenFaces(Forig), Vertices: n, Triangles: len(Forig)}
	out2 := SimplifyPlanarExact(trans)
	if out2.Planar == nil || out2.Triangles != 2 {
		t.Fatalf("transformed plate not reduced: tris=%d stats=%+v", out2.Triangles, out2.Planar)
	}
	area2 := 0.0
	Q := toVecs(out2.Position)
	for _, f := range toFaces(out2.Index) {
		area2 += norm(cross(sub(Q[f[1]], Q[f[0]]), sub(Q[f[2]], Q[f[0]]))) / 2
	}
	if math.Abs(area2-4*25) > 1e-9 {
		t.Fatalf("transformed plate area %g != 100", area2)
	}
}

func flattenVecs(P []Vec) []float64 {
	out := make([]float64, 0, len(P)*3)
	for _, p := range P {
		out = append(out, p[:]...)
	}
	return out
}
func flattenFaces(F [][3]int) []int {
	out := make([]int, 0, len(F)*3)
	for _, f := range F {
		out = append(out, f[:]...)
	}
	return out
}

func TestPlanarExactHolesAndIsland(t *testing.T) {
	// Annular panel: 2x2 hole in an 8x8 plate.
	inHole := func(x, y int) bool { return x >= 3 && x < 5 && y >= 3 && y < 5 }
	out := SimplifyPlanarExact(planarGridMesh(8, inHole, 0))
	if out.Planar == nil || out.Planar.Holes != 1 || out.Triangles > 24 {
		t.Fatalf("annular panel: tris=%d stats=%+v", out.Triangles, out.Planar)
	}
	topo := TopologyOf(out.Position, out.Index)
	if topo.Components != 1 || topo.Boundary != 8 || topo.NonManifold != 0 || topo.Degenerate != 0 || topo.DuplicateFaces != 0 || topo.Euler != 0 {
		t.Fatalf("annular topology: %+v", topo)
	}
	wantArea := 64.0 - 4.0
	area := 0.0
	Q := toVecs(out.Position)
	for _, f := range toFaces(out.Index) {
		area += norm(cross(sub(Q[f[1]], Q[f[0]]), sub(Q[f[2]], Q[f[0]]))) / 2
	}
	if math.Abs(area-wantArea) > 1e-9 {
		t.Fatalf("annular area %g != %g", area, wantArea)
	}
	// Three disjoint rectangular holes in a 10x10 plate.
	threeHoles := func(x, y int) bool {
		return (x >= 1 && x < 3 && y >= 1 && y < 3) ||
			(x >= 6 && x < 8 && y >= 1 && y < 3) ||
			(x >= 6 && x < 8 && y >= 6 && y < 8)
	}
	out2 := SimplifyPlanarExact(planarGridMesh(10, threeHoles, 0))
	if out2.Planar == nil || out2.Planar.Holes != 3 || !out2.TopologyValid() {
		t.Fatalf("multi-hole panel: %+v topo=%+v", out2.Planar, TopologyOf(out2.Position, out2.Index))
	}
	t2 := TopologyOf(out2.Position, out2.Index)
	if t2.Boundary != 16 || t2.Euler != -2 || t2.Components != 1 {
		t.Fatalf("multi-hole topology: %+v", t2)
	}
	wantArea2 := 100.0 - 3*4.0
	area2 := 0.0
	Q2 := toVecs(out2.Position)
	for _, f := range toFaces(out2.Index) {
		area2 += norm(cross(sub(Q2[f[1]], Q2[f[0]]), sub(Q2[f[2]], Q2[f[0]]))) / 2
	}
	if math.Abs(area2-wantArea2) > 1e-9 {
		t.Fatalf("multi-hole area %g != %g", area2, wantArea2)
	}
	// Narrow 1-cell slot hole.
	slot := func(x, y int) bool { return x == 4 && y >= 2 && y < 6 }
	slotMesh := planarGridMesh(8, slot, 0)
	so := SimplifyPlanarExact(slotMesh)
	if so.Planar == nil || so.Planar.Holes != 1 || TopologyOf(so.Position, so.Index).Boundary != 8 {
		t.Fatalf("narrow slot: %+v topo=%+v", so.Planar, TopologyOf(so.Position, so.Index))
	}
	// Disjoint shells: two separate plates offset.
	a := planarGridMesh(4, nil, 0)
	b := planarGridMesh(4, nil, 0)
	for i := range b.Position {
		if i%3 == 0 {
			b.Position[i] += 20
		}
	}
	combined := appendScanMesh(a, b)
	co := SimplifyPlanarExact(combined)
	if co.Triangles != 4 || TopologyOf(co.Position, co.Index).Components != 2 {
		t.Fatalf("disjoint shells: tris=%d topo=%+v stats=%+v", co.Triangles, TopologyOf(co.Position, co.Index), co.Planar)
	}
}

func appendScanMesh(a, b Mesh) Mesh {
	out := Mesh{}
	out.Position = append(append([]float64(nil), a.Position...), b.Position...)
	out.Index = append([]int(nil), a.Index...)
	off := len(a.Position) / 3
	for _, j := range b.Index {
		out.Index = append(out.Index, j+off)
	}
	out.Vertices = len(out.Position) / 3
	out.Triangles = len(out.Index) / 3
	return out
}

func (m Mesh) TopologyValid() bool {
	t := TopologyOf(m.Position, m.Index)
	return t.NonManifold == 0 && t.Degenerate == 0 && t.DuplicateFaces == 0
}

func TestPlanarExactSharedCurvedBorderAndCurvedIgnored(t *testing.T) {
	plate := planarGridMesh(4, nil, 0)
	// Attach a vertical wall along the plate's x=0 boundary using its edge vertices.
	P := toVecs(plate.Position)
	F := toFaces(plate.Index)
	edgeVerts := map[int]int{} // plate vertex id -> wall vertex at z=2 (top duplicate)
	for i, p := range P {
		if p[0] == 0 {
			top := len(P)
			P = append(P, Vec{p[0], p[1], 2})
			edgeVerts[i] = top
			_ = top
		}
	}
	// Map each y coordinate on x=0 from bottom plate vertex to top vertex.
	byY := map[float64][2]int{}
	for i, p := range P {
		if p[0] == 0 && p[2] == 0 {
			v := byY[p[1]]
			v[0] = i
			byY[p[1]] = v
		}
	}
	for i, p := range P {
		if p[0] == 0 && p[2] == 2 {
			v := byY[p[1]]
			v[1] = i
			byY[p[1]] = v
		}
	}
	for y := 0; y < 4; y++ {
		b0, t0 := byY[float64(y)][0], byY[float64(y)][1]
		b1, t1 := byY[float64(y+1)][0], byY[float64(y+1)][1]
		// Outward wall on x=0 (normal -x).
		F = append(F, [3]int{b0, t0, t1}, [3]int{b0, t1, b1})
	}
	mesh := Mesh{Position: flattenVecs(P), Index: flattenFaces(F), Vertices: len(P), Triangles: len(F)}
	out := SimplifyPlanarExact(mesh)
	if out.Planar == nil || out.Planar.ReplacedComponents < 1 {
		t.Fatalf("plate patch not replaced: %+v", out.Planar)
	}
	topo := TopologyOf(out.Position, out.Index)
	if topo.NonManifold != 0 || topo.Degenerate != 0 || topo.DuplicateFaces != 0 {
		t.Fatalf("shared-border topology corrupted: %+v", topo)
	}
	// Every x=0,z=0 boundary vertex shared with the wall must survive (locked chain).
	Q := toVecs(out.Position)
	shared := 0
	for _, p := range Q {
		if p[0] == 0 && p[2] == 0 {
			shared++
		}
	}
	if shared != 5 {
		t.Fatalf("shared boundary vertices dropped: %d != 5", shared)
	}
	// Area of plate part remains 16.
	area := 0.0
	for _, f := range toFaces(out.Index) {
		if Q[f[0]][2] == 0 && Q[f[1]][2] == 0 && Q[f[2]][2] == 0 {
			area += norm(cross(sub(Q[f[1]], Q[f[0]]), sub(Q[f[2]], Q[f[0]]))) / 2
		}
	}
	if math.Abs(area-16) > 1e-9 {
		t.Fatalf("locked-border plate area %g != 16", area)
	}
	// A curved/sculpted sheet with no exact coplanar neighbours must be untouched.
	n := 4
	curved := Mesh{}
	var cp []Vec
	id := make([][]int, n+1)
	for y := 0; y <= n; y++ {
		id[y] = make([]int, n+1)
		for x := 0; x <= n; x++ {
			id[y][x] = len(cp)
			cp = append(cp, Vec{float64(x), float64(y), float64(x*x) + .5*float64(y*y)})
		}
	}
	var ci []int
	for y := 0; y < n; y++ {
		for x := 0; x < n; x++ {
			a, b, c, d := id[y][x], id[y][x+1], id[y+1][x+1], id[y+1][x]
			ci = append(ci, a, b, c, a, c, d)
		}
	}
	curved = Mesh{Position: flattenVecs(cp), Index: ci, Vertices: len(cp), Triangles: len(ci) / 3}
	co := SimplifyPlanarExact(curved)
	if co.Planar == nil || co.Planar.ReplacedComponents != 0 || co.Triangles != curved.Triangles {
		t.Fatalf("curved mesh altered: %+v", co.Planar)
	}
}

func TestPlanarNearNoisyRotatedAndCurvedRejected(t *testing.T) {
	// Rotate/translate a grid and add bounded noise below/above band.
	m := planarGridMesh(6, nil, 0)
	P := toVecs(m.Position)
	F := toFaces(m.Index)
	// Rotation around z then x by irrational angles, then float64; add noise.
	angZ, angX := .37, .91
	cz, sz := math.Cos(angZ), math.Sin(angZ)
	cx, sx := math.Cos(angX), math.Sin(angX)
	for i := range P {
		p := P[i]
		x := p[0]*cz - p[1]*sz
		y := p[0]*sz + p[1]*cz
		z := p[2]
		y, z = y*cx-z*sx, y*sx+z*cx
		noise := math.Sin(float64(i)*1.7) * .002
		P[i] = Vec{x + 10, y - 3, z + 7 + noise}
	}
	rot := Mesh{Position: flattenVecs(P), Index: flattenFaces(F), Vertices: len(P), Triangles: len(F)}
	exact := SimplifyPlanarExact(rot)
	if exact.Planar == nil || exact.Planar.ReplacedComponents != 0 {
		t.Fatalf("noisy rotated plane unexpectedly exact-coplanar: %+v", exact.Planar)
	}
	near := SimplifyPlanarNear(rot, .01)
	if near.Planar == nil || near.Planar.Mode != "near" || near.Planar.ReplacedComponents == 0 || near.Triangles >= rot.Triangles {
		t.Fatalf("near planar did not reduce noisy rotated plane: %+v tris=%d", near.Planar, near.Triangles)
	}
	if near.Planar.MaxChordError > .01+1e-12 || near.Planar.MaxPlaneError > .01+1e-12 {
		t.Fatalf("near errors exceed band: %+v", near.Planar)
	}
	if topo := TopologyOf(near.Position, near.Index); topo.Boundary == 0 || topo.NonManifold != 0 || topo.Degenerate != 0 || topo.DuplicateFaces != 0 {
		t.Fatalf("bad near planar topology: %+v", topo)
	}
	// Band too small must leave the noisy plane unchanged.
	tight := SimplifyPlanarNear(rot, 1e-5)
	if tight.Planar == nil || tight.Triangles != rot.Triangles {
		t.Fatalf("tight band altered noisy plane: %+v", tight.Planar)
	}
	// Curved/sculpted sheet must not be forced planar.
	n := 4
	cp := make([]Vec, 0)
	id := make([][]int, n+1)
	for y := 0; y <= n; y++ {
		id[y] = make([]int, n+1)
		for x := 0; x <= n; x++ {
			id[y][x] = len(cp)
			cp = append(cp, Vec{float64(x), float64(y), float64(x*x) + .5*float64(y*y)})
		}
	}
	var ci []int
	for y := 0; y < n; y++ {
		for x := 0; x < n; x++ {
			a, b, c, d := id[y][x], id[y][x+1], id[y+1][x+1], id[y+1][x]
			ci = append(ci, a, b, c, a, c, d)
		}
	}
	curved := Mesh{Position: flattenVecs(cp), Index: ci, Vertices: len(cp), Triangles: len(ci) / 3}
	co := SimplifyPlanarNear(curved, .01)
	if co.Planar == nil || co.Planar.ReplacedComponents != 0 || co.Triangles != curved.Triangles {
		t.Fatalf("near planar forced sculpted sheet: %+v", co.Planar)
	}
}

func TestPlanarExactIslandInsideHole(t *testing.T) {
	// 8x8 plate with a 4x4 hole ring and a 2x2 coplanar island inside the hole
	// (separated by a one-cell gap). Both components stay disjoint; the island
	// becomes its own reduced 2-triangle component.
	holeExceptIsland := func(x, y int) bool {
		inBig := x >= 2 && x < 6 && y >= 2 && y < 6
		inIsland := x >= 3 && x < 5 && y >= 3 && y < 5
		return inBig && !inIsland
	}
	out := SimplifyPlanarExact(planarGridMesh(8, holeExceptIsland, 0))
	if out.Planar == nil || out.Planar.Holes != 1 || !out.TopologyValid() {
		t.Fatalf("island panel: %+v topo=%+v", out.Planar, TopologyOf(out.Position, out.Index))
	}
	topo := TopologyOf(out.Position, out.Index)
	if topo.Components != 2 || topo.Boundary != 12 {
		t.Fatalf("island topology: %+v", topo)
	}
	// No crossings/contacts between the annular patch and its island.
	if len(seamPairs(makeTree(out.Position, out.Index), 4, 0)) != 0 {
		t.Fatal("island triangulation crosses/contacts")
	}
}

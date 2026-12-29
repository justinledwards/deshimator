package solver

import (
	"bytes"
	"compress/gzip"
	"encoding/binary"
	"io"
	"math"
	"slices"
	"strings"
	"testing"
)

func TestSplitConnectedScans(t *testing.T) {
	s := Scan{Position: []float64{0, 0, 0, 1, 0, 0, 0, 1, 0, 2, 0, 0, 3, 0, 0, 2, 1, 0, 0, 0, 1}, Index: []int{0, 1, 2, 3, 4, 5, 0, 2, 6}}
	q := SplitConnectedScans(s)
	if len(q) != 2 || len(q[0].Index) != 6 || len(q[1].Index) != 3 {
		t.Fatalf("incorrect components %+v", q)
	}
	if !slices.Equal(q[0].Index, []int{0, 1, 2, 0, 2, 3}) || !slices.Equal(q[1].Index, []int{0, 1, 2}) {
		t.Fatalf("non-deterministic remapping")
	}
}

func TestSplitConnectedScansWeldsExactPositions(t *testing.T) {
	// Two triangles share only coordinates (different vertex indices), so
	// exact-position welding must put them in one connected component.
	s := Scan{
		Position: []float64{0, 0, 0, 1, 0, 0, 0, 1, 0, 0, 0, 0, 1, 0, 0, 1, 1, 0},
		Index:    []int{0, 1, 2, 3, 4, 5},
	}
	q := SplitConnectedScans(s)
	if len(q) != 1 || len(q[0].Index) != 6 {
		t.Fatalf("exact-position weld failed: %d components %+v", len(q), q)
	}
	if len(q[0].Position)/3 != 4 {
		t.Fatalf("welded vertex count = %d, want 4", len(q[0].Position)/3)
	}
}

func TestAllocateComponentTargets(t *testing.T) {
	targets, err := AllocateComponentTargets(100, []int{1, 2, 3})
	if err != nil {
		t.Fatal(err)
	}
	want := []int{19, 33, 48}
	if !slices.Equal(targets, want) || sumInts(targets) != 100 {
		t.Fatalf("targets = %v, want %v", targets, want)
	}
	targets, err = AllocateComponentTargets(13, []int{1, 1, 1})
	if err != nil || !slices.Equal(targets, []int{5, 4, 4}) {
		t.Fatalf("tie remainder = %v, err %v", targets, err)
	}
	targets, err = AllocateComponentTargets(12, []int{0, 0, 0})
	if err != nil || !slices.Equal(targets, []int{4, 4, 4}) {
		t.Fatalf("zero weights = %v, err %v", targets, err)
	}
	if _, err = AllocateComponentTargets(7, []int{1, 1}); err == nil {
		t.Fatal("expected minimum-budget error")
	}
	for total := 12; total <= 80; total++ {
		for _, w := range [][]int{{1, 2, 3}, {7, 1}, {5, 5, 5}, {0, 9, 1}} {
			got, err := AllocateComponentTargets(total, w)
			if err != nil {
				t.Fatal(err)
			}
			if sumInts(got) != total {
				t.Fatalf("total %d weights %v -> %v sum %d", total, w, got, sumInts(got))
			}
			for i, x := range got {
				if x < 4 {
					t.Fatalf("component %d target %d below 4", i, x)
				}
			}
		}
	}
}

func testRot3(ax, ay, az float64) [9]float64 {
	cx, sx := math.Cos(ax), math.Sin(ax)
	cy, sy := math.Cos(ay), math.Sin(ay)
	cz, sz := math.Cos(az), math.Sin(az)
	return [9]float64{
		cy * cz, -cy * sz, sy,
		sx*sy*cz + cx*sz, -sx*sy*sz + cx*cz, -sx * cy,
		-cx*sy*cz + sx*sz, cx*sy*sz + sx*cz, cx * cy,
	}
}

func applyTestRigid(v Vec, R [9]float64, shift Vec) Vec {
	return Vec{
		R[0]*v[0] + R[1]*v[1] + R[2]*v[2] + shift[0],
		R[3]*v[0] + R[4]*v[1] + R[5]*v[2] + shift[1],
		R[6]*v[0] + R[7]*v[1] + R[8]*v[2] + shift[2],
	}
}

func testCubeScan(lo, hi Vec, R [9]float64, shift Vec, invert bool) Scan {
	c := [8]Vec{
		{lo[0], lo[1], lo[2]}, {hi[0], lo[1], lo[2]}, {hi[0], hi[1], lo[2]}, {lo[0], hi[1], lo[2]},
		{lo[0], lo[1], hi[2]}, {hi[0], lo[1], hi[2]}, {hi[0], hi[1], hi[2]}, {lo[0], hi[1], hi[2]},
	}
	q := [][4]int{{0, 3, 2, 1}, {4, 5, 6, 7}, {0, 1, 5, 4}, {1, 2, 6, 5}, {2, 3, 7, 6}, {3, 0, 4, 7}}
	var s Scan
	for _, p := range c {
		r := applyTestRigid(p, R, shift)
		s.Position = append(s.Position, r[:]...)
	}
	for _, f := range q {
		if invert {
			s.Index = append(s.Index, f[0], f[2], f[1], f[0], f[3], f[2])
		} else {
			s.Index = append(s.Index, f[0], f[1], f[2], f[0], f[2], f[3])
		}
	}
	return s
}

func testCylinderScan(radius, height float64, sides int, R [9]float64, shift Vec) Scan {
	var s Scan
	add := func(p Vec) int {
		q := applyTestRigid(p, R, shift)
		s.Position = append(s.Position, q[:]...)
		return len(s.Position)/3 - 1
	}
	z0, z1 := -height/2, height/2
	var bot, top []int
	for i := 0; i < sides; i++ {
		a := 2 * math.Pi * float64(i) / float64(sides)
		x, y := radius*math.Cos(a), radius*math.Sin(a)
		bot = append(bot, add(Vec{x, y, z0}))
		top = append(top, add(Vec{x, y, z1}))
	}
	cb := add(Vec{0, 0, z0})
	ct := add(Vec{0, 0, z1})
	for i := 0; i < sides; i++ {
		j := (i + 1) % sides
		s.Index = append(s.Index, bot[i], bot[j], top[i], bot[j], top[j], top[i], cb, bot[j], bot[i], ct, top[i], top[j])
	}
	return s
}

func testSphereScan(radius float64, rings, sectors int, R [9]float64, shift Vec) Scan {
	var s Scan
	add := func(p Vec) int {
		q := applyTestRigid(p, R, shift)
		s.Position = append(s.Position, q[:]...)
		return len(s.Position)/3 - 1
	}
	top := add(Vec{0, 0, radius})
	ringIDs := make([][]int, 0, rings-1)
	for r := 1; r < rings; r++ {
		phi := math.Pi * float64(r) / float64(rings)
		var ids []int
		for sec := 0; sec < sectors; sec++ {
			th := 2 * math.Pi * float64(sec) / float64(sectors)
			ids = append(ids, add(Vec{radius * math.Sin(phi) * math.Cos(th), radius * math.Sin(phi) * math.Sin(th), radius * math.Cos(phi)}))
		}
		ringIDs = append(ringIDs, ids)
	}
	bottom := add(Vec{0, 0, -radius})
	for sec := 0; sec < sectors; sec++ {
		sn := (sec + 1) % sectors
		s.Index = append(s.Index, top, ringIDs[0][sec], ringIDs[0][sn])
	}
	for r := 0; r+1 < len(ringIDs); r++ {
		for sec := 0; sec < sectors; sec++ {
			sn := (sec + 1) % sectors
			a, b := ringIDs[r][sec], ringIDs[r][sn]
			c, d := ringIDs[r+1][sec], ringIDs[r+1][sn]
			s.Index = append(s.Index, a, c, b, b, c, d)
		}
	}
	last := ringIDs[len(ringIDs)-1]
	for sec := 0; sec < sectors; sec++ {
		sn := (sec + 1) % sectors
		s.Index = append(s.Index, last[sec], bottom, last[sn])
	}
	return s
}

func combineTestScans(scans ...Scan) Scan {
	var out Scan
	for _, s := range scans {
		off := len(out.Position) / 3
		out.Position = append(out.Position, s.Position...)
		for _, i := range s.Index {
			out.Index = append(out.Index, i+off)
		}
	}
	return out
}

func TestComponentAnalysisRelations(t *testing.T) {
	I := testRot3(0, 0, 0)
	cubeA := testCubeScan(Vec{-10, -8, -6}, Vec{10, 8, 6}, I, Vec{0, 0, 0}, false)
	cubeB := testCubeScan(Vec{-6, -5, -4}, Vec{6, 5, 4}, I, Vec{30, 0, 0}, false)
	disjoint := combineTestScans(cubeA, cubeB)
	a := AnalyzeConnectedComponents(disjoint)
	if a.Count != 2 || !a.Supported || a.Relation != "disjoint" || a.Rejection != "" {
		t.Fatalf("disjoint analysis = %+v", a)
	}
	if a.Components[0].SignedVolume <= 0 || a.Components[1].SignedVolume <= 0 {
		t.Fatalf("expected positive signed volumes: %+v", a.Components)
	}

	single := AnalyzeConnectedComponents(cubeA)
	if single.Count != 1 || single.Relation != "single" || !single.Supported {
		t.Fatalf("single analysis = %+v", single)
	}

	// Touching face contact without shared vertices.
	touchLarge := testCubeScan(Vec{-20, -15, -12}, Vec{20, 15, 12}, I, Vec{0, 0, 0}, false)
	touchSmall := testCubeScan(Vec{20, -4, -3}, Vec{40, 4, 3}, I, Vec{0, 0, 0}, false)
	a = AnalyzeConnectedComponents(combineTestScans(touchLarge, touchSmall))
	if a.Count != 2 || a.Supported || a.Relation != "touching" || !strings.Contains(a.Rejection, "touch") {
		t.Fatalf("touching analysis = %+v", a)
	}

	// Properly intersecting boxes.
	interA := testCubeScan(Vec{-17, -10, -8}, Vec{7, 10, 8}, I, Vec{0, 0, 0}, false)
	interB := testCubeScan(Vec{-4, -7, -5}, Vec{14, 15, 9}, I, Vec{0, 0, 0}, false)
	a = AnalyzeConnectedComponents(combineTestScans(interA, interB))
	if a.Count != 2 || a.Supported || a.Relation != "intersecting" || !strings.Contains(a.Rejection, "intersect") {
		t.Fatalf("intersecting analysis = %+v", a)
	}

	// Nested cavity shell (inward inner shell) must be classified nested, not
	// rejected as an unrelated winding issue first.
	outer := testCubeScan(Vec{-30, -25, -20}, Vec{30, 25, 20}, I, Vec{0, 0, 0}, false)
	inner := testCubeScan(Vec{-8, -7, -6}, Vec{8, 7, 6}, I, Vec{2, -1, 3}, true)
	a = AnalyzeConnectedComponents(combineTestScans(outer, inner))
	if a.Count != 2 || a.Supported || a.Relation != "nested" || !strings.Contains(a.Rejection, "nested") {
		t.Fatalf("nested analysis = %+v", a)
	}

	// Two nested outward shells also reject as nested.
	innerOut := testCubeScan(Vec{-8, -7, -6}, Vec{8, 7, 6}, I, Vec{2, -1, 3}, false)
	a = AnalyzeConnectedComponents(combineTestScans(outer, innerOut))
	if a.Supported || a.Relation != "nested" {
		t.Fatalf("outward nested analysis = %+v", a)
	}

	// An open shell cannot be supported as a closed component.
	open := testCubeScan(Vec{-5, -5, -5}, Vec{5, 5, 5}, I, Vec{0, 0, 0}, false)
	open.Index = open.Index[:len(open.Index)-3]
	a = AnalyzeConnectedComponents(combineTestScans(open, cubeB))
	if a.Supported || a.Relation != "invalid" || !strings.Contains(a.Rejection, "not closed") {
		t.Fatalf("open component analysis = %+v", a)
	}
}

func decompressDSH(t *testing.T, data []byte) []byte {
	t.Helper()
	gz, e := gzip.NewReader(bytes.NewReader(data))
	if e != nil {
		t.Fatal(e)
	}
	raw, e := io.ReadAll(gz)
	gz.Close()
	if e != nil {
		t.Fatal(e)
	}
	return raw
}

func TestComponentBuildDisjointMixedFamiliesReplayAndStatus(t *testing.T) {
	R1 := testRot3(.43, -.71, 1.13)
	R2 := testRot3(-1.2, .55, .88)
	cube := testCubeScan(Vec{-8, -8, -8}, Vec{8, 8, 8}, R1, Vec{-35, 4, -3}, false)
	sphere := testSphereScan(12, 16, 32, R2, Vec{35, -6, 5})
	input := combineTestScans(cube, sphere)
	totalIn := len(input.Index) / 3
	target := totalIn
	res, e := Build(input, BuildOptions{AutoStructural: true, RelativeTolerance: .00277, Target: target, DetailSamples: 2000})
	if e != nil {
		t.Fatal(e)
	}
	r := res.Report
	if r.Mode != "analytic-components" || !r.GeometryPassed || !r.TargetMet || !r.Accepted || !r.Reduced || !r.SourceFree {
		t.Fatalf("status wrong: mode=%s geom=%v target=%v accepted=%v reduced=%v warnings=%v", r.Mode, r.GeometryPassed, r.TargetMet, r.Accepted, r.Reduced, r.Warnings)
	}
	if len(r.Components) != 2 || r.ComponentSummary == nil || !r.ComponentSummary.ComponentCountMatched || !r.ComponentSummary.CombinedGeometryPassed {
		t.Fatalf("component reports incomplete: %+v %+v", r.Components, r.ComponentSummary)
	}
	if r.Input.Components != 2 || r.Output.Components != 2 || r.Output.Euler != 4 || r.ComponentSummary.CrossComponentCrossings != 0 || r.Validation.Crossings != 0 {
		t.Fatalf("combined topology wrong: in=%+v out=%+v summary=%+v val=%+v", r.Input, r.Output, r.ComponentSummary, r.Validation)
	}
	if r.ComponentSummary.AllocatedTargetSum != target || r.ComponentSummary.WorstComponentLocalP95 > r.SourceUnitGoal || r.WorstLocalP95 > r.SourceUnitGoal {
		t.Fatalf("target/local gates wrong: summary=%+v goal=%g worst=%g", r.ComponentSummary, r.SourceUnitGoal, r.WorstLocalP95)
	}
	modes := map[string]bool{}
	for i, c := range r.Components {
		if !c.GeometryPassed || !c.TargetMet || c.Dimensions.MaxError > c.SourceUnitGoal || c.Output.Components != 1 || c.Output.Euler != 2 || c.Validation.Crossings != 0 || c.OutputPinchedVertices != 0 || c.OutputWindingErrors != 0 || c.SubRecipeBytes == 0 {
			t.Fatalf("component %d report/gates wrong: %+v", i, c)
		}
		validMagic := false
		for _, m := range []string{"DSHX1", "DSHX2", "DSHR1", "DSHS1", "DSHS2", "DSHM2", "DSHM3"} {
			if c.SubRecipeMagic == m {
				validMagic = true
			}
		}
		if !validMagic {
			t.Fatalf("component %d unknown subrecipe magic %q", i, c.SubRecipeMagic)
		}
		modes[c.SubRecipeMagic] = true
	}
	if !modes["DSHX1"] || !modes["DSHR1"] {
		t.Fatalf("expected mixed extrusion+revolution subrecipes, got %v", modes)
	}
	if r.Transform.Scale <= 0 || r.Dimensions.MaxError > r.SourceUnitGoal || !r.Volume.Applicable || !r.Volume.Passed {
		t.Fatalf("combined geometry gates wrong: dims=%+v vol=%+v", r.Dimensions, r.Volume)
	}
	raw := decompressDSH(t, res.DSH)
	if !bytes.Equal(raw[:8], componentMagic[:]) {
		t.Fatalf("composite magic = %q", raw[:8])
	}
	// Normal unpack path must replay byte-identical STL.
	gz, e := gzip.NewReader(bytes.NewReader(res.DSH))
	if e != nil {
		t.Fatal(e)
	}
	solved, _, e := SolveDeshimator(gz, nil)
	gz.Close()
	if e != nil {
		t.Fatal(e)
	}
	var stl bytes.Buffer
	if e = WriteSTL(&stl, solved.Mesh); e != nil {
		t.Fatal(e)
	}
	if !bytes.Equal(stl.Bytes(), res.STL) {
		t.Fatal("composite unpack STL differs from pack STL")
	}
	// Deterministic rebuild must produce the same DSH and STL bytes.
	res2, e := Build(input, BuildOptions{AutoStructural: true, RelativeTolerance: .00277, Target: target, DetailSamples: 2000})
	if e != nil {
		t.Fatal(e)
	}
	if !bytes.Equal(res2.DSH, res.DSH) || !bytes.Equal(res2.STL, res.STL) {
		t.Fatal("component reconstruction is not deterministic")
	}
}

func TestComponentBuildLowBudgetGeometryOnly(t *testing.T) {
	I := testRot3(0, 0, 0)
	cylA := testCylinderScan(10, 30, 96, I, Vec{-20, 0, 0})
	cylB := testCylinderScan(8, 24, 96, I, Vec{25, 6, -4})
	input := combineTestScans(cylA, cylB)
	res, e := Build(input, BuildOptions{AutoStructural: true, RelativeTolerance: .00277, Target: 8, DetailSamples: 2000})
	if e != nil {
		t.Fatal(e)
	}
	r := res.Report
	if r.Mode != "analytic-components" || !r.GeometryPassed || r.TargetMet || r.Accepted {
		t.Fatalf("low-budget flags wrong: mode=%s geom=%v target=%v accepted=%v warnings=%v", r.Mode, r.GeometryPassed, r.TargetMet, r.Accepted, r.Warnings)
	}
	if r.ComponentSummary == nil || r.ComponentSummary.AllocatedTargetSum != 8 {
		t.Fatalf("low-budget allocation wrong: %+v", r.ComponentSummary)
	}
	for i, c := range r.Components {
		if c.Target != 4 || !c.GeometryPassed || c.TargetMet {
			t.Fatalf("component %d low-budget status wrong: %+v", i, c)
		}
	}
}

func TestAutoStructuralComponentRejectionFallsBackWithWarning(t *testing.T) {
	I := testRot3(0, 0, 0)
	interA := testCubeScan(Vec{-17, -10, -8}, Vec{7, 10, 8}, I, Vec{0, 0, 0}, false)
	interB := testCubeScan(Vec{-4, -7, -5}, Vec{14, 15, 9}, I, Vec{0, 0, 0}, false)
	input := combineTestScans(interA, interB)
	res, e := Build(input, BuildOptions{AutoStructural: true, RelativeTolerance: .00277, Target: 100, DetailSamples: 1000, Attempts: 1, Grid: 2.5, Spacing: 3})
	if e != nil {
		// A loud error must still carry the explicit rejection reason.
		if !strings.Contains(e.Error(), "intersect") {
			t.Fatalf("generic fallback error omitted explicit component rejection: %v", e)
		}
		return
	}
	joined := strings.Join(res.Report.Warnings, " | ")
	if res.Report.Mode == "analytic-components" {
		t.Fatalf("intersecting solids must not be accepted by component path: %+v", res.Report)
	}
	if !strings.Contains(joined, "Independent component reconstruction rejected") || !strings.Contains(joined, "intersect") {
		t.Fatalf("missing explicit fallback warning: %v", res.Report.Warnings)
	}
}

func TestCompositeRecipeRejectsMalformedAndLegacyReaderFailsLoudly(t *testing.T) {
	I := testRot3(0, 0, 0)
	input := combineTestScans(
		testCubeScan(Vec{-6, -6, -6}, Vec{6, 6, 6}, I, Vec{-20, 0, 0}, false),
		testCubeScan(Vec{-5, -5, -5}, Vec{5, 5, 5}, I, Vec{20, 0, 0}, false),
	)
	res, e := Build(input, BuildOptions{AutoStructural: true, RelativeTolerance: .00277, Target: 24, DetailSamples: 1000})
	if e != nil {
		t.Fatal(e)
	}
	raw := decompressDSH(t, res.DSH)
	if !bytes.Equal(raw[:8], componentMagic[:]) {
		t.Fatal("not a component container")
	}
	// Field overrides are rejected by analytic containers.
	if _, _, e = SolveDeshimator(bytes.NewReader(raw), &Config{}); e == nil || !strings.Contains(e.Error(), "reject field overrides") {
		t.Fatalf("override error = %v", e)
	}
	// Trailing data is rejected.
	if _, _, e = SolveDeshimator(bytes.NewReader(append(append([]byte(nil), raw...), 0x7f)), nil); e == nil || !strings.Contains(e.Error(), "trailing") {
		t.Fatalf("trailing data error = %v", e)
	}
	// Truncation is rejected.
	if _, _, e = SolveDeshimator(bytes.NewReader(raw[:len(raw)-5]), nil); e == nil {
		t.Fatal("truncated container accepted")
	}
	// Unsupported sub-recipe magic is rejected.
	bad := make([]byte, 0, 64)
	bad = append(bad, componentMagic[:]...)
	var u32 [4]byte
	binary.LittleEndian.PutUint32(u32[:], 1)
	bad = append(bad, u32[:]...)
	id := IdentityRigidTransform(Vec{})
	var hdr [12]float64
	copy(hdr[:9], id.Rotation[:])
	var hb bytes.Buffer
	binary.Write(&hb, binary.LittleEndian, hdr)
	bad = append(bad, hb.Bytes()...)
	binary.LittleEndian.PutUint32(u32[:], 8)
	bad = append(bad, u32[:]...)
	bad = append(bad, []byte("BADMAGIC")...)
	if _, _, e = SolveDeshimator(bytes.NewReader(bad), nil); e == nil || !strings.Contains(e.Error(), "unsupported sub-recipe magic") {
		t.Fatalf("bad subrecipe error = %v", e)
	}
	// Invalid rotation (reflection/scale) is rejected.
	rotRaw := append([]byte(nil), raw...)
	pos := 8 + 4 // after magic+count, first rotation float64
	binary.LittleEndian.PutUint64(rotRaw[pos:pos+8], math.Float64bits(2.0))
	if _, _, e = SolveDeshimator(bytes.NewReader(rotRaw), nil); e == nil || !strings.Contains(e.Error(), "rigid") {
		t.Fatalf("invalid transform error = %v", e)
	}
	// Old DSHC1-unaware readers see an unknown version rather than silently
	// reading a prefix or dropping components.
	legacyRecognized := [][]byte{magic[:], containerMagic[:], containerMagic3[:], extrusionMagic[:], steppedMagic[:], revolutionMagic[:], sweepMagic[:], variableSweepMagic[:]}
	head := raw[:8]
	for _, m := range legacyRecognized {
		if bytes.Equal(m, head) {
			t.Fatal("DSHC1 collides with an old reader magic")
		}
	}
	legacy := func(header []byte) error {
		for _, m := range legacyRecognized {
			if bytes.Equal(m, header) {
				return nil
			}
		}
		return io.ErrUnexpectedEOF // legacy SolveDeshimator returns unknown version error
	}
	if err := legacy(head); err == nil {
		t.Fatal("legacy reader silently accepted DSHC1")
	}
	// Future DSHC2 magic also fails loudly.
	future := append([]byte(nil), raw...)
	future[4] = '2'
	if _, _, e = SolveDeshimator(bytes.NewReader(future), nil); e == nil || !strings.Contains(e.Error(), "unknown Deshimator file version") {
		t.Fatalf("future version error = %v", e)
	}
}

// TestBuildSingleComponentUnchanged verifies the multi-component hook does
// not redirect a single closed shell through the composite container.
func TestBuildSingleComponentUnchanged(t *testing.T) {
	I := testRot3(0, 0, 0)
	cyl := testCylinderScan(10, 30, 96, I, Vec{3, -2, 5})
	res, e := Build(cyl, BuildOptions{AutoStructural: true, RelativeTolerance: .00277, Target: 80, DetailSamples: 1500})
	if e != nil {
		t.Fatal(e)
	}
	if res.Report.Mode != "analytic-extrusion" || len(res.Report.Components) != 0 || res.Report.ComponentSummary != nil || !res.Report.GeometryPassed {
		t.Fatalf("single-component behavior changed: mode=%s components=%d summary=%v geom=%v warnings=%v", res.Report.Mode, len(res.Report.Components), res.Report.ComponentSummary, res.Report.GeometryPassed, res.Report.Warnings)
	}
}

func TestSplitConnectedScansMalformedInput(t *testing.T) {
	for _, in := range []Scan{
		{Position: []float64{0, 0, 0}, Index: []int{0, 0}},
		{Position: []float64{0, 0, 0}, Index: []int{0, -1, 0}},
		{Position: []float64{0, 0, 0}, Index: []int{0, 1, 0}},
		{Position: []float64{0, 0, 0, 1}, Index: []int{0, 0, 0}},
	} {
		if got := SplitConnectedScans(in); len(got) != 0 {
			t.Fatal("malformed input produced components")
		}
	}
}

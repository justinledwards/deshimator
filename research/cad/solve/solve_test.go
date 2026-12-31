package solve

import (
	"fmt"
	"math"
	"os"
	"sort"
	"strconv"
	"testing"

	"deshimator/research/holdouts/source-detail-bench/qa/audit"
	mf "meshfeatures"
)

// Exercise the proposer separately so failures can be localized before
// launching a native rebuild. Tests never supply target geometry to a fit.
func TestParentEvidence(t *testing.T) {
	src := os.Getenv("CADIR_CASE")
	if src == "" {
		t.Skip("set CADIR_CASE to inspect measurement evidence")
	}
	m, err := audit.Load(src)
	if err != nil {
		t.Fatal(err)
	}
	s := components(m)[0]
	p := part{m: s, id: "part-0000", area: s.Topology().SurfaceArea, scale: s.ExtentDiameter()}
	p.report, err = mf.Analyze(s.Pos, s.Idx, mf.Options{})
	if err != nil {
		t.Fatal(err)
	}
	r := p.operations()
	t.Log(r.Summary)
	surfaces := map[string]int{}
	for _, q := range p.report.Regions {
		surfaces[q.Surface]++
	}
	t.Log("regions", surfaces)
	var outer []int
	for i, c := range r.Cuts {
		if c.Role == "outer" && c.Accepted {
			outer = append(outer, i)
		}
	}
	// Most informative local supports first. This is a diagnostic ordering
	// only; discovery never depends on it.
	for i := 1; i < len(outer); i++ {
		for j := i; j > 0 && r.Cuts[outer[j]].Area > r.Cuts[outer[j-1]].Area; j-- {
			outer[j], outer[j-1] = outer[j-1], outer[j]
		}
	}
	if len(outer) > 8 {
		outer = outer[:8]
	}
	for _, i := range outer {
		c := r.Cuts[i]
		t.Logf("outer plane %d area %.6g corners %d walls %d kind %s", c.Plane, c.Area, len(c.Corners), len(c.Walls), c.Kind)
	}
	for _, c := range r.Cuts {
		if c.Role == "aperture" && c.Accepted && c.StopPlane != nil {
			t.Logf("aperture plane %d area %.6g kind %s depth %.6g corners %d stop corners %d", c.Plane, c.Area, c.Kind, c.Depth, len(c.Corners), len(c.StopCorners))
		}
	}
	for _, c := range r.Cuts {
		if c.Kind == "blind_cut_to_plane" {
			for _, j := range p.report.Regions[c.Plane].Neighbors {
				x := p.report.Regions[j]
				t.Logf("adjacent %d %s %.6g", x.ID, x.Surface, x.Area)
			}
		}
		if c.Kind == "blind_cut_to_plane" || c.Area > .005*p.scale*p.scale && c.Role == "outer" {
			t.Logf("plane %d area %.6g aperture %s adjacent %v corners %d forward/reverse %.5g %.5g accepted %v", c.Plane, c.Area, c.Kind, c.Walls, len(c.Corners), c.ProfileP95, c.ReverseP95, c.Accepted)
		}
	}
	for _, c := range r.Raised {
		t.Logf("raised support %d %d %v %s", c.TopPlane, c.BasePlane, c.Valid, c.Reason)
	}
	for _, e := range r.Enclosures {
		if !e.Valid {
			continue
		}
		h, err := p.parents(r, e)
		if err != nil {
			t.Fatal(err)
		}
		for _, bend := range h.Deck {
			if math.Abs(norm(sub(bend.Center, bend.From))-bend.Radius) > p.scale*.0001 {
				t.Error("incorrect tangent extension")
			}
		}
		if len(h.Inside) != 2 {
			t.Error("unpaired walls")
		}
	}
}

func TestExportQuality(t *testing.T) {
	path := os.Getenv("CADIR_WRITTEN")
	if path == "" {
		t.Skip("set CADIR_WRITTEN to inspect an exported artifact")
	}
	m, e := audit.Load(path)
	if e != nil {
		t.Fatal(e)
	}
	if !m.Check(path).SelfValid {
		t.Error("invalid written artifact")
	}
	for i, area := range m.Areas {
		if 2*area < 1e-7*m.Scale*m.Scale {
			a, b, c := m.Triangle(i)
			t.Errorf("face %d cross %g vertices %v %v %v", i, 2*area, a, b, c)
		}
	}
}

func TestFlattenAxisPoles(t *testing.T) {
	radius := 3.
	shallow := []V{{0, 0, 0}, {.1, 0, -.0005}, {radius, 0, -1}, {radius, 0, 1}, {.1, 0, .0005}, {0, 0, 0}}
	flattenAxisPoles(shallow, radius)
	if shallow[0][2] != shallow[1][2] || shallow[len(shallow)-1][2] != shallow[len(shallow)-2][2] {
		t.Fatal("shallow pole inside chord budget was not flattened")
	}
	// The same absolute rise is steep relative to a tiny first ring and must
	// not be erased there.
	steep := []V{{0, 0, 0}, {.01, 0, -.0006}, {radius, 0, -1}, {radius, 0, 1}, {.01, 0, .0006}, {0, 0, 0}}
	flattenAxisPoles(steep, radius)
	if steep[0][2] == steep[1][2] || steep[len(steep)-1][2] == steep[len(steep)-2][2] {
		t.Fatal("steep first ring was flattened")
	}
}

func TestLocalCompositionEvidence(t *testing.T) {
	src := os.Getenv("CADIR_CASE")
	if src == "" {
		t.Skip("set CADIR_CASE to inspect support-slab directions")
	}
	m, err := audit.Load(src)
	if err != nil {
		t.Fatal(err)
	}
	s := components(m)[0]
	p := part{m: s, id: "part-0000", area: s.Topology().SurfaceArea, scale: s.ExtentDiameter()}
	p.report, err = mf.Analyze(s.Pos, s.Idx, mf.Options{})
	if err != nil {
		t.Fatal(err)
	}
	ulp := 0.
	for _, x := range p.m.Pos {
		v := float32(math.Abs(x))
		ulp = max(ulp, float64(math.Nextafter32(v, 0)-v)*-1)
	}
	eps := max(p.scale*1e-4, 64*ulp)
	flat := max(p.scale*2e-8, 2*ulp)
	for i, ax := range p.localAxes() {
		t.Logf("axis %d %v support %.6g levels %v", i, ax.direction, ax.supportArea, ax.levels)
		if i >= 3 {
			continue
		}
		for j := 0; j+1 < len(ax.levels); j++ {
			a, b := ax.levels[j], ax.levels[j+1]
			if b-a < eps*2 {
				t.Logf("  interval %d %.6g..%.6g too close", j, a, b)
				break
			}
			if _, err := p.buildSlab(ax.direction, a, b, eps, flat); err != nil {
				t.Logf("  interval %d %.6g..%.6g failed: %v", j, a, b, err)
				break
			}
			t.Logf("  interval %d %.6g..%.6g ok", j, a, b)
		}
	}
}

func TestSectionSeam(t *testing.T) {
	const n = 256
	const radius, half = 3., 1.
	var pos []float64
	for ring := 0; ring < 3; ring++ {
		z := float64(ring-1) * half
		for i := 0; i < n; i++ {
			a := 2 * math.Pi * float64(i) / n
			pos = append(pos, radius*math.Cos(a), radius*math.Sin(a), z)
		}
	}
	bottom := len(pos) / 3
	pos = append(pos, 0, 0, -half)
	top := len(pos) / 3
	pos = append(pos, 0, 0, half)
	var faces []int
	for band := 0; band < 2; band++ {
		lo, hi := band*n, (band+1)*n
		for i := 0; i < n; i++ {
			j := (i + 1) % n
			faces = append(faces, lo+i, lo+j, hi+j, lo+i, hi+j, hi+i)
		}
	}
	for i := 0; i < n; i++ {
		j := (i + 1) % n
		faces = append(faces, bottom, j, i, top, 2*n+i, 2*n+j)
	}
	p := part{m: audit.Indexed(pos, faces), scale: 10}
	eps, flat := 1e-3, 2e-7
	out, err := p.sectionLoops(V{0, 0, 1}, 0, eps, flat)
	if err != nil {
		t.Fatal(err)
	}
	if len(out.outer) < 3 || len(out.holes) != 0 {
		detail := ""
		u, v := basis(V{0, 0, 1})
		for _, h := range out.holes {
			detail += fmt.Sprintf(" hole[%d area %.6g]", len(h.points), math.Abs(loopArea(h.points, u, v)))
		}
		t.Fatalf("seam section outer %d holes %d%s", len(out.outer), len(out.holes), detail)
	}
	u, v := basis(V{0, 0, 1})
	area := math.Abs(loopArea(out.outer, u, v))
	if math.Abs(area-math.Pi*radius*radius) > .01 {
		t.Fatalf("seam section area %.6f, want %.6f", area, math.Pi*radius*radius)
	}
	// A dense smooth loop with duplicate consecutive samples must preserve
	// its area; removing corners before deduplicating would erase it.
	var duplicated []V
	for i := 0; i < n; i++ {
		a := 2 * math.Pi * float64(i) / n
		q := V{radius * math.Cos(a), radius * math.Sin(a), 0}
		duplicated = append(duplicated, q, q)
	}
	clean := cleanLoop(duplicated, flat)
	if len(clean) < 3 || math.Abs(math.Abs(loopArea(clean, u, v))-math.Pi*radius*radius) > .01 {
		t.Fatalf("clean loop lost the smooth outline: points %d", len(clean))
	}
}

func TestSectionIslandEvidence(t *testing.T) {
	src := os.Getenv("CADIR_CASE")
	if src == "" {
		t.Skip("set CADIR_CASE to inspect material-island topology")
	}
	m, err := audit.Load(src)
	if err != nil {
		t.Fatal(err)
	}
	s := components(m)[0]
	p := part{m: s, id: "part-0000", area: s.Topology().SurfaceArea, scale: s.ExtentDiameter()}
	p.report, err = mf.Analyze(s.Pos, s.Idx, mf.Options{})
	if err != nil {
		t.Fatal(err)
	}
	axes := p.localAxes()
	if len(axes) == 0 {
		t.Skip("no support axis")
	}
	ax := axes[0]
	minArea := p.area * .0004
	var supports []float64
	for _, r := range p.report.Regions {
		if r.Model == nil || r.Surface != "plane" || r.Area < minArea {
			continue
		}
		n := unit(V(r.Model.Axis))
		if math.Abs(dot(n, ax.direction)) < .9995 {
			continue
		}
		supports = append(supports, dot(V(r.Model.Origin), ax.direction))
	}
	sort.Float64s(supports)
	var grouped []float64
	for _, x := range supports {
		if len(grouped) == 0 || x-grouped[len(grouped)-1] > p.scale*2e-6 {
			grouped = append(grouped, x)
		}
	}
	t.Logf("support planes %d grouped %d levels %v", len(supports), len(grouped), grouped)
	lo, hi := math.Inf(1), math.Inf(-1)
	for i := range len(p.m.Pos) / 3 {
		z := dot(point(p.m, i), ax.direction)
		lo, hi = min(lo, z), max(hi, z)
	}
	ulp := 0.
	for _, x := range p.m.Pos {
		v := float32(math.Abs(x))
		ulp = max(ulp, float64(math.Nextafter32(v, 0)-v)*-1)
	}
	eps := max(p.scale*1e-4, 64*ulp)
	flat := max(p.scale*2e-8, 2*ulp)
	for k := 1; k < 17; k++ {
		h := lo + (hi-lo)*float64(k)/17
		islands, err := p.sectionIslands(ax.direction, h, eps, flat)
		if err != nil {
			t.Logf("station %.6g err %v", h, err)
			continue
		}
		var sizes []string
		for _, q := range islands {
			u, v := basis(ax.direction)
			area := math.Abs(loopArea(q.outer, u, v))
			cx, cy := loopCentroid(q.outer, u, v)
			sizes = append(sizes, fmt.Sprintf("%d/%d/%.3g/%.2f,%.2f", len(q.outer), len(q.holes), area, cx, cy))
		}
		t.Logf("station %.6g islands %d outer/holes %v", h, len(islands), sizes)
	}
}

func TestAxisTopologyEvidence(t *testing.T) {
	src := os.Getenv("CADIR_CASE")
	if src == "" {
		t.Skip("set CADIR_CASE to inspect axis topology transitions")
	}
	m, err := audit.Load(src)
	if err != nil {
		t.Fatal(err)
	}
	s := components(m)[0]
	p := part{m: s, id: "part-0000", area: s.Topology().SurfaceArea, scale: s.ExtentDiameter()}
	p.report, err = mf.Analyze(s.Pos, s.Idx, mf.Options{})
	if err != nil {
		t.Fatal(err)
	}
	axes := p.localAxes()
	if len(axes) == 0 {
		t.Skip("no support axis")
	}
	ax := axes[0]
	ulp := 0.
	for _, x := range p.m.Pos {
		v := float32(math.Abs(x))
		ulp = max(ulp, float64(math.Nextafter32(v, 0)-v)*-1)
	}
	eps := max(p.scale*1e-4, 64*ulp)
	flat := max(p.scale*2e-8, 2*ulp)
	last := ""
	multi, failures := 0, 0
	for i := 0; i+1 < len(ax.levels); i++ {
		a, b := ax.levels[i], ax.levels[i+1]
		if b-a < eps*2 {
			continue
		}
		h := (a + b) / 2
		islands, err := p.sectionIslands(ax.direction, h, eps, flat)
		if err != nil {
			failures++
			t.Logf("interval %d %.6g..%.6g err %v", i, a, b, err)
			continue
		}
		if len(islands) > 1 {
			multi++
		}
		var holes []int
		for _, q := range islands {
			holes = append(holes, len(q.holes))
		}
		sig := fmt.Sprintf("islands=%d holes=%v", len(islands), holes)
		if sig != last {
			t.Logf("transition interval %d %.6g..%.6g mid %.6g %s", i, a, b, h, sig)
			last = sig
		}
	}
	t.Logf("multi-island intervals %d, section failures %d", multi, failures)
}

func TestCompositionIntervalEvidence(t *testing.T) {
	src := os.Getenv("CADIR_CASE")
	if src == "" {
		t.Skip("set CADIR_CASE to inspect one support interval")
	}
	m, err := audit.Load(src)
	if err != nil {
		t.Fatal(err)
	}
	s := components(m)[0]
	p := part{m: s, id: "part-0000", area: s.Topology().SurfaceArea, scale: s.ExtentDiameter()}
	p.report, err = mf.Analyze(s.Pos, s.Idx, mf.Options{})
	if err != nil {
		t.Fatal(err)
	}
	axes := p.localAxes()
	if len(axes) == 0 {
		t.Skip("no support axis")
	}
	ax := axes[0]
	idx := 0
	if v := os.Getenv("CADIR_INTERVAL"); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			idx = n
		}
	}
	if idx < 0 || idx+1 >= len(ax.levels) {
		t.Skip("interval out of range")
	}
	a, b := ax.levels[idx], ax.levels[idx+1]
	h := b - a
	ulp := 0.
	for _, x := range p.m.Pos {
		v := float32(math.Abs(x))
		ulp = max(ulp, float64(math.Nextafter32(v, 0)-v)*-1)
	}
	eps := max(p.scale*1e-4, 64*ulp)
	flat := max(p.scale*2e-8, 2*ulp)
	sta := []float64{h * .25, h * .5, h * .75}
	held := []float64{h * .125, h * .875}
	u, v := basis(ax.direction)
	var secs, holdSecs [][]sectionIsland
	for _, off := range sta {
		q, err := p.sectionIslands(ax.direction, a+off, eps, flat)
		if err != nil {
			t.Fatalf("station %g: %v", a+off, err)
		}
		secs = append(secs, q)
		var sizes []string
		for _, isl := range q {
			area := math.Abs(loopArea(isl.outer, u, v))
			sizes = append(sizes, fmt.Sprintf("%d/%d/%.3g", len(isl.outer), len(isl.holes), area))
		}
		t.Logf("construction %.6g islands %d points %v", a+off, len(q), sizes)
	}
	for _, off := range held {
		q, err := p.sectionIslands(ax.direction, a+off, eps, flat)
		if err != nil {
			t.Fatalf("held %g: %v", a+off, err)
		}
		holdSecs = append(holdSecs, q)
		var sizes []string
		for _, isl := range q {
			area := math.Abs(loopArea(isl.outer, u, v))
			sizes = append(sizes, fmt.Sprintf("%d/%d/%.3g", len(isl.outer), len(isl.holes), area))
		}
		t.Logf("held %.6g islands %d points %v", a+off, len(q), sizes)
	}
	midMatch, midErr := matchIslandSets(secs[0], secs[1], u, v)
	farMatch, farErr := matchIslandSets(secs[0], secs[2], u, v)
	t.Logf("island match mid %v err %v; far %v err %v", midMatch, midErr, farMatch, farErr)
	if midErr == nil && farErr == nil {
		for i := range secs[0] {
			ref := asSection(secs[0][i])
			mid, e1 := p.matchSection(ref, asSection(secs[1][midMatch[i]]), u, v)
			far, e2 := p.matchSection(ref, asSection(secs[2][farMatch[i]]), u, v)
			if e1 != nil || e2 != nil {
				t.Logf("island %d match err mid=%v far=%v", i, e1, e2)
				continue
			}
			t.Logf("island %d midpoint linearity %.6g", i, midLinearityError(ref, mid, far))
		}
	}
	ref := secs[1]
	refSections := make([]slabSection, len(ref))
	for i := range ref {
		refSections[i] = asSection(ref[i])
	}
	for _, set := range append([][]sectionIsland{secs[0], secs[2]}, holdSecs...) {
		match, err := matchIslandSets(ref, set, u, v)
		if err != nil {
			t.Logf("constant match err %v", err)
			continue
		}
		for i := range ref {
			e, err := sectionGeometryError(refSections[i], asSection(set[match[i]]), u, v)
			t.Logf("constant island %d geometry err %v err %v", i, e, err)
		}
	}
}

func TestStableProposals(t *testing.T) {
	src := os.Getenv("CADIR_CASE")
	if src == "" {
		t.Skip("set CADIR_CASE to check repeated measurement")
	}
	m, err := audit.Load(src)
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range components(m) {
		p := part{m: s, id: "part-0000", area: s.Topology().SurfaceArea, scale: s.ExtentDiameter()}
		if p.scale == 0 {
			continue
		}
		var first []byte
		for i := range 2 {
			q := p
			g, e := q.discover()
			if e != nil {
				t.Log(s.Triangles, e)
				if first != nil {
					t.Error("inconsistent proposal")
				}
				continue
			}
			b, e := g.Marshal()
			if e != nil {
				t.Fatal(e)
			}
			t.Log(s.Triangles, g.Assembly.Parts[0].Family, len(g.Nodes))
			if i > 0 && string(b) != string(first) {
				t.Errorf("unstable proposal for %d faces", s.Triangles)
			}
			first = b
		}
	}
}

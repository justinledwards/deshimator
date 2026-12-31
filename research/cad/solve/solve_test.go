package solve

import (
	"fmt"
	"math"
	"math/rand"
	"os"
	"sort"
	"strconv"
	"testing"
	"time"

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

// TestRegionFrameEvidence reports measured coherent regions with a local
// frame derived from connected triangle normals and feature boundary
// trajectories. It is an evidence diagnostic for patch-frame routing, not an
// acceptance test.
func TestRegionFrameEvidence(t *testing.T) {
	src := os.Getenv("CADIR_CASE")
	if src == "" {
		t.Skip("set CADIR_CASE to inspect patch frames")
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
	// Region areas by measured surface.
	areas := map[string]float64{}
	counts := map[string]int{}
	for _, r := range p.report.Regions {
		areas[r.Surface] += r.Area
		counts[r.Surface]++
	}
	keys := make([]string, 0, len(areas))
	for k := range areas {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		t.Logf("surface %-10s regions %4d area %.4f", k, counts[k], areas[k])
	}
	// Face adjacency by welded vertex pair, for region boundary trajectories.
	edgeFaces := map[[2]int][]int{}
	for f := 0; f < p.report.Triangles; f++ {
		a, b, c := p.m.Idx[3*f], p.m.Idx[3*f+1], p.m.Idx[3*f+2]
		for _, e := range [][2]int{{a, b}, {b, c}, {c, a}} {
			if e[0] > e[1] {
				e[0], e[1] = e[1], e[0]
			}
			edgeFaces[e] = append(edgeFaces[e], f)
		}
	}
	order := make([]int, len(p.report.Regions))
	for i := range order {
		order[i] = i
	}
	sort.SliceStable(order, func(i, j int) bool {
		a, b := p.report.Regions[order[i]], p.report.Regions[order[j]]
		if a.Area != b.Area {
			return a.Area > b.Area
		}
		return a.ID < b.ID
	})
	for _, idx := range order[:min(24, len(order))] {
		r := p.report.Regions[idx]
		// Area-weighted mean normal.
		var n V
		areaSum := 0.
		for f := 0; f < p.report.Triangles; f++ {
			if p.report.FaceRegion[f] != idx {
				continue
			}
			n = add(n, mul(V(p.m.Normals[f]), p.m.Areas[f]))
			areaSum += p.m.Areas[f]
		}
		if areaSum > 0 {
			n = unit(n)
		}
		u, v := basis(n)
		// Normal variation in the tangent plane gives principal curvature
		// directions; zero for an exact plane.
		var cuu, cuv, cvv float64
		for f := 0; f < p.report.Triangles; f++ {
			if p.report.FaceRegion[f] != idx {
				continue
			}
			d := sub(V(p.m.Normals[f]), n)
			du, dv := dot(d, u), dot(d, v)
			w := p.m.Areas[f]
			cuu += w * du * du
			cuv += w * du * dv
			cvv += w * dv * dv
		}
		// Boundary trajectory direction from edges where a neighboring face is
		// in a different region or missing.
		var bxx, bxy, byy float64
		for e, faces := range edgeFaces {
			in, out := false, false
			for _, f := range faces {
				if p.report.FaceRegion[f] == idx {
					in = true
				} else {
					out = true
				}
			}
			if !in || !out {
				continue
			}
			pa, pb := point(p.m, e[0]), point(p.m, e[1])
			d := sub(pb, pa)
			du, dv := dot(d, u), dot(d, v)
			w := du*du + dv*dv
			if w <= 0 {
				continue
			}
			bxx += du * du
			bxy += du * dv
			byy += dv * dv
		}
		ang := func(xx, xy, yy float64) (float64, float64) {
			tr := xx + yy
			det := xx*yy - xy*xy
			disc := math.Sqrt(math.Max(0, tr*tr/4-det))
			l1, l2 := tr/2+disc, tr/2-disc
			an := .5 * math.Atan2(2*xy, xx-yy)
			return l1, l2 + 0*an
		}
		l1, l2 := ang(cuu, cuv, cvv)
		b1, b2 := ang(bxx, bxy, byy)
		line := fmt.Sprintf("region %d %-9s %-7s area %.4f tris %d localR %.4g", r.ID, r.Surface, r.Feature, r.Area, r.Triangles, r.LocalRadius)
		if r.Model != nil {
			line += fmt.Sprintf(" axis %.3f,%.3f,%.3f origin %.2f,%.2f,%.2f r %.4g rms %.3g", r.Model.Axis[0], r.Model.Axis[1], r.Model.Axis[2], r.Model.Origin[0], r.Model.Origin[1], r.Model.Origin[2], r.Model.Radius, r.Model.RMS)
		}
		line += fmt.Sprintf(" n %.3f,%.3f,%.3f curv %.3g/%.3g bnd %.3g/%.3g", n[0], n[1], n[2], l1, max(l2, 0), b1, max(b2, 0))
		line += fmt.Sprintf(" nb %v sup %v", r.Neighbors, r.Supports)
		t.Log(line)
	}
}

// TestLocalPatchFrameEvidence exercises local measured chart selection on the
// largest coherent regions. It reports held-out grid error and makes no native
// claim; the solver route uses choosePatchGrid only through its own checks.
func TestLocalPatchFrameEvidence(t *testing.T) {
	src := os.Getenv("CADIR_CASE")
	if src == "" {
		t.Skip("set CADIR_CASE to inspect local patch frames")
	}
	top := 8
	if v := os.Getenv("CADIR_PATCH_TOP"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			top = n
		}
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
	order := make([]int, len(p.report.Regions))
	for i := range order {
		order[i] = i
	}
	sort.SliceStable(order, func(i, j int) bool {
		a, b := p.report.Regions[order[i]], p.report.Regions[order[j]]
		if a.Area != b.Area {
			return a.Area > b.Area
		}
		return a.ID < b.ID
	})
	n := 0
	for _, id := range order {
		if n >= top {
			break
		}
		r, err := patchRegionEvidence(&p, id)
		if err != nil {
			t.Logf("region %d: %v", id, err)
			n++
			continue
		}
		g, rr, err := choosePatchGrid(&p, id, 9, 9)
		if err != nil {
			t.Logf("region %d %s area %.2f coherence %.3f: NO CHART: %v", id, p.report.Regions[id].Surface, r.area, r.coherence, err)
			n++
			continue
		}
		t.Logf("region %d %s area %.2f coherence %.3f %s grid %dx%d cover %.2f holdoutP95 %.4g max %.4g", id, p.report.Regions[id].Surface, rr.area, rr.coherence, g.frame.label, len(g.rows), g.cols, g.coverage, g.holdoutP95, g.holdoutMax)
		n++
	}
}

// TestLocalPatchChartEvidence recursively charts measured regions. It records
// validated chart area/error rather than claiming native geometry.
func TestLocalPatchChartEvidence(t *testing.T) {
	src := os.Getenv("CADIR_CASE")
	if src == "" {
		t.Skip("set CADIR_CASE to inspect local patch charts")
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
	order := make([]int, len(p.report.Regions))
	for i := range order {
		order[i] = i
	}
	sort.SliceStable(order, func(i, j int) bool {
		a, b := p.report.Regions[order[i]], p.report.Regions[order[j]]
		if a.Area != b.Area {
			return a.Area > b.Area
		}
		return a.ID < b.ID
	})
	top := 3
	if v := os.Getenv("CADIR_PATCH_TOP"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			top = n
		}
	}
	var selected []int
	if v := os.Getenv("CADIR_PATCH_REGION"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 0 || n >= len(p.report.Regions) {
			t.Fatalf("bad CADIR_PATCH_REGION %q", v)
		}
		selected = []int{n}
	} else {
		selected = order[:min(top, len(order))]
	}
	for _, id := range selected {
		start := time.Now()
		charts, err := buildPatchCharts(&p, id, 9, 9, 6)
		area := 0.
		for _, c := range charts {
			area += c.area
		}
		r, _ := patchRegionEvidence(&p, id)
		t.Logf("region %d %s area %.1f: %d charts, validated area %.1f (%.1f%%), %v, err %v", id, p.report.Regions[id].Surface, r.area, len(charts), area, 100*area/max(1, r.area), time.Since(start).Round(time.Millisecond), err)
		for i, c := range charts {
			if i >= 4 {
				break
			}
			t.Logf("  chart %d area %.1f faces %d coh %.2f depth %d %s %dx%d cover %.2f holdoutP95 %.4g max %.4g", i, c.area, c.faces, c.coherence, c.depth, c.grid.frame.label, len(c.grid.rows), c.grid.cols, c.grid.coverage, c.grid.holdoutP95, c.grid.holdoutMax)
		}
	}
}

// TestLocalPatchSignedEvidence shows how measured charts are classified
// against the coarse ruled hull before any native Boolean is attempted.
func TestLocalPatchSignedEvidence(t *testing.T) {
	src := os.Getenv("CADIR_CASE")
	if src == "" {
		t.Skip("set CADIR_CASE to inspect signed patch selection")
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
	base, err := p.coarseHullBase()
	if err != nil {
		t.Fatal(err)
	}
	charts, used, err := p.selectPatchCharts(base, 9, 9, 6)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("selected %d charts from %d regions", len(charts), used)
	for i, c := range charts {
		if i >= 12 {
			break
		}
		t.Logf("chart %d region %d %s %s outside %.2f margin %.3f area %.1f cover %.2f holdout %.4g %s", i, c.region, p.report.Regions[c.region].Surface, c.mode, c.outside, c.margin, c.area, c.grid.coverage, c.grid.holdoutP95, c.grid.frame.label)
	}
}

// TestSubtypeChartEvidence checks that the frozen subtype height winners can
// be evaluated in DSH against their reported held-out residuals, and reports
// the measured parent boundary loops. It makes no native claim.
func TestSubtypeChartEvidence(t *testing.T) {
	src := os.Getenv("CADIR_CASE")
	if src == "" {
		t.Skip("set CADIR_CASE to inspect frozen subtype charts")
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
	charts := singleChartSubtypes(&p)
	t.Logf("single-chart subtype regions: %d", len(charts))
	for i, c := range charts {
		if i >= 8 {
			break
		}
		p95, mx, n := subtypeChartResidual(&p, c)
		loops, lerr := regionBoundaryLoops(&p, c.region)
		loopSizes := []int{}
		lo, hi := V{math.Inf(1), math.Inf(1), math.Inf(1)}, V{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
		for _, l := range loops {
			loopSizes = append(loopSizes, len(l))
			for _, q := range l {
				for k := 0; k < 3; k++ {
					lo[k] = min(lo[k], q[k])
					hi[k] = max(hi[k], q[k])
				}
			}
		}
		t.Logf("region %d area %.1f %s cov %.2f conf %.3f heldP95 %.6g max %.6g normalAgree %.3f frameScale %.3g coefs %d residualP95 %.6g residualMax %.6g samples %d loops %v bbox %.2f,%.2f,%.2f..%.2f,%.2f,%.2f loopErr %v", c.region, c.area, c.kind, c.coverage, c.confidence, c.heldOutP95, c.maxError, c.normalAgreement, c.frame.Scale, len(c.winner.Coefficients), p95, mx, n, loopSizes, lo[0], lo[1], lo[2], hi[0], hi[1], hi[2], lerr)
	}
}

// TestSubtypeSubpatchEvidence reports the frozen subpatches of the largest
// freeform regions, including their face membership, frames and winners.
func TestSubtypeSubpatchEvidence(t *testing.T) {
	src := os.Getenv("CADIR_CASE")
	if src == "" {
		t.Skip("set CADIR_CASE to inspect frozen subtype subpatches")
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
	order := make([]int, len(p.report.Regions))
	for i := range order {
		order[i] = i
	}
	sort.SliceStable(order, func(i, j int) bool {
		a, b := p.report.Regions[order[i]], p.report.Regions[order[j]]
		if a.Area != b.Area {
			return a.Area > b.Area
		}
		return a.ID < b.ID
	})
	shown := 0
	for _, id := range order {
		reg := p.report.Regions[id]
		if reg.Subtype == nil || len(reg.Subtype.Subpatches) == 0 {
			continue
		}
		if shown >= 5 {
			break
		}
		shown++
		t.Logf("region %d area %.1f %s %s cov %.2f subpatches %d", id, reg.Area, reg.Surface, reg.Subtype.Kind, reg.Subtype.CoveredFrac, len(reg.Subtype.Subpatches))
		subs := append([]mf.FreeformSubpatch(nil), reg.Subtype.Subpatches...)
		sort.SliceStable(subs, func(i, j int) bool {
			if subs[i].Area != subs[j].Area {
				return subs[i].Area > subs[j].Area
			}
			return subs[i].ID < subs[j].ID
		})
		for k, sp := range subs {
			if k >= 5 {
				break
			}
			w := sp.Winner
			cov := 0.
			rel := 0.
			na := 0.
			coefs := 0
			if w != nil {
				cov = w.Confidence
				rel = w.RelHeldOutP95
				na = w.NormalAgreement
				coefs = len(w.Coefficients)
			}
			t.Logf("  sub %d %s faces %d faceIDs %d area %.1f frac %.3f conf %.3f winner %.3f rel %.6f na %.3f coefs %d frame %v", sp.ID, sp.Kind, sp.Faces, len(sp.FaceIDs), sp.Area, sp.AreaFraction, sp.Confidence, cov, rel, na, coefs, sp.Frame != nil)
		}
	}
}

// TestSubtypePatchSequence inspects the combined whole-region/subpatch chart
// order and verifies that the native graph still constructs for one and two
// charts. It does not run the kernel.
func TestSubtypePatchSequence(t *testing.T) {
	src := os.Getenv("CADIR_CASE")
	if src == "" {
		t.Skip("set CADIR_CASE to inspect the subtype chart sequence")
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
	charts := subtypeCharts(&p)
	t.Logf("combined subtype charts: %d", len(charts))
	for i, c := range charts {
		if i >= 10 {
			break
		}
		loops, lerr := faceSetBoundaryLoops(&p, c.faces)
		t.Logf("chart %d region %d sub %d %s area %.1f conf %.3f heldP95 %.6g faces %d loops %d boundaryErr %v", i, c.region, c.subpatch, c.kind, c.area, c.confidence, c.heldOutP95, len(c.faces), len(loops), lerr)
	}
	for _, n := range []int{1, 2} {
		p.subtypePatches = n
		g, err := p.subtypePatchHullLoft()
		if err != nil {
			t.Logf("subtype patches %d graph build error: %v", n, err)
			continue
		}
		t.Logf("subtype patches %d graph built: %d nodes, family %s", n, len(g.Nodes), g.Assembly.Parts[0].Family)
	}
}

// TestSubtypeLoopGeometry reports planar validity of the measured face-set
// boundary loops projected into the frozen chart frame.
func TestSubtypeLoopGeometry(t *testing.T) {
	src := os.Getenv("CADIR_CASE")
	if src == "" {
		t.Skip("set CADIR_CASE to inspect subtype loop geometry")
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
	charts := subtypeCharts(&p)
	for i, c := range charts {
		if i >= 4 {
			break
		}
		loops, err := faceSetBoundaryLoops(&p, c.faces)
		if err != nil {
			t.Logf("chart %d region %d sub %d loop error %v", i, c.region, c.subpatch, err)
			continue
		}
		U, Vv := frameVec(c.frame.U), frameVec(c.frame.V)
		planar := func(l []V) []V {
			out := make([]V, len(l))
			for k, q := range l {
				u, v, _ := subtypeFrameCoordinates(c.frame, q)
				out[k] = V{u, v, 0}
			}
			return out
		}
		selfX := 0
		for _, l := range loops {
			pl := planar(l)
			n := len(pl)
			for a := 0; a < n && selfX == 0; a++ {
				if segmentCross2D(pl[a], pl[(a+1)%n], pl[(a+2)%n], pl[(a+3)%n]) {
					selfX++
				}
				for b := a + 2; b < n; b++ {
					if b == (a+n-1)%n || (b+1)%n == a {
						continue
					}
					if segmentCross2D(pl[a], pl[(a+1)%n], pl[b], pl[(b+1)%n]) {
						selfX++
					}
				}
			}
		}
		sizes := make([]int, len(loops))
		areas := make([]float64, len(loops))
		depth := make([]int, len(loops))
		for li, l := range loops {
			sizes[li] = len(l)
			areas[li] = dot(loopAreaVec(planar(l)), frameVec(c.frame.N))
			for lj := range loops {
				if li != lj && polygonContains2D(loops[li][0], loops[lj], U, Vv) {
					depth[li]++
				}
			}
		}
		ulo, uhi := math.Inf(1), math.Inf(-1)
		vlo, vhi := math.Inf(1), math.Inf(-1)
		for _, l := range loops {
			for _, q := range l {
				u, v, _ := subtypeFrameCoordinates(c.frame, q)
				ulo, uhi = min(ulo, u), max(uhi, u)
				vlo, vhi = min(vlo, v), max(vhi, v)
			}
		}
		t.Logf("chart %d region %d sub %d %s loops %d sizes %v planarArea %v depth %v selfIntersections %d frameScale %.4g origin %v u %.5f..%.5f v %.5f..%.5f", i, c.region, c.subpatch, c.kind, len(loops), sizes, areas, depth, selfX, c.frame.Scale, frameVec(c.frame.Origin), ulo, uhi, vlo, vhi)
	}
}

// segmentCross2D reports whether two planar segments cross properly.
func segmentCross2D(a, b, c, d V) bool {
	o := func(p, q, r V) float64 {
		return (q[0]-p[0])*(r[1]-p[1]) - (q[1]-p[1])*(r[0]-p[0])
	}
	ab_c, ab_d := o(a, b, c), o(a, b, d)
	cd_a, cd_b := o(c, d, a), o(c, d, b)
	return ((ab_c > 0 && ab_d < 0) || (ab_c < 0 && ab_d > 0)) &&
		((cd_a > 0 && cd_b < 0) || (cd_a < 0 && cd_b > 0))
}

// applyBodyRigid applies a fixed non-axis rigid rotation and translation.
func applyBodyRigid(pos []float64) []float64 {
	ax, ay, az := 0.67, -1.13, 0.89
	cx, sx := math.Cos(ax), math.Sin(ax)
	cy, sy := math.Cos(ay), math.Sin(ay)
	cz, sz := math.Cos(az), math.Sin(az)
	out := make([]float64, len(pos))
	for i := 0; i < len(pos); i += 3 {
		v := mf.Vec{pos[i], pos[i+1], pos[i+2]}
		y1, z1 := cx*v[1]-sx*v[2], sx*v[1]+cx*v[2]
		x2, z2 := cy*v[0]+sy*z1, -sy*v[0]+cy*z1
		out[i] = cz*x2 - sz*y1 + 41.5
		out[i+1] = sz*x2 + cz*y1 - 28.2
		out[i+2] = z2 + 17.9
	}
	return out
}

// TestSubtypeCoordinateInvariance checks whole-body subtype discovery under a
// rigid rotation, a full input reordering, and both together. Set CADIR_CASE
// to a body mesh. The body currently shows rotation/ordering drift, so drift
// is recorded as a known gap unless CADIR_INVARIANCE_STRICT=1 asks for a hard
// failure. The synthetic regression TestFreeformSubtypeRigidInvariance is
// always strict.
func TestSubtypeCoordinateInvariance(t *testing.T) {
	src := os.Getenv("CADIR_CASE")
	if src == "" {
		t.Skip("set CADIR_CASE to check whole-body subtype coordinate invariance")
	}
	strict := os.Getenv("CADIR_INVARIANCE_STRICT") != ""
	m, err := audit.Load(src)
	if err != nil {
		t.Fatal(err)
	}
	s := components(m)[0]
	base, err := mf.Analyze(s.Pos, s.Idx, mf.Options{})
	if err != nil {
		t.Fatal(err)
	}
	// Input-ordering variant with identity coordinates.
	rng := rand.New(rand.NewSource(20261231))
	nV := len(s.Pos) / 3
	vPerm := rng.Perm(nV)
	invV := make([]int, nV)
	idPos := make([]float64, len(s.Pos))
	for newID, oldID := range vPerm {
		invV[oldID] = newID
		copy(idPos[3*newID:3*newID+3], s.Pos[3*oldID:3*oldID+3])
	}
	nT := len(s.Idx) / 3
	tPerm := rng.Perm(nT)
	idIdx := make([]int, len(s.Idx))
	for newT, oldT := range tPerm {
		sc := rng.Intn(3)
		for k := range 3 {
			idIdx[3*newT+k] = invV[s.Idx[3*oldT+(k+sc)%3]]
		}
	}
	variants := []struct {
		name string
		pos  []float64
		idx  []int
	}{
		{"rotate-only", applyBodyRigid(s.Pos), s.Idx},
		{"permute-only", idPos, idIdx},
		{"rotate+permute", applyBodyRigid(idPos), idIdx},
	}
	type invChart struct {
		kind string
		area float64
		rel  float64
	}
	collect := func(r *mf.Report) []invChart {
		var out []invChart
		for _, reg := range r.Regions {
			if reg.Subtype == nil || len(reg.Subtype.Subpatches) != 0 || reg.Subtype.Winner == nil {
				continue
			}
			w := reg.Subtype.Winner
			out = append(out, invChart{kind: reg.Subtype.Kind, area: reg.Area / r.Area, rel: w.RelHeldOutP95})
		}
		sort.SliceStable(out, func(i, j int) bool { return out[i].area > out[j].area })
		if len(out) > 8 {
			out = out[:8]
		}
		return out
	}
	frames := func(r *mf.Report) (dots, scales []float64) {
		var fr []*mf.LocalFrame
		for _, reg := range r.Regions {
			if reg.Subtype == nil || len(reg.Subtype.Subpatches) != 0 {
				continue
			}
			if f := reg.Subtype.Frame; f != nil {
				fr = append(fr, f)
			}
			if len(fr) == 4 {
				break
			}
		}
		for a := 0; a < len(fr); a++ {
			for b := a + 1; b < len(fr); b++ {
				var v []float64
				for _, x := range []mf.Vec{fr[a].U, fr[a].V, fr[a].N} {
					for _, y := range []mf.Vec{fr[b].U, fr[b].V, fr[b].N} {
						v = append(v, math.Abs(x[0]*y[0]+x[1]*y[1]+x[2]*y[2]))
					}
				}
				sort.Float64s(v)
				dots = append(dots, v...)
			}
			scales = append(scales, fr[a].Scale/math.Sqrt(max(1e-12, r.Area)))
		}
		sort.Float64s(scales)
		return dots, scales
	}
	baseCharts := collect(base)
	baseDots, baseScales := frames(base)
	for _, v := range variants {
		r2, err := mf.Analyze(v.pos, v.idx, mf.Options{})
		if err != nil {
			t.Fatal(err)
		}
		st1, st2 := base.SubtypeStats, r2.SubtypeStats
		if st1 == nil || st2 == nil {
			t.Fatal("missing subtype stats")
		}
		fail := func(format string, a ...any) {
			if strict {
				t.Errorf(v.name+": "+format, a...)
			} else {
				t.Logf("KNOWN GAP "+v.name+": "+format, a...)
			}
		}
		t.Logf("%s: regions %d vs %d, subpatches %d vs %d, classified %.4f vs %.4f", v.name, len(base.Regions), len(r2.Regions), st1.SubpatchCount, st2.SubpatchCount, st1.ClassifiedFreeformFrac, st2.ClassifiedFreeformFrac)
		if d := len(base.Regions) - len(r2.Regions); d < -1 || d > 1 {
			fail("region count differs: %d vs %d", len(base.Regions), len(r2.Regions))
		}
		if d := math.Abs(st1.ClassifiedFreeformFrac - st2.ClassifiedFreeformFrac); d > 0.005 {
			fail("classified freeform fraction differs by %.4f", d)
		}
		if d := st1.SubpatchCount - st2.SubpatchCount; d < -1 || d > 1 {
			fail("subpatch count differs: %d vs %d", st1.SubpatchCount, st2.SubpatchCount)
		}
		for k, x := range st1.AreaFractionBySubtype {
			if d := math.Abs(x - st2.AreaFractionBySubtype[k]); d > 0.01 {
				fail("subtype area fraction %s differs by %.4f", k, d)
			}
		}
		c1, c2 := baseCharts, collect(r2)
		if len(c1) != len(c2) {
			fail("top-chart count differs: %d vs %d", len(c1), len(c2))
		} else {
			for k := range c1 {
				if c1[k].kind != c2[k].kind {
					fail("top chart %d kind differs: %s vs %s", k, c1[k].kind, c2[k].kind)
				}
				if d := math.Abs(c1[k].area - c2[k].area); d > 0.01 {
					fail("top chart %d normalized area differs by %.4f", k, d)
				}
				if d := math.Abs(c1[k].rel - c2[k].rel); d > max(2e-3, 0.25*c1[k].rel) {
					fail("top chart %d held-out P95 relative differs by %.5f", k, d)
				}
			}
		}
		d2, s2 := frames(r2)
		if len(baseDots) != len(d2) {
			fail("frame relation count differs: %d vs %d", len(baseDots), len(d2))
		} else {
			for k := range baseDots {
				if d := math.Abs(baseDots[k] - d2[k]); d > 0.02 {
					fail("relative chart-frame dot %d differs by %.4f", k, d)
				}
			}
		}
		for k := range baseScales {
			if k < len(s2) {
				ratio := baseScales[k] / max(1e-12, s2[k])
				if ratio < 0.99 || ratio > 1.01 {
					fail("normalized chart scale %d differs: ratio %.4f", k, ratio)
				}
			}
		}
	}
	// Localize the drift: pattern evidence off still segments the mesh into
	// geometric regions but omits subtype statistics, so compare region counts
	// only. This distinguishes the pattern splitter from earlier segmentation.
	off := mf.Options{DisablePatternEvidence: true}
	rOffBase, err := mf.Analyze(s.Pos, s.Idx, off)
	if err != nil {
		t.Fatal(err)
	}
	rOffRot, err := mf.Analyze(applyBodyRigid(s.Pos), s.Idx, off)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("pattern-off: regions %d vs %d, subtypeStats present %v/%v", len(rOffBase.Regions), len(rOffRot.Regions), rOffBase.SubtypeStats != nil, rOffRot.SubtypeStats != nil)
}

// TestSubtypeChartSectionProbe uses the slicer-derived sectionBatchFaces
// infrastructure on frozen chart face sets along each chart's own winning
// normal. It reports open/closed traces, provenance and held-out section error.
func TestSubtypeChartSectionProbe(t *testing.T) {
	src := os.Getenv("CADIR_CASE")
	if src == "" {
		t.Skip("set CADIR_CASE to probe frozen chart sections")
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
	charts := subtypeCharts(&p)
	for i, c := range charts {
		if i >= 8 {
			break
		}
		probe, err := subtypeChartSectionProbe(&p, c)
		if err != nil {
			t.Logf("chart %d region %d sub %d %s: probe error %v", i, c.region, c.subpatch, c.kind, err)
			continue
		}
		t.Logf("chart %d region %d sub %d %s: %s", i, c.region, c.subpatch, c.kind, probe.info())
		if probe.Foreign != 0 {
			t.Errorf("chart %d section provenance leaked %d foreign source faces", i, probe.Foreign)
		}
		if probe.Levels != 5 || probe.Samples == 0 {
			t.Errorf("chart %d produced incomplete section probe: levels=%d samples=%d", i, probe.Levels, probe.Samples)
		}
	}
}

// TestSubtypeChartSignPurity reports how consistently each frozen chart lies
// outside or inside the audited coarse hull, to inform which charts can be
// composed by a fill/cut union without a mixed parent-seam intersection.
func TestSubtypeChartSignPurity(t *testing.T) {
	src := os.Getenv("CADIR_CASE")
	if src == "" {
		t.Skip("set CADIR_CASE to inspect subtype chart sign purity")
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
	base, err := p.coarseHullBase()
	if err != nil {
		t.Fatal(err)
	}
	charts := subtypeCharts(&p)
	for i, c := range charts {
		if i >= 12 {
			break
		}
		outside := 0
		sum := 0.
		for _, fi := range c.faces {
			a, b, cc := p.m.Triangle(fi)
			cent := mul(add(add(V(a), V(b)), V(cc)), 1.0/3)
			m := base.signedMargin(cent)
			sum += m
			if m > 0 {
				outside++
			}
		}
		frac := float64(outside) / float64(len(c.faces))
		t.Logf("chart %d region %d sub %d %s: outside %.3f meanMargin %.3f faces %d", i, c.region, c.subpatch, c.kind, frac, sum/float64(len(c.faces)), len(c.faces))
	}
}

// TestSubtypeSignComponents reports the connected same-sign components of the
// largest mixed chart and why any component cannot use the single-outer-loop
// trim prism.
func TestSubtypeSignComponents(t *testing.T) {
	src := os.Getenv("CADIR_CASE")
	if src == "" {
		t.Skip("set CADIR_CASE to inspect sign components")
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
	base, err := p.coarseHullBase()
	if err != nil {
		t.Fatal(err)
	}
	charts := subtypeCharts(&p)
	if len(charts) < 2 {
		t.Skip("no second chart")
	}
	c := charts[1]
	type ek [2]int
	key := func(a, b int) ek {
		if a > b {
			a, b = b, a
		}
		return ek{a, b}
	}
	inChart := map[int]bool{}
	outside := map[int]bool{}
	edgeFaces := map[ek][]int{}
	for _, fi := range c.faces {
		inChart[fi] = true
		a, b, cc := p.m.Triangle(fi)
		cent := mul(add(add(V(a), V(b)), V(cc)), 1.0/3)
		outside[fi] = base.signedMargin(cent) > 0
		for k := 0; k < 3; k++ {
			x, y := p.m.Idx[3*fi+k], p.m.Idx[3*fi+(k+1)%3]
			if x != y {
				edgeFaces[key(x, y)] = append(edgeFaces[key(x, y)], fi)
			}
		}
	}
	seen := map[int]bool{}
	for _, start := range c.faces {
		if seen[start] {
			continue
		}
		sgn := outside[start]
		comp := []int{start}
		seen[start] = true
		for head := 0; head < len(comp); head++ {
			fi := comp[head]
			for k := 0; k < 3; k++ {
				x, y := p.m.Idx[3*fi+k], p.m.Idx[3*fi+(k+1)%3]
				for _, nb := range edgeFaces[key(x, y)] {
					if !inChart[nb] || seen[nb] || outside[nb] != sgn {
						continue
					}
					seen[nb] = true
					comp = append(comp, nb)
				}
			}
		}
		area := 0.
		for _, fi := range comp {
			area += p.m.Areas[fi]
		}
		loops, lerr := faceSetBoundaryLoops(&p, comp)
		t.Logf("chart1 comp: signOutside=%v faces=%d area=%.2f loops=%d loopErr=%v", sgn, len(comp), area, len(loops), lerr)
	}
}

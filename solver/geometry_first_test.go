package solver

import (
	"bytes"
	"compress/gzip"
	"encoding/binary"
	"encoding/json"
	"io"
	"math"
	"reflect"
	"testing"
)

func TestPatchFamilies(t *testing.T) {
	for _, kind := range []string{"cube", "sphere", "torus", "wavy"} {
		s, _ := Demo(kind)
		g, e := ExtractPatchGraph(s)
		if e != nil {
			t.Fatal(e)
		}
		if kind == "cube" {
			if len(g.Regions) != 6 || len(g.Seams) != 12 {
				t.Fatal("bad cube graph")
			}
			for _, q := range g.Seams {
				if q.Curve != "line" || q.Closed || q.Regions[1] < 0 {
					t.Fatal(q)
				}
			}
		} else if kind == "wavy" {
			if g.UnresolvedAreaFraction < .95 {
				t.Fatal("false analytic fit")
			}
		} else if len(g.Regions) != 1 || g.Regions[0].Model != kind {
			t.Fatalf("%s: %+v", kind, g.Regions[0])
		}
	}
}
func TestMixedPatchGraph(t *testing.T) {
	for _, slope := range []float64{0, .23} {
		for _, scale := range []float64{.001, 23} {
			s := annulusFixture(96)
			for i := 0; i < 96; i++ {
				for k := 0; k < 2; k++ {
					s.Position[3*(192+i)+k] *= 1 + slope
				}
			}
			s = transformScan(s, scale, 37, 1, -2, 3)
			g, e := ExtractPatchGraph(s)
			if e != nil {
				t.Fatal(e)
			}
			h, e := ExtractPatchGraph(s)
			if e != nil || !reflect.DeepEqual(g, h) {
				t.Fatal("nondeterministic patch graph")
			}
			if len(g.Regions) != 4 || len(g.Seams) != 4 {
				t.Fatalf("annulus regions=%d seams=%d", len(g.Regions), len(g.Seams))
			}
			for _, q := range g.Seams {
				if !q.Closed || q.Curve != "circle" || len(q.Vertices) != 96 {
					t.Fatalf("unsupported trim: %+v", q)
				}
			}
			want := "cylinder"
			if slope > 0 {
				want = "cone"
			}
			if g.Regions[0].Model != want {
				t.Fatalf("outer surface %s: %+v", want, g.Regions[0])
			}
			a, e := g.analyticTrim()
			if e != nil {
				t.Fatal(e)
			}
			m, e := a.solve()
			if e != nil {
				t.Fatal(e)
			}
			if len(a.Bands) != 2 || !a.Bands[1].Inward || TopologyOf(m.Position, m.Index).Euler != 0 {
				t.Fatal("lost bore")
			}
		}
	}
}
func replayGF(t *testing.T, b BuildResult) []byte {
	t.Helper()
	gz, e := gzip.NewReader(bytes.NewReader(b.DSH))
	if e != nil {
		t.Fatal(e)
	}
	raw, e := io.ReadAll(gz)
	if e != nil {
		t.Fatal(e)
	}
	result, _, e := SolveDeshimator(bytes.NewReader(raw), nil)
	if e != nil {
		t.Fatal(e)
	}
	var stl bytes.Buffer
	if e = result.WriteSTL(&stl); e != nil || !bytes.Equal(b.STL, stl.Bytes()) {
		t.Fatalf("STL mismatch: %v", e)
	}
	return raw
}
func TestGeometryBudgetAndReplay(t *testing.T) {
	s, _ := Demo("cube")
	for _, target := range []int{0, 1, 12, 1000000} {
		b, e := BuildGeometryFirst(s, GeometryOptions{Target: target, RelativeGoal: .00277})
		if e != nil {
			t.Fatal(e)
		}
		p := b.Report
		if !p.GeometryPassed || !p.SourceFree || p.Accepted || p.Reduced || p.TargetMet != (target >= 12) || p.Geometry.BudgetDeferred != (target == 0) || p.Mode != "analytic-trim-graph" {
			t.Fatalf("flags for %d: %s", target, p.Geometry.Status)
		}
		replayGF(t, b)
	}
	s = annulusFixture(128)
	o := GeometryOptions{Target: 307, RelativeGoal: .00277}
	b, e := BuildGeometryFirst(s, o)
	if e != nil {
		t.Fatal(e)
	}
	if !b.Report.Accepted || b.Report.Output.Euler != 0 || b.Report.Output.Triangles > 307 {
		t.Fatalf("reduction: %+v", b.Report.Geometry.Trials)
	}
	c, e := BuildGeometryFirst(s, o)
	if e != nil || !bytes.Equal(b.DSH, c.DSH) {
		t.Fatal("packing changed")
	}
	replayGF(t, b)
	o.Target = 153
	c, e = BuildGeometryFirst(s, o)
	if e != nil || c.Report.Accepted || !c.Report.GeometryPassed || c.Report.TargetMet {
		t.Fatalf("tight target must fail honestly, %+v", c.Report.Geometry.Trials)
	}
	o.NoReduce = true
	c, e = BuildGeometryFirst(s, o)
	if e != nil || !c.Report.Geometry.BudgetDeferred || c.Report.Output.Triangles != 1024 || c.Report.Accepted {
		t.Fatalf("deferred: %v %+v", e, c.Report.Geometry.Trials)
	}
}
func TestGeometryRefusals(t *testing.T) {
	a, _ := Demo("cube")
	b, _ := Demo("cube")
	for _, kind := range []string{"open", "winding", "duplicate", "reversed", "degenerate", "nested-outward", "point", "edge", "crossing"} {
		s := Scan{Position: append([]float64(nil), a.Position...), Index: append([]int(nil), a.Index...)}
		switch kind {
		case "open":
			s.Index = s.Index[3:]
		case "winding":
			s.Index[0], s.Index[1] = s.Index[1], s.Index[0]
		case "duplicate":
			s.Index = append(s.Index, s.Index[:3]...)
		case "reversed":
			s.Index = append(s.Index, s.Index[1], s.Index[0], s.Index[2])
		case "degenerate":
			s.Index = append(s.Index, 1, 1, 2)
		default:
			scale := 1.
			delta := Vec{100, 100, 100}
			if kind == "nested-outward" {
				scale = .5
				delta = Vec{}
			}
			if kind == "edge" {
				delta[2] = 0
			}
			if kind == "crossing" {
				delta = Vec{33, 44, 55}
			}
			for i, v := range b.Position {
				s.Position = append(s.Position, v*scale+delta[i%3])
			}
			for _, j := range b.Index {
				s.Index = append(s.Index, j+8)
			}
		}
		r, e := BuildGeometryFirst(s, GeometryOptions{})
		if e == nil || len(r.DSH) > 0 || r.Report.Geometry.Status != "refused" {
			t.Fatalf("expected refusal for %s", kind)
		}
	}
}
func TestGeometryParser(t *testing.T) {
	s, _ := Demo("cube")
	b, e := BuildGeometryFirst(s, GeometryOptions{})
	if e != nil {
		t.Fatal(e)
	}
	raw := replayGF(t, b)
	if _, _, e = SolveDeshimator(bytes.NewReader(raw), &Config{}); e == nil {
		t.Fatal("accepted override")
	}
	bad := [][]byte{raw[:7], raw[:len(raw)-1], append(append([]byte(nil), raw...), 0), []byte("DSHGF9\x00\x00"), append(geometryMagic[:], 255, 255, 255, 255)}
	header := func(p any) []byte {
		data, _ := json.Marshal(p)
		var buf bytes.Buffer
		buf.Write(geometryMagic[:])
		binary.Write(&buf, binary.LittleEndian, uint32(len(data)))
		buf.Write(data)
		return buf.Bytes()
	}
	bad = append(bad, header(map[string]any{"SignWitness": true}), header(geometryPlan{Transform: CoordinateTransform{Scale: 1}, Step: .1}))
	var p geometryPlan
	if e = json.Unmarshal(raw[12:], &p); e != nil {
		t.Fatal(e)
	}
	p.Trim.Lines[0].Ends[0] = math.MaxInt
	bad = append(bad, header(p))
	for i, r := range bad {
		if _, _, e := SolveDeshimator(bytes.NewReader(r), nil); e == nil {
			t.Fatalf("accepted malformed case %d", i)
		}
	}
}

func TestCollapsedEdgeHasNoDirection(t *testing.T) {
	s := Scan{Position: []float64{0, 0, 0, 1, 0, 0, 0, 1, 0}, Index: []int{0, 0, 1, 0, 0, 2}}
	d, e := DiagnoseSourceTopology(s)
	if e != nil || d.Connectivity.OrientedManifoldIslands != 2 {
		t.Fatalf("collapsed edge joined charts: %+v %v", d.Connectivity, e)
	}
}

package solve

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"deshimator/research/holdouts/source-detail-bench/qa/audit"
	"deshimator/solver"
)

func preflightBox(x, y, z float64) solver.Scan {
	p := []float64{0, 0, 0, 1, 0, 0, 1, 1, 0, 0, 1, 0, 0, 0, 1, 1, 0, 1, 1, 1, 1, 0, 1, 1}
	for i := 0; i < len(p); i += 3 {
		p[i] += x
		p[i+1] += y
		p[i+2] += z
	}
	return solver.Scan{Position: p, Index: []int{0, 2, 1, 0, 3, 2, 4, 5, 6, 4, 6, 7, 0, 1, 5, 0, 5, 4, 1, 2, 6, 1, 6, 5, 2, 3, 7, 2, 7, 6, 3, 0, 4, 3, 4, 7}}
}
func addPreflightBox(a, b solver.Scan) solver.Scan {
	n := len(a.Position) / 3
	a.Position = append(a.Position, b.Position...)
	for _, i := range b.Index {
		a.Index = append(a.Index, n+i)
	}
	return a
}
func TestRepairFirstDuplicateAndClean(t *testing.T) {
	for _, duplicate := range []bool{false, true} {
		s := preflightBox(0, 0, 0)
		if duplicate {
			s.Index = append(s.Index, s.Index[:3]...)
		}
		m := audit.Indexed(s.Position, s.Index)
		before := slices.Clone(m.Idx)
		pos := slices.Clone(m.Pos)
		p, refs, _, err := prepareCADInput(m)
		if err != nil {
			t.Fatal(err)
		}
		if (p.Selected != "exact-topology-repair" && p.Selected != "original-checked") || len(refs) != 1 || refs[0].Triangles != 12 || !p.PartReports[0].Working.SelfValid {
			t.Fatalf("preflight: %+v", p)
		}
		if !slices.Equal(before, m.Idx) || !slices.Equal(pos, m.Pos) {
			t.Fatal("original was mutated")
		}
		if duplicate && len(p.ExactRepair.AppliedOperations) == 0 {
			t.Fatal("duplicate not reported")
		}
		if !exactRepairSafe(*p.ExactRepair) {
			t.Fatal("source bounds or fidelity gate failed")
		}
	}
}
func TestRepairFirstSeparateContactAndOverlap(t *testing.T) {
	for _, tc := range []struct {
		name     string
		s        solver.Scan
		relation string
	}{
		{"disjoint", addPreflightBox(preflightBox(0, 0, 0), preflightBox(3, 0, 0)), "disjoint"},
		{"point contact", addPreflightBox(preflightBox(0, 0, 0), preflightBox(1, 1, 1)), "touching"},
		{"edge contact", addPreflightBox(preflightBox(0, 0, 0), preflightBox(1, 1, 0)), "touching"},
		{"overlap", addPreflightBox(preflightBox(0, 0, 0), preflightBox(.37, .41, .53)), "intersecting"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p, refs, _, e := prepareCADInput(audit.Indexed(tc.s.Position, tc.s.Index))
			if e != nil {
				t.Fatal(e)
			}
			if len(refs) != 2 || len(p.SourcePairs) != 1 || p.SourcePairs[0].Relation != tc.relation {
				t.Fatalf("parts=%d pairs=%+v reason=%s", len(refs), p.SourcePairs, p.Reason)
			}
			if refs[0].Triangles+refs[1].Triangles != 24 {
				t.Fatal("lost source triangles")
			}
			for _, r := range p.PartReports {
				if !r.Working.SelfValid {
					t.Fatal("valid individual shell lost")
				}
			}
		})
	}
}
func TestRepairFirstOpenRemainsOpen(t *testing.T) {
	s := preflightBox(0, 0, 0)
	s.Index = s.Index[:len(s.Index)-3]
	p, refs, _, e := prepareCADInput(audit.Indexed(s.Position, s.Index))
	if e != nil {
		t.Fatal(e)
	}
	if len(refs) != 1 || p.PartReports[0].Working.SelfValid || p.PartReports[0].Working.Topology.Boundary != 3 {
		t.Fatalf("open input hidden: %+v", p.PartReports)
	}
	if p.PartReports[0].FoldRepair != nil {
		t.Fatal("invented volume across open sheet")
	}
}
func TestRepairFirstCLIReport(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "box.stl")
	s := preflightBox(0, 0, 0)
	s.Index = append(s.Index, s.Index[:3]...)
	f, e := os.Create(src)
	if e != nil {
		t.Fatal(e)
	}
	e = solver.WriteSTL(f, solver.Mesh{Position: s.Position, Index: s.Index, Triangles: len(s.Index) / 3, Vertices: len(s.Position) / 3})
	f.Close()
	if e != nil {
		t.Fatal(e)
	}
	out := filepath.Join(dir, "out")
	r, e := RunWithOptions(context.Background(), "preflight", src, out, "", Options{})
	if e != nil {
		t.Fatal(e)
	}
	if r.Preflight == nil || r.Preflight.RawTriangles != 13 || r.Preflight.WorkingTriangles != 12 {
		t.Fatalf("preflight not executed: %+v", r)
	}
	buf, e := os.ReadFile(filepath.Join(out, "report.json"))
	if e != nil {
		t.Fatal(e)
	}
	var written Report
	if e = json.Unmarshal(buf, &written); e != nil || written.Preflight == nil {
		t.Fatalf("missing persisted preflight %v", e)
	}
}

func TestRepairFirstNestedIsAmbiguous(t *testing.T) {
	outer := preflightBox(0, 0, 0)
	for i := range outer.Position {
		outer.Position[i] *= 3
	}
	inner := preflightBox(1, 1, 1)
	// Inward inner boundary is a cavity witness, not an independent part.
	for j := 0; j < len(inner.Index); j += 3 {
		inner.Index[j+1], inner.Index[j+2] = inner.Index[j+2], inner.Index[j+1]
	}
	s := addPreflightBox(outer, inner)
	p, refs, _, e := prepareCADInput(audit.Indexed(s.Position, s.Index))
	if e != nil {
		t.Fatal(e)
	}
	if len(refs) != 2 || len(p.SourcePairs) != 1 || p.SourcePairs[0].Relation != "nested_cavity" {
		t.Fatalf("nested pair not flagged: %+v", p.SourcePairs)
	}
}

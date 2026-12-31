package solve

import (
	"math"
	"os"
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

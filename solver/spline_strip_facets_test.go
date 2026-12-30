package solver

import "testing"

func TestSplineStripProducesCompatibleActualFacets(t *testing.T) {
	a := []Vec{{0, 0, 0}, {1, 1, 0}, {2, 1, 0}, {3, 0, 0}}
	b := []Vec{{0, 0, 1}, {1, 1.1, 1}, {2, 1.1, 1}, {3, 0, 1}}
	c := []Vec{{0, 0, 2}, {1, 1.3, 2}, {2, 1.3, 2}, {3, 0, 2}}
	guides := [][]Vec{a, b, c}
	goals := []CurveFacetGoal{{.4, .01}, {.4, .01}, {.4, .01}}
	m, p, e := TessellateSplineStrip(guides, goals, 256, 0)
	if e != nil {
		t.Fatal(e)
	}
	if m.Triangles != 4*p.Segments || len(m.Position)/3 != 3*len(p.Stations) {
		t.Fatal("strip count mismatch")
	}
	for i, r := range p.Rows {
		for j := 1; j < len(r); j++ {
			if norm(sub(r[j], r[j-1])) > goals[i].MaxChord {
				t.Fatal("facet chord exceeded")
			}
			for k := 0; k <= 16; k++ {
				x := p.Stations[j-1] + (p.Stations[j]-p.Stations[j-1])*float64(k)/16
				if chordDistance(spline(guides[i], x), r[j-1], r[j]) > .01000001 {
					t.Fatal("actual fitted curve exceeded deviation")
				}
			}
		}
	}
	if _, _, e := TessellateSplineStrip([][]Vec{a, a}, goals[:2], 256, 0); e == nil {
		t.Fatal("degenerate duplicate guide strip accepted")
	}
}

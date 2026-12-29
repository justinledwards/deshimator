package solver

import "testing"

func TestDetectPlanarRegionsCube(t *testing.T) {
	s, e := Demo("cube")
	if e != nil {
		t.Fatal(e)
	}
	s, _, e = Normalize(s)
	if e != nil {
		t.Fatal(e)
	}
	regions := DetectPlanarRegions(s, .2, .02, .97)
	if len(regions) != 6 {
		t.Fatalf("expected six measured cube planes, got %d", len(regions))
	}
	for _, p := range regions {
		if p.AreaFraction < .16 || p.AreaFraction > .17 {
			t.Fatalf("unexpected measured face area fraction %g", p.AreaFraction)
		}
	}
}

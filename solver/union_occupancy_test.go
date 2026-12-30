package solver

import "testing"

func TestUnionOccupancyRejectsMissingMaterial(t *testing.T) {
	parts := []Scan{testSourceBox(Vec{0, 0, 0}, Vec{4, 4, 4}, false), testSourceBox(Vec{2, 0, 0}, Vec{6, 4, 4}, false)}
	out := testSourceBox(Vec{0, 0, 0}, Vec{6, 4, 4}, false)
	r, e := MeasureUnionOccupancy(parts, out, 64)
	if e != nil {
		t.Fatal(e)
	}
	for _, a := range r.Axes {
		if a.OddRays != 0 || a.XORFraction > 1e-10 || a.SourceVolume < 95.99 || a.SourceVolume > 96.01 {
			t.Fatalf("incorrect union volume %+v", r)
		}
	}
	// Missing material cannot pass merely because a candidate is watertight.
	bad, e := MeasureUnionOccupancy(parts, parts[0], 64)
	if e != nil || bad.BoundsMaxDelta != 2 || bad.Axes[0].XORFraction < .3 {
		t.Fatalf("missed incorrect union %+v %v", bad, e)
	}
}

package solver

import (
	"strings"
	"testing"
)

func joinWitnessBoxes(a, b Scan) Scan {
	n := len(a.Position) / 3
	a.Position = append(a.Position, b.Position...)
	for _, v := range b.Index {
		a.Index = append(a.Index, v+n)
	}
	return a
}
func TestWitnessShellNesting(t *testing.T) {
	a := steppedTestBox(-10, 10, -10, 10, -10, 10, false)
	// Same outward orientation nested inside another outward shell is
	// semantically ambiguous, not automatically a hollow object.
	nested := joinWitnessBoxes(a, steppedTestBox(-3, 3, -3, 3, -3, 3, false))
	if e := ValidateWitnessReference(nested); e == nil || !strings.Contains(e.Error(), "ambiguous shell orientation") {
		t.Fatal(e)
	}
	a = steppedTestBox(-10, 10, -10, 10, -10, 10, false)
	cavity := joinWitnessBoxes(a, steppedTestBox(-3, 3, -3, 3, -3, 3, true))
	if e := ValidateWitnessReference(cavity); e != nil {
		t.Fatal(e)
	}
	island := joinWitnessBoxes(cavity, steppedTestBox(-1, 1, -1, 1, -1, 1, false))
	if e := ValidateWitnessReference(island); e != nil {
		t.Fatal(e)
	}
	a = steppedTestBox(-10, 10, -10, 10, -10, 10, false)
	disjoint := joinWitnessBoxes(a, steppedTestBox(15, 20, 15, 20, 15, 20, false))
	if e := ValidateWitnessReference(disjoint); e != nil {
		t.Fatal(e)
	}
}

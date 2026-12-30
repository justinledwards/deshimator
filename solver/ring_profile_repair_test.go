package solver

import "testing"

func TestCircularRepairDoesNotModifyCleanShape(t *testing.T) {
	s := testSourceBox(Vec{0, 0, 0}, Vec{4, 4, 4}, false)
	if _, _, ok := repairCrossedCircularProfile(s, .1, 1000); ok {
		t.Fatal("clean surface must not be changed")
	}
}

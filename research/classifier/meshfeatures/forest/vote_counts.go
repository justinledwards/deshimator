package forest

import "fmt"

// CountVotes writes one count per class into caller storage, in Classes
// order, and returns the number of trees. No allocations on valid inputs.
func (c *CompactForest) CountVotes(x []float64, dst []uint16) (int, error) {
	if err := c.check(x); err != nil {
		return 0, err
	}
	if len(dst) != len(c.Classes) {
		return 0, fmt.Errorf("expected %d vote counters", len(c.Classes))
	}
	var v [128]uint16
	c.count(x, &v)
	copy(dst, v[:len(dst)])
	return len(c.roots), nil
}

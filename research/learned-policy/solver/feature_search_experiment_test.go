package solver

import "testing"

func TestFeatureHilbertAdjacency(t *testing.T) {
	const side = 8
	points := make([][3]uint32, side*side*side)
	seen := make([]bool, len(points))
	for x := uint32(0); x < side; x++ {
		for y := uint32(0); y < side; y++ {
			for z := uint32(0); z < side; z++ {
				p := [3]uint32{x, y, z}
				k := hilbert3(p, 3)
				if k >= uint64(len(points)) || seen[k] {
					t.Fatalf("invalid index %d", k)
				}
				seen[k] = true
				points[k] = p
			}
		}
	}
	for i := 1; i < len(points); i++ {
		a, b := points[i-1], points[i]
		d := 0
		for j := 0; j < 3; j++ {
			d += max(int(a[j])-int(b[j]), int(b[j])-int(a[j]))
		}
		if d != 1 {
			t.Fatalf("nonadjacent cells %d %v %v", i, a, b)
		}
	}
}

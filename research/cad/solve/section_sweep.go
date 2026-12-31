package solve

import (
	"fmt"
	"math"
	"sort"
)

// sectionBatch measures parallel planes in an arbitrary direction, preserving
// the source edge identities and the original strict-positive half-space
// convention. Each vertex is projected once and each face is assigned only to
// planes it crosses. Unlike repeated section calls it avoids O(faces*planes)
// full scans. The interval-bucketing approach is described by Minetto et al.,
// Computer-Aided Design 92 (2017), pp. 1–10.
// It intentionally does not stitch gaps, fill holes, or invent geometry.
type sectionMeasurement struct {
	Loops  [][]V
	Traces []sectionTrace
	Err    error
	Faces  int // number of intersecting source triangles
}

func sectionBatch(m *mesh, n V, levels []float64) ([]sectionMeasurement, error) {
	return sectionBatchFaces(m, n, levels, nil)
}

// sectionBatchFaces measures just a frozen chart/parent face set, including
// open boundary traces. Faces retain their original mesh indices.
func sectionBatchFaces(m *mesh, n V, levels []float64, selected []int) ([]sectionMeasurement, error) {
	if norm(n) == 0 || math.IsNaN(norm(n)) || math.IsInf(norm(n), 0) {
		return nil, fmt.Errorf("invalid section direction")
	}
	for i, h := range levels {
		if math.IsNaN(h) || math.IsInf(h, 0) || (i > 0 && h < levels[i-1]) {
			return nil, fmt.Errorf("section levels must be finite and sorted")
		}
	}
	result := make([]sectionMeasurement, len(levels))
	if len(levels) == 0 {
		return result, nil
	}
	projected := make([]float64, len(m.Pos)/3)
	for i := range projected {
		projected[i] = dot(point(m, i), n)
	}
	// Preserve triangle iteration order, so edge coordinates and contour
	// construction are identical to independent source sections. Memory
	// scales with the number of actual intersections, not faces*planes.
	buckets := make([][]int, len(levels))
	count := m.Triangles
	if selected != nil {
		count = len(selected)
		for j, face := range selected {
			if face < 0 || face >= m.Triangles || (j > 0 && face <= selected[j-1]) {
				return nil, fmt.Errorf("selected face IDs must be valid, unique and sorted")
			}
		}
	}
	for j := 0; j < count; j++ {
		i := j
		if selected != nil {
			i = selected[j]
		}
		tri := m.Idx[3*i : 3*i+3]
		a, b, c := projected[tri[0]], projected[tri[1]], projected[tri[2]]
		lo, hi := min(a, b, c), max(a, b, c)
		first := sort.SearchFloat64s(levels, lo)
		last := sort.SearchFloat64s(levels, hi)
		for j := first; j < last; j++ {
			buckets[j] = append(buckets[j], i)
		}
	}
	for i, faces := range buckets {
		if len(faces) == 0 {
			continue
		}
		traces, err := sectionTraces(m, n, levels[i], faces, projected)
		result[i] = sectionMeasurement{
			Loops: closedSectionLoops(traces), Traces: traces, Err: err,
			Faces: len(faces),
		}
	}
	return result, nil
}

type sectionEvidence struct {
	Level        float64
	Intersecting int
	Islands      []sectionIsland
	Err          error
}

// measureSections preserves the complete set of material islands and holes
// at every level. Exact-plane seam degeneracies use the existing bounded
// retry; failures remain explicit instead of being mistaken for empty space.
func (p *part) measureSections(n V, levels []float64, eps, flat float64) ([]sectionEvidence, error) {
	raw, err := sectionBatch(p.m, n, levels)
	if err != nil {
		return nil, err
	}
	u, v := basis(n)
	out := make([]sectionEvidence, len(levels))
	for i, h := range levels {
		loops := measuredLoops(raw[i].Loops, n, eps, flat)
		out[i] = sectionEvidence{Level: h, Intersecting: raw[i].Faces}
		if len(loops) == 0 {
			out[i].Islands, out[i].Err = p.sectionIslands(n, h, eps, flat)
		} else {
			out[i].Islands, out[i].Err = classifyIslands(loops, u, v)
		}
	}
	return out, nil
}

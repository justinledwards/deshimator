package solver

import "sort"

// CleanSourceSurface removes duplicate faces and resolves exact seam
// markers. Never discard a nonzero triangle based only on area. Near
// markers require the separate bounded correspondence proof in unfolding.
func CleanSourceSurface(s Scan) Scan {
	stageInc(scCleanSource)
	pos := make([]Vec, len(s.Position)/3)
	for i := range pos {
		pos[i] = seamPoint(s.Position, i)
	}
	faces := make([][3]int, 0, len(s.Index)/3)
	seen := make(map[[3]int]bool, len(s.Index)/3)
	for i := 0; i < len(s.Index); i += 3 {
		f := [3]int(s.Index[i : i+3])
		k := f
		sort.Ints(k[:])
		if !seen[k] {
			seen[k] = true
			faces = append(faces, f)
		}
	}
	faces, _ = sourceRemoveNullFaces(pos, faces, true)
	for pass := 0; pass < 16; pass++ {
		var markers, removed int
		faces, markers, removed = sourceRepairTJunctions(pos, faces, 0, false)
		if markers+removed == 0 {
			break
		}
	}
	q := Scan{Position: s.Position, Index: make([]int, 0, 3*len(faces))}
	for _, f := range faces {
		q.Index = append(q.Index, f[:]...)
	}
	return q
}

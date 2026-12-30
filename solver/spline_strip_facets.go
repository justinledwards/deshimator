package solver

import "fmt"

// TessellateSplineStrip makes an open surface patch from an ordered family of
// measured cubic spline guides. It is a candidate patch generator, not an
// automatic feature detector and not a solid. The cap applies along each
// guide; cross-guide spacing requires separately measured surface bounds.
// Callers replacing a mesh region must preserve/verify its immutable trim
// and held-out source fit before accepting the patch.
func TessellateSplineStrip(guides [][]Vec, goals []CurveFacetGoal, maxSegments, budget int) (Mesh, CurveFacetPlan, error) {
	var m Mesh
	if len(guides) < 2 {
		return m, CurveFacetPlan{}, fmt.Errorf("a strip requires at least two guides")
	}
	p, e := PlanSplineFacets(guides, goals, maxSegments, budget)
	if e != nil {
		return m, CurveFacetPlan{}, e
	}
	n := len(p.Stations)
	for _, r := range p.Rows {
		for _, v := range r {
			m.Position = append(m.Position, v[:]...)
		}
	}
	for i := 0; i+1 < len(p.Rows); i++ {
		for j := 0; j+1 < n; j++ {
			a, b, c, d := i*n+j, i*n+j+1, (i+1)*n+j+1, (i+1)*n+j
			// Deterministic shortest diagonal avoids alternate sliver bias.
			A, B, C, D := seamPoint(m.Position, a), seamPoint(m.Position, b), seamPoint(m.Position, c), seamPoint(m.Position, d)
			if dot(sub(A, C), sub(A, C)) <= dot(sub(B, D), sub(B, D)) {
				m.Index = append(m.Index, a, b, c, a, c, d)
			} else {
				m.Index = append(m.Index, a, b, d, b, c, d)
			}
		}
	}
	m.Vertices = len(m.Position) / 3
	m.Triangles = len(m.Index) / 3
	scaled, ok := assemblyScaledScan(Scan{Position: m.Position, Index: m.Index})
	if !ok {
		return Mesh{}, CurveFacetPlan{}, fmt.Errorf("strip extent invalid")
	}
	t := TopologyOf(scaled.Position, scaled.Index)
	if t.Components != 1 || t.Degenerate != 0 || t.NonManifold != 0 || t.DuplicateFaces != 0 || len(seamPairs(makeTree(m.Position, m.Index), 1, 0)) != 0 {
		return Mesh{}, CurveFacetPlan{}, fmt.Errorf("strip topology or intersections failed")
	}
	return m, p, nil
}

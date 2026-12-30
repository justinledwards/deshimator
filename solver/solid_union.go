package solver

import (
	"fmt"
	"math"
)

// SolidUnionKernel is an explicitly selected backend. The Go driver owns
// partitioning, consent policy, geometry verification and export acceptance.
type SolidUnionKernel func([]Scan) (Mesh, error)
type SolidUnionReport struct {
	InputTriangles, OutputTriangles      int
	InputParts, OutputBoundaryComponents int
	MergedGroups                         [][]int
	Occupancy                            UnionOccupancyReport
	ReverseMax, ReverseP95, Goal         float64
}
type SolidUnionResult struct {
	Mesh   Mesh
	Report SolidUnionReport
}

// MergeOverlappingSolids only groups observed intersecting, individually valid
// positive solids. Touching and nested/cavity ambiguities are refused. This
// is deliberately separate from every automatic repair/reduction path.
func MergeOverlappingSolids(input Scan, kernel SolidUnionKernel) (SolidUnionResult, error) {
	var out SolidUnionResult
	if kernel == nil {
		return out, fmt.Errorf("no Boolean kernel configured")
	}
	preview, e := InspectAssembly(input)
	if e != nil {
		return out, e
	}
	if preview.Overlaps == 0 {
		return out, fmt.Errorf("no intersecting shells to merge")
	}
	if preview.Nested > 0 || preview.Touches > 0 {
		return out, fmt.Errorf("touching or nested shells are ambiguous; keep separate")
	}
	parts, _ := splitAssemblyScans(input)
	parent := make([]int, len(parts))
	for i := range parent {
		parent[i] = i
	}
	var root func(int) int
	root = func(x int) int {
		if parent[x] != x {
			parent[x] = root(parent[x])
		}
		return parent[x]
	}
	for _, p := range preview.Pairs {
		if p.Relation == "intersecting" {
			a, b := root(p.A), root(p.B)
			if a != b {
				parent[max(a, b)] = min(a, b)
			}
		}
	}
	for i, p := range parts {
		m := Mesh{Position: p.Position, Index: p.Index, Vertices: len(p.Position) / 3, Triangles: len(p.Index) / 3}
		if !closedComponentSTL(m, 1) {
			return out, fmt.Errorf("part %d is not a verified positive closed solid", i+1)
		}
	}
	groups := make([][]int, len(parts))
	for i := range parts {
		r := root(i)
		groups[r] = append(groups[r], i)
	}
	var combined Mesh
	rep := &out.Report
	rep.InputParts = len(parts)
	rep.InputTriangles = len(input.Index) / 3
	for _, g := range groups {
		if len(g) == 0 {
			continue
		}
		var m Mesh
		if len(g) > 1 {
			var ins []Scan
			for _, i := range g {
				ins = append(ins, parts[i])
			}
			m, e = kernel(ins)
			if e != nil {
				return SolidUnionResult{}, fmt.Errorf("merge of %v refused: %w", g, e)
			}
			rep.MergedGroups = append(rep.MergedGroups, g)
		} else {
			p := parts[g[0]]
			m = Mesh{Position: p.Position, Index: p.Index, Vertices: len(p.Position) / 3, Triangles: len(p.Index) / 3}
		}
		if err := sourceValidateScan(Scan{Position: m.Position, Index: m.Index}); err != nil {
			return SolidUnionResult{}, err
		}
		shift := len(combined.Position) / 3
		combined.Position = append(combined.Position, m.Position...)
		for _, i := range m.Index {
			combined.Index = append(combined.Index, shift+i)
		}
	}
	combined.Vertices = len(combined.Position) / 3
	combined.Triangles = len(combined.Index) / 3
	_, m := roundTripSourceMesh(combined, CoordinateTransform{Scale: 1})
	t := TopologyOf(m.Position, m.Index)
	if !closedComponentSTL(m, t.Components) {
		return SolidUnionResult{}, fmt.Errorf("union output failed exact stored-STL topology or contact gate")
	}
	r, e := MeasureUnionOccupancy(parts, Scan{Position: m.Position, Index: m.Index}, 128)
	if e != nil {
		return SolidUnionResult{}, e
	}
	extent := IntrinsicExtent(input)
	goal := extent * 1e-6
	if goal <= 0 || !finite(goal) || r.BoundsMaxDelta > goal {
		return SolidUnionResult{}, fmt.Errorf("union changed source bounds")
	}
	for _, a := range r.Axes {
		if a.OddRays != 0 || !finite(a.XORFraction) || a.XORFraction > 1e-6 {
			return SolidUnionResult{}, fmt.Errorf("union failed material occupancy witness")
		}
	}
	// The source contains intentionally buried faces, so forward distance
	// from every old triangle is not a valid comparison. Require the new
	// entire sampled surface to be close to some old surface.
	raw, tr, e := Normalize(input)
	if e != nil {
		return SolidUnionResult{}, e
	}
	nm := m
	nm.Position = append([]float64(nil), m.Position...)
	for i, x := range nm.Position {
		nm.Position[i] = (x - tr.Center[i%3]) / tr.Scale
	}
	d := ValidateDetail(raw, nm, 16000)
	p95, mx := d.ReverseArea.P95*tr.Scale, d.ReverseArea.Max*tr.Scale
	if d.ReverseArea.N == 0 || math.IsNaN(mx) || mx > goal {
		return SolidUnionResult{}, fmt.Errorf("union exterior reverse distance exceeded serialization tolerance")
	}
	rep.Occupancy = r
	rep.ReverseMax = mx
	rep.ReverseP95 = p95
	rep.Goal = goal
	rep.OutputTriangles = m.Triangles
	rep.OutputBoundaryComponents = t.Components
	out.Mesh = m
	return out, nil
}

package solver

import (
	"fmt"
)

// splitAssemblyScans partitions exact-welded vertex components further only
// when manifold-edge islands each form a complete, independently closed shell.
// This handles isolated point/edge contacts without guessing how to reconnect
// arbitrary broken surfaces. Every original face is assigned exactly once.
func splitAssemblyScans(input Scan) ([]Scan, int) {
	vertexParts := SplitConnectedScans(input)
	var out []Scan
	for _, part := range vertexParts {
		// A normal manifold vertex-connected shell cannot hide a separate
		// closed edge island, so avoid constructing a second edge map.
		scaled, ok := assemblyScaledScan(part)
		if ok {
			t := TopologyOf(scaled.Position, scaled.Index)
			f, _ := ManifoldFans(scaled.Index, len(scaled.Position)/3)
			if t.NonManifold == 0 && f == 0 {
				out = append(out, part)
				continue
			}
		}
		islands := closedEdgeIslands(part)
		if len(islands) > 1 {
			out = append(out, islands...)
		} else {
			out = append(out, part)
		}
	}
	return out, len(vertexParts)
}

func closedEdgeIslands(s Scan) []Scan {
	n := len(s.Index) / 3
	if n == 0 {
		return nil
	}
	parent := make([]int, n)
	for i := range parent {
		parent[i] = i
	}
	root := func(i int) int {
		for parent[i] != i {
			parent[i] = parent[parent[i]]
			i = parent[i]
		}
		return i
	}
	edges := make(map[edgeKey][]int)
	for i := 0; i < n; i++ {
		f := s.Index[3*i : 3*i+3]
		for j := 0; j < 3; j++ {
			a, b := f[j], f[(j+1)%3]
			if a == b {
				return nil
			}
			if a > b {
				a, b = b, a
			}
			e := edgeKey{a, b}
			edges[e] = append(edges[e], i)
		}
	}
	for _, f := range edges {
		// Nonmanifold edges are ambiguous separators, not connections. Only
		// accept a split later if each resulting island remains closed.
		if len(f) == 2 {
			a, b := root(f[0]), root(f[1])
			if a > b {
				a, b = b, a
			}
			parent[b] = a
		}
	}
	type group struct {
		scan  Scan
		remap map[int]int
	}
	byRoot := map[int]*group{}
	var groups []*group
	for i := 0; i < n; i++ {
		k := root(i)
		g := byRoot[k]
		if g == nil {
			g = &group{remap: map[int]int{}}
			byRoot[k] = g
			groups = append(groups, g)
		}
		for _, v := range s.Index[3*i : 3*i+3] {
			j, ok := g.remap[v]
			if !ok {
				j = len(g.scan.Position) / 3
				g.remap[v] = j
				g.scan.Position = append(g.scan.Position, s.Position[3*v:3*v+3]...)
			}
			g.scan.Index = append(g.scan.Index, j)
		}
	}
	if len(groups) < 2 {
		return nil
	}
	out := make([]Scan, len(groups))
	for i, g := range groups {
		scaled, ok := assemblyScaledScan(g.scan)
		if !ok {
			return nil
		}
		t := TopologyOf(scaled.Position, scaled.Index)
		f, w := ManifoldFans(scaled.Index, len(scaled.Position)/3)
		if !closedForVolume(t) || t.Components != 1 || f != 0 || w != 0 {
			return nil
		}
		out[i] = g.scan
	}
	return out
}

// assemblyPairRelations evaluates each part as a separate indexed shell,
// rather than welding point contacts back together in the combined STL.
func assemblyPairRelations(parts []Scan) ([]SourceShellPair, error) {
	boxes := make([]Box, len(parts))
	trees := make([]*tree, len(parts))
	extent := 0.
	for i, s := range parts {
		lo, hi, ok := referencedBounds(s.Position, s.Index)
		if !ok {
			return nil, fmt.Errorf("invalid component bounds")
		}
		boxes[i] = Box{Lo: lo, Hi: hi}
		trees[i] = makeTree(s.Position, s.Index)
		for k := range lo {
			extent = max(extent, hi[k]-lo[k])
		}
	}
	eps := max(1e-12, extent*1e-9)
	out := make([]SourceShellPair, 0)
	for i := range parts {
		for j := i + 1; j < len(parts); j++ {
			a, b := boxes[i], boxes[j]
			ta, tb := trees[i], trees[j]
			p := SourceShellPair{A: i, B: j, Relation: "disjoint", MinSeparation: -1, Location: mul(add(mul(add(a.Lo, a.Hi), .5), mul(add(b.Lo, b.Hi), .5)), .5)}
			if overlap(a, b) {
				p.BoundsOverlap = true
				p.Crossings = treePairCrossings(ta, tb)
				if p.Crossings > 0 {
					p.Relation = "intersecting"
					if loc, ok := sourceFirstCrossingBetweenTrees(ta, tb); ok {
						p.Location = loc
					}
				} else if (boxContains(a, b, eps) && sourceAllVerticesInsideTree(parts[j], ta)) || (boxContains(b, a, eps) && sourceAllVerticesInsideTree(parts[i], tb)) {
					p.Relation = "nested_cavity"
				} else {
					sep := sourceMinSurfaceSeparationTrees(ta, tb, eps*100)
					if finite(sep) {
						p.MinSeparation = sep
					}
					if finite(sep) && sep <= eps*100 {
						p.Relation = "touching"
					}
				}
			}
			out = append(out, p)
		}
	}
	return out, nil
}

// assemblyScaledScan normalizes *scale only* for topology diagnostics. Unlike
// Normalize it does not orient shells or weld additional vertices; the final
// STL's winding and exact coordinate identities remain visible.
func assemblyScaledScan(s Scan) (Scan, bool) {
	lo, hi, ok := referencedBounds(s.Position, s.Index)
	if !ok {
		return Scan{}, false
	}
	extent := max(hi[0]-lo[0], hi[1]-lo[1], hi[2]-lo[2])
	if !finite(extent) || extent <= 0 {
		return Scan{}, false
	}
	center := mul(add(lo, hi), .5)
	p := make([]float64, len(s.Position))
	for i, v := range s.Position {
		p[i] = 100 * ((v - center[i%3]) / extent)
		if !finite(p[i]) {
			return Scan{}, false
		}
	}
	return Scan{Position: p, Index: s.Index}, true
}

// PartitionSourceAssembly exposes the production component partition and
// relationship policy without invoking reduction, remeshing, or a Boolean.
// Parts stay in input coordinates, and no original face is discarded.
func PartitionSourceAssembly(input Scan) ([]Scan, int, []SourceShellPair, error) {
	if err := sourceValidateScan(input); err != nil {
		return nil, 0, nil, err
	}
	parts, vertices := splitAssemblyScans(input)
	// Keep the production limit on quadratic pair reporting, but do not
	// impose a face-count cutoff on CAD detection.
	if len(parts) > 256 {
		return parts, vertices, nil, fmt.Errorf("more than 256 parts; pair relationships require review")
	}
	pairs, err := assemblyPairRelations(parts)
	return parts, vertices, pairs, err
}

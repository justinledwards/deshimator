package solver

import (
	"fmt"
	"math"
	"sort"
)

// Reason codes used by deterministic source-topology diagnosis and repair.
const (
	SourceCodeDuplicateVertexPositions = "duplicate_vertex_positions"
	SourceCodeDuplicateFace            = "duplicate_face"
	SourceCodeReversedDuplicateFace    = "reversed_duplicate_face"
	SourceCodeDegenerateFace           = "degenerate_face"
	SourceCodeExactTJunction           = "exact_t_junction"
	SourceCodeNonManifoldEdge          = "non_manifold_edge"
	SourceCodePinchedFan               = "pinched_fan"
	SourceCodeWindingInconsistency     = "winding_inconsistency"
	SourceCodeOpenSheetPreserved       = "open_sheet_preserved"
	SourceCodeOpenBoundaryDefect       = "open_boundary_defect"
	SourceCodeShellIntersecting        = "shell_intersecting"
	SourceCodeShellTouching            = "shell_touching"
	SourceCodeNestedCavity             = "nested_cavity"
	SourceCodeSelfIntersection         = "self_intersection"
	SourceCodeInvertedShell            = "inverted_shell"
	SourceCodeTinyComponentPreserved   = "tiny_component_preserved"
)

const sourceFindingSampleLimit = 16

// sourceFindingOrder fixes the JSON and report ordering independently of map
// iteration order.
var sourceFindingOrder = []string{
	SourceCodeDuplicateVertexPositions,
	SourceCodeDuplicateFace,
	SourceCodeReversedDuplicateFace,
	SourceCodeDegenerateFace,
	SourceCodeExactTJunction,
	SourceCodeNonManifoldEdge,
	SourceCodePinchedFan,
	SourceCodeWindingInconsistency,
	SourceCodeOpenSheetPreserved,
	SourceCodeOpenBoundaryDefect,
	SourceCodeShellIntersecting,
	SourceCodeShellTouching,
	SourceCodeNestedCavity,
	SourceCodeSelfIntersection,
	SourceCodeInvertedShell,
	SourceCodeTinyComponentPreserved,
}

var sourceFindingDetails = map[string]string{
	SourceCodeDuplicateVertexPositions: "exact duplicate vertex positions welded; no epsilon weld",
	SourceCodeDuplicateFace:            "duplicate triangle with the same three vertices and orientation",
	SourceCodeReversedDuplicateFace:    "duplicate triangle with opposite orientation",
	SourceCodeDegenerateFace:           "zero/near-zero-area triangle relative to the referenced surface",
	SourceCodeExactTJunction:           "collinear seam triangle marking an exact T-junction edge split",
	SourceCodeNonManifoldEdge:          "undirected edge with more than two incident face edges",
	SourceCodePinchedFan:               "vertex with multiple disconnected incident face fans",
	SourceCodeWindingInconsistency:     "shared edge traversed in the same direction by two incident faces",
	SourceCodeOpenSheetPreserved:       "intentional planar open surface preserved; no cap or hole fill applied",
	SourceCodeOpenBoundaryDefect:       "unresolved open boundary (small/non-sheet hole or defective boundary); not capped",
	SourceCodeShellIntersecting:        "separate shells intersect (proper triangle crossings); ambiguous topology",
	SourceCodeShellTouching:            "separate shells touch with zero surface separation; ambiguous topology",
	SourceCodeNestedCavity:             "shell nested inside another shell (cavity relation preserved)",
	SourceCodeSelfIntersection:         "proper crossings or illegal contacts within a face island/shell",
	SourceCodeInvertedShell:            "closed shell has negative signed volume and is not a nested cavity",
	SourceCodeTinyComponentPreserved:   "small genuine closed component preserved; never dropped",
}

// SourceFindingSample localizes one occurrence of a finding. IDs are stable
// within the diagnosed mesh and use canonical welded vertex/face indices.
type SourceFindingSample struct {
	ID         string `json:"id"`
	Location   Vec    `json:"location"`
	Face       int    `json:"face,omitempty"`
	FaceB      int    `json:"faceB,omitempty"`
	Vertex     int    `json:"vertex,omitempty"`
	Edge       [2]int `json:"edge,omitempty"`
	Shell      int    `json:"shell,omitempty"`
	OtherShell int    `json:"otherShell,omitempty"`
	Relation   string `json:"relation,omitempty"`
}

// SourceFinding is a deterministic reason code, count and bounded sorted sample
// locations. Supported is true for deliberately preserved conditions (open
// sheets, nested cavities, tiny genuine islands); residual unsupported codes are
// false.
type SourceFinding struct {
	Code      string                `json:"code"`
	Count     int                   `json:"count"`
	Supported bool                  `json:"supported"`
	Detail    string                `json:"detail"`
	Samples   []SourceFindingSample `json:"samples"`
}

type SourceConnectivity struct {
	VertexConnectedComponents      int `json:"vertexConnectedComponents"`
	EdgeConnectedComponents        int `json:"edgeConnectedComponents"`
	OrientedManifoldIslands        int `json:"orientedManifoldIslands"`
	VertexEdgeMismatchComponents   int `json:"vertexEdgeMismatchComponents"`
	EdgeOrientedMismatchComponents int `json:"edgeOrientedMismatchComponents"`
	PinchedFanVertices             int `json:"pinchedFanVertices"`
	WindingInconsistencyEdges      int `json:"windingInconsistencyEdges"`
}

type SourceShell struct {
	ProperCrossings      int      `json:"properCrossings"`
	IllegalContacts      int      `json:"illegalContacts"`
	ConflictLimitReached bool     `json:"conflictLimitReached,omitempty"`
	Index                int      `json:"index"`
	Triangles            int      `json:"triangles"`
	Vertices             int      `json:"vertices"`
	Bounds               Box      `json:"bounds"`
	SurfaceArea          float64  `json:"surfaceArea"`
	SignedVolume         float64  `json:"signedVolume"`
	Topology             Topology `json:"topology"`
	PinchedVertices      int      `json:"pinchedVertices"`
	WindingErrors        int      `json:"windingErrors"`
	SelfCrossings        int      `json:"selfCrossings"`
	BoundaryLoops        int      `json:"boundaryLoops"`
	Classification       string   `json:"classification"`
	ClosedManifold       bool     `json:"closedManifold"`
}

type SourceShellPair struct {
	A             int     `json:"a"`
	B             int     `json:"b"`
	Relation      string  `json:"relation"`
	Crossings     int     `json:"crossings"`
	MinSeparation float64 `json:"minSeparation"`
	BoundsOverlap bool    `json:"boundsOverlap"`
	Location      Vec     `json:"location"`
}

type SourceDiagnosis struct {
	Topology           Topology           `json:"topology"`
	Connectivity       SourceConnectivity `json:"connectivity"`
	Findings           []SourceFinding    `json:"findings"`
	Shells             []SourceShell      `json:"shells"`
	ShellPairs         []SourceShellPair  `json:"shellPairs"`
	FanErrors          int                `json:"fanErrors"`
	WindingErrors      int                `json:"windingErrors"`
	SelfCrossings      int                `json:"selfCrossings"`
	ShellPairCrossings int                `json:"shellPairCrossings"`
	TotalCrossings     int                `json:"totalCrossings"`
	VertexWeldMerged   int                `json:"vertexWeldMerged"`
}

type sourceMergedVertex struct {
	raw int
	loc Vec
}

func sourceFindingSupported(code string) bool {
	switch code {
	case SourceCodeOpenSheetPreserved, SourceCodeNestedCavity, SourceCodeTinyComponentPreserved:
		return true
	}
	return false
}

func sourceValidateScan(s Scan) error {
	if len(s.Position)%3 != 0 || len(s.Index)%3 != 0 || len(s.Position) < 9 || len(s.Index) < 3 {
		return fmt.Errorf("invalid or empty triangle mesh")
	}
	for _, v := range s.Position {
		if !finite(v) {
			return fmt.Errorf("non-finite vertex position")
		}
	}
	n := len(s.Position) / 3
	for _, i := range s.Index {
		if i < 0 || i >= n {
			return fmt.Errorf("triangle index outside mesh")
		}
	}
	return nil
}

// canonicalizeSourceScan welds only exactly equal vertex positions, preserving
// original vertex and triangle order. It never epsilon-welds or moves points.
func canonicalizeSourceScan(s Scan) (Scan, []sourceMergedVertex) {
	lookup := map[Vec]int{}
	remap := make([]int, len(s.Position)/3)
	out := Scan{}
	var merged []sourceMergedVertex
	for i := range remap {
		p := Vec{s.Position[3*i], s.Position[3*i+1], s.Position[3*i+2]}
		j, ok := lookup[p]
		if !ok {
			j = len(out.Position) / 3
			lookup[p] = j
			out.Position = append(out.Position, p[:]...)
		} else {
			merged = append(merged, sourceMergedVertex{raw: i, loc: p})
		}
		remap[i] = j
	}
	out.Index = make([]int, len(s.Index))
	for i, v := range s.Index {
		out.Index[i] = remap[v]
	}
	return out, merged
}

func sourceClip(v []float64) Vec {
	if len(v) < 3 {
		return Vec{}
	}
	return Vec{v[0], v[1], v[2]}
}

func sourceFaceCross(pos []Vec, f [3]int) Vec {
	return cross(sub(pos[f[1]], pos[f[0]]), sub(pos[f[2]], pos[f[0]]))
}

// sourceAreaFloor is the legacy cross-product threshold for a mesh
// normalized to size 100, expressed in the input's squared units.
// Match the independent STL audit and Normalize's longest referenced span.
// This is a quality flag, never sufficient evidence to delete a facet.
func sourceAreaFloor(p []float64, idx []int) float64 {
	lo, hi, ok := referencedBounds(p, idx)
	if !ok {
		return 0
	}
	d := max(hi[0]-lo[0], hi[1]-lo[1], hi[2]-lo[2])
	return 1e-11 * d * d
}

func smallArea(n Vec, floor float64) bool {
	return n == (Vec{}) || norm(n) < floor
}

func sourceFaceDegenerate(pos []Vec, f [3]int, floor float64) bool {
	return smallArea(sourceFaceCross(pos, f), floor)
}

func sourceFaceCentroid(pos []Vec, f [3]int) Vec {
	return mul(add(add(pos[f[0]], pos[f[1]]), pos[f[2]]), 1.0/3.0)
}

func sourceSampleLess(a, b SourceFindingSample) bool {
	for k := 0; k < 3; k++ {
		if a.Location[k] != b.Location[k] {
			return a.Location[k] < b.Location[k]
		}
	}
	if a.ID != b.ID {
		return a.ID < b.ID
	}
	if a.Face != b.Face {
		return a.Face < b.Face
	}
	if a.Vertex != b.Vertex {
		return a.Vertex < b.Vertex
	}
	if a.Shell != b.Shell {
		return a.Shell < b.Shell
	}
	return a.OtherShell < b.OtherShell
}

// boundedSamples retains the lexicographically smallest deterministic sample
// locations up to a fixed cap, independent of the order occurrences are added.
type boundedSamples struct {
	limit int
	list  []SourceFindingSample
}

func newBoundedSamples(limit int) *boundedSamples {
	if limit <= 0 {
		limit = sourceFindingSampleLimit
	}
	return &boundedSamples{limit: limit}
}

func (b *boundedSamples) add(s SourceFindingSample) {
	if len(b.list) < b.limit {
		b.list = append(b.list, s)
		return
	}
	worst := 0
	for i := 1; i < len(b.list); i++ {
		if sourceSampleLess(b.list[worst], b.list[i]) {
			worst = i
		}
	}
	if sourceSampleLess(s, b.list[worst]) {
		b.list[worst] = s
	}
}

func (b *boundedSamples) sorted() []SourceFindingSample {
	out := append([]SourceFindingSample(nil), b.list...)
	sort.Slice(out, func(i, j int) bool { return sourceSampleLess(out[i], out[j]) })
	if out == nil {
		out = []SourceFindingSample{}
	}
	return out
}

type sourceFindingAccum struct {
	count   int
	samples *boundedSamples
}

type sourceFindingBuilder struct {
	acc map[string]*sourceFindingAccum
}

func newSourceFindingBuilder() *sourceFindingBuilder {
	return &sourceFindingBuilder{acc: map[string]*sourceFindingAccum{}}
}

func (b *sourceFindingBuilder) add(code string, n int, s SourceFindingSample) {
	if n <= 0 {
		return
	}
	a := b.acc[code]
	if a == nil {
		a = &sourceFindingAccum{samples: newBoundedSamples(sourceFindingSampleLimit)}
		b.acc[code] = a
	}
	a.count += n
	a.samples.add(s)
}

func (b *sourceFindingBuilder) addSamples(code string, n int, samples []SourceFindingSample) {
	if n <= 0 {
		return
	}
	a := b.acc[code]
	if a == nil {
		a = &sourceFindingAccum{samples: newBoundedSamples(sourceFindingSampleLimit)}
		b.acc[code] = a
	}
	a.count += n
	for _, s := range samples {
		a.samples.add(s)
	}
}

func (b *sourceFindingBuilder) finalize() []SourceFinding {
	out := make([]SourceFinding, 0, len(b.acc))
	for _, code := range sourceFindingOrder {
		a := b.acc[code]
		if a == nil || a.count == 0 {
			continue
		}
		out = append(out, SourceFinding{
			Code:      code,
			Count:     a.count,
			Supported: sourceFindingSupported(code),
			Detail:    sourceFindingDetails[code],
			Samples:   a.samples.sorted(),
		})
	}
	return out
}

// DiagnoseSourceTopology inspects an input mesh without changing geometry.
// Exact duplicate vertex positions are welded for connectivity analysis only;
// topology/findings are otherwise reported on the canonical welded view.
func DiagnoseSourceTopology(input Scan) (SourceDiagnosis, error) {
	if err := sourceValidateScan(input); err != nil {
		return SourceDiagnosis{}, err
	}
	welded, merged := canonicalizeSourceScan(input)
	d := diagnoseCanonicalSource(welded, merged)
	return d, nil
}

func diagnoseCanonicalSource(s Scan, merged []sourceMergedVertex) SourceDiagnosis {
	stageInc(scSourceDiagnose)
	sourceWorkingSetBoundary()
	pos := make([]Vec, len(s.Position)/3)
	for i := range pos {
		pos[i] = Vec{s.Position[3*i], s.Position[3*i+1], s.Position[3*i+2]}
	}
	nf := len(s.Index) / 3
	faces := make([][3]int, nf)
	for i := range faces {
		faces[i] = [3]int{s.Index[3*i], s.Index[3*i+1], s.Index[3*i+2]}
	}
	d := SourceDiagnosis{
		Topology:         TopologyOf(s.Position, s.Index),
		VertexWeldMerged: len(merged),
	}
	fb := newSourceFindingBuilder()
	if len(merged) > 0 {
		for _, m := range merged {
			fb.add(SourceCodeDuplicateVertexPositions, 1, SourceFindingSample{
				ID:       fmt.Sprintf("duplicate-vertex-position:%d", m.raw),
				Location: m.loc,
				Vertex:   m.raw,
			})
		}
	}

	// Edge incidences are stored in deterministic face/edge order.
	edgeInc := make(map[edgeKey][]sourceEdgeInc, nf*3)
	for fi, f := range faces {
		for j := 0; j < 3; j++ {
			a, b := f[j], f[(j+1)%3]
			k := edge(a, b)
			edgeInc[k] = append(edgeInc[k], sourceEdgeInc{face: fi, a: a, b: b})
		}
	}

	// Duplicate and reversed-duplicate faces, grouped by undirected vertex key.
	type faceGroup struct {
		key   [3]int
		faces []int
	}
	groupsByKey := map[[3]int]int{}
	groups := make([]faceGroup, 0)
	for fi, f := range faces {
		k := [3]int{f[0], f[1], f[2]}
		sort.Ints(k[:])
		gi, ok := groupsByKey[k]
		if !ok {
			gi = len(groups)
			groupsByKey[k] = gi
			groups = append(groups, faceGroup{key: k})
		}
		groups[gi].faces = append(groups[gi].faces, fi)
	}
	faceCycle := func(f [3]int) [3]int {
		a, b, c := f[0], f[1], f[2]
		// rotate so the smallest vertex id is first, preserving cyclic order
		if b < a && b <= c {
			a, b, c = f[1], f[2], f[0]
		} else if c < a && c < b {
			a, b, c = f[2], f[0], f[1]
		}
		return [3]int{a, b, c}
	}
	for _, g := range groups {
		if len(g.faces) <= 1 {
			continue
		}
		first := g.faces[0]
		firstCycle := faceCycle(faces[first])
		for _, fi := range g.faces[1:] {
			fb.add(SourceCodeDuplicateFace, 1, SourceFindingSample{
				ID:       fmt.Sprintf("face:%d", fi),
				Location: sourceFaceCentroid(pos, faces[fi]),
				Face:     fi,
			})
			if faceCycle(faces[fi]) != firstCycle {
				fb.add(SourceCodeReversedDuplicateFace, 1, SourceFindingSample{
					ID:       fmt.Sprintf("face:%d", fi),
					Location: sourceFaceCentroid(pos, faces[fi]),
					Face:     fi,
				})
			}
		}
	}

	// Degenerate faces and exact T-junction seam markers.
	areaFloor := sourceAreaFloor(s.Position, s.Index)
	degFlags := make([]bool, nf)
	for fi, f := range faces {
		if !sourceFaceDegenerate(pos, f, areaFloor) {
			continue
		}
		degFlags[fi] = true
		fb.add(SourceCodeDegenerateFace, 1, SourceFindingSample{
			ID:       fmt.Sprintf("face:%d", fi),
			Location: sourceFaceCentroid(pos, f),
			Face:     fi,
		})
	}
	for fi, f := range faces {
		if !degFlags[fi] {
			continue
		}
		m, ok := sourceTJunctionCandidate(pos, f, fi, edgeInc, degFlags)
		if !ok {
			continue
		}
		fb.add(SourceCodeExactTJunction, 1, SourceFindingSample{
			ID:       fmt.Sprintf("tjunction:%d:%d:%d:%d", fi, m.u, m.w, m.v),
			Location: pos[m.w],
			Face:     fi,
			Vertex:   m.w,
			Edge:     [2]int{min(m.u, m.v), max(m.u, m.v)},
		})
	}

	// Non-manifold edges.
	for k, inc := range edgeInc {
		if len(inc) <= 2 {
			continue
		}
		loc := mul(add(pos[k[0]], pos[k[1]]), .5)
		faceID := -1
		if len(inc) > 0 {
			faceID = inc[0].face
		}
		fb.add(SourceCodeNonManifoldEdge, 1, SourceFindingSample{
			ID:       fmt.Sprintf("edge:%d:%d", k[0], k[1]),
			Location: loc,
			Face:     faceID,
			Edge:     [2]int{k[0], k[1]},
		})
	}

	// Fan and winding diagnostics localized with the same semantics as
	// ManifoldFans (shared 2-incidence edge corners union vertex fans).
	fans, fanSamples, winding, windingSamples := sourceLocalizeFansAndWinding(s.Index, pos)
	d.FanErrors = fans
	d.WindingErrors = winding
	fb.addSamples(SourceCodePinchedFan, fans, fanSamples)
	fb.addSamples(SourceCodeWindingInconsistency, winding, windingSamples)

	// Face connectivity: vertex-connected, edge-connected, and correctly
	// oriented manifold islands.
	conn, mismatchV, mismatchE := sourceConnectivity(faces, edgeInc)
	conn.PinchedFanVertices = fans
	conn.WindingInconsistencyEdges = winding
	conn.VertexEdgeMismatchComponents = mismatchV
	conn.EdgeOrientedMismatchComponents = mismatchE
	d.Connectivity = conn

	// Shell analysis in deterministic first-triangle order.
	sourceWorkingSetBoundary()
	comps := splitConnectedScansCanonical(s)
	d.Shells = make([]SourceShell, 0, len(comps))
	type shellLocal struct {
		scan   Scan
		bounds Box
	}
	locals := make([]shellLocal, len(comps))
	shellTrees := make([]*tree, len(comps))
	for i, c := range comps {
		t := TopologyOf(c.Position, c.Index)
		cf, cw := ManifoldFans(c.Index, len(c.Position)/3)
		lo, hi, ok := referencedBounds(c.Position, c.Index)
		box := Box{}
		if ok {
			box = Box{Lo: lo, Hi: hi}
		}
		vol, area := signedVolumeArea(c.Position, c.Index)
		if !finite(vol) {
			vol = 0
		}
		if !finite(area) {
			area = 0
		}
		ctree := makeTree(c.Position, c.Index)
		shellTrees[i] = ctree
		// Classify proper intersections and illegal contact on the original
		// coordinates, with exact predicate fallback. Bound the diagnostic
		// list even for densely overlapping or repeated surfaces.
		var collapsed []bool
		if t.Degenerate > 0 {
			collapsed = make([]bool, len(ctree.t))
			for fi, f := range ctree.t {
				collapsed[fi] = seamCross(f) == (Vec{}) && sourceCollinear(f.a, f.b, f.c)
			}
		}
		conflicts := seamPairsExcept(ctree, seamPairLimit+1, 0, collapsed)
		self := len(conflicts)
		proper := 0
		for _, hit := range conflicts {
			if hit.Kind == "crossing" {
				proper++
			}
		}
		loops := 0
		class := "defective"
		closed := false
		if t.Triangles > 0 && area > 0 {
			if t.Boundary > 0 {
				loops = sourceBoundaryLoopCount(c)
				if sourceComponentPlanar(c) && t.NonManifold == 0 && t.Degenerate == 0 && t.DuplicateFaces == 0 && cf == 0 && cw == 0 {
					class = "open_sheet"
				} else {
					class = "open_boundary"
				}
			} else if t.NonManifold == 0 && t.Degenerate == 0 && t.DuplicateFaces == 0 && cf == 0 && cw == 0 && t.Components == 1 {
				class = "closed_manifold"
				closed = self == 0 && vol != 0
			}
		} else {
			class = "degenerate_only"
		}
		d.Shells = append(d.Shells, SourceShell{
			Index:           i,
			Triangles:       t.Triangles,
			Vertices:        t.Vertices,
			Bounds:          box,
			SurfaceArea:     area,
			SignedVolume:    vol,
			Topology:        t,
			PinchedVertices: cf,
			WindingErrors:   cw,
			SelfCrossings:   self, ProperCrossings: proper, IllegalContacts: self - proper, ConflictLimitReached: self > seamPairLimit,
			BoundaryLoops:  loops,
			Classification: class,
			ClosedManifold: closed,
		})
		locals[i] = shellLocal{scan: c, bounds: box}
		d.SelfCrossings += self
		if self > 0 {
			var samples []SourceFindingSample
			for _, hit := range conflicts[:min(len(conflicts), sourceFindingSampleLimit)] {
				a, b := ctree.t[hit.A], ctree.t[hit.B]
				samples = append(samples, SourceFindingSample{
					ID:       fmt.Sprintf("self-intersection:%d:%d:%d", i, hit.A, hit.B),
					Location: mul(add(a.center, b.center), .5), Shell: i, Relation: hit.Kind, Face: hit.A, FaceB: hit.B,
				})
			}
			fb.addSamples(SourceCodeSelfIntersection, self, samples)
		}
		if class == "open_sheet" {
			edges := sourceBoundaryEdgeSamples(c, i, "open-sheet-boundary")
			if len(edges) == 0 {
				edges = []SourceFindingSample{{ID: fmt.Sprintf("open-sheet:%d", i), Location: mul(add(box.Lo, box.Hi), .5), Shell: i}}
			}
			fb.addSamples(SourceCodeOpenSheetPreserved, t.Boundary, edges)
		} else if class == "open_boundary" {
			edges := sourceBoundaryEdgeSamples(c, i, "open-boundary")
			if len(edges) == 0 {
				edges = []SourceFindingSample{{ID: fmt.Sprintf("open-boundary:%d", i), Location: mul(add(box.Lo, box.Hi), .5), Shell: i}}
			}
			fb.addSamples(SourceCodeOpenBoundaryDefect, t.Boundary, edges)
		}
	}

	// Global extent for tolerances and tiny-debris classification.
	extent := 0.
	for _, sh := range d.Shells {
		for k := 0; k < 3; k++ {
			extent = max(extent, sh.Bounds.Hi[k]-sh.Bounds.Lo[k])
		}
	}
	eps := extent * 1e-9

	// Shell pair relations.
	d.ShellPairs = make([]SourceShellPair, 0)
	nestedInner := map[int]bool{}
	if len(locals) > 1 {
		for i := 0; i < len(locals); i++ {
			for j := i + 1; j < len(locals); j++ {
				ci, cj := locals[i], locals[j]
				pair := SourceShellPair{
					A:             i,
					B:             j,
					Relation:      "disjoint",
					MinSeparation: -1,
					Location:      mul(add(mul(add(ci.bounds.Lo, ci.bounds.Hi), .5), mul(add(cj.bounds.Lo, cj.bounds.Hi), .5)), .5),
				}
				if !overlap(ci.bounds, cj.bounds) {
					d.ShellPairs = append(d.ShellPairs, pair)
					continue
				}
				pair.BoundsOverlap = true
				ti, tj := shellTrees[i], shellTrees[j]
				cross := treePairCrossings(ti, tj)
				pair.Crossings = cross
				d.ShellPairCrossings += cross
				if cross > 0 {
					pair.Relation = "intersecting"
					if loc, ok := sourceFirstCrossingBetweenTrees(ti, tj); ok {
						pair.Location = loc
					}
					fb.add(SourceCodeShellIntersecting, 1, SourceFindingSample{
						ID:         fmt.Sprintf("pair:%d:%d", i, j),
						Location:   pair.Location,
						Shell:      i,
						OtherShell: j,
						Relation:   "intersecting",
					})
					d.ShellPairs = append(d.ShellPairs, pair)
					continue
				}
				nested := false
				inner := -1
				if boxContains(ci.bounds, cj.bounds, eps) && sourceAllVerticesInsideTree(cj.scan, ti) {
					nested = true
					inner = j
				} else if boxContains(cj.bounds, ci.bounds, eps) && sourceAllVerticesInsideTree(ci.scan, tj) {
					nested = true
					inner = i
				}
				if nested && d.Shells[inner].Classification != "degenerate_only" {
					pair.Relation = "nested_cavity"
					nestedInner[inner] = true
					innerBox := locals[inner].bounds
					pair.Location = mul(add(innerBox.Lo, innerBox.Hi), .5)
					fb.add(SourceCodeNestedCavity, 1, SourceFindingSample{
						ID:         fmt.Sprintf("pair:%d:%d", i, j),
						Location:   pair.Location,
						Shell:      inner,
						OtherShell: i + j - inner,
						Relation:   "nested_cavity",
					})
					d.ShellPairs = append(d.ShellPairs, pair)
					continue
				}
				sep := sourceMinSurfaceSeparationTrees(ti, tj, eps*100)
				if finite(sep) {
					pair.MinSeparation = sep
				}
				if finite(sep) && sep <= eps*100 {
					pair.Relation = "touching"
					pair.Location = sourceClosestLocationTrees(ci.scan, cj.scan, ti, tj)
					fb.add(SourceCodeShellTouching, 1, SourceFindingSample{
						ID:         fmt.Sprintf("pair:%d:%d", i, j),
						Location:   pair.Location,
						Shell:      i,
						OtherShell: j,
						Relation:   "touching",
					})
				}
				d.ShellPairs = append(d.ShellPairs, pair)
			}
		}
	}

	// Inverted closed shells (negative signed volume not explained by nesting).
	for _, sh := range d.Shells {
		if sh.Classification == "closed_manifold" && sh.SignedVolume < 0 && !nestedInner[sh.Index] {
			fb.add(SourceCodeInvertedShell, 1, SourceFindingSample{
				ID:       fmt.Sprintf("shell:%d", sh.Index),
				Location: mul(add(sh.Bounds.Lo, sh.Bounds.Hi), .5),
				Shell:    sh.Index,
			})
		}
	}
	// Small genuine closed components are reported as preserved, never removed.
	if len(d.Shells) > 1 && extent > 0 {
		for _, sh := range d.Shells {
			if !sh.ClosedManifold {
				continue
			}
			span := 0.
			for k := 0; k < 3; k++ {
				span = max(span, sh.Bounds.Hi[k]-sh.Bounds.Lo[k])
			}
			if span > 0 && span <= extent*0.05 {
				fb.add(SourceCodeTinyComponentPreserved, 1, SourceFindingSample{
					ID:       fmt.Sprintf("shell:%d", sh.Index),
					Location: mul(add(sh.Bounds.Lo, sh.Bounds.Hi), .5),
					Shell:    sh.Index,
				})
			}
		}
	}
	d.TotalCrossings = d.SelfCrossings + d.ShellPairCrossings
	d.Findings = fb.finalize()
	return d
}

type sourceTJunction struct {
	u, v, w int
	edgeKey edgeKey
}

type sourceEdgeInc struct {
	face int
	a, b int // directed edge endpoints
}

// Exact collinearity is needed before discarding a triangle. The
// float64 cross alone can lose a small offset on widely spaced floats.
func sourceCollinear(a, b, c Vec) bool {
	if a == b || b == c || c == a {
		return true
	}
	for i := range 3 {
		if seamOrient(a, b, c, i, (i+1)%3) != 0 {
			return false
		}
	}
	return true
}

// A marker proposes one diagonal swap. An approximate marker must
// project well inside the edge with altitude below one percent of
// its shorter side. Only unfolding may consider such a proposal.
func sourceMarker(pos []Vec, f [3]int, bounded bool) (sourceTJunction, bool) {
	if f[0] == f[1] || f[1] == f[2] || f[2] == f[0] {
		return sourceTJunction{}, false
	}
	m := sourceTJunction{}
	best := 0.
	for j, u := range f {
		v, w := f[(j+1)%3], f[(j+2)%3]
		e := sub(pos[v], pos[u])
		if l := dot(e, e); l > best {
			m = sourceTJunction{u, v, w, edge(u, v)}
			best = l
		}
	}
	if best == 0 {
		return sourceTJunction{}, false
	}
	u, v, w := pos[m.u], pos[m.v], pos[m.w]
	if !bounded && !sourceCollinear(u, v, w) {
		return sourceTJunction{}, false
	}
	e, x := sub(v, u), sub(w, u)
	t := dot(x, e) / best
	if !(t > 0 && t < 1) || norm(sub(x, mul(e, t))) > .01*min(norm(x), norm(sub(w, v))) {
		return sourceTJunction{}, false
	}
	return m, true
}

func sourceTJunctionCandidate(pos []Vec, f [3]int, fi int, edgeInc map[edgeKey][]sourceEdgeInc, degFlags []bool) (sourceTJunction, bool) {
	m, ok := sourceMarker(pos, f, false)
	if !ok {
		return sourceTJunction{}, false
	}
	inc := edgeInc[m.edgeKey]
	if len(inc) != 2 {
		return sourceTJunction{}, false
	}
	other := inc[0].face + inc[1].face - fi
	return m, other != fi && !degFlags[other]
}

func sourceBoundaryLoopCount(s Scan) int {
	inc := map[edgeKey]int{}
	for i := 0; i < len(s.Index); i += 3 {
		a, b, c := s.Index[i], s.Index[i+1], s.Index[i+2]
		for _, e := range [3]edgeKey{edge(a, b), edge(b, c), edge(c, a)} {
			inc[e]++
		}
	}
	var bnd []edgeKey
	for e, n := range inc {
		if n == 1 {
			bnd = append(bnd, e)
		}
	}
	if len(bnd) == 0 {
		return 0
	}
	sort.Slice(bnd, func(i, j int) bool {
		if bnd[i][0] != bnd[j][0] {
			return bnd[i][0] < bnd[j][0]
		}
		return bnd[i][1] < bnd[j][1]
	})
	adj := map[int][]int{}
	for _, e := range bnd {
		adj[e[0]] = append(adj[e[0]], e[1])
		adj[e[1]] = append(adj[e[1]], e[0])
	}
	verts := make([]int, 0, len(adj))
	for v := range adj {
		verts = append(verts, v)
	}
	sort.Ints(verts)
	seen := map[int]bool{}
	loops := 0
	for _, start := range verts {
		if seen[start] {
			continue
		}
		loops++
		stack := []int{start}
		seen[start] = true
		for len(stack) > 0 {
			v := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			for _, n := range adj[v] {
				if !seen[n] {
					seen[n] = true
					stack = append(stack, n)
				}
			}
		}
	}
	return loops
}

func sourceComponentPlanar(s Scan) bool {
	var sum Vec
	total := 0.
	for i := 0; i < len(s.Index); i += 3 {
		a, b, c := s.Index[i], s.Index[i+1], s.Index[i+2]
		pa, pb, pc := Vec{s.Position[3*a], s.Position[3*a+1], s.Position[3*a+2]}, Vec{s.Position[3*b], s.Position[3*b+1], s.Position[3*b+2]}, Vec{s.Position[3*c], s.Position[3*c+1], s.Position[3*c+2]}
		cr := cross(sub(pb, pa), sub(pc, pa))
		n := norm(cr)
		if n == 0 {
			continue
		}
		sum = add(sum, cr)
		total += n
	}
	if total <= 0 {
		return false
	}
	return norm(sum) >= total*(1-1e-9)
}

func sourceBoundaryEdgeSamples(s Scan, shell int, prefix string) []SourceFindingSample {
	inc := map[edgeKey]int{}
	for i := 0; i < len(s.Index); i += 3 {
		a, b, c := s.Index[i], s.Index[i+1], s.Index[i+2]
		for _, e := range [3]edgeKey{edge(a, b), edge(b, c), edge(c, a)} {
			inc[e]++
		}
	}
	keys := make([]edgeKey, 0)
	for e, n := range inc {
		if n == 1 {
			keys = append(keys, e)
		}
	}
	sort.Slice(keys, func(i, j int) bool {
		if keys[i][0] != keys[j][0] {
			return keys[i][0] < keys[j][0]
		}
		return keys[i][1] < keys[j][1]
	})
	out := make([]SourceFindingSample, 0, len(keys))
	p := func(id int) Vec {
		return Vec{s.Position[3*id], s.Position[3*id+1], s.Position[3*id+2]}
	}
	for _, e := range keys {
		out = append(out, SourceFindingSample{
			ID:       fmt.Sprintf("%s:%d:%d:%d", prefix, shell, e[0], e[1]),
			Location: mul(add(p(e[0]), p(e[1])), .5),
			Shell:    shell,
			Edge:     [2]int{e[0], e[1]},
		})
	}
	return out
}

// sourceLocalizeFansAndWinding mirrors ManifoldFans counts while recording the
// exact vertex and shared-edge locations.
func sourceLocalizeFansAndWinding(idx []int, pos []Vec) (fans int, fanSamples []SourceFindingSample, winding int, windingSamples []SourceFindingSample) {
	type entry struct {
		a, b  int
		count int
	}
	edges := make(map[edgeKey]entry, len(idx))
	parent := make([]int, len(idx))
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
	join := func(a, b int) { parent[root(a)] = root(b) }
	fanSet := newBoundedSamples(sourceFindingSampleLimit)
	windSet := newBoundedSamples(sourceFindingSampleLimit)
	for f := 0; f < len(idx); f += 3 {
		for j := 0; j < 3; j++ {
			a, b := f+j, f+(j+1)%3
			k := edge(idx[a], idx[b])
			prev, ok := edges[k]
			if !ok {
				edges[k] = entry{a, b, 1}
				continue
			}
			if prev.count == 1 {
				if idx[prev.a] == idx[a] {
					winding++
					pa, pb := idx[prev.a], idx[prev.b]
					loc := mul(add(pos[pa], pos[pb]), .5)
					windSet.add(SourceFindingSample{
						ID:       fmt.Sprintf("edge:%d:%d", min(pa, pb), max(pa, pb)),
						Location: loc,
						Edge:     [2]int{min(pa, pb), max(pa, pb)},
					})
					join(prev.a, a)
					join(prev.b, b)
				} else {
					join(prev.a, b)
					join(prev.b, a)
				}
			}
			prev.count++
			edges[k] = prev
		}
	}
	first := make([]int, len(pos))
	for i := range first {
		first[i] = -1
	}
	bad := make([]bool, len(pos))
	for i, v := range idx {
		r := root(i)
		if first[v] < 0 {
			first[v] = r
		} else if first[v] != r && !bad[v] {
			bad[v] = true
			fans++
			fanSet.add(SourceFindingSample{
				ID:       fmt.Sprintf("vertex:%d", v),
				Location: pos[v],
				Vertex:   v,
			})
		}
	}
	return fans, fanSet.sorted(), winding, windSet.sorted()
}

func sourceConnectivity(faces [][3]int, edgeInc map[edgeKey][]sourceEdgeInc) (SourceConnectivity, int, int) {
	nf := len(faces)
	parentV := make([]int, nf)
	parentE := make([]int, nf)
	parentO := make([]int, nf)
	for i := 0; i < nf; i++ {
		parentV[i], parentE[i], parentO[i] = i, i, i
	}
	find := func(p []int, x int) int {
		for p[x] != x {
			p[x] = p[p[x]]
			x = p[x]
		}
		return x
	}
	union := func(p []int, a, b int) {
		ra, rb := find(p, a), find(p, b)
		if ra != rb {
			p[rb] = ra
		}
	}
	firstVertex := map[int]int{}
	firstEdge := map[edgeKey]int{}
	for fi, f := range faces {
		for _, v := range f {
			if first, ok := firstVertex[v]; ok {
				union(parentV, first, fi)
			} else {
				firstVertex[v] = fi
			}
		}
		for j := 0; j < 3; j++ {
			a, b := f[j], f[(j+1)%3]
			k := edge(a, b)
			if first, ok := firstEdge[k]; ok {
				union(parentE, first, fi)
			} else {
				firstEdge[k] = fi
			}
		}
	}
	for _, inc := range edgeInc {
		if len(inc) != 2 || inc[0].face == inc[1].face {
			continue
		}
		if inc[0].a == inc[1].b && inc[0].b == inc[1].a {
			union(parentO, inc[0].face, inc[1].face)
		}
	}
	compCount := func(p []int) int {
		seen := map[int]bool{}
		for i := 0; i < nf; i++ {
			seen[find(p, i)] = true
		}
		return len(seen)
	}
	vc, ec, oc := compCount(parentV), compCount(parentE), compCount(parentO)
	// Mismatch component counts: vertex components split by edge adjacency,
	// edge components split by correctly-oriented manifold adjacency.
	vertexGroups := map[int]map[int]bool{}
	edgeGroups := map[int]map[int]bool{}
	for fi := 0; fi < nf; fi++ {
		vr := find(parentV, fi)
		er := find(parentE, fi)
		or := find(parentO, fi)
		if vertexGroups[vr] == nil {
			vertexGroups[vr] = map[int]bool{}
		}
		vertexGroups[vr][er] = true
		if edgeGroups[er] == nil {
			edgeGroups[er] = map[int]bool{}
		}
		edgeGroups[er][or] = true
	}
	mismatchV, mismatchE := 0, 0
	for _, m := range vertexGroups {
		if len(m) > 1 {
			mismatchV++
		}
	}
	for _, m := range edgeGroups {
		if len(m) > 1 {
			mismatchE++
		}
	}
	return SourceConnectivity{
		VertexConnectedComponents: vc,
		EdgeConnectedComponents:   ec,
		OrientedManifoldIslands:   oc,
	}, mismatchV, mismatchE
}

func sourceFirstCrossingBetween(a, b Scan) (Vec, bool) {
	return sourceFirstCrossingBetweenTrees(makeTree(a.Position, a.Index), makeTree(b.Position, b.Index))
}

func sourceFirstCrossingBetweenTrees(ta, tb *tree) (Vec, bool) {
	if ta == nil || tb == nil || ta.root == nil || tb.root == nil {
		return Vec{}, false
	}
	var found bool
	var loc Vec
	var walk func(na *node, nb *node)
	walk = func(na, nb *node) {
		if found || na == nil || nb == nil || !overlap(na.box, nb.box) {
			return
		}
		if na.left == nil && nb.left == nil {
			for _, i := range na.triangles {
				x := ta.t[i]
				for _, j := range nb.triangles {
					y := tb.t[j]
					if !overlap(x.box, y.box) {
						continue
					}
					if segmentTriangle(x.a, x.b, y) || segmentTriangle(x.b, x.c, y) || segmentTriangle(x.c, x.a, y) ||
						segmentTriangle(y.a, y.b, x) || segmentTriangle(y.b, y.c, x) || segmentTriangle(y.c, y.a, x) {
						found = true
						loc = mul(add(x.center, y.center), .5)
						return
					}
				}
			}
			return
		}
		if na.left == nil {
			walk(na, nb.left)
			walk(na, nb.right)
			return
		}
		if nb.left == nil {
			walk(na.left, nb)
			walk(na.right, nb)
			return
		}
		walk(na.left, nb.left)
		walk(na.left, nb.right)
		walk(na.right, nb.left)
		walk(na.right, nb.right)
	}
	walk(ta.root, tb.root)
	return loc, found
}

func sourceAllVerticesInsideTree(inner Scan, outer *tree) bool {
	for i := 0; i < len(inner.Position)/3; i++ {
		p := Vec{inner.Position[3*i], inner.Position[3*i+1], inner.Position[3*i+2]}
		if !pointInsideTree(outer, p) {
			return false
		}
	}
	return true
}

func sourceClosestLocation(a, b Scan) Vec {
	return sourceClosestLocationTrees(a, b, makeTree(a.Position, a.Index), makeTree(b.Position, b.Index))
}

func sourceClosestLocationTrees(a, b Scan, ta, tb *tree) Vec {
	best := math.Inf(1)
	loc := Vec{}
	for i := 0; i < len(a.Position)/3; i++ {
		p := Vec{a.Position[3*i], a.Position[3*i+1], a.Position[3*i+2]}
		d := tb.distance(p)
		if d < best {
			best = d
			loc = p
		}
	}
	for i := 0; i < len(b.Position)/3; i++ {
		p := Vec{b.Position[3*i], b.Position[3*i+1], b.Position[3*i+2]}
		d := ta.distance(p)
		if d < best {
			best = d
			loc = p
		}
	}
	return loc
}

func sourceBoxDistanceSq(a, b Box) float64 {
	d := 0.0
	for k := 0; k < 3; k++ {
		v := max(a.Lo[k]-b.Hi[k], b.Lo[k]-a.Hi[k], 0.0)
		d += v * v
	}
	return d
}

func sourceClamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func sourceSegSegDistanceSq(p1, q1, p2, q2 Vec) float64 {
	d1 := sub(q1, p1)
	d2 := sub(q2, p2)
	r := sub(p1, p2)
	a := dot(d1, d1)
	e := dot(d2, d2)
	f := dot(d2, r)
	s, t := 0.0, 0.0
	if a == 0 && e == 0 {
		return dot(r, r)
	}
	if a == 0 {
		t = sourceClamp01(f / e)
	} else {
		c := dot(d1, r)
		if e == 0 {
			s = sourceClamp01(-c / a)
		} else {
			b := dot(d1, d2)
			denom := a*e - b*b
			if denom != 0 {
				s = sourceClamp01((b*f - c*e) / denom)
			}
			t = (b*s + f) / e
			if t < 0 {
				t = 0
				s = sourceClamp01(-c / a)
			} else if t > 1 {
				t = 1
				s = sourceClamp01((b - c) / a)
			}
		}
	}
	c1 := add(p1, mul(d1, s))
	c2 := add(p2, mul(d2, t))
	d := sub(c1, c2)
	return dot(d, d)
}

func sourceTriTriDistanceSq(x, y tri) float64 {
	stageInc(scTriTriDist)
	best := triDistance(x.a, y)
	best = min(best, triDistance(x.b, y), triDistance(x.c, y))
	best = min(best, triDistance(y.a, x), triDistance(y.b, x), triDistance(y.c, x))
	for _, ea := range [3][2]Vec{{x.a, x.b}, {x.b, x.c}, {x.c, x.a}} {
		for _, eb := range [3][2]Vec{{y.a, y.b}, {y.b, y.c}, {y.c, y.a}} {
			best = min(best, sourceSegSegDistanceSq(ea[0], ea[1], eb[0], eb[1]))
		}
	}
	return best
}

// sourceMinSurfaceSeparation computes the minimum triangle-surface separation
// between two scans with BVH box pruning. When the surfaces are within stopAt
// it returns early (touching classification); result is a finite >=0 value.
func sourceMinSurfaceSeparation(a, b Scan, stopAt float64) float64 {
	return sourceMinSurfaceSeparationTrees(makeTree(a.Position, a.Index), makeTree(b.Position, b.Index), stopAt)
}

func sourceMinSurfaceSeparationTrees(ta, tb *tree, stopAt float64) float64 {
	if ta == nil || tb == nil || ta.root == nil || tb.root == nil {
		return -1
	}
	best := math.Inf(1)
	stopSq := math.Inf(1)
	if stopAt > 0 && finite(stopAt) {
		stopSq = stopAt * stopAt
	}
	var walk func(na, nb *node)
	walk = func(na, nb *node) {
		if na == nil || nb == nil || best <= stopSq {
			return
		}
		if sourceBoxDistanceSq(na.box, nb.box) >= best {
			return
		}
		if na.left == nil && nb.left == nil {
			for _, i := range na.triangles {
				x := ta.t[i]
				for _, j := range nb.triangles {
					y := tb.t[j]
					if sourceBoxDistanceSq(x.box, y.box) >= best {
						continue
					}
					d := sourceTriTriDistanceSq(x, y)
					if d < best {
						best = d
					}
					if best <= stopSq {
						return
					}
				}
			}
			return
		}
		if na.left == nil {
			walk(na, nb.left)
			walk(na, nb.right)
			return
		}
		if nb.left == nil {
			walk(na.left, nb)
			walk(na.right, nb)
			return
		}
		walk(na.left, nb.left)
		walk(na.left, nb.right)
		walk(na.right, nb.left)
		walk(na.right, nb.right)
	}
	walk(ta.root, tb.root)
	if math.IsInf(best, 1) {
		return -1
	}
	return math.Sqrt(best)
}

// ClosedSourceNeedsRepair is a routing hint, never an acceptance test.
// It inspects exact welded topology only and leaves intentional sheets
// and multi-part assembly choices to their respective paths.
func ClosedSourceNeedsRepair(input Scan) bool {
	if len(input.Index) > 3_000_000 || len(input.Position) > 9_000_000 || sourceValidateScan(input) != nil {
		return false
	}
	s, _ := canonicalizeSourceScan(input)
	t := TopologyOf(s.Position, s.Index)
	if t.Components != 1 || t.Boundary != 0 {
		return false
	}
	if t.NonManifold != 0 || t.DuplicateFaces != 0 || t.Degenerate != 0 {
		return true
	}
	fans, winding := ManifoldFans(s.Index, len(s.Position)/3)
	return fans != 0 || winding != 0
}

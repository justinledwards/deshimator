package solver

import (
	"fmt"
	"math"
	"sort"
	"time"
)

// SourceUnionOptions configures the explicitly selected, non-default exact
// source-derived union experiment.
type SourceUnionOptions struct {
	// MaxGridCells bounds the coordinate-compressed occupancy grid. Values <=0
	// select the default of 250000 cells.
	MaxGridCells int
}

type SourceUnionSummary struct {
	Triangles         int      `json:"triangles"`
	VertexComponents  int      `json:"vertexComponents"`
	NetShells         int      `json:"netShells"`
	Shells            int      `json:"shells"`
	Topology          Topology `json:"topology"`
	Bounds            Box      `json:"bounds"`
	SignedVolume      float64  `json:"signedVolume"`
	ProperCrossings   int      `json:"properCrossings"`
	Contacts          int      `json:"contacts"`
	NearContacts      int      `json:"nearContacts"`
	CrossingsComputed bool     `json:"crossingsComputed"`
}

type SourceUnionCheck struct {
	Name   string `json:"name"`
	Passed bool   `json:"passed"`
	Detail string `json:"detail,omitempty"`
}

type SourceUnionValidation struct {
	Passed                     bool               `json:"passed"`
	Checks                     []SourceUnionCheck `json:"checks"`
	InputUnchanged             bool               `json:"inputUnchanged"`
	OutputTriangles            int                `json:"outputTriangles"`
	OutputTopology             Topology           `json:"outputTopology"`
	OutputFans                 int                `json:"outputFans"`
	OutputWinding              int                `json:"outputWinding"`
	OutputBounds               Box                `json:"outputBounds"`
	OutputSignedVolume         float64            `json:"outputSignedVolume"`
	MaterialVolume             float64            `json:"materialVolume"`
	VolumeDelta                float64            `json:"volumeDelta"`
	MaterialBounds             Box                `json:"materialBounds"`
	BoundsMaxDelta             float64            `json:"boundsMaxDelta"`
	CoordinatesFromInput       bool               `json:"coordinatesFromInput"`
	ExpectedBoundaryComponents int                `json:"expectedBoundaryComponents"`
	ExpectedSurfaceEuler       int                `json:"expectedSurfaceEuler"`
	SolidComponents            int                `json:"solidComponents"`
	BoundedEmptyComponents     int                `json:"boundedEmptyComponents"`
	ResidualProperCrossings    int                `json:"residualProperCrossings"`
	ResidualContacts           int                `json:"residualContacts"`
	ResidualNearContacts       int                `json:"residualNearContacts"`
}

type SourceUnionReport struct {
	Mode                  string                `json:"mode"`
	SourceDerived         bool                  `json:"sourceDerived"`
	SourceFree            bool                  `json:"sourceFree"`
	RecipeEmitted         bool                  `json:"recipeEmitted"`
	Reduced               bool                  `json:"reduced"`
	ExplicitOptIn         bool                  `json:"explicitOptIn"`
	DefaultBehavior       string                `json:"defaultBehavior"`
	ExactUnion            bool                  `json:"exactUnion"`
	Approximate           bool                  `json:"approximate"`
	Method                string                `json:"method"`
	Status                string                `json:"status"`
	Refused               bool                  `json:"refused"`
	RetainedInput         bool                  `json:"retainedInput"`
	Reasons               []string              `json:"reasons"`
	Warnings              []string              `json:"warnings"`
	InputTriangles        int                   `json:"inputTriangles"`
	OutputTriangles       int                   `json:"outputTriangles"`
	InputVertexComponents int                   `json:"inputVertexComponents"`
	InputNetShells        int                   `json:"inputNetShells"`
	OutputShells          int                   `json:"outputShells"`
	RemovedInternalFaces  int                   `json:"removedInternalContactFaces"`
	Grid                  [3]int                `json:"grid"`
	GridCells             int                   `json:"gridCells"`
	Before                SourceUnionSummary    `json:"before"`
	After                 SourceUnionSummary    `json:"after"`
	Validation            SourceUnionValidation `json:"validation"`
	ShellPolicyNotes      []string              `json:"shellPolicyNotes"`
	ElapsedMS             float64               `json:"elapsedMs"`
}

type SourceUnionResult struct {
	Mesh   Mesh              `json:"mesh"`
	Report SourceUnionReport `json:"report"`
}

type unionShell struct {
	part   ixShellPart
	scan   Scan
	vol    float64
	area   float64
	pos    bool
	bounds Box
	tree   *tree
}

type unionXFace struct {
	planeIdx int
	sign     int
	ax, ay   float64
	bx, by   float64
	cx, cy   float64
}

type unionEdge2D struct {
	ax, ay, bx, by float64
}

// UnionSourceShells is an explicitly opt-in exact union experiment for
// axis-aligned orthogonal closed shells (including boxes, touching-face
// shells, overlapping outward shells, and inward cavity shells). It never runs
// by default. Ambiguous, non-axis-aligned, self-intersecting, lower-dimensional
// contact, or validation-failing cases are refused and the input is retained
// unchanged with explicit reasons. No SDF/approximate union is used.
func UnionSourceShells(input Scan, opts SourceUnionOptions) (SourceUnionResult, error) {
	start := time.Now()
	if err := sourceValidateScan(input); err != nil {
		return SourceUnionResult{}, err
	}
	maxCells := opts.MaxGridCells
	if maxCells <= 0 {
		maxCells = 250000
	}
	_ = maxCells
	return unionCompute(input, opts, start)
}

func unionInputMesh(input Scan) Mesh {
	pos := append([]float64(nil), input.Position...)
	idx := append([]int(nil), input.Index...)
	return Mesh{Position: pos, Index: idx, Vertices: len(pos) / 3, Triangles: len(idx) / 3}
}

func unionScanFromMesh(m Mesh) Scan {
	return Scan{Position: append([]float64(nil), m.Position...), Index: append([]int(nil), m.Index...)}
}

func unionSummary(scan Scan, ix *SourceIntersectionDiagnosis) SourceUnionSummary {
	lo, hi, ok := referencedBounds(scan.Position, scan.Index)
	box := Box{}
	if ok {
		box = Box{Lo: lo, Hi: hi}
	}
	vol, _ := signedVolumeArea(scan.Position, scan.Index)
	if !finite(vol) {
		vol = 0
	}
	topo := TopologyOf(scan.Position, scan.Index)
	s := SourceUnionSummary{
		Triangles:        len(scan.Index) / 3,
		VertexComponents: topo.Components,
		Shells:           topo.Components,
		Topology:         topo,
		Bounds:           box,
		SignedVolume:     vol,
	}
	if ix != nil {
		s.NetShells = ix.Shells
		s.ProperCrossings = ix.Counts.ProperCrossings
		s.Contacts = ix.Counts.Contacts
		s.NearContacts = ix.Counts.NearContact
		s.CrossingsComputed = true
	}
	return s
}

func unionTopologySummary(scan Scan) (Topology, int, int, float64, float64) {
	topo := TopologyOf(scan.Position, scan.Index)
	fans, wind := ManifoldFans(scan.Index, len(scan.Position)/3)
	vol, area := signedVolumeArea(scan.Position, scan.Index)
	if !finite(vol) {
		vol = 0
	}
	if !finite(area) {
		area = 0
	}
	return topo, fans, wind, vol, area
}

func unionRefuse(input Scan, reasons []string, opts SourceUnionOptions, start time.Time) (SourceUnionResult, error) {
	mesh := unionInputMesh(input)
	scan := unionScanFromMesh(mesh)
	topo, fans, wind, vol, _ := unionTopologySummary(scan)
	lo, hi, ok := referencedBounds(scan.Position, scan.Index)
	box := Box{}
	if ok {
		box = Box{Lo: lo, Hi: hi}
	}
	raw := append([]string(nil), reasons...)
	sort.Strings(raw)
	// De-duplicate sorted reasons.
	rs := make([]string, 0, len(raw))
	for _, r := range raw {
		if len(rs) == 0 || rs[len(rs)-1] != r {
			rs = append(rs, r)
		}
	}
	summary := SourceUnionSummary{
		Triangles:        len(scan.Index) / 3,
		VertexComponents: topo.Components,
		Shells:           topo.Components,
		Topology:         topo,
		Bounds:           box,
		SignedVolume:     vol,
	}
	rep := SourceUnionReport{
		Mode:                  "source-union",
		SourceDerived:         true,
		SourceFree:            false,
		RecipeEmitted:         false,
		Reduced:               false,
		ExplicitOptIn:         true,
		DefaultBehavior:       "leave-input-unchanged (source repair or other source commands are unaffected)",
		ExactUnion:            false,
		Approximate:           false,
		Method:                "exact-axis-aligned-oriented-winding-occupancy",
		Status:                "refused",
		Refused:               true,
		RetainedInput:         true,
		Reasons:               rs,
		Warnings:              unionWarnings(false),
		InputTriangles:        len(input.Index) / 3,
		OutputTriangles:       len(scan.Index) / 3,
		InputVertexComponents: topo.Components,
		InputNetShells:        0,
		OutputShells:          topo.Components,
		Before:                summary,
		After:                 summary,
		Validation: SourceUnionValidation{
			Passed:             false,
			Checks:             []SourceUnionCheck{{Name: "union_supported", Passed: false, Detail: "refused: " + fmt.Sprint(rs)}},
			InputUnchanged:     true,
			OutputTriangles:    len(scan.Index) / 3,
			OutputTopology:     topo,
			OutputFans:         fans,
			OutputWinding:      wind,
			OutputBounds:       box,
			OutputSignedVolume: vol,
		},
		ShellPolicyNotes: []string{
			"input retained unchanged on refusal; no shell merged, dropped, split, capped or filled",
			"no approximate/SDF union and no exact-union claim outside the supported exact mode",
		},
		ElapsedMS: float64(time.Since(start)) / 1e6,
	}
	return SourceUnionResult{Mesh: mesh, Report: rep}, nil
}

func unionWarnings(exact bool) []string {
	w := []string{
		"Explicitly selected opt-in source-derived union experiment (Mode=source-union, SourceDerived=true, SourceFree=false, RecipeEmitted=false, Reduced=false). It is NOT the default source behavior and emits no DSH curve recipe.",
		"Exact occupancy/winding method only for axis-aligned orthogonal closed oriented shells (boxes, touching-face shells, overlapping outward shells, inward cavity shells). Non-axis-aligned/general triangle meshes, self-intersecting shells, ambiguous lower-dimensional contacts, nested outward shells, and validation failures are refused with explicit reasons and input retained unchanged.",
		"No approximate SDF/voxel remeshing is used; when exact claims are made only for the supported class and validated output is reported. No cavities are filled, no holes invented, no shell is implicitly dropped.",
	}
	if !exact {
		w = append(w, "Union refused: the output mesh equals the input; the report is a labeled refusal, not a union.")
	}
	return w
}

func unionCoordSet(pos []float64) map[float64]bool {
	m := map[float64]bool{}
	for _, v := range pos {
		m[v] = true
	}
	return m
}

func unionCoordsFromInput(out Scan, input Scan) bool {
	set := unionCoordSet(input.Position)
	for _, v := range out.Position {
		if !set[v] {
			return false
		}
	}
	return true
}

func unionInteriorSamplePoint(sh unionShell) (Vec, bool) {
	lo, hi := sh.bounds.Lo, sh.bounds.Hi
	// Try the bounding-box center first (exact for box solids, and common for
	// orthogonal polyhedra), then deterministic interior fractions.
	fracs := []float64{0.5, 0.25, 0.75, 1.0 / 3.0, 2.0 / 3.0, 0.125, 0.375, 0.625, 0.875}
	for _, fx := range fracs {
		for _, fy := range fracs {
			for _, fz := range fracs {
				p := Vec{
					lo[0] + (hi[0]-lo[0])*fx,
					lo[1] + (hi[1]-lo[1])*fy,
					lo[2] + (hi[2]-lo[2])*fz,
				}
				if pointInsideTree(sh.tree, p) {
					return p, true
				}
			}
		}
	}
	return Vec{}, false
}

func unionBuildGrid(xs, ys, zs []float64, xFaces []unionXFace, edges []unionEdge2D, maxCells int) (mat []bool, cells int, reason string) {
	nx, ny, nz := len(xs), len(ys), len(zs)
	if nx < 2 || ny < 2 || nz < 2 {
		return nil, 0, "degenerate_coordinate_grid"
	}
	cx, cy, cz := nx-1, ny-1, nz-1
	total64 := int64(cx) * int64(cy) * int64(cz)
	if total64 <= 0 || total64 > int64(maxCells) || total64 > int64(math.MaxInt) {
		return nil, 0, fmt.Sprintf("axis_aligned_grid_too_large (%dx%dx%d=%d cells, limit %d)", cx, cy, cz, total64, maxCells)
	}
	cells = int(total64)
	// Deterministic candidate fractions strictly inside (0,1).
	fractions := []float64{
		0.5, 1.0 / 3.0, 2.0 / 3.0, 0.25, 0.75,
		0.2, 0.4, 0.6, 0.8, 1.0 / 7.0, 2.0 / 7.0, 3.0 / 7.0, 4.0 / 7.0, 5.0 / 7.0, 6.0 / 7.0,
		0.125, 0.375, 0.625, 0.875, 0.1, 0.3, 0.7, 0.9,
	}
	// Per (j,k) choose a sample point in the open cell yz rectangle that does
	// not lie on any projected triangle edge. This avoids all x-ray/edge
	// degeneracies deterministically.
	syTab := make([]float64, cy*cz)
	szTab := make([]float64, cy*cz)
	for j := 0; j < cy; j++ {
		for k := 0; k < cz; k++ {
			ylo, yhi := ys[j], ys[j+1]
			zlo, zhi := zs[k], zs[k+1]
			found := false
			for _, fy := range fractions {
				sy := ylo + (yhi-ylo)*fy
				if !(sy > ylo && sy < yhi) || !finite(sy) {
					continue
				}
				for _, fz := range fractions {
					sz := zlo + (zhi-zlo)*fz
					if !(sz > zlo && sz < zhi) || !finite(sz) {
						continue
					}
					onEdge := false
					for _, e := range edges {
						if sy < min(e.ax, e.bx) || sy > max(e.ax, e.bx) ||
							sz < min(e.ay, e.by) || sz > max(e.ay, e.by) {
							continue
						}
						if pointOnSegment2D(sy, sz, e.ax, e.ay, e.bx, e.by) {
							onEdge = true
							break
						}
					}
					if !onEdge {
						syTab[j*cz+k] = sy
						szTab[j*cz+k] = sz
						found = true
						break
					}
				}
				if found {
					break
				}
			}
			if !found {
				return nil, 0, "grid_sample_point_degenerate"
			}
		}
	}
	mat = make([]bool, cells)
	idx := func(i, j, k int) int { return (i*cy+j)*cz + k }
	for i := 0; i < cx; i++ {
		for j := 0; j < cy; j++ {
			for k := 0; k < cz; k++ {
				sy, sz := syTab[j*cz+k], szTab[j*cz+k]
				winding := 0
				for _, f := range xFaces {
					if f.planeIdx <= i {
						continue
					}
					if pointInTri2D(sy, sz, f.ax, f.ay, f.bx, f.by, f.cx, f.cy) == 2 {
						winding += f.sign
					}
				}
				if winding < 0 {
					return nil, 0, "negative_winding_region"
				}
				mat[idx(i, j, k)] = winding > 0
			}
		}
	}
	return mat, cells, ""
}

func unionGridComponents(mat []bool, cx, cy, cz int) (matComps, boundedEmpty int) {
	idx := func(i, j, k int) int { return (i*cy+j)*cz + k }
	seen := make([]bool, len(mat))
	neighbors := [6][3]int{{-1, 0, 0}, {1, 0, 0}, {0, -1, 0}, {0, 1, 0}, {0, 0, -1}, {0, 0, 1}}
	bfs := func(start int, want bool) int {
		if seen[start] || mat[start] != want {
			return 0
		}
		q := []int{start}
		seen[start] = true
		for head := 0; head < len(q); head++ {
			cur := q[head]
			k := cur % cz
			t := cur / cz
			j := t % cy
			i := t / cy
			for _, d := range neighbors {
				ni, nj, nk := i+d[0], j+d[1], k+d[2]
				if ni < 0 || ni >= cx || nj < 0 || nj >= cy || nk < 0 || nk >= cz {
					continue
				}
				niIdx := idx(ni, nj, nk)
				if !seen[niIdx] && mat[niIdx] == want {
					seen[niIdx] = true
					q = append(q, niIdx)
				}
			}
		}
		return 1
	}
	for i := 0; i < cx; i++ {
		for j := 0; j < cy; j++ {
			for k := 0; k < cz; k++ {
				if mat[idx(i, j, k)] && !seen[idx(i, j, k)] {
					matComps += bfs(idx(i, j, k), true)
				}
			}
		}
	}
	// Flood empty cells connected to the grid boundary; the remaining empty
	// components are bounded cavities.
	var q []int
	push := func(i, j, k int) {
		id := idx(i, j, k)
		if !mat[id] && !seen[id] {
			seen[id] = true
			q = append(q, id)
		}
	}
	for i := 0; i < cx; i++ {
		for j := 0; j < cy; j++ {
			push(i, j, 0)
			push(i, j, cz-1)
		}
		for k := 0; k < cz; k++ {
			push(i, 0, k)
			push(i, cy-1, k)
		}
	}
	for j := 0; j < cy; j++ {
		for k := 0; k < cz; k++ {
			push(0, j, k)
			push(cx-1, j, k)
		}
	}
	for head := 0; head < len(q); head++ {
		cur := q[head]
		k := cur % cz
		t := cur / cz
		j := t % cy
		i := t / cy
		for _, d := range neighbors {
			ni, nj, nk := i+d[0], j+d[1], k+d[2]
			if ni < 0 || ni >= cx || nj < 0 || nj >= cy || nk < 0 || nk >= cz {
				continue
			}
			id := idx(ni, nj, nk)
			if !mat[id] && !seen[id] {
				seen[id] = true
				q = append(q, id)
			}
		}
	}
	for i := 0; i < cx; i++ {
		for j := 0; j < cy; j++ {
			for k := 0; k < cz; k++ {
				id := idx(i, j, k)
				if !mat[id] && !seen[id] {
					boundedEmpty += bfs(id, false)
				}
			}
		}
	}
	return
}

type unionGridFaceKey struct {
	axis, plane, a, b int
}

func unionCubicalEuler(mat []bool, cx, cy, cz int) int {
	idx := func(i, j, k int) int { return (i*cy+j)*cz + k }
	verts := map[[3]int]bool{}
	edges := map[[6]int]bool{}
	faces := map[unionGridFaceKey]bool{}
	cells := 0
	edgeKeyOf := func(a, b [3]int) [6]int {
		if a[0] > b[0] || (a[0] == b[0] && (a[1] > b[1] || (a[1] == b[1] && a[2] > b[2]))) {
			a, b = b, a
		}
		return [6]int{a[0], a[1], a[2], b[0], b[1], b[2]}
	}
	for i := 0; i < cx; i++ {
		for j := 0; j < cy; j++ {
			for k := 0; k < cz; k++ {
				if !mat[idx(i, j, k)] {
					continue
				}
				cells++
				for dx := 0; dx <= 1; dx++ {
					for dy := 0; dy <= 1; dy++ {
						for dz := 0; dz <= 1; dz++ {
							verts[[3]int{i + dx, j + dy, k + dz}] = true
						}
					}
				}
				// 12 edges of the cell.
				corners := [8][3]int{}
				for id := 0; id < 8; id++ {
					corners[id] = [3]int{i + (id & 1), j + ((id >> 1) & 1), k + ((id >> 2) & 1)}
				}
				for id := 0; id < 8; id++ {
					for bit := 0; bit < 3; bit++ {
						if id&(1<<bit) == 0 {
							edges[edgeKeyOf(corners[id], corners[id|(1<<bit)])] = true
						}
					}
				}
			}
		}
	}
	// Include each cell's six faces explicitly (both sides) to avoid missing
	// the lower planes of cells whose upper neighbor is absent.
	for i := 0; i < cx; i++ {
		for j := 0; j < cy; j++ {
			for k := 0; k < cz; k++ {
				if !mat[idx(i, j, k)] {
					continue
				}
				faces[unionGridFaceKey{0, i, j, k}] = true
				faces[unionGridFaceKey{0, i + 1, j, k}] = true
				faces[unionGridFaceKey{1, j, i, k}] = true
				faces[unionGridFaceKey{1, j + 1, i, k}] = true
				faces[unionGridFaceKey{2, k, i, j}] = true
				faces[unionGridFaceKey{2, k + 1, i, j}] = true
			}
		}
	}
	return len(verts) - len(edges) + len(faces) - cells
}

func unionExtractBoundary(mat []bool, xs, ys, zs []float64) Scan {
	cx, cy, cz := len(xs)-1, len(ys)-1, len(zs)-1
	idx := func(i, j, k int) int { return (i*cy+j)*cz + k }
	isMat := func(i, j, k int) bool {
		if i < 0 || i >= cx || j < 0 || j >= cy || k < 0 || k >= cz {
			return false
		}
		return mat[idx(i, j, k)]
	}
	vid := map[[3]int]int{}
	out := Scan{}
	vertex := func(g [3]int) int {
		if id, ok := vid[g]; ok {
			return id
		}
		id := len(out.Position) / 3
		vid[g] = id
		out.Position = append(out.Position, xs[g[0]], ys[g[1]], zs[g[2]])
		return id
	}
	addQuad := func(a, b, c, d [3]int) {
		ia, ib, ic, id := vertex(a), vertex(b), vertex(c), vertex(d)
		out.Index = append(out.Index, ia, ib, ic, ia, ic, id)
	}
	for i := 0; i < cx; i++ {
		for j := 0; j < cy; j++ {
			for k := 0; k < cz; k++ {
				if !mat[idx(i, j, k)] {
					continue
				}
				// -x
				if !isMat(i-1, j, k) {
					x := i
					addQuad([3]int{x, j, k}, [3]int{x, j, k + 1}, [3]int{x, j + 1, k + 1}, [3]int{x, j + 1, k})
				}
				// +x
				if !isMat(i+1, j, k) {
					x := i + 1
					addQuad([3]int{x, j, k}, [3]int{x, j + 1, k}, [3]int{x, j + 1, k + 1}, [3]int{x, j, k + 1})
				}
				// -y
				if !isMat(i, j-1, k) {
					y := j
					addQuad([3]int{i, y, k}, [3]int{i + 1, y, k}, [3]int{i + 1, y, k + 1}, [3]int{i, y, k + 1})
				}
				// +y
				if !isMat(i, j+1, k) {
					y := j + 1
					addQuad([3]int{i, y, k}, [3]int{i, y, k + 1}, [3]int{i + 1, y, k + 1}, [3]int{i + 1, y, k})
				}
				// -z
				if !isMat(i, j, k-1) {
					z := k
					addQuad([3]int{i, j, z}, [3]int{i, j + 1, z}, [3]int{i + 1, j + 1, z}, [3]int{i + 1, j, z})
				}
				// +z
				if !isMat(i, j, k+1) {
					z := k + 1
					addQuad([3]int{i, j, z}, [3]int{i + 1, j, z}, [3]int{i + 1, j + 1, z}, [3]int{i, j + 1, z})
				}
			}
		}
	}
	return out
}

func unionCompute(input Scan, opts SourceUnionOptions, start time.Time) (SourceUnionResult, error) {
	maxCells := opts.MaxGridCells
	if maxCells <= 0 {
		maxCells = 250000
	}
	welded, _ := canonicalizeSourceScan(input)
	pos := make([]Vec, len(welded.Position)/3)
	for i := range pos {
		pos[i] = Vec{welded.Position[3*i], welded.Position[3*i+1], welded.Position[3*i+2]}
	}
	faces := make([][3]int, len(welded.Index)/3)
	for i := range faces {
		faces[i] = [3]int{welded.Index[3*i], welded.Index[3*i+1], welded.Index[3*i+2]}
	}
	nf := len(faces)
	var reasons []string
	addReason := func(r string) { reasons = append(reasons, r) }
	// Input summary geometry (raw input).
	beforeGeo := unionScanFromMesh(unionInputMesh(input))
	// (a) Every face must be a non-degenerate axis-aligned triangle.
	for fi, f := range faces {
		p0, p1, p2 := pos[f[0]], pos[f[1]], pos[f[2]]
		constCount := 0
		axis := -1
		for k := 0; k < 3; k++ {
			if p0[k] == p1[k] && p1[k] == p2[k] {
				constCount++
				axis = k
			}
		}
		if constCount == 0 {
			addReason(fmt.Sprintf("unsupported_non_axis_aligned_face (face %d)", fi))
			break
		}
		if constCount >= 2 {
			addReason(fmt.Sprintf("degenerate_axis_aligned_face (face %d)", fi))
			break
		}
		c := cross(sub(p1, p0), sub(p2, p0))
		if !finite(c[axis]) || c[axis] == 0 {
			addReason(fmt.Sprintf("degenerate_axis_aligned_face (face %d)", fi))
			break
		}
	}
	if len(reasons) > 0 {
		return unionRefuse(input, reasons, opts, start)
	}
	// (b) Exact duplicate face handling: cancellation of opposite shared faces
	// (e.g., two boxes touching along a full face) is allowed; same-orientation
	// duplicates or ambiguous groups are refused.
	removeFace := make([]bool, nf)
	removedInternal := 0
	{
		groups := map[[3]int][]int{}
		for fi, f := range faces {
			k := f
			sort.Ints(k[:])
			groups[k] = append(groups[k], fi)
		}
		// Process in deterministic first-face order without map iteration order.
		type grp struct {
			faces []int
		}
		seenKey := map[[3]int]bool{}
		var ordered []grp
		for _, f := range faces {
			k := f
			sort.Ints(k[:])
			if seenKey[k] {
				continue
			}
			seenKey[k] = true
			ordered = append(ordered, grp{faces: groups[k]})
		}
		for _, g := range ordered {
			if len(g.faces) <= 1 {
				continue
			}
			if len(g.faces) == 2 {
				c0 := sourceFaceCycle3(faces[g.faces[0]])
				c1 := sourceFaceCycle3(faces[g.faces[1]])
				if c0 != c1 {
					removeFace[g.faces[0]] = true
					removeFace[g.faces[1]] = true
					removedInternal += 2
					continue
				}
			}
			// Same orientation or >2 faces sharing an undirected key.
			same := true
			c0 := sourceFaceCycle3(faces[g.faces[0]])
			for _, fi := range g.faces[1:] {
				if sourceFaceCycle3(faces[fi]) != c0 {
					same = false
				}
			}
			if same {
				addReason("duplicate_same_orientation_faces_ambiguous")
			} else {
				addReason("ambiguous_duplicate_face_group")
			}
		}
	}
	if len(reasons) > 0 {
		return unionRefuse(input, reasons, opts, start)
	}
	netFaces := make([][3]int, 0, nf-removedInternal)
	for fi, f := range faces {
		if !removeFace[fi] {
			netFaces = append(netFaces, f)
		}
	}
	if len(netFaces) == 0 {
		addReason("empty_net_surface")
	}
	// (c) Closed oriented 2-chain check: every undirected edge net traversal is
	// balanced (equal forward/backward incidence).
	{
		delta := map[edgeKey]int{}
		for _, f := range netFaces {
			for j := 0; j < 3; j++ {
				a, b := f[j], f[(j+1)%3]
				k := edge(a, b)
				if a == k[0] && b == k[1] {
					delta[k]++
				} else {
					delta[k]--
				}
			}
		}
		bad := false
		for _, v := range delta {
			if v != 0 {
				bad = true
			}
		}
		if bad {
			addReason("open_or_inconsistently_oriented_surface")
		}
	}
	if len(reasons) > 0 {
		return unionRefuse(input, reasons, opts, start)
	}
	// (d) Net shell decomposition and validity.
	parts := ixPartitionShells(len(pos), netFaces)
	if len(parts) == 0 {
		addReason("no_net_shells")
	}
	shells := make([]unionShell, 0, len(parts))
	for si, part := range parts {
		sub := sourceScanFromFaces(pos, netFaces, part.faces)
		topo, fans, wind, vol, area := unionTopologySummary(sub)
		if topo.Triangles == 0 || topo.Components != 1 || topo.Boundary != 0 || topo.NonManifold != 0 ||
			topo.Degenerate != 0 || topo.DuplicateFaces != 0 || fans != 0 || wind != 0 {
			addReason(fmt.Sprintf("net_shell_invalid (shell %d boundary=%d nonManifold=%d degenerate=%d duplicate=%d fans=%d winding=%d)",
				si, topo.Boundary, topo.NonManifold, topo.Degenerate, topo.DuplicateFaces, fans, wind))
			continue
		}
		if !finite(vol) || vol == 0 || !finite(area) || area <= 0 {
			addReason(fmt.Sprintf("net_shell_zero_or_nonfinite_volume (shell %d)", si))
			continue
		}
		lo, hi, ok := referencedBounds(sub.Position, sub.Index)
		box := Box{}
		if ok {
			box = Box{Lo: lo, Hi: hi}
		}
		shells = append(shells, unionShell{
			part: part, scan: sub, vol: vol, area: area, pos: vol > 0, bounds: box,
			tree: makeTree(sub.Position, sub.Index),
		})
	}
	if len(reasons) > 0 {
		return unionRefuse(input, reasons, opts, start)
	}
	// Self/cross interactions on the net surface.
	if len(netFaces) > 0 {
		netScan := sourceScanFromFaces(pos, netFaces, func() []int {
			ids := make([]int, len(netFaces))
			for i := range ids {
				ids[i] = i
			}
			return ids
		}())
		diag, err := DiagnoseSourceIntersectionsWithOptions(netScan, SourceIntersectionOptions{SampleLimit: 16})
		if err != nil {
			addReason("net_intersection_diagnosis_failed")
		} else {
			for _, sh := range diag.ShellSummary {
				if sh.Counts.exact() > 0 || sh.Counts.NearContact > 0 {
					addReason(fmt.Sprintf("self_intersection_or_contacting_shell (net shell %d)", sh.Shell))
				}
			}
			for _, p := range diag.Pairs {
				c := p.Counts
				if c.Total == 0 {
					continue
				}
				if c.NearContact > 0 {
					addReason(fmt.Sprintf("near_contact_between_net_shells (pair %d:%d)", p.A, p.B))
					continue
				}
				if c.ProperCrossings > 0 {
					if c.CoplanarOverlap == 0 && c.Contacts > 0 {
						// Proper crossings plus lower-dimensional contact events
						// are still handled by winding occupancy if validation passes.
					}
					continue
				}
				if c.CoplanarOverlap > 0 {
					// Positive-area coplanar face contact (e.g., partial
					// touching faces) is handled by winding occupancy.
					continue
				}
				addReason(fmt.Sprintf("zero_volume_edge_or_vertex_shell_contact (pair %d:%d)", p.A, p.B))
			}
		}
	}
	// (e) Cavity and nested-outward orientation checks.
	for si := range shells {
		if shells[si].pos {
			continue
		}
		contained := false
		for pi := range shells {
			if pi == si || !shells[pi].pos {
				continue
			}
			if boxContains(shells[pi].bounds, shells[si].bounds, 0) &&
				sourceAllVerticesInsideTree(shells[si].scan, shells[pi].tree) {
				contained = true
				break
			}
		}
		if !contained {
			addReason(fmt.Sprintf("inverted_shell_without_containing_outer (shell %d)", si))
		}
	}
	for i := range shells {
		if !shells[i].pos {
			continue
		}
		for j := range shells {
			if i == j || !shells[j].pos {
				continue
			}
			if boxContains(shells[i].bounds, shells[j].bounds, 0) &&
				sourceAllVerticesInsideTree(shells[j].scan, shells[i].tree) {
				// A positive shell inside another positive shell's cavity
				// (e.g., a solid island in a cavity) is valid. It is ambiguous
				// only if its interior lies in material of the other shells.
				p, ok := unionInteriorSamplePoint(shells[j])
				if ok {
					w := 0
					for k := range shells {
						if k == j {
							continue
						}
						if pointInsideTree(shells[k].tree, p) {
							if shells[k].pos {
								w++
							} else {
								w--
							}
						}
					}
					if w > 0 {
						addReason(fmt.Sprintf("nested_outward_shells_ambiguous (shells %d inside %d)", j, i))
					}
				} else {
					addReason(fmt.Sprintf("nested_outward_shells_ambiguous (shells %d inside %d)", j, i))
				}
			}
		}
	}
	for i := range shells {
		if shells[i].pos {
			continue
		}
		for j := range shells {
			if i == j || shells[j].pos {
				continue
			}
			if boxContains(shells[i].bounds, shells[j].bounds, 0) &&
				sourceAllVerticesInsideTree(shells[j].scan, shells[i].tree) {
				addReason(fmt.Sprintf("nested_inverted_shells_ambiguous (shells %d inside %d)", j, i))
			}
		}
	}
	if len(reasons) > 0 {
		return unionRefuse(input, reasons, opts, start)
	}
	// Cavity shells must be strictly nested with no interaction with other
	// shells; require also that negative shell is contained (checked above).
	// Coordinate compression.
	var xs, ys, zs []float64
	usedVerts := map[int]bool{}
	for _, f := range netFaces {
		for _, v := range f {
			usedVerts[v] = true
		}
	}
	coords := make([][]float64, 3)
	for v := range usedVerts {
		for k := 0; k < 3; k++ {
			coords[k] = append(coords[k], pos[v][k])
		}
	}
	for k := 0; k < 3; k++ {
		sort.Float64s(coords[k])
		out := coords[k][:0]
		for _, c := range coords[k] {
			if len(out) == 0 || out[len(out)-1] != c {
				out = append(out, c)
			}
		}
		coords[k] = out
	}
	xs, ys, zs = coords[0], coords[1], coords[2]
	if len(reasons) > 0 {
		return unionRefuse(input, reasons, opts, start)
	}
	// Build x-normal face list for ray winding along +x.
	idxX := map[float64]int{}
	for i, x := range xs {
		idxX[x] = i
	}
	var xFaces []unionXFace
	var edges2D []unionEdge2D
	for _, f := range netFaces {
		p0, p1, p2 := pos[f[0]], pos[f[1]], pos[f[2]]
		if !(p0[0] == p1[0] && p1[0] == p2[0]) {
			continue
		}
		pi, ok := idxX[p0[0]]
		if !ok {
			return unionRefuse(input, []string{"internal_coordinate_compression_error"}, opts, start)
		}
		o := orient2dSign(p0[1], p0[2], p1[1], p1[2], p2[1], p2[2])
		if o == 0 {
			return unionRefuse(input, []string{"degenerate_projected_x_face"}, opts, start)
		}
		xFaces = append(xFaces, unionXFace{
			planeIdx: pi, sign: o,
			ax: p0[1], ay: p0[2], bx: p1[1], by: p1[2], cx: p2[1], cy: p2[2],
		})
		pts := [3][2]float64{{p0[1], p0[2]}, {p1[1], p1[2]}, {p2[1], p2[2]}}
		for e := 0; e < 3; e++ {
			a, b := pts[e], pts[(e+1)%3]
			edges2D = append(edges2D, unionEdge2D{ax: a[0], ay: a[1], bx: b[0], by: b[1]})
		}
	}
	mat, cells, grep := unionBuildGrid(xs, ys, zs, xFaces, edges2D, maxCells)
	if grep != "" {
		addReason(grep)
		return unionRefuse(input, reasons, opts, start)
	}
	materialCount := 0
	matLo := Vec{math.Inf(1), math.Inf(1), math.Inf(1)}
	matHi := Vec{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	materialVolume := 0.0
	cx, cy, cz := len(xs)-1, len(ys)-1, len(zs)-1
	idx := func(i, j, k int) int { return (i*cy+j)*cz + k }
	for i := 0; i < cx; i++ {
		for j := 0; j < cy; j++ {
			for k := 0; k < cz; k++ {
				if !mat[idx(i, j, k)] {
					continue
				}
				materialCount++
				matLo[0] = min(matLo[0], xs[i])
				matHi[0] = max(matHi[0], xs[i+1])
				matLo[1] = min(matLo[1], ys[j])
				matHi[1] = max(matHi[1], ys[j+1])
				matLo[2] = min(matLo[2], zs[k])
				matHi[2] = max(matHi[2], zs[k+1])
				materialVolume += (xs[i+1] - xs[i]) * (ys[j+1] - ys[j]) * (zs[k+1] - zs[k])
			}
		}
	}
	if materialCount == 0 {
		addReason("empty_union_or_inverted_orientation")
		return unionRefuse(input, reasons, opts, start)
	}
	matBounds := Box{Lo: matLo, Hi: matHi}
	matComps, boundedEmpty := unionGridComponents(mat, cx, cy, cz)
	expectedBoundaryComps := matComps + boundedEmpty
	expectedEuler := 2 * unionCubicalEuler(mat, cx, cy, cz)
	out := unionExtractBoundary(mat, xs, ys, zs)
	// (f) Full output validation.
	outTopo, outFans, outWind, outVol, _ := unionTopologySummary(out)
	outLo, outHi, outOK := referencedBounds(out.Position, out.Index)
	outBox := Box{}
	if outOK {
		outBox = Box{Lo: outLo, Hi: outHi}
	}
	boundsDelta := 0.0
	if outOK {
		for k := 0; k < 3; k++ {
			boundsDelta = max(boundsDelta, math.Abs(outLo[k]-matLo[k]), math.Abs(outHi[k]-matHi[k]))
		}
	}
	volDelta := outVol - materialVolume
	volTol := 1e-9 * max(1.0, math.Abs(materialVolume))
	coordsOK := unionCoordsFromInput(out, input)
	var outIx *SourceIntersectionDiagnosis
	if di, err := DiagnoseSourceIntersectionsWithOptions(out, SourceIntersectionOptions{SampleLimit: 16}); err == nil {
		outIx = &di
	}
	resProper, resContacts, resNear := 0, 0, 0
	if outIx != nil {
		resProper = outIx.Counts.ProperCrossings
		resContacts = outIx.Counts.Contacts
		resNear = outIx.Counts.NearContact
	} else {
		addReason("output_intersection_diagnosis_failed")
	}
	checks := []SourceUnionCheck{
		{Name: "closed_manifold_output", Passed: outTopo.Boundary == 0 && outTopo.NonManifold == 0 && outTopo.Degenerate == 0 && outTopo.DuplicateFaces == 0 && outFans == 0 && outWind == 0,
			Detail: fmt.Sprintf("boundary=%d nonManifold=%d degenerate=%d duplicate=%d fans=%d winding=%d", outTopo.Boundary, outTopo.NonManifold, outTopo.Degenerate, outTopo.DuplicateFaces, outFans, outWind)},
		{Name: "expected_boundary_components", Passed: outTopo.Components == expectedBoundaryComps,
			Detail: fmt.Sprintf("output=%d expected=%d (solidComponents=%d boundedEmpty=%d)", outTopo.Components, expectedBoundaryComps, matComps, boundedEmpty)},
		{Name: "expected_surface_euler", Passed: outTopo.Euler == expectedEuler,
			Detail: fmt.Sprintf("output=%d expected=%d", outTopo.Euler, expectedEuler)},
		{Name: "volume_matches_material_occupancy", Passed: math.Abs(volDelta) <= volTol,
			Detail: fmt.Sprintf("output=%.17g material=%.17g delta=%g tol=%g", outVol, materialVolume, volDelta, volTol)},
		{Name: "bounds_match_material_occupancy", Passed: outOK && boundsDelta <= 1e-12*max(1.0, maxCoordDiff(outBox)),
			Detail: fmt.Sprintf("boundsMaxDelta=%g", boundsDelta)},
		{Name: "coordinates_from_input", Passed: coordsOK},
		{Name: "no_residual_intersections", Passed: outIx != nil && resProper == 0 && resContacts == 0 && resNear == 0,
			Detail: fmt.Sprintf("proper=%d contacts=%d near=%d", resProper, resContacts, resNear)},
	}
	valPassed := true
	for _, c := range checks {
		if !c.Passed {
			valPassed = false
			addReason("validation_failed:" + c.Name)
		}
	}
	if !valPassed {
		return unionRefuse(input, reasons, opts, start)
	}
	// Success report.
	afterMesh := Mesh{
		Position:  out.Position,
		Index:     out.Index,
		Vertices:  len(out.Position) / 3,
		Triangles: len(out.Index) / 3,
	}
	afterSummary := unionSummary(out, outIx)
	afterSummary.NetShells = len(parts)
	var beforePtr *SourceIntersectionDiagnosis
	if nf <= 50000 {
		if beforeIx, ixErr := DiagnoseSourceIntersectionsWithOptions(beforeGeo, SourceIntersectionOptions{SampleLimit: 16}); ixErr == nil {
			beforePtr = &beforeIx
		}
	}
	beforeSummary := unionSummary(beforeGeo, beforePtr)
	beforeSummary.NetShells = len(parts)
	if beforePtr == nil {
		beforeSummary.CrossingsComputed = false
	}
	val := SourceUnionValidation{
		Passed:                     true,
		Checks:                     checks,
		InputUnchanged:             false,
		OutputTriangles:            len(out.Index) / 3,
		OutputTopology:             outTopo,
		OutputFans:                 outFans,
		OutputWinding:              outWind,
		OutputBounds:               outBox,
		OutputSignedVolume:         outVol,
		MaterialVolume:             materialVolume,
		VolumeDelta:                volDelta,
		MaterialBounds:             matBounds,
		BoundsMaxDelta:             boundsDelta,
		CoordinatesFromInput:       coordsOK,
		ExpectedBoundaryComponents: expectedBoundaryComps,
		ExpectedSurfaceEuler:       expectedEuler,
		SolidComponents:            matComps,
		BoundedEmptyComponents:     boundedEmpty,
		ResidualProperCrossings:    resProper,
		ResidualContacts:           resContacts,
		ResidualNearContacts:       resNear,
	}
	policy := []string{
		"explicit opt-in union: overlapping/touching axis-aligned shells were combined into exact material occupancy; cavities (inward shells) preserved by oriented winding; disjoint components preserved",
		"no input shell dropped by an ambiguity fallback: ambiguous/unsupported inputs retain the input unchanged",
		"no invented holes, no hole filling, no cap, no shell merge/drop outside the explicitly selected exact union result",
	}
	rep := SourceUnionReport{
		Mode:                  "source-union",
		SourceDerived:         true,
		SourceFree:            false,
		RecipeEmitted:         false,
		Reduced:               false,
		ExplicitOptIn:         true,
		DefaultBehavior:       "leave-input-unchanged (source repair or other source commands are unaffected)",
		ExactUnion:            true,
		Approximate:           false,
		Method:                "exact-axis-aligned-oriented-winding-occupancy",
		Status:                "exact",
		Refused:               false,
		RetainedInput:         false,
		Reasons:               []string{},
		Warnings:              unionWarnings(true),
		InputTriangles:        nf,
		OutputTriangles:       len(out.Index) / 3,
		InputVertexComponents: TopologyOf(input.Position, input.Index).Components,
		InputNetShells:        len(parts),
		OutputShells:          outTopo.Components,
		RemovedInternalFaces:  removedInternal,
		Grid:                  [3]int{cx, cy, cz},
		GridCells:             cells,
		Before:                beforeSummary,
		After:                 afterSummary,
		Validation:            val,
		ShellPolicyNotes:      policy,
		ElapsedMS:             float64(time.Since(start)) / 1e6,
	}
	return SourceUnionResult{Mesh: afterMesh, Report: rep}, nil
}

func maxCoordDiff(b Box) float64 {
	m := 0.0
	for k := 0; k < 3; k++ {
		m = max(m, math.Abs(b.Lo[k]), math.Abs(b.Hi[k]))
	}
	return m
}

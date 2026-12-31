package solver

import (
	"fmt"
	"math"
	"sort"
	"time"
)

// SourceRepairOptions configures conservative source-derived topology repair.
// Only no-reduction topology repair is implemented; NoReduce is kept explicit
// in the report and API.
type SourceRepairOptions struct {
	NoReduce      bool
	DetailSamples int
}

type SourceOperation struct {
	Order     int    `json:"order"`
	Operation string `json:"operation"`
	Count     int    `json:"count"`
	Detail    string `json:"detail,omitempty"`
}

type SourceVolumeVerification struct {
	Applicable            bool    `json:"applicable"`
	InputVolume           float64 `json:"inputVolume"`
	OutputVolume          float64 `json:"outputVolume"`
	Delta                 float64 `json:"delta"`
	RelativeChangePercent float64 `json:"relativeChangePercent"`
	Preserved             bool    `json:"preserved"`
	Reason                string  `json:"reason,omitempty"`
}

type SourceErrorMetrics struct {
	Applicable       bool         `json:"applicable"`
	SampleCount      int          `json:"sampleCount"`
	ForwardP95       float64      `json:"forwardP95"`
	ReverseP95       float64      `json:"reverseP95"`
	HighCurvatureP95 float64      `json:"highCurvatureP95"`
	WorstLocalP95    float64      `json:"worstLocalP95"`
	ForwardMax       float64      `json:"forwardMax"`
	ReverseMax       float64      `json:"reverseMax"`
	HighCurvatureMax float64      `json:"highCurvatureMax"`
	WorstLocalMax    float64      `json:"worstLocalMax"`
	ZeroClamp        float64      `json:"zeroClamp"`
	Detail           DetailReport `json:"detail"`
}

type SourceVerification struct {
	InputTopology            Topology                 `json:"inputTopology"`
	OutputTopology           Topology                 `json:"outputTopology"`
	InputFans                int                      `json:"inputFans"`
	InputWinding             int                      `json:"inputWinding"`
	OutputFans               int                      `json:"outputFans"`
	OutputWinding            int                      `json:"outputWinding"`
	InputBounds              Box                      `json:"inputBounds"`
	OutputBounds             Box                      `json:"outputBounds"`
	InputSpan                Vec                      `json:"inputSpan"`
	OutputSpan               Vec                      `json:"outputSpan"`
	BoundsMaxDelta           float64                  `json:"boundsMaxDelta"`
	BoundsExact              bool                     `json:"boundsExact"`
	CoordinatesUnchanged     bool                     `json:"coordinatesUnchanged"`
	SignedVolume             SourceVolumeVerification `json:"signedVolume"`
	SelfCrossingsBefore      int                      `json:"selfCrossingsBefore"`
	SelfCrossingsAfter       int                      `json:"selfCrossingsAfter"`
	ShellPairCrossingsBefore int                      `json:"shellPairCrossingsBefore"`
	ShellPairCrossingsAfter  int                      `json:"shellPairCrossingsAfter"`
	TotalCrossingsBefore     int                      `json:"totalCrossingsBefore"`
	TotalCrossingsAfter      int                      `json:"totalCrossingsAfter"`
	Errors                   SourceErrorMetrics       `json:"errors"`
	RuntimeMS                float64                  `json:"runtimeMs"`
}

// SourceRepairReport is the self-describing JSON report for source-derived
// topology repair. It never claims SourceFree or emits a DSH curve recipe.
type SourceRepairReport struct {
	Folds              *FoldAudit         `json:"folds,omitempty"`
	Mode               string             `json:"mode"`
	SourceDerived      bool               `json:"sourceDerived"`
	SourceFree         bool               `json:"sourceFree"`
	RecipeEmitted      bool               `json:"recipeEmitted"`
	Reduced            bool               `json:"reduced"`
	NoReduce           bool               `json:"noReduce"`
	Status             string             `json:"status"`
	FallbackReason     string             `json:"fallbackReason,omitempty"`
	InputTriangles     int                `json:"inputTriangles"`
	OutputTriangles    int                `json:"outputTriangles"`
	Before             SourceDiagnosis    `json:"before"`
	After              SourceDiagnosis    `json:"after"`
	AppliedOperations  []SourceOperation  `json:"appliedOperations"`
	Residual           []SourceFinding    `json:"residual"`
	UnsupportedReasons []string           `json:"unsupportedReasons"`
	Verification       SourceVerification `json:"verification"`
	Warnings           []string           `json:"warnings"`
	ElapsedMS          float64            `json:"elapsedMs"`
	DiagnosisBeforeMS  float64            `json:"diagnosisBeforeMs"`
	RepairMS           float64            `json:"repairMs"`
	DiagnosisAfterMS   float64            `json:"diagnosisAfterMs"`
	VerificationMS     float64            `json:"verificationMs"`
}

type SourceRepairResult struct {
	Mesh   Mesh               `json:"mesh"`
	Report SourceRepairReport `json:"report"`
}

// RepairSourceTopology performs conservative, coordinate-preserving source
// topology repair with no triangle reduction. Geometry is never reconstructed
// from a curve field, shells are never merged/dropped/capped, and every
// ambiguous residual defect is reported explicitly.
func RepairSourceTopology(input Scan) (SourceRepairResult, error) {
	return RepairSourceTopologyWithOptions(input, SourceRepairOptions{NoReduce: true})
}

// RepairSourceSurface is an alias for RepairSourceTopology.
func RepairSourceSurface(input Scan) (SourceRepairResult, error) {
	return RepairSourceTopology(input)
}

func RepairSourceTopologyWithOptions(input Scan, opts SourceRepairOptions) (SourceRepairResult, error) {
	return repairSourceTopologyWithOptionsCached(input, opts, nil, false)
}

func repairSourceTopologyWithOptionsCached(input Scan, opts SourceRepairOptions, cache *treeCache, bounded bool) (SourceRepairResult, error) {
	start := time.Now()
	if err := sourceValidateScan(input); err != nil {
		return SourceRepairResult{}, err
	}
	if opts.DetailSamples <= 0 {
		opts.DetailSamples = 4096
	}
	if opts.DetailSamples < 32 {
		opts.DetailSamples = 32
	}
	if opts.DetailSamples > 20000 {
		opts.DetailSamples = 20000
	}
	welded, merged := canonicalizeSourceScan(input)
	if TopologyOf(welded.Position, welded.Index).Components > 256 {
		return SourceRepairResult{}, fmt.Errorf("too many connected shells for bounded source repair; split into independent objects")
	}
	pos := make([]Vec, len(welded.Position)/3)
	for i := range pos {
		pos[i] = Vec{welded.Position[3*i], welded.Position[3*i+1], welded.Position[3*i+2]}
	}
	faces := make([][3]int, len(welded.Index)/3)
	for i := range faces {
		faces[i] = [3]int{welded.Index[3*i], welded.Index[3*i+1], welded.Index[3*i+2]}
	}

	beforeStart := time.Now()
	before := diagnoseCanonicalSource(welded, merged)
	beforeMS := float64(time.Since(beforeStart)) / 1e6

	repairStart := time.Now()
	var ops []SourceOperation
	addOp := func(operation string, count int, detail string) {
		if count <= 0 {
			return
		}
		ops = append(ops, SourceOperation{Order: len(ops) + 1, Operation: operation, Count: count, Detail: detail})
	}
	if len(merged) > 0 {
		addOp("weld_exact_vertices", len(merged), "exact equal-position vertex welding only; no epsilon weld")
	}

	// 1) Exact duplicate and reversed-duplicate face removal.
	var removedDup, removedRev, ambiguousGroups int
	faces, removedDup, removedRev, ambiguousGroups = sourceRemoveDuplicateFaces(pos, faces)
	if removedDup > 0 {
		addOp("remove_duplicate_faces", removedDup, "kept earliest face per undirected vertex key/orientation; duplicate copies removed")
	}
	if removedRev > 0 {
		addOp("remove_reversed_duplicate_faces", removedRev, "removed opposite-orientation duplicate faces unsupported by neighboring surface orientation")
	}
	if ambiguousGroups > 0 {
		// Residual diagnosis reports the ambiguous duplicate/reversed duplicate.
		_ = ambiguousGroups
	}

	// 2) Remove zero-length edge markers first, so they cannot disguise
	// a two-face seam as a high-valence edge. Repeat when splitting a
	// marker exposes a child. Only unfolding can propose nonzero markers.
	areaFloor := sourceAreaFloor(welded.Position, welded.Index)
	faces, degRemoved := sourceRemoveNullFaces(pos, faces, true)
	tjMarkers := 0
	for pass := 0; pass < 16; pass++ {
		var tm, dr int
		faces, tm, dr = sourceRepairTJunctions(pos, faces, areaFloor, bounded && before.Topology.Degenerate > 0)
		tjMarkers += tm

		degRemoved += dr
		if tm == 0 && dr == 0 {
			break
		}
	}
	if tjMarkers > 0 {
		addOp("split_t_junction_edges", tjMarkers, "shared long edges split at existing seam vertices")
	}
	if degRemoved > 0 {
		addOp("remove_degenerate_faces", degRemoved, "degenerate faces removed only when removal does not create new boundary edges")
	}

	// 3) Deterministic winding propagation and unambiguous closed-shell
	// orientation normalization.
	sourceWorkingSetBoundary()
	var consistencyFlips, invertedFlips, conflicts int
	faces, consistencyFlips, invertedFlips, conflicts = sourceRepairOrientation(pos, faces)
	if consistencyFlips > 0 {
		addOp("flip_faces_for_orientation_consistency", consistencyFlips, "faces flipped by deterministic shared-edge orientation propagation")
	}
	if invertedFlips > 0 {
		addOp("flip_inverted_closed_shells", invertedFlips, "standalone closed shells reoriented to positive signed volume")
	}
	if conflicts > 0 {
		// Conflict prevented flips; residual winding diagnosis reports it.
		_ = conflicts
	}

	out := compact(pos, faces)
	repairMS := float64(time.Since(repairStart)) / 1e6

	afterStart := time.Now()
	after := diagnoseCanonicalSource(Scan{Position: out.Position, Index: out.Index}, nil)
	afterMS := float64(time.Since(afterStart)) / 1e6

	verifyStart := time.Now()
	ver := sourceVerify(input, out, before, after, opts.DetailSamples, cache)
	verifyMS := float64(time.Since(verifyStart)) / 1e6

	residual := append([]SourceFinding(nil), after.Findings...)
	if residual == nil {
		residual = []SourceFinding{}
	}
	unsupported := make([]string, 0)
	benign := make([]string, 0)
	for _, f := range residual {
		if !f.Supported {
			unsupported = append(unsupported, f.Code)
		} else {
			benign = append(benign, f.Code)
		}
	}
	// A source-only repair must not claim clean output when geometry
	// changed. Bounds/coordinates and sampled errors are independent
	// evidence, not merely the post-operation topology counts.
	if !ver.BoundsExact || !ver.CoordinatesUnchanged || !ver.Errors.Applicable ||
		ver.Errors.ForwardMax != 0 || ver.Errors.ReverseMax != 0 ||
		ver.Errors.HighCurvatureMax != 0 || ver.Errors.WorstLocalMax != 0 {
		unsupported = append(unsupported, "source_geometry_verification_failed")
		residual = append(residual, SourceFinding{Code: "source_geometry_verification_failed", Count: 1, Supported: false, Detail: "source bounds, coordinates or independent surface samples changed"})
	}
	if ver.SignedVolume.Applicable && !ver.SignedVolume.Preserved {
		// A verified standalone inward shell may be reoriented; its
		// signed volume changes sign, not its geometric volume.
		sameMagnitude := math.Abs(math.Abs(ver.SignedVolume.OutputVolume)-math.Abs(ver.SignedVolume.InputVolume)) <= 1e-9*math.Abs(ver.SignedVolume.InputVolume)
		if invertedFlips == 0 || !sameMagnitude {
			unsupported = append(unsupported, "source_volume_verification_failed")
			residual = append(residual, SourceFinding{Code: "source_volume_verification_failed", Count: 1, Supported: false, Detail: "applicable material volume changed"})
		}
	}
	if SourceNestedOrientationAmbiguous(after) {
		unsupported = append(unsupported, "nested_shell_orientation_ambiguous")
		residual = append(residual, SourceFinding{Code: "nested_shell_orientation_ambiguous", Count: 1, Supported: false, Detail: "nested shell orientation does not unambiguously define cavity/material parity; retained unchanged"})
	}
	status := "clean"
	if len(unsupported) > 0 {
		status = "partial"
	} else if len(ops) > 0 {
		status = "repaired"
	}
	if ops == nil {
		ops = []SourceOperation{}
	}
	warnings := []string{
		"Source-derived topology repair only: Mode=source-repair, SourceDerived=true, SourceFree=false. This is NOT a source-free curve recipe and no DSH recipe is emitted.",
		"No triangle reduction/decimation was applied (-no-reduce semantics): the output mesh is the repaired input surface with original coordinates preserved.",
	}
	if len(unsupported) > 0 {
		warnings = append(warnings, fmt.Sprintf("Residual unsupported source topology (%v); output is partially diagnosed and must not be treated as a clean source-free recipe.", unsupported))
	}
	if len(benign) > 0 {
		warnings = append(warnings, fmt.Sprintf("Deliberately preserved source conditions: %v (no cap, fill, shell merge or island drop applied).", benign))
	}
	if status == "clean" && len(ops) == 0 {
		warnings = append(warnings, "Input topology required no repair and no supported local operation was applied; output geometry equals input.")
	}
	report := SourceRepairReport{
		Mode:               "source-repair",
		SourceDerived:      true,
		SourceFree:         false,
		RecipeEmitted:      false,
		Reduced:            false,
		NoReduce:           true,
		Status:             status,
		InputTriangles:     len(input.Index) / 3,
		OutputTriangles:    out.Triangles,
		Before:             before,
		After:              after,
		AppliedOperations:  ops,
		Residual:           residual,
		UnsupportedReasons: unsupported,
		Verification:       ver,
		Warnings:           warnings,
		ElapsedMS:          float64(time.Since(start)) / 1e6,
		DiagnosisBeforeMS:  beforeMS,
		RepairMS:           repairMS,
		DiagnosisAfterMS:   afterMS,
		VerificationMS:     verifyMS,
	}
	ver.RuntimeMS = report.ElapsedMS
	report.Verification = ver
	return SourceRepairResult{Mesh: out, Report: report}, nil
}

// Preserve nested shell geometry, but never silently certify an outward
// shell inside outward material as an inward cavity.
func SourceNestedOrientationAmbiguous(d SourceDiagnosis) bool {
	n := len(d.Shells)
	parent := make([]int, n)
	for i := range parent {
		parent[i] = -1
	}
	nested := false
	for _, p := range d.ShellPairs {
		if p.Relation != "nested_cavity" {
			continue
		}
		nested = true
		a, b := p.A, p.B
		va, vb := math.Abs(d.Shells[a].SignedVolume), math.Abs(d.Shells[b].SignedVolume)
		if math.Abs(va-vb) <= 1e-12*max(va, vb) {
			return true
		}
		outer, inner := a, b
		if vb > va {
			outer, inner = b, a
		}
		if parent[inner] < 0 || math.Abs(d.Shells[outer].SignedVolume) < math.Abs(d.Shells[parent[inner]].SignedVolume) {
			parent[inner] = outer
		}
	}
	if !nested {
		return false
	}
	for i, sh := range d.Shells {
		depth := 0
		for j := parent[i]; j >= 0; j = parent[j] {
			depth++
			if depth > n {
				return true
			}
		}
		if sh.ClosedManifold && (sh.SignedVolume == 0 || (sh.SignedVolume > 0) != (depth%2 == 0)) {
			return true
		}
	}
	return false
}

func sourceBuildEdgeInc(faces [][3]int) map[edgeKey][]sourceEdgeInc {
	inc := make(map[edgeKey][]sourceEdgeInc, len(faces)*3)
	for fi, f := range faces {
		for j := 0; j < 3; j++ {
			a, b := f[j], f[(j+1)%3]
			k := edge(a, b)
			inc[k] = append(inc[k], sourceEdgeInc{face: fi, a: a, b: b})
		}
	}
	return inc
}

func sourceFaceCycle3(f [3]int) [3]int {
	a, b, c := f[0], f[1], f[2]
	if b < a && b <= c {
		a, b, c = f[1], f[2], f[0]
	} else if c < a && c < b {
		a, b, c = f[2], f[0], f[1]
	}
	return [3]int{a, b, c}
}

// sourceRemoveDuplicateFaces removes exact same-orientation duplicates and
// opposite-orientation duplicates only when neighboring face orientation
// unambiguously identifies the extra copy. Ambiguous reversed duplicates (for
// example two closed solids sharing a face) are left untouched.
func sourceRemoveDuplicateFaces(pos []Vec, faces [][3]int) (out [][3]int, removedDup, removedRev, ambiguousGroups int) {
	nf := len(faces)
	if nf == 0 {
		return faces, 0, 0, 0
	}
	edgeInc := sourceBuildEdgeInc(faces)
	type group struct {
		faces []int
	}
	idxByKey := map[[3]int]int{}
	groups := make([]group, 0)
	for fi, f := range faces {
		k := [3]int{f[0], f[1], f[2]}
		sort.Ints(k[:])
		gi, ok := idxByKey[k]
		if !ok {
			gi = len(groups)
			idxByKey[k] = gi
			groups = append(groups, group{})
		}
		groups[gi].faces = append(groups[gi].faces, fi)
	}
	remove := make([]bool, nf)
	removedDup = 0
	removedRev = 0
	for _, g := range groups {
		if len(g.faces) <= 1 {
			continue
		}
		groupSet := map[int]bool{}
		for _, fi := range g.faces {
			groupSet[fi] = true
		}
		// Group faces by cyclic orientation, keeping first occurrence order.
		type orientGroup struct {
			cycle [3]int
			faces []int
		}
		var og []orientGroup
		for _, fi := range g.faces {
			cyc := sourceFaceCycle3(faces[fi])
			found := -1
			for oi := range og {
				if og[oi].cycle == cyc {
					found = oi
					break
				}
			}
			if found < 0 {
				found = len(og)
				og = append(og, orientGroup{cycle: cyc})
			}
			og[found].faces = append(og[found].faces, fi)
		}
		if len(og) == 1 {
			// Same-orientation duplicates: keep earliest.
			for _, fi := range og[0].faces[1:] {
				remove[fi] = true
				removedDup++
			}
			continue
		}
		// Opposite orientations exist. Score each orientation by how many
		// outside neighboring faces traverse its edges in the opposite
		// direction (consistent manifold support).
		scores := make([]int, len(og))
		outsideAny := false
		for oi, o := range og {
			rep := o.faces[0]
			f := faces[rep]
			score := 0
			for j := 0; j < 3; j++ {
				a, b := f[j], f[(j+1)%3]
				if a == b {
					continue
				}
				k := edge(a, b)
				for _, inc := range edgeInc[k] {
					if groupSet[inc.face] {
						continue
					}
					outsideAny = true
					if inc.a == b && inc.b == a {
						score++
					} else if inc.a == a && inc.b == b {
						score--
					}
				}
			}
			scores[oi] = score
		}
		best := 0
		second := math.MinInt
		for i := 1; i < len(scores); i++ {
			if scores[i] > scores[best] {
				second = scores[best]
				best = i
			} else if scores[i] > second {
				second = scores[i]
			}
		}
		if len(scores) > 1 {
			second = scores[0]
			if best == 0 {
				second = scores[1]
			}
			for i, sc := range scores {
				if i == best {
					continue
				}
				if sc > second {
					second = sc
				}
			}
		}
		if second == math.MinInt {
			second = -1 << 30
		}
		// Determine keeper orientation.
		keepOri := best
		if len(scores) > 1 && scores[best] == second {
			if !outsideAny {
				// Isolated double-sided face pair: keep earliest orientation.
				keepOri = 0
			} else {
				// Ambiguous: opposite orientations are both supported by
				// surrounding geometry (e.g. touching solids sharing a face).
				ambiguousGroups++
				continue
			}
		}
		// Keeper orientation wins. Keep its earliest face; remove same
		// orientation extras and all opposite orientation faces.
		for oi, o := range og {
			if oi == keepOri {
				for _, fi := range o.faces[1:] {
					remove[fi] = true
					removedDup++
				}
			} else {
				for _, fi := range o.faces {
					remove[fi] = true
					removedRev++
				}
			}
		}
	}
	// Guard against dropping an entire duplicate shell: if all selected
	// removals as a group form a closed nondegenerate surface, treat it as an
	// ambiguous duplicate shell and keep everything.
	var removedList []int
	for fi, r := range remove {
		if r {
			removedList = append(removedList, fi)
		}
	}
	if len(removedList) > 0 && sourceSubsetFormsClosedShell(pos, faces, removedList) {
		return faces, 0, 0, ambiguousGroups + 1
	}
	out = make([][3]int, 0, nf-len(removedList))
	for fi, f := range faces {
		if remove[fi] {
			continue
		}
		out = append(out, f)
	}
	return out, removedDup, removedRev, ambiguousGroups
}

func sourceSubsetFormsClosedShell(pos []Vec, faces [][3]int, subset []int) bool {
	if len(subset) == 0 {
		return false
	}
	counts := map[edgeKey]int{}
	for _, fi := range subset {
		f := faces[fi]
		if sourceFaceDegenerate(pos, f, 0) && sourceCollinear(pos[f[0]], pos[f[1]], pos[f[2]]) {
			return false
		}
		for j := 0; j < 3; j++ {
			counts[edge(f[j], f[(j+1)%3])]++
		}
	}
	for _, n := range counts {
		if n != 2 {
			return false
		}
	}
	return len(counts) > 0
}

// A near seam must be thin locally as well as small at model scale.
// Up to twice the diagnostic area threshold, also consider
// long edges whose relative altitude is within two float32 ulps. Such
// proposals are only made on already defective references. They still
// need an independent whole-prepass correspondence proof.
func sourceRepairTJunctions(pos []Vec, faces [][3]int, floor float64, bounded bool) (out [][3]int, tjMarkers, degRemoved int) {
	type request struct {
		marker sourceTJunction
		id     int
	}
	var requests []request
	flagged := make([]bool, len(faces))
	for i, f := range faces {
		n := sourceFaceCross(pos, f)
		if !smallArea(n, 2*floor) {
			continue
		}
		m, ok := sourceMarker(pos, f, bounded)
		if !ok {
			continue
		}
		if !smallArea(n, floor) {
			e := sub(pos[m.u], pos[m.v])
			if !bounded || norm(n) > 0x1p-22*dot(e, e) {
				continue
			}
		}
		flagged[i] = true
		requests = append(requests, request{m, i})
	}
	work := faces
	if len(requests) > 0 {
		// One split per partner per pass. With exactly two incident faces
		// the oriented replacement has the same four outer edges and two
		// opposite uses of a previously absent diagonal. No hole can open.
		inc := sourceBuildEdgeInc(faces)
		type split struct{ side, w int }
		cuts := make(map[int]split)
		used := make(map[edgeKey]bool)
		remove := make([]bool, len(faces))
		for _, r := range requests {
			m := r.marker
			adj := inc[m.edgeKey]
			if len(adj) != 2 {
				continue
			}
			j := adj[0].face + adj[1].face - r.id
			if flagged[j] {
				continue
			}
			if _, busy := cuts[j]; busy {
				continue
			}
			f := faces[j]
			for k, u := range f {
				v, d := f[(k+1)%3], f[(k+2)%3]
				if edge(u, v) != m.edgeKey || m.w == d {
					continue
				}
				diagonal := edge(m.w, d)
				if used[diagonal] || len(inc[diagonal]) != 0 {
					continue
				}
				if bounded && !sourceCollinear(pos[m.u], pos[m.v], pos[m.w]) {
					if u != m.v || v != m.u || len(inc[edge(u, m.w)]) != 2 || len(inc[edge(v, m.w)]) != 2 {
						continue
					}
				}
				cuts[j] = split{k, m.w}
				used[diagonal] = true
				remove[r.id] = true
				break
			}
		}
		tjMarkers = len(cuts)
		if tjMarkers > 0 {
			work = make([][3]int, 0, len(faces))
			for i, f := range faces {
				if remove[i] {
					continue
				}
				if s, ok := cuts[i]; ok {
					k := s.side
					a, b, c := f[k], f[(k+1)%3], f[(k+2)%3]
					work = append(work, [3]int{a, s.w, c}, [3]int{s.w, b, c})
				} else {
					work = append(work, f)
				}
			}
		}
	}
	out, degRemoved = sourceRemoveCollapsed(pos, work)
	return out, tjMarkers, degRemoved
}

func sourceSignedVolumeFaces(pos []Vec, faces [][3]int, comp []int, parity []int, center Vec) float64 {
	vol := 0.0
	for _, fi := range comp {
		f := faces[fi]
		p0 := sub(pos[f[0]], center)
		p1 := sub(pos[f[1]], center)
		p2 := sub(pos[f[2]], center)
		if parity[fi] == 1 {
			p1, p2 = p2, p1
		}
		vol += dot(p0, cross(p1, p2)) / 6
	}
	return vol
}

// sourceRepairOrientation propagates consistent face orientation over shared
// 2-incidence edges and only flips where unambiguous. Standalone closed shells
// are normalized to positive signed volume; nested cavities/intersecting or
// touching shells keep their existing global orientation (minimal flips).
func sourceRepairOrientation(pos []Vec, faces [][3]int) (out [][3]int, consistencyFlips, invertedFlips, conflicts int) {
	nf := len(faces)
	if nf == 0 {
		return faces, 0, 0, 0
	}
	edgeInc := sourceBuildEdgeInc(faces)
	type adjEdge struct {
		other int
		xor   int
	}
	adj := make([][]adjEdge, nf)
	dirOnKey := func(a, b int, k edgeKey) int {
		if a == k[0] && b == k[1] {
			return 1
		}
		return -1
	}
	for fi, f := range faces {
		for j := 0; j < 3; j++ {
			a, b := f[j], f[(j+1)%3]
			if a == b {
				continue
			}
			k := edge(a, b)
			inc := edgeInc[k]
			if len(inc) != 2 {
				continue
			}
			var self, other *sourceEdgeInc
			for idx := range inc {
				if inc[idx].face == fi {
					self = &inc[idx]
				} else {
					other = &inc[idx]
				}
			}
			if self == nil {
				for idx := range inc {
					if inc[idx].a == a && inc[idx].b == b {
						self = &inc[idx]
						break
					}
				}
			}
			if other == nil || other.face == fi {
				continue
			}
			if self != nil && self.face != fi {
				// fall back to matching directed edge; degenerate face has same
				// edge twice, leave ambiguous.
				continue
			}
			d1 := dirOnKey(a, b, k)
			d2 := dirOnKey(other.a, other.b, k)
			x := 0
			if d1 == d2 {
				x = 1
			}
			adj[fi] = append(adj[fi], adjEdge{other: other.face, xor: x})
		}
	}
	visited := make([]bool, nf)
	parity := make([]int, nf)
	for start := 0; start < nf; start++ {
		if visited[start] {
			continue
		}
		comp := make([]int, 0)
		queue := []int{start}
		visited[start] = true
		parity[start] = 0
		conflict := false
		for head := 0; head < len(queue); head++ {
			f := queue[head]
			comp = append(comp, f)
			for _, e := range adj[f] {
				want := parity[f] ^ e.xor
				if !visited[e.other] {
					visited[e.other] = true
					parity[e.other] = want
					queue = append(queue, e.other)
				} else if parity[e.other] != want {
					conflict = true
				}
			}
		}
		if conflict {
			conflicts++
			continue
		}
		anyNonManifold := false
		anyBoundary := false
		for _, fi := range comp {
			for j := 0; j < 3; j++ {
				k := edge(faces[fi][j], faces[fi][(j+1)%3])
				n := len(edgeInc[k])
				if n > 2 {
					anyNonManifold = true
				}
				if n == 1 {
					anyBoundary = true
				}
			}
		}
		closedClean := !anyNonManifold && !anyBoundary
		cntP := 0
		for _, fi := range comp {
			cntP += parity[fi]
		}
		chosen := append([]int(nil), parity...)
		flipCount := cntP
		flipKind := "consistency"
		if closedClean {
			lo := Vec{math.Inf(1), math.Inf(1), math.Inf(1)}
			hi := Vec{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
			for _, fi := range comp {
				for _, v := range faces[fi] {
					for k := 0; k < 3; k++ {
						lo[k] = min(lo[k], pos[v][k])
						hi[k] = max(hi[k], pos[v][k])
					}
				}
			}
			center := mul(add(lo, hi), .5)
			vp := sourceSignedVolumeFaces(pos, faces, comp, parity, center)
			if cntP == 0 && vp >= 0 {
				// Already consistent and positive (the overwhelmingly common
				// clean case); no relation analysis or flips needed.
				continue
			}
			if (cntP > 0 || vp < 0) && sourceCompStandaloneShell(pos, faces, comp, edgeInc) {
				if vp < 0 {
					for _, fi := range comp {
						chosen[fi] = parity[fi] ^ 1
					}
					flipCount = len(comp) - cntP
					if cntP == 0 {
						flipKind = "inverted"
					} else {
						flipKind = "consistency"
					}
				}
			} else {
				// Nested/intersecting/touching or ambiguous shell: preserve
				// global orientation; only choose minimal flips.
				if cntP == 0 {
					continue
				}
				if cntP > len(comp)-cntP {
					for _, fi := range comp {
						chosen[fi] = parity[fi] ^ 1
					}
					flipCount = len(comp) - cntP
				}
			}
		} else {
			if cntP == 0 {
				continue
			}
			if cntP > len(comp)-cntP {
				for _, fi := range comp {
					chosen[fi] = parity[fi] ^ 1
				}
				flipCount = len(comp) - cntP
			}
		}
		if flipCount <= 0 {
			continue
		}
		for _, fi := range comp {
			if chosen[fi] == 1 {
				faces[fi][1], faces[fi][2] = faces[fi][2], faces[fi][1]
			}
		}
		if flipKind == "inverted" {
			invertedFlips += flipCount
		} else {
			consistencyFlips += flipCount
		}
	}
	return faces, consistencyFlips, invertedFlips, conflicts
}

func sourceScanFromFaces(pos []Vec, faces [][3]int, subset []int) Scan {
	remap := map[int]int{}
	out := Scan{}
	for _, fi := range subset {
		for _, old := range faces[fi] {
			j, ok := remap[old]
			if !ok {
				j = len(out.Position) / 3
				remap[old] = j
				p := pos[old]
				out.Position = append(out.Position, p[:]...)
			}
			out.Index = append(out.Index, j)
		}
	}
	return out
}

// sourceCompStandaloneShell reports whether comp is a clean closed shell that
// is not nested inside another shell and neither intersects nor touches any
// other shell (other disjoint shells with overlapping bounding boxes are okay).
func sourceCompStandaloneShell(pos []Vec, faces [][3]int, comp []int, edgeInc map[edgeKey][]sourceEdgeInc) bool {
	compSet := map[int]bool{}
	for _, fi := range comp {
		compSet[fi] = true
	}
	// Vertex-connected grouping across all faces: any outside face sharing a
	// vertex means pinched/touching/shared-shell contact, so not standalone.
	nf := len(faces)
	par := make([]int, nf)
	for i := range par {
		par[i] = i
	}
	find := func(x int) int {
		for par[x] != x {
			par[x] = par[par[x]]
			x = par[x]
		}
		return x
	}
	union := func(a, b int) {
		ra, rb := find(a), find(b)
		if ra != rb {
			par[rb] = ra
		}
	}
	firstV := map[int]int{}
	for fi, f := range faces {
		for _, v := range f {
			if first, ok := firstV[v]; ok {
				union(first, fi)
			} else {
				firstV[v] = fi
			}
		}
	}
	root := find(comp[0])
	for fi := range compSet {
		if find(fi) != root {
			return false
		}
	}
	groupCount := map[int]int{}
	for fi := 0; fi < nf; fi++ {
		groupCount[find(fi)]++
	}
	if groupCount[root] != len(comp) {
		return false
	}
	// Collect other vertex-connected components in deterministic first-face order.
	var otherRoots []int
	seenRoot := map[int]bool{root: true}
	for fi := 0; fi < nf; fi++ {
		r := find(fi)
		if seenRoot[r] {
			continue
		}
		seenRoot[r] = true
		otherRoots = append(otherRoots, r)
	}
	if len(otherRoots) == 0 {
		return true
	}
	compScan := sourceScanFromFaces(pos, faces, comp)
	clo, chi, okC := referencedBounds(compScan.Position, compScan.Index)
	if !okC {
		return false
	}
	compBox := Box{Lo: clo, Hi: chi}
	// Global extent for tolerances.
	lo := Vec{math.Inf(1), math.Inf(1), math.Inf(1)}
	hi := Vec{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for _, f := range faces {
		for _, v := range f {
			for k := 0; k < 3; k++ {
				lo[k] = min(lo[k], pos[v][k])
				hi[k] = max(hi[k], pos[v][k])
			}
		}
	}
	extent := 0.0
	for k := 0; k < 3; k++ {
		extent = max(extent, hi[k]-lo[k])
	}
	eps := extent * 1e-9
	for _, r := range otherRoots {
		var subset []int
		for fi := 0; fi < nf; fi++ {
			if find(fi) == r {
				subset = append(subset, fi)
			}
		}
		otherScan := sourceScanFromFaces(pos, faces, subset)
		olo, ohi, okO := referencedBounds(otherScan.Position, otherScan.Index)
		if !okO {
			continue
		}
		otherBox := Box{Lo: olo, Hi: ohi}
		if !overlap(compBox, otherBox) {
			continue
		}
		if crossingsBetweenScans(compScan, otherScan) > 0 {
			return false
		}
		// comp is nested inside other?
		if boxContains(otherBox, compBox, eps) && allVerticesInside(compScan, otherScan) {
			return false
		}
		sep := sourceMinSurfaceSeparation(compScan, otherScan, eps*100)
		if finite(sep) && sep <= eps*100 {
			return false
		}
	}
	return true
}

func sourceVerify(input Scan, out Mesh, before, after SourceDiagnosis, detailSamples int, cache *treeCache) SourceVerification {
	stageInc(scSourceVerify)
	sourceWorkingSetBoundary()
	v := SourceVerification{}
	v.InputTopology = TopologyOf(input.Position, input.Index)
	v.OutputTopology = TopologyOf(out.Position, out.Index)
	v.InputFans, v.InputWinding = ManifoldFans(input.Index, len(input.Position)/3)
	v.OutputFans, v.OutputWinding = ManifoldFans(out.Index, out.Vertices)
	ilo, ihi, iok := referencedBounds(input.Position, input.Index)
	olo, ohi, ook := referencedBounds(out.Position, out.Index)
	if iok {
		v.InputBounds = Box{Lo: ilo, Hi: ihi}
		v.InputSpan = sub(ihi, ilo)
	}
	if ook {
		v.OutputBounds = Box{Lo: olo, Hi: ohi}
		v.OutputSpan = sub(ohi, olo)
	}
	if iok && ook {
		maxDelta := 0.0
		for k := 0; k < 3; k++ {
			maxDelta = max(maxDelta, math.Abs(olo[k]-ilo[k]), math.Abs(ohi[k]-ihi[k]), math.Abs((ohi[k]-olo[k])-(ihi[k]-ilo[k])))
		}
		v.BoundsMaxDelta = maxDelta
		v.BoundsExact = maxDelta == 0
	}
	// Every output coordinate must exactly equal an input coordinate.
	inCoords := make(map[Vec]bool, len(input.Position)/3)
	for i := 0; i < len(input.Position)/3; i++ {
		inCoords[Vec{input.Position[3*i], input.Position[3*i+1], input.Position[3*i+2]}] = true
	}
	coordsOK := true
	for i := 0; i < len(out.Position)/3; i++ {
		p := Vec{out.Position[3*i], out.Position[3*i+1], out.Position[3*i+2]}
		if !inCoords[p] {
			coordsOK = false
			break
		}
	}
	v.CoordinatesUnchanged = coordsOK

	// Signed volume before/after (always reported; applicability requires
	// closed consistently wound non-intersecting valid inputs and outputs).
	vi, _ := signedVolumeArea(input.Position, input.Index)
	vo, _ := signedVolumeArea(out.Position, out.Index)
	if !finite(vi) {
		vi = 0
	}
	if !finite(vo) {
		vo = 0
	}
	sv := SourceVolumeVerification{
		InputVolume:  vi,
		OutputVolume: vo,
		Delta:        vo - vi,
	}
	if finite(vi) && finite(vo) {
		if vi != 0 {
			sv.RelativeChangePercent = 100 * (vo - vi) / vi
		}
		tol := 1e-9 * math.Abs(vi)
		sv.Preserved = math.Abs(vo-vi) <= tol
	}
	// Degenerate zero/near-zero-area seam markers do not change signed volume,
	// so a closed input with only degenerate marker faces can still use the
	// volume check; non-manifold/duplicate/boundary/winding defects cannot.
	// A zero-area T marker can cause illegal contacts between the
	// long edge and its subedges. Require an exact partition proof and
	// a clear post-audit before treating these as a volume-neutral seam.
	cleanBefore := before.TotalCrossings == 0
	if !cleanBefore && before.ShellPairCrossings == 0 && after.TotalCrossings == 0 && v.InputTopology.Degenerate > 0 && v.CoordinatesUnchanged {
		onlyContacts := true
		for _, sh := range before.Shells {
			if sh.ProperCrossings > 0 || sh.ConflictLimitReached {
				onlyContacts = false
			}
		}
		cleanBefore = onlyContacts && seamCoverage(input, out)
	}
	sv.Applicable = v.InputTopology.Boundary == 0 && v.InputTopology.NonManifold == 0 &&
		v.InputTopology.DuplicateFaces == 0 && closedForVolume(v.OutputTopology) &&
		v.InputFans == 0 && v.InputWinding == 0 && v.OutputFans == 0 && v.OutputWinding == 0 &&
		cleanBefore && after.TotalCrossings == 0
	if !sv.Applicable {
		sv.Reason = "requires closed, consistently wound, non-intersecting inputs and outputs"
	}
	v.SignedVolume = sv

	v.SelfCrossingsBefore = before.SelfCrossings
	v.SelfCrossingsAfter = after.SelfCrossings
	v.ShellPairCrossingsBefore = before.ShellPairCrossings
	v.ShellPairCrossingsAfter = after.ShellPairCrossings
	v.TotalCrossingsBefore = before.TotalCrossings
	v.TotalCrossingsAfter = after.TotalCrossings

	// Two-way / high-curvature / local error metrics against the original
	// non-degenerate source surface. Exact topology-only repair yields zero
	// (values within a tiny numerical clamp are reported as exact 0).
	ref := Scan{Position: input.Position}
	for i := 0; i < len(input.Index); i += 3 {
		f := [3]int{input.Index[i], input.Index[i+1], input.Index[i+2]}
		pa, pb, pc := Vec{}, Vec{}, Vec{}
		if 3*f[0]+2 < len(input.Position) {
			pa = Vec{input.Position[3*f[0]], input.Position[3*f[0]+1], input.Position[3*f[0]+2]}
		}
		if 3*f[1]+2 < len(input.Position) {
			pb = Vec{input.Position[3*f[1]], input.Position[3*f[1]+1], input.Position[3*f[1]+2]}
		}
		if 3*f[2]+2 < len(input.Position) {
			pc = Vec{input.Position[3*f[2]], input.Position[3*f[2]+1], input.Position[3*f[2]+2]}
		}
		if cross(sub(pb, pa), sub(pc, pa)) == (Vec{}) && sourceCollinear(pa, pb, pc) {
			continue
		}
		ref.Index = append(ref.Index, f[:]...)
	}
	if len(ref.Index) > 0 && out.Triangles > 0 {

		extent := 0.0
		if iok {
			for k := 0; k < 3; k++ {
				extent = max(extent, ihi[k]-ilo[k])
			}
		}
		detail := validateDetailGrid(ref, out, detailSamples, cache, mul(add(ilo, ihi), .5), extent/10)
		zeroTol := 1e-12 * extent
		clamp := func(s DistStats) DistStats {
			if math.Abs(s.P95) <= zeroTol {
				s.P95 = 0
			}
			if math.Abs(s.Mean) <= zeroTol {
				s.Mean = 0
			}
			if math.Abs(s.Max) <= zeroTol {
				s.Max = 0
			}
			return s
		}
		detail.Area = clamp(detail.Area)
		detail.ReverseArea = clamp(detail.ReverseArea)
		detail.HighCurvature = clamp(detail.HighCurvature)
		worstP95 := 0.0
		worstMax := 0.0
		for i := range detail.WorstBins {
			detail.WorstBins[i].Stats = clamp(detail.WorstBins[i].Stats)
			worstP95 = max(worstP95, detail.WorstBins[i].Stats.P95)
			worstMax = max(worstMax, detail.WorstBins[i].Stats.Max)
		}
		v.Errors = SourceErrorMetrics{
			Applicable:       true,
			SampleCount:      detail.SampleCount,
			ForwardP95:       detail.Area.P95,
			ReverseP95:       detail.ReverseArea.P95,
			HighCurvatureP95: detail.HighCurvature.P95,
			WorstLocalP95:    worstP95,
			ForwardMax:       detail.Area.Max,
			ReverseMax:       detail.ReverseArea.Max,
			HighCurvatureMax: detail.HighCurvature.Max,
			WorstLocalMax:    worstMax,
			ZeroClamp:        zeroTol,
			Detail:           detail,
		}
	}
	return v
}

// Start with all collapsed faces absent. Restore one incident face for
// each newly exposed edge, including edges exposed by a restoration.
// Counts only increase. Each edge is revisited at most once and each face
// restored at most once. Original face order breaks ties deterministically.
func sourceRemoveCollapsed(pos []Vec, work [][3]int) ([][3]int, int) {
	return sourceRemoveNullFaces(pos, work, false)
}

func sourceRemoveNullFaces(pos []Vec, work [][3]int, repeatedOnly bool) ([][3]int, int) {
	remove := make([]bool, len(work))
	n := 0
	for i, f := range work {
		if repeatedOnly && f[0] != f[1] && f[1] != f[2] && f[2] != f[0] {
			continue
		}
		if sourceFaceDegenerate(pos, f, 0) && sourceCollinear(pos[f[0]], pos[f[1]], pos[f[2]]) {
			remove[i] = true
			n++
		}
	}
	if n == 0 {
		return work, 0
	}
	type record struct{ full, live, last, prev int }
	counts := make(map[edgeKey]record, 3*n)
	var keys []edgeKey
	for i, f := range work {
		if !remove[i] {
			continue
		}
		for j, a := range f {
			k := edge(a, f[(j+1)%3])
			r := counts[k]
			if r.full == 0 {
				keys = append(keys, k)
			}
			r.full++
			if r.last != i {
				r.prev, r.last = r.last, i
			}
			counts[k] = r
		}
	}
	for i, f := range work {
		if remove[i] {
			continue
		}
		for j, a := range f {
			k := edge(a, f[(j+1)%3])
			if r, ok := counts[k]; ok {
				r.full++
				r.live++
				counts[k] = r
			}
		}
	}
	for len(keys) > 0 {
		k := keys[0]
		keys = keys[1:]
		r := counts[k]
		if r.live != 1 || r.full == 1 {
			continue
		}
		i := r.last
		if !remove[i] {
			// If the previous restoration contributed the only live use,
			// the previous distinct candidate must still be available.
			i = r.prev
			if !remove[i] {
				return work, 0
			}
		}
		n--
		remove[i] = false
		f := work[i]
		for j, a := range f {
			other := edge(a, f[(j+1)%3])
			q := counts[other]
			q.live++
			counts[other] = q
			if q.live == 1 {
				keys = append(keys, other)
			}
		}
	}
	out := make([][3]int, 0, len(work)-n)
	for i, f := range work {
		if !remove[i] {
			out = append(out, f)
		}
	}
	return out, n
}

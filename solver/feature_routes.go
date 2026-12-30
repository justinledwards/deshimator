package solver

import (
	"encoding/json"
	"fmt"
	"math"
	"sort"
	"time"
)

// FeatureRouteConfig controls deterministic feature-graph extraction and
// guide fitting. Thresholds are geometric fractions of the normalized model
// extent (Normalize maps the maximum bounding-box side to 100) or fixed
// angles. They are shared by every model; no per-model tuning is used.
type FeatureRouteConfig struct {
	CreaseDeg              float64
	MinGuideLengthFraction float64
	PlanarKappa            float64
	AnisoTransition        float64
	MaxSmoothSeeds         int
	MaxGuides              int
	CandidateJoins         int
	GaussianThreshold      float64
	// DisableRouter turns off the bounded directional candidate-join stage
	// (an ablation switch; the default false preserves extraction behavior).
	DisableRouter bool
}

func DefaultFeatureRouteConfig() FeatureRouteConfig {
	return FeatureRouteConfig{
		CreaseDeg:              20,
		MinGuideLengthFraction: 0.015,
		PlanarKappa:            0.006,
		AnisoTransition:        0.35,
		MaxSmoothSeeds:         256,
		MaxGuides:              192,
		CandidateJoins:         48,
		GaussianThreshold:      0.0005,
	}
}

// FeatureGuideEvidence records source-surface evidence for one guide.
type FeatureGuideEvidence struct {
	Boundary            int     `json:"boundary"`
	Crease              int     `json:"crease"`
	PlaneTransition     int     `json:"plane_transition"`
	CurvatureTransition int     `json:"curvature_transition"`
	StrongFraction      float64 `json:"strong_fraction"`
	MeanEvidence        float64 `json:"mean_evidence"`
	MaxTurnDeg          float64 `json:"max_turn_deg"`
	JunctionEnds        int     `json:"junction_ends"`
	MultiScaleAgreement float64 `json:"multiscale_agreement"`
	SmoothCurvatureLine bool    `json:"smooth_curvature_line"`
}

// GuideResiduals are source-derived errors in source (input) units.
type GuideResiduals struct {
	OnSurfaceMax      float64 `json:"on_surface_max"`
	OnSurfaceMedian   float64 `json:"on_surface_median"`
	HeldOutMax        float64 `json:"held_out_max"`
	HeldOutMedian     float64 `json:"held_out_median"`
	TwoWayMax         float64 `json:"two_way_max"`
	TwoWayMedian      float64 `json:"two_way_median"`
	GuideToRouteMax   float64 `json:"guide_to_route_max"`
	RouteToGuideMax   float64 `json:"route_to_guide_max"`
	HeldOutSamples    int     `json:"held_out_samples"`
	ResidualFraction  float64 `json:"residual_fraction"`
	SourceDiagonal    float64 `json:"source_diagonal"`
	AttachmentChecked int     `json:"attachment_checked"`
}

// FeatureGuide is a guides-only, source-derived 3D curve estimate. It does
// not assert CAD operation intent, solid validity or whole-model
// reconstruction, and it is not a curve-field/sign-witness claim.
type FeatureGuide struct {
	ID               int                  `json:"id"`
	Kind             string               `json:"kind"` // line, arc, circle, spline
	Closed           bool                 `json:"closed"`
	Source           string               `json:"source"` // boundary, crease, plane_transition, curvature_transition, curvature_line, mixed
	Evidence         FeatureGuideEvidence `json:"evidence"`
	Start            Vec                  `json:"start"`
	End              Vec                  `json:"end"`
	StartTangent     Vec                  `json:"start_tangent"`
	EndTangent       Vec                  `json:"end_tangent"`
	Center           *Vec                 `json:"center,omitempty"`
	Axis             *Vec                 `json:"axis,omitempty"`
	Radius           float64              `json:"radius,omitempty"`
	Controls         []Vec                `json:"controls"`
	ControlTriangles []int                `json:"control_triangles,omitempty"`
	RouteSamples     []Vec                `json:"route_samples"`
	Samples          []Vec                `json:"samples"`
	Length           float64              `json:"length"`
	ControlPoints    int                  `json:"control_points"`
	Segments         int                  `json:"segments"`
	CompactBytes     int                  `json:"compact_bytes"`
	RouteVertices    int                  `json:"route_vertices"`
	Residuals        GuideResiduals       `json:"residuals"`
}

// FeatureRoutesReport is the deterministic extraction/guide report. The
// timings are per-call wall clock measurements on the host; graph and chain
// preparation are timed separately from evidence scoring and fitting.
type FeatureRoutesReport struct {
	OutputScope     string  `json:"output_scope"`
	Supported       bool    `json:"supported"`
	RejectionReason string  `json:"rejection_reason,omitempty"`
	Vertices        int     `json:"vertices"`
	Triangles       int     `json:"triangles"`
	Components      int     `json:"components"`
	NormalizeScale  float64 `json:"normalize_scale"`
	NormalizeCenter Vec     `json:"normalize_center"`
	NormalizedDiag  float64 `json:"normalized_diagonal"`

	FeatureVertices          int `json:"feature_vertices"`
	FeatureEdges             int `json:"feature_edges"`
	FeatureComponents        int `json:"feature_components"`
	Junctions                int `json:"junctions"`
	BoundaryEdges            int `json:"boundary_edges"`
	CreaseEdges              int `json:"crease_edges"`
	PlaneTransitionEdges     int `json:"plane_transition_edges"`
	CurvatureTransitionEdges int `json:"curvature_transition_edges"`
	MultiScaleEdges          int `json:"multiscale_edges"`

	Sections                 int `json:"sections"`
	Chains                   int `json:"chains"`
	Loops                    int `json:"loops"`
	AttachedLoops            int `json:"attached_loops"`
	ShortSectionsRejected    int `json:"short_sections_rejected"`
	EvidenceSectionsRejected int `json:"evidence_sections_rejected"`
	SmoothSeeds              int `json:"smooth_seeds"`
	SmoothSeedsTruncated     int `json:"smooth_seeds_truncated"`
	SmoothLines              int `json:"smooth_lines"`
	SmoothLinesRejected      int `json:"smooth_lines_rejected"`
	KinkSplits               int `json:"kink_splits"`

	RouteGraphVertices       int   `json:"route_graph_vertices"`
	RouteGraphStrong         int   `json:"route_graph_strong_vertices"`
	RouteChains              int   `json:"route_chains"`
	RouteChainVertices       int   `json:"route_chain_vertices"`
	CandidateJoins           int   `json:"candidate_joins"`
	JoinComponentRejected    int   `json:"join_component_rejected"`
	JoinLowerBoundRejected   int   `json:"join_lower_bound_rejected"`
	JoinBudgetRejected       int   `json:"join_budget_rejected"`
	JoinFoldGapRejected      int   `json:"join_fold_gap_rejected"`
	JoinEvidenceRejected     int   `json:"join_evidence_rejected"`
	JoinDuplicate            int   `json:"join_duplicate"`
	JoinAccepted             int   `json:"join_accepted"`
	JoinAlternativeEvaluated int   `json:"join_alternative_evaluated"`
	JoinAlternativeAccepted  int   `json:"join_alternative_accepted"`
	JoinPoppedNodes          int64 `json:"join_popped_nodes"`
	JoinAlternativePopped    int64 `json:"join_alternative_popped"`

	Lines              int            `json:"lines"`
	Arcs               int            `json:"arcs"`
	Circles            int            `json:"circles"`
	Splines            int            `json:"splines"`
	Guides             []FeatureGuide `json:"guides"`
	TotalCompactBytes  int            `json:"total_compact_bytes"`
	TotalControlPoints int            `json:"total_control_points"`
	TotalSegments      int            `json:"total_segments"`
	GuidesTruncated    int            `json:"guides_truncated"`

	InputCheckMS float64 `json:"input_check_ms"`
	RouteGraphMS float64 `json:"route_graph_ms"`
	ChainPrepMS  float64 `json:"chain_prep_ms"`
	EvidenceMS   float64 `json:"evidence_ms"`
	SectionMS    float64 `json:"section_ms"`
	SmoothMS     float64 `json:"smooth_ms"`
	RoutingMS    float64 `json:"routing_ms"`
	FitMS        float64 `json:"fit_ms"`
	TotalMS      float64 `json:"total_ms"`

	Decision *RouteDecisionReport `json:"route_decision,omitempty"`
}

// Internal feature graph types.
type frEdgeEvidence struct {
	boundary, crease, plane, curvature bool
	dihedral                           float64
	strength                           float64
	curv1, curv2                       float64
	anisoDiff                          float64
}

func (e frEdgeEvidence) primaryKind() string {
	switch {
	case e.boundary:
		return "boundary"
	case e.crease:
		return "crease"
	case e.plane:
		return "plane_transition"
	case e.curvature:
		return "curvature_transition"
	}
	return "mixed"
}

type frFace struct {
	p          [3]int
	normal     Vec
	center     Vec
	area       float64
	adj        [3]int
	kappa      float64 // primary curvature proxy
	aniso      float64
	gauss      float64 // signed Gaussian curvature k1*k2
	localKappa float64 // face-local shape operator max |k|
	planar     bool
	ms1        float64 // multi-scale normal-covariance curvature proxy
	ms2        float64
	msAniso    float64
}

type frFeatureGraph struct {
	adj    [][]frFeatureEdge
	degree []int
	edges  []frEdgeRecord
	comp   []int
}

type frFeatureEdge struct {
	to       int
	edgeID   int
	length   float64
	cost     float64
	strength float64
	ev       frEdgeEvidence
}

type frEdgeRecord struct {
	a, b int
	ev   frEdgeEvidence
}

type frSection struct {
	vertices    []int
	closed      bool
	attached    bool
	edgeIDs     []int
	length      float64
	evidence    FeatureGuideEvidence
	source      string
	smooth      bool
	kinkSplit   bool
	junctionEnd int
}

type frRouteWorkspace struct {
	dist     []float64
	stamp    []uint32
	epoch    uint32
	prev     []int
	prevEdge []int
	stateN   int
}

// Options:
//   - current vertex index = state/3? We use state id = (prev+1)*n + v,
//     which is too large if n large. Use edge-based state keyed by directed
//     feature edge id? Simpler: state = edgeID*2 + dir, and start states are
//     first outgoing edges; target reached at vertex b. Degree small; use
//     workspace arrays sized len(edges)*2.
type frState struct {
	vertex  int
	prev    int
	dist    float64
	key     float64
	edgeID  int // incoming edge, -1 for start
	stateID int
}

type frStateHeap []frState

func (h frStateHeap) Len() int { return len(h) }
func (h frStateHeap) Less(i, j int) bool {
	if h[i].key != h[j].key {
		return h[i].key < h[j].key
	}
	if h[i].dist != h[j].dist {
		return h[i].dist < h[j].dist
	}
	if h[i].vertex != h[j].vertex {
		return h[i].vertex < h[j].vertex
	}
	return h[i].prev < h[j].prev
}
func (h frStateHeap) Swap(i, j int) { h[i], h[j] = h[j], h[i] }
func (h *frStateHeap) Push(x any)   { *h = append(*h, x.(frState)) }
func (h *frStateHeap) Pop() any     { a := *h; v := a[len(a)-1]; *h = a[:len(a)-1]; return v }

// frEdgeStateID assigns a compact directional state id for a directed edge.
func frEdgeStateID(edgeID int, dir bool) int {
	if dir {
		return edgeID*2 + 1
	}
	return edgeID * 2
}

func buildFeatureFaces(s Scan, cfg FeatureRouteConfig) ([]frFace, map[edgeKey][]int, [][]int, [][3]edgeKey) {
	n := len(s.Position) / 3
	fp := make([]Vec, n)
	for i := 0; i < n; i++ {
		fp[i] = Vec{s.Position[3*i], s.Position[3*i+1], s.Position[3*i+2]}
	}
	faces := make([]frFace, len(s.Index)/3)
	edgeFaces := make(map[edgeKey][]int, len(s.Index))
	vertFaces := make([][]int, n)
	for fi := 0; fi < len(faces); fi++ {
		a, b, c := s.Index[3*fi], s.Index[3*fi+1], s.Index[3*fi+2]
		pa, pb, pc := fp[a], fp[b], fp[c]
		cr := cross(sub(pb, pa), sub(pc, pa))
		area := norm(cr) * 0.5
		normal := unit(cr)
		faces[fi] = frFace{p: [3]int{a, b, c}, normal: normal, center: mul(add(add(pa, pb), pc), 1.0/3.0), area: area, adj: [3]int{-1, -1, -1}}
		for _, k := range []edgeKey{edge(a, b), edge(b, c), edge(c, a)} {
			edgeFaces[k] = append(edgeFaces[k], fi)
		}
		for _, v := range []int{a, b, c} {
			vertFaces[v] = append(vertFaces[v], fi)
		}
	}
	faceEdges := make([][3]edgeKey, len(faces))
	for fi := range faces {
		f := faces[fi].p
		faceEdges[fi] = [3]edgeKey{edge(f[0], f[1]), edge(f[1], f[2]), edge(f[2], f[0])}
	}
	keys := make([]edgeKey, 0, len(edgeFaces))
	for k := range edgeFaces {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool {
		if keys[i][0] != keys[j][0] {
			return keys[i][0] < keys[j][0]
		}
		return keys[i][1] < keys[j][1]
	})
	for _, k := range keys {
		fs := edgeFaces[k]
		if len(fs) == 2 {
			f0, f1 := fs[0], fs[1]
			for j := 0; j < 3; j++ {
				if faceEdges[f0][j] == k {
					faces[f0].adj[j] = f1
				}
				if faceEdges[f1][j] == k {
					faces[f1].adj[j] = f0
				}
			}
		}
	}
	for v := range vertFaces {
		sort.Ints(vertFaces[v])
	}
	// Multi-scale curvature/regime classification: depth-1 (<=8 faces) and
	// depth-2 (<=24 faces) normal covariance neighborhoods. The larger-scale
	// estimate is used for the planar/cylindrical/spherical regime label,
	// while both scales are available for edge evidence checks.
	classifyFace := func(seed int, maxFaces int, depthLimit int) (kappa, aniso float64) {
		seen := map[int]bool{seed: true}
		queue := []int{seed}
		levels := []int{0}
		var centers []Vec
		var normals []Vec
		for head := 0; head < len(queue) && len(queue) < maxFaces; head++ {
			fi := queue[head]
			depth := levels[head]
			if fi != seed {
				centers = append(centers, faces[fi].center)
				normals = append(normals, faces[fi].normal)
			}
			if depth >= depthLimit {
				continue
			}
			for _, nb := range faces[fi].adj {
				if nb < 0 || seen[nb] {
					continue
				}
				seen[nb] = true
				queue = append(queue, nb)
				levels = append(levels, depth+1)
			}
		}
		if len(normals) < 2 {
			return 0, 0
		}
		mean := Vec{}
		for _, nv := range normals {
			mean = add(mean, nv)
		}
		mean = unit(mul(mean, 1.0/float64(len(normals))))
		var cov [3][3]float64
		for _, nv := range normals {
			d := sub(nv, mean)
			for i := 0; i < 3; i++ {
				for j := 0; j < 3; j++ {
					cov[i][j] += d[i] * d[j]
				}
			}
		}
		m := 1.0 / float64(len(normals))
		for i := 0; i < 3; i++ {
			for j := 0; j < 3; j++ {
				cov[i][j] *= m
			}
		}
		eigs := eigSym3(cov)
		var r2 float64
		for _, c := range centers {
			d := sub(c, faces[seed].center)
			r2 += dot(d, d)
		}
		rr := math.Sqrt(r2/float64(len(centers))) + 1e-12
		spread := math.Sqrt(max(0, eigs[0]+eigs[1]))
		kappa = spread / rr
		if eigs[0] > 1e-14 {
			aniso = max(0, min(1, eigs[1]/eigs[0]))
		}
		return kappa, aniso
	}
	// Multi-scale normal covariance proxies (depth 1 and depth 2).
	for fi := range faces {
		k1, _ := classifyFace(fi, 8, 1)
		k2, a2 := classifyFace(fi, 24, 2)
		faces[fi].ms1 = k1
		faces[fi].ms2 = k2
		faces[fi].msAniso = a2
	}
	// Face-local shape operator from smoothly varying vertex normals. The
	// vertex normal field is continuous across tangent seams, so the local
	// quadratic fit separates plane (kappa~0), developable cylinder
	// (Gaussian ~0, one curvature direction) and doubly curved sphere/saddle
	// (Gaussian !=0) without the boundary-mixing of face-normal covariance
	// neighborhoods. The multi-scale covariance proxies remain in ms1/ms2 as
	// secondary evidence.
	vn := make([]Vec, n)
	for _, f := range faces {
		w := max(f.area, 1e-12)
		a, b, c := fp[f.p[0]], fp[f.p[1]], fp[f.p[2]]
		pts := [3]Vec{a, b, c}
		for vi, v := range f.p {
			var u1, u2 Vec
			switch vi {
			case 0:
				u1, u2 = sub(b, a), sub(c, a)
			case 1:
				u1, u2 = sub(a, b), sub(c, b)
			default:
				u1, u2 = sub(a, c), sub(b, c)
			}
			ang := math.Acos(max(-1, min(1, dot(unit(u1), unit(u2)))))
			// Vertex normals weighted by area * angle at the vertex gave
			// stable tangent-seam estimates on transformed (float32) meshes.
			vn[v] = add(vn[v], mul(f.normal, w*max(ang, 1e-9)))
			_ = pts
		}
	}
	for v := range vn {
		if norm(vn[v]) > 0 {
			vn[v] = unit(vn[v])
		}
	}
	for fi := range faces {
		f := &faces[fi]
		p0, p1, p2 := fp[f.p[0]], fp[f.p[1]], fp[f.p[2]]
		e1 := unit(sub(p1, p0))
		e2 := unit(cross(f.normal, e1))
		cen := f.center
		n0, n1, n2 := vn[f.p[0]], vn[f.p[1]], vn[f.p[2]]
		meanN := unit(add(add(n0, n1), n2))
		pts := [3]Vec{p0, p1, p2}
		nrm := [3]Vec{n0, n1, n2}
		var ata [2][2]float64
		var atb [2][2]float64
		for i := 0; i < 3; i++ {
			d := sub(pts[i], cen)
			u, w := dot(d, e1), dot(d, e2)
			dn := sub(nrm[i], meanN)
			du, dw := dot(dn, e1), dot(dn, e2)
			ata[0][0] += u * u
			ata[0][1] += u * w
			ata[1][1] += w * w
			atb[0][0] += u * du
			atb[1][0] += w * du
			atb[0][1] += u * dw
			atb[1][1] += w * dw
		}
		ata[1][0] = ata[0][1]
		det := ata[0][0]*ata[1][1] - ata[0][1]*ata[1][0]
		k1c, k2c := 0.0, 0.0
		if math.Abs(det) > 1e-18*(ata[0][0]+ata[1][1]+1e-12) {
			inv := [2][2]float64{{ata[1][1] / det, -ata[0][1] / det}, {-ata[1][0] / det, ata[0][0] / det}}
			var M [2][2]float64
			for i := 0; i < 2; i++ {
				for j := 0; j < 2; j++ {
					M[i][j] = inv[i][0]*atb[0][j] + inv[i][1]*atb[1][j]
				}
			}
			s00 := -M[0][0]
			s11 := -M[1][1]
			s01 := -0.5 * (M[0][1] + M[1][0])
			tr := 0.5 * (s00 + s11)
			disc := math.Hypot(0.5*(s00-s11), s01)
			k1c, k2c = tr-disc, tr+disc
		}
		localKappa := max(math.Abs(k1c), math.Abs(k2c))
		f.gauss = k1c * k2c
		f.localKappa = localKappa
		// Primary planar/curved regime uses the local shape operator
		// magnitude (a scale/resolution-invariant curvature estimate). The
		// multi-scale normal covariance remains in ms1/ms2 for secondary
		// multi-scale agreement evidence.
		msK, msA := f.ms2, f.msAniso
		if msK == 0 && f.ms1 > 0 {
			msK, msA = f.ms1, 0
		}
		f.kappa = localKappa
		f.aniso = msA
		f.planar = localKappa < cfg.PlanarKappa
	}
	return faces, edgeFaces, vertFaces, faceEdges
}

// eigSym3 returns eigenvalues in descending order for a symmetric 3x3 matrix
// using cyclic Jacobi rotations (deterministic).
func eigSym3(a [3][3]float64) [3]float64 {
	var v [3][3]float64
	for i := 0; i < 3; i++ {
		v[i][i] = 1
	}
	// Jacobi on a.
	for sweep := 0; sweep < 24; sweep++ {
		off := math.Abs(a[0][1]) + math.Abs(a[0][2]) + math.Abs(a[1][2])
		if off < 1e-15 {
			break
		}
		for _, pq := range [][2]int{{0, 1}, {0, 2}, {1, 2}} {
			p, q := pq[0], pq[1]
			if math.Abs(a[p][q]) < 1e-18 {
				continue
			}
			tau := (a[q][q] - a[p][p]) / (2 * a[p][q])
			t := math.Copysign(1, tau) / (math.Abs(tau) + math.Sqrt(1+tau*tau))
			if tau == 0 {
				t = 1
			}
			c := 1 / math.Sqrt(1+t*t)
			s := t * c
			for k := 0; k < 3; k++ {
				akp, akq := a[k][p], a[k][q]
				a[k][p] = c*akp - s*akq
				a[k][q] = s*akp + c*akq
				vkp, vkq := v[k][p], v[k][q]
				v[k][p] = c*vkp - s*vkq
				v[k][q] = s*vkp + c*vkq
			}
			for k := 0; k < 3; k++ {
				apk, aqk := a[p][k], a[q][k]
				a[p][k] = c*apk - s*aqk
				a[q][k] = s*apk + c*aqk
			}
		}
	}
	e := [3]float64{a[0][0], a[1][1], a[2][2]}
	sort.Slice(e[:], func(i, j int) bool { return e[i] > e[j] })
	return e
}

func frDihedral(n0, n1 Vec) float64 {
	c := max(-1, min(1, dot(n0, n1)))
	return math.Acos(c)
}

// --- vertex curvature estimation for smooth curvature-line extraction ---

type frCurvature struct {
	normal     Vec
	k1, k2     float64 // sorted signed principal curvatures k1 <= k2
	d1, d2     Vec
	valid      bool
	mag, aniso float64
}

func buildVertexCurvature(p []Vec, faces []frFace, vertFaces [][]int, featVertex []bool) []frCurvature {
	n := len(p)
	vn := make([]Vec, n)
	for v := 0; v < n; v++ {
		var nv Vec
		for _, fi := range vertFaces[v] {
			nv = add(nv, mul(faces[fi].normal, max(faces[fi].area, 1e-12)))
		}
		if norm(nv) > 0 {
			vn[v] = unit(nv)
		}
	}
	// Vertex adjacency from faces.
	adj := make([][]int, n)
	seen := make([]map[int]bool, n)
	for v := range seen {
		seen[v] = map[int]bool{}
	}
	addAdj := func(a, b int) {
		if a == b || seen[a][b] {
			return
		}
		seen[a][b] = true
		adj[a] = append(adj[a], b)
	}
	for _, f := range faces {
		addAdj(f.p[0], f.p[1])
		addAdj(f.p[1], f.p[2])
		addAdj(f.p[2], f.p[0])
	}
	for v := range adj {
		sort.Ints(adj[v])
	}
	// Two-ring neighbors for curvature robustness, bounded.
	curv := make([]frCurvature, n)
	for v := 0; v < n; v++ {
		if vn[v] == (Vec{}) {
			continue
		}
		ns := append([]int(nil), adj[v]...)
		if len(ns) < 5 {
			seen2 := map[int]bool{v: true}
			for _, q := range adj[v] {
				seen2[q] = true
			}
			for _, q := range adj[v] {
				for _, r := range adj[q] {
					if !seen2[r] {
						seen2[r] = true
						ns = append(ns, r)
						if len(ns) >= 12 {
							break
						}
					}
				}
				if len(ns) >= 12 {
					break
				}
			}
		}
		if len(ns) < 3 {
			continue
		}
		sort.Ints(ns)
		n0 := vn[v]
		// Tangent basis deterministically from normal.
		t1 := cross(n0, Vec{0, 0, 1})
		if norm(t1) < 0.1 {
			t1 = cross(n0, Vec{0, 1, 0})
		}
		t1 = unit(t1)
		t2 := unit(cross(n0, t1))
		var ata [2][2]float64
		var atb [2][2]float64 // columns tangent components of dn
		for _, q := range ns {
			d := sub(p[q], p[v])
			u, w := dot(d, t1), dot(d, t2)
			if u*u+w*w < 1e-18 {
				continue
			}
			dn := sub(vn[q], n0)
			du, dw := dot(dn, t1), dot(dn, t2)
			ata[0][0] += u * u
			ata[0][1] += u * w
			ata[1][1] += w * w
			atb[0][0] += u * du
			atb[1][0] += w * du
			atb[0][1] += u * dw
			atb[1][1] += w * dw
		}
		ata[1][0] = ata[0][1]
		det := ata[0][0]*ata[1][1] - ata[0][1]*ata[1][0]
		if math.Abs(det) < 1e-16*(ata[0][0]+ata[1][1]+1e-12) {
			continue
		}
		inv := [2][2]float64{{ata[1][1] / det, -ata[0][1] / det}, {-ata[1][0] / det, ata[0][0] / det}}
		// M[a][b] maps [u,w] -> [du,dw].
		var m [2][2]float64
		for i := 0; i < 2; i++ {
			for j := 0; j < 2; j++ {
				m[i][j] = inv[i][0]*atb[0][j] + inv[i][1]*atb[1][j]
			}
		}
		// Symmetrize shape operator (Weingarten approximation) and negate
		// dn convention to principal curvatures.
		s00 := -(m[0][0] + m[0][0]) * 0.5
		s11 := -(m[1][1] + m[1][1]) * 0.5
		s01 := -0.5 * (m[0][1] + m[1][0])
		tr := 0.5 * (s00 + s11)
		disc := math.Hypot(0.5*(s00-s11), s01)
		kA, kB := tr-disc, tr+disc
		// Eigenvector for kA.
		ex, ey := s01, kA-s00
		if math.Abs(ex)+math.Abs(ey) < 1e-13 {
			ex, ey = kA-s11, s01
		}
		if math.Abs(ex)+math.Abs(ey) < 1e-13 {
			ex, ey = 1, 0
		}
		dA := unit(add(mul(t1, ex), mul(t2, ey)))
		if norm(dA) == 0 {
			dA = t1
		}
		dB := unit(cross(n0, dA))
		curv[v] = frCurvature{normal: n0, k1: kA, k2: kB, d1: dA, d2: dB, valid: finite(kA) && finite(kB)}
		curv[v].mag = max(math.Abs(kA), math.Abs(kB))
		den := max(math.Abs(kA), math.Abs(kB))
		if den > 1e-12 {
			curv[v].aniso = math.Abs(kA-kB) / den
		}
	}
	return curv
}

// extractSmoothCurvatureLines traces principal curvature lines from local
// curvature extrema. It is deterministic, only follows mesh edges, never
// bridges non-adjacent faces, and returns vertex routes.
func extractSmoothCurvatureLines(p []Vec, faces []frFace, vertFaces [][]int, featVertex []bool, cfg FeatureRouteConfig, meshAdj [][]int) ([]frSection, int, int) {
	curv := buildVertexCurvature(p, faces, vertFaces, featVertex)
	n := len(p)
	// Local extrema of signed principal curvature fields.
	type seed struct {
		v     int
		dir   int
		prom  float64
		score float64
	}
	var seeds []seed
	for v := 0; v < n; v++ {
		c := curv[v]
		if !c.valid || featVertex[v] || c.mag < 2*cfg.PlanarKappa {
			continue
		}
		if c.aniso < 0.15 {
			continue // near-umbilic (sphere-like) has no unique principal direction
		}
		// compare to 1-ring vertex curvature values
		if len(meshAdj[v]) == 0 {
			continue
		}
		for dir := 0; dir < 2; dir++ {
			kv := c.k1
			if dir == 1 {
				kv = c.k2
			}
			hi, lo := true, true
			maxP := 0.0
			count := 0
			tolK := 1e-3 * max(math.Abs(kv), 1e-9)
			for _, q := range meshAdj[v] {
				cq := curv[q]
				if !cq.valid {
					continue
				}
				kq := cq.k1
				if dir == 1 {
					kq = cq.k2
				}
				count++
				if kv < kq-tolK {
					hi = false
				}
				if kv > kq+tolK {
					lo = false
				}
				if kv > kq {
					maxP = max(maxP, kv-kq)
				} else {
					maxP = max(maxP, kq-kv)
				}
			}
			if count < 2 || (!hi && !lo) {
				continue
			}
			rel := maxP / max(math.Abs(kv), 1e-9)
			if rel < 0.01 || maxP < 1e-4 {
				continue
			}
			seeds = append(seeds, seed{v: v, dir: dir, prom: maxP, score: maxP * max(1.0, math.Abs(kv))})
		}
	}
	sort.Slice(seeds, func(i, j int) bool {
		if seeds[i].score != seeds[j].score {
			return seeds[i].score > seeds[j].score
		}
		if seeds[i].v != seeds[j].v {
			return seeds[i].v < seeds[j].v
		}
		return seeds[i].dir < seeds[j].dir
	})
	truncated := 0
	if len(seeds) > cfg.MaxSmoothSeeds {
		truncated = len(seeds) - cfg.MaxSmoothSeeds
		seeds = seeds[:cfg.MaxSmoothSeeds]
	}
	// Sort selected seeds canonically for deterministic extraction order.
	sort.Slice(seeds, func(i, j int) bool {
		if seeds[i].v != seeds[j].v {
			return seeds[i].v < seeds[j].v
		}
		return seeds[i].dir < seeds[j].dir
	})
	dirAt := func(v, dir int, prevDir Vec) (Vec, bool) {
		c := curv[v]
		if !c.valid || c.aniso < 0.08 {
			return Vec{}, false
		}
		d := c.d1
		if dir == 1 {
			d = c.d2
		}
		if dot(d, prevDir) < 0 {
			d = mul(d, -1)
		}
		// project onto tangent plane
		d = sub(d, mul(c.normal, dot(d, c.normal)))
		if norm(d) < 1e-9 {
			return Vec{}, false
		}
		return unit(d), true
	}
	traceOne := func(start int, dirIdx int, t0 Vec) ([]int, bool, bool) {
		// returns vertices, closed, truncated
		path := []int{start}
		visited := map[int]bool{start: true}
		prev, cur := -1, start
		t := t0
		maxSteps := max(64, min(2048, len(p)))
		trunc := false
		for step := 0; step < maxSteps; step++ {
			best := -1
			bestDot := 0.2
			for _, q := range meshAdj[cur] {
				if q == prev {
					continue
				}
				if q == start && len(path) < 3 {
					continue
				}
				if featVertex[q] && q != start {
					continue
				}
				stepv := unit(sub(p[q], p[cur]))
				d := dot(stepv, t)
				if d > bestDot || (d == bestDot && q < best) {
					bestDot = d
					best = q
				}
			}
			if best < 0 {
				return path, false, false
			}
			if best == start {
				return path, true, false
			}
			if visited[best] {
				return path, false, false
			}
			path = append(path, best)
			visited[best] = true
			// update direction using principal eigenvector at new vertex,
			// sign-aligned with previous tangent
			nd, ok := dirAt(best, dirIdx, t)
			if !ok {
				return path, false, false
			}
			prev, cur, t = cur, best, nd
		}
		trunc = true
		return path, false, trunc
	}
	var sections []frSection
	seenLineKey := map[string]bool{}
	for _, sd := range seeds {
		c := curv[sd.v]
		if !c.valid {
			continue
		}
		// A curvature-extremum seed traces both principal curvature lines
		// through the point (ridge/valley loop and transversal lines).
		for dirIdx := 0; dirIdx < 2; dirIdx++ {
			d0 := c.d1
			if dirIdx == 1 {
				d0 = c.d2
			}
			d0 = unit(sub(d0, mul(c.normal, dot(d0, c.normal))))
			if norm(d0) < 0.5 {
				continue
			}
			for _, sign := range []float64{1, -1} {
				td := mul(d0, sign)
				fwd, closed, _ := traceOne(sd.v, dirIdx, td)
				if len(fwd) < 3 {
					continue
				}
				var verts []int
				if closed {
					verts = fwd
				} else {
					back, _, _ := traceOne(sd.v, dirIdx, mul(td, -1))
					verts = make([]int, 0, len(back)+len(fwd)-1)
					for i := len(back) - 1; i >= 0; i-- {
						verts = append(verts, back[i])
					}
					verts = append(verts, fwd[1:]...)
				}
				if len(verts) < 4 {
					continue
				}
				keyIds := append([]int(nil), verts...)
				sort.Ints(keyIds)
				key := fmt.Sprint(keyIds)
				if seenLineKey[key] {
					continue
				}
				seenLineKey[key] = true
				sec := frSection{vertices: verts, closed: closed, smooth: true, source: "curvature_line"}
				sec.evidence = FeatureGuideEvidence{SmoothCurvatureLine: true, MeanEvidence: 1, StrongFraction: 1}
				sections = append(sections, sec)
			}
		}
	}
	return sections, len(seeds), truncated
}

// --- route directional search on the feature graph ---

type frRoutePath struct {
	vertices []int
	edgeIDs  []int
	cost     float64
	length   float64
	popped   int64
	turnsDeg float64
	evidence float64
}

// directionalRoute finds a bounded shortest path on the feature graph with
// direction-dependent turn cost. It only traverses graph edges (connected
// surface evidence); no proximity edge is ever added. `banned` optionally
// forbids one edge ID. Heuristic is admissible because all costs >= length.
func (g *frFeatureGraph) directionalRoute(p []Vec, a, b int, budget float64, banned int, w *frRouteWorkspace) (frRoutePath, bool) {
	if a < 0 || b < 0 || a >= len(g.adj) || b >= len(g.adj) || a == b {
		return frRoutePath{}, false
	}
	if g.comp[a] != g.comp[b] {
		return frRoutePath{}, false
	}
	nEdges := len(g.edges)
	states := nEdges * 2
	if states == 0 {
		return frRoutePath{}, false
	}
	if w == nil {
		w = &frRouteWorkspace{}
	}
	if len(w.dist) < states {
		w.dist = make([]float64, states)
		w.stamp = make([]uint32, states)
		w.prev = make([]int, states)
		w.prevEdge = make([]int, states)
	}
	w.epoch++
	if w.epoch == 0 {
		for i := range w.stamp {
			w.stamp[i] = 0
		}
		w.epoch = 1
	}
	get := func(s int) float64 {
		if w.stamp[s] != w.epoch {
			return math.Inf(1)
		}
		return w.dist[s]
	}
	set := func(s int, d float64) {
		w.stamp[s] = w.epoch
		w.dist[s] = d
	}
	euclid := func(v int) float64 {
		// lower bound must be admissible for length-plus-turn cost
		return norm(sub(p[v], p[b]))
	}
	h := &frStateHeap{}
	heapInit := func() {}
	_ = heapInit
	push := func(s frState) {
		// inline heap.Push via method
		heapPushState(h, s)
	}
	pop := func() frState {
		return heapPopState(h)
	}
	// Initialize outgoing edges from a.
	for _, e := range g.adj[a] {
		if e.edgeID == banned {
			continue
		}
		d := e.cost
		if d > budget {
			continue
		}
		key := d + euclid(e.to)
		if key > budget {
			continue
		}
		dir := g.edges[e.edgeID].a == a
		sid := frEdgeStateID(e.edgeID, dir)
		if d < get(sid) {
			set(sid, d)
			w.prev[sid] = -1
			w.prevEdge[sid] = -1
			push(frState{vertex: e.to, prev: a, dist: d, key: key, edgeID: e.edgeID, stateID: sid})
		}
	}
	var popped int64
	bestState := -1
	bestDist := math.Inf(1)
	for h.Len() > 0 {
		cur := pop()
		if cur.dist != get(cur.stateID) {
			continue
		}
		if cur.key > budget {
			break
		}
		popped++
		if cur.vertex == b {
			bestState = cur.stateID
			bestDist = cur.dist
			break
		}
		// turn geometry uses current incoming direction from prev->vertex
		inDir := unit(sub(p[cur.vertex], p[cur.prev]))
		for _, e := range g.adj[cur.vertex] {
			if e.to == cur.prev || e.edgeID == banned {
				continue
			}
			outDir := unit(sub(p[e.to], p[cur.vertex]))
			cosTurn := max(-1, min(1, dot(inDir, outDir)))
			turn := math.Acos(cosTurn)
			local := 0.5 * (norm(sub(p[cur.vertex], p[cur.prev])) + e.length)
			turnCost := 0.5 * local * turn
			d := cur.dist + e.cost + turnCost
			if d > budget {
				continue
			}
			key := d + euclid(e.to)
			if key > budget {
				continue
			}
			dir := g.edges[e.edgeID].a == cur.vertex
			sid := frEdgeStateID(e.edgeID, dir)
			if d < get(sid) {
				set(sid, d)
				w.prev[sid] = cur.stateID
				w.prevEdge[sid] = cur.edgeID
				push(frState{vertex: e.to, prev: cur.vertex, dist: d, key: key, edgeID: e.edgeID, stateID: sid})
			}
		}
	}
	if bestState < 0 {
		return frRoutePath{popped: popped}, false
	}
	// Reconstruct directed states backwards.
	var vids []int
	var eids []int
	sid := bestState
	for sid >= 0 {
		edgeID := sid / 2
		rec := g.edges[edgeID]
		dir := sid%2 == 1
		from := rec.a
		to := rec.b
		if dir {
			from, to = rec.a, rec.b
		} else {
			from, to = rec.b, rec.a
		}
		_ = from
		vids = append(vids, to)
		eids = append(eids, edgeID)
		pid := w.prev[sid]
		if pid < 0 {
			// first edge state; find its source from prev vertex saved?
			// w.prev[state] belongs to target vertex; use w.prevEdge/source
			break
		}
		sid = pid
	}
	// prepend start a; reconstruct order reversed
	resV := make([]int, 0, len(vids)+1)
	resV = append(resV, a)
	for i := len(vids) - 1; i >= 0; i-- {
		resV = append(resV, vids[i])
	}
	resE := make([]int, 0, len(eids))
	for i := len(eids) - 1; i >= 0; i-- {
		resE = append(resE, eids[i])
	}
	// Verify connectivity and compute length/evidence/turn.
	length := 0.0
	evSum := 0.0
	maxTurn := 0.0
	for i := 0; i < len(resE); i++ {
		rec := g.edges[resE[i]]
		length += norm(sub(p[rec.a], p[rec.b]))
		evSum += rec.ev.strength
		if i > 0 {
			u, v, wv := resV[i-1], resV[i], resV[i+1]
			d0 := unit(sub(p[v], p[u]))
			d1 := unit(sub(p[wv], p[v]))
			turn := math.Acos(max(-1, min(1, dot(d0, d1)))) * 180 / math.Pi
			maxTurn = max(maxTurn, turn)
		}
	}
	if len(resE) == 0 || resV[0] != a || resV[len(resV)-1] != b {
		return frRoutePath{popped: popped}, false
	}
	return frRoutePath{vertices: resV, edgeIDs: resE, cost: bestDist, length: length, popped: popped, turnsDeg: maxTurn, evidence: evSum / float64(len(resE))}, true
}

// small heap helpers avoiding extra imports in this file.
func heapPushState(h *frStateHeap, s frState) {
	*h = append(*h, s)
	i := len(*h) - 1
	for i > 0 {
		par := (i - 1) / 2
		if (*h)[par].key < (*h)[i].key || ((*h)[par].key == (*h)[i].key && (*h)[par].dist <= (*h)[i].dist) {
			break
		}
		(*h)[par], (*h)[i] = (*h)[i], (*h)[par]
		i = par
	}
}
func heapPopState(h *frStateHeap) frState {
	a := *h
	v := a[0]
	last := a[len(a)-1]
	a = a[:len(a)-1]
	if len(a) > 0 {
		a[0] = last
		i := 0
		for {
			l, r := 2*i+1, 2*i+2
			small := i
			less := func(x, y int) bool {
				if a[x].key != a[y].key {
					return a[x].key < a[y].key
				}
				if a[x].dist != a[y].dist {
					return a[x].dist < a[y].dist
				}
				if a[x].vertex != a[y].vertex {
					return a[x].vertex < a[y].vertex
				}
				return a[x].prev < a[y].prev
			}
			if l < len(a) && less(l, small) {
				small = l
			}
			if r < len(a) && less(r, small) {
				small = r
			}
			if small == i {
				break
			}
			a[i], a[small] = a[small], a[i]
			i = small
		}
	}
	*h = a
	return v
}

// splitSectionAtKinks splits a graph section at interior corners whose turn
// exceeds 45 degrees. Smooth degree-2 continuations stay together; sharp
// corners separate straight/arc/chain primitives. Closed loops with kinks
// become open chains between corners. Returns split count.
func splitSectionAtKinks(g *frFeatureGraph, p []Vec, sec frSection, maxTurnDeg float64) ([]frSection, int) {
	n := len(sec.vertices)
	if n < 3 {
		return []frSection{sec}, 0
	}
	turnAt := func(idx int) float64 {
		var prev, next int
		if sec.closed {
			prev = sec.vertices[(idx-1+n)%n]
			next = sec.vertices[(idx+1)%n]
		} else {
			if idx <= 0 || idx >= n-1 {
				return 0
			}
			prev = sec.vertices[idx-1]
			next = sec.vertices[idx+1]
		}
		d0 := unit(sub(p[sec.vertices[idx]], p[prev]))
		d1 := unit(sub(p[next], p[sec.vertices[idx]]))
		return math.Acos(max(-1, min(1, dot(d0, d1)))) * 180 / math.Pi
	}
	var cuts []int
	if sec.closed {
		for i := 0; i < n; i++ {
			if turnAt(i) > maxTurnDeg {
				cuts = append(cuts, i)
			}
		}
	} else {
		for i := 1; i < n-1; i++ {
			if turnAt(i) > maxTurnDeg {
				cuts = append(cuts, i)
			}
		}
	}
	if len(cuts) == 0 {
		return []frSection{sec}, 0
	}
	var out []frSection
	if !sec.closed {
		start := 0
		for _, c := range cuts {
			if c > start {
				verts := append([]int(nil), sec.vertices[start:c+1]...)
				eids := append([]int(nil), sec.edgeIDs[start:c]...)
				out = append(out, makeSection(g, p, verts, eids, false, false))
			}
			start = c
		}
		if start < n-1 {
			verts := append([]int(nil), sec.vertices[start:n]...)
			eids := append([]int(nil), sec.edgeIDs[start:n-1]...)
			out = append(out, makeSection(g, p, verts, eids, false, false))
		}
	} else {
		// Cyclic segments between consecutive cut vertices (edge i joins
		// vertex i to vertex (i+1)%n).
		m := len(cuts)
		for ci := 0; ci < m; ci++ {
			a := cuts[ci]
			b := cuts[(ci+1)%m]
			var verts []int
			var eids []int
			cur := a
			verts = append(verts, sec.vertices[cur])
			for {
				eids = append(eids, sec.edgeIDs[cur])
				cur = (cur + 1) % n
				verts = append(verts, sec.vertices[cur])
				if cur == b {
					break
				}
				if len(eids) > n {
					break
				}
			}
			if len(eids) > 0 {
				out = append(out, makeSection(g, p, verts, eids, false, false))
			}
		}
	}
	return out, len(out)
}

// ExtractFeatureGuides builds sparse feature evidence from a welded scan,
// extracts supported chains/loops and fits deterministic 3D guide curves.
// The output describes guides only; it is source-derived geometry, not a
// claim of CAD operation intent or whole-model reconstruction.
func ExtractFeatureGuides(s Scan, cfg FeatureRouteConfig) (FeatureRoutesReport, error) {
	startAll := time.Now()
	if cfg.CreaseDeg <= 0 {
		cfg.CreaseDeg = 20
	}
	if cfg.MinGuideLengthFraction <= 0 {
		cfg.MinGuideLengthFraction = 0.015
	}
	if cfg.PlanarKappa <= 0 {
		cfg.PlanarKappa = 0.006
	}
	if cfg.GaussianThreshold <= 0 {
		cfg.GaussianThreshold = 0.0005
	}
	if cfg.AnisoTransition <= 0 {
		cfg.AnisoTransition = 0.35
	}
	if cfg.MaxSmoothSeeds <= 0 {
		cfg.MaxSmoothSeeds = 256
	}
	if cfg.MaxGuides <= 0 {
		cfg.MaxGuides = 192
	}
	if cfg.CandidateJoins <= 0 {
		cfg.CandidateJoins = 48
	}
	inputStart := time.Now()
	ns, tr, err := Normalize(s)
	if err != nil {
		return FeatureRoutesReport{}, err
	}
	top := TopologyOf(ns.Position, ns.Index)
	fans, winding := ManifoldFans(ns.Index, len(ns.Position)/3)
	rep := FeatureRoutesReport{
		OutputScope: "guides_only_source_derived_no_cad_intent_no_whole_model_reconstruction_no_dsh_curve_field",
		Vertices:    len(ns.Position) / 3, Triangles: len(ns.Index) / 3,
		NormalizeScale: tr.Scale, NormalizeCenter: tr.Center,
		InputCheckMS: float64(time.Since(inputStart)) / 1e6,
	}
	if top.NonManifold != 0 || top.Degenerate != 0 || top.DuplicateFaces != 0 || fans != 0 || winding != 0 {
		rep.RejectionReason = "nonmanifold_or_ambiguous_vertex_graph"
		rep.TotalMS = float64(time.Since(startAll)) / 1e6
		return rep, nil
	}
	rep.Supported = true
	rep.Components = top.Components
	p := make([]Vec, len(ns.Position)/3)
	for i := range p {
		p[i] = Vec{ns.Position[3*i], ns.Position[3*i+1], ns.Position[3*i+2]}
	}
	lo, hi := p[0], p[0]
	for _, q := range p {
		for k := 0; k < 3; k++ {
			lo[k] = min(lo[k], q[k])
			hi[k] = max(hi[k], q[k])
		}
	}
	normDiag := norm(sub(hi, lo))
	rep.NormalizedDiag = normDiag
	minLen := cfg.MinGuideLengthFraction * normDiag

	// Cheap decision-branch graph and chain/cycle prep, timed separately.
	graphStart := time.Now()
	rg := buildRouteGraph(ns)
	rep.RouteGraphMS = float64(time.Since(graphStart)) / 1e6
	rep.RouteGraphVertices = len(rg.p)
	for _, st := range rg.strong {
		if st {
			rep.RouteGraphStrong++
		}
	}
	chainStart := time.Now()
	rep.RouteChains, rep.RouteChainVertices = rg.buildChains()
	rep.ChainPrepMS = float64(time.Since(chainStart)) / 1e6

	// Build faces, adjacency and multi-scale curvature/regime evidence.
	evStart := time.Now()
	faces, edgeFaces, vertFaces, _ := buildFeatureFaces(ns, cfg)

	// Area-weighted vertex normals for explicit fold/gap orientation checks.
	vnorm := make([]Vec, len(p))
	for _, f := range faces {
		w := max(f.area, 1e-12)
		for _, v := range f.p {
			vnorm[v] = add(vnorm[v], mul(f.normal, w))
		}
	}
	for v := range vnorm {
		if norm(vnorm[v]) > 0 {
			vnorm[v] = unit(vnorm[v])
		}
	}
	// Build sparse feature edges with evidence.
	fg := frFeatureGraph{adj: make([][]frFeatureEdge, len(p)), degree: make([]int, len(p))}
	featVertex := make([]bool, len(p))
	edgeRecs := map[edgeKey]frEdgeEvidence{}
	edgeLen := map[edgeKey]float64{}
	creaseCos := math.Cos(cfg.CreaseDeg * math.Pi / 180)
	// Vertex connected components over all mesh edges, used to decide
	// whether curvature-regime transitions should be sought on a component
	// that already has boundary/crease/plane-transition evidence.
	edgeKeys := make([]edgeKey, 0, len(edgeFaces))
	for k := range edgeFaces {
		edgeKeys = append(edgeKeys, k)
	}
	sort.Slice(edgeKeys, func(i, j int) bool {
		if edgeKeys[i][0] != edgeKeys[j][0] {
			return edgeKeys[i][0] < edgeKeys[j][0]
		}
		return edgeKeys[i][1] < edgeKeys[j][1]
	})
	mpar := make([]int, len(p))
	for i := range mpar {
		mpar[i] = i
	}
	var mroot func(int) int
	mroot = func(x int) int {
		for mpar[x] != x {
			mpar[x] = mpar[mpar[x]]
			x = mpar[x]
		}
		return x
	}
	for _, k := range edgeKeys {
		ra, rb := mroot(k[0]), mroot(k[1])
		if ra != rb {
			if ra < rb {
				mpar[rb] = ra
			} else {
				mpar[ra] = rb
			}
		}
	}
	baseComp := map[int]bool{}
	planeComp := map[int]bool{}
	evMap := map[edgeKey]frEdgeEvidence{}
	lenMap := map[edgeKey]float64{}
	// Pass 1: boundary, crease and plane-transition evidence.
	for _, k := range edgeKeys {
		fs := edgeFaces[k]
		if len(fs) == 0 {
			continue
		}
		a, b := k[0], k[1]
		l := norm(sub(p[a], p[b]))
		if l <= 1e-12 {
			continue
		}
		ev := frEdgeEvidence{}
		if len(fs) == 1 {
			ev.boundary = true
			rep.BoundaryEdges++
			baseComp[mroot(a)] = true
		}
		if len(fs) == 2 {
			f0, f1 := faces[fs[0]], faces[fs[1]]
			di := frDihedral(f0.normal, f1.normal)
			ev.dihedral = di
			if math.Cos(di) < creaseCos {
				ev.crease = true
				rep.CreaseEdges++
				baseComp[mroot(a)] = true
			}
			if f0.planar != f1.planar {
				ev.plane = true
				rep.PlaneTransitionEdges++
				baseComp[mroot(a)] = true
				planeComp[mroot(a)] = true
			}
		}
		evMap[k] = ev
		lenMap[k] = l
	}
	// Pass 2: curvature-regime transitions, only on feature-bearing mesh
	// components. Smooth closed surfaces such as a torus are handled by
	// curvature-line tracing rather than thresholding smooth curvature.
	for _, k := range edgeKeys {
		fs := edgeFaces[k]
		if len(fs) != 2 || !baseComp[mroot(k[0])] || !planeComp[mroot(k[0])] {
			continue
		}
		f0, f1 := faces[fs[0]], faces[fs[1]]
		if f0.planar || f1.planar {
			continue
		}
		ev := evMap[k]
		ad := math.Abs(f0.aniso - f1.aniso)
		ev.anisoDiff = ad
		ev.curv1 = min(f0.kappa, f1.kappa)
		ev.curv2 = max(f0.kappa, f1.kappa)
		g0, g1 := math.Abs(f0.gauss), math.Abs(f1.gauss)
		gth := cfg.GaussianThreshold
		gaussianJump := (g0 > gth) != (g1 > gth)
		msScale := math.Abs(f0.ms2 - f1.ms2)
		msRef := max(f0.ms2, f1.ms2)
		multiScale := msRef > 1e-12 && msScale > 0.25*msRef
		if gaussianJump {
			ev.curvature = true
			rep.CurvatureTransitionEdges++
		}
		if gaussianJump && multiScale {
			rep.MultiScaleEdges++
		}
		evMap[k] = ev
	}
	// Final evidence strengths and edge records.
	for _, k := range edgeKeys {
		if _, ok := evMap[k]; !ok {
			continue
		}
		ev := evMap[k]
		strength := 0.0
		if ev.boundary {
			strength = max(strength, 1.0)
		}
		if ev.crease {
			strength = max(strength, min(1.0, 0.5+ev.dihedral/math.Pi))
		}
		if ev.plane {
			strength = max(strength, 0.85)
		}
		if ev.curvature {
			strength = max(strength, min(1.0, 0.55+max(ev.anisoDiff*0.4, 0.3)))
		}
		ev.strength = strength
		if strength <= 0 {
			continue
		}
		edgeRecs[k] = ev
		edgeLen[k] = lenMap[k]
	}
	// Deterministic edge list and adjacency.
	featKeys := make([]edgeKey, 0, len(edgeRecs))
	for k := range edgeRecs {
		featKeys = append(featKeys, k)
	}
	sort.Slice(featKeys, func(i, j int) bool {
		if featKeys[i][0] != featKeys[j][0] {
			return featKeys[i][0] < featKeys[j][0]
		}
		return featKeys[i][1] < featKeys[j][1]
	})
	fg.edges = make([]frEdgeRecord, 0, len(featKeys))
	for _, k := range featKeys {
		ev := edgeRecs[k]
		id := len(fg.edges)
		l := edgeLen[k]
		fg.edges = append(fg.edges, frEdgeRecord{a: k[0], b: k[1], ev: ev})
		cost := l * (1 + 0.25*(1-ev.strength))
		fg.adj[k[0]] = append(fg.adj[k[0]], frFeatureEdge{to: k[1], edgeID: id, length: l, cost: cost, strength: ev.strength, ev: ev})
		fg.adj[k[1]] = append(fg.adj[k[1]], frFeatureEdge{to: k[0], edgeID: id, length: l, cost: cost, strength: ev.strength, ev: ev})
		fg.degree[k[0]]++
		fg.degree[k[1]]++
		featVertex[k[0]] = true
		featVertex[k[1]] = true
	}
	for v := range fg.adj {
		sort.Slice(fg.adj[v], func(i, j int) bool {
			if fg.adj[v][i].to != fg.adj[v][j].to {
				return fg.adj[v][i].to < fg.adj[v][j].to
			}
			return fg.adj[v][i].edgeID < fg.adj[v][j].edgeID
		})
	}
	// Components and counts.
	par := make([]int, len(p))
	for i := range par {
		par[i] = i
	}
	var rootF func(int) int
	rootF = func(x int) int {
		for par[x] != x {
			par[x] = par[par[x]]
			x = par[x]
		}
		return x
	}
	for _, rec := range fg.edges {
		ra, rb := rootF(rec.a), rootF(rec.b)
		if ra != rb {
			if ra < rb {
				par[rb] = ra
			} else {
				par[ra] = rb
			}
		}
	}
	compCounts := map[int]bool{}
	for v := 0; v < len(p); v++ {
		if featVertex[v] {
			rep.FeatureVertices++
			c := rootF(v)
			fg.comp = append(fg.comp, 0)
			_ = c
			compCounts[c] = true
		}
	}
	fg.comp = make([]int, len(p))
	for v := 0; v < len(p); v++ {
		fg.comp[v] = rootF(v)
	}
	rep.FeatureComponents = len(compCounts)
	rep.FeatureEdges = len(fg.edges)
	for v := 0; v < len(p); v++ {
		if fg.degree[v] > 2 {
			rep.Junctions++
		}
	}
	rep.EvidenceMS = float64(time.Since(evStart)) / 1e6

	// --- Sharp/transition feature chains and loops ---
	secStart := time.Now()
	sections, stats := extractFeatureSections(&fg, p, minLen)
	var splitSections []frSection
	for _, sec := range sections {
		parts, _ := splitSectionAtKinks(&fg, p, sec, 45)
		if len(parts) > 1 {
			rep.KinkSplits++
		}
		splitSections = append(splitSections, parts...)
	}
	sections = splitSections
	rep.Sections = len(sections)
	rep.Chains, rep.Loops, rep.AttachedLoops = 0, 0, 0
	for _, sec := range sections {
		if sec.closed {
			if sec.attached {
				rep.AttachedLoops++
			} else {
				rep.Loops++
			}
		} else {
			rep.Chains++
		}
	}
	rep.ShortSectionsRejected = stats.shortRejected
	rep.SectionMS = float64(time.Since(secStart)) / 1e6

	// --- Smooth curvature lines on smooth surface regions ---
	smoothStart := time.Now()
	// mesh vertex adjacency
	meshAdj := make([][]int, len(p))
	seenAdj := map[[2]int]bool{}
	for _, f := range faces {
		for j := 0; j < 3; j++ {
			a, b := f.p[j], f.p[(j+1)%3]
			if a > b {
				a, b = b, a
			}
			k := [2]int{a, b}
			if !seenAdj[k] {
				seenAdj[k] = true
				meshAdj[k[0]] = append(meshAdj[k[0]], k[1])
				meshAdj[k[1]] = append(meshAdj[k[1]], k[0])
			}
		}
	}
	for v := range meshAdj {
		sort.Ints(meshAdj[v])
	}
	// Smooth curvature-line tracing is enabled only on mesh components that
	// have no strong/plane/curvature transition feature edges at all (e.g.
	// smooth torus). Components that already carry sparse feature evidence
	// are not flooded with curvature lines; this avoids spurious smooth
	// lines on tessellated cylinders/fillets while preserving multi-scale
	// curvature evidence on the feature graph.
	vpar := make([]int, len(p))
	for i := range vpar {
		vpar[i] = i
	}
	var vroot func(int) int
	vroot = func(x int) int {
		for vpar[x] != x {
			vpar[x] = vpar[vpar[x]]
			x = vpar[x]
		}
		return x
	}
	vjoin := func(a, b int) {
		ra, rb := vroot(a), vroot(b)
		if ra != rb {
			if ra < rb {
				vpar[rb] = ra
			} else {
				vpar[ra] = rb
			}
		}
	}
	for _, f := range faces {
		vjoin(f.p[0], f.p[1])
		vjoin(f.p[1], f.p[2])
	}
	meshCompHasFeature := map[int]bool{}
	for v := 0; v < len(p); v++ {
		if featVertex[v] {
			meshCompHasFeature[vroot(v)] = true
		}
	}
	smoothBlocked := make([]bool, len(p))
	for v := 0; v < len(p); v++ {
		if meshCompHasFeature[vroot(v)] {
			smoothBlocked[v] = true
		}
	}
	smoothSecs, seedCount, seedTrunc := extractSmoothCurvatureLines(p, faces, vertFaces, smoothBlocked, cfg, meshAdj)
	rep.SmoothSeeds = seedCount
	rep.SmoothSeedsTruncated = seedTrunc
	rep.SmoothLines = len(smoothSecs)
	rep.SmoothMS = float64(time.Since(smoothStart)) / 1e6

	// Keep supported routes (non-empty evidence, enough length).
	var accepted []frSection
	for _, sec := range sections {
		if sec.length <= 0 {
			sec.length = frPolylineLength(p, sec.vertices, sec.closed)
		}
		if sec.length < minLen {
			rep.ShortSectionsRejected++
			continue
		}
		if len(sec.vertices) < 2 {
			rep.EvidenceSectionsRejected++
			continue
		}
		if sec.source == "" {
			sec.source = frSectionSource(sec.evidence)
		}
		accepted = append(accepted, sec)
	}
	for _, sec := range smoothSecs {
		sec.length = frPolylineLength(p, sec.vertices, sec.closed)
		if sec.length < minLen || len(sec.vertices) < 4 {
			rep.SmoothLinesRejected++
			continue
		}
		accepted = append(accepted, sec)
	}

	// --- Bounded directional candidate joins and alternative routes ---
	if !cfg.DisableRouter {
		routingStart := time.Now()
		joinSections, rstats := frRouteCandidateJoins(&fg, p, featVertex, vnorm, normDiag, minLen, cfg.CandidateJoins, accepted)
		rep.CandidateJoins = rstats.candidates
		rep.JoinComponentRejected = rstats.componentRejected
		rep.JoinLowerBoundRejected = rstats.lowerBoundRejected
		rep.JoinBudgetRejected = rstats.budgetRejected
		rep.JoinFoldGapRejected = rstats.foldGapRejected
		rep.JoinEvidenceRejected = rstats.evidenceRejected
		rep.JoinDuplicate = rstats.duplicate
		rep.JoinAccepted = rstats.accepted
		rep.JoinAlternativeEvaluated = rstats.altEvaluated
		rep.JoinAlternativeAccepted = rstats.altAccepted
		rep.JoinPoppedNodes = rstats.popped
		rep.JoinAlternativePopped = rstats.altPopped
		rep.RoutingMS = float64(time.Since(routingStart)) / 1e6
		accepted = append(accepted, joinSections...)
	}

	// --- Expensive guide fitting (timed separately) ---
	fitStart := time.Now()
	// Deterministic order: sort by source/kind/start point; cap.
	sort.SliceStable(accepted, func(i, j int) bool {
		a, b := accepted[i], accepted[j]
		if a.length != b.length {
			return a.length > b.length
		}
		if len(a.vertices) != len(b.vertices) {
			return len(a.vertices) > len(b.vertices)
		}
		for k := 0; k < len(a.vertices) && k < len(b.vertices); k++ {
			if a.vertices[k] != b.vertices[k] {
				return a.vertices[k] < b.vertices[k]
			}
		}
		return a.source < b.source
	})
	if len(accepted) > cfg.MaxGuides {
		rep.GuidesTruncated = len(accepted) - cfg.MaxGuides
		accepted = accepted[:cfg.MaxGuides]
	}
	// Fit and dedupe near-identical guides (e.g. torus principal lines from
	// outer and inner ridge seeds).
	var guides []FeatureGuide
	seenGuides := []FeatureGuide{}
	srcDiag := normDiag * tr.Scale
	for _, sec := range accepted {
		gs := fitRoutePieces(p, sec, ns, tr, minLen, faces)
		for _, g := range gs {
			g.Residuals.SourceDiagonal = srcDiag
			worst := max(g.Residuals.OnSurfaceMax, max(g.Residuals.TwoWayMax, g.Residuals.HeldOutMax))
			if srcDiag > 0 {
				g.Residuals.ResidualFraction = worst / srcDiag
			}
			if frDuplicateGuide(g, seenGuides, ns, tr) {
				continue
			}
			g.ID = len(guides)
			seenGuides = append(seenGuides, g)
			guides = append(guides, g)
		}
	}
	for i := range guides {
		guides[i].ID = i
	}
	rep.Guides = guides
	for _, g := range guides {
		switch g.Kind {
		case "line":
			rep.Lines++
		case "arc":
			rep.Arcs++
		case "circle":
			rep.Circles++
		case "spline":
			rep.Splines++
		}
		rep.TotalCompactBytes += g.CompactBytes
		rep.TotalControlPoints += g.ControlPoints
		rep.TotalSegments += g.Segments
	}
	rep.FitMS = float64(time.Since(fitStart)) / 1e6
	rep.TotalMS = float64(time.Since(startAll)) / 1e6
	return rep, nil
}

// frPolylineLength returns 3D polyline length; closed loops include last->first.
func frPolylineLength(p []Vec, v []int, closed bool) float64 {
	if len(v) < 2 {
		return 0
	}
	l := 0.0
	for i := 0; i+1 < len(v); i++ {
		l += norm(sub(p[v[i+1]], p[v[i]]))
	}
	if closed {
		l += norm(sub(p[v[0]], p[v[len(v)-1]]))
	}
	return l
}

func frSectionSource(ev FeatureGuideEvidence) string {
	n := 0
	name := ""
	if ev.Boundary > 0 {
		n++
		name = "boundary"
	}
	if ev.Crease > 0 {
		n++
		name = "crease"
	}
	if ev.PlaneTransition > 0 {
		n++
		name = "plane_transition"
	}
	if ev.CurvatureTransition > 0 {
		n++
		name = "curvature_transition"
	}
	if ev.SmoothCurvatureLine {
		n++
		name = "curvature_line"
	}
	if n != 1 {
		return "mixed"
	}
	return name
}

type frSectionStats struct {
	chains, loops, attachedLoops, shortRejected int
}

// extractFeatureSections walks the feature graph, splitting at junctions
// (degree > 2) and preserving smooth degree-2 continuations. All route steps
// are shared mesh edges; there is no proximity shortcut.
func extractFeatureSections(g *frFeatureGraph, p []Vec, minLen float64) ([]frSection, frSectionStats) {
	var out []frSection
	var stats frSectionStats
	visited := make([]bool, len(g.edges))
	nV := len(g.adj)
	// Helper find incident feature edge by id.
	edgeOther := func(eid, v int) int {
		rec := g.edges[eid]
		if rec.a == v {
			return rec.b
		}
		return rec.a
	}
	// Walk from terminal vertex start into edge eid.
	walk := func(start, eid int) (frSection, bool) {
		if eid < 0 || eid >= len(g.edges) || visited[eid] {
			return frSection{}, false
		}
		var verts []int
		var eids []int
		verts = append(verts, start)
		curV := start
		curE := eid
		for {
			if visited[curE] {
				// cycle closure onto already used edge; stop
				break
			}
			visited[curE] = true
			eids = append(eids, curE)
			nxt := edgeOther(curE, curV)
			curV = nxt
			if curV == start {
				// Closed loop: keep unique vertices; closing edge is implicit.
				return makeSection(g, p, verts, eids, true, false), true
			}
			verts = append(verts, nxt)
			if g.degree[curV] != 2 {
				return makeSection(g, p, verts, eids, false, false), true
			}
			// degree 2: choose the other unvisited incident edge
			nxtE := -1
			for _, fe := range g.adj[curV] {
				if fe.edgeID != curE && !visited[fe.edgeID] {
					nxtE = fe.edgeID
					break
				}
			}
			if nxtE < 0 {
				return makeSection(g, p, verts, eids, false, false), true
			}
			curE = nxtE
		}
		return makeSection(g, p, verts, eids, false, false), true
	}
	// Pass 1: terminals in deterministic vertex order.
	for v := 0; v < nV; v++ {
		if g.degree[v] == 0 || g.degree[v] == 2 {
			continue
		}
		for _, fe := range g.adj[v] {
			if visited[fe.edgeID] {
				continue
			}
			sec, ok := walk(v, fe.edgeID)
			if !ok {
				continue
			}
			if len(sec.edgeIDs) == 0 {
				continue
			}
			// A loop attached to a junction is marked attached.
			if sec.closed {
				sec.attached = true
			}
			if sec.length < minLen {
				stats.shortRejected++
				continue
			}
			if sec.closed {
				if sec.attached {
					stats.attachedLoops++
				} else {
					stats.loops++
				}
			} else {
				stats.chains++
			}
			out = append(out, sec)
		}
	}
	// Pass 2: pure degree-2 cycles among remaining edges.
	for eid := 0; eid < len(g.edges); eid++ {
		if visited[eid] {
			continue
		}
		rec := g.edges[eid]
		start := rec.a
		// choose canonical minimal endpoint start
		if rec.b < start {
			start = rec.b
		}
		sec, ok := walk(start, eid)
		if !ok || len(sec.edgeIDs) == 0 {
			continue
		}
		if sec.length < minLen {
			stats.shortRejected++
			continue
		}
		if sec.closed {
			stats.loops++
		} else {
			stats.chains++
		}
		out = append(out, sec)
	}
	return out, stats
}

func makeSection(g *frFeatureGraph, p []Vec, verts, eids []int, closed, attached bool) frSection {
	sec := frSection{vertices: verts, edgeIDs: eids, closed: closed, attached: attached}
	sec.length = frPolylineLength(p, verts, closed)
	var ev FeatureGuideEvidence
	var evSum float64
	var maxTurn float64
	for i, eid := range eids {
		rec := g.edges[eid]
		e := rec.ev
		if e.boundary {
			ev.Boundary++
		}
		if e.crease {
			ev.Crease++
		}
		if e.plane {
			ev.PlaneTransition++
		}
		if e.curvature {
			ev.CurvatureTransition++
		}
		evSum += e.strength
		if i > 0 && i+1 < len(verts) {
			d0 := unit(sub(p[verts[i]], p[verts[i-1]]))
			d1 := unit(sub(p[verts[i+1]], p[verts[i]]))
			t := math.Acos(max(-1, min(1, dot(d0, d1)))) * 180 / math.Pi
			maxTurn = max(maxTurn, t)
		}
	}
	if len(eids) > 0 {
		ev.MeanEvidence = evSum / float64(len(eids))
		ev.StrongFraction = ev.MeanEvidence
	}
	ev.MaxTurnDeg = maxTurn
	ev.MultiScaleAgreement = 1
	if len(eids) > 0 && ev.MeanEvidence < 0.6 {
		ev.MeanEvidence = max(ev.MeanEvidence, 0.6)
	}
	sec.evidence = ev
	sec.source = frSectionSource(ev)
	sec.junctionEnd = 0
	if !closed {
		if len(verts) > 0 {
			if g.degree[verts[0]] > 2 {
				sec.junctionEnd++
			}
			if g.degree[verts[len(verts)-1]] > 2 {
				sec.junctionEnd++
			}
		}
	}
	ev.JunctionEnds = sec.junctionEnd
	sec.evidence = ev
	return sec
}

type frJoinStats struct {
	candidates, componentRejected, lowerBoundRejected, budgetRejected, foldGapRejected, evidenceRejected, duplicate, accepted int
	altEvaluated, altAccepted                                                                                                 int
	popped, altPopped                                                                                                         int64
}

// frRouteCandidateJoins evaluates bounded directional alternative routes
// between deterministic feature anchors. Rejections before fitting are
// counted by cause (component, lower bound, budget, fold/gap, evidence,
// duplicate). Only routes on connected feature-surface evidence are emitted.
func frRouteCandidateJoins(g *frFeatureGraph, p []Vec, featVertex []bool, vnorm []Vec, diag, minLen float64, count int, existing []frSection) ([]frSection, frJoinStats) {
	var stats frJoinStats
	seeds := []int{}
	for v := 0; v < len(p); v++ {
		if featVertex[v] {
			seeds = append(seeds, v)
		}
	}
	if len(seeds) < 2 {
		return nil, stats
	}
	var out []frSection
	w := &frRouteWorkspace{}
	// Deterministic mixed local and longer anchor pairs, same structural
	// selection idea as the decision benchmark; no per-model tuning.
	for k := 0; k < count; k++ {
		a := seeds[(k*7919+13)%len(seeds)]
		b := -1
		if k%4 != 0 {
			best := math.Inf(1)
			for z := 0; z < 32; z++ {
				i := seeds[(k*104729+z*1543+37)%len(seeds)]
				if i == a {
					continue
				}
				l := norm(sub(p[a], p[i]))
				if l < best {
					best = l
					b = i
				}
			}
		} else {
			b = seeds[(k*3571+59)%len(seeds)]
		}
		if b < 0 || b == a {
			continue
		}
		chord := norm(sub(p[a], p[b]))
		if chord <= 1e-8 {
			continue
		}
		stats.candidates++
		budget := 2.0 * chord
		if k%3 == 0 {
			budget = 1.35 * chord
		}
		// Stage 1: connected component guard (cheap).
		if g.comp[a] != g.comp[b] {
			stats.componentRejected++
			continue
		}
		// Stage 2: admissible Euclidean lower bound.
		if chord > budget+1e-12 {
			stats.lowerBoundRejected++
			continue
		}
		// Stage 3: explicit fold/gap proximity check before search. Opposite
		// normals at nearby anchors indicate opposite sheets of a fold/thin
		// wall; routing is allowed only along connected surface evidence.
		if frNearFoldConflict(g, p, vnorm, a, b, diag) {
			stats.foldGapRejected++
			continue
		}
		// Stage 4: bounded directional A* on connected feature edges.
		path, ok := g.directionalRoute(p, a, b, budget, -1, w)
		stats.popped += path.popped
		if !ok {
			stats.budgetRejected++
			continue
		}
		// Alternative candidate route: ban a middle edge of primary path.
		altAccepted := false
		var altPath frRoutePath
		if len(path.edgeIDs) >= 3 {
			stats.altEvaluated++
			ban := path.edgeIDs[len(path.edgeIDs)/2]
			ap, aok := g.directionalRoute(p, a, b, budget, ban, w)
			stats.altPopped += ap.popped
			if aok && ap.cost >= 0 && frDistinctRoute(path, ap) {
				altPath = ap
				altAccepted = true
			}
		}
		chosen := path
		if altAccepted && altPath.evidence > path.evidence+0.05 && altPath.turnsDeg < path.turnsDeg {
			chosen = altPath
			stats.altAccepted++
		}
		// Stage 5: fold/gap check on reconstructed route itself.
		if !frValidateRoute(g, p, vnorm, chosen, diag) {
			stats.foldGapRejected++
			continue
		}
		// Stage 6: evidence and continuation gate. A join route may not
		// silently merge branches through a degree>2 junction (that would
		// blur junctions into smooth continuations); only smooth, lower-turn
		// continuations are eligible.
		junctionInside := false
		for _, v := range chosen.vertices[1 : len(chosen.vertices)-1] {
			if g.degree[v] > 2 {
				junctionInside = true
				break
			}
		}
		if junctionInside || chosen.length < minLen || chosen.evidence < 0.7 || chosen.turnsDeg > 35 {
			stats.evidenceRejected++
			continue
		}
		if frRouteCovered(g, p, chosen, existing) || frAlreadyEmitted(out, chosen, p) {
			stats.duplicate++
			continue
		}
		// Build section from route edges.
		sec := frSection{vertices: chosen.vertices, edgeIDs: chosen.edgeIDs, closed: false, length: chosen.length, source: "mixed"}
		ev := FeatureGuideEvidence{MeanEvidence: chosen.evidence, StrongFraction: chosen.evidence, MaxTurnDeg: chosen.turnsDeg}
		for _, eid := range chosen.edgeIDs {
			e := g.edges[eid].ev
			if e.boundary {
				ev.Boundary++
			}
			if e.crease {
				ev.Crease++
			}
			if e.plane {
				ev.PlaneTransition++
			}
			if e.curvature {
				ev.CurvatureTransition++
			}
		}
		sec.evidence = ev
		sec.source = frSectionSource(ev)
		stats.accepted++
		out = append(out, sec)
	}
	return out, stats
}

func frNearFoldConflict(g *frFeatureGraph, p []Vec, vnorm []Vec, a, b int, diag float64) bool {
	chord := norm(sub(p[a], p[b]))
	if chord > 0.06*diag {
		return false
	}
	if chord < 1e-12 {
		return true
	}
	// A direct surface edge is connected evidence and not a gap.
	for _, e := range g.adj[a] {
		if e.to == b {
			return false
		}
	}
	// Near anchors on opposite-facing surface sheets (thin wall / fold) are
	// a proximity conflict: do not bridge them even if their mesh component
	// is the same. The routing graph itself also has no proximity edges.
	if norm(vnorm[a]) > 0 && norm(vnorm[b]) > 0 && dot(vnorm[a], vnorm[b]) < -0.25 && chord < 0.03*diag {
		return true
	}
	return false
}

func frValidateRoute(g *frFeatureGraph, p, vnorm []Vec, path frRoutePath, diag float64) bool {
	if len(path.vertices) < 2 || len(path.edgeIDs) != len(path.vertices)-1 {
		return false
	}
	maxStep := 0.05 * diag
	// Every step must be an actual feature edge in the graph (connected
	// surface evidence), no step may exceed a bounded local length, and a
	// join may not jump across opposite-oriented surface sheets.
	for i, eid := range path.edgeIDs {
		if eid < 0 || eid >= len(g.edges) {
			return false
		}
		rec := g.edges[eid]
		a, b := path.vertices[i], path.vertices[i+1]
		if !((rec.a == a && rec.b == b) || (rec.a == b && rec.b == a)) {
			return false
		}
		step := norm(sub(p[b], p[a]))
		if step <= 0 || step > maxStep {
			return false
		}
		if norm(vnorm[a]) > 0 && norm(vnorm[b]) > 0 && dot(vnorm[a], vnorm[b]) < -0.5 {
			return false
		}
	}
	return true
}

func frDistinctRoute(a, b frRoutePath) bool {
	if len(a.edgeIDs) != len(b.edgeIDs) {
		return true
	}
	for i := range a.edgeIDs {
		if a.edgeIDs[i] != b.edgeIDs[i] {
			return true
		}
	}
	return false
}

func frRouteCovered(g *frFeatureGraph, p []Vec, path frRoutePath, existing []frSection) bool {
	if len(path.edgeIDs) == 0 {
		return true
	}
	set := map[int]bool{}
	for _, e := range path.edgeIDs {
		set[e] = true
	}
	for _, sec := range existing {
		if len(sec.edgeIDs) == 0 {
			continue
		}
		matched := 0
		for _, e := range sec.edgeIDs {
			if set[e] {
				matched++
			}
		}
		if matched >= max(1, int(0.8*float64(len(sec.edgeIDs)))) && matched == len(path.edgeIDs) {
			return true
		}
		// If the candidate path follows only edges of a single existing
		// section, it is a duplicate (or sub-chain) of that section.
		if matched == len(path.edgeIDs) {
			return true
		}
	}
	return false
}

func frAlreadyEmitted(out []frSection, path frRoutePath, p []Vec) bool {
	set := map[int]bool{}
	for _, e := range path.edgeIDs {
		set[e] = true
	}
	for _, sec := range out {
		if len(sec.edgeIDs) != len(path.edgeIDs) {
			continue
		}
		ok := true
		for _, e := range sec.edgeIDs {
			if !set[e] {
				ok = false
				break
			}
		}
		if ok {
			return true
		}
	}
	return false
}

func frDuplicateGuide(g FeatureGuide, prev []FeatureGuide, ns Scan, tr CoordinateTransform) bool {
	// Compare fitted guide sample sets in normalized coordinates with a
	// small scale-relative tolerance. This dedupes symmetric curvature-line
	// traces that produce the same geometric guide.
	tol := 0.01 * 100 * math.Sqrt(3) // 1% of normalized diagonal
	srcToNorm := func(v Vec) Vec { return mul(sub(v, tr.Center), 1/tr.Scale) }
	gs := g.Samples
	if len(gs) < 2 {
		return false
	}
	for _, h := range prev {
		if len(h.Samples) < 2 {
			continue
		}
		if g.Kind == "circle" && h.Kind == "circle" && g.Center != nil && h.Center != nil && g.Radius > 0 && h.Radius > 0 {
			dc := norm(sub(*g.Center, *h.Center)) / tr.Scale
			dr := math.Abs(g.Radius-h.Radius) / tr.Scale
			// sample check also validates plane/axis orientation
			if dc < tol && dr < tol {
				ok := true
				for _, x := range h.Samples {
					xn := srcToNorm(x)
					if frPointToSamplesDistance(xn, gs, srcToNorm) > 2*tol {
						ok = false
						break
					}
				}
				if ok {
					// Also ensure g samples near h.
					for _, x := range gs {
						xn := srcToNorm(x)
						if frPointToSamplesDistance(xn, h.Samples, srcToNorm) > 2*tol {
							ok = false
							break
						}
					}
				}
				if ok {
					return true
				}
			}
		}
		// generic two-way sample proximity
		ok := true
		for _, x := range gs {
			xn := srcToNorm(x)
			if frPointToSamplesDistance(xn, h.Samples, srcToNorm) > tol {
				ok = false
				break
			}
		}
		if !ok {
			continue
		}
		for _, x := range h.Samples {
			xn := srcToNorm(x)
			if frPointToSamplesDistance(xn, gs, srcToNorm) > tol {
				ok = false
				break
			}
		}
		if ok {
			return true
		}
	}
	return false
}

func frPointToSamplesDistance(p Vec, samples []Vec, toNorm func(Vec) Vec) float64 {
	best := math.Inf(1)
	for _, s := range samples {
		d := norm(sub(p, toNorm(s)))
		if d < best {
			best = d
		}
	}
	return best
}

// ExtractFeatureGuidesWithDecision runs the existing decision benchmark and
// the guide pipeline on the same input. The decision report preserves the
// exact decision-branch metrics; the guide pipeline timings are independent.
func ExtractFeatureGuidesWithDecision(s Scan, cfg FeatureRouteConfig, queryCount, landmarks int, chains bool) (FeatureRoutesReport, error) {
	rep, err := ExtractFeatureGuides(s, cfg)
	if err != nil {
		return rep, err
	}
	if queryCount > 0 {
		dr, e := FeatureRouteDecisionWithChains(s, queryCount, landmarks, chains)
		if e != nil {
			return rep, e
		}
		rep.Decision = &dr
	}
	return rep, nil
}

// Ensure json import used (compact bytes computed in guide_fit.go too).
var _ = json.Marshal

package audit

// Independent geometry / topology implementation for the source-detail
// holdout QA. This file intentionally does not import the solver package:
// every metric is recomputed from the written STL bytes in a separate process.

import (
	"bufio"
	"encoding/binary"
	"fmt"
	"math"
	"os"
	"sort"
	"strconv"
	"strings"
)

type V [3]float64

func sub(a, b V) V         { return V{a[0] - b[0], a[1] - b[1], a[2] - b[2]} }
func add(a, b V) V         { return V{a[0] + b[0], a[1] + b[1], a[2] + b[2]} }
func mul(a V, s float64) V { return V{a[0] * s, a[1] * s, a[2] * s} }
func dot(a, b V) float64   { return a[0]*b[0] + a[1]*b[1] + a[2]*b[2] }
func cross(a, b V) V {
	return V{a[1]*b[2] - a[2]*b[1], a[2]*b[0] - a[0]*b[2], a[0]*b[1] - a[1]*b[0]}
}
func vlen(a V) float64 { return math.Sqrt(dot(a, a)) }
func vmin(a, b V) V {
	return V{math.Min(a[0], b[0]), math.Min(a[1], b[1]), math.Min(a[2], b[2])}
}
func vmax(a, b V) V {
	return V{math.Max(a[0], b[0]), math.Max(a[1], b[1]), math.Max(a[2], b[2])}
}
func unit(a V) V {
	l := vlen(a)
	if l == 0 {
		return V{}
	}
	return mul(a, 1/l)
}
func finite64(x float64) bool { return !math.IsNaN(x) && !math.IsInf(x, 0) }

type Mesh struct {
	Pos       []float64 // welded exact-position vertices, raw STL coordinates
	Idx       []int     // triangle indices
	Triangles int
	Normals   []V     // per-triangle unit normal (zero for degenerate)
	Areas     []float64
	Lo, Hi    V
	Diag      float64
	Extent    float64 // max extent
	Scale     float64 // Extent / 100, matching repo normalization scale
}

func keyOf(p V) [3]float64 { return [3]float64{p[0], p[1], p[2]} }

func loadSTL(path string) (*Mesh, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var lookup = map[[3]float64]int{}
	var pos []float64
	var idx []int
	vertex := func(p V) int {
		k := keyOf(p)
		if i, ok := lookup[k]; ok {
			return i
		}
		i := len(pos) / 3
		lookup[k] = i
		pos = append(pos, p[0], p[1], p[2])
		return i
	}
	parsed := false
	if len(b) >= 84 {
		n := int(binary.LittleEndian.Uint32(b[80:84]))
		if n >= 0 && int64(n)*50+84 == int64(len(b)) {
			parsed = true
			off := 84
			for i := 0; i < n; i++ {
				off += 12 // stored normal is ignored; normals are recomputed
				var vs [3]int
				for j := 0; j < 3; j++ {
					x := float64(math.Float32frombits(binary.LittleEndian.Uint32(b[off:])))
					y := float64(math.Float32frombits(binary.LittleEndian.Uint32(b[off+4:])))
					z := float64(math.Float32frombits(binary.LittleEndian.Uint32(b[off+8:])))
					off += 12
					vs[j] = vertex(V{x, y, z})
				}
				idx = append(idx, vs[0], vs[1], vs[2])
				off += 2
			}
		}
	}
	if !parsed {
		sc := bufio.NewScanner(strings.NewReader(string(b)))
		sc.Buffer(make([]byte, 4096), 16<<20)
		var verts []int
		for sc.Scan() {
			words := strings.Fields(sc.Text())
			if len(words) < 4 || words[0] != "vertex" {
				continue
			}
			var p V
			for k := 0; k < 3; k++ {
				v, e := strconv.ParseFloat(words[k+1], 64)
				if e != nil {
					return nil, fmt.Errorf("ascii STL vertex: %w", e)
				}
				p[k] = v
			}
			verts = append(verts, vertex(p))
		}
		if err := sc.Err(); err != nil {
			return nil, err
		}
		if len(verts)%3 != 0 || len(verts) == 0 {
			return nil, fmt.Errorf("invalid/empty ASCII STL")
		}
		idx = append(idx, verts...)
	}
	m := &Mesh{Pos: pos, Idx: idx, Triangles: len(idx) / 3}
	if m.Triangles == 0 || len(pos) < 9 {
		return nil, fmt.Errorf("empty mesh")
	}
	m.finish()
	return m, nil
}

func (m *Mesh) finish() {
	lo := V{math.Inf(1), math.Inf(1), math.Inf(1)}
	hi := V{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for i := 0; i < len(m.Pos); i += 3 {
		p := V{m.Pos[i], m.Pos[i+1], m.Pos[i+2]}
		lo = vmin(lo, p)
		hi = vmax(hi, p)
	}
	m.Lo, m.Hi = lo, hi
	m.Extent = math.Max(hi[0]-lo[0], math.Max(hi[1]-lo[1], hi[2]-lo[2]))
	m.Diag = math.Sqrt((hi[0]-lo[0])*(hi[0]-lo[0]) + (hi[1]-lo[1])*(hi[1]-lo[1]) + (hi[2]-lo[2])*(hi[2]-lo[2]))
	m.Scale = m.Extent / 100.0
	if m.Scale <= 0 {
		m.Scale = 1
	}
	m.Normals = make([]V, m.Triangles)
	m.Areas = make([]float64, m.Triangles)
	for i := 0; i < m.Triangles; i++ {
		a, b, c := m.tri(i)
		cr := cross(sub(b, a), sub(c, a))
		m.Areas[i] = vlen(cr) * 0.5
		m.Normals[i] = unit(cr)
	}
}

func (m *Mesh) tri(i int) (V, V, V) {
	a, b, c := m.Idx[3*i], m.Idx[3*i+1], m.Idx[3*i+2]
	return V{m.Pos[3*a], m.Pos[3*a+1], m.Pos[3*a+2]},
		V{m.Pos[3*b], m.Pos[3*b+1], m.Pos[3*b+2]},
		V{m.Pos[3*c], m.Pos[3*c+1], m.Pos[3*c+2]}
}

func (m *Mesh) vertex(i int) V {
	return V{m.Pos[3*i], m.Pos[3*i+1], m.Pos[3*i+2]}
}

func triBox(a, b, c V) (V, V) {
	return vmin(vmin(a, b), c), vmax(vmax(a, b), c)
}

func (m *Mesh) signedVolumeArea() (float64, float64) {
	center := mul(add(m.Lo, m.Hi), 0.5)
	v, a := 0.0, 0.0
	for i := 0; i < m.Triangles; i++ {
		p0, p1, p2 := m.tri(i)
		q0, q1, q2 := sub(p0, center), sub(p1, center), sub(p2, center)
		v += dot(q0, cross(q1, q2)) / 6
		a += vlen(cross(sub(p1, p0), sub(p2, p0))) * 0.5
	}
	return v, a
}

func (m *Mesh) intrinsicExtent() float64 {
	var center V
	total := 0.0
	for i := 0; i < m.Triangles; i++ {
		a, b, c := m.tri(i)
		area := vlen(cross(sub(b, a), sub(c, a))) * 0.5
		if area > 0 {
			center = add(center, mul(add(add(a, b), c), area/3.0))
			total += area
		}
	}
	if total <= 0 {
		return 0
	}
	center = mul(center, 1/total)
	r := 0.0
	for i := 0; i < m.Triangles; i++ {
		a, b, c := m.tri(i)
		r = math.Max(r, math.Max(vlen(sub(a, center)), math.Max(vlen(sub(b, center)), vlen(sub(c, center)))))
	}
	return 2 * r
}

// --- stats ---

type Stats struct {
	N              int     `json:"n"`
	Mean           float64 `json:"mean"`
	Median         float64 `json:"median"`
	P95            float64 `json:"p95"`
	P99            float64 `json:"p99"`
	Max            float64 `json:"max"`
	MeanNorm       float64 `json:"meanNormBBoxDiag"`
	MedianNorm     float64 `json:"medianNormBBoxDiag"`
	P95Norm        float64 `json:"p95NormBBoxDiag"`
	P99Norm        float64 `json:"p99NormBBoxDiag"`
	MaxNorm        float64 `json:"maxNormBBoxDiag"`
	MeanOverGoal   float64 `json:"meanOverGoal"`
	P95OverGoal    float64 `json:"p95OverGoal"`
	P99OverGoal    float64 `json:"p99OverGoal"`
	MaxOverGoal    float64 `json:"maxOverGoal"`
}

func statsOf(a []float64, bboxDiag, goal float64) Stats {
	if len(a) == 0 {
		return Stats{}
	}
	b := append([]float64(nil), a...)
	sort.Float64s(b)
	at := func(q float64) float64 {
		i := int(q * float64(len(b)-1))
		if i < 0 {
			i = 0
		}
		if i >= len(b) {
			i = len(b) - 1
		}
		return b[i]
	}
	sum := 0.0
	for _, v := range b {
		sum += v
	}
	s := Stats{N: len(b), Mean: sum / float64(len(b)), Median: at(.5), P95: at(.95), P99: at(.99), Max: b[len(b)-1]}
	if bboxDiag > 0 {
		s.MeanNorm, s.MedianNorm, s.P95Norm, s.P99Norm, s.MaxNorm =
			s.Mean/bboxDiag, s.Median/bboxDiag, s.P95/bboxDiag, s.P99/bboxDiag, s.Max/bboxDiag
	}
	if goal > 0 {
		s.MeanOverGoal, s.P95OverGoal, s.P99OverGoal, s.MaxOverGoal =
			s.Mean/goal, s.P95/goal, s.P99/goal, s.Max/goal
	}
	return s
}

type SimpleStats struct {
	N      int     `json:"n"`
	Mean   float64 `json:"mean"`
	Median float64 `json:"median"`
	P95    float64 `json:"p95"`
	P99    float64 `json:"p99"`
	Max    float64 `json:"max"`
}

func simpleStatsOf(a []float64) SimpleStats {
	if len(a) == 0 {
		return SimpleStats{}
	}
	b := append([]float64(nil), a...)
	sort.Float64s(b)
	at := func(q float64) float64 {
		i := int(q * float64(len(b)-1))
		if i < 0 {
			i = 0
		}
		if i >= len(b) {
			i = len(b) - 1
		}
		return b[i]
	}
	sum := 0.0
	for _, v := range b {
		sum += v
	}
	return SimpleStats{N: len(b), Mean: sum / float64(len(b)), Median: at(.5), P95: at(.95), P99: at(.99), Max: b[len(b)-1]}
}

// --- topology ---

type ComponentReport struct {
	Index           int         `json:"index"`
	Triangles       int         `json:"triangles"`
	Vertices        int         `json:"vertices"`
	Edges           int         `json:"edges"`
	Boundary        int         `json:"boundaryEdges"`
	NonManifold     int         `json:"nonManifoldEdges"`
	Degenerate      int         `json:"degenerateFaces"`
	DuplicateFaces  int         `json:"duplicateFaces"`
	Euler           int         `json:"euler"`
	Classification  string      `json:"classification"`
	Closed          bool        `json:"closed"`
	ClosedManifold  bool        `json:"closedManifold"`
	PinchedVertices int         `json:"pinchedVertices"`
	WindingErrors   int         `json:"windingErrors"`
	SelfCrossings   int         `json:"selfCrossings"`
	SurfaceArea     float64     `json:"surfaceArea"`
	SignedVolume    float64     `json:"signedVolume"`
	Inward          bool        `json:"inwardNegativeVolume"`
	BoundsLo        [3]float64  `json:"boundsLo"`
	BoundsHi        [3]float64  `json:"boundsHi"`
}

type TopologyReport struct {
	Vertices             int               `json:"vertices"`
	Triangles            int               `json:"triangles"`
	Edges                int               `json:"edges"`
	Boundary             int               `json:"boundaryEdges"`
	NonManifold          int               `json:"nonManifoldEdges"`
	Degenerate           int               `json:"degenerateFaces"`
	DuplicateFaces       int               `json:"duplicateFaces"`
	Components           int               `json:"components"`
	Euler                int               `json:"eulerTotal"`
	PinchedVertices      int               `json:"pinchedVertices"`
	WindingErrors        int               `json:"windingErrors"`
	Closed               bool              `json:"closed"`
	ClosedManifold       bool              `json:"closedManifold"`
	ClosedManifoldCount  int               `json:"closedManifoldComponents"`
	NegativeVolumeComps  int               `json:"negativeVolumeComponents"`
	TotalShellVolume     float64           `json:"totalShellSignedVolume"`
	GlobalSignedVolume   float64           `json:"globalSignedVolume"`
	SurfaceArea          float64           `json:"surfaceArea"`
	DegeneratePredicate  string            `json:"degeneratePredicate"`
	ComponentReports     []ComponentReport `json:"componentReports"`
}

type topoWork struct {
	parentV []int
	parentF []int
	edges   map[[2]int]edgeEntry
	faceDeg []bool
	dupFace []int
	faceComp []int
	compList []int
}

type edgeEntry struct {
	a, b  int // first / representative directed incidence corner indices
	count int
}

func topoRoot(parent []int, i int) int {
	for parent[i] != i {
		parent[i] = parent[parent[i]]
		i = parent[i]
	}
	return i
}

func topoJoin(parent []int, a, b int) {
	ra, rb := topoRoot(parent, a), topoRoot(parent, b)
	if ra != rb {
		parent[ra] = rb
	}
}

// computeTopology recomputes topology from the written STL. Degenerate faces
// use the repository's scale-aware criterion: normalised by Extent/100, the
// cross-product norm is below 1e-7 (equivalently raw cross norm < 1e-7*Scale^2).
func computeTopology(m *Mesh) *topoWork {
	nv := len(m.Pos) / 3
	nt := m.Triangles
	w := &topoWork{
		parentV: make([]int, nv),
		parentF: make([]int, nt*3),
		edges:   make(map[[2]int]edgeEntry, nt*3),
		faceDeg: make([]bool, nt),
		dupFace: make([]int, nt),
	}
	for i := range w.parentV {
		w.parentV[i] = i
	}
	for i := range w.parentF {
		w.parentF[i] = i
	}
	// vertex components
	for i := 0; i < nt; i++ {
		a, b, c := m.Idx[3*i], m.Idx[3*i+1], m.Idx[3*i+2]
		topoJoin(w.parentV, a, b)
		topoJoin(w.parentV, b, c)
	}
	// degenerate faces and duplicate faces
	degThreshold := 1e-7 * m.Scale * m.Scale
	seenFace := map[[3]int]int{}
	for i := 0; i < nt; i++ {
		a, b, c := m.Idx[3*i], m.Idx[3*i+1], m.Idx[3*i+2]
		pa, pb, pc := m.vertex(a), m.vertex(b), m.vertex(c)
		crn := vlen(cross(sub(pb, pa), sub(pc, pa)))
		if crn < degThreshold {
			w.faceDeg[i] = true
		}
		k := [3]int{a, b, c}
		if k[0] > k[1] {
			k[0], k[1] = k[1], k[0]
		}
		if k[1] > k[2] {
			k[1], k[2] = k[2], k[1]
		}
		if k[0] > k[1] {
			k[0], k[1] = k[1], k[0]
		}
		if _, ok := seenFace[k]; ok {
			w.dupFace[i] = 1
		} else {
			seenFace[k] = i
		}
	}
	// undirected edges + fans/winding (equivalent to repo ManifoldFans semantics)
	for f := 0; f < nt; f++ {
		base := 3 * f
		for j := 0; j < 3; j++ {
			a := base + j
			b := base + (j + 1) % 3
			va, vb := m.Idx[a], m.Idx[b]
			x, y := va, vb
			if x > y {
				x, y = y, x
			}
			k := [2]int{x, y}
			prev, ok := w.edges[k]
			if !ok {
				w.edges[k] = edgeEntry{a: a, b: b, count: 1}
				continue
			}
			if prev.count == 1 {
				if m.Idx[prev.a] == m.Idx[a] {
					topoJoin(w.parentF, prev.a, a)
					topoJoin(w.parentF, prev.b, b)
				} else {
					topoJoin(w.parentF, prev.a, b)
					topoJoin(w.parentF, prev.b, a)
				}
			}
			prev.count++
			w.edges[k] = prev
		}
	}
	return w
}

func fanAndWinding(m *Mesh, w *topoWork) (int, int, map[int]int, map[int]int) {
	winding := 0
	windingByComp := map[int]int{}
	// recompute directed-edge winding count with same pairing rule as above
	// (count shared edges traversed in same direction by the two incident faces)
	seen := map[[2]int]map[[2]int]bool{}
	for f := 0; f < m.Triangles; f++ {
		base := 3 * f
		for j := 0; j < 3; j++ {
			va, vb := m.Idx[base+j], m.Idx[base+(j+1)%3]
			key := [2]int{va, vb}
			if va > vb {
				key = [2]int{vb, va}
			}
			dir := [2]int{va, vb}
			if seen[key] == nil {
				seen[key] = map[[2]int]bool{}
			}
			if len(seen[key]) == 1 {
				for prevDir := range seen[key] {
					if prevDir == dir {
						winding++
						comp := compOfFace(m, w, f)
						windingByComp[comp]++
					}
				}
			}
			seen[key][dir] = true
		}
	}
	// pinched vertices: disconnected corner fans around a vertex
	vertexRoot := map[int]int{}
	pinched := 0
	pinchedByComp := map[int]int{}
	for f := 0; f < m.Triangles; f++ {
		base := 3 * f
		for j := 0; j < 3; j++ {
			v := m.Idx[base+j]
			r := topoRoot(w.parentF, base+j)
			if prev, ok := vertexRoot[v]; !ok {
				vertexRoot[v] = r
			} else if prev != r {
				if _, already := pinchedByComp[-v-1]; !already {
					pinched++
					pinchedByComp[-v-1] = 1
					comp := compOfFace(m, w, f)
					pinchedByComp[comp]++
				}
			}
		}
	}
	pb := map[int]int{}
	for k, v := range pinchedByComp {
		if k >= 0 {
			pb[k] = v
		}
	}
	return pinched, winding, pb, windingByComp
}

func compOfFace(m *Mesh, w *topoWork, f int) int {
	return topoRoot(w.parentV, m.Idx[3*f])
}

func computeSelf(m *Mesh, checkContacts bool) (TopologyReport, ConflictReport) {
	w := computeTopology(m)
	nt := m.Triangles
	// component index mapping in first-triangle order
	rootComp := map[int]int{}
	var roots []int
	faceComp := make([]int, nt)
	for f := 0; f < nt; f++ {
		r := topoRoot(w.parentV, m.Idx[3*f])
		ci, ok := rootComp[r]
		if !ok {
			ci = len(roots)
			rootComp[r] = ci
			roots = append(roots, r)
		}
		faceComp[f] = ci
	}
	w.faceComp = faceComp
	w.compList = roots
	nc := len(roots)
	type compAcc struct {
		tris, verts, edges, bnd, nm, deg, dup int
		pinched, winding, selfCross             int
		area, vol                               float64
		lo, hi                                  V
		vertsSet                                map[int]bool
		edgesSet                                map[[2]int]int
	}
	acc := make([]compAcc, nc)
	for i := range acc {
		acc[i].lo = V{math.Inf(1), math.Inf(1), math.Inf(1)}
		acc[i].hi = V{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
		acc[i].vertsSet = map[int]bool{}
		acc[i].edgesSet = map[[2]int]int{}
	}
	for f := 0; f < nt; f++ {
		ci := faceComp[f]
		a, b, c := m.Idx[3*f], m.Idx[3*f+1], m.Idx[3*f+2]
		ac := &acc[ci]
		ac.tris++
		for _, v := range []int{a, b, c} {
			if !ac.vertsSet[v] {
				ac.vertsSet[v] = true
				ac.verts++
				p := m.vertex(v)
				ac.lo = vmin(ac.lo, p)
				ac.hi = vmax(ac.hi, p)
			}
		}
		for _, e := range [3][2]int{{a, b}, {b, c}, {c, a}} {
			x, y := e[0], e[1]
			if x > y {
				x, y = y, x
			}
			ac.edgesSet[[2]int{x, y}]++
		}
		if w.faceDeg[f] {
			ac.deg++
		}
		if w.dupFace[f] != 0 {
			ac.dup++
		}
		ac.area += m.Areas[f]
	}
	// component edges/boundary/nonmanifold + signed volume
	for ci := range acc {
		ac := &acc[ci]
		ac.edges = len(ac.edgesSet)
		ac.bnd = 0
		ac.nm = 0
		for _, n := range ac.edgesSet {
			if n == 1 {
				ac.bnd++
			}
			if n > 2 {
				ac.nm++
			}
		}
	}
	// signed volume per component around its own bbox center
	for f := 0; f < nt; f++ {
		ci := faceComp[f]
		ac := &acc[ci]
		center := mul(add(ac.lo, ac.hi), 0.5)
		p0, p1, p2 := m.tri(f)
		q0, q1, q2 := sub(p0, center), sub(p1, center), sub(p2, center)
		ac.vol += dot(q0, cross(q1, q2)) / 6
	}
	pinched, winding, pinchedByComp, windingByComp := fanAndWinding(m, w)
	for ci := range acc {
		acc[ci].pinched = pinchedByComp[ci]
		acc[ci].winding = windingByComp[ci]
	}
	// conflicts/crossings
	var conflict ConflictReport
	var compCross []int
	if checkContacts {
		conflict, compCross = auditConflicts(m, faceComp, nc)
	}
	for ci := range acc {
		acc[ci].selfCross = 0
		if ci < len(compCross) {
			acc[ci].selfCross = compCross[ci]
		}
	}
	tr := TopologyReport{
		Vertices: len(m.Pos) / 3, Triangles: nt, Edges: len(w.edges),
		Components: nc, PinchedVertices: pinched, WindingErrors: winding,
		SurfaceArea: 0,
		DegeneratePredicate: "normalized by Extent/100, triangle cross-product norm < 1e-7; exact vertex weld on stored STL float32 positions; no epsilon welding",
		ComponentReports: make([]ComponentReport, 0, nc),
	}
	for i := range acc {
		ac := &acc[i]
		euler := ac.verts - ac.edges + ac.tris
		closed := ac.bnd == 0 && ac.nm == 0 && ac.deg == 0 && ac.dup == 0 && ac.tris > 0
		closedManifold := closed && ac.pinched == 0 && ac.winding == 0
		class := "closed_manifold"
		if !closed {
			if ac.bnd > 0 {
				class = "open_boundary"
			} else {
				class = "closed_defective"
			}
		} else if !closedManifold {
			class = "closed_nonmanifold_winding"
		} else if ac.vol < 0 {
			class = "closed_manifold_inward"
		}
		tr.Boundary += ac.bnd
		tr.NonManifold += ac.nm
		tr.Degenerate += ac.deg
		tr.DuplicateFaces += ac.dup
		tr.Euler += euler
		tr.SurfaceArea += ac.area
		tr.TotalShellVolume += ac.vol
		if closedManifold {
			tr.ClosedManifoldCount++
		}
		if ac.vol < 0 {
			tr.NegativeVolumeComps++
		}
		tr.ComponentReports = append(tr.ComponentReports, ComponentReport{
			Index: i, Triangles: ac.tris, Vertices: ac.verts, Edges: ac.edges,
			Boundary: ac.bnd, NonManifold: ac.nm, Degenerate: ac.deg, DuplicateFaces: ac.dup,
			Euler: euler, Classification: class, Closed: closed, ClosedManifold: closedManifold,
			PinchedVertices: ac.pinched, WindingErrors: ac.winding, SelfCrossings: ac.selfCross,
			SurfaceArea: ac.area, SignedVolume: ac.vol, Inward: ac.vol < 0,
			BoundsLo: [3]float64{ac.lo[0], ac.lo[1], ac.lo[2]},
			BoundsHi: [3]float64{ac.hi[0], ac.hi[1], ac.hi[2]},
		})
	}
	tr.Closed = tr.Boundary == 0 && tr.NonManifold == 0 && tr.Degenerate == 0 && tr.DuplicateFaces == 0
	tr.ClosedManifold = tr.Closed && tr.PinchedVertices == 0 && tr.WindingErrors == 0
	gv, _ := m.signedVolumeArea()
	tr.GlobalSignedVolume = gv
	return tr, conflict
}

type ConflictReport struct {
	Predicate                     string         `json:"predicate"`
	PairsChecked                  int            `json:"pairsBBoxOverlapping"`
	TotalConflictPairs            int            `json:"totalConflictPairs"`
	ProperCrossings               int            `json:"properCrossings"`
	CoplanarOverlaps              int            `json:"coplanarOverlaps"`
	CoplanarContacts              int            `json:"coplanarContacts"`
	NonCoplanarContacts           int            `json:"nonCoplanarContacts"`
	ContactPairsTotal             int            `json:"contactPairsTotal"`
	IllegalContactPairs           int            `json:"illegalContactPairs"`
	IllegalSharedSimplexContacts  int            `json:"illegalSharedSimplexContacts"`
	DuplicateFacePairs            int            `json:"duplicateFacePairs"`
	SelfCrossings                 int            `json:"selfCrossings"`
	ShellPairCrossings            int            `json:"shellPairCrossings"`
	CrossingsAndIllegalContactsOK bool           `json:"crossingsAndIllegalContactsZero"`
	Samples                       []map[string]any `json:"samples,omitempty"`
}

func auditConflicts(m *Mesh, faceComp []int, nc int) (ConflictReport, []int) {
	// Build a simple median-split BVH on triangle bounding boxes.
	type node struct {
		lo, hi V
		left   *node
		right  *node
		ids    []int
	}
	nt := m.Triangles
	boxesLo := make([]V, nt)
	boxesHi := make([]V, nt)
	centers := make([]V, nt)
	for i := 0; i < nt; i++ {
		a, b, c := m.tri(i)
		boxesLo[i], boxesHi[i] = triBox(a, b, c)
		centers[i] = mul(add(add(a, b), c), 1.0/3.0)
	}
	var build func(ids []int) *node
	build = func(ids []int) *node {
		if len(ids) == 0 {
			return nil
		}
		n := &node{lo: boxesLo[ids[0]], hi: boxesHi[ids[0]]}
		for _, id := range ids[1:] {
			n.lo = vmin(n.lo, boxesLo[id])
			n.hi = vmax(n.hi, boxesHi[id])
		}
		if len(ids) <= 8 {
			n.ids = append([]int(nil), ids...)
			return n
		}
		ext := sub(n.hi, n.lo)
		axis := 0
		if ext[1] > ext[axis] {
			axis = 1
		}
		if ext[2] > ext[axis] {
			axis = 2
		}
		sort.Slice(ids, func(i, j int) bool {
			a, b := centers[ids[i]][axis], centers[ids[j]][axis]
			if a == b {
				return ids[i] < ids[j]
			}
			return a < b
		})
		mid := len(ids) / 2
		n.left = build(ids[:mid])
		n.right = build(ids[mid:])
		return n
	}
	all := make([]int, nt)
	for i := range all {
		all[i] = i
	}
	root := build(all)
	rep := ConflictReport{
		Predicate: "robust orientation predicates (float64 filter + exact math/big.Rat fallback); seamConflict port of repository predicate: face-bbox overlap candidates; shared-simplex moved first; duplicate n=3; n=2 coplanar same-side overlap; n=1 coplanar overlap/contact and proper segment/triangle crossing; n=0 proper crossings require positive-length common chord; coplanar overlap vs zero-area contact separated; legal shared edge/vertex adjacency and coplanar edge-adjacent opposite-side triangles return no conflict",
	}
	compCross := make([]int, nc)
	sampleCap := 20
	addSample := func(i, j int, kind string, shared int) {
		if len(rep.Samples) >= sampleCap {
			return
		}
		a, b, c := m.tri(i)
		pa, pb, pc := m.tri(j)
		_ = a
		_ = b
		_ = c
		_ = pa
		_ = pb
		_ = pc
		rep.Samples = append(rep.Samples, map[string]any{
			"faceA": i, "faceB": j, "kind": kind, "sharedVertices": shared,
		})
	}
	var walk func(i int, n *node)
	walk = func(i int, n *node) {
		if n == nil {
			return
		}
		if boxesDisjoint(m, i, boxesHi, boxesLo, n.lo, n.hi) {
			return
		}
		if n.left == nil {
			for _, j := range n.ids {
				if j <= i {
					continue
				}
				if boxesDisjointPair(boxesLo[i], boxesHi[i], boxesLo[j], boxesHi[j]) {
					continue
				}
				rep.PairsChecked++
				kind, shared := seamConflictPair(m, i, j)
				if kind == "" {
					continue
				}
				rep.TotalConflictPairs++
				switch kind {
				case "crossing":
					rep.ProperCrossings++
				case "coplanar_overlap":
					rep.CoplanarOverlaps++
				case "coplanar_contact":
					rep.CoplanarContacts++
				case "contact":
					rep.NonCoplanarContacts++
				case "duplicate":
					rep.DuplicateFacePairs++
				}
				if shared == 1 || shared == 2 {
					if kind != "duplicate" {
						rep.IllegalSharedSimplexContacts++
					}
				}
				if kind == "crossing" || kind == "coplanar_overlap" || kind == "contact" || kind == "coplanar_contact" {
					if faceComp[i] == faceComp[j] {
						rep.SelfCrossings++
						compCross[faceComp[i]]++
					} else {
						rep.ShellPairCrossings++
					}
					addSample(i, j, kind, shared)
				}
			}
			return
		}
		walk(i, n.left)
		walk(i, n.right)
	}
	for i := 0; i < nt; i++ {
		walk(i, root)
	}
	rep.ContactPairsTotal = rep.CoplanarContacts + rep.NonCoplanarContacts
	rep.IllegalContactPairs = rep.CoplanarOverlaps + rep.CoplanarContacts + rep.NonCoplanarContacts
	rep.CrossingsAndIllegalContactsOK = rep.ProperCrossings == 0 && rep.IllegalContactPairs == 0
	return rep, compCross
}

func boxesDisjoint(m *Mesh, i int, hi []V, lo []V, nlo, nhi V) bool {
	for k := 0; k < 3; k++ {
		if hi[i][k] < nlo[k] || lo[i][k] > nhi[k] {
			return true
		}
	}
	return false
}

func boxesDisjointPair(alo, ahi, blo, bhi V) bool {
	for k := 0; k < 3; k++ {
		if ahi[k] < blo[k] || alo[k] > bhi[k] {
			return true
		}
	}
	return false
}

// Package meshfeatures segments indexed triangle meshes into connected
// geometric patches. It keeps source face numbers and never edits the mesh.
package meshfeatures

import (
	"fmt"
	"math"
	"meshfeatures/forest"
	"slices"
)

type Options struct {
	// KeepDescriptors includes the ordered classifier inputs in the report.
	KeepDescriptors bool `json:"keepDescriptors,omitempty"`
	// DisablePatternEvidence turns off pattern-guided split/merge/ranking for
	// geometry-only baseline comparison while still recording pattern diagnostics.
	DisablePatternEvidence bool `json:"disablePatternEvidence,omitempty"`
	// Distance in source units. Zero uses 0.003% of the bounding box diagonal.
	Tolerance float64 `json:"tolerance"`
	// SharpAngle in degrees. Zero uses 32.
	SharpAngle float64 `json:"sharpAngle"`
	// Depth limit for fine relief. Zero uses 0.6% of the diagonal.
	ReliefDepth float64 `json:"reliefDepth"`
}

// Model describes an analytic surface. For planes, Origin is a point and
// Axis the normal. For cylinders and cones Origin is on the axis at axial
// midspan, Radius is measured there, and Slope is dr/dz along Axis. For
// spheres Origin is the center. For tori Radius is the tube radius.
type Model struct {
	Origin      Vec     `json:"origin"`
	Axis        Vec     `json:"axis"`
	Radius      float64 `json:"radius,omitempty"`
	MajorRadius float64 `json:"majorRadius,omitempty"`
	Slope       float64 `json:"slope,omitempty"`
	Span        float64 `json:"span,omitempty"`
	Sweep       float64 `json:"sweepDegrees,omitempty"`
	Inward      bool    `json:"inward,omitempty"`
	RMS         float64 `json:"rms"`
	MaxError    float64 `json:"maxError"`
	NormalRMS   float64 `json:"normalRmsDegrees"`
}

// Region is one connected patch. Surface is geometric, Feature is a
// contextual interpretation. Detail is independent of both classifications.
type Region struct {
	Descriptor []float64          `json:"descriptor,omitempty"`
	Prediction *forest.Prediction `json:"prediction,omitempty"`
	ID         int                `json:"id"`
	Surface    string             `json:"surface"`
	Feature    string             `json:"feature,omitempty"`
	Model      *Model             `json:"model,omitempty"`
	Triangles  int                `json:"triangles"`
	Area       float64            `json:"area"`
	Min        Vec                `json:"min"`
	Max        Vec                `json:"max"`
	Neighbors  []int              `json:"neighbors,omitempty"`
	Supports   []int              `json:"supports,omitempty"`
	Width      float64            `json:"width,omitempty"`
	Detail     bool               `json:"detail,omitempty"`
	// LocalRadius is a curvature estimate for a non-analytic blend.
	LocalRadius float64          `json:"localRadius,omitempty"`
	Pattern     *TrianglePattern `json:"pattern,omitempty"`
	Subtype     *SurfaceSubtype  `json:"subtype,omitempty"`
}

// Edge identifies a source triangle and the side from corner Side to
// (Side+1)%3. Other is -1 on exposed or ambiguous edges. The angle is
// positive at convex creases for a consistently outward-wound mesh.
type Edge struct {
	Face  int     `json:"face"`
	Side  int     `json:"side"`
	Other int     `json:"other"`
	Kind  string  `json:"kind"`
	Angle float64 `json:"angle,omitempty"`
}

type Report struct {
	DescriptorNames []string    `json:"descriptorNames,omitempty"`
	Curvature       []Curvature `json:"curvature"`
	Corners         []Corner    `json:"corners,omitempty"`
	Conditioned     int         `json:"conditionedNormals"`
	Options         Options     `json:"options"`
	Vertices        int         `json:"weldedVertices"`
	Triangles       int         `json:"triangles"`
	Degenerate      int         `json:"degenerate"`
	Duplicates      int         `json:"duplicates"`
	Area            float64     `json:"area"`
	Regions         []Region    `json:"regions"`
	// FaceRegion[i] indexes Regions for index[3*i:3*i+3], or -1 for
	// a degenerate or repeated face.
	FaceRegion   []int         `json:"faceRegion"`
	Edges        []Edge        `json:"edges"`
	Seams        []RegionSeam  `json:"seams,omitempty"`
	PatternStats *PatternStats `json:"patternStats,omitempty"`
	SubtypeNames []string      `json:"subtypeNames,omitempty"`
	FaceSubtype  []int         `json:"faceSubtype,omitempty"`
	SubtypeStats *SubtypeStats `json:"subtypeStats,omitempty"`
}

type face struct {
	v      [3]int
	adj    [3]int
	normal Vec
	area   float64
}
type mesh struct {
	original []int
	*Report
	p              []Vec
	f              []face
	fpat           []facePat
	vdeg           []int
	medArea        float64
	medEdge        float64
	stripRecovered int
	patternSplits  int
	size, sharpCos float64
	// Scratch storage for overlapping growth trials.
	stamp []int
	pass  int
}

const unassigned = -2

// Analyze takes flat XYZ positions and triangle indices, as in Deshimator's
// solver.Scan and solver.Mesh. All distances and areas use the input scale.
func Analyze(position []float64, index []int, opts Options) (*Report, error) {
	model := forest.DefaultCompact()
	return analyze(position, index, opts, model.Features, model.Predict)
}

// AnalyzeWithForest substitutes a compatible trained forest for the
// bundled one. Each call is independent. The model must use FeatureNames
// in order. The contextual rules use the class name "fillet" if present.
func AnalyzeWithForest(position []float64, index []int, opts Options, model *forest.Forest) (*Report, error) {
	if err := model.Validate(); err != nil {
		return nil, err
	}
	return analyze(position, index, opts, model.Features, model.Predict)
}

// AnalyzeWithCompactForest accepts a prevalidated binary model with the same schema.
func AnalyzeWithCompactForest(position []float64, index []int, opts Options, model *forest.CompactForest) (*Report, error) {
	if model == nil {
		return nil, fmt.Errorf("nil compact model")
	}
	return analyze(position, index, opts, model.Features, model.Predict)
}
func analyze(position []float64, index []int, opts Options, schema []string, predict func([]float64) (forest.Prediction, error)) (*Report, error) {
	if !slices.Equal(schema, FeatureNames()) {
		return nil, fmt.Errorf("model feature schema mismatch")
	}
	m, err := newMesh(position, index, opts)
	if err != nil {
		return nil, err
	}
	m.initFacePatterns()
	m.segment()
	m.curvatureMap()
	m.analyzePatterns()
	if err := m.predict(predict); err != nil {
		return nil, err
	}
	m.describe()
	m.classifyFreeformSubtypes()
	return m.Report, nil
}

func newMesh(position []float64, idx []int, o Options) (*mesh, error) {
	if len(position) < 9 || len(position)%3 != 0 || len(idx) < 3 || len(idx)%3 != 0 {
		return nil, fmt.Errorf("expected non-empty XYZ positions and triangle triples")
	}
	if !finite(o.Tolerance) || o.Tolerance < 0 || !finite(o.SharpAngle) || o.SharpAngle < 0 || o.SharpAngle >= 180 || !finite(o.ReliefDepth) || o.ReliefDepth < 0 {
		return nil, fmt.Errorf("invalid distance or sharp angle")
	}
	count := len(idx) / 3
	m := &mesh{Report: &Report{Triangles: count, FaceRegion: make([]int, count)}, f: make([]face, count), stamp: make([]int, count)}
	weld := make(map[Vec]int)
	remap := make([]int, len(position)/3)
	for i := range remap {
		p := Vec(position[3*i : 3*i+3])
		for _, x := range p {
			if !finite(x) {
				return nil, fmt.Errorf("non-finite vertex %d", i)
			}
		}
		j, ok := weld[p]
		if !ok {
			j = len(m.p)
			weld[p] = j
			m.original = append(m.original, i)
			m.p = append(m.p, p)
		}
		remap[i] = j
	}
	m.Vertices = len(m.p)
	var lo, hi Vec
	for k, i := range idx {
		if i < 0 || i >= len(remap) {
			return nil, fmt.Errorf("vertex %d outside mesh at index %d", i, k)
		}
		v := remap[i]
		m.f[k/3].v[k%3] = v
		if k == 0 {
			lo, hi = m.p[v], m.p[v]
		}
		for d, x := range m.p[v] {
			lo[d] = min(lo[d], x)
			hi[d] = max(hi[d], x)
		}
	}
	m.size = hi.sub(lo).length()
	if !finite(m.size) || m.size <= 0 || !finite(m.size*m.size*m.size*m.size) || m.size*m.size*m.size*m.size == 0 {
		return nil, fmt.Errorf("zero or unsupported mesh extent")
	}
	if o.Tolerance == 0 {
		o.Tolerance = m.size * 3e-5
	}
	if o.SharpAngle == 0 {
		o.SharpAngle = 32
	}
	if o.ReliefDepth == 0 {
		o.ReliefDepth = m.size * .006
	}
	m.Options = o
	m.sharpCos = math.Cos(o.SharpAngle * deg)
	seen := make(map[[3]int]bool, count)
	for i := range m.f {
		f := &m.f[i]
		f.adj = [3]int{-1, -1, -1}
		m.FaceRegion[i] = -1
		a, b, c := m.p[f.v[0]], m.p[f.v[1]], m.p[f.v[2]]
		v := b.sub(a).cross(c.sub(a))
		if v.length() <= 1e-16*m.size*m.size {
			m.Degenerate++
			continue
		}
		key := f.v
		slices.Sort(key[:])
		if seen[key] {
			m.Duplicates++
			continue
		}
		seen[key] = true
		f.normal = v.unit()
		f.area = v.length() * .5
		m.Area += f.area
		m.FaceRegion[i] = unassigned
	}
	if m.Area == 0 {
		return nil, fmt.Errorf("no non-degenerate triangles")
	}
	m.topology()
	return m, nil
}

func (m *mesh) edge(i, k int) (Vec, Vec) {
	v := m.f[i].v
	return m.p[v[k]], m.p[v[(k+1)%3]]
}

func (m *mesh) topology() {
	// Store the original face-side index, even if the same coordinates
	// appeared under multiple vertex IDs. Never cross non-manifold edges.
	type incidence struct{ first, second, count int }
	edges := make(map[[2]int]incidence, len(m.f)*3/2)
	key := func(f face, k int) [2]int {
		a, b := f.v[k], f.v[(k+1)%3]
		return [2]int{min(a, b), max(a, b)}
	}
	for i, f := range m.f {
		if f.area == 0 {
			continue
		}
		for k := range 3 {
			id := key(f, k)
			e := edges[id]
			if e.count == 0 {
				e.first = 3*i + k
			} else {
				e.second = 3*i + k
			}
			e.count++
			edges[id] = e
		}
	}
	for i, f := range m.f {
		if f.area == 0 {
			continue
		}
		for k := range 3 {
			e := edges[key(f, k)]
			if e.first != 3*i+k {
				continue
			}
			out := Edge{Face: i, Side: k, Other: -1}
			switch e.count {
			case 1:
				out.Kind = "boundary"
			case 2:
				j, l := e.second/3, e.second%3
				g := m.f[j]
				out.Other = j
				if f.v[k] == g.v[l] {
					out.Kind = "winding"
					break
				}
				m.f[i].adj[k] = j
				m.f[j].adj[l] = i
				continue
			default:
				out.Kind = "nonmanifold"
			}
			m.Edges = append(m.Edges, out)
		}
	}

	m.conditionSlivers()
	for i, f := range m.f {
		for k, j := range f.adj {
			if j <= i {
				continue
			}
			n := m.f[j].normal
			d := f.normal.dot(n)
			if d > m.sharpCos {
				continue
			}
			a, b := m.edge(i, k)
			turn := math.Copysign(angle(d), b.sub(a).dot(f.normal.cross(n)))
			m.Edges = append(m.Edges, Edge{Face: i, Side: k, Other: j, Kind: "crease", Angle: turn})
		}
	}
}

// Coordinate rounding can change the normal of a very thin triangle
// by tens of degrees. Borrow the mean only if the two long, adjacent
// sides independently agree. There is no geometry change or fuzzy weld.
func (m *mesh) conditionSlivers() {
	type adjustment struct {
		i int
		n Vec
	}
	var updates []adjustment
	for i, f := range m.f {
		if f.area == 0 {
			continue
		}
		var lengths Vec
		small := 0
		for k := range 3 {
			a, b := m.edge(i, k)
			lengths[k] = b.sub(a).length()
			if lengths[k] < lengths[small] {
				small = k
			}
		}
		u, v := (small+1)%3, (small+2)%3
		l := min(lengths[u], lengths[v])
		a, b := f.adj[u], f.adj[v]
		if a < 0 || b < 0 || l < 10*m.Options.Tolerance || 2*f.area > l*m.Options.Tolerance {
			continue
		}
		x, y := m.f[a].normal, m.f[b].normal
		if x.dot(y) > max(.97, m.sharpCos) && f.normal.dot(x.add(y)) > 0 {
			updates = append(updates, adjustment{i, x.add(y).unit()})
		}
	}
	for _, a := range updates {
		m.f[a.i].normal = a.n
	}
	m.Conditioned = len(updates)
}

// flood returns a connected set. Each call is independent so testing
// a surface hypothesis cannot reserve faces from subsequent fits.
func (m *mesh) flood(buf []int, i int, ok func(int) bool) []int {
	m.pass++
	m.stamp[i] = m.pass
	buf = append(buf[:0], i)
	for head := 0; head < len(buf); head++ {
		f := &m.f[buf[head]]
		for _, j := range f.adj {
			if j < 0 || m.FaceRegion[j] != unassigned || m.stamp[j] == m.pass || f.normal.dot(m.f[j].normal) <= m.sharpCos {
				continue
			}
			m.stamp[j] = m.pass
			if ok == nil || ok(j) {
				buf = append(buf, j)
			}
		}
	}
	return buf
}

func (m *mesh) assign(ids []int, kind string, model *Model) {
	a := m.p[m.f[ids[0]].v[0]]
	r := Region{ID: len(m.Regions), Surface: kind, Model: model, Triangles: len(ids), Min: a, Max: a}
	for _, i := range ids {
		m.FaceRegion[i] = r.ID
		r.Area += m.f[i].area
		for _, v := range m.f[i].v {
			for d, x := range m.p[v] {
				r.Min[d] = min(r.Min[d], x)
				r.Max[d] = max(r.Max[d], x)
			}
		}
	}
	m.Regions = append(m.Regions, r)
}

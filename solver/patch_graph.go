package solver

import (
	"fmt"
	"math"
	"sort"
)

// PatchGraph uses normalized coordinates. Transform maps any point back to
// input units. Region indices refer to Regions, face indices to the input.
// No inferred curve replaces a measured boundary in this diagnostic.
type PatchGraph struct {
	Transitions            []TransitionProposal `json:",omitempty"`
	CurvatureExtrema       []VertexEvent        `json:",omitempty"`
	Transform              CoordinateTransform
	Regions                []SurfacePatch
	Seams                  []PatchSeam
	FaceRegion             []int
	UnresolvedAreaFraction float64
	AmbiguousEdges         int
}
type SurfacePatch struct {
	Faces        int
	AreaFraction float64
	Bounds       Box
	Curvature    string
	Model        string
	Hypotheses   []SurfaceFit
}

// Origin is a point on the plane, the sphere/torus center or the point
// on the axis where the fitted cone/cylinder has Radius. Axis is oriented
// for planes. For a torus Radius is the major radius.
type SurfaceFit struct {
	Kind                                            string
	Origin, Axis                                    Vec
	Radius, Slope, Minor                            float64
	RMS, MaxError, Coverage, NormalAgreement, Score float64
}
type PatchSeam struct {
	Regions                         [2]int // -1 on the other side of an open boundary
	Vertices                        []int  // one ordered chain of exactly shared source edges
	Closed                          bool
	Length, MeanNormalDot, MaxError float64
	Curve                           string
	Controls                        []Vec
	Axis                            Vec
	Radius                          float64
}
type patchEdge struct {
	a, b, f, g int
	bad        bool
}
type patchFace struct {
	normal, center Vec
	area           float64
}

func patchPoint(p []float64, i int) Vec { return Vec(p[3*i : 3*i+3]) }

// ExtractPatchGraph never walks across a vertex contact, same-directed
// incidence or ambiguous fan. It also works on open scans for diagnosis.
func ExtractPatchGraph(input Scan) (PatchGraph, error) {
	if err := sourceValidateScan(input); err != nil {
		return PatchGraph{}, err
	}
	s, tr, err := Normalize(input)
	if err != nil {
		return PatchGraph{}, err
	}
	g, err := extractPatches(s, tr)
	if err == nil {
		g.CurvatureExtrema = vertexEvents(s)
		g.Transitions = g.proposeTransitions()
	}
	return g, err
}
func extractPatches(s Scan, tr CoordinateTransform) (PatchGraph, error) {
	g := PatchGraph{Transform: tr}
	faces := make([]patchFace, len(s.Index)/3)
	var edges []patchEdge
	idx := make(map[edgeKey]int, len(s.Index)/2)
	total := 0.
	point := func(i int) Vec { return patchPoint(s.Position, i) }
	for i := range faces {
		f := [3]int(s.Index[3*i : 3*i+3])
		x, y, z := point(f[0]), point(f[1]), point(f[2])
		n := cross(sub(y, x), sub(z, x))
		faces[i] = patchFace{unit(n), mul(add(add(x, y), z), 1./3), norm(n) / 2}
		total += faces[i].area
		for j, a := range f {
			b := f[(j+1)%3]
			k := edge(a, b)
			if id, ok := idx[k]; ok {
				q := &edges[id]
				if q.g >= 0 || q.a != b || q.b != a || q.f == i {
					q.bad = true
				}
				q.g = i
			} else {
				idx[k] = len(edges)
				edges = append(edges, patchEdge{a, b, i, -1, a == b})
			}
		}
	}
	if total <= 0 || !finite(total) {
		return g, fmt.Errorf("no finite surface area")
	}
	// Find broad planar lands first, so a tangent round does not absorb
	// both parent planes. Small tessellation facets stay in the smooth run.
	parent := make([]int, len(faces))
	areas := make([]float64, len(faces))
	count := make([]int, len(faces))
	for i, f := range faces {
		parent[i] = i
		areas[i] = f.area
		count[i] = 1
	}
	root := func(i int) int {
		for i != parent[i] {
			parent[i] = parent[parent[i]]
			i = parent[i]
		}
		return i
	}
	join := func(a, b int) {
		a, b = root(a), root(b)
		if a == b {
			return
		}
		if a > b {
			a, b = b, a
		}
		parent[b] = a
		areas[a] += areas[b]
		count[a] += count[b]
	}
	for _, e := range edges {
		if e.bad {
			g.AmbiguousEdges++
			continue
		}
		if e.g >= 0 && dot(faces[e.f].normal, faces[e.g].normal) > 1-1e-10 {
			join(e.f, e.g)
		}
	}
	land := make([]bool, len(faces))
	for i := range faces {
		r := root(i)
		land[i] = count[r] >= 4 && areas[r] > .002*total
	}
	for _, e := range edges {
		if e.bad || e.g < 0 || land[e.f] || land[e.g] {
			continue
		}
		if dot(faces[e.f].normal, faces[e.g].normal) > math.Cos(math.Pi/6) {
			join(e.f, e.g)
		}
	}
	labels := map[int]int{}
	var groups [][]int
	for i := range faces {
		r := root(i)
		id, ok := labels[r]
		if !ok {
			id = len(groups)
			labels[r] = id
			groups = append(groups, nil)
		}
		groups[id] = append(groups[id], i)
		g.FaceRegion = append(g.FaceRegion, id)
	}
	// Signed dihedral integral per region. Mixed is a proposal, not a
	// differential proof of negative Gaussian curvature.
	turns := make([][2]float64, len(groups))
	var pairs [][2]int
	chain := map[[2]int][]patchEdge{}
	for _, e := range edges {
		if e.bad {
			continue
		}
		a, b := g.FaceRegion[e.f], -1
		if e.g >= 0 {
			b = g.FaceRegion[e.g]
			if a == b {
				d := sub(point(e.b), point(e.a))
				v := dot(d, cross(faces[e.f].normal, faces[e.g].normal))
				turns[a][0] += max(v, 0)
				turns[a][1] += max(-v, 0)
				continue
			}
			if a > b {
				a, b = b, a
				e.a, e.b = e.b, e.a
				e.f, e.g = e.g, e.f
			}
		}
		key := [2]int{a, b}
		if chain[key] == nil {
			pairs = append(pairs, key)
		}
		chain[key] = append(chain[key], e)
	}
	seen := make([]int, len(s.Position)/3)
	for id, ids := range groups {
		var points []Vec
		for _, i := range ids {
			for _, j := range s.Index[3*i : 3*i+3] {
				if seen[j] != id+1 {
					seen[j] = id + 1
					points = append(points, point(j))
				}
			}
		}
		r := fitSurfacePatch(faces, ids, points, total, turns[id])
		g.Regions = append(g.Regions, r)
		if r.Model == "unresolved" {
			g.UnresolvedAreaFraction += r.AreaFraction
		}
	}
	for _, key := range pairs {
		es := chain[key]
		out := map[int]int{}
		in := map[int]int{}
		for i, e := range es {
			if out[e.a] == 0 {
				out[e.a] = i + 1
			} else {
				out[e.a] = -1
			}
			in[e.b]++
		}
		used := make([]bool, len(es))
		follow := func(i int) {
			if used[i] {
				return
			}
			q := PatchSeam{Regions: key, Vertices: []int{es[i].a}}
			var p []Vec
			for i >= 0 && !used[i] {
				e := es[i]
				used[i] = true
				p = append(p, point(e.a))
				l := norm(sub(point(e.b), point(e.a)))
				q.Length += l
				if e.g >= 0 {
					q.MeanNormalDot += l * dot(faces[e.f].normal, faces[e.g].normal)
				}
				if q.Vertices[0] == e.b {
					q.Closed = true
					break
				}
				q.Vertices = append(q.Vertices, e.b)
				if in[e.b] != 1 || out[e.b] <= 0 || used[out[e.b]-1] {
					p = append(p, point(e.b))
					break
				}
				i = out[e.b] - 1
			}
			if q.Length > 0 {
				q.MeanNormalDot /= q.Length
			}
			q.Curve = "unresolved"
			// Never silently shorten a circuit. Expensive fits on pathological
			// chains abstain, preserving all measured edge IDs in the graph.
			if len(p) <= 2048 && len(p) >= 2 && q.Length > 0 {
				fitPatchSeam(&q, p)
			}
			g.Seams = append(g.Seams, q)
		}
		for i, e := range es {
			if in[e.a] != 1 || out[e.a] <= 0 {
				follow(i)
			}
		}
		for i := range es {
			follow(i)
		}
	}
	return g, nil
}

func fitPatchSeam(q *PatchSeam, p []Vec) {
	tol := min(.1, .003*q.Length)
	if !q.Closed {
		a, b := p[0], p[len(p)-1]
		worst := 0.
		for _, v := range p {
			worst = max(worst, math.Sqrt(segDistance(v, a, b)))
		}
		if worst <= tol {
			q.Curve = "line"
			q.Controls = []Vec{a, b}
			q.MaxError = worst
			return
		}
	}
	if len(p) < 4 {
		return
	}
	c := fitCircleNormalized(p, q.Closed)
	if !c.ok || c.radius <= 0 || !finite(c.radius) {
		return
	}
	worst := 0.
	for i, a := range p {
		if i == len(p)-1 && !q.Closed {
			break
		}
		b := p[(i+1)%len(p)]
		for _, x := range [3]Vec{a, b, mul(add(a, b), .5)} {
			v := sub(x, c.center)
			h := dot(v, c.axis)
			worst = max(worst, math.Hypot(h, norm(sub(v, mul(c.axis, h)))-c.radius))
		}
	}
	if worst > tol {
		return
	}
	q.MaxError = worst
	q.Axis = c.axis
	q.Radius = c.radius
	q.Controls = []Vec{c.center}
	q.Curve = "circle"
	if !q.Closed {
		q.Curve = "arc"
		q.Controls = append(q.Controls, p[0], p[len(p)/2], p[len(p)-1])
	}
}

// Evaluate a proposed surface and its local normal, in normalized units.
func (f SurfaceFit) residual(x Vec) (float64, Vec) {
	d := sub(x, f.Origin)
	h := dot(f.Axis, d)
	switch f.Kind {
	case "plane":
		return h, f.Axis
	case "sphere":
		return norm(d) - f.Radius, unit(d)
	}
	v := sub(d, mul(f.Axis, h))
	if f.Kind == "torus" {
		z := sub(d, mul(unit(v), f.Radius))
		return norm(z) - f.Minor, unit(z)
	}
	return (norm(v) - f.Radius - f.Slope*h) / math.Hypot(1, f.Slope), unit(sub(unit(v), mul(f.Axis, f.Slope)))
}
func fitSurfacePatch(faces []patchFace, ids []int, p []Vec, total float64, turn [2]float64) SurfacePatch {
	r := SurfacePatch{Faces: len(ids), Model: "unresolved", Curvature: "flat", Bounds: Box{p[0], p[0]}}
	if min(turn[0], turn[1]) > .12*(turn[0]+turn[1]) {
		r.Curvature = "mixed"
	} else if max(turn[0], turn[1]) > 1e-5 {
		r.Curvature = "convex"
		if turn[1] > turn[0] {
			r.Curvature = "concave"
		}
	}
	var center, normal Vec
	area := 0.
	for _, i := range ids {
		f := faces[i]
		area += f.area
		center = add(center, mul(f.center, f.area))
		normal = add(normal, mul(f.normal, f.area))
	}
	if area == 0 {
		return r
	}
	center = mul(center, 1/area)
	normal = mul(normal, 1/area)
	r.AreaFraction = area / total
	var cov [3][3]float64
	for _, i := range ids {
		f := faces[i]
		d := sub(f.normal, normal)
		for j := range 3 {
			for k := range 3 {
				cov[j][k] += f.area / area * d[j] * d[k]
			}
		}
	}
	for _, v := range p {
		for k := range 3 {
			r.Bounds.Lo[k] = min(r.Bounds.Lo[k], v[k])
			r.Bounds.Hi[k] = max(r.Bounds.Hi[k], v[k])
		}
	}
	span := norm(sub(r.Bounds.Hi, r.Bounds.Lo))
	tol := max(.0001, min(.12, .003*span))
	propose := func(f SurfaceFit, params float64) {
		if f.Kind != "plane" && (!(f.Radius > tol) || f.Radius > 10*span || !finite(f.Radius)) {
			return
		}
		if f.Kind == "torus" && (!(f.Minor > tol) || f.Minor >= f.Radius) {
			return
		}
		if f.Kind != "sphere" && math.Abs(norm(f.Axis)-1) > .0001 {
			return
		}
		for _, v := range p {
			e, _ := f.residual(v)
			f.MaxError = max(f.MaxError, math.Abs(e))
			if f.Kind == "cone" && f.Radius+f.Slope*dot(sub(v, f.Origin), f.Axis) <= 0 {
				return
			}
		}
		for _, i := range ids {
			a := faces[i]
			e, n := f.residual(a.center)
			w := a.area / area
			d := dot(n, a.normal)
			f.NormalAgreement += w * d
			f.RMS += w * e * e
			f.MaxError = max(f.MaxError, math.Abs(e))
			if math.Abs(e) <= tol && math.Abs(d) >= .97 {
				f.Coverage += w
			}
		}
		f.RMS = math.Sqrt(f.RMS)
		f.Score = (f.RMS+.1*f.MaxError)/tol + 2*(1-f.Coverage) + 2*(1-math.Abs(f.NormalAgreement)) + .025*params
		if finite(f.Score) {
			r.Hypotheses = append(r.Hypotheses, f)
		}
	}
	propose(SurfaceFit{Kind: "plane", Axis: unit(normal), Origin: center}, 3)
	if len(p) >= 8 && len(ids) >= 6 && norm(normal) < .9999999 {
		_, axes := eigSym3Vec(cov)
		axis := Vec{axes[0][2], axes[1][2], axes[2][2]}
		u, v := tangentBasis(axis)
		// Centered least squares, local radial coordinates only. A cone's
		// radius intercept and slope come from the fitted axis, not a CAD prior.
		ls := func(n int, row func(Vec) []float64) ([]float64, bool) {
			a := make([][]float64, n)
			b := make([]float64, n)
			for i := range a {
				a[i] = make([]float64, n)
			}
			for _, pt := range p {
				x := row(sub(pt, center))
				for j := range n {
					for k := range n {
						a[j][k] += x[j] * x[k]
					}
					b[j] += x[j] * x[n]
				}
			}
			return solveLinear(a, b)
		}
		if x, ok := ls(4, func(d Vec) []float64 { return []float64{2 * d[0], 2 * d[1], 2 * d[2], 1, dot(d, d)} }); ok {
			o := Vec(x[:3])
			propose(SurfaceFit{Kind: "sphere", Origin: add(center, o), Radius: math.Sqrt(x[3] + dot(o, o))}, 4)
		}
		if x, ok := ls(3, func(d Vec) []float64 { a, b := dot(u, d), dot(v, d); return []float64{2 * a, 2 * b, 1, a*a + b*b} }); ok {
			o := add(mul(u, x[0]), mul(v, x[1]))
			hmean, rmean, hh, hr := 0., 0., 0., 0.
			for _, pt := range p {
				d := sub(sub(pt, center), o)
				h := dot(d, axis)
				a := norm(sub(d, mul(axis, h)))
				hmean += h
				rmean += a
				hh += h * h
				hr += h * a
			}
			n := float64(len(p))
			hmean /= n
			rmean /= n
			f := SurfaceFit{Kind: "cylinder", Origin: add(center, o), Axis: axis, Radius: rmean}
			propose(f, 5)
			if den := hh - n*hmean*hmean; den > 1e-9 {
				f.Kind = "cone"
				f.Slope = (hr - n*hmean*rmean) / den
				f.Radius -= hmean * f.Slope
				propose(f, 6)
			}
		}
		for col := range 3 {
			a := Vec{axes[0][col], axes[1][col], axes[2][col]}
			if x, ok := ls(3, func(d Vec) []float64 {
				h := dot(a, d)
				l := norm(sub(d, mul(a, h)))
				return []float64{2 * l, 2 * h, 1, dot(d, d)}
			}); ok {
				propose(SurfaceFit{Kind: "torus", Origin: add(center, mul(a, x[1])), Axis: a, Radius: x[0], Minor: math.Sqrt(x[2] + x[0]*x[0] + x[1]*x[1])}, 7)
			}
		}
	}
	sort.SliceStable(r.Hypotheses, func(i, j int) bool { return r.Hypotheses[i].Score < r.Hypotheses[j].Score })
	if len(r.Hypotheses) > 0 {
		f := r.Hypotheses[0]
		if f.Coverage >= .98 && f.MaxError <= 2*tol && math.Abs(f.NormalAgreement) > .98 {
			r.Model = f.Kind
		}
	}
	return r
}

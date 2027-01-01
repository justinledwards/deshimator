// Package solve turns measured connected components into one typed assembly.
// It never reads previous design parameters or runs the exploratory pipeline.
package solve

import (
	"deshimator/research/cad/connectivity"
	ir "deshimator/research/cadir"
	backend "deshimator/research/cadir/brepjs/v203318"
	"deshimator/research/holdouts/source-detail-bench/qa/audit"
	"deshimator/solver"
	"fmt"
	"math"
	mf "meshfeatures"
	"slices"
	"sort"
)

type V = ir.Vec3
type ID = ir.ID
type mesh = audit.Mesh

func add(p, q V) V         { return V{p[0] + q[0], p[1] + q[1], p[2] + q[2]} }
func sub(p, q V) V         { return V{p[0] - q[0], p[1] - q[1], p[2] - q[2]} }
func mul(p V, k float64) V { return V{p[0] * k, p[1] * k, p[2] * k} }
func dot(p, q V) float64   { return p[0]*q[0] + p[1]*q[1] + p[2]*q[2] }
func cross(p, q V) V       { return V{p[1]*q[2] - p[2]*q[1], p[2]*q[0] - p[0]*q[2], p[0]*q[1] - p[1]*q[0]} }
func norm(p V) float64     { return math.Sqrt(dot(p, p)) }
func unit(p V) V {
	if n := norm(p); n > 0 {
		return mul(p, 1/n)
	}
	return V{}
}
func basis(d V) (V, V) {
	i := 0
	for j := 1; j < 3; j++ {
		if math.Abs(d[j]) < math.Abs(d[i]) {
			i = j
		}
	}
	var a V
	a[i] = 1
	u := unit(cross(d, a))
	return u, cross(d, u)
}
func mean(v []V) V {
	a := V{}
	for _, p := range v {
		a = add(a, p)
	}
	return mul(a, 1/float64(len(v)))
}
func quantile(v []float64, q float64) float64 {
	if len(v) == 0 {
		return 0
	}
	w := slices.Clone(v)
	sort.Float64s(w)
	p := q * float64(len(w)-1)
	i := int(p)
	return w[i] + (p-float64(i))*(w[min(i+1, len(w)-1)]-w[i])
}
func median(v []float64) float64 { return quantile(v, .5) }
func point(m *mesh, i int) V     { return V(m.Pos[3*i : 3*i+3]) }
func subset(m *mesh, faces []int) *mesh {
	remap := map[int]int{}
	p := make([]float64, 0)
	q := make([]int, 0, len(faces)*3)
	for _, j := range faces {
		for _, i := range m.Idx[3*j : 3*j+3] {
			k, ok := remap[i]
			if !ok {
				k = len(remap)
				remap[i] = k
				p = append(p, m.Pos[3*i:3*i+3]...)
			}
			q = append(q, k)
		}
	}
	return audit.Indexed(p, q)
}
func components(m *mesh) []*mesh {
	groups := connectivity.Analyze(m.Idx).Groups
	if len(groups) == 1 {
		return []*mesh{m}
	}
	out := make([]*mesh, len(groups))
	for i, q := range groups {
		out[i] = subset(m, q)
	}
	sort.SliceStable(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if a.Triangles != b.Triangles {
			return a.Triangles > b.Triangles
		}
		if a.Lo != b.Lo {
			return slices.Compare(a.Lo[:], b.Lo[:]) < 0
		}
		return slices.Compare(a.Hi[:], b.Hi[:]) < 0
	})
	return out
}
func blank() ir.Graph {
	return ir.Graph{Schema: ir.RecoverySchema, Name: "Measured assembly", Units: "mm", Target: backend.Adapter{Recovery: true}.Target(), Assembly: &ir.Assembly{}}
}

type part struct {
	m           *mesh
	id          ID
	area, scale float64
	report      *mf.Report
	probe       solver.PrimitiveProbe
	polar       *PatternEvidence
	shell       *ShellEvidence
	ops         map[string]int
	// coarseStations is the measured-station budget for the coarse
	// whole-body fallback. Zero uses the default fidelity baseline.
	coarseStations int
	// localPatches is the maximum number of measured local chart slabs applied
	// to the coarse fallback. Zero keeps the plain audited coarse candidate.
	localPatches int
	// subtypePatches is the maximum number of frozen whole-region subtype
	// charts trimmed to their parent boundary and composed onto the coarse hull.
	subtypePatches int
	parentRail     bool
	measuredRail   bool
	segmentedRail  bool
	railStrength   float64
}
type builder struct {
	*part
	g ir.Graph
}

func newBuilder(p *part, family string) *builder {
	b := &builder{part: p, g: blank()}
	b.g.Layers = []ir.Layer{{ID: p.id, Name: family}}
	b.g.Assembly.Parts = []ir.Part{{ID: p.id, Family: family, SourceArea: p.area}}
	return b
}
func (b *builder) push(key string, n ir.Node) ID {
	n.ID = b.id + "-" + ID(key)
	n.Layer = b.id
	n.Name = key
	n.Order = len(b.g.Nodes)
	b.g.Nodes = append(b.g.Nodes, n)
	return n.ID
}
func (b *builder) finish(id ID, chord, angle float64) ir.Graph {
	g := b.g
	g.Outputs = []ID{id}
	p := &g.Assembly.Parts[0]
	p.Output = id
	p.Chord = chord
	p.Angle = angle
	return g
}
func (b *builder) param(key string, value float64) ir.Scalar {
	id := b.id + "-" + ID(key)
	b.g.Parameters = append(b.g.Parameters, ir.Parameter{ID: id, Name: key, Value: value})
	return ir.Param(id)
}

type path struct {
	s    ir.Sketch
	last ID
}

func (p *path) handle(q V) ID {
	id := ID(fmt.Sprintf("h-%d", len(p.s.Handles)))
	p.s.Handles = append(p.s.Handles, ir.Handle{ID: id, Position: q})
	return id
}
func (p *path) start(q V) { p.s.Outer.ID = "outer"; p.last = p.handle(q) }
func (p *path) segment(kind ir.CurveKind, tol float64, points ...V) {
	ids := []ID{p.last}
	for i, q := range points {
		if i == len(points)-1 && p.s.Handles[0].Position == q {
			p.last = p.s.Handles[0].ID
		} else {
			p.last = p.handle(q)
		}
		ids = append(ids, p.last)
	}
	p.s.Outer.Curves = append(p.s.Outer.Curves, ir.Curve{ID: ID(fmt.Sprintf("c-%d", len(p.s.Outer.Curves))), Kind: kind, Handles: ids, Tolerance: tol})
}
func (p *path) line(x V) { p.segment(ir.LineCurve, 0, x) }
func (b *builder) sketch(name string, p *path) ID {
	return b.push(name, ir.Node{Kind: ir.SketchOp, Sketch: &p.s})
}
func (b *builder) polygon(name string, q []V) ID {
	var p path
	p.start(q[0])
	for _, x := range q[1:] {
		p.line(x)
	}
	p.line(q[0])
	return b.sketch(name, &p)
}
func (b *builder) periodic(name string, q []V, tol float64) ID {
	var p path
	p.s.Outer.ID = "outer"
	var ids []ID
	for _, x := range q {
		ids = append(ids, p.handle(x))
	}
	p.s.Outer.Curves = []ir.Curve{{ID: "outline", Kind: ir.SplineCurve, Handles: ids, Tolerance: tol, Periodic: true}}
	return b.sketch(name, &p)
}
func (b *builder) extrude(key string, p ID, d V) ID {
	return b.push(key, ir.Node{Kind: ir.ExtrudeOp, Extrude: &ir.Extrude{Profile: p, Direction: unit(d), Distance: ir.Lit(norm(d))}})
}
func (b *builder) cylinder(key string, c, d V, r float64) ID {
	var p path
	p.start(c)
	x := b.param(key+"-radius", r)
	n := unit(d)
	p.s.Outer.Curves = []ir.Curve{{ID: "profile", Kind: ir.CircleCurve, Handles: []ID{p.last}, Radius: &x, Normal: &n}}
	return b.extrude(key, b.sketch(key+"-profile", &p), d)
}
func (b *builder) boolean(key string, k ir.Kind, base ID, tools ...ID) ID {
	return b.push(key, ir.Node{Kind: k, Boolean: &ir.Boolean{Base: base, Tools: tools}})
}
func (b *builder) revolve(key string, p ID, origin, axis V) ID {
	return b.push(key, ir.Node{Kind: ir.RevolveOp, Revolve: &ir.Revolve{Profile: p, Origin: origin, Axis: axis, Angle: ir.Lit(2 * math.Pi)}})
}
func (b *builder) loft(key string, profiles []ID, ruled bool, tol float64) ID {
	return b.push(key, ir.Node{Kind: ir.LoftOp, Loft: &ir.Loft{Profiles: profiles, Ruled: ruled, Tolerance: tol}})
}

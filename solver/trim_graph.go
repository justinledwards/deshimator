package solver

import (
	"fmt"
	"math"
	"sort"
)

// TrimGraph is the analytic GF1 subset. Junction IDs encode incidence, not
// positions. The decoder intersects their supporting planes and creates one
// shared vertex per junction. Round bands and both their cap trims share
// the same generated rings. There are no stored vertices or triangles.
type TrimGraph struct {
	Planes []TrimPlane
	Lines  []TrimLine
	Bands  []TrimBand
}
type TrimPlane struct {
	Normal Vec
	Offset float64
}
type TrimLine struct{ Planes, Ends [2]int }
type TrimBand struct {
	Planes        [2]int
	Origin, Axis  Vec
	Radius, Slope float64
	Segments      int
	Inward        bool
}

func (g PatchGraph) analyticTrim() (*TrimGraph, error) {
	if len(g.Regions) == len(g.FaceRegion) {
		return nil, fmt.Errorf("no multi-face surface support")
	}
	if len(g.Regions) > 96 || len(g.Seams) > 256 {
		return nil, fmt.Errorf("outside bounded trim graph")
	}
	a := &TrimGraph{}
	plane := map[int]int{}
	var bands []int
	for i, p := range g.Regions {
		switch p.Model {
		case "plane":
			f := p.Hypotheses[0]
			if f.MaxError > .0001 {
				return nil, fmt.Errorf("plane fit outside intersection tolerance")
			}
			plane[i] = len(a.Planes)
			a.Planes = append(a.Planes, TrimPlane{f.Axis, dot(f.Origin, f.Axis)})
		case "cylinder", "cone":
			bands = append(bands, i)
		default:
			return nil, fmt.Errorf("unsupported patch %d (%s)", i, p.Model)
		}
	}
	if len(a.Planes) < 2 || len(bands) > 16 {
		return nil, fmt.Errorf("unsupported plane or band count")
	}
	corners := map[int]int{}
	corner := func(v int) int {
		if j, ok := corners[v]; ok {
			return j
		}
		j := len(corners)
		corners[v] = j
		return j
	}
	for _, s := range g.Seams {
		i, ok := plane[s.Regions[0]]
		j, other := plane[s.Regions[1]]
		if !ok || !other {
			continue
		}
		if s.Curve != "line" || s.Closed || s.MaxError > .0001 {
			return nil, fmt.Errorf("unresolved linear seam")
		}
		a.Lines = append(a.Lines, TrimLine{[2]int{i, j}, [2]int{corner(s.Vertices[0]), corner(s.Vertices[len(s.Vertices)-1])}})
	}
	for _, i := range bands {
		f := g.Regions[i].Hypotheses[0]
		q := TrimBand{Origin: f.Origin, Axis: f.Axis, Radius: f.Radius, Slope: f.Slope, Inward: f.NormalAgreement < 0}
		count := 0
		for _, s := range g.Seams {
			x, y := s.Regions[0], s.Regions[1]
			if y == i {
				x, y = y, x
			}
			if x != i {
				continue
			}
			j, ok := plane[y]
			if !ok || s.Curve != "circle" || count >= 2 {
				return nil, fmt.Errorf("band needs two complete circular trims on planes")
			}
			d := sub(s.Controls[0], q.Origin)
			z := dot(d, q.Axis)
			if norm(sub(d, mul(q.Axis, z))) > .01 || math.Abs(s.Radius-q.Radius-z*q.Slope) > .01 {
				return nil, fmt.Errorf("circle disagrees with band fit")
			}
			q.Planes[count] = j
			q.Segments = max(q.Segments, len(s.Vertices))
			count++
		}
		if count != 2 {
			return nil, fmt.Errorf("incomplete band")
		}
		a.Bands = append(a.Bands, q)
	}
	return a, nil
}

// Rebuild solely from the surface equations and incidence. Reject missing
// edges, singular intersections and overlapping or unsupported trims.
func (g TrimGraph) solve() (Mesh, error) {
	if len(g.Planes) < 2 || len(g.Planes) > 96 || len(g.Lines) > 256 || len(g.Bands) > 16 {
		return Mesh{}, fmt.Errorf("trim count outside budget")
	}
	planeOK := func(i int) bool { return i >= 0 && i < len(g.Planes) }
	for _, p := range g.Planes {
		if !finite(norm(p.Normal)) || math.Abs(norm(p.Normal)-1) > 1e-6 || !finite(p.Offset) || math.Abs(p.Offset) > 90 {
			return Mesh{}, fmt.Errorf("invalid trim plane")
		}
	}
	count := 0
	for _, e := range g.Lines {
		if !planeOK(e.Planes[0]) || !planeOK(e.Planes[1]) || e.Planes[0] == e.Planes[1] || e.Ends[0] == e.Ends[1] || min(e.Ends[0], e.Ends[1]) < 0 || max(e.Ends[0], e.Ends[1]) >= 256 {
			return Mesh{}, fmt.Errorf("invalid intersection incidence")
		}
		count = max(count, 1+max(e.Ends[0], e.Ends[1]))
	}
	incident := make([][]int, count)
	next := make([]map[int]int, len(g.Planes))
	for i := range next {
		next[i] = map[int]int{}
	}
	for _, e := range g.Lines {
		for k, f := range e.Planes {
			v, u := e.Ends[k], e.Ends[1-k]
			if _, ok := next[f][v]; ok {
				return Mesh{}, fmt.Errorf("branching plane boundary")
			}
			next[f][v] = u
			incident[v] = append(incident[v], f)
		}
	}
	var points []Vec
	var triangles [][3]int
	for _, ids := range incident {
		var rows [3]Vec
		var rhs Vec
		for _, id := range ids {
			p := g.Planes[id]
			rhs = add(rhs, mul(p.Normal, p.Offset))
			for k := range 3 {
				rows[k] = add(rows[k], mul(p.Normal, p.Normal[k]))
			}
		}
		if len(ids) < 3 || dot(rows[0], cross(rows[1], rows[2])) < 1e-8 {
			return Mesh{}, fmt.Errorf("underdetermined intersection")
		}
		v := solveSymmetric3(rows[0], rows[1], rows[2], rhs)
		if !finite(norm(v)) || norm(v) > 90 {
			return Mesh{}, fmt.Errorf("intersection outside normalized domain")
		}
		for _, id := range ids {
			p := g.Planes[id]
			if math.Abs(dot(v, p.Normal)-p.Offset) > .0002 {
				return Mesh{}, fmt.Errorf("inconsistent plane constraints")
			}
		}
		points = append(points, v)
	}
	loops := make([][][]int, len(g.Planes))
	for i, adj := range next {
		for j := range count {
			if _, ok := adj[j]; !ok {
				continue
			}
			var loop []int
			at := j
			for {
				b, ok := adj[at]
				if !ok {
					return Mesh{}, fmt.Errorf("broken trim cycle")
				}
				loop = append(loop, at)
				delete(adj, at)
				at = b
				if at == j {
					break
				}
			}
			if len(loop) < 3 {
				return Mesh{}, fmt.Errorf("short trim cycle")
			}
			loops[i] = append(loops[i], loop)
		}
	}
	for _, q := range g.Bands {
		if q.Segments < 6 || q.Segments > 512 || !finite(norm(q.Axis)) || math.Abs(norm(q.Axis)-1) > 1e-6 || !finite(norm(q.Origin)) || norm(q.Origin) > 300 || !finite(q.Radius) || q.Radius <= 0 || q.Radius > 300 || !finite(q.Slope) || math.Abs(q.Slope) > 10 {
			return Mesh{}, fmt.Errorf("invalid round band")
		}
		u, v := tangentBasis(q.Axis)
		var rings [2][]int
		var h [2]float64
		for k, id := range q.Planes {
			if !planeOK(id) {
				return Mesh{}, fmt.Errorf("invalid trim reference")
			}
			p := g.Planes[id]
			den := dot(p.Normal, q.Axis)
			if math.Abs(den) < 1-1e-10 {
				return Mesh{}, fmt.Errorf("oblique round trim")
			}
			h[k] = (p.Offset - dot(p.Normal, q.Origin)) / den
			r := q.Radius + q.Slope*h[k]
			if r <= 0 || r > 90 {
				return Mesh{}, fmt.Errorf("invalid trim radius")
			}
			center := add(q.Origin, mul(q.Axis, h[k]))
			for _, t := range ringAngles(u, v, q.Segments) {
				x := add(center, add(mul(u, r*math.Cos(t)), mul(v, r*math.Sin(t))))
				if !finite(norm(x)) || norm(x) > 90 || math.Abs(dot(x, p.Normal)-p.Offset) > .0002 {
					return Mesh{}, fmt.Errorf("inconsistent circular trim")
				}
				rings[k] = append(rings[k], len(points))
				points = append(points, x)
			}
			loops[id] = append(loops[id], rings[k])
		}
		if math.Abs(h[0]-h[1]) < 1e-6 {
			return Mesh{}, fmt.Errorf("zero length band")
		}
		if (h[0] > h[1]) != q.Inward {
			rings[0], rings[1] = rings[1], rings[0]
		}
		for j := range q.Segments {
			l := (j + 1) % q.Segments
			a, b, c, d := rings[0][j], rings[0][l], rings[1][j], rings[1][l]
			triangles = append(triangles, [3]int{a, b, c}, [3]int{b, d, c})
		}
	}
	for i, rings := range loops {
		u, v := tangentBasis(g.Planes[i].Normal)
		var planar [][][2]float64
		n := 0
		for j, loop := range rings {
			n += len(loop)
			if n > 1536 {
				return Mesh{}, fmt.Errorf("planar trim budget exceeded")
			}
			var q [][2]float64
			for _, k := range loop {
				x := points[k]
				q = append(q, [2]float64{dot(x, u), dot(x, v)})
			}
			planar = append(planar, q)
			if math.Abs(polygonArea2(q)) > math.Abs(polygonArea2(planar[0])) {
				planar[j], planar[0] = planar[0], planar[j]
				rings[j], rings[0] = rings[0], rings[j]
			}
		}
		if n == 0 {
			return Mesh{}, fmt.Errorf("unused trim plane")
		}
		f, err := triangulateCap2(planar[0], planar[1:])
		if err != nil {
			return Mesh{}, err
		}
		var ids []int
		for _, loop := range rings {
			ids = append(ids, loop...)
		}
		for _, t := range f {
			triangles = append(triangles, [3]int{ids[t[0]], ids[t[1]], ids[t[2]]})
		}
	}
	m := compact(points, triangles)
	fans, winding := ManifoldFans(m.Index, m.Vertices)
	if !closedForVolume(TopologyOf(m.Position, m.Index)) || fans+winding != 0 || makeTree(m.Position, m.Index).crossings() > 0 {
		return Mesh{}, fmt.Errorf("trim graph is not an oriented closed manifold")
	}
	return m, nil
}

// Allocate chords by a sagitta bound. The full bidirectional geometry
// check still decides whether this smaller representation may be used.
func (g TrimGraph) coarser(goal float64, target, actual int) *TrimGraph {
	g.Bands = append([]TrimBand(nil), g.Bands...)
	for i, q := range g.Bands {
		radius := q.Radius
		for _, j := range q.Planes {
			p := g.Planes[j]
			h := (p.Offset - dot(p.Normal, q.Origin)) / dot(q.Axis, p.Normal)
			radius = max(radius, q.Radius+h*q.Slope)
		}
		angle := math.Acos(1 - min(.5, .76*goal/radius))
		if angle > math.Pi/float64(q.Segments) {
			g.Bands[i].Segments = min(q.Segments, max(6, int(math.Ceil(math.Pi/angle)), q.Segments*target/actual))
		}
	}
	return &g
}

// A uniform ring can undershoot both extremes of a span. Include the
// support directions of the analytic circle in every world coordinate,
// merging nearly coincident angles, then balance the largest angular gap.
func ringAngles(u, v Vec, n int) []float64 {
	const tau = 2 * math.Pi
	var angles []float64
	for k := range 3 {
		if math.Hypot(u[k], v[k]) < 1e-7 {
			continue
		}
		t := math.Atan2(v[k], u[k])
		if t < 0 {
			t += tau
		}
		for _, a := range [2]float64{t, math.Mod(t+math.Pi, tau)} {
			nearest := tau
			for _, x := range angles {
				d := math.Abs(a - x)
				nearest = min(nearest, d, tau-d)
			}
			if nearest > .3*tau/float64(n) {
				angles = append(angles, a)
			}
		}
	}
	sort.Float64s(angles)
	gaps := make([]float64, len(angles))
	pieces := make([]int, len(angles))
	for i, x := range angles {
		gaps[i] = angles[(i+1)%len(angles)] - x
		if gaps[i] <= 0 {
			gaps[i] += tau
		}
		pieces[i] = 1
	}
	for k := len(angles); k < n; k++ {
		best := 0
		for i, d := range gaps {
			if d/float64(pieces[i]) > gaps[best]/float64(pieces[best]) {
				best = i
			}
		}
		pieces[best]++
	}
	result := make([]float64, 0, n)
	for i, x := range angles {
		for j := range pieces[i] {
			result = append(result, x+gaps[i]*float64(j)/float64(pieces[i]))
		}
	}
	return result
}

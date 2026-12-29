package solver

import (
	"fmt"
	"math"
	"sort"
)

// ExtrusionRecipe is a source-free, strict straight extrusion. The profile
// stores polygon corners or a fitted circle, not tessellated source faces.
// Refuses compound profiles, bevels, draft, steps and unsupported hole types
// instead of confidently filling them.
type ExtrusionRecipe struct {
	Axis, U, V   Vec
	Lower, Upper float64
	Profiles     []ExtrusionProfile
}
type ExtrusionProfile struct {
	Polygon  [][2]float64 `json:",omitempty"`
	Circle   bool
	Center   [2]float64
	Radius   float64
	Segments int
	Parent   int // -1 outer; otherwise enclosing outer profile index
}
type ExtrusionReport struct {
	Candidates                               int
	Axis                                     Vec
	CapAreaFraction                          float64
	SourceProfileVertices, ProfileParameters int
	Result                                   BuildReport
}
type extrusionCandidate struct {
	n    Vec
	area float64
}

func extrusionAxes(s Scan) []extrusionCandidate {
	bins := map[[3]int]extrusionCandidate{}
	for _, t := range triangleList(s.Position, s.Index) {
		v := cross(sub(t.b, t.a), sub(t.c, t.a))
		a := norm(v) / 2
		if a < 1e-15 {
			continue
		}
		n := unit(v)
		k := 0
		for j := 1; j < 3; j++ {
			if math.Abs(n[j]) > math.Abs(n[k]) {
				k = j
			}
		}
		if n[k] < 0 {
			n = mul(n, -1)
		}
		key := [3]int{int(math.Round(n[0] * 1000)), int(math.Round(n[1] * 1000)), int(math.Round(n[2] * 1000))}
		q := bins[key]
		q.n = add(q.n, mul(n, a))
		q.area += a
		bins[key] = q
	}
	a := make([]extrusionCandidate, 0, len(bins))
	for _, q := range bins {
		q.n = unit(q.n)
		a = append(a, q)
	}
	sort.Slice(a, func(i, j int) bool {
		if a[i].area != a[j].area {
			return a[i].area > a[j].area
		}
		for k := 0; k < 3; k++ {
			if a[i].n[k] != a[j].n[k] {
				return a[i].n[k] < a[j].n[k]
			}
		}
		return false
	})
	return a[:min(len(a), 32)]
}
func extrusionFrame(n Vec) (u, v Vec) {
	k := 0
	for j := 1; j < 3; j++ {
		if math.Abs(n[j]) < math.Abs(n[k]) {
			k = j
		}
	}
	q := Vec{}
	q[k] = 1
	u = unit(sub(q, mul(n, dot(q, n))))
	v = cross(n, u)
	return
}
func cross2(a, b, c [2]float64) float64 { return (b[0]-a[0])*(c[1]-a[1]) - (b[1]-a[1])*(c[0]-a[0]) }
func dist2(a, b [2]float64) float64     { return math.Hypot(a[0]-b[0], a[1]-b[1]) }
func polygonArea2(p [][2]float64) float64 {
	a := 0.
	for i, q := range p {
		r := p[(i+1)%len(p)]
		a += q[0]*r[1] - q[1]*r[0]
	}
	return a * .5
}
func polygonContains2(p [][2]float64, q [2]float64) bool {
	inside := false
	for i, a := range p {
		b := p[(i+1)%len(p)]
		if (a[1] > q[1]) != (b[1] > q[1]) && q[0] < (b[0]-a[0])*(q[1]-a[1])/(b[1]-a[1])+a[0] {
			inside = !inside
		}
	}
	return inside
}
func reverse2(p [][2]float64) {
	for i, j := range p {
		if i >= len(p)/2 {
			break
		}
		k := len(p) - 1 - i
		p[i], p[k] = p[k], j
	}
}
func simplifyCollinear2(p [][2]float64, eps float64) [][2]float64 {
	out := append([][2]float64(nil), p...)
	for changed := true; changed && len(out) > 3; {
		changed = false
		n := len(out)
		var q [][2]float64
		for i, b := range out {
			a, c := out[(i+n-1)%n], out[(i+1)%n]
			d := dist2(a, c)
			if d > eps && dist2(a, b)+dist2(b, c) <= d+eps && math.Abs(cross2(a, b, c))/d <= eps {
				changed = true
				continue
			}
			q = append(q, b)
		}
		if len(q) < 3 {
			break
		}
		out = q
	}
	return out
}
func fitCircle2(p [][2]float64) (center [2]float64, radius, error float64, ok bool) {
	if len(p) < 8 {
		return
	}
	for _, a := range p {
		center[0] += a[0] / float64(len(p))
		center[1] += a[1] / float64(len(p))
	}
	var xx, xy, yy, bx, by, mean float64
	for _, a := range p {
		x, y := a[0]-center[0], a[1]-center[1]
		mean += (x*x + y*y) / float64(len(p))
	}
	for _, a := range p {
		x, y := a[0]-center[0], a[1]-center[1]
		z := (x*x + y*y - mean) / 2
		xx += x * x
		xy += x * y
		yy += y * y
		bx += x * z
		by += y * z
	}
	det := xx*yy - xy*xy
	if det <= 1e-15*xx*yy {
		return
	}
	dx, dy := (yy*bx-xy*by)/det, (xx*by-xy*bx)/det
	center[0] += dx
	center[1] += dy
	radius = math.Sqrt(mean + dx*dx + dy*dy)
	if radius <= 0 {
		return
	}
	for i, a := range p {
		b := p[(i+1)%len(p)]
		m := [2]float64{(a[0] + b[0]) / 2, (a[1] + b[1]) / 2}
		error = max(error, math.Abs(dist2(center, a)-radius), math.Abs(dist2(center, m)-radius))
	}
	ok = true
	return
}

// DiscoverStraightExtrusion tests candidate cap normals against every triangle;
// both caps must be at extrema and every side parallel to the axis. It then
// extracts an actual connected section, removes only collinear samples and
// optionally fits complete circles with vertex AND chord-midpoint residual.
func DiscoverStraightExtrusion(s Scan, tolerance float64) (ExtrusionRecipe, ExtrusionReport, error) {
	var r ExtrusionRecipe
	var report ExtrusionReport
	if len(s.Index) < 12 || tolerance <= 0 {
		return r, report, fmt.Errorf("invalid input")
	}
	if t := TopologyOf(s.Position, s.Index); t.Boundary != 0 || t.NonManifold != 0 || t.Degenerate != 0 || t.DuplicateFaces != 0 {
		return r, report, fmt.Errorf("extrusion requires clean closed source")
	}
	for _, cand := range extrusionAxes(s) {
		report.Candidates++
		n := cand.n
		u, v := extrusionFrame(n)
		m := meshFromScan(s)
		lo, hi := math.Inf(1), math.Inf(-1)
		for i, p := range m.p {
			q := Vec{dot(p, n), dot(p, u), dot(p, v)}
			m.p[i] = q
			lo = min(lo, q[0])
			hi = max(hi, q[0])
		}
		height := hi - lo
		if height <= 1e-8 {
			continue
		}
		eps := max(1e-7, height*3e-6)
		capLo, capHi, bad, total := 0., 0., 0., 0.
		for _, t := range m.f {
			a, b, c := m.p[t[0]], m.p[t[1]], m.p[t[2]]
			w := cross(sub(b, a), sub(c, a))
			area := norm(w) / 2
			if area < 1e-15 {
				continue
			}
			total += area
			q := unit(w)
			l, h := min(a[0], b[0], c[0]), max(a[0], b[0], c[0])
			if h-lo <= eps && math.Abs(q[0]) > .99999 {
				capLo += area
			} else if hi-l <= eps && math.Abs(q[0]) > .99999 {
				capHi += area
			} else if math.Abs(q[0]) > 1e-4 {
				bad += area
			}
		}
		if total == 0 || bad > total*1e-6 || capLo < total*.0001 || capHi < total*.0001 || math.Abs(capLo-capHi) > max(capLo, capHi)*.001 {
			continue
		}
		idx := make([]int, len(m.f))
		for i := range idx {
			idx[i] = i
		}
		// Use an interior section not exactly on stored vertex coordinates.
		paths := cut(m, 0, lo+height*.478173, idx)
		if len(paths) == 0 {
			continue
		}
		var polys [][][2]float64
		ok := true
		num := 0
		for _, path := range paths {
			if len(path) < 4 || norm(sub(path[0].p, path[len(path)-1].p)) > eps {
				ok = false
				break
			}
			p := make([][2]float64, len(path)-1)
			for j, x := range path[:len(path)-1] {
				p[j] = [2]float64{x.p[1], x.p[2]}
			}
			num += len(p)
			p = simplifyCollinear2(p, eps)
			if len(p) < 3 || math.Abs(polygonArea2(p)) < eps*eps {
				ok = false
				break
			}
			polys = append(polys, p)
		}
		if !ok {
			continue
		}
		// Test parent relationship geometrically; nesting beyond one hole level
		// isn't supported in this minimal constructor.
		par := make([]int, len(polys))
		for i := range par {
			par[i] = -1
		}
		for i, p := range polys {
			area := math.Inf(1)
			for j, q := range polys {
				if i != j && math.Abs(polygonArea2(q)) > math.Abs(polygonArea2(p)) && polygonContains2(q, p[0]) && math.Abs(polygonArea2(q)) < area {
					area = math.Abs(polygonArea2(q))
					par[i] = j
				}
			}
		}
		for i, a := range par {
			if a >= 0 && par[a] >= 0 {
				ok = false
			}
			_ = i
		}
		if !ok {
			continue
		}
		profiles := make([]ExtrusionProfile, len(polys))
		params := 0
		for i, p := range polys {
			if polygonArea2(p) < 0 {
				reverse2(p)
			}
			c, rad, err, fit := fitCircle2(p)
			if fit && err <= tolerance*.15 {
				// Bound tessellation chord sagitta independently; even if more segments
				// than budget required, preserve tolerance instead of fabricating a pass.
				theta := math.Acos(max(-1., min(1., 1-tolerance*.45/rad)))
				nseg := max(12, int(math.Ceil(math.Pi/max(theta, 1e-6))))
				profiles[i] = ExtrusionProfile{Circle: true, Center: c, Radius: rad, Segments: nseg, Parent: par[i]}
				params += 3
			} else {
				profiles[i] = ExtrusionProfile{Polygon: p, Parent: par[i]}
				params += len(p) * 2
			}
		}
		// One concentric circular bore is supported. Refuse arbitrary holes until
		// constrained cap triangulation has been implemented.
		for i, p := range profiles {
			if p.Parent >= 0 {
				outer := &profiles[p.Parent]
				count := 0
				for _, q := range profiles {
					if q.Parent == p.Parent {
						count++
					}
				}
				if count != 1 || !p.Circle || !outer.Circle || dist2(p.Center, outer.Center) > tolerance*.1 || p.Radius >= outer.Radius {
					ok = false
					break
				}
				ns := max(p.Segments, outer.Segments)
				profiles[i].Segments = ns
				outer.Segments = ns
			}
		}
		if !ok {
			continue
		}
		r = ExtrusionRecipe{Axis: n, U: u, V: v, Lower: lo, Upper: hi, Profiles: profiles}
		report.Axis = n
		report.CapAreaFraction = (capLo + capHi) / total
		report.SourceProfileVertices = num
		report.ProfileParameters = params
		return r, report, nil
	}
	return r, report, fmt.Errorf("no verified straight extrusion axis and supported profile")
}

func extrusionProfilePoints(p ExtrusionProfile) [][2]float64 {
	if !p.Circle {
		return p.Polygon
	}
	q := make([][2]float64, p.Segments)
	for i := range q {
		a := 2 * math.Pi * float64(i) / float64(len(q))
		q[i] = [2]float64{p.Center[0] + p.Radius*math.Cos(a), p.Center[1] + p.Radius*math.Sin(a)}
	}
	return q
}
func earClip2(p [][2]float64) ([][3]int, error) {
	idx := make([]int, len(p))
	for i := range idx {
		idx[i] = i
	}
	var tris [][3]int
	for len(idx) > 3 {
		found := false
		for i, b := range idx {
			a, c := idx[(i+len(idx)-1)%len(idx)], idx[(i+1)%len(idx)]
			if cross2(p[a], p[b], p[c]) <= 1e-12 {
				continue
			}
			good := true
			for _, j := range idx {
				if j == a || j == b || j == c {
					continue
				}
				q := p[j]
				if cross2(p[a], p[b], q) >= -1e-12 && cross2(p[b], p[c], q) >= -1e-12 && cross2(p[c], p[a], q) >= -1e-12 {
					good = false
					break
				}
			}
			if good {
				tris = append(tris, [3]int{a, b, c})
				idx = append(idx[:i], idx[i+1:]...)
				found = true
				break
			}
		}
		if !found {
			return nil, fmt.Errorf("non-simple extrusion cap")
		}
	}
	tris = append(tris, [3]int{idx[0], idx[1], idx[2]})
	return tris, nil
}

// GenerateStraightExtrusion is deterministic recipe replay. Cap triangles and
// side walls share the same indexed vertices, without epsilon welding.
func GenerateStraightExtrusion(r ExtrusionRecipe) (Mesh, error) {
	var m Mesh
	if !(r.Upper > r.Lower) || len(r.Profiles) == 0 {
		return m, fmt.Errorf("invalid extrusion")
	}
	offsets := make([]int, len(r.Profiles))
	counts := make([]int, len(r.Profiles))
	var loops [][][2]float64
	for i, p := range r.Profiles {
		q := extrusionProfilePoints(p)
		if len(q) < 3 || len(q) > 100000 {
			return m, fmt.Errorf("invalid extrusion profile")
		}
		offsets[i] = len(m.Position) / 3
		counts[i] = len(q)
		loops = append(loops, q)
		for _, x := range []float64{r.Lower, r.Upper} {
			for _, a := range q {
				v := add(add(mul(r.Axis, x), mul(r.U, a[0])), mul(r.V, a[1]))
				m.Position = append(m.Position, v[:]...)
			}
		}
		n := len(q)
		off := offsets[i]
		for j := 0; j < n; j++ {
			k := (j + 1) % n
			tri := [6]int{off + j, off + k, off + j + n, off + k, off + k + n, off + j + n}
			if p.Parent >= 0 {
				tri[1], tri[2] = tri[2], tri[1]
				tri[4], tri[5] = tri[5], tri[4]
			}
			m.Index = append(m.Index, tri[:]...)
		}
	}
	for i, p := range r.Profiles {
		if p.Parent >= 0 {
			continue
		}
		inner := -1
		for j, q := range r.Profiles {
			if q.Parent == i {
				inner = j
				break
			}
		}
		off, n := offsets[i], counts[i]
		if inner < 0 {
			tri, e := earClip2(loops[i])
			if e != nil {
				return Mesh{}, e
			}
			for _, t := range tri {
				m.Index = append(m.Index, off+t[2], off+t[1], off+t[0], off+n+t[0], off+n+t[1], off+n+t[2])
			}
		}
		if inner >= 0 {
			io := offsets[inner]
			if counts[inner] != n {
				return Mesh{}, fmt.Errorf("incompatible bore")
			}
			for j := 0; j < n; j++ {
				k := (j + 1) % n
				m.Index = append(m.Index, off+j, io+j, off+k, off+k, io+j, io+k, off+n+j, off+n+k, io+n+j, off+n+k, io+n+k, io+n+j)
			}
		}
	}
	m.Vertices = len(m.Position) / 3
	m.Triangles = len(m.Index) / 3
	return m, nil
}

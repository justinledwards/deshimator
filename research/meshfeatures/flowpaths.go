// Curvature-aligned guide experiments on general triangle meshes.
// No fixed section planes; direction follows local surface differential geometry.
package meshfeatures

import (
	"fmt"
	"math"
	"sort"
)

type FlowGuide struct {
	Region, Support, Chain int
	Seed                   Vec
	Points                 []Vec
	Length                 float64
	Termination            string
}
type flowFrame struct {
	a, b       Vec
	anisotropy float64
	valid      bool
}

func flowDirections(m *mesh, i int) flowFrame {
	// Fit a symmetric tangent-space normal derivative from connected neighboring
	// faces. It is the same geometry as the curvature estimate, but retains axes.
	var ids [22]int
	ids[0] = i
	m.pass++
	m.stamp[i] = m.pass
	head, end := 0, 1
	for range 3 {
		stop := end
		for ; head < stop; head++ {
			f := m.f[ids[head]]
			for _, j := range f.adj {
				if j < 0 || m.stamp[j] == m.pass || m.FaceRegion[j] != m.FaceRegion[i] || m.f[i].normal.dot(m.f[j].normal) < .7 || f.normal.dot(m.f[j].normal) <= m.sharpCos {
					continue
				}
				ids[end] = j
				end++
				m.stamp[j] = m.pass
			}
		}
	}
	if end < 5 {
		return flowFrame{}
	}
	u, v := m.f[i].normal.basis()
	var ctr, n Vec
	ws := 0.
	for _, j := range ids[:end] {
		f := m.f[j]
		w := math.Sqrt(f.area)
		ctr = ctr.add(m.mid(j).mul(w))
		n = n.add(f.normal.mul(w))
		ws += w
	}
	ctr = ctr.mul(1 / ws)
	n = n.mul(1 / ws)
	var sys leastSquares
	for _, j := range ids[:end] {
		f := m.f[j]
		p, q := m.mid(j).sub(ctr), f.normal.sub(n)
		x, y := p.dot(u), p.dot(v)
		w := math.Sqrt(f.area) / ws
		sys.add([]float64{x, y, 0}, q.dot(u), w)
		sys.add([]float64{0, x, y}, q.dot(v), w)
	}
	c, ok := sys.solve(3)
	if !ok {
		return flowFrame{}
	}
	h := (c[0] + c[2]) * .5
	delta := math.Hypot((c[0]-c[2])*.5, c[1])
	l := h - delta
	// Stable eigenvector for lambda min.
	x, y := c[1], l-c[0]
	if math.Abs(x)+math.Abs(y) < 1e-15*max(1, math.Abs(h)) {
		x, y = l-c[2], c[1]
	}
	axis := u.mul(x).add(v.mul(y)).unit()
	if axis.length() == 0 {
		axis = u
	}
	other := m.f[i].normal.cross(axis).unit()
	den := max(math.Abs(h-delta), math.Abs(h+delta))
	anis := 0.
	if den > 1e-12/m.size {
		anis = math.Abs(math.Abs(h-delta)-math.Abs(h+delta)) / den
	}
	return flowFrame{axis, other, anis, true}
}
func flowBarycentric(m *mesh, face int, p Vec) ([3]float64, bool) {
	f := m.f[face]
	a, b, c := m.p[f.v[0]], m.p[f.v[1]], m.p[f.v[2]]
	u, v := b.sub(a), c.sub(a)
	w := p.sub(a)
	aa, bb, cc := u.dot(u), u.dot(v), v.dot(v)
	det := aa*cc - bb*bb
	if det <= 1e-20*aa*cc {
		return [3]float64{}, false
	}
	x := (cc*w.dot(u) - bb*w.dot(v)) / det
	y := (aa*w.dot(v) - bb*w.dot(u)) / det
	return [3]float64{1 - x - y, x, y}, true
}
func flowChoose(f flowFrame, n, previous Vec) Vec {
	p := previous.reject(n).unit()
	if !f.valid || f.anisotropy < .18 {
		return p
	}
	a, b := f.a, f.b
	if a.dot(p) < 0 {
		a = a.mul(-1)
	}
	if b.dot(p) < 0 {
		b = b.mul(-1)
	}
	if b.dot(p) > a.dot(p) {
		a = b
	}
	// Transport the incoming direction through near-isotropic patches, align
	// more tightly in anisotropic patches to avoid arbitrary flips.
	alpha := .65 + .30*f.anisotropy
	return a.mul(alpha).add(p.mul(1 - alpha)).reject(n).unit()
}
func traceFlow(m *mesh, frames map[int]flowFrame, region, start int, point, dir Vec) FlowGuide {
	out := FlowGuide{Region: region, Seed: point, Points: []Vec{point}}
	visits := map[int]int{}
	i := start
	incoming := dir
	for count := 0; count < 8000; count++ {
		if visits[i] >= 2 {
			out.Termination = "loop"
			break
		}
		visits[i]++
		f := m.f[i]
		d := flowChoose(frames[i], f.normal, incoming)
		if d.length() == 0 {
			out.Termination = "unresolved"
			break
		}
		bc, ok := flowBarycentric(m, i, point)
		if !ok {
			out.Termination = "degenerate"
			break
		}
		unitStep := m.size * .001
		bd, ok := flowBarycentric(m, i, point.add(d.mul(unitStep)))
		if !ok {
			out.Termination = "degenerate"
			break
		}
		for j := range bd {
			bd[j] = (bd[j] - bc[j]) / unitStep
		}
		dist := math.Inf(1)
		k := -1
		for j := range bc {
			if bd[j] < -1e-12/m.size {
				t := -bc[j] / bd[j]
				if t >= -m.size*1e-9 && t < dist {
					dist = max(0, t)
					k = j
				}
			}
		}
		if k < 0 || !finite(dist) {
			out.Termination = "unresolved step"
			break
		}
		exit := point.add(d.mul(dist))
		if dist > m.size*1e-9 {
			out.Points = append(out.Points, exit)
			out.Length += dist
		}
		if out.Length > 3*m.size {
			out.Termination = "length limit"
			break
		}
		next := f.adj[(k+1)%3]
		if next < 0 || m.FaceRegion[next] != region {
			out.Termination = "surface boundary"
			break
		}
		if f.normal.dot(m.f[next].normal) < m.sharpCos {
			out.Termination = "crease"
			break
		}
		// Move a negligible relative distance inside the next actual triangle.
		point = exit.mul(1 - 1e-7).add(m.mid(next).mul(1e-7))
		i = next
		incoming = d
	}
	if out.Termination == "" {
		out.Termination = "step limit"
	}
	return out
}
func rdpGuide(p []Vec, tol float64) []Vec {
	if len(p) <= 2 {
		return p
	}
	a, b := p[0], p[len(p)-1]
	d := 0.
	at := 0
	for i := 1; i < len(p)-1; i++ {
		e := segmentD(p[i], a, b)
		if e > d {
			d = e
			at = i
		}
	}
	if d <= tol {
		return []Vec{a, b}
	}
	x, y := rdpGuide(p[:at+1], tol), rdpGuide(p[at:], tol)
	return append(x[:len(x)-1], y...)
}

// TraceFeatureFlow uses a region/contact pair from the geometry ledger as the
// boundary seed. The field guides can bend through 3D, unlike planar slices.
// The seed locations come from a simplified salient boundary curve, not a
// stack of fixed-offset planes. Candidate paths are not yet a solved surface.
func TraceFeatureFlow(position []float64, index []int, report *Report, region, support int) ([]FlowGuide, error) {
	if report == nil || region < 0 || region >= len(report.Regions) {
		return nil, fmt.Errorf("invalid region")
	}
	m, e := newMesh(position, index, report.Options)
	if e != nil {
		return nil, e
	}
	m.Report = report
	g := map[int][]int{}
	edgeFace := map[sweepEdge]int{}
	frames := map[int]flowFrame{}
	for i, f := range m.f {
		if report.FaceRegion[i] != region {
			continue
		}
		frames[i] = flowDirections(m, i)
		for k, j := range f.adj {
			if j >= 0 && report.FaceRegion[j] == support {
				a, b := f.v[k], f.v[(k+1)%3]
				g[a] = append(g[a], b)
				g[b] = append(g[b], a)
				edgeFace[sEdge(a, b)] = i
			}
		}
	}
	paths := traceSweepGraph(g)
	sort.SliceStable(paths, func(i, j int) bool { return len(paths[i]) > len(paths[j]) })
	var out []FlowGuide
	// Scale-relative seed complexity: boundary curve simplification and spacing,
	// not a fixed-unit plane offset. Retain geometrically significant changes.
	tol := .004 * math.Sqrt(report.Regions[region].Area)
	for chain, ids := range paths[:min(3, len(paths))] {
		if len(ids) < 4 {
			continue
		}
		p := make([]Vec, len(ids))
		for i, j := range ids {
			p[i] = m.p[j]
		}
		_, L := sweepPath(p)
		if L < tol*5 {
			continue
		}
		guide := rdpGuide(p, tol)
		// Long nearly straight spans need a single central transverse guide.
		seeds := []Vec{}
		for i := 1; i < len(guide); i++ {
			a, b := guide[i-1], guide[i]
			if b.sub(a).length() > tol {
				seeds = append(seeds, a.add(b).mul(.5))
			}
		}
		// Choose closest actual boundary edge for each salient guide segment.
		used := map[int]bool{}
		for _, seed := range seeds {
			best := math.Inf(1)
			k := -1
			for j := 1; j < len(ids); j++ {
				v := segmentD(seed, m.p[ids[j-1]], m.p[ids[j]])
				if v < best {
					best = v
					k = j
				}
			}
			if k < 1 || used[k] {
				continue
			}
			used[k] = true
			a, b := ids[k-1], ids[k]
			fi, ok := edgeFace[sEdge(a, b)]
			if !ok {
				continue
			}
			mid := m.p[a].add(m.p[b]).mul(.5)
			inside := m.mid(fi)
			point := mid.mul(1 - 1e-6).add(inside.mul(1e-6))
			dir := inside.sub(mid).unit()
			pth := traceFlow(m, frames, region, fi, point, dir)
			pth.Support = support
			pth.Chain = chain
			if len(pth.Points) > 3 && pth.Length > tol {
				pth.Points = rdpGuide(pth.Points, tol*.12)
				out = append(out, pth)
			}
		}
	}
	return out, nil
}

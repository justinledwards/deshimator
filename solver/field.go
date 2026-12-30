// Package solver reconstructs an oriented implicit surface from measured curves.
package solver

import (
	"math"
	"runtime"
	"sync"
)

type Vec [3]float64
type Curve struct {
	Length   float64 `json:"length"`
	Controls []Vec   `json:"controls"`
	Normals  []Vec   `json:"normals"`
	Closed   bool    `json:"closed,omitempty"`
	Axis     int     `json:"axis"`
	Offset   float64 `json:"offset"`
}
type Recipe struct {
	Lo          Vec     `json:"lo"`
	Hi          Vec     `json:"hi"`
	Curves      []Curve `json:"curves"`
	Scale       float64 `json:"scale,omitempty"`
	NormalScale float64 `json:"normalScale,omitempty"`
}
type Config struct {
	Step, Support, SampleStep float64
	Offset                    Vec
	Simplify                  SimplifyConfig
	Workers                   int
	Slab                      bool
	OutputScale               float64
	OutputCenter              Vec
	Dense                     bool
	HermiteQEF                bool
	CompleteCells             bool // experimental: preserve entire sign-crossing cell connectivity
	Padding                   float64
	Repair                    RepairConfig
	BoundaryTrim              *MeasuredBoundary `json:",omitempty"`
	StableReplay              bool              `json:",omitempty"` // experimental quantized diagonal and STL replay choices
	SignWitness               *SignWitness      `json:",omitempty"` // experimental closed-reference sign constraints
}
type Mesh struct {
	Position             []float64 `json:"position"`
	Index                []int     `json:"index"`
	Vertices             int       `json:"vertices"`
	Triangles            int       `json:"triangles"`
	Samples              int       `json:"samples"`
	Grid                 [3]int    `json:"grid"`
	Collapsed            int       `json:"collapsed"`
	PlanarCollapsed      int       `json:"planarCollapsed,omitempty"`
	RollingSlabs         bool      `json:"rollingSlabs,omitempty"`
	LatticeBytes         int       `json:"latticeBytes"`
	ArtifactFacesRemoved int       `json:"artifactFacesRemoved,omitempty"`
}

func add(a, b Vec) Vec         { return Vec{a[0] + b[0], a[1] + b[1], a[2] + b[2]} }
func sub(a, b Vec) Vec         { return Vec{a[0] - b[0], a[1] - b[1], a[2] - b[2]} }
func mul(a Vec, v float64) Vec { return Vec{a[0] * v, a[1] * v, a[2] * v} }
func dot(a, b Vec) float64     { return a[0]*b[0] + a[1]*b[1] + a[2]*b[2] }
func cross(a, b Vec) Vec {
	return Vec{a[1]*b[2] - a[2]*b[1], a[2]*b[0] - a[0]*b[2], a[0]*b[1] - a[1]*b[0]}
}
func norm(a Vec) float64 { return math.Sqrt(dot(a, a)) }
func unit(a Vec) Vec {
	n := norm(a)
	if n == 0 {
		return a
	}
	return Vec{a[0] / n, a[1] / n, a[2] / n}
}
func finite(a float64) bool { return !math.IsNaN(a) && !math.IsInf(a, 0) }

type weight struct {
	i int
	v float64
}

func basis(n int, t float64) []weight {
	if t >= 1 {
		return []weight{{n - 1, 1}}
	}
	t = math.Max(0, t)
	knot := func(i int) float64 {
		if i <= 3 {
			return 0
		}
		if i >= n {
			return 1
		}
		return float64(i-3) / float64(n-3)
	}
	span := max(3, min(n-1, int(math.Floor(t*float64(n-3)))+3))
	for span < n-1 && t >= knot(span+1) {
		span++
	}
	for span > 3 && t < knot(span) {
		span--
	}
	b := [4]float64{1}
	first := span
	for p := 1; p <= 3; p++ {
		var next [4]float64
		for i := span - p; i <= span; i++ {
			u, v := knot(i+p)-knot(i), knot(i+p+1)-knot(i+1)
			if u != 0 && i >= first {
				next[i-(span-p)] = (t - knot(i)) / u * b[i-first]
			}
			if v != 0 && i+1 >= first && i+1-first < 4 {
				next[i-(span-p)] += (knot(i+p+1) - t) / v * b[i+1-first]
			}
		}
		b = next
		first = span - p
	}
	result := make([]weight, 0, 4)
	for i, v := range b {
		if v != 0 {
			result = append(result, weight{i + first, v})
		}
	}
	return result
}

type sample struct{ p, n Vec }

type sampleBuilder struct {
	points []sample
	cache  map[[2]int][][]weight
	step   float64
}

func newBuilder(step float64, capacity int) *sampleBuilder {
	if step == 0 {
		step = .45
	}
	return &sampleBuilder{points: make([]sample, 0, capacity), cache: map[[2]int][][]weight{}, step: step}
}
func (s *sampleBuilder) add(c Curve, scale, normalScale float64) {
	m := max(3, int(math.Ceil(c.Length/s.step)))
	key := [2]int{len(c.Controls), m}
	w := s.cache[key]
	if w == nil && m <= 256 && len(s.cache) < 128 {
		w = make([][]weight, m+1)
		for i := range w {
			w[i] = basis(key[0], float64(i)/float64(m))
		}
		s.cache[key] = w
	}
	for i := 0; i <= m; i++ {
		var b []weight
		if w != nil {
			b = w[i]
		} else {
			b = basis(key[0], float64(i)/float64(m))
		}
		var p, n Vec
		for _, a := range b {
			for k := 0; k < 3; k++ {
				v, nv := c.Controls[a.i][k], c.Normals[a.i][k]
				if scale != 0 {
					v /= scale
					nv /= normalScale
				}
				p[k] += a.v * v
				n[k] += a.v * nv
			}
		}
		s.points = append(s.points, sample{p, unit(n)})
	}
}

func samples(r Recipe, step float64) []sample {
	if step == 0 {
		step = .45
	}
	total := 0
	for _, c := range r.Curves {
		total += max(3, int(math.Ceil(c.Length/step))) + 1
	}
	b := newBuilder(step, total)
	for _, c := range r.Curves {
		b.add(c, r.Scale, r.NormalScale)
	}
	return b.points
}

type binGroup struct {
	indices []int
	lo, hi  Vec
}
type spatial struct {
	lo, hi, shape [3]int
	groups        [][]*binGroup
	bounds        []binGroup
	sparse        map[[3]int]*binGroup
	bins          [][]int
	pts           []sample
	support       float64
}

func (s *spatial) cell(p Vec) [3]int {
	return [3]int{int(math.Floor(p[0] / s.support)), int(math.Floor(p[1] / s.support)), int(math.Floor(p[2] / s.support))}
}
func (s *spatial) index(c [3]int) int {
	for i := 0; i < 3; i++ {
		if c[i] < s.lo[i] || c[i] > s.hi[i] {
			return -1
		}
	}
	return c[0] - s.lo[0] + s.shape[0]*(c[1]-s.lo[1]+s.shape[1]*(c[2]-s.lo[2]))
}
func newSpatial(r Recipe, pts []sample, support float64) *spatial {
	s := &spatial{pts: pts, support: support}
	for i := 0; i < 3; i++ {
		s.lo[i] = int(math.Floor(r.Lo[i]/support)) - 3
		s.hi[i] = int(math.Floor(r.Hi[i]/support)) + 3
	}
	for _, p := range pts {
		c := s.cell(p.p)
		for i := 0; i < 3; i++ {
			s.lo[i] = min(s.lo[i], c[i]-2)
			s.hi[i] = max(s.hi[i], c[i]+2)
		}
	}
	volume := 1
	for i := 0; i < 3; i++ {
		s.shape[i] = s.hi[i] - s.lo[i] + 1
		if volume > 1_000_000/s.shape[i] {
			volume = 1_000_001
		} else {
			volume *= s.shape[i]
		}
	}
	if volume > 1000000 {
		s.sparse = map[[3]int]*binGroup{}
		for i, p := range pts {
			c := s.cell(p.p)
			g := s.sparse[c]
			if g == nil {
				g = &binGroup{lo: p.p, hi: p.p}
				s.sparse[c] = g
			}
			g.indices = append(g.indices, i)
			for a := 0; a < 3; a++ {
				g.lo[a] = math.Min(g.lo[a], p.p[a])
				g.hi[a] = math.Max(g.hi[a], p.p[a])
			}
		}
		return s
	}

	s.bins = make([][]int, volume)
	s.groups = make([][]*binGroup, volume)
	s.bounds = make([]binGroup, volume)
	for i, p := range pts {
		k := s.index(s.cell(p.p))
		s.bins[k] = append(s.bins[k], i)
	}
	for i, indices := range s.bins {
		if len(indices) == 0 {
			continue
		}
		box := binGroup{indices: indices, lo: pts[indices[0]].p, hi: pts[indices[0]].p}
		for _, k := range indices[1:] {
			p := pts[k].p
			for a := 0; a < 3; a++ {
				box.lo[a] = math.Min(box.lo[a], p[a])
				box.hi[a] = math.Max(box.hi[a], p[a])
			}
		}
		s.bounds[i] = box
	}
	// Cache references to neighboring occupied cells, rather than duplicating
	// all sample indices. Reject whole cells by their actual sample bounds.
	for z := s.lo[2]; z <= s.hi[2]; z++ {
		for y := s.lo[1]; y <= s.hi[1]; y++ {
			for x := s.lo[0]; x <= s.hi[0]; x++ {
				c := [3]int{x, y, z}
				k := s.index(c)
				var groups []*binGroup
				for dz := -1; dz <= 1; dz++ {
					for dy := -1; dy <= 1; dy++ {
						for dx := -1; dx <= 1; dx++ {
							j := s.index([3]int{x + dx, y + dy, z + dz})
							if j >= 0 && len(s.bounds[j].indices) > 0 {
								groups = append(groups, &s.bounds[j])
							}
						}
					}
				}
				s.groups[k] = groups
			}
		}
	}

	return s
}

type near struct {
	i int
	v Vec
	d float64
}
type scratch struct{ near []near }

func (b *binGroup) mayContain(p Vec, r2 float64) bool {
	var d float64
	for i := 0; i < 3; i++ {
		v := 0.
		if p[i] < b.lo[i] {
			v = b.lo[i] - p[i]
		} else if p[i] > b.hi[i] {
			v = p[i] - b.hi[i]
		}
		d += v * v
	}
	return d <= r2+1e-12
}
func (s *spatial) groupsFor(c [3]int, buf *[27]*binGroup) []*binGroup {
	if s.sparse != nil {
		n := 0
		for z := -1; z <= 1; z++ {
			for y := -1; y <= 1; y++ {
				for x := -1; x <= 1; x++ {
					if g := s.sparse[[3]int{c[0] + x, c[1] + y, c[2] + z}]; g != nil {
						buf[n] = g
						n++
					}
				}
			}
		}
		return buf[:n]
	}
	if i := s.index(c); i >= 0 {
		return s.groups[i]
	}
	return nil
}

func (s *spatial) query(p Vec, work *scratch) (float64, float64) {
	c := s.cell(p)
	best, closest := math.Inf(1), -1
	ns := work.near[:0]
	r2 := s.support * s.support
	var groups [27]*binGroup
	for _, group := range s.groupsFor(c, &groups) {
		if !group.mayContain(p, r2) {
			continue
		}
		for _, i := range group.indices {
			q := s.pts[i]
			v := sub(p, q.p)
			d := dot(v, v)
			if d > r2 {
				continue
			}
			ns = append(ns, near{i, v, d})
			if d < best {
				best = d
				closest = i
			}
		}
	}
	work.near = ns
	if closest < 0 {
		return math.NaN(), math.Inf(1)
	}
	sum, ws := 0., 0.
	n := s.pts[closest].n
	for _, a := range ns {
		q := s.pts[a.i]
		align := dot(q.n, n)
		if align < .15 {
			continue
		}
		u := 1 - a.d/r2
		w := u * u * u * align * align / (.16 + a.d)
		sum += w * dot(a.v, q.n)
		ws += w
	}
	if ws == 0 {
		ws = 1
	}
	return sum / ws, math.Sqrt(best)
}

func (s *spatial) withinDistance(p Vec, r float64) bool {
	c := s.cell(p)
	r2 := r * r
	var groups [27]*binGroup
	for _, group := range s.groupsFor(c, &groups) {
		if !group.mayContain(p, r2) {
			continue
		}
		for _, i := range group.indices {
			v := sub(p, s.pts[i].p)
			if dot(v, v) <= r2 {
				return true
			}
		}
	}
	return false
}

var corners = [8][3]int{{0, 0, 0}, {1, 0, 0}, {0, 1, 0}, {1, 1, 0}, {0, 0, 1}, {1, 0, 1}, {0, 1, 1}, {1, 1, 1}}
var edges = [12][2]int{{0, 1}, {0, 2}, {0, 4}, {1, 3}, {1, 5}, {2, 3}, {2, 6}, {3, 7}, {4, 5}, {4, 6}, {5, 7}, {6, 7}}
var faces = [6][4]int{{0, 1, 3, 2}, {4, 5, 7, 6}, {0, 1, 5, 4}, {2, 3, 7, 6}, {0, 2, 6, 4}, {1, 3, 7, 5}}

func eid(a, b int) int {
	if a > b {
		a, b = b, a
	}
	for i, e := range edges {
		if e[0] == a && e[1] == b {
			return i
		}
	}
	panic("invalid edge")
}
func Field(r Recipe, c Config) Mesh {
	if c.Step == 0 {
		c.Step = 1.1
	}
	if c.Support == 0 {
		c.Support = 2.8
	}
	if c.SampleStep == 0 {
		c.SampleStep = .45
	}
	return fieldFromSamples(r, c, samples(r, c.SampleStep))
}
func fieldFromSamples(r Recipe, c Config, pts []sample) Mesh {
	if c.Step == 0 {
		c.Step = 1.1
	}
	if c.Support == 0 {
		c.Support = 2.8
	}
	s := newSpatial(r, pts, c.Support)
	var lo Vec
	var dims [3]int
	for i := 0; i < 3; i++ {
		lo[i] = r.Lo[i] - c.Step*(.9+c.Offset[i])
		hi := r.Hi[i] + c.Step*.9
		if c.Padding > c.Step*.9 {
			lo[i] = r.Lo[i] - c.Padding - c.Step*c.Offset[i]
			hi = r.Hi[i] + c.Padding
		}
		dims[i] = int(math.Ceil((hi-lo[i])/c.Step)) + 1
	}
	nx, ny, nz := dims[0], dims[1], dims[2]
	N := nx * ny * nz
	slab := c.Slab || (N > 1_000_000 && !c.Dense)
	storage := N
	if slab {
		storage = nx * ny * 2
	}
	idx := func(x, y, z int) int {
		if slab {
			z %= 2
		}
		return x + nx*(y+ny*z)
	}
	pos := func(x, y, z float64) Vec { return Vec{lo[0] + x*c.Step, lo[1] + y*c.Step, lo[2] + z*c.Step} }
	vals, dist := make([]float32, storage), make([]float32, storage)
	var witnessDist []uint16
	if c.SignWitness != nil {
		var err error
		witnessDist, err = c.SignWitness.expand(dims)
		if err != nil {
			return Mesh{}
		}
		c.CompleteCells = true
	}
	workers := c.Workers
	if workers < 1 {
		workers = runtime.GOMAXPROCS(0)
	}
	fillPoint := func(x, y, z int, work *scratch) {
		k := idx(x, y, z)
		v, d := s.query(pos(float64(x), float64(y), float64(z)), work)
		if c.SignWitness != nil {
			absolute := math.Abs(v)
			global := x + nx*(y+ny*z)
			if !finite(absolute) {
				absolute = c.Step
			}
			if witnessDist != nil {
				absolute = c.Step
				if witnessDist[global] > 0 {
					absolute = float64(witnessDist[global]) * c.Step / 4096
				}
			}
			absolute = max(.002, absolute)
			if c.SignWitness.inside(global) {
				v = -absolute
			} else {
				v = absolute
			}
			d = 0
		}
		vals[k] = float32(v)
		dist[k] = float32(d)
		if finite(float64(vals[k])) && math.Abs(float64(vals[k])) < .002 {
			if vals[k] < 0 {
				vals[k] = -.002
			} else {
				vals[k] = .002
			}
		}
	}
	fillDense := func() {
		n := min(workers, nz)
		var wg sync.WaitGroup
		for w := 0; w < n; w++ {
			wg.Add(1)
			go func(w int) {
				defer wg.Done()
				var work scratch
				for z := w; z < nz; z += n {
					for y := 0; y < ny; y++ {
						for x := 0; x < nx; x++ {
							fillPoint(x, y, z, &work)
						}
					}
				}
			}(w)
		}
		wg.Wait()
	}
	n := min(workers, ny)
	scratchPads := make([]scratch, n)
	fillSlab := func(z int) {
		if n == 1 {
			for y := 0; y < ny; y++ {
				for x := 0; x < nx; x++ {
					fillPoint(x, y, z, &scratchPads[0])
				}
			}
			return
		}
		var wg sync.WaitGroup
		for w := 0; w < n; w++ {
			wg.Add(1)
			go func(w int) {
				defer wg.Done()
				for y := w; y < ny; y += n {
					for x := 0; x < nx; x++ {
						fillPoint(x, y, z, &scratchPads[w])
					}
				}
			}(w)
		}
		wg.Wait()
	}
	// Each mixed cell stores independent connected crossing components.
	cells := make([][12]int32, storage)
	var P []Vec
	var F [][3]int
	buildLayer := func(z int) {
		for y := 0; y < ny-1; y++ {
			for x := 0; x < nx-1; x++ {
				var ids [8]int
				for i, q := range corners {
					ids[i] = idx(x+q[0], y+q[1], z+q[2])
				}
				var points [12]Vec
				var active [12]bool
				var adj [12][2]int
				var deg [12]int
				count := 0
				for i, e := range edges {
					a, b := ids[e[0]], ids[e[1]]
					u, v := float64(vals[a]), float64(vals[b])
					if !finite(u) || !finite(v) || (u < 0) == (v < 0) || (!c.CompleteCells && math.Min(float64(dist[a]), float64(dist[b])) > c.Support*.68) {
						continue
					}
					t := u / (u - v)
					for k := 0; k < 3; k++ {
						points[i][k] = float64(corners[e[0]][k]) + t*float64(corners[e[1]][k]-corners[e[0]][k])
					}
					active[i] = true
					count++
				}
				if count == 0 {
					continue
				}
				link := func(a, b int) {
					if active[a] && active[b] {
						adj[a][deg[a]] = b
						deg[a]++
						adj[b][deg[b]] = a
						deg[b]++
					}
				}
				for _, f := range faces {
					var es [4]int
					var acBuf [4]int
					ac := acBuf[:0]
					center := 0.
					for i, a := range f {
						es[i] = eid(a, f[(i+1)%4])
						if active[es[i]] {
							ac = append(ac, es[i])
						}
						center += float64(vals[ids[a]])
					}
					if len(ac) == 2 {
						link(ac[0], ac[1])
					} else if len(ac) == 4 {
						center /= 4
						for i, a := range f {
							if (vals[ids[a]] < 0) != (center < 0) {
								link(es[(i+3)%4], es[i])
							}
						}
					}
				}
				out := &cells[idx(x, y, z)]
				var seen [12]bool
				for a := range active {
					if !active[a] || seen[a] {
						continue
					}
					var listBuf [12]int
					listBuf[0] = a
					list := listBuf[:1]
					seen[a] = true
					for i := 0; i < len(list); i++ {
						for _, b := range adj[list[i]][:deg[list[i]]] {
							if !seen[b] {
								seen[b] = true
								list = append(list, b)
							}
						}
					}
					var q Vec
					for _, i := range list {
						q = add(q, points[i])
					}
					for i := range q {
						q[i] /= float64(len(list))
					}
					if c.HermiteQEF {
						var values [8]float64
						for j, id := range ids {
							values[j] = float64(vals[id])
						}
						q = qefCell(points, list, values, q)
					}
					p := pos(float64(x)+q[0], float64(y)+q[1], float64(z)+q[2])
					if !c.CompleteCells && !s.withinDistance(p, c.Support*.68) {
						continue
					}
					vi := len(P)
					P = append(P, p)
					for _, i := range list {
						out[i] = int32(vi + 1)
					}
				}
			}
		}
	}
	emitLayer := func(z int) {
		for y := 1; y < ny-1; y++ {
			for x := 1; x < nx-1; x++ {
				a := idx(x, y, z)
				q := [3]int{x, y, z}
				for d := 0; d < 3; d++ {
					b := q
					b[d]++
					i := idx(b[0], b[1], b[2])
					u, v := float64(vals[a]), float64(vals[i])
					if !finite(u) || !finite(v) || (u < 0) == (v < 0) {
						continue
					}
					j, k := (d+1)%3, (d+2)%3
					var quad [4]int
					valid := true
					for n, rs := range [4][2]int{{0, 0}, {-1, 0}, {-1, -1}, {0, -1}} {
						t := q
						t[j] += rs[0]
						t[k] += rs[1]
						start := (-rs[0])*(1<<j) + (-rs[1])*(1<<k)
						cell := cells[idx(t[0], t[1], t[2])]
						quad[n] = int(cell[eid(start, start+(1<<d))]) - 1
						if quad[n] < 0 {
							valid = false
							break
						}
						for h := 0; h < n; h++ {
							if quad[h] == quad[n] {
								valid = false
							}
						}
					}
					if !valid {
						continue
					}
					if u >= 0 {
						quad[0], quad[3] = quad[3], quad[0]
						quad[1], quad[2] = quad[2], quad[1]
					}
					A, B, C, D := quad[0], quad[1], quad[2], quad[3]
					chooseAC := norm(sub(P[A], P[C])) <= norm(sub(P[B], P[D]))
					if c.StableReplay {
						chooseAC = stableDiagonal(P[A], P[B], P[C], P[D])
					}
					if chooseAC {
						F = append(F, [3]int{A, B, C}, [3]int{A, C, D})
					} else {
						F = append(F, [3]int{A, B, D}, [3]int{B, C, D})
					}
				}
			}
		}
	}
	if slab {
		fillSlab(0)
		for z := 0; z < nz-1; z++ {
			fillSlab(z + 1)
			clear(cells[(z%2)*nx*ny : (z%2+1)*nx*ny])
			buildLayer(z)
			if z >= 1 {
				emitLayer(z)
			}
		}
	} else {
		fillDense()
		for z := 0; z < nz-1; z++ {
			buildLayer(z)
		}
		for z := 1; z < nz-1; z++ {
			emitLayer(z)
		}
	}
	m := compact(P, F)
	m.Samples = len(pts)
	m.Grid = dims
	m.RollingSlabs = slab
	m.LatticeBytes = storage * 56
	return trimMeasuredBoundary(m, c.BoundaryTrim, c.Support)
}
func compact(P []Vec, F [][3]int) Mesh {
	used := make([]bool, len(P))
	for _, f := range F {
		for _, i := range f {
			used[i] = true
		}
	}
	remap := make([]int, len(P))
	m := Mesh{Position: make([]float64, 0, len(P)*3), Index: make([]int, 0, len(F)*3)}
	for i, p := range P {
		if used[i] {
			remap[i] = len(m.Position) / 3
			m.Position = append(m.Position, p[:]...)
		}
	}
	for _, f := range F {
		m.Index = append(m.Index, remap[f[0]], remap[f[1]], remap[f[2]])
	}
	m.Vertices = len(m.Position) / 3
	m.Triangles = len(F)
	return m
}

// Refit the opposed outer sheet in the frame recovered by shell discovery.
// This program writes proposals and witnesses, never an acceptance decision.
package main

import (
	"compress/gzip"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"sort"
)

type Vec [3]float64
type Scan struct {
	Position []float64
	Frame    [3]Vec
}

func add(a, b Vec) Vec         { return Vec{a[0] + b[0], a[1] + b[1], a[2] + b[2]} }
func sub(a, b Vec) Vec         { return Vec{a[0] - b[0], a[1] - b[1], a[2] - b[2]} }
func mul(a Vec, x float64) Vec { return Vec{x * a[0], x * a[1], x * a[2]} }
func dot(a, b Vec) float64     { return a[0]*b[0] + a[1]*b[1] + a[2]*b[2] }
func cross(a, b Vec) Vec {
	return Vec{a[1]*b[2] - a[2]*b[1], a[2]*b[0] - a[0]*b[2], a[0]*b[1] - a[1]*b[0]}
}
func norm(a Vec) float64 { return math.Sqrt(dot(a, a)) }
func unit(a Vec) Vec {
	d := norm(a)
	if d == 0 {
		return Vec{}
	}
	return mul(a, 1/d)
}
func signedArea2Loop(q [][2]float64) float64 {
	s := 0.
	for i, a := range q {
		b := q[(i+1)%len(q)]
		s += a[0]*b[1] - a[1]*b[0]
	}
	return s
}
func check(e error) {
	if e != nil {
		panic(e)
	}
}
func input(k string, target any) { b, e := os.ReadFile(k); check(e); check(json.Unmarshal(b, target)) }
func point(s Scan, i int) Vec    { return Vec(s.Position[3*i : 3*i+3]) }

type model struct {
	Center, U, V, Normal                    Vec
	Size                                    float64
	Coefficients                            []float64
	Area, P95, Max, UniqueArea, ReleaseArea float64
	SeedCount                               int
	Patch                                   *trimmedHandles
	TrimFailure                             string
}
type audit struct {
	Diagonal, SheetArea, ExcludedEndArea, ConsideredArea, SeedArea, UniqueArea, AmbiguousArea, UnassignedArea float64
	Groups, Trials                                                                                            int
	Parents                                                                                                   []model
	HeldOut                                                                                                   []challenge
	Labels                                                                                                    []int
}
type challenge struct {
	Area     float64
	Best     int
	P95, Max float64
}

func describe(f []groupProbeFace, ids, faces []int) parentCandidate {
	c := parentCandidate{ids: ids, faces: faces}
	for _, i := range faces {
		v := f[i]
		c.area += v.area
		c.center = add(c.center, mul(v.center, v.area))
		c.normal = add(c.normal, mul(v.n, v.area))
	}
	if c.area > 0 {
		c.center = mul(c.center, 1/c.area)
	}
	c.normal = unit(c.normal)
	return c
}
func graphOK(f []groupProbeFace, c parentCandidate) bool {
	for _, i := range c.faces {
		if dot(c.normal, f[i].n) < .5 {
			return false
		}
	}
	return true
}
func quantile(v []float64) float64 { sort.Float64s(v); return v[int(.95*float64(len(v)-1))] }
func propose(s Scan, f []groupProbeFace, adj [][]int, eligible []bool, out *audit) {
	d := out.Diagonal
	goal := .00060 * d
	seen := make([]bool, len(f))
	var parents, groups []parentCandidate
	compatible := func(a, b groupProbeFace) bool {
		if dot(a.n, b.n) < math.Cos(4*math.Pi/180) || a.area <= 0 || b.area <= 0 {
			return false
		}
		for k := range a.edges {
			if max(a.edges[k], b.edges[k]) > 1.3*min(a.edges[k], b.edges[k]) {
				return false
			}
		}
		return true
	}
	for i := range f {
		if !eligible[i] || seen[i] {
			continue
		}
		seen[i] = true
		queue := []int{i}
		for j := 0; j < len(queue); j++ {
			k := queue[j]
			for _, l := range adj[k] {
				if eligible[l] && !seen[l] && compatible(f[k], f[l]) {
					seen[l] = true
					queue = append(queue, l)
				}
			}
		}
		if len(queue) < 30 {
			continue
		}
		out.Groups++
		c := describe(f, []int{i}, queue)
		if !graphOK(f, c) {
			continue
		}
		for _, degree := range []int{1, 2, 3, 4} {
			p, m, model, ok := fitGroupProbe(s, f, queue, c.center, c.normal, degree)
			if ok && p <= goal && m <= 2*goal {
				c.p95, c.mx, c.model = p, m, model
				break
			}
		}
		if c.model.coef == nil {
			continue
		}
		if c.area >= out.ConsideredArea*.04 {
			parents = append(parents, c)
		} else {
			groups = append(groups, c)
		}
	}
	for {
		bi, bj := -1, -1
		var best parentCandidate
		for i, a := range parents {
			for j, b := range parents {
				if i >= j || dot(a.normal, b.normal) < .5 {
					continue
				}
				c := describe(f, append(append([]int{}, a.ids...), b.ids...), append(append([]int{}, a.faces...), b.faces...))
				if !graphOK(f, c) {
					continue
				}
				out.Trials++
				p, m, model, ok := fitGroupProbe(s, f, c.faces, c.center, c.normal, 4)
				if !ok || p > goal || m > 2*goal {
					continue
				}
				var angles []float64
				for _, id := range c.faces {
					_, n := model.residual(f[id].center)
					angles = append(angles, math.Acos(max(-1, min(1, dot(f[id].n, n)))))
				}
				if quantile(angles) > 12*math.Pi/180 {
					continue
				}
				c.model, c.p95, c.mx = model, p, m
				if bi < 0 || c.area > best.area || (c.area == best.area && c.p95 < best.p95) {
					bi, bj, best = i, j, c
				}
			}
		}
		if bi < 0 {
			break
		}
		parents[bi] = best
		parents = append(parents[:bj], parents[bj+1:]...)
	}
	for _, a := range groups {
		h := challenge{Area: a.area, Best: -1, P95: math.Inf(1)}
		for i, c := range parents {
			if dot(c.normal, a.normal) < .5 {
				continue
			}
			var e []float64
			for _, j := range a.faces {
				q, _ := c.model.residual(f[j].center)
				e = append(e, q)
				for _, k := range f[j].ids {
					q, _ = c.model.residual(point(s, k))
					e = append(e, q)
				}
			}
			p := quantile(e)
			if p < h.P95 {
				h.P95 = p
				h.Max = e[len(e)-1]
				h.Best = i
			}
		}
		if h.Best >= 0 {
			out.HeldOut = append(out.HeldOut, h)
		}
	}
	claims := make([]int, len(f))
	seed := make([]bool, len(f))
	owner := make([]int, len(f))
	for j, c := range parents {
		out.SeedArea += c.area
		for _, i := range c.faces {
			seed[i] = true
			owner[i] = j
			claims[i] = 1
		}
	}
	for hi, c := range parents {
		eps, ang := goal, 8.
		if c.p95 < goal*.06 {
			eps = goal * .12
			ang = 4
		}
		vis := make([]bool, len(f))
		q := append([]int{}, c.faces...)
		for j := 0; j < len(q); j++ {
			for _, i := range adj[q[j]] {
				if vis[i] || seed[i] || !eligible[i] {
					continue
				}
				vis[i] = true
				v := f[i]
				points := []Vec{v.center}
				for _, k := range v.ids {
					points = append(points, point(s, k))
				}
				for k := 0; k < 3; k++ {
					points = append(points, mul(add(points[k+1], points[(k+1)%3+1]), .5))
				}
				ok := true
				for _, p := range points {
					e, n := c.model.residual(p)
					if e > eps || dot(v.n, n) < math.Cos(ang*math.Pi/180) {
						ok = false
						break
					}
				}
				if ok {
					q = append(q, i)
					claims[i]++
					owner[i] = hi
				}
			}
		}
	}
	out.Labels = make([]int, len(f))
	for i, n := range claims {
		if n > 1 {
			out.Labels[i] = -1
			out.AmbiguousArea += f[i].area
		}
	}
	for hi, c := range parents {
		q := append([]int{}, c.faces...)
		vis := make([]bool, len(f))
		for _, j := range q {
			vis[j] = true
		}
		for j := 0; j < len(q); j++ {
			for _, i := range adj[q[j]] {
				if !vis[i] && claims[i] == 1 && owner[i] == hi {
					vis[i] = true
					q = append(q, i)
				}
			}
		}
		q, _, removed, ok := regularizeParentMembership(f, adj, q)
		m := c.model
		r := model{Center: m.center, U: m.u, V: m.v, Normal: m.n, Size: m.size, Coefficients: m.coef, Area: c.area, P95: c.p95, Max: c.mx, SeedCount: len(c.ids), ReleaseArea: removed}
		for _, i := range q {
			out.Labels[i] = hi + 1
			r.UniqueArea += f[i].area
		}
		out.UniqueArea += r.UniqueArea
		if ok {
			t, e := makeTrimmedHandles(s, f, groupHypothesis{m, q})
			if e == nil {
				t = simplifyHandleTrim(t, goal*.1)
				r.Patch = &t
			} else {
				r.TrimFailure = e.Error()
			}
		} else {
			r.TrimFailure = "pinched ownership would require excessive release"
		}
		out.Parents = append(out.Parents, r)
	}
	out.UnassignedArea = out.ConsideredArea - out.UniqueArea - out.AmbiguousArea
}
func main() {
	var deck struct {
		Longitudinal, Cross, Up Vec
		Planes                  []struct{ Intercept float64 }
	}
	var shell struct {
		SourceDiagonal float64
		DeckCandidates []struct{ ShellOuter int }
	}
	var regions struct{ FaceRegion []int }
	input("deck.json", &deck)
	input("shell.json", &shell)
	file, e := os.Open("regions.json.gz")
	check(e)
	defer file.Close()
	gz, e := gzip.NewReader(file)
	check(e)
	defer gz.Close()
	check(json.NewDecoder(gz).Decode(&regions))
	raw, e := os.ReadFile(os.Args[1])
	check(e)
	if len(raw) != 84+50*len(regions.FaceRegion) {
		panic("face map mismatch")
	}
	out := audit{Diagonal: shell.SourceDiagonal}
	s := Scan{Frame: [3]Vec{deck.Longitudinal, deck.Cross, deck.Up}}
	positions := map[Vec]int{}
	var v []Vec
	var idx [][3]int
	var source []int
	for i, r := range regions.FaceRegion {
		if r != shell.DeckCandidates[0].ShellOuter {
			continue
		}
		var tri [3]int
		for a := 0; a < 3; a++ {
			var p Vec
			for k := 0; k < 3; k++ {
				p[k] = float64(math.Float32frombits(binary.LittleEndian.Uint32(raw[96+i*50+a*12+k*4:])))
			}
			id, ok := positions[p]
			if !ok {
				id = len(v)
				positions[p] = id
				v = append(v, p)
			}
			tri[a] = id
		}
		idx = append(idx, tri)
		source = append(source, i)
	}
	// Re-index by intrinsic projections before holding out every fifth vertex.
	sort.Slice(v, func(i, j int) bool {
		for _, u := range s.Frame {
			a, b := dot(v[i], u), dot(v[j], u)
			if a != b {
				return a < b
			}
		}
		return false
	})
	remap := make([]int, len(v))
	for i, p := range v {
		remap[positions[p]] = i
		s.Position = append(s.Position, p[:]...)
	}
	type row struct {
		ids [3]int
		src int
	}
	faces := make([]row, len(idx))
	for i, t := range idx {
		for j, k := range t {
			t[j] = remap[k]
		}
		for t[0] > min(t[1], t[2]) {
			t = [3]int{t[1], t[2], t[0]}
		}
		faces[i] = row{t, source[i]}
	}
	sort.Slice(faces, func(i, j int) bool {
		for k, a := range faces[i].ids {
			b := faces[j].ids[k]
			if a != b {
				return a < b
			}
		}
		return false
	})
	f := make([]groupProbeFace, len(faces))
	edge := map[[2]int][]int{}
	eligible := make([]bool, len(faces))
	for i, r := range faces {
		t := r.ids
		a, b, c := v[t[0]], v[t[1]], v[t[2]]
		n := cross(sub(b, a), sub(c, a))
		area := norm(n) * .5
		lengths := [3]float64{norm(sub(a, b)), norm(sub(a, c)), norm(sub(b, c))}
		sort.Float64s(lengths[:])
		center := mul(add(add(a, b), c), 1./3)
		f[i] = groupProbeFace{unit(n), area, lengths, center, t}
		out.SheetArea += area
		// Only consider the lower side band, delimited by the recovered flat deck.
		// Axial end walls require their own support, never reflect them onto a side.
		if dot(center, deck.Up) > deck.Planes[0].Intercept || math.Abs(dot(unit(n), deck.Cross)) < .12 {
			out.ExcludedEndArea += area
			continue
		}
		eligible[i] = true
		out.ConsideredArea += area
		for j, x := range t {
			y := t[(j+1)%3]
			k := [2]int{min(x, y), max(x, y)}
			edge[k] = append(edge[k], i)
		}
	}
	adj := make([][]int, len(f))
	for _, pair := range edge {
		if len(pair) == 2 {
			a, b := pair[0], pair[1]
			adj[a] = append(adj[a], b)
			adj[b] = append(adj[b], a)
		}
	}
	for _, q := range adj {
		sort.Ints(q)
	}
	propose(s, f, adj, eligible, &out)
	labels := make([]int, len(regions.FaceRegion))
	for i, q := range faces {
		labels[q.src] = out.Labels[i]
	}
	out.Labels = nil
	archive, e := os.Create("membership.json.gz")
	check(e)
	w := gzip.NewWriter(archive)
	check(json.NewEncoder(w).Encode(labels))
	check(w.Close())
	check(archive.Close())
	fmt.Println("parent area", out.SeedArea, out.UniqueArea, out.ConsideredArea, "trials", out.Trials)
	check(write("parents.json", out))
}
func write(p string, v any) error {
	b, e := json.MarshalIndent(v, "", "  ")
	if e != nil {
		return e
	}
	return os.WriteFile(p, b, 0644)
}

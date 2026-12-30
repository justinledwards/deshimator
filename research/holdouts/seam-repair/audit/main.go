// Independent binary STL audit. No Deshimator imports. Geometry is checked
// on the float32 file contents and adjacency is reconstructed from scratch.
package main

import (
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"sort"
)

type summary struct {
	File                                                                                                        string
	Vertices, Edges, Faces, Boundary, NonManifold, Winding, FanErrors, Duplicate, Degenerate, Euler, Components int
	Min, Max, Span                                                                                              V
	Area, SignedVolume                                                                                          float64
	Conflicts                                                                                                   int
	Kinds                                                                                                       map[string]int
	Examples                                                                                                    [][2]int
}
type box struct{ lo, hi V }

func bound(f Face) box {
	b := box{f[0], f[0]}
	for _, p := range f[1:] {
		for i, x := range p {
			b.lo[i] = min(b.lo[i], x)
			b.hi[i] = max(b.hi[i], x)
		}
	}
	return b
}
func (b box) disjoint(c box) bool {
	for i := range 3 {
		if b.lo[i] > c.hi[i] || c.lo[i] > b.hi[i] {
			return true
		}
	}
	return false
}

type branch struct {
	box
	ids  []int
	l, r *branch
}

func tree(boxes []box, ids []int) *branch {
	n := &branch{box: boxes[ids[0]]}
	for _, v := range ids[1:] {
		for k := range 3 {
			n.lo[k] = min(n.lo[k], boxes[v].lo[k])
			n.hi[k] = max(n.hi[k], boxes[v].hi[k])
		}
	}
	if len(ids) <= 8 {
		n.ids = ids
		return n
	}
	axis := 0
	for i := range 3 {
		if n.hi[i]-n.lo[i] > n.hi[axis]-n.lo[axis] {
			axis = i
		}
	}
	sort.Slice(ids, func(i, j int) bool {
		a, b := boxes[ids[i]], boxes[ids[j]]
		x, y := a.lo[axis]+a.hi[axis], b.lo[axis]+b.hi[axis]
		return x < y || x == y && ids[i] < ids[j]
	})
	h := len(ids) / 2
	n.l = tree(boxes, ids[:h])
	n.r = tree(boxes, ids[h:])
	return n
}
func read(file string) ([]Face, error) {
	f, err := os.Open(file)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return nil, err
	}
	var header [84]byte
	if _, err = io.ReadFull(f, header[:]); err != nil {
		return nil, err
	}
	num := int(binary.LittleEndian.Uint32(header[80:]))
	if num <= 0 || num > 1000000 || st.Size() != int64(84+50*num) {
		return nil, fmt.Errorf("expected binary STL of 1..1000000 triangles")
	}
	data, err := io.ReadAll(io.LimitReader(f, int64(50*num)))
	if err != nil || len(data) != 50*num {
		return nil, fmt.Errorf("short STL")
	}
	faces := make([]Face, num)
	for i := range faces {
		for j := range 3 {
			for k := range 3 {
				offset := 50*i + 12 + j*12 + k*4
				x := float64(math.Float32frombits(binary.LittleEndian.Uint32(data[offset:])))
				if math.IsInf(x, 0) || math.IsNaN(x) {
					return nil, fmt.Errorf("nonfinite")
				}
				faces[i][j][k] = x
			}
		}
	}
	return faces, nil
}

type usage struct{ first, count, balance int }

func linkOK(list [][2]int) bool {
	if len(list) < 3 {
		return false
	}
	next := map[int]int{}
	for _, e := range list {
		if _, ok := next[e[0]]; ok {
			return false
		}
		next[e[0]] = e[1]
	}
	start := list[0][0]
	v := start
	for range list {
		w, ok := next[v]
		if !ok {
			return false
		}
		delete(next, v)
		v = w
	}
	return v == start
}
func audit(fs []Face) summary {
	s := summary{Faces: len(fs), Min: fs[0][0], Max: fs[0][0], Kinds: map[string]int{}}
	verts := map[V]int{}
	var links [][][2]int
	seen := map[[3]int]bool{}
	edges := map[[2]int]usage{}
	par := make([]int, len(fs))
	root := func(i int) int {
		for par[i] != i {
			par[i] = par[par[i]]
			i = par[i]
		}
		return i
	}
	boxes := make([]box, len(fs))
	valid := []int{}
	for i, f := range fs {
		var ids [3]int
		par[i] = i
		boxes[i] = bound(f)
		for j, p := range f {
			v, ok := verts[p]
			if !ok {
				v = len(verts)
				verts[p] = v
				links = append(links, nil)
			}
			ids[j] = v
			for k, c := range p {
				s.Min[k] = min(c, s.Min[k])
				s.Max[k] = max(c, s.Max[k])
			}
		}
		for j, a := range ids {
			b, c := ids[(j+1)%3], ids[(j+2)%3]
			links[a] = append(links[a], [2]int{b, c})
			k := [2]int{min(a, b), max(a, b)}
			e := edges[k]
			if e.count == 0 {
				e.first = i
			} else {
				par[root(i)] = root(e.first)
			}
			e.count++
			if a < b {
				e.balance++
			} else {
				e.balance--
			}
			edges[k] = e
		}
		sort.Ints(ids[:])
		if seen[ids] {
			s.Duplicate++
		}
		seen[ids] = true
		n := normal(f)
		area := math.Sqrt(dot(n, n)) * .5
		s.Area += area
		if area == 0 {
			s.Degenerate++
			continue
		}
		valid = append(valid, i)
		s.SignedVolume += dot(minus(f[0], fs[0][0]), n) / 6
	}
	for i := range par {
		if root(i) == i {
			s.Components++
		}
	}
	for _, e := range edges {
		if e.count == 1 {
			s.Boundary++
		} else if e.count != 2 {
			s.NonManifold++
		} else if e.balance != 0 {
			s.Winding++
		}
	}
	for _, l := range links {
		if !linkOK(l) {
			s.FanErrors++
		}
	}
	s.Vertices = len(verts)
	s.Edges = len(edges)
	s.Euler = s.Vertices - s.Edges + s.Faces
	s.Span = minus(s.Max, s.Min)
	if len(valid) == 0 {
		return s
	}
	top := tree(boxes, valid)
	for _, i := range valid {
		var visit func(n *branch)
		visit = func(n *branch) {
			if boxes[i].disjoint(n.box) {
				return
			}
			if n.l != nil {
				visit(n.l)
				visit(n.r)
				return
			}
			for _, j := range n.ids {
				if j <= i || boxes[i].disjoint(boxes[j]) {
					continue
				}
				if why := conflict(fs[i], fs[j]); why != "" {
					s.Conflicts++
					s.Kinds[why]++
					if len(s.Examples) < 12 {
						s.Examples = append(s.Examples, [2]int{i, j})
					}
				}
			}
		}
		visit(top)
	}
	return s
}
func main() {
	if len(os.Args) > 1 && os.Args[1] == "view" {
		views(os.Args[2:])
		return
	}
	enc := json.NewEncoder(os.Stdout)
	load := func(path string) []Face {
		x, err := read(path)
		if err != nil {
			panic(err)
		}
		return x
	}
	if len(os.Args) == 4 && os.Args[1] == "compare" {
		a, b := load(os.Args[2]), load(os.Args[3])
		row := distances{filepath.Base(os.Args[2]), filepath.Base(os.Args[3]), sampleTree(a, b, nil, index(b)), sampleTree(b, a, nil, index(a))}
		if err := enc.Encode(row); err != nil {
			panic(err)
		}
		return
	}
	if len(os.Args) == 5 && os.Args[1] == "sites" {
		if err := enc.Encode(sites(load(os.Args[2]), load(os.Args[3]), load(os.Args[4]))); err != nil {
			panic(err)
		}
		return
	}
	for _, file := range os.Args[1:] {
		faces, e := read(file)
		if e != nil {
			panic(e)
		}
		report := audit(faces)
		report.File = filepath.Base(file)
		if e = enc.Encode(report); e != nil {
			panic(e)
		}
	}
}

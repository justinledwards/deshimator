package main

import (
	s "deshimator/solver"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"time"
)

type row struct {
	Name                                                                   string
	Source, Output                                                         s.Topology
	MeasuredLoops, OutputLoops, SourceBadBoundary, OutputBadBoundary       int
	SourcePinches, SourceWinding, Pinches, Winding, Crossings              int
	Forward, Reverse, HighCurvature, Local, MaxForward, MaxReverse, Bounds float64
	DimensionReport                                                        s.DimensionReport
	GeometryPass                                                           bool
	EvaluationMS                                                           float64
}

func weld(q s.Scan, tr s.CoordinateTransform) s.Scan {
	p := s.Scan{}
	rem := make([]int, len(q.Position)/3)
	v := map[s.Vec]int{}
	for i := range rem {
		a := s.Vec{q.Position[i*3], q.Position[i*3+1], q.Position[i*3+2]}
		j, ok := v[a]
		if !ok {
			j = len(p.Position) / 3
			v[a] = j
			for k := 0; k < 3; k++ {
				p.Position = append(p.Position, (a[k]-tr.Center[k])/tr.Scale)
			}
		}
		rem[i] = j
	}
	for _, i := range q.Index {
		p.Index = append(p.Index, rem[i])
	}
	return p
}
func boundary(idx []int) (loops, bad int) {
	type edge [2]int
	edges := map[edge]int{}
	for i := 0; i < len(idx); i += 3 {
		for j := 0; j < 3; j++ {
			a, b := idx[i+j], idx[i+(j+1)%3]
			if a > b {
				a, b = b, a
			}
			edges[edge{a, b}]++
		}
	}
	adj := map[int][]int{}
	for e, n := range edges {
		if n == 1 {
			adj[e[0]] = append(adj[e[0]], e[1])
			adj[e[1]] = append(adj[e[1]], e[0])
		}
	}
	seen := map[int]bool{}
	for i, a := range adj {
		if len(a) != 2 {
			bad++
		}
		if seen[i] {
			continue
		}
		stack := []int{i}
		seen[i] = true
		closed := true
		for len(stack) > 0 {
			u := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			if len(adj[u]) != 2 {
				closed = false
			}
			for _, v := range adj[u] {
				if !seen[v] {
					seen[v] = true
					stack = append(stack, v)
				}
			}
		}
		if closed {
			loops++
		}
	}
	return
}
func main() {
	if len(os.Args) < 3 {
		panic("usage: compare source result...")
	}
	q, e := s.LoadScan(os.Args[1], 1)
	if e != nil {
		panic(e)
	}
	src, tr, e := s.Normalize(q)
	if e != nil {
		panic(e)
	}
	ts := s.TopologyOf(src.Position, src.Index)
	sl, sb := boundary(src.Index)
	sp, sw := s.ManifoldFans(src.Index, len(src.Position)/3)
	for _, f := range os.Args[2:] {
		t := time.Now()
		q, e := s.LoadScan(f, 1)
		if e != nil {
			fmt.Fprintln(os.Stderr, f, e)
			continue
		}
		dst := weld(q, tr)
		mesh := s.Mesh{Position: dst.Position, Index: dst.Index}
		d := s.ValidateDetail(src, mesh, 25000)
		v := s.Validate(src, nil, mesh)
		to := s.TopologyOf(dst.Position, dst.Index)
		l, b := boundary(dst.Index)
		dim := s.CompareDimensions(src, mesh, tr, .5/tr.Scale)
		worst := 0.
		for _, k := range d.WorstBins {
			worst = math.Max(worst, k.Stats.P95*tr.Scale)
		}
		r := row{Name: f, Source: ts, Output: to, MeasuredLoops: sl, OutputLoops: l, SourceBadBoundary: sb, OutputBadBoundary: b, SourcePinches: sp, SourceWinding: sw, Pinches: v.Pinched, Winding: v.Winding, Crossings: v.Crossings, Forward: d.Area.P95 * tr.Scale, Reverse: d.ReverseArea.P95 * tr.Scale, HighCurvature: d.HighCurvature.P95 * tr.Scale, Local: worst, MaxForward: d.Area.Max * tr.Scale, MaxReverse: d.ReverseArea.Max * tr.Scale, Bounds: dim.MaxError, DimensionReport: dim, EvaluationMS: float64(time.Since(t)) / 1e6}
		r.GeometryPass = r.Forward <= .5 && r.Reverse <= .5 && r.HighCurvature <= .5 && r.Local <= .5 && dim.Passed && to.Components == ts.Components && to.Euler == ts.Euler && to.NonManifold == 0 && to.Degenerate == 0 && to.DuplicateFaces == 0 && r.Pinches == 0 && r.Winding == 0 && r.Crossings == 0 && l == sl && b == 0
		json.NewEncoder(os.Stdout).Encode(r)
	}
}

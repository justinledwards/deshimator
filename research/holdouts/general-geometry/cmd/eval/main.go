package main

import (
	"bufio"
	s "deshimator/solver"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"time"
)

func weld(q s.Scan, tr s.CoordinateTransform) s.Scan {
	var p s.Scan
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

type E [2]int
type Adj struct {
	fs  []int
	dir []bool
}

func islands(idx []int, strict bool) int {
	n := len(idx) / 3
	p := make([]int, n)
	for i := range p {
		p[i] = i
	}
	root := func(i int) int {
		for p[i] != i {
			p[i] = p[p[i]]
			i = p[i]
		}
		return i
	}
	table := map[E]*Adj{}
	for i := 0; i < len(idx); i += 3 {
		for j := 0; j < 3; j++ {
			a, b := idx[i+j], idx[i+(j+1)%3]
			dir := a < b
			if a > b {
				a, b = b, a
			}
			k := E{a, b}
			z := table[k]
			if z == nil {
				z = &Adj{}
				table[k] = z
			}
			z.fs = append(z.fs, i/3)
			z.dir = append(z.dir, dir)
		}
	}
	for _, z := range table {
		if strict && (len(z.fs) != 2 || z.dir[0] == z.dir[1]) {
			continue
		}
		for j := 1; j < len(z.fs); j++ {
			p[root(z.fs[j])] = root(z.fs[0])
		}
	}
	seen := map[int]bool{}
	for i := range p {
		seen[root(i)] = true
	}
	return len(seen)
}

type Row struct {
	Name                                                                                                                               string
	Input, Output                                                                                                                      s.Topology
	InputEdgeIslands, InputManifoldIslands, OutputEdgeIslands, OutputManifoldIslands                                                   int
	InputFans, InputWinding, InputCrossings, OutputFans, OutputWinding, OutputCrossings                                                int
	InputValid, OutputValid, ComponentCountPreserved, EulerPreserved, BoundaryKindPreserved, ComparableTopology, FitPass, GeometryPass bool
	Goal, Area, Reverse, High, Local, Bounds, VolumeEquivalent                                                                         float64
	Dim                                                                                                                                s.DimensionReport
	Vol                                                                                                                                s.VolumeReport
	EvalMS                                                                                                                             float64
}

func main() {
	if len(os.Args) < 3 {
		panic("convert input output or compare input result(s)")
	}
	if os.Args[1] == "convert" {
		q, e := s.LoadScan(os.Args[2], 1)
		if e != nil {
			panic(e)
		}
		f, e := os.Create(os.Args[3])
		if e != nil {
			panic(e)
		}
		b := bufio.NewWriterSize(f, 1<<20)
		for i := 0; i < len(q.Position); i += 3 {
			fmt.Fprintf(b, "v %.17g %.17g %.17g\n", q.Position[i], q.Position[i+1], q.Position[i+2])
		}
		for i := 0; i < len(q.Index); i += 3 {
			fmt.Fprintf(b, "f %d %d %d\n", q.Index[i]+1, q.Index[i+1]+1, q.Index[i+2]+1)
		}
		b.Flush()
		f.Close()
		fmt.Println(len(q.Index) / 3)
		return
	}
	q, e := s.LoadScan(os.Args[2], 1)
	if e != nil {
		panic(e)
	}
	src, tr, e := s.Normalize(q)
	if e != nil {
		panic(e)
	}
	top := s.TopologyOf(src.Position, src.Index)
	sf, sw := s.ManifoldFans(src.Index, len(src.Position)/3)
	srcValid := top.NonManifold == 0 && top.Degenerate == 0 && top.DuplicateFaces == 0 && sf == 0 && sw == 0
	crosses := -1
	if srcValid {
		crosses = len(s.CrossingLocations(src.Position, src.Index))
		srcValid = crosses == 0
	}
	ie, im := islands(src.Index, false), islands(src.Index, true)
	goal := .00277 * s.IntrinsicExtent(src)
	for _, f := range os.Args[3:] {
		t := time.Now()
		m, e := s.LoadScan(f, 1)
		if e != nil {
			fmt.Fprintln(os.Stderr, f, e)
			continue
		}
		dst := weld(m, tr)
		mesh := s.Mesh{Position: dst.Position, Index: dst.Index}
		o := s.TopologyOf(dst.Position, dst.Index)
		v := s.Validate(src, nil, mesh)
		d := s.ValidateDetail(src, mesh, 25000)
		local := 0.
		for _, b := range d.WorstBins {
			local = math.Max(local, b.Stats.P95)
		}
		dim := s.CompareDimensions(src, mesh, tr, goal)
		vol := s.CompareVolume(src, mesh, top, o, sf, sw, v.Pinched, v.Winding, max(0, crosses)+v.Crossings, tr, goal)
		r := Row{Name: f, Input: top, Output: o, InputEdgeIslands: ie, InputManifoldIslands: im, OutputEdgeIslands: islands(dst.Index, false), OutputManifoldIslands: islands(dst.Index, true), InputFans: sf, InputWinding: sw, InputCrossings: crosses, OutputFans: v.Pinched, OutputWinding: v.Winding, OutputCrossings: v.Crossings, InputValid: srcValid, OutputValid: o.NonManifold == 0 && o.Degenerate == 0 && o.DuplicateFaces == 0 && v.Pinched == 0 && v.Winding == 0 && v.Crossings == 0, ComponentCountPreserved: top.Components == o.Components, EulerPreserved: top.Euler == o.Euler, BoundaryKindPreserved: (top.Boundary == 0) == (o.Boundary == 0), Goal: goal * tr.Scale, Area: d.Area.P95 * tr.Scale, Reverse: d.ReverseArea.P95 * tr.Scale, High: d.HighCurvature.P95 * tr.Scale, Local: local * tr.Scale, Bounds: dim.MaxError, VolumeEquivalent: vol.EquivalentDisplacement, Dim: dim, Vol: vol, EvalMS: float64(time.Since(t)) / 1e6}
		r.ComparableTopology = r.InputValid && r.OutputValid && r.ComponentCountPreserved && r.EulerPreserved && r.BoundaryKindPreserved
		r.FitPass = r.Area <= r.Goal && r.Reverse <= r.Goal && r.High <= r.Goal && r.Local <= r.Goal && dim.Passed && (!vol.Applicable || vol.Passed)
		r.GeometryPass = r.ComparableTopology && r.FitPass
		json.NewEncoder(os.Stdout).Encode(r)
	}
}

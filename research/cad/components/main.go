// Command components partitions binary STL records on exact shared edges.
// It does not weld with an epsilon, move parts, repair geometry, or union solids.
package main

import (
	"deshimator/research/cad/connectivity"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
)

type vertex [3]uint32
type component struct {
	File      string  `json:"file"`
	Triangles int     `json:"triangles"`
	Area      float64 `json:"area"`
}

func tri(data []byte, i int) ([3]vertex, error) {
	var v [3]vertex
	for j := range v {
		for k := range v[j] {
			x := binary.LittleEndian.Uint32(data[84+50*i+12+12*j+4*k:])
			if x == 0x80000000 {
				x = 0
			}
			n := float64(math.Float32frombits(x))
			if math.IsNaN(n) || math.IsInf(n, 0) {
				return v, errors.New("nonfinite STL coordinate")
			}
			v[j][k] = x
		}
	}
	return v, nil
}
func area(v [3]vertex) float64 {
	var a, b [3]float64
	for k := 0; k < 3; k++ {
		a[k] = float64(math.Float32frombits(v[1][k])) - float64(math.Float32frombits(v[0][k]))
		b[k] = float64(math.Float32frombits(v[2][k])) - float64(math.Float32frombits(v[0][k]))
	}
	return .5 * math.Hypot(math.Hypot(a[1]*b[2]-a[2]*b[1], a[2]*b[0]-a[0]*b[2]), a[0]*b[1]-a[1]*b[0])
}
func split(data []byte, out string) ([]component, error) {
	if len(data) < 84 {
		return nil, errors.New("truncated STL")
	}
	n := int(binary.LittleEndian.Uint32(data[80:84]))
	if n < 1 || n > (len(data)-84)/50 || len(data) != 84+50*n {
		return nil, errors.New("not a nonempty binary STL")
	}
	idx := make([]int, 0, 3*n)
	labels := map[vertex]int{}
	areas := make([]float64, n)
	for i := 0; i < n; i++ {
		v, err := tri(data, i)
		if err != nil {
			return nil, err
		}
		areas[i] = area(v)
		for _, p := range v {
			id, ok := labels[p]
			if !ok {
				id = len(labels)
				labels[p] = id
			}
			idx = append(idx, id)
		}
	}
	g := connectivity.Analyze(idx).Groups
	if len(g) > 1 {
		if err := os.MkdirAll(out, 0755); err != nil {
			return nil, err
		}
	}
	rows := make([]component, 0, len(g))
	for i, v := range g {
		c := component{Triangles: len(v)}
		for _, t := range v {
			c.Area += areas[t]
		}
		if len(g) > 1 {
			c.File = fmt.Sprintf("part-%04d.stl", i)
			b := make([]byte, 84, 84+50*len(v))
			copy(b, data[:80])
			binary.LittleEndian.PutUint32(b[80:], uint32(len(v)))
			for _, t := range v {
				b = append(b, data[84+50*t:84+50*(t+1)]...)
			}
			if err := os.WriteFile(filepath.Join(out, c.File), b, 0644); err != nil {
				return nil, err
			}
		}
		rows = append(rows, c)
	}
	return rows, nil
}
func run() error {
	if len(os.Args) != 3 {
		return errors.New("usage: components SOURCE.stl OUT")
	}
	data, err := os.ReadFile(os.Args[1])
	if err != nil {
		return err
	}
	r, err := split(data, os.Args[2])
	if err != nil {
		return err
	}
	return json.NewEncoder(os.Stdout).Encode(r)
}
func main() {
	if e := run(); e != nil {
		fmt.Fprintln(os.Stderr, e)
		os.Exit(1)
	}
}

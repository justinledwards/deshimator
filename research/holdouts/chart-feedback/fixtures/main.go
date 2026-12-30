// Generate small deterministic validation inputs without loading any models.
package main

import (
	"crypto/sha256"
	"deshimator/solver"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
)

type point = solver.Vec
type mesh solver.Scan

func (m *mesh) vertex(p point) int {
	i := len(m.Position) / 3
	m.Position = append(m.Position, p[:]...)
	return i
}
func (m *mesh) face(a, b, c int) { m.Index = append(m.Index, a, b, c) }
func (m *mesh) quad(a, b, c, d int) {
	if (a+d)%3 == 1 {
		m.face(a, b, d)
		m.face(b, c, d)
	} else {
		m.face(a, b, c)
		m.face(a, c, d)
	}
}

func solidBox(lo, hi point) mesh {
	s, _ := solver.Demo("cube")
	for i, x := range s.Position {
		if x > 0 {
			s.Position[i] = hi[i%3]
		} else {
			s.Position[i] = lo[i%3]
		}
	}
	return mesh(s)
}
func merge(a, b mesh, reverse bool) mesh {
	n := len(a.Position) / 3
	a.Position = append(a.Position, b.Position...)
	for i := 0; i < len(b.Index); i += 3 {
		x, y, z := b.Index[i], b.Index[i+1], b.Index[i+2]
		if reverse {
			y, z = z, y
		}
		a.face(x+n, y+n, z+n)
	}
	return a
}
func orient(m mesh, angles point, scale float64) mesh {
	f := solver.MakeSectionFrame(angles)
	for i := 0; i < len(m.Position); i += 3 {
		v := point(m.Position[i : i+3])
		for k := range 3 {
			m.Position[i+k] = scale * (v[0]*f[k][0] + v[1]*f[k][1] + v[2]*f[k][2] + point{1.45, -2.13, .28}[k])
		}
	}
	return m
}

// A drafted outer wall and an eccentric cylindrical bore, without a
// common revolution axis. The two rings use different angle origins.
func collar() mesh {
	const n = 192
	var m mesh
	for k := range 2 {
		for j := range 2 {
			for i := range n {
				a := 2*math.Pi*float64(i)/n + .09*float64(j)
				r := 10. + 2.8*float64(k)
				if j == 1 {
					r = 2.6
				}
				m.vertex(point{r*math.Cos(a) + float64(j)*3.6, r*math.Sin(a) - float64(j), 4.75 * float64(k)})
			}
		}
	}
	for i := range n {
		j := (i + 1) % n
		a, b, c, d := i, j, i+2*n, j+2*n
		p, q, r, s := n+i, n+j, 3*n+i, 3*n+j
		m.quad(a, b, d, c)
		m.quad(p, r, s, q)
		m.quad(a, p, q, b)
		m.quad(c, d, s, r)
	}
	return m
}

// A rectangular saddle with nonuniform sampling, vertical transition
// walls and a planar floor. The open control removes floor and sides.
func saddle(open bool) mesh {
	var m mesh
	const nx = 57
	const ny = 41
	for j := 0; j <= ny; j++ {
		for i := 0; i <= nx; i++ {
			x, y := 2*math.Pow(float64(i)/nx, 1.35)-1, 2*float64(j)/ny-1
			m.vertex(point{x, .73 * y, .21*x*x - .18*y*y + .02*math.Sin(5*x*y)})
		}
	}
	var rim []int
	for j := 0; j < ny; j++ {
		for i := 0; i < nx; i++ {
			a := j*(nx+1) + i
			b := a + nx + 1
			m.quad(a, a+1, b+1, b)
		}
	}
	if open {
		return m
	}
	for i := 0; i < nx; i++ {
		rim = append(rim, i)
	}
	for j := 0; j < ny; j++ {
		rim = append(rim, j*(nx+1)+nx)
	}
	for i := nx; i > 0; i-- {
		rim = append(rim, ny*(nx+1)+i)
	}
	for j := ny; j > 0; j-- {
		rim = append(rim, j*(nx+1))
	}
	var lower []int
	center := m.vertex(point{0, 0, -.4})
	for _, i := range rim {
		lower = append(lower, m.vertex(point{m.Position[3*i], m.Position[3*i+1], -.4}))
	}
	for i, a := range rim {
		j := (i + 1) % len(rim)
		m.quad(a, lower[i], lower[j], rim[j])
		m.face(lower[j], lower[i], center)
	}
	return m
}

// A laterally wandering, asymmetric loft with a central depression and
// two shoulder lobes. End rings close to distinct poles.
func shoulderLoft(n, h int) mesh {
	var m mesh
	top := m.vertex(point{0, 0, 1.5})
	for i := 1; i < h; i++ {
		a := math.Pi * float64(i) / float64(h)
		z := math.Cos(a)
		for j := range n {
			b := 2 * math.Pi * float64(j) / float64(n)
			x := math.Sin(b) + .18*math.Sin(4*z)
			band := .08*math.Exp(-32*(x-.24)*(x-.24)) - .14*math.Exp(-40*x*x) + .067*math.Exp(-31*(x+.24)*(x+.24))
			r := math.Sin(a) * (1 + band*(1+math.Cos(b))*.5 + .05*math.Cos(3*b+a)*math.Sin(a))
			m.vertex(point{.72*r*math.Cos(b) + .18*math.Sin(3*a), r * math.Sin(b), 1.5 * z})
		}
	}
	end := m.vertex(point{0, 0, -1.5})
	for j := range n {
		a, b := 1+j, 1+(j+1)%n
		m.face(top, a, b)
		for i := 0; i < h-2; i++ {
			m.quad(a, a+n, b+n, b)
			a += n
			b += n
		}
		m.face(a, end, b)
	}
	return m
}

// Affine shear produces a non-orthogonal, non-box solid with a tiny
// thickness relative to its span, independently of world coordinates.
func skew() mesh {
	m := solidBox(point{-1, -.6, -.0011}, point{1, .6, .0011})
	for i := 0; i < len(m.Position); i += 3 {
		m.Position[i] += .3*m.Position[i+1] + .4*m.Position[i+2]
	}
	return m
}
func main() {
	if len(os.Args) != 2 {
		panic("output directory required")
	}
	dir := os.Args[1]
	if e := os.MkdirAll(dir, 0755); e != nil {
		panic(e)
	}
	type item struct{ ID, Path, SHA256 string }
	var rows []item
	write := func(name string, m mesh, angles point, scale float64) {
		b, e := json.Marshal(orient(m, angles, scale))
		if e != nil {
			panic(e)
		}
		path := filepath.Join(dir, name+".json")
		if e = os.WriteFile(path, b, 0644); e != nil {
			panic(e)
		}
		rows = append(rows, item{name, path, fmt.Sprintf("%x", sha256.Sum256(b))})
	}
	write("eccentric-draft", collar(), point{13.24, 28.61, -62.2}, 72)
	write("skew-foil", skew(), point{-34, 52, 21}, .003)
	write("saddle-floor", saddle(false), point{25, -17, 29}, .41)
	write("shoulder-loft", shoulderLoft(127, 69), point{64, 3.2, 109}, 315)
	write("shoulder-coarse", shoulderLoft(41, 27), point{31, -61, 23}, .051)
	outer := func() mesh { return solidBox(point{-2, -2, -2}, point{2, 2, 2}) }
	inner := func() mesh { return solidBox(point{-1, -.8, -.5}, point{.4, 1, 1.6}) }
	write("offset-cavity", merge(outer(), inner(), true), point{58, 31, -35}, 2.7)
	write("overlapping-bounds", merge(outer(), solidBox(point{2.08, -1, -1}, point{2.5, 1, 1}), false), point{11, -49, 26}, 51)
	write("open-saddle", saddle(true), point{8, 14, 63}, 2)
	write("outward-nested", merge(outer(), inner(), false), point{-3, 69, 45}, 1)
	write("piercing-blocks", merge(outer(), solidBox(point{1.68, -3, -.47}, point{2.2, 3, .52}), false), point{.2, 68, 12}, 1)
	write("point-contact", merge(outer(), solidBox(point{2, 2, 2}, point{2.2, 2.65, 3}), false), point{9, 14, 49}, 1)
	write("edge-contact", merge(outer(), solidBox(point{2, 2, -2}, point{2.2, 2.65, 2}), false), point{40, -25, 8}, 1)
	if e := json.NewEncoder(os.Stdout).Encode(rows); e != nil {
		panic(e)
	}
}

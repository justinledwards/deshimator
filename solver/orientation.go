package solver

import "math"

type SectionFrame [3]Vec

func MakeSectionFrame(a Vec) SectionFrame {
	f := SectionFrame{{1, 0, 0}, {0, 1, 0}, {0, 0, 1}}
	for k, deg := range a {
		r := deg * math.Pi / 180
		cs, sn := math.Cos(r), math.Sin(r)
		i, j := (k+1)%3, (k+2)%3
		for q, v := range f {
			v[i], v[j] = cs*v[i]-sn*v[j], sn*v[i]+cs*v[j]
			f[q] = v
		}
	}
	return f
}
func (f SectionFrame) to(v Vec) Vec { return Vec{dot(v, f[0]), dot(v, f[1]), dot(v, f[2])} }
func (f SectionFrame) back(v Vec) Vec {
	var p Vec
	for i := 0; i < 3; i++ {
		p = add(p, mul(f[i], v[i]))
	}
	return p
}
func MeasureOriented(s Scan, spacing, tol float64, angles Vec) (Recipe, []Vec, error) {
	if angles == (Vec{}) {
		return MeasureSurfacePrecision(s, spacing, 110, tol)
	}
	f := MakeSectionFrame(angles)
	q := Scan{Index: s.Index, Position: make([]float64, len(s.Position))}
	lo, hi := Vec{math.Inf(1), math.Inf(1), math.Inf(1)}, Vec{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for i := 0; i < len(s.Position); i += 3 {
		v := Vec(s.Position[i : i+3])
		for j, x := range v {
			lo[j] = min(lo[j], x)
			hi[j] = max(hi[j], x)
		}
		p := f.to(v)
		copy(q.Position[i:], p[:])
	}
	if len(s.Normals) == len(s.Position) {
		q.Normals = make([]float64, len(s.Normals))
		for i := 0; i < len(s.Normals); i += 3 {
			p := f.to(Vec(s.Normals[i : i+3]))
			copy(q.Normals[i:], p[:])
		}
	}
	r, held, e := MeasureSurfacePrecision(q, spacing, 180, tol)
	if e != nil {
		return r, held, e
	}
	r.Lo, r.Hi = lo, hi
	for i := range r.Curves {
		c := &r.Curves[i]
		for j, p := range c.Controls {
			c.Controls[j] = f.back(p)
		}
		for j, n := range c.Normals {
			c.Normals[j] = f.back(n)
		}
	}
	for i, p := range held {
		held[i] = f.back(p)
	}
	return r, held, nil
}

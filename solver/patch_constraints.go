package solver

import (
	"fmt"
	"math"
	"sort"
)

// A joint constraint is a compact analytic region and a bitset of
// eligible neighbors. No source face numbers or input connectivity survive.
type jointConstraint struct {
	Kind                 string
	Origin, Axis         Vec
	Radius, Slope, Minor float64
	Inward               bool
	Bounds               Box
	Neighbors            uint16
}

func (j jointConstraint) fit() SurfaceFit {
	return SurfaceFit{Kind: j.Kind, Origin: j.Origin, Axis: j.Axis, Radius: j.Radius, Slope: j.Slope, Minor: j.Minor}
}
func (j jointConstraint) valid(n int) bool {
	if j.Kind != "plane" && j.Kind != "cylinder" && j.Kind != "cone" && j.Kind != "sphere" && j.Kind != "torus" {
		return false
	}
	for i := range 3 {
		if !finite(j.Bounds.Lo[i]) || !finite(j.Bounds.Hi[i]) || j.Bounds.Lo[i] < -51 || j.Bounds.Hi[i] > 51 || j.Bounds.Lo[i] > j.Bounds.Hi[i] || !finite(j.Origin[i]) || math.Abs(j.Origin[i]) > 300 || !finite(j.Axis[i]) {
			return false
		}
	}
	if j.Kind == "sphere" {
		if j.Axis != (Vec{}) {
			return false
		}
	} else if math.Abs(norm(j.Axis)-1) > 1e-6 {
		return false
	}
	return j.Neighbors>>n == 0 && finite(j.Radius) && j.Radius >= 0 && j.Radius <= 300 && finite(j.Minor) && j.Minor >= 0 && j.Minor <= 300 && finite(j.Slope) && math.Abs(j.Slope) <= 10 && (j.Kind == "plane" || j.Radius > 0)
}

func (g PatchGraph) constraints() []jointConstraint {
	var ids []int
	for i, p := range g.Regions {
		if p.Model == "unresolved" || p.AreaFraction < .002 || p.Faces < 2 {
			continue
		}
		f := p.Hypotheses[0]
		if f.Kind == "plane" && f.MaxError > .005 {
			continue
		}
		if f.Coverage < .99999 || f.MaxError > .1 {
			continue
		}
		ids = append(ids, i)
	}
	sort.SliceStable(ids, func(i, j int) bool { return g.Regions[ids[i]].AreaFraction > g.Regions[ids[j]].AreaFraction })
	var out []jointConstraint
	labels := map[int]int{}
	for _, id := range ids {
		p := g.Regions[id]
		f := p.Hypotheses[0]
		q := jointConstraint{f.Kind, f.Origin, f.Axis, f.Radius, f.Slope, f.Minor, f.NormalAgreement < 0, p.Bounds, 0}
		if !q.valid(16) {
			continue
		}
		labels[id] = len(out)
		out = append(out, q)
		if len(out) == 16 {
			break
		}
	}
	for _, s := range g.Seams {
		a, ok := labels[s.Regions[0]]
		b, ok2 := labels[s.Regions[1]]
		if !ok || !ok2 || a == b || math.Abs(s.MeanNormalDot) > .9 || s.Curve == "unresolved" {
			continue
		}
		out[a].Neighbors |= 1 << b
		out[b].Neighbors |= 1 << a
	}
	return out
}

// Fit a common vertex with regularized point-to-tangent residuals. Only
// physically adjacent fitted parents may participate together. Partial
// displacement leaves distinct lattice rows on either side of sharp edges.
func projectJoints(m Mesh, constraints []jointConstraint, step float64) (Mesh, int, int) {
	if len(constraints) == 0 {
		return m, 0, 0
	}
	out := m
	out.Position = append([]float64(nil), m.Position...)
	normals := make([]Vec, len(m.Position)/3)
	for i := 0; i < len(m.Index); i += 3 {
		ix := m.Index[i : i+3]
		a, b, c := patchPoint(m.Position, ix[0]), patchPoint(m.Position, ix[1]), patchPoint(m.Position, ix[2])
		n := cross(sub(b, a), sub(c, a))
		for _, k := range ix {
			normals[k] = add(normals[k], n)
		}
	}
	moved, joint := 0, 0
	for i, n := range normals {
		p := patchPoint(m.Position, i)
		n = unit(n)
		var ns [16]Vec
		var err [16]float64
		best := -1
		weight := 0.
		for id, j := range constraints {
			if boxDistance(p, j.Bounds) > .36*step*step {
				continue
			}
			v, d := j.fit().residual(p)
			if j.Inward {
				v, d = -v, mul(d, -1)
			}
			a := dot(d, n)
			if a < .24 || math.Abs(v) > .56*step {
				continue
			}
			ns[id], err[id] = d, v
			if s := a - .35*math.Abs(v)/step; s > weight {
				best, weight = id, s
			}
		}
		if best < 0 {
			continue
		}
		mask := uint16(1) << best
		for k, j := range constraints {
			if ns[k] != (Vec{}) && j.Neighbors&mask == mask {
				mask |= 1 << k
			}
		}
		mixed := mask&(mask-1) != 0
		if !mixed && dot(ns[best], n) < .82 {
			continue
		}
		var rows [3]Vec
		var rhs Vec
		for k := range 3 {
			rows[k][k] = .25
		}
		for k := range constraints {
			if mask&(1<<k) == 0 {
				continue
			}
			for a := range 3 {
				rows[a] = add(rows[a], mul(ns[k], ns[k][a]))
			}
			rhs = sub(rhs, mul(ns[k], err[k]))
		}
		delta := solveSymmetric3(rows[0], rows[1], rows[2], rhs)
		if l := norm(delta); l > .42*step {
			delta = mul(delta, .42*step/l)
		}
		if mixed {
			joint++
		}
		moved++
		q := add(p, delta)
		copy(out.Position[3*i:], q[:])
	}
	return out, moved, joint
}
func solveSymmetric3(x, y, z, rhs Vec) Vec {
	r := cross(y, z)
	det := dot(x, r)
	if det <= 0 {
		return Vec{}
	}
	return mul(Vec{dot(r, rhs), dot(cross(z, x), rhs), dot(cross(x, y), rhs)}, 1/det)
}

// Correct only the outer band of a drifting envelope. The support bound
// keeps each one-dimensional map strictly monotone, even for thin parts.
func matchEnvelope(m Mesh, r Recipe, step float64) (Mesh, error) {
	lo, hi, ok := referencedBounds(m.Position, m.Index)
	if !ok {
		return m, fmt.Errorf("empty envelope")
	}
	var width Vec
	for k := range 3 {
		width[k] = min(4*step, (hi[k]-lo[k])*.45)
		if width[k] <= 0 || max(math.Abs(r.Lo[k]-lo[k]), math.Abs(r.Hi[k]-hi[k])) > min(.45*width[k], step) {
			return m, fmt.Errorf("envelope correction exceeds a bounded monotone displacement")
		}
	}
	out := m
	out.Position = append([]float64(nil), m.Position...)
	for i, x := range m.Position {
		k := i % 3
		w := func(t float64) float64 { t = max(0, min(1, 1-t/width[k])); return t * t * (3 - 2*t) }
		out.Position[i] += w(x-lo[k])*(r.Lo[k]-lo[k]) + w(hi[k]-x)*(r.Hi[k]-hi[k])
	}
	return out, nil
}

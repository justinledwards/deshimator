package solver

import "math"

// QuantizeRecipe stores control positions as integer multiples of 1/scale
// mm, unit normal controls as 1/normalScale. It never stores source triangles.
func QuantizeRecipe(r Recipe, scale, normalScale float64) Recipe {
	out := r
	out.Scale = scale
	out.NormalScale = normalScale
	out.Curves = make([]Curve, len(r.Curves))
	for i, c := range r.Curves {
		q := c
		q.Controls = make([]Vec, len(c.Controls))
		q.Normals = make([]Vec, len(c.Normals))
		for j, p := range c.Controls {
			n := c.Normals[j]
			for k := 0; k < 3; k++ {
				if r.Scale != 0 {
					p[k] /= r.Scale
					n[k] /= r.NormalScale
				}
				q.Controls[j][k] = math.Round(p[k] * scale)
				q.Normals[j][k] = math.Round(n[k] * normalScale)
			}
		}
		out.Curves[i] = q
	}
	return out
}

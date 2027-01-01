package solve

import (
	"deshimator/research/holdouts/source-detail-bench/qa/audit"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
)

// Signed distances at visible points of the serialized triangles. All
// panels share the same framing, reference BVH and logarithmic scale.
// Closest-face orientation is local evidence, not an inside/outside test.
func signedViews(dir string, stock, before, after *mesh, f frame, goal float64) error {
	const w, h = 760, 520
	img := image.NewRGBA(image.Rect(0, 0, 2*w, 2*h))
	tree := stock.Tree()
	for row, view := range []V{mul(f.v, -1), unit(add(add(mul(f.u, .52), mul(f.v, -1)), mul(f.n, .48)))} {
		right := unit(cross(f.n, view))
		up := unit(cross(view, right))
		lo, hi := V{math.Inf(1), math.Inf(1), 0}, V{math.Inf(-1), math.Inf(-1), 0}
		for i := range len(stock.Pos) / 3 {
			v := point(stock, i)
			for j, d := range [2]V{right, up} {
				lo[j] = min(lo[j], dot(v, d))
				hi[j] = max(hi[j], dot(v, d))
			}
		}
		scale := min(.94*w/(hi[0]-lo[0]), .94*h/(hi[1]-lo[1]))
		cx, cy := (lo[0]+hi[0])/2, (lo[1]+hi[1])/2
		for col, m := range []*mesh{before, after} {
			depth := make([]float64, w*h)
			shade := make([]float64, w*h)
			for i := range depth {
				depth[i] = math.Inf(-1)
			}
			project := func(p V) V { return V{w*.5 + (dot(p, right)-cx)*scale, h*.5 - (dot(p, up)-cy)*scale, dot(p, view)} }
			for i := range m.Triangles {
				a, b, c := m.Triangle(i)
				A, B, C := project(V(a)), project(V(b)), project(V(c))
				u, v := sub(B, A), sub(C, A)
				den := u[0]*v[1] - u[1]*v[0]
				if math.Abs(den) < 1e-10 {
					continue
				}
				for y := max(0, int(min(A[1], B[1], C[1]))); y <= min(h-1, int(max(A[1], B[1], C[1]))); y++ {
					for x := max(0, int(min(A[0], B[0], C[0]))); x <= min(w-1, int(max(A[0], B[0], C[0]))); x++ {
						dx, dy := float64(x)+.5-A[0], float64(y)+.5-A[1]
						s, t := (dx*v[1]-dy*v[0])/den, (dy*u[0]-dx*u[1])/den
						if s < 0 || t < 0 || s+t > 1 {
							continue
						}
						z := A[2] + s*u[2] + t*v[2]
						idx := y*w + x
						if z <= depth[idx] {
							continue
						}
						depth[idx] = z
						shade[idx] = .72 + .28*max(0, dot(V(m.Normals[i]), unit(add(view, mul(up, .65)))))
					}
				}
			}
			for i, z := range depth {
				x, y := i%w, i/w
				colr := color.RGBA{12, 25, 41, 255}
				if !math.IsInf(z, 0) {
					p := add(add(mul(right, cx+(float64(x)+.5-w*.5)/scale), mul(up, cy+(h*.5-float64(y)-.5)/scale)), mul(view, z))
					d, j, q := tree.Nearest(audit.V(p))
					signed := dot(sub(p, V(q)), V(stock.Normals[j]))
					hue := V{255, 78, 71}
					if signed < 0 {
						hue = V{25, 198, 255}
					}
					if math.Abs(signed) < .4*d {
						hue = V{195, 95, 255}
					}
					t := min(1, math.Log1p(d/goal)/math.Log(33))
					light := shade[i]
					ch := func(c float64) uint8 { return uint8(light * (220*(1-t) + c*t)) }
					colr = color.RGBA{ch(hue[0]), ch(hue[1]), ch(hue[2]), 255}
				}
				img.SetRGBA(col*w+x, row*h+y, colr)
			}
		}
	}
	file, e := os.Create(filepath.Join(dir, "signed.png"))
	if e != nil {
		return e
	}
	defer file.Close()
	return png.Encode(file, img)
}

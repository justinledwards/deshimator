package solver

// SurfaceProbe reuses the thickness BVH for bounded directional measurements.
// It is immutable after construction and safe to use from concurrent queries.
type SurfaceProbe struct{ t *tree }

// ProbeSurface takes a mesh with validated, exact-position indexed vertices.
func ProbeSurface(pos []float64, idx []int) SurfaceProbe { return SurfaceProbe{makeTree(pos, idx)} }

// First returns distance along the unit ray, plus face index or -1 on a miss.
func (s SurfaceProbe) First(p, d Vec, limit, eps float64) (float64, int) {
	best, hit := limit, -1
	var visit func(*node)
	visit = func(n *node) {
		if n == nil || !rayThicknessBox(p, d, n.box, best, eps) {
			return
		}
		if n.left != nil {
			visit(n.left)
			visit(n.right)
			return
		}
		for _, j := range n.triangles {
			dist := rayThicknessTriangle(p, d, s.t.t[j], eps)
			if dist < best || dist == best && j < hit {
				best, hit = dist, j
			}
		}
	}
	visit(s.t.root)
	return best, hit
}

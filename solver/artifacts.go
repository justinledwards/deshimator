package solver

// RemoveIsolatedDoubleFaces removes only two exactly coincident triangles
// of opposite winding whose three vertices have no other incident faces.
// This zero-volume shell is a numerical artifact, not a valid closed
// manifold component. No nonzero-area valid component is pruned.
func RemoveIsolatedDoubleFaces(m Mesh) Mesh {
	if m.Triangles < 2 {
		return m
	}
	type faceKey [3]int
	key := func(f [3]int) faceKey {
		a, b, c := f[0], f[1], f[2]
		if a > b {
			a, b = b, a
		}
		if b > c {
			b, c = c, b
		}
		if a > b {
			a, b = b, a
		}
		return faceKey{a, b, c}
	}
	inc := make([]int, m.Vertices)
	faces := make([][3]int, m.Triangles)
	for i := range faces {
		copy(faces[i][:], m.Index[3*i:3*i+3])
		for _, v := range faces[i] {
			inc[v]++
		}
	}
	seen := map[faceKey]int{}
	drop := make([]bool, m.Triangles)
	removed := 0
	for i, f := range faces {
		if inc[f[0]] != 2 || inc[f[1]] != 2 || inc[f[2]] != 2 {
			continue
		}
		k := key(f)
		if j, ok := seen[k]; ok {
			g := faces[j]
			opposite := false
			for n := 0; n < 3; n++ {
				if f[0] == g[n] && f[1] == g[(n+2)%3] && f[2] == g[(n+1)%3] {
					opposite = true
				}
			}
			if opposite {
				drop[i], drop[j] = true, true
				removed += 2
			}
		} else {
			seen[k] = i
		}
	}
	if removed == 0 {
		return m
	}
	p := make([]Vec, m.Vertices)
	for i := range p {
		copy(p[i][:], m.Position[3*i:3*i+3])
	}
	out := faces[:0]
	for i, f := range faces {
		if !drop[i] {
			out = append(out, f)
		}
	}
	result := compact(p, out)
	result.Samples = m.Samples
	result.Grid = m.Grid
	result.Collapsed = m.Collapsed
	result.PlanarCollapsed = m.PlanarCollapsed
	result.RollingSlabs = m.RollingSlabs
	result.LatticeBytes = m.LatticeBytes
	result.ArtifactFacesRemoved = m.ArtifactFacesRemoved + removed
	return result
}

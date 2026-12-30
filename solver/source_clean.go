package solver

import "sort"

// CleanSourceSurface removes repeated/duplicate faces and resolves exact
// collinear T-junction triangles by splitting their adjoining long edges.
// No arbitrary hole filling or epsilon welding is performed.
func CleanSourceSurface(s Scan) Scan {
	stageInc(scCleanSource)
	p := func(i int) Vec { return Vec(s.Position[3*i : 3*i+3]) }
	cuts := map[edgeKey][]int{}
	faces := make([][3]int, 0, len(s.Index)/3)
	seen := map[[3]int]bool{}
	for i := 0; i < len(s.Index); i += 3 {
		f := [3]int(s.Index[i : i+3])
		a, b, c := f[0], f[1], f[2]
		if a == b || b == c || c == a {
			continue
		}
		k := f
		sort.Ints(k[:])
		if seen[k] {
			continue
		}
		seen[k] = true
		if norm(cross(sub(p(b), p(a)), sub(p(c), p(a)))) < 1e-7 {
			// Collinear face encodes a short-side/long-side seam. Only use it
			// when the middle point lies essentially exactly on the long edge.
			long := 0
			best := 0.
			for j := 0; j < 3; j++ {
				d := norm(sub(p(f[(j+1)%3]), p(f[j])))
				if d > best {
					best = d
					long = j
				}
			}
			u, v, w := f[long], f[(long+1)%3], f[(long+2)%3]
			e := sub(p(v), p(u))
			t := dot(sub(p(w), p(u)), e) / dot(e, e)
			if t > 0 && t < 1 && norm(sub(p(w), add(p(u), mul(e, t)))) < 1e-8 {
				cuts[edge(u, v)] = addUnique(cuts[edge(u, v)], w)
			}
			continue
		}
		faces = append(faces, f)
	}
	for pass := 0; pass < 32; pass++ {
		changed := false
		next := make([][3]int, 0, len(faces)+len(cuts))
		for _, f := range faces {
			split := false
			for j := 0; j < 3; j++ {
				a, b, c := f[j], f[(j+1)%3], f[(j+2)%3]
				m := cuts[edge(a, b)]
				if len(m) == 0 {
					continue
				}
				mid := append([]int(nil), m...)
				sort.Slice(mid, func(i, j int) bool { return norm(sub(p(mid[i]), p(a))) < norm(sub(p(mid[j]), p(a))) })
				prev := a
				for _, v := range mid {
					if v == c || v == prev || v == b {
						continue
					}
					next = append(next, [3]int{prev, v, c})
					prev = v
				}
				if prev == a {
					continue
				}
				next = append(next, [3]int{prev, b, c})
				changed = true
				split = true
				break
			}
			if !split {
				next = append(next, f)
			}
		}
		faces = next
		if !changed {
			break
		}
	}
	out := Scan{Position: s.Position, Index: make([]int, 0, len(faces)*3)}
	clear(seen)
	for _, f := range faces {
		k := f
		sort.Ints(k[:])
		if seen[k] {
			continue
		}
		seen[k] = true
		if norm(cross(sub(p(f[1]), p(f[0])), sub(p(f[2]), p(f[0])))) < 1e-7 {
			continue
		}
		out.Index = append(out.Index, f[:]...)
	}
	return out
}

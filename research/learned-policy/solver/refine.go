package solver

// RefineForMeasurement splits exact planar source triangles without
// changing the surface. This prevents a 12-triangle box from supplying
// only corner-averaged normals over each entire face. Shared midpoint
// vertices keep the measurement mesh conforming. The original source
// triangles remain the independent validation reference.
func RefineForMeasurement(s Scan, limit float64) Scan {
	if len(s.Index)/3 > 8000 {
		return s
	}
	q := Scan{Position: append([]float64(nil), s.Position...), Index: append([]int(nil), s.Index...)}
	for round := 0; round < 7; round++ {
		longest := 0.
		point := func(i int) Vec { return Vec{q.Position[3*i], q.Position[3*i+1], q.Position[3*i+2]} }
		for i := 0; i < len(q.Index); i += 3 {
			a, b, c := point(q.Index[i]), point(q.Index[i+1]), point(q.Index[i+2])
			longest = max(longest, norm(sub(a, b)), norm(sub(b, c)), norm(sub(c, a)))
		}
		if longest <= limit || len(q.Index)/3*4 > 250000 {
			break
		}
		mids := map[edgeKey]int{}
		mid := func(a, b int) int {
			k := edge(a, b)
			if i, ok := mids[k]; ok {
				return i
			}
			p := mul(add(point(a), point(b)), .5)
			i := len(q.Position) / 3
			mids[k] = i
			q.Position = append(q.Position, p[:]...)
			return i
		}
		next := make([]int, 0, len(q.Index)*4)
		for i := 0; i < len(q.Index); i += 3 {
			a, b, c := q.Index[i], q.Index[i+1], q.Index[i+2]
			ab, bc, ca := mid(a, b), mid(b, c), mid(c, a)
			next = append(next, a, ab, ca, ab, b, bc, ca, bc, c, ab, bc, ca)
		}
		q.Index = next
	}
	return q
}

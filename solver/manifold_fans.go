package solver

// ManifoldFans detects disconnected vertex fans and inconsistent directed
// shared-edge winding (which edge counts alone cannot detect).
func ManifoldFans(idx []int, vertices int) (fans, winding int) {
	type entry struct {
		a, b  int
		count int
	}
	edges := make(map[edgeKey]entry, len(idx))
	parent := make([]int, len(idx))
	for i := range parent {
		parent[i] = i
	}
	root := func(i int) int {
		for parent[i] != i {
			parent[i] = parent[parent[i]]
			i = parent[i]
		}
		return i
	}
	join := func(a, b int) { parent[root(a)] = root(b) }
	for f := 0; f < len(idx); f += 3 {
		for j := 0; j < 3; j++ {
			a, b := f+j, f+(j+1)%3
			k := edge(idx[a], idx[b])
			prev, ok := edges[k]
			if !ok {
				edges[k] = entry{a, b, 1}
				continue
			}
			if prev.count == 1 {
				if idx[prev.a] == idx[a] {
					winding++
					join(prev.a, a)
					join(prev.b, b)
				} else {
					join(prev.a, b)
					join(prev.b, a)
				}
			}
			prev.count++
			edges[k] = prev
		}
	}
	first := make([]int, vertices)
	for i := range first {
		first[i] = -1
	}
	bad := make([]bool, vertices)
	for i, v := range idx {
		r := root(i)
		if first[v] < 0 {
			first[v] = r
		} else if first[v] != r && !bad[v] {
			bad[v] = true
			fans++
		}
	}
	return
}

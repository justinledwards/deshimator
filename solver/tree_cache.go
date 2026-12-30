package solver

// treeCache reuses immutable BVH builds within one synchronous source-detail
// or source-repair call. Entries are keyed by the exact backing slice
// pointer/length of position and index plus triangle count, so a hit proves
// the geometry arrays are the same immutable revision. Callers must never
// mutate cached geometry in place; the mutable unfolding state continues to
// build its own private tree.
type treeCache struct {
	entries []treeCacheEntry
}

type treeCacheEntry struct {
	posPtr *float64
	posLen int
	idxPtr *int
	idxLen int
	t      *tree
}

func (c *treeCache) get(pos []float64, idx []int) *tree {
	if c == nil || len(pos) == 0 || len(idx) == 0 {
		return makeTree(pos, idx)
	}
	pp, ip := &pos[0], &idx[0]
	for i := range c.entries {
		e := &c.entries[i]
		if e.posPtr == pp && e.posLen == len(pos) && e.idxPtr == ip && e.idxLen == len(idx) {
			stageInc(scTreeCacheHits)
			return e.t
		}
	}
	stageInc(scTreeCacheMiss)
	t := makeTree(pos, idx)
	c.entries = append(c.entries, treeCacheEntry{pp, len(pos), ip, len(idx), t})
	return t
}

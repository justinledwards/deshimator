package cadir

import (
	"encoding/json"
	"fmt"
)

type EditResult struct {
	Graph    Graph `json:"graph"`
	Affected []ID  `json:"affected"`
}

func (g Graph) clone() (Graph, error) {
	data, e := json.Marshal(g)
	if e != nil {
		return Graph{}, e
	}
	var copy Graph
	e = json.Unmarshal(data, &copy)
	return copy, e
}

// Affected includes the changed nodes and only their transitive dependents,
// in deterministic rebuild order. The editor can cache every unaffected node.
func (g Graph) Affected(changed ...ID) ([]ID, error) {
	order, e := g.Ordered()
	if e != nil {
		return nil, e
	}
	seen := map[ID]bool{}
	for _, id := range changed {
		seen[id] = true
	}
	found := map[ID]bool{}
	out := []ID{}
	for _, n := range order {
		found[n.ID] = true
		for _, d := range n.Dependencies() {
			if seen[d] {
				seen[n.ID] = true
			}
		}
		if seen[n.ID] {
			out = append(out, n.ID)
		}
	}
	for _, id := range changed {
		if !found[id] {
			return nil, fmt.Errorf("unknown feature %s", id)
		}
	}
	return out, nil
}

// MoveHandle/SetParameter are pure transactions: invalid edits never mutate
// the supplied graph. CAD kernel validation is the separate regeneration step.
func (g Graph) MoveHandle(feature, handle ID, position Vec3) (EditResult, error) {
	c, e := g.clone()
	if e != nil {
		return EditResult{}, e
	}
	for _, n := range c.Nodes {
		if n.ID != feature || n.Sketch == nil {
			continue
		}
		for i, p := range n.Sketch.Handles {
			if p.ID != handle {
				continue
			}
			if p.Locked {
				return EditResult{}, fmt.Errorf("handle %s is locked", handle)
			}
			n.Sketch.Handles[i].Position = position
			if e := c.Validate(); e != nil {
				return EditResult{}, e
			}
			affected, e := c.Affected(feature)
			return EditResult{c, affected}, e
		}
	}
	return EditResult{}, fmt.Errorf("handle %s/%s not found", feature, handle)
}
func (g Graph) SetParameter(id ID, value float64) (EditResult, error) {
	c, e := g.clone()
	if e != nil {
		return EditResult{}, e
	}
	for i, p := range c.Parameters {
		if p.ID != id {
			continue
		}
		c.Parameters[i].Value = value
		if e := c.Validate(); e != nil {
			return EditResult{}, e
		}
		var roots []ID
		for _, n := range c.Nodes {
			if n.UsesParameter(id) {
				roots = append(roots, n.ID)
			}
		}
		affected, e := c.Affected(roots...)
		return EditResult{c, affected}, e
	}
	return EditResult{}, fmt.Errorf("parameter %s not found", id)
}

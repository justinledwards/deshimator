package cadir

import (
	"fmt"
	"sort"
)

// AdapterV1 is the versioned backend contract. New incompatible adapters can
// be introduced without modifying existing graphs or serialized targets.
type AdapterV1 interface {
	Target() Target
	Supports(Kind) bool
	Compile(Graph) (Bundle, error)
}
type File struct {
	Path string
	Data []byte
}
type Bundle struct {
	Target Target
	Entry  string
	Files  []File
}
type Registry struct{ adapters map[Target]AdapterV1 }

func NewRegistry() *Registry { return &Registry{adapters: map[Target]AdapterV1{}} }
func (r *Registry) Register(a AdapterV1) error {
	key := a.Target()
	if _, ok := r.adapters[key]; ok {
		return fmt.Errorf("adapter already registered: %+v", key)
	}
	r.adapters[key] = a
	return nil
}
func (r *Registry) Compile(g Graph) (Bundle, error) {
	if e := g.Validate(); e != nil {
		return Bundle{}, e
	}
	a, ok := r.adapters[g.Target]
	if !ok {
		return Bundle{}, fmt.Errorf("no exact adapter: %+v", g.Target)
	}
	for _, n := range g.Nodes {
		if !a.Supports(n.Kind) {
			return Bundle{}, fmt.Errorf("adapter %s does not support %s (%s)", g.Target.Adapter, n.Kind, n.ID)
		}
	}
	b, e := a.Compile(g)
	if e != nil {
		return b, e
	}
	if b.Target != g.Target {
		return Bundle{}, fmt.Errorf("adapter returned wrong version")
	}
	sort.Slice(b.Files, func(i, j int) bool { return b.Files[i].Path < b.Files[j].Path })
	return b, nil
}

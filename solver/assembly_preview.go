package solver

import "fmt"

// AssemblyPreview is a read-only classification; it never changes vertices,
// decides that a cavity is material, or performs a Boolean operation.
type AssemblyPreview struct {
	Components int               `json:"components"`
	Pairs      []SourceShellPair `json:"pairs"`
	Overlaps   int               `json:"overlaps"`
	Touches    int               `json:"touches"`
	Nested     int               `json:"nested"`
}

func InspectAssembly(input Scan) (AssemblyPreview, error) {
	var r AssemblyPreview
	if err := sourceValidateScan(input); err != nil {
		return r, err
	}
	if len(input.Index)/3 > 1_000_000 {
		return r, fmt.Errorf("assembly inspection limit is one million facets")
	}
	parts, _ := splitAssemblyScans(input)
	r.Components = len(parts)
	if len(parts) > 256 {
		return r, fmt.Errorf("assembly inspection limit is 256 parts")
	}
	if len(parts) <= 1 {
		return r, nil
	}
	var err error
	r.Pairs, err = assemblyPairRelations(parts)
	for _, p := range r.Pairs {
		switch p.Relation {
		case "intersecting":
			r.Overlaps++
		case "touching":
			r.Touches++
		case "nested_cavity":
			r.Nested++
		}
	}
	return r, err
}

package cadir

import "fmt"

// RecoverySchema adds one-to-one source part accounting to v1 and a typed
// rotational pattern. Missing parts persist through editing and replay.
// Verification lives in the run report, never in a mutable graph.
const RecoverySchema = 2

const (
	SkinOp       Kind      = "guided-skin"
	PatternCutOp Kind      = "circular-cut"
	SplineCurve  CurveKind = "interpolant"
	CommonOp     Kind      = "intersection"
)

// Skin is a solid loft between two tensor-product spline nets. Top, bottom
// and end faces are ruled between shared rows. No extra edge coordinates
// can drift when editing a corner. The nets are station-major.
type Skin struct {
	Travel  Basis         `json:"travel"`
	Section Basis         `json:"section"`
	Sides   [2][][]Handle `json:"sides"`
}
type Basis struct {
	Degree         int       `json:"degree"`
	Knots          []float64 `json:"knots"`
	Multiplicities []int     `json:"multiplicities"`
}

func (b Basis) size() int {
	if b.Degree < 1 || b.Degree > 8 || len(b.Knots) < 2 || len(b.Knots) != len(b.Multiplicities) {
		return -1
	}
	n := 0
	for i, v := range b.Knots {
		m := b.Multiplicities[i]
		if !finite(v) || i > 0 && v <= b.Knots[i-1] || m < 1 {
			return -1
		}
		if i == 0 || i == len(b.Knots)-1 {
			if m != b.Degree+1 {
				return -1
			}
		} else if m > b.Degree {
			return -1
		}
		n += m
	}
	return n - b.Degree - 1
}
func (s *Skin) validate() error {
	n, m := s.Travel.size(), s.Section.size()
	if n < 2 || m < 2 || n*m > 32768 {
		return fmt.Errorf("invalid spline basis")
	}
	seen := map[ID]bool{}
	for _, net := range s.Sides {
		if len(net) != n {
			return fmt.Errorf("wrong station count")
		}
		for _, row := range net {
			if len(row) != m {
				return fmt.Errorf("wrong section width")
			}
			for _, h := range row {
				if checkID(h.ID) != nil || seen[h.ID] || !validVec(h.Position) {
					return fmt.Errorf("invalid skin control %s", h.ID)
				}
				seen[h.ID] = true
			}
		}
	}
	return nil
}

type Assembly struct {
	Parts []Part `json:"parts"`
}
type Part struct {
	ID         ID      `json:"id"`
	Output     ID      `json:"output,omitempty"`
	Family     string  `json:"family"`
	SourceArea float64 `json:"sourceArea"`
	Chord      float64 `json:"chord,omitempty"`
	Angle      float64 `json:"angle,omitempty"`
}
type CircularCut struct {
	Body      ID      `json:"body"`
	Tool      ID      `json:"tool"`
	Origin    Vec3    `json:"origin"`
	Axis      Vec3    `json:"axis"`
	Count     int     `json:"count"`
	Tolerance float64 `json:"tolerance"`
}

func (g Graph) validateAssembly() error {
	if g.Schema == SchemaVersion && g.Assembly == nil {
		return nil
	}
	if g.Schema != RecoverySchema || g.Assembly == nil || len(g.Assembly.Parts) == 0 || len(g.Assembly.Parts) > 1024 {
		return fmt.Errorf("unsupported graph schema or missing assembly: %d", g.Schema)
	}
	if g.Target.Adapter == "brepjs" && g.Target.AdapterVersion != "2" {
		return fmt.Errorf("recovery graphs require brepjs adapter 2")
	}
	seen := map[ID]bool{}
	remaining := map[ID]bool{}
	for _, v := range g.Outputs {
		remaining[v] = true
	}
	for _, p := range g.Assembly.Parts {
		if checkID(p.ID) != nil || seen[p.ID] || p.Family == "" || !finite(p.SourceArea) || p.SourceArea < 0 || (p.Output != "" && p.SourceArea == 0) {
			return fmt.Errorf("invalid assembly part %s", p.ID)
		}
		seen[p.ID] = true
		if p.Output == "" {
			continue
		}
		if !remaining[p.Output] || !finite(p.Chord) || p.Chord <= 0 || !finite(p.Angle) || p.Angle <= 0 || p.Angle > 1 {
			return fmt.Errorf("invalid part output or tessellation: %s", p.ID)
		}
		delete(remaining, p.Output)
	}
	if len(remaining) > 0 {
		return fmt.Errorf("unassigned assembly output")
	}
	return nil
}

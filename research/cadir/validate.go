package cadir

import (
	"errors"
	"fmt"
	"math"
)

func (g Graph) Validate() error {
	if err := g.validateAssembly(); err != nil {
		return err
	}
	if g.Name == "" || g.Units != "mm" {
		return errors.New("name and units=mm required")
	}
	if g.Target.Adapter == "" || g.Target.AdapterVersion == "" || g.Target.EngineVersion == "" || g.Target.KernelVersion == "" {
		return errors.New("fully pinned adapter target required")
	}
	layers := map[ID]bool{}
	for _, l := range g.Layers {
		if err := checkID(l.ID); err != nil {
			return err
		}
		if layers[l.ID] || l.Name == "" {
			return fmt.Errorf("duplicate or unnamed layer %q", l.ID)
		}
		layers[l.ID] = true
	}
	params := map[ID]bool{}
	for _, p := range g.Parameters {
		if err := checkID(p.ID); err != nil {
			return err
		}
		if params[p.ID] || !finite(p.Value) || p.Name == "" {
			return fmt.Errorf("invalid parameter %q", p.ID)
		}
		if p.Min != nil && (!finite(*p.Min) || p.Value < *p.Min) {
			return fmt.Errorf("%s below minimum", p.ID)
		}
		if p.Max != nil && (!finite(*p.Max) || p.Value > *p.Max) {
			return fmt.Errorf("%s above maximum", p.ID)
		}
		params[p.ID] = true
	}
	byID := map[ID]Node{}
	for _, n := range g.Nodes {
		if err := checkID(n.ID); err != nil {
			return err
		}
		if _, ok := byID[n.ID]; ok {
			return fmt.Errorf("duplicate feature %s", n.ID)
		}
		if !layers[n.Layer] || n.Name == "" {
			return fmt.Errorf("%s has invalid layer or name", n.ID)
		}
		if err := g.validateNode(n); err != nil {
			return fmt.Errorf("%s: %w", n.ID, err)
		}
		byID[n.ID] = n
	}
	for _, n := range g.Nodes {
		seen := map[ID]bool{}
		for _, dep := range n.Dependencies() {
			dn, ok := byID[dep]
			if !ok {
				return fmt.Errorf("%s references missing %s", n.ID, dep)
			}
			if seen[dep] {
				return fmt.Errorf("%s repeats dependency %s", n.ID, dep)
			}
			seen[dep] = true
			sketch := n.Kind == ExtrudeOp || n.Kind == RevolveOp || n.Kind == LoftOp
			if sketch != (dn.Kind == SketchOp) {
				return fmt.Errorf("%s: wrong result type for dependency %s", n.ID, dep)
			}
		}
		if n.Kind == LoftOp {
			for _, p := range n.Loft.Profiles {
				if len(byID[p].Sketch.Holes) > 0 {
					return fmt.Errorf("%s: loft with holes is not represented by this schema", n.ID)
				}
			}
		}
	}
	if _, err := g.Ordered(); err != nil {
		return err
	}
	if len(g.Outputs) == 0 && g.Schema == SchemaVersion {
		return errors.New("at least one solid output required")
	}
	seen := map[ID]bool{}
	for _, o := range g.Outputs {
		n, ok := byID[o]
		if !ok || n.Kind == SketchOp || seen[o] {
			return fmt.Errorf("invalid or duplicate output %q", o)
		}
		seen[o] = true
	}
	qs := map[ID]bool{}
	for _, q := range g.Questions {
		if err := checkID(q.ID); err != nil {
			return err
		}
		if qs[q.ID] || q.Summary == "" {
			return fmt.Errorf("invalid question %q", q.ID)
		}
		qs[q.ID] = true
		if q.Feature != "" {
			if _, ok := byID[q.Feature]; !ok {
				return fmt.Errorf("question %s references missing feature", q.ID)
			}
		} else if q.Status != "missing" && q.Status != "ambiguous" && q.Status != "suspected-source-artifact" {
			return fmt.Errorf("question %s requires a feature", q.ID)
		}
		for _, id := range q.Related {
			if _, ok := byID[id]; !ok {
				return fmt.Errorf("question %s: missing related feature %s", q.ID, id)
			}
		}
		if q.Confidence != nil && (!finite(*q.Confidence) || *q.Confidence < 0 || *q.Confidence > 1) {
			return fmt.Errorf("question %s: invalid confidence", q.ID)
		}
		switch q.Status {
		case "solved", "candidate", "ambiguous", "suspected-source-artifact", "missing", "rejected":
		default:
			return fmt.Errorf("question %s: unsupported status", q.ID)
		}
		if e := q.Evidence; e != nil {
			if !validVec(e.BoundsMin) || !validVec(e.BoundsMax) {
				return fmt.Errorf("question %s: invalid extent", q.ID)
			}
			for i := range e.BoundsMin {
				if e.BoundsMin[i] > e.BoundsMax[i] {
					return fmt.Errorf("question %s: inverted extent", q.ID)
				}
			}
			for _, v := range []float64{e.Area, e.ForwardP95, e.ReverseP95, e.MaxError} {
				if !finite(v) || v < 0 {
					return fmt.Errorf("question %s: invalid measurement", q.ID)
				}
			}
		}
	}
	return nil
}
func (g Graph) positive(s Scalar) error {
	v, e := g.Resolve(s)
	if e != nil {
		return e
	}
	if v <= 0 {
		return errors.New("value must be positive")
	}
	return nil
}
func (g Graph) validateNode(n Node) error {
	count := 0
	for _, v := range []bool{n.Skin != nil, n.Pattern != nil, n.Sketch != nil, n.Extrude != nil, n.Revolve != nil, n.Loft != nil, n.Round != nil, n.Boolean != nil, n.Translate != nil} {
		if v {
			count++
		}
	}
	if count != 1 {
		return errors.New("exactly one operation payload required")
	}
	switch n.Kind {
	case SkinOp:
		if n.Skin != nil && g.Schema == RecoverySchema {
			return n.Skin.validate()
		}
	case SketchOp:
		if n.Sketch != nil {
			return g.validateSketch(*n.Sketch)
		}
	case ExtrudeOp:
		if x := n.Extrude; x != nil {
			if !nonzero(x.Direction) {
				return errors.New("invalid extrusion direction")
			}
			return g.positive(x.Distance)
		}
	case RevolveOp:
		if x := n.Revolve; x != nil {
			if !nonzero(x.Axis) || !validVec(x.Origin) {
				return errors.New("invalid revolve axis")
			}
			v, e := g.Resolve(x.Angle)
			if e != nil {
				return e
			}
			if v <= 0 || v > 2*math.Pi+1e-10 {
				return errors.New("revolve angle outside (0, 2*pi]")
			}
			return nil
		}
	case LoftOp:
		if x := n.Loft; x != nil && len(x.Profiles) >= 2 && finite(x.Tolerance) && (x.Tolerance == 0 || g.Schema == RecoverySchema && x.Tolerance > 0) {
			return nil
		}
	case FilletOp, ChamferOp:
		if x := n.Round; x != nil {
			if x.AllEdges == (len(x.Edges) > 0) {
				return errors.New("choose allEdges or explicit geometric edge witnesses")
			}
			for _, e := range x.Edges {
				if e.Subspan && g.Schema != RecoverySchema {
					return errors.New("subspan selection requires recovery schema")
				}
				if !validVec(e.Start) || !validVec(e.End) || !distinct(e.Start, e.End) || !finite(e.Tolerance) || e.Tolerance <= 0 {
					return errors.New("invalid edge witness")
				}
			}
			return g.positive(x.Radius)
		}
	case PatternCutOp:
		if x := n.Pattern; g.Schema == RecoverySchema && x != nil && validVec(x.Origin) && nonzero(x.Axis) && x.Count >= 2 && x.Count <= 128 && finite(x.Tolerance) && x.Tolerance > 0 {
			return nil
		}
	case UnionOp, CutOp, CommonOp:
		if n.Kind == CommonOp && (g.Schema != RecoverySchema || n.Boolean == nil || len(n.Boolean.Tools) != 1) {
			return errors.New("intersection requires one tool")
		}
		if x := n.Boolean; x != nil && len(x.Tools) > 0 {
			return nil
		}
	case TranslateOp:
		if x := n.Translate; x != nil && validVec(x.Vector) {
			return nil
		}
	}
	return fmt.Errorf("invalid payload for operation %q", n.Kind)
}
func (g Graph) validateSketch(s Sketch) error {
	h := map[ID]Vec3{}
	for _, p := range s.Handles {
		if e := checkID(p.ID); e != nil {
			return e
		}
		if _, ok := h[p.ID]; ok || !validVec(p.Position) {
			return fmt.Errorf("invalid handle %s", p.ID)
		}
		h[p.ID] = p.Position
	}
	loops := map[ID]bool{}
	ids := map[ID]bool{}
	for _, l := range append([]Loop{s.Outer}, s.Holes...) {
		if e := checkID(l.ID); e != nil {
			return e
		}
		if loops[l.ID] || len(l.Curves) == 0 {
			return fmt.Errorf("invalid loop %s", l.ID)
		}
		loops[l.ID] = true
		for i, c := range l.Curves {
			if e := checkID(c.ID); e != nil {
				return e
			}
			if ids[c.ID] {
				return fmt.Errorf("duplicate curve %s", c.ID)
			}
			ids[c.ID] = true
			if c.Kind != SplineCurve && (c.Tolerance != 0 || c.Periodic) {
				return errors.New("spline fields on ordinary curve")
			}
			want := 0
			switch c.Kind {
			case SplineCurve:
				if g.Schema != RecoverySchema || !finite(c.Tolerance) || c.Tolerance <= 0 || len(c.Handles) < 3 || len(c.Handles) > 4096 || (c.Periodic && len(l.Curves) != 1) {
					return errors.New("invalid interpolant")
				}
				want = len(c.Handles)
			case LineCurve:
				want = 2
			case ArcCurve:
				want = 3
			case BezierCurve:
				want = 4
			case CircleCurve:
				want = 1
			}
			if want == 0 || len(c.Handles) != want {
				return fmt.Errorf("invalid curve %s", c.ID)
			}
			for _, id := range c.Handles {
				if _, ok := h[id]; !ok {
					return fmt.Errorf("curve %s references unknown handle %s", c.ID, id)
				}
			}
			if c.Kind == CircleCurve {
				if len(l.Curves) != 1 || c.Radius == nil || c.Normal == nil || !nonzero(*c.Normal) {
					return errors.New("circle must be a closed one-curve loop")
				}
				if e := g.positive(*c.Radius); e != nil {
					return e
				}
				continue
			}
			if c.Radius != nil || c.Normal != nil {
				return errors.New("radius/normal on noncircle curve")
			}
			if c.Handles[0] == c.Handles[want-1] || h[c.Handles[0]] == h[c.Handles[want-1]] {
				return fmt.Errorf("zero-span curve %s", c.ID)
			}
			if c.Periodic {
				continue
			}
			next := l.Curves[(i+1)%len(l.Curves)]
			if len(next.Handles) == 0 || c.Handles[want-1] != next.Handles[0] {
				return fmt.Errorf("loop %s is not closed at %s", l.ID, c.ID)
			}
		}
	}
	return nil
}

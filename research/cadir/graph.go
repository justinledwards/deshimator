// Package cadir defines the versioned, kernel-independent CAD operation graph.
// It holds design intent and edit identity, not kernel handles or mesh indices.
package cadir

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"regexp"
	"sort"
)

const SchemaVersion = 1

type ID string
type Vec3 [3]float64
type Kind string

const (
	SketchOp    Kind = "sketch"
	ExtrudeOp   Kind = "extrude"
	RevolveOp   Kind = "revolve"
	LoftOp      Kind = "loft"
	FilletOp    Kind = "fillet"
	ChamferOp   Kind = "chamfer"
	UnionOp     Kind = "union"
	CutOp       Kind = "cut"
	TranslateOp Kind = "translate"
)

// Target pins the code-generation contract independently of the IR schema.
// Changing the kernel is an explicit adapter migration, never a silent update.
type Target struct {
	Adapter        string `json:"adapter"`
	AdapterVersion string `json:"adapterVersion"`
	EngineVersion  string `json:"engineVersion"`
	KernelVersion  string `json:"kernelVersion"`
}

type Graph struct {
	Assembly   *Assembly   `json:"assembly,omitempty"`
	Schema     int         `json:"schema"`
	Name       string      `json:"name"`
	Units      string      `json:"units"`
	Target     Target      `json:"target"`
	Layers     []Layer     `json:"layers"`
	Parameters []Parameter `json:"parameters,omitempty"`
	Nodes      []Node      `json:"nodes"`
	Outputs    []ID        `json:"outputs"`
	Questions  []Question  `json:"questions,omitempty"`
}
type Layer struct {
	ID   ID     `json:"id"`
	Name string `json:"name"`
}
type Parameter struct {
	ID    ID       `json:"id"`
	Name  string   `json:"name"`
	Value float64  `json:"value"`
	Min   *float64 `json:"min,omitempty"`
	Max   *float64 `json:"max,omitempty"`
}

// Scalar is either a literal or a named parameter, never arbitrary executable code.
type Scalar struct {
	Literal   *float64 `json:"literal,omitempty"`
	Parameter ID       `json:"parameter,omitempty"`
}

func Lit(x float64) Scalar { return Scalar{Literal: &x} }
func Param(id ID) Scalar   { return Scalar{Parameter: id} }

// Each operation variant has its own typed payload. Exactly one must be set.
// The node ID stays stable across edits; order is presentation, not identity.
type Node struct {
	Skin      *Skin        `json:"skin,omitempty"`
	Pattern   *CircularCut `json:"pattern,omitempty"`
	ID        ID           `json:"id"`
	Name      string       `json:"name"`
	Layer     ID           `json:"layer"`
	Order     int          `json:"order"`
	Kind      Kind         `json:"kind"`
	Sketch    *Sketch      `json:"sketch,omitempty"`
	Extrude   *Extrude     `json:"extrude,omitempty"`
	Revolve   *Revolve     `json:"revolve,omitempty"`
	Loft      *Loft        `json:"loft,omitempty"`
	Round     *Round       `json:"round,omitempty"`
	Boolean   *Boolean     `json:"boolean,omitempty"`
	Translate *Translate   `json:"translate,omitempty"`
}
type Handle struct {
	ID       ID   `json:"id"`
	Position Vec3 `json:"position"`
	Locked   bool `json:"locked,omitempty"`
}
type CurveKind string

const (
	LineCurve   CurveKind = "line"
	ArcCurve    CurveKind = "three-point-arc"
	BezierCurve CurveKind = "bezier"
	CircleCurve CurveKind = "circle"
)

type Curve struct {
	Tolerance float64   `json:"tolerance,omitempty"`
	Periodic  bool      `json:"periodic,omitempty"`
	ID        ID        `json:"id"`
	Kind      CurveKind `json:"kind"`
	Handles   []ID      `json:"handles"`          // line: 2; arc: 3; Bezier: 4; circle: center
	Radius    *Scalar   `json:"radius,omitempty"` // circle only
	Normal    *Vec3     `json:"normal,omitempty"` // circle only
}
type Loop struct {
	ID     ID      `json:"id"`
	Curves []Curve `json:"curves"`
}

// A sketch stores named 3D points on its inferred plane. Curves reference
// those handles so coincident endpoints remain shared when they are dragged.
type Sketch struct {
	Handles []Handle `json:"handles"`
	Outer   Loop     `json:"outer"`
	Holes   []Loop   `json:"holes,omitempty"`
}
type Extrude struct {
	Profile   ID     `json:"profile"`
	Direction Vec3   `json:"direction"`
	Distance  Scalar `json:"distance"`
}
type Revolve struct {
	Profile ID     `json:"profile"`
	Axis    Vec3   `json:"axis"`
	Origin  Vec3   `json:"origin"`
	Angle   Scalar `json:"angleRadians"`
}
type Loft struct {
	Tolerance float64 `json:"tolerance,omitempty"`
	Profiles  []ID    `json:"profiles"`
	Ruled     bool    `json:"ruled"`
}

// EdgeWitness refers to geometry, not an unstable index in an engine edge list.
// This first adapter resolves straight edges by endpoints; future adapters can
// implement additional semantic selectors, with ambiguity explicitly rejected.
type EdgeWitness struct {
	// Subspan selects a straight edge containing both interior witnesses
	// after its original sharp endpoints have been trimmed by a fillet.
	Subspan   bool    `json:"subspan,omitempty"`
	Start     Vec3    `json:"start"`
	End       Vec3    `json:"end"`
	Tolerance float64 `json:"tolerance"`
}
type Round struct {
	Body     ID            `json:"body"`
	Edges    []EdgeWitness `json:"edges"`
	AllEdges bool          `json:"allEdges,omitempty"`
	Radius   Scalar        `json:"radius"`
}
type Boolean struct {
	Base  ID   `json:"base"`
	Tools []ID `json:"tools"`
}
type Translate struct {
	Body   ID   `json:"body"`
	Vector Vec3 `json:"vector"`
}

// Questions are evidence for review; they do not make invalid geometry valid.
type Question struct {
	ID           ID            `json:"id"`
	Feature      ID            `json:"feature,omitempty"`
	Related      []ID          `json:"related,omitempty"`
	Confidence   *float64      `json:"confidence,omitempty"`
	Status       string        `json:"status"`
	Summary      string        `json:"summary"`
	Alternatives []Alternative `json:"alternatives,omitempty"`
	Evidence     *Evidence     `json:"evidence,omitempty"`
}
type Alternative struct {
	Label       string `json:"label"`
	Explanation string `json:"explanation,omitempty"`
}
type Evidence struct {
	BoundsMin      Vec3    `json:"boundsMin"`
	BoundsMax      Vec3    `json:"boundsMax"`
	Area           float64 `json:"area"`
	ForwardP95     float64 `json:"forwardP95"`
	ReverseP95     float64 `json:"reverseP95"`
	MaxError       float64 `json:"maxError"`
	TopologyImpact string  `json:"topologyImpact,omitempty"`
}

var validID = regexp.MustCompile(`^[a-z][a-z0-9-]{0,79}$`)

func checkID(id ID) error {
	if !validID.MatchString(string(id)) {
		return fmt.Errorf("invalid stable ID %q", id)
	}
	return nil
}
func finite(x float64) bool   { return !math.IsNaN(x) && !math.IsInf(x, 0) }
func validVec(v Vec3) bool    { return finite(v[0]) && finite(v[1]) && finite(v[2]) }
func nonzero(v Vec3) bool     { return validVec(v) && (v[0] != 0 || v[1] != 0 || v[2] != 0) }
func distinct(a, b Vec3) bool { return a != b }

func (g Graph) Resolve(s Scalar) (float64, error) {
	if (s.Literal == nil) == (s.Parameter == "") {
		return 0, errors.New("scalar must specify exactly one literal or parameter")
	}
	if s.Literal != nil {
		if !finite(*s.Literal) {
			return 0, errors.New("nonfinite scalar")
		}
		return *s.Literal, nil
	}
	for _, p := range g.Parameters {
		if p.ID == s.Parameter {
			return p.Value, nil
		}
	}
	return 0, fmt.Errorf("unknown parameter %q", s.Parameter)
}
func (n Node) Dependencies() []ID {
	switch n.Kind {
	case ExtrudeOp:
		if n.Extrude != nil {
			return []ID{n.Extrude.Profile}
		}
	case RevolveOp:
		if n.Revolve != nil {
			return []ID{n.Revolve.Profile}
		}
	case LoftOp:
		if n.Loft != nil {
			return append([]ID(nil), n.Loft.Profiles...)
		}
	case FilletOp, ChamferOp:
		if n.Round != nil {
			return []ID{n.Round.Body}
		}
	case PatternCutOp:
		if n.Pattern != nil {
			return []ID{n.Pattern.Body, n.Pattern.Tool}
		}
	case UnionOp, CutOp, CommonOp:
		if n.Boolean != nil {
			return append([]ID{n.Boolean.Base}, n.Boolean.Tools...)
		}
	case TranslateOp:
		if n.Translate != nil {
			return []ID{n.Translate.Body}
		}
	}
	return nil
}
func (n Node) UsesParameter(id ID) bool {
	switch n.Kind {
	case SketchOp:
		if n.Sketch != nil {
			for _, l := range append([]Loop{n.Sketch.Outer}, n.Sketch.Holes...) {
				for _, c := range l.Curves {
					if c.Radius != nil && c.Radius.Parameter == id {
						return true
					}
				}
			}
		}
	case ExtrudeOp:
		return n.Extrude != nil && n.Extrude.Distance.Parameter == id
	case RevolveOp:
		return n.Revolve != nil && n.Revolve.Angle.Parameter == id
	case FilletOp, ChamferOp:
		return n.Round != nil && n.Round.Radius.Parameter == id
	}
	return false
}

func (g Graph) Marshal() ([]byte, error) {
	if err := g.Validate(); err != nil {
		return nil, err
	}
	order, err := g.Ordered()
	if err != nil {
		return nil, err
	}
	g.Nodes = order
	g.Parameters = append([]Parameter(nil), g.Parameters...)
	sort.Slice(g.Parameters, func(i, j int) bool { return g.Parameters[i].ID < g.Parameters[j].ID })
	g.Questions = append([]Question(nil), g.Questions...)
	sort.Slice(g.Questions, func(i, j int) bool { return g.Questions[i].ID < g.Questions[j].ID })
	return json.MarshalIndent(g, "", "  ")
}
func Decode(data []byte) (Graph, error) {
	var g Graph
	d := json.NewDecoder(bytes.NewReader(data))
	d.DisallowUnknownFields()
	if err := d.Decode(&g); err != nil {
		return g, err
	}
	if err := d.Decode(new(any)); err != io.EOF {
		return g, errors.New("expected exactly one JSON graph")
	}
	return g, g.Validate()
}

// Ordered returns a deterministic topological order, with narrative layer/order
// and ID used only as tie-breakers between dependency-ready nodes.
func (g Graph) Ordered() ([]Node, error) {
	byID := map[ID]Node{}
	rank := map[ID]int{}
	for i, l := range g.Layers {
		rank[l.ID] = i
	}
	for _, n := range g.Nodes {
		if _, ok := byID[n.ID]; ok {
			return nil, fmt.Errorf("duplicate feature %q", n.ID)
		}
		byID[n.ID] = n
	}
	indegree := map[ID]int{}
	next := map[ID][]ID{}
	for _, n := range g.Nodes {
		for _, dep := range n.Dependencies() {
			if _, ok := byID[dep]; !ok {
				return nil, fmt.Errorf("%s: missing dependency %s", n.ID, dep)
			}
			indegree[n.ID]++
			next[dep] = append(next[dep], n.ID)
		}
	}
	less := func(a, b Node) bool {
		if rank[a.Layer] != rank[b.Layer] {
			return rank[a.Layer] < rank[b.Layer]
		}
		if a.Order != b.Order {
			return a.Order < b.Order
		}
		return a.ID < b.ID
	}
	ready := []Node{}
	for _, n := range g.Nodes {
		if indegree[n.ID] == 0 {
			ready = append(ready, n)
		}
	}
	out := make([]Node, 0, len(g.Nodes))
	for len(ready) > 0 {
		sort.Slice(ready, func(i, j int) bool { return less(ready[i], ready[j]) })
		n := ready[0]
		ready = ready[1:]
		out = append(out, n)
		for _, id := range next[n.ID] {
			indegree[id]--
			if indegree[id] == 0 {
				ready = append(ready, byID[id])
			}
		}
	}
	if len(out) != len(g.Nodes) {
		return nil, errors.New("cyclic feature dependency")
	}
	return out, nil
}

package solver

import (
	"bytes"
	"compress/gzip"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"time"
)

var geometryMagic = [8]byte{'D', 'S', 'H', 'G', 'F', '1', 0, 0}

// GF1 stores only the winning decisions and quantized section curves.
// The temporary signed lattice is always inferred again during replay.
type geometryPlan struct {
	Continue    bool       `json:",omitempty"`
	Allowance   float64    `json:",omitempty"`
	Trim        *TrimGraph `json:",omitempty"`
	Transform   CoordinateTransform
	Step        float64
	MatchBounds bool
	Parents     []jointConstraint `json:",omitempty"`
	Reduction   int               `json:",omitempty"`
	Guarded     bool              `json:",omitempty"`
	Hot         []Vec             `json:",omitempty"`
}

func (p geometryPlan) config() Config {
	return Config{Step: p.Step, Support: 1.5, SampleStep: min(.45, p.Step*.45), Offset: Vec{.2, .4, .6}, OutputScale: p.Transform.Scale, OutputCenter: p.Transform.Center, Slab: true, CompleteCells: true, StableReplay: true, Simplify: SimplifyConfig{MaxTriangles: 1000000, MaxEdge: 5, MaxError: .11, MinDot: .65}}
}
func (p geometryPlan) check() error {
	if !finite(p.Transform.Scale) || p.Transform.Scale <= 0 || p.Transform.Scale > 1e30 {
		return fmt.Errorf("invalid GF1 scale")
	}
	for _, x := range p.Transform.Center {
		if !finite(x) || math.Abs(x) > 1e35 {
			return fmt.Errorf("invalid GF1 transform")
		}
	}
	if (p.Continue && p.Allowance <= 0) || !finite(p.Allowance) || p.Allowance < 0 || p.Allowance > .16 || p.Allowance > 0 && (p.Guarded || p.Reduction == 0) {
		return fmt.Errorf("invalid collapse allowance")
	}
	if p.Trim != nil {
		if p.Step != 0 || len(p.Parents) > 0 || len(p.Hot) > 0 || p.Reduction != 0 || p.Guarded || p.MatchBounds {
			return fmt.Errorf("invalid analytic settings")
		}
		return nil
	}
	if (p.Step != .65 && p.Step != .47) || len(p.Parents) > 16 || len(p.Hot) > 12 || p.Reduction < 0 || p.Reduction > 1000000 || (p.Reduction > 0 && p.Reduction < 4) || (p.Reduction == 0 && p.Guarded) || (!p.Guarded && p.Allowance == 0 && len(p.Hot) > 0) {
		return fmt.Errorf("unsupported geometry settings")
	}
	for i, j := range p.Parents {
		if !j.valid(len(p.Parents)) || j.Neighbors&(1<<i) != 0 {
			return fmt.Errorf("invalid patch constraint")
		}
		for k, t := range p.Parents {
			if (j.Neighbors&(1<<k) == 0) != (t.Neighbors&(1<<i) == 0) {
				return fmt.Errorf("asymmetric patch adjacency")
			}
		}
	}
	for _, h := range p.Hot {
		for _, v := range h {
			if !finite(v) || math.Abs(v) > 60 || math.Mod(v, 10) != 0 {
				return fmt.Errorf("invalid density cell")
			}
		}
	}
	return nil
}

func encodeGeometry(p geometryPlan, r Recipe) ([]byte, error) {
	if e := p.check(); e != nil {
		return nil, e
	}
	b, e := json.Marshal(p)
	if e != nil {
		return nil, e
	}
	if len(b) > 16384 {
		return nil, fmt.Errorf("geometry header too large")
	}
	var out bytes.Buffer
	w := gzip.NewWriter(&out)
	if _, e = w.Write(geometryMagic[:]); e != nil {
		return nil, e
	}
	if e = binary.Write(w, binary.LittleEndian, uint32(len(b))); e != nil {
		return nil, e
	}
	if _, e = w.Write(b); e != nil {
		return nil, e
	}
	if p.Trim == nil {
		if e = EncodeBinaryRecipe(w, r); e != nil {
			return nil, e
		}
	}
	if e = w.Close(); e != nil {
		return nil, e
	}
	return out.Bytes(), nil
}
func replayGeometry(in io.Reader) (Result, Config, error) {
	start := time.Now()
	var n uint32
	var p geometryPlan
	var c Config
	if e := binary.Read(in, binary.LittleEndian, &n); e != nil || n == 0 || n > 16384 {
		return Result{}, c, fmt.Errorf("invalid GF1 header size")
	}
	settings := make([]byte, n)
	if _, e := io.ReadFull(in, settings); e != nil {
		return Result{}, c, e
	}
	dec := json.NewDecoder(bytes.NewReader(settings))
	dec.DisallowUnknownFields()
	if e := dec.Decode(&p); e != nil {
		return Result{}, c, e
	}
	if dec.Decode(new(any)) != io.EOF {
		return Result{}, c, fmt.Errorf("trailing GF1 header")
	}
	if e := p.check(); e != nil {
		return Result{}, c, e
	}
	c = p.config()
	if p.Trim != nil {
		var extra [1]byte
		if _, e := io.ReadFull(in, extra[:]); e != io.EOF {
			return Result{}, c, fmt.Errorf("trailing analytic payload")
		}
		m, e := p.Trim.solve()
		if e != nil {
			return Result{}, c, e
		}
		RestoreCoordinates(&m, c)
		return Result{stableSTL: true, Mesh: m, TotalMS: float64(time.Since(start)) / 1e6}, c, nil
	}
	r, _, _, e := readBinaryCurves(in, c, true)
	if e != nil {
		return Result{}, c, e
	}
	m, e := geometryField(r, c, nil)
	if e != nil {
		return Result{}, c, e
	}
	m, _, _, e = p.constrain(m, r)
	if e != nil {
		return Result{}, c, e
	}
	mid := time.Now()
	m = p.reduce(m)
	RestoreCoordinates(&m, c)
	return Result{stableSTL: true, Mesh: m, FieldMS: float64(mid.Sub(start)) / 1e6, CollapseMS: float64(time.Since(mid)) / 1e6, TotalMS: float64(time.Since(start)) / 1e6}, c, nil
}

func geometryField(r Recipe, c Config, audit *SignAudit) (Mesh, error) {
	w, e := inferCurveWitness(r, c, audit)
	if e != nil {
		return Mesh{}, e
	}
	// Bound extraction by actual lattice crossings, even for adversarial
	// oscillatory curves with innocuous bounds.
	crossings := 0
	nx, ny, nz := w.Dims[0], w.Dims[1], w.Dims[2]
	for i := 0; i < nx*ny*nz; i++ {
		v := w.inside(i)
		if i%nx != 0 && v != w.inside(i-1) {
			crossings++
		}
		if (i/nx)%ny != 0 && v != w.inside(i-nx) {
			crossings++
		}
		if i >= nx*ny && v != w.inside(i-nx*ny) {
			crossings++
		}
	}
	if crossings > 600000 {
		return Mesh{}, fmt.Errorf("GF1 surface extraction budget exceeded")
	}
	c.SignWitness = w
	m := Field(r, c)
	if audit != nil {
		audit.CrossingEdges = crossings
		audit.ExtractedQuads = m.Triangles / 2
		audit.TransientBytes = len(w.Bits)
	}
	if m.Triangles == 0 || m.Triangles != 2*crossings {
		return Mesh{}, fmt.Errorf("incomplete lattice extraction: %d triangles over %d crossings", m.Triangles, crossings)
	}
	return m, nil
}
func (p geometryPlan) constrain(raw Mesh, r Recipe) (Mesh, int, int, error) {
	m, a, b := projectJoints(raw, p.Parents, p.Step)
	var e error
	if p.MatchBounds {
		m, e = matchEnvelope(m, r, p.Step)
	}
	return m, a, b, e
}
func (p geometryPlan) reduce(m Mesh) Mesh {
	if p.Reduction == 0 {
		return m
	}
	if p.Continue {
		first := p
		first.Allowance = 0
		first.Continue = false
		first.Hot = nil
		m = first.reduceStage(m)
	}
	return p.reduceStage(m)
}
func (p geometryPlan) reduceStage(m Mesh) Mesh {
	c := SimplifyConfig{MaxTriangles: p.Reduction, MaxEdge: 5, MaxError: .11, MinDot: .65, FeatureAngle: 25, FeatureWeight: .2, PreserveBounds: true, PlanarMaxEdge: 27, PlanarMaxError: .04, Rounds: 36}
	for _, j := range p.Parents {
		if j.Kind == "plane" {
			c.Planes = append(c.Planes, PlaneRegion{Normal: j.Axis, Offset: dot(j.Axis, j.Origin), Band: .2, MinDot: .97})
		}
	}
	if p.Guarded {
		c.MaxError = .055
		c.MinDot = .8
	}
	if p.Allowance > 0 {
		c.MaxError += p.Allowance
		c.MaxEdge *= min(2, math.Sqrt(c.MaxError/.11))
	}
	return simplifyMesh(m, c, &collapseFeedback{Hot: p.Hot})
}

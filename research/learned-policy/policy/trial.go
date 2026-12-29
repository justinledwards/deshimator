// Package policy proposes additional, fully measured solver attempts.
package policy

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	_ "embed"
	"encoding/binary"
	"fmt"
	"io"
	"math"
	"time"

	s "deshimator/solver"
)

//go:embed edge.bin
var edgeData []byte

func EdgeWeights() s.EdgeWeights {
	var w s.EdgeWeights
	for i := range w {
		w[i] = float64(math.Float32frombits(binary.LittleEndian.Uint32(edgeData[4*i:])))
	}
	return w
}

const Count = 7

var Names = [Count]string{"probe", "edge", "move", "joint", "fine", "guides", "budget"}

type Context struct {
	Input, Target                                                          int
	Relative, Scale, Tolerance, Thickness, Opposed, ThinSpan, Area, PrepMS float64
	Source                                                                 s.Topology
}

func Prepare(src s.Scan, target int, rel float64) (Context, error) {
	t := time.Now()
	if target < 1 || rel <= 0 || math.IsNaN(rel) || math.IsInf(rel, 0) || len(src.Position)%3 != 0 || len(src.Index)%3 != 0 {
		return Context{}, fmt.Errorf("invalid mesh or goals")
	}
	norm, tr, e := s.Normalize(src)
	if e != nil {
		return Context{}, e
	}
	c := Context{Input: len(src.Index) / 3, Target: target, Relative: rel, Scale: tr.Scale, Tolerance: rel * s.IntrinsicExtent(norm), Source: s.TopologyOf(norm.Position, norm.Index)}
	th := s.MeasureThickness(norm, 384)
	c.Thickness = th.P10
	c.Opposed = float64(th.OpposedHits) / 384
	lo, hi := s.Vec{1e30, 1e30, 1e30}, s.Vec{-1e30, -1e30, -1e30}
	pos := func(i int) s.Vec { return s.Vec(norm.Position[i*3 : i*3+3]) }
	for i := 0; i < len(norm.Index); i += 3 {
		a, b, d := pos(norm.Index[i]), pos(norm.Index[i+1]), pos(norm.Index[i+2])
		for j := range 3 {
			lo[j] = min(lo[j], a[j], b[j], d[j])
			hi[j] = max(hi[j], a[j], b[j], d[j])
			b[j] -= a[j]
			d[j] -= a[j]
		}
		r := 0.
		for j := range 3 {
			k := (j + 1) % 3
			x := b[j]*d[k] - d[j]*b[k]
			r += x * x
		}
		c.Area += math.Sqrt(r) / 2
	}
	c.ThinSpan = min(hi[0]-lo[0], hi[1]-lo[1], hi[2]-lo[2])
	c.PrepMS = ms(t)
	return c, nil
}

func Options(c Context, action int) s.BuildOptions {
	o := s.BuildOptions{Target: c.Target, RelativeTolerance: c.Relative, Attempts: 1, DetailSamples: 25000, BoundaryTrim: true, AutoStructural: action == 0}
	w := EdgeWeights()
	switch action {
	case 1:
		o.Order = &w
	case 2:
		o.Relocate = true
	case 3:
		o.Order = &w
		o.Relocate = true
	case 4:
		o.Relocate = true
		o.Grid = 1.06
		o.Spacing = 1.25
		o.Support = 2.08
		o.FitTolerance = .028
		o.CollapseError = .146
		o.AngleX = 17
		o.AngleY = -31
		o.AngleZ = 9
		o.Quantization = 512
		o.Padding = 2.3
		if c.Opposed > .72 && c.Thickness > 0 && c.Thickness < 3 {
			o.Grid = max(.86, .38*c.Thickness)
			o.Support = 1.78 * o.Grid
			o.Spacing = 1.15 * o.Grid
		}
	case 5:
		o.CurvatureSeeds = 32
		o.Grid = 1.32
		o.Spacing = 1.55
		o.Support = 2.58
		o.FitTolerance = .04
		o.Quantization = 512
		o.AngleZ = 26
		o.AngleX = -21
		o.CollapseError = .19
		o.Relocate = true
		o.Order = &w
		o.Padding = 2.6
	case 6:
		o.Grid = 1.65
		o.Spacing = 1.65
		o.Support = 2.95
		o.FitTolerance = .042
		o.CollapseError = .255
		o.Quantization = 512
		o.AngleX = 12
		o.AngleY = -17
		o.HermiteQEF = true
		o.Relocate = true
	}
	return o
}
func ms(start time.Time) float64 { return float64(time.Since(start)) / 1e6 }

type Outcome struct {
	Action                                                                           int
	Mode, Error                                                                      string
	Geometry, TargetMet, Reduced, Accepted, SourceFree, Exact, TopologyOK, Safe      bool
	SourceCrossings, OutputCrossings, SourcePinches, SourceWinding, Pinches, Winding int
	Topology                                                                         s.Topology
	Output, Recipe, Controls, Curves, Guides, Seen, Checked, Collapsed               int
	F, R, High, Local, Bounds, Vol, VolPct, MaxF, MaxR, SignMean, Sign05, Sign95     float64
	VolumeApplicable, VolumePassed, DimensionsPassed                                 bool
	BuildMS, ReplayMS, DiagnosticsMS                                                 float64
	STLHash, DSHHash                                                                 string
}

func Replay(data []byte) ([]byte, error) {
	r, e := gzip.NewReader(bytes.NewReader(data))
	if e != nil {
		return nil, e
	}
	defer r.Close()
	z, _, e := s.SolveDeshimator(r, nil)
	if e != nil {
		return nil, e
	}
	if _, e = io.Copy(io.Discard, r); e != nil {
		return nil, e
	}
	var out bytes.Buffer
	if e = s.WriteSTL(&out, z.Mesh); e != nil {
		return nil, e
	}
	return out.Bytes(), nil
}
func Try(src s.Scan, c Context, action int) (s.BuildResult, Outcome) {
	o := Options(c, action)
	// -1 is the unmodified three-attempt reference.
	if action == -1 {
		o.AutoStructural = true
		o.Attempts = 3
	}
	stat := new(s.EdgeStudy)
	o.Study = stat
	st := time.Now()
	b, e := s.Build(src, o)
	y := Outcome{Action: action, BuildMS: ms(st), Seen: stat.Seen, Checked: stat.Proposed, Collapsed: stat.Executed}
	if e != nil {
		y.Error = e.Error()
		return b, y
	}
	p := b.Report
	st = time.Now()
	dupe, err := Replay(b.DSH)
	y.Exact = err == nil && bytes.Equal(b.STL, dupe)
	y.ReplayMS = ms(st)
	if !y.Exact {
		y.Error = fmt.Sprintf("replay mismatch: %v", err)
	}
	st = time.Now()
	y.STLHash = fmt.Sprintf("%x", sha256.Sum256(b.STL))
	y.DSHHash = fmt.Sprintf("%x", sha256.Sum256(b.DSH))
	y.Mode = p.Mode
	y.Geometry = p.GeometryPassed
	y.TargetMet = p.TargetMet
	y.Reduced = p.Reduced
	y.Accepted = p.Accepted
	y.SourceFree = p.SourceFree
	y.SourceCrossings = p.SourceInputCrossings
	y.OutputCrossings = p.Validation.Crossings
	y.SourcePinches = p.SourcePinchedVertices
	y.SourceWinding = p.SourceWindingErrors
	y.Pinches = p.OutputPinchedVertices
	y.Winding = p.OutputWindingErrors
	y.Topology = p.Output
	y.Output = p.Output.Triangles
	y.Recipe = len(b.DSH)
	y.Controls = p.Controls
	y.Curves = p.Curves
	y.Guides = p.CurvatureGuides
	in, out := c.Source, p.Output
	y.TopologyOK = out.Components == in.Components && out.Euler == in.Euler && out.NonManifold+out.Degenerate+out.DuplicateFaces+y.Pinches+y.Winding+y.OutputCrossings == 0
	if in.Boundary == 0 {
		y.TopologyOK = y.TopologyOK && out.Boundary == 0
	} else {
		y.TopologyOK = y.TopologyOK && p.BoundaryTrimApplied && out.Boundary > 0 && p.OutputBoundaryBadVertices == 0 && p.SourceBoundaryLoops == p.OutputBoundaryLoops
	}
	y.F = p.Detail.Area.P95 / p.NormalizedTolerance
	y.R = p.Detail.ReverseArea.P95 / p.NormalizedTolerance
	y.High = p.Detail.HighCurvature.P95 / p.NormalizedTolerance
	y.MaxF = p.Detail.Area.Max / p.NormalizedTolerance
	y.MaxR = p.Detail.ReverseArea.Max / p.NormalizedTolerance
	if len(p.Detail.WorstBins) > 0 {
		y.Local = p.Detail.WorstBins[0].Stats.P95 / p.NormalizedTolerance
	}
	y.Bounds = p.Dimensions.MaxError / p.SourceUnitGoal
	y.DimensionsPassed = p.Dimensions.Applicable && p.Dimensions.Passed
	y.VolumeApplicable = p.Volume.Applicable
	y.VolumePassed = p.Volume.Passed
	y.VolPct = p.Volume.RelativeChangePercent
	y.Vol = p.Volume.EquivalentDisplacement / p.SourceUnitGoal
	y.SignMean, y.Sign05, y.Sign95 = s.SignedResiduals(src, b.Mesh, 768)
	y.SignMean /= p.SourceUnitGoal
	y.Sign05 /= p.SourceUnitGoal
	y.Sign95 /= p.SourceUnitGoal
	y.Safe = y.Geometry && y.SourceFree && y.Exact && y.TopologyOK && y.DimensionsPassed && y.SourceCrossings <= 0 && (in.Boundary != 0 || y.VolumeApplicable && y.VolumePassed) && max(y.F, y.R, y.Local, y.High) <= 1+1e-12
	y.DiagnosticsMS = ms(st)
	return b, y
}

type Row struct {
	ID, Split, Group string
	Context          Context
	Outcomes         []Outcome
}

package policy

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"math"

	s "deshimator/solver"
)

const Inputs = 22

type X [Inputs]float32
type Gain [Count - 1]float32

func ratio(x, y float64) float64 { return x / max(1e-8, y) }
func flag(b bool) float64 {
	if b {
		return 1
	}
	return 0
}

// Evidence uses only the source and the first reconstruction. All distances
// are expressed in either extents, tolerance units, or ratios.
func Evidence(c Context, y Outcome) X {
	a := [Inputs]float64{
		c.Tolerance, c.Thickness, c.ThinSpan, c.Area / 10000, c.Area / float64(c.Target), float64(c.Target), float64(c.Source.Euler), c.Opposed,
		float64(y.Output) / float64(c.Target), ratio(float64(y.Controls), c.Area),
		y.F, y.R, y.High, y.Local, y.Bounds, y.Vol,
		ratio(y.High, y.F), ratio(y.Local, y.F), flag(y.TopologyOK), y.SignMean, y.Sign05, y.Sign95,
	}
	var result X
	for i, v := range a {
		result[i] = float32(v)
	}
	return result
}
func (y Outcome) Strict() bool   { return y.Safe && y.Accepted && y.Reduced && y.TargetMet && y.Exact }
func (y Outcome) Worst() float64 { return max(y.F, y.R, y.High, y.Local, y.Bounds, y.Vol) }
func (y Outcome) Cost() float64  { return y.BuildMS + y.ReplayMS + y.DiagnosticsMS }

// Loss resolves ties only after strict validity, geometry and topology.
// It never alters source tolerance, target or any acceptance flag.
func Loss(c Context, y Outcome) float64 {
	if !y.Exact || y.Output == 0 {
		return math.Inf(1)
	}
	avg := (y.F + y.R + y.High + y.Local + y.Bounds + y.Vol) / 6
	tail := max(math.Abs(y.Sign05), math.Abs(y.Sign95))
	budget := float64(y.Output) / float64(c.Target)
	return .5*y.Worst() + .35*avg + .1*tail + .05*math.Abs(y.SignMean) + .18*max(0., budget-1) + .012*budget
}
func Better(c Context, a, b Outcome) bool {
	if a.Strict() != b.Strict() {
		return a.Strict()
	}
	if a.Safe != b.Safe {
		return a.Safe
	}
	if a.Exact != b.Exact {
		return a.Exact
	}
	if a.TopologyOK != b.TopologyOK {
		return a.TopologyOK
	}
	return Loss(c, a) < Loss(c, b)
}
func Eligible(c Context, y Outcome) bool {
	if y.Strict() || !y.Exact || y.Mode != "curve-field" {
		return false
	}
	// No component handling, hole filling or invalid-source bypass.
	return c.Source.Components == 1 && c.Source.Boundary == 0 && c.Source.NonManifold+c.Source.Degenerate+c.Source.DuplicateFaces == 0 && y.SourceCrossings == 0 && y.SourcePinches+y.SourceWinding == 0
}

// Heuristic is fixed before scoring validation. Use more collapse freedom
// for severe triangle deficits, finer sampling for localized error, and
// constrained relocation for scale or displacement bias.
func Heuristic(c Context, y Outcome) int {
	if !Eligible(c, y) {
		return 0
	}
	b := float64(y.Output) / float64(c.Target)
	if !y.TopologyOK || c.Thickness < 3 || y.High > 2*y.F {
		return 4
	}
	if b > 1.8 {
		return 6
	}
	if b > 1.35 {
		return 5
	}
	return 2
}

type Node struct {
	Feature uint8 // 255 is a leaf
	Right   uint16
	Cut     float32
	Values  Gain
}
type Model [][]Node

func (m Model) Predict(x X) Gain {
	var out Gain
	for _, tree := range m {
		for i := 0; ; {
			v := tree[i]
			if v.Feature == 255 {
				for j, f := range v.Values {
					out[j] += f
				}
				break
			}
			if x[v.Feature] <= v.Cut {
				i++
			} else {
				i = int(v.Right)
			}
		}
	}
	for j := range out {
		out[j] /= float32(len(m))
	}
	return out
}
func (m Model) Rank(c Context, probe Outcome) [Count - 1]int {
	var order [Count - 1]int
	if !Eligible(c, probe) {
		return order
	}
	pred := m.Predict(Evidence(c, probe))
	for i := range order {
		j := i
		for j > 0 && pred[order[j-1]-1] < pred[i] {
			order[j] = order[j-1]
			j--
		}
		order[j] = i + 1
	}
	return order
}

func (m Model) MarshalBinary() ([]byte, error) {
	var buf bytes.Buffer
	buf.WriteString("DRP1")
	write := func(x any) {
		if e := binary.Write(&buf, binary.LittleEndian, x); e != nil {
			panic(e)
		}
	}
	write(uint16(len(m)))
	for _, t := range m {
		write(uint16(len(t)))
		for _, n := range t {
			write(n.Feature)
			if n.Feature == 255 {
				write(n.Values)
			} else {
				write(n.Right)
				write(n.Cut)
			}
		}
	}
	return buf.Bytes(), nil
}
func Decode(b []byte) (Model, error) {
	bad := errors.New("invalid outcome policy")
	if len(b) < 6 || string(b[:4]) != "DRP1" {
		return nil, bad
	}
	r := bytes.NewReader(b[4:])
	read := func(x any) bool { return binary.Read(r, binary.LittleEndian, x) == nil }
	finite := func(v float32) bool { return !math.IsNaN(float64(v)) && !math.IsInf(float64(v), 0) }
	var num uint16
	if !read(&num) || num < 1 || num > 256 {
		return nil, bad
	}
	out := make(Model, num)
	for i := range out {
		var k uint16
		if !read(&k) || k < 1 || k > 511 {
			return nil, bad
		}
		out[i] = make([]Node, k)
		for j := range out[i] {
			n := &out[i][j]
			if !read(&n.Feature) {
				return nil, bad
			}
			if n.Feature == 255 {
				if !read(&n.Values) {
					return nil, bad
				}
				for _, v := range n.Values {
					if !finite(v) {
						return nil, bad
					}
				}
			} else if n.Feature >= Inputs || !read(&n.Right) || n.Right <= uint16(j+1) || n.Right >= k || !read(&n.Cut) || !finite(n.Cut) {
				return nil, bad
			}
		}
	}
	if r.Len() != 0 {
		return nil, bad
	}
	return out, nil
}

type Decision struct {
	Context  Context
	Order    [Count - 1]int
	Tried    []Outcome
	Selected int
}

// Reconstruct runs the reference first. Budget counts complete builds,
// including the reference. Return diagnostic outcomes but no production
// mesh on a failure to meet every gate. A failed alternative cannot
// overwrite an existing better result.
func (m Model) Reconstruct(src s.Scan, target int, relative float64, budget int) (s.BuildResult, Decision, error) {
	var d Decision
	if len(m) == 0 || budget < 1 || budget > Count {
		return s.BuildResult{}, d, fmt.Errorf("invalid policy or candidate budget")
	}
	c, e := Prepare(src, target, relative)
	if e != nil {
		return s.BuildResult{}, d, e
	}
	d.Context = c
	best, y := Try(src, c, 0)
	d.Tried = append(d.Tried, y)
	d.Order = m.Rank(c, y)
	for _, a := range d.Order {
		if a == 0 || len(d.Tried) >= budget || y.Strict() {
			break
		}
		cand, z := Try(src, c, a)
		d.Tried = append(d.Tried, z)
		if Better(c, z, y) {
			best, y = cand, z
			d.Selected = a
		}
	}
	if !y.Strict() {
		return s.BuildResult{}, d, errors.New("no verified source-free result met the reduction and geometry requirements")
	}
	return best, d, nil
}

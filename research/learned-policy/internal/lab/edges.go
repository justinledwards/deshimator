package lab

import (
	s "deshimator/solver"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"os"
	"time"
)

type EdgeSet struct {
	ID                                                          string
	Count, Illegal, Seen, Checked, Collapsed                    int
	BeforeF, AfterF, BeforeR, AfterR, BeforeSigned, AfterSigned float64
}

func edgeLoss(e s.EdgeObservation) float64 {
	// Log measured displacement increase. The penalty on normal change is
	// small except for near-folds, which are still rejected independently.
	d := max(0., e.AfterF-e.BeforeF, e.AfterR-e.BeforeR) + .45*math.Abs(e.AfterSigned-e.BeforeSigned)
	if e.Illegal {
		d += .12
	}
	return math.Log(.001 + d + .04*e.Turn)
}

type EdgeSample struct {
	ID int32
	X  [14]float32
	Y  float32
}

func Collect(out io.Writer, log io.Writer, n int) error {
	j := 0
	var failure error
	Cases(0, n, func(c Case) {
		if failure != nil {
			return
		}
		t := time.Now()
		m := EdgeSet{ID: c.ID}
		obs := func(e s.EdgeObservation) {
			m.Count++
			if e.Illegal {
				m.Illegal++
			} else {
				m.BeforeF += e.BeforeF
				m.AfterF += e.AfterF
				m.BeforeR += e.BeforeR
				m.AfterR += e.AfterR
				m.BeforeSigned += e.BeforeSigned
				m.AfterSigned += e.AfterSigned
			}
			var sample EdgeSample
			sample.ID = int32(j)
			sample.Y = float32(edgeLoss(e))
			for k, v := range e.X {
				sample.X[k] = float32(v)
			}
			if err := binary.Write(out, binary.LittleEndian, sample); err != nil {
				failure = err
			}
		}
		study, e := s.NewEdgeStudy(c.Scan, obs)
		if e != nil {
			failure = e
			return
		}
		opt := s.BuildOptions{Target: c.Target, RelativeTolerance: c.Goal, DetailSamples: 25000, Attempts: 1, BoundaryTrim: true, Study: study}
		if j%2 == 1 {
			opt.Grid = 1.44
			opt.Spacing = 1.6
			opt.FitTolerance = .04
			opt.CollapseError = .17
			opt.AngleX = 17
			opt.AngleY = -26
		}
		_, e = s.Build(c.Scan, opt)
		if e != nil {
			failure = e
			return
		}
		m.Seen = study.Seen
		m.Checked = study.Proposed
		m.Collapsed = study.Executed
		if err := json.NewEncoder(log).Encode(m); err != nil {
			failure = err
		}
		fmt.Fprintf(os.Stderr, "%d %s n=%d rejected=%d ms=%d\n", j, c.ID, m.Count, m.Illegal, time.Since(t).Milliseconds())
		j++
	})
	return failure
}

// FitEdge learns a log local damage estimate. Center by component mesh so
// only within-mesh variation influences ordering. Do not fit an intercept.
func FitEdge(r io.Reader) (s.EdgeWeights, error) {
	type stats struct {
		sum   [15]float64
		count float64
	}
	means := make(map[int32]stats)
	var examples []EdgeSample
	for {
		var row EdgeSample
		e := binary.Read(r, binary.LittleEndian, &row)
		if e == io.EOF {
			break
		}
		if e != nil {
			return s.EdgeWeights{}, e
		}
		examples = append(examples, row)
		m := means[row.ID]
		m.count++
		for k, v := range row.X {
			m.sum[k] += float64(v)
		}
		m.sum[14] += float64(row.Y)
		means[row.ID] = m
	}
	var a [14][15]float64
	if len(examples) < 100 {
		return s.EdgeWeights{}, fmt.Errorf("too few edge examples")
	}
	for _, row := range examples {
		m := means[row.ID]
		var x [15]float64
		for k, v := range row.X {
			x[k] = float64(v)
		}
		x[14] = float64(row.Y)
		for k := range x {
			x[k] -= m.sum[k] / m.count
		}
		for i := range a {
			for j := range x {
				a[i][j] += x[i] * x[j]
			}
		}
	}
	for i := range a {
		a[i][i] = a[i][i]*1.015 + .001
	}
	for i := range a {
		f := a[i][i]
		for k := i; k < 15; k++ {
			a[i][k] /= f
		}
		for j := range a {
			if i != j {
				f = a[j][i]
				for k := i; k < 15; k++ {
					a[j][k] -= f * a[i][k]
				}
			}
		}
	}
	var w s.EdgeWeights
	for i := range w {
		w[i] = float64(float32(a[i][14]))
	}
	return w, nil
}

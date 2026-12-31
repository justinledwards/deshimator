package solve

import (
	"fmt"
	"math"
	"slices"
)

// subtypeSectionProbe summarizes a frozen chart's measured sections along its
// own winning normal. sectionBatchFaces keeps open feature traces and their
// original source face IDs, so this probe never closes a gap or invents a
// closed contour. Errors are measured on interior section samples, independent
// of the vertices used to fit the height model.
type subtypeSectionProbe struct {
	Levels   int
	Open     int
	Closed   int
	Segments int
	Samples  int
	FaceIDs  int
	Foreign  int
	RMS      float64
	P95      float64
	Max      float64
}

// subtypeChartSectionProbe slices the chart's measured face set along the
// frozen frame normal and compares those section samples with the frozen
// subtype winner. It returns an error when the section extraction itself
// fails, so a missing or non-graph probe is never silently treated as good.
func subtypeChartSectionProbe(p *part, c subtypeChart) (subtypeSectionProbe, error) {
	var probe subtypeSectionProbe
	if p == nil || p.m == nil || c.frame == nil || c.winner == nil {
		return probe, fmt.Errorf("missing frozen chart or winner")
	}
	faces := append([]int(nil), c.faces...)
	if len(faces) == 0 {
		faces = regionFaces(p, c.region)
	}
	if len(faces) == 0 {
		return probe, fmt.Errorf("chart has no measured faces")
	}
	slices.Sort(faces)
	faces = slices.Compact(faces)
	n := frameVec(c.frame.N)
	lo, hi := math.Inf(1), math.Inf(-1)
	for _, fi := range faces {
		if fi < 0 || fi >= p.m.Triangles {
			continue
		}
		for k := 0; k < 3; k++ {
			h := dot(point(p.m, p.m.Idx[3*fi+k]), n)
			lo, hi = min(lo, h), max(hi, h)
		}
	}
	if !(hi > lo) {
		return probe, fmt.Errorf("degenerate section range")
	}
	// Interior holdout planes: avoid the extreme support planes whose sections
	// collapse to edges or single triangles.
	fractions := []float64{.2, .35, .5, .65, .8}
	levels := make([]float64, len(fractions))
	for i, f := range fractions {
		levels[i] = lo + (hi-lo)*f
	}
	measured, err := sectionBatchFaces(p.m, n, levels, faces)
	if err != nil {
		return probe, err
	}
	probe.Levels = len(levels)
	seen := map[int]bool{}
	inChart := make(map[int]bool, len(faces))
	for _, fi := range faces {
		inChart[fi] = true
	}
	var ds []float64
	for _, m := range measured {
		if m.Err != nil {
			return probe, fmt.Errorf("section probe: %w", m.Err)
		}
		for _, tr := range m.Traces {
			if tr.Closed {
				probe.Closed++
			} else {
				probe.Open++
			}
			probe.Segments += max(0, len(tr.Points)-1)
			for _, fi := range tr.Faces {
				if inChart[fi] {
					seen[fi] = true
				} else {
					probe.Foreign++
				}
			}
			for i := 0; i+1 < len(tr.Points); i++ {
				a, b := tr.Points[i], tr.Points[i+1]
				for _, t := range []float64{0, .5, 1} {
					q := add(mul(a, 1-t), mul(b, t))
					u, v, z := subtypeFrameCoordinates(c.frame, q)
					f, dfu, dfv, ok := subtypeHeight(c.kind, c.winner.Coefficients, u, v)
					if !ok {
						continue
					}
					cosSlope := max(.25, 1/math.Sqrt(dfu*dfu+dfv*dfv+1))
					ds = append(ds, math.Abs(z-f)*c.frame.Scale*cosSlope)
				}
			}
		}
	}
	if len(ds) == 0 {
		return probe, fmt.Errorf("section probe produced no fitted samples")
	}
	slices.Sort(ds)
	probe.Samples = len(ds)
	probe.FaceIDs = len(seen)
	sumSq := 0.
	for _, d := range ds {
		sumSq += d * d
	}
	probe.RMS = math.Sqrt(sumSq / float64(len(ds)))
	probe.P95 = ds[int(math.Floor(float64(len(ds)-1)*.95))]
	probe.Max = ds[len(ds)-1]
	return probe, nil
}

func (s subtypeSectionProbe) info() string {
	if s.Levels == 0 {
		return "sec-probe-unavailable"
	}
	return fmt.Sprintf("sec%d-lv/open%d/closed%d/samples%d/p95%.4g/max%.4g/provenance%d/foreign%d", s.Levels, s.Open, s.Closed, s.Samples, s.P95, s.Max, s.FaceIDs, s.Foreign)
}

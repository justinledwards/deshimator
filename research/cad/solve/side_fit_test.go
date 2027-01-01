package solve

import (
	"math"
	"testing"

	"deshimator/research/holdouts/source-detail-bench/qa/audit"
	"deshimator/solver"
	mf "meshfeatures"
)

// The guide correction has to follow opposite signed displacements on
// the same surface, leaving the four boundary curves exactly unchanged.
func TestObliqueSide(t *testing.T) {
	f := channelFrame()
	const n = 12
	for _, scale := range []float64{.02, 17} {
		var pos []float64
		var idx []int
		for i := range 61 {
			u := float64(i) / 60
			for j := range 41 {
				v := float64(j) / 40
				d := .034 * math.Sin(u*math.Pi) * math.Sin(2*v*math.Pi)
				q := f.at(10*u*scale, (2+d)*scale, 4*v*scale)
				pos = append(pos, q[:]...)
				if i > 0 && j > 0 {
					a := i*41 + j
					idx = append(idx, a-42, a-41, a, a-42, a, a-1)
				}
			}
		}
		m := audit.Indexed(pos, idx)
		p := part{m: m, scale: m.ExtentDiameter(), report: &mf.Report{FaceRegion: make([]int, m.Triangles)}}
		rows := make([]station, n)
		for i := range rows {
			for j := range 4 {
				rows[i][1] = append(rows[i][1], f.at(10*scale*greville(i, n), 2*scale, 4*scale*float64(j)/3))
			}
		}
		h := hull{frame: f, ShellEvidence: &ShellEvidence{}}
		tree := m.Tree()
		r := p.fitSide(h, tree, rows, 1)
		if r.Gain == 0 || r.AfterP95 > .15*r.BeforeP95 || r.AfterPeak >= r.BeforePeak {
			t.Fatalf("side fit failed %+v", r)
		}
		for i, row := range rows {
			for j, q := range row[1] {
				if i != 0 && i != n-1 && j != 0 && j != sideControls-1 {
					continue
				}
				if math.Abs(f.local(q)[1]-2*scale) > 1e-11*scale {
					t.Fatal("moved shared boundary")
				}
			}
		}
	}
}

// Cut through a constant roll on a rotated, extruded plate. Retain no
// fillet when the independently probed stock is actually square.
func TestParentRailInsideTrim(t *testing.T) {
	f := channelFrame()
	for _, rounded := range []bool{false, true} {
		const r = .38
		var pos []float64
		var idx []int
		for i := range 65 {
			a := math.Pi * .5 * float64(i) / 64
			y, z := 3-r+r*math.Sin(a), r*(1-math.Cos(a))
			if !rounded {
				y = 3
			}
			for _, x := range []float64{-1, 2} {
				q := f.at(x, y, z)
				pos = append(pos, q[:]...)
			}
			if i > 0 {
				j := 2*i - 2
				idx = append(idx, j, j+1, j+3, j, j+3, j+2)
			}
		}
		m := audit.Indexed(pos, idx)
		p := part{m: m, scale: m.ExtentDiameter()}
		h := hull{frame: f, ShellEvidence: &ShellEvidence{}}
		s := Station{}
		wall := []V{{0, 3, r}, {0, 3, 2 * r}, {0, 3, 4 * r}}
		s.Sides[1] = Rail{InnerLow: wall[0], InnerHigh: wall[2]}
		a, ok := p.insideCorner(h, solver.ProbeSurface(m.Pos, m.Idx), s, 1, wall)
		if ok != rounded || (ok && math.Abs(a.radius-r) > .01*r) {
			t.Fatalf("rounded=%v detected=%v, radius=%v", rounded, ok, a.radius)
		}
	}
}

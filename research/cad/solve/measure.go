package solve

import (
	"encoding/binary"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"sort"
	"sync"

	"deshimator/research/holdouts/source-detail-bench/qa/audit"
	mf "meshfeatures"
)

// Repeat the historical three quadrature points on every stored triangle,
// independently from both the fitter and the global Halton check.
type Direction struct {
	Area, P95, P99, Max, MeanSigned, Coverage, Tight float64
}
type RegionResidual struct {
	Region                   int
	Surface, Feature, Status string
	Min, Max                 V
	Error                    Direction
	MissedArea               float64
}
type Measures struct {
	Tolerance                               float64
	Forward, Reverse                        Direction
	BestFitArea, AmbiguousArea, MissingArea float64
	HighestLoss                             []RegionResidual
}
type sample struct{ dist, signed, weight float64 }

func statistics(q []sample, goal float64) Direction {
	var r Direction
	for _, a := range q {
		r.Area += a.weight
		r.MeanSigned += a.weight * a.signed
		if a.dist <= goal {
			r.Coverage += a.weight
		}
		if a.dist <= goal*.1 {
			r.Tight += a.weight
		}
	}
	if r.Area == 0 {
		return r
	}
	r.MeanSigned /= r.Area
	r.Coverage /= r.Area
	r.Tight /= r.Area
	slices.SortFunc(q, func(a, b sample) int {
		if a.dist < b.dist {
			return -1
		}
		if a.dist > b.dist {
			return 1
		}
		return 0
	})
	n := 0.
	for _, a := range q {
		if n < r.Area*.95 {
			r.P95 = a.dist
		}
		if n < r.Area*.99 {
			r.P99 = a.dist
		}
		if a.weight > 0 {
			r.Max = a.dist
		}
		n += a.weight
	}
	return r
}
func measureSide(a, b *mesh, path string, goal float64, regions *mf.Report) (Direction, []RegionResidual, error) {
	tree := b.Tree()
	probes := make([]sample, a.Triangles*3)
	field := make([]byte, a.Triangles*8)
	var wg sync.WaitGroup
	workers := min(runtime.GOMAXPROCS(0), 8)
	for w := range workers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := w; i < a.Triangles; i += workers {
				t := a.Idx[3*i : 3*i+3]
				x, y, z := point(a, t[0]), point(a, t[1]), point(a, t[2])
				centroid := mul(add(add(x, y), z), 1./3)
				normal := cross(sub(y, x), sub(z, x))
				weight := norm(normal) / 6
				n := unit(normal)
				sum, err := 0., 0.
				for j, v := range [3]V{x, y, z} {
					p := mul(add(v, centroid), .5)
					d, _, near := tree.Nearest(audit.V(p))
					signed := dot(sub(V(near), p), n)
					probes[3*i+j] = sample{d, signed, weight}
					sum += signed
					err += d
				}
				binary.LittleEndian.PutUint32(field[8*i:], math.Float32bits(float32(sum/3)))
				binary.LittleEndian.PutUint32(field[8*i+4:], math.Float32bits(float32(err/3)))
			}
		}()
	}
	wg.Wait()
	if path != "" {
		if e := os.WriteFile(path, field, 0644); e != nil {
			return Direction{}, nil, e
		}
	}
	var rows []RegionResidual
	if regions != nil {
		grouped := make([][]sample, len(regions.Regions))
		for i, j := range regions.FaceRegion {
			if j >= 0 && j < len(grouped) {
				grouped[j] = append(grouped[j], probes[3*i:3*i+3]...)
			}
		}
		for i, v := range grouped {
			r := statistics(v, goal)
			if r.Area == 0 {
				continue
			}
			label := "ambiguous"
			if r.P95 <= goal*.1 && r.Coverage >= .999 {
				label = "close"
			} else if r.Coverage < .5 {
				label = "missing"
			}
			t := regions.Regions[i]
			rows = append(rows, RegionResidual{i, t.Surface, t.Feature, label, V(t.Min), V(t.Max), r, r.Area * (1 - r.Coverage)})
		}
		sort.SliceStable(rows, func(i, j int) bool { return rows[i].MissedArea > rows[j].MissedArea })
	}
	return statistics(probes, goal), rows, nil
}
func measure(dir string, c *Component, src, out *mesh) error {
	p := filepath.Join(dir, string(c.Part.ID))
	m := Measures{Tolerance: src.Diag * .0012}
	var err error
	var rows []RegionResidual
	m.Forward, rows, err = measureSide(src, out, p+"-forward.f32", m.Tolerance, c.regions)
	if err != nil {
		return err
	}
	m.Reverse, _, err = measureSide(out, src, p+"-reverse.f32", m.Tolerance, nil)
	if err != nil {
		return err
	}
	for _, r := range rows {
		switch r.Status {
		case "close":
			m.BestFitArea += r.Error.Area
		case "missing":
			m.MissingArea += r.Error.Area
		default:
			m.AmbiguousArea += r.Error.Area
		}
	}
	m.HighestLoss = rows[:min(10, len(rows))]
	c.Measures = &m
	return write(p+"-regions.json", rows)
}

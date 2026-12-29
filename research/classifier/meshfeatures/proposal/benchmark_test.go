package proposal_test

import (
	"os"
	"testing"

	"meshfeatures"
	"meshfeatures/forest"
	"meshfeatures/proposal"
)

var prediction forest.Prediction
var ranking proposal.Ranking
var family string

// Use exactly the patches on which the shipped role model was invoked.
// All timed descriptor passes reuse the same topology and source face lists.
func BenchmarkProposal(b *testing.B) {
	path := os.Getenv("BENCHY_STL")
	if path == "" {
		b.Skip("set BENCHY_STL to the classic 3DBenchy STL")
	}
	f, err := os.Open(path)
	if err != nil {
		b.Fatal(err)
	}
	defer f.Close()
	p, ix, err := meshfeatures.ReadSTL(f)
	if err != nil {
		b.Fatal(err)
	}
	report, err := meshfeatures.Analyze(p, ix, meshfeatures.Options{})
	if err != nil {
		b.Fatal(err)
	}
	probe, err := meshfeatures.NewPatchProbe(p, ix, meshfeatures.Options{})
	if err != nil {
		b.Fatal(err)
	}
	groups := make([][]int, len(report.Regions))
	for id, j := range report.FaceRegion {
		if j >= 0 {
			groups[j] = append(groups[j], id)
		}
	}
	var ids [][]int
	var old, raw, prepared [][]float64
	for i, region := range report.Regions {
		if region.Prediction == nil {
			continue
		}
		x, e := probe.Measure(groups[i])
		if e != nil {
			b.Fatal(e)
		}
		in, e := proposal.Inputs(x)
		if e != nil {
			b.Fatal(e)
		}
		ids = append(ids, groups[i])
		old = append(old, x[:len(meshfeatures.FeatureNames())])
		raw = append(raw, x)
		prepared = append(prepared, in[:])
	}
	if len(ids) == 0 {
		b.Fatal("no role predictions")
	}
	r, err := proposal.Default()
	if err != nil {
		b.Fatal(err)
	}
	data, err := os.ReadFile("structural.mfc")
	if err != nil {
		b.Fatal(err)
	}
	m, err := forest.LoadCompact(data)
	if err != nil {
		b.Fatal(err)
	}
	for _, v := range []struct {
		name    string
		rows    [][]float64
		predict func([]float64) (forest.Prediction, error)
	}{
		{"role_JSON", old, forest.Default().Predict},
		{"role_compact", old, forest.DefaultCompact().Predict},
		{"structural_compact", prepared, m.Predict},
	} {
		b.Run(v.name, func(b *testing.B) {
			b.ReportAllocs()
			i := 0
			for b.Loop() {
				a, e := v.predict(v.rows[i])
				if e != nil {
					b.Fatal(e)
				}
				prediction = a
				i = (i + 1) % len(ids)
			}
		})
	}
	b.Run("ranked", func(b *testing.B) {
		b.ReportAllocs()
		i := 0
		for b.Loop() {
			a, e := r.RankPatch(raw[i], len(ids[i]))
			if e != nil {
				b.Fatal(e)
			}
			ranking = a
			i = (i + 1) % len(ids)
		}
	})
	for _, method := range []string{"all_fits", "all_inspect"} {
		b.Run(method, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				for _, patch := range ids {
					if method == "all_fits" {
						x, e := probe.MeasureFits(patch)
						if e != nil {
							b.Fatal(e)
						}
						family = proposal.ResidualFirst(x, .002)
					} else {
						x, e := r.Inspect(probe, patch)
						if e != nil {
							b.Fatal(e)
						}
						ranking = x.Ranking
					}
				}
			}
			b.ReportMetric(float64(len(ids)), "patches/op")
		})
	}
}

func BenchmarkCompactLoad(b *testing.B) {
	for _, v := range []struct{ name, path string }{
		{"role", "../forest/model.mfc"}, {"structural", "structural.mfc"},
	} {
		raw, e := os.ReadFile(v.path)
		if e != nil {
			b.Fatal(e)
		}
		b.Run(v.name, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				if _, e := forest.LoadCompact(raw); e != nil {
					b.Fatal(e)
				}
			}
		})
	}
}

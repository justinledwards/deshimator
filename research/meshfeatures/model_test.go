package meshfeatures

import (
	"meshfeatures/forest"
	"os"
	"slices"
	"testing"
)

func TestTrainedForest(t *testing.T) {
	if !slices.Equal(FeatureNames(), forest.Default().Features) {
		t.Fatal("mismatched feature schema")
	}
	s := profile([]Vec{{2, -8, 0}, {2, -1, 0}, {1, 0, 0}, {-7, 0, 0}})
	pred, err := PredictPatch(s.p, s.idx, []int{2, 3}, Options{})
	if err != nil || pred.Label != "chamfer" {
		t.Fatal(pred, err)
	}
	if _, err := DescribePatch(s.p, s.idx, []int{1, 1}, Options{}); err == nil {
		t.Fatal("accepted duplicate patch faces")
	}
}
func TestIndependentSTLs(t *testing.T) {
	for _, test := range []struct {
		path          string
		bores, bevels int
	}{
		{"../c_beam_spool_holder/stl/bearing_coupon.stl", 1, 1},
		{"../delta_enclosure/output/hinge_door_leaf.stl", 3, 0},
		{"../sewing/output/buttons/four-hole-button/button-20mm.stl", 4, 0},
	} {
		t.Run(test.path, func(t *testing.T) {
			if _, err := os.Stat(test.path); os.IsNotExist(err) {
				t.Skip("optional workspace CAD fixture")
			}
			r := loadFixture(t, test.path).detect(t)
			for label, n := range map[string]int{"bore": test.bores, "chamfer": test.bevels} {
				got := matching(r, label)
				if len(got) != n {
					t.Fatalf("found %d of %d %ss", len(got), n, label)
				}
				for _, p := range got {
					if p.Prediction == nil || p.Prediction.Label != label {
						t.Errorf("forest prediction %v for %s", p.Prediction, label)
					}
					if label == "chamfer" {
						near(t, p.Model.Span, .3, .001)
					}
				}
			}
		})
	}
}

func TestAlternateForest(t *testing.T) {
	s := profile([]Vec{{0, 0, 0}, {0, 1, 0}})
	// Route a single prediction through the public API to verify that
	// the caller can replace the weights without touching global state.
	f := &forest.Forest{Version: 1, Features: FeatureNames(), Classes: []string{"a", "b"}, Trees: []forest.Tree{{{-1, 0, 1, 0}}}}
	r, err := AnalyzeWithForest(s.p, s.idx, Options{}, f)
	if err != nil || r.Regions[0].Prediction.Label != "b" {
		t.Fatal("custom model not used", err)
	}
	if s.detect(t).Regions[0].Prediction.Label == "b" {
		t.Fatal("bundled model changed")
	}
	f.Features[0] = "unknown"
	if _, err := AnalyzeWithForest(s.p, s.idx, Options{}, f); err == nil {
		t.Fatal("accepted incompatible feature schema")
	}
	if _, err := AnalyzeWithForest(s.p, s.idx, Options{}, nil); err == nil {
		t.Fatal("accepted nil model")
	}
}

func TestExportDescriptors(t *testing.T) {
	s := profile([]Vec{{2, -8, 0}, {2, -1, 0}, {1, 0, 0}, {-7, 0, 0}})
	r, err := Analyze(s.p, s.idx, Options{KeepDescriptors: true})
	if err != nil || !slices.Equal(r.DescriptorNames, FeatureNames()) {
		t.Fatal("missing descriptor schema", err)
	}
	for _, p := range r.Regions {
		got, err := forest.Default().Predict(p.Descriptor)
		if err != nil || p.Prediction == nil || got != *p.Prediction {
			t.Fatalf("descriptor prediction mismatch %v %v", got, err)
		}
	}
}

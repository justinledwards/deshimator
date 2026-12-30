package solver

import "testing"

func TestFeatureComparisonProtectsGuardedLocalError(t *testing.T) {
	b := SourceFeatureCandidateMetrics{Triangles: 1000, GeometryPassed: true, TargetMet: true, ForwardP95: .01, ReverseP95: .01, HighP95: .01, LocalP95: .02}
	c := b
	c.ForwardP95 = .009
	c.LocalP95 = .03
	if use, _ := preferFeatureCandidate(c, b, .1); use {
		t.Fatal("accepted worse local error")
	}
	c.LocalP95 = .02
	if use, _ := preferFeatureCandidate(c, b, .1); !use {
		t.Fatal("refused nonregressing candidate")
	}
	c.GeometryPassed = false
	if use, _ := preferFeatureCandidate(c, b, .1); use {
		t.Fatal("accepted invalid candidate")
	}
	c = b
	c.FlatRequested = true
	c.FlatTargetMet = false
	b.FlatRequested = true
	b.FlatTargetMet = true
	if use, _ := preferFeatureCandidate(c, b, .1); use {
		t.Fatal("lost verified flat requirement")
	}
}

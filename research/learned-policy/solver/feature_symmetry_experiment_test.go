package solver

import (
	"math"
	"testing"
)

func TestExactMirrorCertification(t *testing.T) {
	a := mirrorPath{FeatureStraightPath: FeatureStraightPath{[]Vec{{0, 2, 0}, {4, 2, 0}}, 4}}
	b := mirrorPath{FeatureStraightPath: FeatureStraightPath{[]Vec{{0, -2, 0}, {2, -2, 0}, {4, -2, 0}}, 4}}
	plane := MirrorPlane{Vec{0, 1, 0}, 0}
	if !certifyMirror(a, b, plane, .025) {
		t.Fatal("exact mirror across unequal tessellation rejected")
	}
	b.Points[1][2] = .03
	if certifyMirror(a, b, plane, .025) {
		t.Fatal("asymmetric interior incorrectly certified")
	}
}
func TestReflectionDiscovery(t *testing.T) {
	path := func(a, b Vec) FeatureStraightPath { return FeatureStraightPath{[]Vec{a, b}, norm(sub(a, b))} }
	p := []FeatureStraightPath{path(Vec{0, 3, 0}, Vec{4, 3, 0}), path(Vec{0, -3, 0}, Vec{4, -3, 0}), path(Vec{1, 2, 2}, Vec{1, 2, 5}), path(Vec{1, -2, 2}, Vec{1, -2, 5}), path(Vec{.3, 1, 8}, Vec{1.6, 2, 9})}
	r := FindFeatureReflection(p, nil, .1)
	if math.Abs(r.Plane.Normal[1]) < .999 || math.Abs(r.Plane.Offset) > 1e-9 || len(r.StrictPairs) != 2 {
		t.Fatalf("wrong reflection %+v", r)
	}
}
func TestFeatureSegmentIndex(t *testing.T) {
	paths := []FeatureStraightPath{{Points: []Vec{{-1, 0, 0}, {5, 0, 0}}, Length: 6}, {Points: []Vec{{1, 1, 1}, {1, 2, 3}}, Length: math.Sqrt(5)}}
	ix := newFeatureSegmentIndex(paths, .25)
	for _, p := range []Vec{{0.123, .02, 0}, {4.31, .23, 0}, {1, 1.1, 1.2}, {-.9, -.19, 0}} {
		want := math.Inf(1)
		for _, s := range ix.seg {
			want = min(want, pointLineDistance2(p, s[0], s[1]))
		}
		if math.Abs(ix.dist2(p)-want) > 1e-12 {
			t.Fatalf("index missed nearest segment %v", p)
		}
	}
}

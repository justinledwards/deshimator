package solver

import (
	"encoding/json"
	"math"
	"path/filepath"
	"testing"
)

func loadFeatureFixture(t *testing.T, name string) Scan {
	t.Helper()
	path := filepath.Join("..", "research", "holdouts", "feature-routes", "fixtures", name)
	s, err := LoadScan(path, 1)
	if err != nil {
		t.Fatalf("load %s: %v", name, err)
	}
	return s
}

func stripFeatureTimings(r *FeatureRoutesReport) {
	r.InputCheckMS, r.RouteGraphMS, r.ChainPrepMS = 0, 0, 0
	r.EvidenceMS, r.SectionMS, r.SmoothMS = 0, 0, 0
	r.RoutingMS, r.FitMS, r.TotalMS = 0, 0, 0
	r.Decision = nil
}

func TestFeatureGuideExtractionFixtures(t *testing.T) {
	cases := []struct {
		file                                  string
		guides, lines, arcs, circles, splines int
		closedCircles                         bool
	}{
		{"rounded_box__base.stl", 48, 24, 24, 0, 0, false},
		{"rounded_box__rot37_scale_trans.stl", 48, 24, 24, 0, 0, false},
		{"cylinder__base.stl", 4, 2, 2, 0, 0, false},
		{"cylinder__rot37_scale_trans.stl", 4, 2, 2, 0, 0, false},
		{"torus__base.stl", 50, 0, 0, 50, 0, true},
		{"torus__rot37_scale_trans.stl", 50, 0, 0, 50, 0, true},
		{"gear__base.stl", 2, 0, 0, 0, 2, false},
		{"gear__rot37_scale_trans.stl", 2, 0, 0, 0, 2, false},
		{"close_folds__base.stl", 24, 24, 0, 0, 0, false},
	}
	for _, tc := range cases {
		t.Run(tc.file, func(t *testing.T) {
			r, err := ExtractFeatureGuides(loadFeatureFixture(t, tc.file), DefaultFeatureRouteConfig())
			if err != nil {
				t.Fatal(err)
			}
			if !r.Supported || r.RejectionReason != "" {
				t.Fatalf("unsupported: %+v", r)
			}
			if len(r.Guides) != tc.guides || r.Lines != tc.lines || r.Arcs != tc.arcs ||
				r.Circles != tc.circles || r.Splines != tc.splines {
				t.Fatalf("counts got guides=%d lines=%d arcs=%d circles=%d splines=%d",
					len(r.Guides), r.Lines, r.Arcs, r.Circles, r.Splines)
			}
			for _, g := range r.Guides {
				if g.CompactBytes <= 0 || g.ControlPoints == 0 || g.Segments <= 0 {
					t.Fatalf("bad compactness %+v", g)
				}
				if !finite(g.Residuals.OnSurfaceMax) || !finite(g.Residuals.TwoWayMax) {
					t.Fatalf("non-finite residual %+v", g.Residuals)
				}
				if g.Residuals.SourceDiagonal <= 0 || g.Residuals.ResidualFraction < 0 {
					t.Fatalf("bad residual fields %+v", g.Residuals)
				}
				if tc.closedCircles && (!g.Closed || g.Kind != "circle" || g.Source != "curvature_line") {
					t.Fatalf("torus guide not closed curvature circle: %+v", g)
				}
			}
			if tc.file == "close_folds__base.stl" && (r.JoinAccepted != 0 || r.JoinComponentRejected == 0) {
				t.Fatalf("close folds joins not isolated: accepted=%d componentRejected=%d",
					r.JoinAccepted, r.JoinComponentRejected)
			}
		})
	}
}

func TestFeatureGuideDeterminism(t *testing.T) {
	for _, file := range []string{"rounded_box__base.stl", "torus__base.stl", "gear__base.stl"} {
		s := loadFeatureFixture(t, file)
		a, err := ExtractFeatureGuides(s, DefaultFeatureRouteConfig())
		if err != nil {
			t.Fatal(err)
		}
		b, err := ExtractFeatureGuides(s, DefaultFeatureRouteConfig())
		if err != nil {
			t.Fatal(err)
		}
		stripFeatureTimings(&a)
		stripFeatureTimings(&b)
		ja, _ := json.Marshal(a)
		jb, _ := json.Marshal(b)
		if string(ja) != string(jb) {
			t.Fatalf("non-deterministic output for %s", file)
		}
	}
}

func circleRoute(cx, cy, cz, radius float64, n int, a0, a1 float64) []Vec {
	out := make([]Vec, n+1)
	for i := 0; i <= n; i++ {
		a := a0 + (a1-a0)*float64(i)/float64(n)
		out[i] = Vec{cx + radius*math.Cos(a), cy + radius*math.Sin(a), cz}
	}
	if a1-a0 >= 2*math.Pi-1e-9 {
		out = out[:n]
	}
	return out
}

func TestGuideFittingPrimitives(t *testing.T) {
	// Straight line.
	line := []Vec{{0, 0, 0}, {2, 0, 0}, {5, 0, 0}, {10, 0, 0}}
	g, ok := fitRouteCurve(line, false, 0.25)
	if !ok || g.kind != "line" || g.segments != 1 {
		t.Fatalf("line fit failed: %+v", g)
	}
	if g.length < 9.99 || g.length > 10.01 {
		t.Fatalf("line length %v", g.length)
	}
	// Open quarter-circle arc.
	arc := circleRoute(0, 0, 0, 5, 16, 0, math.Pi/2)
	g, ok = fitRouteCurve(arc, false, 0.25)
	if !ok || g.kind != "arc" {
		t.Fatalf("arc fit failed: kind=%s ok=%v", g.kind, ok)
	}
	if math.Abs(g.circle.radius-5) > 1e-3 || norm(g.circle.center) > 1e-3 {
		t.Fatalf("arc params radius=%v center=%v", g.circle.radius, g.circle.center)
	}
	if g.segments != 1 {
		t.Fatalf("arc segments %d", g.segments)
	}
	// Closed circle.
	circ := circleRoute(0, 0, 0, 3, 48, 0, 2*math.Pi)
	g, ok = fitRouteCurve(circ, true, 0.25)
	if !ok || g.kind != "circle" || !g.closed {
		t.Fatalf("circle fit failed: %+v", g)
	}
	if math.Abs(g.circle.radius-3) > 1e-3 || !g.closed {
		t.Fatalf("circle params radius=%v closed=%v", g.circle.radius, g.closed)
	}
	// Smooth 3D spline/polyline.
	var spline []Vec
	for i := 0; i < 30; i++ {
		u := float64(i) / 29
		spline = append(spline, Vec{u * 12, 2 * math.Sin(u*2*math.Pi), math.Cos(u * math.Pi)})
	}
	g, ok = fitRouteCurve(spline, false, 0.05)
	if !ok || g.kind != "spline" {
		t.Fatalf("spline fit failed: %+v", g)
	}
	if len(g.controls) < 4 || g.segments < 1 {
		t.Fatalf("spline controls=%d segments=%d", len(g.controls), g.segments)
	}
	if norm(sub(g.controls[0], spline[0])) > 1e-9 || norm(sub(g.controls[len(g.controls)-1], spline[len(spline)-1])) > 1e-9 {
		t.Fatalf("spline endpoints not preserved")
	}
	// Endpoint tangents approximately match source first/last segments.
	srcT0 := unit(sub(spline[1], spline[0]))
	srcT1 := unit(sub(spline[len(spline)-1], spline[len(spline)-2]))
	if dot(g.startT, srcT0) < 0.99 || dot(g.endT, srcT1) < 0.99 {
		t.Fatalf("spline endpoint tangents not kept: dot %.4f %.4f", dot(g.startT, srcT0), dot(g.endT, srcT1))
	}
	if bsplineOpenResidual(spline, g.controls) > 0.25 {
		t.Fatalf("spline residual too high: %v", bsplineOpenResidual(spline, g.controls))
	}
}

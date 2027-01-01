package solve

import (
	"math"
	"os"
	"path/filepath"
	"testing"

	"deshimator/research/holdouts/source-detail-bench/qa/audit"
)

// A rolled edge profile for an extruded channel. Each turn is sampled as
// a circle, independently of the fitter and of the replay spline basis.
func channelProfile(angle float64) []V {
	p := []V{{0, 3, 0}, {0, 3, 2}}
	arc := func(start, stop, r float64) {
		a := p[len(p)-1]
		for i := 1; i <= 13; i++ {
			v := start + (stop-start)*math.Pow(float64(i)/13, 1.12)
			p = append(p, add(a, V{0, r * (math.Cos(v) - math.Cos(start)), r * (math.Sin(v) - math.Sin(start))}))
		}
	}
	arc(math.Pi, math.Pi/2, .14)
	p = append(p, add(p[len(p)-1], V{0, .13, 0}))
	arc(-math.Pi/2, angle, .18)
	p = append(p, add(p[len(p)-1], V{0, -1.34 * math.Sin(angle), 1.34 * math.Cos(angle)}))
	arc(angle, math.Pi/2, .15)
	p = append(p, add(p[len(p)-1], V{0, -.75, 0}))
	return p
}

// Both diagonal patterns and both open trace directions. Put the
// initial label boundary well below the actual lower tangency.
func channelWall(t *testing.T, f frame, scale, angle float64, k int, reverse bool) railFit {
	t.Helper()
	side := float64(2*k - 1)
	profile := channelProfile(angle)
	var pos []float64
	var idx []int
	outer := 0.
	for i, p := range profile {
		outer = max(outer, p[1])
		for _, x := range []float64{-1, 1.78} {
			q := f.at(x*scale, side*p[1]*scale, p[2]*scale)
			pos = append(pos, q[:]...)
		}
		if i == 0 {
			continue
		}
		j := 2*i - 2
		if i%2 == 0 {
			idx = append(idx, j, j+1, j+3, j, j+3, j+2)
		} else {
			idx = append(idx, j, j+1, j+2, j+2, j+1, j+3)
		}
	}
	if reverse {
		for i := 0; i < len(idx)/2; i++ {
			j := len(idx) - 1 - i
			idx[i], idx[j] = idx[j], idx[i]
		}
	}
	m := audit.Indexed(pos, idx)
	traces, err := sectionTraces(m, f.u, dot(f.u, f.o), nil, nil)
	if err != nil || len(traces) != 1 || traces[0].Closed {
		t.Fatalf("unexpected open channel trace %d %v", len(traces), err)
	}
	z := profile[len(profile)-1][2] * scale
	seed := Rail{Lip: V{0, side * 3 * scale, z}, Shoulder: V{0, side * 3 * scale, 1.62 * scale}, OuterLip: V{0, outer * side * scale, z}}
	q := traceWall(f, traces, seed, k)
	fit, ok := parentRail(q, z-seed.Shoulder[2])
	if !ok {
		t.Fatalf("no fit for angle %v scale %v reverse %v (%d points, error %.5g)", angle, scale, reverse, len(q), fit.HeldOut)
	}
	if fit.Triangles < 12 || fit.HeldOut > .017*scale || math.Abs(fit.WallLength/scale-1.34) > .08 {
		t.Fatalf("wrong support, residual or length: %v %g %g", fit.Triangles, fit.HeldOut/scale, fit.WallLength/scale)
	}
	if norm(sub(fit.Sharp[0], mul(V{0, 3, 2.14}, scale))) > .02*scale {
		t.Fatalf("wrong virtual shoulder %v", fit.Sharp[0])
	}
	for j := 7; j <= 9; j++ {
		d := unit(sub(fit.Poles[j], fit.Poles[j-1]))
		if dot(d, V{0, -math.Sin(angle), math.Cos(angle)}) < .99999 {
			t.Fatalf("incorrect slope %v", d)
		}
	}
	return fit
}

func channelFrame() frame {
	u := unit(V{.48, -.73, .61})
	v, n := basis(u)
	return frame{V{14.1, -23.8, 9.3}, u, v, n}
}

func TestParentRailChannel(t *testing.T) {
	for _, angle := range []float64{.19, 0, -.12} {
		for k := range 2 {
			for _, scale := range []float64{.001, 1, 128} {
				a := channelWall(t, channelFrame(), scale, angle, k, false)
				b := channelWall(t, channelFrame(), scale, angle, k, true)
				for i := range a.Poles {
					if norm(sub(a.Poles[i], b.Poles[i])) > scale*1e-8 {
						t.Fatal("fit depends on face order")
					}
				}
			}
		}
	}
	var straight profileRun
	for i := -80; i <= 80; i++ {
		s := float64(i) / 40
		straight = append(straight, runPoint{s, V{0, 4 + s*.12, s}, i + 80})
	}
	if _, ok := parentRail(straight, 1); ok {
		t.Fatal("invented rolled edge on straight wall")
	}
}

func TestSideKnotInsertion(t *testing.T) {
	c := []V{{3, .7, 0}, {-.5, 4, 3}, {1, 2, 6}, {.4, -.7, 7}, {0, 2, 8}}
	net := make(sideNet, 9)
	for i := range net {
		net[i] = refineSide(c)
	}
	for i := range 101 {
		u := float64(i) * .01
		if norm(sub(net.sample(1-u, u), cubic(c, u))) > 1e-12 {
			t.Fatal("knot insertion moved side")
		}
	}
	if net[0][sideControls] != c[4] {
		t.Fatal("rail control changed")
	}
}

// Unrelated asymmetric channel. Replay only measured controls, with the
// same trimmed native closure and exported triangle gates as discovery.
func TestNativeChannel(t *testing.T) {
	modules := os.Getenv("CADIR_BREPJS_NODE_MODULES")
	if modules == "" {
		t.Skip("set CADIR_BREPJS_NODE_MODULES for pinned kernel")
	}
	f := channelFrame()
	rows := make([]station, 7)
	for k, angle := range []float64{.12, -.07} {
		wall := channelWall(t, f, 1, angle, k, true)
		for i := range rows {
			x := float64(i) * 2
			sign := float64(2*k - 1)
			side := []V{f.at(x, 3*sign, 0), f.at(x, 3*sign, .65), f.at(x, 3*sign, 1.3)}
			for _, pt := range wall.Poles {
				side = append(side, f.at(x, pt[1]*sign, pt[2]))
			}
			rows[i][k] = refineSide(side)
		}
	}
	b := newBuilder(&part{id: "channel", area: 340}, "measured-shell")
	body := b.skin("outer", rows, sideBasis())
	g := b.finish(body, .006, .17)
	dir := t.TempDir()
	file := filepath.Join(dir, "graph.json")
	if err := write(file, g); err != nil {
		t.Fatal(err)
	}
	report, err := RunWithOptions(t.Context(), "replay", file, filepath.Join(dir, "native"), modules, Options{CheckDeflections: true})
	if err != nil {
		t.Fatal(err)
	}
	c := report.Parts[0]
	if c.Status != "replayed" || len(c.Deflections) != 3 || c.Output.Topology.Euler != 2 || !c.Output.SelfValid {
		t.Fatalf("invalid output %s %v", c.Reason, c.Output.SelfReasons)
	}
}

package solver

import (
	"bytes"
	"encoding/json"
	"reflect"
	"testing"
)

// The legacy public JSON stream deliberately requires metadata before the curve
// array. Use an explicit wire shape rather than json.Marshal(Recipe), whose
// current field order places quantization metadata after the curves.
func legacyStreamFixture(tb testing.TB) ([]byte, []byte, Config) {
	tb.Helper()
	scan, err := Demo("torus")
	if err != nil {
		tb.Fatal(err)
	}
	scan, _, err = Normalize(scan)
	if err != nil {
		tb.Fatal(err)
	}
	r, _, err := MeasureSurface(RefineForMeasurement(scan, 3), 2.0, 120)
	if err != nil {
		tb.Fatal(err)
	}
	r = QuantizeRecipe(r, 128, 512)
	wire := struct {
		Lo          Vec     `json:"lo"`
		Hi          Vec     `json:"hi"`
		Scale       float64 `json:"scale"`
		NormalScale float64 `json:"normalScale"`
		Curves      []Curve `json:"curves"`
	}{r.Lo, r.Hi, r.Scale, r.NormalScale, r.Curves}
	text, err := json.Marshal(wire)
	if err != nil {
		tb.Fatal(err)
	}
	var bin bytes.Buffer
	if err = EncodeBinaryRecipe(&bin, r); err != nil {
		tb.Fatal(err)
	}
	c := Config{Step: 1.3, Support: 2.8, SampleStep: .45, Offset: Vec{.2, .4, .6},
		Simplify: SimplifyConfig{Rounds: 32, MaxTriangles: 3000, MaxError: .11, MaxEdge: 6.5, MinDot: .65}}
	return text, bin.Bytes(), c
}

func TestLegacyStreamDecodedSamples(t *testing.T) {
	text, bin, c := legacyStreamFixture(t)
	jr, jp, js, err := readSamples(bytes.NewReader(text), c)
	if err != nil {
		t.Fatal(err)
	}
	br, bp, bs, err := ReadBinarySamples(bytes.NewReader(bin), c)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(jr, br) || !reflect.DeepEqual(jp, bp) || js.Curves != bs.Curves || js.Controls != bs.Controls || js.Closed != bs.Closed {
		t.Fatal("legacy JSON and binary readers disagree on identical quantized source")
	}
	t.Logf("same %d sampled points from %d curves; raw JSON=%d bytes, binary=%d bytes", len(jp), js.Curves, len(text), len(bin))

	// Legacy and current solvers use different collapse/repair paths; check
	// both paths independently, not byte-identity across different algorithms.
	legacy, err := SolveStream(bytes.NewReader(text), c)
	if err != nil {
		t.Fatal(err)
	}
	current, err := SolveBinaryStream(bytes.NewReader(bin), c)
	if err != nil {
		t.Fatal(err)
	}
	// DSHM1 is a raw control stream and lacks solver settings; it remains
	// compatible with an explicit config, while the standalone reader refuses it.
	if _, _, err = SolveDeshimator(bytes.NewReader(bin), nil); err == nil {
		t.Fatal("DSHM1 without config was accepted as self-contained")
	}
	replayed, _, err := SolveDeshimator(bytes.NewReader(bin), &c)
	if err != nil || !reflect.DeepEqual(replayed.Mesh.Position, current.Mesh.Position) || !reflect.DeepEqual(replayed.Mesh.Index, current.Mesh.Index) {
		t.Fatalf("explicit DSHM1 compatibility replay failed: %v", err)
	}
	if !reflect.DeepEqual(legacy.Mesh.Position, current.Mesh.Position) || !reflect.DeepEqual(legacy.Mesh.Index, current.Mesh.Index) {
		t.Fatal("identical decoded samples changed output with common collapse settings")
	}
	source, err := Demo("torus")
	if err != nil {
		t.Fatal(err)
	}
	source, _, err = Normalize(source)
	if err != nil {
		t.Fatal(err)
	}
	for name, r := range map[string]Result{"legacy JSON": legacy, "current binary": current} {
		if r.Mesh.Triangles == 0 || r.Stream == nil || r.Stream.Controls != js.Controls {
			t.Fatalf("%s: missing mesh/stream counters", name)
		}
		top := TopologyOf(r.Mesh.Position, r.Mesh.Index)
		fans, winding := ManifoldFans(r.Mesh.Index, r.Mesh.Vertices)
		if top.Boundary != 0 || top.NonManifold != 0 || top.Degenerate != 0 || top.DuplicateFaces != 0 || top.Components != 1 || top.Euler != 0 || fans != 0 || winding != 0 || makeTree(r.Mesh.Position, r.Mesh.Index).crossings() != 0 {
			t.Fatalf("%s: closed torus topology failed: %+v", name, top)
		}
		detail := ValidateDetail(source, r.Mesh, 4096)
		if detail.Area.P95 > .5 {
			t.Fatalf("%s: surface P95 %.6f > .5", name, detail.Area.P95)
		}
		t.Logf("%s: triangles=%d topology=%+v P95=%.6f", name, r.Mesh.Triangles, top, detail.Area.P95)
	}
	if _, err = SolveStream(bytes.NewReader(text[:len(text)/2]), c); err == nil {
		t.Fatal("accepted truncated JSON control stream")
	}
	if _, err = SolveBinaryStream(bytes.NewReader(bin[:len(bin)/2]), c); err == nil {
		t.Fatal("accepted truncated binary control stream")
	}
}

func BenchmarkLegacyStreamDecode(b *testing.B) {
	text, bin, c := legacyStreamFixture(b)
	b.Run("JSON", func(b *testing.B) {
		b.ReportAllocs()
		b.SetBytes(int64(len(text)))
		for i := 0; i < b.N; i++ {
			if _, _, _, err := readSamples(bytes.NewReader(text), c); err != nil {
				b.Fatal(err)
			}
		}
	})
	b.Run("Binary", func(b *testing.B) {
		b.ReportAllocs()
		b.SetBytes(int64(len(bin)))
		for i := 0; i < b.N; i++ {
			if _, _, _, err := ReadBinarySamples(bytes.NewReader(bin), c); err != nil {
				b.Fatal(err)
			}
		}
	})
}

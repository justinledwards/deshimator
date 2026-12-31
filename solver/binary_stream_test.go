package solver

import (
	"bytes"
	"reflect"
	"testing"
)

// Use the same measured torus used to compare the retired JSON path with the
// binary stream at checkpoint d7d8052. Preserve the binary recipe regression.
func binaryStreamFixture(tb testing.TB) ([]byte, Config, Scan) {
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
	var bin bytes.Buffer
	if err = EncodeBinaryRecipe(&bin, r); err != nil {
		tb.Fatal(err)
	}
	c := Config{Step: 1.3, Support: 2.8, SampleStep: .45, Offset: Vec{.2, .4, .6},
		Simplify: SimplifyConfig{Rounds: 32, MaxTriangles: 3000, MaxError: .11, MaxEdge: 6.5, MinDot: .65}}
	return bin.Bytes(), c, scan
}

func TestBinaryStreamDecodedSamples(t *testing.T) {
	bin, c, source := binaryStreamFixture(t)
	_, points, stats, err := ReadBinarySamples(bytes.NewReader(bin), c)
	if err != nil {
		t.Fatal(err)
	}
	// The previous decoder comparison established these counts and validated
	// the binary reconstruction from this exact synthetic fixture.
	if len(points) != 55898 || stats.Curves != 1658 {
		t.Fatalf("sample count changed: %d points, %d curves", len(points), stats.Curves)
	}
	current, err := SolveBinaryStream(bytes.NewReader(bin), c)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err = SolveDeshimator(bytes.NewReader(bin), nil); err == nil {
		t.Fatal("DSHM1 without config was accepted as self-contained")
	}
	replayed, _, err := SolveDeshimator(bytes.NewReader(bin), &c)
	if err != nil || !reflect.DeepEqual(replayed.Mesh.Position, current.Mesh.Position) || !reflect.DeepEqual(replayed.Mesh.Index, current.Mesh.Index) {
		t.Fatalf("explicit DSHM1 replay failed: %v", err)
	}
	if current.Mesh.Triangles != 3000 || current.Stream == nil || current.Stream.Controls != stats.Controls {
		t.Fatal("triangle target or stream counters changed")
	}
	top := TopologyOf(current.Mesh.Position, current.Mesh.Index)
	fans, winding := ManifoldFans(current.Mesh.Index, current.Mesh.Vertices)
	if top.Boundary != 0 || top.NonManifold != 0 || top.Degenerate != 0 || top.DuplicateFaces != 0 || top.Components != 1 || top.Euler != 0 || fans != 0 || winding != 0 || makeTree(current.Mesh.Position, current.Mesh.Index).crossings() != 0 {
		t.Fatalf("closed torus topology failed: %+v", top)
	}
	detail := ValidateDetail(source, current.Mesh, 4096)
	if detail.Area.P95 > .5 {
		t.Fatalf("surface P95 %.6f > .5", detail.Area.P95)
	}
	t.Logf("binary: %d sampled points, %d curves, %d triangles, P95=%.6f", len(points), stats.Curves, current.Mesh.Triangles, detail.Area.P95)
	if _, err = SolveBinaryStream(bytes.NewReader(bin[:len(bin)/2]), c); err == nil {
		t.Fatal("accepted truncated binary control stream")
	}
}

func BenchmarkBinaryStreamDecode(b *testing.B) {
	bin, c, _ := binaryStreamFixture(b)
	b.ReportAllocs()
	b.SetBytes(int64(len(bin)))
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, _, _, err := ReadBinarySamples(bytes.NewReader(bin), c); err != nil {
			b.Fatal(err)
		}
	}
}

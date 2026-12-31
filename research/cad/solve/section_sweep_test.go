package solve

import (
	"math"
	"os"
	"sort"
	"testing"
	"time"

	"deshimator/research/holdouts/source-detail-bench/qa/audit"
)

func sectionTube(rings, sides int) *mesh {
	var pos []float64
	var idx []int
	for i := 0; i <= rings; i++ {
		z := float64(i) / float64(rings) * 20
		r := 3. + .25*math.Sin(z/3)
		for j := 0; j < sides; j++ {
			a := 2 * math.Pi * float64(j) / float64(sides)
			pos = append(pos, r*math.Cos(a), r*math.Sin(a), z)
			if i < rings {
				k := (j + 1) % sides
				a, b := i*sides+j, i*sides+k
				c, d := (i+1)*sides+j, (i+1)*sides+k
				idx = append(idx, a, b, d, a, d, c)
			}
		}
	}
	bottom := len(pos) / 3
	pos = append(pos, 0, 0, 0, 0, 0, 20)
	for j := 0; j < sides; j++ {
		k := (j + 1) % sides
		idx = append(idx, bottom, k, j, bottom+1, rings*sides+j, rings*sides+k)
	}
	return audit.Indexed(pos, idx)
}

func compareSections(t *testing.T, m *mesh, n V, levels []float64) {
	t.Helper()
	batch, err := sectionBatch(m, n, levels)
	if err != nil {
		t.Fatal(err)
	}
	u, v := basis(n)
	for i, h := range levels {
		expected := section(m, n, h)
		got := batch[i].Loops
		if len(got) != len(expected) {
			t.Fatalf("plane %.8g: loops %d != %d", h, len(got), len(expected))
		}
		// The stitcher can choose a different first point at coincident ring
		// vertices. Compare sorted areas and all vertices geometrically.
		a, b := measuredLoops(expected, n, 1e-9, 1e-9), measuredLoops(got, n, 1e-9, 1e-9)
		if len(a) != len(b) {
			t.Fatalf("cleaned loops differ at %g", h)
		}
		for j := range a {
			if math.Abs(a[j].area-b[j].area) > 1e-8*max(1, a[j].area) || loopHausdorff(a[j].points, b[j].points, u, v) > 1e-8 {
				t.Fatalf("geometry differs at %g", h)
			}
		}
	}
}
func TestSectionBatchParity(t *testing.T) {
	m := sectionTube(32, 48)
	levels := []float64{-10, 0, .625, 1.2, 5, 10, 12.302, 19.9, 20, 30}
	compareSections(t, m, V{0, 0, 1}, levels)
	compareSections(t, m, unit(V{.71, .34, 1}), levels)
	compareSections(t, m, unit(V{-.5, .92, .12}), levels)
	if _, err := sectionBatch(m, V{0, 0, 1}, []float64{2, 1}); err == nil {
		t.Fatal("unsorted levels accepted")
	}
}
func TestSectionBatchRealMesh(t *testing.T) {
	path := os.Getenv("CADIR_CASE")
	if path == "" {
		t.Skip("set CADIR_CASE for a real mesh")
	}
	m, err := audit.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	m = components(m)[0]
	for _, n := range []V{{1, 0, 0}, {0, 1, 0}, {0, 0, 1}, unit(V{.3, .6, .8})} {
		lo, hi := math.Inf(1), math.Inf(-1)
		for i := range len(m.Pos) / 3 {
			d := dot(point(m, i), n)
			lo = min(lo, d)
			hi = max(hi, d)
		}
		levels := make([]float64, 41)
		for i := range levels {
			levels[i] = lo + (hi-lo)*(float64(i)+.5)/float64(len(levels))
		}
		sort.Float64s(levels)
		start := time.Now()
		batch, err := sectionBatch(m, n, levels)
		if err != nil {
			t.Fatal(err)
		}
		fast := time.Since(start)
		start = time.Now()
		for _, h := range levels {
			_ = section(m, n, h)
		}
		slow := time.Since(start)
		total := 0
		for _, s := range batch {
			total += s.Faces
		}
		t.Logf("axis %v, %d planes, %d intersecting of %d possible face-plane pairs: batch %v, individual %v", n, len(levels), total, len(levels)*m.Triangles, fast, slow)
		compareSections(t, m, n, levels)
	}
}

func BenchmarkSectionBatch(b *testing.B) {
	m := sectionTube(512, 128)
	levels := make([]float64, 128)
	for i := range levels {
		levels[i] = 20 * (float64(i) + .3) / float64(len(levels))
	}
	n := V{0, 0, 1}
	b.Run("interval-buckets", func(b *testing.B) {
		for range b.N {
			_, _ = sectionBatch(m, n, levels)
		}
	})
	b.Run("full-scans", func(b *testing.B) {
		for range b.N {
			for _, h := range levels {
				_ = section(m, n, h)
			}
		}
	})
}

func TestSectionBatchOpenGuide(t *testing.T) {
	// A planar parent patch, not a solid: retain the open intersection line
	// and its source face IDs instead of throwing away the guide.
	m := audit.Indexed([]float64{0, 0, 0, 2, 0, 0, 2, 0, 2, 0, 0, 2}, []int{0, 1, 2, 0, 2, 3})
	raw, err := sectionBatchFaces(m, V{0, 0, 1}, []float64{.5, 1, 1.5}, []int{0, 1})
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range raw {
		if s.Err != nil || len(s.Traces) != 1 || s.Traces[0].Closed || len(s.Loops) != 0 {
			t.Fatalf("expected open guide, got %+v", s)
		}
		tr := s.Traces[0]
		if len(tr.Faces) != 2 || len(tr.Points) != 3 || math.Abs(norm(sub(tr.Points[0], tr.Points[2]))-2) > 1e-12 {
			t.Fatalf("wrong guide: %+v", tr)
		}
		if tr.Faces[0] == tr.Faces[1] {
			t.Fatal("source provenance lost")
		}
	}
	one, err := sectionBatchFaces(m, V{0, 0, 1}, []float64{1}, []int{1})
	if err != nil || len(one[0].Traces) != 1 || len(one[0].Traces[0].Faces) != 1 || one[0].Traces[0].Faces[0] != 1 {
		t.Fatalf("selected face provenance: %+v, %v", one, err)
	}
}

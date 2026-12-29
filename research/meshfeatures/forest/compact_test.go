package forest

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"math"
	"math/rand"
	"os"
	"reflect"
	"testing"
)

func TestCompactExact(t *testing.T) {
	f := Default()
	c, e := CompileCompact(f)
	if e != nil {
		t.Fatal(e)
	}
	b, e := EncodeCompact(c)
	if e != nil {
		t.Fatal(e)
	}
	if !bytes.Equal(b, bundledCompact) {
		t.Fatal("embedded compact model is stale; run go generate ./forest")
	}
	d, e := LoadCompact(b)
	if e != nil {
		t.Fatal(e)
	}
	if !reflect.DeepEqual(c, d) {
		t.Fatal("binary roundtrip differs")
	}
	rng := rand.New(rand.NewSource(12345))
	check := func(x []float64) {
		a, e := f.Votes(x)
		if e != nil {
			t.Fatal(e)
		}
		b, e := d.Votes(x)
		if e != nil || !reflect.DeepEqual(a, b) {
			t.Fatalf("votes mismatch %v %v %v", a, b, e)
		}
	}
	for i := 0; i < 10000; i++ {
		x := make([]float64, len(f.Features))
		for j := range x {
			x[j] = rng.NormFloat64() * 4
		}
		check(x)
	}
	// Exact split values and adjacent floating point numbers. No quantization.
	x := make([]float64, len(f.Features))
	for _, tree := range f.Trees {
		for _, n := range tree {
			if n[0] < 0 {
				continue
			}
			k := int(n[0])
			for _, v := range []float64{n[1], math.Nextafter(n[1], math.Inf(-1)), math.Nextafter(n[1], math.Inf(1))} {
				x[k] = v
				check(x)
			}
		}
	}
	for _, n := range []int{0, 1, 4, 7, len(b) - 1} {
		if _, e = LoadCompact(b[:n]); e == nil {
			t.Fatalf("accepted truncated %d", n)
		}
	}
	if _, e = LoadCompact(append(b, 0)); e == nil {
		t.Fatal("accepted extra bytes")
	}
	if _, e = d.Predict(nil); e == nil {
		t.Fatal("accepted invalid descriptor")
	}
}

func realPatches(tb testing.TB) [][]float64 {
	path := os.Getenv("BENCHY_REPORT")
	if path == "" {
		tb.Skip("set BENCHY_REPORT")
	}
	f, e := os.Open(path)
	if e != nil {
		tb.Fatal(e)
	}
	defer f.Close()
	g, e := gzip.NewReader(f)
	if e != nil {
		tb.Fatal(e)
	}
	defer g.Close()
	var r struct {
		Regions []struct {
			Descriptor []float64
			Prediction *Prediction
		}
	}
	if e = json.NewDecoder(g).Decode(&r); e != nil {
		tb.Fatal(e)
	}
	var rows [][]float64
	for _, r := range r.Regions {
		if r.Prediction != nil && len(r.Descriptor) > 0 {
			rows = append(rows, r.Descriptor)
		}
	}
	if len(rows) == 0 {
		tb.Fatal("no descriptors")
	}
	return rows
}
func TestCompactActualPatches(t *testing.T) {
	f := Default()
	raw, e := os.ReadFile("model.mfc")
	if e != nil {
		t.Fatal(e)
	}
	c, e := LoadCompact(raw)
	if e != nil {
		t.Fatal(e)
	}
	for i, x := range realPatches(t) {
		a, e := f.Votes(x)
		if e != nil {
			t.Fatal(e)
		}
		b, e := c.Votes(x)
		if e != nil || !reflect.DeepEqual(a, b) {
			t.Fatalf("patch %d votes differ", i)
		}
	}
}

var sink Prediction

func BenchmarkActualForest(b *testing.B) {
	rows := realPatches(b)
	f := Default()
	raw, e := os.ReadFile("model.mfc")
	if e != nil {
		b.Fatal(e)
	}
	c, e := LoadCompact(raw)
	if e != nil {
		b.Fatal(e)
	}
	for _, v := range []struct {
		name string
		fn   func([]float64) (Prediction, error)
	}{{"json_tree", f.Predict}, {"compact_tree", c.Predict}} {
		b.Run(v.name, func(b *testing.B) {
			i := 0
			b.ReportAllocs()
			for b.Loop() {
				p, e := v.fn(rows[i])
				if e != nil {
					b.Fatal(e)
				}
				sink = p
				i++
				if i == len(rows) {
					i = 0
				}
			}
		})
	}
}
func BenchmarkModelLoad(b *testing.B) {
	raw, e := os.ReadFile("model.mfc")
	if e != nil {
		b.Fatal(e)
	}
	b.Run("json", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			if _, e := Load(bundled); e != nil {
				b.Fatal(e)
			}
		}
	})
	b.Run("compact", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			if _, e := LoadCompact(raw); e != nil {
				b.Fatal(e)
			}
		}
	})
}

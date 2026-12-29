package meshfeatures

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"math"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"
)

type fixture struct {
	p   []float64
	idx []int
}

func (s *fixture) vertex(a Vec) int {
	s.p = append(s.p, a[:]...)
	return len(s.p)/3 - 1
}
func (s *fixture) quad(i, j, k, l int) {
	s.idx = append(s.idx, i, j, k, i, k, l)
}
func (s fixture) detect(t *testing.T) *Report {
	t.Helper()
	p0, i0 := slices.Clone(s.p), slices.Clone(s.idx)
	r, e := Analyze(s.p, s.idx, Options{})
	if e != nil {
		t.Fatal(e)
	}
	if !slices.Equal(p0, s.p) || !slices.Equal(i0, s.idx) {
		t.Fatal("input was mutated")
	}
	checkReport(t, r)
	return r
}
func checkReport(t *testing.T, r *Report) {
	t.Helper()
	if r.Triangles != len(r.FaceRegion) {
		t.Fatal("missing source faces")
	}
	faces := make([]int, len(r.Regions))
	invalid := 0
	for _, id := range r.FaceRegion {
		if id == -1 {
			invalid++
			continue
		}
		if id < 0 || id >= len(faces) {
			t.Fatalf("invalid region %d", id)
		}
		faces[id]++
	}
	if invalid != r.Degenerate+r.Duplicates {
		t.Fatal("bad invalid count")
	}
	var area float64
	for id, p := range r.Regions {
		if p.ID != id || p.Triangles != faces[id] || p.Area <= 0 {
			t.Fatalf("bad patch %+v", p)
		}
		area += p.Area
		for _, j := range p.Neighbors {
			if !slices.Contains(r.Regions[j].Neighbors, id) {
				t.Fatalf("non-reciprocal neighbors %d %d", id, j)
			}
		}
		for _, j := range p.Supports {
			if !slices.Contains(p.Neighbors, j) {
				t.Fatalf("nonadjacent support %d %d", id, j)
			}
		}
		if p.Model != nil && p.Model.MaxError > r.Options.Tolerance {
			t.Fatalf("out of tolerance %+v", p)
		}
	}
	near(t, area, r.Area, 1e-10*r.Area)
	if _, err := json.Marshal(r); err != nil {
		t.Fatal(err)
	}
}
func near(t *testing.T, a, b, tol float64) {
	t.Helper()
	if !finite(a) || math.Abs(a-b) > tol {
		t.Fatalf("got %.9g want %.9g ± %.4g", a, b, tol)
	}
}
func matching(r *Report, kind string) []Region {
	var got []Region
	for _, p := range r.Regions {
		if p.Surface == kind || p.Feature == kind {
			got = append(got, p)
		}
	}
	return got
}
func one(t *testing.T, r *Report, kind string) Region {
	t.Helper()
	ps := matching(r, kind)
	if len(ps) != 1 {
		t.Fatalf("expected one %s, got %d in %d regions", kind, len(ps), len(r.Regions))
	}
	return ps[0]
}

// Extrude a profile along Z. The first and last strips can serve as
// independent tangent supports for the test arc or bevel.
func profile(points []Vec) fixture {
	var s fixture
	for i, p := range points {
		j := s.vertex(p)
		s.vertex(p.add(Vec{0, 0, 12}))
		if i > 0 {
			s.quad(j-2, j, j+1, j-1)
		}
	}
	return s
}
func transform(p Vec) Vec {
	z := Vec{1, 2, -3}.unit()
	x, y := z.basis()
	return x.mul(p[0]).add(y.mul(p[1])).add(z.mul(p[2]))
}
func TestFillet(t *testing.T) {
	for _, n := range []int{4, 12, 48} {
		var arc []Vec
		for j := 0; j <= n; j++ {
			a := math.Pi / 2 * float64(j) / float64(n)
			arc = append(arc, Vec{2 * math.Cos(a), 2 * math.Sin(a), 0})
		}
		bare := profile(arc).detect(t)
		if one(t, bare, "cylinder").Feature != "" {
			t.Fatal("unsupported arc labeled as fillet")
		}
		for _, scale := range []float64{.001, 1, 1000} {
			s := profile(append(append([]Vec{{2, -8, 0}}, arc...), Vec{-8, 2, 0}))
			for i := 0; i < len(s.p); i += 3 {
				q := transform(Vec(s.p[i : i+3])).mul(scale).add(Vec{43, -7, 62})
				copy(s.p[i:], q[:])
			}
			for pass := range 2 {
				r := s.detect(t)
				p := one(t, r, "fillet")
				near(t, p.Model.Radius, 2*scale, 1e-7*scale)
				near(t, p.Model.Sweep, 90, 1e-4)
				if len(r.Regions) != 3 || len(p.Supports) != 2 || p.Triangles != 2*n || p.Model.Inward != (pass == 1) {
					t.Fatalf("wrong fillet %+v", p)
				}
				for k := 0; k < len(s.idx); k += 3 {
					s.idx[k], s.idx[k+1] = s.idx[k+1], s.idx[k]
				}
			}
		}
	}
}

func TestChamferAndHardCorners(t *testing.T) {
	s := profile([]Vec{{2, -8, 0}, {2, -1, 0}, {1, 0, 0}, {-7, 0, 0}})
	r := s.detect(t)
	p := one(t, r, "chamfer")
	if p.Surface != "plane" || len(p.Supports) != 2 || p.Triangles != 2 {
		t.Fatalf("bad bevel %+v", p)
	}
	near(t, p.Width, math.Sqrt2, 1e-8)
	creases := 0
	for _, e := range r.Edges {
		if e.Kind == "crease" {
			near(t, e.Angle, 45, 1e-8)
			creases++
		}
	}
	if creases != 2 {
		t.Fatalf("got %d sharp edges", creases)
	}
	for _, points := range [][]Vec{
		{{1, -3, 0}, {1, 0, 0}, {-6, 0, 0}},
		{{2, -9, 0}, {2, -8, 0}, {-6, 0, 0}, {-7, 0, 0}},
		{{0, 0, 0}, {0, 6, 0}, {1, 7, 0}, {1, 13, 0}},
	} {
		r := profile(points).detect(t)
		if len(matching(r, "chamfer"))+len(matching(r, "fillet")) != 0 {
			t.Fatal("false chamfer/fillet", points)
		}
	}
}

// Ring generation at known radius in a frame unrelated to the world axes.
func revolution(rz [][2]float64, n int, closed bool) fixture {
	var s fixture
	for _, pair := range rz {
		for i := range n {
			a := 2 * math.Pi * float64(i) / float64(n)
			s.vertex(transform(Vec{pair[0] * math.Cos(a), pair[0] * math.Sin(a), pair[1]}))
		}
	}
	rows := len(rz) - 1
	if closed {
		rows++
	}
	for j := range rows {
		k := (j + 1) % len(rz)
		for i := range n {
			h := (i + 1) % n
			s.quad(j*n+i, j*n+h, k*n+h, k*n+i)
		}
	}
	return s
}
func TestRevolution(t *testing.T) {
	for _, n := range []int{16, 36, 92} {
		r := revolution([][2]float64{{5, 0}, {5, 8}, {4.5, 8.5}, {1, 8.5}}, n, false).detect(t)
		bevel := one(t, r, "chamfer")
		if bevel.Surface != "cone" {
			t.Fatalf("expected conical chamfer: %+v", bevel)
		}
		near(t, bevel.Width, math.Sqrt(.5), 1e-6)
		near(t, math.Abs(bevel.Model.Slope), 1, 1e-6)
		w := one(t, r, "cylinder")
		if w.Feature != "" {
			t.Fatal("unexpected feature on cylinder")
		}
		near(t, w.Model.Radius, 5, 1e-7)
		near(t, w.Model.Sweep, 360, 1e-7)
		tube := revolution([][2]float64{{2, 3}, {2, -1}}, n, false).detect(t)
		h := one(t, tube, "bore")
		near(t, h.Model.Span, 4, 1e-7)
		c := one(t, revolution([][2]float64{{2, 0}, {4, 8}}, n, false).detect(t), "cone")
		if c.Feature != "" {
			t.Fatal("isolated frustum labeled as chamfer")
		}
		near(t, c.Model.Radius, 3, 1e-6)
	}
}
func TestSphereAndTorus(t *testing.T) {
	var sphere, torus [][2]float64
	for i := range 24 {
		a := math.Pi * float64(i) / 24
		sphere = append(sphere, [2]float64{3 * math.Sin(a), -3 * math.Cos(a)})
		torus = append(torus, [2]float64{4 + math.Cos(2*a), math.Sin(2 * a)})
	}
	sphere = append(sphere, [2]float64{0, 3})
	ball := one(t, revolution(sphere, 48, false).detect(t), "sphere")
	near(t, ball.Model.Radius, 3, 1e-8)
	ring := one(t, revolution(torus, 48, true).detect(t), "torus")
	near(t, ring.Model.MajorRadius, 4, 1e-8)
	near(t, ring.Model.Radius, 1, 1e-8)
	if ring.Feature != "" {
		t.Fatal("standalone torus marked as fillet")
	}
}
func TestWeldDisconnectedAndInvalid(t *testing.T) {
	s := fixture{[]float64{0, 0, 0, 1, 0, 0, 1, 1, 0, 0, 0, 0, 1, 1, 0, 0, 1, 0, 3, 0, 0, 4, 0, 0, 4, 1, 0, 3, 1, 0}, []int{0, 1, 2, 3, 4, 5, 6, 7, 8, 6, 8, 9, 3, 1, 4, 3, 0, 1}}
	r := s.detect(t)
	if !slices.Equal(r.FaceRegion, []int{0, 0, 1, 1, -1, -1}) || r.Vertices != 8 || r.Degenerate != 1 || r.Duplicates != 1 || len(r.Edges) != 8 {
		t.Fatalf("%+v", r)
	}
	if !reflect.DeepEqual(s.detect(t), r) {
		t.Fatal("not deterministic")
	}
	for _, idx := range [][]int{nil, {1, 2}, {0, 1, -1}, {0, 1, 10}, {0, 0, 1}} {
		if _, err := Analyze(s.p, idx, Options{}); err == nil {
			t.Fatal("accepted malformed input", idx)
		}
	}
	if _, err := Analyze(s.p, s.idx, Options{Tolerance: math.NaN()}); err == nil {
		t.Fatal("accepted NaN tolerance")
	}
	s.p[0] = math.Inf(-1)
	if _, err := Analyze(s.p, s.idx, Options{}); err == nil {
		t.Fatal("accepted infinite coordinate")
	}
}
func TestTopologyBoundaries(t *testing.T) {
	s := fixture{[]float64{0, 0, 0, 1, 0, 0, 1, 1, 0, 0, -1, 0, 0, 0, 1}, []int{0, 1, 2, 0, 1, 3}}
	for _, kind := range []string{"winding", "nonmanifold"} {
		r := s.detect(t)
		if len(r.Regions) != len(s.idx)/3 {
			t.Fatal("joined across invalid edge")
		}
		found := false
		for _, e := range r.Edges {
			if e.Kind == kind {
				found = true
			}
		}
		if !found {
			t.Fatal("missing", kind)
		}
		s.idx = append(s.idx, 0, 1, 4)
	}
}
func TestSTL(t *testing.T) {
	var bin bytes.Buffer
	h := [80]byte{}
	copy(h[:], "solid binary")
	bin.Write(h[:])
	binary.Write(&bin, binary.LittleEndian, uint32(1))
	binary.Write(&bin, binary.LittleEndian, [12]float32{0, 0, -1, 0, 0, 0, 1, 0, 0, 0, 1, 0})
	bin.Write([]byte{0, 0})
	for _, data := range []string{bin.String(), "solid a\n vertex 0 0 0\n vertex 1 0 0\n vertex 0 1 0\nendsolid"} {
		p, i, err := ReadSTL(strings.NewReader(data))
		if err != nil || !slices.Equal(i, []int{0, 1, 2}) || !slices.Equal(p, []float64{0, 0, 0, 1, 0, 0, 0, 1, 0}) {
			t.Fatal(p, i, err)
		}
	}
	if _, _, e := ReadSTL(strings.NewReader("vertex 0 1 2\n")); e == nil {
		t.Fatal("truncated STL")
	}
}

func loadFixture(t testing.TB, path string) fixture {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	p, idx, err := ReadSTL(f)
	if err != nil {
		t.Fatal(err)
	}
	return fixture{p, idx}
}

func TestSlottedCylinder(t *testing.T) {
	// The gap is the same width as a facet elsewhere on the wall.
	// These identical azimuth samples also occur on a complete bore.
	s := revolution([][2]float64{{2, 4}, {2, 0}}, 24, false)
	s.idx = s.idx[:len(s.idx)-6]
	w := one(t, s.detect(t), "cylinder")
	near(t, w.Model.Sweep, 345, 1e-6)
	if w.Feature == "bore" {
		t.Fatal("open slot was closed")
	}
}

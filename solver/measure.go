package solver

import (
	"bufio"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

type Scan struct {
	Position, Normals []float64
	Index             []int
}
type triMesh struct {
	p, n []Vec
	f    [][3]int
}

// LoadScan accepts cropped triangulated OBJ, binary/ASCII STL, or the lab's
// JSON position/index/normals format. Units are millimeters after scale.
func LoadScan(path string, scale float64) (Scan, error) {
	if scale <= 0 || !finite(scale) {
		return Scan{}, fmt.Errorf("scale must be positive")
	}
	f, e := os.Open(path)
	if e != nil {
		return Scan{}, e
	}
	defer f.Close()
	return LoadScanReader(path, f, scale)
}

// LoadScanReader uses an in-memory seekable input in browser/WebAssembly
// environments, as well as the native file-backed reader. The filename
// is used only to identify format.
func LoadScanReader(name string, f io.ReadSeeker, scale float64) (Scan, error) {
	if scale <= 0 || !finite(scale) {
		return Scan{}, fmt.Errorf("scale must be positive")
	}
	var s Scan
	var e error
	switch strings.ToLower(filepath.Ext(name)) {
	case ".json":
		e = json.NewDecoder(f).Decode(&s)
	case ".ply":
		s, e = ReadPLY(f)
	case ".obj":
		s, e = readOBJ(f)
	case ".stl":
		s, e = readSTL(f)
	default:
		return s, fmt.Errorf("supported mesh formats: OBJ, STL, ASCII PLY, scan JSON")
	}
	if e != nil {
		return s, e
	}
	if len(s.Position)%3 != 0 || len(s.Index)%3 != 0 || len(s.Position) < 9 || len(s.Index) < 3 {
		return s, fmt.Errorf("invalid or empty triangle mesh")
	}
	for i, v := range s.Position {
		if !finite(v) {
			return s, fmt.Errorf("non-finite vertex")
		}
		s.Position[i] = v * scale
	}
	for _, i := range s.Index {
		if i < 0 || i >= len(s.Position)/3 {
			return s, fmt.Errorf("triangle index outside mesh")
		}
	}
	return s, nil
}
func readOBJ(r io.Reader) (Scan, error) {
	var s Scan
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 4096), 8<<20)
	for sc.Scan() {
		f := strings.Fields(sc.Text())
		if len(f) < 1 {
			continue
		}
		switch f[0] {
		case "v":
			if len(f) < 4 {
				return s, fmt.Errorf("invalid OBJ vertex")
			}
			for i := 1; i <= 3; i++ {
				v, e := strconv.ParseFloat(f[i], 64)
				if e != nil {
					return s, e
				}
				s.Position = append(s.Position, v)
			}
		case "f":
			var p []int
			for _, v := range f[1:] {
				if strings.HasPrefix(v, "#") {
					break
				}
				a, e := strconv.Atoi(strings.Split(v, "/")[0])
				if e != nil || a == 0 {
					return s, fmt.Errorf("invalid OBJ face")
				}
				if a < 0 {
					a = len(s.Position)/3 + a
				} else {
					a--
				}
				p = append(p, a)
			}
			for i := 1; i+1 < len(p); i++ {
				s.Index = append(s.Index, p[0], p[i], p[i+1])
			}
		}
	}
	return s, sc.Err()
}
func readSTL(f io.ReadSeeker) (Scan, error) {
	var s Scan
	lookup := map[Vec]int{}
	vertex := func(p Vec) int {
		if i, ok := lookup[p]; ok {
			return i
		}
		i := len(s.Position) / 3
		s.Position = append(s.Position, p[:]...)
		lookup[p] = i
		return i
	}
	size, e := f.Seek(0, io.SeekEnd)
	if e != nil {
		return s, e
	}
	if _, e = f.Seek(0, io.SeekStart); e != nil {
		return s, e
	}
	var header [84]byte
	if _, e = io.ReadFull(f, header[:]); e == nil {
		n := binary.LittleEndian.Uint32(header[80:])
		if int64(n)*50+84 == size {
			var raw [50]byte
			for i := uint32(0); i < n; i++ {
				if _, e = io.ReadFull(f, raw[:]); e != nil {
					return s, e
				}
				for j := 0; j < 3; j++ {
					var p Vec
					for k := 0; k < 3; k++ {
						p[k] = float64(math.Float32frombits(binary.LittleEndian.Uint32(raw[12+j*12+k*4:])))
					}
					s.Index = append(s.Index, vertex(p))
				}
			}
			return s, nil
		}
	}
	if _, e = f.Seek(0, io.SeekStart); e != nil {
		return s, e
	}
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		words := strings.Fields(sc.Text())
		if len(words) < 4 || words[0] != "vertex" {
			continue
		}
		var p Vec
		for i := 0; i < 3; i++ {
			v, e := strconv.ParseFloat(words[i+1], 64)
			if e != nil {
				return s, e
			}
			p[i] = v
		}
		s.Index = append(s.Index, vertex(p))
	}
	return s, sc.Err()
}
func meshFromScan(s Scan) triMesh {
	n := len(s.Position) / 3
	m := triMesh{p: make([]Vec, n), n: make([]Vec, n), f: make([][3]int, len(s.Index)/3)}
	for i := range m.p {
		copy(m.p[i][:], s.Position[i*3:i*3+3])
	}
	for i := range m.f {
		copy(m.f[i][:], s.Index[i*3:i*3+3])
	}
	if len(s.Normals) == len(s.Position) {
		for i := range m.n {
			copy(m.n[i][:], s.Normals[i*3:i*3+3])
			m.n[i] = unit(m.n[i])
		}
		return m
	}
	for _, f := range m.f {
		v := cross(sub(m.p[f[1]], m.p[f[0]]), sub(m.p[f[2]], m.p[f[0]]))
		for _, i := range f {
			m.n[i] = add(m.n[i], v)
		}
	}
	for i := range m.n {
		m.n[i] = unit(m.n[i])
	}
	return m
}

type sectionPoint struct{ p, n Vec }
type sectionEdge [2]int

func cut(m triMesh, axis int, value float64, faces []int) [][]sectionPoint {
	type point struct {
		sample sectionPoint
		adj    []int
	}
	points := []point{}
	ids := map[sectionEdge]int{}
	at := func(a, b int) int {
		key := sectionEdge{min(a, b), max(a, b)}
		if i, ok := ids[key]; ok {
			return i
		}
		t := (value - m.p[a][axis]) / (m.p[b][axis] - m.p[a][axis])
		i := len(points)
		ids[key] = i
		points = append(points, point{sample: sectionPoint{add(m.p[a], mul(sub(m.p[b], m.p[a]), t)), add(m.n[a], mul(sub(m.n[b], m.n[a]), t))}})
		return i
	}
	for _, fi := range faces {
		f := m.f[fi]
		var edgeIDs [3]int
		k := 0
		for j, a := range f {
			b := f[(j+1)%3]
			if (m.p[a][axis] < value) != (m.p[b][axis] < value) {
				edgeIDs[k] = at(a, b)
				k++
			}
		}
		if k == 2 && edgeIDs[0] != edgeIDs[1] {
			a, b := edgeIDs[0], edgeIDs[1]
			points[a].adj = append(points[a].adj, b)
			points[b].adj = append(points[b].adj, a)
		}
	}
	order := make([]int, len(points))
	for i := range order {
		order[i] = i
	}
	sort.SliceStable(order, func(i, j int) bool { return len(points[order[i]].adj) < len(points[order[j]].adj) })
	seen := map[sectionEdge]bool{}
	var paths [][]sectionPoint
	for _, a := range order {
		cur := a
		path := []sectionPoint{points[a].sample}
		for {
			next := -1
			for _, b := range points[cur].adj {
				key := sectionEdge{min(cur, b), max(cur, b)}
				if !seen[key] {
					seen[key] = true
					next = b
					break
				}
			}
			if next < 0 {
				break
			}
			path = append(path, points[next].sample)
			cur = next
			if cur == a {
				break
			}
		}
		if len(path) > 1 {
			paths = append(paths, path)
		}
	}
	return paths
}
func fit(points []Vec, ts []float64, n int, held bool) []Vec {
	A := make([][]float64, n)
	B := make([]Vec, n)
	for i := range A {
		A[i] = make([]float64, n)
	}
	for k, p := range points {
		if held && k%4 == 2 && k < len(points)-1 {
			continue
		}
		w := 1.
		if k == 0 || k == len(points)-1 {
			w = 40
		}
		q := basis(n, ts[k])
		for _, a := range q {
			for _, b := range q {
				A[a.i][b.i] += w * a.v * b.v
			}
			for j := 0; j < 3; j++ {
				B[a.i][j] += w * a.v * p[j]
			}
		}
	}
	d := [3]float64{1, -2, 1}
	for i := 0; i < n-2; i++ {
		for a := 0; a < 3; a++ {
			for b := 0; b < 3; b++ {
				A[i+a][i+b] += .001 * d[a] * d[b]
			}
		}
	}
	for i := 0; i < n; i++ {
		A[i][i] += .00001
	}
	for i := 0; i < n; i++ {
		pivot := i
		for j := i + 1; j < n; j++ {
			if math.Abs(A[j][i]) > math.Abs(A[pivot][i]) {
				pivot = j
			}
		}
		A[i], A[pivot] = A[pivot], A[i]
		B[i], B[pivot] = B[pivot], B[i]
		v := A[i][i]
		for k := i; k < n; k++ {
			A[i][k] /= v
		}
		B[i] = mul(B[i], 1/v)
		for j := 0; j < n; j++ {
			if j == i {
				continue
			}
			v := A[j][i]
			for k := i; k < n; k++ {
				A[j][k] -= v * A[i][k]
			}
			B[j] = sub(B[j], mul(B[i], v))
		}
	}
	return B
}
func spline(c []Vec, t float64) Vec {
	var p Vec
	for _, b := range basis(len(c), t) {
		p = add(p, mul(c[b.i], b.v))
	}
	return p
}
func densifySection(path []sectionPoint, step float64) []sectionPoint {
	if len(path) < 2 {
		return path
	}
	out := []sectionPoint{path[0]}
	for i := 1; i < len(path); i++ {
		a, b := path[i-1], path[i]
		n := max(1, int(math.Ceil(norm(sub(b.p, a.p))/step)))
		for j := 1; j <= n; j++ {
			t := float64(j) / float64(n)
			out = append(out, sectionPoint{add(a.p, mul(sub(b.p, a.p), t)), add(a.n, mul(sub(b.n, a.n), t))})
		}
	}
	return out
}
func fitSection(path []sectionPoint, axis int, offset, tolerance float64) (Curve, bool) {
	if len(path) < 5 {
		return Curve{}, false
	}
	p, n := make([]Vec, len(path)), make([]Vec, len(path))
	ts := make([]float64, len(path))
	for i, q := range path {
		p[i], n[i] = q.p, q.n
		if i > 0 {
			ts[i] = ts[i-1] + norm(sub(p[i], p[i-1]))
		}
	}
	length := ts[len(ts)-1]
	if length < .3 || (norm(sub(p[0], p[len(p)-1])) < .001 && len(p) < 8) {
		return Curve{}, false
	}
	for i := range ts {
		ts[i] /= length
	}
	limit := max(4, min(40, len(p)-1))
	c := 4
	for ; c < limit; c += 2 {
		cp := fit(p, ts, c, true)
		var errors []float64
		for i, v := range p {
			if i%4 == 2 && i < len(p)-1 {
				errors = append(errors, norm(sub(v, spline(cp, ts[i]))))
			}
		}
		sort.Float64s(errors)
		if len(errors) > 0 && errors[int(.95*float64(len(errors)-1))] <= tolerance {
			break
		}
	}
	c = min(c, limit)
	cp := fit(p, ts, c, false)
	cp[0] = p[0]
	cp[c-1] = p[len(p)-1]
	return Curve{Length: length, Controls: cp, Normals: fit(n, ts, c, false), Axis: axis, Offset: offset, Closed: norm(sub(p[0], p[len(p)-1])) < .001}, true
}

// MeasureSurface fits connected sections of a general bounded surface.
func MeasureSurface(scan Scan, spacing, maxExtent float64) (Recipe, []Vec, error) {
	return MeasureSurfacePrecision(scan, spacing, maxExtent, .14)
}
func MeasureSurfacePrecision(scan Scan, spacing, maxExtent, tolerance float64) (Recipe, []Vec, error) {
	if tolerance <= 0 || !finite(tolerance) {
		return Recipe{}, nil, fmt.Errorf("invalid curve tolerance")
	}
	if spacing <= 0 || !finite(spacing) {
		return Recipe{}, nil, fmt.Errorf("invalid measurement spacing")
	}
	m := meshFromScan(scan)
	if len(m.p) == 0 {
		return Recipe{}, nil, fmt.Errorf("empty scan")
	}
	r := Recipe{Lo: m.p[0], Hi: m.p[0]}
	for _, p := range m.p {
		for i := 0; i < 3; i++ {
			r.Lo[i] = math.Min(r.Lo[i], p[i])
			r.Hi[i] = math.Max(r.Hi[i], p[i])
		}
	}
	for i := 0; i < 3; i++ {
		if r.Hi[i]-r.Lo[i] > maxExtent {
			return r, nil, fmt.Errorf("mesh extent exceeds the normalized solver domain")
		}
	}
	var held []Vec
	increment := spacing / 2
	for axis := 0; axis < 3; axis++ {
		start := r.Lo[axis] + .37
		count := int(math.Ceil((r.Hi[axis] - start) / increment))
		if count < 1 {
			continue
		}
		if count > 10000 {
			return r, nil, fmt.Errorf("too many section planes; check units and crop")
		}
		bins := make([][]int, count)
		// Only visit triangles that can cross each plane.
		for fi, f := range m.f {
			lo, hi := m.p[f[0]][axis], m.p[f[0]][axis]
			for _, i := range f[1:] {
				lo = math.Min(lo, m.p[i][axis])
				hi = math.Max(hi, m.p[i][axis])
			}
			a := max(0, int(math.Floor((lo-start)/increment)))
			b := min(count-1, int(math.Ceil((hi-start)/increment)))
			for j := a; j <= b; j++ {
				bins[j] = append(bins[j], fi)
			}
		}
		for j, b := range bins {
			v := start + float64(j)*increment
			for _, path := range cut(m, axis, v, b) {
				path = densifySection(path, min(.6, spacing*.4))
				arc := 0.
				if j%2 == 0 {
					segment := []sectionPoint{path[0]}
					for k := 1; k < len(path); k++ {
						arc += norm(sub(path[k].p, path[k-1].p))
						segment = append(segment, path[k])
						if arc > 15 && len(segment) >= 7 {
							if c, ok := fitSection(segment, axis, v, tolerance); ok {
								r.Curves = append(r.Curves, c)
							}
							segment = []sectionPoint{path[k]}
							arc = 0
						}
					}
					if c, ok := fitSection(segment, axis, v, tolerance); ok {
						r.Curves = append(r.Curves, c)
					}
				} else {
					for k := 1; k < len(path); k++ {
						arc += norm(sub(path[k].p, path[k-1].p))
						if arc > .7 {
							held = append(held, path[k].p)
							arc = 0
						}
					}
				}
			}
		}
	}
	if len(r.Curves) == 0 {
		return r, held, fmt.Errorf("no usable connected curve sections; check mesh density, units and winding")
	}
	return r, held, nil
}

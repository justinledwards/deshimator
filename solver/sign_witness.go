package solver

import (
	"fmt"
	"math"
	"reflect"
	"sort"
)

// SignWitness is sampled topology evidence, not a set of source triangles.
// Bits store one closure sign per lattice point. Optional quantized distances
// are stored only for nodes adjoining an opposite sign, in canonical order.
type SignWitness struct {
	Dims          [3]int
	Bits          []byte
	Magnitudes    []uint16
	AmbiguousRays int
}

func (w *SignWitness) inside(i int) bool { return w.Bits[i>>3]&(1<<uint(i&7)) != 0 }
func (w *SignWitness) nearBoundary(i int) bool {
	nx, ny, nz := w.Dims[0], w.Dims[1], w.Dims[2]
	x, y, z := i%nx, (i/nx)%ny, i/(nx*ny)
	b := w.inside(i)
	return (x > 0 && w.inside(i-1) != b) || (x < nx-1 && w.inside(i+1) != b) ||
		(y > 0 && w.inside(i-nx) != b) || (y < ny-1 && w.inside(i+nx) != b) ||
		(z > 0 && w.inside(i-nx*ny) != b) || (z < nz-1 && w.inside(i+nx*ny) != b)
}
func witnessSize(d [3]int) (int, error) {
	n := 1
	for _, a := range d {
		if a < 2 || a > 1024 || n > 24000000/a {
			return 0, fmt.Errorf("unsupported witness lattice dimensions")
		}
		n *= a
	}
	return n, nil
}
func (w *SignWitness) expand(d [3]int) ([]uint16, error) {
	n, e := witnessSize(d)
	if e != nil {
		return nil, e
	}
	if w.Dims != d || len(w.Bits) != (n+7)/8 {
		return nil, fmt.Errorf("witness lattice mismatch")
	}
	if len(w.Magnitudes) == 0 {
		return nil, nil
	}
	v := make([]uint16, n)
	j := 0
	for i := 0; i < n; i++ {
		if w.nearBoundary(i) {
			if j >= len(w.Magnitudes) || w.Magnitudes[j] == 0 {
				return nil, fmt.Errorf("invalid witness magnitude")
			}
			v[i] = w.Magnitudes[j]
			j++
		}
	}
	if j != len(w.Magnitudes) {
		return nil, fmt.Errorf("trailing witness magnitudes")
	}
	return v, nil
}

// ValidateSignWitnessArtifact restricts the experimental decoder to the
// bounded settings emitted by signwitness pack. Run before allocating samples.
func validateSignWitnessRecipe(r Recipe, c Config) ([3]int, error) {
	if !finite(c.Step) || c.Step < .35 || c.Step > 1.5 ||
		!finite(c.OutputScale) || c.OutputScale <= 0 || c.OutputScale > 1e30 {
		return [3]int{}, fmt.Errorf("invalid witness configuration")
	}
	for _, x := range c.OutputCenter {
		if !finite(x) || math.Abs(x) > 1e35 {
			return [3]int{}, fmt.Errorf("invalid witness output transform")
		}
	}
	if c.Simplify.MaxTriangles < 4 || c.Simplify.MaxTriangles > 1000000 ||
		(c.Simplify.MaxEdge != 1.7 && c.Simplify.MaxEdge != 5.0) {
		return [3]int{}, fmt.Errorf("unsupported reduction configuration")
	}
	if (c.Simplify.FeatureAngle != 0 || c.Simplify.FeatureWeight != 0) &&
		(c.Simplify.FeatureAngle != 25 || c.Simplify.FeatureWeight != .2 || !c.Simplify.PreserveBounds) {
		return [3]int{}, fmt.Errorf("unsupported feature pin configuration")
	}
	expected := Config{Step: c.Step, Support: 1.5, SampleStep: min(.45, c.Step*.45),
		Offset: Vec{.2, .4, .6}, OutputScale: c.OutputScale, OutputCenter: c.OutputCenter,
		Slab: true, CompleteCells: true, HermiteQEF: c.HermiteQEF, StableReplay: c.StableReplay,
		Simplify: SimplifyConfig{MaxTriangles: c.Simplify.MaxTriangles, MaxError: .11, MaxEdge: c.Simplify.MaxEdge, MinDot: .65, PreserveBounds: c.Simplify.PreserveBounds, FeatureAngle: c.Simplify.FeatureAngle, FeatureWeight: c.Simplify.FeatureWeight}}
	if len(c.Simplify.Planes) > 0 {
		if c.Simplify.PlanarMaxEdge != 27 || c.Simplify.PlanarMaxError != .04 || len(c.Simplify.Planes) > 12 {
			return [3]int{}, fmt.Errorf("unsupported planar configuration")
		}
		for _, p := range c.Simplify.Planes {
			if p.Band != .2 || p.MinDot != .97 || !finite(p.Offset) || math.Abs(p.Offset) > 100 {
				return [3]int{}, fmt.Errorf("unsupported plane descriptor")
			}
		}
		expected.Simplify.Planes = c.Simplify.Planes
		expected.Simplify.PlanarMaxEdge = 27
		expected.Simplify.PlanarMaxError = .04
		expected.Simplify.PlanarPost = c.Simplify.PlanarPost
	}
	c.SignWitness = nil
	if !reflect.DeepEqual(c, expected) {
		return [3]int{}, fmt.Errorf("unsupported witness settings")
	}
	if e := validateGrid(r, c); e != nil {
		return [3]int{}, e
	}
	if r.Scale != 512 || r.NormalScale != 2048 || len(r.Curves) == 0 || len(r.Curves) > 100000 {
		return [3]int{}, fmt.Errorf("invalid witness curve metadata")
	}
	var d [3]int
	for i := range 3 {
		if math.Abs(r.Lo[i]) > 51 || math.Abs(r.Hi[i]) > 51 {
			return [3]int{}, fmt.Errorf("witness bounds outside normalized domain")
		}
		lo := r.Lo[i] - c.Step*(.9+c.Offset[i])
		hi := r.Hi[i] + c.Step*.9
		d[i] = int(math.Ceil((hi-lo)/c.Step)) + 1
	}
	_, e := witnessSize(d)
	if e != nil {
		return [3]int{}, e
	}
	sampleCount, controls := 0., 0
	for _, g := range r.Curves {
		if len(g.Controls) < 4 || len(g.Controls) != len(g.Normals) || !finite(g.Length) || g.Length < 0 || !finite(g.Offset) || g.Axis < 0 || g.Axis > 2 {
			return [3]int{}, fmt.Errorf("invalid witness curve")
		}
		controls += len(g.Controls)
		sampleCount += max(4, math.Ceil(g.Length/c.SampleStep)+1)
		if controls > 1000000 || sampleCount > 8000000 {
			return [3]int{}, fmt.Errorf("witness curve budget exceeded")
		}
		for j, p := range g.Controls {
			for k, v := range p {
				normal := g.Normals[j][k]
				if !finite(v) || v != math.Round(v) || math.Abs(v/r.Scale) > 80 || !finite(normal) || normal != math.Round(normal) || math.Abs(normal/r.NormalScale) > 4 {
					return [3]int{}, fmt.Errorf("invalid witness curve coordinate")
				}
			}
		}
	}
	return d, nil
}
func ValidateSignWitnessArtifact(r Recipe, c Config) error {
	d, e := validateSignWitnessRecipe(r, c)
	if e != nil {
		return e
	}
	w := c.SignWitness
	if w == nil {
		return fmt.Errorf("missing witness")
	}
	n, e := witnessSize(d)
	if e != nil {
		return e
	}
	if w.Dims != d || len(w.Bits) != (n+7)/8 || w.AmbiguousRays < 0 || w.AmbiguousRays > 3*d[0]*d[1] {
		return fmt.Errorf("invalid witness bitset")
	}
	if n%8 != 0 && w.Bits[len(w.Bits)-1]>>uint(n%8) != 0 {
		return fmt.Errorf("nonzero witness padding bits")
	}
	nx, ny, nz := d[0], d[1], d[2]
	count := 0
	inside := false
	for i := 0; i < n; i++ {
		x, y, z := i%nx, (i/nx)%ny, i/(nx*ny)
		if w.inside(i) {
			inside = true
			if x == 0 || x == nx-1 || y == 0 || y == ny-1 || z == 0 || z == nz-1 {
				return fmt.Errorf("inside sign on witness exterior")
			}
		}
		if len(w.Magnitudes) > 0 && w.nearBoundary(i) {
			if count >= len(w.Magnitudes) || w.Magnitudes[count] == 0 {
				return fmt.Errorf("invalid witness distances")
			}
			count++
		}
	}
	if !inside || count != len(w.Magnitudes) {
		return fmt.Errorf("empty occupancy or invalid distance count")
	}
	return nil
}

// ValidateWitnessReference is used only during packing to reject known
// open/intersecting reference meshes, never during recipe replay.
func ValidateWitnessReference(scan Scan) error {
	_, err := witnessReferenceTree(scan)
	return err
}
func witnessReferenceTree(scan Scan) (*tree, error) {
	if len(scan.Position)%3 != 0 || len(scan.Index)%3 != 0 || len(scan.Position) < 9 || len(scan.Index) < 3 {
		return nil, fmt.Errorf("invalid witness reference")
	}
	for _, x := range scan.Position {
		if !finite(x) {
			return nil, fmt.Errorf("nonfinite witness reference")
		}
	}
	for _, i := range scan.Index {
		if i < 0 || i >= len(scan.Position)/3 {
			return nil, fmt.Errorf("invalid witness index")
		}
	}
	top := TopologyOf(scan.Position, scan.Index)
	fans, winding := ManifoldFans(scan.Index, len(scan.Position)/3)
	if !closedForVolume(top) || fans != 0 || winding != 0 {
		return nil, fmt.Errorf("witness requires clean closed oriented reference")
	}
	// For multiple closed shells, even/odd occupancy has volume semantics:
	// outward shells must be at even nesting depth and inward cavities
	// at odd depth. Otherwise treating every geometric shell as parity
	// would silently turn nested outward solids into a cavity.
	if top.Components > 1 {
		if top.Components > 256 {
			return nil, fmt.Errorf("too many components for bounded witness nesting validation")
		}
		d, e := DiagnoseSourceTopology(scan)
		if e != nil {
			return nil, e
		}
		if e = validateWitnessShellNesting(d); e != nil {
			return nil, e
		}
	}
	tree := makeTree(scan.Position, scan.Index)
	if tree.crossings() != 0 {
		return nil, fmt.Errorf("witness reference has crossings")
	}
	return tree, nil
}

func validateWitnessShellNesting(d SourceDiagnosis) error {
	n := len(d.Shells)
	if n > 256 {
		return fmt.Errorf("too many shells for witness nesting validation")
	}
	parent := make([]int, n)
	for i := range parent {
		parent[i] = -1
	}
	for _, p := range d.ShellPairs {
		switch p.Relation {
		case "touching", "intersecting":
			return fmt.Errorf("ambiguous touching or intersecting shells")
		case "nested_cavity":
			a, b := p.A, p.B
			va, vb := math.Abs(d.Shells[a].SignedVolume), math.Abs(d.Shells[b].SignedVolume)
			if math.Abs(va-vb) <= 1e-12*max(1, va, vb) {
				return fmt.Errorf("ambiguous nested shell containment")
			}
			outer, inner := a, b
			if vb > va {
				outer, inner = b, a
			}
			if parent[inner] < 0 || math.Abs(d.Shells[outer].SignedVolume) < math.Abs(d.Shells[parent[inner]].SignedVolume) {
				parent[inner] = outer
			}
		}
	}
	for i, sh := range d.Shells {
		depth := 0
		for j := parent[i]; j >= 0; j = parent[j] {
			depth++
			if depth > n {
				return fmt.Errorf("ambiguous shell nesting cycle")
			}
		}
		if sh.SignedVolume == 0 || (sh.SignedVolume > 0) != (depth%2 == 0) {
			return fmt.Errorf("ambiguous shell orientation at nesting depth %d (shell %d)", depth, i)
		}
	}
	return nil
}

// MeasureSignWitness is deliberately restricted to clean, closed sources.
// A whole grid ray parity provides topology evidence from the original
// during measurement; regeneration only sees the recorded signs and curves.
// Alternate deterministic infinitesimal offsets avoid edge-aligned rays.
func MeasureSignWitness(scan Scan, r Recipe, c Config, measureDistance bool) (*SignWitness, error) {
	if c.Step <= 0 || !finite(c.Step) {
		return nil, fmt.Errorf("invalid witness step")
	}
	tree, e := witnessReferenceTree(scan)
	if e != nil {
		return nil, e
	}
	var lo Vec
	var d [3]int
	for i := range 3 {
		lo[i] = r.Lo[i] - c.Step*(.9+c.Offset[i])
		hi := r.Hi[i] + c.Step*.9
		if c.Padding > c.Step*.9 {
			lo[i] = r.Lo[i] - c.Padding - c.Step*c.Offset[i]
			hi = r.Hi[i] + c.Padding
		}
		d[i] = int(math.Ceil((hi-lo[i])/c.Step)) + 1
	}
	n, e := witnessSize(d)
	if e != nil {
		return nil, e
	}
	w := &SignWitness{Dims: d, Bits: make([]byte, (n+7)/8)}
	nx, ny, nz := d[0], d[1], d[2]
	dir := Vec{0, 0, 1}
	eps := max(1e-10, c.Step*1e-9)
	zStart := lo[2] - 2*c.Step
	jitters := [][2]float64{{0, 0}, {.000001, .0000017}, {-.0000013, .0000021}, {.0000029, -.0000011}}
	for y := 0; y < ny; y++ {
		for x := 0; x < nx; x++ {
			var hits []float64
			ok := false
			for _, j := range jitters {
				p := Vec{lo[0] + float64(x)*c.Step + j[0]*c.Step, lo[1] + float64(y)*c.Step + j[1]*c.Step, zStart}
				hits, ok = lineHits(tree, p, dir, eps)
				if ok {
					break
				}
				w.AmbiguousRays++
			}
			if !ok {
				return nil, fmt.Errorf("unresolved ray parity at %d,%d", x, y)
			}
			for z := 0; z < nz; z++ {
				// On exact intersections choose exterior. Crossing classification
				// is checked by the downstream geometry gates.
				height := lo[2] + float64(z)*c.Step - zStart
				k := sort.SearchFloat64s(hits, height)
				if k%2 == 1 && (k == len(hits) || math.Abs(hits[k]-height) > eps) {
					i := x + nx*(y+ny*z)
					w.Bits[i>>3] |= 1 << uint(i&7)
				}
			}
		}
	}
	for z := 0; z < nz; z++ {
		for y := 0; y < ny; y++ {
			for x := 0; x < nx; x++ {
				i := x + nx*(y+ny*z)
				if (x == 0 || x == nx-1 || y == 0 || y == ny-1 || z == 0 || z == nz-1) && w.inside(i) {
					return nil, fmt.Errorf("witness intersects lattice exterior")
				}
			}
		}
	}
	if measureDistance {
		for i := 0; i < n; i++ {
			if !w.nearBoundary(i) {
				continue
			}
			x, y, z := i%nx, (i/nx)%ny, i/(nx*ny)
			p := Vec{lo[0] + float64(x)*c.Step, lo[1] + float64(y)*c.Step, lo[2] + float64(z)*c.Step}
			dist := tree.distance(p)
			q := uint16(min(65535, max(1, math.Round(dist/c.Step*4096))))
			w.Magnitudes = append(w.Magnitudes, q)
		}
	}
	return w, nil
}

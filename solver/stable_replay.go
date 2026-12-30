package solver

import (
	"encoding/binary"
	"io"
	"math"
)

// Use exact integer squared diagonal lengths for near-equal quads.
// This is restricted to the bounded normalized experimental field;
// old recipes do not enable it and retain their replay semantics.
func stableDiagonal(a, b, c, d Vec) bool {
	dist := func(x, y Vec) int64 {
		var z int64
		for i := range 3 {
			u := int64(math.Round(x[i]*1e6)) - int64(math.Round(y[i]*1e6))
			z += u * u
		}
		return z
	}
	return dist(a, c) <= dist(b, d)
}

// WriteStableSTL computes normals from the actual emitted float32 vertices
// and rounds unit normal components to a 1e-6 grid, eliminating sub-ULP
// cross-platform normal differences in the tested cases. No claim of full
// numerical determinism for every artifact. Old WriteSTL unchanged.
func WriteStableSTL(w io.Writer, m Mesh) error {
	var header [80]byte
	copy(header[:], "Deshimator reconstructed curve field")
	if _, e := w.Write(header[:]); e != nil {
		return e
	}
	if e := binary.Write(w, binary.LittleEndian, uint32(m.Triangles)); e != nil {
		return e
	}
	for _, t := range triangleList(m.Position, m.Index) {
		a, b, c := t.a, t.b, t.c
		for k := range 3 {
			a[k] = float64(float32(a[k]))
			b[k] = float64(float32(b[k]))
			c[k] = float64(float32(c[k]))
		}
		n := unit(cross(sub(b, a), sub(c, a)))
		for k := range 3 {
			n[k] = math.Round(n[k]*1e6) / 1e6
			if n[k] == 0 {
				n[k] = 0
			}
		}
		var facet [50]byte
		off := 0
		for _, p := range [4]Vec{n, a, b, c} {
			for _, v := range p {
				binary.LittleEndian.PutUint32(facet[off:off+4], math.Float32bits(float32(v)))
				off += 4
			}
		}
		if _, e := w.Write(facet[:]); e != nil {
			return e
		}
	}
	return nil
}

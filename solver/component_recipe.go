package solver

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"io"
	"math"
	"time"
)

// componentMagic is the outer container for independent-component
// reconstruction. One gzip stream wraps this versioned magic, a rigid
// transform per component and each component's source-free sub-recipe
// (DSHX1/DSHX2/DSHR1/DSHS1/DSHS2/DSHM2/DSHM3). No source triangles or indices
// are stored in this container.
var componentMagic = [8]byte{'D', 'S', 'H', 'C', '1', 0, 0, 0}

const (
	maxComponentCount            = 100000
	maxComponentSubRecipeBytes   = 64 << 20
	maxComponentCompositePayload = 256 << 20
)

// RigidTransform is an orientation-preserving rigid placement stored with
// each component sub-recipe. Rotation is row-major 3x3 (p' = R*p + T).
type RigidTransform struct {
	Rotation    [9]float64
	Translation Vec
}

// IdentityRigidTransform returns a pure translation placement.
func IdentityRigidTransform(translation Vec) RigidTransform {
	return RigidTransform{Rotation: [9]float64{1, 0, 0, 0, 1, 0, 0, 0, 1}, Translation: translation}
}

func (t RigidTransform) Validate() error {
	for _, v := range t.Rotation {
		if !finite(v) {
			return fmt.Errorf("invalid rigid rotation")
		}
	}
	for _, v := range t.Translation {
		if !finite(v) {
			return fmt.Errorf("invalid rigid translation")
		}
	}
	r := t.Rotation
	det := r[0]*(r[4]*r[8]-r[5]*r[7]) - r[1]*(r[3]*r[8]-r[5]*r[6]) + r[2]*(r[3]*r[7]-r[4]*r[6])
	if math.Abs(det-1) > 1e-8 {
		return fmt.Errorf("rigid rotation determinant is not +1")
	}
	// Columns must be orthonormal: R^T R = I.
	for i := 0; i < 3; i++ {
		for j := 0; j < 3; j++ {
			sum := 0.
			for k := 0; k < 3; k++ {
				sum += r[k*3+i] * r[k*3+j]
			}
			want := 0.
			if i == j {
				want = 1
			}
			if math.Abs(sum-want) > 1e-8 {
				return fmt.Errorf("rigid rotation is not orthonormal")
			}
		}
	}
	return nil
}

// Apply transforms one point from component-local to world coordinates.
func (t RigidTransform) Apply(p Vec) Vec {
	r := t.Rotation
	return Vec{
		r[0]*p[0] + r[1]*p[1] + r[2]*p[2] + t.Translation[0],
		r[3]*p[0] + r[4]*p[1] + r[5]*p[2] + t.Translation[1],
		r[6]*p[0] + r[7]*p[1] + r[8]*p[2] + t.Translation[2],
	}
}

// ApplyToMesh returns a copy of m placed by the rigid transform.
func (t RigidTransform) ApplyToMesh(m Mesh) Mesh {
	out := m
	out.Position = make([]float64, len(m.Position))
	for i := 0; i+2 < len(m.Position); i += 3 {
		q := t.Apply(Vec{m.Position[i], m.Position[i+1], m.Position[i+2]})
		out.Position[i], out.Position[i+1], out.Position[i+2] = q[0], q[1], q[2]
	}
	out.Index = append([]int(nil), m.Index...)
	out.Vertices = len(out.Position) / 3
	out.Triangles = len(out.Index) / 3
	return out
}

type componentRecipeEntry struct {
	Transform RigidTransform
	SubRecipe []byte
}

func allowedSubRecipeMagic(h []byte) bool {
	if len(h) < 8 {
		return false
	}
	var m [8]byte
	copy(m[:], h[:8])
	return m == extrusionMagic || m == steppedMagic || m == revolutionMagic ||
		m == sweepMagic || m == variableSweepMagic || m == containerMagic || m == containerMagic3
}

func subRecipeMagicName(h []byte) string {
	if len(h) < 8 {
		return ""
	}
	b := make([]byte, 0, 8)
	for _, c := range h[:8] {
		if c == 0 {
			break
		}
		b = append(b, c)
	}
	return string(b)
}

// EncodeComponentContainerRaw writes an uncompressed DSHC1 container. The
// normal pack path wraps it in gzip as the .dsh.gz output.
func encodeComponentContainerRaw(entries []componentRecipeEntry) ([]byte, error) {
	if len(entries) == 0 || len(entries) > maxComponentCount {
		return nil, fmt.Errorf("invalid component count")
	}
	var b bytes.Buffer
	if _, e := b.Write(componentMagic[:]); e != nil {
		return nil, e
	}
	if e := binary.Write(&b, binary.LittleEndian, uint32(len(entries))); e != nil {
		return nil, e
	}
	for i, entry := range entries {
		if e := entry.Transform.Validate(); e != nil {
			return nil, fmt.Errorf("component %d: %v", i, e)
		}
		if len(entry.SubRecipe) == 0 || len(entry.SubRecipe) > maxComponentSubRecipeBytes {
			return nil, fmt.Errorf("component %d: invalid sub-recipe length", i)
		}
		if !allowedSubRecipeMagic(entry.SubRecipe) {
			return nil, fmt.Errorf("component %d: unsupported sub-recipe magic %q", i, subRecipeMagicName(entry.SubRecipe))
		}
		var hdr [12]float64
		copy(hdr[:9], entry.Transform.Rotation[:])
		copy(hdr[9:], entry.Transform.Translation[:])
		if e := binary.Write(&b, binary.LittleEndian, hdr); e != nil {
			return nil, e
		}
		if e := binary.Write(&b, binary.LittleEndian, uint32(len(entry.SubRecipe))); e != nil {
			return nil, e
		}
		if _, e := b.Write(entry.SubRecipe); e != nil {
			return nil, e
		}
	}
	if b.Len() > maxComponentCompositePayload {
		return nil, fmt.Errorf("component recipe too large")
	}
	return b.Bytes(), nil
}

func decodeComponentContainerRaw(raw []byte) (Result, []Mesh, Config, error) {
	if len(raw) < 8 || !bytes.Equal(raw[:8], componentMagic[:]) {
		return Result{}, nil, Config{}, fmt.Errorf("bad component container header")
	}
	return solveComponentStream(bytes.NewReader(raw[8:]))
}

func solveComponentStream(in io.Reader) (Result, []Mesh, Config, error) {
	start := time.Now()
	var cfg Config
	var count uint32
	if e := binary.Read(in, binary.LittleEndian, &count); e != nil || count == 0 || count > maxComponentCount {
		return Result{}, nil, cfg, fmt.Errorf("invalid component container count")
	}
	components := make([]Mesh, 0, count)
	var merged Mesh
	totalSubMS := 0.
	for idx := uint32(0); idx < count; idx++ {
		var hdr [12]float64
		if e := binary.Read(in, binary.LittleEndian, &hdr); e != nil {
			return Result{}, nil, cfg, fmt.Errorf("component %d: corrupt rigid transform", idx)
		}
		tr := RigidTransform{Translation: Vec{hdr[9], hdr[10], hdr[11]}}
		copy(tr.Rotation[:], hdr[:9])
		if e := tr.Validate(); e != nil {
			return Result{}, nil, cfg, fmt.Errorf("component %d: %v", idx, e)
		}
		var subLen uint32
		if e := binary.Read(in, binary.LittleEndian, &subLen); e != nil || subLen == 0 || subLen > maxComponentSubRecipeBytes {
			return Result{}, nil, cfg, fmt.Errorf("component %d: invalid sub-recipe length", idx)
		}
		sub := make([]byte, subLen)
		if _, e := io.ReadFull(in, sub); e != nil {
			return Result{}, nil, cfg, fmt.Errorf("component %d: %v", idx, e)
		}
		if !allowedSubRecipeMagic(sub) {
			return Result{}, nil, cfg, fmt.Errorf("component %d: unsupported sub-recipe magic %q", idx, subRecipeMagicName(sub))
		}
		res, _, e := SolveDeshimator(bytes.NewReader(sub), nil)
		if e != nil {
			return Result{}, nil, cfg, fmt.Errorf("component %d: %v", idx, e)
		}
		if res.Mesh.Triangles == 0 || len(res.Mesh.Index)%3 != 0 {
			return Result{}, nil, cfg, fmt.Errorf("component %d: empty reconstructed mesh", idx)
		}
		m := tr.ApplyToMesh(res.Mesh)
		components = append(components, m)
		off := len(merged.Position) / 3
		merged.Position = append(merged.Position, m.Position...)
		for _, j := range m.Index {
			if j < 0 || j >= m.Vertices {
				return Result{}, nil, cfg, fmt.Errorf("component %d: invalid reconstructed index", idx)
			}
			merged.Index = append(merged.Index, j+off)
		}
		totalSubMS += res.TotalMS
	}
	merged.Vertices = len(merged.Position) / 3
	merged.Triangles = len(merged.Index) / 3
	var extra [1]byte
	if n, e := in.Read(extra[:]); n != 0 || (e != nil && e != io.EOF) {
		return Result{}, nil, cfg, fmt.Errorf("unexpected trailing data in component container")
	}
	elapsed := float64(time.Since(start).Microseconds()) / 1000
	if elapsed < totalSubMS {
		elapsed = totalSubMS
	}
	return Result{Mesh: merged, TotalMS: elapsed}, components, cfg, nil
}

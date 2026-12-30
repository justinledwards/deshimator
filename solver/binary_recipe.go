package solver

import (
	"bufio"
	"bytes"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"time"
)

var magic = [8]byte{'D', 'S', 'H', 'M', '1', 0, 0, 0}

// EncodeBinaryRecipe writes a versioned curve-only container. Numbered
// quantized controls are delta/zigzag-varint coded per curve; all solve
// controls, lengths and physical bounds are preserved exactly.
func EncodeBinaryRecipe(w io.Writer, r Recipe) error {
	if r.Scale <= 0 || r.NormalScale <= 0 {
		return fmt.Errorf("quantize recipe first")
	}
	b := bufio.NewWriter(w)
	if _, e := b.Write(magic[:]); e != nil {
		return e
	}
	for _, v := range []any{r.Lo, r.Hi, r.Scale, r.NormalScale} {
		if e := binary.Write(b, binary.LittleEndian, v); e != nil {
			return e
		}
	}
	var tmp [10]byte
	uv := func(v uint64) error { n := binary.PutUvarint(tmp[:], v); _, e := b.Write(tmp[:n]); return e }
	sv := func(v int64) error { n := binary.PutVarint(tmp[:], v); _, e := b.Write(tmp[:n]); return e }
	if e := uv(uint64(len(r.Curves))); e != nil {
		return e
	}
	for _, c := range r.Curves {
		if len(c.Controls) != len(c.Normals) || len(c.Controls) < 4 || c.Axis < 0 || c.Axis > 3 {
			return fmt.Errorf("bad curve")
		}
		flags := byte(c.Axis)
		if c.Closed {
			flags |= 4
		}
		if e := b.WriteByte(flags); e != nil {
			return e
		}
		for _, x := range []float64{c.Length, c.Offset} {
			if e := binary.Write(b, binary.LittleEndian, x); e != nil {
				return e
			}
		}
		if e := uv(uint64(len(c.Controls))); e != nil {
			return e
		}
		for _, list := range [][]Vec{c.Controls, c.Normals} {
			var prev [3]int64
			for _, p := range list {
				for k, v := range p {
					if !finite(v) || v != math.Round(v) || math.Abs(v) > 1e9 {
						return fmt.Errorf("bad quantized control")
					}
					q := int64(v)
					if e := sv(q - prev[k]); e != nil {
						return e
					}
					prev[k] = q
				}
			}
		}
	}
	return b.Flush()
}
func ReadBinarySamples(in io.Reader, c Config) (Recipe, []sample, StreamStats, error) {
	return readBinaryCurves(in, c, false)
}

// The GF replay path needs the original control polygons for section
// parity. Legacy streaming still discards each curve immediately.
func readBinaryCurves(in io.Reader, c Config, retain bool) (Recipe, []sample, StreamStats, error) {
	start := time.Now()
	b := bufio.NewReader(in)
	var r Recipe
	var stats StreamStats
	bad := func(e error) (Recipe, []sample, StreamStats, error) { return r, nil, stats, e }
	var h [8]byte
	if _, e := io.ReadFull(b, h[:]); e != nil {
		return bad(e)
	}
	if h != magic {
		return bad(fmt.Errorf("bad Deshimator header"))
	}
	for _, p := range []any{&r.Lo, &r.Hi, &r.Scale, &r.NormalScale} {
		if e := binary.Read(b, binary.LittleEndian, p); e != nil {
			return bad(e)
		}
	}
	if e := validateGrid(r, c); e != nil {
		return bad(e)
	}
	if r.Scale <= 0 || r.NormalScale <= 0 || !finite(r.Scale) || !finite(r.NormalScale) {
		return bad(fmt.Errorf("invalid scale"))
	}
	n, e := binary.ReadUvarint(b)
	if e != nil || n == 0 || n > 1_000_000 || (retain && n > 100000) {
		return bad(fmt.Errorf("invalid curve count"))
	}
	builder := newBuilder(c.SampleStep, 0)
	for j := uint64(0); j < n; j++ {
		flags, e := b.ReadByte()
		if e != nil {
			return bad(e)
		}
		q := Curve{Axis: int(flags & 3), Closed: flags&4 != 0}
		if flags&^7 != 0 {
			return bad(fmt.Errorf("invalid curve flags"))
		}
		// Axis 3 denotes an intrinsic, non-planar guide; same control encoding.
		for _, p := range []*float64{&q.Length, &q.Offset} {
			if e = binary.Read(b, binary.LittleEndian, p); e != nil {
				return bad(e)
			}
		}
		if q.Length < 0 || !finite(q.Length) || !finite(q.Offset) {
			return bad(fmt.Errorf("invalid curve length"))
		}
		count, e := binary.ReadUvarint(b)
		if e != nil || count < 4 || count > 1_000_000 || (retain && count > uint64(1_000_000-stats.Controls)) {
			return bad(fmt.Errorf("invalid control count"))
		}
		q.Controls, q.Normals = make([]Vec, int(count)), make([]Vec, int(count))
		for _, list := range [][]Vec{q.Controls, q.Normals} {
			var prev [3]int64
			for i := range list {
				for k := 0; k < 3; k++ {
					v, e := binary.ReadVarint(b)
					if e != nil || v < -2e9 || v > 2e9 {
						return bad(fmt.Errorf("invalid control delta"))
					}
					prev[k] += v
					if prev[k] < -1e9 || prev[k] > 1e9 {
						return bad(fmt.Errorf("control outside bounds"))
					}
					list[i][k] = float64(prev[k])
				}
			}
		}
		need := math.Ceil(q.Length/builder.step) + 1
		if need > 1_000_000 || float64(len(builder.points))+math.Max(4, need) > 8_000_000 {
			return bad(fmt.Errorf("sample budget exceeded"))
		}
		if retain {
			r.Curves = append(r.Curves, q)
		} else {
			builder.add(q, r.Scale, r.NormalScale)
		}
		stats.Curves++
		stats.Controls += int(count)
		if q.Closed {
			stats.Closed++
		}
	}
	if _, e = b.ReadByte(); e != io.EOF {
		return bad(fmt.Errorf("unexpected trailing data"))
	}
	stats.ReadMS = float64(time.Since(start)) / 1e6
	return r, builder.points, stats, nil
}
func SolveBinaryStream(in io.Reader, c Config) (Result, error) {
	r, pts, stats, e := ReadBinarySamples(in, c)
	if e != nil {
		return Result{}, e
	}
	start := time.Now()
	m := fieldFromSamples(r, c, pts)
	mid := time.Now()
	m = RemoveIsolatedDoubleFaces(SimplifyBudget(m, c.Simplify))
	m = BoundedRepair(m, c.Repair)
	end := time.Now()
	return Result{Mesh: m, FieldMS: float64(mid.Sub(start)) / 1e6, CollapseMS: float64(end.Sub(mid)) / 1e6, TotalMS: stats.ReadMS + float64(end.Sub(start))/1e6, Stream: &stats}, nil
}

var containerMagic = [8]byte{'D', 'S', 'H', 'M', '2', 0, 0, 0}
var containerMagic3 = [8]byte{'D', 'S', 'H', 'M', '3', 0, 0, 0}

// EncodeDeshimator adds exact reconstruction settings to the version-1
// control stream. Version 2 is self-contained, with no sidecar needed.
func EncodeDeshimator(w io.Writer, r Recipe, c Config) error {
	settings, e := json.Marshal(c)
	if e != nil {
		return e
	}
	if len(settings) > 65536 {
		return fmt.Errorf("Deshimator settings exceed supported size")
	}
	header := containerMagic
	if c.BoundaryTrim != nil || c.Simplify.BoundaryError > 0 || c.CompleteCells {
		header = containerMagic3
	}
	if _, e = w.Write(header[:]); e != nil {
		return e
	}
	if e = binary.Write(w, binary.LittleEndian, uint32(len(settings))); e != nil {
		return e
	}
	if _, e = w.Write(settings); e != nil {
		return e
	}
	return EncodeBinaryRecipe(w, r)
}
func SolveDeshimator(in io.Reader, override *Config) (Result, Config, error) {
	b := bufio.NewReader(in)
	h, e := b.Peek(8)
	if e != nil {
		return Result{}, Config{}, e
	}
	var cfg Config
	if bytes.Equal(h, geometryMagic[:]) {
		if override != nil {
			return Result{}, cfg, fmt.Errorf("geometry-first rejects overrides")
		}
		b.Discard(8)
		return replayGeometry(b)
	}
	if bytes.Equal(h, sweepMagic[:]) || bytes.Equal(h, variableSweepMagic[:]) {
		if override != nil {
			return Result{}, cfg, fmt.Errorf("curved sweep rejects field overrides")
		}
		b.Discard(8)
		return solveCurvedSweepContainer(b, bytes.Equal(h, variableSweepMagic[:]))
	}
	if bytes.Equal(h, extrusionMagic[:]) || bytes.Equal(h, steppedMagic[:]) {
		if override != nil {
			return Result{}, cfg, fmt.Errorf("analytic extrusion rejects field overrides")
		}
		b.Discard(8)
		return solveExtrusionContainer(b)
	}
	if bytes.Equal(h, revolutionMagic[:]) {
		if override != nil {
			return Result{}, cfg, fmt.Errorf("analytic revolution rejects field overrides")
		}
		b.Discard(8)
		return solveRevolutionContainer(b)
	}
	if bytes.Equal(h, componentMagic[:]) {
		if override != nil {
			return Result{}, cfg, fmt.Errorf("analytic components reject field overrides")
		}
		b.Discard(8)
		result, _, _, e := solveComponentStream(b)
		return result, cfg, e
	}
	if bytes.Equal(h, containerMagic[:]) || bytes.Equal(h, containerMagic3[:]) {
		b.Discard(8)
		var n uint32
		if e = binary.Read(b, binary.LittleEndian, &n); e != nil || n == 0 || n > 65536 {
			return Result{}, cfg, fmt.Errorf("invalid Deshimator settings length")
		}
		raw := make([]byte, n)
		if _, e = io.ReadFull(b, raw); e != nil {
			return Result{}, cfg, e
		}
		if e = json.Unmarshal(raw, &cfg); e != nil {
			return Result{}, cfg, e
		}
	} else if !bytes.Equal(h, magic[:]) {
		return Result{}, cfg, fmt.Errorf("unknown Deshimator file version")
	} else if override == nil {
		return Result{}, cfg, fmt.Errorf("v1 recipe requires a separate solver config")
	}
	if override != nil {
		cfg = *override
	}
	result, e := SolveBinaryStream(b, cfg)
	if e == nil {
		RestoreCoordinates(&result.Mesh, cfg)
	}
	return result, cfg, e
}

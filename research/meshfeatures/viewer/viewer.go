// Package viewer writes a self-contained, offline WebGL inspection report.
package viewer

import (
	"compress/gzip"
	_ "embed"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"meshfeatures"
	"strings"
)

//go:embed viewer.html
var page string

// Write embeds the source geometry and report with the original face order.
// The name and display units are data, never interpolated into HTML or JS.
func Write(w io.Writer, name, units string, p []float64, idx []int, r *meshfeatures.Report) error {
	if r == nil || len(idx) != 3*r.Triangles || len(r.FaceRegion) != r.Triangles || len(p)%3 != 0 || uint64(len(p)) > 1<<32-1 || uint64(len(idx)) > 1<<32-1 {
		return fmt.Errorf("invalid mesh or report dimensions")
	}
	head, tail, _ := strings.Cut(page, "<!--DATA-->")
	if _, err := io.WriteString(w, head); err != nil {
		return err
	}
	b64 := base64.NewEncoder(base64.StdEncoding, w)
	gz := gzip.NewWriter(b64)
	// Only the drawing uses float32. Original fit parameters stay float64.
	verts := make([]float32, len(p))
	for i, x := range p {
		verts[i] = float32(x)
	}
	indices := make([]uint32, len(idx))
	for i, v := range idx {
		if v < 0 || v >= len(p)/3 {
			return fmt.Errorf("invalid index %d", v)
		}
		indices[i] = uint32(v)
	}
	for _, data := range []any{[2]uint32{uint32(len(p)), uint32(len(idx))}, verts, indices} {
		if err := binary.Write(gz, binary.LittleEndian, data); err != nil {
			return err
		}
	}
	// The first line is display metadata. Preserve the following JSON
	// verbatim for downloads, including negative zero and float32 text.
	enc := json.NewEncoder(gz)
	if err := enc.Encode(struct {
		Name  string `json:"name"`
		Units string `json:"units"`
	}{name, units}); err != nil {
		return err
	}
	if err := enc.Encode(r); err != nil {
		return err
	}
	if err := gz.Close(); err != nil {
		return err
	}
	if err := b64.Close(); err != nil {
		return err
	}
	_, err := io.WriteString(w, tail)
	return err
}

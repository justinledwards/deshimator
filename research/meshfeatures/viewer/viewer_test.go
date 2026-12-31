package viewer

import (
	"bytes"
	"compress/gzip"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"io"
	"strings"
	"testing"

	"meshfeatures"
)

func TestReportBytes(t *testing.T) {
	p := []float64{0, 0, 0, 1, 0, 0, 1, 1, 0, 0, 1, 0}
	idx := []int{0, 1, 2, 0, 2, 3}
	r, err := meshfeatures.Analyze(p, idx, meshfeatures.Options{KeepDescriptors: true})
	if err != nil {
		t.Fatal(err)
	}
	name := "mesh\n</script>.stl"
	var html bytes.Buffer
	if err := Write(&html, name, "mm", p, idx, r); err != nil {
		t.Fatal(err)
	}
	head, tail, _ := strings.Cut(page, "<!--DATA-->")
	payload := strings.TrimSuffix(strings.TrimPrefix(html.String(), head), tail)
	gz, err := gzip.NewReader(base64.NewDecoder(base64.StdEncoding, strings.NewReader(payload)))
	if err != nil {
		t.Fatal(err)
	}
	defer gz.Close()
	raw, err := io.ReadAll(gz)
	if err != nil {
		t.Fatal(err)
	}
	if a, b := binary.LittleEndian.Uint32(raw), binary.LittleEndian.Uint32(raw[4:]); int(a) != len(p) || int(b) != len(idx) {
		t.Fatal("invalid viewer buffer")
	}
	header, got, ok := bytes.Cut(raw[8+4*(len(p)+len(idx)):], []byte{'\n'})
	var meta struct{ Name, Units string }
	if !ok || json.Unmarshal(header, &meta) != nil || meta.Name != name || meta.Units != "mm" {
		t.Fatal("bad metadata", string(header))
	}
	var want bytes.Buffer
	if err := json.NewEncoder(&want).Encode(r); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want.Bytes()) {
		t.Fatal("embedded report differs from the Go export")
	}
	if !strings.Contains(html.String(), "<button>Subtypes</button>") {
		t.Fatal("viewer HTML missing Subtypes mode tab")
	}
	for _, st := range meshfeatures.SubtypeNames() {
		if !strings.Contains(html.String(), `"`+st+`"`) {
			t.Fatalf("viewer HTML palette missing subtype %q", st)
		}
	}
	if len(r.SubtypeNames) == 0 || len(r.FaceSubtype) != len(idx)/3 {
		t.Fatalf("unexpected subtype payload: names=%d faceSubtype=%d", len(r.SubtypeNames), len(r.FaceSubtype))
	}
}

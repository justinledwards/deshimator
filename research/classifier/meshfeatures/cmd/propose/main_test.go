package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"meshfeatures/proposal"
)

func TestIndexedInput(t *testing.T) {
	path := filepath.Join(t.TempDir(), "mesh.json")
	mesh := input{Position: []float64{0, 0, 0, 1, 0, 0, 1, 1, 0, 0, 1, 0}, Index: []int{0, 1, 2, 0, 2, 3}}
	for _, tc := range []struct {
		faces  [][]int
		whole  bool
		source string
	}{
		{[][]int{{1, 0}, {1}}, false, "supplied"},
		{nil, true, "whole"},
		{nil, false, "segmented"},
		{[][]int{}, false, ""},
		{[][]int{{0, 0}}, false, ""},
		{[][]int{{1, 2}}, false, ""},
		{[][]int{{0}}, true, ""},
	} {
		mesh.Patches = tc.faces
		js, err := json.Marshal(mesh)
		if err != nil {
			t.Fatal(err)
		}
		if err = os.WriteFile(path, js, 0600); err != nil {
			t.Fatal(err)
		}
		var buf bytes.Buffer
		err = run(path, tc.whole, 0, &buf)
		if tc.source == "" {
			if err == nil || buf.Len() != 0 {
				t.Fatalf("expected atomic error for %+v", tc)
			}
			continue
		}
		if err != nil {
			t.Fatal(err)
		}
		// Decode into a slice to ensure all hypotheses reached the wire.
		var result struct {
			Source  string   `json:"patchSource"`
			Order   []string `json:"normalizedRMSOrder"`
			Patches []struct {
				ID, Triangles int
				Prioritize    bool
				RMS           []float64 `json:"normalizedRMS"`
				Ranked        []proposal.Hypothesis
			}
		}
		if err = json.Unmarshal(buf.Bytes(), &result); err != nil {
			t.Fatal(err)
		}
		if result.Source != tc.source || !slices.Equal(result.Order, proposal.Classes()[:proposal.Analytic]) || len(result.Patches) != max(1, len(tc.faces)) {
			t.Fatalf("unexpected response: %s", buf.String())
		}
		for i, p := range result.Patches {
			if p.ID != i || p.Prioritize || p.Triangles != 2-i || len(p.RMS) != proposal.Analytic || p.RMS[0] > 1e-8 || len(p.Ranked) != proposal.Families {
				t.Fatalf("invalid small patch: %+v", p)
			}
		}
	}
}

func TestBenchyProposals(t *testing.T) {
	path := os.Getenv("BENCHY_STL")
	if path == "" {
		t.Skip("set BENCHY_STL to the original single-part 3DBenchy.stl")
	}
	var buf bytes.Buffer
	if err := run(path, false, 0, &buf); err != nil {
		t.Fatal(err)
	}
	var out report
	if err := json.Unmarshal(buf.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if out.Source != "segmented" || len(out.Records) != 1355 {
		t.Fatal("unexpected segmentation")
	}
	triangles := 0
	for i, row := range out.Records {
		triangles += row.Triangles
		if row.ID != i || row.Surface == "" || row.Ranked[0].Votes == 0 || row.Triangles < 6 && row.Prioritize {
			t.Fatalf("bad source mapping or vote in patch %d", i)
		}
	}
	if triangles != 225143 {
		t.Fatalf("classified %d triangles", triangles)
	}
	// Regression checks on the original STL, not independently labeled data.
	for id, want := range map[int]string{20: "plane", 51: "cylinder", 260: "cone", 314: "torus", 321: "rolling_fillet", 404: "loft", 441: "loft", 576: "freeform"} {
		if got := out.Records[id].Ranked[0].Family; got != want {
			t.Errorf("patch %d: got %s, wanted %s", id, got, want)
		}
	}
}

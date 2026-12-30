package solver

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"io"
	"testing"
)

func TestSeparateAssembly3MFPreservesOverlappingParts(t *testing.T) {
	s := testAppendScan(testSourceBox(Vec{0, 0, 0}, Vec{4, 4, 4}, false), testSourceBox(Vec{2, 1, 1}, Vec{6, 5, 5}, false))
	r, e := BuildComponentAssembly(s, ComponentAssemblyOptions{Target: 24, AbsoluteTolerance: .01, DetailSamples: 1000})
	if e != nil || !r.Report.AllPartsValid || r.Report.JointAssemblyValid {
		t.Fatalf("expected independent parts: %v", e)
	}
	var raw bytes.Buffer
	if e = WriteSeparateAssembly3MF(&raw, r.Parts); e != nil {
		t.Fatal(e)
	}
	z, e := zip.NewReader(bytes.NewReader(raw.Bytes()), int64(raw.Len()))
	if e != nil {
		t.Fatal(e)
	}
	var data []byte
	for _, f := range z.File {
		if f.Name == "3D/3dmodel.model" {
			x, e := f.Open()
			if e != nil {
				t.Fatal(e)
			}
			data, e = io.ReadAll(x)
			x.Close()
			if e != nil {
				t.Fatal(e)
			}
		}
	}
	var out struct {
		Objects []struct {
			ID   int `xml:"id,attr"`
			Mesh struct {
				Vertices []struct {
					X float64 `xml:"x,attr"`
					Y float64 `xml:"y,attr"`
					Z float64 `xml:"z,attr"`
				} `xml:"vertices>vertex"`
				Triangles []struct {
					A int `xml:"v1,attr"`
					B int `xml:"v2,attr"`
					C int `xml:"v3,attr"`
				} `xml:"triangles>triangle"`
			} `xml:"mesh"`
			Parts []struct {
				ID        int    `xml:"objectid,attr"`
				Transform string `xml:"transform,attr"`
			} `xml:"components>component"`
		} `xml:"resources>object"`
	}
	if e = xml.Unmarshal(data, &out); e != nil {
		t.Fatal(e)
	}
	if len(out.Objects) != 3 || len(out.Objects[2].Parts) != 2 {
		t.Fatal("missing separate components")
	}
	for i, p := range r.Parts {
		o := out.Objects[i]
		if len(o.Mesh.Vertices)*3 != len(p.Mesh.Position) || len(o.Mesh.Triangles)*3 != len(p.Mesh.Index) {
			t.Fatal("part changed")
		}
		for j, v := range o.Mesh.Vertices {
			if [3]float64{v.X, v.Y, v.Z} != [3]float64{p.Mesh.Position[3*j], p.Mesh.Position[3*j+1], p.Mesh.Position[3*j+2]} {
				t.Fatal("positions changed")
			}
		}
		if out.Objects[2].Parts[i].ID != i+1 || out.Objects[2].Parts[i].Transform != "" {
			t.Fatal("not identity placement")
		}
	}
}

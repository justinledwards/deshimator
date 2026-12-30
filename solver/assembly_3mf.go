package solver

import (
	"archive/zip"
	"bufio"
	"fmt"
	"io"
	"strconv"
)

// WriteSeparateAssembly3MF preserves each verified part as its own 3MF mesh
// object plus one assembly referencing the parts at identity transforms.
// Coordinates are unchanged and no Boolean operation is implied. 3MF requires
// a declared unit; unitless STL/OBJ input uses the conventional millimeter
// label, explicitly reported to the user.
func WriteSeparateAssembly3MF(w io.Writer, parts []ComponentAssemblyPart) error {
	if len(parts) == 0 || len(parts) > 256 {
		return fmt.Errorf("invalid parts for assembly")
	}
	z := zip.NewWriter(w)
	write := func(name, body string) error {
		f, e := z.Create(name)
		if e != nil {
			return e
		}
		_, e = io.WriteString(f, body)
		return e
	}
	if e := write("[Content_Types].xml", `<?xml version="1.0" encoding="UTF-8"?><Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"><Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/><Default Extension="model" ContentType="application/vnd.ms-package.3dmanufacturing-3dmodel+xml"/></Types>`); e != nil {
		return e
	}
	if e := write("_rels/.rels", `<?xml version="1.0" encoding="UTF-8"?><Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Target="/3D/3dmodel.model" Id="rel0" Type="http://schemas.microsoft.com/3dmanufacturing/2013/01/3dmodel"/></Relationships>`); e != nil {
		return e
	}
	model, e := z.Create("3D/3dmodel.model")
	if e != nil {
		return e
	}
	b := bufio.NewWriter(model)
	var err error
	put := func(s string) {
		if err == nil {
			_, err = b.WriteString(s)
		}
	}
	number := func(v float64) string { return strconv.FormatFloat(v, 'g', -1, 64) }
	put(`<?xml version="1.0" encoding="UTF-8"?><model unit="millimeter" xml:lang="en-US" xmlns="http://schemas.microsoft.com/3dmanufacturing/core/2015/02"><resources>`)
	for j, part := range parts {
		m := part.Mesh
		if e := sourceValidateScan(Scan{Position: m.Position, Index: m.Index}); e != nil {
			return e
		}
		if len(m.Index)/3 == 0 {
			return fmt.Errorf("empty part")
		}
		put(fmt.Sprintf(`<object id="%d" type="model" name="component-%03d"><mesh><vertices>`, j+1, part.Index))
		for i := 0; i < len(m.Position); i += 3 {
			put(`<vertex x="` + number(m.Position[i]) + `" y="` + number(m.Position[i+1]) + `" z="` + number(m.Position[i+2]) + `"/>`)
		}
		put("</vertices><triangles>")
		for i := 0; i < len(m.Index); i += 3 {
			put(fmt.Sprintf(`<triangle v1="%d" v2="%d" v3="%d"/>`, m.Index[i], m.Index[i+1], m.Index[i+2]))
		}
		put("</triangles></mesh></object>")
	}
	id := len(parts) + 1
	put(fmt.Sprintf(`<object id="%d" type="model" name="Separate parts assembly"><components>`, id))
	for j := range parts {
		put(fmt.Sprintf(`<component objectid="%d"/>`, j+1))
	}
	put(fmt.Sprintf(`</components></object></resources><build><item objectid="%d"/></build></model>`, id))
	if err != nil {
		return err
	}
	if e = b.Flush(); e != nil {
		return e
	}
	return z.Close()
}

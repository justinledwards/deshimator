package solve

import (
	"path/filepath"

	"deshimator/research/holdouts/source-detail-bench/qa/audit"
)

// Separate STEP import and native-export validity from the geometry comparison.
// Only discover has an original reference. Replay must never require a mesh.
type DeflectionAudit struct {
	Name         string
	Reference    string `json:",omitempty"`
	Self         audit.SelfReport
	Original     *audit.ComparisonReport `json:",omitempty"`
	TopologyPass bool
}

func (c *Component) inspectDeflections(dir string, src *mesh, label string) error {
	var ref audit.TopologyReport
	if src != nil {
		ref = src.Topology()
	}
	for _, name := range []string{"coarse", "readback", "fine"} {
		file := string(c.Part.Output) + "." + name + ".stl"
		path := filepath.Join(dir, "exports", file)
		m, err := audit.Load(path)
		if err != nil {
			return err
		}
		check := m.Check(path)
		check.Mesh.Path = file
		if name == "readback" {
			name = "nominal"
		}
		r := DeflectionAudit{Name: name, Self: check, TopologyPass: check.SelfValid && check.Topology.Components == 1 && check.Topology.GlobalSignedVolume > 0}
		if src != nil {
			r.Reference = label
			result := src.Compare(m, c.goal(), ref, check.Topology)
			r.Original = &result
		}
		c.Deflections = append(c.Deflections, r)
	}
	return nil
}

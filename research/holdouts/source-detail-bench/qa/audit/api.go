// Package audit measures written STL independently of the reconstruction kernel.
package audit

import "fmt"

func Load(path string) (*Mesh, error) {
	m, e := loadSTL(path)
	if e != nil {
		return nil, e
	}
	for _, x := range m.Pos {
		if !finite64(x) {
			return nil, fmt.Errorf("nonfinite coordinate")
		}
	}
	return m, nil
}

// Indexed accepts already compacted, exact-position welded positions/indices.
func Indexed(pos []float64, idx []int) *Mesh {
	m := &Mesh{Pos: pos, Idx: idx, Triangles: len(idx) / 3}
	m.finish()
	return m
}
func (m *Mesh) ExtentDiameter() float64  { return m.intrinsicExtent() }
func (m *Mesh) Vertex(i int) V           { return m.vertex(i) }
func (m *Mesh) Triangle(i int) (V, V, V) { return m.tri(i) }
func (m *Mesh) Topology() TopologyReport { t, _ := computeSelf(m, false); return t }
func (m *Mesh) Check(path string) SelfReport {
	r := selfReport(path, m)
	r.Mesh.Triangles = m.Triangles
	r.Mesh.Vertices = len(m.Pos) / 3
	return r
}
func (m *Mesh) Compare(out *Mesh, rel float64, refTopo, outTopo TopologyReport) ComparisonReport {
	return doCompare(m, out, "", "", rel, rel*m.intrinsicExtent(), 25000, 12500, refTopo, outTopo, nil, 0)
}
func (m *Mesh) Tree() *BVH                   { return newBVH(m) }
func (t *BVH) Nearest(q V) (float64, int, V) { return t.nearest(q) }
func (m *Mesh) Volume() float64              { v, _ := m.signedVolumeArea(); return v }

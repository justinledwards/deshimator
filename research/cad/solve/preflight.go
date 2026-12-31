package solve

import (
	"fmt"
	"math"
	"sort"

	"deshimator/research/holdouts/source-detail-bench/qa/audit"
	"deshimator/solver"
)

// InputPreflight is retained in the RE report, including refused repairs.
// Source triangle identities and patterns used by detection refer to the
// selected working mesh, never to a decimated proxy or a manually supplied
// CAD model. The input file is never modified.
type InputPreflight struct {
	RawTriangles, WorkingTriangles, VertexComponents, Parts int
	Selected, Reason                                        string
	ExactRepair                                             *solver.SourceRepairReport `json:",omitempty"`
	FoldRepair                                              *solver.SourceRepairReport `json:",omitempty"`
	SourcePairs                                             []solver.SourceShellPair   `json:",omitempty"`
	PairWarning                                             string                     `json:",omitempty"`
	PartReports                                             []PartPreflight
}

type PartPreflight struct {
	PartID                     ID
	BeforeLocalRepair, Working *audit.SelfReport
	Selected                   string
	Reason                     string                     `json:",omitempty"`
	FoldRepair                 *solver.SourceRepairReport `json:",omitempty"`
	OriginalRef                bool
}

// A successful exact topology repair must be independently bounded against
// the original surface, not just return a nicer edge count. These gates
// mirror the production source-repair policy. Partial repairs can remove
// proven artifacts but residual defects remain visible.
func exactRepairSafe(r solver.SourceRepairReport) bool {
	v := r.Verification
	e := v.Errors
	return v.BoundsExact && v.CoordinatesUnchanged && e.Applicable &&
		e.ForwardMax == 0 && e.ReverseMax == 0 &&
		e.HighCurvatureMax == 0 && e.WorstLocalMax == 0 &&
		(!v.SignedVolume.Applicable || v.SignedVolume.Preserved) &&
		v.TotalCrossingsAfter <= v.TotalCrossingsBefore
}

func scanOf(m *mesh) solver.Scan { return solver.Scan{Position: m.Pos, Index: m.Idx} }
func meshOf(m solver.Mesh) *mesh { return audit.Indexed(m.Position, m.Index) }

func foldRepairSafe(r solver.SourceRepairReport) bool {
	a := r.Folds
	return a != nil && a.Verified && a.PrepassCoverage && a.PairsChecked &&
		!a.Truncated && len(a.Remaining) == 0 &&
		a.SurfaceBound >= 0 && !math.IsNaN(a.SurfaceBound) &&
		a.SurfaceBound <= a.Limit
}

func closedForFold(t audit.TopologyReport) bool {
	return t.Boundary == 0 && t.NonManifold == 0 && t.Degenerate == 0 &&
		t.DuplicateFaces == 0 && t.PinchedVertices == 0 && t.WindingErrors == 0 &&
		t.Components == 1 && t.GlobalSignedVolume > 0
}

// prepareCADInput is the mandatory first phase of discover. It reuses the
// existing no-reduce repair and production assembly partition, then attempts
// the shipped bounded unfolding only where a closed component has measured
// conflicts. No arbitrary filling, destructive union, QEM or decimation.
func prepareCADInput(raw *mesh) (InputPreflight, []*mesh, []*mesh, error) {
	p := InputPreflight{RawTriangles: raw.Triangles, WorkingTriangles: raw.Triangles, Selected: "original"}
	working := raw
	fixed, err := solver.RepairSourceTopologyWithOptions(scanOf(raw), solver.SourceRepairOptions{NoReduce: true, DetailSamples: 4096})
	if err != nil {
		p.Reason = "source repair refused: " + err.Error()
	} else {
		p.ExactRepair = &fixed.Report
		if fixed.Mesh.Triangles > 0 && exactRepairSafe(fixed.Report) {
			working = meshOf(fixed.Mesh)
			p.Selected = "exact-topology-repair"
			if len(fixed.Report.AppliedOperations) == 0 {
				working = raw
				p.Selected = "original-checked"
			}
			p.Reason = "Coordinate-preserving repair passed original-surface checks; residuals retained in report."
		} else {
			p.Reason = "Exact repair failed the original-surface or bounds gate; original retained."
			// Near-collinear seam swaps can have a nonzero yet provable
			// bounded error. Retry the existing strict unfolding recipe,
			// not an unverified topology patch. Preserve assembly identity.
			if fixed.Report.After.Topology.Components == 1 && fixed.Report.After.Topology.Boundary == 0 && fixed.Report.After.Topology.NonManifold == 0 {
				f, e := solver.RepairSourceFolds(scanOf(raw), 4096)
				if e == nil {
					p.FoldRepair = &f.Report
					if foldRepairSafe(f.Report) {
						m := meshOf(f.Mesh)
						if m.Check("").SelfValid {
							working = m
							p.Selected = "bounded-unfold"
							p.Reason = "Existing bounded unfolding and independent topology audit passed; raw fidelity will be checked separately."
						}
					}
				}
			}
		}
	}
	p.WorkingTriangles = working.Triangles
	var parts []solver.Scan
	// Production partition detects separate closed shells at ambiguous
	// contacts. Use its pair relation report; never silently merge shells.
	parts, p.VertexComponents, p.SourcePairs, err = solver.PartitionSourceAssembly(scanOf(working))
	if err != nil {
		if len(parts) == 0 {
			return p, nil, nil, err
		}
		p.PairWarning = err.Error()
	}
	p.Parts = len(parts)
	if len(parts) == 0 || len(parts) > 1024 {
		return p, nil, nil, fmt.Errorf("invalid assembly part count %d", len(parts))
	}
	// Preserve prior CAD order: larger components first. Pair indices are
	// explicitly mapped into this order so questions refer to the same IDs.
	type item struct {
		m   *mesh
		old int
	}
	items := make([]item, len(parts))
	for i, s := range parts {
		items[i] = item{audit.Indexed(s.Position, s.Index), i}
	}
	sort.SliceStable(items, func(i, j int) bool { return items[i].m.Triangles > items[j].m.Triangles })
	remap := make([]int, len(items))
	for i, it := range items {
		remap[it.old] = i
	}
	for i := range p.SourcePairs {
		p.SourcePairs[i].A = remap[p.SourcePairs[i].A]
		p.SourcePairs[i].B = remap[p.SourcePairs[i].B]
	}
	refs, originals := make([]*mesh, len(items)), make([]*mesh, len(items))
	for i, it := range items {
		m := it.m
		report := m.Check("")
		part := PartPreflight{PartID: ID(fmt.Sprintf("part-%04d", i)), BeforeLocalRepair: &report, Working: &report, Selected: "preflight-surface"}
		if p.Selected == "bounded-unfold" && len(items) == 1 {
			originals[i] = raw
			originalReport := raw.Check("")
			part.BeforeLocalRepair = &originalReport
			part.OriginalRef = true
		}
		if !report.SelfValid && closedForFold(report.Topology) {
			f, e := solver.RepairSourceFolds(scanOf(m), 4096)
			if e == nil {
				part.FoldRepair = &f.Report
				if foldRepairSafe(f.Report) {
					candidate := meshOf(f.Mesh)
					q := candidate.Check("")
					if q.SelfValid && q.Topology.Components == 1 {
						originals[i] = m
						part.OriginalRef = true
						part.Working = &q
						part.Selected = "bounded-unfold"
						m = candidate
					}
				}
			} else {
				part.Reason = e.Error()
			}
		}
		if !part.Working.SelfValid && part.Reason == "" {
			part.Reason = "Unresolved source defects: detection may proceed, strict reconstruction certification withheld."
		}
		refs[i] = m
		p.PartReports = append(p.PartReports, part)
	}
	p.WorkingTriangles = 0
	for _, m := range refs {
		p.WorkingTriangles += m.Triangles
	}
	return p, refs, originals, nil
}

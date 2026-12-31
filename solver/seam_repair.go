package solver

import (
	"fmt"
	"math"
	"time"
)

const (
	seamPairLimit = 2048
	seamTrials    = 100000
	seamFraction  = 12e-6
)

// FoldEdit is indexed on the coordinate-preserving topology repair. Its
// indices, face order and vertex count do not change during unfolding.
type FoldEdit struct {
	Vertex   int
	From, To Vec
}

// FoldAudit describes a trial. Only Verified permits using its edits. On
// rejection the API returns the regular source-repair mesh and keeps the
// proposed delta in this ledger for diagnosis.
type FoldAudit struct {
	PrepassExact                                         bool
	PrepassSwaps                                         int
	PrepassBound, SurfaceBound                           float64
	Verified, PrepassCoverage, PairsChecked, Truncated   bool
	Rejection                                            string
	Prepass                                              Topology
	IntrinsicExtent, Limit, NearThreshold                float64
	Initial, Remaining                                   []FoldPair
	Attempts, Steps, StripSteps, ChangedFaces            int
	Edits                                                []FoldEdit
	MaxMove, MaxEdgeFraction, PrepassVolume, TrialVolume float64
	ElapsedMS                                            float64
}

// RepairSourceFolds is opt-in and source-derived. Start with the ordinary
// exact topology repair. Only local self-intersections in an isolated,
// consistently oriented closed shell can authorize vertex movement.
// A partial result is diagnostic, never an accepted repaired mesh.
func RepairSourceFolds(input Scan, detail int) (SourceRepairResult, error) {
	return repairSourceFoldsWithCache(input, detail, &treeCache{})
}

func repairSourceFoldsWithCache(input Scan, detail int, cache *treeCache) (SourceRepairResult, error) {
	stageInc(scRepairSourceFolds)
	start := time.Now()
	if len(input.Index) > 3_000_000 || len(input.Position) > 9_000_000 {
		return SourceRepairResult{}, fmt.Errorf("unfold research limit is one million facets or three million vertices")
	}
	if detail <= 0 {
		detail = 4096
	}
	detail = min(20000, max(32, detail))
	r, err := repairSourceTopologyWithOptionsCached(input, SourceRepairOptions{NoReduce: true, DetailSamples: detail}, nil, true)
	if err != nil {
		return r, err
	}
	audit := &FoldAudit{Prepass: r.Report.After.Topology}
	r.Report.Mode = "source-unfold"
	r.Report.Folds = audit
	began := time.Now()
	reason := tryUnfold(input, &r, detail)
	if reason != "" {
		audit.Rejection = reason
		r.Report.Status = "partial"
		r.Report.UnsupportedReasons = append(r.Report.UnsupportedReasons, "unfold_refused")
		r.Report.Warnings = append(r.Report.Warnings, "Unfolding refused. Output is the diagnostic topology prepass only. "+reason)
	} else {
		audit.Verified = true
		if len(audit.Edits) == 0 {
			r.Report.Warnings = []string{"Source-derived topology prepass validated. No unfolding movement or reduction. See the separate prepass coverage bound."}
		}
	}
	audit.ElapsedMS = float64(time.Since(began)) / 1e6
	r.Report.ElapsedMS = float64(time.Since(start)) / 1e6
	return r, nil
}

func tryUnfold(input Scan, r *SourceRepairResult, detail int) string {
	p := &r.Report
	a := p.Folds
	base := r.Mesh
	d := p.After
	if !closedForVolume(d.Topology) || d.FanErrors != 0 || d.WindingErrors != 0 || len(d.Shells) == 0 {
		return "closed manifold with consistent winding required"
	}
	if err := validateUnfoldShellNesting(d); err != nil {
		return err.Error()
	}
	geometryChanged := false
	for _, code := range p.UnsupportedReasons {
		if code == "source_geometry_verification_failed" && p.Verification.BoundsExact && p.Verification.CoordinatesUnchanged && p.Verification.Errors.Applicable {
			geometryChanged = true
			// A thin marker can change the surface. Defer this particular
			// failure to the continuous proof and sampled error checks below.
			continue
		}
		if code != SourceCodeSelfIntersection {
			return "unresolved topology: " + code
		}
	}
	for _, x := range base.Position {
		if float64(float32(x)) != x {
			return "requires coordinates exactly representable in binary STL"
		}
	}
	s := Scan{Position: base.Position, Index: base.Index}
	a.IntrinsicExtent = IntrinsicExtent(s)
	a.Limit = seamFraction * a.IntrinsicExtent
	if !finite(a.Limit) || a.Limit <= 0 {
		return "invalid scale"
	}
	if !p.Verification.BoundsExact {
		return "topology prepass changed bounds"
	}
	sourceWorkingSetBoundary()
	a.PrepassExact = seamCoverage(input, base)
	if a.PrepassExact && geometryChanged {
		return "exact prepass disagrees with independent surface samples"
	}
	if !a.PrepassExact {
		old := p.Before.Topology
		old.Degenerate = 0
		if old != d.Topology || p.Before.FanErrors != 0 || p.Before.WindingErrors != 0 || !p.Verification.SignedVolume.Preserved {
			return "cannot establish topology and volume invariants for a bounded prepass"
		}
		if len(p.Before.Shells) != len(d.Shells) {
			return "bounded prepass changed shell count"
		}
		for i, sh := range d.Shells {
			prev := p.Before.Shells[i]
			topo := prev.Topology
			topo.Degenerate = 0
			if topo != sh.Topology || prev.Bounds != sh.Bounds || math.Abs(sh.SignedVolume-prev.SignedVolume) > 1e-9*math.Abs(prev.SignedVolume) {
				return "bounded prepass changed shell topology, bounds or volume"
			}
		}
		a.PrepassSwaps, a.PrepassBound = seamSwapCoverage(input, base)
		if a.PrepassSwaps == 0 || a.PrepassBound > a.IntrinsicExtent*1e-6 {
			return "could not prove bounded coverage for topology prepass"
		}
		for i := range p.AppliedOperations {
			if p.AppliedOperations[i].Operation == "split_t_junction_edges" {
				p.AppliedOperations[i].Detail = "thin T markers with a measured two-way diagonal-swap bound"
			}
		}
	}
	if !p.Verification.Errors.Applicable || max(p.Verification.Errors.ForwardMax, p.Verification.Errors.ReverseMax, p.Verification.Errors.HighCurvatureMax, p.Verification.Errors.WorstLocalMax) > a.Limit {
		return "prepass exceeds sampled distance bound"
	}
	a.PrepassCoverage = true
	a.SurfaceBound = a.PrepassBound
	m := newSeam(s, a.Limit-a.PrepassBound)
	a.PrepassVolume, _ = signedVolumeArea(base.Position, base.Index)
	a.TrialVolume = a.PrepassVolume
	a.NearThreshold = m.near
	a.Initial = seamPairs(m.t, seamPairLimit+1, m.near)
	a.PairsChecked = true
	a.Remaining = a.Initial
	if len(a.Initial) > seamPairLimit {
		a.Truncated = true
		return "too many conflicts for local repair"
	}
	if len(a.Initial) == 0 {
		if d.TotalCrossings != 0 {
			return "conflicting intersection diagnoses"
		}
		if !a.PrepassExact {
			p.Status = "repaired"
			p.UnsupportedReasons = []string{}
			p.Residual = d.Findings
		}
		return ""
	}
	if len(d.Shells) > 1 {
		for _, pair := range d.ShellPairs {
			gap := pair.MinSeparation
			if !pair.BoundsOverlap {
				gap = math.Sqrt(sourceBoxDistanceSq(d.Shells[pair.A].Bounds, d.Shells[pair.B].Bounds))
			}
			if pair.Relation != "disjoint" || gap <= 2*a.Limit {
				return "insufficient separation for independent shell repair"
			}
		}
		if !m.isolate(s, len(d.Shells), a.PrepassBound) {
			return "could not isolate closed shells"
		}
	}
	exact := false
	for _, pr := range a.Initial {
		if !m.local(pr) {
			return "intersection or near contact outside a local two-hop neighborhood"
		}
		if pr.Kind == "unresolved" {
			return "could not determine intersection type"
		}
		if pr.Kind != "near_contact" {
			exact = true
		}
	}
	if !exact {
		return "proximity alone does not authorize moving a surface"
	}
	pairs := append([]FoldPair(nil), a.Initial...)
	for pass := 0; pass < 8 && len(pairs) > 0; pass++ {
		var n int
		pairs, n = m.movePass(pairs, m.best)
		if n == 0 && m.attempts < seamTrials {
			pairs, n = m.movePass(pairs, m.stripMove)
			a.StripSteps += n
		}
		a.Steps += n
		if n == 0 {
			break
		}
	}
	a.Attempts = m.attempts
	trial := base
	trial.Position = m.pos
	seen := make(map[Vec]bool, base.Vertices)
	for v := range base.Vertices {
		x, y := seamPoint(base.Position, v), m.point(v)
		if seen[y] {
			return "STL would weld distinct vertices"
		}
		seen[y] = true
		if x == y {
			continue
		}
		dist := m.bound(v, y)
		if !finite(dist) {
			return "trial exceeded its displacement budget"
		}
		a.MaxMove = max(a.MaxMove, dist)
		a.Edits = append(a.Edits, FoldEdit{v, x, y})
		for _, i := range m.star[v] {
			for _, u := range m.t.t[i].ids {
				if u != v {
					a.MaxEdgeFraction = max(a.MaxEdgeFraction, dist/norm(sub(x, seamPoint(base.Position, u))))
				}
			}
		}
	}
	a.SurfaceBound = a.PrepassBound + a.MaxMove
	a.ChangedFaces = len(m.changed)
	a.TrialVolume, _ = signedVolumeArea(trial.Position, trial.Index)
	a.Remaining = pairs
	if len(pairs) > 0 && a.Attempts >= seamTrials {
		return "candidate limit reached"
	}
	if len(pairs) > 0 {
		return "no verified local correction for all conflicts"
	}
	// Rebuild from scratch. Do not reuse incremental collision bookkeeping.
	out := Scan{Position: trial.Position, Index: trial.Index}
	a.Remaining = seamPairs(makeTree(out.Position, out.Index), seamPairLimit+1, m.near)
	if len(a.Remaining) > 0 {
		return "residual conflicts in full intersection audit"
	}
	after := diagnoseCanonicalSource(out, nil)
	if after.Topology != d.Topology || after.FanErrors != 0 || after.WindingErrors != 0 || after.TotalCrossings != 0 || len(after.Shells) != len(d.Shells) || validateUnfoldShellNesting(after) != nil {
		return "full topology or winding check failed"
	}
	for i, old := range d.Shells {
		sh := after.Shells[i]
		if sh.Bounds != old.Bounds || sh.Topology != old.Topology || math.Abs(sh.SignedVolume-old.SignedVolume) > 1e-5*math.Abs(old.SignedVolume) {
			return "shell bounds, topology or volume changed"
		}
	}
	for _, pair := range after.ShellPairs {
		if pair.Relation != "disjoint" {
			return "changed shell relationship"
		}
	}
	for _, f := range after.Findings {
		if !f.Supported {
			return "remaining source condition: " + f.Code
		}
	}
	// Signed volume of a self-intersecting source is only an algebraic
	// diagnostic. Bound the change separately from volume applicability.
	if !finite(a.TrialVolume) || math.Abs(a.TrialVolume-a.PrepassVolume) > 1e-5*math.Abs(a.PrepassVolume) {
		return "excessive signed volume change"
	}
	v := sourceVerify(input, trial, p.Before, after, detail, nil)
	if !v.BoundsExact || !v.Errors.Applicable || max(v.Errors.ForwardMax, v.Errors.ReverseMax, v.Errors.HighCurvatureMax, v.Errors.WorstLocalMax) > a.Limit {
		return "bounds or sampled distance validation failed"
	}
	// Coverage + fixed face indices gives a continuous two-way bound:
	// matching barycentric coordinates move by at most the largest vertex
	// displacement, including in triangles too small for area samples.
	r.Mesh = trial
	p.Verification = v
	p.After = after
	p.Residual = after.Findings
	p.Status = "repaired"
	p.UnsupportedReasons = []string{}
	p.AppliedOperations = append(p.AppliedOperations, SourceOperation{len(p.AppliedOperations) + 1, "unfold_local_slivers", len(a.Edits), fmt.Sprintf("fixed connectivity, maximum vertex displacement %.12g in source units", a.MaxMove)})
	p.Warnings = []string{"Opt-in source-derived repair with bounded vertex movement. No reduction or curve recipe. Original design intent is unknown. Prepass signed volume is diagnostic on intersecting input."}
	return ""
}

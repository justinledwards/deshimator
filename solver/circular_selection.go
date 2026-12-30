package solver

import (
	"sort"
)

// CircularFeatureSelection records one feature's actual guarded,
// all-structured and final-output corrected residual/cap measurements. The
// selected flag is the per-feature scoring decision; applied also requires the
// whole-model gates to accept the candidate.
type CircularFeatureSelection struct {
	StableID  string  `json:"stableId"`
	Kind      string  `json:"kind"`
	Index     int     `json:"index"`
	Selected  bool    `json:"selected"`
	Applied   bool    `json:"applied"`
	Reason    string  `json:"reason,omitempty"`
	Requested float64 `json:"requestedChord"`

	GuardedCorrectedP95           float64 `json:"guardedCorrectedP95,omitempty"`
	GuardedCorrectedMax           float64 `json:"guardedCorrectedMax,omitempty"`
	AllStructuredCorrectedP95     float64 `json:"allStructuredCorrectedP95,omitempty"`
	AllStructuredCorrectedMax     float64 `json:"allStructuredCorrectedMax,omitempty"`
	FinalCorrectedP95             float64 `json:"finalCorrectedP95,omitempty"`
	FinalCorrectedMax             float64 `json:"finalCorrectedMax,omitempty"`
	GuardedResidualOK             bool    `json:"guardedResidualOK"`
	AllStructuredResidualOK       bool    `json:"allStructuredResidualOK"`
	FinalResidualOK               bool    `json:"finalResidualOK"`
	RequiredResidualSections      int     `json:"requiredResidualSections"`
	GuardedResidualSections       int     `json:"guardedResidualSections"`
	AllStructuredResidualSections int     `json:"allStructuredResidualSections"`
	FinalResidualSections         int     `json:"finalResidualSections"`
	GuardedCapMet                 bool    `json:"guardedCapMet"`
	AllStructuredCapMet           bool    `json:"allStructuredCapMet"`
	FinalCapMet                   bool    `json:"finalCapMet"`
	GuardedMaxChord               float64 `json:"guardedMaxChord"`
	AllStructuredMaxChord         float64 `json:"allStructuredMaxChord"`
	FinalMaxChord                 float64 `json:"finalMaxChord"`
	SourceSections                int     `json:"sourceSections"`

	Radius          float64 `json:"radius"`
	ProfileResidual float64 `json:"profileResidual"`
	FitResidual     float64 `json:"fitResidual"`
	TangentFraction float64 `json:"tangentFraction"`
	SweepDegrees    float64 `json:"sweepDegrees"`
	BandColumns     int     `json:"bandColumns"`
	BandRows        int     `json:"bandRows"`
	RingVertices    int     `json:"ringVertices"`
	ProfileSamples  int     `json:"profileSamples"`
}

// CircularSelectionReport is the per-feature selection benchmark. Guarded and
// AllStructured are actual final-output comparisons; PerFeatureCandidate is
// the candidate built from the per-feature mask; Final is what was returned.
type CircularSelectionReport struct {
	Units               string                        `json:"units"`
	Features            []CircularFeatureSelection    `json:"features"`
	SelectedIDs         []string                      `json:"selectedIds"`
	Applied             bool                          `json:"applied"`
	HybridBuilt         bool                          `json:"hybridBuilt"`
	Guarded             SourceFeatureCandidateMetrics `json:"guarded"`
	AllStructured       SourceFeatureCandidateMetrics `json:"allStructured"`
	PerFeatureCandidate SourceFeatureCandidateMetrics `json:"perFeatureCandidate"`
	Final               SourceFeatureCandidateMetrics `json:"final"`
	Fallback            bool                          `json:"fallback"`
	FallbackReason      string                        `json:"fallbackReason,omitempty"`
}

type circularFeatureMetrics struct {
	CorrectedP95, CorrectedMax float64
	ResidualSections           int
	ResidualOK                 bool
	RequestedChord             float64
	CapMet                     bool
	CapSections                int
	CapCompleteSections        int
	MaxChord                   float64
}

type circularFeatureDescriptor struct {
	StableID                                                            string
	Kind                                                                string
	Index                                                               int
	Radius, ProfileResidual, FitResidual, TangentFraction, SweepDegrees float64
	BandColumns, BandRows, RingVertices, ProfileSamples                 int
	SourceSections                                                      int
}

func circularFeatureDescriptors(rep *CircularFilletReport) []circularFeatureDescriptor {
	if rep == nil {
		return nil
	}
	out := make([]circularFeatureDescriptor, 0, len(rep.Rings)+len(rep.Coaxial))
	for i, f := range rep.Rings {
		out = append(out, circularFeatureDescriptor{
			StableID: "cap-" + itoa(i), Kind: "cap", Index: i,
			Radius: f.FilletRadius, ProfileResidual: f.ProfileMaxResidual, FitResidual: f.RingFitError,
			TangentFraction: f.TangentFraction, BandColumns: f.BandColumns, BandRows: f.BandRows,
			RingVertices: f.RingVertices, ProfileSamples: f.ProfileSamples,
			SourceSections: f.Flat.Source.Sections,
		})
	}
	for i, f := range rep.Coaxial {
		out = append(out, circularFeatureDescriptor{
			StableID: "coax-" + itoa(i), Kind: "coaxial", Index: i,
			Radius: f.Radius, ProfileResidual: f.Residual, FitResidual: f.Residual,
			SweepDegrees: f.SweepDegrees, BandRows: f.Rows, RingVertices: f.StartVertices,
			SourceSections: f.Flat.Source.Sections,
		})
	}
	return out
}

func circularMeshArrays(m Mesh) ([]Vec, [][3]int) {
	P := make([]Vec, len(m.Position)/3)
	for i := range P {
		copy(P[i][:], m.Position[3*i:3*i+3])
	}
	F := make([][3]int, len(m.Index)/3)
	for i := range F {
		copy(F[i][:], m.Index[3*i:3*i+3])
	}
	return P, F
}

func sourceDetailNormalizedMesh(m Mesh, tr CoordinateTransform) Mesh {
	out := Mesh{Position: append([]float64(nil), m.Position...), Index: append([]int(nil), m.Index...),
		Vertices: len(m.Position) / 3, Triangles: len(m.Index) / 3}
	for i := range out.Position {
		out.Position[i] = (out.Position[i] - tr.Center[i%3]) / tr.Scale
	}
	return out
}

func auditCircularFeatureSet(src, out Mesh, rep *CircularFilletReport) []circularFeatureMetrics {
	if rep == nil {
		return nil
	}
	P, F := circularMeshArrays(src)
	Pout, Fout := circularMeshArrays(out)
	required := len(circResidualFractions)
	res := make([]circularFeatureMetrics, 0, len(rep.Rings)+len(rep.Coaxial))
	for i := range rep.Rings {
		f := rep.Rings[i]
		complete, p95, mx, ok := circularResidualAudit(P, Pout, F, Fout, "cap", f, CoaxialFillet{})
		measure := capFlatMeasure(Pout, Fout, f)
		requested := f.Flat.Requested
		capMet := requested > 0 && f.Flat.Source.Sections > 0 &&
			f.Flat.Source.CompleteSections == f.Flat.Source.Sections &&
			measure.CompleteSections == measure.Sections &&
			measure.MaxChord <= requested*(1+1e-6)
		res = append(res, circularFeatureMetrics{CorrectedP95: p95, CorrectedMax: mx,
			ResidualSections: complete, ResidualOK: ok && complete == required,
			RequestedChord: requested, CapMet: capMet, CapSections: measure.Sections,
			CapCompleteSections: measure.CompleteSections, MaxChord: measure.MaxChord})
	}
	for i := range rep.Coaxial {
		f := rep.Coaxial[i]
		complete, p95, mx, ok := circularResidualAudit(P, Pout, F, Fout, "coaxial", CircularFillet{}, f)
		measure := coaxFlatMeasure(Pout, Fout, f)
		requested := f.Flat.Requested
		capMet := requested > 0 && f.Flat.Source.Sections > 0 &&
			f.Flat.Source.CompleteSections == f.Flat.Source.Sections &&
			measure.CompleteSections == measure.Sections &&
			measure.MaxChord <= requested*(1+1e-6)
		res = append(res, circularFeatureMetrics{CorrectedP95: p95, CorrectedMax: mx,
			ResidualSections: complete, ResidualOK: ok && complete == required,
			RequestedChord: requested, CapMet: capMet, CapSections: measure.Sections,
			CapCompleteSections: measure.CompleteSections, MaxChord: measure.MaxChord})
	}
	return res
}

func circularFeatureDecision(id string, accepted map[string]bool, g, a circularFeatureMetrics) (bool, string) {
	if !accepted[id] {
		return false, "structured strip was not accepted by its own gates"
	}
	if !g.ResidualOK || !a.ResidualOK {
		return false, "corrected residual audit incomplete"
	}
	if !a.CapMet {
		return false, "structured feature did not verify the requested flat cap"
	}
	if !(a.CorrectedP95 < g.CorrectedP95) {
		return false, "corrected residual P95 did not improve"
	}
	if a.CorrectedMax > g.CorrectedMax*(1+1e-9)+1e-12 {
		return false, "corrected residual max worsened"
	}
	return true, "selected: corrected P95 improved; requested flat cap verified"
}

// circularFinalFeatureGate checks the actual final candidate, including
// initially unselected features in a hybrid. A complete guarded audit may
// not disappear, and a verified cap may not be lost.
func circularFinalFeatureGate(selected bool, guarded, candidate circularFeatureMetrics) (bool, string) {
	if selected {
		if !candidate.ResidualOK || !candidate.CapMet || !(candidate.CorrectedP95 < guarded.CorrectedP95) || candidate.CorrectedMax > guarded.CorrectedMax*(1+1e-9)+1e-12 {
			return false, "selected feature did not reproduce its complete corrected-residual/cap gain"
		}
		return true, ""
	}
	if guarded.CapMet && !candidate.CapMet {
		return false, "unselected feature lost its verified flat cap"
	}
	if guarded.ResidualOK && (!candidate.ResidualOK || candidate.CorrectedP95 > 1.05*guarded.CorrectedP95+1e-12 || candidate.CorrectedMax > 1.05*guarded.CorrectedMax+1e-12) {
		return false, "unselected feature lost or worsened its corrected residual"
	}
	return true, ""
}

type circularSelectionBuilder func(mask map[string]bool) (BuildResult, error)

// runCircularSelection compares actual guarded and all-structured final
// outputs, selects strips whose corrected residual improves while keeping a
// verified requested cap, builds at most one masked hybrid, and then applies
// the existing whole-model comparison. It never weakens the existing geometry,
// target, flat, topology, dimension or volume gates.
func runCircularSelection(o BuildOptions, tr CoordinateTransform, preStructured Mesh, all, guarded BuildResult, rep *CircularFilletReport, goalSourceUnits float64, buildHybrid circularSelectionBuilder) (BuildResult, *CircularSelectionReport) {
	report := &CircularSelectionReport{Units: "source units"}
	scale := tr.Scale
	guardedMetrics := featureCandidateMetrics(guarded.Report)
	allMetrics := featureCandidateMetrics(all.Report)
	report.Guarded = guardedMetrics
	report.AllStructured = allMetrics
	guardedNorm := sourceDetailNormalizedMesh(guarded.Mesh, tr)
	allNorm := sourceDetailNormalizedMesh(all.Mesh, tr)
	guardedAudits := auditCircularFeatureSet(preStructured, guardedNorm, rep)
	allAudits := auditCircularFeatureSet(preStructured, allNorm, rep)
	descs := circularFeatureDescriptors(rep)
	accepted := map[string]bool{}
	if rep != nil && rep.Structured != nil {
		for _, s := range rep.Structured.Strips {
			accepted[s.StableID] = s.Accepted
		}
	}
	if len(descs) != len(guardedAudits) || len(descs) != len(allAudits) {
		report.Fallback = true
		report.FallbackReason = "per-feature audit count mismatch"
		report.PerFeatureCandidate = guardedMetrics
		report.Final = guardedMetrics
		guarded.Report.SourceCircularSelection = report
		return guarded, report
	}
	selected := make([]bool, len(descs))
	reasons := make([]string, len(descs))
	var mask map[string]bool
	for i := range descs {
		selected[i], reasons[i] = circularFeatureDecision(descs[i].StableID, accepted, guardedAudits[i], allAudits[i])
		if selected[i] {
			if mask == nil {
				mask = map[string]bool{}
			}
			mask[descs[i].StableID] = true
		}
	}
	// Build the candidate from the selected mask. If no strip is selected,
	// the guarded baseline is the result; the all-structured benchmark is still
	// retained in the selection report.
	candidate := guarded
	candidateMetrics := guardedMetrics
	candidateAudits := guardedAudits
	hybridBuilt := false
	fallbackReason := ""
	candidateBuildFailed := false
	if len(mask) > 0 {
		allAcceptedSelected := true
		for _, d := range descs {
			if accepted[d.StableID] && !mask[d.StableID] {
				allAcceptedSelected = false
			}
		}
		if allAcceptedSelected {
			candidate = all
			candidateMetrics = allMetrics
			candidateAudits = allAudits
		} else {
			hybrid, err := buildHybrid(mask)
			if err != nil {
				candidateBuildFailed = true
				fallbackReason = "per-feature hybrid build failed: " + err.Error()
			} else {
				hybridBuilt = true
				candidate = hybrid
				candidateMetrics = featureCandidateMetrics(hybrid.Report)
				candidateAudits = auditCircularFeatureSet(preStructured, sourceDetailNormalizedMesh(hybrid.Mesh, tr), rep)
			}
		}
		// Verify that the candidate actually reproduces the selected per-feature
		// gains. This is a local final-output check, not an assumption from the
		// all-structured run.
		if !candidateBuildFailed {
			for i := range descs {
				if ok, why := circularFinalFeatureGate(selected[i], guardedAudits[i], candidateAudits[i]); !ok {
					fallbackReason = "feature " + descs[i].StableID + ": " + why
					candidateBuildFailed = true
					break
				}
			}
		}
	}
	report.PerFeatureCandidate = candidateMetrics
	report.HybridBuilt = hybridBuilt

	chosen := guarded
	compare := &SourceFeatureComparison{Selected: "guarded", Candidate: candidateMetrics, Guarded: guardedMetrics}
	finalAudits := guardedAudits
	applied := false
	switch {
	case len(mask) == 0:
		compare.Reason = "per-feature selection selected no strips"
		report.Fallback = true
		report.FallbackReason = compare.Reason
	case candidateBuildFailed:
		compare.Reason = fallbackReason
		report.Fallback = true
		report.FallbackReason = fallbackReason
	default:
		use, why := preferFeatureCandidate(candidateMetrics, guardedMetrics, goalSourceUnits)
		compare.Reason = why
		if use {
			chosen = candidate
			finalAudits = candidateAudits
			compare.Selected = "feature"
			applied = true
			report.Fallback = false
		} else {
			compare.Reason = why
			report.Fallback = true
			report.FallbackReason = "whole-model comparison selected guarded path: " + why
		}
	}
	report.Applied = applied
	report.Final = featureCandidateMetrics(chosen.Report)
	// Build the per-feature report after the final output is known.
	report.Features = make([]CircularFeatureSelection, 0, len(descs))
	for i, d := range descs {
		g, a, f := guardedAudits[i], allAudits[i], finalAudits[i]
		selReason := reasons[i]
		if selected[i] && !applied {
			selReason += "; not applied: whole-model fallback"
		}
		safeMetric := func(v float64, ok bool) float64 {
			if !ok {
				return 0
			}
			return v * scale
		}
		item := CircularFeatureSelection{
			StableID: d.StableID, Kind: d.Kind, Index: d.Index, Selected: selected[i], Applied: selected[i] && applied,
			Reason: selReason, Requested: g.RequestedChord * scale,
			GuardedCorrectedP95: safeMetric(g.CorrectedP95, g.ResidualOK), GuardedCorrectedMax: safeMetric(g.CorrectedMax, g.ResidualOK),
			AllStructuredCorrectedP95: safeMetric(a.CorrectedP95, a.ResidualOK), AllStructuredCorrectedMax: safeMetric(a.CorrectedMax, a.ResidualOK),
			FinalCorrectedP95: safeMetric(f.CorrectedP95, f.ResidualOK), FinalCorrectedMax: safeMetric(f.CorrectedMax, f.ResidualOK),
			GuardedResidualOK: g.ResidualOK, AllStructuredResidualOK: a.ResidualOK, FinalResidualOK: f.ResidualOK,
			RequiredResidualSections: len(circResidualFractions),
			GuardedResidualSections:  g.ResidualSections, AllStructuredResidualSections: a.ResidualSections, FinalResidualSections: f.ResidualSections,
			GuardedCapMet: g.CapMet, AllStructuredCapMet: a.CapMet, FinalCapMet: f.CapMet,
			GuardedMaxChord: g.MaxChord * scale, AllStructuredMaxChord: a.MaxChord * scale, FinalMaxChord: f.MaxChord * scale,
			SourceSections: d.SourceSections, Radius: d.Radius * scale, ProfileResidual: d.ProfileResidual * scale,
			FitResidual: d.FitResidual * scale, TangentFraction: d.TangentFraction, SweepDegrees: d.SweepDegrees,
			BandColumns: d.BandColumns, BandRows: d.BandRows, RingVertices: d.RingVertices, ProfileSamples: d.ProfileSamples,
		}
		report.Features = append(report.Features, item)
	}
	report.SelectedIDs = make([]string, 0, len(mask))
	for id := range mask {
		report.SelectedIDs = append(report.SelectedIDs, id)
	}
	sort.Strings(report.SelectedIDs)
	// Attempt accounting: report all candidate work involved in the decision.
	hybridAttempts := 0
	if hybridBuilt {
		hybridAttempts = candidate.Report.Attempts
	}
	chosen.Report.Attempts = all.Report.Attempts + guarded.Report.Attempts + hybridAttempts
	chosen.Report.Options = o
	chosen.Report.SourceCircularSelection = report
	chosen.Report.SourceFeatureComparison = compare
	if len(mask) == 0 {
		chosen.Report.Warnings = append(chosen.Report.Warnings, "Circular per-feature selection selected no strips; guarded source-detail output retained.")
	} else if candidateBuildFailed {
		chosen.Report.Warnings = append(chosen.Report.Warnings, "Circular per-feature candidate reverted to guarded source-detail output: "+fallbackReason)
	} else if !applied {
		chosen.Report.Warnings = append(chosen.Report.Warnings, "Circular per-feature candidate reverted to guarded source-detail output: "+compare.Reason)
	}
	return chosen, report
}

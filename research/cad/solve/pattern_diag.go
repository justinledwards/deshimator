package solve

import (
	"cmp"
	"math"
	mf "meshfeatures"
	"slices"
)

// PatternDiagnostic is compact, region-level triangle-pattern and seam
// evidence emitted in report.json for BRepJS composition and diagnostics.
// Feature detection evidence is diagnostic and never substitutes for a
// verified native CAD solve.
type PatternDiagnostic struct {
	Enabled                 bool                `json:"enabled"`
	TotalRegions            int                 `json:"totalRegions"`
	SurfaceAreaFraction     map[string]float64  `json:"surfaceAreaFraction"`
	FeatureCounts           map[string]int      `json:"featureCounts,omitempty"`
	ArrangementCounts       map[string]int      `json:"arrangementCounts,omitempty"`
	StripRecoveredRegions   int                 `json:"stripRecoveredRegions,omitempty"`
	PatternSplitRegions     int                 `json:"patternSplitRegions,omitempty"`
	StitchBandRegions       int                 `json:"stitchBandRegions,omitempty"`
	PatternShiftEdges       int                 `json:"patternShiftEdges,omitempty"`
	SmoothPatternShiftEdges int                 `json:"smoothPatternShiftEdges,omitempty"`
	SeamG0Creases           int                 `json:"seamG0Creases"`
	SeamG1Tangent           int                 `json:"seamG1Tangent"`
	SeamPatternShifts       int                 `json:"seamPatternShifts"`
	SeamCurvatureFlips      int                 `json:"seamCurvatureFlips"`
	FreeformClassifiedFrac  float64             `json:"freeformClassifiedFraction,omitempty"`
	SubtypeAreaFraction     map[string]float64  `json:"subtypeAreaFraction,omitempty"`
	SubpatchCount           int                 `json:"subpatchCount,omitempty"`
	TopRegions              []RegionPatternHint `json:"topRegions,omitempty"`
}

// RegionPatternHint summarizes one high-area region's tessellation signature
// and seam context for downstream local composition.
type RegionPatternHint struct {
	ID                   int             `json:"id"`
	Surface              string          `json:"surface"`
	Feature              string          `json:"feature,omitempty"`
	Arrangement          string          `json:"arrangement"`
	Subtype              string                  `json:"subtype,omitempty"`
	SubtypeConfidence    float64                 `json:"subtypeConfidence,omitempty"`
	SubtypeCoveredFrac   float64                 `json:"subtypeCoveredFraction,omitempty"`
	SubtypeHeldOutP95Rel float64                 `json:"subtypeHeldOutP95Rel,omitempty"`
	SubtypeSubpatches    int                     `json:"subtypeSubpatches,omitempty"`
	SubtypeFrame         *mf.LocalFrame          `json:"subtypeFrame,omitempty"`
	SubtypeCoefficients  []float64               `json:"subtypeCoefficients,omitempty"`
	SubtypeHypotheses    []SubtypeHypothesisHint `json:"subtypeHypotheses,omitempty"`
	Triangles            int                     `json:"triangles"`
	AreaFraction         float64 `json:"areaFraction"`
	RelativeDensity      float64 `json:"relativeDensity"`
	AspectP90            float64 `json:"aspectP90"`
	OrientationCoherence float64 `json:"orientationCoherence"`
	QuadStripFraction    float64 `json:"quadStripFraction"`
	Periodicity          float64 `json:"periodicity,omitempty"`
	BoundaryContrast     float64 `json:"boundaryContrast"`
	StitchScore          float64 `json:"stitchScore,omitempty"`
	LocalRadius          float64 `json:"localRadius,omitempty"`
	ModelRadius          float64 `json:"modelRadius,omitempty"`
	Neighbors            int     `json:"neighbors"`
	Supports             []int   `json:"supports,omitempty"`
}

// SubtypeHypothesisHint is a compact ranked candidate model entry for DSH.
type SubtypeHypothesisHint struct {
	Kind            string  `json:"kind"`
	Params          int     `json:"params"`
	Accepted        bool    `json:"accepted"`
	Confidence      float64 `json:"confidence"`
	RelHeldOutP95   float64 `json:"relHeldOutP95"`
	NormalAgreement float64 `json:"normalAgreement"`
	SimplerGain     float64 `json:"simplerGain,omitempty"`
}

func round4(x float64) float64 {
	if math.IsNaN(x) || math.IsInf(x, 0) {
		return 0
	}
	return math.Round(x*1e4) / 1e4
}

func round6(x float64) float64 {
	if math.IsNaN(x) || math.IsInf(x, 0) {
		return 0
	}
	return math.Round(x*1e6) / 1e6
}

func summarizePatterns(r *mf.Report) *PatternDiagnostic {
	if r == nil || r.Area <= 0 {
		return nil
	}
	d := &PatternDiagnostic{
		TotalRegions:        len(r.Regions),
		SurfaceAreaFraction: map[string]float64{},
		FeatureCounts:       map[string]int{},
	}
	if ps := r.PatternStats; ps != nil {
		d.Enabled = ps.Enabled
		d.ArrangementCounts = ps.ArrangementCounts
		d.StripRecoveredRegions = ps.StripRecoveredRegions
		d.PatternSplitRegions = ps.PatternSplitRegions
		d.StitchBandRegions = ps.StitchBandRegions
		d.PatternShiftEdges = ps.PatternShiftEdges
		d.SmoothPatternShiftEdges = ps.SmoothPatternShiftEdges
	}
	for _, reg := range r.Regions {
		d.SurfaceAreaFraction[reg.Surface] += reg.Area / r.Area
		if reg.Feature != "" {
			d.FeatureCounts[reg.Feature]++
		}
		if reg.Detail {
			d.FeatureCounts["detail"]++
		}
	}
	for k, v := range d.SurfaceAreaFraction {
		d.SurfaceAreaFraction[k] = round4(v)
	}
	for _, s := range r.Seams {
		if s.Continuity == "G0_crease" {
			d.SeamG0Creases++
		} else {
			d.SeamG1Tangent++
		}
		if s.PatternShiftFraction >= 0.35 || s.AreaRatio >= 2.2 || s.AspectRatioJump >= 2.0 {
			d.SeamPatternShifts++
		}
		if s.CurvatureSignFlip {
			d.SeamCurvatureFlips++
		}
	}
	if ss := r.SubtypeStats; ss != nil && ss.FreeformArea > 0 {
		d.FreeformClassifiedFrac = round4(ss.ClassifiedFreeformFrac)
		d.SubpatchCount = ss.SubpatchCount
		d.SubtypeAreaFraction = map[string]float64{}
		for k, v := range ss.AreaBySubtype {
			d.SubtypeAreaFraction[k] = round4(v / r.Area)
		}
	}
	// Deterministic top-12 regions by descending area for compact diagnostics.
	order := make([]int, len(r.Regions))
	for i := range order {
		order[i] = i
	}
	slices.SortStableFunc(order, func(a, b int) int {
		if r.Regions[a].Area != r.Regions[b].Area {
			return cmp.Compare(r.Regions[b].Area, r.Regions[a].Area)
		}
		return cmp.Compare(r.Regions[a].ID, r.Regions[b].ID)
	})
	limit := min(12, len(order))
	d.TopRegions = make([]RegionPatternHint, 0, limit)
	for _, idx := range order[:limit] {
		reg := r.Regions[idx]
		h := RegionPatternHint{
			ID:           reg.ID,
			Surface:      reg.Surface,
			Feature:      reg.Feature,
			Triangles:    reg.Triangles,
			AreaFraction: round4(reg.Area / r.Area),
			LocalRadius:  round4(reg.LocalRadius),
			Neighbors:    len(reg.Neighbors),
			Supports:     reg.Supports,
		}
		if reg.Model != nil {
			h.ModelRadius = round4(reg.Model.Radius)
		}
		if p := reg.Pattern; p != nil {
			h.Arrangement = p.Arrangement
			h.RelativeDensity = round4(p.RelativeDensity)
			h.AspectP90 = round4(p.AspectP90)
			h.OrientationCoherence = round4(p.OrientationCoherence)
			h.QuadStripFraction = round4(p.QuadStripFraction)
			h.Periodicity = round4(p.Periodicity)
			h.BoundaryContrast = round4(p.BoundaryContrast)
			h.StitchScore = round4(p.StitchScore)
		}
		if st := reg.Subtype; st != nil {
			h.Subtype = st.Kind
			h.SubtypeConfidence = round4(st.Confidence)
			h.SubtypeCoveredFrac = round4(st.CoveredFrac)
			h.SubtypeSubpatches = len(st.Subpatches)
			h.SubtypeFrame = st.Frame
			if st.Winner != nil {
				h.SubtypeHeldOutP95Rel = round6(st.Winner.RelHeldOutP95)
				h.SubtypeCoefficients = st.Winner.Coefficients
			}
			for _, cand := range st.Hypotheses {
				h.SubtypeHypotheses = append(h.SubtypeHypotheses, SubtypeHypothesisHint{
					Kind:            cand.Kind,
					Params:          cand.Params,
					Accepted:        cand.Accepted,
					Confidence:      round4(cand.Confidence),
					RelHeldOutP95:   round6(cand.RelHeldOutP95),
					NormalAgreement: round4(cand.NormalAgreement),
					SimplerGain:     round4(cand.SimplerGain),
				})
			}
		}
		d.TopRegions = append(d.TopRegions, h)
	}
	return d
}

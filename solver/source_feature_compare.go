package solver

// SourceFeatureComparison records a measured whole-mesh comparison. It is
// intentionally separate from the feature budget estimate and from the final
// chosen geometry report.
type SourceFeatureComparison struct {
	Selected           string `json:"selected"`
	Reason             string `json:"reason"`
	Candidate, Guarded SourceFeatureCandidateMetrics
}
type SourceFeatureCandidateMetrics struct {
	Triangles                                               int
	GeometryPassed, TargetMet, FlatRequested, FlatTargetMet bool
	ForwardP95, ReverseP95, HighP95, LocalP95               float64
}

func featureCandidateMetrics(r BuildReport) SourceFeatureCandidateMetrics {
	t := r.Transform.Scale
	m := SourceFeatureCandidateMetrics{
		Triangles: r.Output.Triangles, GeometryPassed: r.GeometryPassed, TargetMet: r.TargetMet,
		ForwardP95: r.Detail.Area.P95 * t, ReverseP95: r.Detail.ReverseArea.P95 * t, HighP95: r.Detail.HighCurvature.P95 * t,
	}
	if len(r.Detail.WorstBins) > 0 {
		m.LocalP95 = r.Detail.WorstBins[0].Stats.P95 * t
	}
	if k := r.SourceCircularFillets; k != nil {
		m.FlatRequested = k.FlatRequested
		m.FlatTargetMet = k.FlatTargetMet
	}
	return m
}

// Match actual target and validation, then tolerate at most 5% relative
// worsening of any measured source/reverse/high/local error (with a tiny
// numerical floor). Never sacrifice a valid existing result for an invalid
// one or silently relax a requested circular constraint.
func preferFeatureCandidate(c, b SourceFeatureCandidateMetrics, goal float64) (bool, string) {
	if !c.GeometryPassed && b.GeometryPassed {
		return false, "candidate geometry failed"
	}
	if c.GeometryPassed && !b.GeometryPassed {
		return true, "candidate passes geometry; guarded path does not"
	}
	if !c.GeometryPassed && !b.GeometryPassed {
		return false, "neither candidate passes geometry"
	}
	if b.FlatRequested && b.FlatTargetMet && (!c.FlatRequested || !c.FlatTargetMet) {
		return false, "candidate misses existing verified flat target"
	}
	if c.FlatRequested && c.FlatTargetMet && b.FlatRequested && !b.FlatTargetMet && c.TargetMet {
		return true, "candidate verifies the requested flat target"
	}
	if b.TargetMet && !c.TargetMet {
		return false, "candidate misses triangle target"
	}
	if c.TargetMet && !b.TargetMet {
		return true, "candidate meets triangle target; guarded path overshoots"
	}
	if !c.TargetMet && !b.TargetMet && c.Triangles > b.Triangles {
		return false, "candidate triangle overshoot is larger"
	}
	floor := goal * 1e-5
	for _, v := range []struct {
		name string
		c, b float64
	}{{"forward P95", c.ForwardP95, b.ForwardP95}, {"reverse P95", c.ReverseP95, b.ReverseP95}, {"high-curvature P95", c.HighP95, b.HighP95}, {"worst-region P95", c.LocalP95, b.LocalP95}} {
		if v.c > 1.05*v.b+floor {
			return false, "candidate worsens " + v.name
		}
	}
	// A structured candidate can add genuine geometric fidelity in its
	// verified local circular profile, even with comparable global errors.
	return true, "candidate preserves guarded geometry and measured whole-mesh error"
}

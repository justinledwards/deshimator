package solver

import (
	"math"
	"sort"
)

// FeatureRegion is a deterministic graph node with a stable ID. Feature
// regions preserve immutable shared boundaries; the generic region receives
// reclaimed spare budget.
type FeatureRegion struct {
	StableID             string  `json:"stableId"`
	Kind                 string  `json:"kind"`
	SourceFaces          int     `json:"sourceFaces"`
	MinimumUsefulFaces   int     `json:"minimumUsefulFaces"`
	AllocatedFaces       int     `json:"allocatedFaces"`
	TrueError            float64 `json:"trueError"`
	Tolerance            float64 `json:"tolerance"`
	ConstraintsSatisfied bool    `json:"constraintsSatisfied"`
	Fallback             bool    `json:"fallback,omitempty"`
	Notes                string  `json:"notes,omitempty"`
	Bounds               Box     `json:"bounds"`
}
type FeatureBoundary struct {
	StableID     string   `json:"stableId"`
	Kind         string   `json:"kind"`
	Vertices     int      `json:"vertices"`
	Locked       bool     `json:"locked"`
	Immutable    bool     `json:"immutable"`
	OwnerRegions []string `json:"ownerRegions"`
}
type AllocationOption struct {
	StableID       string
	Kind           string
	MinFaces       int
	TrueError      float64
	Tolerance      float64
	ConstraintOK   bool
	ExtraIncrement int
	ExtraTrueError float64
	Fallback       bool
	Notes          string
}
type AllocationChoice struct {
	StableID                 string  `json:"stableId"`
	Kind                     string  `json:"kind"`
	AllocatedFaces           int     `json:"allocatedFaces"`
	TrueError                float64 `json:"trueError"`
	MarginalTrueErrorPerFace float64 `json:"marginalTrueErrorPerFace"`
	Rank                     int     `json:"rank"`
	ConstraintsSatisfied     bool    `json:"constraintsSatisfied"`
	Note                     string  `json:"note,omitempty"`
}
type FeatureBudgetPlan struct {
	Target             int                `json:"target"`
	RequiredMinimum    int                `json:"requiredMinimum"`
	TotalAllocated     int                `json:"totalAllocated"`
	ReclaimedToGeneric int                `json:"reclaimedToGeneric"`
	Infeasible         bool               `json:"infeasible"`
	Shortfall          int                `json:"shortfall,omitempty"`
	Choices            []AllocationChoice `json:"choices"`
}
type LocalWitnessReport struct {
	StableID   string  `json:"stableId"`
	Box        Box     `json:"box"`
	ForwardN   int     `json:"forwardN"`
	ReverseN   int     `json:"reverseN"`
	ForwardP95 float64 `json:"forwardP95"`
	ForwardMax float64 `json:"forwardMax"`
	ReverseP95 float64 `json:"reverseP95"`
	ReverseMax float64 `json:"reverseMax"`
	Covered    bool    `json:"covered"`
}
type FeatureGraphReport struct {
	Regions      []FeatureRegion      `json:"regions"`
	Boundaries   []FeatureBoundary    `json:"boundaries"`
	Plan         FeatureBudgetPlan    `json:"plan"`
	LocalWitness []LocalWitnessReport `json:"localWitnesses,omitempty"`
	GenericInput int                  `json:"genericInputFaces"`
}

// EvaluateAdaptiveCurvatureDensity estimates the minimum triangle count
// needed to keep local sagitta within tolerance from area-weighted discrete
// curvature magnitude (an independent ACVD-style density estimate).
func EvaluateAdaptiveCurvatureDensity(mesh Mesh, tolerance float64) (int, float64) {
	nv := len(mesh.Position) / 3
	nf := len(mesh.Index) / 3
	if nf == 0 || tolerance <= 0 {
		return 0, 0
	}
	P := make([]Vec, nv)
	for i := range P {
		copy(P[i][:], mesh.Position[3*i:3*i+3])
	}
	F := make([][3]int, nf)
	N := make([]Vec, nf)
	A := make([]float64, nf)
	efaces := map[edgeKey][]int{}
	for i := range F {
		copy(F[i][:], mesh.Index[3*i:3*i+3])
		f := F[i]
		c := cross(sub(P[f[1]], P[f[0]]), sub(P[f[2]], P[f[0]]))
		A[i] = norm(c) / 2
		N[i] = unit(c)
		for j := 0; j < 3; j++ {
			k := edge(f[j], f[(j+1)%3])
			efaces[k] = append(efaces[k], i)
		}
	}
	kFace := make([]float64, nf)
	for _, list := range efaces {
		if len(list) != 2 {
			continue
		}
		a, b := list[0], list[1]
		cs := max(-1, min(1, dot(N[a], N[b])))
		ang := math.Acos(cs)
		la, lb := math.Sqrt(max(A[a], 1e-18)), math.Sqrt(max(A[b], 1e-18))
		kFace[a] = max(kFace[a], ang/la)
		kFace[b] = max(kFace[b], ang/lb)
	}
	count := 0.0
	energy := 0.0
	for i := range F {
		if A[i] <= 0 {
			continue
		}
		energy += A[i] * kFace[i]
		if kFace[i] > 0 {
			count += A[i] * kFace[i] / (4 * tolerance)
		}
	}
	est := int(math.Ceil(count))
	if est < 4 {
		est = 4
	}
	if est > nf {
		est = nf
	}
	return est, energy
}

// AllocateFeatureOptions ranks options by marginal reduction in true shape
// error per additional triangle (never by allowed chord error) and reclaims
// spare budget to unresolved/generic regions deterministically.
func AllocateFeatureOptions(opts []AllocationOption, target int) (choices []AllocationChoice, plan FeatureBudgetPlan) {
	plan.Target = target
	alloc := make(map[string]int, len(opts))
	errv := make(map[string]float64, len(opts))
	required := 0
	genericID := ""
	for _, o := range opts {
		alloc[o.StableID] = max(0, o.MinFaces)
		errv[o.StableID] = o.TrueError
		required += max(0, o.MinFaces)
		if o.Kind == "generic-qem" {
			genericID = o.StableID
		}
	}
	plan.RequiredMinimum = required
	remaining := target - required
	if remaining < 0 {
		plan.Infeasible = true
		plan.Shortfall = -remaining
		remaining = 0
	}
	type extra struct {
		id     string
		gain   float64
		inc    int
		newErr float64
	}
	var extras []extra
	for _, o := range opts {
		if o.ExtraIncrement > 0 && o.ExtraTrueError < o.TrueError {
			gain := (o.TrueError - o.ExtraTrueError) / float64(o.ExtraIncrement)
			extras = append(extras, extra{o.StableID, gain, o.ExtraIncrement, o.ExtraTrueError})
		}
	}
	sort.SliceStable(extras, func(i, j int) bool {
		if extras[i].gain != extras[j].gain {
			return extras[i].gain > extras[j].gain
		}
		return extras[i].id < extras[j].id
	})
	for _, e := range extras {
		if remaining >= e.inc {
			alloc[e.id] += e.inc
			errv[e.id] = e.newErr
			remaining -= e.inc
		}
	}
	if remaining > 0 && genericID != "" {
		alloc[genericID] += remaining
		plan.ReclaimedToGeneric += remaining
		remaining = 0
	}
	type rank struct {
		id    string
		value float64
	}
	ranks := make([]rank, 0, len(opts))
	rankVal := func(o AllocationOption) float64 {
		if alloc[o.StableID] <= 0 {
			return 0
		}
		if o.ExtraIncrement > 0 && o.ExtraTrueError < o.TrueError {
			return (o.TrueError - o.ExtraTrueError) / float64(o.ExtraIncrement)
		}
		if o.Kind == "generic-qem" || !o.ConstraintOK {
			return o.TrueError / float64(max(1, alloc[o.StableID]))
		}
		return 0
	}
	for _, o := range opts {
		ranks = append(ranks, rank{o.StableID, rankVal(o)})
	}
	sort.SliceStable(ranks, func(i, j int) bool {
		if ranks[i].value != ranks[j].value {
			return ranks[i].value > ranks[j].value
		}
		return ranks[i].id < ranks[j].id
	})
	rankIdx := map[string]int{}
	for i, r := range ranks {
		rankIdx[r.id] = i + 1
	}
	for _, o := range opts {
		note := o.Notes
		if alloc[o.StableID] > o.MinFaces {
			note = "reclaimed spare budget"
		}
		choices = append(choices, AllocationChoice{
			StableID: o.StableID, Kind: o.Kind, AllocatedFaces: alloc[o.StableID],
			TrueError: errv[o.StableID], MarginalTrueErrorPerFace: rankVal(o),
			Rank: rankIdx[o.StableID], ConstraintsSatisfied: o.ConstraintOK, Note: note,
		})
	}
	plan.TotalAllocated = 0
	for _, c := range choices {
		plan.TotalAllocated += c.AllocatedFaces
	}
	plan.Choices = choices
	return choices, plan
}

func circularFeatureBox(f CircularFillet, cf CoaxialFillet, kind string) Box {
	if kind == "cap" {
		r := f.RingRadius + math.Abs(f.FilletRadius)
		c := f.Center
		return Box{Vec{c[0] - r, c[1] - r, c[2] - r}, Vec{c[0] + r, c[1] + r, c[2] + r}}
	}
	r := math.Hypot(cf.ArcCenter[0]+cf.Radius, cf.ArcCenter[1]) + math.Abs(cf.Radius)
	c := cf.AxisOrigin
	return Box{Vec{c[0] - r, c[1] - r, c[2] - r}, Vec{c[0] + r, c[1] + r, c[2] + r}}
}

func buildFeatureGraph(base Mesh, planar *PlanarRegionStats, fillet *CircularFilletReport, target int, collapseError float64, genericTolerance float64) *FeatureGraphReport {
	fg := &FeatureGraphReport{}
	opts := []AllocationOption{}
	featureOutFaces := 0
	if planar != nil {
		for _, rec := range planar.Regions {
			fg.Regions = append(fg.Regions, FeatureRegion{
				StableID: rec.StableID, Kind: "planar-exact", SourceFaces: rec.SourceFaces,
				MinimumUsefulFaces: rec.OutputFaces, AllocatedFaces: rec.OutputFaces,
				TrueError: 0, Tolerance: 0, ConstraintsSatisfied: true, Bounds: rec.Bounds,
			})
			opts = append(opts, AllocationOption{StableID: rec.StableID, Kind: "planar-exact", MinFaces: rec.OutputFaces, TrueError: 0, Tolerance: 0, ConstraintOK: true})
			featureOutFaces += rec.OutputFaces
			fg.Boundaries = append(fg.Boundaries, FeatureBoundary{StableID: "boundary-" + rec.StableID, Kind: "planar-loop", Vertices: rec.BoundaryVertices, Locked: true, Immutable: true, OwnerRegions: []string{rec.StableID, "generic-qem"}})
		}
	}
	if fillet != nil && fillet.Structured != nil {
		for _, s := range fillet.Structured.Strips {
			if !s.Accepted {
				fg.Regions = append(fg.Regions, FeatureRegion{StableID: s.StableID, Kind: "circular-strip-" + s.Kind, Fallback: true, ConstraintsSatisfied: false, Notes: s.Reason})
				opts = append(opts, AllocationOption{StableID: s.StableID, Kind: "circular-strip-" + s.Kind, ConstraintOK: false, Fallback: true, Notes: s.Reason})
				continue
			}
			tol := s.ProfileTolerance
			var cbox Box
			if s.Kind == "cap" && s.Index < len(fillet.Rings) {
				cbox = circularFeatureBox(fillet.Rings[s.Index], CoaxialFillet{}, "cap")
			} else if s.Kind == "coaxial" && s.Index < len(fillet.Coaxial) {
				cbox = circularFeatureBox(CircularFillet{}, fillet.Coaxial[s.Index], "coaxial")
			}
			fg.Regions = append(fg.Regions, FeatureRegion{
				StableID: s.StableID, Kind: "circular-strip-" + s.Kind, SourceFaces: s.SourceFaces,
				MinimumUsefulFaces: s.OutputFaces, AllocatedFaces: s.OutputFaces,
				TrueError: s.ResidualP95, Tolerance: tol, ConstraintsSatisfied: s.Accepted,
				Notes: s.Kind, Bounds: cbox,
			})
			opts = append(opts, AllocationOption{StableID: s.StableID, Kind: "circular-strip-" + s.Kind, MinFaces: s.OutputFaces, TrueError: s.ResidualP95, Tolerance: tol, ConstraintOK: true})
			featureOutFaces += s.OutputFaces
			fg.Boundaries = append(fg.Boundaries,
				FeatureBoundary{StableID: "boundary-" + s.StableID + "-A", Kind: "circular-loop", Vertices: s.BoundaryA, Locked: true, Immutable: true, OwnerRegions: []string{s.StableID, "generic-qem"}},
				FeatureBoundary{StableID: "boundary-" + s.StableID + "-B", Kind: "circular-loop", Vertices: s.BoundaryB, Locked: true, Immutable: true, OwnerRegions: []string{s.StableID, "generic-qem"}})
		}
	}
	genericFaces := max(0, base.Triangles-featureOutFaces)
	fg.GenericInput = genericFaces
	tol := genericTolerance
	if tol <= 0 {
		tol = collapseError
	}
	if tol <= 0 {
		tol = .045
	}
	est, curvature := EvaluateAdaptiveCurvatureDensity(base, tol)
	if base.Triangles > 0 && genericFaces < base.Triangles {
		est = int(math.Round(float64(est) * float64(genericFaces) / float64(base.Triangles)))
	}
	if genericFaces > 0 {
		est = max(4, min(genericFaces, est))
	} else {
		est = 0
	}
	lo, hi := meshBounds(base)
	if genericFaces > 0 {
		gErr := tol
		if curvature <= 0 {
			gErr = 0
		}
		fg.Regions = append(fg.Regions, FeatureRegion{
			StableID: "generic-qem", Kind: "generic-qem", SourceFaces: genericFaces,
			MinimumUsefulFaces: est, AllocatedFaces: est, TrueError: gErr, Tolerance: tol,
			ConstraintsSatisfied: true, Bounds: Box{lo, hi},
		})
		opts = append(opts, AllocationOption{StableID: "generic-qem", Kind: "generic-qem", MinFaces: est, TrueError: gErr, Tolerance: tol, ConstraintOK: true, ExtraIncrement: max(1, est), ExtraTrueError: gErr * .5})
	}
	choices, plan := AllocateFeatureOptions(opts, target)
	fg.Plan = plan
	byID := map[string]AllocationChoice{}
	for _, c := range choices {
		byID[c.StableID] = c
	}
	for i := range fg.Regions {
		if c, ok := byID[fg.Regions[i].StableID]; ok {
			fg.Regions[i].AllocatedFaces = c.AllocatedFaces
			fg.Regions[i].TrueError = c.TrueError
			fg.Regions[i].ConstraintsSatisfied = c.ConstraintsSatisfied && !fg.Regions[i].Fallback
		}
	}
	return fg
}

func meshBounds(m Mesh) (Vec, Vec) {
	lo := Vec{math.Inf(1), math.Inf(1), math.Inf(1)}
	hi := Vec{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for i := 0; i+2 < len(m.Position); i += 3 {
		for k := 0; k < 3; k++ {
			lo[k] = min(lo[k], m.Position[i+k])
			hi[k] = max(hi[k], m.Position[i+k])
		}
	}
	return lo, hi
}

// LocalWitnessError measures independent bidirectional coverage within a
// bounded box, so a tiny local recess cannot be hidden by a global P95.
func LocalWitnessError(src Scan, out Mesh, box Box, n int) LocalWitnessReport {
	rep := LocalWitnessReport{Box: box}
	if n <= 0 {
		n = 1000
	}
	inside := func(t tri) bool {
		return overlap(t.box, box) && pointInBox(t.center, box)
	}
	var srcT, outT []tri
	for _, t := range triangleList(src.Position, src.Index) {
		if inside(t) {
			srcT = append(srcT, t)
		}
	}
	for _, t := range triangleList(out.Position, out.Index) {
		if inside(t) {
			outT = append(outT, t)
		}
	}
	rep.ForwardN, rep.ReverseN = len(srcT), len(outT)
	if len(srcT) == 0 || len(outT) == 0 {
		rep.Covered = false
		return rep
	}
	ot := makeTree(out.Position, out.Index)
	st := makeTree(src.Position, src.Index)
	fp := areaPoints(srcT, n, 331)
	fd := make([]float64, len(fp))
	for i, p := range fp {
		fd[i] = ot.distance(p.p)
	}
	rp := areaPoints(outT, n, 557)
	rd := make([]float64, len(rp))
	for i, p := range rp {
		rd[i] = st.distance(p.p)
	}
	fs, rs := stats(fd), stats(rd)
	rep.ForwardP95, rep.ForwardMax = fs.P95, fs.Max
	rep.ReverseP95, rep.ReverseMax = rs.P95, rs.Max
	rep.Covered = fs.N > 0 && rs.N > 0
	return rep
}
func pointInBox(p Vec, b Box) bool {
	for k := 0; k < 3; k++ {
		if p[k] < b.Lo[k] || p[k] > b.Hi[k] {
			return false
		}
	}
	return true
}

func finalizeFeatureGraph(fg *FeatureGraphReport, src Scan, out Mesh, globalP95, highP95 float64, target int, geometryPassed bool) {
	featureAlloc := 0
	for _, r := range fg.Regions {
		if r.Kind != "generic-qem" {
			featureAlloc += r.AllocatedFaces
		}
	}
	genericAlloc := max(0, out.Triangles-featureAlloc)
	for i := range fg.Regions {
		r := &fg.Regions[i]
		if r.Kind == "generic-qem" {
			r.AllocatedFaces = genericAlloc
			r.TrueError = max(globalP95, highP95)
			r.ConstraintsSatisfied = geometryPassed && out.Triangles <= target
		} else if r.Kind != "planar-exact" && r.ConstraintsSatisfied {
			r.ConstraintsSatisfied = geometryPassed
		}
	}
	for i := range fg.Plan.Choices {
		c := &fg.Plan.Choices[i]
		if c.Kind == "generic-qem" {
			c.AllocatedFaces = genericAlloc
			c.TrueError = max(globalP95, highP95)
			c.ConstraintsSatisfied = geometryPassed && out.Triangles <= target
		} else if c.Kind != "planar-exact" {
			c.ConstraintsSatisfied = geometryPassed && c.ConstraintsSatisfied
		}
	}
	fg.Plan.TotalAllocated = out.Triangles
	fg.Plan.Infeasible = fg.Plan.Infeasible || out.Triangles > target
	if out.Triangles > target {
		fg.Plan.Shortfall = out.Triangles - target
	}
	for _, r := range fg.Regions {
		if r.Kind == "generic-qem" {
			continue
		}
		b := r.Bounds
		if math.IsInf(b.Lo[0], 1) || math.IsInf(b.Lo[0], -1) || b.Hi[0] < b.Lo[0] {
			continue
		}
		w := LocalWitnessError(src, out, b, 800)
		w.StableID = r.StableID
		fg.LocalWitness = append(fg.LocalWitness, w)
	}
}

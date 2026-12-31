package solver

import (
	"archive/zip"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"sort"
	"time"
)

// LODOptions makes triangle budgets hard limits, not geometric-error limits.
// The original-coordinate geometry remains the measurement reference.
type LODOptions struct {
	Targets       []int
	DetailSamples int
	Strategy      string
	OnLevel       func(LODLevel) `json:"-"`
}
type LODLevel struct {
	Target                                                                                                int      `json:"target"`
	Triangles                                                                                             int      `json:"triangles"`
	Status                                                                                                string   `json:"status"`
	Method                                                                                                string   `json:"method,omitempty"`
	File                                                                                                  string   `json:"file,omitempty"`
	Topology                                                                                              Topology `json:"topology"`
	P95, ReverseP95, HighCurvatureP95, MaxDistance, ExtentPercent, DimensionMaxError, VolumeChangePercent float64
	Stations                                                                                              int     `json:"stations,omitempty"`
	ProfilePoints                                                                                         int     `json:"profilePoints,omitempty"`
	SelectionScore                                                                                        float64 `json:"selectionScore"`
	Candidates                                                                                            int     `json:"candidates"`
	ElapsedMS                                                                                             float64 `json:"elapsedMs"`
	Mesh                                                                                                  Mesh    `json:"-"`
}
type LODSet struct {
	Input             Topology   `json:"input"`
	Reference         Topology   `json:"reference"`
	Repaired          bool       `json:"repaired"`
	Extent            float64    `json:"extent"`
	AccuracyGate      bool       `json:"accuracyGate"`
	Strategy          string     `json:"strategy"`
	ProfileDetected   bool       `json:"profileDetected"`
	PrimitiveDetected string     `json:"primitiveDetected,omitempty"`
	Levels            []LODLevel `json:"levels"`
	Complete          bool       `json:"complete"`
	ElapsedMS         float64    `json:"elapsedMs"`
}

func lodTopology(norm, physical Mesh, ref Topology) (Topology, bool) {
	t := TopologyOf(norm.Position, norm.Index)
	fans, winding := ManifoldFans(norm.Index, len(norm.Position)/3)
	v, _ := signedVolumeArea(norm.Position, norm.Index)
	return t, closedForVolume(t) && t.Components == ref.Components && t.Euler == ref.Euler && fans == 0 && winding == 0 && finite(v) && v > 0 && len(seamPairs(makeTree(physical.Position, physical.Index), 1, 0)) == 0 && makeTree(norm.Position, norm.Index).crossings() == 0
}
func lodMesh(s Scan) Mesh {
	return Mesh{Position: s.Position, Index: s.Index, Triangles: len(s.Index) / 3, Vertices: len(s.Position) / 3}
}
func lodNormalizeTo(s Scan, tr CoordinateTransform) Mesh {
	m := lodMesh(s)
	m.Position = append([]float64(nil), s.Position...)
	for i, x := range m.Position {
		m.Position[i] = (x - tr.Center[i%3]) / tr.Scale
	}
	return m
}

// BuildLODSet produces descending, independently validated closed solids.
// No level with a failed topology or budget gate is exported. Geometry errors
// are reported, never used as pass/fail thresholds. All coordinates remain in
// the source frame. Repair is bounded and only a verified result can enter LOD.
func BuildLODSet(input Scan, o LODOptions) (LODSet, error) {
	start := time.Now()
	var out LODSet
	if err := sourceValidateScan(input); err != nil {
		return out, err
	}
	if len(input.Index)/3 > 2000000 {
		return out, fmt.Errorf("LOD input exceeds 2 million triangles")
	}
	if o.Strategy == "" {
		o.Strategy = "auto"
	}
	if o.Strategy != "auto" && o.Strategy != "qem" && o.Strategy != "revolve" {
		return out, fmt.Errorf("strategy must be auto, qem, or revolve")
	}
	if o.DetailSamples == 0 {
		o.DetailSamples = 12000
	}
	if o.DetailSamples < 1000 || o.DetailSamples > 100000 {
		return out, fmt.Errorf("detail samples must be 1000..100000")
	}
	if len(o.Targets) == 0 {
		n := len(input.Index) / 3
		for n > 300 && len(o.Targets) < 12 {
			n = max(300, n/2)
			o.Targets = append(o.Targets, n)
		}
		if len(o.Targets) == 0 {
			o.Targets = []int{n}
		}
	}
	if len(o.Targets) > 16 {
		return out, fmt.Errorf("at most 16 LOD targets")
	}
	for i, t := range o.Targets {
		if t < 4 || t > 2000000 || (i > 0 && t >= o.Targets[i-1]) {
			return out, fmt.Errorf("targets must be strictly descending integers in 4..2000000")
		}
	}
	reference, tr, e := Normalize(input)
	if e != nil {
		return out, e
	}
	out.Input = TopologyOf(reference.Position, reference.Index)
	out.Extent = tr.Scale * 100
	out.Strategy = o.Strategy
	base := lodMesh(reference)
	bn, bp := roundTripSourceMesh(base, tr)
	rt, ok := lodTopology(bn, bp, out.Input)
	if !ok {
		fixed, e := RepairSourceFolds(input, min(o.DetailSamples, 20000))
		if e != nil {
			return out, e
		}
		if fixed.Report.Folds == nil || !fixed.Report.Folds.Verified {
			return out, fmt.Errorf("input has unresolved mesh defects; verified repair required before LOD")
		}
		base = lodNormalizeTo(Scan{Position: fixed.Mesh.Position, Index: fixed.Mesh.Index}, tr)
		bn, bp = roundTripSourceMesh(base, tr)
		rt = TopologyOf(bn.Position, bn.Index)
		_, ok = lodTopology(bn, bp, rt)
		if !ok {
			return out, fmt.Errorf("repaired mesh did not pass closed-solid checks")
		}
		out.Repaired = true
	}
	out.Reference = rt
	base = bn
	prev := base
	v0, _ := signedVolumeArea(base.Position, base.Index)
	var profile *lodRevolveProfile
	if o.Strategy != "qem" && rt.Components == 1 && rt.Euler == 0 {
		profile = lodFindRevolve(Scan{Position: base.Position, Index: base.Index})
		out.ProfileDetected = profile != nil
	}
	var capped *lodCappedPrimitive
	if o.Strategy != "qem" && rt.Components == 1 && rt.Euler == 2 {
		capped = lodFindCappedPrimitive(base)
		if capped != nil {
			out.PrimitiveDetected = capped.side.Kind
		}
	}
	if o.Strategy == "revolve" && profile == nil && capped == nil {
		return out, fmt.Errorf("no supported complete rotational profile detected")
	}
	cache := &treeCache{}
	out.Complete = true
	for level, target := range o.Targets {
		tick := time.Now()
		best := LODLevel{Target: target, Status: "no valid candidate within budget"}
		score := math.Inf(1)
		var bestNorm Mesh
		attempts := 0
		evaluate := func(m Mesh, method string, stations, points int) bool {
			attempts++
			if m.Triangles == 0 || m.Triangles > target || m.Triangles > prev.Triangles {
				return false
			}
			n, p := roundTripSourceMesh(m, tr)
			t, valid := lodTopology(n, p, rt)
			if !valid {
				return false
			}
			d := validateDetailWithCache(reference, n, o.DetailSamples, cache)
			// Keep only the original BVH between candidates.
			cache.entries = cache.entries[:1]
			dim := CompareDimensions(reference, n, tr, 100)
			vv, _ := signedVolumeArea(n.Position, n.Index)
			volumeChange := 100 * (vv - v0) / v0
			// Bidirectional surface error and silhouette both matter. A small
			// budget-utilization term prefers a stronger fit over unused triangles.
			s := d.Area.P95 + d.ReverseArea.P95 + .25*d.HighCurvature.P95 + .5*dim.MaxError/tr.Scale + .02*math.Abs(volumeChange) + .1*(1-float64(t.Triangles)/float64(target))
			// At distant LODs an evenly sampled silhouette is valuable even when
			// it gives up some tread or other small surface detail. An explicit
			// 15% preference cannot turn an arbitrarily inaccurate fit into a winner.
			if stations > 0 && (target <= 600 || target*100 <= rt.Triangles) {
				s *= .85
			}
			if s < score {
				score = s
				bestNorm = n
				best = LODLevel{Target: target, Triangles: t.Triangles, Status: "topology passed", Method: method, File: fmt.Sprintf("lod-%02d-%d.stl", level, t.Triangles), Topology: t, P95: d.Area.P95 * tr.Scale, ReverseP95: d.ReverseArea.P95 * tr.Scale, HighCurvatureP95: d.HighCurvature.P95 * tr.Scale, MaxDistance: d.Area.Max * tr.Scale, ExtentPercent: d.Area.P95, DimensionMaxError: dim.MaxError, VolumeChangePercent: volumeChange, Stations: stations, ProfilePoints: points, SelectionScore: s, Mesh: p}
			}
			return true
		}
		if prev.Triangles <= target {
			evaluate(prev, "unchanged previous/source", 0, 0)
		} else {
			if o.Strategy != "revolve" { // Try several normal constraints; keep valid candidates, never disable topology.
				configs := []float64{.55, .35, .65, .15, .85, .92, .05}
				valid := 0
				for _, source := range []Mesh{prev, base} {
					if source.Triangles <= target {
						if source.Triangles == target && evaluate(source, "previous", 0, 0) {
							valid++
						}
						break
					}
					for _, dot := range configs {
						m := SimplifyHeap(source, SimplifyConfig{Rounds: 180, MaxTriangles: target, MaxError: math.Inf(1), MaxEdge: 200, MinDot: dot, Optimal: true})
						if evaluate(m, fmt.Sprintf("optimal-qem (normal %.2f)", dot), 0, 0) {
							valid++
							if valid >= 2 || source.Triangles > 20000 {
								break
							}
						}
					}
					if valid == 0 && source.Triangles < base.Triangles {
						for _, dot := range []float64{.65, .35, .15} {
							if evaluate(SimplifyHeap(source, SimplifyConfig{Rounds: 180, MaxTriangles: target, MaxError: math.Inf(1), MaxEdge: 200, MinDot: dot}), fmt.Sprintf("endpoint-qem (normal %.2f)", dot), 0, 0) {
								valid++
								break
							}
						}
					}
					if valid > 0 || source.Triangles == base.Triangles {
						break
					}
				}
				if valid == 0 {
					for _, dot := range []float64{.65, .35, .15} {
						if evaluate(SimplifyHeap(prev, SimplifyConfig{Rounds: 180, MaxTriangles: target, MaxError: math.Inf(1), MaxEdge: 200, MinDot: dot}), fmt.Sprintf("endpoint-qem (normal %.2f)", dot), 0, 0) {
							break
						}
					}
				}
			}
			if capped != nil && target >= 12 {
				stations := min(min(target, prev.Triangles)/4, 512)
				for _, balanced := range []bool{false, true} {
					if stations < 3 {
						continue
					}
					label := "even-capped-" + capped.side.Kind
					if balanced {
						label += " (balanced chord)"
					}
					evaluate(capped.mesh(stations, balanced), label, stations, 2)
				}
			}
			if profile != nil && target >= 64 { // Equal angular lattice on every ring; search budget split.
				choices := []int{4, 5, 6, 8, 10, 12, 16, 20, 24, 32, 48, 64}
				preferred := int(math.Sqrt(float64(target) / 5))
				sort.SliceStable(choices, func(i, j int) bool { return absInt(choices[i]-preferred) < absInt(choices[j]-preferred) })
				for _, points := range choices {
					stations := min(target, prev.Triangles) / (2 * points)
					if stations < 8 || stations > 256 {
						continue
					}
					evaluate(profile.mesh(stations, points, false), "even-coaxial-profile", stations, points)
					if stations < 48 {
						evaluate(profile.mesh(stations, points, true), "even-coaxial-profile (balanced chord)", stations, points)
					}
				}
			}
		}
		best.Candidates = attempts
		best.ElapsedMS = float64(time.Since(tick)) / 1e6
		if best.Triangles == 0 {
			out.Complete = false
		} else {
			prev = bestNorm
		}
		out.Levels = append(out.Levels, best)
		if o.OnLevel != nil {
			o.OnLevel(best)
		}
		sourceWorkingSetBoundary()
	}
	out.ElapsedMS = float64(time.Since(start)) / 1e6
	return out, nil
}

// WriteLODZip writes only validated meshes plus a JSON manifest. It does not
// mark anything printing-accurate or include the original private source.
func WriteLODZip(w io.Writer, set LODSet) error {
	z := zip.NewWriter(w)
	for _, l := range set.Levels {
		if l.File == "" {
			continue
		}
		f, e := z.Create(l.File)
		if e != nil {
			return e
		}
		if e = WriteSTL(f, l.Mesh); e != nil {
			return e
		}
	}
	f, e := z.Create("manifest.json")
	if e != nil {
		return e
	}
	enc := json.NewEncoder(f)
	enc.SetIndent("", "  ")
	if e = enc.Encode(set); e != nil {
		return e
	}
	return z.Close()
}

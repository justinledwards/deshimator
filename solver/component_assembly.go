package solver

import (
	"bytes"
	"fmt"
	"math"
)

// ComponentAssemblyOptions configures a topology-first, source-derived
// experiment. A budget miss does not invalidate geometrically verified parts.
type ComponentAssemblyOptions struct {
	Target, DetailSamples                int
	RelativeTolerance, AbsoluteTolerance float64
}

type ComponentAttempt struct {
	Route                        string
	RequestedTriangles           int
	OutputTriangles              int
	GeometryPassed               bool
	ClosedSTLVerified            bool
	CorrespondenceRepairVerified bool
	RepairSurfaceBound           float64
	Reason                       string `json:",omitempty"`
}

type ComponentAssemblyPartReport struct {
	Index, InputTriangles, OutputTriangles, RequestedTriangles, SourceCrossings                                int
	Valid, Reduced, TargetMet, ReferenceDefective, CorrespondenceRepairVerified, SourceExactConflict           bool
	RawDefectiveFallbackVerified                                                                               bool
	SelectedRoute, Reason                                                                                      string
	SourceGoal, ForwardP95, ReverseP95, HighCurvatureP95, WorstLocalP95, DimensionMaxError, RepairSurfaceBound float64
	VolumeApplicable, VolumePassed                                                                             bool
	VolumeEquivalentDisplacement                                                                               float64
	VolumeReference                                                                                            string
	Attempts                                                                                                   []ComponentAttempt
}

type ComponentAssemblyReport struct {
	Mode                                                                          string
	SourceFree, RecipeEmitted                                                     bool
	InputTriangles, OutputTriangles, TriangleGoal                                 int
	ComponentCount, VertexConnectedComponents, ValidComponents, ReducedComponents int
	AllPartsValid, TargetMet, Reduced, JointAssemblyValid, JointClearancePassed   bool
	SourceGoal                                                                    float64
	SourcePairs, OutputPairs                                                      []SourceShellPair
	ClearanceWitnesses                                                            []ComponentClearanceWitness
	Parts                                                                         []ComponentAssemblyPartReport
	Warnings                                                                      []string
}

type ComponentAssemblyPart struct {
	Index int
	Mesh  Mesh
	STL   []byte
}

type ComponentAssemblyResult struct {
	Report   ComponentAssemblyReport
	Parts    []ComponentAssemblyPart
	JointSTL []byte
}

// closedComponentSTL verifies the geometry after the exact float32 weld
// performed by STL export. Contacts and overlaps, not just proper crossings,
// are forbidden, and a standalone component must enclose positive volume.
func closedComponentSTL(m Mesh, components int) bool {
	scaled, ok := assemblyScaledScan(Scan{Position: m.Position, Index: m.Index})
	if !ok {
		return false
	}
	t := TopologyOf(scaled.Position, scaled.Index)
	if !closedForVolume(t) || t.Components != components {
		return false
	}
	fans, winding := ManifoldFans(scaled.Index, len(scaled.Position)/3)
	if fans != 0 || winding != 0 {
		return false
	}
	v, _ := signedVolumeArea(scaled.Position, scaled.Index)
	return finite(v) && v > 0 && len(seamPairs(makeTree(m.Position, m.Index), 1, 0)) == 0
}

// BuildComponentAssembly never silently unions intersecting shells, prints a
// nested cavity as a separate solid, or calls an overlapping assembly valid.
// It reports independently usable parts even when the assembly as a whole is
// not a valid single STL. Everything stays in the original coordinate frame.
func BuildComponentAssembly(input Scan, opts ComponentAssemblyOptions) (ComponentAssemblyResult, error) {
	var result ComponentAssemblyResult
	if err := sourceValidateScan(input); err != nil {
		return result, err
	}
	if len(input.Index)/3 > 1_000_000 {
		return result, fmt.Errorf("component assembly research limit is one million input facets")
	}
	if opts.Target < 0 || opts.Target > 2_000_000 || !finite(opts.RelativeTolerance) || opts.RelativeTolerance < 0 || !finite(opts.AbsoluteTolerance) || opts.AbsoluteTolerance < 0 {
		return result, fmt.Errorf("invalid component assembly settings")
	}
	if opts.DetailSamples == 0 {
		opts.DetailSamples = 10000
	}
	if opts.DetailSamples < 1000 || opts.DetailSamples > 100000 {
		return result, fmt.Errorf("component detail samples must be in [1000, 100000]")
	}
	parts, vertexCount := splitAssemblyScans(input)
	if len(parts) == 0 || len(parts) > 256 {
		return result, fmt.Errorf("component assembly requires 1–256 connected parts")
	}
	sourcePairs, err := assemblyPairRelations(parts)
	if err != nil {
		return result, err
	}
	// Nested shells can represent material/cavity parity. The independent
	// printing route is not authorized to reinterpret them as separate solids.
	for _, p := range sourcePairs {
		if p.Relation == "nested_cavity" {
			return result, fmt.Errorf("nested shells may encode a cavity; component export refuses to separate them")
		}
	}
	total := len(input.Index) / 3
	if opts.Target == 0 {
		opts.Target = min(100000, max(4, int(.3*float64(total))))
	}
	opts.Target = min(opts.Target, total)
	if opts.RelativeTolerance == 0 && opts.AbsoluteTolerance == 0 {
		opts.RelativeTolerance = .00277
	}
	goal := opts.AbsoluteTolerance
	if goal == 0 {
		goal = opts.RelativeTolerance * IntrinsicExtent(input)
	}
	if !finite(goal) || goal <= 0 {
		return result, fmt.Errorf("cannot determine component assembly tolerance")
	}
	r := &result.Report
	r.Mode = "component-assembly"
	r.InputTriangles, r.TriangleGoal = total, opts.Target
	r.ComponentCount, r.SourceGoal = len(parts), goal
	r.VertexConnectedComponents = vertexCount
	r.SourcePairs = sourcePairs
	r.Warnings = []string{
		"Source-derived independent component experiment; no DSH recipe, union, cavity conversion, or dropped component.",
		"Component validity is not assembly validity; original overlapping or touching components remain separate files.",
		"Joint export requires clear topology and measured near-component separation. This is not a printer-specific clearance guarantee.",
	}
	for i, part := range parts {
		n := len(part.Index) / 3
		pr := ComponentAssemblyPartReport{Index: i, InputTriangles: n}
		// Proportional budget, with a floor for a closed tetrahedron. Floors
		// and conservative fallback can exceed the whole-model target.
		pr.RequestedTriangles = min(n, max(4, int(math.Floor(float64(opts.Target)*float64(n)/float64(total)))))
		localGoal := goal
		// Do not use a large assembly extent to erase a small component.
		if opts.RelativeTolerance > 0 && opts.AbsoluteTolerance == 0 {
			localGoal = min(localGoal, opts.RelativeTolerance*IntrinsicExtent(part))
		}
		pr.SourceGoal = localGoal
		scaled, scaleOK := assemblyScaledScan(part)
		if !scaleOK {
			pr.Reason = "unable to classify degenerate component extent"
			r.Parts = append(r.Parts, pr)
			continue
		}
		sourceTopo := TopologyOf(scaled.Position, scaled.Index)
		fans, winding := ManifoldFans(scaled.Index, len(scaled.Position)/3)
		sourceVolume, _ := signedVolumeArea(scaled.Position, scaled.Index)
		sourceCrossings := makeTree(scaled.Position, scaled.Index).crossings()
		pr.SourceCrossings = sourceCrossings
		if closedForVolume(sourceTopo) && fans == 0 && winding == 0 {
			pr.SourceExactConflict = len(seamPairs(makeTree(part.Position, part.Index), 1, 0)) > 0
		}
		pr.ReferenceDefective = !closedForVolume(sourceTopo) || fans != 0 || winding != 0 || sourceVolume <= 0 || sourceCrossings > 0 || pr.SourceExactConflict
		if sourceTopo.Boundary > 0 {
			pr.Reason = "open component: no closed printable solid is certified; original input remains untouched; no output file emitted"
			r.Parts = append(r.Parts, pr)
			continue
		}
		type trial struct {
			route  string
			target int
			mixed  bool
		}
		trials := []trial{{"guarded", pr.RequestedTriangles, false}, {"mixed", pr.RequestedTriangles, true}}
		relaxed := max(pr.RequestedTriangles, (pr.RequestedTriangles+n)/2)
		if relaxed > pr.RequestedTriangles && relaxed < n {
			trials = append(trials, trial{"relaxed-guarded", relaxed, false})
		}
		if n > relaxed {
			trials = append(trials, trial{"source-budget", n, false})
		}
		var best *BuildResult
		var boundedRepair *BuildResult
		repairBound := 0.
		// Start bounded repair on a closed source with a small crossing count
		// before repeatedly invoking the stricter unfolding prepass. Skipping
		// that prepass is allowed ONLY when an independent correspondence
		// proof verifies the entire unchanged-combinatorics repair.
		// A circular station-order inversion is a geometry-specific repair
		// proposal. It must pass the same correspondence and exact STL gates
		// as every other bounded repair before it can replace a failed source.
		if pr.SourceExactConflict && closedForVolume(sourceTopo) && fans == 0 && winding == 0 && sourceVolume > 0 {
			if m, bound, ok := repairCrossedCircularProfile(part, localGoal, opts.DetailSamples); ok {
				var stl bytes.Buffer
				if err := WriteSTL(&stl, m); err != nil {
					return result, err
				}
				boundedRepair = &BuildResult{Mesh: m, STL: stl.Bytes(), Report: BuildReport{ReferenceDefective: true}}
				repairBound = bound
				pr.Attempts = append(pr.Attempts, ComponentAttempt{Route: "crossed-circular-profile", RequestedTriangles: n, OutputTriangles: n, GeometryPassed: true, ClosedSTLVerified: true, CorrespondenceRepairVerified: true, RepairSurfaceBound: bound, Reason: "verified four-ring axial inversion correction"})
			}
		}
		if boundedRepair == nil && sourceCrossings > 0 && sourceCrossings <= 128 && closedForVolume(sourceTopo) && fans == 0 && winding == 0 && sourceVolume > 0 {
			for _, limit := range []float64{.05, .25} {
				a := ComponentAttempt{Route: fmt.Sprintf("bounded-source-budget-%.2f", limit), RequestedTriangles: n}
				b, e := Build(part, BuildOptions{SourceDetail: true, SourceHeapSimplify: true, SourceOptimalQEM: true,
					SkipSourceUnfold: true, Target: n, DetailSamples: opts.DetailSamples, AbsoluteTolerance: localGoal, SourceRepairLimit: limit})
				if e != nil {
					a.Reason = e.Error()
				} else {
					a.OutputTriangles = b.Mesh.Triangles
					a.GeometryPassed = b.Report.GeometryPassed
					a.ClosedSTLVerified = closedComponentSTL(b.Mesh, 1)
					a.Reason = "bounded source-budget candidate failed correspondence or contact gates"
					if a.ClosedSTLVerified && b.Report.Output.Euler == sourceTopo.Euler {
						if bound, ok := verifiedComponentRepair(part, b.Mesh, localGoal, opts.DetailSamples); ok {
							boundedRepair = &b
							repairBound = bound
							a.CorrespondenceRepairVerified = true
							a.RepairSurfaceBound = bound
							a.Reason = "whole-surface correspondence and actual closed-STL proof passed"

						}
					}
				}
				pr.Attempts = append(pr.Attempts, a)
				if boundedRepair != nil {
					break
				}
			}
		}
		// The proper-crossing counter can miss an illegal exact contact,
		// notably a sliver crossing an incident roof facet. Reuse the
		// strict seam repair when actual contact evidence warrants it.
		if boundedRepair == nil && pr.SourceExactConflict && sourceCrossings == 0 && closedForVolume(sourceTopo) && fans == 0 && winding == 0 && sourceVolume > 0 {
			a := ComponentAttempt{Route: "exact-contact-seam-repair", RequestedTriangles: n}
			fixed, e := RepairSourceFolds(part, opts.DetailSamples)
			if e != nil {
				a.Reason = e.Error()
			} else {
				a.OutputTriangles = fixed.Mesh.Triangles
				a.ClosedSTLVerified = closedComponentSTL(fixed.Mesh, 1)
				a.Reason = "strict seam repair or whole-surface correspondence gate failed"
				if fixed.Report.Folds != nil && fixed.Report.Folds.Verified && a.ClosedSTLVerified {
					if bound, ok := verifiedComponentRepair(part, fixed.Mesh, localGoal, opts.DetailSamples); ok {
						var stl bytes.Buffer
						if err := WriteSTL(&stl, fixed.Mesh); err != nil {
							return result, err
						}
						boundedRepair = &BuildResult{Mesh: fixed.Mesh, STL: stl.Bytes(), Report: BuildReport{ReferenceDefective: true}}
						repairBound = bound
						a.CorrespondenceRepairVerified = true
						a.RepairSurfaceBound = bound
						a.Reason = "strict seam repair and raw correspondence proof passed"

					}
				}
			}
			pr.Attempts = append(pr.Attempts, a)
		}
		for _, t := range trials {
			if boundedRepair != nil {
				break
			}
			a := ComponentAttempt{Route: t.route, RequestedTriangles: t.target}
			b, buildErr := Build(part, BuildOptions{
				SourceDetail: true, SourceHeapSimplify: true, SourceOptimalQEM: true,
				SourceMixedTrim: t.mixed, Target: t.target, DetailSamples: opts.DetailSamples,
				AbsoluteTolerance: localGoal, SourceRepairLimit: .05,
			})
			if buildErr != nil {
				a.Reason = buildErr.Error()
			} else {
				a.OutputTriangles = b.Report.Output.Triangles
				a.GeometryPassed = b.Report.GeometryPassed
				// The actual build result is already at STL float32 precision.
				a.ClosedSTLVerified = closedComponentSTL(b.Mesh, 1)
				// The generic build deliberately withholds strict acceptance
				// when source unfolding refuses. A geometrically defective
				// but combinatorially closed positive source may still have
				// a separately verifiable output. Never call this a strict
				// reproduction or use its undefined raw solid volume.
				rawFallback := false
				if !a.GeometryPassed && a.ClosedSTLVerified && pr.SourceExactConflict &&
					closedForVolume(sourceTopo) && fans == 0 && winding == 0 && sourceVolume > 0 &&
					b.Report.Output.Euler == sourceTopo.Euler {
					_, _, _, rawFallback = componentRawMetrics(part, b.Mesh, localGoal, opts.DetailSamples)
					if rawFallback {
						a.Reason = "exact closed STL and independently remeasured raw fit; defective reference, strict reproduction withheld"
					}
				}
				if (a.GeometryPassed || rawFallback) && a.ClosedSTLVerified {
					if best == nil || b.Mesh.Triangles < best.Mesh.Triangles {
						best = &b
						pr.SelectedRoute = t.route
						pr.RawDefectiveFallbackVerified = rawFallback
						if rawFallback {
							pr.SelectedRoute += "-raw-defect-verified"
						}
					}
				} else {
					a.Reason = "component geometry or closed-STL contact gate failed"
					// A source-budget candidate can sometimes remove genuine
					// self-intersections even if the strict prepass refused.
					// Require a whole-surface correspondence proof, not just
					// a favorable sampled distance or an output that looks valid.
					if best == nil && t.target == n && a.ClosedSTLVerified && sourceCrossings > 0 &&
						closedForVolume(sourceTopo) && fans == 0 && winding == 0 &&
						sourceVolume > 0 && b.Report.Output.Euler == sourceTopo.Euler {
						if bound, ok := verifiedComponentRepair(part, b.Mesh, localGoal, opts.DetailSamples); ok {
							boundedRepair = &b
							repairBound = bound
							a.CorrespondenceRepairVerified = true
							a.RepairSurfaceBound = bound
							a.Reason = "original crossings removed with bijective face correspondence and bounded displacement"

						}
					}
				}
			}
			pr.Attempts = append(pr.Attempts, a)
			// Prioritize reliable reduction rather than always paying to search
			// further. A verified budget overshoot remains explicitly reported.
			if best != nil && (best.Mesh.Triangles < n || pr.RequestedTriangles == n) {
				break
			}
		}
		if best == nil && boundedRepair != nil {
			best = boundedRepair
			pr.SelectedRoute = "verified-correspondence-repair"
			pr.CorrespondenceRepairVerified = true
			pr.RepairSurfaceBound = repairBound
			// A repaired solid is now a legitimate reduction reference.
			// Reserve the proven original-to-repair displacement first,
			// then re-measure the actual emitted mesh against the raw input.
			remaining := localGoal - repairBound
			if remaining > 0 && pr.RequestedTriangles < n {
				repairTrials := []struct {
					route    string
					target   int
					collapse float64
				}{
					{"verified-repair+guarded", pr.RequestedTriangles, .045},
					{"verified-repair+gentle", max(pr.RequestedTriangles, int(.9*float64(n))), .012},
				}
				for _, rt := range repairTrials {
					if rt.target >= n {
						continue
					}
					trial := ComponentAttempt{Route: rt.route, RequestedTriangles: rt.target}
					reduced, e := Build(Scan{Position: boundedRepair.Mesh.Position, Index: boundedRepair.Mesh.Index}, BuildOptions{
						SourceDetail: true, SourceHeapSimplify: true, SourceOptimalQEM: true,
						Target: rt.target, DetailSamples: opts.DetailSamples,
						AbsoluteTolerance: remaining, SourceRepairLimit: .05, SourceCollapseError: rt.collapse,
					})
					if e != nil {
						trial.Reason = e.Error()
					} else {
						trial.OutputTriangles = reduced.Mesh.Triangles
						trial.GeometryPassed = reduced.Report.GeometryPassed
						trial.ClosedSTLVerified = closedComponentSTL(reduced.Mesh, 1)
						_, _, _, rawFit := componentRawMetrics(part, reduced.Mesh, localGoal, opts.DetailSamples)
						if trial.GeometryPassed && trial.ClosedSTLVerified && rawFit && reduced.Mesh.Triangles < n && reduced.Report.Output.Euler == sourceTopo.Euler {
							best = &reduced
							pr.SelectedRoute = trial.Route
						} else {
							trial.Reason = "repaired-reference or original-reference gate missed; retaining bounded repair"
						}
					}
					pr.Attempts = append(pr.Attempts, trial)
					if best.Mesh.Triangles < n {
						break
					}
				}
			}
		}
		if best == nil {
			pr.Reason = "no verified closed component candidate; no STL emitted for this component"
			r.Parts = append(r.Parts, pr)
			continue
		}
		pr.Valid = true
		pr.ReferenceDefective = pr.ReferenceDefective || best.Report.ReferenceDefective
		pr.OutputTriangles = best.Mesh.Triangles
		pr.VolumeApplicable, pr.VolumePassed = best.Report.Volume.Applicable, best.Report.Volume.Passed
		pr.VolumeEquivalentDisplacement = best.Report.Volume.EquivalentDisplacement
		pr.VolumeReference = "original or verified repaired source"
		if pr.RawDefectiveFallbackVerified {
			pr.VolumeApplicable = false
			pr.VolumePassed = false
			pr.VolumeReference = "not applicable: raw intersecting reference"
			pr.ReferenceDefective = true
		}
		if pr.CorrespondenceRepairVerified {
			if pr.SelectedRoute != "verified-correspondence-repair" {
				pr.VolumeReference = "bounded repaired source (raw intersecting volume has no material meaning)"
			} else {
				pr.VolumeReference = "not applicable: raw intersecting source"
			}
		}
		// All distances use source units. For a repaired source, the report
		// includes separately measured original-reference error.
		detail := best.Report.Detail
		if best.Report.OriginalDetail != nil {
			detail = *best.Report.OriginalDetail
		}
		scale := best.Report.Transform.Scale
		if best.Report.OriginalDetail != nil {
			_, originalTransform, normalizeErr := Normalize(part)
			if normalizeErr != nil {
				return result, normalizeErr
			}
			scale = originalTransform.Scale
		}
		pr.ForwardP95 = best.Report.SourceUnitsP95
		pr.ReverseP95 = detail.ReverseArea.P95 * scale
		pr.HighCurvatureP95 = detail.HighCurvature.P95 * scale
		if len(detail.WorstBins) > 0 {
			pr.WorstLocalP95 = detail.WorstBins[0].Stats.P95 * scale
		}
		pr.DimensionMaxError = best.Report.Dimensions.MaxError
		if best.Report.OriginalDimensions != nil {
			pr.DimensionMaxError = best.Report.OriginalDimensions.MaxError
		}
		if pr.CorrespondenceRepairVerified || pr.RawDefectiveFallbackVerified {
			rawDetail, rawDim, rawScale, ok := componentRawMetrics(part, best.Mesh, localGoal, opts.DetailSamples)
			if !ok {
				return result, fmt.Errorf("verified repair lost original-reference fit")
			}
			pr.ForwardP95 = rawDetail.Area.P95 * rawScale
			pr.ReverseP95 = rawDetail.ReverseArea.P95 * rawScale
			pr.HighCurvatureP95 = rawDetail.HighCurvature.P95 * rawScale
			pr.WorstLocalP95 = 0
			if len(rawDetail.WorstBins) > 0 {
				pr.WorstLocalP95 = rawDetail.WorstBins[0].Stats.P95 * rawScale
			}
			pr.DimensionMaxError = rawDim.MaxError
		}
		pr.TargetMet = pr.OutputTriangles <= pr.RequestedTriangles
		pr.Reduced = pr.OutputTriangles < n
		r.ValidComponents++
		r.OutputTriangles += pr.OutputTriangles
		if pr.Reduced {
			r.ReducedComponents++
		}
		result.Parts = append(result.Parts, ComponentAssemblyPart{Index: i, Mesh: best.Mesh, STL: best.STL})
		r.Parts = append(r.Parts, pr)
	}
	r.AllPartsValid = r.ValidComponents == r.ComponentCount
	r.TargetMet = r.AllPartsValid && r.OutputTriangles <= r.TriangleGoal
	r.Reduced = r.AllPartsValid && r.OutputTriangles < r.InputTriangles
	if !r.AllPartsValid {
		r.Warnings = append(r.Warnings, "Incomplete component export: some parts were refused; no joined mesh emitted.")
		return result, nil
	}
	// Preserve the original spatial layout but only emit a joint STL when
	// the original and output are disjoint, and the rounded joint mesh itself
	// has passed the full contact/topology gate.
	var merged Mesh
	var outputParts []Scan
	for _, p := range result.Parts {
		outputParts = append(outputParts, Scan{Position: p.Mesh.Position, Index: p.Mesh.Index})
		offset := len(merged.Position) / 3
		merged.Position = append(merged.Position, p.Mesh.Position...)
		for _, idx := range p.Mesh.Index {
			merged.Index = append(merged.Index, offset+idx)
		}
	}
	merged.Vertices, merged.Triangles = len(merged.Position)/3, len(merged.Index)/3
	_, rounded := roundTripSourceMesh(merged, CoordinateTransform{Scale: 1})
	r.OutputPairs, err = assemblyPairRelations(outputParts)
	if err != nil {
		return result, err
	}
	for _, p := range r.SourcePairs {
		if p.Relation != "disjoint" {
			r.Warnings = append(r.Warnings, "Original components intersect or touch. Separate parts verified, joint assembly not certified.")
			return result, nil
		}
	}
	if !closedComponentSTL(rounded, r.ComponentCount) {
		r.Warnings = append(r.Warnings, "Joint output contact/topology audit failed; only separate components emitted.")
		return result, nil
	}
	for _, p := range r.OutputPairs {
		if p.Relation != "disjoint" {
			r.Warnings = append(r.Warnings, "Joint output changed component relationships; only separate components emitted.")
			return result, nil
		}
	}
	r.ClearanceWitnesses, r.JointClearancePassed = componentClearances(parts, outputParts, goal)
	if !r.JointClearancePassed {
		r.Warnings = append(r.Warnings, "Joint output changed a measured component gap beyond the conservative clearance limit; only separate parts emitted.")
		return result, nil
	}
	var buf bytes.Buffer
	if err := WriteSTL(&buf, rounded); err != nil {
		return result, err
	}
	result.JointSTL = buf.Bytes()
	r.JointAssemblyValid = true
	return result, nil
}

# Separate chosen circular faceting from shape error

Follow-up to a153a45, motivated by Justin's suggestion that the selected maximum flat size should act as a local allowance, freeing triangles for unsolved geometry.

## Exact cross-section model

Using the fixed source-detected circle/profile at a given axial plane, let R be the reference radius. A measured output chord spans angular endpoints alpha and beta; its *ideal* radius at a probe theta is

    idealChordRadius = R * cos((beta-alpha)/2) / cos(theta-(alpha+beta)/2)

Compute the same for the actual source chord. The difference between their ideal chord radii is the signed predictable circumferential tessellation error. Then

    measuredDifference = actualOutputRadius - actualSourceRadius
    profileResidual = measuredDifference - (idealOutputChordRadius - idealSourceChordRadius)

This preserves errors caused by incorrect axis, radius, ovality, meridian, misplaced endpoints, or other deformation. Do not use abs(error)-sagitta or subtract the maximum permissible sagitta everywhere; that could hide genuine shape error. If residual grows because of cancellation, retain it. Only discount on complete, confidently detected circles with passing measured flat limits; retain raw bidirectional distance, topology, bounds and volume gates. P95 values are not a global max guarantee.

The independent diagnostic `chord-residual.py` uses the source fit from the existing report but never refits output. It extracts source and output STL sections, merges only adjacent contiguous collinear pieces, probes 720 off-grid angles per section, and compares both signed chord predictions. Seven planes per measured fillet (21 total for Benchy). Uncovered/ambiguous rays aren't certified.

## Frozen analytic controls

All 720 rays covered; source 360-sided radius 3.5, output 88-sided with an independent angular phase.

| Output | Raw radial P95 (mm) | Corrected residual P95 (mm) |
|---|---:|---:|
| Perfect circle, fewer facets | .00213550 | < 1e-14 |
| Radius +.025 | .02486570 | .02499836 |
| Axis +.025 | .02599743 | .02490764 |
| 0.5% oval distortion | .01862907 | .01739744 |

Thus the chosen faceting is mathematically separable, not a blanket error exemption.

## Actual Benchy, equal 30k triangle budget

The source is the stock CC0 model. Chord predictions are frozen from the previously detected three chimney arcs, all 21 sections covered. Ordinary area P95 compares entire original model. Counts use a fixed diagnostic centroid mask around the three measured fillets; the masks are not inputs to the reducer.

| Mode | Triangles on three measured strips | Remaining triangles | Whole raw P95 (mm) | Worst section corrected P95 (mm) | Mean residual over all section rays (mm) | Chord cap |
|---|---:|---:|---:|---:|---:|---|
| Prior .25 verified guard | 7,036 | 22,964 | .002036 | .006997 | .001078 | pass |
| Prior .50 verified guard | 4,682 | 25,318 | .001785 | .007590 | .001398 | pass |
| .25 rank-only | 7,184 | 22,816 | .002052 | .009666 | .001088 | pass |
| .50 rank-only | 4,846 | 25,154 | .001793 | .005349 | .001167 | pass |
| .25 endpoint-only, no tightened cap | 3,820 | 26,180 | .001702 | not qualified | not qualified | fail |
| .25 endpoint-only, tightened face cap | 4,256 | 25,744 | .001752 | .031269 | .005351 | pass |
| .50 endpoint-only, tightened face cap | 3,287 | 26,713 | .001653 | .028652 | .003321 | pass |
| .25 sparse profile anchors, tightened face cap | 5,339 | 24,661 | .001844 | .029732 | .004128 | pass |
| .25 sparse anchors + separate meridional chord/shape limit | 13,130 | 16,870 | .003217 | .005396 | .000312 | pass |

The original 30k v0.3.5 had max corrected P95 .033365 and mean residual .003872 in these regions. For the verified .25 guard, the mean raw radial error .001080 was almost identical to the chord-corrected .001078: the remaining measured error primarily reflects meridian/shape, not circumferential faceting.

- A priority-only experiment grants a bounded QEM priority credit (weighted squared sagitta, at most 85% of ranking energy) only when both incident faces agree on the inferred circle, the contraction is predominantly angular, and endpoints/chosen point fit the measured meridian without axial travel. The unmodified QEM admissibility threshold remains in force. No credit is given to a wrong radius or a meridional edge. This is a ranking heuristic, not an exact decomposition of accumulated quadric energy.
- Loosening hard intermediate anchors does release triangles, but the residual diagnostic catches real profile damage even where the flat cap passes. A stricter internal angular cap (65% of requested) compensates for consecutive coplanar pieces without silently violating the requested final measured cap.
- The final experimental sparse mode also enforces an independent meridional chord length and measured radial profile residual per guarded face. Shape residual improves much more than raw angular error, but protected face count becomes excessive at the fixed budget; this is **not a release candidate**.
- Independent intersection/topology QA passed the tightened endpoint-only and final anisotropic outputs: one closed manifold component, Euler -8, zero illegal contacts/crossings. All whole-model gates and the 30k budget pass on the reported candidates. Relative performance is not a whole-mesh accuracy win.

## Reproduction & next action

```sh
go test ./...
go vet ./...
go build -o /tmp/deshimator-allocation ./cmd/deshimator
/tmp/deshimator-allocation pack -in STOCK.stl -out results/allocation-anisotropic-.25 \
  -source-detail -source-heap-simplify -source-optimal-qem \
  -source-circular-max-flat .25 -source-circular-allocation -source-circular-lean-anchors \
  -target 30000 -relative-goal .00277 -detail 25000
python3 research/circular-fillets/chord-residual.py EXISTING_FILLET_REPORT.json STOCK.stl BASE.stl CANDIDATE.stl
```

The endpoint-only and sparse intermediate runs were conducted before the final meridional guard and are retained as rejected experiments. All new allocation changes are opt-in CLI research flags; no default change or release publication. Ordinary geometry/flat acceptance remains independent of the new diagnostic; the diagnostic is not yet a production candidate-selection gate. A structured strip tessellator with independently selected circumferential versus meridional resolutions and shared tangent boundaries is the promising next step. Use measured signed residual as a separate candidate gate before reallocating triangles, not as a way to ignore wrong geometry.

# Geometry-first reconstruction and shared patch graphs

## Decision

Keep GF1 opt-in on research. On the fixed set of 25 inputs the new CLI emitted **17 geometry passes, 14 smaller passing meshes, 6 strict passes, 17 exact replays and 8 refusals**. All 17 eligible closed inputs passed geometry before reduction and again at the selected count. The original twenty contribute 13 geometry passes and 2 strict passes. The five conventional models contribute 4 geometry passes and 4 strict passes. This is one relative tolerance per mesh. The earlier two-tolerance 40-trial matrix has a different denominator.

On twelve new procedural fixtures there were 7 geometry passes, 4 smaller passing meshes, 2 strict passes, 7 exact replays and 5 refusals. The cases include related variants. These small experiments cannot establish general CAD recovery. The fixed corpus was already known and used for diagnostics during development. The progressive policy was added after the first full run. Treat the fixed results as repeated measurements. The new shape families were generated after the policy was written. The final per-shell check was added after that test and both sets were rerun.

Code starts from research `14d7aa2`. Apply `f9bd282` and `72a3168` in order. The first commit introduces the format, bounded analytic and curve solvers, topology correction and CLI. The second adds progressive feedback, signed probes, per-shell gates, organic selection and feature/loft APIs. The separate evidence commit contains this report, generators, runner and numeric records. A merge-tree check against research `7942554` was clean. Go tests also passed with that revision's two changed Go files overlaid. No live checkout, release, main or external benchmark files were edited.

## How to use it

Run from the repository root with a fresh output prefix per attempt. The graph can be requested even if a source cannot be reconstructed.

```sh
go build -o /tmp/deshimator-gf ./cmd/deshimator
/tmp/deshimator-gf graph -in part.stl -out part-graph.json
/tmp/deshimator-gf pack -geometry-first -in part.stl -relative-goal .00277 -out full
/tmp/deshimator-gf pack -geometry-first -in part.stl -relative-goal .00277 -target 3500 -out reduced
/tmp/deshimator-gf unpack -in reduced.dsh.gz -out replay.stl
cmp reduced.stl replay.stl
```

* `-geometry-first` selects the bounded closed-shell path. Target zero defers reduction. A positive target enables measured reduction. Explicit `-no-reduce` records a requested budget while deferring simplification. The cap alone never confers acceptance. `-goal-units` takes precedence over `-relative-goal`, then normalized `-tolerance` defaults to 0.5. GF1 uses its own bounded measurement schedule and rejects unrelated solver flags.
* Exit 0 means geometry passed. Inspect `Accepted`, `Reduced`, `TargetMet` and `Geometry.BudgetDeferred` in the report. Exit 2 is a topology-preserving provisional accuracy miss. Exit 1 signals a refusal or operational error. A diagnosed refusal writes `-refused.json` and emits no new mesh or recipe. Old files with the same prefix are left intact. Batch uses the same rules per input.
* `-organic` explicitly selects the original curve path. Combine it with `-boundary-trim` for measured open charts. The established `-auto-structural`, `-source-detail` and `-source-repair` paths remain separate. Source-derived modes do not generate GF1 recipes. Ordinary pack defaults remain unchanged.
* Go callers can use `solver.BuildGeometryFirst`, `solver.ExtractPatchGraph` and `solver.SolveDeshimator` on the decompressed stream. Use `Result.WriteSTL` to honor GF1's stable export convention. The new CLI and web unpacker do so automatically. Older binaries do not know the GF1 magic.

## What changed

1. Exact position welding, normalized topology diagnosis and oriented shell checks run before measurement. A collapsed A→A edge previously joined two unrelated fans. Excluding it reconciles the Benchy diagnosis with the independent count of 558 oriented islands. The initial run reported 300. The correction leaves the refusal in place. The diagnostic records winding, duplicate and degenerate faces, T junctions, contact, crossings, shell relations, open loops and weld/orientation decisions. It declines ambiguous material and never drops a small island or caps an opening.
2. Connected regions only propagate across oppositely directed, two-face incidences. A coplanar pass isolates broad lands, followed by a smooth flood below 30 degrees. The JSON graph contains face-to-region assignments, ordered shared chains and circuits, competing analytic fits, signed turning, area coverage, model residuals, normals and unresolved area. Origin, radii, lengths and residuals use normalized coordinates. Convert points with `point * Transform.Scale + Transform.Center`. Indices refer to the exact welded input. Lower fit scores are preferable. They have no probability interpretation.
3. For supported planar and round graphs the solver rebuilds vertices by intersecting their incident planes. Plane cycles may have holes. A cylindrical or conical wall and both planar caps use the same generated rings. A sagitta proposal allocates chords and includes support directions of the circle to avoid shrinking the envelope. It is tested on a drafted wall around an eccentric bore without a common revolution axis. Nonperpendicular, incomplete or unsupported trims fall back to a separately validated full candidate.
4. Other inputs use the earlier curve-inferred parity algorithm, now inside pack/unpack. Quantized planar spline sections supply the temporary sign lattice. Disagreeing votes consult oriented local evidence. GF1 requires two emitted triangles per sign-changing lattice edge. In 14 lattice evaluations on the frozen set, the 1,061,246 sign-changing edges produced 1,061,246 quads. Of 121,427 incomplete or inconsistent votes, local evidence decided 60,172 and changed 12,460 decisions. Examples carry lattice indices. These counts establish extraction completeness. Sign correctness still depends on the underlying sections. Independent topology and accuracy checks remain essential.
5. The mixed field candidate uses up to 16 supported parent surfaces and a symmetric adjacency mask. The local tangent solve moves a shared field vertex once and permits joint constraints only for neighboring parents connected by supported seams. It preserves one common tessellation. The gear, disconnected fixture and Fandisk had 578, 563 and 890 joint vertices respectively, the saddle-floor fixture 526. Four frozen winners used fitted constraints, including the duck with single-parent corrections only. A compact, monotone envelope correction can recover dimension drift. Failed geometry triggers one denser measurement at normalized step 0.47 after 0.65. An unsupported trim is never accepted as geometry just because the graph fits.
6. Only a fully passing base can enter QEM. The new proposal minimizes the area-weighted quadric near the edge midpoint with regularization and a bounded step. The original incidence, link, crease, extremum, planar interior and local normal guards remain. A failed attempt can mark up to 12 high-error cells for a protected retry. A passing mesh above target can continue with the remaining measured error allowance. Candidate selection checks sampled tail regressions for those extra attempts. Every proposal is checked as exported float32 geometry. The winner can remain over budget.
7. GF1 has an eight-byte magic, a bounded JSON plan and, for the field variant, a delta-coded DSHM1 curve stream. The analytic variant records planes, line incidences and band equations. There are no source triangle coordinates, source faces, stored occupancy masks, SDFs or learned weights. The graph diagnostic is independent of replay. The parser bounds the header to 16 KiB, controls to one million, the sign grid to 24 million nodes and extraction to 600,000 crossing edges. The field uses rolling slabs. Only the selected plan is serialized.

## Frozen comparison

All rows use the same input hashes as the [general diagnostic](../general-geometry/REPORT.md). The prior default field passed 0/25. The fine field passed 9/25 including the open Bunny, or 8/17 on eligible solids. The [curve-sign baseline](../curve-witness/REPORT.md) passed 14/17 without reduction. Its [plane-aware reduction](../curve-witness/PLANAR-REDUCTION.md) passed 10/17 geometry and 2/17 strict. Earlier AutoRemesher and original source-surface arms had different triangle counts and serve only as context.

Fine, parity and planar columns record previous geometry outcomes. First GF1 is the output count before progressive feedback from [the initial run](initial.jsonl). Final gives the selected triangle count. Every emitted final mesh passed the complete geometry protocol. A dash means no candidate at that stage. Refusals count against the full denominator.

| Input | Source | Target | Fine | Parity | Planar | First GF1 | Selected stage | Final | Local / goal | Bytes | Strict |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| 3DBenchy | 225706 | 30000 | fail | — | — | — | refused | — | — | — | no |
| 3DTrenchy | 315260 | 30000 | fail | — | — | — | refused | — | — | — | no |
| LowPoly_Trenchy | 79964 | 23989 | fail | — | — | — | refused | — | — | — | no |
| bananas | 46868 | 14060 | fail | — | — | — | refused | — | — | — | no |
| ceramic-pot | 3592 | 1077 | pass | pass | pass | 2974 | reduction | 2974 | 0.694 | 355428 | no |
| simple-gear-wheel | 3072 | 921 | fail | pass | fail | 1854 | progressive | 920 | 0.974 | 309515 | yes |
| utah-teapot-solid | 9438 | 2831 | fail | — | — | — | refused | — | — | — | no |
| carved-wooden-elephant | 2752 | 825 | fail | pass | pass | 3442 | reduction | 3442 | 0.642 | 421973 | no |
| croissant | 1990 | 597 | fail | fail | fail | 2288 | progressive | 1522 | 0.975 | 243379 | no |
| rubber-duck-toy | 4288 | 1286 | pass | pass | pass | 2076 | progressive | 1286 | 0.985 | 360704 | yes |
| food-apple-01 | 7012 | 2103 | pass | fail | fail | 6414 | local-protection | 6414 | 0.597 | 565490 | no |
| syn_exact_box | 12 | 4 | fail | pass | pass | 12 | analytic-trims | 12 | 0.000 | 267 | no |
| syn_annular_bore | 512 | 153 | pass | pass | pass | 204 | chord-budget | 204 | 0.866 | 320 | no |
| syn_disconnected_solids | 344 | 103 | fail | pass | fail | 300 | reduction | 300 | 0.547 | 50397 | no |
| syn_thin_sheet | 12 | 4 | fail | pass | fail | 12 | analytic-trims | 12 | 0.000 | 281 | no |
| syn_small_protrusion | 68 | 20 | fail | pass | pass | 28 | analytic-trims | 28 | 0.000 | 359 | no |
| syn_small_cavity | 68 | 20 | fail | pass | fail | 28 | analytic-trims | 28 | 0.000 | 364 | no |
| bananas_rot37_scale_trans | 46868 | 14060 | fail | — | — | — | refused | — | — | — | no |
| 3DBenchy_rot37_scale_trans | 225706 | 30000 | fail | — | — | — | refused | — | — | — | no |
| ceramic-pot_rot37_scale_trans | 3592 | 1077 | pass | pass | pass | 4002 | progressive | 1792 | 0.964 | 580136 | no |
| standard-armadillo | 99976 | 29992 | pass | fail | fail | 29992 | reduction | 29992 | 0.558 | 800791 | yes |
| standard-fandisk | 12946 | 3883 | fail | pass | pass | 3882 | reduction | 3882 | 0.673 | 269400 | yes |
| standard-rocker-arm | 20088 | 6026 | pass | pass | pass | 6026 | reduction | 6026 | 0.757 | 235605 | yes |
| standard-spot | 5856 | 1756 | pass | pass | pass | 2408 | progressive | 1756 | 0.921 | 314857 | yes |
| standard-stanford-bunny | 69451 | 20835 | pass | — | — | — | refused | — | — | — | no |

The first run gave 17 geometry passes, 12 smaller passing meshes and 3 strict passes. Progressive continuation added strict passes on gear, duck and Spot. It reduced croissant and the rotated pot while staying over budget. The elephant still grew from 2,752 to 3,442 triangles. The box and thin plate retained 12 triangles each. The analytic cavity and protrusion each fell to 28 triangles against a target of 20. The apple's first reduced candidate missed the local goal. The protected retry passed at 6,414 triangles. A disconnected-solid continuation failed the added per-shell bounds/volume check. Its 300-triangle predecessor survived.

There were ten local error, two dimensional and one per-shell failed candidate checks across the eligible frozen cases. The eight source refusals comprised seven defective inputs and one intentional or ambiguous open input. The [complete rows](frozen.jsonl) include rejected stages, topological diagnostics, measured errors, timings, hashes and selection reasons. The [initial records](initial.jsonl) predate the collapsed-edge diagnosis fix, signed probes and per-shell reporting.

## Procedural cases

| Input | Source | Target | Selected stage | Final | Local / goal | Bytes | Strict |
| --- | --- | --- | --- | --- | --- | --- | --- |
| eccentric-draft | 1536 | 460 | chord-budget | 456 | 0.232 | 463 | yes |
| skew-foil | 12 | 4 | analytic-trims | 12 | 0.000 | 453 | no |
| saddle-floor | 5262 | 1578 | local-protection | 4022 | 0.970 | 192089 | no |
| shoulder-loft | 17272 | 5181 | reduction | 5180 | 0.287 | 185736 | yes |
| shoulder-coarse | 2132 | 639 | reduction | 1214 | 0.695 | 251803 | no |
| offset-cavity | 24 | 7 | analytic-trims | 24 | 0.000 | 612 | no |
| overlapping-bounds | 24 | 7 | analytic-trims | 24 | 0.000 | 595 | no |
| open-saddle | 4674 | 1402 | refused | — | — | — | no |
| outward-nested | 24 | 7 | refused | — | — | — | no |
| piercing-blocks | 24 | 7 | refused | — | — | — | no |
| point-contact | 24 | 7 | refused | — | — | — | no |
| edge-contact | 24 | 7 | refused | — | — | — | no |

The [fixture generator](fixtures/main.go) applies arbitrary rotations, scale and translation before writing meshes. It includes an eccentric tapered collar, thin skew solid, nonuniform saddle with floor, asymmetric shoulder loft at two resolutions, an offset cavity, disjoint solids with overlapping bounds, an open saddle and contact/intersection negatives. The new graph reconstructed the collar from a 463-byte plan. The fine shoulder loft passed at 5,180 triangles while the coarse variant still missed its target. Each negative was refused. [All twelve rows](independent.jsonl) include the separate reasons.

## Accuracy protocol and performance

The goal is 0.00277 times the intrinsic extent. Targets are floor(0.30 × input triangles) clamped to 4 through 30,000. Strict requires passing geometry, meeting the cap and producing fewer triangles than the input. Exact replay is measured independently. Disabled reduction has no strict acceptance.

The runner launches separate CLI pack/unpack processes and the [archived evaluator](../general-geometry/cmd/eval/main.go) against the actual STL. This is a separate evaluation path sharing the project's geometric primitives. It checks 25,000 area probes, 12,500 reverse probes, the highest-curvature 5% of source samples, worst eligible local P95, three-coordinate extrema and spans, and signed volume drift divided by source area. Local bins have width 10 in the 100-unit normalized frame and at least 20 probes. It also checks components, Euler, boundary kind, manifold fans, orientation and proper crossings. GF1 additionally checks boundary loops and shell placement for multiple components. Signed diagnostics use 4,096 separate output probes with sign from the nearest source face normal, reporting inward and outward errors separately. This sign can be ambiguous near a crease.

| Largest observed error divided by goal | Area P95 | Reverse P95 | High P95 | Local P95 | Bounds | Volume equivalent | Extra reverse P99 | Sample max |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| Frozen emitted | 0.689 | 0.686 | 0.747 | 0.985 | 0.708 | 0.108 | 0.803 | 1.739 |
| Procedural emitted | 0.368 | 0.370 | 0.598 | 0.970 | 0.408 | 0.081 | 0.545 | 1.789 |

These are sampled gates. Nine frozen and two new outputs had at least one sampled error above the P95 goal. A geometry pass supplies no pointwise or Hausdorff guarantee. Proper-crossing tests can miss grazing or coplanar overlap. The selected stage's distances and signed diagnostics are in input units. Whole-process times include validation and rejected candidates. Independent QA time is outside pack and replay. These are local observations under shared machine load.

| macOS arm64, M3, Go 1.27.4, GOMAXPROCS 5 | Median pack, emitted | Median replay | Peak pack RSS | Peak replay RSS | Median recipe | Median triangles |
| --- | --- | --- | --- | --- | --- | --- |
| Frozen | 2.012 s | 0.676 s | 461,848,576 B | 372,834,304 B | 269,400 B | 1,522 |
| Procedural | 0.481 s | 0.009 s | 186,761,216 B | 140,214,272 B | 612 B | 456 |

The frozen analytic median was 320 bytes across five outputs. Eight field-only winners had a median of 388,700.5 bytes. Four field-plus-parent winners had a median of 289,457.5 bytes. Dense section streams remain costly on sparse input. The earlier curve sign experiment used a different container, so this comparison includes encoding and family selection.

All 24 emitted artifacts across the two sets regenerated exactly in a new process. A [second complete run](repeat.jsonl) with GOMAXPROCS 2 matched all 24 independently packed gzip and binary STL hashes, trial metrics and all 13 refusal decisions. This tests repeat packing and recipe replay on one arm64 machine. Cross-architecture equality remains unverified. The separate organic CLI on the open saddle, at an absolute goal of 0.055 in its input units and a budget of 1,000, preserved one loop and Euler 1 and exactly matched the previous local CLI's 21,051-byte recipe and STL. This separate control is excluded from the closed tables. No private scans were used.

## Additional CLI controls

The [development and command controls](controls.jsonl) are separate from both matrices. On a 12-triangle scaled cuboid, the initial constrained field needed 230 triangles. Direct plane intersection gave 12 triangles and a 267-byte recipe. Both correctly missed a four-triangle cap. On the wavy demo a fresh budget retry reached 1,500 but failed local P95 and retained 1,502. Continuing from the passing intermediate reached 1,500 with local P95 unchanged at 0.227 normalized units.

The eccentric collar kept 1,536 triangles with its budget omitted, explicitly deferred at a target of one, and at a target of one million. All three were non-strict. In a deliberately extreme accuracy test on the coarse loft, a relative goal of 1e-7 and target of 80 produced a provisional 262,940-triangle reconstruction with signed-volume failure, exit 2, no reduction stage and exact replay. This is a failed fit. The earlier CLI rejected the GF1 version as unknown.

## Controlled tests

With the same unreduced field, pins, crease weights, constraints, 36-round limit and actual output counts, regularized placement produced the following results. Each pair passed geometry. [Full equal-count measurements](equal-counts.jsonl) include both directions, high curvature, topology and signed diagnostics.

| Shape | Triangles | Endpoint/midpoint area P95 | Regularized area P95 | Endpoint/midpoint worst local | Regularized worst local |
| --- | --- | --- | --- | --- | --- |
| Sphere | 7,584 | 0.06698 | 0.02772 | 0.09862 | 0.04038 |
| Torus | 7,776 | 0.06278 | 0.03104 | 0.09949 | 0.07053 |
| Wavy | 7,584 | 0.08314 | 0.03526 | 0.15476 | 0.13691 |

The graph tests recover a bevel and two synthetic cylindrical fillets with different radii, as well as the intersection of the extrapolated parents. Hard-junction and unsupported-contact controls do not yield a fillet. Separate tests cover local convex, concave and saddle extrema. The detector needs two supported linear seams and planar parents for a transition proposal. It cannot infer arbitrary rolling blends, uncertain gaps or operation history.

On the defective Benchy source the graph diagnostic found 1,624 regions and 2,047 chains. It classified 711 planar, 21 cylindrical, 19 conical and 3 spherical regions. The 870 unresolved regions cover 63.62% of the area. There were 760 ambiguous edges and zero supported chamfer/fillet proposals under the two-parent test. The graph is a set of hypotheses with no ground-truth feature recall claim. Individual triangular plane fits and tessellation-dependent vertex extrema are particularly weak evidence.

## Guide experiment

`solver.FitLoftResidualGuides` takes a registered periodic parent and oriented observation mesh. The caller supplies the nominal scale and a function returning the parent point and outward displacement direction. It locates a dominant signed lobe at each station, admits two opposite-sign shoulders only with support on both sides, fits projected displacements jointly and optionally tracks angular movement and refits center, log width and amplitude with bounded updates. There are 17 interior stations with 144 angular probes per station. End trims stay fixed. The returned offset field requires its parent, is independent of GF1 and cannot select the parent from an unknown mesh.

The [loft experiment](shoulders.jsonl) compares 112 × 37 observation meshes against a separately phased 179 × 57 reference, with a 128 × 44 candidate in all arms. These are five development cases with known parent parameterization. The generator hides the deformation from the fitter. The table gives worst local P95 divided by the goal. All other geometry checks were applied as well.

| Shape | Parent | Single | Up to three | Tracked | Refined single | Refined up to three |
| --- | --- | --- | --- | --- | --- | --- |
| Untouched | .056 | .056 | .056 | .056 | .056 | .056 |
| Single lobe | 7.195 | .673 | .673 | .704 | .212 | .212 |
| Paired shoulders | 7.071 | 4.336 | .642 | .645 | 4.321 | .306 |
| Moving center | 7.094 | 4.399 | 1.815 | 1.230 | 4.335 | .623 |
| Asymmetric | 7.155 | 4.266 | .581 | .581 | 4.209 | .333 |
| Geometry passes | 1/5 | 2/5 | 4/5 | 4/5 | 2/5 | 5/5 |

The first two controls supported zero shoulder pairs. The other three supported pairs at all 17 interior stations. Joint refinement recovered the moving center where position interpolation alone failed. This probe has no DSH replay or strict reduction claim. Blind parent recovery, nonperiodic lofts, support across disconnected charts, partial blends, mirror verification, guided trim optimization and independent labeled feature precision remain open work.

## Reproduction

Use Go 1.24 or newer on macOS or Linux for the benchmark helper. GOMAXPROCS 5 was used for the principal run. The manifest can have explicit `path` fields or `file` names relative to `-root`. Model bytes are checked against the archived SHA-256 values. Inputs are not redistributed.

```sh
export GOWORK=off GOMAXPROCS=5
D=research/holdouts/chart-feedback
T=$(mktemp -d)
go build -o "$T/desh" ./cmd/deshimator
go build -o "$T/eval" ./research/holdouts/general-geometry/cmd/eval
go build -o "$T/bench" "./$D"
go run "./$D/fixtures" "$T/fixtures" > "$T/new.json"
"$T/bench" -bin "$T/desh" -qa "$T/eval" -matrix "$T/new.json" > "$T/new.jsonl"
"$T/bench" -bin "$T/desh" -qa "$T/eval" -matrix research/holdouts/general-geometry/matrix.json -root "$INPUT_ROOT" > "$T/frozen.jsonl"
GOMAXPROCS=2 "$T/bench" -bin "$T/desh" -qa "$T/eval" -matrix "$T/new.json" > "$T/repeat.jsonl"
"$T/desh" pack -geometry-first -in "$T/fixtures/eccentric-draft.json" -out "$T/collar" -relative-goal .00277 -target 460
"$T/desh" unpack -in "$T/collar.dsh.gz" -out "$T/unpacked.stl"
cmp "$T/collar.stl" "$T/unpacked.stl"
"$T/desh" pack -organic -boundary-trim -in "$T/fixtures/open-saddle.json" -out "$T/open" -goal-units .055 -target 1000
go test -count=1 ./...
go vet ./...
go test -race ./solver -run 'Test(GeometryBudgetAndReplay|MixedPatchGraph|PatchFamilies|GeometryRefusals|ParentTransitionEvidence|CurvatureVertexEvents|CollapsedEdgeHasNoDirection|GeometryParser|MixedCandidateGuards|LoftResidualGuideAPI|ShellPlacementPreservesTinyComponents)$'
DESHIMATOR_ABLATION=1 go test ./solver -count=1 -v -run '^TestFeedbackAtEqualCounts$'
DESHIMATOR_SHOULDERS=1 go test ./solver -count=1 -v -run '^TestShoulderProbe$'
```

The full Go suite, vet and the indicated race subset passed. The regular tests include truncated payloads, bad header settings, invalid incidence, unknown magic, incompatible overrides and legacy recipe replay. Numeric benchmark rows retain hashes and failure reasons. The runner discards temporary per-model STLs and recipes and caps each child process at 180 seconds. Reproduction hashes may depend on architecture or toolchain.

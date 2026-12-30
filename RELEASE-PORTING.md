# Deshimator release-porting ledger

**Updated:** 2026-12-29, 5:05 PM ET. Stable `main` is `943c213` (0.3.2 research preview). The research checkpoint `284fe45` is 32 commits ahead. Nothing below is a claim that those features are already in the main release. This is the living checklist for deciding what to port, in what order, and with what evidence. Update it whenever a worker finishes or a gate changes; never erase a rejected experiment.

## 1. First tranche: safety and reporting (highest priority)

These are candidates for the next main release even when the reconstruction algorithm cannot meet its requested accuracy. They make the result honest and are independent of geometric feature guessing.

| Status | Item | Research commit / evidence | Required before release |
|---|---|---|---|
| [ ] Port candidate | Separate geometry passed, triangle budget met, reduction, source-free, strict accepted | `58f0975`, `067731a`; CLI/browser labels, candidate ranking prefers strict pass | Verify main's pack/batch/demo/report/UI and distinguish provisional output; test exact target accounting |
| [ ] Port candidate | Strong topology verifier: actual component count, Euler, invalid/duplicate faces, pinched fans, winding | `67ad027`; topology unit tests and external cases | Compare closed and intentionally open references; no automatic cap or false pass |
| [ ] Port candidate | World-coordinate dimensions (both min/max and spans), signed material volume when applicable | `67ad027`; issues [#5](https://github.com/justinledwards/deshimator/issues/5), [#6](https://github.com/justinledwards/deshimator/issues/6) | Independent translation, rotation, scaling, cavities, components, invalid reference tests; verify report/UI and units |
| [ ] Port candidate | Rotation-invariant relative *goal* normalization (separate from solver geometry quality) | `67ad027`; [#8](https://github.com/justinledwards/deshimator/issues/8) | Existing absolute goal precedence, exact legacy recipes, altered frames; keep issue #8 open for solve quality |
| [ ] Diagnostic only | Added/missing material occupancy across sampled directions/resolutions | `67ad027`; [#7](https://github.com/justinledwards/deshimator/issues/7) | Label sampled estimate; quantify convergence/error, never substitute for exact volume or topology |
| [ ] Port candidate | Encoder settings-size check, malformed recipe/grid limits | `067731a` | Fail closed on invalid input; compatible with existing DSHM1/2 files |

## 2. Second tranche: opt-in verified reconstruction families

These have reproducible positive and negative tests; retain opt-in settings until genuinely unfamiliar holdouts are tested. Keep source-preserving STL mode distinct from reconstruction from a recipe.

| Status | Family / capability | Evidence | Release work remaining |
|---|---|---|---|
| [ ] Port candidate, opt-in | Analytical straight extrusions; simple, disjoint polygon profiles; concentric rings | `67ad027`, `8c3483e`; 21/21 independent geometry and exact replays; 5/5 false candidates rejected. Minimal examples miss strict reductions | Consolidate with multi-hole path; DSHX1 import/export tests, invalid source/recipe and rotated/scaled cases; explicitly report infeasible triangle budgets |
| [ ] Port candidate, opt-in | General multiple circular/polygonal through-holes, concave outer profiles, correct cap winding and signed volume | `284fe45` (DSH patch 2fbd3a8); [independent review](research/holdouts/dsh-through-hole-extrusion-review.md). Separate tiled-cap test: 1,704→60 triangles, exact 1092 volume, 292-byte recipe, strict accepted | Broader independent cap topology, near-touching holes, negative/rotated/scale cases; regular browser export and importer compatibility |
| [ ] Port candidate, opt-in | Measured open-boundary trims, constrained boundary collapse, exact loop-count + Euler gate | `067731a`; [private aggregate + synthetic test](research/holdouts/measured-open-boundary-trim.md). 4/4 pilot scans strictly pass 3,500 target and 0.5 mm gate; 110/110 old recipe bodies exact | Unseen open curved/hole-bearing/folded surfaces; explicit bidirectional boundary distance; reject unsupported scan defects; test browser and CLI |
| [ ] Experimental, one hard-manufactured case | Automatic thickness-aware field spacing, support, quantization and padding | `5754f75`, `20a3c01`, `fac8ba2`; turbine passed 0.1 mm local error and closure; general matrix did not improve | Retune or refuse thin/ambiguous cases on external benchmark, not enabled by default; no broad success claim |
| [ ] Pending | Closed-solid extrema / guide-driven refinements | [#4](https://github.com/justinledwards/deshimator/issues/4), [#8](https://github.com/justinledwards/deshimator/issues/8) | Preserve dimensional accuracy without coordinate clamping; candidate must satisfy all independent gates |
| [ ] In progress (Hermes/DSH) | Stepped/prismatic and stacked coaxial mechanical profiles at inferred transitions | Assigned 2026-12-29, separate isolated branch; no verified patch yet | Discover axes and transition planes; source-free replay, volume/closure, negative drafts/bevels/cavities; independent held-out fixtures |
| [ ] In progress (Codex) | Compact geometry classifier / ranked proposal model | Existing classifier from Dec 28; tasked with held-out surface-family, rotation/scale, speed and footprint checks | Compare deterministic residual proposer vs classifier, quantify false selections and ambiguity; no ML output bypasses validation |

## 3. Research only: not ready for the main release

| Status | Area | Research commits / evidence / remaining work |
|---|---|---|
| [ ] Research | Multiscale path discovery, spatial clustering, cooperative routines, direct crease/plane boundaries, certified mirror matching | `114698b`, `700fc5f`; meaningful path recall and performance improvements, not complete surface reconstruction. Need blind end-to-end results and regression-safe runtime integration. [#2](https://github.com/justinledwards/deshimator/issues/2) |
| [ ] Research | Intrinsic curvature-aligned paths, guide angles, sparse curve network and reversible pruning, parallel spline pairing | `5754f75`, `700fc5f`; experimental flags/tools and mixed results. Need universal candidate generation and validation, compact network provenance. |
| [ ] Research | Symbolic / golden-feedback search, candidate graph and residual-guided repair | `700fc5f`, `2848fdd`; [#3](https://github.com/justinledwards/deshimator/issues/3). Must improve worst errors/geometry across unknown meshes without manual model-specific guesses; don't release as automatic gold remodel yet. |
| [ ] Research | Native CAD reconstruction: profile/loft, rolling fillet, pre-fillet intersections, inferred operation order, trim holes, relief/text, shell/cavity and roof junction | `8276584`–`fc6a3f0`; promising Benchy sub-solves and operation replay but incomplete generalization; final assembled baseline had unresolved connectivity/intersections. Need model-independent discovery, joins and Boolean topology, no hand-guided anchors. Native BRepJS experiments separate from standalone Go release. |
| [ ] Research | Rotational turbine cubic sector loft / compact DSL | `ef89e20`; successful turbine-specific 3-way symmetry/loft recipe; separate `.dsl` research format. Need generalize detection; don't mix incompatible format into release without versioning/upgrader. |
| [ ] Rejected pending redesign | Component split/reconstruct/join trial | `83a42f3`; failed topology and local errors. Keep report, don't port as successful. |
| [ ] Research | Signed error, curvature-class mismatch, translucent/line-only diagnostics, feature coverage Parquet | Existing research visualizations useful for diagnosis; CLI/UI may port independently once tied to actual Go mesh/report, units, direction and independent metric definitions. Coverage is not accepted reconstruction. |

## 4. Evidence and hard release gate

- [ ] Clean isolated release branch from *actual main*, selectively port audited functionality with dependencies; avoid wholesale merging research assets/scripts and model-specific paths. Shared solver/general.go changes cross multiple research commits, so test after each section, not a blind chronological cherry-pick. Keep branch history and notes intact.
- [ ] `go test ./...`; build native CLI and embedded UI; smoke test pack, batch, unpack, API import/export, error messages, and all advanced flags. No added runtime Python, Node, remote model or raw source dependency. Review build size/memory/time.
- [ ] Test prior DSH versions: 110/110 private ear recipe geometry bodies were byte-identical at `067731a`; compare earlier public synthetic/Benchy recipe files too. New formats/settings must be versioned and rejected clearly by unsupported decoders; validate malformed and resource-heavy recipes.
- [ ] Rerun the pinned 20-model × two goals × two modes [Hermes independent holdout matrix](research/holdouts/hermes-monolith/README.md) on the actual release candidate, plus new families and blind variants. Original `67ad027` matrix was **0/40 strict accepted source-free, 3/40 source-detail accepted**, 40/40 exact replays; these are not interchangeable metrics. Verify acceptable failures are clearly provisional, not silently fixed by source triangles. New fixes haven't been rerun against that full matrix yet.
- [ ] Validate both ways, area/global/curvature/worst local, dimensions, topology, no detected crossings, signed material volume for valid closed sources, and added/missing estimates. Intentional open boundaries stay open with simple loop correspondence. Inapplicable tests remain inapplicable; never mark them pass. Float/unit/tolerance precision explicit; preserve real features at tight local thresholds.
- [ ] Keep target and actual reduction separate; report when requested reduction is unsafe or infeasible. Test low-poly already-minimal shapes and large high-resolution meshes. A byte-identical replay is not proof of geometry accuracy; a small file is not proof of useful reconstruction.
- [ ] Add release notes, update README/version/help, package source and/or native binaries, test reproducibly, then request approval before moving the stable release. Preserve independent failure cases. No private scans/recipes, participant data or private work logs in distributed repo/package.

**Release recommendation:** land the reporting/validation tranche first, then opt-in structural and measured-boundary features once those tests are rerun. Do not describe the 40-case general solver as reliable until it passes a meaningful independent corpus. Other detectors should compete as proposals with the same gates, not get privileged acceptance.

### 5:12 PM ET update — release candidate
- Main-derived `release/0.3.3-candidate` commit `4f85703` created and pushed (main itself unchanged). The first two tranches' strict gates, dimension/material volume diagnostics, opt-in measured boundary trim and analytic through-holes are included. Experimental guide generation/thin-aware/stepped/classifier/native CAD work is not included. Candidate has new DSHM3 trim encoding, legacy import, and explicit `BoundaryTrimApplied` / skip warning for closed or unsupported surfaces. Fixed empty local-bin panic in analytic path.
- **Candidate verification:** all Go tests, 110/110 private legacy geometry replays, seven novel open synthetic cases accepted with exact replay, three closed-input trim skips, embedded server API pack/import exact replay. Full 80-case external matrix requested from Hermes, pending; no main release until results reviewed.
- Independent open-surface controls on `284fe45` and validation evidence in [Hermes boundary report](research/holdouts/hermes-monolith/REPORT-boundary-trim.md). Tight goal .0003615: only 1/7 accepted; boundary handling is improved but resolution/curvature fitting still limits accuracy.
- DSH stepped-solids `b1de412` completed; 9/9 independent geometry/replay and 4/4 negative controls. Three variants meet budget; remaining six geometry-only. Pending conflict-aware research integration with multi-hole and new format changes; not included in current release candidate. DSH next assigned closed surfaces of revolution. Codex classifier ongoing.

### 5:17 PM ET update — stepped solver integrated (research only)
- DSH stepped prototype b1de412 has been integrated with multi-hole support, versioned DSHX2, section-at-vertex robustness, actual relative goal handling and a bounded circle tessellation sweep. Added independent tiled-cell source regression (1680→44 triangles, 2/2 rotated/base strict accepted). Integrated 9/9 positive geometry/replay, 3/9 strict 30% budget, 4/4 negatives correctly rejected; circular tiers 416 faces vs requested 346. It is not in the 4f85703 release candidate. [Tests](research/holdouts/stepped-prismatic/README.md).
- Next delegated research: closed surfaces of revolution with inferred meridional profile, plus later curved-path constant/variable profile sweep discovery, shared boundaries and joined surface solver.

### 5:22 PM ET update — curved-path sweeps
- Constant-profile capped planar circular-arc sweep detector integrated into research only. Independent five positive STL fixtures, three integrated normal CLI tests (circle, trapezoid, asymmetric pentagon) strictly accepted and exact replay; new gzip DSHS1 path. Rejects unsupported taper/twist/nonplanar drift. See [curved sweep evidence](research/holdouts/curved-sweep/README.md). Still pending variable profiles, arbitrary spline paths, mixed-solid segmentation and unknown external holdouts.

### 5:28 PM ET update — variable section sweeps
- Research-only DSHS2 adds measured, linearly varying two-axis taper and twist along planar circular arcs. Five independent positive fixtures, three extra integrated normal pack/unpack cases, four negative/unsupported cases (including asymmetric cap centroid drift), physical STL validation and exact replay. The smallest compressed recipes are 421–481 bytes. [Evidence and limitations](research/VARIABLE-SWEEP-EXPERIMENT.md). Arbitrary guide paths, nonlinear taper, shifting profile centroids and mixed operations remain unresolved.

### 5:29 PM ET — independent release candidate audit complete
- Hermes completed all 120 runs on 20 models at two goals and three modes; 80/80 source-free STL replays were exact. Opt-in accepted 2/40 (same external gear at both goals), default 0/40, source-detail 3/40. Geometry-only opt-in 8/40, source-detail 23/40. [Complete independent report, scripts, row-level evidence](research/holdouts/hermes-monolith/REPORT-release-candidate.md). Release candidate remains separate, main untouched. Mixed feature segmentation and generic closed-surface reconstruction still need work.

### Classifier worker complete
- Native Codex trained a separate pure-Go structural proposer. 60,035-byte weights, 89.19% top-one and 99.75% top-three on the reserved synthetic 1600-patch holdout. Offline package tests passed independently. Model is not yet in the reconstruction runtime: triangulation sensitivity means it should rank hypotheses only, with ordinary fit and replay gates intact. [Archived classifier and evaluation](research/classifier/README.md).

### Revolution worker — research integration
- DSH's closed rotational profile detector (branch commit 6c5899a) fits a sphere/torus/cone/frustum or compact cubic meridional spline in an inferred axis frame, regenerating DSHR1 exactly. Integrated order avoids expensive sweep scans on rotational geometry. Independent normal CLI 18/18 at 75%-input test budget; all six negative direct controls reject. The new integer angular/meridional budget sweep improves the 30%-target seven-base audit from 0/7 to 3/7 strict accepted, with all 7 geometry/replay valid. [Detailed reports](research/holdouts/surfaces-of-revolution/README.md). Research only; main and release candidate untouched.

### 5:46 PM ET — expanded research independent benchmark
- Hermes reran the 40 opt-in rows at commit 69fc1bb: 10/40 geometry passes (up from 8/40), still 2/40 strict accepted, 40/40 exact replay, no crashes or false-positive structural selection. New stepped protrusion 68→28 triangles (target 20), exact bounds/volume, 236-byte recipe instead of 694-triangle invalid field output. No external sweep/revolution matches. Seven failing inputs have defective source topology, seven mixed/freeform valid shells, one disconnected valid solid set; 11/15 failing outputs have topology disagreements. Next focus: source repair, independent components, shared-region joins. [Independent matrix, raw reports and comparison](research/holdouts/hermes-monolith/REPORT-69fc1bb.md). Main unchanged.

- Independent disjoint-component reconstruction (DSHC1) integrated on research only: fresh M3 15/15 positive geometry/replays, 12/15 strict, 3/3 rejected ambiguous/intersecting/nested controls, 6/6 impossible-budget honest failures. Real independent three-solid holdout now passes geometry but misses reduction target (344→264, target103 at 25,000 samples, 562-byte exact replay). Still no mixed connected-surface join or damaged mesh repair. [Evidence and reproducible fixtures](research/holdouts/independent-components/README.md).

- Standalone Codex learned retry/edge ranker experiment archived (base 36ebe97). Same-slot synthetic strict ties deterministic 12/32, geometry 18/32 vs 14/32. External 40-row strict remains 2/40, geometry 11/40 vs 10/40; no promotion. Local equal-candidate edge ranking reduces positive residual increment 13.2%, 25/32 improved. Fresh Go tests, independent stock same-machine 40/40 STL equality, model retraining and local ranking audit verified; recipe encoding/cross-machine build hash parity remains unresolved. [Frozen comparison and reproducible models](research/learned-policy/README.md). Hermes independently evaluated the earlier geometry classifier: 40/43 labelled synthetic patches vs 35/43 RMS, but 0/3 mixed rims; use only as scheduling prior. [Independent report](research/classifier/independent-hermes/REPORT-classifier-0817e22.md).

- General-model geometry-before-reduction diagnostic: 25 cases × 4 arms, no forced reduction. Fine field 9/25 source-faithful geometry (0/25 default, 1/25 AutoRemesher reference, 18/25 source-derived fallback); 15/25 fine fit gates, topology remains obstacle. 25/25 exact replay for each field; output counts not comparable. Wider support and complete-cells did not restore box/cavity topology. [Independent 25-model report and evaluator](research/holdouts/general-geometry/REPORT.md).

## 19:51 ET checkpoint — geometry-first and fast feature decisions
Main remains 0.3.2 (`943c213`); release candidate unchanged. Research
`6f96bf7` has the following tested additions. Justin's product boundary:
keep the successful organic/open-mesh path as a separate, explicit option;
do not force it into CAD-like solid reconstruction. Novel CAD algorithms
remain a goal, but valid source ingestion, independently checked geometry,
and honest abstention are the floor.

| Status | Item | Verified evidence / next required gate |
|---|---|---|
| [ ] Port candidate, diagnosis/repair only | Conservative deterministic source topology repair | [M3 audit](research/holdouts/source-topology-repair/M3-AUDIT.md): 1/7 dirty refs fully repaired, 4 partial, 2 refused. All seven idempotent, bounds unchanged. Never certify partial outputs; web/CLI exposure and tests before release. |
| [ ] Port candidate, diagnostic | Exact-filtered geometric intersection localization | [Source intersections](research/holdouts/source-intersections/README.md): 24 synthetic cases validated on Linux and M3, all seven CC0 residual counts verified. Distinguish proper crossings, contacts and near contacts. Does not fix remaining general self-intersections. |
| [ ] Experimental explicit source-derived mode | Exact orthogonal solid union | 10 exact / 7 refusal fixtures, cavities preserved; no arbitrary triangle-mesh Boolean. Must be explicit; no union/drop on default. |
| [ ] Experimental alternate closed-solid mode | Measured sign witness + MLS | [17/17 topology, 15/17 geometry](research/holdouts/sign-witness/REPORT.md) vs fine baseline 8/17; measured occupancy explicitly stored, not pure curves. No reduction claim. |
| [ ] Experimental closed-solid curve mode | Curve-inferred occupancy, no serialized source bits/triangles | [17/17 topology/exact replay, 14/17 geometry](research/holdouts/curve-witness/REPORT.md); 8 dirty/open refusals. Separate organic path. Independent challenge cases expose nested outward semantics and sub-resolution thickness; guard and stable replay test underway. |
| [ ] Research-only, optional | Bounds/crease/plane-aware QEM | [Measured-sign](research/holdouts/sign-witness/BOUNDS-FEATURES.md) 11/17 geometry, 3 strict; [curve-only planes](research/holdouts/curve-witness/PLANAR-REDUCTION.md) 10 geometry, 2 strict and full topology. No universal reduction improvement. Need adaptive local error/feature-preserving simplification and analytic dispatch. |
| [ ] Research diagnostic | Multiscale Hilbert ray probe | [75 runs](research/holdouts/hilbert-probe/REPORT.md): balanced coverage but thin plate nearly missed; full ray map better at comparable ray-query cost. Use adaptive orientation/local scheduling; do not use Hilbert path as geometry. |
| [ ] Research candidate | Fast exact graph feasibility branch | [1008/1008 matching Dijkstra decisions](research/holdouts/feature-routing/REPORT.md), 6.94x query-only speed, 86.5% fewer popped states. Chain/cycle indexed O(1) accept 43 cases, landmarks not worth cost for short batches. Needs actual supported guide paths, fit and independent curve holdouts. No claim of full geometry. |

Before release: audit the existing organic regression corpus separately
(especially the 106 held-out ear results), preserve format/import
compatibility and default behavior unless deliberately promoted, and
give explicit mode/provenance/geometry/budget diagnostics. Generic
closed-solid and CAD feature reconstruction are still research, not
a single reliable universal simplifier. Hermes is testing actual graph
guide extraction; Codex max task queued for quota reset.

- 19:52 ET: [Independent adversarial and cross-machine witness audit](research/holdouts/witness-adversarial/REPORT.md) (`ab6c518`). Guard rejects inconsistent nested shell orientation instead of silently interpreting outward inner solids as cavities. Explicit stable replay flag gives 2/2 byte-identical Linux/M3 output for identical synthetic box/torus recipe bytes, while retaining old recipe behavior. Stable regression across 36 frozen/fresh references: 23 emitted, 23 topology/exact replay pass, 19 full geometry, 13 explicit refusals, 4 emitted geometry misses. Not a general byte-equivalence or reduction claim; thin plates and local geometry still need work. Research only.

## 20:33 ET — public safety prerelease 0.3.4

Public main is now `b3c74e9`; [0.3.4 prerelease](https://github.com/justinledwards/deshimator/releases/tag/v0.3.4) contains Mac/Linux native-tested binaries and a Windows cross-build. [Release validation](https://github.com/justinledwards/deshimator/blob/main/RELEASE-VALIDATION.md): 110/110 exact legacy private recipe replays (aggregate only); 50/50 existing-mode byte-identical outputs; 18/25 geometry-validated source-detail fallback results, 14 actually smaller; one exact source topology repair and six explicit provisional/refusal results. Source-repair and safe fallback are **source-derived**, not curve reconstruction. Experimental graph/closed-solid research is not in main. The opening 0.3.2 ledger checkpoint above is historical.

## 20:35 ET — actual graph guide extraction (research only)

DSH e374293 imported into research and independently rebuilt/tested on M3. [M3 audit](research/holdouts/feature-routes/M3-AUDIT.md) confirms 208/208 self-generated fixture guides, 1,670 guides on 10/14 supported CC0 refs, 914 candidates on five additional conventional meshes. 0 accepted route joins across all datasets; fixed cap truncates thousands of candidates. Native median CC0 71.9 ms, not total time to valid reconstruction. No inferred CAD operation or full mesh claim. Next gate: independent annotated feature curves and classical crease-chain baseline, router-disabled ablation, reconstruction accuracy and total time (including retries). 

## 21:42 ET — verified geometry-first GF1 and bounded feature graph (research only)

Codex isolated branch 56ef652 integrated as research commits a68e6cd, 6bc0b39, 20a9be7. [Independent 37-case audit](research/holdouts/chart-feedback/ROOT-AUDIT.md): 17/25 fixed-corpus geometry, 14 smaller passing, 6 strict (previous curve 14/17 geometry without reduction, prior plane-aware 10/17 geometry and 2 strict); 7/12 synthetic geometry, 4 smaller, 2 strict; 24 exact replays and all 37 decisions/hashes independently reproduced. Legacy organic 110/110 exact vs public v0.3.4 verification. Full suite, vet and ablation tests pass. GF1 is a new opt-in recipe, not a compatible downgrade to old readers. Connected feature hypotheses, compact analytic trim graph, shared parent constraints, gated error feedback and explicit organic mode. Three-guide synthetic joint refinement 5/5 versus single 2/5 using supplied parent. Benchy is still refused; no independent fully automatic RE claim. Main still 0.3.4. Retain release gates and distinguish remesh from reverse engineering. Pending: independent real cohort, raw indexed shell preservation, true graph branches/cycles, general parent/blend inference, cross-architecture, browser flow and budget performance.

## Dec 30 — independent GF1 unseen qualification (research only)

[Report](research/holdouts/gf1-qualification/README.md) and [root audit](research/holdouts/gf1-qualification/ROOT-AUDIT.md): 20 unseen real inputs, 7 QA-valid closed; 6 geometry passes, only 2 strict targets; 14 refusals, including all 13 defective/open inputs. QEM led matched-count P95 on all six emitted cases. Both strict outputs and two refusals independently reproduced on Linux, and three identical synthetic Linux recipes replayed byte-for-byte on macOS arm64. Do not promote GF1 to main yet; repair, closed mechanical holdouts, recipe compactness and matched-budget accuracy remain gates. Raw third-party geometry and intermediate data remain private.

## Dec 30 — bounded local unfolding repair integrated on research

[Research report](research/holdouts/seam-repair/REPORT.md), [independent audit](research/holdouts/seam-repair/ROOT-AUDIT.md). New explicit `source -unfold` path repairs both frozen Benchys, zero independently detected illegal pairs and unchanged topology/extrema; strict GF1 30k/replay exact on both. Four repairs and 13 verified clean out of 25, eight refused (worker matrix), with three strict post-repair GF1 passes. Independent original/transformed replay, source-derived detail, two negative controls and legacy organic replay pass; all Go tests and vet pass. Not a main release: challenge on independent holdouts and preserve fine relief before claiming GF1 feature fidelity.

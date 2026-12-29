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

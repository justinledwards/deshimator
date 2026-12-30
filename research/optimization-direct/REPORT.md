# Direct source-detail / repair optimization study

Branch `experiment/direct-speed-20261230`, base `bc5846e426126ec7b24f90ea6c442adb23ecb047`.
No pushes, no raw STL or private scans committed. All benchmark outputs and profiles are
scratch outside git (`.dsh-scratch/`).

References (algorithm concepts only; independently implemented Go, no GPL/CGAL code copied):
- Garland & Heckbert, *Surface Simplification Using Quadric Error Metrics* (SIGGRAPH 1997), https://www.cs.cmu.edu/~garland/Papers/quadrics.pdf
- VCG local optimization design notes, https://github.com/cnr-isti-vclab/vcglib/blob/main/vcg/complex/algorithms/local_optimization.h and tri_edge_collapse_quadric.h (concepts only)
- Imai & Iri, *Computational-geometric methods for polygonal approximations of a curve* (1986), https://www.sciencedirect.com/science/article/abs/pii/S0734189X86800275
- CGAL Region-based planar patch documentation, https://doc.cgal.org/latest/PMP_Remeshing/
- Shewchuk, *Adaptive Precision Floating-Point Arithmetic and Fast Robust Geometric Predicates*, https://www.cs.cmu.edu/~quake/robust.html

## Stage 1 — profiling, repair-first pipeline, source-repair speed

### Baseline profile (bc5846e, Benchy source-detail `-target 30000 -detail 25000 -relative-goal .00277`)

CPU pprof: 24.52 s samples, 6636 MB total allocation (alloc_space).
- `RepairSourceFolds` 16.04 s: prepass topology/diagnosis/verify 5.96 s, `tryUnfold` 10.08 s.
- `tryUnfold`: initial+final exact `seamPairs` 4.55 s (27.8 M pair tests, 2.01 M near-distance calls), `movePass` 2.57 s (9060 attempts, 1731 halo faces, 53 steps), final independent `sourceVerify` 1.22 s, final `diagnoseCanonicalSource` 1.9 s.
- `diagnoseCanonicalSource` called 3x, 5.02 s total; `CrossingLocations` recomputed a second full crossing traversal for the defective input (1.36 s).
- `ValidateDetail` 4x = 3.83 s (2.1 M tree.distance/triDistance path); `makeTree` 27x = 4.28 s including 3.31 s of `sort.Slice`.
- `buildSourceDetail` was executed twice (original 3.77 s full CLI skip run + repaired candidate); first direct result was discarded when verified repair succeeded.
- Bounded-unfold per-try profile counters: 29.28 M `seamCheck`, 5.85 M `seamConflict`, 20.47 M `seamSide`, 185 587 exact `seamSide` fallbacks (big.Rat), 36 505 neighbor queries / 24.2 M changed-or-static triangle tests, 1.27 M neighbor triangle results.
- `simplify` 12 rounds, 1.885 M edge scans, 1.775 M candidates, 97 577 accepted collapses.

### Implemented changes (commits 51cf483, 1abda30, f18d0ff + stage-1 cache commit)

1. Opt-in profiling counters (`DESHIMATOR_STAGE_PROFILE=1`, `SnapshotStageProfile`) and an opt-in local probe test (`TestStageProfileProbe`, only runs when `DESHIMATOR_PROBE_INPUT`/`DESHIMATOR_PROBE_OUTDIR` are set; no committed meshes). Default benchmark runs are uninstrumented.
2. `BuildSourceDetail` now prepares/normalizes/cleans the input once, decides suspect status, runs verified repair **first** for suspect closed inputs, reduces the verified repaired mesh once, and falls back lazily to the original-input direct candidate on refusal/gate failure with the old refusal diagnostics and warnings. `skip-source-unfold`, open/clean paths, old report fields, budgets, and strict `Accepted=false`/`ReferenceDefective=true` provenance are preserved. Original/repaired/original-axis/final exact `seamPairs` gates are unchanged.
3. BVH construction uses deterministic quickselect partition instead of sorting at every node; the tree remains a conservative AABB hierarchy with identical repair decisions/output STL.
4. Near-contact screening in `seamCheck` adds a provably conservative supporting-plane lower-bound filter (same magnitude/difference error bound as `orient3dSign`, mixed/ambiguous sides fall through to exact distance). On Benchy 1 522 717 / 2 012 235 near candidates were rejected before `sourceTriTriDistanceSq` (489 518 distance calls remain).
5. `orient3dExactSignDyadic` replaces `big.Rat` for the seam orientation fallback using exact dyadic integer arithmetic on the 53-bit float mantissas (per-axis positive power-of-two scaling leaves determinant sign invariant); randomized and adversarial coplanar/subnormal/huge-exponent tests compare against `big.Rat`.
6. Defective-input `diagnoseCanonicalSource` computes crossing locations from the same single `crossingAudit` pass (capped at 64 samples as before); `SplitConnectedScans` skips the redundant weld copy inside canonical diagnosis.
7. Local per-call revision-keyed `treeCache` (keyed by exact position/index backing slices and lengths) reuses immutable BVHs across `Validate`, `ValidateDetail` and `CompareOccupancy` for the same geometry; mutable unfold state still builds its own tree. Final independent `seamPairs`/`sourceVerify` remain independent (final trial-tree cache was removed after profiling showed it raised peak RSS by ~60 MB for ~0.12 s).

Final Benchy probe counters (profiling enabled): `make_tree=16`, `tree_cache_hits=4`, `seam_near_plane_rejected=1522717`, `tri_tri_dist=489518`, `orient3d_rat=36200` (remaining exact API calls), `seam_check=29413139`, 3 diagnoses / 2 verifies / 4 ValidateDetail preserved, 12 simplify rounds unchanged. Output STL hash unchanged: `f5783dee9563d01d42085f0c89f39bbfcabca99f823ac6bb0966b4ae285adde0`.

### CLI benchmarks (same machine, `/usr/bin/time -v`, sequential; frozen inputs)

Commands:
- Benchy full: `pack -source-detail -in <3DBenchy> -relative-goal .00277 -target 30000 -detail 25000`
- Benchy skip: same with `-skip-source-unfold`
- Clean closed holdout `bananas`: `pack -source-detail -in <bananas> -relative-goal .00277 -target 14060 -detail 25000`
- Standalone repair: `source -unfold -in <3DBenchy> -detail 25000`

| run | baseline wall s (3 runs) | stage1 wall s (3 runs) | delta | baseline RSS median MB | stage1 RSS median MB |
|---|---:|---:|---:|---:|---:|
| Benchy full (repair+reduce) | 24.50, 24.58, 24.59 | 14.45, 14.46, 14.57 | -41.2% | 304 | 317 |
| Benchy skip-unfold (direct) | 3.73, 3.74, 3.75 | 3.25, 3.25, 3.26 | -13.1% | 261 | 256 |
| bananas clean closed | 1.48, 1.49, 1.54 | 1.30, 1.31, 1.37 | -12.1% | 66 | 69 |
| standalone source-unfold | 16.03, 16.03, 16.17 | 10.42, 10.46, 10.50 | -34.7% | 234 | 238 |

All 3-run STL hashes are bit-identical between baseline and stage1:
Benchy full `f5783dee...285adde0`, Benchy skip `cba7a129...9d6547d`,
standalone repair `eb5b8052...82a6e93`, bananas `f236840f...302c95`.
Reports differ only in timing fields; semantic fields/messages match.

Independent QA (existing `qa` binary, written STL bytes, raw 3DBenchy reference):
- optimized full output: `outputValid=true`, fit/axis pass, source->output P95 `0.00920718`, reverse P95 `0.00933268`, high-curvature P95 `0.03829447`, goal `0.18064084`; matches baseline QA values.
- optimized skip output: `outputValid=true`, source->output P95 `0.00920208`.
- `go test ./...` pass, `go vet ./...` pass; commands and statuses recorded in each commit phase.

### Stage 1 not done / blockers
- Exact `seamSide` fallback still allocates via remaining `big.Rat` uses in edge-plane chord helpers (`seamTriPlaneCoordRatEndpoints`); not replaced because they need exact rational coordinates, not only sign.
- Final independent trial-tree cache intentionally not shared to keep RSS neutral; rebuilding the audit BVH costs ~0.12 s.
- Bounded local shortest-path search (bounded nonnegative graph/hops) was not needed for Benchy's unfold because all 363 initial conflicts were inside the existing two-hop neighborhood; no Dijkstra path was added.

## Stage 2 — opt-in analytic optimal 3D QEM placement

Implemented (commit following stage 1): `-source-optimal-qem` / `BuildOptions.SourceOptimalQEM`
only changes source-detail simplification; default `false` path is bit-identical to stage 1
(verified Benchy skip hash `cba7a129...`).

- `solver/qem_optimal.go`: deterministic Jacobi eigendecomposition of the symmetric 3x3
  quadric matrix, scale-relative rank threshold (`1e-10 * maxEigenvalue`), rank-aware
  minimum point (range solve plus nullspace projection anchored at edge midpoint), and
  trust-region clamp to `0.75 * edgeLength` around the midpoint. Rank-deficient
  plane/crease/corner configurations stay on their allowed minimizer manifold; boundary
  edges keep the old locked-endpoint path.
- Candidate generation tries the analytic point only when it is finite, non-worse than
  the old endpoint/midpoint candidate and within the collapse error threshold; otherwise
  falls back to the old placement. The existing per-collapse link/common-check, normal
  `MinDot` guard and degenerate guard are re-evaluated on the chosen point; if the optimal
  point fails them the stored feasible endpoint/midpoint alternative is tried before
  discarding the edge. Collision handling remains the established post-reduction local
  untangle plus exact final `seamPairs`/independent validation (no per-collapse collision
  tree was added).
- `SimplifyPlacementStats` reports computed/used/fallback/alternative counts and measured
  absolute + edge-relative displacement in the source-detail report (`SourcePlacement`,
  omitted by default).
- `go test` additions: rank tests for plane/line/corner/zero quadrics, trust clamp,
  eigenpair residual/determinism, planar-grid collapse, and source-detail opt-in
  determinism/topology/quality gate.

Benchy measurements (CLI, same flags):
| run | wall s | RSS MB | tris | QA fwd P95 | QA rev P95 | QA high P95 | volume delta |
|---|---:|---:|---:|---:|---:|---:|---:|
| default full (stage1) | 14.45-14.57 | ~317 | 30000 | 0.009207 | 0.009333 | 0.038294 | -1.759 mm3 |
| optimal full | 15.34 | 420 | 30000 | 0.003035 | 0.003064 | 0.020118 | +0.107 mm3 |
| default skip | 3.25-3.26 | ~256 | 30000 | 0.009202 | 0.009410 | 0.038294 | -1.759 |
| optimal skip | 4.38 | 208 | 30000 | 0.003035 | 0.003146 | 0.020118 | +0.107 |

QA validity: optimal full and skip both `outputValid=true`, fit/axis pass. Benchy placement
stats (full): computed 1 879 248 candidates, optimal used 97 075 collapses, generation
fallback 109 495, 366 normal-guard alternative fallbacks, max absolute displacement 33.35
normalized units, max relative-to-edge displacement 1.25. Opt-in cost is ~6% on full
repair+reduce and ~35% on direct skip (eigen solve per edge); it is not enabled by default.

Diverse holdout subset (matched requested target T30, actual counts):
- LowPoly_Trenchy 79 964 -> 23 988 (goal 23 989), default QA valid P95 .025921 / high .017017;
  optimal QA valid P95 .017288 / high .012516 (3.56 -> 3.85 s), both geometry-passed.
- simple-gear-wheel 3 072 -> 920 (goal 921), QA valid both; P95 ~3e-16 both, high
  0.000332 -> 0.000434 (0.18 -> 0.19 s).
- planter_pot_clay 3 080 -> 2 676 default / 2 398 optimal (goal 924, guard-limited
  overshoot on both; QA valid, geometry-passed), P95 1.83e-5 -> 3.03e-5 (0.15 -> 0.16 s).
- bananas 46 868 -> 14 060: both default and optimal QA `outputValid=false` due to 1119 vs
  1099 shell-pair cross-component crossings in the 9-shell output (baseline issue retained,
  not hidden); error P95 improved 0.040806 -> 0.026328, high 0.036672 -> 0.023436 (1.37 -> 1.52 s).
- Tests: `go test ./...` and `go vet ./...` pass.

## Stage 3 — opt-in persistent min-heap incremental simplifier

Implemented `-source-heap-simplify` / `BuildOptions.SourceHeapSimplify` in
`solver/simplify_heap.go`; default `false` still calls legacy `Simplify` and all
default hashes are unchanged. Unsupported legacy modes (explicit planar regions,
planar-only/post, boundary-error mode) fall back to `Simplify` and report
`SourceHeap.Fallback=true` rather than silently changing semantics.

Mechanism:
- Persistent binary min-heap with deterministic key `(error, a, b, serial)`.
- Candidates carry endpoint generation stamps; every accepted collapse bumps
  generations for all vertices of affected/removed faces, old heap entries are
  lazily discarded on pop, and stale entries are also removed by bounded heap
  compaction (`len(heap) > max(4096, 6*activeFaces)`), counting cleanup passes.
- Incremental local adjacency: exact edge-face incidence map, lazily filtered
  per-vertex face lists with periodic compaction, local face/key updates,
  topology duplicate-face and link/opposite-vertex checks before mutation,
  local normal-guard re-check with fallback candidate point, and candidate
  refresh only for edges of affected faces. Reuses state buffers across the run.
- No per-collapse global collision tree was added: source-detail keeps the
  established post-reduction local untangle and independent exact final audit.
- Stats: computed/used/fallback/alternative optimal placements plus pushes,
  pops, stale discards, guard rejects, accepted collapses, cleanup passes/removed,
  heap peak/final size, generation count.

Benchy (`-source-detail -target 30000 -detail 25000 -relative-goal .00277`):
| mode | wall s | user s | RSS MB | QA valid | QA fwd P95 | QA high P95 | volume delta |
|---|---:|---:|---:|---|---:|---:|---:|
| skip legacy (stage1) | 3.25 | 3.0 | 256 | true | 0.009202 | 0.038294 | -1.759 |
| skip heap (legacy placement) | 5.35 | 5.20 | 431 | true | 0.003493 | 0.002381 | -2.484 |
| full legacy (stage1) | 14.45 | 14.26 | 317 | true | 0.009207 | 0.038294 | -1.759 |
| full heap | 16.21 | 16.16 | 468 | true | 0.003495 | 0.003967 | -2.484 |
| full heap + optimal | 17.69 | 17.50 | 483 | true | 0.001446 | 0.001052 | -0.675 |

Heap stats (skip heap): initial 225 154 tris / 321 838 candidates, 1 646 841
pushes, 1 027 773 pops, 923 274 stale discards, 6 922 guard rejects, 97 577
accepted collapses, 1 cleanup pass removing 493 935 entries, peak heap 630 392,
final heap 125 133, generation 888 594. Heap + optimal skip/full quality is
stronger than either option alone, at higher memory/time cost because Go maps
and lazy per-vertex slices dominate; recorded as an opt-in experimental tool,
not a default speed replacement.

Diverse subset heap+optimal QA:
- LowPoly_Trenchy 79 964 -> 23 988 (goal 23 989), valid, P95 .005084 / high
  .007055 vs legacy .025921 / .017017 (4.63 s).
- simple-gear-wheel valid, P95 ~2.6e-16 / high 1.2e-16, 920 tris (0.19 s).
- planter_pot_clay valid, 2 484 tris overshoot vs goal 924 (guard-limited),
  P95 2.50e-5 (0.15 s).
- bananas 14 060 tris, still QA invalid from the same multi-shell component
  crossings (shell-pair crossings remain; not hidden), P95 .014734 / high .024067
  vs legacy .040806 / .036672 (1.71 s).
- `go test ./...` and `go vet ./...` pass.

## Stage 4 — opt-in region-based planar fast path

Implemented two opt-in flags, both default `false` (default hashes still bit-identical
to baseline): `-source-planar-regions` / `BuildOptions.SourcePlanarRegions` for the
exact-coplanar mode, and `-source-planar-near` (with `-source-planar-regions`) /
`SourcePlanarNear` for the separate tolerance-bounded mode. `solver/planar_regions.go`
and `solver/planar_near.go` run before source-detail QEM; report stats appear in
`SourcePlanar` only when enabled.

Exact mode (`SimplifyPlanarExact`):
- Edge-connected exact coplanar components are found with exact dyadic orientation
  (`orient3dExactSignDyadic == 0`) and same-orientation normal check. Degenerate faces,
  non-manifold patch interiors, inconsistent loop degrees, or ambiguous patches are kept
  unchanged with rejection counters.
- Boundary loops are extracted deterministically; boundary vertices shared with any
  outside face (adjacent non-coplanar curved region, non-manifold neighbor, other shell)
  are locked. Unlocked free-boundary collinear vertices are simplified with exact dyadic
  2D orientation and exact between checks, anchored at a locked vertex or deterministic
  minimum id (no tolerance).
- Outer loop plus holes are triangulated with the repository's existing constrained
  cap triangulator (no Steiner points, loop direction normalization, ear clipping with
  visibility bridges, internal-edge/boundary-edge/hole/orientation coverage checks);
  replacement also independently verifies 3D winding against the patch normal, face area
  equality, non-degenerate cross norm under the output topology predicate, duplicate
  face-key avoidance, new internal-edge manifoldness and original boundary-edge direction.
  Patches are replaced only if triangle count strictly decreases. Input patch coverage and
  hole/island separation are verified; shared chains are processed once per connected
  patch.
- Because verified boundary chain simplification can reduce boundary edge count while
  preserving boundary loop count, Euler, components, manifoldness and crossings, the
  opt-in source-detail topology gate accepts equal boundary-loop counts (old edge-count
  gate and all default behavior remain unchanged when the flag is off).

Near mode (`SimplifyPlanarNear(mesh, band)`):
- Separate tolerance-bounded mode: components grow from a deterministic seed plane only
  when neighbor normals agree (`dot >= 0.995`) and all vertices stay within `band`;
  fitted-plane deviation is rechecked for the whole component.
- Boundary loops use hard-admissible bidirectional chords (skipped points must lie within
  `band` of chord, chord midpoints must stay in the material region or boundary, proper
  crossings with original boundary edges are rejected) and a deterministic anchored DAG
  shortest-path DP minimizing segment count. The cyclic loop is anchored at a locked
  vertex or the deterministic minimum-id vertex; it does not consider all cyclic starts
  and is not claimed as a global cyclic optimum. Loops above an explicit experimental
  limit (1024 boundary vertices) leave the whole patch unchanged rather than pruning
  chords heuristically.
- Every candidate replacement is independently validated in both directions against all
  original patch vertices/centroids and new-triangle samples within `band`, plus local
  edge/non-manifold/duplicate/winding/orientation checks, before the original faces are
  discarded. No global geometry gate is relaxed; final independent source/reverse samples,
  axes, volume/topology and exact written-output audits remain unchanged.

Synthetic regressions (`solver/planar_regions_test.go`, `cmd/deshimator/planar_test.go`):
- Dense 8x8 planar plate: 128 -> 2 triangles, exact area 64, boundary 4, manifold output.
- Dense plate with 2x2 hole: holed 8x8 grid (120 triangles in CLI JSON test) -> 8
  triangles (minimum for 4 outer + 4 hole corner vertices), Euler 0, boundary 8, exact
  area 60; CLI `-source-planar-regions` confirms `GeometryPassed=true`, `SourcePlanar`
  mode exact, holes 1, 8 output triangles.
- Three-hole plate, narrow 1-cell slot hole, coplanar 2x2 island inside a hole (disjoint
  component, no crossings/contacts via exact `seamPairs`), disjoint shells, transformed/
  scaled/vertex-permuted exact plane, shared curved-border wall (locked boundary vertices
  preserved, no T-junction/non-manifold/duplicate), sculpted paraboloid untouched.
- Near mode: rotated/translated noisy plane with band .01 reduces 72 -> 6 triangles with
  MaxChordError <= band, strict topology clean; too-small band leaves it unchanged; curved
  paraboloid rejected unchanged; CLI near test confirms `GeometryPassed=true` and reduction.
- Default `-source-detail` CLI test confirms no `SourcePlanar` field and unchanged
  behavior when flags are absent.

Benchy opt-in measurements (same flags, exact stage4 binary):
| mode | wall s | RSS MB | source tris | output tris | QA valid | QA fwd P95 | QA high P95 |
|---|---:|---:|---:|---:|---|---:|---:|
| default full (stage1) | 14.45-14.57 | 317 | 225154 | 30000 | true | 0.009207 | 0.038294 |
| exact planar full | 15.17 | 367 | 225040 | 30000 | true | 0.009688 | 0.038294 |
| near planar full | 15.82 | 373 | 204312 | 30000 | true | 0.011206 | 0.037580 |
| default skip | 3.25-3.26 | 256 | 225154 | 30000 | true | 0.009202 | 0.038294 |
| exact planar skip | 3.83 | 311 | 225040 | 30000 | true | 0.009676 | 0.063823 |
| exact planar + optimal skip | ~4.4 | - | 225040 | 30000 | (geometry passed) | 0.003056 | 0.033529 |

Benchy exact stats: 5 601 components with >=2 coplanar faces, 17 919 coplanar faces,
only 6 replaced components (114 base triangles removed; 8 holes), 5 595 rejected (mostly
already minimal 2-face components, 3 triangulation rejections). Benchy near stats:
29 994 seed components, 4 429 replaced (204 312 base tris after pass), max plane error
0.009996 and max chord error 0.010000 within band .01, 20 183 rejected by validation.
QA validity: both opt-in Benchy outputs `outputValid=true`, fit/axis pass; exact volume
delta -1.571 vs default -1.759, near volume delta -3.534; exact/near are slightly worse
in surface P95 and slower on Benchy because Benchy has few reducible planar components and
the pass itself costs ~0.5 s. They are opt-in experiments, not default recommendations;
synthetic dense planar plates show the intended large reduction. Final
`go test ./...` and `go vet ./...` pass.

### Not verified / remaining work
- Unfold neighbor queries still use the static unchanged-triangle BVH plus the conservative
  full changed-face list scan for every try; no secondary changed-triangle BVH/swept-AABB
  refit was added (correct, but not a maximal incremental traversal improvement).
- The stage1 BVH cache key uses exact position/index backing slices and lengths, so equal
  geometry in freshly copied arrays is not deduplicated across copies; no content-hash
  cache was added to avoid hashing/aliasing cost and stale-mutation risk.
- Full 34-model frozen cohort was not re-run with the opt-in stage 2/3/4 flags; only
  Benchy plus a diverse subset (bananas, planter_pot_clay, LowPoly_Trenchy,
  simple-gear-wheel) and synthetic CLI/solver regressions were exercised.
- Near-planar boundary DP was not benchmarked on a large curved/trim text relief mesh
  other than Benchy; its >1024-boundary-loop skip and anchored-start (non-global cyclic)
  behavior are explicit limits.
- Per-collapse global collision trees were not added to stage 2/3; collision/intersection
  protection continues via existing post-reduction local untangle/repair and final
  independent exact seam/validation audits.
- Standalone `source -unfold` remains on the stage1 fast path; stage 2/3/4 optimizations
  affect source-detail reduction only.

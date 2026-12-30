# Deterministic feature-graph route extraction and compact 3D guide fitting

Branch: `dsh/feature-routes`. This is **guides-only, source-derived geometry**.
It does not claim CAD operation intent (holes/fillets/extrusions), solid
validity, whole-model reconstruction, or a DSH curve-field / sign-witness
claim. The output scope is also recorded in every JSON report as
`output_scope = guides_only_source_derived_no_cad_intent_no_whole_model_reconstruction_no_dsh_curve_field`.

The existing exact decision prototype (`solver/feature_routing.go`,
`cmd/feature-route`, `research/holdouts/feature-routing/*`) was not modified.
This work adds the actionable extraction/fitting stage and keeps the
`1008/1008` frozen decision result intact.

## New files

- `solver/feature_routes.go`: sparse strong-feature graph and multi-scale
  curvature/plane-transition evidence; sharp/boundary/transition chains and
  closed loops; junction/kink splitting; smooth curvature-line extraction on
  feature-free components; bounded directional A* candidate joins with
  alternative paths; rejection profiling and stage timings.
- `solver/guide_fit.go`: deterministic line, circular arc/circle, clamped
  cubic B-spline (endpoint-tangent-constrained) and periodic closed spline
  fitting; curve-to-route Hausdorff guard; source-surface residuals, held-out
  route-sample residuals, two-way contour distances, endpoint tangents,
  source-triangle attachment, compact control/segment/byte accounting.
- `solver/feature_routes_test.go`: fixture extraction tests, deterministic
  serialization test, primitive/spline fitting tests.
- `cmd/feature-guides/main.go`: new CLI. `-profile` includes wall-clock
  timing fields; without `-profile`, timing fields are zeroed/omitted so
  geometry output is byte-identical across runs. `-queries` optionally also
  runs the existing decision benchmark.
- `research/holdouts/feature-routes/gen_guides.py`: independent stdlib-only
  analytic fixture and ground-truth generator.
- `research/holdouts/feature-routes/validate_routes.py`: stdlib-only
  validator for synthetic ground truth, CC0 references, decision regression,
  and deterministic-output hashes.
- `research/holdouts/feature-routes/fixtures/`: 10 binary STL fixtures and
  10 ground-truth JSON files plus `manifest.json` (base and combined
  `rot37_scale_trans` variants for each shape).
- `research/holdouts/feature-routes/validation.json`: machine-readable
  results, SHA256s, rejection counts, timings, and raw-report paths.
- `research/holdouts/feature-routes/raw/`: full CLI JSON reports
  (`raw/guides/*.json`) and `raw/decision_available.jsonl`.

## Method summary

1. **Feature graph.** Exact welded mesh adjacency; shared-edge dihedral
   (`>20°` crease), boundary edges, plane/curved transitions from a
   face-local shape operator, and Gaussian-curvature regime transitions
   (developable vs doubly curved) gated to feature-bearing mesh components
   and backed by depth-1/depth-2 normal-covariance multi-scale proxies.
   Every feature step is an actual shared mesh edge; no proximity edge is
   ever added.
2. **Chains/loops and junctions.** Degree-1 endpoints, degree-2 smooth
   continuations, and degree-`>2` junctions are distinguished. Sections are
   split at junctions and at sharp interior turns (`>45°`); smooth degree-2
   runs stay together; loops are detected. Smooth curvature-line tracing
   seeds at local principal-curvature extrema and traces both principal
   directions on feature-free mesh components (e.g. the torus), with
   deterministic vertex-key deduplication.
3. **Bounded directional routing.** Deterministic anchor pairs (48 by
   default) are routed on the connected feature graph with A* using length +
   evidence weight + turn/continuation penalties, Euclidean admissible
   heuristic, fixed budgets `1.35×`/`2.0×` chord (same calibration style as
   the decision prototype, no per-model tuning), and an alternative route
   found by banning the primary middle edge. Candidate joins are rejected
   before fitting by component, lower bound, budget, explicit fold/gap
   checks (near anchors on opposite-facing sheets; every step must be a
   real feature edge of bounded length; no interior junction merge), and
   evidence/smoothness gates. Rejection counts are reported by cause.
   Join construction is deliberately strict; on the tested fixtures and CC0
   references no sampled join passed all gates (`join_accepted = 0`), while
   148 alternative paths were evaluated on synthetic fixtures. The routing
   stage is therefore an evidence/rejection profiler, not a source of extra
   guides in these runs.
4. **Guide fitting.** Routes are fitted as `line`, `arc`, `circle`, or
   `spline` (clamped cubic B-spline with endpoint tangents kept, or periodic
   cubic B-spline for closed non-circular loops). Spline candidate control
   counts are selected with both route-point residual and symmetric
   curve-to-route Hausdorff guards to prevent overfitting oscillation.
   Residuals are measured in source units and normalized by source bbox
   diagonal: fitted samples to source triangles attached to the nearest
   route vertex (`on_surface_*`), held-out route samples to fitted guide
   (`held_out_*`), and symmetric guide/route contour distances
   (`two_way_*`). Compactness is serialized control/primitive bytes plus
   control points and segments.

Fixed generic defaults (no per-model tuning): crease `20°`, kink split `45°`,
minimum guide length `1.5%` of normalized bbox diagonal, planar local
curvature threshold `0.006`, Gaussian transition threshold `0.0005`
(normalized coordinates where max bbox side is 100), smooth seed cap 256,
candidate joins 48, guide cap 192.

## Exact commands

Run from repository root:

```bash
python3 research/holdouts/feature-routes/gen_guides.py
TMPDIR=/tmp TMP=/tmp TEMP=/tmp GOCACHE=/tmp/gocache GOPATH=/tmp/gopath \
  go test ./solver ./cmd/... -count=1

TMPDIR=/tmp TMP=/tmp TEMP=/tmp GOCACHE=/tmp/gocache GOPATH=/tmp/gopath \
  go run ./cmd/feature-guides -in research/holdouts/feature-routes/fixtures/rounded_box__base.stl
TMPDIR=/tmp TMP=/tmp TEMP=/tmp GOCACHE=/tmp/gocache GOPATH=/tmp/gopath \
  go run ./cmd/feature-guides -in /mnt/allflash/deshimator-qa/inputs/cc0/ceramic-pot.stl -profile

TMPDIR=/tmp TMP=/tmp TEMP=/tmp GOCACHE=/tmp/gocache GOPATH=/tmp/gopath \
  python3 research/holdouts/feature-routes/validate_routes.py \
  --out research/holdouts/feature-routes/validation.json
```

In this session the writable-temp variables were needed because the default
`TMPDIR` pointed at a read-only scratch path; normal hosts can run the plain
commands. Deterministic geometry check: run `feature-guides -in <fixture>`
(without `-profile`) twice and compare bytes; `validation.json` records
identical SHA256 pairs for all 10 fixtures plus CC0 `ceramic-pot.stl`
(11/11 byte-identical). Fixture generation is deterministic and reruns
produce identical STL/JSON hashes.

`go test ./solver ./cmd/... -count=1` passed (`ok deshimator/solver 29.493s`;
all `cmd/...` packages passed/no test files). `go vet ./solver ./cmd/feature-guides`
passed with no output.

## Synthetic analytic-ground-truth results

All 8 analytic models (4 shapes × base + `rot37_scale_trans`) achieved
micro/macro precision = recall = F1 = **1.000**, with 208/208 ground-truth
guides matched and 208/208 extracted guides matched, zero unmatched
extracted, zero unmatched GT, and zero spurious short chains. Coverage at
0.5% and 1% of source bbox diagonal is 1.000 for every model.

| Fixture | guides | kinds | precision/recall | coverage (0.5% / 1%) | max dev frac | median dev frac | compact bytes | controls | segments |
|---|---:|---|---|---|---:|---:|---:|---:|---:|
| rounded_box base | 48 | 24 line / 24 arc | 1 / 1 | 1 / 1 | 0.000087 | 0.000033 | 11,628 | 120 | 48 |
| rounded_box rot37_scale_trans | 48 | 24 line / 24 arc | 1 / 1 | 1 / 1 | 0.000063 | 0.000023 | 12,995 | 120 | 48 |
| cylinder base | 4 | 2 line / 2 arc | 1 / 1 | 1 / 1 | 0 | 0 | 908 | 10 | 4 |
| cylinder rot37_scale_trans | 4 | 2 line / 2 arc | 1 / 1 | 1 / 1 | 0 | 0 | 1,074 | 10 | 4 |
| torus base | 50 | 50 closed circles | 1 / 1 | 1 / 1 | 0.000748 | 0 | 15,477 | 100 | 50 |
| torus rot37_scale_trans | 50 | 50 closed circles | 1 / 1 | 1 / 1 | 0.000730 | 0 | 16,152 | 100 | 50 |
| gear base | 2 | 2 closed splines | 1 / 1 | 1 / 1 | 0.003543 | 0.000544 | 5,825 | 96 | 96 |
| gear rot37_scale_trans | 2 | 2 closed splines | 1 / 1 | 1 / 1 | 0.003173 | 0.000487 | 5,665 | 96 | 96 |
| **analytic total** | **208** | | **1 / 1** | **1 / 1** | **0.003543** | **0.000136 mean** | **69,724** | **652** | **396** |

- Endpoint accuracy (matched open guides: 48 rounded-box lines/arcs per
  variant, 4 cylinder lines/arcs per variant): median error fraction
  `≤2e-8`, max `2.44e-8` of source diagonal.
- Endpoint tangent error: median max across models `1.406°` (rounded-box
  circular arcs: fitted circle tangent vs ground-truth 16-sample polyline
  chord tangent); max `2.813°`; cylinder lines/arcs `0°`.
- Closed circles (torus): center error median `0` (rotated `1e-8` fraction),
  radius error `0`; deviation `≤0.00075` of diagonal.
- Gear spline outlines: max deviation `0.00354` of diagonal, median
  `≤0.00055`; `48` controls/segments per closed outline, `5,665–5,825` bytes
  for both outlines.
- Fold fixture (`close_folds`, two disconnected thin boxes separated by a
  small gap, base and transformed): 24 line guides each (12 per box), 0
  cross-component guides, **0 fold-bridge false positives**. Candidate joins
  rejected by component = 6 per variant, fold/gap = 42 per variant, accepted
  = 0.

### Cheap vs expensive stage profile (synthetic, host wall-clock ms)

Timings vary run to run; the validation JSON contains the exact raw run used
for the summary. Representative per-model stage breakdown:

| Fixture | input check | route graph | chain prep | evidence | section | smooth | routing | **fit** | total |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| rounded_box base | 2.85 | 1.48 | 0.00 | 12.84 | 0.09 | 2.01 | 0.63 | 14.99 | 34.93 |
| cylinder base | 0.38 | 0.23 | 0.01 | 1.58 | 0.04 | 0.34 | 0.14 | 3.72 | 6.44 |
| torus base | 1.43 | 1.43 | 0.01 | 7.79 | 0.00 | 5.17 | 0.00 | 62.97 | 78.83 |
| gear base | 2.63 | 1.54 | 0.03 | 12.51 | 0.26 | 2.17 | 0.96 | 472.79 | 492.91 |
| close_folds base | 0.03 | 0.01 | 0.00 | 0.13 | 0.02 | 0.03 | 0.03 | 0.27 | 0.54 |

Candidate sections/joins rejected before fitting (aggregate over all 10
synthetic fixtures, including both fold-check fixtures): short sections 0,
evidence sections 0, smooth lines rejected 0, guides truncated 0; candidate
joins 384 total: component 40, lower bound 0, budget 36, fold/gap 105,
evidence/continuation 45, duplicate 158, accepted 0; alternative routes
evaluated 148, alternative accepted 0.

### CC0 fixed references (read-only; SHA256 recorded)

Inputs evaluated: all 14 files present in
`/mnt/allflash/deshimator-qa/inputs/cc0/*.stl` (11) and
`/mnt/allflash/deshimator-qa/inputs/cc0_transformed/*.stl` (3); SHA256s are
in `validation.json` and each raw report. No human scans/private data and no
model-specific tuning or hard-coded coordinates.

- Supported: 10 models; rejected 4 by the pre-existing local manifold gate
  (`nonmanifold_or_ambiguous_vertex_graph`: `3DBenchy`, `3DTrenchy`,
  `LowPoly_Trenchy`, `3DBenchy_rot37_scale_trans`).
- Total extracted guides on supported models: **1,670** (guide cap 192 per
  model; 4,532 candidate sections were truncated by that fixed cap and
  7,806 short sections were rejected before fitting). Total compact bytes
  `441,039`, control points `5,367`.
- Residuals over all extracted CC0 guides (fraction of source bbox
  diagonal): median of per-model max residual fraction **0.00403**, worst
  model max **0.00780**; median `on_surface_max` fraction of per-model max
  `0.00174`; median `two_way_max` fraction of per-model max `0.00403`.
- Candidate join rejection totals on supported CC0 models: component 266,
  lower bound 0, budget 140, fold/gap 9, evidence/continuation 51, duplicate
  14, accepted 0.
- Stage timing medians on supported CC0 models: evidence 16.6 ms, fit
  124.1 ms, total 149.7 ms (range: `bananas` ~0.59 s and transformed
  `bananas` ~0.68 s; `simple-gear-wheel` 53.5 ms; `ceramic-pot` 149.3 ms).
- Highlighted references:
  - `simple-gear-wheel` SHA256
    `59e3ef9b9754ad22822b6d8026f1efe456d5ffd4039e176faa58dcec63241150`:
    192 guides (190 line/plane_transition + 2 circle/curvature_transition),
    compact 32,485 bytes, residual max fraction `0.000222`, total 53.5 ms.
  - `ceramic-pot` SHA256
    `bb73367b52c744e11c66b7e3432db8d56c71bdbf41fbecb4fd2461d892525327`:
    138 guides (71 lines, 34 arcs, 13 circles, 20 splines; mixed
    crease/plane/curvature sources), compact 37,967 bytes, residual max
    fraction `0.00405`, total 149.3 ms.
  - `ceramic-pot_rot37_scale_trans` SHA256
    `a8cd085bbfc07a8484d42972f119d264228f4f242b3eba665797086f6cdbf353`:
    152 guides (89 lines, 31 arcs, 15 circles, 17 splines), compact 38,124
    bytes, residual max fraction `0.00400`, total 144.2 ms. Guide counts and
    source categories are similar but **not identical** under float32
    rotation/scale/translation because feature thresholds are not perfectly
    transform-invariant; reported honestly rather than smoothed.

## Decision-branch regression profile

`feature_routing.go` was not changed. The frozen 25-ref file
`research/holdouts/feature-routing/results.jsonl` remains **1008 queries /
0 mismatches** (landmark-0 arm), and its earlier recorded query speedup
(6.94×) is unchanged. On this host the five `standard-*` reference inputs are
not present under `/mnt/allflash/deshimator-qa/inputs`; the other 20 fixed
refs (11 CC0 + 3 transformed + 6 synthetic) were re-run with
`feature-route -queries 48 -landmarks 0`:

| Metric (available 20 fixed refs) | Value |
|---|---:|
| Supported models / queries | 16 / 768 |
| Exact decision mismatches | **0** |
| Feasible / component rejected / strong accepted / bounded accepted | 323 / 76 / 306 / 17 |
| Full Dijkstra popped nodes | 322,168 |
| Decision branch popped nodes | 27,996 (−91.31%) |
| Full Dijkstra query ms | 57.31 |
| Branch query ms | 5.46 (**10.50× query-only**) |
| Common input-check + graph prep ms | 168.05 |
| Full pipeline inc. common prep: baseline / branch ms | 225.36 / 173.51 (**1.30×**) |
| Median per-model median query latency | 6.63 → 0.48 µs |
| Median per-model P95 query latency | 183.4 → 16.7 µs |

The query-only speedup is not extrapolated to the full pipeline or to other
batch sizes; common input/graph preparation dominates this batch. The
original frozen 25-ref report already explains the same amortization caveat.

## Limits and non-claims

- Guides only; no CAD operation intent (holes/fillets/extrusions), no
  solid-validity or whole-model reconstruction claim, no DSH curve-field or
  sign-witness claim.
- Inputs must pass the existing local manifold/fan/winding gate; 4 of the 14
  CC0 files are rejected exactly as in the decision prototype.
- Thresholds are fixed geometry-normalized defaults, not per-model tuned.
  Gaussian curvature-regime transitions are evaluated only on components
  that already contain a plane-transition edge; curved-to-curved seams on
  components with no planar transition can be missed. Smooth curvature-line
  tracing runs only on components with no strong/transition feature edges.
- Candidate joins are strictly gated (no interior junction merge, no
  proximity bridge, opposite-normal fold check); none were accepted on these
  fixtures/references. Alternative routes were evaluated (148 on synthetic),
  none selected.
- CC0 has no analytic ground truth; CC0 metrics are source-derived residuals
  and compactness. The fixed 192-guide cap truncates many candidate sections
  on organic CC0 models.
- The fold fixture covers two disconnected close parallel sheets; the code
  also rejects opposite-normal steps/short proximity conflicts inside a
  connected component, but this is not a proof for every possible folded
  mesh.
- Timings are wall-clock host measurements and vary between runs; geometry
  output without `-profile` is deterministic and was verified byte-identical
  across two runs for all 10 fixtures plus CC0 `ceramic-pot.stl` in
  `validation.json`.

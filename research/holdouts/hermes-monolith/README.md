# Independent Monolith/Hermes QA: 67ad027 snapshot

The external tester's original 11-model report at fac8ba2 is now available with all eleven raw report hashes verified against its source manifest. Each source entry records a CC0 repository, commit, path, source SHA-256, original triangle count, and bounds. No original model meshes are included. Benchmark scripts use DESHIMATOR_QA_ROOT and a separate location for downloaded models.

The raw 67ad027 matrix and independent evaluator have completed all 80 input/mode/goal combinations. The matrix contains 11 original CC0 files, 3 variants and 6 synthetic fixtures.

| Relative goal | Mode | Geometry pass | Budget met | Strict accepted | Bounds pass |
|---|---|---:|---:|---:|---:|
|0.00277|Source-free curve field|1/20|6/20|0/20|2/20|
|0.0003615|Source-free curve field|0/20|5/20|0/20|0/20|
|0.00277|Source-detail STL only|16/20|7/20|3/20|20/20|
|0.0003615|Source-detail STL only|7/20|7/20|0/20|19/20|

Strict accepted source-detail models at the looser goal: 3DBenchy, LowPoly_Trenchy, simple-gear-wheel. Benchy source is topologically defective and uses the cleaned-reference surface path; source-detail is **not** an editable source-free reconstruction and volume is inapplicable for invalid source. Bounds alone fail 38/40 source-free cases. Applicable exact-volume comparisons: source-free 10/40 (one fails at the tighter target), source-detail 26/40 (all pass); inapplicability is not a pass. Independent object-space bounding min/max/span calculation agrees with the reported dimension gate within 0.0000270 source units, accounting for rounded independent results. Independent signed-volume values are likewise consistent with the report at available printed precision.

All 40 source-free replays are byte-identical (SHA-256 matches), completing the independent replay audit. Separately 21 independent clean extrusion fixture variants all geometry-pass (zero strict 30%-budget pass, as expected for minimal boxes and conservative annular tessellation), all 21 emitted STL/replay SHA-256 match. Chamfered, stepped, drafted, hollow, and open shape falsification tests all declined analytic extrusion as expected. These are results from 67ad027's standalone extrusion prototype; The normal CLI structural integration from 8c3483e was independently rerun at d8fbcb7: all 21 generated variants chose analytic-extrusion, passed geometry and reproduced byte-identical STL (SHA-256 manifest below), while all five falsification controls declined structural reconstruction and their fallback curve fields failed geometry. Zero of 21 structural fixtures meet the strict reduction budget; this is not yet a general simplification win. See runs/d8fbcb7/auto-structural for reports and hashes.

Raw observations, source provenance, evaluation scripts, and all failed cases retained below. Prioritize structure-aware construction, independent bounds and local errors, and general through-hole handling. No general freeform success is claimed.

## Direct replay timing on Monolith (2026-12-29)

Pinned Go executable 67ad027, looser goal .00277, actual STL output to a temporary file: Benchy 30,000 triangles, 145.3 ms internal solve, 460 ms wall, peak RSS 56,628 KiB; synthetic thin sheet 534 triangles, 982.8 ms internal solve, 1.03 s wall, peak RSS 123,584 KiB. Both `cmp` byte-identical to their packed STL. The independent Python harness invokes the Go binary sequentially; it is not the mesh solver. Replay correctness does not imply geometric accuracy or acceptance.

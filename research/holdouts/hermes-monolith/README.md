# Independent Monolith/Hermes QA: 67ad027 snapshot

The external tester's original 11-model report at fac8ba2 is now available with all eleven raw report hashes verified against its source manifest. Each source entry records a CC0 repository, commit, path, source SHA-256, original triangle count, and bounds. No original model meshes are included. Benchmark scripts use DESHIMATOR_QA_ROOT and a separate location for downloaded models.

At the independent snapshot, raw 67ad027 matrix completed all 80 input/mode/goal combinations; evaluator had completed 61/80. Do not misrepresent the partial replay audit as a complete final result. The matrix contains 11 original CC0 files, 3 variants and 6 synthetic fixtures.

| Relative goal | Mode | Geometry pass | Budget met | Strict accepted | Bounds pass |
|---|---|---:|---:|---:|---:|
|0.00277|Source-free curve field|1/20|6/20|0/20|2/20|
|0.0003615|Source-free curve field|0/20|5/20|0/20|0/20|
|0.00277|Source-detail STL only|16/20|7/20|3/20|20/20|
|0.0003615|Source-detail STL only|7/20|7/20|0/20|19/20|

Strict accepted source-detail models at the looser goal: 3DBenchy, LowPoly_Trenchy, simple-gear-wheel. Benchy source is topologically defective and uses the cleaned-reference surface path; source-detail is **not** an editable source-free reconstruction and volume is inapplicable for invalid source. Bounds alone fail 38/40 source-free cases. Applicable exact-volume comparisons: source-free 10/40 (one fails at the tighter target), source-detail 26/40 (all pass); inapplicability is not a pass. Independent object-space bounding min/max/span calculation agrees with the reported dimension gate within 0.0000121 source units, accounting for rounded independent results. Independent signed-volume values are likewise consistent with the report at available printed precision.

The 61 completed independent evaluations include 21 source-free replays, all byte-identical; 19 remaining evaluations were in progress. Separately 21 independent clean extrusion fixture variants all geometry-pass (zero strict 30%-budget pass, as expected for minimal boxes and conservative annular tessellation), all 21 emitted STL/replay SHA-256 match. Chamfered, stepped, drafted, hollow, and open shape falsification tests all declined analytic extrusion as expected. These are results from 67ad027's standalone extrusion prototype; 8c3483e normal CLI structural integration has its own local 21-variant evidence, pending independent rerun.

Raw observations, source provenance, evaluation scripts, and all failed cases retained below. Prioritize structure-aware construction, independent bounds and local errors, and general through-hole handling. No general freeform success is claimed.

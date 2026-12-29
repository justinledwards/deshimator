# Frozen 106-ear held-out comparison

All 106 ears from the other 53 participants in the available 110-ear corpus (exclude the two pilot participants). Both algorithms receive the same crop derived using the previously measured per-ear frames. These were not the four development examples used to select the parameters; the original ear project previously processed the corpus, so this is a holdout relative to the four pilot fits, not a new independent anatomy corpus.

No error-based tuning during this test. Deshimator revision 5999fcb: target 3500, absolute goal .5 mm, four attempts, measured boundary trim, clean-source. AutoRemesher 1.2.0 native arm64 with adaptive density/anisotropy both enabled and stock edge/smooth parameters. Requested quads 2900/3200/3500, one count-only interpolation if closest is >50 triangles away, and 2500 if all exceed cap; select closest actual triangulated count to 3500, then report highest-under-cap sensitivity. All 406 candidates completed. Shared metric code in this directory uses the same original-coordinate frame and area-weighted forward/reverse distances, local maxima, curvature subset, dimension and topology checks. No error-based selection; no scan, per-participant metrics or output geometry in this public report.

| 106 matched-input pairs | AutoRemesher | Deshimator |
| --- | ---: | ---: |
| Mean actual triangles | 3488 | 3616 |
| Area P95 mm | .2417 | **.1093** |
| Reverse-area P95 mm | .2149 | **.1073** |
| High curvature P95 mm | .3315 | **.2071** |
| Worst local P95 mm | 3.5901 | **.2651** |
| Max axis bounds/span error mm | 1.3612 | **.2497** |
| Local + dimension gates .5 mm | 0/106 | 100/106 |
| Output topology defects or irregular/open-boundary mismatch | 55/106 | 14/106 |

Because Deshimator sometimes exceeded budget, report the controlled subset separately:

| 63 paired outputs within 175 triangles (5% of target) | AutoRemesher | Deshimator |
| --- | ---: | ---: |
| Mean actual triangles | 3520 | 3538 |
| Area P95 mm | .2318 | **.1086** |
| Reverse-area P95 mm | .2062 | **.1067** |
| High curvature P95 mm | .3101 | **.2066** |
| Worst local P95 mm | 3.5547 | **.2700** |
| Bounds error mm | 1.4014 | **.2602** |

Area, reverse, local, and bounds error lower on **106/106** full pairs and **63/63** matched-budget pairs. High-curvature error lower 105/106 and 62/63 respectively. AutoRemesher under-cap sensitivity (106 pairs, mean 3324 triangles) also passed zero local/bounds gates; average area P95 .2541 mm, local P95 3.6168 mm.

Deshimator native shared input handling: 106/106 reduced, source-free and byte-identical same-environment pack/unpack STL replay. 88/106 geometry pass; 46/106 strict accepted; 42 geometry-only budget misses; 15 fail both, 3 meet budget but fail geometry. Target misses have median overshoot **155 triangles**; maximum count 4260. Mean source triangles 53,170, mean output 3616 = 93.2% reduction. Native dimensions 105/106 pass; output topology defects still present on 14/106, requiring further work; raw reference defects are not silently ignored. The two tools serve different topology goals (AutoRemesher quad layout vs Deshimator triangulated geometry), so not a character-animation edge-loop comparison. Open crop volume is not a valid metric.

Median process elapsed Deshimator pack 1.202 s vs AutoRemesher selected single call .736 s (multiple count-only Auto calls median 2.870 s); shared metric evaluator excluded. Concurrent workloads and different retry scopes prevent a clean absolute speed claim.

## Next action

The next clear target is to recover the geometry-only budget misses without flattening pinna folds or losing measured boundary anchors. Test edge rankings and adaptive local density in an isolated development subset, then reserve new data for independent evaluation. Do not present a 4/4 pilot success as a 106/106 strict pass, or treat geometry-only output as strict acceptance. [Aggregate metrics](heldout-aggregate.json) and [anonymizing summary script](summarize_heldout.py) retained; detailed benchmark reports and scans stay on the owner's machine.

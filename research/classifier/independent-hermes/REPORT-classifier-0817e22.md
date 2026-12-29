# Codex geometry classifier & learned-policy — independent exercise + assessment

Codex model: `research/classifier/meshfeatures` @ `0817e22` (structural 24-tree compact forest 60,035 B + DSHC? no; proposal/structural.mfc, roles model 81,890 B).
Worktree `isolated classifier checkout` (detached 0817e22). Binary `bin/propose-0817e22`.

## What I ran

- `GOWORK=off GOPROXY=off go test ./...` → PASS (all packages, ~0.3 s).
- My 20 holdout models (11 CC0 + 9 synthetic, same as 69fc1bb matrix) through `propose -in <stl>` (auto segmentation):
  - 6,259 patches, 15.7 s total propose wall (max 5.19 s 3DTrenchy 314k tris; 3DBenchy 3.41 s, 1,355 patches, matches archived 1,355).
  - Top-1: plane 3,803; cone 499; ambiguous 464; ruled 400; loft 347; cylinder 278; freeform 270; rolling_fillet 105; torus 84; sphere 9.
  - Priority true 1,095 (17.5%): 1,081 on analyzer-fitted analytic patches (98.7%). Top model6 vs tuned-RMS6 agreement 4,008/6,259 (64.0%); disagreements 2,251 — plane→sphere 1,123, plane→other 343, cone→other 219, cone→sphere 135, cyl→sphere 89 …
  - No ground truth on real meshes; this measures divergence, not accuracy.
- Benchmarks on this box (Ryzen 5 7600X, linux/amd64, go1.26.8; their M3 numbers in parentheses), BENCHY_STL = same STL hash 6ab57f1c…:
  - `all_fits` 787 ms vs 531 ms (1.48×); `all_inspect` 884–908 ms vs 606 ms (1.46–1.50×); `ranked` 724–732 ns/patch, 0 allocs vs 618 ns.
  - So ranking is negligible (<1 ms per 987 patches); the ~12–15% inspect overhead is descriptor work (curvature/height), not tree evaluation.
- My independent labelled patch set (own trimesh/numpy tessellation, not their generator): 43 patches — plane 3, cylinder 6, cone 8, sphere 8, torus 8, other 10 (4 two-plane crease, 3 plane-cap+cylinder-rim mixed, 3 wavy freeform); sizes 15–541 tris (median 106):
  - **model six-class 40/43 (93.0%)**; tuned-RMS 35/43 (81.4%); shared-cutoff 0.002 35/43; top-3 43/43; priority 25/25 correct.
  - Per class: plane 3/3, cylinder 6/6, cone 8/8, sphere 8/8, torus 8/8 (tuned-RMS 0/8 because torus residual > 0.002 — model's gain is entirely the 8 tori).
  - **Mixed-region failure: rim patches 0/3** — model called cone at 7/24 votes (share .29) on all three; tuned-RMS said other (correct). Crease 4/4 ambiguous, freeform 3/3.
  - Vote calibration on this set: ≥12 votes 24/24 correct; 6–11 votes 5/8 (all three errors at 7 votes).
  - Disagreements model vs tuned: 11; model right 8 (tori), tuned right 3 (rim). Net +5.

Paths: `runs/classifier-0817e22/holdout_proposals.json`, `.../labeled/{results.json,meta.json}`, scripts `classifier_holdouts.py`, `classifier_labeled_eval.py`, `gen_labeled_patches.py`.

## Candid assessment

Geometry classifier:
- Real signal for candidate ordering, especially tori and some cone/cylinder boundaries where fixed RMS cutoffs fail (their 1,600 holdout: 1,571 vs 1,514 six-class; mine 40/43 vs 35/43). Cheap, compact, no per-patch allocation.
- Not a gate and not calibrated: votes are uncalibrated; top-1 flips 329/1,600 under 4-way subdivision (23/1,600 under diagonal flip, 33 under shuffle) — the descriptor depends on sampling; ambiguous/mixed boundaries are its weak spot (my rim 0/3 at 7 votes); real-mesh patches diverge from tuned RMS on 36% of 6,259 patches mostly on plane/sphere near-ties, where neither is validated against truth.
- The headline 89.19% top-1 / 99.75% top-3 is synthetic-generator holdout only. No external strict acceptance gain is measured: latest Codex numbers on my 40 rows are learned retry strict 2/40 (same as stock and rule), geometry 11/40 vs 10/40; classifier itself is not wired into the solver, so its only real-world claim is Benchy agreement (411/492).
- Missing inputs/features: patch boundary/adjacency context (crease count, dihedral histogram, adjacent region families), topology (open boundary, Euler, pinched verts), sampling (triangle area distribution, edge length/aspect, density), absolute-scale error relative to the goal (normalized RMS hides goal-scale), uncertainty (vote entropy/margin/tree variance), fit failure reason, global model context (component count, watertightness, triangle budget, noise estimate), and calibrated output.
- Best use: scheduling prior for local family fitting (try learned leader first when votes ≥ ~20/24 or share ≥ 0.75 and RMS plausible), always retaining competing hypotheses and the deterministic RMS path; never as acceptance or exclusion. In my data the learned ordering would be actively wrong on mixed rims if trusted at 7 votes, so confidence gating matters more than the mean accuracy.

Learned solver-policy / edge-collapse ranking (as reported; not yet exercised independently here):
- Retry policy: stock 4/32 strict → deterministic retry 12/32 = learned 12/32 (geometry 18/32 vs 14/32, oracle 13/32); external 40 rows learned strict 2/40 = baseline, geometry 11/40 vs 10/40. Interpretation: the learned policy improves geometry success on synthetic cases (+4/32 = +12.5 pts) and +1/40 externally but converts to zero strict acceptance gain; it sits near the oracle strict ceiling (12 vs 13) in that experiment, which says the retry slot itself is nearly saturated for those cases. 10 KB policy is too small/too generator-specific to justify replacing deterministic retry; at most rank legal retry options, then run the deterministic gates.
- Edge ranking: same candidate stream, 3,086 top-quartile proposals per ranker, 32 unseen synthetic shapes: illegal 112 → 72 (−36%), mean positive bidirectional residual increase 0.008083 → 0.007016 (−13.2%), 25/32 meshes better, 7 worse; full-mesh strict tied. This is the most interesting result in the set — it suggests a real candidate-quality signal — but it has not moved a single full-mesh acceptance. 56-byte edge weights means very low capacity; check it on real meshes/tessellations and confirm it doesn't just learn generator artifacts.
- Combining with deterministic edge error checks/anisotropic sizing: yes. Use learned score only to order/prune candidates; keep deterministic legality (topology/manifold/no-flips/no-crossings), anisotropic quadric error / sharp-feature preservation, and the strict gates as the decision. That gives the useful part (better proposals) without letting the model certify.
- Cross-machine archive hash mismatch (mode and strict flags match all 40, hashes differ) is the blocker for exact-replay: learned scores affect tie-broken traversal/proposal order; float/FMA/platform differences change bytes. Must either quantize/fix scores + canonical ordering, or prove same-machine reproducibility only. Same-machine control is the right next test; until then do not integrate with a "byte-identical replay" claim. 288/288 and 164/164 data show local determinism, not cross-platform determinism.

What would make me trust either model on real holdouts:
1. Independent real-product corpora with truth (CAD/ABC-style ground truth or human labels), not the training generator; plus per-patch family labels on real tessellations.
2. Tessellation/decimation/noise robustness table (prefer ≥10% margin), and mixed-region recall as a first-class metric.
3. Calibration: precision/recall at priority thresholds, abstention, Brier/ECE; calibration should be built in, not assumed.
4. End-to-end A/B at matched budget on external data, scored by strict accepted count and false-accept rate, with the rows where learned differs called out; the bar is >2/40 strict or a documented geometry gain that survives strict gates.
5. Byte-identical replay across ≥2 machines/architectures (or fixed-point scores), with the known 40-row mismatch resolved and reproduced.
6. Feature-level ablation on real patches showing gains aren't just torus-vs-tuned-cutoff; and a failure analysis showing mixed/ambig patches still route to other rather than a confident wrong cone.

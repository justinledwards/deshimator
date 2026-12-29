# General geometry before reduction — 25-model diagnostic

2026-12-29. Native M3, Deshimator 840575b versus official ARM64 AutoRemesher 1.2.0. Same 20 independent public CC0/synthetic inputs (including rigid transformations) plus five pinned [common test models recommended by AutoRemesher](https://github.com/alecjacobson/common-3d-test-models/tree/8a4f8642acaf43f9cd7b67858a1502e1055ef202): Armadillo, Bunny, Spot, Fandisk, Rocker Arm. No raw third-party OBJ files are redistributed. Source-free field arms intentionally bypass analytic dispatch to diagnose field topology, not to suggest exact cubes should be reconstructed with thousands of triangles. Native source-surface diagnostic explicitly is not source-free or reduced.

All **25 cases / 100 arms** returned mesh files and common metrics; no known process or evaluation errors. Input topology valid on 18/25, seven defective (Benchy and rotated Benchy, bananas and rotated bananas, teapot, both Trenchy versions). 24 inputs initially closed; Bunny deliberately open. No forced reduction objective for the field arms (target 1,000,000). AutoRemesher requested half source triangle count as quads, clamped 100–50,000; actual triangle counts differ substantially, so this is **not** a matched-resolution speed/reduction contest. Goal = 0.277% intrinsic extent, common detailed source-distance evaluator.

| Result | AutoRemesher | Default spline field | Fine spline field | Source-derived fallback |
| --- | ---: | ---: | ---: | ---: |
| Mesh outputs | 25 | 25 | 25 | 25 |
| Locally valid¹ | 13 | 17 | 21 | 19 |
| Preserved vertex-connected component count | 25 | 16 | 18 | 25 |
| Preserved Euler | 18 | 7 | 10 | 22 |
| Preserved closed/open status | 21 | 8 | 11 | 24 |
| Closed locally valid output, on 24 closed references | 13 | 6 | 10 | 17 |
| All measured fit/dimension/conditional volume gates | 4 | 0 | 15 | 25 |
| Source-faithful geometry & topology² | 1 | 0 | **9** | 18 |
| Conditional volume pass / applicable | 6/12 | 6/6 | 10/10 | 17/17 |
| Median output triangles | 1,472 | 31,780 | 123,346 | 5,856 |
| Median area P95 / goal | 2.631 | .697 | .159 | 0 |
| Median reverse area P95 / goal | 1.676 | .473 | .149 | 0 |
| Median high-curvature P95 / goal | 4.565 | 1.411 | .451 | 0 |
| Median worst local P95 / goal | 9.858 | 1.858 | .776 | 0 |
| Median axis bounds/span / goal | 3.802 | 1.581 | .689 | 0 |

¹ Local output validity requires zero nonmanifold edges, degenerate/duplicate faces, pinches, inconsistent winding and proper self-crossings; open edges alone are not a local defect. It does **not** prove the input's intended topology. ² Source-faithful common gate additionally requires valid source, component and Euler preservation, closed/open status and all fit/dimension/conditional volume checks. Open/closed status does not establish exact boundary-loop count for intentionally open inputs. Native field geometry pass flags match the common result (0, 9), and both field arms replayed exact STL for **25/25** recipes in the same environment. Source fallback has no source-free replay claim.

Nine fine-field passes: annular bore, pot (both poses), rubber duck, Spot, apple, Rocker Arm, Bunny, Armadillo. Four of five standard named models pass, Fandisk does not; AutoRemesher only passes Armadillo. Source fallback passes all 18 valid sources without reduction. Seven dirty originals remain unresolved as source-faithful solids; output validity alone must not be used to claim repair.

## Failure anatomy

- Fine field has good measured fit on 15 but only nine preserve topology. In particular an exact box yields 155,304 triangles with 768 open edges and Euler -26 (closed input Euler 2), small cavity/protrusion 388/386 open edges, disjoint solids 144 open edges, gear 48 open edges, Fandisk 282 open edges. Croissant splits one closed object into two, and elephant gains a component and loses genus. The implicit field loses topology *before decimation*.
- AutoRemesher preserves vertex component count on all 25 but does not thereby preserve Euler, closure or accuracy; it is a local remesher, not exact reproduction. Source implementation uses directed opposite-edge island traversal and parameterization; it can skip failed islands. The recommended-model corpus is reusable; upstream CI is primarily build/lint, not this independent geometry test.
- Benchy exact welded mesh has one vertex- and ordinary edge-connected component but splits into 558 consistently oriented two-face-edge manifold islands. This does not mean 558 physical objects; many are defect-driven splits. It makes source repair and local evidence essential rather than a single global sign convention.
- Complete-cells probe on nine diagnostic models, fine grid with support 1.5 or 2.15, 18 attempts: only ceramic pot passes at either support, same baseline success. At 1.5 the results match default fine for all nine, including exact box's 768 open edges. Wider support does not fix holes and can make them worse (box 844 boundary edges and two components). Thus unsupported sign domain/sharp transitions, not merely a cell pruning switch, need structural correction. The cube and gear analytic fits remain separate useful solutions.
- Median process wall time .64s AutoRemesher, .40s default field, 1.33s fine field, .13s source fallback. Not comparable runtime claims: actual target budgets, output triangle counts, repair/diagnostic and replay scopes differ, workloads concurrent.

## Reproduce

See [frozen protocol](PROTOCOL.md), [input manifest](matrix.json), [raw numerical results](results.jsonl), [complete-cells diagnostic](complete-cells.jsonl), and evaluator source. From repository root:

    go build -o /tmp/desh ./cmd/deshimator
    go build -o /tmp/qa ./research/holdouts/general-geometry/cmd/eval

Prepare pinned models in a directory containing manifest-relative files. Then run:

    cd research/holdouts/general-geometry
    QA_INPUT_ROOT=/path/to/pinned/corpus AUTOREMESHER=/path/to/autoremesher DESHIMATOR=/tmp/desh QA_EVAL=/tmp/qa QA_OUTPUT=/tmp/general-qa-replay.jsonl python3 run.py

## Engineering next step

Treat source-derived exact/safe repair and source-free compact reconstruction as different paths. Establish trustworthy source topology (components, orientations, repair provenance); correct field sign/support and locally separate sheets with boundary constraints, then validate a geometry-first result prior to reduction. Resolution alone did not solve topology. The deterministic Codex general reconstruction and independent Hermes/DSH source repair assignments address these two separate bottlenecks.

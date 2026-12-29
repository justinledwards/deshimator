# Independent release candidate audit — 4f85703

Hermes ran 120 tests on 20 external and generated inputs (two relative goals, three modes). The same strict 30% triangle target, capped at 30,000, was used. Full row-level [evaluation](evaluations/4f85703/summary.json), [command and report results](runs/4f85703), [runner](scripts/run_matrix_candidate.py) and [independent evaluator](scripts/evaluate_candidate.py) are archived. Paths were made relative/portable; numerical data and source hashes unchanged. No source meshes are redistributed.

| Relative goal | Mode | Geometry | Strict accepted | Exact recipe replay |
|---|---|---:|---:|---:|
| .00277 | default | 0/20 | 0/20 | 20/20 |
| .00277 | opt-in structural + trim | 4/20 | 1/20 | 20/20 |
| .00277 | source-detail | 16/20 | 3/20 | N/A |
| .0003615 | default | 0/20 | 0/20 | 20/20 |
| .0003615 | opt-in structural + trim | 4/20 | 1/20 | 20/20 |
| .0003615 | source-detail | 7/20 | 0/20 | N/A |

Simple gear wheel (3072 triangles, target 922) passed the opt-in mode at both goals: 676 and 768 triangles respectively, from analytic source-free recipes. At the tighter goal the worst-region P95 was approximately 2.56e-13 source units vs goal 0.00086655. The other geometry-only analytic matches missed the requested budget, including minimal 12-triangle boxes with a 4-triangle target.

Independent replay: **80/80** exact STL hashes, including failed geometric candidates. Replay is not proof of geometric quality. Default curve field remains unsuitable for general unknown closed solids under these targets. Source-detail is not source-free and must remain separate. The seven independent open-surface cases documented in [boundary trim report](REPORT-boundary-trim.md) are not part of this matrix. Main is unchanged pending review; this candidate is not a general-purpose quality claim.

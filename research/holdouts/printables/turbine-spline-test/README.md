# Fibonacci turbine: intrinsic curves and thin-shell regressions (2026-12-29)
Source: techteacher007, [Printables 753160](https://www.printables.com/model/753160-fibonacci-turbine), CC0. Actual download SHA-256 and license in ../manifest.json. Only STL is used for discovery/validation.

Issues [#1](https://github.com/justinledwards/deshimator/issues/1), [#2](https://github.com/justinledwards/deshimator/issues/2), [#3](https://github.com/justinledwards/deshimator/issues/3) remain open. No model-specific location, prior fitted surface, or Blender/STEP input was given to the Go experiments.

## Root causes and corrections
- Fixed section solver undersampled physical wall thickness: 4096 area-weighted inward rays found 4040 opposed first hits. Source P05/P10/median = 1.972/1.979/2.007 mm. Default lattice step 1.3 normalized units = 3.597 mm. Optional `-thin-aware` derives a conservative step from P10, decreases section spacing and fit tolerance, uses rolling slabs; reports coverage and warns for unsupported resolution. Scale/rotation regression tested on a 100×100×2 closed box at 0.01×, 1×, 100×.
- Euclidean seed selection suppresses nearby but disconnected opposite sheets. Changed to incremental bounded geodesic distances on connected faces. Parallel transport across adjacent face normals avoids projector distortion. Second-order frame from signed dihedral and edge length (rather than skewed triangle centroid differences). Closed circuits detected on actual return to seed; no invented closing bridge.
- Initial 27 accepted guides in 651 ms; geodesic + transport 62 in 459 ms. Edge tensor and closed circuit implementation 65 in 643 ms (64 first family, one second family). Long difficult lines had been silently dropped. Split failed fits into contiguous smaller spans, and prune only >97% overlapping samples with matching normal and same family; no pruning because mesh error artificially improves. Final 251 fitted spans, 44 first and 207 second family, 60 redundant spans removed, 246 split spans, 72 auto seeds, 1.15 s. Curves are not a finished surface; severe hub redundancy persists and family guide coverage is incomplete.
- Optional `-curvature-seeds N` augments section recipe; axis 3 intrinsic guide flag has same binary controls/normal encoding, excluded from fixed-plane parallel coupling. Tested compact replay and rotated/scaled cylinder both families; all tests pass. This is **not** yet a full intrinsic mapped-surface solver.
- Raw contour audit without collapse revealed 22 open edges in thickness-auto field (950,312 triangles) and 154 in refined field (1,092,556 triangles), same boundary counts after collapse. Root is field reconstruction/coverage, not primarily decimation. Disabling finite crossing clipping (`-complete-cells`) did not fix closure; leave experimental off. Added disconnected fan and winding gates to generic Build.
- No rejected result marketed as a valid output.

## Actual benchmarks
All distances in source units (mm), P95 area-weighted, independently sampled. Full reports below.
| Candidate | Triangles | Area P95 | High-curvature P95 | Worst local P95 | Boundary | Nonmanifold | Components | Crossings |
|---|---:|---:|---:|---:|---:|---:|---:|---:|
| curve-only | 22,564 | 3.33902 | 3.59872 | 10.05337 | 8 | 837 | 792 | 0 |
| combined-guides | 22,644 | 3.33818 | 3.66359 | 10.05337 | 4 | 824 | 778 | 0 |
| thickness-aware-trial | 19,992 | 0.09604 | 0.30949 | 0.34422 | 106 | 3 | 4 | 0 |
| thin-aware-auto | 20,000 | 0.09462 | 0.32139 | 0.34416 | 22 | 0 | 1 | 0 |
| thickness-refined2 | 29,994 | 0.05208 | 0.08533 | 0.09797 | 230 | 0 | 4 | 10 |
| thickness-refined3 | 30,000 | 0.05343 | 0.10689 | 0.10620 | 154 | 0 | 1 | 0 |
| thickness-support-trial | 30,008 | 0.05151 | 0.08239 | 0.11225 | 166 | 0 | 1 | 0 |
| complete-cells-trial | 30,006 | 0.05318 | 0.09304 | 0.10362 | 164 | 0 | 1 | 0 |

The 0.27-grid attempt exceeded 40M lattice budget and was rejected before solving. The 0.30-grid Hermite trial meets sampled distance targets but fails topology, so cannot be accepted. Next: identify connected surface chart constraints and positive/negative side transitions, adaptive local field boundary recovery (not uncontrolled hole filling), and replace dense section controls with intrinsic surface-aligned spline guides. The one-shot topology gate stays mandatory.

Reproduce:
```sh
go run ./cmd/curvatureguides -in /path/to/turbine.stl -out curvature-guides-spans.json -seeds 72 -tol .00025
go run ./cmd/thickness -in /path/to/turbine.stl
go run ./cmd/deshimator pack -in /path/to/turbine.stl -out turbine-test -target 20000 -thin-aware -goal-units .1 -attempts 1 -detail 25000
go run ./cmd/fieldaudit -in turbine-test.dsh.gz
go test ./solver ./cmd/...
```

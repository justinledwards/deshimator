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

## 15:12 resolution of issue #1: closed lattice boundaries and automatic precision
All five open loops of the 20k thickness-aware candidate lay near x = -0.09 mm at an extremal source face. Refined variants also had holes close to source envelope extrema. Padding the lattice beyond its sample support resolved this: padded raw-field audit has 949,264 triangles, 0 boundary/nonmanifold/degenerate/duplicate edges or faces, 1 component, Euler 0, zero fan/winding defects, before target simplification or repair. This isolates clipping by the lattice boundary from missing source geometry or simplification.
- Padded precision experiment with explicit settings: 30,000 triangles, source P95 .051169 mm, high-curvature .096959, worst region .084860, all topology gates pass, source-free DSH replay byte-for-byte matches output.
- Final **automatic** policy uses measured P10 times .44 for lattice, .42 for section spacing and 1.26 for support, at least 1.1× support padding, error-goal-relative fit and collapse thresholds and quantization. Ratios are empirical and need external validation; this is opt-in and no exact turbine dimensions or preselected regions are coded. No manual grid, section, support, padding, fit or collapse settings used:
```sh
go run ./cmd/deshimator pack -in /path/to/turbine.stl -out auto-precision -target 30000 -thin-aware -goal-units .1 -attempts 3 -detail 25000
go run ./cmd/deshimator unpack -in auto-precision.dsh.gz -out replay.stl
```
- Actual: 100,922 -> 30,000 faces (70.27% reduction), source P95 .0516425 mm, reverse P95 .0512595, high curvature .0949689, worst-region .0839497, 25.90s. 15,000 vertices, 45,000 edges, boundary 0, nonmanifold 0, duplicates 0, degenerates 0, intersections 0, pinched 0, winding 0, one component, Euler 0. Replayed from compressed source-free DSH in 10.62s and SHA-256 identical (see auto-precision-replay.sha256). DSH is 1,669,933 bytes, STL 1,500,084 bytes; many sections are still used (not efficient spline-only design-intent encoding). **Issue #1 original raw-STL reproducer resolved**, not proof that all thin meshes pass.
- Remaining #2: intrinsic mapped spline reconstruction (rather than dense sections) and better hub pruning. #3: general operation sequencing/residual refinement on unseen shapes.

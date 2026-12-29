# AutoRemesher vs Deshimator: private open-ear pilot

2026-12-29, Apple M3 MacBook Air. AutoRemesher upstream official **1.2.0**, native arm64 binary from [GitHub Releases](https://github.com/huxingyi/autoremesher/releases/tag/1.2.0); Deshimator research `3765886`. Four existing open scan crops (development data, not independent holdouts); all reference scans and outputs remain private. No scan, recipe, individual participant measurements, screenshots or identifying data are included here. The result is an aggregate comparison of geometric reconstruction, not animation-ready edge-loop quality.

Identical input triangles were exported once to OBJ (same coordinates, index connectivity). Native AutoRemesher settings `--edge-scaling 1 --sharp-edge 90 --smooth-normal 0 --adaptivity 1 --anisotropy 1`. Requested quad counts were swept at 2700, 3000, 3100, 3200, 3250, 3300 and 3350; one mesh was also run once at 1750 for calibration, excluded from the seven-setting report. Chose the closest actual triangulated count to 3500, **without looking at accuracy**. Two produced slightly more than 3500 (3514 and 3540); sensitivity check also selects the highest count <=3500. Triangle count is OBJ fan triangulation, not quad count. Two input crops had small pre-existing topology defects; Deshimator uses measured-boundary and source-cleaning mode, and its strict acceptance is relative to the cleaned source. The common comparison measures against all original, uncleaned reference geometry.

```sh
# Build native validator and Deshimator in checkout root.
go build -o /tmp/desh ./cmd/deshimator
go build -o /tmp/compare ./research/holdouts/autoremesher-ears/cmd/compare
# Each input is an existing open crop in world units, stored locally as OBJ.
/tmp/desh pack -in crop.obj -out crop-desh -goal-units .5 -target 3500 -attempts 4 -clean-source -boundary-trim
autoremesher --input crop.obj --output crop-auto.obj --target-quads 3200 \
  --edge-scaling 1 --sharp-edge 90 --smooth-normal 0 --adaptivity 1 --anisotropy 1
/tmp/compare crop.obj crop-auto.obj crop-desh.stl
/tmp/desh unpack -in crop-desh.dsh.gz -out crop-desh-replay.stl
cmp crop-desh.stl crop-desh-replay.stl
```

All output coordinates are mapped into the **same reference transform**, welded exactly, and compared with 25,000 forward area-weighted and 12,500 reverse samples, a high-curvature P95 subset, normalized spatial bins whose worst P95 is reported in source millimeters, and original world-coordinate extrema/spans. A common topology check also reports boundary loops, components, Euler, invalid faces and crossings; the evaluator's raw-reference GeometryPass flag intentionally differs from cleaned-reference acceptance if the scan itself is degenerate. Open scans do not have a meaningful enclosed-volume gate.

## Main benchmark

| Metric (mean over four scans) | AutoRemesher | Deshimator |
| --- | ---: | ---: |
| Actual triangles | 3510.0 | 3499.5 |
| Area P95 error (mm) | 0.2281 | **0.1052** |
| Reverse-area P95 error (mm) | 0.2044 | **0.1046** |
| High-curvature P95 error (mm) | 0.2410 | **0.1741** |
| Worst-region P95 error (mm) | 3.7849 | **0.2290** |
| Max axis bounds/span error (mm) | 1.8155 | **0.2760** |

All four Deshimator outputs passed native strict acceptance and exact source-free replay, 3499–3500 triangles. The four AutoRemesher models failed the 0.5 mm local/dimension criterion, even with slightly larger triangle budgets on two scans; three of four had a simple boundary loop, all four had one component and no non-manifold, degenerate or self-crossing triangles. The Deshimator outputs each had a single simple loop and no invalid output topology. None of the 28 default adaptivity/anisotropy output candidates reached both 0.5 mm local and dimension gates. Run timing was affected by concurrent work on the same M3 and the differing time scopes; this test establishes no reliable speed ranking.

Deshimator is already more precise on these particular thin folded open surfaces because its measured open-boundary trim and physical error gates solve a different objective from quad layout. Replacing a working field with quad remeshing is not justified. The next research direction is to transfer surface-aligned, curvature-adaptive density ideas into our own constrained triangle fitting and measure gains under additional held-out conditions. Evaluate animation topology separately.

## What can we actually learn from its two curvature controls?

A 116-candidate count-matched experiment independently turned curvature-adaptive element density and anisotropic (directional elongation) sizing on and off. For the other three settings the requested quad-count grids were 2700, 3200, 3700 plus 1900, 2100, 2300 and 2150, 2200 for zero-density-adaptivity modes, and 3300, 3400, 3500 for adaptive-density-only. Selected closest actual triangle count to 3500 based on triangle count alone.

| Adaptive density | Anisotropy | Mean triangles | Area P95 | High-curvature P95 | Worst regional P95 | Bounds error |
| --- | --- | ---: | ---: | ---: | ---: | ---: |
| off | off | 3494 | .490 | .958 | 2.460 | 1.571 |
| off | on | 3522 | .414 | .892 | 2.729 | 1.656 |
| on | off | 3503 | .238 | .303 | 3.670 | 1.836 |
| on | on | 3510 | .228 | .241 | 3.785 | 1.816 |
| Deshimator measured trim | — | 3500 | .105 | .174 | .229 | .276 |

Curvature-adaptive density and direction together reduce high-curvature P95 by about 75% compared with both off at virtually the same triangle count. Anisotropic sizing additionally reduces the adaptive-density-only high-curvature P95 by about 20%. However, none of the 116 candidates passed local and dimension limits, and the best average local error worsens when prioritizing curvature. A useful density or orientation field therefore must **also** protect measured open boundaries, local residual maxima, and thin-sheet separation. This is an actionable result rather than an assumption that retopology is always better. The strict <=3500 comparison also favors Deshimator: AutoRemesher averages 3416 triangles and .231 area P95, .239 high-curvature P95, 3.469 local P95, 1.614 bounds error.

Next test a curvature-and-residual-based local sizing score in the native solver, preserve boundary anchors and penalize collapse across opposing close sheets. Keep the existing field-based spline recipe and verify with independent open surfaces outside these four pilot scans. All per-participant source geometry, output geometry and detailed measurement reports stay on the owner's computer.

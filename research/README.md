# Deshimator feature-discovery research
December 2026. This branch is for experimental detectors and reproducible measurements, not the stable released reconstruction pipeline. As of 2026-12-29 it also contains candidate solver/format/UI changes not yet ported to `main`. See the [release-porting ledger](../RELEASE-PORTING.md) for status, evidence, dependencies, and release gates.

The goal is to recover the *intended geometry*, then encode and reconstruct from a small set of meaningful paths and primitives: planar regions, clear creases, smooth transitions, curved profiles, small relief, and verified symmetry. A small nearest-feature distance is not final reconstruction error, nor does it prove semantic precision.

## Public benchmark data and privacy

The figures and reference samples here use the classic [3DBenchy](https://www.3dbenchy.com/3dbenchy/) model, by Daniel Norée and Paulo Kiefe at Creative Tools; [the classic source is CC0](https://www.3dbenchy.com/license/). The original mesh is not bundled; use the original high-resolution binary STL (225,706 faces, SHA-256 `6ab57f1c3f8e86bc3cbd302c6fa6270acf06277c6335454e922419c25d42e97e`). Other versions may not match the coordinates or reference points. Figures are Deshimator research diagnostics, not official replacement models. Feature reference data was derived from a separate geometric classifier's crease report and inspected planar boundaries; it is not exhaustive annotated ground truth. The independent classifier is now included as a standalone experimental Go module under meshfeatures/ for reproducibility; the production app does not depend on it. No human head/ear scans, extracted anatomical geometry, individual participant measurements, private datasets or generated human visualizations are included. Some aggregate organic-surface results and timings below describe private test inputs without publishing those inputs.

## 1. Multiscale path discovery

Exact connected plane sections, sampled at uniform physical arc lengths; 96 cuts and 1,024 selected seeds per comparison. Compared axes, spherical latitude/golden-angle directions, mixed direction frames, adaptive section offsets; rates at radii of 1, 2, 4, 8 steps and linear or golden-like spacing. Hilbert and Morton ordering were tested at equal quota, as well as score ranking and fixed coverage/fine-detail mixtures. An independent rotated search frame (0.64 rad heading, 0.3904 rad secondary rotation) exercises orientation sensitivity.

Across 750 initial comparisons on five models and both frames, fine multiscale ranking improved the native stern relief coverage within 0.5mm from 19.0% to 64.8%, and rotated from 6.4% to 60.4%. Golden-angle sampling did not beat ordinary axis sweeps at this fixed budget; Morton sometimes beat Hilbert. Native axis search took about 139ms including all variants in a batch. More small-scale points displaced broad contours. All 1,024 dyadic winner points on Benchy came from the smallest radius. Multiplying scores by sqrt(radius) barely changed native Benchy (1,019/1,024 remained at radius 1); multiplying by radius favored the largest radius (796/1,024), so simply normalizing did not solve allocation.

![Independent feature-line coverage](feature-search/Benchy-isolated-multiscale-curves.png)

Top panels show actual sampled section windows, not fitted new splines; bottom panels show distance from independent reference contours to the nearest selected point.

### 2. Continuous curves independent of slices

A second detector builds a crease graph from adjacent source faces (minimum dihedral 25°), follows connected edges through nearly straight turns (≤8°), and keeps paths at least 1.5mm long with chord/arc ratio ≥0.988. A third detector grows connected near-planar regions from area-ranked seed faces, with fixed plane normal/offset (≤1° and ≤0.025mm), and follows their boundaries (region area ≥5mm²). These also find plane-to-fillet transitions that are not hard edges. Native Benchy gives 193 crease chains and 764 plane-region boundary paths. Some plane boundaries may be artificial segmentation cuts; they are candidates, not all semantic features. A chord replaces a path only if every original vertex is within 0.025mm of it. This reduces 855 crease segments to 563 and 2,422 plane-border segments to 1,856.

700 further trials with equal 1,024-seed budgets across 5 models, 2 orientations, 70 selectors (scale normalization, per-scale quota, direct path seed quotas) showed no universal winner. The larger gain is from keeping the continuous paths directly rather than using many points to rediscover straight edges. Distance to the closest original seed OR detected path, for the native Benchy references:

| Group | Prior seeds, within 0.5mm | Seeds + paths, within 0.5mm |
| --- | ---: | ---: |
| Rear roof | 0% | 100% |
| Cargo rim | 34.6% | 97.2% |
| Bottom perimeter | 8.1% | 73.3% |
| Stern relief | 64.8% | 90.2% |
| All sharp references | 55.7% | 81.3% |

This comparison adds path records; it is not byte-budget-equivalent to seed-only discovery. At 0.1mm, the roof is still 100% covered and cargo rim 91.9%, versus 0% and 7.1% before; the finer curved details still need work.

![Missed-feature coverage heatmap](feature-scale-study/Benchy-continuous-coverage-heatmap.png)

![Actual isolated traced paths](feature-scale-study/Benchy-continuous-feature-traces.png)

## 3. Hierarchical primitive experiment

Use coarse host surface + regular feature boundary + finer relief. An ROI-assisted trial extracted the widest closed degree-two crease loop on Benchy's stern plaque. The host is nearly planar but slightly curved: linear x(z) error P95 0.0235mm, quadratic 0.000569mm. Unwrap the contour along vertical arc length and fit a rounded rectangle, then lift it back onto the curved host. 192 source edges became nine scalar parameters in the known local coordinate frame: 14.000mm width, 3.003mm height, shared 0.499mm radius, two center coordinates, three host coefficients and origin. Bidirectional dense sample-to-segment P95 ≈0.00073mm. This is a fit to the tessellated perimeter, not physical measurement or a full plate/letter solid. The classifier-derived **public Benchy-only** reference loop is included to reproduce the fit without the external classifier.

![Plaque perimeter fit](feature-hierarchy/Benchy-plate-perimeter-fit.png)

## 4. Parallelism, shared decisions, symmetry

Two independent workers: one section/curvature search, one direct crease/plane search. Three workers split direct detectors further. Nine interleaved trials per count (same loaded inputs, GC before each test, all 70 selectors, same GOMAXPROCS on M3); all outputs SHA-256 identical after excluding time. Median Benchy: 459.1ms → 287.3ms (2 workers) → 289.6ms (3), or 1.60× speedup. An organic test: 173.5 → 137.1 → 137.1ms. Heap allocation totals essentially unchanged; total allocation is **not** peak RSS. The private experimental CLI defaults to two. Production unchanged.

Cooperative selection: build a spatial index of the already-traced lines. Reallocate the same 1,024 seed quota to uncovered candidates, using exact distance to indexed segments. Test 0.025/.10/.25mm exclusion and 10% near-path reserve. Same direct paths and seed count in each comparison, so the following improvements are genuinely equal representation budgets. Native average reference-region recall within 0.5mm: 85.4% → 91.8%; rotated: 79.0% → 87.8%. At 0.25mm: 70.7% → 76.7% and 66.9% → 73.1%, respectively. Rotated chimney lip 44.6% → 67.8%. Organic test effectively unchanged. Near but distinct features can be suppressed, so never use a proximity veto blindly; support per-feature topology/scale and validation. Standalone cooperative research pass ~311–317ms on M3, not including loading/JSON I/O. It improves selection, not the cost of all section probes. Shared topology construction is a potential further optimization, not yet implemented.

Reflection matching: infer candidate planes from path-pair votes (length, midpoint difference and matching endpoints) plus axis-aligned extents; use a spatial hash to match opposite sides in the same family, then check both directions. Strict 0.025mm match additionally certifies continuous polyline agreement: endpoints near the same convex segment imply the whole segment lies in its tolerance capsule; otherwise subdivide with a conservative Lipschitz bound, failing closed. On Benchy (957 records), the center plane y=0 was found in ~14ms, with 152 loose pairs and 132 certified pairs. Same pairs after actual rotation/translation of the extracted paths. The strict pairs represent 35.0% of total traced length counting both sides, so sharing one copy could remove 17.5% of path length before metadata (not measured DSH size reduction). One organic input had zero certified pairs. Do not mirror unsupported details. This only certifies detected paths, not whole-mesh symmetry.

![Certified reflection pairs](feature-symmetry/Benchy-certified-mirrored-paths.png)

## 5. Reproduce

Requires Go as for the main repository. Plotting and the ROI-assisted primitive protocol additionally use Python 3, NumPy, Pillow (or Blender's bundled NumPy for numeric scripts). Supply the original STL, in mm, as `BENCHY` below; all outputs stay under the ignored `results/` directory. Scores are coverage percentages, not final surface deviation.

```sh
BENCHY=/path/to/3DBenchy.stl
R=results/research
mkdir -p "$R/native" "$R/rotated" "$R/cooperate" "$R/initial" "$R/initial-rotated"
go test ./...
go run ./cmd/featurelab "$BENCHY" research/feature-search/benchy-reference-samples.json benchy .125 "$R/initial"
FEATURE_ROTATION=.64 go run ./cmd/featurelab "$BENCHY" research/feature-search/benchy-reference-samples.json benchy .125 "$R/initial-rotated"
go run ./cmd/featurescore research/feature-search/benchy-reference-samples.json "$R/initial" "$R/initial-scores.json"
go run ./cmd/featurescore research/feature-search/benchy-reference-samples.json "$R/initial-rotated" "$R/initial-rotated-scores.json"
go run ./cmd/featurewindows "$BENCHY" .125 "$R/windows.json"
go run ./cmd/featurestudy "$BENCHY" .125 0 "$R/native/benchy-axis-scale-study.json"
go run ./cmd/featurestudy "$BENCHY" .125 .64 "$R/rotated/benchy-axis-scale-study.json"
go run ./cmd/featurescore research/feature-scale-study/benchy-reference-samples.json "$R/native" "$R/native-scores.json"
go run ./cmd/featurescore research/feature-scale-study/benchy-reference-samples.json "$R/rotated" "$R/rotated-scores.json"
go run ./cmd/featureparallelbench "$BENCHY" .125 9 "$R/timings.json"
go run ./cmd/featuresymmetry "$R/native/benchy-axis-scale-study.json" native "$R/mirror-native.json"
go run ./cmd/featuresymmetry "$R/native/benchy-axis-scale-study.json" rotated "$R/mirror-rotated.json"
go run ./cmd/featurecooperate "$BENCHY" .125 0 "$R/cooperate/benchy-native.json"
go run ./cmd/featurecooperate "$BENCHY" .125 .64 "$R/cooperate/benchy-rotated.json"
blender --background --python research/feature-cooperative/score.py -- "$R/cooperate" research/feature-scale-study/benchy-reference-samples.json "$R/cooperate-scores.json"
blender --background --python research/feature-scale-study/score-paths.py -- "$R/native/benchy-axis-scale-study.json" research/feature-scale-study/benchy-reference-samples.json benchy "$R/path-scores.json"
blender --background --python research/feature-scale-study/diagnostic.py -- "$R/native/benchy-axis-scale-study.json" research/feature-scale-study/benchy-reference-samples.json "$R/path-scores.json" "$R/diagnostic.json"
blender --background --python research/feature-scale-study/diagnostic-lines.py -- "$R/native/benchy-axis-scale-study.json" research/feature-scale-study/benchy-reference-samples.json "$R/path-scores.json" research/feature-scale-study/benchy-reference-lines.json.gz "$R/heat-lines.json"
python3 research/feature-scale-study/render-diagnostic.py "$R" "$R"
blender --background --python research/feature-hierarchy/fit-plaque.py -- research/feature-hierarchy/benchy-plate-loop.json "$R/plaque-fit.json"
python3 research/feature-hierarchy/render-plaque.py "$R/plaque-fit.json" "$R/plaque-fit.png"
```

`FEATURE_WORKERS=1` or 3 overrides the feature-study default for testing. `featureparallelbench` intentionally runs all selectors, not just one. For the reflection figure, copy the native mirror report into a scratch directory as `certified-benchy-native.json` and run `research/feature-symmetry/render.py` from there. A separate classifier crease report with face/side/kind records aligned to this STL can also be used with `extract-plaque.py INPUT.STL REPORT.JSON.GZ OUTPUT.JSON` (stern ROI, research only).

All benchmark results in this branch are from the public Benchy or aggregate nondisclosing summaries. Nothing here alters the default CLI/web app solver, and the experiments are not yet full curve-only reconstruction. Next: prune false region boundaries, classify primitives, trace curved rims and holes, optimize path networks, compare actual byte budgets, independently test final reconstruction and verify topology.

## Related research and next anti-buckle solver
* [Ohtake, Belyaev & Seidel (2004), Ridge-valley lines on meshes via implicit surface fitting](https://researchportal.hw.ac.uk/en/publications/ridge-valley-lines-on-meshes-via-implicit-surface-fitting/) suggests curvature-extremum curves rather than merely sampling high curvature.
* [Moreton (1993), Minimum Curvature Variation Curves, Networks, and Surfaces](https://www2.eecs.berkeley.edu/Pubs/TechRpts/1993/5219.html) motivates geometric fairness: prefer smooth changes of intrinsic curvature, not simply low curvature (circles should remain circular).
* [Yuksel, Schaefer & Keyser (2011), Catmull-Rom spline parameterization](https://www.cemyuksel.com/research/catmullrom_param/) shows the centripetal parameterization avoids cusps and self-intersections within individual segments; global intersection checks remain necessary.
* [Wang et al. (2008), Computation of Rotation Minimizing Frames](https://www.microsoft.com/en-us/research/publication/computation-rotation-minimizing-frames/) and [Bergou et al. (2008), Discrete Elastic Rods](https://www.cs.columbia.edu/cg/rods/index.html) provide potential sweep-frame and twist-continuity methods.
* [Towards optimal locality in mesh indexings](https://users.informatik.uni-halle.de/~ahyjb/meshind.pdf) relates Hilbert ordering to locality, not shape semantics.

The proposed minimum-curvature-variation subsolver is not implemented yet. Keep explicitly sharp creases and true inflections, bounded source distance, periodic closure, stable frames and independent intersection checks.

## 6. Surface recovery and minimal 3D guide networks (Dec 29, later)
* [Symmetry-aided feature prediction](feature-predict/README.md)
* [Ruled gunwale sweep and measured thickness](feature-ruled/README.md): candidate profile laws, including failures.
* [Area-weighted surface ledger](surface-ledger/README.md), including Parquet tables at ZSTD19: 89.93% validated individually generated surface area, **not** a fully unified reconstruction.
* [Hull loft hypotheses](hull-quadric/README.md): simple quadric rejected, source-free adaptive reconstruction verified; bow/inner-wall experiments retained separately.
* [FlowLoops baseline and sparse bow stem](flowloops-experiment/README.md): actual upstream algorithm path export and documented failed reconstruction; own curvature-aligned guide paths and sparse C2 spline selection.
* [Support-only predicted bow fillet](bow-transition/README.md): extrapolated support intersection, shared radius search, withheld triangle validation and compact mesh replay. Fixed .2 mm is a measured Benchy-specific hypothesis, not a universal default. Five guide frames and 88 triangles passed <.01 mm bidirectional P95 on this portion. Future work: query global shared surface seams and select a minimal connected network of nonplanar guides. Do not confuse section probes with design curves, or a valid isolated strip with a manifold whole.
* [Independent Go classifier research module](meshfeatures/README.md) and [benchmark results](meshfeatures/results/README.md): compact forest, scale-aware swept features, calibration, and actual field tracing.

![Direct curvature-following hull candidates](hull-quadric/synthwave/Benchy-curvature-guide-comparison.png)
![Independent extrapolation of tangent fillet](bow-transition/Benchy-bow-fillet-extrapolation.png)

### Reproduce the bow fillet experiment
Set BENCHY_STL to the original CC0 STL described above (not included).
Use Blender's NumPy/mathutils for numeric tests. From the bow-transition directory:
```sh
export BENCHY_STL=/path/to/3DBenchy.stl
export BENCHY_REPORT=../meshfeatures/results/benchy.json.gz
blender -b --factory-startup --python predict-fillet-sweep.py
blender -b --factory-startup --python validate-predicted-sweep.py
blender -b --factory-startup --python replay-predicted-sweep.py -- predicted-sweep-recipe-compact.json /tmp/beny-sweep.json
cmp predicted-sweep-mesh-compact.json /tmp/beny-sweep.json
```
For the independent stem experiment, generate the original rotated OBJ into
flowloops-experiment/inputs/ with the nested meshfeatures module's
cmd/exportflowobj (which excludes degenerate and duplicate faces). Run
bow-stem.py there via Blender, followed by score-pruning.py with Python.
The large upstream FlowLoops code/dependencies, input OBJ and build binaries
are deliberately not redistributed; the exported paths, upstream revision,
headless patch, benchmark log and figure are retained.

Source-free replay of the compact predicted sweep mesh reproduced SHA256
b688d0b70958c98617412905372600e50f8a697c0dcc7e0307d0fd39a2d6e91c.
Pruning support is a paired block-bootstrap estimate subject to the requested
tolerance and marginal-loss bound, not a calibrated probability of CAD intent;
do not prune on a score without independently testing the whole regenerated
surface and topology.

## 7. Single closed rail guide and virtual parent intersection
[Continuous rolling-ball rail network](rail-network/README.md): the actual
S profile is a large circular arc, ramp, straight bow slope and two 2 mm
tangent blends. Its independently measured underside matches a 1.7 mm normal
offset. A single closed mirrored 3D rolling-ball guide generates 1,600 triangles
with zero nonmanifold edges or intersections and bidirectional P95 .0327/.0290 mm.
The exact two attachment loops and inferred unrounded parent intersection are
saved separately. Original source reflection was independently verified;
the complete parent hull loft is not solved. Rejected whole radial loft
and nonplanar Coons panel tests are retained, not credited. No human data.

![Recovered longitudinal sketch](rail-network/Benchy-rail-primitive-sketch.png)
![Virtual pre-fillet outline and symmetry](rail-network/Benchy-intersection-symmetry-grid.png)

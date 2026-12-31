# Editable CAD recovery: Dec 31, 2026 research checkpoint

This is an **experimental** workflow, not a production Deshimator release. It keeps the measured construction recipe separate from fresh STL feature discovery. The classic public CC0 3DBenchy is the worked example; the input STL, personal scans, user test models and generated bulk meshes are not included. See the earlier [whole assembly report](../rail-network/WHOLE_ASSEMBLY_2026-12-29.md) and [triangle grouping and hull studies](../hull-spline-sweeps/REPORT.md).

## Guided measured recipe: one command, verified

`python3 research/cad/cad.py guided /path/to/new-output-dir`

Requires Go, Python 3 with NumPy, Blender (including NumPy/mathutils in its Python) and Node. Install the pinned BRepJS/OCCT/Manifold dependencies in `research/cad` using `npm install`; set `BLENDER` to the Blender executable when necessary. For fresh recognition set `CAD_PREVIEW` to an isolated checkout of Deshimator wasm-preview commit 42dfca7 (the primitive detector is imported from that checkout). Paths are not model-specific inputs to the saved guided run. All output folders must not exist before the command.

The replay regenerates the 64 measured CAD operations, parametric sweep and trim geometry from saved guide data, and assembles an independently audited STL without reading an original STL during replay. It is **guided, mixed BRep/tessellated construction**, not a fully native solid for every surface. The native support STEP is independently read back, but it is not the whole final boat. The canonical output is editable recipe/code; STEP is optional.

| Metric | Guided full replay |
| --- | ---: |
| Triangles | 282,076 |
| Closed manifold components | 1 |
| Euler characteristic | -8 |
| Nonmanifold/boundary/degenerate/duplicate | 0 / 0 / 0 / 0 |
| Proper crossings / illegal contacts | 0 / 0 |
| Area-weighted P95 original to replay / reverse | 0.004523 / 0.004489 mm |
| Area-weighted P99 | 0.009489 / 0.009582 mm |
| Area within 0.1 mm, original / replay | 99.9983% / 99.9834% |
| Peak nearest-point error, original / replay | 0.14064 / 0.30059 mm |

The previous Dec 29 joined output had six exact-coordinate components and 343 nonadjacent overlap candidates; this single replay fixes those defects. The separate-process audit is linked below. The one-command replay was repeated on the published research checkout before commit and produced identical SHA-256 bytes: `b561e5e8d9086e9b0cf1652eb99684abca1ff862d56a1ef92fe033ff5a8b1854`. Times on M3 Mac: 54.1 seconds initial replay, ~51 seconds repeat; timings include export verification.

`python3 research/cad/cad.py audit /path/to/3DBenchy.stl /path/to/new-output-dir/model.stl /path/to/new-audit-dir --goal .1`

[Independent written-STL audit](results/cli-audit-topology.json) · [Area-weighted results](results/cli-audit-run.json) · [signed direction error visualization](results/Benchy-replay-signed-error.jpg). Green is within 0.005 mm; orange/red outward, blue inward, purple tangential. Remaining localized deviations are around hull transitions, gunwale, rear corners and socket base.

## Fresh recognition: incomplete

`python3 research/cad/cad.py discover /path/to/input.stl /path/to/new-output-dir`

Fresh runs used original, permuted triangles, and rotated/scaled Benchy; approximately 55.8% area passed regional reconstruction classification with an incomplete native support volume, **not** a full valid resemblance. Independent area P95 for that partial support is several mm; return code 2 denotes partial support. A simple unrelated spacer rebuilt automatically as one verified solid, 100% area within the target, forward/reverse P95 0.000582/0.000648. [Original](results/cli-firstauto-run.json) · [Rotated/scaled](results/cli-oblique-run.json) · [Reordered](results/cli-permuted-run.json) · [Spacer](results/cli-spacer-run.json).

Subsequent fresh hull discovery found four parents across all three inputs. Aft held-out fits ~0.001 mm. Bow quartic surface with 25 controls per side improved withheld P95 to 0.00317 and 0.00339 mm. Four native STEP faces were generated and read back as valid, but the shared-trim/inner-wall/rail joining solve is unfinished. [Parent fit summary](results/native-patch-fit-summary.json). The code checkpoint after these partial experiments has not been certified as a fresh whole-model solve.

The paired aft-side triangle patches fit the uninterrupted parent at 0.00143 mm P95 held out, while the tested finite drafted cabin pocket footprint misses by at least 3.41 mm. The exact construction history is unproven; anomalous tessellation seams may be cues for original feature boundaries but should not be forced into physical edges. [Projection overlay](results/triangle-group-projection.png). Next research: measure triangle-seam precision/recall against independently inferred trims and fillet tangency, solve projected parent intersections and variable-radius/tangent transitions, then rerun full geometry and topology checks and test unrelated mechanical models (including separated Trenchy parts).

The independent Go audit source is in `research/holdouts/source-detail-bench/qa`. Results omit machine-specific paths and large generated meshes.

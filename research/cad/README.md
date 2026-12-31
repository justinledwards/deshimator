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

## Unified family routing and cumulative regression gate

The default `discover` command now partitions exact shared-edge components
without altering their original coordinates. Each nonempty component goes
through the same family recognition entry point: measured turned profile,
radial pocket pattern, or previously implemented shell/deck/parent geometry.
A failure in one component never discards accepted independent solid recipes.
The mixed preview includes unresolved stock mesh for inspection only; it is
not certified CAD or an independent replay.

The DSH closed-loop parent transitions are integrated as well. On the original
Benchy, the two tested nearly tangent side-parent seams select no-blend;
candidate source coverage 67.134%, still incomplete (not a certified hull).
Trenchy now emits two verified native BRepJS radial axle solids through the
normal full-input command, recovering five blind pockets per end. Each passes
a relative-derived 0.05 mm accuracy goal and independent topology checks.
The unrecovered body and tailgate are explicitly reported. Together the axle
recipes represent 24.246% of the source area and replay byte-identically without
source triangles. The separate turned spacer still passes.

- Run `python research/cad/cad.py discover SOURCE OUT`.
- Inspect `OUT/assembly.json` for per-part status; accepted STL and STEP are
  individually validated, unresolved parts are not counted as solved.
- Replay with `python research/cad/cad.py replay OUT/recipe.json REPLAY_OUT`.
  The assembly recipe embeds accepted source-free component recipes only.
- `preview-mixed.stl` is a non-certified inspection composite in original
  positions, not an accepted export. Cross-part clearance and intentional
  overlap are not yet certified.

Install scientific Python dependencies with
`python -m pip install -r research/cad/requirements.txt` in a Python 3.12
virtual environment, and pinned npm dependencies as above. Run the regression
gate with supplied original public fixtures (exact files used are identified
by the run's input SHA-256):

```sh
go test ./research/cad/components
python research/cad/regression.py --benchy BENCHY.stl --trenchy TRENCHY.stl \
  --spacer SPACER.stl --out NEW_REGRESSION_DIR
```

Add `--guided` to also test the frozen guided reconstruction hash. The regression uses the ordinary discover/replay entry points, checks the
previously accepted radial components and bidirectional accuracy, verifies
source-free replay bytes, and refuses to misrepresent the partial Benchy as a
complete native model. The synthetic spacer can be generated with
`research/cad/fixtures.py` via Blender. See
[measured results](results/integrated-regression-summary.json) and
[radial family details](radial-pattern/README.md).

Future additions should extend this dispatcher, record a new fixture and
minimum acceptance evidence, and avoid standalone scripts that cannot run
through the regular entry point. This remains the experimental research CAD
pipeline; it has not been ported into the production Go/WASM remesher or the
versioned CAD editor IR yet.

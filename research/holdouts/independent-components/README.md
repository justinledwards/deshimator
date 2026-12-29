# Independent component reconstruction (analytic-components)

Branch `dsh/independent-components` (created from `origin/research` `36ebe97`).
This feature reconstructs meshes made of multiple disjoint closed solids
through the normal `deshimator pack -auto-structural` / `unpack` path. The
source-free composite recipe is a gzip-wrapped `DSHC1` container; each
component stores its own source-free sub-recipe plus a rigid placement
transform. Single-component input keeps the existing structural and generic
curve-field behavior unchanged.

## Detection, classification and integration

- `solver/components.go`: exact-position vertex welding, deterministic
  vertex-connected component splitting (first-triangle stable order), and
  `AnalyzeConnectedComponents`. Each component must be a closed, outward,
  consistently wound, non-self-intersecting manifold shell with one connected
  component and its own Euler characteristic (a torus keeps Euler 0).
- Pairwise classification rejects explicitly, before any reconstruction:
  - **intersecting** solids: proper inter-component triangle crossings;
  - **touching** solids: overlapping bounds with zero/near-zero surface
    separation;
  - **nested cavity shells**: a closed component wholly inside another
    (ray-parity containment check, independent of winding);
  - any remaining overlapping-AABB pair is rejected conservatively as
    ambiguous topology. No repair, cap, merge, reorientation or re-tessellation
    of input geometry is performed.
- `solver/general.go` has one minimal hook inside the existing
  `AutoStructural` branch. Multi-component input is checked early. For
  disjoint valid solids it calls the component builder; for declined input it
  emits an explicit warning naming the rejection and falls back to the
  existing generic curve-field path. Rejected multi-component input is not
  passed to the single-shell structural detectors, so touching/intersecting
  solids cannot be silently reinterpreted or merged. A nested negative also
  records the skipped single-shell candidate warnings for compatibility with
  the prior stepped/revolution holdout drivers.
- `solver/components_build.go`: per-component reconstruction tries verified
  straight extrusion (`DSHX1`), stepped prismatic (`DSHX2`), surface of
  revolution (`DSHR1`), constant arc sweep (`DSHS1`), variable sweep
  (`DSHS2`) and finally the general curve-field (`DSHM2`/`DSHM3`) path for
  arbitrary disjoint closed components. For a low component budget where the
  sweep builders' own budget gate rejects, the component path retries the
  sweep geometry-first so the model can honestly report `GeometryPassed=true`
  with `TargetMet=false`; overall and per-component target flags are never
  relaxed.
- Deterministic target allocation (`AllocateComponentTargets`): `T` is split
  by input component triangle share with a floor of 4 triangles per component;
  remaining triangles use largest-remainder integer allocation with ties by
  component index, so the per-component targets sum to `T` exactly. If a
  requested target is below `4 * componentCount` the builder uses the
  4-per-component geometry floor, emits a warning, and reports
  `TargetMet=false` (allocation feasibility is recorded in the summary).
- Whole-model strict flags: `GeometryPassed` requires every component and the
  combined mesh to pass all geometry/dimension/signed-volume/topology gates;
  `TargetMet` requires total output triangles `<= T` **and** every component
  `<=` its allocated target (plus feasible allocation); `Reduced` requires
  total output triangles `<` input triangles; `Accepted` requires geometry +
  target + reduced. Occupancy remains a diagnostic, not a gate.

## Independent validation

Every final decoded component mesh and the combined decoded mesh are validated
after the same float32 STL round-trip/weld used for output:

- per component: bounds/dimensions, signed volume, closed manifold topology,
  Euler/components, degenerates/duplicates/pinched/winding, source/output
  crossings, forward/reverse/curvature/worst-local-bin P95;
- combined mesh: exact component count and Euler characteristic, combined
  bounds, summed signed volume and cross-check against the physical
  surface-equivalent allowance, no cross-component crossings, no self or
  combined crossings, combined topology/manifold checks, and combined worst
  local P95. Occupancy is computed for diagnostics only.

Reports add `Components` (one entry per component, including its target,
sub-recipe magic/bytes, mode, topology, dimensions, volume, validation, detail,
P95s, flags, warnings, timing and rigid transform) and `ComponentSummary`
(counts, Euler, bounds, summed volumes, cross-component crossings, worst local
P95, target sum/feasibility) to the normal CLI report JSON. The CLI also prints
one line per component and a combined summary line. `cmd/componentbench` is
now a thin wrapper over `solver.Build` and emits the same normal `.dsh.gz`,
`.stl` and report artifacts instead of a zip of ad-hoc per-component recipes.

## DSHC1 composite recipe

Uncompressed payload (gzip-wrapped as the normal `.dsh.gz`):

```text
magic "DSHC1\0\0\0" (8 bytes)
uint32 little-endian componentCount
repeat componentCount:
    12 x float64 little-endian: row-major 3x3 rigid rotation + translation
    uint32 little-endian subRecipeLength
    subRecipe bytes: one complete uncompressed source-free inner container
                     DSHX1 | DSHX2 | DSHR1 | DSHS1 | DSHS2 | DSHM2 | DSHM3
```

The decoder validates the rigid rotation (`det=+1`, orthonormal), bounds each
sub-recipe and rejects trailing data/unknown outer or inner magic. Each inner
sub-recipe is decoded through the normal `SolveDeshimator` container path, then
its rigid transform is applied and the component meshes are concatenated in
deterministic component order. `pack` builds the output STL from the same
self-decode used by `unpack`, so replay is byte-identical (SHA-256 match) with
no source mesh. No source triangles, positions or indices are stored; only
mathematical sub-recipes and one rigid placement (currently an identity
rotation plus the component's deterministic world anchor translation, because
each component sub-recipe is fit in its source orientation) are stored.
Old DSHC1-unaware readers fail on the unknown magic (`DSHC1` is not any
DSHM/DSHX/DSHR/DSHS magic); malformed or future `DSHC2` headers also fail
loudly in `SolveDeshimator`.

## Independent fixtures

`gen_components.py` is an independent Python standard-library generator (no Go
solver code) that triangulates analytic closed shapes directly, verifies each
component is a closed oriented manifold, places components with rotations and
3-axis translations, writes binary float32 STL and records hashes/component
bounds in `fixtures/manifest.json`. It copies the read-only
`research/holdouts/independent-components/fixtures/syn_disconnected_solids.stl`
(3 components, SHA-256
`5cf59f56390d6dbdcb600b4e9fc4df9f640983bf5ea827babbb237ad3443fc12`) to
`fixtures/syn_disconnected_solids.stl`.

Generated fixtures (18 files, 5.4 MB; only the independent synthetic three-solid reference is tracked, regenerate the others with the
generator):
- Mixed-family positive pairs, each in `base`, `rot_shift` (different
  arbitrary 3-axis rotation per component + x/y/z translation), and
  `size_ratio_small_large` (one component much smaller than the other):
  - `cube_sphere`: subdivided cube + dense sphere (DSHX1 + DSHR1)
  - `cylinder_torus`: cylinder + dense torus (DSHX1 + DSHR1; torus Euler 0)
  - `stepped_cone`: stepped block + cone (DSHX2 + DSHR1)
  - `swept_shaft_ellipsoid`: asymmetric pentagon curved sweep + ellipsoid
    (DSHS1 + DSHR1)
- General fallback pair `freeform_blob_cube` (`base`, `rot_shift`): smooth
  non-axisymmetric blob reconstructed by per-component curve field (DSHM2) +
  cube (DSHX1), demonstrating arbitrary disjoint closed components beyond
  analytic families.
- Copied `syn_disconnected_solids` (344 triangles, 3 components: two boxes +
  one 320-triangle revolution solid).
- Negative controls: `negative_intersecting` (two overlapping boxes with
  proper surface crossings), `negative_touching` (face-contact boxes with
  distinct vertices so welded connectivity still yields two components), and
  `negative_nested` (inward-wound cavity shell wholly inside an outer closed
  shell).

## Validation commands and results

Exact commands run in this workspace (with writable workspace caches for the
sandbox):

```sh
export TMPDIR="$PWD/results/tmp" GOCACHE="$PWD/results/go-cache" GOMODCACHE="$PWD/results/gopath"
python3 research/holdouts/independent-components/gen_components.py \
  research/holdouts/independent-components/fixtures
go build -o results/bin/deshimator ./cmd/deshimator
python3 research/holdouts/independent-components/validate_components.py \
  --fixtures research/holdouts/independent-components/fixtures \
  --output research/holdouts/independent-components/validation.json \
  --detail 3000 --build-dir "$PWD/results/bin"
```

`validation.json` summary (18 fixtures, relative goal `.00277`, 30%-of-input
target protocol, detail 3000):

- **15/15 positive fixtures** passed geometry, all per-component gates,
  combined gates, exact component-count checks and DSHC1 audit;
- **12/15** passed the strict 30%-of-input target (`Accepted=true`);
  **3/15** are honestly geometry-only target misses (`GeometryPassed=true`,
  `TargetMet=false`, `Accepted=false`): the two freeform curve-field blob
  cases and `syn_disconnected_solids` (two exact 12-triangle boxes cannot fit
  in 7-triangle shares and the 320→190 revolution component exceeds its
  90-triangle share);
- **15/15** positive pack/unpack STL SHA-256 match;
- **6/6 low-budget negatives** (`target = 4 * components`: 8 or 12) had
  `GeometryPassed=true`, `TargetMet=false`, `Accepted=false`, all component
  targets exactly 4 and `AllocatedTargetSum == target`;
- **3/3 negative controls** were rejected by component analysis with explicit
  warnings (`intersect`, `touch`, `nested`), did not select
  `analytic-components`, fell back to the generic curve-field path, and were
  not accepted (geometry-passed=false). No caps/repairs were invented.

Selected results from `validation.json` (current run; timings vary):

| fixture | in tris | target | out tris | geometry | targetMet | accepted | components (targets) | recipe B | STL B | elapsed ms | area P95 / goal |
| --- | ---: | ---: | ---: | :---: | :---: | :---: | --- | ---: | ---: | ---: | --- |
| cube_sphere__base | 9456 | 2837 | 2604 | true | true | true | #0 DSHX1 432->12 (133); #1 DSHR1 9024->2592 (2704) | 514 | 130284 | 438.0 | 0.05410 / 0.24133 |
| cube_sphere__rot_shift | 9456 | 2837 | 1772 | true | true | true | #0 DSHX1 432->12 (133); #1 DSHR1 9024->1760 (2704) | 742 | 88684 | 413.2 | 0.09800 / 0.34438 |
| cube_sphere__size_ratio_small_large | 9456 | 2837 | 2404 | true | true | true | #0 DSHX1 432->12 (133); #1 DSHR1 9024->2392 (2704) | 728 | 120284 | 428.7 | 0.10289 / 0.35222 |
| cylinder_torus__base | 13184 | 3956 | 3268 | true | true | true | #0 DSHX1 640->88 (196); #1 DSHR1 12544->3180 (3760) | 549 | 163484 | 666.6 | 0.11491 / 0.28067 |
| cylinder_torus__rot_shift | 13184 | 3956 | 2322 | true | true | true | #0 DSHX1 640->72 (196); #1 DSHR1 12544->2250 (3760) | 701 | 116184 | 702.2 | 0.16908 / 0.39995 |
| cylinder_torus__size_ratio_small_large | 13184 | 3956 | 3068 | true | true | true | #0 DSHX1 640->52 (196); #1 DSHR1 12544->3016 (3760) | 688 | 153484 | 721.7 | 0.10188 / 0.37319 |
| stepped_cone__base | 640 | 192 | 112 | true | true | true | #0 DSHX2 256->28 (78); #1 DSHR1 384->84 (114) | 567 | 5684 | 250.3 | 0.03543 / 0.28248 |
| stepped_cone__rot_shift | 640 | 192 | 106 | true | true | true | #0 DSHX2 256->28 (78); #1 DSHR1 384->78 (114) | 852 | 5384 | 258.2 | 0.04170 / 0.33056 |
| stepped_cone__size_ratio_small_large | 640 | 192 | 78 | true | true | true | #0 DSHX2 256->28 (78); #1 DSHR1 384->50 (114) | 843 | 3984 | 241.0 | 0.00303 / 0.37975 |
| swept_shaft_ellipsoid__base | 10930 | 3279 | 2826 | true | true | true | #0 DSHS1 1810->106 (546); #1 DSHR1 9120->2720 (2733) | 1210 | 141384 | 736.1 | 0.11297 / 0.36097 |
| swept_shaft_ellipsoid__rot_shift | 10930 | 3279 | 2750 | true | true | true | #0 DSHS1 1810->86 (546); #1 DSHR1 9120->2664 (2733) | 1308 | 137584 | 706.1 | 0.12084 / 0.51387 |
| swept_shaft_ellipsoid__size_ratio_small_large | 10930 | 3279 | 2742 | true | true | true | #0 DSHS1 1810->76 (546); #1 DSHR1 9120->2666 (2733) | 1367 | 137184 | 716.0 | 0.16597 / 0.40760 |
| freeform_blob_cube__base | 4400 | 1320 | 2412 | true | false | false | #0 DSHM2 3968->2400 (1187); #1 DSHX1 432->12 (133) | 96424 | 120684 | 4997.8 | 0.06076 / 0.22439 |
| freeform_blob_cube__rot_shift | 4400 | 1320 | 2530 | true | false | false | #0 DSHM2 3968->2518 (1187); #1 DSHX1 432->12 (133) | 97204 | 126584 | 5377.8 | 0.06113 / 0.33932 |
| syn_disconnected_solids | 344 | 104 | 214 | true | false | false | #0 DSHX1 12->12 (7); #1 DSHR1 320->190 (90); #2 DSHX1 12->12 (7) | 562 | 10784 | 211.1 | 0.25302 / 0.38180 |

Positive recipe sizes are 514–1367 bytes for analytic component sets; the
general per-component curve-field fallback (`DSHM2` blob) is 96–97 kB. STL
outputs are 3,984–173,384 bytes (input fixtures 1.3 kB–644 kB). Combined
cross-component crossings are 0, component count/Euler are exact, summed signed
volume and dimensions pass, and combined worst local P95 is below the source
unit goal in every positive case (full per-component fields in
`validation.json`).

### Existing regression suites

Commands/results on this branch:

- `go vet ./solver ./cmd/...`: clean (no output).
- `go test ./solver ./cmd/... -count=1`: **PASS** (`ok deshimator/solver
  28.001s`, `ok deshimator/cmd/operationdiscover 0.005s`; all other cmd
  packages build cleanly).
- Targeted existing suites (`extrusion` including through-hole/perforated
  plate, `stepped`, `sweep` constant/variable, `revolution`, `boundary-trim`):
  **28 top-level + subtests PASS, 0 FAIL** (`results/existing-suites.log`,
  `ok deshimator/solver 20.7s`).
- Independent 21-fixture straight-extrusion adversarial suite (`gen_synth.py`
  + `extrudebench -relative .00277`): **21/21 geometry, dimensions and volume
  pass**, 21/21 mode `analytic-extrusion`; normal CLI `-auto-structural` also
  returns 21/21 geometry-pass (14 single-component `analytic-extrusion`, 7
  disjoint `two-boxes` routed to the new `analytic-components` mode). Strict
  30% target is not met on the 12-triangle boxes/two-boxes, honestly reported.
- Stepped-prismatic external validator (`validate_stepped.py`): **9/9
  positives all gates + exact replay; 4/4 negatives declined** (hollow nested
  box now rejected explicitly by the independent-component relation check
  before single-shell candidates, still `curve-field` fallback).
- Surfaces-of-revolution external validator (`validate_revolution.py`, detail
  4000): **18/18 positive geometry/replay; 6/6 negatives declined; 4/4
  freeform fallback warnings**. Nested shells get the explicit component
  rejection warning and generic curve-field fallback.
- The existing solver unit tests (`solver/components_test.go` plus the new
  component tests) cover welded splitting, deterministic min-4 largest-
  remainder allocation, relation classification (disjoint/single/touching/
  intersecting/nested/open), mixed extrusion+revolution build with rotations,
  strict-target low-budget flags, auto-structural rejection fallback warning,
  malformed/legacy DSHC1 handling, and unchanged single-component behavior.

## Limits

- Independent-component reconstruction is opt-in via `-auto-structural` and
  requires at least two exactly vertex-disjoint, clean outward closed manifold
  shells. Open, non-manifold, self-intersecting, pinched, inconsistently wound
  or inward components are rejected rather than repaired. Intersecting,
  touching, nested and conservatively overlapping-AABB components are rejected
  with explicit reasons; no merge, cap, boolean, or topology repair is done.
- Exact-position welding merges solids that share exact vertices/edges into
  one component; such input falls through the existing single-component
  behavior and is not treated as a disjoint assembly.
- AABB overlap is a conservative rejection even if the two surfaces are
  disjoint (e.g. interlocking shapes). Pairwise containment uses deterministic
  ray parity; touch detection uses vertex-to-surface separation with a
  deterministic relative tolerance.
- Boundary trim, source-detail and single-component structural/curve-field
  behavior are unchanged; component mode declines those special modes.
- General component reconstruction uses the existing curve-field solver as a
  fallback per component. That is slower and produces larger recipes (tens of
  kB for the blob fixture) and may miss tight targets, but still passes all
  geometry gates or the component is declined and the whole model falls back
  with a warning.
- The composite container is versioned `DSHC1`; pre-feature readers reject it
  loudly as an unknown Deshimator version. `DSHC1` stores rigid placement
  transforms (currently identity rotation + deterministic anchor translation)
  and source-free sub-recipes only. P95/max samples are not formal Hausdorff
  guarantees; occupancy is diagnostic only. Always inspect critical output.

## Integration audit on Apple M3

Fresh regeneration and normal CLI validation independently reproduced 15/15 positive geometry passes and exact replay, 12/15 strict acceptances, 6/6 impossible-budget checks and 3/3 invalid assembly rejections; see validation-m3.json. A separate 25,000-detail run on the 344-triangle external three-solid holdout reduced it to 264 triangles at a target of 103, 562 recipe bytes, area P95 0.244, local P95 0.307, goal 0.382 source units, exact STL replay; dimensions, volume and topology pass. This is a geometry-only result, not strict acceptance. Replay SHA-256: 856e7a8d6eefd50b04e6f31c8ca33fa9f589dd841f7a4cc9a9fed6a8fb2dc5a7. The integration also prevents malformed-index component splitting and avoids unnecessary full component geometry analysis on a single shell. Only the external synthetic holdout is tracked; generated fixtures can be reproduced from the documented generator.

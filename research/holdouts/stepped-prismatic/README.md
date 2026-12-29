# Stepped / prismatic structural reconstruction

This directory records independent fixtures and validation results for the
opt-in stepped/prismatic analytic path. Detection and reconstruction are
implemented in `solver/stepped_prismatic.go` and `solver/stepped_build.go`,
The original DSH prototype used `DSHX1`; integrated research now emits `DSHX2` for stepped solids (legacy prototype playback supported). Each recipe stores
only mathematical planar profiles (circles or simple polygons), axial tier
bounds, an orthonormal support frame and the normalized coordinate transform;
no source triangles are copied.

## Fixtures

`gen_stepped.py` writes binary-float32 STL fixtures using only the Python
standard library. Source meshes are built independently from the Go recipe
generator: caps are center fans, walls are split triangle quads, and transition
faces are radial annulus quads. All source meshes are closed manifold shells.

```sh
python3 research/holdouts/stepped-prismatic/gen_stepped.py \
  research/holdouts/stepped-prismatic/fixtures
```

Positive fixtures: `shoulder_block` (40x30 base + 24x18 upper shoulder),
`stepped_flange` (disc flange r=18 + hub r=9 + upper boss r=4),
and `stacked_cylinders` (narrow base, wider middle, narrow top; exercises both
nesting directions). Each has `base`, `rot_scale_shift` (Rz37*Ry-21*Rx19,
scale 3.7, translation (123.4,-56.7,89.1)) and `scale0.04_shift` variants.

Negative controls: `draft_block` (frustum/taper), `bevel_block` (vertical walls
plus sloped chamfer band), `freeform_sphere`, and `hollow_box` (fully enclosed
inner cavity shell).

Fixture hashes, bounds, triangle counts and signed volumes are in
`fixtures/manifest.json`.

## Gate validation

Build the CLI and run the validator (it invokes `pack -auto-structural` and
`unpack`, checks every gate and compares STL SHA-256):

```sh
go build -o /tmp/deshimator ./cmd/deshimator
go build -o /tmp/extrudebench ./cmd/extrudebench
DESHIMATOR_BIN=/tmp/deshimator python3 \
  research/holdouts/stepped-prismatic/validate_stepped.py
```

The exact result record is `stepped-validation.json` (at relative goal
`.00277`, target 600, detail 5000). All 9 positive fixtures passed:

- mode `analytic-stepped`, source-free, geometry-passed, reduced and accepted;
- area, reverse, high-curvature and worst-bin P95 all below the source-unit
  goal; dimension and applicable material-volume gates passed;
- output topology closed manifold (`Boundary=0`, `NonManifold=0`,
  `Degenerate=0`, `DuplicateFaces=0`, `Components=1`, `Euler=2`);
- `deshimator unpack` of each `.dsh.gz` reproduced the pack STL byte-identically
  (matching SHA-256).

| fixture | triangles | recipe bytes | area P95 / goal | worst-bin P95 / goal | volume change | max dim error |
|---|---:|---:|---:|---:|---:|---:|
| shoulder_block__base | 128 -> 28 | 237 | ~0 / 0.144988 | ~0 / 0.144988 | 0% | 0 |
| shoulder_block__rot_scale_shift | 128 -> 28 | 543 | 7.0e-6 / 0.536456 | 8.0e-6 / 0.536456 | +1.5e-5% | 3.8e-6 |
| shoulder_block__scale0.04_shift | 128 -> 28 | 340 | ~0 / 0.005800 | ~0 / 0.005800 | 0% | 0 |
| stepped_flange__base | 1152 -> 524 | 334 | 0.034275 / 0.102183 | 0.043095 / 0.102183 | -0.2683% | 0 |
| stepped_flange__rot_scale_shift | 1152 -> 524 | 460 | 0.127668 / 0.378077 | 0.166328 / 0.378077 | -0.2683% | 0.02844 |
| stepped_flange__scale0.04_shift | 1152 -> 524 | 371 | 0.001371 / 0.004087 | 0.001724 / 0.004087 | -0.2683% | 0 |
| stacked_cylinders__base | 1152 -> 536 | 323 | 0.018701 / 0.056361 | 0.022965 / 0.056361 | -0.2534% | 0.02436 |
| stacked_cylinders__rot_scale_shift | 1152 -> 536 | 444 | 0.069095 / 0.208535 | 0.087803 / 0.208535 | -0.2534% | 0.08915 |
| stacked_cylinders__scale0.04_shift | 1152 -> 536 | 369 | 0.000748 / 0.002254 | 0.000918 / 0.002254 | -0.2534% | 0.000974 |

All four negative controls were declined by the stepped detector and fell back
to the generic curve field with an explicit warning; zero emitted a stepped
recipe or filled the enclosed cavity. The exact warning and standalone
`extrudebench -mode stepped` decline message are recorded in
`stepped-validation.json`.

## Regression coverage

`go test ./solver ./cmd/...` includes:

- shoulder block, stepped flange and stacked coaxial cylinders across base,
  arbitrary 3-axis rotated/scaled/translated, tiny-scale and huge-scale
  variants, checking all validation gates, topology, recipe JSON roundtrip and
  byte-identical DSH replay;
- negative controls draft, bevel, freeform sphere and hidden cavity;
- invalid/degenerate recipes (bad frames, non-contiguous/zero bounds, bad
  circles/polygons, self-intersections, non-nested transitions, ambiguous
  containers);
- `-auto-structural` selecting stepped after straight rejection, and falling
  back to the generic curve field with both rejection messages retained.

The existing 21-fixture synthetic straight-extrusion suite was rerun with
`-auto-structural` (see `synthetic-21-auto-structural.json`): 21/21 geometry
pass, 21/21 selected `analytic-extrusion` first, 21/21 exact byte replay.

## Limits

- Stepped detection currently requires one connected closed shell,
  axis-parallel side walls and planar caps/transition faces. Through-holes,
  enclosed cavities, multi-shell/disconnected stacks, draft/taper, chamfers,
  bevels and freeform surfaces are declined rather than approximated or filled.
- Adjacent tier profiles must be strictly nested; partially overlapping
  profiles, touching tiers and arbitrary planar boolean transitions are not
  reconstructed.
- Segment extraction assumes a single outer loop per slab (no non-circular
  holes or nested profiles within a tier). Circle tessellation is derived from
  the normalized accuracy goal, so tighter goals increase triangle counts.
- Detection/reconstruction stays opt-in via `-auto-structural`; the generic
  curve-field path is unchanged and there is no source-detail fallback.

## Independent integration review

The DSH b1de412 patch was integrated with the earlier multi-hole solver and recent boundary/format fixes. A separate 3D occupied-cell stepped fixture (no profile tessellation code in its source generator) initially failed due section planes passing through regular mesh vertices; deterministic interior probe and duplicate removal fixed it. Base and rotated variants both reduce 1680→44 triangles with correct volume (1092 source units cubed), strict accepted and exact replay. Direct structural API now honors relative goal; safer circle proposal and budget-directed multi-candidate tessellation sweep preserve independent validation. The full 12 variant unit test now passes at the actual relative tolerance. Integrated CLI retests 9/9 geometry, applicable volume/dimensions, exact replay, 3/9 strict target; 4/4 negative controls correctly refuse. Circle fixtures improved to 416 triangles, above the requested 346; do not count as strict passes. See integrated-cli-results.json. Existing straight extrusion tests also pass. No source STL files are published in this result. Remains research-only pending more external cases.

# Go CAD local support-slab composition

2026-12-31, branch `experiment/dsh-local-cad-composition-20261231`.
The prerequisite helper restore is commit `13746d6`; this change sits on top
of it and does not touch `main` or push anything.

## What changed

* `research/cad/solve/compose.go` adds a measured support-slab route. It uses
  planar support levels plus axial extents of measured regions to split a
  part into feature-bounded intervals. Each interval is built from its own
  measured closed section loops, with outer material and local holes, and the
  intervals are unioned. It requires neither a global simple sweep, a single
  loop, nor an analytic family.
* A linear sweep is accepted only when the middle section is the midpoint of
  the two outer construction sections and two held-out sections match
  geometrically. Straight features whose facet sampling changes along the
  axis use a geometric constant-section fallback instead. Competing directions
  are ranked by held-out residual and then operation complexity.
* `research/cad/solve/surfaces.go` keeps the existing enclosure/hull route as
  the winner when it succeeds; support-slab composition is the fallback.
* `research/cad/solve/radial.go` keeps a shallow near-axis cap flat inside
  the same chord budget when it is also small relative to the first measured
  ring. This removes the singular pole that produced boundary, non-manifold,
  degenerate and contact defects in low-poly radial outputs.
* Section sampling now removes consecutive duplicate samples before
  collinear-point simplification, uses a near-float-noise collinearity
  tolerance rather than the fit tolerance, retries just off empty or
  degenerate tessellation seams, and validates extrapolated profiles before
  accepting a linear slab. These changes came from a pre-committed blind
  evaluation on the public feature-routes holdout set described below.
* Detection stays in Go; BRepJS/OCCT remains only the native construction and
  serialization backend. No fixture names, source face IDs or hand-tuned
  geometry are used in production.

## Commands

```sh
export GOWORK=$PWD/go.work
export GOCACHE=$PWD/.tools/go-cache
export GOTMPDIR=$PWD/.tools
export CADIR_BREPJS_NODE_MODULES=$PWD/research/cad/node_modules
go test ./cmd/cadgraph ./research/cad/solve ./research/cad/operations ./research/cadir/... ./research/cad/connectivity -count=1
go run ./cmd/cadgraph discover -in ../input/simple-gear-wheel.stl -out .dsh-scratch/cad-baseline/run/gear
```

Baseline and final artifacts were produced by the compiled CLI in
`.dsh-scratch/cad-baseline/prereq-capfix-20261231T1310` and
`.dsh-scratch/cad-baseline/final3-20261231T1700`. Baseline is the tree with the
recovered helper restored but before composition and radial changes.

## Supplied inputs: baseline to new

| Model | Baseline accepted/parts | New accepted/parts | Verified | Candidate | Detected | Native proximity | Whole certified | New seconds |
|---|---:|---:|---:|---:|---:|---:|---|---:|
| 3DBenchy | 0/2 | 0/2 | 0 | 1.00000 | 0.65375 | 0.95917 | false | 37.7 |
| 3DTrenchy | 3/4 | 3/4 | 0.28246 | 0.28246 | 0.43231 | 0.28246 | false | 27.7 |
| spacer | 1/1 | 1/1 | 1.00000 | 1.00000 | 1.00000 | 1.00000 | true | 1.7 |
| simple-gear-wheel | 0/1 | **1/1** | **1.00000** | 1.00000 | 1.00000 | 1.00000 | **true** | 1.9 |
| ceramic-pot | 0/1 | 0/1 | 0 | 0 | 0.14636 | 0 | false | 0.1 |
| utah-teapot-solid | 0/1 | 0/1 | 0 | 0 | 0.03170 | 0 | false | 0.2 |
| LowPoly_Trenchy | 0/3 | 0/3 | 0 | **0.25350** | 0.43121 | **0.25343** | false | 21.9 |

Notes:

* The gear changed from structurally missing to a verified `support-slab`
  solid: 768 triangles, one closed component, zero boundary/non-manifold/
  degenerate/duplicate faces and zero crossings, volume `0.82500197829236`
  (source `0.82500197829236`), held-out P95 about `2.5e-16` in both
  directions.
* In LowPoly_Trenchy the two radial wheels changed from **rejected** to valid
  candidates. Each is one closed component with zero topology defects.
  Candidate area is 25.35% of the assembly. Held-out P95 is about
  `0.01966/0.01904` and `0.01966/0.01920`; the remaining reason is
  `sampled peak error exceeds goal` (about `0.0584/0.0535` against a `0.0501`
  goal). They are not claimed as verified.
* Benchy, Trenchy and the spacer retain their previous status, component
  count, area fractions and native geometry. The Trenchy wheels and
  section-sweep component remain verified.
* Pot and teapot still discover no planar support pair; their detection and
  missing status are unchanged.

## Generated and transformed checks

* `TestGeneratedMixedFeatureExamples` emits three known solids from the
  pinned kernel: the filleted drilled block, a planar blind-pocketed block,
  and the tapered loft. All must be whole-assembly certified, closed with
  zero defects, pass the bidirectional geometry/volume gates, and match their
  analytic volumes within 0.1%. The filleted block and tapered loft are also
  checked under the existing oblique rotation, uniform scale, translation and
  triangle-reordering transform. Canonical and replay graphs and native
  exports must have identical hashes.
* A transformed gear (oblique, scaled, reordered) certified 1/1 with
  `verified 1.00000` through the existing corpus roundtrip.
* Direct gear replay produced an identical `graph.json` and identical output
  STL hash
  `d1c9ee58d207d87af9d1a9d82e49373e285ed4fc2d4411a2603599fbcf2965a5`.
* The focused Go suite (including native kernel checks) and `go vet` pass.
  The generated test takes about 27 s; the full focused suite about 32 s in
  this workspace.
* `TestSectionSeam` constructs a dense circular prism with a mid-height
  vertex ring and duplicated samples. It checks that the seam station and the
  smoothed-loop path both preserve the cross-section area; this catches the
  exact regression without a large fixture.

## Public holdout evaluation

After the supplied-fixture matrix and generated tests were committed, an
unused local public set was evaluated without tuning: the ten
`research/holdouts/feature-routes/fixtures` meshes, consisting of five shapes
in base and `rot37_scale_trans` variants. They were generated by that
directory's own analytic fixture generator and are tracked in this repository;
no private scans were used.

The initial evaluation was genuinely blind and failed as follows:

* `close_folds`: both parts verified in both variants.
* `gear`: both variants were missing; the strongest axis stopped at an empty
  section on a mid-height tessellation ring.
* `rounded_box`: missing; seam empty sections and later section-profile
  variation of about `0.039` / `0.0756`.
* `torus`: missing because no planar support pair exists.
* `cylinder`: the source is not a closed solid (104 open boundary edges), so
  it is outside the solid-reconstruction scope.

That blind evaluation exposed generic defects rather than a model-specific
necessity: corner simplification was erasing dense smooth loops, duplicate
seam samples survived, the retry distance was too small, and extrapolated
profiles could collapse into zero-span curves. The fixes listed under "What
changed" were applied generically. Post-fix results on the same set:

| Holdout fixture | Result |
|---|---|
| gear__base | 1/1 verified, `support-slab`, 2044 tris, volume 79.9096, P95 0/0 |
| gear__rot37_scale_trans | 1/1 verified, `support-slab`, 2044 tris, volume 392.5958, P95 5e-7/5e-7 |
| close_folds__base / rot37_scale_trans | 2/2 verified parts in each variant |
| rounded_box__base / rot37_scale_trans | missing; section profile varies by 0.039 / 0.0756 |
| torus__base / rot37_scale_trans | missing; no planar support pair bounds the part |
| cylinder__base / rot37_scale_trans | missing; source is an open shell, not a solid |

The gear and rounded-box holdout cases were used to diagnose and fix the
generic seam/tolerance defects, so these post-fix results are no longer a
blind holdout and are not presented as one. The initial failure list above is
the blind result. Raw CLI artifacts for the initial and post-fix runs are in
`.dsh-scratch/cad-baseline/holdout-20261231T1450` and
`.dsh-scratch/cad-baseline/holdout7-20261231T1645` (ignored).

## Unresolved blockers

* **Trenchy and LowPoly body**: their strongest support direction first fails
  at an interior station with 5 and 4 disconnected material components
  respectively. Section composition currently accepts one material component
  per section; composing across disconnected components and their adjacency
  is the next general extension.
* **Pot and teapot**: no planar support pair bounds the part. They need local
  freeform/axisymmetric decomposition, not a new whole-part family or a
  larger sweep cap.
* **Rounded boxes / torus**: the rounded boxes expose real curved section
  variation (`0.039` / `0.0756`) beyond the local constant/linear tolerance;
  the torus has no planar supports. Freeform multi-section fitting and
  axisymmetric/torus local decomposition remain open.
* **Kernel remeshing of curved features**: adding a blind pocket to the
  filleted, bored block causes OCCT to retessellate the existing bore/fillet.
  Sections along the strongest direction then vary by about `0.966 mm`, so
  support-slab returns a missing result instead of accepting a distorted
  solid. A future route must refit local cylinders/fillets analytically or
  fit multiple sections rather than relying on one representative section.
* **LowPoly wheels**: valid but not verified; peak error is still slightly
  over the goal. Benchy remains an uncertified candidate because its source
  topology is defective.
* Support-slab currently handles single-component sections with linear or
  constant profiles. Detected cuts, trims, fillets and reliefs are reported
  in an ambiguous graph question as independent evidence; they are not all
  consumed by native composition. Curved multi-section lofts, local blends
  and cross-component welding remain open.
* The oblique variant of the generated blind-pocketed block is not a complete
  case in the pre-existing section-sweep path and is therefore not asserted
  as a positive gate.

## Trenchy body: coarse native candidate and visual QA (2026-12-31)

The multiple-material-island cut, deterministic island correspondence and one
coarse native multi-profile loft are committed at `429ad99`. On `3DTrenchy`
the body becomes a single closed native solid with 721,448 triangles and **zero**
boundary, non-manifold, degenerate or crossing defects; the independent audit
therefore reports it as a **candidate**, not verified. The audit also reports a
source defect (one degenerate triangle on the body), so that audit can never
mark this body verified even if the fit improves.

Coarse body evidence, both recorded presets:

- The solver default is **17 measured stations** of 286 valid feature levels
  (`defaultCoarseStations`). The compact **9-station** alternative is retained
  through `solve.Options{CoarseStations: 9}` and the CLI flag
  `-coarse-stations 9`. Both use 62-point simplified sections and the same
  `0.3796` simplification budget. Both graphs flag the same omissions: 28
  extra material islands on 11 levels, 66 interior holes on 42 levels and 11
  fragmented levels using a nearest single-island proxy. Geometric midpoint
  deviation reaches `5.594` for 9 stations (8 intervals over target) and
  `5.81` for 17 stations (16 intervals over target).
- Both outputs are single closed components with zero boundary, non-manifold,
  degenerate or crossing defects and Euler 2. The independent audit reports
  both as **candidates**: the source has one degenerate triangle, so this
  audit can never mark the body verified.
- The 17-station variant was briefly reverted on visual-quality grounds and
  then restored: fidelity progress must not be discarded solely for
  tessellation density. Both alternatives are compared and kept; the selection
  below uses topology, bidirectional/global/local/peak error and volume, plus
  the QA renderer, not mesh size alone.

| Metric | 9-station compact | 17-station default |
|---|---:|---:|
| output triangles | 721,448 | 1,132,946 |
| topology | 1 closed component, 0 boundary/non-manifold/degenerate/crossings, Euler 2 | same |
| source→output P95 / P99 / max | 1.5076 / 2.5529 / 4.0412 | 0.9544 / 2.2008 / 4.2088 |
| output→source P95 / P99 / max | 1.2690 / 2.2418 / 4.4297 | 0.9815 / 2.0934 / 4.4360 |
| local worst P95 | 3.5239 | 3.7296 |
| volume delta / relative | +597.74 / +1.814% | +722.01 / +2.191% |
| QA centroid P95 / max | 1.520 / 3.153 | 0.9354 / 2.197 |
| QA normal-deviation P95 | 74.3° | 77.5° |

Both were independently built, audited and rendered. Assembly verified area
stays `0.28246`; candidate area fraction is `1.0`. All earlier verified cases
(spacer, gear, Trenchy wheels and section sweep) are unchanged under either
preset.

### Visual QA renderer

`cmd/cadqa` is the repeatable diagnostic companion (it is separate from the
deterministic solver and never feeds geometry back):

```sh
.dsh-scratch/body/cadqa \
  -source ../input/3DTrenchy.stl \
  -candidate .dsh-scratch/body/coarse4/trenchy/exports/part-0000-hull.stl \
  -out .dsh-scratch/body/qa-coarse4
```

It isolates the largest source connected component, then writes
`views.png` (source/candidate three-quarter, side and top),
`residuals.png` (source-surface signed nearest distance, red proud/blue
recessed, plus directional normal deviation), `boundaries.png` (measured
region boundaries in cyan and creases in orange, projected on both meshes),
and `clusters.json` (numeric residuals by measured region and spatial cell).
Boundary and region labels come from generic `meshfeatures` analysis; no model
names or coordinates are used.

Coarse body visual/numeric diagnosis (`qa-coarse4`, 9 stations; `qa-coarse5b`,
17 stations):

- P95 `1.52`, P99 `2.23`, max `3.15` by centroid samples; normal P95 `74.3°`.
  The images, not the P95, show the real problem: the three-quarter body is
  heavily folded/faceted and the plan view has large swept spikes.
- Error is concentrated in the large freeform shell: regions 688 (15.1% of
  source area, 17.5% of error integral), 695 (10.9%, 16.7%) and 714 (5.2%,
  5.8%). Freeform regions carry 73.5% of total error integral.
- The cylindrical wheel wells (`554`/`557`, radius ≈ 4.656) contribute 4.3/4.8%
  of error each and blends `574`/`604` are badly missed. Planar regions carry
  14.3% of error despite exact source planes.
- Spatial clusters point at the wheel-arch/end transitions around
  `x≈-0.7..15`, `y≈382..447`, and the shell around `z≈64..98`; these are the
  locations for local patch frames and guide curves, not another global sweep.
- The 17-station QA pass (`qa-coarse5b`) lowers centroid P95 to `0.9354` and
  max to `2.197`; the largest freeform share falls (region 688 16.5%, 695
  10.9%) while the relatively unresolved cylinders `554`/`557` now dominate at
  ~7.9%/6.7% each. Its views remain visibly folded. The improvement is real and
  preserved, but visual quality still requires local patch geometry.

Next reconstruction direction: per-patch local frames from measured connected
regions, face normals, curvature/flow directions and boundary trajectories
(start with the largest coherent freeform shells and the analytic wheel
wells/blends), match guide curves and parent interfaces from their local
slopes, then extend/intersect/trim/blend. Neon's pattern-aware detector
(`neon-pattern-d07de66.patch`, not merged) supports this: it removes bogus
facet planes (588→448), finds 23 cylinders and two fillets (R≈0.821), and
reports the largest freeform region as 98.6% uniform quad-grid, i.e. pattern
shifts cannot segment it — local curvature/flow guides are required.

### Local patch frames (in progress)

`research/cad/solve/patch.go` adds measured per-region frame candidates from
the area-weighted connected-triangle normal, normal-variation principal
directions, in-plane extent and boundary trajectory, plus a straight-plane
station grid with held-out sample error. `TestLocalPatchFrameEvidence`
(gated by `CADIR_CASE`) runs it on the largest regions and reports:

- Planar region `532` and freeform `687` produce single-chart 9×9 grids with
  held-out P95 `0.0268` and `0.0645`.
- The largest freeform regions `688`, `695`, `714` and planar `131` do **not**
  form a single straight-plane chart: their sections split into 4–28 chain
  endpoints. This confirms that the largest shells need multi-chart splitting
  or intrinsic curvature/flow-line coordinates before they can become native
  local patch solids.

No reconstruction default changes from this work yet; the two coarse presets
remain the valid candidates while local chart splitting and guide curves are
built.

### Chart splitting and native local patch integration

`buildPatchCharts` recursively splits a measured region along the failing
local travel/section direction and re-selects a frame for each piece.
`TestLocalPatchChartEvidence` (gated by `CADIR_CASE`) reports validated chart
coverage. At depth 6 and a minimum chart area of 0.2% of the part, region 688
yields 10 charts covering 33.0% of its area, region 695 seven charts covering
46.8%, and region 714 seven charts covering 60.9%; chart held-out P95 ranges
from about 0.02 to 0.24. Coverage is incomplete and every unvalidated piece is
absent, so this is a partial chart decomposition, not a solved surface.

An experimental native route is now wired behind a generic budget:
`solve.Options{LocalPatches: N}` or `cadgraph ... -local-patches N` (default
0). It starts from the audited coarse hull, selects the largest validated
freeform charts, and emits degree-3 Skin solids offset along each chart's
measured local normal; a fill union adds material up to the measured chart.
Two native findings were required to get here: degree-one Skin bases produce
non-manifold/degenerate STL, and the Skin side order had to be swapped to make
positive-volume solids.

One-chart result (region 687, principal-smooth, area 253.1, coverage 0.88,
held-out P95 0.0645):

| Metric | coarse 17-station | local patch (1 chart) |
|---|---:|---:|
| triangles | 1,132,946 | 1,158,374 |
| topology | valid candidate | **valid candidate** (0 boundary/non-manifold/degenerate) |
| source→output P95 / P99 / max | 0.9544 / 2.2008 / 4.2088 | 0.9493 / 2.2008 / 4.2088 |
| output→source P95 / P99 / max | 0.9815 / 2.0934 / 4.4360 | 0.9947 / 2.1599 / 4.4421 |
| local worst P95 | 3.7296 | 3.7296 |
| volume delta / relative | +722.01 / +2.191% | +777.05 / +2.358% |
| QA centroid P95 / max | 0.9354 / 2.197 | 0.931 / 2.197 |
| QA normal P95 | 77.5° | 77.6° |

The local patch is a measured lateral step, not an overall fidelity win:
source→output P95 improves slightly, but reverse P95/P99, peak, volume drift
and normal deviation are equal or slightly worse. The default therefore stays
coarse17 with coarse9 as the compact alternative.

Round 3 update - signed fill/cut selection:

The coarse hull's ruled station data now classifies each measured chart. A
point is tested against the outer polygon interpolated between the two
adjacent station profiles at its axis level: points outside the coarse hull
mean the fallback is recessed and the chart fills; points inside mean the
fallback is proud and the chart cuts. Charts whose local normal is within
about 25 degrees of the coarse sweep axis (end-cap-like) and charts with a
mixed inside/outside fraction are skipped. Quadric charts (cylinders/cones)
are excluded from this constant-normal slab route; they need axis-aware
analytic patches. The cut face is offset inward by 0.001 times the part scale
to avoid a degenerate Boolean sliver. `TestLocalPatchSignedEvidence` reports
mode, outside fraction, area, coverage and held-out P95 for the selected
charts without running a kernel.

Signed budget comparison (all are valid candidates with clean topology on
`3DTrenchy`):

| chart budget | charts | source->output P95 / output->source P95 | P99 | combined max | volume change |
|---|---|---:|---:|---:|---:|
| 1 | fill 687 | 0.9493 / 0.9947 | 2.2008 / 2.1600 | 4.4421 | +2.358% |
| 2 | + cut 695 | 0.9481 / 0.9745 | 2.1966 / 2.0776 | 4.4627 | +2.257% |
| **3** | **+ cut 695** | **0.9454 / 0.9745** | **2.1922 / 2.0079** | **4.2266** | **+2.168%** |
| 4 | + plane 131 fill | 0.9454 / 0.9873 | 2.1922 / 2.0853 | 4.5512 | +2.204% |
| coarse17 default | - | 0.9544 / 0.9815 | 2.2008 / 2.0934 | 4.4360 | +2.191% |

The 3-chart signed budget is the best measured Trenchy candidate so far: both
bidirectional P95/P99, the combined max and volume improve over coarse17,
while local worst P95 is unchanged at 3.7296. Visual/numeric QA on it
(`qa-patch15`) gives centroid P95 0.921 versus 0.9354 for coarse17, the same
P99 1.929 and max 2.197, and normal P95 77.7 versus 77.5 degrees. Its views
are still visibly folded, so this is an improved candidate for review, not a
solved body. Adding the fourth (plane 131) chart worsens reverse P95 and the
combined max.

Default selection: local patches remain opt-in (`-local-patches`, default 0).
The same generic 3-chart budget on `LowPoly_Trenchy` produced 70 proper
crossings and a rejected body, so making it the default would regress a prior
valid candidate. The coarse17 baseline and coarse9 compact alternative remain
the defaults.

Remaining blockers: quadric wheel wells need analytic axis-based patches;
chart coverage is partial; the fourth/plane patch regresses; multi-chart
interfaces are not blended; region 688 still dominates error; and the measured
P95 improvement has not removed the visual folds.

### Round 4: quadric axis offsets and signed margin evidence

- `offsetChartGrid` now derives cylinder/cone offsets from the fitted local
  model (radial plus cone slope, with the measured `Inward` sign) rather than
  one mean normal. Routing the wheel-well cylinders `554`/`557` through signed
  radial cuts still failed natively: both the 2-chart budget (fill plus one
  cylinder cut) and the 3-chart budget (fill plus two cylinder cuts) produced
  invalid final solids. Cylinder/cone charts therefore remain excluded from the
  slab route; the axis-aware code is retained for future analytic work.
- `coarseBase.signedMargin` measures the signed section-plane distance from a
  chart sample to the coarse hull's interpolated outer polygon (positive
  outside). It is reported in the patch evidence. Ranking charts by
  `area * coverage * |margin|` put region 688 ahead of the 695 cuts; that
  3-chart budget produced 2 degenerate faces, 87 proper crossings and 54
  illegal contacts and was rejected, with worse P95 (`0.979/1.041`). The proven
  `area * coverage * sign certainty` ranking was restored; margin remains
  diagnostic evidence and a near-coincidence filter
  (`|margin| >= 0.0005 * scale`).
- The final code reproduces the best 3-chart signed candidate exactly: a valid
  candidate with 1,208,640 triangles, bidirectional P95 `0.9454`/`0.9745`, P99
  `2.1922`/`2.0079`, combined max `4.2266`, local worst P95 `3.7296` and volume
  change `+2.168%`. The QA pass still shows the folded coarse form; the
  improvement is numeric, not a visual solution. The default remains coarse17
  (with coarse9 compact), and local patches remain opt-in because the same
  3-chart budget rejects `LowPoly_Trenchy` with 70 proper crossings.

### Round 5: local normal fields and margin-sized slabs (reverted)

Two variants were tested against the best 3-chart signed budget:

- A grid-derived local normal field (sign-aligned to each chart's measured
  mean normal and neighbor-smoothed) with slab thickness sized from the
  measured signed margin stayed a valid candidate but was slightly worse:
  P95 `0.9454`/`0.9797`, P99 `2.1922`/`2.0631`, combined max `4.4409`, volume
  `+2.165%`, versus the incumbent `0.9454`/`0.9745`, `2.1922`/`2.0079`,
  `4.2266`, `+2.168%`. Source-to-output P95 was unchanged; reverse P95/P99 and
  peak regressed.
- The same local normal field with the original fixed thickness was rejected
  with 4 illegal contact pairs and 1 coplanar overlap.

Both variants were reverted. The incumbent mean-normal, fixed-thickness signed
route remains the best measured candidate; the local normal field destabilized
the Boolean seams more than it improved curved offsets. The experiment is
recorded here but not retained in the solver.

Additional round-5 calibrations, all reverted:

- Reducing the cut-face inward offset from `0.001 * scale` to `0.0005 *
  scale` was rejected with 3 degenerate faces and worse metrics; the `0.001`
  bias is required for a valid Boolean cut.
- Raising the near-coincidence margin filter to `0.01 * scale` skipped the
  low-margin plane `131` chart. The 4-chart budget then included the large
  region-688 fill after both 695 cuts. That result was rejected with 2
  degenerate faces, 87 proper crossings and 54 illegal contacts. The same
  region-688 fill was also the failing chart in the earlier margin-ranked
  budget, so its slab fill is inherently unstable here regardless of operation
  order. The original `0.0005 * scale` filter is restored, and the proven
  3-chart signed candidate remains the best.

### Round 6: radius-capped quadric tools (reverted)

The wheel-well cylinder cuts had been failing because the 6.07-unit radial
slab exceeded the fitted 4.656 radius and folded through the axis. Capping
quadric slab thickness at 0.8 times the fitted radius produced a valid tool in
isolation (117,682 triangles, zero boundary/non-manifold/degenerate/crossing
defects). The 3-chart budget (fill 687 plus cylinder 557 cut plus cylinder 554
cut) improved local metrics substantially (source-to-output P95 `0.819`, P99
`1.221`, local worst P95 `1.472`, volume `+0.738%`) but was rejected with 91
degenerate faces and 92 proper crossings. A single capped cylinder cut was also
rejected (3 degenerate faces, 92 crossings). The failure is therefore in the
Boolean interaction with the coarse ruled hull, not the radial tool itself.
This route was reverted to preserve the topology-clean 3-chart freeform
candidate; the next construction step is analytic local patch/trim geometry
from the fitted surface subtypes and parent boundaries.

## Neon pattern-aware and freeform subtype integration (2026-12-31)

Neon's two supplied patches were applied on this branch with the DSH solver
changes preserved:

- `../input/neon-pattern-d07de66.patch` (pattern detector and compact
  diagnostics)
- `../input/neon-subtypes-0450406.patch` (44-case freeform subtype detector,
  per-region frames/coefficients/hypotheses, viewer and diagnostics)

Commit `4f659a5` integrates them. The pattern/subtype synthetic and invariance
suites pass, the viewer test passes, and the existing solver/CLI suite passes.
The production `report.json` now carries `Patterns` with
`freeformClassifiedFraction`, `subpatchCount`, subtype area fractions and
compact per-region frame/coefficients/hypotheses/held-out residuals. See
`cmd/cadgraph/SURFACE_SUBTYPES.md` and `cmd/cadgraph/PATTERN_EVIDENCE.md`.

Neon's native end-to-end subtype CLI test is retained in
`cmd/cadgraph/subtypes_diag_test.go` behind the `neonqual` build tag because
its qualification-fixture harness (`buildCadgraphBinary`,
`generateQualificationFixtures`, `seededTransformMesh`) is absent from this
branch; porting that harness is a prerequisite for running that specific test.

Whole-body `3DTrenchy` with the integrated detector:

- 777 regions; 89.38% of freeform area classified; 70 subpatches.
- Top regions: `572` freeform `ruled_loft` (confidence 0.7134, 12 subpatches),
  `581` freeform `ruled_loft` (0.9845, 14 subpatches), `600` freeform `cubic`
  (0.9973, 4 subpatches), `571` freeform `quadratic_elliptic` (0.5283), with
  frames and coefficient arrays available from `Region.Subtype`.
- The coarse fallback remains a valid candidate under the new detector:
  bidirectional P95 `0.9552`/`0.9752`, combined max `4.5588`, volume change
  `+2.137%`. This differs slightly from the pre-integration coarse baseline
  (`0.9544`/`0.9815`, max `4.4360`, `+2.191%`) because the pattern-aware
  segmentation changed the measured levels.
- The previous region-chart local route now rejects under the new
  segmentation (11 degenerate faces, 14 proper crossings; P95
  `0.9401`/`0.9641`). The old valid 3-chart local candidate remains preserved
  at commit `cc5c324`; it is not reproduced by the integrated segmentation.

Next construction work, in order:

1. Expose subpatch face membership and parent boundary loops from the subtype
   decomposition (the current public fields give frame, coefficients, counts
   and adjacency but not per-face subpatch IDs or boundary loops). This is
   required to trim fitted local surfaces to their measured parent regions.
2. Consume the frozen subtype charts instead of the old region-chart splitting:
   evaluate height/axisymmetric/extruded/ruled/cubic winners in their
   `LocalFrame`, emit local native patch solids (skin/loft/extrude/revolve),
   trim them with parent-boundary prisms, and compose by intersection/fill/cut
   against the audited fallback. Validate against held-out residuals and the
   independent native audit, with cadqa visual/residual comparison.
3. Port Neon's qualification fixture harness so the `neonqual` end-to-end test
   runs; keep the 44-case synthetic suite as the active detector floor.
4. Keep both the new coarse fallback and the recorded pre-integration best
   candidate available until the subtype-native composition is validated.

Integrated-fallback visual QA (cadqa rebuilt against the subtype detector):
centroid P95 `0.9385`, P99 `1.929`, max `2.197`, normal-deviation P95 `77.3°`;
top residual regions are now `572` (16.5% of error), `581` (9.3%), cylinders
`419`/`422` (~7.9%/6.7%), and `600` (6.1%). The matched three-quarter, side and
top views are still visibly folded, so the current integrated candidate remains
a valid fallback, not a quality solve. QA artifacts:
`.dsh-scratch/body/qa-neon-coarse2`.

## First native frozen-subtype patch (2026-12-31)

`FreeformSubpatch` now exposes its measured face membership (`FaceIDs`,
in-memory only) and the solver can evaluate the frozen whole-region height
winners in their `LocalFrame`. `TestSubtypeChartEvidence` verifies the
evaluation against Neon's reported residuals and traces parent boundary loops.
For the largest single-chart region (`571`, `quadratic_elliptic`, area 253.1),
the measured maximum residual matches Neon's reported maximum exactly
(`0.251347`), normal agreement is `0.989`, and the parent boundary is one
266-vertex loop.

A new opt-in route, `-subtype-patches N` (default `0`; `solve.Options.
SubtypePatches`), builds native local patches from these frozen charts: it
evaluates the fitted winner in its frame, samples the fitted surface, offsets
it along the fitted normal, trims the slab with the measured parent-boundary
prism by native intersection, and composes by signed fill/cut against the coarse
hull. The trimmed patch alone is a valid solid (42,630 triangles, zero
boundary/non-manifold/degenerate/crossing defects).

The one-chart union is valid only at 13x13 fitted sampling: 9x9 produced 74
proper crossings, 11x11 produced one degenerate face, and 13x13 is clean. The
union seam is therefore sampling-sensitive and needs a robust fuse/blend or
exact control-net fitting before this route is general.

| Metric | integrated coarse fallback | one frozen-subtype patch |
|---|---:|---:|
| triangles | 1,134,582 | 1,150,102 |
| topology | valid candidate | **valid candidate** |
| source→output P95 | 0.9552 | **0.9531** |
| output→source P95 | **0.9752** | 0.9790 |
| combined max | 4.5588 | **4.3079** |
| local worst P95 | 3.7296 | **3.7277** |
| volume delta / relative | **+2.137%** | +2.337% |
| QA centroid P95 / max / normal | 0.9385 / 2.197 / **77.3°** | **0.9337** / 2.197 / 77.6° |

The frozen-subtype patch improves source-to-output P95, peak and local worst
error and QA P95, but worsens reverse P95, volume drift and QA normal/mean-signed
deviation. It remains opt-in; the coarse fallback stays default and both
alternatives are preserved. Multi-patch composition failed: adding region `653`
as a second fill produced 82 degenerate faces, 26 proper crossings and 33
illegal contacts at the union seams.

The large freeform regions `572`/`581`/`600` are not yet covered because they
decompose into subpatches and include non-height winners; `FaceIDs` is exposed
for that next step. The pre-integration best local candidate remains preserved
at commit `cc5c324`.

Next steps, in order:

1. Make the native seam robust (fuzzy fuse tolerance, an explicit seam blend, or
   exact B-spline control-net fitting for the frozen winner) so the union no
   longer depends on control-grid sampling resolution.
2. Consume `Region.Subtype.Subpatches` and `FaceIDs` for `572`/`581`/`600`;
   evaluate `ruled_loft`, `extruded_profile` and `axisymmetric` winners (the
   coefficient semantics are in `meshfeatures.polyModel`/`axisymModel`), trim to
   subpatch and parent boundaries, and compose multiple patches.
3. Keep the integrated coarse fallback and recorded pre-integration candidate as
   comparison baselines; audit and cadqa each new subtype candidate before
   changing defaults.
4. Port Neon's qualification-fixture harness to activate the `neonqual`
   end-to-end subtype test.

Exact replay of the one-chart frozen-subtype graph succeeded: all four parts
replayed, the body remained valid, and the replayed body STL matched the
original byte-for-byte (1,150,102 triangles, SHA-256
`5eb13db07bc1f15a23c2288f17e55aa40f7b30edc66409cdc65fff2e1edceb04`).

## Round 8: frozen subpatches, seam failure, and coordinate invariance (2026-12-31)

### Frozen subpatch consumption and the two-chart attempt

`subtypeCharts` now consumes `Region.Subtype.Subpatches` through the exposed
`FaceIDs` and trims with `faceSetBoundaryLoops`; `subtypeChartResidual` uses the
chart face set. Charts whose measured face-set boundary fails or has more than
one outer loop are filtered before selection, so budgeted builds do not fail on
an untrimmable chart. This removed the degree-4-boundary `600`-sub2 chart
(105 -> 101 charts before the axis-probe change; 97 after it). The current chart
order is `571` whole (`quadratic_elliptic`, 253.1), `600`-sub1 (`cubic`, 158.7),
`572`-sub1 (`cubic`, 150.6), `573`-sub1 (`cubic`, 124.1), `600`-sub3
(`cubic`, 110.9), `653` whole, `581`-sub4, `579`-sub1, `579`-sub2, and so on.
All of `600`-sub1, `572`-sub1 and `600`-sub3 have simple projected loops
(1 outer + holes); the trim-prism loop geometry is not self-intersecting.

`-subtype-patches 1` still reproduces the earlier valid `571` candidate exactly
(1,150,102 triangles, SHA-256
`5eb13db07bc1f15a23c2288f17e55aa40f7b30edc66409cdc65fff2e1edceb04`).

The two-chart attempt (`571` + `600`-sub1) is rejected: 106 degenerate faces,
8 non-manifold edges, 2 duplicate faces, 7 pinched vertices, 4 winding errors,
90 proper crossings and 790 illegal contacts. Applying `600`-sub1 alone
reproduces the same failure (106 degenerate, 90 crossings, 790 illegal
contacts), and its trimmed patch alone (772,658 triangles) is invalid with 5,137
degenerate faces. The fault is therefore local to that chart's slab/trim, not
accumulated seam error. `600`-sub1 is a narrow strip (projected v span
0.36 x frame scale 17 = about 6.1 units), while the slab thickness is a fixed
`0.08 x ExtentDiameter` = about 6.07 units; the offset surface is likely folding
inside the strip and producing the degenerate trim. Deriving thickness from the
measured local hull margin (and/or replacing the thick slab with an extended
parent-surface intersection) is the next native step.

A fuzzy Boolean union was tested and rejected: `fuseAll(..., {fuzzyValue:
scale*5e-5})` returned a patch-only solid (40,642 triangles, volume -98.87%);
all fuzzy code was reverted. Do not retry fuzzy booleans with this pinned kernel
without first understanding that base-loss behaviour.

### Coordinate-invariant local-axis discovery

`research/meshfeatures/patchAxisProbeAngles` extends the intrinsic PCA-frame
sweep for `extruded_profile` and `ruled_loft` with:

- 18 evenly spaced section probes over 180 degrees;
- the triangle-pattern principal axis (plus its perpendicular);
- the dominant direction of face-normal variation (principal-curvature proxy,
  plus perpendicular);
- the principal measured boundary/guide-edge direction (doubled-angle mean,
  plus perpendicular).

All candidates are expressed in the fitted local frame and deduplicated modulo
pi; no global axis is used. The 44-case synthetic subtype suite and the new
`TestFreeformSubtypeRigidInvariance` pass. That regression compares subtype
distributions, subpatch counts, top-chart kinds/areas/held-out residuals and
relative chart-frame geometry through a rigid rotation, 2.37x uniform scale,
translation, vertex/triangle/corner reordering.

The gated `TestSubtypeCoordinateInvariance` (set `CADIR_CASE`) records a real
remaining gap on whole bodies:

- Trenchy, rotate-only: 777 -> 757 regions, 71 -> 59 subpatches, classified
  freeform fraction 0.8831 -> 0.8641.
- Trenchy, permute-only: 777 -> 776 regions, 71 -> 67 subpatches, classified
  fraction 0.8831 -> 0.8369.
- Trenchy, rotate+permute: similar drift.
- Trenchy with pattern evidence disabled: 886 -> 864 regions. The drift
  therefore originates before the pattern splitter (segmentation, curvature,
  surface prediction or region description), not only in pattern evidence.
- Benchy, rotate-only: 1417 -> 1428 regions, 14 -> 14 subpatches, classified
  fraction 0.9874 -> 0.9909.

By default the body test logs these as `KNOWN GAP` and passes; set
`CADIR_INVARIANCE_STRICT=1` to make it fail. The synthetic regression is always
strict. The next detector work is to find the rotation/order-dependent logic in
segmentation and description (likely index/order tie-breaks, near-degenerate
PCA sign/eigen swaps, or classifier descriptors that are not rigid invariant),
because the current one-chart native patch cannot be claimed as a
coordinate-invariant body reconstruction while discovery itself drifts.

Full default test floor passed after these changes: `research/meshfeatures`
(including the 44-case subtype suite and synthetic rigid invariance),
`research/meshfeatures/viewer`, `cmd/cadgraph`, `research/cad/solve`,
`research/cad/operations`, `research/cadir`, and `research/cadir/brepjs/v203318`.
The gated Trenchy chart-sequence, loop-geometry, subpatch-evidence and
coordinate-invariance tests pass in diagnostic mode.

## Round 9: invariance localized, linear slab skin, and the parent-union seam (2026-12-31)

### Whole-body invariance is lost in the first plane pass

A temporary stage trace of the segmenter (removed before commit) compared the
original Trenchy body with a rigid rotation. Cumulative region counts diverged in
the first `components` pass: 832 planar regions / 56,178 assigned faces versus
809 / 56,383. Later passes magnified the difference (729 vs 708, then 777 vs 757
after consolidation). The first differing smooth component produced 22 new plane
regions (376 newly assigned faces) in the base and 21 new plane regions (367
faces) after rotation. The pattern splitter is not the origin: with
`DisablePatternEvidence` the final region count is still 886 vs 864.

Quantizing the `planes` area sort key relative to the mesh median area did not
change any stage count, so equal-area seed ordering is not the cause. The
remaining suspect is the greedy plane-growth decision sequence itself (a single
threshold/seed decision can cascade into a different partition), not a
global-axis expression. The next detector work is to make that growth
order-independent/stabilized before claiming coordinate-invariant native
reconstruction.

### Native slab representation

The `gridSkin` cubic B-spline control net only approximates the fitted height
samples and trims to very dense NURBS results. A degree-one skin
(`gridSkinLinear`, using the existing `linearBasis`) interpolates the samples
exactly and produces polyhedral slabs. With a 21x21 grid:

- `571` (`quadratic_elliptic`) one-chart candidate: valid, 1,132,550 triangles,
  zero boundary/non-manifold/degenerate/crossing defects; source->output P95
  0.9531, output->source P95 0.9840, max 4.4637, local worst 3.7277, volume
  +2.3439%. Source-free replay is exact (SHA-256
  `567507548cd487200c26acd786abeb965a9049b68587ff1a8035a6ea15fc85df`).
- QA (`cadqa`): centroid P95 0.9337, P99 1.929, max 2.197, normal P95 77.4 deg;
  the matched views remain visibly folded. QA artifacts:
  `.dsh-scratch/body/qa-linear571`.
- The previous cubic-skin one-chart candidate is preserved at commit `5d78323`
  (slightly better reverse/max error but a much denser and sampling-sensitive
  trim).

The trimmed `600`-sub1 cubic patch alone is now valid with the linear skin:
6,536 triangles, one component, signed volume 686.52, zero defects/crossings.
The earlier smooth-skin trim was invalid (5,137 degenerate faces at 772,658
triangles), so the B-spline skin was the trim problem.

Deriving a fixed thickness from the full measured hull-margin excursion was
also tested and rejected: the maximum excursion drove the slab to 15.18 units
(20% of body scale), and the `600`-sub1 union worsened (104 degenerate faces,
169 proper crossings, 856 illegal contacts). Mean margin is ~1.81 while the
maximum is much larger, so the excursion is not a safe thickness proxy.

### Remaining native blocker

`600`-sub1 alone is only 88% outside the coarse hull. Its valid trimmed patch
union with the coarse hull still rejects with 207 degenerate faces, 79 proper
crossings and 902 illegal contacts (smooth-skin union: 106 degenerate, 90
crossings, 790 illegal contacts). Since the trimmed patch alone is valid and the
coarse hull alone is valid, the remaining failure is the shared parent/hull
intersection seam, not the local trim. The next native step is to trim/extend
against the actual parent surfaces and their intersection curves (with the
section/feature-curve provenance from the incoming slicer work) instead of
unioning a partially overlapping slab into the coarse loft.

Full default test floor passed after the round-9 changes. Next: cherry-pick the
slicer-section-evidence commit, map `sectionBatchFaces` to frozen local chart
probes and parent-intersection curves, then continue the coherent body
reconstruction from the preserved candidates.

## Round 9b: slicer section infrastructure integrated for frozen chart probes

Commit `e02a6ed` from `experiment/slicer-section-evidence-20261231` was
cherry-picked cleanly as `8ecf670` on top of the round-9 checkpoint. Its
`TestSectionBatchParity`, `TestSectionBatchOpenGuide` and the gated Trenchy
`TestSectionBatchRealMesh` (41 planes x 4 directions) pass; measured batch
section times on this machine were 12.7-25.3 ms versus 429-446 ms for
independent scans.

`research/cad/solve/subtype_sections.go` now consumes
`sectionBatchFaces(m, n, levels, selected)` for frozen chart probes:

- slice each chart's measured face set along its own winning normal at five
  interior held-out levels;
- keep open and closed traces separately and verify every trace segment's
  source face belongs to the frozen chart (`foreign == 0`);
- evaluate the frozen subtype height at section samples (including midpoints)
  and report section P95/max;
- append this evidence to the native chart question summary.

`TestSubtypeChartSectionProbe` reports, for the top charts on Trenchy:
`571` open21/closed2 section P95 0.1103; `600`-sub1 open19/closed2 0.1154;
`572`-sub1 open16/closed0 0.0684; `573`-sub1 open20/closed0 0.1158;
`600`-sub3 open16/closed0 0.0679; `653` open10/closed0 0.0346; all with
`foreign=0`.

`TestSubtypeChartSignPurity` measured coarse-hull sign purity: `571` is 1.000,
`600`-sub1 0.877, `572`-sub1 0.743, `573`-sub1 0.677, `600`-sub3 0.790, `653`
0.863, `579`-sub1 0.797, `579`-sub2 0.760, `663`-sub2 0.420, `581`-sub6 0.075,
`581`-sub7 0.066, `573`-sub2 0.916. Mixed sign is normal, so a purity filter
cannot deliver broad coverage; the large charts need trimming at actual parent
surface intersections.

A parent-footprint replacement was also tested and reverted: cut the coarse
hull by the chart boundary prism, build a flat-bottom fitted column meeting the
cut floor, then union. `571` remains valid with this route (1,132,444 triangles,
P95 0.9531/0.9842, max 4.4637, volume +2.3439%), but `600`-sub1 still rejects
(82 degenerate faces, 20 non-manifold edges, 233 proper crossings, 1034 illegal
contacts), so the parent-seam problem is not a slab-thickness or pocket-depth
issue. The union route is retained.

Final one-chart candidate with the section probe in its graph: valid, 1,132,550
triangles, zero defects, source->output P95 0.9531, output->source P95 0.9840,
max 4.4637, volume +2.3439%, STL SHA-256
`567507548cd487200c26acd786abeb965a9049b68587ff1a8035a6ea15fc85df` (exact
source-free replay). The default remains the coarse fallback; this candidate is
opt-in and still visually folded.

Next native step: use `sectionBatchFaces` on each chart's neighboring/parent face
sets at the same local levels to recover shared intersection curves, extend the
neighboring parent winners to those curves, trim both sides, sew and validate.
Also continue the plane-pass invariance fix identified in round 9.

## Round 10: first valid multi-chart composition by parent-sign splitting (2026-12-31)

`splitChartAtParentSign` now computes each frozen chart face's sign against the
audited coarse hull (face-centroid `signedMargin`), finds connected same-sign
components using the chart-local mesh edge adjacency, and composes one patch per
component using the same frozen winner/frame and the component's own measured
face set. Pure charts pass through unchanged. This is the first route that trims
at a measured parent sign boundary instead of unioning a whole mixed chart.

For `600`-sub1 (outside fraction 0.877):

- The large outside component (2,744 faces, area 133.07) is rejected because its
  face-set boundary has vertex 21318 at degree 4 (a pinched split boundary);
  the single-outer-loop trim prism cannot represent it.
- The seven kept inside components (areas 2.5, 5.2, 3.6, 1.7, 2.6, 2.3, 3.6)
  compose as cuts. Smaller inside fragments below the 1% / 8-face thresholds
  are dropped.

`-subtype-patches 2` (selected `571` + `600`-sub1, split into 8 components) is a
**valid candidate**:

| metric | value |
|---|---:|
| triangles | 1,134,362 |
| topology | valid, 0 degenerate/non-manifold/boundary/crossings |
| source->output P95 | 0.95306 |
| output->source P95 | 0.98216 |
| max | 4.51368 |
| local worst P95 | 3.72769 |
| volume change | +2.3370% |
| QA centroid P95 / P99 / max | 0.9337 / 1.929 / 2.197 |
| QA normal P95 | 77.46 deg |

Source-free replay is exact: all parts replay and the body STL matches SHA-256
`46f962f1f6ec694dce5496d1d7f61322c5db860eca60503e46fe1fb96272489f`.
QA artifacts: `.dsh-scratch/body/qa-split2` (still visibly folded).

`-subtype-patches 3` adds the six `572`-sub1 inside components (13 components
total). The metrics improve further (output->source P95 0.97938, max 4.36817,
volume +2.3159%) but the topology rejects with 87 degenerate faces, 6
non-manifold edges and 893 proper crossings. Sequential accumulated cuts are
therefore not robust yet, and the valid two-chart candidate is the current
ceiling.

The default remains the audited coarse fallback; the subtype route is opt-in.
Preserved candidates: cubic-skin `571` at `5d78323`, linear-skin `571` at
`1968990`, and this valid two-chart sign-split candidate at this checkpoint.

Next: handle pinched/multi-outer split boundaries (double-vertex or
multi-prism), compute true parent intersections instead of relying on the
coarse-hull sign, and make accumulated cuts order/seam safe before budget > 2.

## Round 11: mandatory repair-first CAD discovery (2026-12-31)

The original source is now passed through the already existing source-derived
no-reduction repair API before any feature discovery. Exact repairs are used
only with unchanged coordinates/extrema, zero sampled bidirectional, curvature
and local maxima (the repair API's numeric clamp applies), volume conservation
where definable, and no increased crossings. Refused repairs retain original
evidence and a review question. Bounded unfolding is attempted only on
appropriate closed conflicted shells and must pass the existing seam proof and
independent topology audit. Raw-reference fit is checked separately after any
accepted bounded movement. These are sampled/proof-specific checks, not a
claim of exact Hausdorff equivalence.

The component partition and relationship algorithm was taken from main's
`solver/component_partition.go`; no new shell-splitting method, Boolean union,
decimator, or Python dependency. Touching/intersecting/nested possibilities
remain separate and flagged. Source defects or conflicting validators are
visible as questions and prevent whole-assembly certification. Unchanged
clean input keeps its source mesh rather than needlessly rewriting it.

`cadgraph preflight -in model.stl -out new-dir` measures the same phase used
unconditionally by `cadgraph discover`. There is no repair bypass switch.
The report retains raw and working counts, repair operations, source pair
relations, per-part audits and bounded-repair diagnostics. Native output remains
subject to independent topology, bidirectional geometry and STEP readback.

Real input regression on M3:

| Input | triangles raw -> working | parts | independently valid working parts |
|---|---:|---:|---:|
| Benchy | 225706 -> 225154 | 1 | 1 |
| Trenchy | 315260 -> 315260 | 4 | 4 |
| Low-poly Trenchy | 79964 -> 79964 | 3 | 3 |
| Gear | 3072 -> 3072 | 1 | 1 |
| Spacer | 1280 -> 1280 | 1 | 1 |
| Ceramic pot | 3592 -> 3592 | 1 | 1 |
| Teapot | 9438 -> 9438 | 1 | 0 (residual) |

Benchy's 502 nonmanifold edges, 563 degenerate facets, 9 duplicate faces
become zero, with all sampled repair errors clamped to zero. The repair's
proper-crossing checker still reports a residual self-intersection, unlike the
independent audit; this disagreement is flagged and is **not** silently promoted
to proof of raw input validity. The native reconstruction remains rejected for
four crossings, both before and after this integration. The exact baseline
`fc9d4cf` had 2 detected parts (one 1-face degenerate record), P95
0.089929 / 0.088877; repair-first has 1 part, P95 0.089855 / 0.086716.
Gear and spacer passed native independent gates through the new path.
The CAD bottleneck is still parent surface joins, not mesh input repair.

Regression tests exercise duplicate removal, clean input, disjoint, point/edge
contact, overlap, nested cavity, open source preservation, source immutability,
and the report produced by the actual CLI preflight entry point.

## Round 12: localization of Benchy native mesh crossings (2026-12-31)

No model rediscovery or paid agent run. Independently measured the four
rejected output triangle pairs in the saved fc9d4cf and 9839630 outputs:
they intersect in the same small patch, approximately
(14.973–14.987, 0.060–0.067, 0.947–0.958) mm; corresponding endpoints
shift less than 0.0004 mm between versions. This is the output mesh and is
distinct from the source repair checker disagreement.

Fresh imports of the exact 9839630 STEP were tessellated independently:

| linear/angular deflection | triangles | direct indexed triangle crossings | STL export crossings |
|---|---:|---:|---:|
| 0.019564 mm / 0.35 rad | 45,618 | 0 | 0 |
| 0.009782 mm / 0.20 rad | 93,228 | 4 | 4 |
| 0.004891 mm / 0.10 rad | 250,870 | 8 | 8 |

All six have no illegal contact pairs, with the coarse meshes passing the
independent self-topology gate. This is **not** a reason to reduce accuracy
or certify the CAD shape; crossing counts depend on tessellation. Both
direct indexed kernel meshes and separate fresh STL exports agree, so this
is not merely the binary STL writer. Face provenance was read from the
kernel's per-face index ranges and verified against face bounds. Nominal
pairs are B-spline surface groups 92 and 1042; fine pairs are 91/92 vs 1042,
the two long outer sides versus a longitudinal connecting strip.

A native graph-stage audit finds a related but spatially different problem:
`outer` (50,500 triangles) already has four crossings between two of its
B-spline faces, groups 0 and 1, near x=-28.35 mm, y=-7.49 mm, z=7.82 mm;
`shell` has four there too. Inner tool, covered cabin and hollow cabin all
have zero crossings. The final native boolean output has the four near
x=+14.98 listed above, so it is not sound to assert that identical counts
at intermediate stages mean identical hits.

Actionable scope: adjacent outer skin and ruled closure strips. Check
their native intersection and edge pcurves/seam tessellation together;
retain stable source geometry, and require a multi-deflection independent
topology gate rather than hiding slivers through coarsening. This removes
the need for another full detection or model-specific feature search.

### Round 13 — constant-width native closure carrier (local experiment)

Neon High was assigned the native guided-skin seam, starting from 77aa49f.
The 25-minute paid run timed out, and left generated prototype modules, not
a repository commit. Recovered the generic implementation into the versioned
BRepJS adapter on the local research branch. The longitudinal closure originally
used a variable-width ruled NURBS whose straight UV boundary could cause the
native tessellator to bridge a concave 3-D seam. For sufficiently parallel
boundary generators, the alternative constructs a constant-width carrier by
extruding a shared-direction curve, then trims using the actual side face
edges and two end lines. The oriented side faces must precede the closure
faces during sewing to avoid a negative-volume solid. Nonparallel cases retain
the ruled closure path. The criterion is relative to closure width, not model
dimensions or names.

Frozen prototype exports from the same repair-first recovery graph, before
port: coarse 44,230 / nominal 87,746 / fine 236,000 triangles; independent
self topology audit passes all three, zero proper crossings, illegal contacts,
or degenerate faces. All have one positive-volume component and Euler -8.
Nominal native original export 87,684 triangles, valid; STEP import accepted.
Original source comparison at nominal: P95 forward 0.090546 mm / reverse
0.089418 mm, max 0.601121 / 0.726821 mm; fine P95 0.089291 / 0.090266 mm,
max 0.594917 / 0.663663 mm. The 0.010 mm fit gate still fails. The original
raw STL has invalid topology (Euler 277 before repair), so do not interpret
its raw Euler as target solid topology. The key win is the native closure
topology, not a complete accurate automatic Benchy reconstruction.

Post-timeout recovery: the adapter's emitted closure source was ported from
the generic prototype (no fixture coordinates). `cadgraph replay` on the
frozen measured graph generated a byte-identical 87,684-triangle STL
(SHA-256 284a1eb07b1030532ebc45dda92b1759c490e77d393ecfa52a3ea56b25e1bb1c);
native STEP readback true and independent audit zero crossings/contacts.
The new `TestNativeTrimmedClosure` exercises an analytic variable-width
cubic guide, two orientations and two deflections, both original native STL
and STEP readback, with independent topology and signed volume (48 mm³)
checks. All four cases pass. This branch is research-only: the approximate
parallel-generator threshold and edge selection need broader held-out tests.

### Round 14 — signed error feedback, measured rail cross-sections

The clean native seam fix (6e20e3f) is the starting point, not a claim
of geometric certification. The rendered signed error map shows a
continuous proud/recessed pair along the upper side profile and broad
opposing error zones on the bow. Actual STL/plane intersections confirm
that the upper lip is a long almost straight or sloped parent bounded
by short transitions; the previous single rounded cubic specified
only a peak and fixed vertical-pole fractions. The region labels can
also terminate the lower parent at inconsistent elevations on opposing
sides, so fixing only the rail without checking the parent is unsafe.

Implemented reusable exact section segments and two explicit research
modes in the Go discovery path: `-segmented-rail` (three cubic spans,
central linear support inferred from source; local held-out score) and
`-measured-rail -rail-strength N` (same native patch topology, fit the
existing two free poles, smooth longitudinal deltas and fade at closure
ends for N > 0; N=0 is raw independent fit). Neither is default.
Synthetic tests exercise scaled geometry, missing evidence, anchors,
exact fallback subdivision and deterministic longitudinal smoothing.
Actual original-STL bidirectional area-sampled metrics, same goal
0.010mm; results are research and topology failures reject candidates:

| Candidate | tris | crossings | forward P95 mm | reverse P95 mm |
| --- | ---: | ---: | ---: | ---: |
| Neon nominal clean | 87684 | 0 | 0.09055 | 0.08942 |
| segmented | 190978 | 95 | 0.06940 | 0.07229 |
| raw single cubic | 101500 | 35 | 0.07772 | 0.08443 |
| regularized, 0.5 | 93042 | 9 | 0.08373 | 0.08461 |

Segmented local section P95 sum 36.94566 -> 6.51195 (130 improved
section sides), but topology is not acceptable. The regularized fit
preserves end anchors and reduces crossing incidence but not enough.
Do not promote either approach; retain clean baseline. The sampled
crossings cluster by lower rail/parent join, e.g. aft stations with
inconsistent measured parent shoulder elevation. Next: use regional
mesh triangle patterns and detected parent tangents to reconstruct
consistent shared transition boundaries (extend to intersection, trim,
then fit rolling blends); use held-out and bidirectional section
feedback across the whole resulting surface, not a collection of
independently optimal fits. Test actual native STL, fine tessellation,
not merely STEP validity or fitting points.

Local artifact references: actual source/Neon/error map
`/tmp/neon-seam-render/Neon-native-Benchy-comparison.jpg`; actual STL
section overlays `/tmp/cad-rail-feedback-visual/sections.png`;
corresponding complete run directories `/tmp/cad-measured-rail-20261231`,
`/tmp/cad-rail-cubic-20261231`, `/tmp/cad-rail-regularized-20261231`.
A lower-strength 0.15 run was started separately using
`/tmp/cad-rail-regularized15-20261231`, check report before claiming a win.

### Round 15 — recovering shared side and rail guides from the source

This opt-in experiment builds on the trimmed native closure and the indexed
section sweep. The no-flag route and both earlier experimental rail modes
are still available. The fitter reads the input part after the usual CAD
preflight. It receives no baseline graph, model coordinates, operator
selections or case identifier. The plotted sections are downstream queries.

* Measure all paired cuts in a single interval sweep. Retain the face
  chain across region labels. Starting at the outer wall, find a sustained
  tangent, its adjacent changes of curvature, the short ledge, the stable
  continuation below it and the return across the top. Intersect the four
  tangents in the measured frame. Reject poorly supported or ill-conditioned
  continuations. Fit the three transition cubics to interleaved positions
  on the trace and keep the long intervening slope straight. This is a
  measured section model. It does not establish an original CAD feature tree.
* Extend the underlying cubic to the recovered lower tangent, fade
  corrections along the shared net and compensate for longitudinal basis
  averaging. Retain the original end carrier. Distinguish the narrowing
  return from a broad end, and check any inner extension against the
  transverse taper of the liner. At a broad end use two-sided first hits
  from inside the cavity. Alternate heights estimate and check wall draft.
* Insert simple knots in the parent by evaluating the cubic blossom.
  Fit normal offsets jointly across neighboring longitudinal and transverse
  guides using closest original surface triangles, a normal compatibility
  check and a banded regularized least-squares solve. Lock the full perimeter.
  Compare proposed gains on a second, interleaved 3D grid, including its
  peak. This grid is a selection check on the same shape. The independent
  result comes from the tessellated outputs after Booleans and trims.
* Intersect each observed lower liner tangent with the local deck. Sweep a
  bounded interval of apparent section radii around the implied tangency
  height. Require improvement on alternate measured rays. Exact subdivision
  keeps a compatible basis where a blend is unsupported. When a common
  planar enclosure floor was detected, subtract the cavity after the union
  with the deck to remove the support that otherwise intrudes into it.
  Cutter overtravel is bounded by the relative plane-fit allowance.
* The pinned BRepJS adapter builds the typed graph, exports native STEP and
  STL, and reimports the STEP on fresh shapes for each tessellation. The
  qualification option uses linear/angular factors 2/1.75, 1/1 and 0.5/0.5
  relative to the original graph settings. The parent mode enables these
  checks automatically. The independent Go audit welds only identical
  written float32 positions and checks every mesh. One failed topology
  check rejects the result. Replay needs the graph and pinned kernel only.

#### Reproduction

Use a new output directory for each run. From the research checkout with
the pinned installation present, run the following commands. Discovery
returns exit code 2 for a partial assembly, including a valid topology
candidate outside the geometry goal. Check the report before replay.

```sh
export CADIR_BREPJS_NODE_MODULES="$PWD/research/cad/node_modules"
source_stl="$PWD/.dsh-scratch/agy-regression/fixtures/3DBenchy.stl"
runs=$(mktemp -d)
go build -o "$runs/cadgraph" ./cmd/cadgraph
go build -o "$runs/qa" ./research/holdouts/source-detail-bench/qa
"$runs/cadgraph" discover -check-deflections -in "$source_stl" -out "$runs/baseline" || test "$?" -eq 2
"$runs/cadgraph" discover -parent-rail -in "$source_stl" -out "$runs/final" || test "$?" -eq 2
"$runs/cadgraph" replay -check-deflections -in "$runs/final/graph.json" -out "$runs/replay"
cmp "$runs/final/graph.json" "$runs/replay/graph.json"
for file in "$runs/final/exports/"*.stl
do
  cmp "$file" "$runs/replay/exports/$(basename "$file")" || exit 1
  "$runs/qa" -ref "$source_stl" -out "$file" -relative-goal .00015334 > "$runs/$(basename "$file").json"
done
"$runs/cadgraph" compare -in "$source_stl" -before "$runs/baseline" -after "$runs/final" -sections=-18,12,22 -out "$runs/view"
go test ./...
go vet ./...
CADIR_PARENT_RAIL=1 CADIR_TRANSFORM=1 CADIR_CASE="$source_stl" CADIR_RESULTS="$runs/variant" go test ./cmd/cadgraph -run '^TestRecoveryCorpus$' -count=1 -v
```

The optional transformed regression scales by 1.7, rotates about two
axes, translates, changes face and corner order and writes float32 again.
The test checks graph identity and four STL hashes. A candidate can
pass that reproducibility test and still fail fidelity. No case file or
generated part is included in the commit.

The single-part audit now records the untouched file in
`RawComparison` and labels the STEP comparison reference. Earlier
`OriginalComparison` refers to the part before local unfolding, which
may already have passed exact topology repair. `Comparison` refers to
the working mesh. These are distinct. The source used here has SHA256
`6ab57f1c3f8e86bc3cbd302c6fa6270acf06277c6335454e922419c25d42e97e`.
It has 225,706 triangles, 502 nonmanifold edges and 247 proper crossings
in the standalone audit. Its signed volume difference is descriptive.
Volume certification applies to the valid repaired reference.

#### Recorded result (2026-12-31)

The original-coordinate native candidate has 133,980 triangles; independent
audit finds a single closed positive-volume shell, Euler -8, no topology
defects. Coarse, nominal and fine STEP re-tessellations (55,578 / 133,936 /
462,996 triangles) pass the same topology checks. The untouched original
mesh comparison P95 is 0.024737 / 0.021831 mm, down from 0.090546 / 0.089418
mm; maxima 0.401332 / 0.362095 mm. The 0.010 mm goal is not met.
The graph and all four STL exports replayed byte-for-byte without source.
Section overlays improve P95 in both directions on 18 of 20 additional
held-out cut sides and maximum in both directions on 20 of 20. The broad
stern and remaining bow / liner residuals are unresolved.

The rotated, scaled (1.7x), translated and reordered input produces a
coarse and nominal valid shell but fails fine tessellation with one
degenerate face. This case remains rejected; it did not proceed to
source-free replay. A separate 1,280-face turned synthetic regression
passed discovery and replay. Full Go test/vet logs have no reported
failures. Do not promote this opt-in research route as validated general
reverse engineering. The interrupted Codex run's outputs are retained
under /tmp/neon-go-rail; final-view/sections.png and signed.png are
actual exported-geometry comparisons.

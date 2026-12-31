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

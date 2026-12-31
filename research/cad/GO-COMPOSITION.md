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
`.dsh-scratch/cad-baseline/final2-20261231T1425`. Baseline is the tree with the
recovered helper restored but before composition and radial changes.

## Supplied inputs: baseline to new

| Model | Baseline accepted/parts | New accepted/parts | Verified | Candidate | Detected | Native proximity | Whole certified | New seconds |
|---|---:|---:|---:|---:|---:|---:|---|---:|
| 3DBenchy | 0/2 | 0/2 | 0 | 1.00000 | 0.65375 | 0.95917 | false | 37.6 |
| 3DTrenchy | 3/4 | 3/4 | 0.28246 | 0.28246 | 0.43231 | 0.28246 | false | 27.9 |
| spacer | 1/1 | 1/1 | 1.00000 | 1.00000 | 1.00000 | 1.00000 | true | 1.7 |
| simple-gear-wheel | 0/1 | **1/1** | **1.00000** | 1.00000 | 1.00000 | 1.00000 | **true** | 1.9 |
| ceramic-pot | 0/1 | 0/1 | 0 | 0 | 0.14636 | 0 | false | 0.1 |
| utah-teapot-solid | 0/1 | 0/1 | 0 | 0 | 0.03170 | 0 | false | 0.2 |
| LowPoly_Trenchy | 0/3 | 0/3 | 0 | **0.25350** | 0.43121 | **0.25343** | false | 22.1 |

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

## Unresolved blockers

* **Trenchy and LowPoly body**: their strongest support direction first fails
  at an interior station with 5 and 4 disconnected material components
  respectively. Section composition currently accepts one material component
  per section; composing across disconnected components and their adjacency
  is the next general extension.
* **Pot and teapot**: no planar support pair bounds the part. They need local
  freeform/axisymmetric decomposition, not a new whole-part family or a
  larger sweep cap.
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

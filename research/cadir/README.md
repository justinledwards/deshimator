# CAD operation graph / editor IR (schema V1)

A small, kernel-independent Go scaffold for the deterministic editable reconstruction workbench. The graph is canonical; a backend emits readable code and the editor/AI applies structured edits to the graph, rather than attempting to round-trip arbitrary JavaScript.

## Architecture

- `cadir.Graph`, schema 1: typed operations, stable feature/layer/handle/curve IDs, ordered dependencies, millimeter units, named bounded parameters, explicit independent solid outputs, and a per-feature or unassigned-region uncertainty ledger.
- Schema validation rejects unknown fields/version, invalid IDs, missing references, wrong dependency types, cycles, open handle loops, invalid dimensions, ambiguous payloads and non-finite inputs. Native validity is a separate regeneration gate.
- `MoveHandle` and `SetParameter` return immutable validated revisions and the stable, topologically sorted affected subgraph. This allows an editor to cache unchanged features and provide undo. Shared endpoint IDs preserve connected sketch topology. Actual constraint solving, geometric validity, incremental kernel evaluation and interactive viewer are **not implemented yet**.
- `AdapterV1` is the initial compile contract; the registry selects the exact `Target` (adapter ID, adapter contract version, engine version and kernel version). It rejects an unregistered target rather than silently migrating.
- `brepjs/v203318` is the first adapter package: contract 1, BRepJS 20.33.18, occt-wasm 5.31.0. It generates pinned dependency declarations, `graph.json`, named `features/*.mjs` modules, a readable `main.mjs` construction narrative and an optional headless `run.mjs`. The latter verifies the installed versions, checks native solid validity and exports STEP/STL plus measured volume/bounds.
- Stable edge witnesses use physical endpoints and a tolerance, not an opaque traversal index. Ambiguous or missing edge matches throw an explicit error. The first selector only handles straight edges; later adapters can add more semantic geometry selectors.

Future engine release? Add a separate adapter package, register its exact target, and explicitly migrate graphs only after measured replay tests. Future IR version? Add a distinct versioned schema and migration rather than reinterpreting older persisted data. The IR is independent of the BRepJS scripting representation.

## Run

From the Deshimator research checkout:

```sh
go run ./cmd/cadgraph example -out /tmp/fixture.json
go run ./cmd/cadgraph validate -in /tmp/fixture.json
go run ./cmd/cadgraph emit -in /tmp/fixture.json -out /tmp/cad-fixture
cd /tmp/cad-fixture
npm install
node run.mjs exports
```

Each output command requires a new target path. Edit operations from the checkout:

```sh
go run ./cmd/cadgraph affected -in /tmp/fixture.json base-profile
go run ./cmd/cadgraph set -in /tmp/fixture.json -out /tmp/radius-edit.json edge-radius 0.5
go run ./cmd/cadgraph move -in /tmp/radius-edit.json -out /tmp/handle-edit.json loft-high a 1.5 37 10
go run ./cmd/cadgraph emit -in /tmp/handle-edit.json -out /tmp/cad-fixture-edited
```

Generated main file reads like the construction order:

```js
// 01 / Block and bore
features["base-profile"] = build_base_profile(features, values);
features["base-solid"] = build_base_solid(features, values);
features["bore-profile"] = build_bore_profile(features, values);
features["bore-tool"] = build_bore_tool(features, values);
features["drilled-block"] = build_drilled_block(features, values);
features["finished-block"] = build_finished_block(features, values);
// 02 / Independent turned ring
// 03 / Tapered loft
```

The generated modules call actual native BRepJS APIs, not a template that copies source triangles.

## Verified scope, 2026-12-31

The example graph has 12 nodes, three layers and three independent solids (extruded/drilled/filleted block, revolved and translated ring, two-section loft). Exact pinned native execution succeeded and volumes matched analytic values within 1e-6 mm³. A parameter edit changed the fillet radius 1→0.5 mm; a handle edit moved one top loft control 0.5 mm. All six original/edited actual STL outputs independently passed topology, component and illegal-contact QA, and the untouched ring exported byte-identically. The dirty sets were only `finished-block` and `loft-high,tapered-solid`.

The extended [curved fixture](examples/curved-fixture.json) also exercised three-point arcs, explicit cubic Bézier handles, an internal sketch hole, union and chamfer. The resulting 1,076-triangle additional exported solid independently passed topology/crossing QA. These are synthetic smoke fixtures, not automatic Benchy or Trenchy solves.

| Fixture | Initial volume (mm³) | Edited volume (mm³) |
|---|---:|---:|
| Drilled filleted block | 4572.088514 | 4573.376125 |
| Revolved ring | 251.327412 | 251.327412 |
| Loft | 1013.333333 | 1025.000000 |

```sh
go test ./research/cadir/... ./cmd/cadgraph
go vet ./research/cadir/... ./cmd/cadgraph
CADIR_BREPJS_NODE_MODULES=/path/to/pinned/node_modules \
  go test ./research/cadir/brepjs/v203318 -count=1
```

## Extensions

The initial adapter is a closed-solid subset: sketch lines/arcs/circles/Béziers (including holes), extrude, revolve, ruled/nonruled loft without holes, constant-radius fillet/chamfer, union, cut and translate. More complicated types needed for reverse-engineering Benchy include open 3D guide curves, NURBS parent surfaces, projected/trimmed face operations, shell sewing/solidification and variable-radius blends. Version those and their evidence explicitly; do not represent them as silently accepted opaque JSON blobs. Next: import existing measured discovery recipes into the IR, numerical sketch constraints, per-operation native regeneration/cache and viewer controls. A code adapter owns its actual API version; future adapters may support different subsets and must report unsupported operations. See [product direction](../cad/PRODUCT_DIRECTION.md).

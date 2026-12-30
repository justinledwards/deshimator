# Deterministic source intersection diagnosis and opt-in axis-aligned source union

Branch: `dsh/intersections-union` (created from `origin/research` `d06f622`,
which includes source-topology repair `62812ee` and the sign witness).
All work is committed on this branch only; `main`, live research, classifier,
learned-policy, field/simplify code and existing gate thresholds were not
modified. Nothing was pushed. Reports are source-derived
(`sourceDerived=true`, `sourceFree=false`, `recipeEmitted=false`) and never emit
a `.dsh.gz` or DSH curve recipe.

Files added/changed:

- `solver/robust_predicates.go`: adaptive filtered `orient2d`/`orient3d` with
  exact `math/big.Rat` fallback (every float64 exact), exact projected 2D
  point/edge classification.
- `solver/source_intersections.go`: deterministic triangle-triangle
  intersection/contact classification, per-shell/per-pair localization,
  bounded sorted samples, cluster/repair assessment, reusable API.
- `solver/source_union.go`: explicitly opt-in exact axis-aligned oriented
  winding occupancy union, validation, refusals with input retention.
- `solver/source_intersections_test.go`, `solver/source_union_test.go`,
  `cmd/deshimator/source_union_test.go`: unit/CLI tests.
- `cmd/deshimator/main.go`: new `intersections` command, new `-source-union`
  flag on `source` (plus `source-union` alias). Default `source` behavior is
  unchanged.
- `research/holdouts/source-intersections/gen_fixtures.py` (stdlib-only Python,
  independent of Go), `validate.py`, `fixtures/` (24 binary STL fixtures +
  `manifest.json`), `validation.json`.

## Phase 1 — exact deterministic intersection localization/classification

### API and CLI

- `solver.DiagnoseSourceIntersections(scan)` /
  `DiagnoseSourceIntersectionsWithOptions(scan, SourceIntersectionOptions)`.
  `SourceIntersectionOptions{NearTolerance, SampleLimit}`; `NearTolerance <= 0`
  selects `max(1e-12, extent*1e-9)`; sample lists are always capped at 16.
- CLI: `deshimator intersections -in mesh.stl -out prefix [-near-tol x]
  [-samples n]` writes `prefix-intersections.json`, prints a one-line summary,
  exits `0` for clean, `2` for unsupported interactions, `1` load/usage error.
  It works on arbitrary STL/OBJ/PLY/JSON meshes.
- JSON is deterministic (no timings, no map-order effects; sorted bounded
  samples; stable IDs `self:<shell>:<faceA>:<faceB>:<kind>` and
  `pair:<shellA>:<shellB>:<faceA>:<faceB>:<kind>` using canonical exact-weld
  face indices). `validation.json` records byte-identical repeated runs.

### Predicates and interaction kinds

All contact/crossing tests use adaptive exact orientation predicates (fast
float filter + exact `big.Rat` fallback), exact rational interval ordering
fallback for near-touching plane-intersection segments, and exact 2D projected
point-in-triangle tests. Only pairs sharing no canonical vertex index are
evaluated (topologically adjacent faces excluded); degenerate triangles are
skipped and counted. Kind counts are fixed-order:

| Kind | Meaning |
|---|---|
| `proper_crossing` | positive-length interior transversal triangle-triangle crossing (including zero-orientation vertex endpoint when the triangle still straddles the other plane) |
| `vertex_on_face` | vertex on triangle plane strictly inside face |
| `vertex_on_edge` | vertex on triangle plane in edge interior |
| `edge_on_face` | edge lying in other triangle plane with interior overlap |
| `edge_on_edge` | collinear overlapping edges or point edge-edge contact |
| `coplanar_overlap` | coplanar triangles with positive-area overlap |
| `coplanar_touch` | coplanar boundary-only point contact |
| `vertex_vertex` | coincident vertex contact (normally welded/topologically adjacent) |
| `near_contact` | no exact interaction, triangle distance <= tolerance (reported distance) |

Contacts (`vertex_on_face`, `vertex_on_edge`, `vertex_vertex`, `edge_on_face`,
`edge_on_edge`, `coplanar_overlap`, `coplanar_touch`) are counted separately
from `proper_crossings` and `near_contact`.

### Fixture classification: touching vs intersecting (7 independent fixtures)

Counts below are from `validation.json` (all 7/7 passed; repeated runs byte
identical; defaults shown unless noted):

| Fixture | Proper | Contacts by type | Near | Relation / exit |
|---|---:|---|---:|---|
| `d_clean_box` | 0 | 0 | 0 | clean / 0 |
| `d_disjoint_boxes` | 0 | 0 | 0 | clean / 0 |
| `d_touching_vertex_on_face` (tetra apex strictly inside cube face triangle) | 0 | `vertexOnFace=3` | 0 | touching / 2 |
| `d_touching_vertex_on_edge` (apex on cube face triangulation diagonal) | 0 | `vertexOnEdge=6` | 0 | touching / 2 |
| `d_intersecting_boxes` (two overlapping boxes) | 8 | `edgeOnEdge=4` | 0 | intersecting / 2 |
| `d_partial_face_touch` (partial coplanar face contact, no shared vertices) | 0 | `coplanarOverlap=2`, `vertexOnFace=6`, `vertexOnEdge=10` (18) | 0 | touching / 2 |
| `d_near_contact_boxes` (1e-5 gap) with `-near-tol 1e-4` | 0 | 0 | 62 | near_contact / 2 |
| same near fixture with default tolerance (`~2e-9`) | 0 | 0 | 0 | not flagged / 0 |

The vertex-on-edge case is exact per triangle pair: the tetra apex lies on the
cube face triangulation diagonal, so the exact classifier reports
`vertex_on_edge` rather than incorrectly claiming `vertex_on_face` for those
triangle pairs. The near-contact fixture demonstrates that near contact is an
explicit tolerance decision, never silently folded into exact contact.

### Residual geometric intersections on the 7 real CC0 cases (after source topology repair)

Each input was run through the existing `source` repair (unchanged), then
diagnosed twice on the repaired STL. All 7 cases passed deterministic repeat
(byte-identical JSON), finite numbers, bounded ≤16 samples, and prior SHA256
checks. Per-case types:

| Case | Tris in→out | Repaired topology (Boundary/NonManifold/Deg/Dup/Comp/Euler) | Proper self | Proper shell-pair | Self contacts (breakdown) | Near | Proper clusters: total / isolated / path events / max / grazing |
|---|---:|---|---:|---:|---|---:|---|
| 3DBenchy | 225706→225154 | 0/0/0/0/1/-8 | **147** | 0 | **64**: 45 `vertexOnEdge`, 9 `edgeOnFace`, 7 `edgeOnEdge`, 3 `vertexOnFace` | 2 | 40 / 7 / 140 / 17 / 24 |
| 3DBenchy_rot37_scale_trans | 225706→225154 | 0/0/0/0/1/-8 | **155** | 0 | 0 | 0 | 42 / 7 / 148 / 17 / 20 |
| LowPoly_Trenchy | 79964→79964 | 0/0/0/0/3/2 | **4** (shell 0) | 0 | **20** (shell 0): 16 `edgeOnFace`, 3 `coplanarOverlap`, 1 `vertexOnFace` | 0 | 3 / 2 / 2 / 2 / 0 |
| utah-teapot-solid | 9438→9438 | 0/0/0/0/1/0 | **3** | 0 | **2**: `vertexOnFace=2` | 0 | 3 / 3 / 0 / 1 / 0 |
| bananas | 46868→46868 | 0/0/0/0/9/18 | 0 | **2004** (7 pairs) | 0 | 0 | no self crossings |
| bananas_rot37_scale_trans | 46868→46868 | 0/0/0/0/9/18 | 0 | **2004** (7 pairs) | 0 | 0 | no self crossings |
| 3DTrenchy | 315260→315260 | 0/0/0/0/4/4 | 0 | 0 | 0 | 0 | clean / exit 0 |

Before→after residual crossing counts match the prior report
(151→147 / 159→155 Benchy, 4→4 LowPoly, 4→3 teapot, 0+2004→0+2004 bananas,
0→0 3DTrenchy). The new classifies add locally resolved contact evidence:

**How residuals relate to repaired topology (what changed and why):**

- **3DBenchy (base)**: repaired output is a closed manifold surface
  (boundary=0, nonmanifold=0, duplicate=0, 1 component, Euler -8, 225,154 tris)
  with 147 proper self-crossing triangle pairs. The crossing adjacency graph
  (events connected when involved faces share a face or edge) has **40
  clusters**: **140/147 (95.2%) are in connected path clusters** of size ≥2
  (largest cluster sizes 17, 13, 11, 9, 9, 8, 6, 5) and **7/147 are isolated**
  spots. 24/147 proper crossings are grazing (|dot(unit normals)| ≥ 0.95), i.e.
  near-coplanar thin/slit-like crossings. No exact duplicate or reversed
  duplicate faces remain. Base coordinates also produce 64 exact
  contacts (mostly `vertexOnEdge`/`edgeOnFace`), 0 coplanar overlaps, and 2
  near contacts within `max(1e-12, extent*1e-9)`.
- **3DBenchy_rot37_scale_trans**: same repaired topology/triangle count, but
  the rotation/scale destroys exact vertex/edge-incidence coincidences:
  contacts drop 64→0 and near contacts 2→0, while proper crossings rise
  147→155. Still 148/155 in connected path clusters (42 clusters, largest 17,
  grazing 20, 7 isolated). This demonstrates contact vs crossing classification
  is coordinate-exact, not a tolerance artifact.
- **LowPoly_Trenchy**: 4 proper self crossings are all on shell 0
  (60,044 tris; shells 1 and 2 are clean closed genus-0 shells). Proper events
  form 3 clusters (sizes 2,1,1; 2 path events, 2 isolated; max 2). Shell 0 also
  has 20 exact self contacts, including 3 positive-area coplanar overlaps and
  16 edge-on-face contacts, plus 1 vertex-on-face; no duplicate/reversed
  duplicate faces remain. These contacts are separate from the 4 proper
  crossings.
- **utah-teapot-solid**: 3 proper self crossings, all isolated (3 clusters of
  size 1, 0 path events, grazing 0), plus 2 `vertexOnFace` contacts. One proper
  crossing is a very thin exact sliver at a vertex/plane cluster (coordinates
  differ by ~4.8e-7 in z); exact predicates classify it as a genuine
  `proper_crossing` in float input geometry, not by heuristic tolerance.
- **bananas / bananas_rot37_scale_trans (identical after exact weld)**:
  9 clean closed manifold shells (each 1 component, Euler 2, boundary=0,
  nonmanifold=0), **no self crossings/contacts**, **2004 proper cross-shell
  crossings in 7 intersecting shell pairs**, 0 contacts/near, 0 self. Shell 1
  has negative signed volume (−946.128 base / −47,924.228 rotated) and is not a
  nested cavity; it is the inverted shell. Pair breakdown (same for both):

| Shell pair | Proper crossings |
|---|---:|
| 0–3 | 388 |
| 0–4 | 328 |
| 1–2 | 241 |
| 1–3 | 64 |
| 1–4 | 268 |
| 2–4 | 282 |
| 3–4 | 433 |

Sampled stable pair IDs/locations (≤16 sorted) are in `validation.json`; e.g.
`pair:1:2:9233:13767:proper_crossing` etc.

### Repair ambiguity assessment (no invented holes / no shell merge or drop)

Every diagnosis report includes `repairAssessment`. For the residual real cases
`safeLocalRepair=false` and reasons are explicit:

- 3DBenchy base: `proper_self_intersection_requires_local_surface_edit_not_topology_only_repair`,
  `simultaneous_contact_and_crossing_ambiguous`.
- 3DBenchy rotated: `proper_self_intersection_requires_local_surface_edit_not_topology_only_repair`.
- LowPoly_Trenchy: same two reasons as Benchy base (4 proper + 20 contacts).
- utah-teapot-solid: same two reasons (3 proper + 2 contacts).
- bananas / bananas_rot: `cross_shell_intersection_requires_explicit_boolean_union_or_source_edit`,
  `shells_must_not_be_merged_or_dropped_implicitly` (plus existing inverted
  shell evidence).
- 3DTrenchy: clean, no residual interactions.
- Fixtures: `d_partial_face_touch`, `d_touching_vertex_on_face`,
  `d_touching_vertex_on_edge` are unsupported contacts with no exact
  duplicate/coincident face evidence; `d_intersecting_boxes` is cross-shell
  proper crossing; `d_near_contact_boxes` is `near_contact_within_tolerance_ambiguous`.
  A deterministic local repair is reported only when interactions are exact
  duplicate/reversed-duplicate face evidence (candidate operations
  `remove_duplicate_faces`/`remove_reversed_duplicate_faces`), which existing
  source repair already handles; no sampling/guessing/hole filling/capping/
  shell merge/drop is performed.

## Phase 2 — explicitly selected opt-in exact axis-aligned union experiment

### Mode, labeling and safety policy

- CLI (explicit opt-in, **not default**): `deshimator source -in mesh.stl -out
  prefix -source-union` (or alias `deshimator source-union ...`). Default
  `source` remains conservative topology repair (`mode=source-repair`).
- API: `solver.UnionSourceShells(scan, SourceUnionOptions{MaxGridCells})`
  returns `SourceUnionResult{Mesh, Report}`.
- Report labels: `mode="source-union"`, `sourceDerived=true`, `sourceFree=false`,
  `recipeEmitted=false`, `reduced=false`, `explicitOptIn=true`,
  `approximate=false`; `exactUnion=true` only for a validated exact result;
  `status="exact"|"refused"`; refused reports have `refused=true`,
  `retainedInput=true`, explicit sorted `reasons`, and output mesh exactly the
  input. No `.dsh.gz`/recipe is ever written.
- Method is **exact**: all input faces must be non-degenerate axis-aligned
  triangles; opposite-orientation coincident faces (e.g. full-face touching
  boxes) are cancelled as internal contact faces; every undirected edge must
  have balanced forward/backward orientation (closed oriented 2-chain).
  Oriented winding along +x is evaluated on a deterministic coordinate-
  compressed occupancy grid using exact 2D point-in-triangle predicates at
  sample points chosen to avoid all projected triangle edges. Material is
  `winding > 0`; outward shells add +1, inward cavity shells subtract 1, so
  cavities (including partially filled cavities and islands in cavities) are
  preserved. Boundary quads are extracted with outward orientation and welded
  grid vertices. No SDF, voxel remesh approximation, hole fill, or invented
  geometry is used.
- Refusal policy: unsupported/ambiguous/non-axis/self-intersecting/lower-
  dimensional contact/validation-failure cases retain the input unchanged and
  list reasons; no shell is implicitly merged or dropped on ambiguity. Nested
  outward shells are refused rather than silently dropping the inner shell;
  positive shells inside another solid's cavity (separate islands) are allowed
  because their interior lies in air, not in material.
- Output validation in Go before emitting `exact`: closed manifold output
  (boundary=0, nonmanifold=0, degenerate=0, duplicate=0, fans=0, winding=0),
  expected boundary component count (`solid material components + bounded empty
  components`), expected surface Euler (`2 * cubical Euler` of material cells),
  signed volume equals material occupancy volume (relative tolerance `1e-9`),
  bounds equal material occupancy bounds, coordinates exactly from input, and
  zero residual proper/contact/near configurations from the Phase 1
  diagnosis. If any check fails the union is refused with
  `validation_failed:<check>` and input retained.

### Ground-truth fixtures and results (independent stdlib Python)

`gen_fixtures.py` writes 24 binary STL fixtures (10 exact union cases, 7
refused union cases, 7 diagnostic cases) + `fixtures/manifest.json` with
SHA256 hashes, box/solid ground truth specs and exact analytic expectations.
`validate.py` independently re-derives union ground truth occupancy meshes in
Python, checks analytic volume/bounds/components/Euler/closure, parses output
STLs, checks topology/volume/bounds, and computes two-way + local centroid
surface fit (expected↔output) plus before/default comparisons.

Exact cases handled (all pass; output closed manifold, no residual crossings;
two-way/local max fit distance ≤ 1.05e-15; output STL volume matches analytic
to ≤1e-14):

| Fixture | Configuration | Before input (tris, signed-vol sum, proper/contacts) | After union (tris, volume, shells/solid/bounded-empty/Euler) | Grid cells | Removed internal faces | Validation runtime ms (2 union runs + checks) |
|---|---|---|---:|---:|---:|---:|
| `u_single_box` | single box | 12, 6, 0/0 | 12, 6, 1/1/0/2 | 1 | 0 | 4.9 |
| `u_two_overlapping_boxes` | two overlapping boxes | 24, 10, 8/4 | 92, 9, 1/1/0/2 | 27 | 0 | 25.1 |
| `u_two_disjoint_boxes` | disjoint control | 24, 2, 0/0 | 24, 2, 2/2/0/4 | 27 | 0 | 5.9 |
| `u_touching_full_face` | full shared face | 24, 2, 0/0 | 20, 2, 1/1/0/2 | 2 | 4 | 10.4 |
| `u_partial_face_touch` | partial coplanar face touch, no shared vertices | 24, 5, 0/18 | 68, 5, 1/1/0/2 | 18 | 0 | 20.5 |
| `u_three_boxes_chain` | three overlapping boxes chain | 36, 24, 0/104 | 44, 20, 1/1/0/2 | 5 | 0 | 39.7 |
| `u_box_with_cavity` | outer box + inward cavity | 24, 56, 0/0 | 120, 56, 2/1/1/4 | 27 | 0 | 27.7 |
| `u_box_with_cavity_plus_overlap` | cavity solid + overlapping box (cavity intact) | 36, 57.5, 4/24 | 152, 57, 2/1/1/4 | 45 | 0 | 48.9 |
| `u_box_with_cavity_filled_by_overlap` | overlap fills part of cavity | 36, 59, 16/8 | 360, 58, 2/1/1/4 | 125 | 0 | 74.4 |
| `u_box_with_cavity_plus_island_in_cavity` | solid island inside cavity | 36, 57, 0/0 | 420, 57, 3/2/1/6 | 125 | 0 | 85.7 |

The exact engine itself reported 0.4–40 ms per fixture; `validation.json`
timings include two CLI runs plus independent before/default checks. Output
triangle counts can exceed input counts because planar faces are partitioned on
the compressed coordinate grid; geometry/volume/bounds are exact and closed
manifold.

Refused/ambiguous configurations (all exit `2`, report refused, input STL
geometry retained exactly):

| Fixture | Reason(s) |
|---|---|
| `u_nested_outward_shells_ambiguous` | `nested_outward_shells_ambiguous` (inner outward shell inside outer material) |
| `u_edge_touching_boxes_ambiguous` | `net_shell_invalid ... nonManifold=1 ... fans=2` (zero-volume edge contact) |
| `u_duplicate_coincident_shells` | `duplicate_same_orientation_faces_ambiguous` |
| `u_inverted_shell_no_parent` | `inverted_shell_without_containing_outer` |
| `u_non_axis_rotated_box` | `unsupported_non_axis_aligned_face` |
| `u_non_box_overlapping_shells` (overlapping octahedra) | `unsupported_non_axis_aligned_face` |
| `u_open_box_shell_ambiguous` | `open_or_inconsistently_oriented_surface` |

The 7 real CC0 inputs are all non-axis-aligned; explicit union on each exits
`2`, reports refused/retained input, and refuses with
`unsupported_non_axis_aligned_face` (recorded in `validation.json`
`realUnionRefusals`). Default source repair behavior is checked to remain
`mode=source-repair` (not union).

### Limits and invariants

- Intersection diagnosis: exact predicates are adaptive float/Rat, deterministic,
  no NaN/Inf output; near contact is tolerance-based (`max(1e-12, extent*1e-9)`
  default, overridable) and reported separately. Topologically adjacent faces
  sharing a canonical vertex index are excluded; degenerate faces are skipped
  and counted. Sample lists are bounded to ≤16 sorted entries (top-level, per
  shell, per pair). Diagnosis does not repair geometry.
- Union: only axis-aligned orthogonal closed oriented shells (boxes and valid
  orthogonal polyhedra), with strictly nested inward cavity shells; non-axis
  faces, same-orientation duplicate faces, open/unbalanced surfaces, zero-volume
  edge/vertex shell contacts, near contacts between shells, nested outward
  shells, self-intersecting/contacting shells, and validation failures are
  refused with input retention. Coordinate grid is capped at `MaxGridCells`
  (default 250,000). No general triangle-mesh boolean, no SDF/approximate exact
  claim, no hole filling/capping/invented geometry, no implicit shell merge/drop,
  no DSH recipe. A refused union is explicitly not a union.

## Exact commands and results

In this sandbox `HOME`/default Go build cache was read-only, so a workspace
cache was used (`CGO_ENABLED=0 GOCACHE=$PWD/.worktmp/cache
GOTMPDIR=$PWD/.worktmp/tmp`); on a normal checkout the equivalent standard
commands are:

```sh
go build -o /tmp/deshimator ./cmd/deshimator
python3 research/holdouts/source-intersections/gen_fixtures.py
python3 research/holdouts/source-intersections/validate.py \
  --bin /tmp/deshimator \
  --out research/holdouts/source-intersections/validation.json
go test ./solver ./cmd/...
```

Additional CLI examples:

```sh
# Phase 1 reusable diagnosis on any mesh (writes prefix-intersections.json)
deshimator intersections -in model.stl -out diag
deshimator intersections -in model.stl -out diag -near-tol 1e-4

# Phase 2 explicit opt-in union experiment (not default; writes STL + report)
deshimator source -in boxes.stl -out union -source-union
deshimator source-union -in boxes.stl -out union
```

Validation result (this run):

- `validate.py`: exit `0`; `allPassed=true`; diagnostic fixtures `7/7`;
  union fixtures `17/17` (10 exact + 7 refused); real cases `7/7`; real union
  refusals `7/7`; wall **73.52 s**; `validation.json` 375 KB.
- Real case single-pass runtimes (from this validation run): source repair
  5.99 s Benchy, 10.55 s Benchy rotated, 6.29 s 3DTrenchy, 1.45 s LowPoly,
  0.87 s bananas, 1.52 s bananas rotated, 0.15 s teapot; repaired-mesh
  intersection diagnosis 4.56 s, 10.76 s, 2.74 s, 0.69 s, 0.24 s, 0.31 s,
  0.06 s respectively (validator runs intersections twice and compares bytes).
- `go test ./solver ./cmd/... -count=1`: exit `0`;
  `ok deshimator/solver 28.537s`, `ok deshimator/cmd/deshimator 0.052s`,
  `ok deshimator/cmd/operationdiscover 0.005s`; all other command packages have
  no test files. New tests cover exact classification (proper, contacts,
  coplanar overlap, near tolerance), sorting/bounded samples, determinism,
  exact union volumes/bounds/topology/cavities/touching faces, refusal reasons,
  input retention, CLI labels/exit codes/no-DSH, and default-mode isolation.

No push, no main/live-research changes, no branch merge, no gate relaxation.

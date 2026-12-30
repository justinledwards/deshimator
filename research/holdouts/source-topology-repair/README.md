# Deterministic source-topology diagnosis and safe source-surface repair

Branch: `dsh/source-topology-repair` (created from `origin/research` `840575b`).
All work is committed on this branch only; `main`, live research, classifier,
learned-policy, and geometry-first source-free field/simplify code were not
modified.

This is **source-derived topology repair**, not a source-free field/curve
recipe. Reports always expose `mode="source-repair"`, `sourceDerived=true`,
`sourceFree=false`, `recipeEmitted=false`, `reduced=false`, `noReduce=true`.
No `.dsh.gz` recipe is emitted. Output `.stl` contains the repaired input
surface; coordinates are never moved, rescaled, or newly introduced.

## API, operations, labeling and CLI

- `solver.DiagnoseSourceTopology(scan) (SourceDiagnosis, error)`:
  deterministic, sorted/bounded localized findings with stable IDs:
  - connectivity: vertex-connected vs shared-edge vs correctly-oriented
    manifold face islands + mismatch component counts; pinched fans/winding;
  - non-manifold edges, pinched fans, duplicate/reversed-duplicate/degenerate
    faces, exact T-junction seam markers, winding inconsistencies;
  - open boundaries classified as intentional planar open sheets (preserved)
    vs unresolved/open-boundary defects (unsupported), never capped;
  - shell relations: `disjoint`, `touching`, `nested_cavity`, `intersecting`;
    self-intersections and shell-pair crossings; inverted closed shells; tiny
    genuine closed components reported as preserved, never dropped.
  - Every finding has a reason code, total count, `supported` flag, detail and
    deterministic sorted samples bounded to 16 (stable IDs, locations, face /
    vertex / edge / shell indices). No map iteration order affects output.
- `solver.RepairSourceTopology(scan) (SourceRepairResult, error)` /
  `RepairSourceTopologyWithOptions`: conservative local operations only:
  1. exact equal-position vertex welding only (`weld_exact_vertices`);
  2. exact duplicate and orientation-supported reversed-duplicate removal
     (`remove_duplicate_faces`, `remove_reversed_duplicate_faces`); ambiguous
     reversed duplicates (e.g. closed shells sharing a face) are retained;
  3. exact/scale-aware collinear T-junction marker splitting
     (`split_t_junction_edges`), iterated when a split exposes another seam;
  4. degenerate-face removal only when it cannot create new boundary edges
     (`remove_degenerate_faces`);
  5. deterministic shared-edge orientation propagation
     (`flip_faces_for_orientation_consistency`) and unambiguous standalone
     closed-shell positive-volume normalization (`flip_inverted_closed_shells`);
     nested cavities, intersecting/touching shells and conflicts are not
     silently reoriented.
  No bridging, filling, capping, island dropping, shell merging, or reduction.
  Re-running on clean/repaired output applies no further operations and writes
  identical coordinates/indices (idempotent).
- CLI (`deshimator source` or `deshimator pack -source-repair`):
  ```sh
  deshimator source -in model.stl -out result -no-reduce
  # same path:
  deshimator pack -in model.stl -out result -source-repair -no-reduce
  ```
  Writes `result.stl` and `result-report.json` (JSON `SourceRepairReport`);
  never writes `.dsh.gz`. Exit status: `0` = clean or repaired with no
  unsupported residual; `2` = partially diagnosed / residual unsupported
  defects; `1` = load/usage error. `-no-reduce` is required semantics; the
  only implemented source-repair mode is topology-only no-reduction.

## Independent fixtures

`gen_fixtures.py` is stdlib-only Python and does not use Go solver code. It
writes 16 binary STL fixtures into `fixtures/` (11,694 bytes total; hashes in
`validation.json`): clean box, valid closed octahedral shell, intentional
planar open sheet, two disjoint boxes; duplicate face, reversed duplicate,
isolated degenerate face, exact T-junction seam, bowtie/pinched vertex,
non-manifold edge with 3 incident faces, one flipped cube face, touching
shells (tetra apex touches cube face interior, no shared vertex), nested
cavity shell (inward inner box), intersecting shells, tiny debris island
(disjoint tetra), and a small genuine open-boundary defect (box missing one
triangle).

## Exact commands and results

In this sandbox `HOME`/default Go build cache was read-only, so a writable
workspace cache was used (`CGO_ENABLED=0 GOCACHE=$PWD/.worktmp/cache
GOTMPDIR=$PWD/.worktmp/tmp`); on a normal checkout the equivalent standard
commands are:

```sh
go build -o /tmp/deshimator ./cmd/deshimator
python3 research/holdouts/source-topology-repair/gen_fixtures.py > /tmp/fixtures_manifest.json
python3 research/holdouts/source-topology-repair/validate_repair.py \
  --bin /tmp/deshimator \
  --out research/holdouts/source-topology-repair/validation.json \
  --detail 2048
go test ./solver ./cmd/...
```

Results:

- `validate_repair.py`: exit 0; fixtures 16/16 checks passed, all 16
  idempotent; real 7/7 checks passed; wall 36.95 s; validation JSON 335,465 B;
  built binary 15,087,283 B.
- `go test ./solver ./cmd/...`: exit 0, `ok deshimator/solver 27.585s`,
  `ok deshimator/cmd/deshimator 0.014s`, `ok deshimator/cmd/operationdiscover
  0.005s`, all other command packages have no test files; total wall 28.04 s.
  New tests: `solver/source_repair_test.go` (diagnosis localization/connectivity,
  all fixture behaviours, exact weld, ambiguous face-sharing shells,
  labels/JSON finiteness/idempotence) and `cmd/deshimator/source_test.go` (CLI
  and `pack -source-repair` labels, exit codes, no DSH).
- Independent Python checks in `validate_repair.py`: output STL topology
  counts, fans/winding, bounds, recentered signed volume match Go reports;
  every fixture and every real output has `boundsMaxDelta=0`,
  `boundsExact=true`, `coordinatesUnchanged=true`; all applicable two-way /
  reverse / high-curvature / worst-local error P95 and max values are **0**
  after a documented numerical zero clamp (`1e-8 * max(1, extent)`; sample
  count 2048).

## Real CC0 QA matrix (7 defective-source cases)

Read-only inputs under `/mnt/allflash/deshimator-qa/`; not copied. SHA256:

| Case | SHA256 | Path |
|---|---|---|
| 3DBenchy | `6ab57f1c3f8e86bc3cbd302c6fa6270acf06277c6335454e922419c25d42e97e` | `inputs/cc0/3DBenchy.stl` |
| 3DBenchy_rot37_scale_trans | `65e42bdbf4727b6593b934b1c3d97591ec85b8f7f42be74d0042d14a45de4f92` | `inputs/cc0_transformed/3DBenchy_rot37_scale_trans.stl` |
| 3DTrenchy | `44c42574f4be3540006eb734753f2457253e878b13be6d2169d653ed827d4941` | `inputs/cc0/3DTrenchy.stl` |
| LowPoly_Trenchy | `2f3c14980757283a94816c0bf4cc2819931697cc759af0bec12f04dde3bea7af` | `inputs/cc0/LowPoly_Trenchy.stl` |
| bananas | `1b0225fc0ad109d1af24560e92117ed0de9f5f0b83b0848efbb5b9df72cf19b0` | `inputs/cc0/bananas.stl` |
| bananas_rot37_scale_trans | `bb0563aac90a0ae16456697483f87bef467f225b9e7f3a92009ca6289dd9b8c9` | `inputs/cc0_transformed/bananas_rot37_scale_trans.stl` |
| utah-teapot-solid | `0ba068b3ffd2a927b72d5037a163fcc17860bc474c06f0e85a78ad34faccce15` | `inputs/cc0/utah-teapot-solid.stl` |

Topology columns are `Boundary/NonManifold/Degenerate/DuplicateFaces/Components/Euler`.
Crossings are `self+shellPair before→after`. Localized before counts: NM edges,
duplicate/reversed duplicate, degenerate, exact T-junction markers, pinched
fans, winding edges. Runtime is report `elapsedMs` at 2048 verification samples
(real sum 25,382.4 ms; wall 36.95 s including independent Python parsing).

| Case | Tris in→out | Before topo | NM edges | Dup/Rev | Deg | TJunc | Fans | Wind | Crossings | Applied ops | After topo | Residual | Status/exit | ms |
|---|---:|---|---:|---:|---:|---:|---:|---:|---:|---|---|---|---:|---:|
| 3DBenchy | 225706→225154 | 0/502/563/9/1/277 | 502 | 9/0 | 563 | 9 | 388 | 489 | 151+0→147+0 | remove_duplicate_faces:9, split_t_junction_edges:11, remove_degenerate_faces:543 | 0/0/0/0/1/-8 | self_intersection:147 (unsupported) | partial/2 | 5622.2 |
| 3DBenchy_rot37_scale_trans | 225706→225154 | 0/502/552/9/1/277 | 502 | 9/0 | 552 | 0 | 388 | 489 | 159+0→155+0 | remove_duplicate_faces:9, remove_degenerate_faces:543 | 0/0/0/0/1/-8 | self_intersection:155 (unsupported) | partial/2 | 10111.1 |
| 3DTrenchy | 315260→315260 | 0/0/1/0/4/4 | 0 | 0/0 | 1 | 1 | 0 | 0 | 0+0→0+0 | split_t_junction_edges:1 | 0/0/0/0/4/4 | - | repaired/0 | 5873.7 |
| LowPoly_Trenchy | 79964→79964 | 0/0/4/0/3/2 | 0 | 0/0 | 4 | 4 | 0 | 0 | 4+0→4+0 | split_t_junction_edges:4 | 0/0/0/0/3/2 | self_intersection:4 (unsupported) | partial/2 | 1336.3 |
| bananas | 46868→46868 | 0/0/0/0/9/18 | 0 | 0/0 | 0 | 0 | 0 | 0 | 0+2004→0+2004 | - | 0/0/0/0/9/18 | shell_intersecting:7 (unsupported), inverted_shell:1 (unsupported) | partial/2 | 813.3 |
| bananas_rot37_scale_trans | 46868→46868 | 0/0/0/0/9/18 | 0 | 0/0 | 0 | 0 | 0 | 0 | 0+2004→0+2004 | - | 0/0/0/0/9/18 | shell_intersecting:7 (unsupported), inverted_shell:1 (unsupported) | partial/2 | 1485.9 |
| utah-teapot-solid | 9438→9438 | 0/0/5/0/1/0 | 0 | 0/0 | 5 | 5 | 0 | 0 | 4+0→3+0 | split_t_junction_edges:5 | 0/0/0/0/1/0 | self_intersection:3 (unsupported) | partial/2 | 140.0 |

### Exactly what repaired and what remains unsupported (7 real cases)

- **3DTrenchy — repaired (exit 0):** one exact T-junction collinear seam marker
  resolved (long edge split); closed 4-shell topology, all counts
  `0/0/0/0/4/4`; fan/winding=0; crossings=0; signed volume applicable and
  preserved (`40127.12539816541 → 40127.12539814902`, Δ −1.64e-8); exact
  bounds/coordinates. Shell relations are geometrically disjoint.
- **3DBenchy (both base and rotated/scaled) — topology repaired, partial
  (exit 2):** exact duplicate faces (9), degenerate seam/artifact faces, all
  502 non-manifold edges, 388 pinched fans and 489 winding errors resolved;
  output is a closed manifold shell (`0/0/0/0/1/-8`, 225154 tris, Euler changed
  from 277 because redundant/zero-area artifact faces were removed), signed
  volume preserved exactly (`15550.531...` base, `787681.046...` rotated).
  Residual **self-intersection** crossings remain unsupported (`147` base,
  `155` rotated; from `151`/`159`); no geometry was moved to guess fixes.
  Original required 11 T-junction splits over iterative passes; the transformed
  copy's seam faces are at raw threshold/rounding boundary and were resolved by
  duplicate + safe degenerate removal (543) without a T-junction op, reaching
  the same closed topology and tri count.
- **LowPoly_Trenchy — topology repaired, partial (exit 2):** 4 exact T-junction
  markers split, degenerate count 4→0, 3 closed shells preserved; residual
  **self-intersection** count 4 unsupported; signed volume preserved Δ −3.54e-8
  (crossings prevent volume applicability); crossings unchanged.
- **utah-teapot-solid — topology repaired, partial (exit 2):** 5 exact
  T-junction seam markers split (raw topology sees 5 degenerate markers even
  though normalized stock baseline hides them); degenerate 5→0, closed shell
  preserved; residual **self-intersection** 4→3 unsupported; signed volume
  preserved Δ +2.53e-10; Euler 0→0.
- **bananas and bananas_rot37_scale_trans — unsupported, unchanged (exit 2):**
  9 valid closed shells, no local face/edge defect corrected; 7 shell pairs
  intersect (2,004 proper crossings) and one shell has negative signed volume
  while intersecting other shells (whole-shell orientation flip is ambiguous);
  residual unsupported reasons `shell_intersecting`, `inverted_shell`. No
  shells merged, dropped or split; volume/bounds/coordinates unchanged.

### Fixture matrix (16 independent fixtures)

All fixtures pass label/exit/bounds/coordinate/zero-error/independent-STL
checks and idempotence. `Clean`/`repaired` exit 0; `partial` exit 2.
Unchanged clean controls: `clean_box`, `valid_closed_shell`,
`open_sheet` (open-boundary preserved, not capped),
`clean_two_disjoint_boxes`, `nested_cavity_shell` (inner inward shell negative
volume preserved, relation `nested_cavity`), `tiny_debris_island` (both
components preserved, `tiny_component_preserved`). Unsupported unchanged:
`bowtie_pinched_vertex` (`pinched_fan`),
`non_manifold_edge` (`non_manifold_edge` + `pinched_fan` +
`open_boundary_defect`), `touching_shells` (`shell_touching`),
`intersecting_shells` (`shell_intersecting`), `open_boundary_defect`
(3-edge hole preserved, not capped). Repaired: `duplicate_face`,
`reversed_duplicate`, `degenerate_face`, `exact_t_junction_seam`,
`one_flipped_face_cube`.

| Case | Tris in→out | Before topo | NM | Dup/Rev | Deg | TJunc | Fans | Wind | Shell/cross | Ops | After topo | Residual | Status/exit | ms |
|---|---:|---|---:|---:|---:|---:|---:|---:|---|---|---|---|---|---:|
| bowtie_pinched_vertex | 8→8 | 0/0/0/0/1/3 | 0 | 0/0 | 0 | 0 | 1 | 0 | - | - | 0/0/0/0/1/3 | pinched_fan:1 (unsupported) | partial/2 | 1.4 |
| clean_box | 12→12 | 0/0/0/0/1/2 | 0 | 0/0 | 0 | 0 | 0 | 0 | - | - | 0/0/0/0/1/2 | - | clean/0 | 2.8 |
| clean_two_disjoint_boxes | 24→24 | 0/0/0/0/2/4 | 0 | 0/0 | 0 | 0 | 0 | 0 | - | - | 0/0/0/0/2/4 | - | clean/0 | 2.6 |
| degenerate_face | 13→12 | 3/0/1/0/2/3 | 0 | 0/0 | 1 | 0 | 0 | 0 | - | remove_degenerate_faces:1 | 0/0/0/0/1/2 | - | repaired/0 | 2.7 |
| duplicate_face | 13→12 | 0/3/0/1/1/3 | 3 | 1/0 | 0 | 0 | 3 | 0 | - | remove_duplicate_faces:1 | 0/0/0/0/1/2 | - | repaired/0 | 2.7 |
| exact_t_junction_seam | 6→6 | 0/0/1/0/1/2 | 0 | 0/0 | 1 | 1 | 0 | 0 | - | split_t_junction_edges:1 | 0/0/0/0/1/2 | - | repaired/0 | 1.7 |
| intersecting_shells | 24→24 | 0/0/0/0/2/4 | 0 | 0/0 | 0 | 0 | 0 | 0 | shell_intersecting:1 | - | 0/0/0/0/2/4 | shell_intersecting:1 (unsupported) | partial/2 | 3.0 |
| nested_cavity_shell | 24→24 | 0/0/0/0/2/4 | 0 | 0/0 | 0 | 0 | 0 | 0 | - | - | 0/0/0/0/2/4 | nested_cavity:1 | clean/0 | 3.7 |
| non_manifold_edge | 5→5 | 2/1/0/0/1/2 | 1 | 0/0 | 0 | 0 | 2 | 0 | - | - | 2/1/0/0/1/2 | non_manifold_edge:1, pinched_fan:2, open_boundary_defect:2 (unsupported) | partial/2 | 1.1 |
| one_flipped_face_cube | 12→12 | 0/0/0/0/1/2 | 0 | 0/0 | 0 | 0 | 0 | 3 | - | flip_faces_for_orientation_consistency:1 | 0/0/0/0/1/2 | - | repaired/0 | 2.7 |
| open_boundary_defect | 11→11 | 3/0/0/0/1/1 | 0 | 0/0 | 0 | 0 | 0 | 0 | - | - | 3/0/0/0/1/1 | open_boundary_defect:3 (unsupported) | partial/2 | 2.6 |
| open_sheet | 2→2 | 4/0/0/0/1/1 | 0 | 0/0 | 0 | 0 | 0 | 0 | - | - | 4/0/0/0/1/1 | open_sheet_preserved:4 | clean/0 | 1.4 |
| reversed_duplicate | 13→12 | 0/3/0/1/1/3 | 3 | 1/1 | 0 | 0 | 3 | 0 | - | remove_reversed_duplicate_faces:1 | 0/0/0/0/1/2 | - | repaired/0 | 2.7 |
| tiny_debris_island | 16→16 | 0/0/0/0/2/4 | 0 | 0/0 | 0 | 0 | 0 | 0 | - | - | 0/0/0/0/2/4 | tiny_component_preserved:1 | clean/0 | 2.7 |
| touching_shells | 16→16 | 0/0/0/0/2/4 | 0 | 0/0 | 0 | 0 | 0 | 0 | shell_touching:1 | - | 0/0/0/0/2/4 | shell_touching:1 (unsupported) | partial/2 | 2.7 |
| valid_closed_shell | 8→8 | 0/0/0/0/1/2 | 0 | 0/0 | 0 | 0 | 0 | 0 | - | - | 0/0/0/0/1/2 | - | clean/0 | 2.2 |

Fixture sum runtime 38.7 ms. Full per-finding samples/IDs and independent
Python STL checks are in `validation.json`.

## Baseline (stock diagnostics) comparison and AutoRemesher

Stock baseline reports (`/mnt/allflash/deshimator-qa/runs/69fc1bb/...` and
`67ad027/...`) normalized coordinates before topology counting, so their
reported `Input.Degenerate` can differ from raw STL counts (e.g. teapot
baseline `Degenerate=0` vs raw `5`; LowPoly `3` vs raw `4`). Baseline stock
warnings match the known 7-case taxonomy:

| Case | Baseline 69fc1bb warning (stock diagnostics) | Baseline input topology (report) | Source-repair diagnosis (raw) | Outcome |
|---|---|---|---|---|
| 3DBenchy (+rot) | invalid vertex fans/winding; structural families reject | 0/502/563(or552)/9/1/277; fans 388, wind 489 | same defects localized + crossings 151/159 | topology repaired; residual self-intersections 147/155 unsupported |
| 3DTrenchy | extrusion requires clean closed source | 0/0/1/0/4/4 | 1 T-junction marker | fully repaired (exit 0) |
| LowPoly_Trenchy | source has surface intersections | 0/0/3(raw4)/0/3/2 | 4 T-junction markers + 4 self crossings | topology repaired; residual 4 self-intersections unsupported |
| bananas (+rot) | source has surface intersections | 9 shells, 0/0/0/0/9/18 | 7 intersecting shell pairs, 1 inverted shell | unsupported unchanged |
| utah-teapot-solid | source has surface intersections | normalized 0/0/0/0/1/0 | raw 5 T-junction markers + 4 self crossings | topology repaired; residual 3 self-intersections unsupported |

Baseline source-free outputs were 30,000-triangle reconstructed curve fields
with bad topology/geometry gates (e.g. Benchy output boundary=32/components=2;
3DTrenchy output 3 components/nonmanifold=53; bananas output boundary=422 or
470; teapot 2 components/boundary=4 in 67ad027). Source-repair is not a
source-free reconstruction and makes no geometry/accuracy tradeoff.

AutoRemesher: **not practical to run — no binary/tool available** in `PATH` or
the QA workspace (`/mnt/allflash/deshimator-qa/bin` contains Deshimator
binaries only; no `*remesh*` executable). Historical AutoRemesher 1.2.0
results exist only as aggregate documentation in
`research/holdouts/autoremesher-ears/README.md`; they are not rerun here.
`validation.json` records `autoRemesher.available=false` and the note.

## Verification, limits and invariants

- Verified per input before/after in every report: topology counts
  (Boundary, NonManifold, Degenerate, DuplicateFaces, Components, Euler),
  vertex-fan/winding errors, bounds/min/max/spans and coordinate-set exactness,
  signed volume (applicable only for closed consistently wound non-intersecting
  inputs/outputs; numeric delta also reported when inapplicable), self and
  shell-pair crossings, two-way/reverse/high-curvature/local error metrics,
  phase runtimes.
- Limits: no self-intersection repair, no hole filling/capping, no shell
  splitting/merging/dropping, no arbitrary non-manifold-edge or bowtie
  separation, no vertex motion/remeshing/decimation (`-no-reduce` only;
  reduction returns usage error). T-junction detection requires a degenerate
  collinear face accepted at the raw `crossNorm < 1e-7` convention plus
  float32-coordinate-scale collinearity tolerance; raw vs normalized stock
  threshold differences are reported, not hidden. Open-boundary planarity is
  a deterministic heuristic for separating intentional flat open sheets from
  volume-like/open-boundary defects; neither is ever capped. Residual
  self-intersections and shell intersections remain explicit unsupported reason
  codes and exit status 2.

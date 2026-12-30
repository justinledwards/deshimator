# GF1 unseen-cohort qualification (independent QA audit)

2026-12-30. Branch `dsh/gf1-qualify` from `origin/research` at `7e46923`. This is an independent qualification/QA audit of experimental GF1 (`deshimator pack -geometry-first`) on the frozen unseen cohort; it does not modify solver or CLI code, adds no source-repair logic, does not tune per model, and does not push or edit main/research outside this worktree. The cohort was used exactly as frozen in the manifest.

## Recommendation

**Opt-in research only — do not promote GF1 to default or release.** On this 20-model unseen cohort GF1 emitted a mesh for only **6/20** inputs (all 6 passed the independent geometry/topology gate; the two accepted inputs were `antique_ceramic_vase_01` and `ceramic_vase_01`) and reached strict `Accepted` on **2/20** (2/20 `TargetMet`), while refusing **14/20** (exit 1). All 4 intentional negatives were refused and no invalid/provisional output was emitted, all 20 pack decisions were deterministic, and all 6 emitted recipes replayed byte-identically. Those are strong safety properties for a research opt-in. However:

- Coverage/acceptance is low on the unseen cohort: 6/16 manifest-closed models emitted and 2/16 were accepted. Nine of the 16 manifest-closed meshes contain proper self-intersections or inter-shell intersections that the manifest's boundary/nonmanifold/duplicate/degenerate fields do not test; GF1 correctly refuses all nine. Among the **7** closed sources that are fully valid under independent QA, GF1 emitted and passed geometry on **6/7** and refused one (`plastic_bottle_gallon`) because it could not produce a topology-preserving reconstruction.
- At matched output triangle counts GF1 is **not** the accuracy leader: MeshLab/pymeshlab QEM beat GF1 on fwd/rev P95 on **6/6** matched outputs and on 5/6 high-curvature, local and volume metrics; gltfpack was mixed (GF1 better on 5/6 fwd/rev/local/volume, gltfpack better on 4/6 high-curvature/axis), while GF1 beat AutoRemesher on all paired metrics.
- 4 of 6 emitted GF1 meshes remained above the requested target (`TargetMet=false`), field recipes are large (372875 B median, 216–740 KB), and three identical synthetic Linux recipe files now replay byte-exact on macOS arm64 (see ROOT-AUDIT.md); cross-architecture packing and field-recipe replay still require independent same-input tests.

The safe role is therefore an explicit, experimental, opt-in research path with the refusals, acceptance flags and source-free/source-derived labels shown clearly; no general-purpose CAD reconstruction, default-mode, or release claim is supported by this cohort.

## Cohort and labeling

- **Manifest:** `<QA_ROOT>/cohorts/gf1-unseen/manifest.json` (SHA-256 `dc092ae0b3a0ccaa8d46bdb02034e35e9843c621527ecd68d68bb633e5b356b6`, created `2026-12-30`), frozen 20 models: 16 closed, 2 negative_open, 2 negative_dirty. All input STL SHA-256 values were verified against the manifest. Source STLs stayed on the Linux benchmark host (`/mnt/allflash/.../stl/`, read-only, private); no model files were copied into the repository.
- **Provenance/licence summary:** Poly Haven assets are CC0; Khronos glTF-Sample-Assets are per-model licensed (CC-BY-4.0 and/or CC0-1.0) per each `LICENSE.md` recorded in the manifest. Do not redistribute where a licence forbids; the manifest remains the provenance record.
- **Manifest vs independent source validity:** all 16 closed models have 0 boundary/nonmanifold/duplicate/degenerate faces, but independent QA additionally tests crossings/contact: **9/16 closed** have proper crossings (`brass_pot_01(648), brass_pot_02(142), wooden_bowl_01(2), brass_goblets(128), tea_set_01(443), khr_duck(2), khr_barramundifish(73), khr_iridescent_dish_olives(1950), khr_iridescence_abalone(9)`), and **7/16 closed** have zero source crossings (`planter_pot_clay, jug_01, wooden_bowl_02, antique_ceramic_vase_01, ceramic_vase_01, plastic_bottle_gallon, khr_clearcoat_wicker`). All 4 negatives are source-invalid (open/dirty/intersecting). GF1's preflight refuses the 9 crossing/self-intersecting closed sources and all 4 negatives.
- **Labels:** GF1 is **source-free**: recipes begin with the 8-byte magic `DSHGF1\x00\x00` (followed by a bounded JSON plan / delta-coded curve stream) and contain no source triangle coordinates or source face tables. Public v0.3.4 default `pack` is **source-free** (curve-field reconstruction; recipes begin `DSHM2...`). v0.3.4 `-source-detail` is **source-derived**: it simplifies retained source triangles, emits STL only (no DSH recipe), and is not source-free. gltfpack/QEM/AutoRemesher are direct source-mesh simplification/remeshing baselines (not source-free recipes; not source-repair). **None of these modes is called source-repair**; no source-repair path was run or modified.

## Exact commands and environment

Environment: Linux amd64 host `Linux benchmark host`, Go `go version go1.26.8 linux/amd64`, Python 3.11.15 venv for baseline helpers; GF1 source commit `7e469236b552122bcbb7dd2c964bfbfbe053c7d3`. All packs/reruns/unpacks/baselines/QA were fresh processes, run sequentially; wall time was measured with monotonic clocks and peak RSS with `/usr/bin/time -v` (`Maximum resident set size`). Existing Go tests stayed green: `go test ./...` exited 0 (all packages; `deshimator/solver` 38.6 s) with this QA package present.

```sh
export GOCACHE=$PWD/.bench-tmp/gocache GOPATH=$PWD/.bench-tmp/gopath TMPDIR=$PWD/.bench-tmp/tmp
go build -o .bench-tmp/bin/deshimator-gf1 ./cmd/deshimator
go build -o .bench-tmp/bin/qa ./research/holdouts/gf1-qualification/qa
go build -o .bench-tmp/bin/eval ./research/holdouts/general-geometry/cmd/eval

# public v0.3.4 asset + SHA256SUMS verification
mkdir -p .bench-tmp/tools/v034 && cd .bench-tmp/tools/v034
curl -fsSL -O https://github.com/justinledwards/deshimator/releases/download/v0.3.4/deshimator-v0.3.4-linux-amd64.tar.gz
curl -fsSL -O https://github.com/justinledwards/deshimator/releases/download/v0.3.4/SHA256SUMS.txt
sha256sum deshimator-v0.3.4-linux-amd64.tar.gz   # ed27f946740fade2d2602b67f493485e6d20a2afbc4bae5f0fec4d6bc335a4cb
tar xzf deshimator-v0.3.4-linux-amd64.tar.gz && cd -

# GF1 / v0.3.4 per-model commands (STL is the frozen cohort file; T = min(30000,max(4,floor(.30*tris))))
T=$(( input_tris * 3 / 10 )) # clamped in the runner
.bench-tmp/bin/deshimator-gf1 pack -geometry-first -in "$STL" -out "$PREFIX" -relative-goal .00277 -target "$T" -detail 25000
.bench-tmp/bin/deshimator-gf1 pack -geometry-first -in "$STL" -out "$RERUN_PREFIX" -relative-goal .00277 -target "$T" -detail 25000
.bench-tmp/bin/deshimator-gf1 unpack -in "$PREFIX.dsh.gz" -out replay.stl && cmp "$PREFIX.stl" replay.stl
.bench-tmp/tools/v034/deshimator-v0.3.4-linux-amd64/deshimator pack -in "$STL" -out "$VPREFIX" -relative-goal .00277 -target "$T" -detail 25000
.bench-tmp/tools/v034/deshimator-v0.3.4-linux-amd64/deshimator pack -source-detail -in "$STL" -out "$SPREFIX" -relative-goal .00277 -target "$T" -detail 25000

# baselines (input STL exactly position-welded; conversion/measurement via helper)
.bench-tmp/venv/bin/python research/holdouts/gf1-qualification/baselines.py gltfpack --stl "$STL" --workdir "$W" --desired "$GF1_OR_TARGET"
.bench-tmp/venv/bin/python research/holdouts/gf1-qualification/baselines.py pymeshlab --stl "$STL" --workdir "$W" --desired "$GF1_OR_TARGET"
xvfb-run -a .bench-tmp/venv/bin/python research/holdouts/gf1-qualification/baselines.py autoremesher --stl "$STL" --workdir "$W" --desired "$GF1_OR_TARGET"
# (the full runner keeps one Xvfb :97 alive and invokes the helper under that DISPLAY)

# independent QA of every written output STL
.bench-tmp/bin/qa -in "$STL" -out "$PREFIX.stl" -relative-goal .00277 -samples 25000 > qa.json

# full frozen cohort, replay artifacts and summaries
python3 research/holdouts/gf1-qualification/run_qualification.py --raw-root .bench-tmp/gf1-qualify/7e46923 --timeout 900
python3 research/holdouts/gf1-qualification/make_replay.py
python3 research/holdouts/gf1-qualification/summarize.py .bench-tmp/gf1-qualify/7e46923/results.json --outdir .bench-tmp/gf1-qualify/7e46923-summary
go test ./...
```

Baseline details: **gltfpack 1.3** (official Linux binary from meshoptimizer v1.3 `gltfpack-ubuntu.zip`, MIT): STL->GLB via trimesh with exact position weld; each trial runs `gltfpack -i input.glb -o out.glb -si <ratio>` (all other flags default, including `-se 0.01` and 14-bit position quantization); ratio searched up to 15 iterations to minimize count delta; selected GLB converted to STL via trimesh. **pymeshlab 2025.7.post1** (GPL-3.0, MeshLab): `meshing_decimation_quadric_edge_collapse(targetfacenum=desired)` with pymeshlab defaults otherwise (`targetperc=0, qualitythr=0.3, preserveboundary=False, boundaryweight=1, preservenormal=False, preservetopology=False, optimalplacement=True, planarquadric=False, planarweight=0.001, qualityweight=False, autoclean=True`). pymeshlab's Qt plugin needed `libopengl0`; Ubuntu package `libopengl0 1.7.0-3` was downloaded and extracted into `.bench-tmp/sysroot` (loaded via `LD_LIBRARY_PATH`). **AutoRemesher 1.2.0** (huxingyi/autoremesher Linux AppImage, GPL-3.0): the release is a GUI AppImage; it was extracted with `--appimage-extract` and its CLI was run headless under Xvfb with the general-geometry protocol flags (`--edge-scaling 1 --sharp-edge 90 --smooth-normal 0 --adaptivity 1 --anisotropy 1 --report ... --target-quads Q`), searching Q up to 6 iterations to minimize triangulated triangle count, then converting OBJ->STL via trimesh. AutoRemesher's target quads do not equal achieved quads, so search was needed to approach the desired count.

GF1 semantics used for interpretation (from `chart-feedback/REPORT.md` and `ROOT-AUDIT.md`): exit 0 = geometry pass; exit 2 = topology-preserving provisional accuracy miss; exit 1 = refusal/error; report fields `Accepted`, `Reduced`, `TargetMet`, `Geometry.BudgetDeferred`; `-target 0` defers reduction, a positive target enables progressive reduction. Every cohort run used the positive target T, and `BudgetDeferred` was false on every emitted output. No exit-2 case occurred.

## Independent QA method (`research/holdouts/gf1-qualification/qa`)

The QA tool is a separate Go process that reads only the source STL and written output STL (never the pack report), recomputes all metrics, and shares solver's STL loader/topology/source-diagnosis/dimension/volume primitives as cross-checks while independently implementing a BVH point-triangle sampler. Per output it reports:

- topology: total and per-component triangles/vertices/edges/boundary/nonmanifold/degenerate/duplicate/Euler/classification/bounds/signed volume/area, plus pinched fans and winding errors; source and output component/Euler preservation and boundary-kind preservation;
- crossings/contact: `solver.DiagnoseSourceTopology` on the written output (same evaluator primitive): per-shell and shell-pair proper segment-triangle crossing audit, shell-pair bounds overlap/containment/min surface separation (touching when ≤100·1e-9·extent), relation counts `touching/intersecting/nested_cavity/disjoint`, plus `Validate` crossings; method is stated in every QA JSON;
- dimensions: all 6 axis extrema and 3 spans (input/output, absolute deltas, spans, and relative deltas per axis; max abs/relative error and ratio to goal) in `axisExtremaAndSpans` of raw QA JSON and `results/summary.json`;
- volume: conditional signed volume drift and drift/source area for closed, consistently wound, non-intersecting outputs; marked N/A for open or invalid outputs;
- errors: deterministic Halton area-weighted source→output (25,000 samples, shift 1777) and output→source (12,500 samples, shift 2813), each with mean/median/P95/P99/max in source units and normalized by source AABB bbox diagonal; top-5% high-curvature source samples; local 10-unit normalized bins with ≥20 probes, worst eligible bin P95 (top 10 bins stored);
- bytes, source/output SHA-256, triangle reduction and geometry-fit verdict. Cross-check vs the archived evaluator primitives agreed to ≤1e-12 absolute for P95/mean/max (larger relative differences only when both errors were ~0, e.g. 3e-17).

## Aggregate results

| mode | scope | emitted | exit 0 | exit 1/refused | exit 2 | report geomPass | QA geomPass | QA outputValid | Accepted | TargetMet | Reduced | BudgetDeferred |
| --- | --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| GF1 experimental `-geometry-first` (source-free) | all (20) | 6 | 6 | 14 | 0 | 6 | 6 | 6 | 2 | 2 | 6 | 0 |
| GF1 experimental `-geometry-first` (source-free) | closed (16) | 6 | 6 | 10 | 0 | 6 | 6 | 6 | 2 | 2 | 6 | 0 |
| GF1 experimental `-geometry-first` (source-free) | negative_open (2) | 0 | 0 | 2 | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 0 |
| GF1 experimental `-geometry-first` (source-free) | negative_dirty (2) | 0 | 0 | 2 | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 0 |
| v0.3.4 default pack (source-free) | all (20) | 20 | 20 | 0 | 0 | 0 | 0 | 8 | 0 | 5 | 15 | 0 |
| v0.3.4 default pack (source-free) | closed (16) | 16 | 16 | 0 | 0 | 0 | 0 | 8 | 0 | 3 | 12 | 0 |
| v0.3.4 default pack (source-free) | negative_open (2) | 2 | 2 | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 1 | 0 |
| v0.3.4 default pack (source-free) | negative_dirty (2) | 2 | 2 | 0 | 0 | 0 | 0 | 0 | 0 | 2 | 2 | 0 |
| v0.3.4 `-source-detail` (source-derived, STL only) | all (20) | 20 | 20 | 0 | 0 | 11 | 7 | 11 | 0 | 2 | 20 | 0 |
| v0.3.4 `-source-detail` (source-derived, STL only) | closed (16) | 16 | 16 | 0 | 0 | 10 | 7 | 10 | 0 | 1 | 16 | 0 |
| v0.3.4 `-source-detail` (source-derived, STL only) | negative_open (2) | 2 | 2 | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 2 | 0 |
| v0.3.4 `-source-detail` (source-derived, STL only) | negative_dirty (2) | 2 | 2 | 0 | 0 | 1 | 0 | 1 | 0 | 1 | 2 | 0 |

Baseline aggregates (all 20 desired counts; desired = GF1 emitted triangle count where GF1 emitted, otherwise the same requested target T for refused models):

| baseline | emitted/success | exact count | within stated ±2% (or 2 tris) delta | >2% delta | QA geomPass | QA outputValid | accepted/TargetMet/refused |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | --- |
| gltfpack | 20 | 14 | 20 | 0 | 5 | 11 | n/a (baselines have no Deshimator acceptance flags) |
| pymeshlab | 20 | 15 | 20 | 0 | 7 | 8 | n/a (baselines have no Deshimator acceptance flags) |
| autoremesher | 20 | 2 | 17 | 3 | 0 | 6 | n/a (baselines have no Deshimator acceptance flags) |

Resource medians (timing scopes differ: GF1/v0.3.4 are full pack processes; gltfpack is the selected gltfpack process, conversion/search excluded; pymeshlab is the helper process including Python/pymeshlab load/filter/save; AutoRemesher is the selected AppRun process, Xvfb startup excluded):

| mode | n outputs | median pack/run wall s | max wall s | median peak RSS MiB | max peak RSS MiB | median STL B | median recipe B |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| gf1 | 6 | 6.353 | 14.049 | 213.8 | 322.2 | 144284 | 372875 |
| v034_default | 20 | 1.820 | 4.175 | 72.2 | 168.1 | 223934 | 98522 |
| v034_source_detail | 20 | 0.315 | 1.818 | 17.5 | 55.0 | 249484 | — |
| baseline_gltfpack | 20 | 0.00797 | 0.0321 | 5.2 | 12.3 | 145734 | — |
| baseline_pymeshlab | 20 | 0.044 | 0.303 | 86.1 | 116.9 | 145734 | — |
| baseline_autoremesher | 20 | 0.54 | 1.667 | 85.9 | 245.3 | 146234 | — |

### GF1 vs other modes at matched output counts

Stated small count delta: **|count difference| ≤ max(2 triangles, 2% of GF1 count)**. Count-matching is never assumed; unmatched pairs are reported with actual counts in the per-model tables and excluded from paired quality claims.

| mode | matched pairs (abs Δ ≤ max(2 tris, 2%)) | median count Δ% | GF1 better on fwd P95 / rev P95 / local P95 / high P95 / axis max / abs vol rel% | mode better on fwd / rev / local / high / axis / abs vol rel% | geomPass GF1 / mode |
| --- | ---: | ---: | --- | --- | --- |
| v034_default | 0 | — | — | — | — |
| v034_source_detail | 0 | — | — | — | — |
| baseline_gltfpack | 6 | 0% | 5/6 / 5/6 / 5/6 / 2/6 / 2/6 / 5/6 | 1/6 / 1/6 / 1/6 / 4/6 / 4/6 / 1/6 | 6/6 vs 4/6 |
| baseline_pymeshlab | 6 | 0% | 0/6 / 0/6 / 1/6 / 1/6 / 3/6 / 1/6 | 6/6 / 6/6 / 5/6 / 5/6 / 3/6 / 5/6 | 6/6 vs 6/6 |
| baseline_autoremesher | 5 | 1.65% | 5/5 / 5/5 / 5/5 / 5/5 / 5/5 / 4/4 | 0/5 / 0/5 / 0/5 / 0/5 / 0/5 / 0/4 | 5/5 vs 0/5 |

- GF1 vs v0.3.4 default/source-detail: **0 matched pairs** (their counts differ by more than ±2% on all six GF1-emitted models, and v0.3.4 modes have 20/20 emitted outputs vs GF1's 6). No fair matched-count quality claim is made against v0.3.4; their counts, geometry verdicts and errors are reported side-by-side below. For context, all-output medians were: GF1 fwd P95 3.878e-04 / local 7.069e-04; v0.3.4 default 0.002218 / 0.005562 (report geometry pass 0/20); v0.3.4 source-detail 1.030e-04 / 2.415e-04 (source-derived, 7/20 QA geometry pass); gltfpack 5.995e-04 / 8.464e-04; pymeshlab 2.564e-04 / 5.792e-04; AutoRemesher 0.005357 / 0.02157.
- Matched counts decide the paired claims: pymeshlab QEM is better than GF1 on 6/6 fwd/rev P95 and 5/6 high/local/volume metrics at exact equal counts; gltfpack is better on 4/6 high/axis metrics while GF1 is better on 5/6 fwd/rev/local/volume and passes geometry on 6/6 vs gltfpack 4/6; AutoRemesher is worse than GF1 on all 5 paired metrics and 0/5 geometry passes (5 matched pairs; `jug_01` AutoRemesher was 2.96% away and excluded).

## Failure and refusal list (preserved, not dropped)

### GF1 refusals (14/20; exit 1, `-refused.json` written, no mesh/recipe emitted)

| model | category | GF1 refusal reason | source diagnosis findings | geometry trials |
| --- | --- | --- | --- | --- |
| brass_pot_01 | closed | defective or intersecting reference, inspect source findings | shell_intersecting(2) | no geometry trials |
| brass_pot_02 | closed | defective or intersecting reference, inspect source findings | shell_intersecting(2) | no geometry trials |
| wooden_bowl_01 | closed | defective or intersecting reference, inspect source findings | self_intersection(2) | no geometry trials |
| brass_goblets | closed | defective or intersecting reference, inspect source findings | self_intersection(128) | no geometry trials |
| plastic_bottle_gallon | closed | no complete topology-preserving reconstruction | no source findings | trial0 sections fail=topology, orientation or intersection tris=119088 topo=False; trial1 sections fail=topology, orientation or intersection tris=228364 topo=False |
| tea_set_01 | closed | defective or intersecting reference, inspect source findings | shell_intersecting(2) | no geometry trials |
| khr_duck | closed | defective or intersecting reference, inspect source findings | self_intersection(2) | no geometry trials |
| khr_barramundifish | closed | defective or intersecting reference, inspect source findings | shell_intersecting(2) | no geometry trials |
| khr_iridescent_dish_olives | closed | defective or intersecting reference, inspect source findings | shell_intersecting(71) | no geometry trials |
| khr_iridescence_abalone | closed | defective or intersecting reference, inspect source findings | self_intersection(9) | no geometry trials |
| neg_glass_broken_window | negative_open | open boundary: parity requires closed shells, use the separate measured open-boundary path for intentional sheets | open_sheet_preserved(4); open_boundary_defect(49); shell_intersecting(1) | no geometry trials |
| neg_camera_01 | negative_open | open boundary: parity requires closed shells, use the separate measured open-boundary path for intentional sheets | open_sheet_preserved(80); open_boundary_defect(1007); shell_intersecting(62); tiny_component_preserved(1) | no geometry trials |
| neg_drill_press_01 | negative_dirty | open boundary: parity requires closed shells, use the separate measured open-boundary path for intentional sheets | duplicate_face(2); degenerate_face(17); exact_t_junction(2); non_manifold_edge(27); pinched_fan(7); winding_inconsistency(3); open_sheet_preserved(48); open_boundary_defect(3668); shell_intersecting(233); nested_cavity(4); tiny_component_preserved(7) | no geometry trials |
| neg_traffic_cone | negative_dirty | open boundary: parity requires closed shells, use the separate measured open-boundary path for intentional sheets | degenerate_face(16); exact_t_junction(6); non_manifold_edge(8); pinched_fan(8); winding_inconsistency(4); open_sheet_preserved(16); open_boundary_defect(168) | no geometry trials |

`plastic_bottle_gallon` is the only QA-source-valid closed model GF1 failed to reconstruct: both section trials failed topology/orientation/intersection at steps 0.65 and 0.47 (119,088 and 228,364 triangles). The 9 closed `defective or intersecting reference` refusals are source preflight refusals (proper self-intersections/inter-shell intersections in the source STL); all 4 negatives were refused before reconstruction. `-refused.json` and logs are preserved in the raw runs; no existing files at a prefix were overwritten.

### GF1 emitted but not Accepted (geometry passed, target unmet; 4/6 emitted)

| model | target | emitted tris | reduction % | TargetMet | Reduced | QA geomPass | report status |
| --- | ---: | ---: | ---: | --- | --- | --- | --- |
| planter_pot_clay | 924 | 2946 | 4.4 | n | Y | Y | geometry passed, target unmet |
| jug_01 | 1731 | 3106 | 46.2 | n | Y | Y | geometry passed, target unmet |
| wooden_bowl_02 | 1399 | 1458 | 68.8 | n | Y | Y | geometry passed, target unmet |
| khr_clearcoat_wicker | 921 | 1526 | 50.3 | n | Y | Y | geometry passed, target unmet |

No GF1 emitted output failed independent QA geometry/topology/validity and there were **0 exit-2** provisional accuracy misses. `BudgetDeferred` was false for all emitted outputs. All 20 GF1 runs matched the second run on exit/status/STL/recipe hashes (for refusals both runs emitted no files and the same refused status/reason); all 6 emitted recipes unpacked byte-identically.

### v0.3.4 default (source-free) failures

All 20 outputs were emitted, but **0/20** passed geometry in either the report or independent QA; **12/20** outputs were not locally valid: `brass_pot_01, brass_pot_02, brass_goblets, plastic_bottle_gallon, tea_set_01, khr_barramundifish, khr_iridescent_dish_olives, khr_iridescence_abalone, neg_glass_broken_window, neg_camera_01, neg_drill_press_01, neg_traffic_cone`. `TargetMet` was true on 5/20 (closed 3/16), `Accepted` 0/20; several outputs grew larger than the input. No process failures or refusals.

### v0.3.4 `-source-detail` (source-derived) failures

All 20 outputs were emitted; report `GeometryPassed` was true on 11/20 while independent QA `geometryPass` was true on 7/20 (the 7 source-valid closed models). Report/QA disagreements (4): `wooden_bowl_01 (report=True, QA=False, sourceValid=False), khr_duck (report=True, QA=False, sourceValid=False), khr_iridescence_abalone (report=True, QA=False, sourceValid=False), neg_traffic_cone (report=True, QA=False, sourceValid=False)`; in these cases the source has crossings/defects and the report warns that comparison uses cleaned input/original defects. Locally invalid outputs (9): `brass_pot_01, brass_pot_02, brass_goblets, tea_set_01, khr_barramundifish, khr_iridescent_dish_olives, neg_glass_broken_window, neg_camera_01, neg_drill_press_01`. `Accepted` 0/20; `TargetMet` 2/20.

### Baseline failures / mismatches

- **gltfpack:** 20/20 process successes; count exact 14/20 and all 20 within ±2% (max delta 3 triangles); 15/20 failed QA geometry; 9 invalid outputs: `brass_pot_01, brass_pot_02, brass_goblets, tea_set_01, khr_barramundifish, khr_iridescent_dish_olives, neg_glass_broken_window, neg_camera_01, neg_drill_press_01`.
- **pymeshlab QEM:** 20/20 process successes; count exact 15/20 and all 20 within ±2% (max delta 1 triangle); 13/20 failed QA geometry; 12 invalid outputs: `brass_pot_01, brass_pot_02, brass_goblets, tea_set_01, khr_duck, khr_barramundifish, khr_iridescent_dish_olives, khr_iridescence_abalone, neg_glass_broken_window, neg_camera_01, neg_drill_press_01, neg_traffic_cone`.
- **AutoRemesher:** 20/20 process successes on Linux under Xvfb; count exact 2/20 and 17/20 within ±2%; **3 >2%** mismatches (excluded from fairness claims): jug_01 (3198 vs 3106, 2.96%), khr_iridescent_dish_olives (7556 vs 7334, 3.03%), neg_drill_press_01 (16707 vs 17557, 4.84%). 0/20 passed QA geometry; 14 invalid outputs: `brass_pot_01, brass_pot_02, jug_01, wooden_bowl_02, brass_goblets, tea_set_01, khr_duck, khr_barramundifish, khr_iridescent_dish_olives, khr_iridescence_abalone, neg_glass_broken_window, neg_camera_01, neg_drill_press_01, neg_traffic_cone`.

## Per-model tables (all written outputs, including failures and non-accepted outputs)

Note on Table 1: for refused GF1 rows, `det STL/recipe = Y/Y` means both runs emitted no STL/recipe and had identical exit/status/refusal semantics; for emitted rows it means exact SHA-256 equality of both files.

### Table 1. GF1 per-model run, acceptance, determinism, replay and resources

| model | cat | in tris | T | exit | status / reason | out tris | red % | TargetMet | Reduced | Accepted | BudgetDeferred | QA geom | QA valid | det STL/recipe | replay exact | recipe B | STL B | pack s | peak RSS MiB | attempts (trials) |
| --- | --- | ---: | ---: | ---: | --- | ---: | ---: | --- | --- | --- | --- | --- | --- | --- | --- | ---: | ---: | ---: | ---: | --- |
| planter_pot_clay | closed | 3080 | 924 | 0 | geometry passed, target unmet | 2946 | 4.4 | n | Y | n | n | Y | Y | Y/Y | Y | 518307 | 147384 | 8.480 | 319.2 | 4 (4) |
| brass_pot_01 | closed | 3760 | 1128 | 1 | refused: defective or intersecting reference, inspect source findings | — | — | n | n | n | n | — | — | Y/Y | — | — | — | 0.0325 | 14.1 | 0 (0) |
| brass_pot_02 | closed | 3344 | 1003 | 1 | refused: defective or intersecting reference, inspect source findings | — | — | n | n | n | n | — | — | Y/Y | — | — | — | 0.0325 | 14.0 | 0 (0) |
| jug_01 | closed | 5770 | 1731 | 0 | geometry passed, target unmet | 3106 | 46.2 | n | Y | n | n | Y | Y | Y/Y | Y | 410072 | 155384 | 6.878 | 200.3 | 5 (5) |
| wooden_bowl_01 | closed | 14122 | 4236 | 1 | refused: defective or intersecting reference, inspect source findings | — | — | n | n | n | n | — | — | Y/Y | — | — | — | 0.115 | 22.7 | 0 (0) |
| wooden_bowl_02 | closed | 4666 | 1399 | 0 | geometry passed, target unmet | 1458 | 68.8 | n | Y | n | n | Y | Y | Y/Y | Y | 739581 | 72984 | 14.049 | 322.2 | 5 (5) |
| antique_ceramic_vase_01 | closed | 9408 | 2822 | 0 | accepted | 2822 | 70.0 | Y | Y | Y | n | Y | Y | Y/Y | Y | 335678 | 141184 | 4.875 | 187.9 | 3 (3) |
| brass_goblets | closed | 9600 | 2880 | 1 | refused: defective or intersecting reference, inspect source findings | — | — | n | n | n | n | — | — | Y/Y | — | — | — | 0.115 | 23.9 | 0 (0) |
| ceramic_vase_01 | closed | 10296 | 3088 | 0 | accepted | 3088 | 70.0 | Y | Y | Y | n | Y | Y | Y/Y | Y | 216469 | 154484 | 2.719 | 132.0 | 2 (2) |
| plastic_bottle_gallon | closed | 13728 | 4118 | 1 | refused: no complete topology-preserving reconstruction | — | — | n | n | n | n | — | — | Y/Y | — | — | — | 4.328 | 190.8 | 0 (2) |
| tea_set_01 | closed | 40296 | 12088 | 1 | refused: defective or intersecting reference, inspect source findings | — | — | n | n | n | n | — | — | Y/Y | — | — | — | 0.265 | 58.2 | 0 (0) |
| khr_duck | closed | 4212 | 1263 | 1 | refused: defective or intersecting reference, inspect source findings | — | — | n | n | n | n | — | — | Y/Y | — | — | — | 0.0326 | 13.8 | 0 (0) |
| khr_barramundifish | closed | 3864 | 1159 | 1 | refused: defective or intersecting reference, inspect source findings | — | — | n | n | n | n | — | — | Y/Y | — | — | — | 0.0325 | 13.6 | 0 (0) |
| khr_iridescent_dish_olives | closed | 24448 | 7334 | 1 | refused: defective or intersecting reference, inspect source findings | — | — | n | n | n | n | — | — | Y/Y | — | — | — | 1.867 | 35.1 | 0 (0) |
| khr_iridescence_abalone | closed | 6036 | 1810 | 1 | refused: defective or intersecting reference, inspect source findings | — | — | n | n | n | n | — | — | Y/Y | — | — | — | 0.0646 | 16.0 | 0 (0) |
| khr_clearcoat_wicker | closed | 3072 | 921 | 0 | geometry passed, target unmet | 1526 | 50.3 | n | Y | n | n | Y | Y | Y/Y | Y | 290605 | 76384 | 5.828 | 227.4 | 4 (4) |
| neg_glass_broken_window | negative_open | 987 | 296 | 1 | refused: open boundary: parity requires closed shells, use the separate measured open-boundary path for intentional sheets | — | — | n | n | n | n | — | — | Y/Y | — | — | — | 0.0164 | 12.8 | 0 (0) |
| neg_camera_01 | negative_open | 26987 | 8096 | 1 | refused: open boundary: parity requires closed shells, use the separate measured open-boundary path for intentional sheets | — | — | n | n | n | n | — | — | Y/Y | — | — | — | 0.465 | 38.0 | 0 (0) |
| neg_drill_press_01 | negative_dirty | 58526 | 17557 | 1 | refused: open boundary: parity requires closed shells, use the separate measured open-boundary path for intentional sheets | — | — | n | n | n | n | — | — | Y/Y | — | — | — | 1.016 | 62.5 | 0 (0) |
| neg_traffic_cone | negative_dirty | 17224 | 5167 | 1 | refused: open boundary: parity requires closed shells, use the separate measured open-boundary path for intentional sheets | — | — | n | n | n | n | — | — | Y/Y | — | — | — | 0.115 | 24.3 | 0 (0) |

### Table 1b. GF1 internal report timings, attempts/retries, selected stage and trials

| model | exit | ElapsedMS | MeasurementMS | SolveMS | Attempts | trials | Selected | BudgetDeferred | trials: stage[failure] requested/protected tris topo/geom/local |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | --- | --- |
| planter_pot_clay | 0 | 8424 | 624.7 | 5836 | 4 | 4 | 1 | n | 0:sections 0/0 290528 Y 3.191e-04; 1:reduction 924/0 2946 Y 4.384e-04; 2:progressive[local P95] 924/0 998 n 0.00124; 3:budget-feedback[local P95] 924/0 994 n 0.00119 |
| brass_pot_01 | 1 | 19.3 | 0 | 0 | 0 | 0 | -1 | n |  |
| brass_pot_02 | 1 | 15.4 | 0 | 0 | 0 | 0 | -1 | n |  |
| jug_01 | 0 | 6813 | 438.5 | 3770 | 5 | 5 | 2 | n | 0:sections 0/0 202312 Y 4.393e-04; 1:constraints 0/0 202312 Y 4.393e-04; 2:reduction 1731/0 3106 Y 6.347e-04; 3:progressive[local P95] 1731/0 1730 n 9.385e-04; 4:budget-feedback[local P95] 1731/0 1730 n 0.00133 |
| wooden_bowl_01 | 1 | 82.3 | 0 | 0 | 0 | 0 | -1 | n |  |
| wooden_bowl_02 | 0 | 13971 | 1193 | 9166 | 5 | 5 | 3 | n | 0:sections[topology, orientation or intersection] 0/0 207764 n 2.271e-04; 1:sections 0/0 397452 Y 1.202e-04; 2:reduction 1399/0 2682 Y 3.428e-04; 3:progressive 1399/0 1458 Y 3.744e-04; 4:budget-feedback[local P95] 1399/0 1398 n 6.735e-04 |
| antique_ceramic_vase_01 | 0 | 4841 | 211.5 | 2226 | 3 | 3 | 2 | n | 0:sections 0/0 216916 Y 4.348e-04; 1:constraints 0/0 216916 Y 4.348e-04; 2:reduction 2822/0 2822 Y 9.026e-04 |
| brass_goblets | 1 | 52.7 | 0 | 0 | 0 | 0 | -1 | n |  |
| ceramic_vase_01 | 0 | 2665 | 145.0 | 1527 | 2 | 2 | 1 | n | 0:sections 0/0 149876 Y 6.919e-04; 1:reduction 3088/0 3088 Y 7.791e-04 |
| plastic_bottle_gallon | 1 | 4260 | 522.0 | 1889 | 0 | 2 | -1 | n | 0:sections[topology, orientation or intersection] 0/0 119088 n 0.00103; 1:sections[topology, orientation or intersection] 0/0 228364 n 3.624e-04 |
| tea_set_01 | 1 | 194.4 | 0 | 0 | 0 | 0 | -1 | n |  |
| khr_duck | 1 | 21.6 | 0 | 0 | 0 | 0 | -1 | n |  |
| khr_barramundifish | 1 | 16.4 | 0 | 0 | 0 | 0 | -1 | n |  |
| khr_iridescent_dish_olives | 1 | 1815 | 0 | 0 | 0 | 0 | -1 | n |  |
| khr_iridescence_abalone | 1 | 40.5 | 0 | 0 | 0 | 0 | -1 | n |  |
| khr_clearcoat_wicker | 0 | 5754 | 250.0 | 4247 | 4 | 4 | 1 | n | 0:sections 0/0 219220 Y 4.061e-04; 1:reduction 921/0 1526 Y 0.0022; 2:progressive[local P95] 921/0 920 n 0.003; 3:budget-feedback[local P95] 921/0 920 n 0.00408 |
| neg_glass_broken_window | 1 | 5.7 | 0 | 0 | 0 | 0 | -1 | n |  |
| neg_camera_01 | 1 | 414.2 | 0 | 0 | 0 | 0 | -1 | n |  |
| neg_drill_press_01 | 1 | 863.0 | 0 | 0 | 0 | 0 | -1 | n |  |
| neg_traffic_cone | 1 | 76.5 | 0 | 0 | 0 | 0 | -1 | n |  |

### Table 2a. v0.3.4 default pack (source-free) per model

| model | cat | in tris | T | exit | report geomPass | QA geomPass | QA valid | out tris | red % | TargetMet | Reduced | Accepted | attempts | recipe B | STL B | pack s | RSS MiB | ElapsedMS / Measure / Solve | warnings / refusal reason |
| --- | --- | ---: | ---: | ---: | --- | --- | --- | ---: | ---: | --- | --- | --- | ---: | ---: | ---: | ---: | ---: | --- | --- |
| planter_pot_clay | closed | 3080 | 924 | 0 | n | n | Y | 2762 | 10.3 | n | Y | n | 4 | 150931 | 138184 | 3.084 | 139.6 | 2828 / 241.5 / 422.5 | Source/output axis bounds or spans exceed the declared error goal.; Provisional: at least one topology or surface-error gate failed. Inspect before use.; The local collapse guards stopped above the requested triangle target. |
| brass_pot_01 | closed | 3760 | 1128 | 0 | n | n | n | 8862 | -135.7 | n | n | n | 4 | 222619 | 443184 | 4.124 | 168.1 | 4094 / 327.5 / 612.2 | Provisional: at least one topology or surface-error gate failed. Inspect before use.; The reconstruction is not smaller than this input triangle mesh.; The local collapse guards stopped above the requested triangle target.; Original reference has topology or geometric defects. Output fit/validity may be measured against cleaned input, but this is not a strict validated reproduction of an unambiguous original. |
| brass_pot_02 | closed | 3344 | 1003 | 0 | n | n | n | 12076 | -261.1 | n | n | n | 4 | 85436 | 603884 | 2.068 | 69.8 | 2021 / 194.8 / 214.5 | Source/output axis bounds or spans exceed the declared error goal.; Provisional: at least one topology or surface-error gate failed. Inspect before use.; The reconstruction is not smaller than this input triangle mesh.; The local collapse guards stopped above the requested triangle target.; Original reference has topology or geometric defects. Output fit/validity may be measured against cleaned input, but this is not a strict validated reproduction of an unambiguous original. |
| jug_01 | closed | 5770 | 1731 | 0 | n | n | Y | 4698 | 18.6 | n | Y | n | 4 | 115226 | 234984 | 2.069 | 94.3 | 2036 / 136.5 / 266.6 | Source/output axis bounds or spans exceed the declared error goal.; Provisional: at least one topology or surface-error gate failed. Inspect before use.; The local collapse guards stopped above the requested triangle target. |
| wooden_bowl_01 | closed | 14122 | 4236 | 0 | n | n | Y | 4234 | 70.0 | Y | Y | n | 4 | 85341 | 211784 | 1.418 | 57.8 | 1368 / 55.7 / 156.0 | Source/output axis bounds or spans exceed the declared error goal.; Provisional: at least one topology or surface-error gate failed. Inspect before use.; Original reference has topology or geometric defects. Output fit/validity may be measured against cleaned input, but this is not a strict validated reproduction of an unambiguous original. |
| wooden_bowl_02 | closed | 4666 | 1399 | 0 | n | n | Y | 4256 | 8.8 | n | Y | n | 4 | 121300 | 212884 | 2.018 | 100.1 | 1976 / 133.7 / 277.2 | Provisional: at least one topology or surface-error gate failed. Inspect before use.; The local collapse guards stopped above the requested triangle target. |
| antique_ceramic_vase_01 | closed | 9408 | 2822 | 0 | n | n | Y | 4060 | 56.8 | n | Y | n | 4 | 112654 | 203084 | 2.019 | 71.1 | 1965 / 65.2 / 274.9 | Provisional: at least one topology or surface-error gate failed. Inspect before use.; The local collapse guards stopped above the requested triangle target. |
| brass_goblets | closed | 9600 | 2880 | 0 | n | n | n | 9770 | -1.8 | n | n | n | 4 | 110154 | 488584 | 1.468 | 77.3 | 1436 / 65.4 / 140.6 | Source/output axis bounds or spans exceed the declared error goal.; Provisional: at least one topology or surface-error gate failed. Inspect before use.; The reconstruction is not smaller than this input triangle mesh.; The local collapse guards stopped above the requested triangle target.; Original reference has topology or geometric defects. Output fit/validity may be measured against cleaned input, but this is not a strict validated reproduction of an unambiguous original. |
| ceramic_vase_01 | closed | 10296 | 3088 | 0 | n | n | Y | 3660 | 64.5 | n | Y | n | 4 | 76057 | 183084 | 1.569 | 57.0 | 1522 / 50.3 / 193.1 | Provisional: at least one topology or surface-error gate failed. Inspect before use.; The local collapse guards stopped above the requested triangle target. |
| plastic_bottle_gallon | closed | 13728 | 4118 | 0 | n | n | n | 4118 | 70.0 | Y | Y | n | 4 | 71655 | 205984 | 1.322 | 53.7 | 1259 / 50.3 / 142.1 | Provisional: at least one topology or surface-error gate failed. Inspect before use. |
| tea_set_01 | closed | 40296 | 12088 | 0 | n | n | n | 5998 | 85.1 | Y | Y | n | 4 | 44621 | 299984 | 1.217 | 40.5 | 1119 / 58.1 / 18.6 | Source/output axis bounds or spans exceed the declared error goal.; Provisional: at least one topology or surface-error gate failed. Inspect before use.; Original reference has topology or geometric defects. Output fit/validity may be measured against cleaned input, but this is not a strict validated reproduction of an unambiguous original. |
| khr_duck | closed | 4212 | 1263 | 0 | n | n | Y | 3714 | 11.8 | n | Y | n | 4 | 99048 | 185784 | 1.768 | 83.4 | 1705 / 107.8 / 248.8 | Provisional: at least one topology or surface-error gate failed. Inspect before use.; The local collapse guards stopped above the requested triangle target.; Original reference has topology or geometric defects. Output fit/validity may be measured against cleaned input, but this is not a strict validated reproduction of an unambiguous original. |
| khr_barramundifish | closed | 3864 | 1159 | 0 | n | n | n | 1360 | 64.8 | n | Y | n | 4 | 32609 | 68084 | 0.716 | 28.8 | 663.7 / 58.1 / 48.7 | Source/output axis bounds or spans exceed the declared error goal.; Provisional: at least one topology or surface-error gate failed. Inspect before use.; The local collapse guards stopped above the requested triangle target.; Original reference has topology or geometric defects. Output fit/validity may be measured against cleaned input, but this is not a strict validated reproduction of an unambiguous original. |
| khr_iridescent_dish_olives | closed | 24448 | 7334 | 0 | n | n | n | 31606 | -29.3 | n | n | n | 4 | 278214 | 1580384 | 4.175 | 97.5 | 4088 / 154.2 / 314.3 | Source/output axis bounds or spans exceed the declared error goal.; Provisional: at least one topology or surface-error gate failed. Inspect before use.; The reconstruction is not smaller than this input triangle mesh.; The local collapse guards stopped above the requested triangle target.; Original reference has topology or geometric defects. Output fit/validity may be measured against cleaned input, but this is not a strict validated reproduction of an unambiguous original. |
| khr_iridescence_abalone | closed | 6036 | 1810 | 0 | n | n | n | 5384 | 10.8 | n | Y | n | 4 | 92793 | 269284 | 1.670 | 74.4 | 1631 / 121.7 / 206.9 | Source/output axis bounds or spans exceed the declared error goal.; Provisional: at least one topology or surface-error gate failed. Inspect before use.; The local collapse guards stopped above the requested triangle target.; Original reference has topology or geometric defects. Output fit/validity may be measured against cleaned input, but this is not a strict validated reproduction of an unambiguous original. |
| khr_clearcoat_wicker | closed | 3072 | 921 | 0 | n | n | Y | 2578 | 16.1 | n | Y | n | 4 | 97996 | 128984 | 1.872 | 101.3 | 1820 / 97.9 / 308.2 | Source/output axis bounds or spans exceed the declared error goal.; Provisional: at least one topology or surface-error gate failed. Inspect before use.; The local collapse guards stopped above the requested triangle target. |
| neg_glass_broken_window | negative_open | 987 | 296 | 0 | n | n | n | 1484 | -50.4 | n | n | n | 4 | 56967 | 74284 | 1.267 | 44.6 | 1231 / 135.1 / 117.9 | Provisional: at least one topology or surface-error gate failed. Inspect before use.; Input is open. The solver does not guarantee exact boundary-loop correspondence.; The reconstruction is not smaller than this input triangle mesh.; The local collapse guards stopped above the requested triangle target. |
| neg_camera_01 | negative_open | 26987 | 8096 | 0 | n | n | n | 8324 | 69.2 | n | Y | n | 4 | 141275 | 416284 | 2.018 | 48.0 | 1960 / 104.8 / 114.1 | Source/output axis bounds or spans exceed the declared error goal.; Provisional: at least one topology or surface-error gate failed. Inspect before use.; Input is open. The solver does not guarantee exact boundary-loop correspondence.; The local collapse guards stopped above the requested triangle target. |
| neg_drill_press_01 | negative_dirty | 58526 | 17557 | 0 | n | n | n | 17556 | 70.0 | Y | Y | n | 4 | 170758 | 877884 | 2.522 | 73.2 | 2412 / 128.5 / 72.7 | Source/output axis bounds or spans exceed the declared error goal.; Provisional: at least one topology or surface-error gate failed. Inspect before use.; Input is open. The solver does not guarantee exact boundary-loop correspondence.; Input contains invalid topology; it was not silently treated as a valid shell.; Original reference has topology or geometric defects. Output fit/validity may be measured against cleaned input, but this is not a strict validated reproduction of an unambiguous original. |
| neg_traffic_cone | negative_dirty | 17224 | 5167 | 0 | n | n | n | 5052 | 70.7 | Y | Y | n | 4 | 24087 | 252684 | 0.817 | 33.7 | 757.5 / 32.0 / 56.6 | Source/output axis bounds or spans exceed the declared error goal.; Provisional: at least one topology or surface-error gate failed. Inspect before use.; Input is open. The solver does not guarantee exact boundary-loop correspondence.; Input contains invalid topology; it was not silently treated as a valid shell.; Original reference has topology or geometric defects. Output fit/validity may be measured against cleaned input, but this is not a strict validated reproduction of an unambiguous original. |

### Table 2b. v0.3.4 -source-detail (source-derived; STL only) per model

| model | cat | in tris | T | exit | report geomPass | QA geomPass | QA valid | out tris | red % | TargetMet | Reduced | Accepted | attempts | recipe B | STL B | pack s | RSS MiB | ElapsedMS / Measure / Solve | warnings / refusal reason |
| --- | --- | ---: | ---: | ---: | --- | --- | --- | ---: | ---: | --- | --- | --- | ---: | ---: | ---: | ---: | ---: | --- | --- |
| planter_pot_clay | closed | 3080 | 924 | 0 | Y | Y | Y | 2676 | 13.1 | n | Y | n | 1 | — | 133884 | 0.226 | 12.6 | 140.2 / 0 / 9.5 | Source-detail simplification preserves source triangles rather than reconstructing splines; STL export only, no DSH curve recipe.; Collapse guards stopped above the triangle target. |
| brass_pot_01 | closed | 3760 | 1128 | 0 | n | n | n | 3392 | 9.8 | n | Y | n | 1 | — | 169684 | 0.165 | 14.2 | 144.2 / 0 / 16.7 | Source-detail simplification preserves source triangles rather than reconstructing splines; STL export only, no DSH curve recipe.; Provisional: topology or surface-error gate failed. Inspect before use.; Collapse guards stopped above the triangle target.; Original reference has topology or geometric defects. Output fit/validity may be measured against cleaned input, but this is not a strict validated reproduction of an unambiguous original. |
| brass_pot_02 | closed | 3344 | 1003 | 0 | n | n | n | 2226 | 33.4 | n | Y | n | 1 | — | 111384 | 0.615 | 12.6 | 575.7 / 0 / 425.4 | Source-detail simplification preserves source triangles rather than reconstructing splines; STL export only, no DSH curve recipe.; Provisional: topology or surface-error gate failed. Inspect before use.; Collapse guards stopped above the triangle target.; Original reference has topology or geometric defects. Output fit/validity may be measured against cleaned input, but this is not a strict validated reproduction of an unambiguous original. |
| jug_01 | closed | 5770 | 1731 | 0 | Y | Y | Y | 4862 | 15.7 | n | Y | n | 1 | — | 243184 | 0.215 | 15.2 | 195.0 / 0 / 24.0 | Source-detail simplification preserves source triangles rather than reconstructing splines; STL export only, no DSH curve recipe.; Collapse guards stopped above the triangle target. |
| wooden_bowl_01 | closed | 14122 | 4236 | 0 | Y | n | Y | 9560 | 32.3 | n | Y | n | 1 | — | 478084 | 0.365 | 21.6 | 306.6 / 0 / 105.1 | Source-detail simplification preserves source triangles rather than reconstructing splines; STL export only, no DSH curve recipe.; Collapse guards stopped above the triangle target.; Original reference has topology or geometric defects. Output fit/validity may be measured against cleaned input, but this is not a strict validated reproduction of an unambiguous original. |
| wooden_bowl_02 | closed | 4666 | 1399 | 0 | Y | Y | Y | 3774 | 19.1 | n | Y | n | 1 | — | 188784 | 0.215 | 12.8 | 169.1 / 0 / 18.3 | Source-detail simplification preserves source triangles rather than reconstructing splines; STL export only, no DSH curve recipe.; Collapse guards stopped above the triangle target. |
| antique_ceramic_vase_01 | closed | 9408 | 2822 | 0 | Y | Y | Y | 6466 | 31.3 | n | Y | n | 1 | — | 323384 | 0.276 | 18.8 | 221.6 / 0 / 40.4 | Source-detail simplification preserves source triangles rather than reconstructing splines; STL export only, no DSH curve recipe.; Collapse guards stopped above the triangle target. |
| brass_goblets | closed | 9600 | 2880 | 0 | n | n | n | 7942 | 17.3 | n | Y | n | 1 | — | 397184 | 1.818 | 19.6 | 1766 / 0 / 1585 | Source-detail simplification preserves source triangles rather than reconstructing splines; STL export only, no DSH curve recipe.; Provisional: topology or surface-error gate failed. Inspect before use.; Collapse guards stopped above the triangle target.; Original reference has topology or geometric defects. Output fit/validity may be measured against cleaned input, but this is not a strict validated reproduction of an unambiguous original. |
| ceramic_vase_01 | closed | 10296 | 3088 | 0 | Y | Y | Y | 6648 | 35.4 | n | Y | n | 1 | — | 332484 | 0.265 | 20.1 | 239.9 / 0 / 46.7 | Source-detail simplification preserves source triangles rather than reconstructing splines; STL export only, no DSH curve recipe.; Collapse guards stopped above the triangle target. |
| plastic_bottle_gallon | closed | 13728 | 4118 | 0 | Y | Y | Y | 5026 | 63.4 | n | Y | n | 1 | — | 251384 | 0.315 | 19.1 | 248.9 / 0 / 53.2 | Source-detail simplification preserves source triangles rather than reconstructing splines; STL export only, no DSH curve recipe.; Collapse guards stopped above the triangle target. |
| tea_set_01 | closed | 40296 | 12088 | 0 | n | n | n | 12088 | 70.0 | Y | Y | n | 1 | — | 604484 | 0.616 | 55.0 | 523.0 / 0 / 135.5 | Source-detail simplification preserves source triangles rather than reconstructing splines; STL export only, no DSH curve recipe.; Provisional: topology or surface-error gate failed. Inspect before use.; Original reference has topology or geometric defects. Output fit/validity may be measured against cleaned input, but this is not a strict validated reproduction of an unambiguous original. |
| khr_duck | closed | 4212 | 1263 | 0 | Y | n | Y | 3568 | 15.3 | n | Y | n | 1 | — | 178484 | 0.165 | 14.2 | 152.2 / 0 / 39.8 | Source-detail simplification preserves source triangles rather than reconstructing splines; STL export only, no DSH curve recipe.; Collapse guards stopped above the triangle target.; Original reference has topology or geometric defects. Output fit/validity may be measured against cleaned input, but this is not a strict validated reproduction of an unambiguous original. |
| khr_barramundifish | closed | 3864 | 1159 | 0 | n | n | n | 2578 | 33.3 | n | Y | n | 1 | — | 128984 | 1.617 | 13.6 | 1572 / 0 / 1474 | Source-detail simplification preserves source triangles rather than reconstructing splines; STL export only, no DSH curve recipe.; Provisional: topology or surface-error gate failed. Inspect before use.; Collapse guards stopped above the triangle target.; Original reference has topology or geometric defects. Output fit/validity may be measured against cleaned input, but this is not a strict validated reproduction of an unambiguous original. |
| khr_iridescent_dish_olives | closed | 24448 | 7334 | 0 | n | n | n | 20958 | 14.3 | n | Y | n | 1 | — | 1047984 | 0.916 | 39.6 | 844.5 / 0 / 150.7 | Source-detail simplification preserves source triangles rather than reconstructing splines; STL export only, no DSH curve recipe.; Provisional: topology or surface-error gate failed. Inspect before use.; Collapse guards stopped above the triangle target.; Original reference has topology or geometric defects. Output fit/validity may be measured against cleaned input, but this is not a strict validated reproduction of an unambiguous original. |
| khr_iridescence_abalone | closed | 6036 | 1810 | 0 | Y | n | Y | 4950 | 18.0 | n | Y | n | 1 | — | 247584 | 0.265 | 16.2 | 202.5 / 0 / 64.0 | Source-detail simplification preserves source triangles rather than reconstructing splines; STL export only, no DSH curve recipe.; Collapse guards stopped above the triangle target.; Original reference has topology or geometric defects. Output fit/validity may be measured against cleaned input, but this is not a strict validated reproduction of an unambiguous original. |
| khr_clearcoat_wicker | closed | 3072 | 921 | 0 | Y | Y | Y | 3040 | 1.0 | n | Y | n | 1 | — | 152084 | 0.115 | 13.0 | 96.5 / 0 / 5.9 | Source-detail simplification preserves source triangles rather than reconstructing splines; STL export only, no DSH curve recipe.; Collapse guards stopped above the triangle target. |
| neg_glass_broken_window | negative_open | 987 | 296 | 0 | n | n | n | 699 | 29.2 | n | Y | n | 1 | — | 35034 | 0.365 | 11.4 | 323.2 / 0 / 249.4 | Source-detail simplification preserves source triangles rather than reconstructing splines; STL export only, no DSH curve recipe.; Provisional: topology or surface-error gate failed. Inspect before use.; Source has open boundaries. No automatic cap or hole fill was applied.; Collapse guards stopped above the triangle target. |
| neg_camera_01 | negative_open | 26987 | 8096 | 0 | n | n | n | 13233 | 51.0 | n | Y | n | 1 | — | 661734 | 0.716 | 32.9 | 659.4 / 0 / 133.9 | Source-detail simplification preserves source triangles rather than reconstructing splines; STL export only, no DSH curve recipe.; Provisional: topology or surface-error gate failed. Inspect before use.; Source has open boundaries. No automatic cap or hole fill was applied.; Collapse guards stopped above the triangle target. |
| neg_drill_press_01 | negative_dirty | 58526 | 17557 | 0 | n | n | n | 23747 | 59.4 | n | Y | n | 1 | — | 1187434 | 1.217 | 53.1 | 1127 / 0 / 337.1 | Source-detail simplification preserves source triangles rather than reconstructing splines; STL export only, no DSH curve recipe.; Input exact duplicates and collinear seam defects were cleaned; topology is compared to cleaned input and distance to original.; Disconnected vertex fans or inconsistent winding remain; touching solids may need separation or a finite-width connection.; Provisional: topology or surface-error gate failed. Inspect before use.; Source has open boundaries. No automatic cap or hole fill was applied.; Collapse guards stopped above the triangle target.; Original reference has topology or geometric defects. Output fit/validity may be measured against cleaned input, but this is not a strict validated reproduction of an unambiguous original. |
| neg_traffic_cone | negative_dirty | 17224 | 5167 | 0 | Y | n | Y | 5166 | 70.0 | Y | Y | n | 1 | — | 258384 | 0.315 | 27.8 | 287.0 / 0 / 56.8 | Source-detail simplification preserves source triangles rather than reconstructing splines; STL export only, no DSH curve recipe.; Input exact duplicates and collinear seam defects were cleaned; topology is compared to cleaned input and distance to original.; Source has open boundaries. No automatic cap or hole fill was applied.; Original reference has topology or geometric defects. Output fit/validity may be measured against cleaned input, but this is not a strict validated reproduction of an unambiguous original. |

### Table 3. Matched-count baselines per model (desired = GF1 emitted count, or target T when GF1 refused)

| model | cat | desired (basis) | gltfpack: count (Δ%) ratio | gltfpack: s / MiB / STL B / geom / valid | pymeshlab: count (Δ%) | pymeshlab: s / MiB / STL B / geom / valid | AutoRemesher: count (Δ%) q | AutoRemesher: s / MiB / STL B / geom / valid |
| --- | --- | ---: | --- | --- | --- | --- | --- | --- |
| planter_pot_clay | closed | 2946 (GF1 out) | 2946 (0%) 0.9568 | 0.0188 / 4.9 / 147384 / Y / Y | 2946 (0%) | 0.0651 / 82.5 / 147384 / Y / Y | 2946 (0%) 5254 | 0.718 / 89.6 / 147384 / n / Y |
| brass_pot_01 | closed | 1128 (target T) | 1128 (0%) 0.3 | 0.00803 / 4.9 / 56484 / n / n | 1128 (0%) | 0.0222 / 83.0 / 56484 / n / n | 1134 (0.53%) 1569 | 0.365 / 52.5 / 56784 / n / n |
| brass_pot_02 | closed | 1003 (target T) | 1002 (0.1%) 0.2999 | 0.0079 / 4.9 / 50184 / n / n | 1002 (0.1%) | 0.0193 / 83.5 / 50184 / n / n | 984 (1.89%) 1693 | 0.364 / 53.3 / 49284 / n / n |
| jug_01 | closed | 3106 (GF1 out) | 3106 (0%) 0.5383 | 0.00796 / 5.0 / 155384 / Y / Y | 3106 (0%) | 0.0241 / 84.6 / 155384 / Y / Y | 3198 (2.96%) 5760 | 0.665 / 92.8 / 159984 / n / n |
| wooden_bowl_01 | closed | 4236 (target T) | 4236 (0%) 0.3 | 0.016 / 6.2 / 211884 / n / Y | 4236 (0%) | 0.0653 / 90.1 / 211884 / n / Y | 4260 (0.57%) 7714 | 0.815 / 108.6 / 213084 / n / Y |
| wooden_bowl_02 | closed | 1458 (GF1 out) | 1458 (0%) 0.3128 | 0.00774 / 4.8 / 72984 / n / Y | 1458 (0%) | 0.0247 / 84.3 / 72984 / Y / Y | 1482 (1.65%) 1533 | 0.414 / 51.2 / 74184 / n / n |
| antique_ceramic_vase_01 | closed | 2822 (GF1 out) | 2822 (0%) 0.3 | 0.00789 / 5.6 / 141184 / Y / Y | 2822 (0%) | 0.042 / 87.7 / 141184 / Y / Y | 2876 (1.91%) 4548 | 0.566 / 80.0 / 143884 / n / Y |
| brass_goblets | closed | 2880 (target T) | 2880 (0%) 0.3 | 0.00791 / 5.4 / 144084 / n / n | 2880 (0%) | 0.046 / 87.6 / 144084 / n / n | 2900 (0.69%) 4810 | 0.465 / 100.4 / 145084 / n / n |
| ceramic_vase_01 | closed | 3088 (GF1 out) | 3088 (0%) 0.3001 | 0.00765 / 5.7 / 154484 / Y / Y | 3088 (0%) | 0.0523 / 87.3 / 154484 / Y / Y | 3148 (1.94%) 5558 | 0.615 / 90.1 / 157484 / n / Y |
| plastic_bottle_gallon | closed | 4118 (target T) | 4118 (0%) 0.3 | 0.016 / 6.3 / 205984 / Y / Y | 4118 (0%) | 0.0637 / 89.9 / 205984 / Y / Y | 4112 (0.15%) 7026 | 0.765 / 98.7 / 205684 / n / Y |
| tea_set_01 | closed | 12088 (target T) | 12088 (0%) 0.3 | 0.0321 / 9.7 / 604484 / n / n | 12088 (0%) | 0.2 / 105.3 / 604484 / n / n | 12028 (0.5%) 15706 | 0.768 / 237.9 / 601484 / n / n |
| khr_duck | closed | 1263 (target T) | 1262 (0.079%) 0.2999 | 0.00787 / 4.9 / 63184 / n / Y | 1262 (0.079%) | 0.0245 / 83.2 / 63184 / n / n | 1274 (0.87%) 2793 | 0.465 / 60.4 / 63784 / n / n |
| khr_barramundifish | closed | 1159 (target T) | 1158 (0.086%) 0.2999 | 0.00798 / 4.9 / 57984 / n / n | 1158 (0.086%) | 0.0206 / 83.8 / 57984 / n / n | 1166 (0.6%) 2722 | 0.465 / 62.0 / 58384 / n / n |
| khr_iridescent_dish_olives | closed | 7334 (target T) | 7334 (0%) 0.3 | 0.0161 / 7.4 / 366784 / n / n | 7334 (0%) | 0.103 / 97.4 / 366784 / n / n | 7556 (3.03%) 14728 | 0.665 / 184.2 / 377884 / n / n |
| khr_iridescence_abalone | closed | 1810 (target T) | 1810 (0%) 0.3 | 0.0077 / 5.0 / 90584 / n / Y | 1810 (0%) | 0.0313 / 84.9 / 90584 / n / n | 1846 (1.99%) 2890 | 0.515 / 66.6 / 92384 / n / n |
| khr_clearcoat_wicker | closed | 1526 (GF1 out) | 1526 (0%) 0.4972 | 0.00778 / 4.7 / 76384 / n / Y | 1526 (0%) | 0.0152 / 83.1 / 76384 / Y / Y | 1524 (0.13%) 933 | 0.364 / 43.2 / 76284 / n / Y |
| neg_glass_broken_window | negative_open | 296 (target T) | 296 (0%) 0.2999 | 0.00788 / 4.8 / 14884 / n / n | 296 (0%) | 0.00748 / 81.8 / 14884 / n / n | 296 (0%) 107 | 0.314 / 41.8 / 14884 / n / n |
| neg_camera_01 | negative_open | 8096 (target T) | 8097 (0.012%) 0.3 | 0.0158 / 8.1 / 404934 / n / n | 8096 (0%) | 0.13 / 98.5 / 404884 / n / n | 8003 (1.15%) 5999 | 0.671 / 153.8 / 400234 / n / n |
| neg_drill_press_01 | negative_dirty | 17557 (target T) | 17554 (0.017%) 0.3001 | 0.032 / 12.3 / 877784 / n / n | 17556 (0.0057%) | 0.303 / 116.9 / 877884 / n / n | 16707 (4.84%) 6759 | 1.667 / 245.3 / 835434 / n / n |
| neg_traffic_cone | negative_dirty | 5167 (target T) | 5166 (0.019%) 0.3002 | 0.0157 / 6.7 / 258384 / n / Y | 5166 (0.019%) | 0.0873 / 92.0 / 258384 / n / n | 5088 (1.53%) 3132 | 0.465 / 82.2 / 254484 / n / n |

### Table 4a. Independent QA topology/validity/contact per model and mode

| model | mode | src valid | out valid | comps in→out | Euler in→out | bnd | nonman | deg | dup | pinch | wind | selfX | totalX | touch/intersect/nested pairs | comparable | QA geomPass | report geomPass |
| --- | --- | --- | --- | --- | --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | --- | --- | --- | --- |
| planter_pot_clay | GF1 | Y | Y | 1→1 | 0→0 | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 0/0/0 | Y | Y | Y |
| planter_pot_clay | v0.3.4-def | Y | Y | 1→1 | 0→0 | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 0/0/0 | Y | n | n |
| planter_pot_clay | v0.3.4-sd | Y | Y | 1→1 | 0→0 | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 0/0/0 | Y | Y | Y |
| planter_pot_clay | gltfpack | Y | Y | 1→1 | 0→0 | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 0/0/0 | Y | Y | — |
| planter_pot_clay | pymeshlab | Y | Y | 1→1 | 0→0 | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 0/0/0 | Y | Y | — |
| planter_pot_clay | AutoRemesher | Y | Y | 1→1 | 0→0 | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 0/0/0 | Y | n | — |
| brass_pot_01 | GF1 | — | — | — | — | — | — | — | — | — | — | — | — | no output: defective or intersecting reference, inspect source findings | — | — | — |
| brass_pot_01 | v0.3.4-def | n | n | 3→4 | 6→-28 | 48 | 19 | 0 | 0 | 26 | 0 | 0 | 0 | 0/0/0 | n | n | n |
| brass_pot_01 | v0.3.4-sd | n | n | 3→3 | 6→6 | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 586 | 0/2/0 | n | n | n |
| brass_pot_01 | gltfpack | n | n | 3→3 | 6→6 | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 250 | 0/2/0 | n | n | — |
| brass_pot_01 | pymeshlab | n | n | 3→3 | 6→6 | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 320 | 0/2/0 | n | n | — |
| brass_pot_01 | AutoRemesher | n | n | 3→3 | 6→6 | 0 | 0 | 0 | 0 | 0 | 0 | 939 | 939 | 0/0/0 | n | n | — |
| brass_pot_02 | GF1 | — | — | — | — | — | — | — | — | — | — | — | — | no output: defective or intersecting reference, inspect source findings | — | — | — |
| brass_pot_02 | v0.3.4-def | n | n | 3→2 | 6→-276 | 0 | 228 | 0 | 0 | 213 | 0 | 2 | 2 | 0/0/0 | n | n | n |
| brass_pot_02 | v0.3.4-sd | n | n | 3→3 | 6→6 | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 96 | 0/2/0 | n | n | n |
| brass_pot_02 | gltfpack | n | n | 3→3 | 6→6 | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 55 | 0/2/0 | n | n | — |
| brass_pot_02 | pymeshlab | n | n | 3→3 | 6→6 | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 48 | 0/2/0 | n | n | — |
| brass_pot_02 | AutoRemesher | n | n | 3→2 | 6→4 | 0 | 0 | 0 | 0 | 0 | 0 | 1054 | 1054 | 0/0/0 | n | n | — |
| jug_01 | GF1 | Y | Y | 1→1 | 0→0 | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 0/0/0 | Y | Y | Y |
| jug_01 | v0.3.4-def | Y | Y | 1→1 | 0→0 | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 0/0/0 | Y | n | n |
| jug_01 | v0.3.4-sd | Y | Y | 1→1 | 0→0 | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 0/0/0 | Y | Y | Y |
| jug_01 | gltfpack | Y | Y | 1→1 | 0→0 | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 0/0/0 | Y | Y | — |
| jug_01 | pymeshlab | Y | Y | 1→1 | 0→0 | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 0/0/0 | Y | Y | — |
| jug_01 | AutoRemesher | Y | n | 1→1 | 0→0 | 0 | 0 | 0 | 0 | 0 | 0 | 44 | 44 | 0/0/0 | n | n | — |
| wooden_bowl_01 | GF1 | — | — | — | — | — | — | — | — | — | — | — | — | no output: defective or intersecting reference, inspect source findings | — | — | — |
| wooden_bowl_01 | v0.3.4-def | n | Y | 1→1 | 2→-2 | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 0/0/0 | n | n | n |
| wooden_bowl_01 | v0.3.4-sd | n | Y | 1→1 | 2→2 | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 0/0/0 | n | n | Y |
| wooden_bowl_01 | gltfpack | n | Y | 1→1 | 2→2 | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 0/0/0 | n | n | — |
| wooden_bowl_01 | pymeshlab | n | Y | 1→1 | 2→2 | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 0/0/0 | n | n | — |
| wooden_bowl_01 | AutoRemesher | n | Y | 1→1 | 2→2 | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 0/0/0 | n | n | — |
| wooden_bowl_02 | GF1 | Y | Y | 1→1 | -4→-4 | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 0/0/0 | Y | Y | Y |
| wooden_bowl_02 | v0.3.4-def | Y | Y | 1→1 | -4→-4 | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 0/0/0 | Y | n | n |
| wooden_bowl_02 | v0.3.4-sd | Y | Y | 1→1 | -4→-4 | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 0/0/0 | Y | Y | Y |
| wooden_bowl_02 | gltfpack | Y | Y | 1→1 | -4→-4 | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 0/0/0 | Y | n | — |
| wooden_bowl_02 | pymeshlab | Y | Y | 1→1 | -4→-4 | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 0/0/0 | Y | Y | — |
| wooden_bowl_02 | AutoRemesher | Y | n | 1→1 | -4→-2 | 0 | 5 | 0 | 2 | 4 | 0 | 10 | 10 | 0/0/0 | n | n | — |
| antique_ceramic_vase_01 | GF1 | Y | Y | 1→1 | 2→2 | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 0/0/0 | Y | Y | Y |
| antique_ceramic_vase_01 | v0.3.4-def | Y | Y | 1→1 | 2→2 | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 0/0/0 | Y | n | n |
| antique_ceramic_vase_01 | v0.3.4-sd | Y | Y | 1→1 | 2→2 | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 0/0/0 | Y | Y | Y |
| antique_ceramic_vase_01 | gltfpack | Y | Y | 1→1 | 2→2 | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 0/0/0 | Y | Y | — |
| antique_ceramic_vase_01 | pymeshlab | Y | Y | 1→1 | 2→2 | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 0/0/0 | Y | Y | — |
| antique_ceramic_vase_01 | AutoRemesher | Y | Y | 1→1 | 2→2 | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 0/0/0 | Y | n | — |
| brass_goblets | GF1 | — | — | — | — | — | — | — | — | — | — | — | — | no output: defective or intersecting reference, inspect source findings | — | — | — |
| brass_goblets | v0.3.4-def | n | n | 3→422 | 6→920 | 419 | 193 | 15 | 1 | 183 | 3 | 0 | 0 | 0/0/0 | n | n | n |
| brass_goblets | v0.3.4-sd | n | n | 3→3 | 6→6 | 0 | 0 | 0 | 0 | 0 | 0 | 63 | 63 | 0/0/0 | n | n | n |
| brass_goblets | gltfpack | n | n | 3→3 | 6→6 | 0 | 0 | 0 | 0 | 0 | 0 | 125 | 125 | 0/0/0 | n | n | — |
| brass_goblets | pymeshlab | n | n | 3→3 | 6→6 | 0 | 0 | 0 | 0 | 0 | 0 | 108 | 108 | 0/0/0 | n | n | — |
| brass_goblets | AutoRemesher | n | n | 3→3 | 6→11 | 0 | 11 | 0 | 5 | 8 | 0 | 2962 | 2962 | 0/0/0 | n | n | — |
| ceramic_vase_01 | GF1 | Y | Y | 1→1 | 2→2 | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 0/0/0 | Y | Y | Y |
| ceramic_vase_01 | v0.3.4-def | Y | Y | 1→1 | 2→2 | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 0/0/0 | Y | n | n |
| ceramic_vase_01 | v0.3.4-sd | Y | Y | 1→1 | 2→2 | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 0/0/0 | Y | Y | Y |
| ceramic_vase_01 | gltfpack | Y | Y | 1→1 | 2→2 | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 0/0/0 | Y | Y | — |
| ceramic_vase_01 | pymeshlab | Y | Y | 1→1 | 2→2 | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 0/0/0 | Y | Y | — |
| ceramic_vase_01 | AutoRemesher | Y | Y | 1→1 | 2→2 | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 0/0/0 | Y | n | — |
| plastic_bottle_gallon | GF1 | — | — | — | — | — | — | — | — | — | — | — | — | no output: no complete topology-preserving reconstruction | — | — | — |
| plastic_bottle_gallon | v0.3.4-def | Y | n | 1→1 | 0→-3 | 0 | 1 | 0 | 0 | 0 | 0 | 0 | 0 | 0/0/0 | n | n | n |
| plastic_bottle_gallon | v0.3.4-sd | Y | Y | 1→1 | 0→0 | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 0/0/0 | Y | Y | Y |
| plastic_bottle_gallon | gltfpack | Y | Y | 1→1 | 0→0 | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 0/0/0 | Y | Y | — |
| plastic_bottle_gallon | pymeshlab | Y | Y | 1→1 | 0→0 | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 0/0/0 | Y | Y | — |
| plastic_bottle_gallon | AutoRemesher | Y | Y | 1→1 | 0→0 | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 0/0/0 | Y | n | — |
| tea_set_01 | GF1 | — | — | — | — | — | — | — | — | — | — | — | — | no output: defective or intersecting reference, inspect source findings | — | — | — |
| tea_set_01 | v0.3.4-def | n | n | 10→159 | 8→327 | 133 | 34 | 1 | 0 | 37 | 1 | 0 | 0 | 0/0/0 | n | n | n |
| tea_set_01 | v0.3.4-sd | n | n | 10→10 | 8→8 | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 222 | 0/2/0 | n | n | n |
| tea_set_01 | gltfpack | n | n | 10→10 | 8→9 | 0 | 1 | 0 | 1 | 0 | 1 | 0 | 199 | 0/2/0 | n | n | — |
| tea_set_01 | pymeshlab | n | n | 10→10 | 8→8 | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 396 | 0/2/0 | n | n | — |
| tea_set_01 | AutoRemesher | n | n | 10→10 | 8→16 | 0 | 22 | 0 | 10 | 18 | 0 | 242 | 242 | 0/0/0 | n | n | — |
| khr_duck | GF1 | — | — | — | — | — | — | — | — | — | — | — | — | no output: defective or intersecting reference, inspect source findings | — | — | — |
| khr_duck | v0.3.4-def | n | Y | 1→1 | 2→2 | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 0/0/0 | n | n | n |
| khr_duck | v0.3.4-sd | n | Y | 1→1 | 2→2 | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 0/0/0 | n | n | Y |
| khr_duck | gltfpack | n | Y | 1→1 | 2→2 | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 0/0/0 | n | n | — |
| khr_duck | pymeshlab | n | n | 1→1 | 2→2 | 0 | 0 | 0 | 0 | 0 | 0 | 1 | 1 | 0/0/0 | n | n | — |
| khr_duck | AutoRemesher | n | n | 1→1 | 2→2 | 0 | 0 | 0 | 0 | 0 | 0 | 8 | 8 | 0/0/0 | n | n | — |
| khr_barramundifish | GF1 | — | — | — | — | — | — | — | — | — | — | — | — | no output: defective or intersecting reference, inspect source findings | — | — | — |
| khr_barramundifish | v0.3.4-def | n | n | 3→6 | 6→4 | 46 | 2 | 2 | 0 | 2 | 0 | 0 | 0 | 0/0/0 | n | n | n |
| khr_barramundifish | v0.3.4-sd | n | n | 3→3 | 6→6 | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 57 | 0/2/0 | n | n | n |
| khr_barramundifish | gltfpack | n | n | 3→3 | 6→7 | 0 | 1 | 0 | 1 | 2 | 0 | 1 | 53 | 0/2/0 | n | n | — |
| khr_barramundifish | pymeshlab | n | n | 3→3 | 6→6 | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 44 | 0/2/0 | n | n | — |
| khr_barramundifish | AutoRemesher | n | n | 3→3 | 6→9 | 0 | 6 | 0 | 3 | 4 | 0 | 4 | 4 | 0/0/0 | n | n | — |
| khr_iridescent_dish_olives | GF1 | — | — | — | — | — | — | — | — | — | — | — | — | no output: defective or intersecting reference, inspect source findings | — | — | — |
| khr_iridescent_dish_olives | v0.3.4-def | n | n | 51→179 | 102→78 | 866 | 575 | 22 | 11 | 638 | 9 | 0 | 0 | 0/0/8 | n | n | n |
| khr_iridescent_dish_olives | v0.3.4-sd | n | n | 51→51 | 102→102 | 0 | 0 | 0 | 0 | 0 | 0 | 81 | 2095 | 0/72/0 | n | n | n |
| khr_iridescent_dish_olives | gltfpack | n | n | 51→51 | 102→102 | 0 | 0 | 0 | 0 | 0 | 0 | 711 | 2357 | 0/61/0 | n | n | — |
| khr_iridescent_dish_olives | pymeshlab | n | n | 51→51 | 102→102 | 0 | 0 | 0 | 0 | 0 | 0 | 444 | 1676 | 0/70/0 | n | n | — |
| khr_iridescent_dish_olives | AutoRemesher | n | n | 51→51 | 102→114 | 0 | 19 | 2 | 10 | 12 | 4 | 2918 | 4913 | 0/10/0 | n | n | — |
| khr_iridescence_abalone | GF1 | — | — | — | — | — | — | — | — | — | — | — | — | no output: defective or intersecting reference, inspect source findings | — | — | — |
| khr_iridescence_abalone | v0.3.4-def | n | n | 1→3 | -6→-70 | 34 | 49 | 2 | 0 | 55 | 0 | 0 | 0 | 0/0/0 | n | n | n |
| khr_iridescence_abalone | v0.3.4-sd | n | Y | 1→1 | -6→-6 | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 0/0/0 | n | n | Y |
| khr_iridescence_abalone | gltfpack | n | Y | 1→1 | -6→-6 | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 0/0/0 | n | n | — |
| khr_iridescence_abalone | pymeshlab | n | n | 1→1 | -6→-6 | 0 | 0 | 0 | 0 | 0 | 0 | 7 | 7 | 0/0/0 | n | n | — |
| khr_iridescence_abalone | AutoRemesher | n | n | 1→1 | -6→-1 | 0 | 11 | 0 | 5 | 8 | 0 | 32 | 32 | 0/0/0 | n | n | — |
| khr_clearcoat_wicker | GF1 | Y | Y | 1→1 | 2→2 | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 0/0/0 | Y | Y | Y |
| khr_clearcoat_wicker | v0.3.4-def | Y | Y | 1→1 | 2→2 | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 0/0/0 | Y | n | n |
| khr_clearcoat_wicker | v0.3.4-sd | Y | Y | 1→1 | 2→2 | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 0/0/0 | Y | Y | Y |
| khr_clearcoat_wicker | gltfpack | Y | Y | 1→1 | 2→2 | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 0/0/0 | Y | n | — |
| khr_clearcoat_wicker | pymeshlab | Y | Y | 1→1 | 2→2 | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 0/0/0 | Y | Y | — |
| khr_clearcoat_wicker | AutoRemesher | Y | Y | 1→1 | 2→2 | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 0/0/0 | Y | n | — |
| neg_glass_broken_window | GF1 | — | — | — | — | — | — | — | — | — | — | — | — | no output: open boundary: parity requires closed shells, use the separate measured open-boundary path | — | — | — |
| neg_glass_broken_window | v0.3.4-def | n | n | 5→1 | 4→-5 | 318 | 2 | 0 | 0 | 2 | 0 | 0 | 0 | 0/0/0 | n | n | n |
| neg_glass_broken_window | v0.3.4-sd | n | n | 5→5 | 4→4 | 53 | 0 | 0 | 0 | 0 | 0 | 0 | 10 | 0/1/0 | n | n | n |
| neg_glass_broken_window | gltfpack | n | n | 5→5 | 4→4 | 22 | 0 | 0 | 0 | 0 | 0 | 0 | 11 | 0/2/0 | n | n | — |
| neg_glass_broken_window | pymeshlab | n | n | 5→4 | 4→3 | 16 | 0 | 0 | 0 | 0 | 0 | 0 | 14 | 0/3/0 | n | n | — |
| neg_glass_broken_window | AutoRemesher | n | n | 5→5 | 4→19 | 0 | 11 | 0 | 6 | 9 | 0 | 21 | 34 | 0/0/0 | n | n | — |
| neg_camera_01 | GF1 | — | — | — | — | — | — | — | — | — | — | — | — | no output: open boundary: parity requires closed shells, use the separate measured open-boundary path | — | — | — |
| neg_camera_01 | v0.3.4-def | n | n | 60→125 | 62→62 | 707 | 74 | 10 | 2 | 81 | 2 | 0 | 0 | 0/0/15 | n | n | n |
| neg_camera_01 | v0.3.4-sd | n | n | 60→60 | 62→62 | 1087 | 0 | 0 | 0 | 0 | 0 | 0 | 5738 | 0/67/1 | n | n | n |
| neg_camera_01 | gltfpack | n | n | 60→60 | 62→62 | 535 | 0 | 0 | 0 | 0 | 0 | 1 | 3709 | 2/62/1 | n | n | — |
| neg_camera_01 | pymeshlab | n | n | 60→57 | 62→72 | 600 | 13 | 0 | 5 | 16 | 0 | 61 | 4720 | 0/61/3 | n | n | — |
| neg_camera_01 | AutoRemesher | n | n | 60→48 | 62→134 | 11 | 90 | 8 | 51 | 68 | 2 | 708 | 3166 | 0/28/9 | n | n | — |
| neg_drill_press_01 | GF1 | — | — | — | — | — | — | — | — | — | — | — | — | no output: open boundary: parity requires closed shells, use the separate measured open-boundary path | — | — | — |
| neg_drill_press_01 | v0.3.4-def | n | n | 190→291 | -49→434 | 597 | 89 | 45 | 8 | 90 | 16 | 0 | 0 | 0/0/6 | n | n | n |
| neg_drill_press_01 | v0.3.4-sd | n | n | 190→190 | -49→-63 | 3716 | 13 | 0 | 0 | 2 | 2 | 142 | 9116 | 0/240/3 | n | n | n |
| neg_drill_press_01 | gltfpack | n | n | 190→189 | -49→213 | 1972 | 282 | 0 | 94 | 329 | 79 | 179 | 6606 | 4/220/4 | n | n | — |
| neg_drill_press_01 | pymeshlab | n | n | 190→184 | -49→134 | 1992 | 179 | 0 | 57 | 95 | 10 | 283 | 5920 | 0/218/9 | n | n | — |
| neg_drill_press_01 | AutoRemesher | n | n | 190→134 | -49→364 | 833 | 220 | 92 | 139 | 160 | 10 | 4028 | 5211 | 0/7/9 | n | n | — |
| neg_traffic_cone | GF1 | — | — | — | — | — | — | — | — | — | — | — | — | no output: open boundary: parity requires closed shells, use the separate measured open-boundary path | — | — | — |
| neg_traffic_cone | v0.3.4-def | n | n | 5→26 | 5→19 | 616 | 17 | 10 | 2 | 24 | 0 | 0 | 0 | 0/0/0 | n | n | n |
| neg_traffic_cone | v0.3.4-sd | n | Y | 5→5 | 5→-3 | 200 | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 0/0/0 | n | n | Y |
| neg_traffic_cone | gltfpack | n | Y | 5→5 | 5→1 | 104 | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 0/0/0 | n | n | — |
| neg_traffic_cone | pymeshlab | n | n | 5→5 | 5→1 | 156 | 0 | 0 | 0 | 0 | 0 | 106 | 106 | 0/0/0 | n | n | — |
| neg_traffic_cone | AutoRemesher | n | n | 5→5 | 5→16 | 180 | 10 | 1 | 7 | 8 | 2 | 432 | 478 | 0/1/0 | n | n | — |

### Table 4b. Independent QA bidirectional sampled error per model and mode (normalized by source AABB bbox diagonal)

| model | mode | out tris | red % | bbox diag (src units) | src→out mean | med | P95 | P99 | max | out→src mean | med | P95 | P99 | max |
| --- | --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| planter_pot_clay | GF1 | 2946 | 4.4 | — | 1.319e-04 | 7.992e-05 | 4.387e-04 | 7.277e-04 | 0.002182 | 1.303e-04 | 7.945e-05 | 4.274e-04 | 7.199e-04 | 0.001371 |
| planter_pot_clay | v0.3.4-def | 2762 | 10.3 | — | 3.538e-04 | 2.704e-04 | 9.537e-04 | 0.001709 | 0.003775 | 3.453e-04 | 2.672e-04 | 9.177e-04 | 0.001549 | 0.003343 |
| planter_pot_clay | v0.3.4-sd | 2676 | 13.1 | — | 6.647e-06 | 2.428e-17 | 4.213e-05 | 1.567e-04 | 5.837e-04 | 6.947e-06 | 2.428e-17 | 4.186e-05 | 1.620e-04 | 5.829e-04 |
| planter_pot_clay | gltfpack | 2946 | 4.4 | — | 8.263e-06 | 5.837e-06 | 1.654e-05 | 7.611e-05 | 3.178e-04 | 8.180e-06 | 5.818e-06 | 1.657e-05 | 6.921e-05 | 3.396e-04 |
| planter_pot_clay | pymeshlab | 2946 | 4.4 | — | 5.668e-07 | 2.238e-17 | 6.952e-17 | 1.658e-05 | 2.258e-04 | 5.617e-07 | 2.238e-17 | 7.202e-17 | 1.663e-05 | 1.718e-04 |
| planter_pot_clay | AutoRemesher | 2946 | 4.4 | — | 7.854e-04 | 7.211e-04 | 0.001648 | 0.003101 | 0.005803 | 7.680e-04 | 7.120e-04 | 0.001601 | 0.002795 | 0.005101 |
| brass_pot_01 | v0.3.4-def | 8862 | -135.7 | — | 6.082e-04 | 3.337e-04 | 0.002581 | 0.004844 | 0.007771 | 4.454e-04 | 3.155e-04 | 0.001296 | 0.002414 | 0.009006 |
| brass_pot_01 | v0.3.4-sd | 3392 | 9.8 | — | 1.640e-05 | 2.937e-17 | 1.065e-04 | 2.248e-04 | 7.301e-04 | 1.633e-05 | 3.115e-17 | 1.064e-04 | 2.160e-04 | 7.573e-04 |
| brass_pot_01 | gltfpack | 1128 | 70 | — | 7.683e-04 | 5.665e-04 | 0.002174 | 0.00279 | 0.004368 | 7.618e-04 | 5.670e-04 | 0.002156 | 0.002728 | 0.004483 |
| brass_pot_01 | pymeshlab | 1128 | 70 | — | 3.469e-04 | 2.256e-04 | 0.00105 | 0.001722 | 0.004595 | 3.409e-04 | 2.231e-04 | 0.001037 | 0.001649 | 0.003927 |
| brass_pot_01 | AutoRemesher | 1134 | 69.8 | — | 0.01059 | 0.005336 | 0.03869 | 0.06525 | 0.08721 | 0.003288 | 0.003042 | 0.009048 | 0.01554 | 0.01916 |
| brass_pot_02 | v0.3.4-def | 12076 | -261.1 | — | 0.001874 | 0.001287 | 0.005733 | 0.007509 | 0.01128 | 0.001383 | 0.001013 | 0.003524 | 0.004035 | 0.007232 |
| brass_pot_02 | v0.3.4-sd | 2226 | 33.4 | — | 3.577e-05 | 5.525e-17 | 1.965e-04 | 4.272e-04 | 0.001057 | 3.543e-05 | 5.519e-17 | 1.982e-04 | 4.145e-04 | 0.001054 |
| brass_pot_02 | gltfpack | 1002 | 70.0 | — | 5.646e-04 | 3.560e-04 | 0.001905 | 0.002178 | 0.003723 | 5.572e-04 | 3.546e-04 | 0.001894 | 0.002149 | 0.00267 |
| brass_pot_02 | pymeshlab | 1002 | 70.0 | — | 1.858e-04 | 7.121e-05 | 7.314e-04 | 0.001333 | 0.00354 | 1.860e-04 | 7.230e-05 | 7.185e-04 | 0.001295 | 0.005167 |
| brass_pot_02 | AutoRemesher | 984 | 70.6 | — | 0.005942 | 0.003237 | 0.01409 | 0.03834 | 0.08085 | 0.002386 | 0.00226 | 0.006423 | 0.009687 | 0.01493 |
| jug_01 | GF1 | 3106 | 46.2 | — | 3.842e-04 | 3.273e-04 | 9.570e-04 | 0.001237 | 0.001924 | 3.831e-04 | 3.238e-04 | 9.612e-04 | 0.00123 | 0.002134 |
| jug_01 | v0.3.4-def | 4698 | 18.6 | — | 5.498e-04 | 4.460e-04 | 0.001343 | 0.002561 | 0.006562 | 5.283e-04 | 4.482e-04 | 0.001282 | 0.002134 | 0.004345 |
| jug_01 | v0.3.4-sd | 4862 | 15.7 | — | 1.785e-05 | 2.616e-17 | 1.389e-04 | 2.834e-04 | 8.877e-04 | 1.783e-05 | 2.616e-17 | 1.367e-04 | 2.799e-04 | 8.870e-04 |
| jug_01 | gltfpack | 3106 | 46.2 | — | 2.544e-04 | 3.208e-05 | 9.992e-04 | 0.001433 | 0.003004 | 2.556e-04 | 3.010e-05 | 0.001014 | 0.001414 | 0.002366 |
| jug_01 | pymeshlab | 3106 | 46.2 | — | 1.773e-04 | 1.246e-04 | 5.428e-04 | 6.669e-04 | 0.001564 | 1.772e-04 | 1.253e-04 | 5.415e-04 | 6.638e-04 | 0.001461 |
| jug_01 | AutoRemesher | 3198 | 44.6 | — | 0.001503 | 0.001334 | 0.002733 | 0.007804 | 0.03894 | 0.001316 | 0.001315 | 0.00246 | 0.003864 | 0.01245 |
| wooden_bowl_01 | v0.3.4-def | 4234 | 70.0 | — | 4.591e-04 | 3.257e-04 | 0.001296 | 0.00253 | 0.01143 | 4.267e-04 | 3.200e-04 | 0.001188 | 0.002054 | 0.00426 |
| wooden_bowl_01 | v0.3.4-sd | 9560 | 32.3 | — | 6.778e-05 | 3.504e-05 | 2.451e-04 | 3.451e-04 | 8.705e-04 | 6.751e-05 | 3.380e-05 | 2.446e-04 | 3.460e-04 | 7.603e-04 |
| wooden_bowl_01 | gltfpack | 4236 | 70.0 | — | 2.840e-04 | 2.232e-04 | 7.713e-04 | 0.001046 | 0.00166 | 2.834e-04 | 2.230e-04 | 7.528e-04 | 0.001034 | 0.001576 |
| wooden_bowl_01 | pymeshlab | 4236 | 70.0 | — | 1.472e-04 | 1.084e-04 | 4.175e-04 | 6.766e-04 | 0.002179 | 1.464e-04 | 1.071e-04 | 4.124e-04 | 6.628e-04 | 0.001933 |
| wooden_bowl_01 | AutoRemesher | 4260 | 69.8 | — | 6.812e-04 | 4.818e-04 | 0.001993 | 0.003804 | 0.01137 | 6.416e-04 | 4.707e-04 | 0.001811 | 0.003103 | 0.007499 |
| wooden_bowl_02 | GF1 | 1458 | 68.8 | — | 4.608e-04 | 3.741e-04 | 0.001184 | 0.001615 | 0.00304 | 4.608e-04 | 3.735e-04 | 0.001173 | 0.001615 | 0.002861 |
| wooden_bowl_02 | v0.3.4-def | 4256 | 8.8 | — | 5.376e-04 | 4.704e-04 | 0.001235 | 0.001813 | 0.006863 | 5.290e-04 | 4.738e-04 | 0.001194 | 0.001648 | 0.003713 |
| wooden_bowl_02 | v0.3.4-sd | 3774 | 19.1 | — | 2.509e-05 | 2.403e-17 | 1.582e-04 | 2.853e-04 | 5.688e-04 | 2.479e-05 | 2.403e-17 | 1.569e-04 | 2.823e-04 | 5.538e-04 |
| wooden_bowl_02 | gltfpack | 1458 | 68.8 | — | 6.187e-04 | 4.542e-04 | 0.001776 | 0.002364 | 0.00352 | 6.196e-04 | 4.551e-04 | 0.001781 | 0.002412 | 0.003613 |
| wooden_bowl_02 | pymeshlab | 1458 | 68.8 | — | 3.951e-04 | 3.160e-04 | 0.001026 | 0.001446 | 0.004192 | 3.971e-04 | 3.130e-04 | 0.001053 | 0.001462 | 0.0039 |
| wooden_bowl_02 | AutoRemesher | 1482 | 68.2 | — | 0.002825 | 0.002387 | 0.006676 | 0.01111 | 0.0232 | 0.002625 | 0.002308 | 0.005988 | 0.009057 | 0.01374 |
| antique_ceramic_vase_01 | GF1 | 2822 | 70.0 | — | 3.997e-04 | 3.371e-04 | 9.717e-04 | 0.001288 | 0.002254 | 3.957e-04 | 3.374e-04 | 9.644e-04 | 0.001251 | 0.00274 |
| antique_ceramic_vase_01 | v0.3.4-def | 4060 | 56.8 | — | 6.551e-04 | 5.992e-04 | 0.001334 | 0.002002 | 0.004157 | 6.453e-04 | 5.956e-04 | 0.00131 | 0.001844 | 0.003936 |
| antique_ceramic_vase_01 | v0.3.4-sd | 6466 | 31.3 | — | 2.887e-05 | 2.759e-17 | 2.211e-04 | 3.345e-04 | 7.653e-04 | 2.871e-05 | 2.759e-17 | 2.206e-04 | 3.358e-04 | 7.755e-04 |
| antique_ceramic_vase_01 | gltfpack | 2822 | 70.0 | — | 3.872e-04 | 2.284e-04 | 0.001281 | 0.001779 | 0.002626 | 3.838e-04 | 2.232e-04 | 0.001295 | 0.001767 | 0.002768 |
| antique_ceramic_vase_01 | pymeshlab | 2822 | 70.0 | — | 2.071e-04 | 1.642e-04 | 5.971e-04 | 8.675e-04 | 0.001602 | 2.075e-04 | 1.625e-04 | 6.010e-04 | 8.447e-04 | 0.001927 |
| antique_ceramic_vase_01 | AutoRemesher | 2876 | 69.4 | — | 0.001402 | 0.001444 | 0.002348 | 0.002804 | 0.006482 | 0.001395 | 0.001443 | 0.002334 | 0.002751 | 0.005428 |
| brass_goblets | v0.3.4-def | 9770 | -1.8 | — | 0.006271 | 0.004829 | 0.01793 | 0.02537 | 0.0375 | 0.001195 | 9.567e-04 | 0.002981 | 0.005313 | 0.01225 |
| brass_goblets | v0.3.4-sd | 7942 | 17.3 | — | 1.806e-05 | 6.630e-18 | 1.553e-04 | 3.118e-04 | 7.016e-04 | 1.781e-05 | 6.630e-18 | 1.560e-04 | 3.049e-04 | 5.948e-04 |
| brass_goblets | gltfpack | 2880 | 70 | — | 6.740e-04 | 5.223e-04 | 0.001977 | 0.002463 | 0.003545 | 6.501e-04 | 5.020e-04 | 0.001842 | 0.002431 | 0.004539 |
| brass_goblets | pymeshlab | 2880 | 70 | — | 3.889e-04 | 3.074e-04 | 0.001012 | 0.001604 | 0.004635 | 3.839e-04 | 3.081e-04 | 9.938e-04 | 0.001555 | 0.004162 |
| brass_goblets | AutoRemesher | 2900 | 69.8 | — | 0.004851 | 0.003018 | 0.01677 | 0.0336 | 0.05157 | 0.001929 | 0.001844 | 0.00376 | 0.00526 | 0.01904 |
| ceramic_vase_01 | GF1 | 3088 | 70.0 | — | 3.312e-04 | 2.747e-04 | 8.248e-04 | 0.001147 | 0.002663 | 3.301e-04 | 2.729e-04 | 8.318e-04 | 0.001145 | 0.002115 |
| ceramic_vase_01 | v0.3.4-def | 3660 | 64.5 | — | 7.127e-04 | 5.724e-04 | 0.001838 | 0.00352 | 0.007889 | 6.980e-04 | 5.679e-04 | 0.001768 | 0.003429 | 0.005323 |
| ceramic_vase_01 | v0.3.4-sd | 6648 | 35.4 | — | 7.002e-05 | 2.973e-17 | 3.330e-04 | 4.585e-04 | 7.111e-04 | 7.051e-05 | 2.973e-17 | 3.315e-04 | 4.539e-04 | 6.824e-04 |
| ceramic_vase_01 | gltfpack | 3088 | 70.0 | — | 5.183e-04 | 4.075e-04 | 0.001462 | 0.001556 | 0.002194 | 5.164e-04 | 4.067e-04 | 0.001464 | 0.001568 | 0.002265 |
| ceramic_vase_01 | pymeshlab | 3088 | 70.0 | — | 2.757e-04 | 2.545e-04 | 6.156e-04 | 8.383e-04 | 0.001765 | 2.780e-04 | 2.583e-04 | 6.213e-04 | 8.453e-04 | 0.001769 |
| ceramic_vase_01 | AutoRemesher | 3148 | 69.4 | — | 0.001195 | 0.001218 | 0.002351 | 0.002648 | 0.005293 | 0.001186 | 0.0012 | 0.002336 | 0.002644 | 0.00414 |
| plastic_bottle_gallon | v0.3.4-def | 4118 | 70.0 | — | 5.163e-04 | 2.133e-04 | 0.001251 | 0.008605 | 0.02398 | 3.341e-04 | 2.064e-04 | 0.001059 | 0.001819 | 0.00542 |
| plastic_bottle_gallon | v0.3.4-sd | 5026 | 63.4 | — | 1.320e-04 | 1.025e-04 | 3.652e-04 | 4.957e-04 | 8.395e-04 | 1.320e-04 | 1.013e-04 | 3.687e-04 | 5.010e-04 | 9.438e-04 |
| plastic_bottle_gallon | gltfpack | 4118 | 70.0 | — | 1.792e-04 | 1.324e-04 | 5.202e-04 | 7.226e-04 | 0.001144 | 1.798e-04 | 1.320e-04 | 5.200e-04 | 7.272e-04 | 0.00124 |
| plastic_bottle_gallon | pymeshlab | 4118 | 70.0 | — | 7.935e-05 | 5.101e-05 | 2.540e-04 | 4.504e-04 | 0.001073 | 7.898e-05 | 5.155e-05 | 2.530e-04 | 4.325e-04 | 9.794e-04 |
| plastic_bottle_gallon | AutoRemesher | 4112 | 70.0 | — | 6.703e-04 | 4.157e-04 | 0.002058 | 0.003041 | 0.006043 | 6.564e-04 | 4.069e-04 | 0.00201 | 0.00292 | 0.005832 |
| tea_set_01 | v0.3.4-def | 5998 | 85.1 | — | 0.006267 | 0.005131 | 0.01666 | 0.02176 | 0.02909 | 0.001309 | 0.001057 | 0.003537 | 0.004725 | 0.01478 |
| tea_set_01 | v0.3.4-sd | 12088 | 70.0 | — | 1.160e-04 | 8.962e-05 | 3.297e-04 | 4.634e-04 | 8.092e-04 | 1.144e-04 | 8.813e-05 | 3.205e-04 | 4.503e-04 | 7.876e-04 |
| tea_set_01 | gltfpack | 12088 | 70.0 | — | 1.001e-04 | 7.453e-05 | 2.872e-04 | 3.919e-04 | 6.218e-04 | 1.003e-04 | 7.512e-05 | 2.875e-04 | 3.886e-04 | 6.272e-04 |
| tea_set_01 | pymeshlab | 12088 | 70.0 | — | 4.116e-05 | 2.789e-05 | 1.287e-04 | 2.087e-04 | 5.477e-04 | 4.164e-05 | 2.787e-05 | 1.309e-04 | 2.126e-04 | 4.834e-04 |
| tea_set_01 | AutoRemesher | 12028 | 70.2 | — | 7.390e-04 | 2.739e-04 | 0.003659 | 0.007349 | 0.01537 | 3.717e-04 | 2.066e-04 | 0.001148 | 0.001752 | 0.006535 |
| khr_duck | v0.3.4-def | 3714 | 11.8 | — | 5.113e-04 | 4.451e-04 | 0.001192 | 0.001659 | 0.005159 | 5.005e-04 | 4.421e-04 | 0.001158 | 0.001549 | 0.003339 |
| khr_duck | v0.3.4-sd | 3568 | 15.3 | — | 1.512e-05 | 8.474e-18 | 1.058e-04 | 2.261e-04 | 9.587e-04 | 1.493e-05 | 8.191e-18 | 1.074e-04 | 2.176e-04 | 7.819e-04 |
| khr_duck | gltfpack | 1262 | 70.0 | — | 7.928e-04 | 5.344e-04 | 0.002419 | 0.003363 | 0.004736 | 7.937e-04 | 5.322e-04 | 0.002428 | 0.003404 | 0.005806 |
| khr_duck | pymeshlab | 1262 | 70.0 | — | 4.326e-04 | 3.250e-04 | 0.001217 | 0.001733 | 0.004076 | 4.279e-04 | 3.223e-04 | 0.00121 | 0.001711 | 0.003505 |
| khr_duck | AutoRemesher | 1274 | 69.8 | — | 0.002746 | 0.002316 | 0.006104 | 0.0166 | 0.04177 | 0.002427 | 0.002244 | 0.005509 | 0.008194 | 0.01528 |
| khr_barramundifish | v0.3.4-def | 1360 | 64.8 | — | 0.001296 | 6.827e-04 | 0.004233 | 0.01392 | 0.03353 | 8.177e-04 | 6.222e-04 | 0.002223 | 0.003726 | 0.01458 |
| khr_barramundifish | v0.3.4-sd | 2578 | 33.3 | — | 8.069e-05 | 3.273e-05 | 3.086e-04 | 4.383e-04 | 9.468e-04 | 8.066e-05 | 3.367e-05 | 3.080e-04 | 4.311e-04 | 6.798e-04 |
| khr_barramundifish | gltfpack | 1158 | 70.0 | — | 4.005e-04 | 2.896e-04 | 0.001164 | 0.00161 | 0.002687 | 3.983e-04 | 2.846e-04 | 0.001165 | 0.001651 | 0.002442 |
| khr_barramundifish | pymeshlab | 1158 | 70.0 | — | 2.468e-04 | 1.790e-04 | 6.987e-04 | 0.001052 | 0.009182 | 2.414e-04 | 1.781e-04 | 6.893e-04 | 0.001058 | 0.003322 |
| khr_barramundifish | AutoRemesher | 1166 | 69.8 | — | 0.003878 | 9.454e-04 | 0.02223 | 0.04125 | 0.05702 | 0.001035 | 7.946e-04 | 0.002859 | 0.005778 | 0.01056 |
| khr_iridescent_dish_olives | v0.3.4-def | 31606 | -29.3 | — | 0.005594 | 0.003178 | 0.01842 | 0.02384 | 0.03308 | 0.001228 | 7.885e-04 | 0.003364 | 0.007584 | 0.01212 |
| khr_iridescent_dish_olives | v0.3.4-sd | 20958 | 14.3 | — | 4.690e-05 | 3.930e-06 | 2.205e-04 | 3.997e-04 | 0.001309 | 4.444e-05 | 3.871e-06 | 2.099e-04 | 3.253e-04 | 0.001001 |
| khr_iridescent_dish_olives | gltfpack | 7334 | 70.0 | — | 4.906e-04 | 3.543e-04 | 0.001498 | 0.001952 | 0.003085 | 4.994e-04 | 3.074e-04 | 0.001659 | 0.001892 | 0.003291 |
| khr_iridescent_dish_olives | pymeshlab | 7334 | 70.0 | — | 1.818e-04 | 7.188e-05 | 7.022e-04 | 0.001121 | 0.002233 | 1.814e-04 | 6.976e-05 | 7.090e-04 | 0.001126 | 0.00235 |
| khr_iridescent_dish_olives | AutoRemesher | 7556 | 69.1 | — | 0.005193 | 0.001714 | 0.02859 | 0.04832 | 0.06041 | 0.001369 | 9.206e-04 | 0.004064 | 0.005902 | 0.01669 |
| khr_iridescence_abalone | v0.3.4-def | 5384 | 10.8 | — | 6.739e-04 | 4.581e-04 | 0.002104 | 0.004547 | 0.01034 | 5.886e-04 | 4.388e-04 | 0.00164 | 0.003079 | 0.01049 |
| khr_iridescence_abalone | v0.3.4-sd | 4950 | 18.0 | — | 2.874e-05 | 1.815e-17 | 1.671e-04 | 2.748e-04 | 0.006143 | 2.647e-05 | 1.815e-17 | 1.606e-04 | 2.610e-04 | 7.285e-04 |
| khr_iridescence_abalone | gltfpack | 1810 | 70.0 | — | 4.646e-04 | 3.282e-04 | 0.001375 | 0.001979 | 0.006132 | 4.661e-04 | 3.317e-04 | 0.001377 | 0.002005 | 0.004011 |
| khr_iridescence_abalone | pymeshlab | 1810 | 70.0 | — | 3.339e-04 | 2.478e-04 | 9.500e-04 | 0.001433 | 0.003073 | 3.356e-04 | 2.441e-04 | 9.613e-04 | 0.001438 | 0.004939 |
| khr_iridescence_abalone | AutoRemesher | 1846 | 69.4 | — | 0.001846 | 0.001195 | 0.005437 | 0.01529 | 0.03598 | 0.00145 | 0.00112 | 0.004029 | 0.006185 | 0.01736 |
| khr_clearcoat_wicker | GF1 | 1526 | 50.3 | — | 2.861e-04 | 2.242e-04 | 7.450e-04 | 9.950e-04 | 0.001547 | 2.860e-04 | 2.266e-04 | 7.389e-04 | 9.975e-04 | 0.001536 |
| khr_clearcoat_wicker | v0.3.4-def | 2578 | 16.1 | — | 4.966e-04 | 4.658e-04 | 9.541e-04 | 0.00123 | 0.001925 | 4.952e-04 | 4.666e-04 | 9.454e-04 | 0.001228 | 0.002021 |
| khr_clearcoat_wicker | v0.3.4-sd | 3040 | 1.0 | — | 7.146e-07 | 1.032e-17 | 5.846e-17 | 9.462e-17 | 2.283e-04 | 5.979e-07 | 1.032e-17 | 5.846e-17 | 9.462e-17 | 2.323e-04 |
| khr_clearcoat_wicker | gltfpack | 1526 | 50.3 | — | 4.970e-04 | 3.276e-04 | 0.001563 | 0.001941 | 0.002662 | 4.992e-04 | 3.281e-04 | 0.001573 | 0.001942 | 0.002328 |
| khr_clearcoat_wicker | pymeshlab | 1526 | 50.3 | — | 2.601e-04 | 2.154e-04 | 6.834e-04 | 8.926e-04 | 0.001247 | 2.608e-04 | 2.181e-04 | 6.832e-04 | 8.956e-04 | 0.001271 |
| khr_clearcoat_wicker | AutoRemesher | 1524 | 50.4 | — | 0.001383 | 0.001385 | 0.002083 | 0.00237 | 0.002845 | 0.001385 | 0.001389 | 0.002081 | 0.002354 | 0.002911 |
| neg_glass_broken_window | v0.3.4-def | 1484 | -50.4 | — | 0.001048 | 2.847e-04 | 0.005526 | 0.01023 | 0.01418 | 6.842e-04 | 2.439e-04 | 0.002439 | 0.007875 | 0.01296 |
| neg_glass_broken_window | v0.3.4-sd | 699 | 29.2 | — | 3.658e-06 | 1.012e-16 | 1.413e-06 | 9.618e-05 | 0.001157 | 3.798e-06 | 6.323e-17 | 1.452e-06 | 9.658e-05 | 0.001062 |
| neg_glass_broken_window | gltfpack | 296 | 70.0 | — | 2.891e-04 | 6.156e-06 | 0.001644 | 0.002329 | 0.00356 | 2.672e-04 | 6.156e-06 | 0.00156 | 0.002319 | 0.004078 |
| neg_glass_broken_window | pymeshlab | 296 | 70.0 | — | 4.668e-05 | 4.047e-16 | 5.936e-05 | 0.001483 | 0.008184 | 3.397e-05 | 4.982e-16 | 5.381e-05 | 0.001021 | 0.004106 |
| neg_glass_broken_window | AutoRemesher | 296 | 70.0 | — | 0.1231 | 0.1043 | 0.2868 | 0.3273 | 0.3432 | 0.002626 | 2.568e-09 | 0.01433 | 0.0188 | 0.02043 |
| neg_camera_01 | v0.3.4-def | 8324 | 69.2 | — | 0.003238 | 0.002349 | 0.009628 | 0.0141 | 0.02787 | 0.001652 | 0.001063 | 0.005556 | 0.01041 | 0.0149 |
| neg_camera_01 | v0.3.4-sd | 13233 | 51.0 | — | 9.308e-05 | 1.371e-05 | 3.530e-04 | 5.024e-04 | 0.001236 | 9.255e-05 | 1.295e-05 | 3.530e-04 | 4.714e-04 | 0.001473 |
| neg_camera_01 | gltfpack | 8097 | 70.0 | — | 2.128e-04 | 1.203e-04 | 6.762e-04 | 9.584e-04 | 0.001945 | 2.134e-04 | 1.250e-04 | 6.713e-04 | 9.425e-04 | 0.002191 |
| neg_camera_01 | pymeshlab | 8096 | 70.0 | — | 7.868e-05 | 1.329e-05 | 3.386e-04 | 6.314e-04 | 0.002119 | 8.201e-05 | 1.358e-05 | 3.390e-04 | 6.223e-04 | 0.003811 |
| neg_camera_01 | AutoRemesher | 8003 | 70.3 | — | 0.01226 | 0.001867 | 0.0917 | 0.1207 | 0.1301 | 0.00143 | 7.349e-04 | 0.006017 | 0.009713 | 0.01303 |
| neg_drill_press_01 | v0.3.4-def | 17556 | 70.0 | — | 0.005297 | 0.003107 | 0.01845 | 0.0283 | 0.04501 | 0.001577 | 8.798e-04 | 0.005873 | 0.01022 | 0.01443 |
| neg_drill_press_01 | v0.3.4-sd | 23747 | 59.4 | — | 6.549e-05 | 1.278e-06 | 3.171e-04 | 5.650e-04 | 0.001783 | 6.231e-05 | 1.213e-06 | 2.991e-04 | 5.104e-04 | 0.001819 |
| neg_drill_press_01 | gltfpack | 17554 | 70.0 | — | 1.274e-04 | 6.517e-05 | 4.198e-04 | 5.406e-04 | 0.001061 | 1.263e-04 | 6.419e-05 | 4.207e-04 | 5.359e-04 | 0.001829 |
| neg_drill_press_01 | pymeshlab | 17556 | 70.0 | — | 1.861e-05 | 3.570e-08 | 1.155e-04 | 3.179e-04 | 0.001709 | 3.424e-05 | 3.586e-08 | 1.223e-04 | 3.546e-04 | 0.008 |
| neg_drill_press_01 | AutoRemesher | 16707 | 71.5 | — | 0.00614 | 0.002091 | 0.02542 | 0.05878 | 0.1033 | 0.001215 | 4.297e-04 | 0.005043 | 0.01031 | 0.02135 |
| neg_traffic_cone | v0.3.4-def | 5052 | 70.7 | — | 0.002052 | 2.232e-05 | 0.01327 | 0.02502 | 0.03824 | 2.668e-04 | 2.232e-05 | 0.002139 | 0.004624 | 0.008997 |
| neg_traffic_cone | v0.3.4-sd | 5166 | 70.0 | — | 3.290e-06 | 2.414e-17 | 1.360e-05 | 7.981e-05 | 3.005e-04 | 3.302e-06 | 1.246e-17 | 1.367e-05 | 8.050e-05 | 3.174e-04 |
| neg_traffic_cone | gltfpack | 5166 | 70.0 | — | 5.429e-06 | 4.985e-17 | 3.654e-05 | 8.434e-05 | 2.678e-04 | 5.474e-06 | 1.246e-17 | 3.569e-05 | 8.823e-05 | 2.039e-04 |
| neg_traffic_cone | pymeshlab | 5166 | 70.0 | — | 4.028e-07 | 5.138e-17 | 2.156e-06 | 6.763e-06 | 8.125e-05 | 8.113e-07 | 1.246e-17 | 2.319e-06 | 9.599e-06 | 1.367e-04 |
| neg_traffic_cone | AutoRemesher | 5088 | 70.5 | — | 9.647e-04 | 7.373e-10 | 0.007176 | 0.0104 | 0.0205 | 4.234e-04 | 7.373e-10 | 0.003653 | 0.007042 | 0.02441 |

### Table 4c. Independent QA high-curvature/local/axis/volume per model and mode (source units unless noted)

| model | mode | goal (src units) | high P95 | high P95 norm | local P95 | local P95 norm | local worst bin (norm origin; n) | axis maxAbs | axis maxRel | axis / goal | volume | vol rel% / drift-per-area | geomPass |
| --- | --- | ---: | ---: | ---: | ---: | ---: | --- | ---: | ---: | ---: | --- | --- | --- |
| planter_pot_clay | GF1 | 9.247e-04 | 3.510e-04 | 8.066e-04 | 4.384e-04 | 0.001007 | (30,-10,-10; 115) | 7.580e-04 | 0.002877 | 0.82 | Y | -0.148% / -6.376e-06 | Y |
| planter_pot_clay | v0.3.4-def | 9.247e-04 | 9.428e-04 | 0.002166 | 0.001313 | 0.003017 | (-40,40,-40; 34) | 0.001203 | 0.005422 | 1.301 | Y | -0.25% / -1.079e-05 | n |
| planter_pot_clay | v0.3.4-sd | 9.247e-04 | 8.027e-05 | 1.845e-04 | 1.329e-04 | 3.053e-04 | (-10,-40,-10; 114) | 5.551e-17 | 2.107e-16 | 6.003e-14 | Y | -6.219e-04% / -2.685e-08 | Y |
| planter_pot_clay | gltfpack | 9.247e-04 | 1.111e-05 | 2.553e-05 | 9.355e-05 | 2.150e-04 | (20,-20,0; 72) | 3.442e-06 | 1.551e-05 | 0.00372 | Y | 0.0109% / 4.707e-07 | Y |
| planter_pot_clay | pymeshlab | 9.247e-04 | 1.588e-05 | 3.648e-05 | 4.180e-05 | 9.604e-05 | (-20,-40,0; 76) | 5.551e-17 | 2.107e-16 | 6.003e-14 | Y | 4.369e-04% / 1.886e-08 | Y |
| planter_pot_clay | AutoRemesher | 9.247e-04 | 0.001827 | 0.004198 | 0.001902 | 0.00437 | (10,-40,10; 103) | 0.003188 | 0.01198 | 3.447 | Y | -0.77% / -3.324e-05 | n |
| brass_pot_01 | v0.3.4-def | 9.620e-04 | 0.001657 | 0.003207 | 0.002957 | 0.005724 | (40,20,10; 36) | 9.599e-04 | 0.003179 | 0.998 | N/A | N/A | n |
| brass_pot_01 | v0.3.4-sd | 9.620e-04 | 1.296e-04 | 2.508e-04 | 2.075e-04 | 4.016e-04 | (-10,-50,-40; 72) | 9.504e-05 | 3.267e-04 | 0.0988 | N/A | N/A | n |
| brass_pot_01 | gltfpack | 9.620e-04 | 0.001109 | 0.002147 | 0.002105 | 0.004076 | (10,-50,-50; 41) | 0.002444 | 0.0081 | 2.540 | N/A | N/A | n |
| brass_pot_01 | pymeshlab | 9.620e-04 | 8.701e-04 | 0.001684 | 0.001989 | 0.003851 | (-10,40,0; 34) | 0.001307 | 0.004329 | 1.359 | N/A | N/A | n |
| brass_pot_01 | AutoRemesher | 9.620e-04 | 0.0137 | 0.02653 | 0.04369 | 0.08459 | (10,20,-40; 86) | 0.01215 | 0.04024 | 12.629 | N/A | N/A | n |
| brass_pot_02 | v0.3.4-def | 0.001066 | 0.00319 | 0.006544 | 0.004427 | 0.009081 | (-10,0,-50; 22) | 0.002862 | 0.01166 | 2.685 | N/A | N/A | n |
| brass_pot_02 | v0.3.4-sd | 0.001066 | 1.138e-04 | 2.335e-04 | 3.584e-04 | 7.353e-04 | (-10,-20,30; 194) | 7.603e-05 | 2.073e-04 | 0.0713 | N/A | N/A | n |
| brass_pot_02 | gltfpack | 0.001066 | 6.656e-04 | 0.001366 | 0.001262 | 0.002589 | (40,0,0; 80) | 6.029e-04 | 0.002039 | 0.566 | N/A | N/A | n |
| brass_pot_02 | pymeshlab | 0.001066 | 7.270e-04 | 0.001491 | 0.001047 | 0.002147 | (40,0,-10; 80) | 2.860e-04 | 7.799e-04 | 0.268 | N/A | N/A | n |
| brass_pot_02 | AutoRemesher | 0.001066 | 0.01789 | 0.0367 | 0.03748 | 0.07689 | (40,0,0; 80) | 0.05612 | 0.1531 | 52.638 | N/A | N/A | n |
| jug_01 | GF1 | 9.292e-04 | 4.157e-04 | 0.001079 | 6.347e-04 | 0.001647 | (30,10,-20; 50) | 6.171e-04 | 0.002241 | 0.664 | Y | -0.254% / -5.554e-06 | Y |
| jug_01 | v0.3.4-def | 9.292e-04 | 0.001568 | 0.00407 | 0.001997 | 0.005181 | (-30,30,-10; 84) | 0.001839 | 0.01097 | 1.979 | Y | -3.410% / -7.453e-05 | n |
| jug_01 | v0.3.4-sd | 9.292e-04 | 8.858e-05 | 2.298e-04 | 1.145e-04 | 2.970e-04 | (-20,10,-20; 198) | 2.776e-17 | 1.657e-16 | 2.987e-14 | Y | 0.128% / 2.801e-06 | Y |
| jug_01 | gltfpack | 9.292e-04 | 3.244e-04 | 8.418e-04 | 8.486e-04 | 0.002202 | (30,30,-20; 86) | 3.501e-04 | 0.001272 | 0.377 | Y | 0.781% / 1.708e-05 | Y |
| jug_01 | pymeshlab | 9.292e-04 | 2.555e-04 | 6.629e-04 | 4.336e-04 | 0.001125 | (-40,10,-10; 55) | 3.869e-04 | 0.002309 | 0.416 | Y | 0.0829% / 1.812e-06 | Y |
| jug_01 | AutoRemesher | 9.292e-04 | 0.00428 | 0.01111 | 0.01323 | 0.03434 | (40,30,-10; 162) | 0.01187 | 0.04312 | 12.775 | N/A | N/A | n |
| wooden_bowl_01 | v0.3.4-def | 9.133e-04 | 0.001446 | 0.003215 | 0.002548 | 0.005663 | (20,-10,-30; 202) | 0.001072 | 0.01144 | 1.174 | Y | -0.425% / -4.704e-05 | n |
| wooden_bowl_01 | v0.3.4-sd | 9.133e-04 | 1.059e-04 | 2.355e-04 | 2.139e-04 | 4.756e-04 | (-10,-10,-20; 124) | 1.472e-05 | 1.572e-04 | 0.0161 | Y | -0.0189% / -2.093e-06 | n |
| wooden_bowl_01 | gltfpack | 9.133e-04 | 3.176e-04 | 7.061e-04 | 6.310e-04 | 0.001403 | (-20,-10,40; 108) | 1.367e-04 | 4.368e-04 | 0.15 | Y | -0.104% / -1.149e-05 | n |
| wooden_bowl_01 | pymeshlab | 9.133e-04 | 3.211e-04 | 7.137e-04 | 3.593e-04 | 7.987e-04 | (40,0,10; 183) | 2.153e-04 | 0.001277 | 0.236 | Y | -0.0162% / -1.793e-06 | n |
| wooden_bowl_01 | AutoRemesher | 9.133e-04 | 0.002419 | 0.005377 | 0.003465 | 0.007703 | (40,0,-30; 56) | 0.001225 | 0.005755 | 1.341 | Y | -0.688% / -7.614e-05 | n |
| wooden_bowl_02 | GF1 | 4.266e-04 | 2.636e-04 | 0.001354 | 3.744e-04 | 0.001922 | (30,-30,0; 33) | 1.209e-04 | 0.001653 | 0.283 | Y | -0.338% / -1.050e-05 | Y |
| wooden_bowl_02 | v0.3.4-def | 4.266e-04 | 4.747e-04 | 0.002437 | 4.816e-04 | 0.002472 | (-20,10,-50; 26) | 2.645e-04 | 0.002023 | 0.62 | Y | -0.421% / -1.305e-05 | n |
| wooden_bowl_02 | v0.3.4-sd | 4.266e-04 | 1.393e-17 | 7.152e-17 | 8.251e-05 | 4.236e-04 | (-10,0,40; 170) | 0 | 0 | 0 | Y | -0.0239% / -7.410e-07 | Y |
| wooden_bowl_02 | gltfpack | 4.266e-04 | 2.941e-04 | 0.00151 | 6.070e-04 | 0.003116 | (-40,-10,20; 157) | 2.801e-04 | 0.002249 | 0.657 | Y | -0.743% / -2.304e-05 | n |
| wooden_bowl_02 | pymeshlab | 4.266e-04 | 2.782e-04 | 0.001428 | 3.850e-04 | 0.001977 | (40,10,20; 68) | 3.655e-04 | 0.00368 | 0.857 | Y | -0.239% / -7.403e-06 | Y |
| wooden_bowl_02 | AutoRemesher | 4.266e-04 | 0.002533 | 0.01301 | 0.004243 | 0.02178 | (40,20,-10; 148) | 0.001428 | 0.01954 | 3.348 | N/A | N/A | n |
| antique_ceramic_vase_01 | GF1 | 0.001359 | 7.484e-04 | 0.001316 | 9.026e-04 | 0.001587 | (-10,-40,20; 75) | 3.945e-04 | 8.976e-04 | 0.29 | Y | -0.273% / -1.799e-05 | Y |
| antique_ceramic_vase_01 | v0.3.4-def | 0.001359 | 0.001567 | 0.002756 | 0.001843 | 0.003241 | (-30,40,-10; 43) | 0.001258 | 0.00333 | 0.926 | Y | -0.455% / -2.995e-05 | n |
| antique_ceramic_vase_01 | v0.3.4-sd | 0.001359 | 1.890e-04 | 3.323e-04 | 2.383e-04 | 4.192e-04 | (10,-50,0; 222) | 2.981e-08 | 6.782e-08 | 2.193e-05 | Y | -0.0146% / -9.631e-07 | Y |
| antique_ceramic_vase_01 | gltfpack | 0.001359 | 8.029e-04 | 0.001412 | 0.001185 | 0.002084 | (20,0,-20; 141) | 9.295e-05 | 3.645e-04 | 0.0684 | Y | -1.492% / -9.815e-05 | Y |
| antique_ceramic_vase_01 | pymeshlab | 0.001359 | 5.729e-04 | 0.001008 | 5.692e-04 | 0.001001 | (20,-40,-10; 77) | 4.586e-04 | 0.001043 | 0.337 | Y | -0.42% / -2.763e-05 | Y |
| antique_ceramic_vase_01 | AutoRemesher | 0.001359 | 0.001934 | 0.003401 | 0.0023 | 0.004045 | (20,40,-10; 45) | 0.001334 | 0.005231 | 0.981 | Y | -1.048% / -6.895e-05 | n |
| brass_goblets | v0.3.4-def | 0.001545 | 0.01266 | 0.02084 | 0.01913 | 0.0315 | (10,-30,10; 122) | 0.008838 | 0.03233 | 5.722 | N/A | N/A | n |
| brass_goblets | v0.3.4-sd | 0.001545 | 1.365e-04 | 2.247e-04 | 2.446e-04 | 4.027e-04 | (-10,-20,20; 21) | 0 | 0 | 0 | N/A | N/A | n |
| brass_goblets | gltfpack | 0.001545 | 0.001316 | 0.002167 | 0.001646 | 0.002711 | (40,-30,-30; 139) | 7.523e-04 | 0.002528 | 0.487 | N/A | N/A | n |
| brass_goblets | pymeshlab | 0.001545 | 0.001118 | 0.00184 | 0.001391 | 0.002291 | (0,-10,10; 68) | 4.831e-04 | 0.001066 | 0.313 | N/A | N/A | n |
| brass_goblets | AutoRemesher | 0.001545 | 0.02456 | 0.04043 | 0.0299 | 0.04923 | (-40,-30,-40; 73) | 0.008108 | 0.02966 | 5.249 | N/A | N/A | n |
| ceramic_vase_01 | GF1 | 0.001472 | 6.418e-04 | 0.001302 | 7.791e-04 | 0.00158 | (0,40,10; 97) | 2.558e-04 | 9.739e-04 | 0.174 | Y | -0.13% / -3.616e-06 | Y |
| ceramic_vase_01 | v0.3.4-def | 0.001472 | 0.002128 | 0.004315 | 0.003597 | 0.007294 | (10,40,-10; 61) | 0.001278 | 0.006276 | 0.868 | Y | -5.287% / -1.469e-04 | n |
| ceramic_vase_01 | v0.3.4-sd | 0.001472 | 1.724e-04 | 3.495e-04 | 2.937e-04 | 5.957e-04 | (-10,-50,0; 234) | 1.079e-05 | 2.695e-05 | 0.00733 | Y | -0.211% / -5.858e-06 | Y |
| ceramic_vase_01 | gltfpack | 0.001472 | 6.115e-04 | 0.00124 | 8.248e-04 | 0.001673 | (0,20,-10; 216) | 0.001071 | 0.00526 | 0.728 | Y | 0.264% / 7.346e-06 | Y |
| ceramic_vase_01 | pymeshlab | 0.001472 | 4.032e-04 | 8.177e-04 | 5.420e-04 | 0.001099 | (-20,40,-10; 59) | 4.879e-04 | 0.001219 | 0.331 | Y | -0.0575% / -1.597e-06 | Y |
| ceramic_vase_01 | AutoRemesher | 0.001472 | 0.001159 | 0.00235 | 0.001996 | 0.004049 | (-10,40,10; 95) | 0.002179 | 0.0107 | 1.480 | Y | -1.394% / -3.874e-05 | n |
| plastic_bottle_gallon | v0.3.4-def | 9.142e-04 | 0.002209 | 0.006404 | 0.007103 | 0.02059 | (10,40,0; 358) | 3.687e-04 | 0.002918 | 0.403 | N/A | N/A | n |
| plastic_bottle_gallon | v0.3.4-sd | 9.142e-04 | 9.943e-05 | 2.883e-04 | 2.102e-04 | 6.095e-04 | (30,-10,0; 69) | 7.406e-05 | 3.572e-04 | 0.081 | Y | -0.0947% / -2.371e-05 | Y |
| plastic_bottle_gallon | gltfpack | 9.142e-04 | 1.428e-04 | 4.141e-04 | 3.522e-04 | 0.001021 | (-30,-30,-10; 95) | 2.301e-04 | 0.001821 | 0.252 | Y | -0.14% / -3.504e-05 | Y |
| plastic_bottle_gallon | pymeshlab | 9.142e-04 | 1.554e-04 | 4.504e-04 | 2.151e-04 | 6.235e-04 | (10,40,-10; 302) | 8.752e-05 | 6.927e-04 | 0.0957 | Y | -0.0229% / -5.741e-06 | Y |
| plastic_bottle_gallon | AutoRemesher | 9.142e-04 | 0.001064 | 0.003086 | 0.001888 | 0.005474 | (-20,0,10; 55) | 6.541e-04 | 0.005176 | 0.715 | Y | -0.706% / -1.766e-04 | n |
| tea_set_01 | v0.3.4-def | 0.003329 | 0.01857 | 0.01767 | 0.02609 | 0.02482 | (20,-10,10; 24) | 0.02437 | 0.05037 | 7.321 | N/A | N/A | n |
| tea_set_01 | v0.3.4-sd | 0.003329 | 4.389e-04 | 4.175e-04 | 4.473e-04 | 4.255e-04 | (-50,-10,20; 138) | 5.444e-04 | 0.001125 | 0.163 | N/A | N/A | n |
| tea_set_01 | gltfpack | 0.003329 | 3.008e-04 | 2.862e-04 | 4.413e-04 | 4.198e-04 | (-10,-10,-30; 231) | 4.274e-05 | 6.116e-05 | 0.0128 | N/A | N/A | n |
| tea_set_01 | pymeshlab | 0.003329 | 2.431e-04 | 2.313e-04 | 2.255e-04 | 2.145e-04 | (-20,0,10; 105) | 2.666e-04 | 0.001616 | 0.0801 | N/A | N/A | n |
| tea_set_01 | AutoRemesher | 0.003329 | 0.00781 | 0.00743 | 0.009191 | 0.008743 | (-20,-10,10; 1226) | 0.01575 | 0.09546 | 4.731 | N/A | N/A | n |
| khr_duck | v0.3.4-def | 0.005742 | 0.005109 | 0.002013 | 0.006697 | 0.002639 | (30,10,-20; 195) | 0.004934 | 0.002982 | 0.859 | Y | -0.59% / -0.001 | n |
| khr_duck | v0.3.4-sd | 0.005742 | 1.310e-04 | 5.162e-05 | 0.00131 | 5.163e-04 | (-10,-10,0; 85) | 0 | 0 | 0 | Y | 3.842e-04% / 6.542e-07 | n |
| khr_duck | gltfpack | 0.005742 | 0.004743 | 0.001869 | 0.01027 | 0.004047 | (-10,-30,30; 104) | 0.005306 | 0.004604 | 0.924 | Y | -0.719% / -0.00122 | n |
| khr_duck | pymeshlab | 0.005742 | 0.004958 | 0.001954 | 0.007577 | 0.002986 | (40,20,0; 35) | 0.002862 | 0.00173 | 0.499 | N/A | N/A | n |
| khr_duck | AutoRemesher | 0.005742 | 0.07027 | 0.02769 | 0.1054 | 0.04153 | (40,10,-20; 99) | 0.03573 | 0.02159 | 6.222 | N/A | N/A | n |
| khr_barramundifish | v0.3.4-def | 0.001837 | 0.006422 | 0.008934 | 0.01914 | 0.02662 | (-10,-20,10; 627) | 0.006218 | 0.02261 | 3.386 | N/A | N/A | n |
| khr_barramundifish | v0.3.4-sd | 0.001837 | 2.088e-04 | 2.904e-04 | 3.755e-04 | 5.223e-04 | (-10,-10,0; 432) | 1.110e-16 | 1.942e-16 | 6.045e-14 | N/A | N/A | n |
| khr_barramundifish | gltfpack | 0.001837 | 8.126e-04 | 0.00113 | 0.001211 | 0.001685 | (0,-10,-10; 437) | 6.835e-04 | 0.004783 | 0.372 | N/A | N/A | n |
| khr_barramundifish | pymeshlab | 0.001837 | 7.463e-04 | 0.001038 | 0.001027 | 0.001428 | (-10,0,-30; 326) | 0.006161 | 0.02143 | 3.355 | N/A | N/A | n |
| khr_barramundifish | AutoRemesher | 0.001837 | 0.03373 | 0.04692 | 0.03656 | 0.05086 | (-10,-30,-30; 31) | 0.06297 | 0.219 | 34.290 | N/A | N/A | n |
| khr_iridescent_dish_olives | v0.3.4-def | 0.001344 | 0.005141 | 0.007245 | 0.02142 | 0.03019 | (-10,-30,40; 154) | 0.004201 | 0.01472 | 3.126 | N/A | N/A | n |
| khr_iridescent_dish_olives | v0.3.4-sd | 0.001344 | 2.950e-04 | 4.157e-04 | 5.165e-04 | 7.280e-04 | (-40,-40,-10; 39) | 1.955e-04 | 6.848e-04 | 0.145 | N/A | N/A | n |
| khr_iridescent_dish_olives | gltfpack | 0.001344 | 9.309e-04 | 0.001312 | 0.001578 | 0.002225 | (30,-30,30; 87) | 7.071e-04 | 0.002477 | 0.526 | N/A | N/A | n |
| khr_iridescent_dish_olives | pymeshlab | 0.001344 | 6.050e-04 | 8.527e-04 | 0.001233 | 0.001737 | (-20,20,-20; 33) | 2.667e-04 | 6.603e-04 | 0.198 | N/A | N/A | n |
| khr_iridescent_dish_olives | AutoRemesher | 0.001344 | 0.02776 | 0.03913 | 0.03995 | 0.0563 | (-20,-30,40; 121) | 0.05069 | 0.1104 | 37.722 | N/A | N/A | n |
| khr_iridescence_abalone | v0.3.4-def | 7.776e-04 | 0.001711 | 0.005325 | 0.002345 | 0.007299 | (30,10,-20; 34) | 0.001243 | 0.007987 | 1.598 | N/A | N/A | n |
| khr_iridescence_abalone | v0.3.4-sd | 7.776e-04 | 3.111e-05 | 9.684e-05 | 1.728e-04 | 5.380e-04 | (10,20,-30; 129) | 5.551e-17 | 3.505e-16 | 7.138e-14 | Y | 0.0158% / 3.673e-07 | n |
| khr_iridescence_abalone | gltfpack | 7.776e-04 | 4.075e-04 | 0.001269 | 8.443e-04 | 0.002628 | (0,-20,-20; 119) | 1.964e-04 | 8.463e-04 | 0.253 | Y | 0.542% / 1.262e-05 | n |
| khr_iridescence_abalone | pymeshlab | 7.776e-04 | 4.636e-04 | 0.001443 | 5.893e-04 | 0.001834 | (-10,-40,10; 200) | 3.334e-04 | 0.001436 | 0.429 | N/A | N/A | n |
| khr_iridescence_abalone | AutoRemesher | 7.776e-04 | 0.00684 | 0.02129 | 0.01056 | 0.03286 | (30,10,-20; 34) | 0.003848 | 0.01846 | 4.948 | N/A | N/A | n |
| khr_clearcoat_wicker | GF1 | 0.00277 | 9.587e-04 | 5.571e-04 | 0.002198 | 0.001277 | (40,-10,0; 84) | 0.001748 | 0.001783 | 0.631 | Y | -0.227% / -3.737e-04 | Y |
| khr_clearcoat_wicker | v0.3.4-def | 0.00277 | 0.0016 | 9.295e-04 | 0.002773 | 0.001611 | (-30,30,-10; 20) | 0.003303 | 0.003302 | 1.192 | Y | -0.516% / -8.509e-04 | n |
| khr_clearcoat_wicker | v0.3.4-sd | 0.00277 | 7.538e-17 | 4.380e-17 | 1.862e-04 | 1.082e-04 | (-30,20,-40; 106) | 2.220e-16 | 2.265e-16 | 8.015e-14 | Y | -6.816e-04% / -1.124e-06 | Y |
| khr_clearcoat_wicker | gltfpack | 0.00277 | 2.086e-05 | 1.212e-05 | 0.003836 | 0.002229 | (20,30,-30; 100) | 8.762e-06 | 8.938e-06 | 0.00316 | Y | -0.514% / -8.476e-04 | n |
| khr_clearcoat_wicker | pymeshlab | 0.00277 | 7.538e-17 | 4.380e-17 | 0.00182 | 0.001057 | (-40,-30,20; 99) | 2.220e-16 | 2.265e-16 | 8.015e-14 | Y | -0.162% / -2.678e-04 | Y |
| khr_clearcoat_wicker | AutoRemesher | 0.00277 | 0.00353 | 0.002051 | 0.004558 | 0.002649 | (-40,-10,30; 112) | 0.006366 | 0.006365 | 2.298 | Y | -1.436% / -0.00237 | n |
| neg_glass_broken_window | v0.3.4-def | 0.001973 | 0.008551 | 0.01179 | 0.007887 | 0.01087 | (20,40,-10; 201) | 9.527e-04 | 0.02501 | 0.483 | N/A | N/A | n |
| neg_glass_broken_window | v0.3.4-sd | 0.001973 | 4.296e-14 | 5.921e-14 | 9.801e-05 | 1.351e-04 | (-40,40,0; 217) | 0 | 0 | 0 | N/A | N/A | n |
| neg_glass_broken_window | gltfpack | 0.001973 | 0.001428 | 0.001968 | 0.001927 | 0.002656 | (-50,-50,0; 259) | 9.209e-06 | 1.585e-04 | 0.00467 | N/A | N/A | n |
| neg_glass_broken_window | pymeshlab | 0.001973 | 5.361e-04 | 7.390e-04 | 0.002287 | 0.003153 | (0,40,0; 262) | 0.004772 | 0.00924 | 2.419 | N/A | N/A | n |
| neg_glass_broken_window | AutoRemesher | 0.001973 | 0.2175 | 0.2998 | 0.2458 | 0.3388 | (40,30,-10; 210) | 0.1712 | 0.3369 | 86.740 | N/A | N/A | n |
| neg_camera_01 | v0.3.4-def | 0.001044 | 0.003999 | 0.0115 | 0.008198 | 0.02358 | (-50,-20,-10; 77) | 0.002895 | 0.03719 | 2.773 | N/A | N/A | n |
| neg_camera_01 | v0.3.4-sd | 0.001044 | 9.686e-05 | 2.786e-04 | 2.790e-04 | 8.024e-04 | (-20,-20,-30; 157) | 4.053e-05 | 1.895e-04 | 0.0388 | N/A | N/A | n |
| neg_camera_01 | gltfpack | 0.001044 | 1.524e-04 | 4.384e-04 | 3.982e-04 | 0.001145 | (-40,-20,0; 58) | 2.520e-04 | 9.589e-04 | 0.241 | N/A | N/A | n |
| neg_camera_01 | pymeshlab | 0.001044 | 7.161e-05 | 2.060e-04 | 2.474e-04 | 7.116e-04 | (-20,0,-30; 381) | 8.125e-05 | 3.798e-04 | 0.0778 | N/A | N/A | n |
| neg_camera_01 | AutoRemesher | 0.001044 | 0.04058 | 0.1167 | 0.04452 | 0.128 | (0,-20,-50; 258) | 0.01784 | 0.06786 | 17.084 | N/A | N/A | n |
| neg_drill_press_01 | v0.3.4-def | 0.003262 | 0.01419 | 0.01246 | 0.04511 | 0.03962 | (0,-30,20; 192) | 0.01322 | 0.01467 | 4.053 | N/A | N/A | n |
| neg_drill_press_01 | v0.3.4-sd | 0.003262 | 5.272e-04 | 4.631e-04 | 8.129e-04 | 7.140e-04 | (-20,20,-30; 89) | 9.975e-04 | 0.002815 | 0.306 | N/A | N/A | n |
| neg_drill_press_01 | gltfpack | 0.003262 | 5.779e-04 | 5.076e-04 | 6.874e-04 | 6.038e-04 | (10,-30,20; 92) | 4.419e-04 | 7.381e-04 | 0.135 | N/A | N/A | n |
| neg_drill_press_01 | pymeshlab | 0.003262 | 4.052e-04 | 3.559e-04 | 6.043e-04 | 5.308e-04 | (0,-10,20; 74) | 3.646e-04 | 8.582e-04 | 0.112 | N/A | N/A | n |
| neg_drill_press_01 | AutoRemesher | 0.003262 | 0.02832 | 0.02487 | 0.09632 | 0.0846 | (10,30,10; 30) | 0.02309 | 0.04327 | 7.079 | N/A | N/A | n |
| neg_traffic_cone | v0.3.4-def | 0.009259 | 0.07251 | 0.02136 | 0.1204 | 0.03546 | (10,-10,-10; 513) | 0.04882 | 0.04135 | 5.273 | N/A | N/A | n |
| neg_traffic_cone | v0.3.4-sd | 0.009259 | 4.440e-04 | 1.308e-04 | 3.778e-04 | 1.113e-04 | (10,-10,0; 473) | 0 | 0 | 0 | N/A | N/A | n |
| neg_traffic_cone | gltfpack | 0.009259 | 3.164e-04 | 9.321e-05 | 4.526e-04 | 1.333e-04 | (0,0,-10; 26) | 7.254e-05 | 1.397e-04 | 0.00783 | N/A | N/A | n |
| neg_traffic_cone | pymeshlab | 0.009259 | 4.138e-05 | 1.219e-05 | 3.100e-05 | 9.133e-06 | (-30,-10,0; 20) | 1.537e-04 | 2.959e-04 | 0.0166 | N/A | N/A | n |
| neg_traffic_cone | AutoRemesher | 0.009259 | 0.03734 | 0.011 | 0.05372 | 0.01582 | (-20,0,0; 236) | 0.03396 | 0.06539 | 3.668 | N/A | N/A | n |


## Cross-machine replay artifacts

Three tiny deterministic `chart-feedback` procedural fixtures (generator `research/holdouts/chart-feedback/fixtures/main.go`, commit `7e469236b552122bcbb7dd2c964bfbfbe053c7d3`, command `go run ./research/holdouts/chart-feedback/fixtures <dir>`) were generated and packed with `deshimator-gf1 pack -geometry-first ... -relative-goal .00277 -target T -detail 25000`; recipes are committed in `research/holdouts/gf1-qualification/replay/` (Linux host `Linux benchmark host`, `Linux x86_64`, `go version go1.26.8 linux/amd64`). Each recipe is self-contained for `unpack -in <recipe.dsh.gz> -out replay.stl`; the full commands, fixture SHA-256s, recipe bytes/hashes and replay STL hashes are in `replay/manifest.json`.

| fixture | target | fixture tris | recipe B | recipe SHA-256 | replay STL SHA-256 | archived arm64 recipe match | archived arm64 STL match | input SHA match |
| --- | ---: | ---: | ---: | --- | --- | --- | --- | --- |
| eccentric-draft | 460 | 1536 | 456 | `47ee4bcbf479f2e0416cac55622eafe00028c960167c18deee8a5c0d9649d957` | `3b0b063ce64f1cb43e40968e6bcb1d5abba9a58072630828d910ffe25ee17610` | n | n | n |
| skew-foil | 4 | 12 | 455 | `fc4928f3a5e85a6a8c79066d5f616f8927b748b2105bc3400db6569572388adc` | `d7869636d9535ceae4391b29cd8ad4b784b6077cb3e12d6bfde07f332f29daef` | n | Y | n |
| offset-cavity | 7 | 24 | 609 | `e5e217fae237047165d2b9e7b58633e355782137c94e34c0b7087da803a1f4ab` | `4d1b34af9997dc1f28de28acfe06a5b70c5fc8ce09dd1c1dfdfa42dc2f2b98b5` | n | Y | n |

Existing Mac GF1 hashes: `grep`/inspection found archived GF1 `InputSHA/RecipeSHA/STLSHA` rows in `research/holdouts/chart-feedback/independent.jsonl` and `frozen.jsonl`. `chart-feedback/REPORT.md` documents the principal run/timing on macOS arm64 M3 Go 1.27.4, but those JSONL rows do not encode OS/architecture and `ROOT-AUDIT.md` states cross-architecture GF1 replay remains unverified; no separate Mac-labeled hash file exists. This Linux Go 1.26.8 run regenerated the three fixtures with different fixture-JSON SHA-256s than the archived `InputSHA` values (all 3 differ), so recipe hashes differ 3/3 (and recipe byte sizes differ); unpacked STL hashes match archived values for **2/3** (`skew-foil`, `offset-cavity`) and differ for `eccentric-draft`. This is consistent with documented architecture/toolchain/transcendental sensitivity and does **not** establish cross-architecture equality. Root/Justin can replay the committed recipes on Mac with the same GF1 code and compare the recipe and replay-STL SHA-256 values above.

## Raw artifacts, dependencies and limits

- **Raw results location:** `<QA_ROOT>` is mounted read-only in this session (`fuse.mergerfs ro`), so the requested `<QA_ROOT>/runs/gf1-qualify/<commit>/` path could not be written. All raw artifacts are on the Linux benchmark host at `<WORKTREE>/.bench-tmp/gf1-qualify/7e46923/` (base code commit `7e46923`, gitignored, not committed): `config.json`, `results.json` (~5.2 MB), `results.jsonl`, `models/<id>/{gf1,gf1/rerun,v034-default,v034-source-detail,baselines/*}/` with every emitted STL, `.dsh.gz` recipe, report/refused JSON, logs, `/usr/bin/time -v` files and per-output QA JSON. The public archive contains aggregate statistics and tables only. Detailed per-model intermediate files and config remain private on the benchmark host.
- **Dependencies/licences:** Go 1.26.8 standard library for GF1/QA; repository solver primitives (no solver edits); public Deshimator v0.3.4 Linux amd64 release asset (SHA-256 verified against `SHA256SUMS.txt`); meshoptimizer gltfpack v1.3 (MIT); trimesh 5.2.6 (MIT), numpy 2.4.6 (BSD), uv 0.12.23/Python 3.11.15; pymeshlab 2025.7.post1 (GPL-3.0, external baseline process only) with Ubuntu `libopengl0 1.7.0-3` (libglvnd) extracted for Qt plugins; AutoRemesher 1.2.0 Linux AppImage (GPL-3.0, external baseline only, GUI AppImage run under Xvfb). No source-repair mode was called or evaluated.
- **Limits:** QA is sampled (25k/12.5k area probes, deterministic Halton) rather than exact Hausdorff; crossing/contact checks use proper triangle-triangle segment crossings and can miss grazing/coplanar overlap; volume is conditional on closed/wound/non-intersecting inputs/outputs; `SourceFree` is asserted from the GF1 format inspection (magic/plan; no source triangle coordinates), not a proof of information content; target rule, detail 25000 and relative goal .00277 were fixed; the cohort is small (20), has no human scans/weapons, and its manifest basic topology checks do not include crossings. GF1 remains experimental and is recommended only as a clearly labeled research opt-in.

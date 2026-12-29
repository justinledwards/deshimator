# Research commit 69fc1bb — independent opt-in matrix (20 models × 2 goals)

- Repo github.com/justinledwards/deshimator, origin/research `69fc1bb7514db14336afeb0a387e3bbd4d7ec492` (detached checkout in `isolated research checkout`; main untouched).
- Binary `./bin/deshimator-69fc1bb`.
- Protocol identical to the 4f85703 opt-in rows: 20 inputs (same 9 synthetic + 11 CC0, verified SHA256), target = min(30000, round(0.30×N)), two relative goals .00277 / .0003615, `-auto-structural -boundary-trim -attempts 3 -detail 25000`. 40 runs.
- Outputs: `runs/69fc1bb/{g00277,g0003615}/optin/<id>/` (report.json, stl, dsh.gz, replay.stl, stdout.txt, command.json), `runs/69fc1bb/run.log`, `runs/69fc1bb/run_index.json`; `evaluations/69fc1bb/summary.json` + per-run JSON; `comparison_4f85703_vs_69fc1bb.txt`.

## Results (opt-in, 40 runs)

All 40 exit 0, report exists, no timeout; **replay 40/40 byte-identical**.

| goal | geom | target | accepted | dims pass | volume pass | modes | wall sum (20 runs) |
|---|---:|---:|---:|---:|---:|---|---:|
| g00277 | 5/20 | 7/20 | 1/20 | 6/20 | 9/9 | extrusion 4, stepped 1, curve-field 15 | 41.7 s |
| g0003615 | 5/20 | 7/20 | 1/20 | 5/20 | 8/9 | extrusion 4, stepped 1, curve-field 15 | 41.6 s |

4f85703 opt-in comparison: geom 4/20 → 5/20, accepted 1/20 → 1/20, dims 5→6 (g00277) / 4→5 (tight), volume 8/8→9/9 and 7/8→8/9. Wall 37.1→41.7 s (+12.4%) and 36.9→41.6 s (+12.7%) per 20 runs; report ElapsedMS sums 65.2 s (4f) vs 62.7 s (69) over 40 runs (mean 1.63→1.57 s).

### Only change vs 4f85703: syn_small_protrusion (both goals)

4f85703: curve-field, geom=false, 68→694 tris. 69fc1bb: `Mode=analytic-stepped`, geom=true, target-met=false (28 tris vs target 20, i.e. 41% of input, above the 30% cap), accepted=false; dims MaxError 0 vs goal 0.1425; volume 0.0000% (passed); output closed manifold 1 component Euler 2; recipe 236 B; 60 ms; replay exact. Warning: "Verified stepped prismatic construction preserves geometry but exceeds the requested triangle budget." All other 19 inputs are numerically identical to 4f85703 in mode, tri count, dims error and acceptance (byte-level report comparison not needed). Sweeps and revolution did not fire on any of these 20 models.

### False-positive family selection

None observed. Structural selections: analytic-extrusion ×4 (syn_exact_box, syn_thin_sheet, syn_annular_bore, simple-gear-wheel) and analytic-stepped ×1 (syn_small_protrusion), at both goals. All 5 selections passed GeometryPassed/dims/volume/topology; the stepped one is a genuine stepped solid (cube+small step). Only simple-gear-wheel meets the strict triangle budget → Accepted 1/20 at both goals (3072→676 at .00277, 3072→768 at .0003615, dims err 0.0000). The other 4 geometry-passing selections fail only TargetMet.

## Remaining failures (15 inputs at both goals, unchanged from 4f85703)

Taxonomy from report warnings:
- **Invalid/defective source topology (7/15):** 3DBenchy, 3DBenchy_rot37_scale_trans ("source has invalid vertex fans/winding"), 3DTrenchy ("requires clean closed source"; 4 components), LowPoly_Trenchy ("source has surface intersections"; 3 comps), bananas and bananas_rot37_scale_trans ("surface intersections"; 9 comps), utah-teapot-solid ("surface intersections"). All structural families reject before geometry.
- **Clean single-shell but freeform/mixed feature (7/15):** ceramic-pot, ceramic-pot_rot37_scale_trans, rubber-duck-toy, carved-wooden-elephant (revolution: "multiple meridian profiles are not supported"; extrusion/stepped reject non-orthogonal walls), croissant and food-apple-01 (revolution held-out residual 9.59 / 9.76 vs tol 0.285), syn_small_cavity (stepped: "adjacent stepped profiles are not strictly nested"; revolution residual 21.86).
- **Multi-component/disconnected (1/15):** syn_disconnected_solids — 3 valid closed components; all families require a single closed shell ("stepped prismatic requires a single closed shell; enclosed cavity or disconnected solid declined", "revolution requires a clean single-component closed source"; sweep not a disk-sweep solid).

Component accounting in the 15 failing curve-field outputs (my count vs input): output topologies are wrong in 11/15: 3DBenchy 1→2 comps, 3DBenchy_rot 1→3, 3DTrenchy 4→7, LowPoly 3→4, **bananas 9→8 (one component missing)**, bananas_rot 9→8 (missing), carved-wooden-elephant Euler −2→−3 (4 boundary edges), food-apple 1→2 (+1 NM, 6 boundary), syn_disconnected_solids 3→3 but Euler 6→−5 and 92 boundary edges, syn_small_cavity Euler 2→−9 and 288 boundary edges, utah-teapot 1→2. Clean topology but accuracy-only failure: ceramic-pot, ceramic-pot_rot, croissant, rubber-duck-toy (4/15).

So of the remaining 15: **7/15 are mixed/freeform geometry on valid shells** and **7/15 fail because the input is not a clean closed manifold** (three of those and the disconnected case are multi-component, which no structural family accepts); only 1 of them (bananas, both goals) actually loses a component in the output. Multi-component restriction blocks 4/15 inputs from every structural family (syn_disconnected_solids, bananas, bananas_rot, 3DTrenchy, LowPoly include comps).

## Paths

- Raw: `./runs/69fc1bb/` (37 MB; per-run command.json has exact argv + hashes)
- Eval: `./evaluations/69fc1bb/summary.json` (+ per-run JSON)
- Comparison: `./comparison_4f85703_vs_69fc1bb.txt`
- Report: `./REPORT-69fc1bb.md`

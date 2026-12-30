#!/usr/bin/env python3
"""Build research/holdouts/gf1-qualification/README.md from measured summary files."""
import argparse, json, math, pathlib, statistics

def fmt(x, digits=4):
    if x is None: return "—"
    if isinstance(x, bool): return "Y" if x else "n"
    if isinstance(x, int): return str(x)
    if isinstance(x, float) and math.isfinite(x):
        if x == 0: return "0"
        ax = abs(x)
        if ax >= 1000: return f"{x:.0f}"
        if ax >= 100: return f"{x:.1f}"
        if ax >= 1: return f"{x:.{min(digits,3)}f}"
        if ax >= 1e-3: return f"{x:.{digits}g}"
        return f"{x:.3e}"
    return str(x)

def mib(x): return None if x is None else x / 1048576.0

def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("--raw", default=".bench-tmp/gf1-qualify/7e46923")
    ap.add_argument("--summary", default=".bench-tmp/gf1-qualify/7e46923-summary")
    ap.add_argument("--out", default="research/holdouts/gf1-qualification/README.md")
    args = ap.parse_args()
    raw = pathlib.Path(args.raw); summ = pathlib.Path(args.summary)
    results = json.load(open(raw / "results.json"))
    models = results["models"]
    cfg = results["config"]
    agg = json.load(open(summ / "aggregates.json"))
    tables = (summ / "tables.md").read_text()
    replay = json.load(open("research/holdouts/gf1-qualification/replay/manifest.json"))
    replay_by = {it["name"]: it for it in replay["items"]}

    def qa_of(run):
        q = run.get("qa") if isinstance(run, dict) else None
        if isinstance(q, dict) and q.get("parsed") and isinstance(q.get("qa"), dict): return q["qa"]
        return None
    def rep_of(run):
        r = run.get("report") if isinstance(run, dict) else None
        return r if isinstance(r, dict) else None
    def w_of(run):
        if "pack" in run: return run["pack"].get("wall_s"), run["pack"].get("peak_rss_bytes")
        s = run.get("summary") or {}
        if isinstance(s.get("selected_run"), dict):
            return s["selected_run"].get("wall_s"), s["selected_run"].get("max_rss_bytes")
        return s.get("process_wall_s"), s.get("peak_rss_bytes")
    def stl_of(run):
        return (run.get("artifacts") or {}).get("stl", {}) if "artifacts" in run else run.get("out_stl", {})

    # ----- aggregates text/table -----
    mode_order = ["gf1", "v034_default", "v034_source_detail"]
    labels = {"gf1": "GF1 experimental `-geometry-first` (source-free)",
              "v034_default": "v0.3.4 default pack (source-free)",
              "v034_source_detail": "v0.3.4 `-source-detail` (source-derived, STL only)"}
    agg_lines = ["| mode | scope | emitted | exit 0 | exit 1/refused | exit 2 | report geomPass | QA geomPass | QA outputValid | Accepted | TargetMet | Reduced | BudgetDeferred |",
                 "| --- | --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |"]
    for mode in mode_order:
        for scope in ("all", "closed", "negative_open", "negative_dirty"):
            s = agg["modes"][mode].get(scope)
            if not s: continue
            agg_lines.append(f"| {labels[mode]} | {scope} ({s['n']}) | {s['emitted']} | {s['exit0']} | {s['exit1']} | {s['exit2']} | {s['report_geomPass']} | {s['qa_geomPass']} | {s['qa_outputValid']} | {s['accepted']} | {s['targetMet']} | {s['reduced']} | {s['budgetDeferred']} |")
    base_lines = ["| baseline | emitted/success | exact count | within stated ±2% (or 2 tris) delta | >2% delta | QA geomPass | QA outputValid | accepted/TargetMet/refused |",
                  "| --- | ---: | ---: | ---: | ---: | ---: | ---: | --- |"]
    for mode in ("baseline_gltfpack", "baseline_pymeshlab", "baseline_autoremesher"):
        n = 0; exact = 0; within = 0; over = 0; gp = 0; ov = 0
        for m in models:
            r = m.get("runs", {}).get(mode, {})
            s = r.get("summary") or {}
            if not s.get("success"): continue
            n += 1
            if s.get("count_delta_abs") == 0: exact += 1
            if r.get("within_stated_2pct_delta"): within += 1
            else: over += 1
            q = qa_of(r)
            if q and q.get("geometryPass"): gp += 1
            if q and q.get("outputValid"): ov += 1
        base_lines.append(f"| {mode.replace('baseline_','')} | {n} | {exact} | {within} | {over} | {gp} | {ov} | n/a (baselines have no Deshimator acceptance flags) |")
    # resource medians
    res_lines = ["| mode | n outputs | median pack/run wall s | max wall s | median peak RSS MiB | max peak RSS MiB | median STL B | median recipe B |",
                 "| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: |"]
    for mode in ["gf1", "v034_default", "v034_source_detail", "baseline_gltfpack", "baseline_pymeshlab", "baseline_autoremesher"]:
        ws = []; rss = []; stls = []; recs = []
        for m in models:
            r = m.get("runs", {}).get(mode, {})
            if not isinstance(r, dict) or not r: continue
            if (r.get("artifacts", {}).get("stl", {}).get("exists") if "artifacts" in r else r.get("out_stl", {}).get("exists")) is False:
                continue
            w, rs = w_of(r); ws.append(w); rss.append(rs)
            stls.append((r.get("artifacts", {}).get("stl", {}) if "artifacts" in r else r.get("out_stl", {})).get("bytes"))
            if mode == "gf1" or mode.startswith("v034"):
                rec = (r.get("artifacts", {}).get("recipe") or {})
                recs.append(rec.get("bytes") if rec.get("exists") else None)
            else:
                recs.append(None)
        ws = [x for x in ws if x is not None]; rss = [x for x in rss if x is not None]; stls = [x for x in stls if x is not None]
        recs2 = [x for x in recs if x is not None]
        res_lines.append(f"| {mode} | {len(ws)} | {fmt(statistics.median(ws) if ws else None,3)} | {fmt(max(ws) if ws else None,3)} | {fmt(mib(statistics.median(rss)) if rss else None,1)} | {fmt(mib(max(rss)) if rss else None,1)} | {fmt(statistics.median(stls) if stls else None)} | {fmt(statistics.median(recs2) if recs2 else None)} |")

    # ----- failure lists -----
    gf_ref = []
    for m in models:
        r = m["runs"]["gf1"]; rep = rep_of(r) or {}; g = rep.get("Geometry") or {}
        if r["pack"]["exit"] == 1:
            sd = g.get("sourceDiagnosis") or {}
            finds = "; ".join(f"{f.get('code')}({f.get('count')})" for f in (sd.get("findings") or []))
            trials = g.get("trials") or []
            tf = "; ".join(f"trial{i} {t.get('stage')} fail={t.get('failure')} tris={t.get('triangles')} topo={t.get('topologyOK')}" for i, t in enumerate(trials)) if trials else "no geometry trials"
            gf_ref.append((m["id"], m["category"], g.get("Reason") or "", finds or "no source findings", tf))
    ref_lines = ["| model | category | GF1 refusal reason | source diagnosis findings | geometry trials |",
                 "| --- | --- | --- | --- | --- |"]
    for row in gf_ref:
        ref_lines.append("| " + " | ".join(str(x).replace("|", "/") for x in row) + " |")
    over_lines = []
    for m in models:
        r = m["runs"]["gf1"]; rep = rep_of(r) or {}; q = qa_of(r)
        if q and not rep.get("Accepted"):
            over_lines.append(f"| {m['id']} | {m['target']} | {q['outputTriangles']} | {fmt(q['triangleReductionPercent'],1)} | {fmt(rep.get('TargetMet'))} | {fmt(rep.get('Reduced'))} | {fmt(q.get('geometryPass'))} | geometry passed, target unmet |")
    # baseline failure lists
    def list_mode(mode, cond):
        out = []
        for m in models:
            r = m.get("runs", {}).get(mode, {})
            q = qa_of(r); s = r.get("summary") or {}
            if cond(m, r, q, s): out.append(m["id"])
        return out
    d_invalid = list_mode("v034_default", lambda m,r,q,s: q and not q.get("outputValid"))
    sd_invalid = list_mode("v034_source_detail", lambda m,r,q,s: q and not q.get("outputValid"))
    sd_disagree = []
    for m in models:
        r = m["runs"]["v034_source_detail"]; q = qa_of(r); rep = rep_of(r) or {}
        if q and bool(rep.get("GeometryPassed")) != bool(q.get("geometryPass")):
            sd_disagree.append((m["id"], rep.get("GeometryPassed"), q.get("geometryPass"), q.get("sourceValid"), q.get("outputValid")))
    gl_invalid = list_mode("baseline_gltfpack", lambda m,r,q,s: q and not q.get("outputValid"))
    gl_fail = list_mode("baseline_gltfpack", lambda m,r,q,s: q and not q.get("geometryPass"))
    pm_invalid = list_mode("baseline_pymeshlab", lambda m,r,q,s: q and not q.get("outputValid"))
    pm_fail = list_mode("baseline_pymeshlab", lambda m,r,q,s: q and not q.get("geometryPass"))
    ar_invalid = list_mode("baseline_autoremesher", lambda m,r,q,s: q and not q.get("outputValid"))
    ar_over = []
    for m in models:
        r = m["runs"].get("baseline_autoremesher", {}); s = r.get("summary") or {}
        if s.get("success") and not r.get("within_stated_2pct_delta"):
            ar_over.append(f"{m['id']} ({s.get('output_triangles')} vs {s.get('desired_triangles')}, {fmt(s.get('count_delta_percent'),2)}%)")
    valid_closed = []; invalid_closed = []
    for m in models:
        if m.get("category") != "closed": continue
        q = None
        for mode in ("v034_default", "baseline_gltfpack", "v034_source_detail"):
            q = qa_of(m.get("runs", {}).get(mode, {}))
            if q: break
        (valid_closed if q and q.get("sourceValid") else invalid_closed).append((m["id"], q.get("sourceCrossings") if q else None))

    # paired comparison summary table
    pair_lines = ["| mode | matched pairs (abs Δ ≤ max(2 tris, 2%)) | median count Δ% | GF1 better on fwd P95 / rev P95 / local P95 / high P95 / axis max / abs vol rel% | mode better on fwd / rev / local / high / axis / abs vol rel% | geomPass GF1 / mode |",
                  "| --- | ---: | ---: | --- | --- | --- |"]
    for mode in ("v034_default", "v034_source_detail", "baseline_gltfpack", "baseline_pymeshlab", "baseline_autoremesher"):
        info = agg["paired"][mode]; pairs = info["pairs"]; n = info["n_matched"]
        if not pairs:
            pair_lines.append(f"| {mode} | 0 | — | — | — | — |")
            continue
        med_d = statistics.median([p["delta_pct"] for p in pairs])
        keys = ["srcToOutP95", "outToSrcP95", "localP95", "highP95", "axisMaxAbs", "volAbsRelPct"]
        gf_w = []; md_w = []
        for k in keys:
            ps = [p for p in pairs if p[k]["gf1"] is not None and p[k]["mode"] is not None]
            w = sum(1 for p in ps if p[k]["mode"] < p[k]["gf1"] and abs(p[k]["mode"] - p[k]["gf1"]) > 1e-12 * max(1, abs(p[k]["gf1"])))
            gf_w.append(f"{len(ps)-w}/{len(ps)}")
            md_w.append(f"{w}/{len(ps)}")
        gp_gf = sum(1 for p in pairs if p["gf1_geomPass"]); gp_md = sum(1 for p in pairs if p["mode_geomPass"])
        pair_lines.append(f"| {mode} | {n} | {fmt(med_d,2)}% | {' / '.join(gf_w)} | {' / '.join(md_w)} | {gp_gf}/{n} vs {gp_md}/{n} |")
    # replay table
    rep_lines = ["| fixture | target | fixture tris | recipe B | recipe SHA-256 | replay STL SHA-256 | archived arm64 recipe match | archived arm64 STL match | input SHA match |",
                 "| --- | ---: | ---: | ---: | --- | --- | --- | --- | --- |"]
    for name in ("eccentric-draft", "skew-foil", "offset-cavity"):
        it = replay_by[name]; a = it.get("archived_arm64_repo_hash_comparison") or {}
        rep_lines.append(f"| {name} | {it['params']['target']} | {it['source_triangles']} | {it['recipe_bytes']} | `{it['recipe_sha256']}` | `{it['replay_stl_sha256']}` | {fmt(a.get('recipe_match'))} | {fmt(a.get('replay_stl_match'))} | {fmt(a.get('input_sha_match'))} |")

    # key numbers
    gfA = agg["modes"]["gf1"]["all"]; gfC = agg["modes"]["gf1"]["closed"]
    vdA = agg["modes"]["v034_default"]["all"]; vdC = agg["modes"]["v034_default"]["closed"]
    sdA = agg["modes"]["v034_source_detail"]["all"]; sdC = agg["modes"]["v034_source_detail"]["closed"]
    med = agg["all_output_medians"]
    gf_med_wall = statistics.median([w_of(m["runs"]["gf1"])[0] for m in models if stl_of(m["runs"]["gf1"]).get("exists")])
    gf_med_rss = statistics.median([w_of(m["runs"]["gf1"])[1] for m in models if stl_of(m["runs"]["gf1"]).get("exists")])
    gf_med_rec = statistics.median([m["runs"]["gf1"]["artifacts"]["recipe"]["bytes"] for m in models if stl_of(m["runs"]["gf1"]).get("exists")])

    text = f"""# GF1 unseen-cohort qualification (independent QA audit)

2026-12-30. Branch `dsh/gf1-qualify` from `origin/research` at `7e46923`. This is an independent qualification/QA audit of experimental GF1 (`deshimator pack -geometry-first`) on the frozen unseen cohort; it does not modify solver or CLI code, adds no source-repair logic, does not tune per model, and does not push or edit main/research outside this worktree. The cohort was used exactly as frozen in the manifest.

## Recommendation

**Opt-in research only — do not promote GF1 to default or release.** On this 20-model unseen cohort GF1 emitted a mesh for only **{gfA['emitted']}/20** inputs (all 6 passed the independent geometry/topology gate; the two accepted inputs were `antique_ceramic_vase_01` and `ceramic_vase_01`) and reached strict `Accepted` on **{gfA['accepted']}/20** ({gfA['targetMet']}/20 `TargetMet`), while refusing **{gfA['refused']}/20** (exit 1). All 4 intentional negatives were refused and no invalid/provisional output was emitted, all 20 pack decisions were deterministic, and all {gfA['emitted']} emitted recipes replayed byte-identically. Those are strong safety properties for a research opt-in. However:

- Coverage/acceptance is low on the unseen cohort: {gfC['emitted']}/16 manifest-closed models emitted and {gfC['accepted']}/16 were accepted. Nine of the 16 manifest-closed meshes contain proper self-intersections or inter-shell intersections that the manifest's boundary/nonmanifold/duplicate/degenerate fields do not test; GF1 correctly refuses all nine. Among the **7** closed sources that are fully valid under independent QA, GF1 emitted and passed geometry on **6/7** and refused one (`plastic_bottle_gallon`) because it could not produce a topology-preserving reconstruction.
- At matched output triangle counts GF1 is **not** the accuracy leader: MeshLab/pymeshlab QEM beat GF1 on fwd/rev P95 on **6/6** matched outputs and on 5/6 high-curvature, local and volume metrics; gltfpack was mixed (GF1 better on 5/6 fwd/rev/local/volume, gltfpack better on 4/6 high-curvature/axis), while GF1 beat AutoRemesher on all paired metrics.
- 4 of 6 emitted GF1 meshes remained above the requested target (`TargetMet=false`), field recipes are large ({fmt(gf_med_rec)} B median, 216–740 KB), and cross-architecture replay is not proven (the repository's archived arm64 fixture input hashes differ from this Linux Go 1.26.8 regeneration; 2/3 unpacked STLs still matched, 0/3 recipe hashes matched).

The safe role is therefore an explicit, experimental, opt-in research path with the refusals, acceptance flags and source-free/source-derived labels shown clearly; no general-purpose CAD reconstruction, default-mode, or release claim is supported by this cohort.

## Cohort and labeling

- **Manifest:** `<QA_ROOT>/cohorts/gf1-unseen/manifest.json` (SHA-256 `{cfg['cohort_manifest_sha256']}`, created `{cfg.get('cohort_created_utc')}`), frozen 20 models: 16 closed, 2 negative_open, 2 negative_dirty. All input STL SHA-256 values were verified against the manifest. Source STLs stayed on the Linux benchmark host (`/mnt/allflash/.../stl/`, read-only, private); no model files were copied into the repository.
- **Provenance/licence summary:** Poly Haven assets are CC0; Khronos glTF-Sample-Assets are per-model licensed (CC-BY-4.0 and/or CC0-1.0) per each `LICENSE.md` recorded in the manifest. Do not redistribute where a licence forbids; the manifest remains the provenance record.
- **Manifest vs independent source validity:** all 16 closed models have 0 boundary/nonmanifold/duplicate/degenerate faces, but independent QA additionally tests crossings/contact: **9/16 closed** have proper crossings (`{', '.join(x[0]+'('+str(x[1])+')' for x in invalid_closed)}`), and **7/16 closed** have zero source crossings (`{', '.join(x[0] for x in valid_closed)}`). All 4 negatives are source-invalid (open/dirty/intersecting). GF1's preflight refuses the 9 crossing/self-intersecting closed sources and all 4 negatives.
- **Labels:** GF1 is **source-free**: recipes begin with the 8-byte magic `DSHGF1\\x00\\x00` (followed by a bounded JSON plan / delta-coded curve stream) and contain no source triangle coordinates or source face tables. Public v0.3.4 default `pack` is **source-free** (curve-field reconstruction; recipes begin `DSHM2...`). v0.3.4 `-source-detail` is **source-derived**: it simplifies retained source triangles, emits STL only (no DSH recipe), and is not source-free. gltfpack/QEM/AutoRemesher are direct source-mesh simplification/remeshing baselines (not source-free recipes; not source-repair). **None of these modes is called source-repair**; no source-repair path was run or modified.

## Exact commands and environment

Environment: Linux amd64 host `Linux benchmark host`, Go `{cfg['go_version']}`, Python 3.11.15 venv for baseline helpers; GF1 source commit `{cfg['git_head']}`. All packs/reruns/unpacks/baselines/QA were fresh processes, run sequentially; wall time was measured with monotonic clocks and peak RSS with `/usr/bin/time -v` (`Maximum resident set size`). Existing Go tests stayed green: `go test ./...` exited 0 (all packages; `deshimator/solver` 38.6 s) with this QA package present.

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

{chr(10).join(agg_lines)}

Baseline aggregates (all 20 desired counts; desired = GF1 emitted triangle count where GF1 emitted, otherwise the same requested target T for refused models):

{chr(10).join(base_lines)}

Resource medians (timing scopes differ: GF1/v0.3.4 are full pack processes; gltfpack is the selected gltfpack process, conversion/search excluded; pymeshlab is the helper process including Python/pymeshlab load/filter/save; AutoRemesher is the selected AppRun process, Xvfb startup excluded):

{chr(10).join(res_lines)}

### GF1 vs other modes at matched output counts

Stated small count delta: **|count difference| ≤ max(2 triangles, 2% of GF1 count)**. Count-matching is never assumed; unmatched pairs are reported with actual counts in the per-model tables and excluded from paired quality claims.

{chr(10).join(pair_lines)}

- GF1 vs v0.3.4 default/source-detail: **0 matched pairs** (their counts differ by more than ±2% on all six GF1-emitted models, and v0.3.4 modes have 20/20 emitted outputs vs GF1's 6). No fair matched-count quality claim is made against v0.3.4; their counts, geometry verdicts and errors are reported side-by-side below. For context, all-output medians were: GF1 fwd P95 {fmt(med['gf1']['srcToOutP95'])} / local {fmt(med['gf1']['localP95'])}; v0.3.4 default {fmt(med['v034_default']['srcToOutP95'])} / {fmt(med['v034_default']['localP95'])} (report geometry pass 0/20); v0.3.4 source-detail {fmt(med['v034_source_detail']['srcToOutP95'])} / {fmt(med['v034_source_detail']['localP95'])} (source-derived, 7/20 QA geometry pass); gltfpack {fmt(med['baseline_gltfpack']['srcToOutP95'])} / {fmt(med['baseline_gltfpack']['localP95'])}; pymeshlab {fmt(med['baseline_pymeshlab']['srcToOutP95'])} / {fmt(med['baseline_pymeshlab']['localP95'])}; AutoRemesher {fmt(med['baseline_autoremesher']['srcToOutP95'])} / {fmt(med['baseline_autoremesher']['localP95'])}.
- Matched counts decide the paired claims: pymeshlab QEM is better than GF1 on 6/6 fwd/rev P95 and 5/6 high/local/volume metrics at exact equal counts; gltfpack is better on 4/6 high/axis metrics while GF1 is better on 5/6 fwd/rev/local/volume and passes geometry on 6/6 vs gltfpack 4/6; AutoRemesher is worse than GF1 on all 5 paired metrics and 0/5 geometry passes (5 matched pairs; `jug_01` AutoRemesher was 2.96% away and excluded).

## Failure and refusal list (preserved, not dropped)

### GF1 refusals (14/20; exit 1, `-refused.json` written, no mesh/recipe emitted)

{chr(10).join(ref_lines)}

`plastic_bottle_gallon` is the only QA-source-valid closed model GF1 failed to reconstruct: both section trials failed topology/orientation/intersection at steps 0.65 and 0.47 (119,088 and 228,364 triangles). The 9 closed `defective or intersecting reference` refusals are source preflight refusals (proper self-intersections/inter-shell intersections in the source STL); all 4 negatives were refused before reconstruction. `-refused.json` and logs are preserved in the raw runs; no existing files at a prefix were overwritten.

### GF1 emitted but not Accepted (geometry passed, target unmet; 4/6 emitted)

| model | target | emitted tris | reduction % | TargetMet | Reduced | QA geomPass | report status |
| --- | ---: | ---: | ---: | --- | --- | --- | --- |
{chr(10).join(over_lines)}

No GF1 emitted output failed independent QA geometry/topology/validity and there were **0 exit-2** provisional accuracy misses. `BudgetDeferred` was false for all emitted outputs. All 20 GF1 runs matched the second run on exit/status/STL/recipe hashes (for refusals both runs emitted no files and the same refused status/reason); all 6 emitted recipes unpacked byte-identically.

### v0.3.4 default (source-free) failures

All 20 outputs were emitted, but **0/20** passed geometry in either the report or independent QA; **12/20** outputs were not locally valid: `{', '.join(d_invalid)}`. `TargetMet` was true on {vdA['targetMet']}/20 (closed {vdC['targetMet']}/16), `Accepted` 0/20; several outputs grew larger than the input. No process failures or refusals.

### v0.3.4 `-source-detail` (source-derived) failures

All 20 outputs were emitted; report `GeometryPassed` was true on {sdA['report_geomPass']}/20 while independent QA `geometryPass` was true on {sdA['qa_geomPass']}/20 (the 7 source-valid closed models). Report/QA disagreements ({len(sd_disagree)}): `{', '.join(x[0] + ' (report=' + str(x[1]) + ', QA=' + str(x[2]) + ', sourceValid=' + str(x[3]) + ')' for x in sd_disagree)}`; in these cases the source has crossings/defects and the report warns that comparison uses cleaned input/original defects. Locally invalid outputs ({len(sd_invalid)}): `{', '.join(sd_invalid)}`. `Accepted` 0/20; `TargetMet` {sdA['targetMet']}/20.

### Baseline failures / mismatches

- **gltfpack:** 20/20 process successes; count exact 14/20 and all 20 within ±2% (max delta 3 triangles); {len(gl_fail)}/20 failed QA geometry; {len(gl_invalid)} invalid outputs: `{', '.join(gl_invalid)}`.
- **pymeshlab QEM:** 20/20 process successes; count exact 15/20 and all 20 within ±2% (max delta 1 triangle); {len(pm_fail)}/20 failed QA geometry; {len(pm_invalid)} invalid outputs: `{', '.join(pm_invalid)}`.
- **AutoRemesher:** 20/20 process successes on Linux under Xvfb; count exact 2/20 and 17/20 within ±2%; **3 >2%** mismatches (excluded from fairness claims): {', '.join(ar_over)}. 0/20 passed QA geometry; {len(ar_invalid)} invalid outputs: `{', '.join(ar_invalid)}`.

## Per-model tables (all written outputs, including failures and non-accepted outputs)

Note on Table 1: for refused GF1 rows, `det STL/recipe = Y/Y` means both runs emitted no STL/recipe and had identical exit/status/refusal semantics; for emitted rows it means exact SHA-256 equality of both files.

{chr(10).join([''])}{tables}

## Cross-machine replay artifacts

Three tiny deterministic `chart-feedback` procedural fixtures (generator `research/holdouts/chart-feedback/fixtures/main.go`, commit `{replay['generator']['repo_commit']}`, command `{replay['generator']['command']}`) were generated and packed with `deshimator-gf1 pack -geometry-first ... -relative-goal .00277 -target T -detail 25000`; recipes are committed in `research/holdouts/gf1-qualification/replay/` (Linux host `{replay['host']['hostname']}`, `{replay['host']['system']} {replay['host']['machine']}`, `{replay['host']['go_version']}`). Each recipe is self-contained for `unpack -in <recipe.dsh.gz> -out replay.stl`; the full commands, fixture SHA-256s, recipe bytes/hashes and replay STL hashes are in `replay/manifest.json`.

{chr(10).join(rep_lines)}

Existing Mac GF1 hashes: `grep`/inspection found archived GF1 `InputSHA/RecipeSHA/STLSHA` rows in `research/holdouts/chart-feedback/independent.jsonl` and `frozen.jsonl`. `chart-feedback/REPORT.md` documents the principal run/timing on macOS arm64 M3 Go 1.27.4, but those JSONL rows do not encode OS/architecture and `ROOT-AUDIT.md` states cross-architecture GF1 replay remains unverified; no separate Mac-labeled hash file exists. This Linux Go 1.26.8 run regenerated the three fixtures with different fixture-JSON SHA-256s than the archived `InputSHA` values (all 3 differ), so recipe hashes differ 3/3 (and recipe byte sizes differ); unpacked STL hashes match archived values for **2/3** (`skew-foil`, `offset-cavity`) and differ for `eccentric-draft`. This is consistent with documented architecture/toolchain/transcendental sensitivity and does **not** establish cross-architecture equality. Root/Justin can replay the committed recipes on Mac with the same GF1 code and compare the recipe and replay-STL SHA-256 values above.

## Raw artifacts, dependencies and limits

- **Raw results location:** `<QA_ROOT>` is mounted read-only in this session (`fuse.mergerfs ro`), so the requested `<QA_ROOT>/runs/gf1-qualify/<commit>/` path could not be written. All raw artifacts are on the Linux benchmark host at `{raw.resolve()}/` (base code commit `7e46923`, gitignored, not committed): `config.json`, `results.json` (~5.2 MB), `results.jsonl`, `models/<id>/{{gf1,gf1/rerun,v034-default,v034-source-detail,baselines/*}}/` with every emitted STL, `.dsh.gz` recipe, report/refused JSON, logs, `/usr/bin/time -v` files and per-output QA JSON. Compact machine-readable copies are committed in `research/holdouts/gf1-qualification/results/` (`summary.json`, `aggregates.json`, `tables.md`, `config.json`).
- **Dependencies/licences:** Go 1.26.8 standard library for GF1/QA; repository solver primitives (no solver edits); public Deshimator v0.3.4 Linux amd64 release asset (SHA-256 verified against `SHA256SUMS.txt`); meshoptimizer gltfpack v1.3 (MIT); trimesh 5.2.6 (MIT), numpy 2.4.6 (BSD), uv 0.12.23/Python 3.11.15; pymeshlab 2025.7.post1 (GPL-3.0, external baseline process only) with Ubuntu `libopengl0 1.7.0-3` (libglvnd) extracted for Qt plugins; AutoRemesher 1.2.0 Linux AppImage (GPL-3.0, external baseline only, GUI AppImage run under Xvfb). No source-repair mode was called or evaluated.
- **Limits:** QA is sampled (25k/12.5k area probes, deterministic Halton) rather than exact Hausdorff; crossing/contact checks use proper triangle-triangle segment crossings and can miss grazing/coplanar overlap; volume is conditional on closed/wound/non-intersecting inputs/outputs; `SourceFree` is asserted from the GF1 format inspection (magic/plan; no source triangle coordinates), not a proof of information content; target rule, detail 25000 and relative goal .00277 were fixed; the cohort is small (20), has no human scans/weapons, and its manifest basic topology checks do not include crossings. GF1 remains experimental and is recommended only as a clearly labeled research opt-in.
"""
    pathlib.Path(args.out).write_text(text)
    print("wrote", args.out, len(text), "chars")

if __name__ == "__main__":
    main()

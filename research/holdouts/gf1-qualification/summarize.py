#!/usr/bin/env python3
"""Summarize GF1 qualification raw results.json into compact JSON and markdown tables."""
import argparse, json, math, pathlib, statistics

MODES = ["gf1", "v034_default", "v034_source_detail", "baseline_gltfpack", "baseline_pymeshlab", "baseline_autoremesher"]
MODE_LABEL = {
    "gf1": "GF1", "v034_default": "v0.3.4 default (SF)", "v034_source_detail": "v0.3.4 source-detail (SD)",
    "baseline_gltfpack": "gltfpack", "baseline_pymeshlab": "pymeshlab QEM", "baseline_autoremesher": "AutoRemesher",
}
MODE_SHORT = {"gf1": "GF1", "v034_default": "v0.3.4-def", "v034_source_detail": "v0.3.4-sd",
              "baseline_gltfpack": "gltfpack", "baseline_pymeshlab": "pymeshlab", "baseline_autoremesher": "AutoRemesher"}

def fmt(x, digits=4):
    if x is None: return "—"
    if isinstance(x, bool): return "Y" if x else "n"
    if isinstance(x, int): return str(x)
    if not isinstance(x, (int, float)) or not math.isfinite(x): return "—"
    if x == 0: return "0"
    ax = abs(x)
    if ax >= 1000: return f"{x:.0f}"
    if ax >= 100: return f"{x:.1f}"
    if ax >= 1: return f"{x:.{min(digits,3)}f}"
    if ax >= 1e-3: return f"{x:.{digits}g}"
    return f"{x:.3e}"

def mib(x):
    return None if x is None else x / 1048576.0

def qa_of(run):
    if not isinstance(run, dict): return None
    q = run.get("qa")
    if isinstance(q, dict) and q.get("parsed") and isinstance(q.get("qa"), dict): return q["qa"]
    return None

def rep_of(run):
    if not isinstance(run, dict): return None
    r = run.get("report")
    return r if isinstance(r, dict) else None

def stl_artifact(run):
    if not isinstance(run, dict): return {"exists": False}
    if "artifacts" in run: return run["artifacts"].get("stl", {"exists": False})
    return run.get("out_stl", {"exists": False})

def recipe_artifact(run):
    if not isinstance(run, dict): return {"exists": False}
    return (run.get("artifacts") or {}).get("recipe", {"exists": False})

def summary_of(run):
    if not isinstance(run, dict): return None
    s = run.get("summary")
    return s if isinstance(s, dict) else None

def count_of(run):
    q = qa_of(run)
    if q: return q.get("outputTriangles")
    s = summary_of(run)
    if s and s.get("output_triangles") is not None: return s.get("output_triangles")
    r = rep_of(run)
    if r and isinstance(r.get("Output"), dict) and stl_artifact(run).get("exists"):
        return r["Output"].get("Triangles")
    return None

def runtime_of(run):
    if not isinstance(run, dict): return (None, None)
    p = run.get("pack")
    if isinstance(p, dict):
        return p.get("wall_s"), p.get("peak_rss_bytes")
    s = summary_of(run)
    if s:
        sr = s.get("selected_run")
        if isinstance(sr, dict):
            return sr.get("wall_s"), sr.get("max_rss_bytes")
        return s.get("process_wall_s"), s.get("peak_rss_bytes")
    d = run.get("driver")
    if isinstance(d, dict):
        return d.get("wall_s"), d.get("peak_rss_bytes")
    return (None, None)

def geom_status(run):
    r = rep_of(run)
    if not r: return None, None
    g = r.get("Geometry")
    if isinstance(g, dict):
        return g.get("Status"), g.get("Reason")
    return None, None

def volume_text(q):
    if not q: return "N/A"
    v = q.get("volume") or {}
    if not v.get("applicable"): return "N/A"
    return f"{fmt(v.get('relativeChangePercent'),3)}% / {fmt(v.get('volumeDriftPerSourceArea'),3)}"

def contact_counts(q):
    if not q: return "—"
    c = q.get("contactAndCrossings") or {}
    rc = c.get("relationCounts") or {}
    return f"{rc.get('touching',0)}/{rc.get('intersecting',0)}/{rc.get('nested_cavity',0)}"

def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("results")
    ap.add_argument("--outdir", required=True)
    args = ap.parse_args()
    data = json.load(open(args.results))
    outdir = pathlib.Path(args.outdir); outdir.mkdir(parents=True, exist_ok=True)
    models = data["models"]
    tables = []
    # ---------- Table 1 GF1 ----------
    lines = ["### Table 1. GF1 per-model run, acceptance, determinism, replay and resources", "",
             "| model | cat | in tris | T | exit | status / reason | out tris | red % | TargetMet | Reduced | Accepted | BudgetDeferred | QA geom | QA valid | det STL/recipe | replay exact | recipe B | STL B | pack s | peak RSS MiB | attempts (trials) |",
             "| --- | --- | ---: | ---: | ---: | --- | ---: | ---: | --- | --- | --- | --- | --- | --- | --- | --- | ---: | ---: | ---: | ---: | --- |"]
    for m in models:
        run = m.get("runs", {}).get("gf1", {})
        q = qa_of(run); r = rep_of(run); a = stl_artifact(run); rec = recipe_artifact(run)
        status, reason = geom_status(run)
        st = f"{status or '—'}" + (f": {reason}" if reason else "")
        w, rss = runtime_of(run)
        g = (r or {}).get("Geometry") if isinstance((r or {}).get("Geometry"), dict) else {}
        det = run.get("determinism") or {}
        rep = run.get("unpack_replay") or {}
        lines.append("| " + " | ".join([
            m["id"], m.get("category", ""), fmt(m["source"]["triangles"]), fmt(m.get("target")),
            fmt((run.get("pack") or {}).get("exit")), st.replace("|", "/"),
            fmt(count_of(run)), fmt(q.get("triangleReductionPercent") if q else None, 1),
            fmt((r or {}).get("TargetMet")), fmt((r or {}).get("Reduced")), fmt((r or {}).get("Accepted")),
            fmt(g.get("BudgetDeferred")), fmt(q.get("geometryPass") if q else None), fmt(q.get("outputValid") if q else None),
            f"{fmt(det.get('stl_equal'))}/{fmt(det.get('recipe_equal'))}",
            fmt(rep.get("exact_sha_match") if rep.get("applicable") else None),
            fmt(rec.get("bytes") if rec.get("exists") else None), fmt(a.get("bytes") if a.get("exists") else None),
            fmt(w, 3), fmt(mib(rss), 1), f"{fmt((r or {}).get('Attempts'))} ({fmt(g.get('trialCount'))})",
        ]) + " |")
    tables.append("\n".join(lines))

    # ---------- Table 1b GF1 internal timings / trials ----------
    lines = ["### Table 1b. GF1 internal report timings, attempts/retries, selected stage and trials", "",
             "| model | exit | ElapsedMS | MeasurementMS | SolveMS | Attempts | trials | Selected | BudgetDeferred | trials: stage[failure] requested/protected tris topo/geom/local |",
             "| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | --- | --- |"]
    for m in models:
        run = m.get("runs", {}).get("gf1", {})
        r = rep_of(run) or {}
        g = r.get("Geometry") if isinstance(r.get("Geometry"), dict) else {}
        trials = g.get("trials") or []
        desc = []
        for t in trials:
            fail = f"[{t.get('failure')}]" if t.get("failure") else ""
            ok = "Y" if (t.get("topologyOK") and t.get("geometryOK")) else "n"
            loc = fmt(t.get("local"), 3)
            desc.append(f"{t.get('index')}:{t.get('stage')}{fail} {t.get('requested')}/{t.get('protectedCells')} {t.get('triangles')} {ok} {loc}")
        lines.append("| " + " | ".join([
            m["id"], fmt((run.get("pack") or {}).get("exit")), fmt(r.get("ElapsedMS"), 1),
            fmt(r.get("MeasurementMS"), 1), fmt(r.get("SolveMS"), 1), fmt(r.get("Attempts")), fmt(len(trials)),
            fmt(g.get("Selected")), fmt(g.get("BudgetDeferred")), "; ".join(desc).replace("|", "/"),
        ]) + " |")
    tables.append("\n".join(lines))

    # ---------- Table 2 v0.3.4 ----------
    for mode, title in [("v034_default", "Table 2a. v0.3.4 default pack (source-free) per model"),
                         ("v034_source_detail", "Table 2b. v0.3.4 -source-detail (source-derived; STL only) per model")]:
        lines = [f"### {title}", "",
                 "| model | cat | in tris | T | exit | report geomPass | QA geomPass | QA valid | out tris | red % | TargetMet | Reduced | Accepted | attempts | recipe B | STL B | pack s | RSS MiB | ElapsedMS / Measure / Solve | warnings / refusal reason |",
                 "| --- | --- | ---: | ---: | ---: | --- | --- | --- | ---: | ---: | --- | --- | --- | ---: | ---: | ---: | ---: | ---: | --- | --- |"]
        for m in models:
            run = m.get("runs", {}).get(mode, {})
            q = qa_of(run); r = rep_of(run); a = stl_artifact(run); rec = recipe_artifact(run)
            w, rss = runtime_of(run)
            warns = r.get("Warnings") if r else None
            wtext = "; ".join(warns) if isinstance(warns, list) else ""
            if not stl_artifact(run).get("exists") and (run.get("pack") or {}).get("exit") not in (0, 2):
                wtext = (run.get("pack") or {}).get("stderr_tail", "")[-200:]
            lines.append("| " + " | ".join([
                m["id"], m.get("category", ""), fmt(m["source"]["triangles"]), fmt(m.get("target")),
                fmt((run.get("pack") or {}).get("exit")), fmt((r or {}).get("GeometryPassed")),
                fmt(q.get("geometryPass") if q else None), fmt(q.get("outputValid") if q else None),
                fmt(count_of(run)), fmt(q.get("triangleReductionPercent") if q else None, 1),
                fmt((r or {}).get("TargetMet")), fmt((r or {}).get("Reduced")), fmt((r or {}).get("Accepted")),
                fmt((r or {}).get("Attempts")),
                fmt(rec.get("bytes") if rec.get("exists") else None), fmt(a.get("bytes") if a.get("exists") else None),
                fmt(w, 3), fmt(mib(rss), 1),
                f"{fmt((r or {}).get('ElapsedMS'),1)} / {fmt((r or {}).get('MeasurementMS'),1)} / {fmt((r or {}).get('SolveMS'),1)}",
                wtext.replace("|", "/").replace("\n", " "),
            ]) + " |")
        tables.append("\n".join(lines))

    # ---------- Table 3 baselines ----------
    lines = ["### Table 3. Matched-count baselines per model (desired = GF1 emitted count, or target T when GF1 refused)", "",
             "| model | cat | desired (basis) | gltfpack: count (Δ%) ratio | gltfpack: s / MiB / STL B / geom / valid | pymeshlab: count (Δ%) | pymeshlab: s / MiB / STL B / geom / valid | AutoRemesher: count (Δ%) q | AutoRemesher: s / MiB / STL B / geom / valid |",
             "| --- | --- | ---: | --- | --- | --- | --- | --- | --- |"]
    for m in models:
        def bcell(mode):
            run = m.get("runs", {}).get(mode, {})
            s = summary_of(run) or {}
            q = qa_of(run)
            w, rss = runtime_of(run)
            if not s.get("success"):
                err = s.get("error") or (run.get("error")) or "failed"
                return f"FAIL: {str(err)[:50]}", "—"
            cnt = s.get("output_triangles")
            dlt = s.get("count_delta_percent")
            extra = ""
            if mode == "baseline_gltfpack": extra = f" {fmt(s.get('selected_ratio'),4)}"
            if mode == "baseline_autoremesher": extra = f" {fmt(s.get('selected_target_quads'))}"
            first = f"{fmt(cnt)} ({fmt(dlt,2)}%){extra}"
            stlb = (stl_artifact(run) or {}).get("bytes")
            if q:
                second = f"{fmt(w,3)} / {fmt(mib(rss),1)} / {fmt(stlb)} / {fmt(q.get('geometryPass'))} / {fmt(q.get('outputValid'))}"
            else:
                second = f"{fmt(w,3)} / {fmt(mib(rss),1)} / {fmt(stlb)} / — / —"
            return first, second
        gl = bcell("baseline_gltfpack"); pm = bcell("baseline_pymeshlab"); ar = bcell("baseline_autoremesher")
        bd = m.get("baseline_desired") or {}
        basis_label = "GF1 out" if bd.get("basis") == "gf1_emitted_output_triangles" else "target T"
        lines.append("| " + " | ".join([
            m["id"], m.get("category", ""), f"{fmt(bd.get('desired_triangles'))} ({basis_label})",
            gl[0], gl[1], pm[0], pm[1], ar[0], ar[1],
        ]) + " |")
    tables.append("\n".join(lines))

    # ---------- Table 5a topology all modes ----------
    lines = ["### Table 4a. Independent QA topology/validity/contact per model and mode", "",
             "| model | mode | src valid | out valid | comps in→out | Euler in→out | bnd | nonman | deg | dup | pinch | wind | selfX | totalX | touch/intersect/nested pairs | comparable | QA geomPass | report geomPass |",
             "| --- | --- | --- | --- | --- | --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | --- | --- | --- | --- |"]
    for m in models:
        for mode in MODES:
            run = m.get("runs", {}).get(mode, {})
            if not isinstance(run, dict) or not run: continue
            q = qa_of(run)
            r = rep_of(run)
            if q:
                st = q.get("sourceTopology") or {}; ot = q.get("outputTopology") or {}
                c = q.get("contactAndCrossings") or {}
                lines.append("| " + " | ".join([
                    m["id"], MODE_SHORT[mode], fmt(q.get("sourceValid")), fmt(q.get("outputValid")),
                    f"{st.get('Components')}→{ot.get('Components')}", f"{st.get('Euler')}→{ot.get('Euler')}",
                    fmt(q.get("outputBoundaryEdges")), fmt(q.get("outputNonManifoldEdges")),
                    fmt(q.get("outputDegenerateFaces")), fmt(q.get("outputDuplicateFaces")),
                    fmt(q.get("outputPinchedVertices")), fmt(q.get("outputWindingErrors")),
                    fmt(q.get("outputSelfCrossings")), fmt(q.get("outputCrossings")), contact_counts(q),
                    fmt(q.get("comparableTopology")), fmt(q.get("geometryPass")),
                    fmt((r or {}).get("GeometryPassed")) if r is not None else "—",
                ]) + " |")
            else:
                # preserve refused/failed rows without silently dropping
                reason = ""
                if mode == "gf1":
                    stt, rsn = geom_status(run)
                    reason = rsn or stt or ""
                    if not reason: reason = (run.get("pack") or {}).get("stderr_tail", "")[-80:]
                elif "summary" in run:
                    reason = (summary_of(run) or {}).get("error") or "no output"
                else:
                    reason = (run.get("pack") or {}).get("stderr_tail", "")[-80:]
                lines.append(f"| {m['id']} | {MODE_SHORT[mode]} | — | — | — | — | — | — | — | — | — | — | — | — | no output: {reason.replace('|','/').replace(chr(10),' ')[:90]} | — | — | — |")
    tables.append("\n".join(lines))

    # ---------- Table 4b bidirectional normalized errors ----------
    lines = ["### Table 4b. Independent QA bidirectional sampled error per model and mode (normalized by source AABB bbox diagonal)", "",
             "| model | mode | out tris | red % | bbox diag (src units) | src→out mean | med | P95 | P99 | max | out→src mean | med | P95 | P99 | max |",
             "| --- | --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |"]
    for m in models:
        for mode in MODES:
            run = m.get("runs", {}).get(mode, {})
            if not isinstance(run, dict) or not run: continue
            q = qa_of(run)
            if not q: continue
            e = q["errors"]; f = e["sourceToOutput"]; rv = e["outputToSource"]
            lines.append("| " + " | ".join([
                m["id"], MODE_SHORT[mode], fmt(q.get("outputTriangles")), fmt(q.get("triangleReductionPercent"), 1),
                fmt(e.get("sourceBBoxDiagonalSource"), 4),
                fmt(f.get("meanNormBBoxDiag"), 4), fmt(f.get("medianNormBBoxDiag"), 4), fmt(f.get("p95NormBBoxDiag"), 4),
                fmt(f.get("p99NormBBoxDiag"), 4), fmt(f.get("maxNormBBoxDiag"), 4),
                fmt(rv.get("meanNormBBoxDiag"), 4), fmt(rv.get("medianNormBBoxDiag"), 4), fmt(rv.get("p95NormBBoxDiag"), 4),
                fmt(rv.get("p99NormBBoxDiag"), 4), fmt(rv.get("maxNormBBoxDiag"), 4),
            ]) + " |")
    tables.append("\n".join(lines))

    # ---------- Table 4c high/local/axis/volume ----------
    lines = ["### Table 4c. Independent QA high-curvature/local/axis/volume per model and mode (source units unless noted)", "",
             "| model | mode | goal (src units) | high P95 | high P95 norm | local P95 | local P95 norm | local worst bin (norm origin; n) | axis maxAbs | axis maxRel | axis / goal | volume | vol rel% / drift-per-area | geomPass |",
             "| --- | --- | ---: | ---: | ---: | ---: | ---: | --- | ---: | ---: | ---: | --- | --- | --- |"]
    for m in models:
        for mode in MODES:
            run = m.get("runs", {}).get(mode, {})
            if not isinstance(run, dict) or not run: continue
            q = qa_of(run)
            if not q: continue
            e = q["errors"]; hi = e["highCurvatureTop5SourceSamples"]; ax = q["axisExtremaAndSpans"]; vol = q["volume"]
            wb = e.get("localWorstBin") or {}
            wo = wb.get("originNormalized") or []
            wst = wb.get("stats") or {}
            wbin = f"({','.join(fmt(x,1) for x in wo)}; {fmt(wst.get('n'))})" if wo else "—"
            vtxt = "N/A" if not vol.get("applicable") else f"{fmt(vol.get('relativeChangePercent'),3)}% / {fmt(vol.get('volumeDriftPerSourceArea'),3)}"
            lines.append("| " + " | ".join([
                m["id"], MODE_SHORT[mode], fmt(e.get("goalSourceUnits"), 4),
                fmt(hi.get("p95"), 4), fmt(hi.get("p95NormBBoxDiag"), 4),
                fmt(e.get("localWorstP95"), 4), fmt(e.get("localWorstP95NormBBoxDiag"), 4), wbin,
                fmt(ax.get("maxAbsError"), 4), fmt(ax.get("maxRelError"), 4), fmt(ax.get("maxErrorOverGoal"), 3),
                "Y" if vol.get("applicable") else "N/A", vtxt, fmt(q.get("geometryPass")),
            ]) + " |")
    tables.append("\n".join(lines))

    (outdir / "tables.md").write_text("\n\n".join(tables) + "\n")

    # ---------- aggregates ----------
    cats = {"closed": [], "negative_open": [], "negative_dirty": []}
    for m in models:
        cats.setdefault(m.get("category"), []).append(m)
    def stat_for(mode, subset=None):
        ms = subset if subset is not None else models
        out = {"n": len(ms), "emitted": 0, "exit0": 0, "exit1": 0, "exit2": 0, "other_exit": 0,
               "report_geomPass": 0, "qa_geomPass": 0, "qa_outputValid": 0, "accepted": 0, "targetMet": 0,
               "reduced": 0, "budgetDeferred": 0, "refused": 0, "failures": []}
        for m in ms:
            run = m.get("runs", {}).get(mode, {})
            if not isinstance(run, dict): continue
            q = qa_of(run); r = rep_of(run)
            ex = (run.get("pack") or {}).get("exit")
            has_stl = bool(stl_artifact(run).get("exists"))
            if has_stl: out["emitted"] += 1
            if ex == 0: out["exit0"] += 1
            elif ex == 1: out["exit1"] += 1
            elif ex == 2: out["exit2"] += 1
            elif ex is not None: out["other_exit"] += 1
            if r:
                if r.get("GeometryPassed"): out["report_geomPass"] += 1
                if r.get("Accepted"): out["accepted"] += 1
                if r.get("TargetMet"): out["targetMet"] += 1
                if r.get("Reduced"): out["reduced"] += 1
                g = r.get("Geometry")
                if isinstance(g, dict):
                    if g.get("BudgetDeferred"): out["budgetDeferred"] += 1
                    if g.get("Status") == "refused": out["refused"] += 1
            if q:
                if q.get("geometryPass"): out["qa_geomPass"] += 1
                if q.get("outputValid"): out["qa_outputValid"] += 1
        return out
    agg = {"counts": {"total": len(models), "by_category": {k: len(v) for k, v in cats.items() if v}}, "modes": {},
           "paired": {}, "models": {}}
    for mode in MODES:
        agg["modes"][mode] = {"all": stat_for(mode)}
        for ck, cv in cats.items():
            if cv: agg["modes"][mode][ck] = stat_for(mode, cv)
    # paired comparisons vs GF1 restricted to stated delta <= max(2, 2% of GF1 count)
    metrics = {
        "srcToOutP95": lambda q: q["errors"]["sourceToOutput"]["p95"],
        "srcToOutP95Norm": lambda q: q["errors"]["sourceToOutput"]["p95NormBBoxDiag"],
        "outToSrcP95": lambda q: q["errors"]["outputToSource"]["p95"],
        "highP95": lambda q: q["errors"]["highCurvatureTop5SourceSamples"]["p95"],
        "localP95": lambda q: q["errors"]["localWorstP95"],
        "axisMaxAbs": lambda q: q["axisExtremaAndSpans"]["maxAbsError"],
        "volAbsRelPct": lambda q: (abs(q["volume"].get("relativeChangePercent")) if q["volume"].get("applicable") else None),
    }
    for mode in MODES[1:]:
        rows = []
        for m in models:
            gq = qa_of(m.get("runs", {}).get("gf1", {}))
            bq = qa_of(m.get("runs", {}).get(mode, {}))
            if not gq or not bq: continue
            gc, bc = gq["outputTriangles"], bq["outputTriangles"]
            delta = abs(gc - bc)
            tol = max(2, math.ceil(0.02 * max(gc, 1)))
            if delta <= tol:
                rec = {"id": m["id"], "gf1_count": gc, "mode_count": bc, "delta": delta, "delta_pct": 100.0 * delta / max(1, gc)}
                for k, fn in metrics.items():
                    gv, bv = fn(gq), fn(bq)
                    rec[k] = {"gf1": gv, "mode": bv, "mode_better": (bv < gv) if (bv is not None and gv is not None) else None}
                rec["gf1_geomPass"] = gq.get("geometryPass"); rec["mode_geomPass"] = bq.get("geometryPass")
                rows.append(rec)
        agg["paired"][mode] = {"stated_delta": "|count_diff| <= max(2 triangles, 2% of GF1 count)", "n_matched": len(rows), "pairs": rows}
    # all-output (not count matched) median summaries for context
    agg["all_output_medians"] = {}
    for mode in MODES:
        vals = {k: [] for k in metrics}
        for m in models:
            q = qa_of(m.get("runs", {}).get(mode, {}))
            if not q: continue
            for k, fn in metrics.items():
                v = fn(q)
                if v is not None: vals[k].append(v)
        agg["all_output_medians"][mode] = {k: (statistics.median(v) if v else None) for k, v in vals.items()}
    # compact per-model summary for committed result data
    compact_models = []
    for m in models:
        cm = {"id": m["id"], "category": m.get("category"), "source": {k: m["source"].get(k) for k in ("sha256", "bytes", "triangles", "license", "source")},
              "target": m.get("target"), "baseline_desired": m.get("baseline_desired"), "runs": {}}
        for mode in MODES:
            run = m.get("runs", {}).get(mode, {})
            if not isinstance(run, dict) or not run: continue
            q = qa_of(run); r = rep_of(run); s = summary_of(run)
            w, rss = runtime_of(run)
            ex = (run.get("pack") or {}).get("exit")
            stt, rsn = geom_status(run)
            cr = {"mode": mode, "label": run.get("label"), "source_free": run.get("source_free"), "source_derived": run.get("source_derived"),
                  "source_repair": run.get("source_repair"), "exit": ex,
                  "stl_exists": bool(stl_artifact(run).get("exists")),
                  "stl_bytes": stl_artifact(run).get("bytes"), "recipe_bytes": recipe_artifact(run).get("bytes") if recipe_artifact(run).get("exists") else None,
                  "report_geomPassed": (r or {}).get("GeometryPassed"), "status": stt, "reason": rsn,
                  "accepted": (r or {}).get("Accepted"), "targetMet": (r or {}).get("TargetMet"),
                  "reduced": (r or {}).get("Reduced"), "budgetDeferred": ((r or {}).get("Geometry") or {}).get("BudgetDeferred") if isinstance((r or {}).get("Geometry"), dict) else None,
                  "attempts": (r or {}).get("Attempts"), "trials": (((r or {}).get("Geometry") or {}).get("trialCount") if isinstance((r or {}).get("Geometry"), dict) else None),
                  "elapsed_ms": (r or {}).get("ElapsedMS"), "measurement_ms": (r or {}).get("MeasurementMS"), "solve_ms": (r or {}).get("SolveMS"),
                  "wall_s": w, "peak_rss_bytes": rss,
                  "output_triangles": count_of(run), "reduction_percent": q.get("triangleReductionPercent") if q else None,
                  "warnings": (r or {}).get("Warnings")}
            gsum = (r or {}).get("Geometry") if isinstance((r or {}).get("Geometry"), dict) else None
            if gsum is not None:
                cr["geometry_report"] = {"Status": gsum.get("Status"), "Reason": gsum.get("Reason"), "TrimRejection": gsum.get("TrimRejection"),
                                         "BudgetDeferred": gsum.get("BudgetDeferred"), "Selected": gsum.get("Selected"),
                                         "trialCount": gsum.get("trialCount"), "Regions": gsum.get("Regions"), "Seams": gsum.get("Seams"),
                                         "EligibleParents": gsum.get("EligibleParents"), "AreaUnresolved": gsum.get("AreaUnresolved"),
                                         "sourceDiagnosis": gsum.get("sourceDiagnosis"), "trials": gsum.get("trials")}
            if mode == "gf1":
                cr["determinism"] = {k: (run.get("determinism") or {}).get(k) for k in ("stl_equal", "recipe_equal", "exit_equal", "semantic_equal")}
                cr["unpack_replay"] = {k: (run.get("unpack_replay") or {}).get(k) for k in ("applicable", "exact_sha_match", "exit", "wall_s", "peak_rss_bytes", "stl_sha256", "reason")}
            if s is not None:
                cr["baseline"] = {"success": s.get("success"), "error": s.get("error"), "desired_triangles": s.get("desired_triangles"),
                                  "output_triangles": s.get("output_triangles"), "count_delta_abs": s.get("count_delta_abs"),
                                  "count_delta_percent": s.get("count_delta_percent"), "selected_ratio": s.get("selected_ratio"),
                                  "selected_target_quads": s.get("selected_target_quads"), "within_2pct": run.get("within_stated_2pct_delta"),
                                  "search_iterations": s.get("search_iterations")}
                if isinstance(s.get("iterations"), list):
                    cr["baseline"]["iterations"] = [{k: it.get(k) for k in ("iteration", "ratio", "target_quads", "triangles", "quads", "non_quads", "wall_s", "exit")} for it in s["iterations"]]
            if q:
                c = q.get("contactAndCrossings") or {}
                cr["qa"] = {
                    "sourceValid": q.get("sourceValid"), "outputValid": q.get("outputValid"),
                    "comparableTopology": q.get("comparableTopology"), "fitPass": q.get("fitPass"), "geometryPass": q.get("geometryPass"),
                    "sourceTopology": q.get("sourceTopology"), "outputTopology": q.get("outputTopology"),
                    "components": [{"index": cc.get("index"), "triangles": cc.get("triangles"), "euler": cc.get("euler"), "classification": cc.get("classification"), "closedManifold": cc.get("closedManifold")} for cc in (q.get("componentReports") or [])],
                    "contact": {"selfCrossings": c.get("selfCrossings"), "shellPairCrossings": c.get("shellPairCrossings"), "totalCrossings": c.get("totalCrossings"), "relationCounts": c.get("relationCounts"), "shellPairCount": c.get("shellPairCount"), "evaluatorCrossings": c.get("evaluatorValidateCrossings")},
                    "axis": q.get("axisExtremaAndSpans"), "volume": q.get("volume"),
                    "errors": {k: v for k, v in (q.get("errors") or {}).items() if k != "localWorstBins"},
                    "evaluatorCheck": q.get("evaluatorCheck"),
                    "sourceSha256": q.get("sourceSha256"), "outputSha256": q.get("outputSha256"),
                }
            cm["runs"][mode] = cr
        compact_models.append(cm)
    out = {"config": data.get("config"), "aggregates": agg, "models": compact_models}
    (outdir / "summary.json").write_text(json.dumps(out, indent=1))
    (outdir / "aggregates.json").write_text(json.dumps(agg, indent=1))
    print("wrote", outdir / "tables.md", outdir / "summary.json", outdir / "aggregates.json")

if __name__ == "__main__":
    main()

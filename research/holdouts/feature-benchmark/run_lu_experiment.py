#!/usr/bin/env python3
"""Run the optional Lu-style neighboring-surface fitting filter/extension
experiment as a separate post-process on benchmark raw reports, and evaluate
before/after with the same metrics.py definitions."""
import argparse
import json
import os
import subprocess
import sys
import time

import benchlib as bl
import metrics as mt

HERE = os.path.dirname(os.path.abspath(__file__))
ROOT = os.path.abspath(os.path.join(HERE, "..", "..", ".."))


def compact_metrics(res):
    out = {"tolerances": {}}
    for k, v in res["tolerances"].items():
        e = {
            "fraction_of_diagonal": v["fraction_of_diagonal"],
            "tolerance_absolute": v["tolerance_absolute"],
            "truth_total_length": v["truth_total_length"],
            "extracted_total_length": v["extracted_total_length"],
            "truth_covered_length": v["truth_covered_length"],
            "extracted_covered_length": v["extracted_covered_length"],
            "fp_length": v["fp_length"],
            "fn_length": v["fn_length"],
            "precision": v["precision"],
            "recall": v["recall"],
            "f1": v["f1"],
            "gt_curves_total": v["gt_curves_total"],
            "gt_curves_matched": v["gt_curves_matched"],
            "gt_curve_match_rate": v["gt_curve_match_rate"],
            "extracted_guides_total": v["extracted_guides_total"],
            "extracted_guides_matched": v["extracted_guides_matched"],
            "extracted_guide_match_rate": v["extracted_guide_match_rate"],
        }
        if "junctions" in v:
            e["junctions"] = v["junctions"]
        if "loops" in v:
            e["loops"] = v["loops"]
        if "endpoints" in v:
            ep = {kk: vv for kk, vv in v["endpoints"].items() if kk != "pairs"}
            e["endpoints"] = ep
        out["tolerances"][k] = e
    out["compactness"] = res["compactness"]
    return out


def run_post(mesh, report, mode, out_path, extra_args):
    cmd = [sys.executable, os.path.join(HERE, "lu_postprocess.py"),
           "--mesh", mesh, "--report", report, "--mode", mode, "--out", out_path]
    cmd.extend(extra_args)
    t0 = time.perf_counter()
    p = subprocess.run(cmd, stdout=subprocess.PIPE, stderr=subprocess.PIPE)
    wall = (time.perf_counter() - t0) * 1000.0
    if p.returncode != 0:
        raise RuntimeError(p.stderr.decode("utf-8", "replace"))
    return json.load(open(out_path)), wall


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("--benchmark-results", default=os.path.join(HERE, "results/benchmark_results.json"))
    ap.add_argument("--raw-dir", default=os.path.join(HERE, "raw"))
    ap.add_argument("--out", default=os.path.join(HERE, "results/lu_filter_extend_results.json"))
    args = ap.parse_args()
    bench = json.load(open(args.benchmark_results))
    models = bench["models"]
    tmpdir = os.path.join(ROOT, ".bench-tmp", "tmp", "lu")
    os.makedirs(tmpdir, exist_ok=True)

    # Cases: ABC truth (baselines only; ours produced zero guides) and the 8
    # synthetic GT models (ours + three baselines).
    synthetic_ids = [mid for mid, mr in models.items() if mr["group"] == "synthetic_truth"]
    abc_ids = [mid for mid, mr in models.items() if mr["group"] == "abc_truth"]
    cases = []
    for mid in synthetic_ids:
        for mname in ("ours_router_on", "dihedral20", "dihedral30", "ridge_crest"):
            cases.append((mid, mname))
    for mid in abc_ids:
        for mname in ("dihedral20", "dihedral30", "ridge_crest"):
            cases.append((mid, mname))

    truth_cache = {}
    out = {
        "meta": {
            "description": "Independent Lu-style neighboring-surface fitting filter/extension experiment",
            "postprocess_script": "lu_postprocess.py",
            "parameters": {
                "support_rings": 2,
                "residual_threshold_frac": 0.0005,
                "min_length_frac": 0.005,
                "extension_length_frac": 0.02,
                "step_frac": 0.005,
                "note": "All fixed identically for every model; no per-model tuning; no joins/merges forced.",
            },
            "metrics_definitions": "same metrics.py as main benchmark",
        },
        "cases": {},
        "aggregates": {},
    }
    for idx, (mid, mname) in enumerate(cases):
        mr = models[mid]
        if mid not in truth_cache:
            if mr["truth_labeled"]:
                if mr["group"] == "abc_truth":
                    mesh = mr["mesh_path"]
                    abc_dir = os.path.dirname(mesh)
                    feat = [os.path.join(abc_dir, f) for f in os.listdir(abc_dir) if f.endswith("_features_000.yml")][0]
                    truth = mt.curves_from_abc(mesh, feat)
                else:
                    truth = mt.curves_from_fixture_gt(mr["mesh_path"][:-4] + ".json")
                truth_cache[mid] = (truth, mt.prepare_truth(truth, mr["diagonal"]))
            else:
                truth_cache[mid] = (None, None)
        truth, ctx = truth_cache[mid]
        raw_name = "ours_router_on_profile.json" if mname == "ours_router_on" else (mname + ".json")
        raw_path = os.path.join(args.raw_dir, mid, raw_name)
        mesh = mr["mesh_path"]
        base_metrics = compact_metrics(mr["methods"][mname]["metrics"]) if mr["methods"][mname].get("metrics") else None
        case = {
            "model": mid,
            "group": mr["group"],
            "method": mname,
            "before": base_metrics,
            "after": {},
        }
        print("[%d/%d] %s %s" % (idx + 1, len(cases), mid, mname), flush=True)
        for mode in ("filter", "filter_extend"):
            outp = os.path.join(tmpdir, "%s_%s_%s.json" % (mid, mname, mode))
            rep, wall = run_post(mesh, raw_path, mode, outp, [])
            curves = mt.curves_from_baseline_report(rep)
            res = mt.evaluate_pred(ctx, curves, mr["diagonal"], detailed=True)
            case["after"][mode] = {
                "stats": rep["stats"],
                "wall_ms": wall,
                "metrics": compact_metrics(res),
            }
        out["cases"]["%s::%s" % (mid, mname)] = case

    # Aggregate micro metrics per group/method/mode/tolerance.
    for group in ("abc_truth", "synthetic_truth"):
        agg = {}
        for mname in ("ours_router_on", "dihedral20", "dihedral30", "ridge_crest"):
            keys = [k for k, c in out["cases"].items() if c["group"] == group and c["method"] == mname]
            if not keys:
                continue
            mout = {}
            for variant in ("before", "filter", "filter_extend"):
                vout = {}
                for tol in ("0.5pct", "1pct", "2pct"):
                    vals = []
                    for k in keys:
                        c = out["cases"][k]
                        met = c["before"] if variant == "before" else c["after"][variant]["metrics"]
                        if met is None:
                            continue
                        vals.append(met["tolerances"][tol])
                    if not vals:
                        continue
                    truth_total = sum(v["truth_total_length"] for v in vals)
                    pred_total = sum(v["extracted_total_length"] for v in vals)
                    truth_cov = sum(v["truth_covered_length"] for v in vals)
                    pred_cov = sum(v["extracted_covered_length"] for v in vals)
                    prec = pred_cov / pred_total if pred_total > 0 else (1.0 if truth_total == 0 else 0.0)
                    rec = truth_cov / truth_total if truth_total > 0 else (1.0 if pred_total == 0 else 0.0)
                    f1 = 2 * prec * rec / (prec + rec) if (prec + rec) > 0 else 0.0
                    vout[tol] = {
                        "models": len(vals),
                        "precision": prec,
                        "recall": rec,
                        "f1": f1,
                        "fp_length": pred_total - pred_cov,
                        "fn_length": truth_total - truth_cov,
                        "gt_curves_total": sum(v["gt_curves_total"] for v in vals),
                        "gt_curves_matched": sum(v["gt_curves_matched"] for v in vals),
                        "extracted_guides_total": sum(v["extracted_guides_total"] for v in vals),
                        "junctions_gt": sum(v["junctions"]["gt_junctions"] for v in vals),
                        "junctions_matched_exact_degree": sum(v["junctions"]["gt_matched_exact_degree"] for v in vals),
                        "loops_gt_closed": sum(v["loops"]["gt_closed_total"] for v in vals),
                        "loops_matched_single_closed": sum(v["loops"]["gt_closed_matched_single_closed_guide_50pct"] for v in vals),
                        "open_pairs_matched": sum(v["endpoints"]["matched_open_pairs"] for v in vals),
                    }
                if vout:
                    mout[variant] = vout
            agg[mname] = mout
        out["aggregates"][group] = agg
    os.makedirs(os.path.dirname(os.path.abspath(args.out)), exist_ok=True)
    with open(args.out, "w") as f:
        json.dump(out, f, indent=2)
        f.write("\n")
    print("wrote", args.out)


if __name__ == "__main__":
    main()

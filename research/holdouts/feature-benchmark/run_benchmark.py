#!/usr/bin/env python3
"""Independent benchmark driver for route-based feature guides vs classical
baselines.  Python standard library only; all methods run as separate
processes (the solver is only executed through cmd/feature-guides; baselines
are separate Python/C++ processes).
"""
import argparse
import collections
import hashlib
import json
import math
import os
import shutil
import statistics
import subprocess
import sys
import time

import benchlib as bl
import metrics as mt

HERE = os.path.dirname(os.path.abspath(__file__))
ROOT = os.path.abspath(os.path.join(HERE, "..", "..", ".."))

TOLS = mt.TOLS

GO_STATS_KEYS = [
    "vertices", "triangles", "components", "normalize_scale", "normalized_diagonal",
    "feature_vertices", "feature_edges", "feature_components", "junctions",
    "boundary_edges", "crease_edges", "plane_transition_edges",
    "curvature_transition_edges", "multiscale_edges", "sections", "chains",
    "loops", "attached_loops", "short_sections_rejected",
    "evidence_sections_rejected", "smooth_seeds", "smooth_seeds_truncated",
    "smooth_lines", "smooth_lines_rejected", "kink_splits",
    "route_graph_vertices", "route_graph_strong_vertices", "route_chains",
    "route_chain_vertices", "candidate_joins", "join_component_rejected",
    "join_lower_bound_rejected", "join_budget_rejected", "join_fold_gap_rejected",
    "join_evidence_rejected", "join_duplicate", "join_accepted",
    "join_alternative_evaluated", "join_alternative_accepted",
    "join_popped_nodes", "join_alternative_popped", "lines", "arcs", "circles",
    "splines", "total_compact_bytes", "total_control_points", "total_segments",
    "guides_truncated",
]

GO_TIMING_KEYS = [
    "input_check_ms", "route_graph_ms", "chain_prep_ms", "evidence_ms",
    "section_ms", "smooth_ms", "routing_ms", "fit_ms", "total_ms",
]


def sha256_bytes(b):
    return hashlib.sha256(b).hexdigest()


def sha256_file(path):
    return bl.sha256_file(path)


def median(vals):
    vals = [v for v in vals if v is not None]
    if not vals:
        return None
    return float(statistics.median(vals))


def run_subprocess(cmd, timeout=None):
    t0 = time.perf_counter()
    p = subprocess.run(cmd, stdout=subprocess.PIPE, stderr=subprocess.PIPE, timeout=timeout)
    wall_ms = (time.perf_counter() - t0) * 1000.0
    if p.returncode != 0:
        raise RuntimeError("command failed (%d): %s\nstderr: %s" %
                           (p.returncode, " ".join(cmd), p.stderr.decode("utf-8", "replace")[-1000:]))
    return p, wall_ms


def summarize_timings(runs, internal_total_key="total_ms"):
    """runs: list of (wall_ms, internal_timings_dict_or_None)."""
    out = {"reps": len(runs)}
    walls = [w for w, _ in runs]
    out["external_wall_ms_runs"] = walls
    out["external_wall_ms_median"] = median(walls)
    out["external_wall_ms_min"] = min(walls) if walls else None
    out["external_wall_ms_max"] = max(walls) if walls else None
    keys = set()
    for _, t in runs:
        if t:
            keys.update(t.keys())
    keys.add(internal_total_key)
    med = {}
    totals = {}
    for k in sorted(keys):
        vals = [t.get(k) for _, t in runs if t and k in t and t.get(k) is not None]
        if vals:
            med[k] = median(vals)
            totals[k] = sum(vals) / len(vals) * len(runs) if len(vals) == len(runs) else None
    out["internal_median_ms"] = med
    overheads = []
    for w, t in runs:
        if t and t.get(internal_total_key) is not None:
            overheads.append(w - t[internal_total_key])
    out["process_and_io_overhead_ms_median"] = median(overheads)
    return out


def read_json_file(path):
    with open(path, "r") as f:
        return json.load(f)


def save_json(path, obj):
    os.makedirs(os.path.dirname(path), exist_ok=True)
    with open(path, "w") as f:
        json.dump(obj, f, indent=2, sort_keys=False)
        f.write("\n")


def go_run(fg_bin, mesh, router, profile, reps, tmpdir):
    runs = []
    reports = []
    walls = []
    for _ in range(reps):
        cmd = [fg_bin, "-in", mesh, "-router=%s" % ("true" if router else "false")]
        if profile:
            cmd.append("-profile")
        p, wall = run_subprocess(cmd)
        rep = json.loads(p.stdout.decode("utf-8"))
        runs.append((wall, {k: rep.get(k) for k in GO_TIMING_KEYS} if profile else None))
        reports.append(rep)
        walls.append(wall)
    return runs, reports, walls


def baseline_dihedral_run(script, mesh, threshold, reps, tmpdir, tmp_out):
    runs = []
    reports = []
    for r in range(reps):
        cmd = [sys.executable, script, "--in", mesh, "--threshold-deg", str(threshold), "--out", tmp_out]
        p, wall = run_subprocess(cmd)
        rep = read_json_file(tmp_out)
        t = rep.get("timings") if rep.get("supported", True) else None
        runs.append((wall, t))
        reports.append(rep)
    return runs, reports


def baseline_ridge_run(rbin, mesh, mode, reps, tmpdir, tmp_out):
    runs = []
    reports = []
    for _ in range(reps):
        cmd = [rbin, "--in", mesh, "--mode", mode, "--out", tmp_out]
        p, wall = run_subprocess(cmd)
        rep = read_json_file(tmp_out)
        t = rep.get("timings") if rep.get("supported", True) else None
        runs.append((wall, t))
        reports.append(rep)
    return runs, reports


def report_guided_stats(rep):
    return {k: rep.get(k) for k in GO_STATS_KEYS if k in rep}


def compactness_from_report(method, rep, curves, diag):
    if curves:
        return mt.compactness_summary(curves, diag)
    return mt.compactness_summary([], diag)


def geometry_hash(curves):
    rec = [{"points": [[round(x, 12) for x in p] for p in c["points"]],
            "closed": bool(c.get("closed"))} for c in curves]
    return sha256_bytes(json.dumps(rec, separators=(",", ":")).encode("utf-8"))


def truth_metadata(curves, diag, group):
    return {
        "group": group,
        "diagonal": diag,
        "curve_count": len(curves),
        "closed_curve_count": sum(1 for c in curves if c.get("closed")),
        "open_curve_count": sum(1 for c in curves if not c.get("closed")),
        "total_length": sum(c["length"] for c in curves),
        "total_length_fraction_diag": sum(c["length"] for c in curves) / diag if diag > 0 else None,
        "kinds": dict(collections.Counter(c.get("kind", "") for c in curves)),
    }


def aggregate_metric_models(model_results, method_names, tol_key, detailed=True):
    """Aggregate micro P/R/FP/FN and counts across models for a method."""
    out = {}
    for mname in method_names:
        mem = []
        for mid, mr in model_results.items():
            m = mr["methods"].get(mname)
            if not m or not m.get("metrics"):
                continue
            t = m["metrics"]["tolerances"].get(tol_key)
            if not t:
                continue
            mem.append((mid, m, t))
        if not mem:
            out[mname] = {"models": 0}
            continue
        truth_total = sum(t["truth_total_length"] for _, _, t in mem)
        pred_total = sum(t["extracted_total_length"] for _, _, t in mem)
        truth_cov = sum(t["truth_covered_length"] for _, _, t in mem)
        pred_cov = sum(t["extracted_covered_length"] for _, _, t in mem)
        precision = pred_cov / pred_total if pred_total > 0 else (1.0 if truth_total == 0 else 0.0)
        recall = truth_cov / truth_total if truth_total > 0 else (1.0 if pred_total == 0 else 0.0)
        f1 = 2 * precision * recall / (precision + recall) if (precision + recall) > 0 else 0.0
        gt_total = sum(t["gt_curves_total"] for _, _, t in mem)
        gt_matched = sum(t["gt_curves_matched"] for _, _, t in mem)
        pg_total = sum(t["extracted_guides_total"] for _, _, t in mem)
        pg_matched = sum(t["extracted_guides_matched"] for _, _, t in mem)
        entry = {
            "models": len(mem),
            "truth_total_length": truth_total,
            "extracted_total_length": pred_total,
            "fp_length": pred_total - pred_cov,
            "fn_length": truth_total - truth_cov,
            "precision": precision,
            "recall": recall,
            "f1": f1,
            "gt_curves_total": gt_total,
            "gt_curves_matched": gt_matched,
            "gt_curve_match_rate": gt_matched / gt_total if gt_total else None,
            "extracted_guides_total": pg_total,
            "extracted_guides_matched": pg_matched,
            "extracted_guide_match_rate": pg_matched / pg_total if pg_total else None,
        }
        if detailed:
            # Junctions / loops / endpoints pooled.
            gt_j = sum(t["junctions"]["gt_junctions"] for _, _, t in mem)
            gt_j_any = sum(t["junctions"]["gt_matched_any"] for _, _, t in mem)
            gt_j_deg = sum(t["junctions"]["gt_matched_exact_degree"] for _, _, t in mem)
            det_j = sum(t["junctions"]["detected_junctions"] for _, _, t in mem)
            det_j_any = sum(t["junctions"]["detected_matched_any"] for _, _, t in mem)
            det_j_deg = sum(t["junctions"]["detected_matched_exact_degree"] for _, _, t in mem)
            entry["junctions"] = {
                "gt_junctions": gt_j,
                "gt_matched_any": gt_j_any,
                "gt_matched_any_rate": gt_j_any / gt_j if gt_j else None,
                "gt_matched_exact_degree": gt_j_deg,
                "gt_matched_exact_degree_rate": gt_j_deg / gt_j if gt_j else None,
                "detected_junctions": det_j,
                "detected_matched_any": det_j_any,
                "detected_matched_any_rate": det_j_any / det_j if det_j else None,
                "detected_matched_exact_degree": det_j_deg,
                "detected_matched_exact_degree_rate": det_j_deg / det_j if det_j else None,
            }
            gt_cl = sum(t["loops"]["gt_closed_total"] for _, _, t in mem)
            gt_cl_u = sum(t["loops"]["gt_closed_matched_union_50pct"] for _, _, t in mem)
            gt_cl_s = sum(t["loops"]["gt_closed_matched_single_closed_guide_50pct"] for _, _, t in mem)
            det_cl = sum(t["loops"]["detected_closed_total"] for _, _, t in mem)
            det_cl_m = sum(t["loops"]["detected_closed_matched_closed_gt_50pct"] for _, _, t in mem)
            entry["loops"] = {
                "gt_closed_total": gt_cl,
                "gt_closed_matched_union_50pct": gt_cl_u,
                "gt_closed_matched_union_rate": gt_cl_u / gt_cl if gt_cl else None,
                "gt_closed_matched_single_closed_guide_50pct": gt_cl_s,
                "gt_closed_matched_single_closed_guide_rate": gt_cl_s / gt_cl if gt_cl else None,
                "detected_closed_total": det_cl,
                "detected_closed_matched_closed_gt_50pct": det_cl_m,
                "detected_closed_match_rate": det_cl_m / det_cl if det_cl else None,
            }
            ep_errs = []
            tan_errs = []
            cc_errs = []
            cr_errs = []
            ep_pairs = 0
            for _, _, t in mem:
                ep_pairs += t["endpoints"]["matched_open_pairs"]
                for pd in t["endpoints"].get("pairs", []):
                    if pd.get("endpoint_error_fraction") is not None:
                        ep_errs.append(pd["endpoint_error_fraction"])
                    if pd.get("start_tangent_deg") is not None:
                        tan_errs.append(pd["start_tangent_deg"])
                    if pd.get("end_tangent_deg") is not None:
                        tan_errs.append(pd["end_tangent_deg"])
                # circle errors only expose median/max per model; aggregate conservatively
                if t["endpoints"].get("circle_center_error_median_fraction") is not None:
                    cc_errs.append(t["endpoints"]["circle_center_error_median_fraction"])
                if t["endpoints"].get("circle_radius_error_median_fraction") is not None:
                    cr_errs.append(t["endpoints"]["circle_radius_error_median_fraction"])
            entry["endpoints"] = {
                "matched_open_pairs": ep_pairs,
                "endpoint_error_median_fraction": median(ep_errs),
                "endpoint_error_max_fraction": max(ep_errs) if ep_errs else None,
                "tangent_error_deg_median": median(tan_errs),
                "tangent_error_deg_max": max(tan_errs) if tan_errs else None,
                "circle_center_error_model_median_fraction": median(cc_errs),
                "circle_radius_error_model_median_fraction": median(cr_errs),
            }
        out[mname] = entry
    return out


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("--feature-guides-bin", default=os.path.join(ROOT, ".bench-tmp/bin/feature-guides-new"))
    ap.add_argument("--baseline-feature-guides-bin", default=os.path.join(ROOT, ".bench-tmp/bin/feature-guides-6338275"))
    ap.add_argument("--ridge-bin", default=os.path.join(ROOT, ".bench-tmp/bin/ridge_cgal"))
    ap.add_argument("--abc-dir", default="/mnt/allflash/deshimator-qa/datasets/abc/sample_00000050")
    ap.add_argument("--fixtures-dir", default=os.path.join(ROOT, "research/holdouts/feature-routes/fixtures"))
    ap.add_argument("--cc0-dir", default="/mnt/allflash/deshimator-qa/inputs/cc0")
    ap.add_argument("--shrec-zip", default="/mnt/allflash/deshimator-qa/datasets/shrec19/sh19FC_samples.zip")
    ap.add_argument("--out", default=os.path.join(HERE, "results/benchmark_results.json"))
    ap.add_argument("--raw-dir", default=os.path.join(HERE, "raw"))
    ap.add_argument("--reps", type=int, default=3)
    ap.add_argument("--skip-cc0", action="store_true")
    ap.add_argument("--skip-size-matched", action="store_true")
    args = ap.parse_args()

    tmpdir = os.path.join(ROOT, ".bench-tmp", "tmp")
    os.makedirs(tmpdir, exist_ok=True)
    os.makedirs(os.path.dirname(os.path.abspath(args.out)), exist_ok=True)
    if args.raw_dir and os.path.isdir(args.raw_dir) is False:
        pass

    dihedral_script = os.path.join(HERE, "baseline_dihedral.py")
    methods = ["dihedral20", "dihedral30", "ridge_crest"]
    meta = {
        "benchmark": "independent feature-guide benchmark",
        "python": sys.version.split()[0],
        "dependencies": {
            "harness_and_dihedral_baseline": "Python standard library only",
            "our_method": "Go 1.26.8 module deshimator, cmd/feature-guides built from this branch",
            "ridge_baseline": "separate C++17 process; CGAL 6.1.1-2 (Ridges_3, Jet_fitting_3; GPL-3.0-or-later or commercial), Boost 1.90 headers, Eigen 3.4, GMP/MPFR dev headers/libs",
        },
        "tolerances": {
            "fractions_of_mesh_bbox_diagonal": list(TOLS),
            "matching_sampling_step_fraction_of_diagonal": mt.STEP_FRAC,
            "note": "Diagonal D computed from source mesh vertex AABB; 0.5%=0.005D, 1%=0.01D, 2%=0.02D.",
        },
        "metric_definitions_file": "metrics.py (docstring has exact definitions)",
        "licenses_and_provenance_notes": {
            "ABC": "Sample 00000050 from ABC dataset; model owned by creator, Onshape Terms of Use 1.g.ii; ABC dataset code MIT. Files read-only, not committed.",
            "SHREC19": "sh19FC_samples.zip public unannotated sample (no labels); not used as truth; only provenance hash recorded here.",
            "Synthetic fixtures": "repo self-generated analytic fixtures under research/holdouts/feature-routes/fixtures (not independent external truth; self-consistency only).",
            "CC0 input meshes": "unlabeled CC0 meshes at /mnt/allflash/deshimator-qa/inputs/cc0; runtime/compactness only, no truth.",
            "CGAL": "CGAL headers downloaded as Ubuntu libcgal-dev 6.1.1-2 and extracted locally under .bench-tmp (not committed); Ridges_3/Jet_fitting_3 are GPL-3.0-or-later or commercial.",
        },
    }
    # Git state (best effort).
    try:
        meta["git_commit"] = subprocess.check_output(["git", "rev-parse", "HEAD"], cwd=ROOT).decode().strip()
        meta["git_branch"] = subprocess.check_output(["git", "rev-parse", "--abbrev-ref", "HEAD"], cwd=ROOT).decode().strip()
        meta["git_dirty"] = bool(subprocess.check_output(["git", "status", "--porcelain"], cwd=ROOT).decode().strip())
    except Exception:
        pass
    # Provenance hashes of external read-only sources.
    prov = {"abc": {}, "shrec19": {}, "cc0": {}, "fixtures": {}}
    if os.path.isdir(args.abc_dir):
        for fn in sorted(os.listdir(args.abc_dir)):
            p = os.path.join(args.abc_dir, fn)
            if os.path.isfile(p):
                prov["abc"][fn] = {"path": p, "sha256": sha256_file(p), "bytes": os.path.getsize(p)}
    if os.path.isfile(args.shrec_zip):
        prov["shrec19"][os.path.basename(args.shrec_zip)] = {
            "path": args.shrec_zip, "sha256": sha256_file(args.shrec_zip),
            "bytes": os.path.getsize(args.shrec_zip), "note": "unannotated public sample; not used as truth"}
    if os.path.isdir(args.cc0_dir):
        for fn in sorted(os.listdir(args.cc0_dir)):
            p = os.path.join(args.cc0_dir, fn)
            if os.path.isfile(p):
                prov["cc0"][fn] = {"path": p, "sha256": sha256_file(p), "bytes": os.path.getsize(p)}
    if os.path.isdir(args.fixtures_dir):
        for fn in sorted(os.listdir(args.fixtures_dir)):
            p = os.path.join(args.fixtures_dir, fn)
            if fn.endswith(".stl") or fn.endswith(".json"):
                prov["fixtures"][fn] = {"path": p, "sha256": sha256_file(p), "bytes": os.path.getsize(p)}
    meta["dataset_provenance"] = prov

    # Build model list.
    models = []
    abc_mesh = None
    if os.path.isdir(args.abc_dir):
        for fn in sorted(os.listdir(args.abc_dir)):
            if fn.endswith("_trimesh_000.obj"):
                abc_mesh = os.path.join(args.abc_dir, fn)
                base = fn[:-len("_trimesh_000.obj")]
                abc_feat = os.path.join(args.abc_dir, base + "_features_000.yml")
                models.append({
                    "id": "abc_sample_00000050", "group": "abc_truth", "mesh": abc_mesh,
                    "truth_kind": "abc", "truth_path": abc_feat, "truth_labeled": True,
                    "save_raw": True,
                })
                break
    fixture_manifest = {}
    mpath = os.path.join(args.fixtures_dir, "manifest.json")
    if os.path.isfile(mpath):
        mj = read_json_file(mpath)
        for ent in mj.get("fixtures", []):
            fixture_manifest[ent["file"]] = ent
    if os.path.isdir(args.fixtures_dir):
        for fn in sorted(os.listdir(args.fixtures_dir)):
            if not fn.endswith(".stl"):
                continue
            base = fn[:-4]
            gt_path = os.path.join(args.fixtures_dir, base + ".json")
            shape = base.split("__")[0]
            gt_labeled = shape != "close_folds" and os.path.isfile(gt_path)
            models.append({
                "id": base, "group": "synthetic_truth" if gt_labeled else "close_folds",
                "mesh": os.path.join(args.fixtures_dir, fn),
                "truth_kind": "fixture" if gt_labeled else None,
                "truth_path": gt_path if gt_labeled else (gt_path if os.path.isfile(gt_path) else None),
                "truth_labeled": gt_labeled,
                "save_raw": gt_labeled,
            })
    if not args.skip_cc0 and os.path.isdir(args.cc0_dir):
        for fn in sorted(os.listdir(args.cc0_dir)):
            if fn.lower().endswith(".stl"):
                models.append({
                    "id": "cc0_" + fn[:-4], "group": "cc0_runtime_only",
                    "mesh": os.path.join(args.cc0_dir, fn),
                    "truth_kind": None, "truth_path": None, "truth_labeled": False,
                    "save_raw": False,
                })

    # Optional deterministic byte-identity check vs 6338275 baseline binary.
    byte_identity = {}
    have_baseline_bin = args.baseline_feature_guides_bin and os.path.isfile(args.baseline_feature_guides_bin)
    if have_baseline_bin:
        meta["baseline_feature_guides_binary"] = {
            "path": args.baseline_feature_guides_bin,
            "sha256": sha256_file(args.baseline_feature_guides_bin),
            "git_ref": "6338275 (default output before ablation flag)",
        }
        meta["our_feature_guides_binary"] = {
            "path": args.feature_guides_bin,
            "sha256": sha256_file(args.feature_guides_bin),
        }

    model_results = {}
    raw_saved = []
    truth_curve_store = {}
    for midx, mod in enumerate(models):
        mid = mod["id"]
        print("[%d/%d] %s" % (midx + 1, len(models), mid), flush=True)
        mesh = mod["mesh"]
        verts, faces = bl.load_mesh(mesh)
        diag = bl.bbox_diag(verts)
        mr = {
            "group": mod["group"],
            "mesh_path": mesh,
            "mesh_sha256": sha256_file(mesh),
            "mesh_vertices": len(verts),
            "mesh_faces": len(faces),
            "diagonal": diag,
            "truth_labeled": mod["truth_labeled"],
            "methods": {},
            "ablation": {},
        }
        truth_curves = None
        truth_ctx = None
        if mod["truth_labeled"]:
            if mod["truth_kind"] == "abc":
                truth_curves = mt.curves_from_abc(mesh, mod["truth_path"])
            else:
                truth_curves = mt.curves_from_fixture_gt(mod["truth_path"])
            mr["truth"] = truth_metadata(truth_curves, diag, mod["group"])
            truth_ctx = mt.prepare_truth(truth_curves, diag)
        elif mod["group"] == "close_folds" and mod["truth_path"] and os.path.isfile(mod["truth_path"]):
            truth_curves = mt.curves_from_fixture_gt(mod["truth_path"])
            mr["truth"] = truth_metadata(truth_curves, diag, mod["group"])
            mr["truth"]["note"] = "GT contains no guide curves; fixture is a fold-bridge sanity check only; excluded from P/R aggregates."

        raw_model_dir = os.path.join(args.raw_dir, mid) if (args.raw_dir and mod["save_raw"]) else None
        if raw_model_dir:
            os.makedirs(raw_model_dir, exist_ok=True)

        # --- Our method: router on and router off, plus deterministic output hash.
        tmp_raw = os.path.join(tmpdir, "go_%s_on.json" % mid)
        try:
            runs_on, reports_on, walls_on = go_run(args.feature_guides_bin, mesh, True, True, args.reps, tmpdir)
            rep_on = reports_on[0]
        except Exception as e:
            runs_on = []
            reports_on = []
            rep_on = {"supported": False, "rejection_reason": "runner_error: %s" % e}
        try:
            runs_off, reports_off, walls_off = go_run(args.feature_guides_bin, mesh, False, True, args.reps, tmpdir)
            rep_off = reports_off[0]
        except Exception as e:
            runs_off = []
            reports_off = []
            rep_off = {"supported": False, "rejection_reason": "runner_error: %s" % e}
        # deterministic non-profile output + baseline byte-identity check
        det_cmd = [args.feature_guides_bin, "-in", mesh]
        p_det, wall_det = run_subprocess(det_cmd)
        det_sha = sha256_bytes(p_det.stdout)
        mr["deterministic_output"] = {
            "sha256": det_sha, "bytes": len(p_det.stdout),
            "wall_ms": wall_det,
        }
        if have_baseline_bin:
            p_base, wall_base = run_subprocess([args.baseline_feature_guides_bin, "-in", mesh])
            base_sha = sha256_bytes(p_base.stdout)
            byte_identity[mid] = {
                "new_default_sha256": det_sha,
                "baseline_6338275_sha256": base_sha,
                "byte_identical": det_sha == base_sha,
                "bytes": len(p_det.stdout),
                "baseline_bytes": len(p_base.stdout),
            }
        # Also compare geometry router on vs off.
        curves_on = mt.curves_from_go_report(rep_on)
        curves_off = mt.curves_from_go_report(rep_off)
        guides_identical = False
        if rep_on.get("supported") == rep_off.get("supported"):
            guides_identical = (rep_on.get("guides") == rep_off.get("guides"))
        if not guides_identical:
            guides_identical = (geometry_hash(curves_on) == geometry_hash(curves_off))
        mr["ablation"] = {
            "router_on_supported": bool(rep_on.get("supported")),
            "router_off_supported": bool(rep_off.get("supported")),
            "guides_identical": guides_identical,
            "geometry_sha256_on": geometry_hash(curves_on),
            "geometry_sha256_off": geometry_hash(curves_off),
            "join_accepted_on": rep_on.get("join_accepted"),
            "join_accepted_off": rep_off.get("join_accepted"),
            "candidate_joins_on": rep_on.get("candidate_joins"),
            "candidate_joins_off": rep_off.get("candidate_joins"),
            "join_alternative_evaluated_on": rep_on.get("join_alternative_evaluated"),
            "join_alternative_accepted_on": rep_on.get("join_alternative_accepted"),
            "routing_ms_on_median": median([r[1].get("routing_ms") for r in runs_on if r[1]]) if runs_on else None,
            "routing_ms_off_median": median([r[1].get("routing_ms") for r in runs_off if r[1]]) if runs_off else None,
            "total_ms_on_median": median([r[1].get("total_ms") for r in runs_on if r[1]]) if runs_on else None,
            "total_ms_off_median": median([r[1].get("total_ms") for r in runs_off if r[1]]) if runs_off else None,
            "external_wall_ms_on_median": median([w for w, _ in runs_on]) if runs_on else None,
            "external_wall_ms_off_median": median([w for w, _ in runs_off]) if runs_off else None,
        }
        if raw_model_dir:
            save_json(os.path.join(raw_model_dir, "ours_router_on_profile.json"), rep_on)
            save_json(os.path.join(raw_model_dir, "ours_router_off_profile.json"), rep_off)
            raw_saved.append(os.path.join(raw_model_dir, "ours_router_on_profile.json"))
            raw_saved.append(os.path.join(raw_model_dir, "ours_router_off_profile.json"))

        for mname, rep, runs, curves in [
            ("ours_router_on", rep_on, runs_on, curves_on),
            ("ours_router_off", rep_off, runs_off, curves_off),
        ]:
            mres = {
                "supported": bool(rep.get("supported")),
                "rejection_reason": rep.get("rejection_reason"),
                "stats": report_guided_stats(rep),
                "compactness": mt.compactness_summary(curves, diag),
                "timings": summarize_timings(runs, "total_ms") if runs else {"reps": 0},
                "deterministic_output_sha256": det_sha,
            }
            if mod["truth_labeled"] and truth_ctx is not None:
                if mname == "ours_router_off" and guides_identical and "ours_router_on" in mr["methods"]:
                    mres["metrics"] = mr["methods"]["ours_router_on"]["metrics"]
                    mres["metrics_identical_to"] = "ours_router_on"
                else:
                    mres["metrics"] = mt.evaluate_pred(truth_ctx, curves, diag, detailed=True)
            mr["methods"][mname] = mres
        if mod["truth_labeled"]:
            truth_curve_store.setdefault(mid, {})["truth"] = truth_curves
            truth_curve_store[mid]["ours_router_on"] = curves_on
            truth_curve_store[mid]["ours_router_off"] = curves_off

        # --- Classical baselines.
        for mname in methods:
            if mname in ("dihedral20", "dihedral30"):
                thr = 20.0 if mname == "dihedral20" else 30.0
                tmp_out = os.path.join(tmpdir, "dh_%s_%s.json" % (mname, mid))
                try:
                    runs, reps_b = baseline_dihedral_run(dihedral_script, mesh, thr, args.reps, tmpdir, tmp_out)
                    rep_b = reps_b[0]
                except Exception as e:
                    runs, reps_b = [], []
                    rep_b = {"supported": False, "rejection_reason": "runner_error: %s" % e, "guides": []}
            else:
                tmp_out = os.path.join(tmpdir, "ridge_%s_%s.json" % (mname, mid))
                try:
                    runs, reps_b = baseline_ridge_run(args.ridge_bin, mesh, "crest", args.reps, tmpdir, tmp_out)
                    rep_b = reps_b[0]
                except Exception as e:
                    runs, reps_b = [], []
                    rep_b = {"supported": False, "rejection_reason": "runner_error: %s" % e, "guides": []}
            curves_b = mt.curves_from_baseline_report(rep_b)
            if raw_model_dir:
                save_json(os.path.join(raw_model_dir, mname + ".json"), rep_b)
                raw_saved.append(os.path.join(raw_model_dir, mname + ".json"))
            mres = {
                "supported": bool(rep_b.get("supported", True)),
                "rejection_reason": rep_b.get("rejection_reason"),
                "stats": rep_b.get("stats", {}),
                "parameters": rep_b.get("parameters"),
                "compactness": mt.compactness_summary(curves_b, diag),
                "timings": summarize_timings(runs, "internal_total_ms") if runs else {"reps": 0},
            }
            if mod["truth_labeled"] and truth_ctx is not None:
                mres["metrics"] = mt.evaluate_pred(truth_ctx, curves_b, diag, detailed=True)
            mr["methods"][mname] = mres
            if mod["truth_labeled"]:
                truth_curve_store.setdefault(mid, {})[mname] = curves_b
        model_results[mid] = mr

    # --- Size-matched pairwise comparisons (ours_router_on vs each baseline).
    size_matched_summary = {}
    if not args.skip_size_matched:
        for mid, mr in model_results.items():
            if not mr.get("truth_labeled"):
                continue
            store = truth_curve_store.get(mid, {})
            truth = store.get("truth")
            if not truth:
                continue
            diag = mr["diagonal"]
            ctx = mt.prepare_truth(truth, diag)
            ours = store.get("ours_router_on", [])
            sm = {}
            for bname in methods:
                bcurves = store.get(bname, [])
                if not ours or not bcurves:
                    reason = []
                    if not ours:
                        reason.append("ours_router_on has zero guides (solver refused mesh)" if not mr["methods"]["ours_router_on"]["supported"] else "ours_router_on has zero guides")
                    if not bcurves:
                        reason.append(bname + " has zero guides/unsupported")
                    sm[bname] = {"applicable": False, "reason": "; ".join(reason)}
                    continue
                pair = mt.size_matched_pair(ctx, ours, bcurves, diag)
                if pair is None:
                    sm[bname] = {"applicable": False, "reason": "zero guides or zero total length"}
                else:
                    pair["applicable"] = True
                    sm[bname] = pair
            mr["size_matched"] = sm
            applicable = [b for b in methods if sm.get(b, {}).get("applicable")]
            size_matched_summary[mid] = {
                "applicable_baselines": applicable,
                "not_applicable": {b: sm[b]["reason"] for b in methods if not sm.get(b, {}).get("applicable")},
            }

    # --- Aggregates.
    all_method_names = ["ours_router_on", "ours_router_off"] + methods
    synth_ids = [mid for mid, mr in model_results.items() if mr["group"] == "synthetic_truth"]
    abc_ids = [mid for mid, mr in model_results.items() if mr["group"] == "abc_truth"]
    cc0_ids = [mid for mid, mr in model_results.items() if mr["group"] == "cc0_runtime_only"]

    def subset(ids):
        return {i: model_results[i] for i in ids}

    aggregates = {
        "abc_truth": {
            "models": abc_ids,
            "tolerances": {
                mt.TOL_KEYS[t]: aggregate_metric_models(subset(abc_ids), all_method_names, mt.TOL_KEYS[t])
                for t in TOLS
            },
        },
        "synthetic_truth_8_models": {
            "models": synth_ids,
            "tolerances": {
                mt.TOL_KEYS[t]: aggregate_metric_models(subset(synth_ids), all_method_names, mt.TOL_KEYS[t])
                for t in TOLS
            },
        },
        "size_matched": size_matched_summary,
        "runtime": {},
        "ablation": {},
        "byte_identity": {},
    }

    groups = {
        "all": [mid for mid in model_results],
        "abc_truth": abc_ids,
        "synthetic_truth": synth_ids,
        "close_folds": [mid for mid, mr in model_results.items() if mr["group"] == "close_folds"],
        "cc0_runtime_only": cc0_ids,
    }
    for gname, ids in groups.items():
        if not ids:
            continue
        g = {}
        for mname in all_method_names:
            entries = []
            for mid in ids:
                m = model_results[mid]["methods"].get(mname)
                if not m:
                    continue
                entries.append((mid, m))
            if not entries:
                continue
            walls = [m["timings"].get("external_wall_ms_median") for _, m in entries
                     if m["timings"].get("external_wall_ms_median") is not None]
            totals = [m["timings"].get("internal_median_ms", {}).get("total_ms", m["timings"].get("internal_median_ms", {}).get("internal_total_ms"))
                      for _, m in entries]
            totals = [v for v in totals if v is not None]
            overheads = [m["timings"].get("process_and_io_overhead_ms_median") for _, m in entries
                         if m["timings"].get("process_and_io_overhead_ms_median") is not None]
            stage_keys = set()
            for _, m in entries:
                stage_keys.update(m["timings"].get("internal_median_ms", {}).keys())
            stage_med = {}
            stage_sum = {}
            for k in sorted(stage_keys):
                vals = [m["timings"]["internal_median_ms"].get(k) for _, m in entries
                        if m["timings"].get("internal_median_ms", {}).get(k) is not None]
                if vals:
                    stage_med[k] = median(vals)
                    stage_sum[k] = sum(vals)
            supported = sum(1 for _, m in entries if m["supported"])
            unsupported_ids = [mid for mid, m in entries if not m["supported"]]
            sup_entries = [(mid, m) for mid, m in entries if m["supported"]]
            sup_walls = [m["timings"].get("external_wall_ms_median") for _, m in sup_entries
                         if m["timings"].get("external_wall_ms_median") is not None]
            sup_totals = []
            for _, m in sup_entries:
                v = m["timings"].get("internal_median_ms", {}).get("total_ms")
                if v is None:
                    v = m["timings"].get("internal_median_ms", {}).get("internal_total_ms")
                if v is not None:
                    sup_totals.append(v)
            def stat_sum(entries, field):
                return sum((m.get("stats") or {}).get(field, 0) or 0 for _, m in entries)
            g[mname] = {
                "models": len(entries),
                "supported": supported,
                "unsupported": len(entries) - supported,
                "unsupported_models": unsupported_ids,
                "external_wall_ms_median_across_models": median(walls),
                "external_wall_ms_total_across_models": sum(walls) if walls else None,
                "external_wall_ms_median_supported_models": median(sup_walls),
                "external_wall_ms_total_supported_models": sum(sup_walls) if sup_walls else None,
                "internal_total_ms_median_across_models": median(totals),
                "internal_total_ms_total_across_models": sum(totals) if totals else None,
                "internal_total_ms_total_supported_models": sum(sup_totals) if sup_totals else None,
                "process_and_io_overhead_ms_median_across_models": median(overheads),
                "stage_median_ms_across_models": stage_med,
                "stage_total_ms_across_models": stage_sum,
                "join_stats_totals": {
                    "candidate_joins": stat_sum(entries, "candidate_joins"),
                    "join_accepted": stat_sum(entries, "join_accepted"),
                    "join_alternative_evaluated": stat_sum(entries, "join_alternative_evaluated"),
                    "join_alternative_accepted": stat_sum(entries, "join_alternative_accepted"),
                    "guides_truncated": stat_sum(entries, "guides_truncated"),
                },
                "compactness": {
                    "total_guides": sum(m["compactness"]["guide_count"] for _, m in entries),
                    "total_length": sum(m["compactness"]["total_length"] for _, m in entries),
                    "total_control_points": sum(m["compactness"]["control_points"] for _, m in entries),
                    "total_polyline_vertices": sum(m["compactness"]["polyline_vertices"] for _, m in entries),
                    "median_guide_count": median([m["compactness"]["guide_count"] for _, m in entries]),
                    "median_canonical_polyline_json_bytes": median([m["compactness"]["canonical_polyline_json_bytes"] for _, m in entries]),
                },
            }
        aggregates["runtime"][gname] = g

    # Ablation summary.
    abl_models = sorted(model_results.keys())
    ident = [mid for mid in abl_models if model_results[mid]["ablation"].get("guides_identical")]
    mism = [mid for mid in abl_models if not model_results[mid]["ablation"].get("guides_identical")]
    def sum_field(field):
        vals = []
        for mid in abl_models:
            v = model_results[mid]["ablation"].get(field)
            if isinstance(v, (int, float)):
                vals.append(v)
        return sum(vals)
    aggregates["ablation"] = {
        "models": len(abl_models),
        "models_with_identical_router_on_off_guides": len(ident),
        "models_with_different_router_on_off_guides": mism,
        "sum_join_accepted_on": sum_field("join_accepted_on"),
        "sum_join_accepted_off": sum_field("join_accepted_off"),
        "sum_candidate_joins_on": sum_field("candidate_joins_on"),
        "sum_candidate_joins_off": sum_field("candidate_joins_off"),
        "sum_join_alternative_evaluated_on": sum_field("join_alternative_evaluated_on"),
        "sum_join_alternative_accepted_on": sum_field("join_alternative_accepted_on"),
        "median_routing_ms_on": median([model_results[mid]["ablation"].get("routing_ms_on_median") for mid in abl_models]),
        "median_routing_ms_off": median([model_results[mid]["ablation"].get("routing_ms_off_median") for mid in abl_models]),
    }

    if have_baseline_bin:
        ok = [mid for mid, v in byte_identity.items() if v["byte_identical"]]
        bad = [mid for mid, v in byte_identity.items() if not v["byte_identical"]]
        aggregates["byte_identity"] = {
            "comparison": "default (no -profile) stdout of new binary vs binary built from 6338275",
            "models_checked": len(byte_identity),
            "byte_identical_count": len(ok),
            "mismatch_models": bad,
            "details": byte_identity,
        }
    else:
        aggregates["byte_identity"] = {"models_checked": 0, "note": "baseline 6338275 binary not supplied"}

    results = {
        "meta": meta,
        "models": model_results,
        "aggregates": aggregates,
        "raw_files": sorted(os.path.relpath(p, ROOT) for p in raw_saved),
    }
    save_json(args.out, results)
    print("wrote", args.out)


if __name__ == "__main__":
    main()

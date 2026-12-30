#!/usr/bin/env python3
"""Validate extracted feature guides against analytic synthetic truth and CC0 refs.

Stdlib only. Builds the Go CLIs, runs deterministic extraction, evaluates
synthetic precision/recall/coverage/endpoint/tangent/residual/fold-bridge
metrics, profiles rejection counts and timings, evaluates the read-only CC0
fixed references (recording SHA256), and checks the existing decision branch
on available fixed references.

Outputs validation.json and raw reports under raw/.
"""
import argparse
import hashlib
import json
import math
import os
import pathlib
import shutil
import statistics
import struct
import subprocess
import sys
import tempfile

HERE = pathlib.Path(__file__).resolve().parent
REPO = HERE.parents[2]
FIX = HERE / "fixtures"
RAW = HERE / "raw"
CC0_DIR = pathlib.Path("/mnt/allflash/deshimator-qa/inputs/cc0")
CC0_T_DIR = pathlib.Path("/mnt/allflash/deshimator-qa/inputs/cc0_transformed")
DECISION_REF = REPO / "research/holdouts/feature-routing/results.jsonl"


def sha256_file(path):
    h = hashlib.sha256()
    with open(path, "rb") as f:
        for chunk in iter(lambda: f.read(1 << 20), b""):
            h.update(chunk)
    return h.hexdigest()


def run(cmd, env=None, timeout=600):
    p = subprocess.run(cmd, stdout=subprocess.PIPE, stderr=subprocess.PIPE,
                       cwd=str(REPO), env=env, timeout=timeout)
    if p.returncode != 0:
        raise RuntimeError("command failed (%d): %s\n%s" % (
            p.returncode, " ".join(map(str, cmd)), p.stderr.decode("utf-8", "replace")[:2000]))
    return p


def go_env(tmpdir):
    env = os.environ.copy()
    env["TMPDIR"] = tmpdir
    env["TMP"] = tmpdir
    env["TEMP"] = tmpdir
    env.setdefault("GOCACHE", os.path.join(tmpdir, "gocache"))
    env.setdefault("GOPATH", os.path.join(tmpdir, "gopath"))
    return env


def build_cli(tmpdir, env):
    bin_guides = os.path.join(tmpdir, "feature-guides")
    bin_route = os.path.join(tmpdir, "feature-route")
    run(["go", "build", "-o", bin_guides, "./cmd/feature-guides"], env=env)
    run(["go", "build", "-o", bin_route, "./cmd/feature-route"], env=env)
    return bin_guides, bin_route


def read_stl(path):
    data = open(path, "rb").read()
    if len(data) < 84:
        raise ValueError("short STL")
    n = struct.unpack("<I", data[80:84])[0]
    if 84 + n * 50 != len(data):
        # ASCII STL fallback
        tris = []
        cur = []
        for line in data.decode("utf-8", "replace").splitlines():
            w = line.split()
            if len(w) >= 4 and w[0] == "vertex":
                cur.append(tuple(float(x) for x in w[1:4]))
                if len(cur) == 3:
                    tris.append(tuple(cur))
                    cur = []
        return tris
    tris = []
    for i in range(n):
        vals = struct.unpack("<12fH", data[84 + 50 * i:84 + 50 * (i + 1)])
        tris.append((tuple(vals[3:6]), tuple(vals[6:9]), tuple(vals[9:12])))
    return tris


def bbox_points(points):
    lo = [min(p[k] for p in points) for k in range(3)]
    hi = [max(p[k] for p in points) for k in range(3)]
    return lo, hi


def bbox_dist(b1, b2):
    s = 0.0
    for k in range(3):
        d = max(b1[0][k] - b2[1][k], b2[0][k] - b1[1][k], 0.0)
        s += d * d
    return math.sqrt(s)


def norm_poly(samples, closed):
    pts = [tuple(float(x) for x in p) for p in samples]
    if not pts:
        return []
    if len(pts) > 2 and math.dist(pts[0], pts[-1]) < 1e-12:
        pts = pts[:-1]
    if closed:
        pts = pts + [pts[0]]
    return pts


def point_poly_dist(p, poly):
    if not poly:
        return float("inf")
    if len(poly) == 1:
        return math.dist(p, poly[0])
    best = float("inf")
    px, py, pz = p
    for i in range(len(poly) - 1):
        a, b = poly[i], poly[i + 1]
        abx, aby, abz = b[0] - a[0], b[1] - a[1], b[2] - a[2]
        l2 = abx * abx + aby * aby + abz * abz
        if l2 <= 1e-30:
            d2 = (px - a[0]) ** 2 + (py - a[1]) ** 2 + (pz - a[2]) ** 2
        else:
            t = ((px - a[0]) * abx + (py - a[1]) * aby + (pz - a[2]) * abz) / l2
            if t < 0.0:
                t = 0.0
            elif t > 1.0:
                t = 1.0
            qx, qy, qz = a[0] + t * abx, a[1] + t * aby, a[2] + t * abz
            d2 = (px - qx) ** 2 + (py - qy) ** 2 + (pz - qz) ** 2
        d = math.sqrt(d2)
        if d < best:
            best = d
    return best


def median(vals):
    if not vals:
        return 0.0
    return float(statistics.median(vals))


def mean(vals):
    if not vals:
        return 0.0
    return float(sum(vals) / len(vals))


def angle_deg(a, b):
    na = math.sqrt(sum(x * x for x in a))
    nb = math.sqrt(sum(x * x for x in b))
    if na <= 1e-18 or nb <= 1e-18:
        return 0.0
    c = sum(a[k] * b[k] for k in range(3)) / (na * nb)
    c = max(-1.0, min(1.0, c))
    return math.degrees(math.acos(c))


def evaluate_synthetic(gt, report, diag, match_tol_frac=0.02, cov_tols=(0.005, 0.01)):
    gt_guides = gt.get("guides", [])
    ex_guides = report.get("guides", [])
    match_tol = match_tol_frac * diag
    # polyline representations
    gt_polys = []
    for g in gt_guides:
        pts = norm_poly(g.get("samples") or [], bool(g.get("closed", False)))
        gt_polys.append(pts)
    ex_polys = []
    for g in ex_guides:
        samples = g.get("samples") or g.get("route_samples") or g.get("controls") or []
        pts = norm_poly(samples, bool(g.get("closed", False)))
        ex_polys.append(pts)
    gt_bbox = [bbox_points(p) if p else ([0, 0, 0], [0, 0, 0]) for p in gt_polys]
    ex_bbox = [bbox_points(p) if p else ([0, 0, 0], [0, 0, 0]) for p in ex_polys]
    cov_min = [[float("inf")] * len(p) for p in gt_polys]
    pairs = []
    for gi, gpts in enumerate(gt_polys):
        if not gpts:
            continue
        for ei, epts in enumerate(ex_polys):
            if not epts:
                continue
            if bbox_dist(gt_bbox[gi], ex_bbox[ei]) > match_tol:
                continue
            g2e = [point_poly_dist(p, epts) for p in gpts]
            for si, d in enumerate(g2e):
                if d < cov_min[gi][si]:
                    cov_min[gi][si] = d
            e2g = [point_poly_dist(p, gpts) for p in epts]
            gmax, emax = max(g2e), max(e2g)
            pair_max = max(gmax, emax)
            if pair_max <= match_tol:
                comb = g2e + e2g
                pairs.append((pair_max, median(comb), gi, ei, gmax, emax))
    pairs.sort(key=lambda x: (x[0], x[2], x[3]))
    matched_gt = {}
    matched_ex = {}
    matched = []
    for pair in pairs:
        _, _, gi, ei, _, _ = pair
        if gi in matched_gt or ei in matched_ex:
            continue
        matched_gt[gi] = ei
        matched_ex[ei] = gi
        matched.append(pair)
    coverage = {}
    for frac in cov_tols:
        tol = frac * diag
        key = "coverage_%spct" % ("0p5" if frac == 0.005 else "1")
        if frac == 0.005:
            key = "coverage_0p5pct"
        elif frac == 0.01:
            key = "coverage_1pct"
        else:
            key = "coverage_%g" % frac
        covs = []
        for gi, gpts in enumerate(gt_polys):
            if not gpts:
                covs.append(0.0)
                continue
            covered = sum(1 for d in cov_min[gi] if d <= tol)
            covs.append(covered / len(gpts))
        coverage[key] = mean(covs)
    deviations_max = []
    deviations_median = []
    deviations_max_norm = []
    deviations_median_norm = []
    endpoint_errs = []
    endpoint_errs_norm = []
    tangent_errs = []
    circle_center_errs = []
    circle_radius_errs = []
    circle_center_norm = []
    circle_radius_norm = []
    for pair_max, pair_med, gi, ei, gmax, emax in matched:
        deviations_max.append(pair_max)
        deviations_median.append(pair_med)
        deviations_max_norm.append(pair_max / diag if diag else 0.0)
        deviations_median_norm.append(pair_med / diag if diag else 0.0)
        gg, eg = gt_guides[gi], ex_guides[ei]
        if not gg.get("closed", False) and gg.get("start") is not None and gg.get("end") is not None and \
           eg.get("start") is not None and eg.get("end") is not None:
            gs, ge = gg["start"], gg["end"]
            es, ee = eg["start"], eg["end"]
            gst, get = gg.get("start_tangent", [0, 0, 0]), gg.get("end_tangent", [0, 0, 0])
            est, eet = eg.get("start_tangent", [0, 0, 0]), eg.get("end_tangent", [0, 0, 0])
            optA = max(math.dist(es, gs), math.dist(ee, ge))
            optB = max(math.dist(es, ge), math.dist(ee, gs))
            if optA <= optB:
                e_err = optA
                t0 = angle_deg(est, gst)
                t1 = angle_deg(eet, get)
            else:
                e_err = optB
                t0 = angle_deg(est, [-x for x in get])
                t1 = angle_deg(eet, [-x for x in gst])
            endpoint_errs.append(e_err)
            endpoint_errs_norm.append(e_err / diag if diag else 0.0)
            tangent_errs.extend([t0, t1])
        if gg.get("closed", False) and gg.get("kind") == "circle" and eg.get("kind") == "circle" and \
           gg.get("center") is not None and eg.get("center") is not None:
            ce = math.dist(gg["center"], eg["center"])
            re = abs(float(gg.get("radius", 0)) - float(eg.get("radius", 0)))
            circle_center_errs.append(ce)
            circle_radius_errs.append(re)
            circle_center_norm.append(ce / diag if diag else 0.0)
            circle_radius_norm.append(re / diag if diag else 0.0)
    unmatched_ex = [ei for ei in range(len(ex_guides)) if ei not in matched_ex]
    spurious_short = 0
    unmatched_lens = []
    for ei in unmatched_ex:
        lf = float(ex_guides[ei].get("length", 0.0)) / diag if diag else 0.0
        unmatched_lens.append(lf)
        if lf <= 0.02:
            spurious_short += 1
    gt_count = len(gt_guides)
    ex_count = len(ex_guides)
    recall = len(matched_gt) / gt_count if gt_count else 0.0
    precision = len(matched_ex) / ex_count if ex_count else (1.0 if gt_count == 0 else 0.0)
    f1 = (2 * precision * recall / (precision + recall)) if (precision + recall) > 0 else 0.0
    return {
        "diagonal": diag,
        "match_tolerance_fraction": match_tol_frac,
        "gt_count": gt_count,
        "extracted_count": ex_count,
        "matched_gt": len(matched_gt),
        "matched_extracted": len(matched_ex),
        "unmatched_gt": gt_count - len(matched_gt),
        "unmatched_extracted": len(unmatched_ex),
        "precision": precision,
        "recall": recall,
        "f1": f1,
        "coverage": coverage,
        "deviation_max": max(deviations_max) if deviations_max else 0.0,
        "deviation_median": median(deviations_median),
        "deviation_max_fraction": max(deviations_max_norm) if deviations_max_norm else 0.0,
        "deviation_median_fraction": median(deviations_median_norm),
        "endpoint_count": len(endpoint_errs),
        "endpoint_error_median": median(endpoint_errs),
        "endpoint_error_max": max(endpoint_errs) if endpoint_errs else 0.0,
        "endpoint_error_median_fraction": median(endpoint_errs_norm),
        "endpoint_error_max_fraction": max(endpoint_errs_norm) if endpoint_errs_norm else 0.0,
        "tangent_error_deg_median": median(tangent_errs),
        "tangent_error_deg_max": max(tangent_errs) if tangent_errs else 0.0,
        "closed_circle_count": len(circle_center_errs),
        "circle_center_error_median_fraction": median(circle_center_norm),
        "circle_center_error_max_fraction": max(circle_center_norm) if circle_center_norm else 0.0,
        "circle_radius_error_median_fraction": median(circle_radius_norm),
        "circle_radius_error_max_fraction": max(circle_radius_norm) if circle_radius_norm else 0.0,
        "spurious_short_chains": spurious_short,
        "unmatched_extracted_max_length_fraction": max(unmatched_lens) if unmatched_lens else 0.0,
    }


def fold_bridge_metrics(stl_path, report):
    tris = read_stl(stl_path)
    # weld and union-find connected components over triangles
    vmap = {}
    verts = []
    faces = []
    for tri in tris:
        ids = []
        for p in tri:
            key = tuple(round(x, 7) for x in p)
            if key not in vmap:
                vmap[key] = len(verts)
                verts.append(key)
            ids.append(vmap[key])
        faces.append(tuple(ids))
    par = list(range(len(faces)))

    def root(x):
        while par[x] != x:
            par[x] = par[par[x]]
            x = par[x]
        return x

    edge_face = {}
    for fi, tri in enumerate(faces):
        for j in range(3):
            a, b = tri[j], tri[(j + 1) % 3]
            k = tuple(sorted([a, b]))
            if k in edge_face:
                ra, rb = root(edge_face[k]), root(fi)
                if ra != rb:
                    par[rb] = ra
            else:
                edge_face[k] = fi
    comps = [root(i) for i in range(len(faces))]

    def point_tri_dist(p, a, b, c):
        # sample point to triangle plane/edges approximate via closest of triangle edges + plane projection
        # brute point-triangle using barycentric projection
        ab = (b[0] - a[0], b[1] - a[1], b[2] - a[2])
        ac = (c[0] - a[0], c[1] - a[1], c[2] - a[2])
        ap = (p[0] - a[0], p[1] - a[1], p[2] - a[2])
        d1 = sum(ab[k] * ap[k] for k in range(3))
        d2 = sum(ac[k] * ap[k] for k in range(3))
        if d1 <= 0 and d2 <= 0:
            return math.dist(p, a)
        bp = (p[0] - b[0], p[1] - b[1], p[2] - b[2])
        d3 = sum(ab[k] * bp[k] for k in range(3))
        d4 = sum(ac[k] * bp[k] for k in range(3))
        if d3 >= 0 and d4 <= d3:
            return math.dist(p, b)
        vc = d1 * d4 - d3 * d2
        if vc <= 0 and d1 >= 0 and d3 <= 0:
            v = d1 / (d1 - d3)
            return math.dist(p, (a[0] + v * ab[0], a[1] + v * ab[1], a[2] + v * ab[2]))
        cp = (p[0] - c[0], p[1] - c[1], p[2] - c[2])
        d5 = sum(ab[k] * cp[k] for k in range(3))
        d6 = sum(ac[k] * cp[k] for k in range(3))
        if d6 >= 0 and d5 <= d6:
            return math.dist(p, c)
        vb = d5 * d2 - d1 * d6
        if vb <= 0 and d2 >= 0 and d6 <= 0:
            w = d2 / (d2 - d6)
            return math.dist(p, (a[0] + w * ac[0], a[1] + w * ac[1], a[2] + w * ac[2]))
        va = d3 * d6 - d5 * d4
        if va <= 0 and (d4 - d3) >= 0 and (d5 - d6) >= 0:
            w = (d4 - d3) / ((d4 - d3) + (d5 - d6))
            return math.dist(p, (b[0] + w * (c[0] - b[0]),
                                 b[1] + w * (c[1] - b[1]),
                                 b[2] + w * (c[2] - b[2])))
        den = 1.0 / (va + vb + vc)
        v = vb * den
        w = vc * den
        q = (a[0] + ab[0] * v + ac[0] * w,
             a[1] + ab[1] * v + ac[1] * w,
             a[2] + ab[2] * v + ac[2] * w)
        return math.dist(p, q)

    def nearest_comp(p):
        best = float("inf")
        best_c = None
        for fi, tri in enumerate(faces):
            a, b, c = (verts[tri[0]], verts[tri[1]], verts[tri[2]])
            d = point_tri_dist(p, a, b, c)
            if d < best:
                best = d
                best_c = comps[fi]
        return best_c

    cross = 0
    samples_checked = 0
    for g in report.get("guides", []):
        samples = g.get("samples") or g.get("route_samples") or []
        cs = set()
        for p in samples:
            cs.add(nearest_comp(tuple(p)))
            samples_checked += 1
        if len(cs) > 1:
            cross += 1
    return {
        "mesh_components": len(set(comps)),
        "guides_checked": len(report.get("guides", [])),
        "samples_checked": samples_checked,
        "cross_component_guides": cross,
        "fold_bridge_false_positives": cross,
    }


def parse_synthetic_gt(path):
    return json.load(open(path))


def run_guide_cli(bin_guides, stl, out_path, env, profile=True):
    cmd = [bin_guides, "-in", str(stl)]
    if profile:
        cmd.append("-profile")
    p = run(cmd, env=env)
    data = p.stdout
    with open(out_path, "wb") as f:
        f.write(data)
    return json.loads(data.decode("utf-8"))


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("--out", default=str(HERE / "validation.json"))
    ap.add_argument("--skip-decision", action="store_true")
    ap.add_argument("--skip-cc0", action="store_true")
    args = ap.parse_args()
    RAW.mkdir(parents=True, exist_ok=True)
    guide_raw = RAW / "guides"
    guide_raw.mkdir(parents=True, exist_ok=True)
    tmpdir = tempfile.mkdtemp(prefix="feature-routes-validate-")
    try:
        env = go_env(tmpdir)
        bin_guides, bin_route = build_cli(tmpdir, env)
        commands = {
            "build_guides": "go build -o <tmp>/feature-guides ./cmd/feature-guides",
            "build_route": "go build -o <tmp>/feature-route ./cmd/feature-route",
            "synthetic_guide": "<feature-guides> -in fixtures/<fixture>.stl -profile",
            "deterministic_check": "<feature-guides> -in fixtures/<fixture>.stl (run twice, compared byte-identical)",
            "decision_available": "<feature-route> -in <available fixed ref> -queries 48 -landmarks 0",
            "generate_fixtures": "python3 gen_guides.py",
            "validate": "python3 validate_routes.py",
        }
        validation = {
            "schema": "feature-routes-validation-v1",
            "notes": [
                "Guides-only source-derived geometric output; no CAD operation intent, solid validity or whole-model reconstruction claim; no DSH curve-field/sign-witness claim.",
                "Synthetic fixtures use analytic ground truth generated independently by gen_guides.py.",
                "CC0 inputs are read-only; SHA256 recorded.",
                "Timings are host wall-clock measurements per call; geometry output without -profile is deterministic.",
            ],
            "commands": commands,
            "determinism": {"models": [], "all_geometry_byte_identical": True},
            "synthetic": {"models": []},
            "cc0": {"models": []},
        }

        # Deterministic geometry output check (without timing fields).
        det_models = []
        for stl in sorted(FIX.glob("*.stl")):
            a = run([bin_guides, "-in", str(stl)], env=env).stdout
            b = run([bin_guides, "-in", str(stl)], env=env).stdout
            same = a == b
            validation["determinism"]["models"].append({
                "fixture": stl.name,
                "sha256_run1": hashlib.sha256(a).hexdigest(),
                "sha256_run2": hashlib.sha256(b).hexdigest(),
                "byte_identical": same,
            })
            if not same:
                validation["determinism"]["all_geometry_byte_identical"] = False
        # Also check a real CC0 model if present.
        cpot = CC0_DIR / "ceramic-pot.stl"
        if cpot.exists():
            a = run([bin_guides, "-in", str(cpot)], env=env).stdout
            b = run([bin_guides, "-in", str(cpot)], env=env).stdout
            same = a == b
            validation["determinism"]["models"].append({
                "fixture": "cc0/ceramic-pot.stl",
                "sha256_run1": hashlib.sha256(a).hexdigest(),
                "sha256_run2": hashlib.sha256(b).hexdigest(),
                "byte_identical": same,
            })
            if not same:
                validation["determinism"]["all_geometry_byte_identical"] = False

        # Synthetic ground truth evaluation.
        syn_models = []
        for gt_path in sorted(FIX.glob("*.json")):
            if gt_path.name == "manifest.json":
                continue
            gt = parse_synthetic_gt(gt_path)
            stl = gt_path.with_suffix(".stl")
            if not stl.exists():
                continue
            name = gt_path.stem
            report = run_guide_cli(bin_guides, stl, guide_raw / (name + ".json"), env, profile=True)
            diag = report.get("normalized_diagonal", 0.0) * report.get("normalize_scale", 0.0)
            entry = {
                "fixture": name,
                "shape": gt.get("shape"),
                "variant": gt.get("variant"),
                "stl": str(stl.relative_to(REPO)),
                "sha256": sha256_file(stl),
                "raw_report": str((guide_raw / (name + ".json")).relative_to(REPO)),
                "supported": report.get("supported"),
                "rejection_reason": report.get("rejection_reason"),
                "report": {
                    "vertices": report.get("vertices"),
                    "triangles": report.get("triangles"),
                    "feature_edges": report.get("feature_edges"),
                    "feature_vertices": report.get("feature_vertices"),
                    "junctions": report.get("junctions"),
                    "boundary_edges": report.get("boundary_edges"),
                    "crease_edges": report.get("crease_edges"),
                    "plane_transition_edges": report.get("plane_transition_edges"),
                    "curvature_transition_edges": report.get("curvature_transition_edges"),
                    "multiscale_edges": report.get("multiscale_edges"),
                    "sections": report.get("sections"),
                    "chains": report.get("chains"),
                    "loops": report.get("loops"),
                    "short_sections_rejected": report.get("short_sections_rejected"),
                    "evidence_sections_rejected": report.get("evidence_sections_rejected"),
                    "kink_splits": report.get("kink_splits"),
                    "smooth_seeds": report.get("smooth_seeds"),
                    "smooth_lines": report.get("smooth_lines"),
                    "smooth_lines_rejected": report.get("smooth_lines_rejected"),
                    "candidate_joins": report.get("candidate_joins"),
                    "join_component_rejected": report.get("join_component_rejected"),
                    "join_lower_bound_rejected": report.get("join_lower_bound_rejected"),
                    "join_budget_rejected": report.get("join_budget_rejected"),
                    "join_fold_gap_rejected": report.get("join_fold_gap_rejected"),
                    "join_evidence_rejected": report.get("join_evidence_rejected"),
                    "join_duplicate": report.get("join_duplicate"),
                    "join_accepted": report.get("join_accepted"),
                    "join_alternative_evaluated": report.get("join_alternative_evaluated"),
                    "join_alternative_accepted": report.get("join_alternative_accepted"),
                    "guides_truncated": report.get("guides_truncated"),
                    "lines": report.get("lines"),
                    "arcs": report.get("arcs"),
                    "circles": report.get("circles"),
                    "splines": report.get("splines"),
                    "total_compact_bytes": report.get("total_compact_bytes"),
                    "total_control_points": report.get("total_control_points"),
                    "total_segments": report.get("total_segments"),
                    "guide_count": len(report.get("guides") or []),
                    "guides_by_kind_source": {},
                    "timings_ms": {
                        "input_check": report.get("input_check_ms"),
                        "route_graph": report.get("route_graph_ms"),
                        "chain_prep": report.get("chain_prep_ms"),
                        "evidence": report.get("evidence_ms"),
                        "section": report.get("section_ms"),
                        "smooth": report.get("smooth_ms"),
                        "routing": report.get("routing_ms"),
                        "fit": report.get("fit_ms"),
                        "total": report.get("total_ms"),
                    },
                },
            }
            bykind = {}
            for g in report.get("guides") or []:
                k = "%s/%s" % (g.get("kind"), g.get("source"))
                bykind[k] = bykind.get(k, 0) + 1
            entry["report"]["guides_by_kind_source"] = dict(sorted(bykind.items()))
            if gt.get("guides"):
                e = evaluate_synthetic(gt, report, diag)
                entry["ground_truth"] = e
            if gt.get("shape") == "close_folds":
                entry["fold_check"] = fold_bridge_metrics(stl, report)
            syn_models.append(entry)
        validation["synthetic"]["models"] = syn_models

        # Synthetic summary (analytic-ground-truth shapes only).
        gt_models = [m for m in syn_models if "ground_truth" in m]
        def agg(key, sub=None):
            vals = []
            for m in gt_models:
                if sub:
                    vals.append(m["ground_truth"][sub][key])
                else:
                    vals.append(m["ground_truth"][key])
            return vals
        total_gt = sum(m["ground_truth"]["gt_count"] for m in gt_models)
        total_ex = sum(m["ground_truth"]["extracted_count"] for m in gt_models)
        total_mgt = sum(m["ground_truth"]["matched_gt"] for m in gt_models)
        total_mex = sum(m["ground_truth"]["matched_extracted"] for m in gt_models)
        prec = total_mex / total_ex if total_ex else 0.0
        rec = total_mgt / total_gt if total_gt else 0.0
        f1 = 2 * prec * rec / (prec + rec) if (prec + rec) else 0.0
        fold_models = [m for m in syn_models if "fold_check" in m]
        validation["synthetic"]["summary"] = {
            "gt_models": len(gt_models),
            "total_gt_guides": total_gt,
            "total_extracted_guides": total_ex,
            "total_matched_gt": total_mgt,
            "total_matched_extracted": total_mex,
            "micro_precision": prec,
            "micro_recall": rec,
            "micro_f1": f1,
            "macro_precision": mean(agg("precision")),
            "macro_recall": mean(agg("recall")),
            "macro_f1": mean(agg("f1")),
            "coverage_mean": mean([m["ground_truth"]["coverage"]["coverage_1pct"] for m in gt_models]),
            "coverage_0p5pct_mean": mean([m["ground_truth"]["coverage"]["coverage_0p5pct"] for m in gt_models]),
            "deviation_median_fraction_mean": mean(agg("deviation_median_fraction")),
            "deviation_max_fraction_max": max(agg("deviation_max_fraction")) if gt_models else 0.0,
            "endpoint_error_median_fraction_max": max(agg("endpoint_error_median_fraction")) if gt_models else 0.0,
            "endpoint_error_max_fraction_max": max(agg("endpoint_error_max_fraction")) if gt_models else 0.0,
            "tangent_error_deg_median_max": max(agg("tangent_error_deg_median")) if gt_models else 0.0,
            "tangent_error_deg_max_max": max(agg("tangent_error_deg_max")) if gt_models else 0.0,
            "spurious_short_chains_total": sum(m["ground_truth"]["spurious_short_chains"] for m in gt_models),
            "sum_join_alternative_evaluated": sum(m["report"].get("join_alternative_evaluated") or 0 for m in syn_models),
            "sum_join_alternative_accepted": sum(m["report"].get("join_alternative_accepted") or 0 for m in syn_models),
            "unmatched_extracted_total": sum(m["ground_truth"]["unmatched_extracted"] for m in gt_models),
            "unmatched_gt_total": sum(m["ground_truth"]["unmatched_gt"] for m in gt_models),
            "total_compact_bytes": sum(m["report"]["total_compact_bytes"] for m in gt_models),
            "total_control_points": sum(m["report"]["total_control_points"] for m in gt_models),
            "total_segments": sum(m["report"]["total_segments"] for m in gt_models),
            "fold_bridge_false_positives_total": sum(m["fold_check"]["fold_bridge_false_positives"] for m in fold_models),
            "close_folds_guides": [m["report"]["guide_count"] for m in fold_models],
        }

        # CC0 evaluation.
        if not args.skip_cc0:
            cc0_models = []
            files = sorted(list(CC0_DIR.glob("*.stl")) + list(CC0_T_DIR.glob("*.stl")))
            for stl in files:
                rel = str(stl)
                name = ("cc0_" if str(CC0_DIR) in rel else "cc0t_") + stl.stem
                report = run_guide_cli(bin_guides, stl, guide_raw / (name + ".json"), env, profile=True)
                diag = report.get("normalized_diagonal", 0.0) * report.get("normalize_scale", 0.0)
                guides = report.get("guides") or []
                rf = [float(g["residuals"].get("residual_fraction", 0.0)) for g in guides]
                os_frac = [float(g["residuals"].get("on_surface_max", 0.0)) / diag if diag else 0.0 for g in guides]
                ho_frac = [float(g["residuals"].get("held_out_max", 0.0)) / diag if diag else 0.0 for g in guides]
                tw_frac = [float(g["residuals"].get("two_way_max", 0.0)) / diag if diag else 0.0 for g in guides]
                kinds = {}
                for g in guides:
                    k = "%s/%s" % (g.get("kind"), g.get("source"))
                    kinds[k] = kinds.get(k, 0) + 1
                entry = {
                    "id": stl.stem,
                    "path": str(stl),
                    "read_only_input": True,
                    "sha256": sha256_file(stl),
                    "raw_report": str((guide_raw / (name + ".json")).relative_to(REPO)),
                    "supported": report.get("supported"),
                    "rejection_reason": report.get("rejection_reason"),
                    "vertices": report.get("vertices"),
                    "triangles": report.get("triangles"),
                    "feature_edges": report.get("feature_edges"),
                    "feature_vertices": report.get("feature_vertices"),
                    "junctions": report.get("junctions"),
                    "sections": report.get("sections"),
                    "chains": report.get("chains"),
                    "loops": report.get("loops"),
                    "short_sections_rejected": report.get("short_sections_rejected"),
                    "evidence_sections_rejected": report.get("evidence_sections_rejected"),
                    "candidate_joins": report.get("candidate_joins"),
                    "join_component_rejected": report.get("join_component_rejected"),
                    "join_lower_bound_rejected": report.get("join_lower_bound_rejected"),
                    "join_budget_rejected": report.get("join_budget_rejected"),
                    "join_fold_gap_rejected": report.get("join_fold_gap_rejected"),
                    "join_evidence_rejected": report.get("join_evidence_rejected"),
                    "join_duplicate": report.get("join_duplicate"),
                    "join_accepted": report.get("join_accepted"),
                    "join_alternative_evaluated": report.get("join_alternative_evaluated"),
                    "join_alternative_accepted": report.get("join_alternative_accepted"),
                    "guides_truncated": report.get("guides_truncated"),
                    "guide_count": len(guides),
                    "lines": report.get("lines"),
                    "arcs": report.get("arcs"),
                    "circles": report.get("circles"),
                    "splines": report.get("splines"),
                    "guides_by_kind_source": dict(sorted(kinds.items())),
                    "total_compact_bytes": report.get("total_compact_bytes"),
                    "total_control_points": report.get("total_control_points"),
                    "total_segments": report.get("total_segments"),
                    "residual_fraction_max": max(rf) if rf else 0.0,
                    "residual_fraction_median": median(rf),
                    "on_surface_max_fraction_median": median(os_frac),
                    "on_surface_max_fraction_max": max(os_frac) if os_frac else 0.0,
                    "held_out_max_fraction_median": median(ho_frac),
                    "held_out_max_fraction_max": max(ho_frac) if ho_frac else 0.0,
                    "two_way_max_fraction_median": median(tw_frac),
                    "two_way_max_fraction_max": max(tw_frac) if tw_frac else 0.0,
                    "timings_ms": {
                        "input_check": report.get("input_check_ms"),
                        "route_graph": report.get("route_graph_ms"),
                        "chain_prep": report.get("chain_prep_ms"),
                        "evidence": report.get("evidence_ms"),
                        "section": report.get("section_ms"),
                        "smooth": report.get("smooth_ms"),
                        "routing": report.get("routing_ms"),
                        "fit": report.get("fit_ms"),
                        "total": report.get("total_ms"),
                    },
                }
                cc0_models.append(entry)
            validation["cc0"]["models"] = cc0_models
            supp = [m for m in cc0_models if m["supported"]]
            rej = [m for m in cc0_models if not m["supported"]]
            all_guides = [m for m in supp if m["guide_count"] > 0]
            validation["cc0"]["summary"] = {
                "models_total": len(cc0_models),
                "supported": len(supp),
                "rejected": len(rej),
                "rejected_ids": [m["id"] for m in rej],
                "total_guides": sum(m["guide_count"] for m in supp),
                "median_guides": median([m["guide_count"] for m in supp]),
                "total_compact_bytes": sum(m["total_compact_bytes"] for m in supp),
                "total_control_points": sum(m["total_control_points"] for m in supp),
                "median_residual_fraction_max": median([m["residual_fraction_max"] for m in all_guides]),
                "max_residual_fraction_max": max([m["residual_fraction_max"] for m in all_guides]) if all_guides else 0.0,
                "median_on_surface_max_fraction_max": median([m["on_surface_max_fraction_max"] for m in all_guides]),
                "median_two_way_max_fraction_max": median([m["two_way_max_fraction_max"] for m in all_guides]),
                "sum_short_sections_rejected": sum(m["short_sections_rejected"] or 0 for m in supp),
                "sum_evidence_sections_rejected": sum(m["evidence_sections_rejected"] or 0 for m in supp),
                "sum_join_component_rejected": sum(m["join_component_rejected"] or 0 for m in supp),
                "sum_join_lower_bound_rejected": sum(m["join_lower_bound_rejected"] or 0 for m in supp),
                "sum_join_budget_rejected": sum(m["join_budget_rejected"] or 0 for m in supp),
                "sum_join_fold_gap_rejected": sum(m["join_fold_gap_rejected"] or 0 for m in supp),
                "sum_join_evidence_rejected": sum(m["join_evidence_rejected"] or 0 for m in supp),
                "sum_join_duplicate": sum(m["join_duplicate"] or 0 for m in supp),
                "sum_join_accepted": sum(m["join_accepted"] or 0 for m in supp),
                "sum_guides_truncated": sum(m["guides_truncated"] or 0 for m in supp),
                "median_fit_ms": median([m["timings_ms"]["fit"] for m in supp]),
                "median_total_ms": median([m["timings_ms"]["total"] for m in supp]),
                "references": {
                    m["id"]: {
                        "sha256": m["sha256"],
                        "supported": m["supported"],
                        "guide_count": m["guide_count"],
                        "guides_by_kind_source": m["guides_by_kind_source"],
                        "total_compact_bytes": m["total_compact_bytes"],
                        "residual_fraction_max": m["residual_fraction_max"],
                        "timings_ms": m["timings_ms"],
                    } for m in cc0_models
                    if m["id"] in ("simple-gear-wheel", "ceramic-pot", "ceramic-pot_rot37_scale_trans",
                                   "simple-gear-wheel_rot37_scale_trans")
                },
            }

        # Decision branch exactness and timing on available fixed references.
        if not args.skip_decision:
            fixed_lines = [json.loads(l) for l in open(DECISION_REF) if l.strip()]
            fixed0 = [x for x in fixed_lines if x.get("landmarks", 0) == 0]
            fixed_queries = sum(x["report"]["Queries"] for x in fixed0)
            fixed_mismatch = sum(x["report"]["Mismatches"] for x in fixed0)
            decision = {
                "fixed25_reference_file": str(DECISION_REF.relative_to(REPO)),
                "fixed25_reference_landmark0_models": len(fixed0),
                "fixed25_reference_queries": fixed_queries,
                "fixed25_reference_mismatches": fixed_mismatch,
                "fixed25_reference_exact": fixed_queries == 1008 and fixed_mismatch == 0,
                "available_rerun": {},
                "absent_fixed_refs_note": "standard-armadillo, standard-fandisk, standard-rocker-arm, standard-spot, standard-stanford-bunny inputs are not present under /mnt/allflash/deshimator-qa/inputs on this host; the frozen 25-ref results.jsonl has 1008 queries / 0 mismatches and feature_routing.go was not modified.",
            }
            ref_by_sha = {x["sha256"]: x for x in fixed0}
            avail_files = []
            if CC0_DIR.exists():
                avail_files += sorted(CC0_DIR.glob("*.stl"))
            if CC0_T_DIR.exists():
                avail_files += sorted(CC0_T_DIR.glob("*.stl"))
            syn_dir = pathlib.Path("/mnt/allflash/deshimator-qa/inputs/synthetic")
            if syn_dir.exists():
                avail_files += sorted(syn_dir.glob("*.stl"))
            raw_lines = []
            tot = {"models": 0, "supported": 0, "queries": 0, "mismatches": 0,
                   "feasible": 0, "component_rejected": 0, "lower_bound_rejected": 0,
                   "strong_accepted": 0, "bounded_accepted": 0, "bounded_rejected": 0,
                   "baseline_popped": 0, "branch_popped": 0,
                   "baseline_ms": 0.0, "branch_ms": 0.0,
                   "graph_ms": 0.0, "input_check_ms": 0.0,
                   "baseline_median_us": [], "branch_median_us": [],
                   "baseline_p95_us": [], "branch_p95_us": []}
            matched_reference = 0
            for stl in avail_files:
                sha = sha256_file(stl)
                p = run([bin_route, "-in", str(stl), "-queries", "48", "-landmarks", "0"], env=env)
                rep = json.loads(p.stdout.decode("utf-8"))
                raw_lines.append({
                    "id": stl.stem, "path": str(stl), "sha256": sha,
                    "landmarks": 0, "exit": 0, "report": rep,
                })
                tot["models"] += 1
                if rep.get("Supported"):
                    tot["supported"] += 1
                    tot["queries"] += rep.get("Queries", 0)
                    tot["mismatches"] += rep.get("Mismatches", 0)
                    tot["feasible"] += rep.get("Feasible", 0)
                    tot["component_rejected"] += rep.get("ComponentRejected", 0)
                    tot["lower_bound_rejected"] += rep.get("LowerBoundRejected", 0)
                    tot["strong_accepted"] += rep.get("StrongAccepted", 0)
                    tot["bounded_accepted"] += rep.get("BoundedAccepted", 0)
                    tot["bounded_rejected"] += rep.get("BoundedRejected", 0)
                    tot["baseline_popped"] += rep.get("BaselinePopped", 0)
                    tot["branch_popped"] += rep.get("BranchPopped", 0)
                    tot["baseline_ms"] += rep.get("BaselineMS", 0.0)
                    tot["branch_ms"] += rep.get("BranchMS", 0.0)
                    tot["graph_ms"] += rep.get("GraphMS", 0.0)
                    tot["input_check_ms"] += rep.get("InputCheckMS", 0.0)
                    tot["baseline_median_us"].append(rep.get("BaselineMedianUS", 0.0))
                    tot["branch_median_us"].append(rep.get("BranchMedianUS", 0.0))
                    tot["baseline_p95_us"].append(rep.get("BaselineP95US", 0.0))
                    tot["branch_p95_us"].append(rep.get("BranchP95US", 0.0))
                    if sha in ref_by_sha:
                        matched_reference += 1
            decision["available_rerun"] = {
                "models": tot["models"],
                "supported": tot["supported"],
                "queries": tot["queries"],
                "mismatches": tot["mismatches"],
                "feasible": tot["feasible"],
                "component_rejected": tot["component_rejected"],
                "lower_bound_rejected": tot["lower_bound_rejected"],
                "strong_accepted": tot["strong_accepted"],
                "bounded_accepted": tot["bounded_accepted"],
                "bounded_rejected": tot["bounded_rejected"],
                "baseline_popped": tot["baseline_popped"],
                "branch_popped": tot["branch_popped"],
                "branch_pop_reduction": (1.0 - tot["branch_popped"] / tot["baseline_popped"]) if tot["baseline_popped"] else 0.0,
                "baseline_query_ms": tot["baseline_ms"],
                "branch_query_ms": tot["branch_ms"],
                "query_speedup": (tot["baseline_ms"] / tot["branch_ms"]) if tot["branch_ms"] else 0.0,
                "input_check_ms": tot["input_check_ms"],
                "graph_ms": tot["graph_ms"],
                "common_input_graph_ms": tot["input_check_ms"] + tot["graph_ms"],
                "baseline_full_pipeline_ms": tot["input_check_ms"] + tot["graph_ms"] + tot["baseline_ms"],
                "branch_full_pipeline_ms": tot["input_check_ms"] + tot["graph_ms"] + tot["branch_ms"],
                "full_pipeline_speedup": ((tot["input_check_ms"] + tot["graph_ms"] + tot["baseline_ms"]) /
                                          (tot["input_check_ms"] + tot["graph_ms"] + tot["branch_ms"]))
                                         if (tot["input_check_ms"] + tot["graph_ms"] + tot["branch_ms"]) else 0.0,
                "median_per_model_median_us_baseline": median(tot["baseline_median_us"]),
                "median_per_model_median_us_branch": median(tot["branch_median_us"]),
                "median_per_model_p95_us_baseline": median(tot["baseline_p95_us"]),
                "median_per_model_p95_us_branch": median(tot["branch_p95_us"]),
                "models_with_frozen_reference_result": matched_reference,
            }
            with open(RAW / "decision_available.jsonl", "w") as f:
                for row in raw_lines:
                    f.write(json.dumps(row, sort_keys=True) + "\n")
            validation["decision"] = decision

        with open(args.out, "w") as f:
            json.dump(validation, f, indent=2, sort_keys=True)
            f.write("\n")
        print("wrote", args.out)
        return 0
    finally:
        shutil.rmtree(tmpdir, ignore_errors=True)


if __name__ == "__main__":
    sys.exit(main())

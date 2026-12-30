#!/usr/bin/env python3
"""Independent feature-guide metrics (standard library only).

Definitions (fixed before running; no per-model tuning):
  * Coordinates are source mesh units.  All distance tolerances and errors are
    fractions of the source mesh vertex bounding-box diagonal D.
  * Tolerance set: 0.5%, 1%, 2% of D (i.e. 0.005D, 0.01D, 0.02D).
  * Curves are polylines (closed polylines have an implicit last->first
    segment).  Length coverage is measured by splitting every polyline segment
    into ceil(L / step) equal pieces with step = 0.00125*D (0.125% of D) and
    evaluating distance at piece midpoints weighted by piece length.  This is
    a deterministic sampled approximation with step <= tol/4 for all three
    tolerances.
  * Precision(tol) = covered extracted length / total extracted length;
    Recall(tol) = covered truth length / total truth length.
    FP length = extracted length - covered extracted length;
    FN length = truth length - covered truth length.
    If both lengths are zero P=R=F1=1; if only prediction is empty P=R=F1=0.
  * Per-curve GT match: a truth curve matches when >=50% of its length is
    within tolerance of the union of extracted guides.  Per-guide match uses
    the symmetric >=50% rule on an extracted guide.
  * Junction fidelity: junctions are clusters of open-curve endpoints within
    the tolerance radius (union-find over endpoint points).  Degree is the
    number of curve endpoints in the cluster.  A junction is considered a
    junction for scoring when degree >= 2.  GT and detected junction clusters
    are matched greedily one-to-one by nearest center within the same
    tolerance radius; both 'any degree' and 'exact degree' matches are
    reported.  Interior T-junctions are not counted.
  * Loop fidelity: a closed GT curve matches a closed guide when both have
    >=50% of their own length within tolerance of the other (mutual 50%
    coverage).  Union coverage of closed GT curves is also reported.
  * Endpoint/tangent error: for open GT curves mutually matched (both >=50%
    coverage) with one open extracted guide, orientation-agnostic endpoint
    error = min(max(endpoint distances forward), max(reverse)) / D; tangent
    error = angle between corresponding endpoint tangents (degrees).
    Explicit start/end/tangent fields are used when present, otherwise the
    first/last non-degenerate polyline segment defines the tangent.
  * Size matching (pairwise): equal guide count N = min(count_A,count_B),
    longest-first whole guides; equal total length L = min(total_len_A,
    total_len_B), longest-first whole guides that fit without exceeding L
    (reported actual kept length).  No partial guide cutting.
"""
import json
import math
import re

import benchlib as bl


TOLS = (0.005, 0.01, 0.02)
TOL_KEYS = {0.005: "0.5pct", 0.01: "1pct", 0.02: "2pct"}
STEP_FRAC = 0.00125


# ---------------------------------------------------------------------------
# Conversion of each source into the common curve representation
# ---------------------------------------------------------------------------

def _canon_curve(points, closed, **extra):
    pts, closed = bl.normalize_curve_points(points, bool(closed))
    c = {
        "points": pts,
        "closed": closed,
        "length": bl.polyline_length(pts, closed),
    }
    c.update(extra)
    return c


def curves_from_go_report(report):
    """feature-guides JSON -> common curve list."""
    out = []
    if not report.get("supported"):
        return out
    for g in (report.get("guides") or []):
        pts = g.get("samples") or g.get("controls") or []
        if len(pts) < 2:
            if g.get("start") is not None and g.get("end") is not None:
                pts = [g["start"], g["end"]]
            else:
                continue
        closed = bool(g.get("closed", False))
        extra = {
            "id": g.get("id", len(out)),
            "kind": g.get("kind", ""),
            "source": g.get("source", ""),
            "control_points": g.get("control_points", len(pts)),
            "segments": g.get("segments", 0),
            "compact_bytes": g.get("compact_bytes", 0),
        }
        for key in ("start", "end", "start_tangent", "end_tangent", "center", "axis"):
            if g.get(key) is not None:
                extra[key] = tuple(float(x) for x in g[key])
        if g.get("radius") is not None:
            extra["radius"] = float(g["radius"])
        out.append(_canon_curve(pts, closed, **extra))
    return out


def curves_from_baseline_report(report):
    out = []
    for g in (report.get("guides") or []):
        pts = g.get("points") or []
        if len(pts) < 2:
            continue
        closed = bool(g.get("closed", False))
        extra = {
            "id": g.get("id", len(out)),
            "kind": g.get("kind", "polyline"),
            "source": g.get("source", report.get("method", "")),
            "control_points": g.get("control_points", len(pts)),
            "segments": g.get("segments", 0),
        }
        out.append(_canon_curve(pts, closed, **extra))
    return out


def _parse_yaml_flow_list(text):
    """Parse a simple numeric YAML flow list such as [1.0, 2.0, 3.0]."""
    return [float(x) for x in re.findall(r"[-+]?(?:\d+\.?\d*|\.\d+)(?:[eE][-+]?\d+)?", text)]


def curves_from_abc(obj_path, features_yaml_path):
    """Truth: ABC sharp:true curves, vertices ordered by vert_indices (1-based
    OBJ vertex indices).  Closed iff first index == last index."""
    verts, _ = bl.read_obj(obj_path)
    txt = open(features_yaml_path, "r", errors="replace").read()
    # Curves section is the top-level list between 'curves:' and 'surfaces:'.
    if txt.startswith("curves:"):
        body = txt[len("curves:"):]
    else:
        m = re.search(r"(?m)^curves:\s*$", txt)
        if not m:
            raise ValueError("curves: section not found")
        body = txt[m.end():]
    m2 = re.search(r"(?m)^surfaces:\s*$", body)
    if m2:
        body = body[:m2.start()]
    parts = re.split(r"(?m)^- ", body)
    entries = []
    for p in parts:
        if not p.strip():
            continue
        entries.append("- " + p)
    out = []
    for idx, e in enumerate(entries):
        if "sharp: true" not in e:
            continue
        mt = re.search(r"(?m)^\s*type:\s*(\w+)", e)
        typ = mt.group(1) if mt else "Unknown"
        mv = re.search(r"vert_indices:\s*\[(.*?)\]", e, re.S)
        if not mv:
            continue
        vi = [int(x) for x in re.findall(r"-?\d+", mv.group(1))]
        if len(vi) < 2:
            continue
        pts = []
        ok = True
        for k in vi:
            if k < 1 or k > len(verts):
                ok = False
                break
            pts.append(verts[k - 1])
        if not ok:
            continue
        closed = len(vi) > 1 and vi[0] == vi[-1]
        extra = {
            "id": len(out),
            "kind": typ.lower(),
            "source": "abc_sharp",
            "abc_entry_index": idx,
        }
        ml = re.search(r"location:\s*\[(.*?)\]", e, re.S)
        if ml and typ == "Circle":
            vals = _parse_yaml_flow_list(ml.group(1))
            if len(vals) >= 3:
                extra["center"] = (vals[0], vals[1], vals[2])
            mr = re.search(r"radius:\s*([-+0-9.eE]+)", e)
            if mr:
                extra["radius"] = float(mr.group(1))
        out.append(_canon_curve(pts, closed, **extra))
    return out


def curves_from_fixture_gt(gt_json_path):
    gt = json.load(open(gt_json_path))
    out = []
    for i, g in enumerate(gt.get("guides") or []):
        pts = g.get("samples") or []
        if len(pts) < 2:
            continue
        closed = bool(g.get("closed", False))
        extra = {
            "id": i,
            "kind": g.get("kind", ""),
            "source": g.get("source", "synthetic_gt"),
            "control_points": len(pts),
            "segments": len(pts) - 1 + (1 if closed and len(pts) > 1 else 0),
        }
        for key in ("start", "end", "start_tangent", "end_tangent", "center"):
            if g.get(key) is not None:
                extra[key] = tuple(float(x) for x in g[key])
        if g.get("radius") is not None:
            extra["radius"] = float(g["radius"])
        out.append(_canon_curve(pts, closed, **extra))
    return out


# ---------------------------------------------------------------------------
# Context preparation and evaluation
# ---------------------------------------------------------------------------

def _samples_for_curves(curves, step):
    return [bl.polyline_samples(c["points"], c["closed"], step) for c in curves]


def prepare_truth(truth, diag, step_frac=STEP_FRAC, tols=TOLS):
    step = step_frac * diag
    max_tol = max(tols) * diag
    samples = _samples_for_curves(truth, step)
    grid = bl.PolylineGrid(truth, max_tol) if truth else None
    lengths = [c["length"] for c in truth]
    return {
        "curves": truth,
        "samples": samples,
        "grid": grid,
        "lengths": lengths,
        "total_length": sum(lengths),
        "diag": diag,
        "step": step,
        "max_tol": max_tol,
        "step_frac": step_frac,
        "tols": tols,
    }


def _angle_deg(a, b):
    na = bl.vnorm(a)
    nb = bl.vnorm(b)
    if na <= 1e-18 or nb <= 1e-18:
        return None
    c = bl.vdot(a, b) / (na * nb)
    c = max(-1.0, min(1.0, c))
    return math.degrees(math.acos(c))


def _median(vals):
    if not vals:
        return None
    s = sorted(vals)
    n = len(s)
    if n % 2:
        return s[n // 2]
    return 0.5 * (s[n // 2 - 1] + s[n // 2])


def _cluster_endpoints(curves, radius):
    """Cluster open-curve endpoints within radius.  Returns clusters with
    center, degree (endpoint count), distinct_curves."""
    records = []
    for ci, c in enumerate(curves):
        if c.get("closed"):
            continue
        pts = c["points"]
        if len(pts) < 2:
            continue
        records.append((ci, pts[0]))
        records.append((ci, pts[-1]))
    n = len(records)
    if n == 0:
        return []
    par = list(range(n))

    def root(x):
        while par[x] != x:
            par[x] = par[par[x]]
            x = par[x]
        return x

    def union(a, b):
        ra, rb = root(a), root(b)
        if ra != rb:
            if ra < rb:
                par[rb] = ra
            else:
                par[ra] = rb

    cell = radius if radius > 0 else 1e-12
    inv = 1.0 / cell
    cells = {}
    for i, (_, p) in enumerate(records):
        cx = int(math.floor(p[0] * inv))
        cy = int(math.floor(p[1] * inv))
        cz = int(math.floor(p[2] * inv))
        for dx in (-1, 0, 1):
            for dy in (-1, 0, 1):
                for dz in (-1, 0, 1):
                    ids = cells.get((cx + dx, cy + dy, cz + dz))
                    if not ids:
                        continue
                    for j in ids:
                        q = records[j][1]
                        d = bl.vdist(p, q)
                        if d <= radius:
                            union(i, j)
        cells.setdefault((cx, cy, cz), []).append(i)
    groups = {}
    for i in range(n):
        groups.setdefault(root(i), []).append(records[i])
    clusters = []
    for g in groups.values():
        cx = sum(x[1][0] for x in g) / len(g)
        cy = sum(x[1][1] for x in g) / len(g)
        cz = sum(x[1][2] for x in g) / len(g)
        clusters.append({
            "center": (cx, cy, cz),
            "degree": len(g),
            "distinct_curves": len(set(x[0] for x in g)),
        })
    return clusters


def _match_junctions(gt_clusters, det_clusters, radius, diag):
    gt_j = [c for c in gt_clusters if c["degree"] >= 2]
    det_j = [c for c in det_clusters if c["degree"] >= 2]
    pairs_any = []
    pairs_deg = []
    for gi, g in enumerate(gt_j):
        for di, d in enumerate(det_j):
            dist = bl.vdist(g["center"], d["center"])
            if dist <= radius:
                pairs_any.append((dist, gi, di))
                if g["degree"] == d["degree"]:
                    pairs_deg.append((dist, gi, di))
    def greedy(pairs):
        pairs_sorted = sorted(pairs, key=lambda x: (x[0], x[1], x[2]))
        used_g = set()
        used_d = set()
        matched = []
        for dist, gi, di in pairs_sorted:
            if gi in used_g or di in used_d:
                continue
            used_g.add(gi)
            used_d.add(di)
            matched.append((dist, gi, di))
        return matched
    m_any = greedy(pairs_any)
    m_deg = greedy(pairs_deg)
    gt_hist = {}
    for c in gt_j:
        gt_hist[c["degree"]] = gt_hist.get(c["degree"], 0) + 1
    det_hist = {}
    for c in det_j:
        det_hist[c["degree"]] = det_hist.get(c["degree"], 0) + 1
    dists = [x[0] / diag for x in m_any] if diag > 0 else []
    return {
        "tolerance_radius_fraction_diag": radius / diag if diag > 0 else None,
        "gt_junctions": len(gt_j),
        "gt_degree_histogram": {str(k): v for k, v in sorted(gt_hist.items())},
        "gt_free_endpoint_clusters": sum(1 for c in gt_clusters if c["degree"] == 1),
        "detected_junctions": len(det_j),
        "detected_degree_histogram": {str(k): v for k, v in sorted(det_hist.items())},
        "detected_free_endpoint_clusters": sum(1 for c in det_clusters if c["degree"] == 1),
        "gt_matched_any": len(m_any),
        "gt_matched_any_rate": (len(m_any) / len(gt_j)) if gt_j else None,
        "gt_matched_exact_degree": len(m_deg),
        "gt_matched_exact_degree_rate": (len(m_deg) / len(gt_j)) if gt_j else None,
        "detected_matched_any": len(m_any),
        "detected_matched_any_rate": (len(m_any) / len(det_j)) if det_j else None,
        "detected_matched_exact_degree": len(m_deg),
        "detected_matched_exact_degree_rate": (len(m_deg) / len(det_j)) if det_j else None,
        "matched_center_error_median_fraction": _median(dists),
        "matched_center_error_max_fraction": max(dists) if dists else None,
    }


def _endpoint_and_tangents(c):
    pts = c["points"]
    start = c.get("start")
    end = c.get("end")
    st = c.get("start_tangent")
    et = c.get("end_tangent")
    d_start, d_end, dt_start, dt_end = bl.polyline_end_tangents(pts)
    if start is None:
        start = d_start
    if end is None:
        end = d_end
    if st is None or bl.vnorm(st) <= 1e-18:
        st = dt_start
    if et is None or bl.vnorm(et) <= 1e-18:
        et = dt_end
    return start, end, st, et


def _single_grid_cache():
    return {}


def _coverage_frac(samples, target_curve, tol, cache, cache_key, max_tol, stop_on_tol=True):
    key = (cache_key, cache is not None)
    grid = cache.get(cache_key)
    if grid is None:
        grid = bl.PolylineGrid([target_curve], max_tol)
        cache[cache_key] = grid
    tol2 = tol * tol
    covered = 0.0
    total = 0.0
    for (x, y, z, w) in samples:
        total += w
        d2, _ = grid.query((x, y, z), stop_d2=tol2 if stop_on_tol else None)
        if d2 <= tol2:
            covered += w
    if total <= 0:
        return 0.0
    return covered / total


def _curves_candidate_matches(truth_ctx, pred, pred_samples, pred_grid,
                              truth_samples, truth_grid, truth_q, pred_q,
                              tol, tol2, max_tol, want_closed, max_candidates=12):
    """Find mutual >=50% coverage pairs (GT curve -> pred guide), assigned
    greedily one-to-one by descending min coverage score."""
    pred_single_cache = {}
    truth_single_cache = {}
    all_pairs = []
    for i, tc in enumerate(truth_ctx["curves"]):
        if bool(tc.get("closed")) != want_closed:
            continue
        cand = {}
        for smp, qq in zip(truth_samples[i], truth_q[i]):
            d2, near = qq
            if d2 <= tol2 and near >= 0:
                pc = pred[near]
                if bool(pc.get("closed")) != want_closed:
                    continue
                cand[near] = cand.get(near, 0.0) + smp[3]
        if not cand:
            continue
        cand_list = sorted(cand.items(), key=lambda kv: (-kv[1], kv[0]))[:max_candidates]
        for j, _attr in cand_list:
            if pred[j]["length"] <= 0:
                continue
            frac_gt = _coverage_frac(truth_samples[i], pred[j], tol,
                                     pred_single_cache, j, max_tol)
            if frac_gt < 0.5:
                continue
            frac_pred = _coverage_frac(pred_samples[j], tc, tol,
                                       truth_single_cache, i, max_tol)
            if frac_pred < 0.5:
                continue
            score = min(frac_gt, frac_pred)
            all_pairs.append((score, i, j, frac_gt, frac_pred))
    all_pairs.sort(key=lambda x: (-x[0], x[1], x[2]))
    used_gt = set()
    used_guide = set()
    matches = {}
    for score, i, j, frac_gt, frac_pred in all_pairs:
        if i in used_gt or j in used_guide:
            continue
        used_gt.add(i)
        used_guide.add(j)
        matches[i] = {
            "guide_idx": j,
            "score": score,
            "gt_covered_fraction": frac_gt,
            "guide_covered_fraction": frac_pred,
        }
    return matches


def evaluate_pred(truth_ctx, pred, diag=None, detailed=True, compute_sizeless=True):
    """Evaluate one predicted curve list against prepared truth context."""
    if diag is None:
        diag = truth_ctx["diag"]
    tols = truth_ctx["tols"]
    step = truth_ctx["step"]
    max_tol = truth_ctx["max_tol"]
    truth = truth_ctx["curves"]
    truth_samples = truth_ctx["samples"]
    truth_grid = truth_ctx["grid"]
    truth_lengths = truth_ctx["lengths"]
    truth_total = truth_ctx["total_length"]

    pred_samples = _samples_for_curves(pred, step)
    pred_grid = bl.PolylineGrid(pred, max_tol) if pred else None
    pred_lengths = [c["length"] for c in pred]
    pred_total = sum(pred_lengths)

    min_tol = min(tols) * diag
    stop_d2 = min_tol * min_tol

    # Query truth samples against pred grid (store d2 and nearest pred guide).
    truth_q = []
    if pred_grid is not None:
        for samples in truth_samples:
            q = []
            for (x, y, z, _w) in samples:
                d2, near = pred_grid.query((x, y, z), stop_d2=stop_d2)
                q.append((d2, near))
            truth_q.append(q)
    else:
        for samples in truth_samples:
            truth_q.append([(float("inf"), -1)] * len(samples))

    # Query pred samples against truth grid.
    pred_q = []
    if truth_grid is not None:
        for samples in pred_samples:
            q = []
            for (x, y, z, _w) in samples:
                d2, near = truth_grid.query((x, y, z), stop_d2=stop_d2)
                q.append((d2, near))
            pred_q.append(q)
    else:
        for samples in pred_samples:
            pred_q.append([(float("inf"), -1)] * len(samples))

    tol_abs = [t * diag for t in tols]
    results = {
        "diagonal": diag,
        "step_fraction_of_diagonal": truth_ctx["step_frac"],
        "tolerances": {},
    }
    gt_count = len(truth)
    pred_count = len(pred)

    # Precompute per-curve coverage arrays for all tolerances.
    gt_cov_frac = [[0.0] * gt_count for _ in tols]
    pred_cov_frac = [[0.0] * pred_count for _ in tols]
    for k, tol in enumerate(tol_abs):
        tol2 = tol * tol
        for i, samples in enumerate(truth_samples):
            denom = truth_lengths[i]
            if denom <= 0:
                continue
            cov = 0.0
            for smp, qq in zip(samples, truth_q[i]):
                d2 = qq[0]
                if d2 <= tol2:
                    cov += smp[3]
            gt_cov_frac[k][i] = min(1.0, max(0.0, cov / denom))
        for j, samples in enumerate(pred_samples):
            denom = pred_lengths[j]
            if denom <= 0:
                continue
            cov = 0.0
            for smp, qq in zip(samples, pred_q[j]):
                d2 = qq[0]
                if d2 <= tol2:
                    cov += smp[3]
            pred_cov_frac[k][j] = min(1.0, max(0.0, cov / denom))

    # Detailed pairing per tolerance (endpoint/tangent, loops, circle errors).
    for k, tol in enumerate(tol_abs):
        tol2 = tol * tol
        key = TOL_KEYS[tols[k]]
        truth_covered = sum(gt_cov_frac[k][i] * truth_lengths[i] for i in range(gt_count))
        pred_covered = sum(pred_cov_frac[k][j] * pred_lengths[j] for j in range(pred_count))
        truth_covered = min(truth_total, max(0.0, truth_covered))
        pred_covered = min(pred_total, max(0.0, pred_covered))
        if pred_total > 0:
            precision = min(1.0, max(0.0, pred_covered / pred_total))
        else:
            precision = 1.0 if truth_total == 0 else 0.0
        if truth_total > 0:
            recall = min(1.0, max(0.0, truth_covered / truth_total))
        else:
            recall = 1.0 if pred_total == 0 else 0.0
        f1 = (2 * precision * recall / (precision + recall)) if (precision + recall) > 0 else 0.0
        fp_len = max(0.0, pred_total - pred_covered)
        fn_len = max(0.0, truth_total - truth_covered)
        gt_matched = [i for i in range(gt_count) if gt_cov_frac[k][i] >= 0.5]
        pred_matched = [j for j in range(pred_count) if pred_cov_frac[k][j] >= 0.5]
        entry = {
            "fraction_of_diagonal": tols[k],
            "tolerance_absolute": tol,
            "truth_total_length": truth_total,
            "extracted_total_length": pred_total,
            "truth_covered_length": truth_covered,
            "extracted_covered_length": pred_covered,
            "fp_length": fp_len,
            "fn_length": fn_len,
            "fp_length_fraction_diag": fp_len / diag if diag > 0 else None,
            "fn_length_fraction_diag": fn_len / diag if diag > 0 else None,
            "precision": precision,
            "recall": recall,
            "f1": f1,
            "gt_curves_total": gt_count,
            "gt_curves_matched": len(gt_matched),
            "gt_curve_match_rate": (len(gt_matched) / gt_count) if gt_count else None,
            "extracted_guides_total": pred_count,
            "extracted_guides_matched": len(pred_matched),
            "extracted_guide_match_rate": (len(pred_matched) / pred_count) if pred_count else None,
        }
        if detailed:
            # Junction fidelity.
            gt_clusters = _cluster_endpoints(truth, tol)
            det_clusters = _cluster_endpoints(pred, tol)
            entry["junctions"] = _match_junctions(gt_clusters, det_clusters, tol, diag)

            # Loop fidelity (mutual >=50% coverage closed guide <-> closed GT).
            closed_gt = [c for c in truth if c.get("closed")]
            closed_det = [c for c in pred if c.get("closed")]
            loop_matches = _curves_candidate_matches(
                truth_ctx, pred, pred_samples, pred_grid, truth_samples, truth_grid,
                truth_q, pred_q, tol, tol2, max_tol, want_closed=True)
            union_closed_matched = sum(
                1 for i, c in enumerate(truth)
                if c.get("closed") and gt_cov_frac[k][i] >= 0.5)
            det_closed_matched = set()
            for i, m in loop_matches.items():
                if truth[i].get("closed"):
                    det_closed_matched.add(m["guide_idx"])
            entry["loops"] = {
                "gt_closed_total": len(closed_gt),
                "gt_closed_matched_union_50pct": union_closed_matched,
                "gt_closed_matched_union_rate": (union_closed_matched / len(closed_gt)) if closed_gt else None,
                "gt_closed_matched_single_closed_guide_50pct": len(loop_matches),
                "gt_closed_matched_single_closed_guide_rate": (len(loop_matches) / len(closed_gt)) if closed_gt else None,
                "detected_closed_total": len(closed_det),
                "detected_closed_matched_closed_gt_50pct": len(det_closed_matched),
                "detected_closed_match_rate": (len(det_closed_matched) / len(closed_det)) if closed_det else None,
            }

            # Open-curve endpoint/tangent and circle errors.
            open_matches = _curves_candidate_matches(
                truth_ctx, pred, pred_samples, pred_grid, truth_samples, truth_grid,
                truth_q, pred_q, tol, tol2, max_tol, want_closed=False)
            endpoint_errs = []
            tangent_errs = []
            circle_center_errs = []
            circle_radius_errs = []
            pair_details = []
            for i, m in sorted(open_matches.items()):
                j = m["guide_idx"]
                tc = truth[i]
                pc = pred[j]
                ts, te, tst, tet = _endpoint_and_tangents(tc)
                es, ee, est, eet = _endpoint_and_tangents(pc)
                fwd = max(bl.vdist(es, ts), bl.vdist(ee, te))
                rev = max(bl.vdist(es, te), bl.vdist(ee, ts))
                if fwd <= rev:
                    eerr = fwd
                    a0 = _angle_deg(est, tst)
                    a1 = _angle_deg(eet, tet)
                else:
                    # Guide is oriented opposite to GT: guide start corresponds
                    # to GT end, so it should align with -GT end tangent, and
                    # guide end with -GT start tangent.
                    eerr = rev
                    a0 = _angle_deg(est, (-tet[0], -tet[1], -tet[2]))
                    a1 = _angle_deg(eet, (-tst[0], -tst[1], -tst[2]))
                if diag > 0:
                    endpoint_errs.append(eerr / diag)
                if a0 is not None:
                    tangent_errs.append(a0)
                if a1 is not None:
                    tangent_errs.append(a1)
                pair_details.append({
                    "gt_index": i,
                    "guide_index": j,
                    "endpoint_error_fraction": eerr / diag if diag > 0 else None,
                    "start_tangent_deg": a0,
                    "end_tangent_deg": a1,
                })
            # Circle center/radius errors for matched closed circles/arcs.
            all_matches = dict(loop_matches)
            all_matches.update(open_matches)
            for i, m in all_matches.items():
                tc = truth[i]
                pc = pred[m["guide_idx"]]
                if tc.get("center") is not None and pc.get("center") is not None and \
                   tc.get("radius") is not None and pc.get("radius") is not None:
                    if diag > 0:
                        circle_center_errs.append(bl.vdist(tc["center"], pc["center"]) / diag)
                        circle_radius_errs.append(abs(float(tc["radius"]) - float(pc["radius"])) / diag)
            entry["endpoints"] = {
                "matched_open_pairs": len(open_matches),
                "endpoint_error_median_fraction": _median(endpoint_errs),
                "endpoint_error_max_fraction": max(endpoint_errs) if endpoint_errs else None,
                "tangent_error_deg_median": _median(tangent_errs),
                "tangent_error_deg_max": max(tangent_errs) if tangent_errs else None,
                "circle_center_error_median_fraction": _median(circle_center_errs),
                "circle_center_error_max_fraction": max(circle_center_errs) if circle_center_errs else None,
                "circle_radius_error_median_fraction": _median(circle_radius_errs),
                "circle_radius_error_max_fraction": max(circle_radius_errs) if circle_radius_errs else None,
                "pairs": pair_details,
            }
        results["tolerances"][key] = entry

    results["compactness"] = compactness_summary(pred, diag)
    return results


def compactness_summary(pred, diag):
    poly_records = [{"points": [[round(x, 12) for x in p] for p in c["points"]],
                     "closed": bool(c.get("closed"))} for c in pred]
    poly_json_bytes = len(json.dumps(poly_records, separators=(",", ":")))
    pred_total = sum(c["length"] for c in pred)
    cp = sum(int(c.get("control_points", len(c["points"]))) for c in pred)
    pv = sum(len(c["points"]) for c in pred)
    segs = sum(int(c.get("segments", (len(c["points"]) - 1 + (1 if c.get("closed") else 0)))) for c in pred)
    solver_compact = sum(float(c.get("compact_bytes", 0)) for c in pred) if any("compact_bytes" in c for c in pred) else None
    return {
        "guide_count": len(pred),
        "total_length": pred_total,
        "total_length_fraction_diag": pred_total / diag if diag > 0 else None,
        "control_points": cp,
        "polyline_vertices": pv,
        "segments": segs,
        "solver_reported_compact_bytes": solver_compact,
        "polyline_double_xyz_bytes": 24 * pv,
        "canonical_polyline_json_bytes": poly_json_bytes,
    }


def evaluate_curves(truth, pred, diag, detailed=True):
    ctx = prepare_truth(truth, diag)
    return evaluate_pred(ctx, pred, diag, detailed=detailed)


def truncate_equal_count(curves, n):
    order = sorted(range(len(curves)), key=lambda i: (-curves[i]["length"], i))
    keep = set(order[:n])
    return [c for i, c in enumerate(curves) if i in keep]


def _prefix_cut_curve(curve, keep_len):
    """Return a copy of curve truncated to the first keep_len units of arc
    length (longest-first equal-total-length comparison only)."""
    if keep_len <= 1e-12:
        return None
    if curve["length"] <= keep_len + 1e-9:
        return curve
    pts = curve["points"]
    segs = [(pts[i], pts[i + 1]) for i in range(len(pts) - 1)]
    if curve.get("closed"):
        segs.append((pts[-1], pts[0]))
    out = [pts[0]]
    acc = 0.0
    for a, b in segs:
        L = bl.vdist(a, b)
        if L <= 1e-15:
            continue
        if acc + L <= keep_len + 1e-12:
            out.append(b)
            acc += L
        else:
            t = (keep_len - acc) / L
            if t > 0:
                out.append(bl.vadd(a, bl.vmul(bl.vsub(b, a), t)))
            acc = keep_len
            break
    if len(out) < 2:
        return None
    nc = dict(curve)
    nc["points"] = out
    nc["closed"] = False
    nc["length"] = bl.polyline_length(out, False)
    if "control_points" in nc:
        nc["control_points"] = len(out)
    if "segments" in nc:
        nc["segments"] = len(out) - 1
    nc["truncated_prefix"] = True
    return nc


def truncate_equal_length(curves, target):
    order = sorted(range(len(curves)), key=lambda i: (-curves[i]["length"], i))
    out = []
    total = 0.0
    for i in order:
        if total >= target - 1e-9:
            break
        c = curves[i]
        remain = target - total
        if c["length"] <= remain + 1e-9:
            out.append(c)
            total += c["length"]
        else:
            cut = _prefix_cut_curve(c, remain)
            if cut is not None:
                out.append(cut)
                total += cut["length"]
            break
    return out, total


def size_matched_pair(truth_ctx, curves_a, curves_b, diag):
    """Return equal-count and equal-length size-matched metrics for two
    methods (A = ours, B = baseline).  Returns None if either method has zero
    guides/length."""
    a_len = sum(c["length"] for c in curves_a)
    b_len = sum(c["length"] for c in curves_b)
    if not curves_a or not curves_b or a_len <= 0 or b_len <= 0:
        return None
    out = {}
    N = min(len(curves_a), len(curves_b))
    a_count = truncate_equal_count(curves_a, N)
    b_count = truncate_equal_count(curves_b, N)
    out["equal_guide_count"] = {
        "guide_count_each": N,
        "A": {
            "kept_guide_count": len(a_count),
            "kept_total_length": sum(c["length"] for c in a_count),
            "metrics": evaluate_pred(truth_ctx, a_count, diag, detailed=False),
        },
        "B": {
            "kept_guide_count": len(b_count),
            "kept_total_length": sum(c["length"] for c in b_count),
            "metrics": evaluate_pred(truth_ctx, b_count, diag, detailed=False),
        },
    }
    L = min(a_len, b_len)
    a_len_c, a_kept = truncate_equal_length(curves_a, L)
    b_len_c, b_kept = truncate_equal_length(curves_b, L)
    out["equal_total_length"] = {
        "target_total_length": L,
        "A": {
            "kept_guide_count": len(a_len_c),
            "kept_total_length": a_kept,
            "metrics": evaluate_pred(truth_ctx, a_len_c, diag, detailed=False),
        },
        "B": {
            "kept_guide_count": len(b_len_c),
            "kept_total_length": b_kept,
            "metrics": evaluate_pred(truth_ctx, b_len_c, diag, detailed=False),
        },
    }
    return out

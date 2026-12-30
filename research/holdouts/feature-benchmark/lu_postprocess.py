#!/usr/bin/env python3
"""Independent Lu-style neighboring-surface fitting filter/extension post-process.

Separate process, standard library only, never imports repository solver code.

Fixed parameters (same for every model; no per-model tuning):
  * neighboring-surface support: 2-ring vertex neighborhood around the
    nearest mesh vertex to a curve sample (midpoint samples every 0.5% D);
  * local quadric surface: height field z = c0 + c1 x + c2 y + c3 x^2 +
    c4 x y + c5 y^2 in a local PCA tangent frame fitted to those adjacent
    mesh vertices;
  * filter: drop a guide if median quadric RMS residual / D < 0.05% (a
    smooth single-surface neighborhood -> not a neighboring-surface feature)
    or support fraction (samples with >=6 neighborhood vertices) < 0.5 or
    length < 0.5% D;
  * extension (mode filter_extend): free open endpoints (no other guide
    within 1% D) are extended along the endpoint tangent projected into the
    fitted local quadric tangent plane, in 0.5% D steps, up to 2% D total,
    while the nearest mesh vertex stays within 1% D; extension stops if it
    reaches within 0.5% D of another guide.  No joins/merges are performed.
"""
import argparse
import json
import math
import os
import sys

import benchlib as bl
import metrics as mt


def _power_eigenvectors(pts, origin):
    # covariance matrix of local points relative to origin
    cov = [[0.0] * 3 for _ in range(3)]
    for p in pts:
        x, y, z = p[0] - origin[0], p[1] - origin[1], p[2] - origin[2]
        v = (x, y, z)
        for i in range(3):
            for j in range(3):
                cov[i][j] += v[i] * v[j]
    # deterministic initial vector
    def matvec(v):
        return [sum(cov[i][j] * v[j] for j in range(3)) for i in range(3)]
    def norm(v):
        return math.sqrt(sum(x * x for x in v))
    v = (1.0, 0.37, 0.19)
    for _ in range(40):
        w = matvec(v)
        # reorthogonalize against previous e2 if present
        n = norm(w)
        if n <= 1e-30:
            break
        v = (w[0] / n, w[1] / n, w[2] / n)
    e1 = v
    # deflate
    def dot(a, b):
        return a[0] * b[0] + a[1] * b[1] + a[2] * b[2]
    lam1 = dot(e1, matvec(e1))
    cov2 = [[cov[i][j] - lam1 * e1[i] * e1[j] for j in range(3)] for i in range(3)]
    def matvec2(v0):
        return [sum(cov2[i][j] * v0[j] for j in range(3)) for i in range(3)]
    v = (0.21, 1.0, -0.43)
    # remove component along e1
    dv = dot(v, e1)
    v = (v[0] - dv * e1[0], v[1] - dv * e1[1], v[2] - dv * e1[2])
    n = norm(v)
    if n > 1e-30:
        v = (v[0] / n, v[1] / n, v[2] / n)
    for _ in range(40):
        w = matvec2(v)
        dv = dot(w, e1)
        w = (w[0] - dv * e1[0], w[1] - dv * e1[1], w[2] - dv * e1[2])
        n = norm(w)
        if n <= 1e-30:
            break
        v = (w[0] / n, w[1] / n, w[2] / n)
    e2 = v
    nrm = bl.vcross(e1, e2)
    ln = bl.vnorm(nrm)
    if ln <= 1e-30:
        # fallback tangent frame from a coordinate axis
        a = (1.0, 0.0, 0.0)
        if abs(bl.vdot(a, e1)) > 0.9:
            a = (0.0, 1.0, 0.0)
        e2 = bl.vunit(bl.vsub(a, bl.vmul(e1, bl.vdot(a, e1))))
        nrm = bl.vcross(e1, e2)
        ln = bl.vnorm(nrm)
        if ln <= 1e-30:
            return None
    nrm = (nrm[0] / ln, nrm[1] / ln, nrm[2] / ln)
    return e1, e2, nrm


def _solve6(A, b):
    n = len(b)
    M = [list(A[i]) + [b[i]] for i in range(n)]
    for col in range(n):
        piv = max(range(col, n), key=lambda r: abs(M[r][col]))
        if abs(M[piv][col]) < 1e-18:
            return None
        if piv != col:
            M[col], M[piv] = M[piv], M[col]
        pv = M[col][col]
        for j in range(col, n + 1):
            M[col][j] /= pv
        for r in range(n):
            if r == col:
                continue
            f = M[r][col]
            if f == 0.0:
                continue
            for j in range(col, n + 1):
                M[r][j] -= f * M[col][j]
    return [M[i][n] for i in range(n)]


def fit_local_quadric(pts, origin):
    """Fit height field in local PCA frame with origin at `origin`.
    Returns (coeffs, frame, rms_residual, max_abs_residual) or None."""
    frame = _power_eigenvectors(pts, origin)
    if frame is None:
        return None
    e1, e2, n = frame
    # Build least-squares matrix for 6 coefficients (including c0).
    A = [[0.0] * 6 for _ in range(6)]
    b = [0.0] * 6
    rows = []
    for p in pts:
        d = bl.vsub(p, origin)
        x = bl.vdot(d, e1)
        y = bl.vdot(d, e2)
        z = bl.vdot(d, n)
        row = [1.0, x, y, x * x, x * y, y * y]
        rows.append((row, z))
        for i in range(6):
            b[i] += row[i] * z
            for j in range(6):
                A[i][j] += row[i] * row[j]
    c = _solve6(A, b)
    if c is None:
        return None
    res = []
    for row, z in rows:
        pred = sum(c[i] * row[i] for i in range(6))
        res.append(z - pred)
    rms = math.sqrt(sum(r * r for r in res) / len(res))
    mx = max(abs(r) for r in res)
    return c, frame, rms, mx


class VertexGrid:
    def __init__(self, verts, cell):
        self.verts = verts
        self.cell = float(cell)
        self.inv = 1.0 / self.cell
        self.cells = {}
        for i, p in enumerate(verts):
            key = (int(math.floor(p[0] * self.inv)),
                   int(math.floor(p[1] * self.inv)),
                   int(math.floor(p[2] * self.inv)))
            self.cells.setdefault(key, []).append(i)

    def nearest_vertex(self, p):
        cx = int(math.floor(p[0] * self.inv))
        cy = int(math.floor(p[1] * self.inv))
        cz = int(math.floor(p[2] * self.inv))
        best = -1
        best_d2 = float("inf")
        for ix in (cx - 1, cx, cx + 1):
            for iy in (cy - 1, cy, cy + 1):
                for iz in (cz - 1, cz, cz + 1):
                    ids = self.cells.get((ix, iy, iz))
                    if not ids:
                        continue
                    for vi in ids:
                        q = self.verts[vi]
                        dx = q[0] - p[0]
                        dy = q[1] - p[1]
                        dz = q[2] - p[2]
                        d2 = dx * dx + dy * dy + dz * dz
                        if d2 < best_d2:
                            best_d2 = d2
                            best = vi
        return best, math.sqrt(best_d2) if best >= 0 else float("inf")


def mesh_vertex_adjacency(verts, faces):
    adj = [set() for _ in range(len(verts))]
    for a, b, c in faces:
        if a == b or b == c or a == c:
            continue
        adj[a].add(b); adj[a].add(c)
        adj[b].add(a); adj[b].add(c)
        adj[c].add(a); adj[c].add(b)
    return [sorted(x) for x in adj]


def ring_neighborhood(adj, vi, rings):
    seen = {vi}
    frontier = [vi]
    out = [vi]
    for _ in range(rings):
        nxt = []
        for u in frontier:
            for w in adj[u]:
                if w not in seen:
                    seen.add(w)
                    nxt.append(w)
                    out.append(w)
        frontier = nxt
        if not frontier:
            break
    return out


def filter_and_extend(curves, verts, faces, diag, mode, params):
    adj = mesh_vertex_adjacency(verts, faces)
    cell = params["search_cell_frac"] * diag
    vgrid = VertexGrid(verts, cell)
    step = params["step_frac"] * diag
    min_len = params["min_length_frac"] * diag
    rings = params["support_rings"]
    kept = []
    stats = {
        "input_guides": len(curves),
        "dropped_short": 0,
        "dropped_low_support": 0,
        "dropped_low_residual": 0,
        "kept_after_filter": 0,
        "extended_endpoints": 0,
        "added_extension_length": 0.0,
        "endpoints_considered": 0,
    }
    med_res_all = []
    for c in curves:
        pts = c["points"]
        closed = c.get("closed", False)
        samples = bl.polyline_samples(pts, closed, step)
        if not samples or c["length"] < min_len:
            stats["dropped_short"] += 1
            continue
        residuals = []
        support = 0
        stride = max(1, len(samples) // 400)
        use_samples = samples[::stride]
        for smp in use_samples:
            p = (smp[0], smp[1], smp[2])
            vi, _d = vgrid.nearest_vertex(p)
            if vi < 0:
                continue
            hood = ring_neighborhood(adj, vi, rings)
            if len(hood) < 6:
                continue
            near = [verts[k] for k in hood]
            support += 1
            fit = fit_local_quadric(near, p)
            if fit is None:
                continue
            _c, _frame, rms, mx = fit
            residuals.append(rms / diag if diag > 0 else 0.0)
        if support < max(1, int(0.5 * len(use_samples))) or not residuals:
            stats["dropped_low_support"] += 1
            continue
        med_res = sorted(residuals)[len(residuals) // 2]
        med_res_all.append(med_res)
        if med_res < params["residual_threshold_frac"]:
            stats["dropped_low_residual"] += 1
            continue
        newc = dict(c)
        newc["points"] = list(pts)
        kept.append(newc)
    stats["kept_after_filter"] = len(kept)
    if med_res_all:
        med_res_all.sort()
        stats["median_filter_residual_fraction_min"] = med_res_all[0]
        stats["median_filter_residual_fraction_median"] = med_res_all[len(med_res_all) // 2]
        stats["median_filter_residual_fraction_max"] = med_res_all[-1]

    if mode != "filter_extend" or not kept:
        out = []
        for c in kept:
            pts, closed = bl.normalize_curve_points(c["points"], c.get("closed", False))
            out.append({
                "kind": "polyline", "closed": closed, "source": "lu_filter_extend",
                "points": [list(p) for p in pts],
                "length": bl.polyline_length(pts, closed),
                "control_points": len(pts),
                "segments": len(pts) - 1 + (1 if closed else 0),
            })
        return out, stats

    junc_r = 0.01 * diag
    all_grid = bl.PolylineGrid(kept, max(junc_r, 1e-9))
    max_ext = params["extension_length_frac"] * diag
    step_ext = 0.5 * step
    ext_curves = []
    for ci, c in enumerate(kept):
        pts = list(c["points"])
        closed = c.get("closed", False)
        if closed or len(pts) < 2:
            ext_curves.append((list(pts), closed))
            continue

        def extend_at(point, outward_tangent):
            stats["endpoints_considered"] += 1
            if len(kept) > 1:
                d2_other, _ = all_grid.query(point, skip_ci=ci)
                if d2_other <= junc_r * junc_r:
                    return [], 0.0, False
            vi, _d = vgrid.nearest_vertex(point)
            if vi < 0:
                return [], 0.0, False
            hood = ring_neighborhood(adj, vi, rings)
            if len(hood) < 6:
                return [], 0.0, False
            near = [verts[k] for k in hood]
            fit = fit_local_quadric(near, point)
            if fit is None:
                return [], 0.0, False
            coeffs, frame, _rms, _mx = fit
            e1, e2, nrm = frame
            t = bl.vsub(outward_tangent, bl.vmul(nrm, bl.vdot(outward_tangent, nrm)))
            if bl.vnorm(t) <= 1e-12:
                return [], 0.0, False
            t = bl.vunit(t)
            added = []
            added_len = 0.0
            p_cur = point
            for _ in range(int(math.ceil(max_ext / step_ext))):
                p_new = bl.vadd(p_cur, bl.vmul(t, step_ext))
                d = bl.vsub(p_new, point)
                x = bl.vdot(d, e1)
                y = bl.vdot(d, e2)
                z = (coeffs[0] + coeffs[1] * x + coeffs[2] * y +
                     coeffs[3] * x * x + coeffs[4] * x * y + coeffs[5] * y * y)
                p_proj = bl.vadd(point, bl.vadd(bl.vmul(e1, x), bl.vadd(bl.vmul(e2, y), bl.vmul(nrm, z))))
                vi2, dnear = vgrid.nearest_vertex(p_proj)
                if vi2 < 0 or dnear > 0.01 * diag:
                    break
                if len(kept) > 1:
                    d2o, _ = all_grid.query(p_proj, skip_ci=ci)
                    if d2o <= (0.005 * diag) ** 2:
                        break
                seg = bl.vdist(p_cur, p_proj)
                if seg <= 1e-12:
                    break
                added.append(p_proj)
                added_len += seg
                p_cur = p_proj
            return added, added_len, bool(added)

        _sp, _ep, st, et = bl.polyline_end_tangents(pts)
        add_start, len_start, ex_start = extend_at(pts[0], (-st[0], -st[1], -st[2]))
        add_end, len_end, ex_end = extend_at(pts[-1], et)
        if ex_start:
            stats["extended_endpoints"] += 1
            stats["added_extension_length"] += len_start
        if ex_end:
            stats["extended_endpoints"] += 1
            stats["added_extension_length"] += len_end
        newpts = list(reversed(add_start)) + pts + add_end
        ext_curves.append((newpts, closed))
    out = []
    for pts, closed in ext_curves:
        p2, cl2 = bl.normalize_curve_points(pts, closed)
        if len(p2) < 2:
            continue
        out.append({
            "kind": "polyline", "closed": cl2, "source": "lu_filter_extend",
            "points": [list(p) for p in p2],
            "length": bl.polyline_length(p2, cl2),
            "control_points": len(p2),
            "segments": len(p2) - 1 + (1 if cl2 else 0),
        })
    return out, stats


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("--mesh", required=True)
    ap.add_argument("--report", required=True)
    ap.add_argument("--out", required=True)
    ap.add_argument("--mode", choices=["filter", "filter_extend"], default="filter_extend")
    ap.add_argument("--residual-threshold-frac", type=float, default=0.0005)
    ap.add_argument("--min-length-frac", type=float, default=0.005)
    ap.add_argument("--support-rings", type=int, default=2)
    ap.add_argument("--search-cell-frac", type=float, default=0.05)
    ap.add_argument("--extension-length-frac", type=float, default=0.02)
    ap.add_argument("--step-frac", type=float, default=0.005)
    args = ap.parse_args()
    rep = json.load(open(args.report))
    if "output_scope" in rep or "normalize_scale" in rep:
        curves = mt.curves_from_go_report(rep)
        in_fmt = "feature_guides"
    else:
        curves = mt.curves_from_baseline_report(rep)
        in_fmt = "baseline"
    verts, faces = bl.load_mesh(args.mesh)
    diag = bl.bbox_diag(verts)
    params = {
        "residual_threshold_frac": args.residual_threshold_frac,
        "min_length_frac": args.min_length_frac,
        "support_rings": args.support_rings,
        "search_cell_frac": args.search_cell_frac,
        "extension_length_frac": args.extension_length_frac,
        "step_frac": args.step_frac,
        "mode": args.mode,
    }
    guides, stats = filter_and_extend(curves, verts, faces, diag, args.mode, params)
    result = {
        "method": "lu_surface_" + args.mode,
        "input": args.mesh,
        "report": args.report,
        "input_format": in_fmt,
        "parameters": params,
        "diagonal": diag,
        "stats": stats,
        "guide_count": len(guides),
        "total_length": sum(g["length"] for g in guides),
        "guides": guides,
    }
    os.makedirs(os.path.dirname(os.path.abspath(args.out)) or ".", exist_ok=True)
    with open(args.out, "w") as f:
        json.dump(result, f, separators=(",", ":"))
        f.write("\n")


if __name__ == "__main__":
    main()

#!/usr/bin/env python3
"""Classical fixed-dihedral shared-edge feature-chain baseline.

Separate process; standard library only; never imports repository solver code.

Algorithm (fixed for every model, no per-model tuning, no smoothing):
  1. Load mesh: indexed OBJ (file indices, no position weld) or STL
     (exact position weld, no epsilon).
  2. Compute unit face normals and incidence lists for shared edges.
     Boundary edges (1 face) and non-manifold edges (>2 faces) are excluded
     from feature edges and counted.
  3. A shared edge of exactly two faces is a feature edge iff the angle
     between the two outward face normals is strictly greater than the fixed
     threshold (20 or 30 degrees).
  4. Link feature edges through vertex adjacency.  Vertices whose feature
     degree is not 2 terminate/split chains (degree 1 = free end, degree >2 =
     junction); remaining all-degree-2 cycles are emitted as closed loops.
  5. Emit raw polylines with no length filter and no smoothing.
"""
import argparse
import json
import math
import sys
import time

import benchlib as bl


def extract_dihedral(verts, faces, threshold_deg):
    nf = len(faces)
    normals = [None] * nf
    # edge -> list of face indices
    edge_faces = {}
    nx = [0.0] * nf
    ny = [0.0] * nf
    nz = [0.0] * nf
    for fi, (a, b, c) in enumerate(faces):
        pa = verts[a]
        pb = verts[b]
        pc = verts[c]
        ux = pb[0] - pa[0]
        uy = pb[1] - pa[1]
        uz = pb[2] - pa[2]
        vx = pc[0] - pa[0]
        vy = pc[1] - pa[1]
        vz = pc[2] - pa[2]
        cx = uy * vz - uz * vy
        cy = uz * vx - ux * vz
        cz = ux * vy - uy * vx
        ln = math.sqrt(cx * cx + cy * cy + cz * cz)
        if ln > 1e-300:
            nx[fi] = cx / ln
            ny[fi] = cy / ln
            nz[fi] = cz / ln
            normals[fi] = True
        for u, v in ((a, b), (b, c), (c, a)):
            k = (u, v) if u < v else (v, u)
            edge_faces.setdefault(k, []).append(fi)

    thresh_cos = math.cos(math.radians(threshold_deg))
    boundary_edges = 0
    nonmanifold_edges = 0
    degenerate_faces = 0
    for ok in normals:
        if not ok:
            degenerate_faces += 1
    feature_keys = []
    for k, fs in edge_faces.items():
        if len(fs) == 1:
            boundary_edges += 1
            continue
        if len(fs) != 2:
            nonmanifold_edges += 1
            continue
        f0, f1 = fs[0], fs[1]
        if not normals[f0] or not normals[f1]:
            continue
        dot = nx[f0] * nx[f1] + ny[f0] * ny[f1] + nz[f0] * nz[f1]
        if dot > 1.0:
            dot = 1.0
        elif dot < -1.0:
            dot = -1.0
        ang = math.acos(dot)
        # angle > threshold  <=>  cos(angle) < cos(threshold)
        if dot < thresh_cos:
            feature_keys.append(k)

    feature_keys.sort()
    adj = {}
    for a, b in feature_keys:
        adj.setdefault(a, []).append(b)
        adj.setdefault(b, []).append(a)
    for v in adj:
        adj[v].sort()
    deg = {v: len(adj[v]) for v in adj}

    visited = set()
    chains = []

    def mark(a, b):
        k = (a, b) if a < b else (b, a)
        if k in visited:
            return False
        visited.add(k)
        return True

    # Start from every non-degree-2 vertex, deterministic vertex/neighbor order.
    for v in sorted(adj):
        if deg[v] == 2:
            continue
        for nb in adj[v]:
            k = (v, nb) if v < nb else (nb, v)
            if k in visited:
                continue
            visited.add(k)
            pts = [verts[v], verts[nb]]
            prev = v
            cur = nb
            while deg[cur] == 2:
                nbrs = adj[cur]
                nxt = nbrs[0] if nbrs[0] != prev else nbrs[1]
                kk = (cur, nxt) if cur < nxt else (nxt, cur)
                if kk in visited:
                    break
                visited.add(kk)
                pts.append(verts[nxt])
                prev, cur = cur, nxt
            chains.append((pts, False))

    # Remaining edges are all-degree-2 cycles -> closed loops.
    for a, b in feature_keys:
        k = (a, b)
        if k in visited:
            continue
        visited.add(k)
        pts = [verts[a]]
        prev = a
        cur = b
        while cur != a:
            pts.append(verts[cur])
            nbrs = adj[cur]
            nxt = nbrs[0] if nbrs[0] != prev else nbrs[1]
            kk = (cur, nxt) if cur < nxt else (nxt, cur)
            if kk in visited and nxt != a:
                break
            visited.add(kk)
            prev, cur = cur, nxt
        chains.append((pts, True))

    return chains, {
        "vertices": len(verts),
        "faces": nf,
        "boundary_edges": boundary_edges,
        "nonmanifold_edges_skipped": nonmanifold_edges,
        "degenerate_faces": degenerate_faces,
        "feature_edges": len(feature_keys),
    }


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("--in", dest="inp", required=True)
    ap.add_argument("--threshold-deg", type=float, default=20.0)
    ap.add_argument("--out", default="")
    args = ap.parse_args()

    t0 = time.perf_counter()
    verts, faces = bl.load_mesh(args.inp)
    t1 = time.perf_counter()
    chains, stats = extract_dihedral(verts, faces, args.threshold_deg)
    t2 = time.perf_counter()

    guides = []
    total_len = 0.0
    total_verts = 0
    total_segs = 0
    closed_count = 0
    for i, (pts, closed) in enumerate(chains):
        L = bl.polyline_length(pts, closed)
        total_len += L
        total_verts += len(pts)
        total_segs += len(pts) if closed else max(0, len(pts) - 1)
        if closed:
            closed_count += 1
        guides.append({
            "id": i,
            "kind": "polyline",
            "closed": closed,
            "source": "dihedral_chain",
            "points": [list(p) for p in pts],
            "length": L,
            "control_points": len(pts),
            "segments": len(pts) if closed else max(0, len(pts) - 1),
        })

    diag = bl.bbox_diag(verts)
    result = {
        "method": "dihedral_chain",
        "input": args.inp,
        "threshold_deg": args.threshold_deg,
        "parameters": {
            "threshold_rule": "strictly greater than threshold_deg on unit face normals",
            "boundary_edges": "excluded from feature graph",
            "nonmanifold_edges": ">2 incident faces excluded from feature graph",
            "min_length_filter": "none",
            "smoothing": "none",
            "chain_junctions": "vertices with feature-graph degree != 2",
        },
        "diagonal": diag,
        "supported": True,
        "stats": stats,
        "guide_count": len(guides),
        "closed_loops": closed_count,
        "total_length": total_len,
        "total_control_points": total_verts,
        "total_segments": total_segs,
        "compact_bytes_double_xyz": 24 * total_verts,
        "guides": guides,
        "timings": {
            "load_weld_ms": (t1 - t0) * 1000.0,
            "edge_dihedral_chain_ms": (t2 - t1) * 1000.0,
            "internal_total_ms": (t2 - t0) * 1000.0,
        },
    }
    text = json.dumps(result, separators=(",", ":"))
    if args.out:
        with open(args.out, "w") as f:
            f.write(text)
            f.write("\n")
    else:
        sys.stdout.write(text)
        sys.stdout.write("\n")


if __name__ == "__main__":
    main()

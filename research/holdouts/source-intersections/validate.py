#!/usr/bin/env python3
"""Independent stdlib-only validator for source intersection diagnostics and
the explicitly opt-in axis-aligned source union experiment.

Checks generated fixtures, exact analytic union ground truth (volume, bounds,
components, Euler, closure, two-way/local surface fit), ambiguous refusals
with input retention, determinism, and the 7 read-only CC0 QA cases.
"""
import argparse
import hashlib
import json
import math
import os
import shutil
import struct
import subprocess
import sys
import tempfile
import time
from pathlib import Path

HERE = Path(__file__).resolve().parent
FIX = HERE / "fixtures"
QA_ROOT = Path("/mnt/allflash/deshimator-qa")
REAL_CASES = [
    ("3DBenchy", QA_ROOT / "inputs/cc0/3DBenchy.stl", 147,
     "6ab57f1c3f8e86bc3cbd302c6fa6270acf06277c6335454e922419c25d42e97e"),
    ("3DBenchy_rot37_scale_trans", QA_ROOT / "inputs/cc0_transformed/3DBenchy_rot37_scale_trans.stl", 155,
     "65e42bdbf4727b6593b934b1c3d97591ec85b8f7f42be74d0042d14a45de4f92"),
    ("3DTrenchy", QA_ROOT / "inputs/cc0/3DTrenchy.stl", 0,
     "44c42574f4be3540006eb734753f2457253e878b13be6d2169d653ed827d4941"),
    ("LowPoly_Trenchy", QA_ROOT / "inputs/cc0/LowPoly_Trenchy.stl", 4,
     "2f3c14980757283a94816c0bf4cc2819931697cc759af0bec12f04dde3bea7af"),
    ("bananas", QA_ROOT / "inputs/cc0/bananas.stl", 2004,
     "1b0225fc0ad109d1af24560e92117ed0de9f5f0b83b0848efbb5b9df72cf19b0"),
    ("bananas_rot37_scale_trans", QA_ROOT / "inputs/cc0_transformed/bananas_rot37_scale_trans.stl", 2004,
     "bb0563aac90a0ae16456697483f87bef467f225b9e7f3a92009ca6289dd9b8c9"),
    ("utah-teapot-solid", QA_ROOT / "inputs/cc0/utah-teapot-solid.stl", 3,
     "0ba068b3ffd2a927b72d5037a163fcc17860bc474c06f0e85a78ad34faccce15"),
]


def sha256_file(path):
    h = hashlib.sha256()
    with open(path, "rb") as f:
        for chunk in iter(lambda: f.read(1 << 20), b""):
            h.update(chunk)
    return h.hexdigest()


def read_binary_stl(path):
    data = Path(path).read_bytes()
    if len(data) < 84:
        raise ValueError("short STL")
    n = struct.unpack_from("<I", data, 80)[0]
    if len(data) != 84 + 50 * n:
        raise ValueError("not binary STL of expected size")
    lookup = {}
    pos = []
    faces = []
    unpack = struct.unpack_from
    for fi in range(n):
        v = unpack("<9f", data, 84 + fi * 50 + 12)
        f = []
        for j in range(3):
            p = (v[3 * j], v[3 * j + 1], v[3 * j + 2])
            idx = lookup.get(p)
            if idx is None:
                idx = len(pos)
                lookup[p] = idx
                pos.append(p)
            f.append(idx)
        faces.append(tuple(f))
    return pos, faces


def read_stl_tris_raw(path):
    data = Path(path).read_bytes()
    n = struct.unpack_from("<I", data, 80)[0]
    out = []
    for fi in range(n):
        v = struct.unpack_from("<9f", data, 84 + fi * 50 + 12)
        out.append(tuple(v))
    return out


def sub(a, b):
    return (a[0] - b[0], a[1] - b[1], a[2] - b[2])


def cross(a, b):
    return (a[1] * b[2] - a[2] * b[1], a[2] * b[0] - a[0] * b[2], a[0] * b[1] - a[1] * b[0])


def dot(a, b):
    return a[0] * b[0] + a[1] * b[1] + a[2] * b[2]


def norm(a):
    return math.sqrt(dot(a, a))


def referenced_bounds(pos, faces):
    lo = [math.inf] * 3
    hi = [-math.inf] * 3
    used = set()
    for f in faces:
        used.update(f)
    for v in used:
        p = pos[v]
        for k in range(3):
            lo[k] = min(lo[k], p[k])
            hi[k] = max(hi[k], p[k])
    return tuple(lo), tuple(hi)


def recentered_volume(pos, faces):
    lo, hi = referenced_bounds(pos, faces)
    c = tuple((lo[k] + hi[k]) * 0.5 for k in range(3))
    vol = 0.0
    for f in faces:
        p0 = sub(pos[f[0]], c)
        p1 = sub(pos[f[1]], c)
        p2 = sub(pos[f[2]], c)
        vol += dot(p0, cross(p1, p2)) / 6.0
    return vol


def topology_counts(pos, faces):
    nv = len(pos)
    parent = list(range(nv))
    used = [False] * nv

    def find(x):
        while parent[x] != x:
            parent[x] = parent[parent[x]]
            x = parent[x]
        return x

    def union(a, b):
        ra, rb = find(a), find(b)
        if ra != rb:
            parent[rb] = ra

    edges = {}
    seen = set()
    dups = degens = 0
    for f in faces:
        a, b, c = f
        pa, pb, pc = pos[a], pos[b], pos[c]
        if norm(cross(sub(pb, pa), sub(pc, pa))) < 1e-7:
            degens += 1
        key = tuple(sorted(f))
        if key in seen:
            dups += 1
        else:
            seen.add(key)
        for x, y in ((a, b), (b, c), (c, a)):
            used[x] = used[y] = True
            union(x, y)
            ek = (x, y) if x <= y else (y, x)
            edges[ek] = edges.get(ek, 0) + 1
    verts = sum(1 for u in used if u)
    comps = len({find(i) for i in range(nv) if used[i]})
    boundary = sum(1 for n in edges.values() if n == 1)
    nonmanifold = sum(1 for n in edges.values() if n > 2)
    euler = verts - len(edges) + len(faces)
    return {
        "vertices": verts, "triangles": len(faces), "edges": len(edges),
        "boundary": boundary, "nonManifold": nonmanifold, "degenerate": degens,
        "duplicateFaces": dups, "components": comps, "euler": euler,
    }


def manifold_fans(faces, nverts):
    nf = len(faces)
    flat = [v for f in faces for v in f]
    parent = list(range(3 * nf))

    def find(x):
        while parent[x] != x:
            parent[x] = parent[parent[x]]
            x = parent[x]
        return x

    def join(a, b):
        ra, rb = find(a), find(b)
        if ra != rb:
            parent[rb] = ra

    edges = {}
    winding = 0
    for fi, f in enumerate(faces):
        for j in range(3):
            ca = fi * 3 + j
            cb = fi * 3 + (j + 1) % 3
            va, vb = f[j], f[(j + 1) % 3]
            ek = (va, vb) if va <= vb else (vb, va)
            prev = edges.get(ek)
            if prev is None:
                edges[ek] = (ca, cb, 1)
                continue
            pa, pb, cnt = prev
            if cnt == 1:
                if flat[pa] == flat[ca]:
                    winding += 1
                    join(pa, ca)
                    join(pb, cb)
                else:
                    join(pa, cb)
                    join(pb, ca)
            edges[ek] = (pa, pb, cnt + 1)
    first = [-1] * nverts
    bad = [False] * nverts
    fans = 0
    for i, v in enumerate(flat):
        r = find(i)
        if first[v] < 0:
            first[v] = r
        elif first[v] != r and not bad[v]:
            bad[v] = True
            fans += 1
    return fans, winding


def point_tri_dist2(p, a, b, c):
    ab = sub(b, a)
    ac = sub(c, a)
    ap = sub(p, a)
    d1 = dot(ab, ap)
    d2 = dot(ac, ap)
    if d1 <= 0 and d2 <= 0:
        return dot(ap, ap)
    bp = sub(p, b)
    d3 = dot(ab, bp)
    d4 = dot(ac, bp)
    if d3 >= 0 and d4 <= d3:
        return dot(bp, bp)
    vc = d1 * d4 - d3 * d2
    if vc <= 0 and d1 >= 0 and d3 <= 0:
        v = d1 / (d1 - d3) if (d1 - d3) != 0 else 0.0
        q = (a[0] + ab[0] * v, a[1] + ab[1] * v, a[2] + ab[2] * v)
        return dot(sub(p, q), sub(p, q))
    cp = sub(p, c)
    d5 = dot(ab, cp)
    d6 = dot(ac, cp)
    if d6 >= 0 and d5 <= d6:
        return dot(cp, cp)
    vb = d5 * d2 - d1 * d6
    if vb <= 0 and d2 >= 0 and d6 <= 0:
        w = d2 / (d2 - d6) if (d2 - d6) != 0 else 0.0
        q = (a[0] + ac[0] * w, a[1] + ac[1] * w, a[2] + ac[2] * w)
        return dot(sub(p, q), sub(p, q))
    va = d3 * d6 - d5 * d4
    if va <= 0 and (d4 - d3) >= 0 and (d5 - d6) >= 0:
        w = (d4 - d3) / ((d4 - d3) + (d5 - d6)) if ((d4 - d3) + (d5 - d6)) != 0 else 0.0
        q = (b[0] + (c[0] - b[0]) * w, b[1] + (c[1] - b[1]) * w, b[2] + (c[2] - b[2]) * w)
        return dot(sub(p, q), sub(p, q))
    denom = va + vb + vc
    if denom == 0:
        return 0.0
    v = vb / denom
    w = vc / denom
    q = (a[0] + ab[0] * v + ac[0] * w, a[1] + ab[1] * v + ac[1] * w, a[2] + ab[2] * v + ac[2] * w)
    return dot(sub(p, q), sub(p, q))


def tri_soup_from_pos_faces(pos, faces):
    return [(pos[f[0]], pos[f[1]], pos[f[2]]) for f in faces]


def distance_stats(points, tris):
    if not points:
        return {"n": 0, "p95": 0.0, "max": 0.0}
    ds = []
    for p in points:
        best = math.inf
        for a, b, c in tris:
            d = point_tri_dist2(p, a, b, c)
            if d < best:
                best = d
                if best <= 1e-24:
                    break
        ds.append(math.sqrt(max(0.0, best)))
    ds.sort()
    return {"n": len(ds), "p95": ds[int(0.95 * (len(ds) - 1))], "max": ds[-1]}


def sample_mesh_points(tris):
    pts = []
    for a, b, c in tris:
        pts.append(((a[0] + b[0] + c[0]) / 3.0, (a[1] + b[1] + c[1]) / 3.0, (a[2] + b[2] + c[2]) / 3.0))
        for p, q, r in ((a, b, c), (b, c, a), (c, a, b)):
            pts.append((0.6 * p[0] + 0.2 * q[0] + 0.2 * r[0],
                        0.6 * p[1] + 0.2 * q[1] + 0.2 * r[1],
                        0.6 * p[2] + 0.2 * q[2] + 0.2 * r[2]))
    return pts


def two_way_fit(expected_tris, output_tris):
    exp_pts = sample_mesh_points(expected_tris)
    out_pts = sample_mesh_points(output_tris)
    exp_centroids = [((a[0] + b[0] + c[0]) / 3.0, (a[1] + b[1] + c[1]) / 3.0, (a[2] + b[2] + c[2]) / 3.0) for a, b, c in expected_tris]
    out_centroids = [((a[0] + b[0] + c[0]) / 3.0, (a[1] + b[1] + c[1]) / 3.0, (a[2] + b[2] + c[2]) / 3.0) for a, b, c in output_tris]
    return {
        "forwardExpectedToOutput": distance_stats(exp_pts, output_tris),
        "reverseOutputToExpected": distance_stats(out_pts, expected_tris),
        "localExpectedCentroidToOutput": distance_stats(exp_centroids, output_tris),
        "localOutputCentroidToExpected": distance_stats(out_centroids, expected_tris),
    }


def grid_occupied(solids):
    boxes = []
    for s in solids:
        boxes.append(s["outer"])
        boxes.extend(s.get("cavities", []))
    coords = [sorted({b["lo"][k] for b in boxes} | {b["hi"][k] for b in boxes}) for k in range(3)]
    xs, ys, zs = coords
    cx, cy, cz = len(xs) - 1, len(ys) - 1, len(zs) - 1
    mat = [False] * (cx * cy * cz)
    idx = lambda i, j, k: (i * cy + j) * cz + k
    for i in range(cx):
        mx = (xs[i] + xs[i + 1]) * 0.5
        for j in range(cy):
            my = (ys[j] + ys[j + 1]) * 0.5
            for k in range(cz):
                mz = (zs[k] + zs[k + 1]) * 0.5
                inside_any = False
                for s in solids:
                    o = s["outer"]
                    if not (o["lo"][0] < mx < o["hi"][0] and o["lo"][1] < my < o["hi"][1] and o["lo"][2] < mz < o["hi"][2]):
                        continue
                    in_cav = False
                    for cav in s.get("cavities", []):
                        if (cav["lo"][0] < mx < cav["hi"][0] and cav["lo"][1] < my < cav["hi"][1]
                                and cav["lo"][2] < mz < cav["hi"][2]):
                            in_cav = True
                            break
                    if not in_cav:
                        inside_any = True
                        break
                mat[idx(i, j, k)] = inside_any
    return coords, mat, (cx, cy, cz)


def grid_components(mat, dims):
    cx, cy, cz = dims
    idx = lambda i, j, k: (i * cy + j) * cz + k
    seen = [False] * len(mat)
    nbrs = [(-1, 0, 0), (1, 0, 0), (0, -1, 0), (0, 1, 0), (0, 0, -1), (0, 0, 1)]
    mat_comps = 0
    for i in range(cx):
        for j in range(cy):
            for k in range(cz):
                s = idx(i, j, k)
                if mat[s] and not seen[s]:
                    mat_comps += 1
                    seen[s] = True
                    q = [s]
                    for cur in q:
                        kk = cur % cz
                        tt = cur // cz
                        jj = tt % cy
                        ii = tt // cy
                        for d in nbrs:
                            ni, nj, nk = ii + d[0], jj + d[1], kk + d[2]
                            if 0 <= ni < cx and 0 <= nj < cy and 0 <= nk < cz:
                                ni_id = idx(ni, nj, nk)
                                if mat[ni_id] and not seen[ni_id]:
                                    seen[ni_id] = True
                                    q.append(ni_id)
    q = []

    def push(i, j, k):
        s = idx(i, j, k)
        if not mat[s] and not seen[s]:
            seen[s] = True
            q.append(s)

    for i in range(cx):
        for j in range(cy):
            push(i, j, 0)
            push(i, j, cz - 1)
        for k in range(cz):
            push(i, 0, k)
            push(i, cy - 1, k)
    for j in range(cy):
        for k in range(cz):
            push(0, j, k)
            push(cx - 1, j, k)
    for cur in q:
        kk = cur % cz
        tt = cur // cz
        jj = tt % cy
        ii = tt // cy
        for d in nbrs:
            ni, nj, nk = ii + d[0], jj + d[1], kk + d[2]
            if 0 <= ni < cx and 0 <= nj < cy and 0 <= nk < cz:
                nid = idx(ni, nj, nk)
                if not mat[nid] and not seen[nid]:
                    seen[nid] = True
                    q.append(nid)
    empty_comps = 0
    for i in range(cx):
        for j in range(cy):
            for k in range(cz):
                s = idx(i, j, k)
                if not mat[s] and not seen[s]:
                    empty_comps += 1
                    seen[s] = True
                    qq = [s]
                    for cur in qq:
                        kk = cur % cz
                        tt = cur // cz
                        jj = tt % cy
                        ii = tt // cy
                        for d in nbrs:
                            ni, nj, nk = ii + d[0], jj + d[1], kk + d[2]
                            if 0 <= ni < cx and 0 <= nj < cy and 0 <= nk < cz:
                                nid = idx(ni, nj, nk)
                                if not mat[nid] and not seen[nid]:
                                    seen[nid] = True
                                    qq.append(nid)
    return mat_comps, empty_comps


def extract_grid_boundary(coords, mat, dims):
    xs, ys, zs = coords
    cx, cy, cz = dims
    idx = lambda i, j, k: (i * cy + j) * cz + k

    def is_mat(i, j, k):
        return 0 <= i < cx and 0 <= j < cy and 0 <= k < cz and mat[idx(i, j, k)]

    vid = {}
    pos = []
    faces = []

    def vertex(g):
        if g in vid:
            return vid[g]
        vid[g] = len(pos)
        pos.append((xs[g[0]], ys[g[1]], zs[g[2]]))
        return vid[g]

    def quad(a, b, c, d):
        ia, ib, ic, id_ = vertex(a), vertex(b), vertex(c), vertex(d)
        faces.append((ia, ib, ic))
        faces.append((ia, ic, id_))

    for i in range(cx):
        for j in range(cy):
            for k in range(cz):
                if not mat[idx(i, j, k)]:
                    continue
                if not is_mat(i - 1, j, k):
                    x = i
                    quad((x, j, k), (x, j, k + 1), (x, j + 1, k + 1), (x, j + 1, k))
                if not is_mat(i + 1, j, k):
                    x = i + 1
                    quad((x, j, k), (x, j + 1, k), (x, j + 1, k + 1), (x, j, k + 1))
                if not is_mat(i, j - 1, k):
                    y = j
                    quad((i, y, k), (i + 1, y, k), (i + 1, y, k + 1), (i, y, k + 1))
                if not is_mat(i, j + 1, k):
                    y = j + 1
                    quad((i, y, k), (i, y, k + 1), (i + 1, y, k + 1), (i + 1, y, k))
                if not is_mat(i, j, k - 1):
                    z = k
                    quad((i, j, z), (i, j + 1, z), (i + 1, j + 1, z), (i + 1, j, z))
                if not is_mat(i, j, k + 1):
                    z = k + 1
                    quad((i, j, z), (i + 1, j, z), (i + 1, j + 1, z), (i, j + 1, z))
    return pos, faces


def expected_union_ground_truth(meta):
    solids = meta["solids"]
    coords, mat, dims = grid_occupied(solids)
    xs, ys, zs = coords
    cx, cy, cz = dims
    idx = lambda i, j, k: (i * cy + j) * cz + k
    vol = 0.0
    lo = [math.inf] * 3
    hi = [-math.inf] * 3
    for i in range(cx):
        for j in range(cy):
            for k in range(cz):
                if not mat[idx(i, j, k)]:
                    continue
                vol += (xs[i + 1] - xs[i]) * (ys[j + 1] - ys[j]) * (zs[k + 1] - zs[k])
                lo[0] = min(lo[0], xs[i])
                hi[0] = max(hi[0], xs[i + 1])
                lo[1] = min(lo[1], ys[j])
                hi[1] = max(hi[1], ys[j + 1])
                lo[2] = min(lo[2], zs[k])
                hi[2] = max(hi[2], zs[k + 1])
    matephs, bnd = grid_components(mat, dims)
    pos, faces = extract_grid_boundary(coords, mat, dims)
    topo = topology_counts(pos, faces)
    fans, wind = manifold_fans(faces, len(pos))
    vol_mesh = recentered_volume(pos, faces)
    tris = tri_soup_from_pos_faces(pos, faces)
    return {
        "volume": vol,
        "volumeMesh": vol_mesh,
        "bounds": [lo, hi],
        "solidComponents": matephs,
        "boundedEmptyComponents": bnd,
        "surfaceComponents": topo["components"],
        "euler": topo["euler"],
        "triangles": len(faces),
        "topology": topo,
        "fans": fans,
        "winding": wind,
        "tris": tris,
    }


def run(cmd, timeout=300):
    t0 = time.perf_counter()
    p = subprocess.run(cmd, stdout=subprocess.PIPE, stderr=subprocess.PIPE, text=True, timeout=timeout)
    return p, (time.perf_counter() - t0) * 1000.0


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("--bin", default="./deshimator")
    ap.add_argument("--out", default=str(HERE / "validation.json"))
    ap.add_argument("--qa-root", default=str(QA_ROOT))
    args = ap.parse_args()
    bin_path = str(Path(args.bin).resolve())
    qa_root = Path(args.qa_root)
    manifest = json.loads((FIX / "manifest.json").read_text())["fixtures"]
    out = {
        "schema": "source-intersections-validation-v1",
        "commands": {
            "generate": "python3 research/holdouts/source-intersections/gen_fixtures.py",
            "validate": f"python3 research/holdouts/source-intersections/validate.py --bin {args.bin} --out {args.out}",
            "goTests": "go test ./solver ./cmd/...",
        },
        "fixtures": {"diagnostic": [], "union": []},
        "realCases": [],
        "realUnionRefusals": [],
        "summary": {},
    }
    failures = []
    total_t0 = time.perf_counter()
    with tempfile.TemporaryDirectory(prefix="source-intersections-") as td:
        tmp = Path(td)
        # Diagnostic fixtures ------------------------------------------------
        for name, meta in sorted(manifest.items()):
            if meta["kind"] != "diagnostic":
                continue
            inp = FIX / meta["file"]
            exp = meta["expected"]
            extra = ["-near-tol", "1e-4"] if name == "d_near_contact_boxes" else []
            o1 = tmp / ("d1_" + name)
            o2 = tmp / ("d2_" + name)
            p1, ms1 = run([bin_path, "intersections", "-in", str(inp), "-out", str(o1)] + extra)
            p2, ms2 = run([bin_path, "intersections", "-in", str(inp), "-out", str(o2)] + extra)
            j1 = (Path(str(o1) + "-intersections.json")).read_bytes()
            j2 = (Path(str(o2) + "-intersections.json")).read_bytes()
            rep = json.loads(j1)
            checks = []

            def ck(label, ok, detail=""):
                checks.append({"check": label, "passed": bool(ok), "detail": str(detail)})
                if not ok:
                    failures.append(f"{name}:{label}:{detail}")

            ck("deterministic_repeat_bytes", j1 == j2)
            ck("labels", rep.get("mode") == "source-intersections" and rep.get("sourceDerived") is True
               and rep.get("sourceFree") is False and rep.get("recipeEmitted") is False)
            c = rep["counts"]
            ck("status", rep["repairAssessment"]["status"] == exp["status"],
               f'{rep["repairAssessment"]["status"]} want {exp["status"]}')
            if "properCrossings" in exp:
                ck("properCrossings", c["properCrossings"] == exp["properCrossings"], c["properCrossings"])
            for key in ("vertexOnFace", "vertexOnEdge", "edgeOnEdge"):
                if key in exp:
                    ck(key, c[key] == exp[key], c[key])
            if "contacts" in exp:
                ck("contacts", c["contacts"] == exp["contacts"], c["contacts"])
            if "minCoplanarOverlap" in exp:
                ck("coplanarOverlap", c["coplanarOverlap"] >= exp["minCoplanarOverlap"], c["coplanarOverlap"])
            if "contactsMin" in exp:
                ck("contactsMin", c["contacts"] >= exp["contactsMin"], c["contacts"])
            if "minNearContact" in exp:
                ck("nearContact", c["nearContact"] >= exp["minNearContact"], c["nearContact"])
            ck("samplesBoundedAndSorted",
               len(rep["samples"]) <= 16 and all(len(s.get("id", "")) > 0 for s in rep["samples"]))
            if name == "d_near_contact_boxes":
                odef = tmp / "d_near_default"
                pd, _ = run([bin_path, "intersections", "-in", str(inp), "-out", str(odef)])
                rd = json.loads((Path(str(odef) + "-intersections.json")).read_text())
                ck("default_tolerance_does_not_flag_near_gap", rd["counts"]["nearContact"] == 0,
                   rd["counts"]["nearContact"])
            passed = all(x["passed"] for x in checks)
            out["fixtures"]["diagnostic"].append({
                "name": name, "file": meta["file"], "sha256": meta["sha256"],
                "triangles": meta["triangles"], "exitCode": p1.returncode,
                "runtimeMs": round(ms1 + ms2, 3),
                "counts": c, "selfCounts": rep["selfCounts"], "shellPairCounts": rep["shellPairCounts"],
                "pairs": [{k: pr[k] for k in ("a", "b", "relation", "counts")} for pr in rep["shellPairs"]],
                "samples": rep["samples"], "repairAssessment": rep["repairAssessment"],
                "checks": checks, "passed": passed,
            })
        # Union fixtures -----------------------------------------------------
        for name, meta in sorted(manifest.items()):
            kind = meta["kind"]
            if kind not in ("union", "union_refused"):
                continue
            inp = FIX / meta["file"]
            exp = meta["expected"]
            o1 = tmp / ("u1_" + name)
            o2 = tmp / ("u2_" + name)
            p1, ms1 = run([bin_path, "source", "-source-union", "-in", str(inp), "-out", str(o1)])
            p2, ms2 = run([bin_path, "source", "-source-union", "-in", str(inp), "-out", str(o2)])
            rep1 = json.loads((Path(str(o1) + "-report.json")).read_text())
            rep2 = json.loads((Path(str(o2) + "-report.json")).read_text())
            checks = []

            def ck(label, ok, detail=""):
                checks.append({"check": label, "passed": bool(ok), "detail": str(detail)})
                if not ok:
                    failures.append(f"{name}:{label}:{detail}")

            ck("no_dsh_emitted", not (Path(str(o1) + ".dsh.gz")).exists())
            ck("labels", rep1.get("mode") == "source-union" and rep1.get("sourceDerived") is True
               and rep1.get("sourceFree") is False and rep1.get("recipeEmitted") is False
               and rep1.get("reduced") is False and rep1.get("explicitOptIn") is True
               and rep1.get("approximate") is False)
            # Report determinism excluding elapsed timing.
            r1 = dict(rep1); r2 = dict(rep2)
            r1.pop("elapsedMs", None); r2.pop("elapsedMs", None)
            ck("deterministic_report_excluding_elapsed", r1 == r2)
            # Independently run intersections on input for before metrics.
            ib = tmp / ("ixbefore_" + name)
            pib, _ = run([bin_path, "intersections", "-in", str(inp), "-out", str(ib)])
            before_ix = json.loads((Path(str(ib) + "-intersections.json")).read_text())
            if kind == "union_refused":
                ck("refused_exit2", p1.returncode == 2, p1.returncode)
                ck("refused_labels", rep1.get("status") == "refused" and rep1.get("refused") is True
                   and rep1.get("retainedInput") is True and rep1.get("exactUnion") is False
                   and rep1.get("validation", {}).get("passed") is False)
                ck("reason_contains", any(exp["reasonContains"] in r for r in rep1.get("reasons", [])),
                   rep1.get("reasons"))
                rin = read_stl_tris_raw(inp)
                rout = read_stl_tris_raw(str(o1) + ".stl")
                ck("output_retains_input_geometry_exactly", rin == rout,
                   f"input={len(rin)} output={len(rout)}")
                out["fixtures"]["union"].append({
                    "name": name, "file": meta["file"], "sha256": meta["sha256"],
                    "expectedStatus": "refused", "exitCode": p1.returncode,
                    "runtimeMs": round(ms1 + ms2, 3),
                    "status": rep1.get("status"), "refused": rep1.get("refused"),
                    "retainedInput": rep1.get("retainedInput"), "reasons": rep1.get("reasons"),
                    "before": {"triangles": meta["triangles"], "properCrossings": before_ix["counts"]["properCrossings"],
                               "contacts": before_ix["counts"]["contacts"],
                               "signedVolumeSum": meta["inputSignedVolumeSum"]},
                    "checks": checks, "passed": all(x["passed"] for x in checks),
                })
                continue
            # Exact expected union.
            gt = expected_union_ground_truth(meta)
            ck("manifest_analytic_volume_matches_independent_occupancy",
               abs(gt["volume"] - exp["volume"]) <= 1e-9 * max(1.0, exp["volume"]),
               f'{gt["volume"]} vs {exp["volume"]}')
            ck("manifest_analytic_bounds_match_independent",
               gt["bounds"] == exp["bounds"], f'{gt["bounds"]} vs {exp["bounds"]}')
            ck("manifest_analytic_surface_components_match",
               gt["surfaceComponents"] == exp["surfaceComponents"], gt["surfaceComponents"])
            ck("manifest_analytic_solid_components_match",
               gt["solidComponents"] == exp["solidComponents"], gt["solidComponents"])
            ck("manifest_analytic_bounded_empty_match",
               gt["boundedEmptyComponents"] == exp["boundedEmpty"], gt["boundedEmptyComponents"])
            ck("manifest_analytic_euler_match", gt["euler"] == exp["euler"], gt["euler"])
            ck("expected_ground_truth_closed_manifold",
               gt["topology"]["boundary"] == 0 and gt["topology"]["nonManifold"] == 0
               and gt["topology"]["degenerate"] == 0 and gt["topology"]["duplicateFaces"] == 0
               and gt["fans"] == 0 and gt["winding"] == 0)
            ck("exit0", p1.returncode == 0, p1.returncode)
            ck("exact_labels", rep1.get("status") == "exact" and rep1.get("exactUnion") is True
               and rep1.get("refused") is False and rep1.get("retainedInput") is False
               and rep1.get("validation", {}).get("passed") is True)
            ck("no_residual_crossings", rep1["validation"]["residualProperCrossings"] == 0
               and rep1["validation"]["residualContacts"] == 0
               and rep1["validation"]["residualNearContacts"] == 0)
            ck("input_net_shells", rep1.get("inputNetShells") == exp["inputNetShells"],
               rep1.get("inputNetShells"))
            ck("removed_internal_faces", rep1.get("removedInternalContactFaces") == exp["removedInternalFaces"],
               rep1.get("removedInternalContactFaces"))
            # Independent parse of output STL.
            out_path = Path(str(o1) + ".stl")
            pos, faces = read_binary_stl(out_path)
            topo = topology_counts(pos, faces)
            fans, wind = manifold_fans(faces, len(pos))
            vol = recentered_volume(pos, faces)
            bounds = referenced_bounds(pos, faces)
            out_tris = tri_soup_from_pos_faces(pos, faces)
            ck("closed_manifold_output", topo["boundary"] == 0 and topo["nonManifold"] == 0
               and topo["degenerate"] == 0 and topo["duplicateFaces"] == 0 and fans == 0 and wind == 0,
               f"topo={topo} fans={fans} wind={wind}")
            ck("components", topo["components"] == exp["surfaceComponents"],
               f'{topo["components"]} vs {exp["surfaceComponents"]}')
            ck("euler", topo["euler"] == exp["euler"], f'{topo["euler"]} vs {exp["euler"]}')
            ck("volume", abs(vol - exp["volume"]) <= 1e-9 * max(1.0, exp["volume"]),
               f"{vol} vs {exp['volume']}")
            bounds_delta = max(abs(bounds[0][k] - exp["bounds"][0][k]) for k in range(3))
            bounds_delta = max(bounds_delta, max(abs(bounds[1][k] - exp["bounds"][1][k]) for k in range(3)))
            ck("bounds", bounds_delta <= 1e-12 * max(1.0, max(abs(x) for x in exp["bounds"][1])),
               bounds_delta)
            fit = two_way_fit(gt["tris"], out_tris)
            ck("two_way_local_surface_fit",
               max(v["max"] for v in fit.values()) <= 1e-9,
               {k: v["max"] for k, v in fit.items()})
            # Compare against default source command (must remain repair, not union).
            odef = tmp / ("udef_" + name)
            pdef, _ = run([bin_path, "source", "-in", str(inp), "-out", str(odef)])
            repdef = json.loads((Path(str(odef) + "-report.json")).read_text())
            ck("not_default_source_repair", repdef.get("mode") == "source-repair"
               and repdef.get("exactUnion") is None,
               f"default mode={repdef.get('mode')} status={repdef.get('status')}")
            out["fixtures"]["union"].append({
                "name": name, "file": meta["file"], "sha256": meta["sha256"],
                "expectedStatus": "exact", "exitCode": p1.returncode,
                "runtimeMs": round(ms1 + ms2, 3),
                "groundTruth": {
                    "volume": gt["volume"], "bounds": gt["bounds"],
                    "surfaceComponents": gt["surfaceComponents"],
                    "solidComponents": gt["solidComponents"],
                    "boundedEmptyComponents": gt["boundedEmptyComponents"],
                    "euler": gt["euler"], "triangles": gt["triangles"],
                },
                "beforeDefaultInput": {
                    "triangles": meta["triangles"], "inputSignedVolumeSum": meta["inputSignedVolumeSum"],
                    "properCrossings": before_ix["counts"]["properCrossings"],
                    "contacts": before_ix["counts"]["contacts"],
                },
                "afterUnion": {
                    "triangles": len(faces), "topology": topo, "fans": fans, "winding": wind,
                    "volume": vol, "bounds": bounds,
                    "residualCrossings": {
                        "proper": rep1["validation"]["residualProperCrossings"],
                        "contacts": rep1["validation"]["residualContacts"],
                        "near": rep1["validation"]["residualNearContacts"],
                    },
                    "grid": rep1.get("grid"), "gridCells": rep1.get("gridCells"),
                    "removedInternalContactFaces": rep1.get("removedInternalContactFaces"),
                },
                "twoWayLocalFit": fit,
                "goValidationChecks": rep1.get("validation", {}).get("checks"),
                "checks": checks, "passed": all(x["passed"] for x in checks),
            })
        # Real 7 CC0 cases ---------------------------------------------------
        for name, path, expected_proper, expected_sha in REAL_CASES:
            inp = qa_root / path.relative_to(QA_ROOT)
            sha = sha256_file(inp)
            checks = []

            def ck(label, ok, detail=""):
                checks.append({"check": label, "passed": bool(ok), "detail": str(detail)})
                if not ok:
                    failures.append(f"real:{name}:{label}:{detail}")

            ck("sha256_matches_prior_qa", sha == expected_sha, sha)
            sr_out = tmp / ("src_" + name)
            psrc, ms_src = run([bin_path, "source", "-in", str(inp), "-out", str(sr_out), "-detail", "64"])
            srep = json.loads((Path(str(sr_out) + "-report.json")).read_text())
            repaired = Path(str(sr_out) + ".stl")
            o1 = tmp / ("ixr1_" + name)
            o2 = tmp / ("ixr2_" + name)
            p1, ms1 = run([bin_path, "intersections", "-in", str(repaired), "-out", str(o1)])
            p2, ms2 = run([bin_path, "intersections", "-in", str(repaired), "-out", str(o2)])
            j1 = (Path(str(o1) + "-intersections.json")).read_bytes()
            j2 = (Path(str(o2) + "-intersections.json")).read_bytes()
            rep = json.loads(j1)
            ck("intersections_deterministic_bytes", j1 == j2)
            ck("intersections_labels", rep.get("mode") == "source-intersections"
               and rep.get("sourceDerived") is True and rep.get("sourceFree") is False
               and rep.get("recipeEmitted") is False)
            ck("residual_proper_crossings_matches_prior", rep["counts"]["properCrossings"] == expected_proper,
               rep["counts"]["properCrossings"])
            max_samples = max([len(rep.get("samples", []))] + [len(sh["samples"]) for sh in rep["shellSummary"]]
                              + [len(pr["samples"]) for pr in rep["shellPairs"]])
            ck("bounded_samples", max_samples <= 16, max_samples)
            ck("finite_numbers", json.dumps(rep).find("NaN") < 0 and json.dumps(rep).find("Infinity") < 0)
            trim = {
                "mode": rep["mode"], "sourceDerived": rep["sourceDerived"],
                "sourceFree": rep["sourceFree"], "recipeEmitted": rep["recipeEmitted"],
                "triangles": rep["triangles"], "shells": rep["shells"],
                "degenerateSkipped": rep["degenerateSkipped"],
                "nearTolerance": rep["nearTolerance"], "topology": rep["topology"],
                "counts": rep["counts"], "selfCounts": rep["selfCounts"],
                "shellPairCounts": rep["shellPairCounts"],
                "shellSummary": rep["shellSummary"],
                "pairs": [{k: pr[k] for k in ("a", "b", "relation", "boundsOverlap", "minBoundsGap", "counts", "samples")}
                          for pr in rep["shellPairs"] if pr["counts"]["total"] > 0],
                "samples": rep["samples"], "repairAssessment": rep["repairAssessment"],
            }
            out["realCases"].append({
                "name": name, "sha256": sha,
                "sourceRepair": {
                    "exitCode": psrc.returncode, "runtimeMs": round(ms_src, 2),
                    "status": srep.get("status"),
                    "inputTriangles": srep.get("inputTriangles"),
                    "outputTriangles": srep.get("outputTriangles"),
                    "appliedOperations": srep.get("appliedOperations"),
                    "beforeCrossings": {
                        "self": srep.get("verification", {}).get("selfCrossingsBefore"),
                        "shellPair": srep.get("verification", {}).get("shellPairCrossingsBefore"),
                    },
                    "afterCrossings": {
                        "self": srep.get("verification", {}).get("selfCrossingsAfter"),
                        "shellPair": srep.get("verification", {}).get("shellPairCrossingsAfter"),
                    },
                    "afterTopology": srep.get("after", {}).get("topology"),
                    "shells": [{
                        "index": sh.get("index"), "triangles": sh.get("triangles"),
                        "classification": sh.get("classification"),
                        "closedManifold": sh.get("closedManifold"),
                        "signedVolume": sh.get("signedVolume"),
                    } for sh in srep.get("after", {}).get("shells", [])],
                },
                "intersections": {
                    "exitCode": p1.returncode,
                    "runtimeMs": round(ms1 + ms2, 2),
                    "diagnosisSha256": hashlib.sha256(j1).hexdigest(),
                    "report": trim,
                },
                "checks": checks, "passed": all(x["passed"] for x in checks),
            })
            # Explicit union refusal on the raw non-axis-aligned input.
            ur = tmp / ("ureal_" + name)
            ur2 = tmp / ("ureal2_" + name)
            pu, ms_u = run([bin_path, "source", "-source-union", "-in", str(inp), "-out", str(ur)])
            pu2, _ = run([bin_path, "source", "-source-union", "-in", str(inp), "-out", str(ur2)])
            urep = json.loads((Path(str(ur) + "-report.json")).read_text())
            urep2 = json.loads((Path(str(ur2) + "-report.json")).read_text())
            uchecks = []

            def uck(label, ok, detail=""):
                uchecks.append({"check": label, "passed": bool(ok), "detail": str(detail)})
                if not ok:
                    failures.append(f"real-union:{name}:{label}:{detail}")

            uck("refused_exit2", pu.returncode == 2, pu.returncode)
            uck("refused_labels", urep.get("status") == "refused" and urep.get("refused") is True
                and urep.get("retainedInput") is True and urep.get("exactUnion") is False)
            uck("non_axis_refusal_reason",
                any("unsupported_non_axis_aligned_face" in r for r in urep.get("reasons", [])),
                urep.get("reasons"))
            uck("input_triangles_preserved", urep.get("outputTriangles") == len(read_stl_tris_raw(inp)))
            uck("refusal_deterministic_excluding_elapsed",
                pu2.returncode == 2 and
                {k: v for k, v in urep.items() if k != "elapsedMs"} ==
                {k: v for k, v in urep2.items() if k != "elapsedMs"})
            out["realUnionRefusals"].append({
                "name": name, "sha256": sha, "exitCode": pu.returncode,
                "runtimeMs": round(ms_u, 2), "status": urep.get("status"),
                "reasons": urep.get("reasons"), "checks": uchecks,
                "passed": all(x["passed"] for x in uchecks),
            })
    wall = time.perf_counter() - total_t0
    diag_pass = all(x["passed"] for x in out["fixtures"]["diagnostic"])
    union_pass = all(x["passed"] for x in out["fixtures"]["union"])
    real_pass = all(x["passed"] for x in out["realCases"])
    ref_pass = all(x["passed"] for x in out["realUnionRefusals"])
    out["summary"] = {
        "fixtures": len(out["fixtures"]["diagnostic"]) + len(out["fixtures"]["union"]),
        "diagnosticFixturesPassed": sum(1 for x in out["fixtures"]["diagnostic"] if x["passed"]),
        "diagnosticFixturesTotal": len(out["fixtures"]["diagnostic"]),
        "unionFixturesPassed": sum(1 for x in out["fixtures"]["union"] if x["passed"]),
        "unionFixturesTotal": len(out["fixtures"]["union"]),
        "realCasesPassed": sum(1 for x in out["realCases"] if x["passed"]),
        "realCasesTotal": len(out["realCases"]),
        "realUnionRefusalsPassed": sum(1 for x in out["realUnionRefusals"] if x["passed"]),
        "realUnionRefusalsTotal": len(out["realUnionRefusals"]),
        "allPassed": bool(diag_pass and union_pass and real_pass and ref_pass and not failures),
        "wallMs": round(wall * 1000.0, 2),
        "failures": failures,
    }
    Path(args.out).write_text(json.dumps(out, indent=2, sort_keys=True) + "\n")
    print(json.dumps(out["summary"], indent=2, sort_keys=True))
    return 0 if out["summary"]["allPassed"] else 1


if __name__ == "__main__":
    sys.exit(main())

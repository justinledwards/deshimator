#!/usr/bin/env python3
"""Falsification shapes for cmd/extrudebench at 67ad027 (and later 8c3483e).

chamfered box (convex), stepped block, drafted/tapered block, hollow box with
enclosed cavity, and an open tube (no caps). All written as binary STL.
"""
import hashlib, json, math, os, struct
import numpy as np
import trimesh
from scipy.spatial import ConvexHull

BASE = os.environ.get("DESHIMATOR_QA_ROOT", os.getcwd())
OUT = os.path.join(BASE, "inputs", "falsification")
os.makedirs(OUT, exist_ok=True)
manifest = []


def write_stl(path, verts, faces):
    v = np.asarray(verts, dtype=np.float64)
    f = np.asarray(faces, dtype=np.int64)
    with open(path, "wb") as fh:
        fh.write(b"deshimator falsification shape".ljust(80, b"\0"))
        fh.write(struct.pack("<I", len(f)))
        for a, b, c in f:
            p0, p1, p2 = v[a], v[b], v[c]
            n = np.cross(p1 - p0, p2 - p0)
            ln = np.linalg.norm(n)
            n = n / ln if ln else n
            fh.write(struct.pack("<12fH", *n, *p0, *p1, *p2, 0))


def rec(mid, path, note):
    m = trimesh.load(path, force="stl")
    manifest.append(dict(id=mid, file=os.path.relpath(path, BASE),
                         sha256=hashlib.sha256(open(path, "rb").read()).hexdigest(),
                         triangles=int(len(m.faces)), watertight=bool(m.is_watertight),
                         volume=round(float(m.volume), 3),
                         bounds=[[round(float(x), 3) for x in m.bounds[0]],
                                 [round(float(x), 3) for x in m.bounds[1]]],
                         note=note))
    print(f"{mid:20s} tris={len(m.faces):4d} wt={m.is_watertight} vol={m.volume:.2f} bounds={m.bounds.round(2).tolist()}")


# 1. chamfered box: convex hull of the 24 chamfer-vertex points
a, b, c, t = 20.0, 15.0, 10.0, 3.0
pts = []
for sx in (-1, 1):
    for sy in (-1, 1):
        for sz in (-1, 1):
            pts += [(sx * (a - t), sy * b, sz * c), (sx * a, sy * (b - t), sz * c), (sx * a, sy * b, sz * (c - t))]
pts = np.array(sorted(set(tuple(p) for p in pts)))
hull = ConvexHull(pts)
# orient faces outward: compare face normals with hull.equations normals
faces = hull.simplices.copy()
for i, s in enumerate(faces):
    v0, v1, v2 = pts[s]
    n = np.cross(v1 - v0, v2 - v0)
    if np.dot(n, hull.equations[i][:3]) < 0:
        faces[i] = [s[0], s[2], s[1]]
p = os.path.join(OUT, "chamfered_box.stl"); write_stl(p, pts, faces)
rec("chamfered_box", p, "40x30x20 box with all 12 edges chamfered 3 mm (convex hull, 24 verts)")

# helper: box with a rectangular top feature (boss/step) built from a 3x3 top grid
def box_top_feature(X0, X1, Y0, Y1, Z0, Z1, BX, BY, BZ, sign=1):
    """sign=+1: protrusion above Z1; -1: pocket below Z1 (not used here)."""
    xs = [X0, -BX, BX, X1]; ys = [Y0, -BY, BY, Y1]

    def quad(q):
        return [(q[0], q[1], q[2]), tuple(q[3:6]), tuple(q[6:9]), tuple(q[9:12])]

    quads = []
    # bottom 3x3 grid (-z)
    for i in range(3):
        for j in range(3):
            xa, xb = xs[i], xs[i + 1]; ya, yb = ys[j], ys[j + 1]
            quads.append([(xa, ya, Z0), (xa, yb, Z0), (xb, yb, Z0), (xb, ya, Z0)])
    # 4 sides subdivided to match grid edges
    for xa, xb in zip(xs[:-1], xs[1:]):
        quads.append([(xa, Y0, Z0), (xb, Y0, Z0), (xb, Y0, Z1), (xa, Y0, Z1)])
        quads.append([(xb, Y1, Z0), (xa, Y1, Z0), (xa, Y1, Z1), (xb, Y1, Z1)])
    for ya, yb in zip(ys[:-1], ys[1:]):
        quads.append([(X1, ya, Z0), (X1, yb, Z0), (X1, yb, Z1), (X1, ya, Z1)])
        quads.append([(X0, yb, Z0), (X0, ya, Z0), (X0, ya, Z1), (X0, yb, Z1)])
    # top face 3x3 grid with hole
    for i in range(3):
        for j in range(3):
            if i == 1 and j == 1:
                continue
            xa, xb = xs[i], xs[i + 1]; ya, yb = ys[j], ys[j + 1]
            quads.append([(xa, ya, Z1), (xb, ya, Z1), (xb, yb, Z1), (xa, yb, Z1)])
    # top feature walls and cap (protrusion)
    zt = Z1 + sign * BZ
    quads += [
        [(-BX, -BY, Z1), (BX, -BY, Z1), (BX, -BY, zt), (-BX, -BY, zt)],
        [(BX, BY, Z1), (-BX, BY, Z1), (-BX, BY, zt), (BX, BY, zt)],
        [(BX, -BY, Z1), (BX, BY, Z1), (BX, BY, zt), (BX, -BY, zt)],
        [(-BX, BY, Z1), (-BX, -BY, Z1), (-BX, -BY, zt), (-BX, BY, zt)],
        [(-BX, -BY, zt), (BX, -BY, zt), (BX, BY, zt), (-BX, BY, zt)],
    ]
    verts = []; faces = []
    for q in quads:
        i0 = len(verts); verts += q
        faces += [(i0, i0 + 1, i0 + 2), (i0, i0 + 2, i0 + 3)]
    m = trimesh.Trimesh(vertices=np.array(verts), faces=np.array(faces), process=False)
    m.merge_vertices()
    return m


# 2. stepped block: 40x30 base (z -10..0) + 24x18 top step (z 0..10)
m = box_top_feature(-20, 20, -15, 15, -10, 0, 12, 9, 10)
p = os.path.join(OUT, "stepped_block.stl"); m.export(p)
rec("stepped_block", p, "two-tier step: 40x30x10 base + 24x18x10 upper block")

# 3. drafted (tapered) block: bottom 40x30 at z=-10, top 30x20 at z=10
zb, zt = -10.0, 10.0
b0 = [(-20, -15, zb), (20, -15, zb), (20, 15, zb), (-20, 15, zb)]
t0 = [(-15, -10, zt), (15, -10, zt), (15, 10, zt), (-15, 10, zt)]
verts = b0 + t0
faces = [
    (0, 3, 2), (0, 2, 1),          # bottom -z
    (4, 5, 6), (4, 6, 7),          # top +z
    (0, 1, 5), (0, 5, 4),          # y=-15/-10 side
    (2, 3, 7), (2, 7, 6),          # y=+15/+10 side
    (1, 2, 6), (1, 6, 5),          # x=+20/+15 side
    (3, 0, 4), (3, 4, 7),          # x=-20/-15 side
]
p = os.path.join(OUT, "drafted_block.stl"); write_stl(p, verts, faces)
rec("drafted_block", p, "tapered block: 40x30 bottom -> 30x20 top over 20 mm (10 deg draft)")

# 4. hollow box: outer 40x30x20 shell with fully enclosed 32x22x12 cavity
def box_mesh(x0, x1, y0, y1, z0, z1, invert=False):
    v = np.array([(x0, y0, z0), (x1, y0, z0), (x1, y1, z0), (x0, y1, z0),
                  (x0, y0, z1), (x1, y0, z1), (x1, y1, z1), (x0, y1, z1)], dtype=np.float64)
    q = [(0, 3, 2, 1), (4, 5, 6, 7), (0, 1, 5, 4), (2, 3, 7, 6), (1, 2, 6, 5), (3, 0, 4, 7)]
    f = []
    for a_, b_, c_, d_ in q:
        f += [(a_, b_, c_), (a_, c_, d_)]
    if invert:
        f = [(a_, c_, b_) for (a_, b_, c_) in f]
    return v, f

v1, f1 = box_mesh(-20, 20, -15, 15, -10, 10)
v2, f2 = box_mesh(-16, 16, -11, 11, -6, 6, invert=True)
verts = np.vstack([v1, v2]); faces = list(f1) + [(a + 8, b + 8, c + 8) for a, b, c in f2]
p = os.path.join(OUT, "hollow_box.stl"); write_stl(p, verts, faces)
rec("hollow_box", p, "40x30x20 outer box with fully enclosed 32x22x12 internal cavity")

# 5. open tube: annulus sides only, no end caps (must be declined, not capped)
n = 48; ro, ri, h = 20.0, 8.0, 30.0
verts = []
for rr in (ro, ri):
    for zz in (0.0, h):
        for i in range(n):
            ang = 2 * math.pi * i / n
            verts.append((rr * math.cos(ang), rr * math.sin(ang), zz))
# index: outer bottom 0..n-1, outer top n..2n-1, inner bottom 2n..3n-1, inner top 3n..4n-1
faces = []
for i in range(n):
    j = (i + 1) % n
    faces += [(i, j, n + j), (i, n + j, n + i)]                       # outer wall outward
    faces += [(2 * n + i, 3 * n + j, 2 * n + j), (2 * n + i, 3 * n + i, 3 * n + j)]  # inner wall inward
p = os.path.join(OUT, "open_tube.stl"); write_stl(p, verts, faces)
rec("open_tube", p, "annulus outer/inner walls only, no caps (open boundary)")

json.dump(manifest, open(os.path.join(OUT, "manifest.json"), "w"), indent=2)
print("wrote", len(manifest), "falsification shapes")

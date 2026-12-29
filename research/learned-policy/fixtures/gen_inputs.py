#!/usr/bin/env python3
"""Generate synthetic + transformed inputs for the Deshimator QA matrix.

Uses trimesh 5.2.5 (on PYTHONPATH) with the numpy from ~/audio/uvr/.venv.
Run: PYTHONPATH=... ~/audio/uvr/.venv/bin/python gen_inputs.py
"""
import hashlib, json, os, math
import numpy as np
import trimesh

BASE = os.environ.get("DESHIMATOR_QA_ROOT", os.getcwd())
INP = os.path.join(BASE, "inputs")
CC0 = os.path.join(INP, "cc0")
SYN = os.path.join(INP, "synthetic")
TRS = os.path.join(INP, "cc0_transformed")
os.makedirs(SYN, exist_ok=True)
os.makedirs(TRS, exist_ok=True)

manifest = []


def sha256(path):
    h = hashlib.sha256()
    with open(path, "rb") as f:
        for c in iter(lambda: f.read(1 << 20), b""):
            h.update(c)
    return h.hexdigest()


def record(mid, family, path, note, source=None):
    m = trimesh.load(path, force="stl")
    b = m.bounds
    ext = (b[1] - b[0]).tolist()
    entry = dict(id=mid, family=family, file=os.path.relpath(path, BASE),
                 sha256=sha256(path), bytes=os.path.getsize(path),
                 triangles=int(len(m.faces)), vertices=int(len(m.vertices)),
                 bbox_min=[round(float(v), 6) for v in b[0]],
                 bbox_max=[round(float(v), 6) for v in b[1]],
                 extent=[round(float(v), 6) for v in ext],
                 watertight=bool(m.is_watertight), winding_consistent=bool(m.is_winding_consistent),
                 components=len(m.split(only_watertight=False)) if len(m.faces) < 60000 else None,
                 volume=round(float(m.volume), 4), note=note)
    if source:
        entry["source"] = source
    manifest.append(entry)
    print(f"{mid:44s} tris={len(m.faces):6d} ext={max(ext):8.3f} wt={m.is_watertight} vol={m.volume:12.2f}")


def quads_to_mesh(quads):
    """quads: list of 4-point CCW tuples; returns trimesh.Trimesh from triangle fan."""
    verts = []
    faces = []
    for q in quads:
        i = len(verts)
        verts.extend(q)
        faces.append((i, i + 1, i + 2))
        faces.append((i, i + 2, i + 3))
    return trimesh.Trimesh(vertices=np.array(verts, dtype=np.float64),
                           faces=np.array(faces, dtype=np.int64), process=False)


def box_quads(x0, x1, y0, y1, z0, z1):
    """Outward CCW quads for an axis-aligned box."""
    return [
        [(x0, y0, z0), (x0, y1, z0), (x1, y1, z0), (x1, y0, z0)],   # bottom -z
        [(x0, y0, z1), (x1, y0, z1), (x1, y1, z1), (x0, y1, z1)],   # top +z
        [(x0, y0, z0), (x1, y0, z0), (x1, y0, z1), (x0, y0, z1)],   # y0 -y
        [(x1, y1, z0), (x0, y1, z0), (x0, y1, z1), (x1, y1, z1)],   # y1 +y
        [(x1, y0, z0), (x1, y1, z0), (x1, y1, z1), (x1, y0, z1)],   # x1 +x
        [(x0, y1, z0), (x0, y0, z0), (x0, y0, z1), (x0, y1, z1)],   # x0 -x
    ]


# ---------- synthetic shapes ----------
# exact box 40 x 30 x 20
b = trimesh.creation.box(extents=[40, 30, 20])
p = os.path.join(SYN, "syn_exact_box.stl"); b.export(p)
record("syn_exact_box", "synthetic", p, "axis-aligned 40x30x20 box, 12 triangles, exact planar faces")

# annular bore: tube r_out=20 r_in=8 h=30, 64 sections
a = trimesh.creation.annulus(r_min=8, r_max=20, height=30, sections=64)
p = os.path.join(SYN, "syn_annular_bore.stl"); a.export(p)
record("syn_annular_bore", "synthetic", p, "closed annular cylinder (through bore r=8, r_out=20, h=30)")

# disconnected solids: 3 separate closed components
c1 = trimesh.creation.box(extents=[20, 20, 20]); c1.apply_translation([-45, 0, 0])
c2 = trimesh.creation.icosphere(subdivisions=2, radius=8); c2.apply_translation([0, 0, 6])
c3 = trimesh.creation.box(extents=[20, 10, 12]); c3.apply_translation([45, 0, 0])
d = trimesh.util.concatenate([c1, c2, c3])
p = os.path.join(SYN, "syn_disconnected_solids.stl"); d.export(p)
record("syn_disconnected_solids", "synthetic", p, "3 disconnected closed solids (box, icosphere, box)")

# thin sheet 80 x 50 x 0.8
t = trimesh.creation.box(extents=[80, 50, 0.8])
p = os.path.join(SYN, "syn_thin_sheet.stl"); t.export(p)
record("syn_thin_sheet", "synthetic", p, "thin plate 80x50x0.8 mm (12 tris)")

# small protrusion / cavity: top face is a 3x3 grid around a 4x4 footprint, center cell absent/opened
X0, X1, Y0, Y1, Z0, Z1 = -20.0, 20.0, -15.0, 15.0, -6.0, 6.0
BX, BY, BZ = 2.0, 2.0, 2.0   # bump/pocket half-extents in x,y and height


def top_grid_with_hole():
    """8 quads covering the z=Z1 top face around the hole x[-BX..BX] y[-BY..BY], +z normals."""
    xs = [X0, -BX, BX, X1]
    ys = [Y0, -BY, BY, Y1]
    quads = []
    for i in range(3):
        for j in range(3):
            if i == 1 and j == 1:
                continue
            xa, xb = xs[i], xs[i + 1]
            ya, yb = ys[j], ys[j + 1]
            quads.append([(xa, ya, Z1), (xb, ya, Z1), (xb, yb, Z1), (xa, yb, Z1)])
    return quads


def box_walls_subdivided():
    """Box side walls with top edges split at +-BX / +-BY so they share the top grid vertices."""
    xs = [(X0, -BX), (-BX, BX), (BX, X1)]
    ys = [(Y0, -BY), (-BY, BY), (BY, Y1)]
    q = []
    for xa, xb in xs:
        q.append([(xa, Y0, Z0), (xb, Y0, Z0), (xb, Y0, Z1), (xa, Y0, Z1)])   # -y
        q.append([(xb, Y1, Z0), (xa, Y1, Z0), (xa, Y1, Z1), (xb, Y1, Z1)])   # +y
    for ya, yb in ys:
        q.append([(X1, ya, Z0), (X1, yb, Z0), (X1, yb, Z1), (X1, ya, Z1)])   # +x
        q.append([(X0, yb, Z0), (X0, ya, Z0), (X0, ya, Z1), (X0, yb, Z1)])   # -x
    return q


def bottom_grid():
    xs = [X0, -BX, BX, X1]; ys = [Y0, -BY, BY, Y1]
    quads = []
    for i in range(3):
        for j in range(3):
            xa, xb = xs[i], xs[i + 1]; ya, yb = ys[j], ys[j + 1]
            quads.append([(xa, ya, Z0), (xa, yb, Z0), (xb, yb, Z0), (xb, ya, Z0)])
    return quads


# protrusion: box + 4x4x2 boss on top center
q = bottom_grid()
q += box_walls_subdivided()
q += top_grid_with_hole()
q += [
    [(-BX, -BY, Z1), (BX, -BY, Z1), (BX, -BY, Z1 + BZ), (-BX, -BY, Z1 + BZ)],  # -y wall
    [(BX, BY, Z1), (-BX, BY, Z1), (-BX, BY, Z1 + BZ), (BX, BY, Z1 + BZ)],      # +y wall
    [(BX, -BY, Z1), (BX, BY, Z1), (BX, BY, Z1 + BZ), (BX, -BY, Z1 + BZ)],      # +x wall
    [(-BX, BY, Z1), (-BX, -BY, Z1), (-BX, -BY, Z1 + BZ), (-BX, BY, Z1 + BZ)],  # -x wall
    [(-BX, -BY, Z1 + BZ), (BX, -BY, Z1 + BZ), (BX, BY, Z1 + BZ), (-BX, BY, Z1 + BZ)],  # bump top
]
pm = quads_to_mesh(q)
pm.merge_vertices()
p = os.path.join(SYN, "syn_small_protrusion.stl"); pm.export(p)
record("syn_small_protrusion", "synthetic", p, "40x30x12 box + 4x4x2 boss on top center")

# cavity: box with 4x4x2 blind pocket in top center
cd = 2.0
zb = Z1 - cd
q = bottom_grid()
q += box_walls_subdivided()
q += top_grid_with_hole()
q += [
    [(BX, -BY, zb), (-BX, -BY, zb), (-BX, -BY, Z1), (BX, -BY, Z1)],   # -y wall, normal +y
    [(-BX, BY, zb), (BX, BY, zb), (BX, BY, Z1), (-BX, BY, Z1)],       # +y wall, normal -y
    [(-BX, BY, zb), (-BX, BY, Z1), (-BX, -BY, Z1), (-BX, -BY, zb)],   # -x wall, normal +x
    [(BX, -BY, zb), (BX, -BY, Z1), (BX, BY, Z1), (BX, BY, zb)],       # +x wall, normal -x
    [(-BX, -BY, zb), (BX, -BY, zb), (BX, BY, zb), (-BX, BY, zb)],     # pocket floor, normal +z
]
cm = quads_to_mesh(q)
cm.merge_vertices()
p = os.path.join(SYN, "syn_small_cavity.stl"); cm.export(p)
record("syn_small_cavity", "synthetic", p, "40x30x12 box with 4x4x2 blind pocket in top center")

# ---------- rotated / scaled / translated CC0 copies ----------
def rx(a):
    c, s = math.cos(a), math.sin(a); return np.array([[1, 0, 0], [0, c, -s], [0, s, c]])
def ry(a):
    c, s = math.cos(a), math.sin(a); return np.array([[c, 0, s], [0, 1, 0], [-s, 0, c]])
def rz(a):
    c, s = math.cos(a), math.sin(a); return np.array([[c, -s, 0], [s, c, 0], [0, 0, 1]])
M = rz(math.radians(47)) @ ry(math.radians(21)) @ rx(math.radians(33))
T = np.array([123.4, -56.7, 89.1])
S = 3.7
for src_name, out_name in [("bananas", "bananas_rot37_scale_trans"),
                           ("3DBenchy", "3DBenchy_rot37_scale_trans"),
                           ("ceramic-pot", "ceramic-pot_rot37_scale_trans")]:
    m = trimesh.load(os.path.join(CC0, src_name + ".stl"), force="stl")
    m.apply_transform(np.eye(4))
    v = m.vertices @ M.T * S + T
    m2 = trimesh.Trimesh(vertices=v, faces=m.faces, process=False)
    p = os.path.join(TRS, out_name + ".stl"); m2.export(p)
    record(out_name, "cc0-transformed", p,
           f"{src_name} with Rz47*Ry21*Rx33, scale 3.7, translate (123.4,-56.7,89.1)",
           source=src_name)

json.dump(manifest, open(os.path.join(INP, "generated_manifest.json"), "w"), indent=2)
print("total generated entries:", len(manifest))

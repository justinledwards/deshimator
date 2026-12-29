#!/usr/bin/env python3
"""Generate novel synthetic OPEN surfaces for the 067731a/284fe45 boundary-trim test."""
import math, os, struct
import numpy as np

OUT = os.path.join(os.environ.get("DESHIMATOR_QA_ROOT", os.getcwd()), "inputs", "open-surfaces")
os.makedirs(OUT, exist_ok=True)


def write_stl(path, tris):
    tris = np.asarray(tris, dtype=np.float64)
    with open(path, "wb") as f:
        f.write(b"synthetic open surface - Hermes independent".ljust(80, b"\0"))
        f.write(struct.pack("<I", len(tris)))
        for a, b, c in tris:
            n = np.cross(b - a, c - a); ln = np.linalg.norm(n); n = n / ln if ln > 1e-15 else n
            f.write(struct.pack("<12fH", *n, *a, *b, *c, 0))


def grid_surface(name, pos_fn, nu, nv, close_u=False):
    P = np.zeros((nu, nv, 3))
    for i in range(nu):
        u = i / nu if close_u else i / (nu - 1)
        for j in range(nv):
            P[i, j] = pos_fn(u, j / (nv - 1))
    tris = []
    cols = nu if close_u else nu - 1
    for i in range(cols):
        i2 = (i + 1) % nu
        for j in range(nv - 1):
            a, b, c, d = P[i, j], P[i2, j], P[i2, j + 1], P[i, j + 1]
            tris.append((a, b, c)); tris.append((a, c, d))
    write_surface(name, tris, P)


def write_surface(name, tris, P):
    p = os.path.join(OUT, name + ".stl")
    write_stl(p, tris)
    print(f"{name:22s} tris={len(tris):6d} bbox={P.reshape(-1,3).min(0).round(2).tolist()}..{P.reshape(-1,3).max(0).round(2).tolist()}")


def polar_surface(name, nseg, nring, pt_fn, phimax):
    """pt_fn(phi, theta) -> xyz; single apex at phi=0, boundary at phi=phimax."""
    verts = [pt_fn(0.0, 0.0)]
    for j in range(1, nring + 1):
        ph = phimax * j / nring
        for i in range(nseg):
            verts.append(pt_fn(ph, 2 * math.pi * i / nseg))
    tris = []
    for i in range(nseg):
        tris.append((verts[0], verts[1 + i], verts[1 + (i + 1) % nseg]))
    for j in range(1, nring):
        r0 = 1 + (j - 1) * nseg; r1 = 1 + j * nseg
        for i in range(nseg):
            i2 = (i + 1) % nseg
            a, b, c, d = verts[r0 + i], verts[r1 + i], verts[r1 + i2], verts[r0 + i2]
            tris.append((a, b, c)); tris.append((a, c, d))
    write_surface(name, tris, np.array(verts))


# 1. wavy rectangular sheet 80 x 50
grid_surface("open_wave_sheet",
             lambda u, v: ((u - .5) * 80, (v - .5) * 50,
                           2.5 * math.sin(4 * math.pi * u) * math.cos(2 * math.pi * v)),
             81, 51)

# 2. hemisphere dome R=25, apex top, open equator (phi 0..pi/2)
polar_surface("open_hemisphere", 96, 28,
              lambda ph, th: (25 * math.sin(ph) * math.cos(th), 25 * math.sin(ph) * math.sin(th), 25 * math.cos(ph)),
              math.pi / 2)

# 3. bowl: spherical cap R=30, apex at bottom, opening up at polar angle 60 deg
polar_surface("open_bowl", 96, 24,
              lambda ph, th: (30 * math.sin(ph) * math.cos(th), 30 * math.sin(ph) * math.sin(th), 30 - 30 * math.cos(ph)),
              math.radians(60))

# 4. hyperbolic paraboloid (saddle) patch 70 x 70
grid_surface("open_saddle",
             lambda u, v: ((u - .5) * 70, (v - .5) * 70, (((u - .5) * 70) ** 2 - ((v - .5) * 70) ** 2) / 90.0),
             61, 61)

# 5. conical frustum shell (open both ends): r 25 at z=0 to 12 at z=30
grid_surface("open_cone_shell",
             lambda u, v: ((25 + (12 - 25) * v) * math.cos(2 * math.pi * u),
                           (25 + (12 - 25) * v) * math.sin(2 * math.pi * u), 30 * v),
             96, 25, close_u=True)

# 6. half-cylinder shell: R=22, z -32..32, theta 0..pi
grid_surface("open_semicylinder",
             lambda u, v: (22 * math.cos(math.pi * u), 22 * math.sin(math.pi * u), -32 + 64 * v),
             65, 41)

# 7. wavy annulus (two boundary loops): r 10..34
grid_surface("open_wavy_annulus",
             lambda u, v: ((10 + 24 * v) * math.cos(2 * math.pi * u),
                           (10 + 24 * v) * math.sin(2 * math.pi * u),
                           2.2 * math.sin(6 * math.pi * u) + 1.2 * math.sin(2 * math.pi * (10 + 24 * v) / 24)),
             96, 31, close_u=True)

print("wrote to", OUT)

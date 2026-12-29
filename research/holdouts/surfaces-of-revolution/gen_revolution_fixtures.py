#!/usr/bin/env python3
"""Independent stdlib-only fixture generator for closed surfaces of revolution.

Generates binary STL inputs directly from analytic meridional profiles,
revolved tessellations, and rigid/scale transforms. It does not import or call
the Go solver/generator. Positive fixtures cover sphere, torus, tapered/rounded
shaft with fillets, closed vase/pot with inner wall, ellipsoid (arbitrary
axisymmetric profile), cone and frustum. Negative controls cover freeform box,
deformed sphere, non-axisymmetric side-cavity sphere, eccentric off-axis hole
disk, open shell and multi-component nested shells. Each positive shape is
emitted in base and arbitrary 3-axis rotated/scaled/translated variants.

Usage: python3 gen_revolution_fixtures.py OUTDIR
"""
import hashlib
import json
import math
import os
import struct
import sys


def sub(a, b):
    return (a[0] - b[0], a[1] - b[1], a[2] - b[2])


def cross(a, b):
    return (a[1] * b[2] - a[2] * b[1], a[2] * b[0] - a[0] * b[2], a[0] * b[1] - a[1] * b[0])


def dot(a, b):
    return a[0] * b[0] + a[1] * b[1] + a[2] * b[2]


def norm(a):
    return math.sqrt(dot(a, a))


def signed_volume(verts, faces):
    v = 0.0
    for a, b, c in faces:
        pa, pb, pc = verts[a], verts[b], verts[c]
        v += dot(pa, cross(pb, pc)) / 6.0
    return v


def orient_positive(verts, faces):
    if signed_volume(verts, faces) < 0:
        faces = [(a, c, b) for a, b, c in faces]
    return faces


def write_stl(path, verts, faces):
    faces = orient_positive(verts, faces)
    with open(path, "wb") as f:
        header = b"Independent revolution fixture".ljust(80, b"\0")
        f.write(header)
        f.write(struct.pack("<I", len(faces)))
        for a, b, c in faces:
            pa, pb, pc = verts[a], verts[b], verts[c]
            n = cross(sub(pb, pa), sub(pc, pa))
            ln = norm(n)
            if ln > 0:
                n = (n[0] / ln, n[1] / ln, n[2] / ln)
            else:
                n = (0.0, 0.0, 0.0)
            f.write(struct.pack("<12fH", *n, *pa, *pb, *pc, 0))


def revolve(profile, closed, n):
    """Revolve an ordered (z,r) meridian profile around +Z."""
    verts = []
    faces = []

    def ring(z, r):
        base = len(verts)
        for j in range(n):
            a = 2.0 * math.pi * j / n
            verts.append((r * math.cos(a), r * math.sin(a), z))
        return base

    if not closed:
        p0 = len(verts)
        verts.append((0.0, 0.0, profile[0][0]))
        rings = []
        for z, r in profile[1:-1]:
            rings.append(ring(z, r))
        p1 = len(verts)
        verts.append((0.0, 0.0, profile[-1][0]))
        for j in range(n):
            k = (j + 1) % n
            faces.append((p0, rings[0] + k, rings[0] + j))
        for i in range(len(rings) - 1):
            for j in range(n):
                k = (j + 1) % n
                a, b = rings[i] + j, rings[i] + k
                c, d = rings[i + 1] + j, rings[i + 1] + k
                faces.append((a, b, c))
                faces.append((b, d, c))
        last = rings[-1]
        for j in range(n):
            k = (j + 1) % n
            faces.append((last + j, last + k, p1))
    else:
        m = len(profile)
        rings = [ring(z, r) for z, r in profile]
        for i in range(m):
            ni = (i + 1) % m
            for j in range(n):
                k = (j + 1) % n
                a, b = rings[i] + j, rings[i] + k
                c, d = rings[ni] + j, rings[ni] + k
                faces.append((a, b, c))
                faces.append((b, d, c))
    return verts, orient_positive(verts, faces)


def sphere_profile(m, radius=50.0):
    prof = []
    for k in range(m + 1):
        a = math.pi * k / m
        z = -radius * math.cos(a)
        r = radius * math.sin(a)
        if k == 0 or k == m:
            r = 0.0
        prof.append((z, r))
    return prof


def sphere(n, m, radius=50.0):
    return revolve(sphere_profile(m, radius), False, n)


def torus(n, m, major=35.0, minor=15.0):
    prof = []
    for j in range(m):
        a = 2.0 * math.pi * j / m
        prof.append((minor * math.sin(a), major + minor * math.cos(a)))
    return revolve(prof, True, n)


def rounded_shaft(n):
    prof = [(-40.0, 0.0), (-40.0, 10.0)]

    def arc(cz, cr, rad, a0, a1, steps):
        for i in range(1, steps + 1):
            a = a0 + (a1 - a0) * i / steps
            prof.append((cz + rad * math.cos(a), cr + rad * math.sin(a)))

    arc(-36, 10, 4, math.pi, math.pi / 2, 8)
    prof.append((-27.0, 14.0))
    arc(-27, 11, 3, math.pi / 2, 0, 8)
    prof.append((-24.0, 8.0))
    arc(-22, 8, 2, math.pi, 3 * math.pi / 2, 6)
    prof.append((8.0, 6.0))
    arc(8, 8, 2, -math.pi / 2, 0, 6)
    prof.append((10.0, 9.0))
    arc(13, 9, 3, math.pi, math.pi / 2, 8)
    prof.append((33.0, 12.0))
    arc(33, 9, 3, math.pi / 2, 0, 8)
    prof.append((36.0, 0.0))
    return revolve(prof, False, n)


def vase(n):
    prof = [
        (0, 0), (0, 25), (6, 29), (20, 32), (38, 30), (44, 27), (44, 23),
        (38, 24), (20, 25), (8, 24), (4, 20), (4, 0),
    ]
    return revolve(prof, False, n)


def ellipsoid(n, m, rz=50.0, rr=30.0):
    prof = []
    for k in range(m + 1):
        a = math.pi * k / m
        z = -rz * math.cos(a)
        r = rr * math.sin(a)
        if k == 0 or k == m:
            r = 0.0
        prof.append((z, r))
    return revolve(prof, False, n)


def cone(n):
    return revolve([(-30.0, 0.0), (-30.0, 20.0), (35.0, 0.0)], False, n)


def frustum(n):
    return revolve([(-30.0, 0.0), (-30.0, 20.0), (30.0, 8.0), (30.0, 0.0)], False, n)


def wavy_sphere(n, m):
    verts = []
    faces = []

    def add(x, y, z):
        verts.append((x, y, z))
        return len(verts) - 1

    top = add(0.0, 50.0, 0.0)
    for j in range(1, m):
        v = math.pi * j / m
        for i in range(n):
            u = 2.0 * math.pi * i / n
            r = 50.0 * (1.0 + 0.08 * math.sin(5 * u) * math.sin(v) ** 3 + 0.04 * math.cos(6 * v))
            add(r * math.sin(v) * math.cos(u), r * math.cos(v), r * math.sin(v) * math.sin(u))
    bottom = add(0.0, -50.0, 0.0)
    for i in range(n):
        a, b = 1 + i, 1 + (i + 1) % n
        faces.append((top, b, a))
    for j in range(m - 2):
        for i in range(n):
            a, b = 1 + j * n + i, 1 + j * n + (i + 1) % n
            c, d = a + n, b + n
            faces.append((a, b, c))
            faces.append((b, d, c))
    for i in range(n):
        a, b = 1 + (m - 2) * n + i, 1 + (m - 2) * n + (i + 1) % n
        faces.append((a, b, bottom))
    return verts, orient_positive(verts, faces)


def dent_sphere(n, m):
    verts, faces = sphere(n, m)
    d1, d2 = (1.0, 0.0, 0.0), (0.0, 1.0, 0.0)
    out = []
    for p in verts:
        l = norm(p)
        if l == 0:
            out.append(p)
            continue
        u = (p[0] / l, p[1] / l, p[2] / l)
        f = 1.0 - 0.28 * math.exp(-(1.0 - dot(u, d1)) / 0.015) - 0.14 * math.exp(-(1.0 - dot(u, d2)) / 0.02)
        out.append((u[0] * l * f, u[1] * l * f, u[2] * l * f))
    return out, faces


def eccentric_disk(n=96):
    z0, z1 = 0.0, 8.0
    verts = []
    ob, ot, ib, it = [], [], [], []

    def add(x, y, z):
        verts.append((x, y, z))
        return len(verts) - 1

    for i in range(n):
        a = 2.0 * math.pi * i / n
        c, s = math.cos(a), math.sin(a)
        ob.append(add(30 * c, 30 * s, z0))
        ot.append(add(30 * c, 30 * s, z1))
        ib.append(add(12 + 6 * c, 6 * s, z0))
        it.append(add(12 + 6 * c, 6 * s, z1))
    faces = []
    for i in range(n):
        j = (i + 1) % n
        faces.extend([
            (ob[i], ob[j], ot[i]), (ob[j], ot[j], ot[i]),
            (ib[i], it[i], ib[j]), (ib[j], it[i], it[j]),
            (it[i], ot[i], ot[j]), (it[i], ot[j], it[j]),
            (ib[i], ob[j], ob[i]), (ib[i], ib[j], ob[j]),
        ])
    return verts, orient_positive(verts, faces)


def box(size=50.0):
    verts = [
        (-size, -size, -size), (size, -size, -size), (size, size, -size), (-size, size, -size),
        (-size, -size, size), (size, -size, size), (size, size, size), (-size, size, size),
    ]
    faces = [
        (0, 2, 1), (0, 3, 2), (4, 5, 6), (4, 6, 7),
        (0, 1, 5), (0, 5, 4), (3, 7, 6), (3, 6, 2),
        (0, 4, 7), (0, 7, 3), (1, 2, 6), (1, 6, 5),
    ]
    return verts, orient_positive(verts, faces)


def open_tube(n=64):
    verts = []
    for z in (-20.0, 20.0):
        for i in range(n):
            a = 2.0 * math.pi * i / n
            verts.append((12 * math.cos(a), 12 * math.sin(a), z))
    faces = []
    for i in range(n):
        j = (i + 1) % n
        faces.extend([(i, j, n + j), (i, n + j, n + i)])
    return verts, faces


def nested_spheres():
    ov, of = sphere(64, 32, 50.0)
    iv, inf = sphere(48, 24, 20.0)
    verts = ov + iv
    n = len(ov)
    faces = of + [(a + n, b + n, c + n) for a, b, c in inf]
    return verts, orient_positive(verts, faces)


def rot3(ax, ay, az):
    cx, sx = math.cos(ax), math.sin(ax)
    cy, sy = math.cos(ay), math.sin(ay)
    cz, sz = math.cos(az), math.sin(az)
    return [
        [cy * cz, -cy * sz, sy],
        [sx * sy * cz + cx * sz, -sx * sy * sz + cx * cz, -sx * cy],
        [-cx * sy * cz + sx * sz, cx * sy * sz + sx * cz, cx * cy],
    ]


def transform(verts, scale, R, t):
    out = []
    for p in verts:
        q = (
            R[0][0] * p[0] + R[0][1] * p[1] + R[0][2] * p[2],
            R[1][0] * p[0] + R[1][1] * p[1] + R[1][2] * p[2],
            R[2][0] * p[0] + R[2][1] * p[1] + R[2][2] * p[2],
        )
        out.append((scale * q[0] + t[0], scale * q[1] + t[1], scale * q[2] + t[2]))
    return out


def bounds(verts):
    lo = [min(p[k] for p in verts) for k in range(3)]
    hi = [max(p[k] for p in verts) for k in range(3)]
    return lo, hi


def main():
    if len(sys.argv) != 2:
        print("usage: gen_revolution_fixtures.py OUTDIR", file=sys.stderr)
        sys.exit(2)
    outdir = os.path.abspath(sys.argv[1])
    os.makedirs(outdir, exist_ok=True)
    R1 = rot3(0.43, -0.71, 1.13)
    R2 = rot3(-1.2, 0.55, 0.88)
    R3 = rot3(1.2, -0.7, 0.9)
    T1 = (12.5, -31.7, 8.9)
    T2 = (-120.4, 77.2, -63.6)
    T3 = (87.3, -41.2, 56.8)

    positives = {
        "sphere": (sphere(72, 36), "sphere"),
        "torus": (torus(72, 36), "torus"),
        "rounded_shaft": (rounded_shaft(72), "spline"),
        "vase_pot": (vase(96), "spline"),
        "ellipsoid": (ellipsoid(72, 36), "spline"),
        "cone": (cone(96), "cone"),
        "frustum": (frustum(96), "frustum"),
    }
    manifest = []
    for base_name, ((verts, faces), model) in positives.items():
        variants = [
            ("base", 1.0, rot3(0, 0, 0), (0.0, 0.0, 0.0)),
            ("rot_scale_small", 0.37, R1, T1),
            ("rot_scale_large", 22.0, R2, T2),
        ]
        if base_name not in ("cone", "frustum", "ellipsoid"):
            pass
        else:
            variants = variants[:2]
        for suffix, scale, R, t in variants:
            name = f"{base_name}__{suffix}"
            tv = transform(verts, scale, R, t)
            path = os.path.join(outdir, name + ".stl")
            write_stl(path, tv, faces)
            lo, hi = bounds(tv)
            raw = open(path, "rb").read()
            manifest.append({
                "name": name,
                "category": "positive",
                "expected_model": model,
                "expected_cli_mode": "analytic-revolution",
                "input_triangles": len(faces),
                "transform": {"scale": scale, "rotation": R, "translation": list(t)},
                "bounds": {"min": lo, "max": hi},
                "stl_sha256": hashlib.sha256(raw).hexdigest(),
                "stl_bytes": len(raw),
            })
    negatives = {
        "box_freeform": (box(), "analytic-extrusion"),
        "off_axis_hole_disk": (eccentric_disk(), "analytic-extrusion"),
        "deformed_sphere": (wavy_sphere(48, 24), "curve-field-fallback"),
        "side_cavity_sphere": (dent_sphere(72, 36), "curve-field-fallback"),
        "open_shell": (open_tube(), "curve-field-fallback"),
        "nested_shells": (nested_spheres(), "curve-field-fallback"),
    }
    neg_transforms = {
        "box_freeform": (1.2, R1, (5.0, -2.0, 9.0)),
        "off_axis_hole_disk": (1.3, R1, (2.0, -6.0, 1.0)),
        "deformed_sphere": (0.8, R1, (-3.0, 7.0, 2.0)),
        "side_cavity_sphere": (1.1, R1, (4.0, 4.0, -5.0)),
        "open_shell": (1.0, R3, T3),
        "nested_shells": (0.7, R1, (3.0, -4.0, 6.0)),
    }
    for name, ((verts, faces), cli_mode) in negatives.items():
        scale, R, t = neg_transforms[name]
        tv = transform(verts, scale, R, t)
        path = os.path.join(outdir, name + ".stl")
        write_stl(path, tv, faces)
        lo, hi = bounds(tv)
        raw = open(path, "rb").read()
        manifest.append({
            "name": name,
            "category": "negative",
            "expected_revolution": "declined",
            "expected_cli_mode": cli_mode,
            "input_triangles": len(faces),
            "transform": {"scale": scale, "rotation": R, "translation": list(t)},
            "bounds": {"min": lo, "max": hi},
            "stl_sha256": hashlib.sha256(raw).hexdigest(),
            "stl_bytes": len(raw),
        })
    with open(os.path.join(outdir, "manifest.json"), "w") as f:
        json.dump({"generator": os.path.basename(__file__), "fixtures": manifest}, f, indent=2, sort_keys=True)
    print(f"wrote {len(manifest)} binary STL fixtures and manifest.json to {outdir}")


if __name__ == "__main__":
    main()

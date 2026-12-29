#!/usr/bin/env python3
"""Generate clean analytic stepped/prismatic fixtures and negative controls.

Uses only the Python standard library and writes binary STL (float32), matching
the precision used by Deshimator's loader. The source meshes are built
independently from the Go reconstruction recipe: caps are center fans, side
walls are split triangles, and transition faces are radial annulus quads.
"""
import hashlib
import json
import math
import os
import struct
import sys


def write_stl(path, verts, faces):
    with open(path, "wb") as f:
        f.write(b"deshimator stepped prismatic fixture".ljust(80, b"\0"))
        f.write(struct.pack("<I", len(faces)))
        for ia, ib, ic in faces:
            a, b, c = verts[ia], verts[ib], verts[ic]
            ux, uy, uz = b[0] - a[0], b[1] - a[1], b[2] - a[2]
            vx, vy, vz = c[0] - a[0], c[1] - a[1], c[2] - a[2]
            nx, ny, nz = uy * vz - uz * vy, uz * vx - ux * vz, ux * vy - uy * vx
            ln = math.sqrt(nx * nx + ny * ny + nz * nz) or 1.0
            f.write(struct.pack("<12fH", nx / ln, ny / ln, nz / ln,
                                *a, *b, *c, 0))


def circle_loop(cx, cy, r, n):
    return [(cx + r * math.cos(2 * math.pi * i / n),
             cy + r * math.sin(2 * math.pi * i / n)) for i in range(n)]


def rect_loop(x0, x1, y0, y1, sub=1):
    """CCW rectangle with optional equal subdivisions per side (collinear)."""
    pts = []
    corners = [(x0, y0), (x1, y0), (x1, y1), (x0, y1)]
    for i in range(4):
        a, b = corners[i], corners[(i + 1) % 4]
        for k in range(sub):
            t = k / sub
            pts.append((a[0] + t * (b[0] - a[0]), a[1] + t * (b[1] - a[1])))
    return pts


def signed_volume(verts, faces):
    s = 0.0
    for ia, ib, ic in faces:
        a, b, c = verts[ia], verts[ib], verts[ic]
        s += (a[0] * (b[1] * c[2] - b[2] * c[1])
              - a[1] * (b[0] * c[2] - b[2] * c[0])
              + a[2] * (b[0] * c[1] - b[1] * c[0])) / 6.0
    return s


def build_profiles(tiers):
    """tiers: [(z0, z1, loop_ccw)] with identical loop length and aligned
    corresponding vertices between adjacent tiers."""
    verts = []
    faces = []

    def add_loop(loop, z):
        off = len(verts)
        for x, y in loop:
            verts.append((x, y, z))
        return off

    n = len(tiers[0][2])
    assert all(len(t[2]) == n for t in tiers)
    loff, uoff = [], []
    for z0, z1, loop in tiers:
        loff.append(add_loop(loop, z0))
        uoff.append(add_loop(loop, z1))
        for j in range(n):
            k = (j + 1) % n
            # outward side wall, CCW profile
            faces.append((loff[-1] + j, loff[-1] + k, uoff[-1] + j))
            faces.append((loff[-1] + k, uoff[-1] + k, uoff[-1] + j))

    def center_cap(loop, z, off, top):
        cx = sum(p[0] for p in loop) / n
        cy = sum(p[1] for p in loop) / n
        c = len(verts)
        verts.append((cx, cy, z))
        for j in range(n):
            k = (j + 1) % n
            if top:
                faces.append((c, off + j, off + k))
            else:
                faces.append((c, off + k, off + j))

    center_cap(tiers[0][2], tiers[0][0], loff[0], False)
    center_cap(tiers[-1][2], tiers[-1][1], uoff[-1], True)

    def contains(outer, inner):
        # All fixture profiles are convex and nested about the same center;
        # test every inner vertex with a ray cast and reject crossings.
        def inside(q):
            ok = False
            for i, a in enumerate(outer):
                b = outer[(i + 1) % len(outer)]
                if (a[1] > q[1]) != (b[1] > q[1]):
                    x = (b[0] - a[0]) * (q[1] - a[1]) / (b[1] - a[1]) + a[0]
                    if q[0] < x:
                        ok = not ok
            return ok
        return all(inside(q) for q in inner)

    for i in range(len(tiers) - 1):
        a_loop = tiers[i][2]
        b_loop = tiers[i + 1][2]
        h = tiers[i][1]
        assert h == tiers[i + 1][0]
        if contains(a_loop, b_loop):
            outer, oo = a_loop, uoff[i]
            inner, io = b_loop, loff[i + 1]
            flip = False
        else:
            assert contains(b_loop, a_loop)
            outer, oo = b_loop, loff[i + 1]
            inner, io = a_loop, uoff[i]
            flip = True
        for j in range(n):
            k = (j + 1) % n
            tris = [(oo + j, oo + k, io + k), (oo + j, io + k, io + j)]
            for t in tris:
                faces.append((t[0], t[2], t[1]) if flip else t)
    return verts, faces


def box_mesh(x0, x1, y0, y1, z0, z1, invert=False):
    v = [(x0, y0, z0), (x1, y0, z0), (x1, y1, z0), (x0, y1, z0),
         (x0, y0, z1), (x1, y0, z1), (x1, y1, z1), (x0, y1, z1)]
    q = [(0, 3, 2, 1), (4, 5, 6, 7), (0, 1, 5, 4),
         (2, 3, 7, 6), (1, 2, 6, 5), (3, 0, 4, 7)]
    f = []
    for a, b, c, d in q:
        if invert:
            f += [(a, c, b), (a, d, c)]
        else:
            f += [(a, b, c), (a, c, d)]
    return v, f


def frustum(bottom, top, z0, z1):
    b0, b1, b2, b3 = bottom
    t0, t1, t2, t3 = top
    v = [(b0[0], b0[1], z0), (b1[0], b1[1], z0), (b2[0], b2[1], z0), (b3[0], b3[1], z0),
         (t0[0], t0[1], z1), (t1[0], t1[1], z1), (t2[0], t2[1], z1), (t3[0], t3[1], z1)]
    f = [(0, 3, 2), (0, 2, 1), (4, 5, 6), (4, 6, 7),
         (0, 1, 5), (0, 5, 4), (2, 3, 7), (2, 7, 6),
         (1, 2, 6), (1, 6, 5), (3, 0, 4), (3, 4, 7)]
    return v, f


def beveled_block():
    # Vertical walls to z=8, then a slanted chamfer band to a smaller top at z=10.
    b = [(-20, -15), (20, -15), (20, 15), (-20, 15)]
    m = list(b)
    t = [(-16, -11), (16, -11), (16, 11), (-16, 11)]
    v = []
    for z, loop in ((0, b), (8, m), (10, t)):
        for x, y in loop:
            v.append((x, y, z))
    f = []
    for j in range(4):
        k = (j + 1) % 4
        # bottom->mid vertical, mid->top chamfer
        faces = [(j, k, 4 + j), (k, 4 + k, 4 + j),
                 (4 + j, 4 + k, 8 + j), (4 + k, 8 + k, 8 + j)]
        f += faces
    # caps
    f += [(0, 2, 1), (0, 3, 2), (8, 9, 10), (8, 10, 11)]
    return v, f


def sphere_mesh(radius, rings, sectors):
    v = [(0.0, 0.0, radius)]
    for r in range(1, rings):
        phi = math.pi * r / rings
        for s in range(sectors):
            th = 2 * math.pi * s / sectors
            v.append((radius * math.sin(phi) * math.cos(th),
                      radius * math.sin(phi) * math.sin(th),
                      radius * math.cos(phi)))
    v.append((0.0, 0.0, -radius))
    f = []
    for s in range(sectors):
        sn = (s + 1) % sectors
        f.append((0, 1 + s, 1 + sn))
    for r in range(rings - 2):
        a0 = 1 + r * sectors
        b0 = a0 + sectors
        for s in range(sectors):
            sn = (s + 1) % sectors
            f.append((a0 + s, b0 + s, a0 + sn))
            f.append((a0 + sn, b0 + s, b0 + sn))
    bottom = len(v) - 1
    a0 = 1 + (rings - 2) * sectors
    for s in range(sectors):
        sn = (s + 1) % sectors
        f.append((a0 + s, bottom, a0 + sn))
    return v, f


def rot3(p, deg):
    rx, ry, rz = (math.radians(a) for a in deg)
    x, y, z = p
    # Rx
    y, z = math.cos(rx) * y - math.sin(rx) * z, math.sin(rx) * y + math.cos(rx) * z
    # Ry
    x, z = math.cos(ry) * x + math.sin(ry) * z, -math.sin(ry) * x + math.cos(ry) * z
    # Rz
    x, y = math.cos(rz) * x - math.sin(rz) * y, math.sin(rz) * x + math.cos(rz) * y
    return x, y, z


def transform(verts, deg=(0, 0, 0), scale=1.0, shift=(0, 0, 0)):
    out = []
    for p in verts:
        q = rot3((p[0] * scale, p[1] * scale, p[2] * scale), deg)
        out.append((q[0] + shift[0], q[1] + shift[1], q[2] + shift[2]))
    return out


def stats(verts, faces):
    xs = [p[0] for p in verts]
    ys = [p[1] for p in verts]
    zs = [p[2] for p in verts]
    return dict(
        triangles=len(faces),
        vertices=len(verts),
        bounds=[[round(min(xs), 6), round(min(ys), 6), round(min(zs), 6)],
                [round(max(xs), 6), round(max(ys), 6), round(max(zs), 6)]],
        volume=round(signed_volume(verts, faces), 4))


def main():
    out = sys.argv[1] if len(sys.argv) > 1 else os.path.join(
        os.path.dirname(os.path.abspath(__file__)), "fixtures")
    os.makedirs(out, exist_ok=True)
    shapes = {}

    # Shoulder block: 40x30x10 base + centered 24x18x10 upper step. Collinear
    # side subdivisions make the source more tessellated than the analytic
    # corner profile so the reconstruction can be a genuine reduction.
    base = rect_loop(-20, 20, -15, 15, 4)
    upper = rect_loop(-12, 12, -9, 9, 4)
    shapes["shoulder_block"] = build_profiles([(-10, 0, base), (0, 10, upper)])

    # Stepped flange: disc flange + hub + optional upper boss (3 coaxial tiers).
    n = 96
    shapes["stepped_flange"] = build_profiles([
        (0, 4, circle_loop(0, 0, 18, n)),
        (4, 12, circle_loop(0, 0, 9, n)),
        (12, 16, circle_loop(0, 0, 4, n)),
    ])

    # Stacked coaxial cylinders: narrow base, wider middle flange, narrow top
    # (exercises both transition nesting directions).
    shapes["stacked_cylinders"] = build_profiles([
        (0, 4, circle_loop(0, 0, 5, n)),
        (4, 7, circle_loop(0, 0, 10, n)),
        (7, 10, circle_loop(0, 0, 4, n)),
    ])

    variants = {
        "base": dict(deg=(0, 0, 0), scale=1.0, shift=(0, 0, 0)),
        "rot_scale_shift": dict(deg=(19, -21, 37), scale=3.7,
                                shift=(123.4, -56.7, 89.1)),
        "scale0.04_shift": dict(deg=(0, 0, 0), scale=0.04,
                                shift=(-7.3, 11.2, 3.1)),
    }
    manifest = []
    for name, (v, f) in shapes.items():
        for vn, kw in variants.items():
            tv = transform(v, **kw)
            path = os.path.join(out, "%s__%s.stl" % (name, vn))
            write_stl(path, tv, f)
            ent = dict(id="%s__%s" % (name, vn), kind=name, variant=vn,
                       file=os.path.basename(path),
                       sha256=hashlib.sha256(open(path, "rb").read()).hexdigest(),
                       transform=kw,
                       **stats(tv, f))
            manifest.append(ent)
            print(path, ent["triangles"], ent["volume"], ent["bounds"])

    negatives = {}
    negatives["draft_block"] = frustum(
        [(-20, -15), (20, -15), (20, 15), (-20, 15)],
        [(-15, -10), (15, -10), (15, 10), (-15, 10)], 0, 10)
    negatives["bevel_block"] = beveled_block()
    negatives["freeform_sphere"] = sphere_mesh(12, 12, 24)
    ov, of = box_mesh(-20, 20, -15, 15, -10, 10)
    iv, inf = box_mesh(-16, 16, -11, 11, -6, 6, invert=True)
    negatives["hollow_box"] = (ov + iv, of + [(a + 8, b + 8, c + 8) for a, b, c in inf])
    for name, (v, f) in negatives.items():
        path = os.path.join(out, name + ".stl")
        write_stl(path, v, f)
        ent = dict(id=name, file=os.path.basename(path),
                   sha256=hashlib.sha256(open(path, "rb").read()).hexdigest(),
                   negative_control=True, **stats(v, f))
        manifest.append(ent)
        print(path, ent["triangles"], ent["volume"], ent["bounds"])

    with open(os.path.join(out, "manifest.json"), "w") as fh:
        json.dump(manifest, fh, indent=2)
    print("wrote", len(manifest), "fixtures to", out)


if __name__ == "__main__":
    main()

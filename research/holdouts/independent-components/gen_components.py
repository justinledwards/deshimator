#!/usr/bin/env python3
"""Independent stdlib-only generator for multi-component reconstruction fixtures.

Builds closed analytic component meshes directly from analytic equations and
triangulations (no Go solver/generator code), places them as disjoint solids
with rotations and translations, and writes binary STL fixtures plus
manifest.json. It also copies the existing syn_disconnected_solids fixture into
fixtures/ when the read-only source is available, and emits negative controls
for intersecting, touching and nested shell-in-shell geometry.

Usage: python3 gen_components.py OUTDIR [--syn-source PATH]
"""
import argparse
import hashlib
import json
import math
import os
import struct
import sys


def cross(a, b):
    return (a[1] * b[2] - a[2] * b[1], a[2] * b[0] - a[0] * b[2], a[0] * b[1] - a[1] * b[0])


def sub(a, b):
    return (a[0] - b[0], a[1] - b[1], a[2] - b[2])


def dot(a, b):
    return a[0] * b[0] + a[1] * b[1] + a[2] * b[2]


def norm(a):
    return math.sqrt(dot(a, a))


def signed_volume(verts, faces):
    v = 0.0
    for ia, ib, ic in faces:
        a, b, c = verts[ia], verts[ib], verts[ic]
        v += dot(a, cross(b, c)) / 6.0
    return v


def orient_positive(verts, faces):
    if signed_volume(verts, faces) < 0:
        return [(a, c, b) for a, b, c in faces]
    return faces


def bounds(verts):
    return ([min(p[k] for p in verts) for k in range(3)],
            [max(p[k] for p in verts) for k in range(3)])


def check_closed(verts, faces, name="mesh"):
    # Exact weld for the check (binary STL writes float32 coordinate values).
    key_to_id = {}
    remap = []
    for p in verts:
        q = tuple(float(struct.unpack("<f", struct.pack("<f", x))[0]) for x in p)
        if q not in key_to_id:
            key_to_id[q] = len(key_to_id)
        remap.append(key_to_id[q])
    edges = {}
    used = set()
    for ia, ib, ic in faces:
        a, b, c = remap[ia], remap[ib], remap[ic]
        if a == b or b == c or a == c:
            raise ValueError(f"{name}: degenerate triangle")
        used.update((a, b, c))
        for x, y in ((a, b), (b, c), (c, a)):
            edges[(x, y)] = edges.get((x, y), 0) + 1
    for (x, y), count in edges.items():
        if count != 1 or edges.get((y, x), 0) != 1:
            raise ValueError(f"{name}: non-manifold or inconsistent winding edge {x}-{y}")
    euler = len(used) - len(edges) // 2 + len(faces)
    if euler not in (0, 2):
        raise ValueError(f"{name}: unexpected closed-orientable Euler characteristic {euler}")


def write_stl(path, verts, faces, header):
    with open(path, "wb") as f:
        f.write(header[:80].ljust(80, b"\0"))
        f.write(struct.pack("<I", len(faces)))
        for ia, ib, ic in faces:
            a, b, c = verts[ia], verts[ib], verts[ic]
            n = cross(sub(b, a), sub(c, a))
            ln = norm(n)
            if ln > 0:
                n = (n[0] / ln, n[1] / ln, n[2] / ln)
            else:
                n = (0.0, 0.0, 0.0)
            f.write(struct.pack("<12fH", *n, *a, *b, *c, 0))


def rot3(ax, ay, az):
    cx, sx = math.cos(ax), math.sin(ax)
    cy, sy = math.cos(ay), math.sin(ay)
    cz, sz = math.cos(az), math.sin(az)
    return [
        [cy * cz, -cy * sz, sy],
        [sx * sy * cz + cx * sz, -sx * sy * sz + cx * cz, -sx * cy],
        [-cx * sy * cz + sx * sz, cx * sy * sz + sx * cz, cx * cy],
    ]


def transform(verts, R, scale, shift):
    out = []
    for p in verts:
        q = (
            R[0][0] * p[0] + R[0][1] * p[1] + R[0][2] * p[2],
            R[1][0] * p[0] + R[1][1] * p[1] + R[1][2] * p[2],
            R[2][0] * p[0] + R[2][1] * p[1] + R[2][2] * p[2],
        )
        out.append((scale * q[0] + shift[0], scale * q[1] + shift[1], scale * q[2] + shift[2]))
    return out


def quad_faces(quads):
    faces = []
    for a, b, c, d in quads:
        faces.append((a, b, c))
        faces.append((a, c, d))
    return faces


def cube_sub(hx, hy, hz, sub):
    corners = [(-hx, -hy, -hz), (hx, -hy, -hz), (hx, hy, -hz), (-hx, hy, -hz),
               (-hx, -hy, hz), (hx, -hy, hz), (hx, hy, hz), (-hx, hy, hz)]
    # Outward CCW quads from the classic box orientation.
    faces_corners = [(0, 3, 2, 1), (4, 5, 6, 7), (0, 1, 5, 4),
                     (1, 2, 6, 5), (2, 3, 7, 6), (3, 0, 4, 7)]
    verts = []
    lookup = {}

    def vid(p):
        key = (round(p[0], 10), round(p[1], 10), round(p[2], 10))
        if key not in lookup:
            lookup[key] = len(verts)
            verts.append(p)
        return lookup[key]

    faces = []
    for c in faces_corners:
        p0, p1, p2, p3 = (corners[i] for i in c)
        grid = [[None] * (sub + 1) for _ in range(sub + 1)]
        for i in range(sub + 1):
            u = i / sub
            for j in range(sub + 1):
                v = j / sub
                top = tuple(p0[k] * (1 - u) * (1 - v) + p1[k] * u * (1 - v) + p2[k] * u * v + p3[k] * (1 - u) * v for k in range(3))
                grid[i][j] = vid(top)
        for i in range(sub):
            for j in range(sub):
                a, b, d, c2 = grid[i][j], grid[i + 1][j], grid[i + 1][j + 1], grid[i][j + 1]
                faces.append((a, b, d))
                faces.append((a, d, c2))
    faces = orient_positive(verts, faces)
    return verts, faces


def sphere_like(rxy, rz, rings, sectors):
    verts = []
    faces = []
    verts.append((0.0, 0.0, rz))
    for r in range(1, rings):
        phi = math.pi * r / rings
        for s in range(sectors):
            th = 2 * math.pi * s / sectors
            verts.append((rxy * math.sin(phi) * math.cos(th),
                          rxy * math.sin(phi) * math.sin(th),
                          rz * math.cos(phi)))
    bottom = len(verts)
    verts.append((0.0, 0.0, -rz))
    for s in range(sectors):
        sn = (s + 1) % sectors
        faces.append((0, 1 + s, 1 + sn))
    for r in range(rings - 2):
        a0 = 1 + r * sectors
        b0 = a0 + sectors
        for s in range(sectors):
            sn = (s + 1) % sectors
            faces.append((a0 + s, b0 + s, a0 + sn))
            faces.append((a0 + sn, b0 + s, b0 + sn))
    a0 = 1 + (rings - 2) * sectors
    for s in range(sectors):
        sn = (s + 1) % sectors
        faces.append((a0 + s, bottom, a0 + sn))
    faces = orient_positive(verts, faces)
    return verts, faces


def sphere(radius, rings, sectors):
    return sphere_like(radius, radius, rings, sectors)


def ellipsoid(rxy, rz, rings, sectors):
    return sphere_like(rxy, rz, rings, sectors)


def cylinder(radius, height, sides):
    z0, z1 = -height / 2.0, height / 2.0
    verts = []
    bottom, top = [], []
    for i in range(sides):
        a = 2 * math.pi * i / sides
        x, y = radius * math.cos(a), radius * math.sin(a)
        bottom.append(len(verts)); verts.append((x, y, z0))
        top.append(len(verts)); verts.append((x, y, z1))
    cb, ct = len(verts), len(verts) + 1
    verts.append((0.0, 0.0, z0))
    verts.append((0.0, 0.0, z1))
    faces = []
    for i in range(sides):
        j = (i + 1) % sides
        faces.append((bottom[i], bottom[j], top[i]))
        faces.append((bottom[j], top[j], top[i]))
        faces.append((cb, bottom[j], bottom[i]))
        faces.append((ct, top[i], top[j]))
    faces = orient_positive(verts, faces)
    return verts, faces


def torus(R, r, n_major, n_minor):
    verts = []
    faces = []
    for i in range(n_major):
        u = 2 * math.pi * i / n_major
        for j in range(n_minor):
            v = 2 * math.pi * j / n_minor
            rr = R + r * math.cos(v)
            verts.append((rr * math.cos(u), rr * math.sin(u), r * math.sin(v)))
    for i in range(n_major):
        inx = (i + 1) % n_major
        for j in range(n_minor):
            jn = (j + 1) % n_minor
            a = i * n_minor + j
            b = inx * n_minor + j
            c = inx * n_minor + jn
            d = i * n_minor + jn
            faces.append((a, b, c))
            faces.append((a, c, d))
    faces = orient_positive(verts, faces)
    return verts, faces


def cone(radius, height, sides):
    z0, z1 = -height / 2.0, height / 2.0
    verts = []
    ring = []
    for i in range(sides):
        a = 2 * math.pi * i / sides
        ring.append(len(verts))
        verts.append((radius * math.cos(a), radius * math.sin(a), z0))
    cb = len(verts); verts.append((0.0, 0.0, z0))
    apex = len(verts); verts.append((0.0, 0.0, z1))
    faces = []
    for i in range(sides):
        j = (i + 1) % sides
        faces.append((ring[i], ring[j], apex))
        faces.append((cb, ring[j], ring[i]))
    faces = orient_positive(verts, faces)
    return verts, faces


def rect_loop(x0, x1, y0, y1, sub):
    pts = []
    corners = [(x0, y0), (x1, y0), (x1, y1), (x0, y1)]
    for i in range(4):
        a, b = corners[i], corners[(i + 1) % 4]
        for k in range(sub):
            t = k / sub
            pts.append((a[0] + t * (b[0] - a[0]), a[1] + t * (b[1] - a[1])))
    return pts


def build_stepped(tiers):
    """tiers: [(z0, z1, loop_ccw)] with matching loop vertex counts."""
    verts = []
    faces = []
    n = len(tiers[0][2])
    loff, uoff = [], []
    for z0, z1, loop in tiers:
        loff.append(len(verts))
        verts.extend((x, y, z0) for x, y in loop)
        uoff.append(len(verts))
        verts.extend((x, y, z1) for x, y in loop)
        for j in range(n):
            k = (j + 1) % n
            faces.append((loff[-1] + j, loff[-1] + k, uoff[-1] + j))
            faces.append((loff[-1] + k, uoff[-1] + k, uoff[-1] + j))

    def cap(loop, z, off, top):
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

    cap(tiers[0][2], tiers[0][0], loff[0], False)
    cap(tiers[-1][2], tiers[-1][1], uoff[-1], True)

    def contains(outer, inner):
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
        a_loop, b_loop = tiers[i][2], tiers[i + 1][2]
        if contains(a_loop, b_loop):
            outer, oo, inner, io, flip = a_loop, uoff[i], b_loop, loff[i + 1], False
        else:
            outer, oo, inner, io, flip = b_loop, loff[i + 1], a_loop, uoff[i], True
        for j in range(n):
            k = (j + 1) % n
            tris = [(oo + j, oo + k, io + k), (oo + j, io + k, io + j)]
            for t in tris:
                faces.append((t[0], t[2], t[1]) if flip else t)
    faces = orient_positive(verts, faces)
    return verts, faces


def swept_polygon(profile, n_stations, arc, radius):
    """Sweep a simple CCW 2D profile along a planar circular arc.

    The profile lies in the radial/vertical plane; the path bends in XY. The
    asymmetric pentagon profile is intentionally not a straight extrusion when
    viewed along any axis, so it exercises the curved-sweep family.
    """
    verts = []
    m = len(profile)

    def pos(px, py, a):
        return ((radius + px) * math.cos(a), (radius + px) * math.sin(a), -py)

    for i in range(n_stations + 1):
        a = arc * i / n_stations
        for px, py in profile:
            verts.append(pos(px, py, a))
    faces = []
    for i in range(n_stations):
        for j in range(m):
            k = (j + 1) % m
            a, b = i * m + j, i * m + k
            faces.append((a, b, b + m))
            faces.append((a, b + m, a + m))
    for end in (0, 1):
        a = arc * end
        ci = len(verts)
        verts.append(pos(0.0, 0.0, a))
        for j in range(m):
            k = (j + 1) % m
            if end == 0:
                faces.append((ci, k, j))
            else:
                faces.append((ci, n_stations * m + j, n_stations * m + k))
    faces = orient_positive(verts, faces)
    return verts, faces


def wavy_blob(radius, rings, sectors):
    verts = []
    faces = []
    verts.append((0.0, 0.0, radius))
    for r in range(1, rings):
        phi = math.pi * r / rings
        for s in range(sectors):
            th = 2 * math.pi * s / sectors
            # Non-axisymmetric smooth radial deformation; generic field input.
            f = 1.0 + 0.10 * math.sin(3 * th) * math.sin(phi) ** 2 + 0.05 * math.cos(2 * th) * math.sin(2 * phi)
            rr = radius * f
            verts.append((rr * math.sin(phi) * math.cos(th),
                          rr * math.sin(phi) * math.sin(th),
                          rr * math.cos(phi)))
    bottom = len(verts)
    verts.append((0.0, 0.0, -radius))
    for s in range(sectors):
        sn = (s + 1) % sectors
        faces.append((0, 1 + s, 1 + sn))
    for r in range(rings - 2):
        a0 = 1 + r * sectors
        b0 = a0 + sectors
        for s in range(sectors):
            sn = (s + 1) % sectors
            faces.append((a0 + s, b0 + s, a0 + sn))
            faces.append((a0 + sn, b0 + s, b0 + sn))
    a0 = 1 + (rings - 2) * sectors
    for s in range(sectors):
        sn = (s + 1) % sectors
        faces.append((a0 + s, bottom, a0 + sn))
    faces = orient_positive(verts, faces)
    return verts, faces


def make_component(shape, R, scale, shift):
    v, f = shape
    return transform(v, R, scale, shift), f


def combine_parts(parts, header_name):
    """parts: [(verts, faces)] in world coordinates."""
    verts = []
    faces = []
    for idx, (v, f) in enumerate(parts):
        check_closed(v, f, f"{header_name} component {idx}")
        off = len(verts)
        verts.extend(v)
        faces.extend((a + off, b + off, c + off) for a, b, c in f)
    return verts, faces


def place_two(shape0, shape1, R0, R1, scale0, scale1, gap=6.0, yz0=(0.0, 0.0), yz1=(0.0, 0.0)):
    v0 = transform(shape0[0], R0, scale0, (0.0, 0.0, 0.0))
    v1 = transform(shape1[0], R1, scale1, (0.0, 0.0, 0.0))
    lo0, hi0 = bounds(v0)
    lo1, hi1 = bounds(v1)
    s0 = (-(hi0[0] + gap / 2.0), yz0[0] - (lo0[1] + hi0[1]) / 2.0, yz0[1] - (lo0[2] + hi0[2]) / 2.0)
    s1 = ((gap / 2.0 - lo1[0]), yz1[0] - (lo1[1] + hi1[1]) / 2.0, yz1[1] - (lo1[2] + hi1[2]) / 2.0)
    v0 = transform(shape0[0], R0, scale0, s0)
    v1 = transform(shape1[0], R1, scale1, s1)
    return [(v0, shape0[1]), (v1, shape1[1])]


def read_binary_stl(path):
    data = open(path, "rb").read()
    if len(data) < 84:
        raise ValueError("truncated STL")
    n = struct.unpack("<I", data[80:84])[0]
    if 84 + 50 * n != len(data):
        raise ValueError("ASCII or malformed STL not supported by fixture analyzer")
    lookup = {}
    pos = []
    faces = []
    for i in range(n):
        off = 84 + i * 50 + 12
        f = []
        for j in range(3):
            q = struct.unpack("<3f", data[off + j * 12: off + j * 12 + 12])
            if q not in lookup:
                lookup[q] = len(pos)
                pos.append(q)
            f.append(lookup[q])
        faces.append(tuple(f))
    return pos, faces


def analyze_stl(path):
    pos, faces = read_binary_stl(path)
    n = len(pos)
    parent = list(range(n))

    def root(i):
        while parent[i] != i:
            parent[i] = parent[parent[i]]
            i = parent[i]
        return i

    for a, b, c in faces:
        ra, rb, rc = root(a), root(b), root(c)
        parent[rb] = ra
        parent[rc] = ra
    groups = {}
    for f in faces:
        groups.setdefault(root(f[0]), []).append(f)
    comps = []
    for fs in sorted(groups.values(), key=lambda fs: faces.index(fs[0])):
        ids = sorted({v for f in fs for v in f})
        vs = [pos[i] for i in ids]
        lo, hi = bounds(vs)
        comps.append({
            "triangles": len(fs),
            "vertices": len(ids),
            "bounds": {"min": [round(x, 6) for x in lo], "max": [round(x, 6) for x in hi]},
            "signed_volume": round(signed_volume(pos, fs), 6),
        })
    return comps


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("outdir")
    ap.add_argument("--syn-source", default="research/holdouts/independent-components/fixtures/syn_disconnected_solids.stl")
    args = ap.parse_args()
    outdir = os.path.abspath(args.outdir)
    os.makedirs(outdir, exist_ok=True)

    R_id = rot3(0, 0, 0)
    R1 = rot3(0.43, -0.71, 1.13)
    R2 = rot3(-1.2, 0.55, 0.88)
    R3 = rot3(0.91, 0.37, -1.24)

    families = {
        "cube_sphere": (
            cube_sub(14.0, 14.0, 14.0, 6),
            sphere(22.0, 48, 96),
            {"base": (R_id, R_id, 1.0, 1.0, 8.0),
             "rot_shift": (R1, R2, 1.0, 1.0, 10.0),
             "size_ratio_small_large": (R3, R1, 0.45, 1.35, 7.0)},
        ),
        "cylinder_torus": (
            cylinder(13.0, 34.0, 160),
            torus(24.0, 7.5, 112, 56),
            {"base": (R_id, R_id, 1.0, 1.0, 9.0),
             "rot_shift": (R2, R3, 1.0, 1.0, 12.0),
             "size_ratio_small_large": (R1, R2, 0.5, 1.25, 8.0)},
        ),
        "stepped_cone": (
            build_stepped([(-12.0, 0.0, rect_loop(-22, 22, -16, 16, 8)),
                           (0.0, 12.0, rect_loop(-13, 13, -9, 9, 8))]),
            cone(20.0, 42.0, 192),
            {"base": (R_id, R_id, 1.0, 1.0, 8.0),
             "rot_shift": (R3, R1, 1.0, 1.0, 10.0),
             "size_ratio_small_large": (R2, R3, 1.35, 0.45, 7.0)},
        ),
        "swept_shaft_ellipsoid": (
            swept_polygon([(-3.0, -1.0), (1.0, -2.0), (3.0, 0.0), (1.0, 2.0), (-2.0, 1.0)], 180, 1.48, 27.0),
            ellipsoid(30.0, 50.0, 96, 48),
            {"base": (R_id, R_id, 1.0, 1.0, 8.0),
             "rot_shift": (R2, R1, 1.0, 1.0, 10.0),
             "size_ratio_small_large": (R3, R2, 0.55, 1.25, 7.0)},
        ),
        "freeform_blob_cube": (
            wavy_blob(20.0, 32, 64),
            cube_sub(12.0, 12.0, 12.0, 6),
            {"base": (R_id, R_id, 1.0, 1.0, 8.0),
             "rot_shift": (R1, R3, 1.0, 1.0, 10.0)},
        ),
    }

    yz_offsets = {
        "base": ((0.0, 0.0), (0.0, 0.0)),
        "rot_shift": ((-18.0, 12.0), (22.0, -15.0)),
        "size_ratio_small_large": ((11.0, -9.0), (-14.0, 17.0)),
    }
    manifest = []
    for fam, (s0, s1, variants) in families.items():
        for vname, (r0, r1, sc0, sc1, gap) in variants.items():
            name = f"{fam}__{vname}"
            yz0, yz1 = yz_offsets.get(vname, ((0.0, 0.0), (0.0, 0.0)))
            parts = place_two(s0, s1, r0, r1, sc0, sc1, gap=gap,
                              yz0=yz0, yz1=yz1)
            verts, faces = combine_parts(parts, name)
            path = os.path.join(outdir, name + ".stl")
            write_stl(path, verts, faces, f"Deshimator independent components fixture {name}".encode())
            comps = analyze_stl(path)
            if len(comps) != 2:
                raise ValueError(f"{name}: expected 2 components, got {len(comps)}")
            raw = open(path, "rb").read()
            manifest.append({
                "name": name,
                "category": "positive",
                "family": fam,
                "variant": vname,
                "expected_mode": "analytic-components",
                "expected_components": len(comps),
                "input_triangles": len(faces),
                "stl_sha256": hashlib.sha256(raw).hexdigest(),
                "stl_bytes": len(raw),
                "bounds": {"min": [round(x, 6) for x in bounds(verts)[0]],
                           "max": [round(x, 6) for x in bounds(verts)[1]]},
                "components": comps,
            })

    # Negative controls: each consists of two or more closed shells that must
    # be rejected by relation classification without repair.
    negs = {}
    # Intersecting: overlapping boxes with distinct vertex coordinates.
    b1v, b1f = cube_sub(12.0, 10.0, 8.0, 1)
    b1v = transform(b1v, R_id, 1.0, (-5.0, 0.0, 0.0))
    b2v, b2f = cube_sub(9.0, 11.0, 7.0, 1)
    b2v = transform(b2v, R_id, 1.0, (5.0, 3.0, 2.0))
    negs["negative_intersecting"] = (combine_parts([(b1v, b1f), (b2v, b2f)], "negative_intersecting"), "intersecting", 2)

    # Touching: small box face touches a larger box face; no shared vertices
    # so welded connectivity still finds two components.
    t1v, t1f = cube_sub(20.0, 15.0, 12.0, 1)
    t2v, t2f = cube_sub(10.0, 8.0, 6.0, 1)
    t2v = transform(t2v, R_id, 1.0, (30.0, 0.0, 0.0))  # t2 min x=20 == t1 max x
    negs["negative_touching"] = (combine_parts([(t1v, t1f), (t2v, t2f)], "negative_touching"), "touching", 2)

    # Nested cavity shell: an inward-wound closed shell wholly inside a closed
    # outer shell. Must be rejected as nested before any winding repair.
    outer_v, outer_f = cube_sub(30.0, 25.0, 20.0, 1)
    inner_v, inner_f = cube_sub(8.0, 7.0, 6.0, 1)
    inner_v = transform(inner_v, R_id, 1.0, (2.0, -1.0, 3.0))
    inner_f = [(a, c, b) for a, b, c in inner_f]  # inward cavity shell
    negs["negative_nested"] = (combine_parts([(outer_v, outer_f), (inner_v, inner_f)], "negative_nested"), "nested", 2)

    for name, ((verts, faces), relation, expected) in negs.items():
        path = os.path.join(outdir, name + ".stl")
        write_stl(path, verts, faces, f"Deshimator independent components negative {name}".encode())
        comps = analyze_stl(path)
        if len(comps) != expected:
            raise ValueError(f"{name}: expected {expected} components, got {len(comps)}")
        raw = open(path, "rb").read()
        manifest.append({
            "name": name,
            "category": "negative",
            "expected_relation": relation,
            "expected_components": len(comps),
            "input_triangles": len(faces),
            "stl_sha256": hashlib.sha256(raw).hexdigest(),
            "stl_bytes": len(raw),
            "bounds": {"min": [round(x, 6) for x in bounds(verts)[0]],
                       "max": [round(x, 6) for x in bounds(verts)[1]]},
            "components": comps,
        })

    # Copy the existing read-only synthetic fixture fixture into this holdout.
    syn_src = args.syn_source
    syn_dst = os.path.join(outdir, "syn_disconnected_solids.stl")
    if os.path.isfile(syn_src):
        data = open(syn_src, "rb").read()
    elif os.path.isfile(syn_dst):
        data = open(syn_dst, "rb").read()
    else:
        raise FileNotFoundError("syn_disconnected_solids source not found: " + syn_src)
    with open(syn_dst, "wb") as f:
        f.write(data)
    comps = analyze_stl(syn_dst)
    manifest.append({
        "name": "syn_disconnected_solids",
        "category": "positive",
        "family": "external_syn_disconnected_solids",
        "variant": "copy",
        "expected_mode": "analytic-components",
        "expected_components": len(comps),
        "input_triangles": sum(c["triangles"] for c in comps),
        "stl_sha256": hashlib.sha256(data).hexdigest(),
        "stl_bytes": len(data),
        "components": comps,
    })

    with open(os.path.join(outdir, "manifest.json"), "w") as f:
        json.dump({"generator": os.path.basename(__file__), "fixtures": manifest}, f, indent=2, sort_keys=True)
    print(f"wrote {len(manifest)} binary STL fixtures and manifest.json to {outdir}")


if __name__ == "__main__":
    main()

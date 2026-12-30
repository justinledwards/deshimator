#!/usr/bin/env python3
"""Independent stdlib-only generator of analytic guide fixtures.

Writes binary STL meshes and JSON ground truth for:
  * rounded_box: 6 planar faces, 12 quarter-cylinder fillets, 8 sphere
    octants. Ground truth = 24 straight plane/cylinder seams + 24 circular
    cylinder/sphere seam quarter-arcs.
  * cylinder: open slotted cylindrical shell. Ground truth = 2 circular rim
    arcs + 2 straight seam boundary lines.
  * torus: smooth closed torus R=2.5, r=0.7. Ground truth = outer/inner
    ridge and valley longitude circles + meridians through every ridge vertex
    (curvature-line net).
  * gear: smoothly splined polar gear profile extruded along z. Ground truth
    = top and bottom analytic outline curves.
  * close_folds: two disconnected thin boxes separated by a small gap, used
    only for fold-bridge false-positive checks (no analytic guide matching).

Every shape is emitted in a base frame and in a rotated/scaled/translated
frame. All geometry is analytic and deterministic.
"""
import hashlib
import json
import math
import os
import struct
import sys

OUT_DEFAULT = os.path.join(os.path.dirname(os.path.abspath(__file__)), "fixtures")


def write_stl(path, tris):
    with open(path, "wb") as f:
        f.write(b"deshimator feature-routes analytic generator".ljust(80, b"\0"))
        f.write(struct.pack("<I", len(tris)))
        for a, b, c in tris:
            ux, uy, uz = b[0] - a[0], b[1] - a[1], b[2] - a[2]
            vx, vy, vz = c[0] - a[0], c[1] - a[1], c[2] - a[2]
            nx, ny, nz = uy * vz - uz * vy, uz * vx - ux * vz, ux * vy - uy * vx
            l = math.sqrt(nx * nx + ny * ny + nz * nz) or 1.0
            f.write(struct.pack("<12fH", nx / l, ny / l, nz / l,
                                a[0], a[1], a[2], b[0], b[1], b[2],
                                c[0], c[1], c[2], 0))


def vsub(a, b):
    return (a[0] - b[0], a[1] - b[1], a[2] - b[2])


def vcross(a, b):
    return (a[1] * b[2] - a[2] * b[1],
            a[2] * b[0] - a[0] * b[2],
            a[0] * b[1] - a[1] * b[0])


def vdot(a, b):
    return a[0] * b[0] + a[1] * b[1] + a[2] * b[2]


def vnorm(a):
    return math.sqrt(vdot(a, a))


def vunit(a):
    l = vnorm(a) or 1.0
    return (a[0] / l, a[1] / l, a[2] / l)


class MeshBuilder:
    def __init__(self):
        self.verts = []
        self.vmap = {}
        self.tris = []

    def vid(self, p):
        key = (round(p[0], 7), round(p[1], 7), round(p[2], 7))
        if key in self.vmap:
            return self.vmap[key]
        i = len(self.verts)
        self.verts.append((key[0], key[1], key[2]))
        self.vmap[key] = i
        return i

    def tri(self, a, b, c, expected=None):
        if expected is not None:
            n = vcross(vsub(self.verts[b], self.verts[a]),
                       vsub(self.verts[c], self.verts[a]))
            if vdot(n, expected) < 0:
                b, c = c, b
        if a == b or b == c or c == a:
            return
        # Preserve orientation; duplicate-face detection is done independently.
        self.tris.append((a, b, c))

    def quad(self, a, b, c, d, expected=None):
        self.tri(a, b, c, expected)
        self.tri(a, c, d, expected)

    def tri_points(self):
        return [(self.verts[a], self.verts[b], self.verts[c]) for a, b, c in self.tris]


def rounded_box(W=2.4, r=0.8, n=8, nt=8, np_=8):
    """Minkowski sum of cube [-W,W]^3 and ball radius r."""
    mb = MeshBuilder()
    # Planar face grids (6 faces).
    for axis in range(3):
        for sign in (-1, 1):
            others = [a for a in range(3) if a != axis]

            def pt(i, j, axis=axis, sign=sign, others=others):
                p = [0.0, 0.0, 0.0]
                p[axis] = sign * (W + r)
                a, b = others
                p[a] = -W + 2 * W * i / n
                p[b] = -W + 2 * W * j / n
                return tuple(p)
            ids = [[mb.vid(pt(i, j)) for j in range(n + 1)] for i in range(n + 1)]
            exp = [0.0, 0.0, 0.0]
            exp[axis] = sign
            for i in range(n):
                for j in range(n):
                    mb.quad(ids[i][j], ids[i + 1][j], ids[i + 1][j + 1], ids[i][j + 1], tuple(exp))
    # Cylinders: each box edge parallel to axis, with signs sx,sy for the two
    # perpendicular coordinates. theta in [0,pi/2] maps between the two
    # adjacent planes; along coordinate in [-W,W].
    for axis in range(3):
        uax, vax = [a for a in range(3) if a != axis]
        for su in (-1, 1):
            for sv in (-1, 1):
                def pt(theta, t, axis=axis, uax=uax, vax=vax, su=su, sv=sv):
                    p = [0.0, 0.0, 0.0]
                    p[uax] = su * (W + r * math.cos(theta))
                    p[vax] = sv * (W + r * math.sin(theta))
                    p[axis] = -W + 2 * W * t
                    return tuple(p)
                ids = [[mb.vid(pt(math.pi * 0.5 * i / nt, j / n))
                        for j in range(n + 1)] for i in range(nt + 1)]
                for i in range(nt):
                    th = math.pi * 0.5 * (i + 0.5) / nt
                    exp = [0.0, 0.0, 0.0]
                    exp[uax] = su * math.cos(th)
                    exp[vax] = sv * math.sin(th)
                    for j in range(n):
                        mb.quad(ids[i][j], ids[i + 1][j], ids[i + 1][j + 1], ids[i][j + 1], tuple(exp))
    # Sphere octants centered at (sx W, sy W, sz W).
    for sx in (-1, 1):
        for sy in (-1, 1):
            for sz in (-1, 1):
                def dirv(theta, phi, sx=sx, sy=sy, sz=sz):
                    return (sx * math.cos(phi) * math.cos(theta),
                            sy * math.cos(phi) * math.sin(theta),
                            sz * math.sin(phi))
                def pt(theta, phi, sx=sx, sy=sy, sz=sz):
                    d = dirv(theta, phi)
                    return (sx * W + r * d[0], sy * W + r * d[1], sz * W + r * d[2])
                grid = [[mb.vid(pt(math.pi * 0.5 * i / nt, math.pi * 0.5 * j / np_))
                         for j in range(np_ + 1)] for i in range(nt + 1)]
                for i in range(nt):
                    for j in range(np_):
                        th = math.pi * 0.5 * (i + 0.5) / nt
                        ph = math.pi * 0.5 * (j + 0.5) / np_
                        exp = dirv(th, ph)
                        if j + 1 < np_:
                            mb.quad(grid[i][j], grid[i + 1][j], grid[i + 1][j + 1], grid[i][j + 1], exp)
                        else:
                            mb.tri(grid[i][j], grid[i + 1][j], grid[i + 1][j + 1], exp)
    guides = []
    # 24 straight plane/cylinder seams: on each plane square boundary edge,
    # at coordinate sign*(W+r) on plane axis and sign2*W on one other axis.
    for axis in range(3):
        for sign in (-1, 1):
            others = [a for a in range(3) if a != axis]
            for oi, other in enumerate(others):
                third = others[1 - oi]
                for s2 in (-1, 1):
                    p0 = [0.0, 0.0, 0.0]
                    p1 = [0.0, 0.0, 0.0]
                    p0[axis] = p1[axis] = sign * (W + r)
                    p0[other] = p1[other] = s2 * W
                    p0[third] = -W
                    p1[third] = W
                    pts = [tuple(p0), tuple(p1)]
                    guides.append({
                        "kind": "line", "source": "plane_cylinder_seam", "closed": False,
                        "start": list(pts[0]), "end": list(pts[1]),
                        "start_tangent": list(vunit(vsub(pts[1], pts[0]))),
                        "end_tangent": list(vunit(vsub(pts[1], pts[0]))),
                        "samples": [list(pts[0]), list(pts[1])],
                    })
    # 24 circular cylinder/sphere seam arcs: for each sphere octant, three
    # boundary quarter arcs (coordinate planes).
    for sx in (-1, 1):
        for sy in (-1, 1):
            for sz in (-1, 1):
                center = (sx * W, sy * W, sz * W)
                signs = (sx, sy, sz)
                for zero_axis in range(3):
                    other = [a for a in range(3) if a != zero_axis]
                    # Arc in the coordinate plane fixed at the octant center;
                    # direction signs on the two free axes are always the
                    # octant's outward signs (quarter circle).
                    o0, o1 = other[0], other[1]
                    axis_dir = [0.0, 0.0, 0.0]
                    # eps = orientation of (zero_axis, o0, o1)
                    eps = 1.0 if (zero_axis, o0, o1) in ((0, 1, 2), (1, 2, 0), (2, 0, 1)) else -1.0
                    axis_dir[zero_axis] = eps * signs[o0] * signs[o1]
                    samples = []
                    n_s = 16
                    for k in range(n_s + 1):
                        ang = (math.pi * 0.5) * k / n_s
                        p = list(center)
                        p[o0] += r * signs[o0] * math.cos(ang)
                        p[o1] += r * signs[o1] * math.sin(ang)
                        samples.append(list(p))
                    t0 = vunit(vsub(samples[1], samples[0]))
                    t1 = vunit(vsub(samples[-1], samples[-2]))
                    guides.append({
                        "kind": "arc", "source": "cylinder_sphere_seam", "closed": False,
                        "start": samples[0], "end": samples[-1],
                        "start_tangent": list(t0), "end_tangent": list(t1),
                        "center": list(center), "axis": list(axis_dir), "radius": r,
                        "samples": samples,
                    })
    return mb, {"shape": "rounded_box", "group": "rounded_box", "guides": guides}


def slotted_cylinder(R=2.0, H=2.0, ntheta=48, nz=4, gap_deg=6.0):
    """Open cylindrical shell with a small angular slit."""
    mb = MeshBuilder()
    gap = math.radians(gap_deg)
    theta_max = 2 * math.pi - gap

    def pt(theta, z):
        return (R * math.cos(theta), R * math.sin(theta), -H + 2 * H * z)
    grid = [[mb.vid(pt(theta_max * i / ntheta, j / nz))
             for j in range(nz + 1)] for i in range(ntheta + 1)]
    for i in range(ntheta):
        th = theta_max * (i + 0.5) / ntheta
        exp = (math.cos(th), math.sin(th), 0.0)
        for j in range(nz):
            mb.quad(grid[i][j], grid[i + 1][j], grid[i + 1][j + 1], grid[i][j + 1], exp)
    guides = []
    # two seam straight lines at theta=0 and theta=theta_max
    for theta in (0.0, theta_max):
        p0 = pt(theta, 0.0)
        p1 = pt(theta, 1.0)
        guides.append({
            "kind": "line", "source": "boundary_seam", "closed": False,
            "start": list(p0), "end": list(p1),
            "start_tangent": [0.0, 0.0, 1.0], "end_tangent": [0.0, 0.0, 1.0],
            "samples": [list(p0), list(p1)],
        })
    # two rim boundary arcs (almost full circles)
    for zval in (-H, H):
        samples = []
        n_s = 64
        for k in range(n_s + 1):
            th = theta_max * k / n_s
            samples.append([R * math.cos(th), R * math.sin(th), zval])
        t0 = [0.0, 1.0, 0.0]
        t1 = [-math.sin(theta_max), math.cos(theta_max), 0.0]
        guides.append({
            "kind": "arc", "source": "boundary_rim", "closed": False,
            "start": samples[0], "end": samples[-1],
            "start_tangent": t0, "end_tangent": t1,
            "center": [0.0, 0.0, zval], "axis": [0.0, 0.0, 1.0], "radius": R,
            "samples": samples,
        })
    return mb, {"shape": "cylinder", "group": "cylinder", "guides": guides}


def torus(R=2.5, r=0.7, nphi=48, ntheta=20):
    mb = MeshBuilder()

    def pt(phi, theta):
        rad = R + r * math.cos(theta)
        return (rad * math.cos(phi), rad * math.sin(phi), r * math.sin(theta))

    # parameter grid: phi index i (0..nphi-1 cyclic), theta index j (0..ntheta-1
    # cyclic). Use a seam duplicate? For closed topology we need wrap indices
    # to share vertices; build grid [nphi][ntheta] and wrap.
    grid = [[mb.vid(pt(2 * math.pi * i / nphi, 2 * math.pi * j / ntheta))
             for j in range(ntheta)] for i in range(nphi)]
    for i in range(nphi):
        for j in range(ntheta):
            a = grid[i][j]
            b = grid[(i + 1) % nphi][j]
            c = grid[(i + 1) % nphi][(j + 1) % ntheta]
            d = grid[i][(j + 1) % ntheta]
            phi = 2 * math.pi * (i + 0.5) / nphi
            theta = 2 * math.pi * (j + 0.5) / ntheta
            exp = (math.cos(theta) * math.cos(phi),
                   math.cos(theta) * math.sin(phi), math.sin(theta))
            mb.quad(a, b, c, d, exp)
    guides = []
    # outer and inner longitude circles (ridge at theta=0, valley at pi)
    for theta, src in ((0.0, "torus_ridge_longitude"), (math.pi, "torus_valley_longitude")):
        rad = R + r * math.cos(theta)
        samples = []
        n_s = 48
        for k in range(n_s):
            phi = 2 * math.pi * k / n_s
            samples.append([rad * math.cos(phi), rad * math.sin(phi), r * math.sin(theta)])
        center = [0.0, 0.0, r * math.sin(theta)]
        axis = [0.0, 0.0, 1.0]
        t0 = [0.0, 1.0, 0.0]
        guides.append({
            "kind": "circle", "source": src, "closed": True,
            "start": samples[0], "end": samples[0],
            "start_tangent": t0, "end_tangent": t0,
            "center": center, "axis": axis, "radius": rad,
            "samples": samples + [samples[0]],
        })
    # all meridian circles through every grid longitude vertex
    for i in range(nphi):
        phi = 2 * math.pi * i / nphi
        samples = []
        n_s = 32
        for k in range(n_s):
            theta = 2 * math.pi * k / n_s
            samples.append(list(pt(phi, theta)))
        center = [R * math.cos(phi), R * math.sin(phi), 0.0]
        axis = [-math.sin(phi), math.cos(phi), 0.0]
        # tangent along increasing theta at theta=0: derivative wrt theta
        t0 = (-math.sin(0.0) * math.cos(phi), -math.sin(0.0) * math.sin(phi), math.cos(0.0))
        guides.append({
            "kind": "circle", "source": "torus_meridian", "closed": True,
            "start": samples[0], "end": samples[0],
            "start_tangent": list(t0), "end_tangent": list(t0),
            "center": center, "axis": axis, "radius": r,
            "samples": samples + [samples[0]],
        })
    return mb, {"shape": "torus", "group": "torus", "guides": guides,
                "parameters": {"R": R, "r": r, "nphi": nphi, "ntheta": ntheta}}


def gear(R=3.0, A=0.4, A2=0.1, N=8, H=1.4, ntheta=512, nz=2):
    mb = MeshBuilder()

    def rad(theta):
        return R + A * math.cos(N * theta) + A2 * math.cos(2 * N * theta)

    def rim(th, z):
        r = rad(th)
        return (r * math.cos(th), r * math.sin(th), z)
    # top/bottom cap centers and rim rings
    center_top = mb.vid((0.0, 0.0, H))
    center_bot = mb.vid((0.0, 0.0, -H))
    ring_top = [mb.vid(rim(2 * math.pi * i / ntheta, H)) for i in range(ntheta)]
    ring_bot = [mb.vid(rim(2 * math.pi * i / ntheta, -H)) for i in range(ntheta)]
    # side rows
    rows = []
    for j in range(nz + 1):
        z = -H + 2 * H * j / nz
        rows.append([mb.vid(rim(2 * math.pi * i / ntheta, z)) for i in range(ntheta)])
    for i in range(ntheta):
        th = 2 * math.pi * (i + 0.5) / ntheta
        r = rad(th)
        dr = -A * N * math.sin(N * th) - A2 * 2 * N * math.sin(2 * N * th)
        # outward normal for polar curve extruded along z: (r cos, r sin, -dr) tangential? approximate radial
        exp = (math.cos(th), math.sin(th), 0.0)
        for j in range(nz):
            a, b = rows[j][i], rows[j][(i + 1) % ntheta]
            c, d = rows[j + 1][(i + 1) % ntheta], rows[j + 1][i]
            mb.quad(a, b, c, d, exp)
        mb.tri(center_top, ring_top[(i + 1) % ntheta], ring_top[i], (0.0, 0.0, 1.0))
        mb.tri(center_bot, ring_bot[i], ring_bot[(i + 1) % ntheta], (0.0, 0.0, -1.0))
    guides = []
    for zval, src in ((H, "gear_top_outline"), (-H, "gear_bottom_outline")):
        samples = []
        n_s = 256
        for k in range(n_s):
            th = 2 * math.pi * k / n_s
            r = rad(th)
            samples.append([r * math.cos(th), r * math.sin(th), zval])
        # analytic tangent at theta=0 (start)
        th0 = 0.0
        r0 = rad(th0)
        dr0 = -A * N * math.sin(N * th0) - A2 * 2 * N * math.sin(2 * N * th0)
        t0 = vunit((dr0 * math.cos(th0) - r0 * math.sin(th0),
                    dr0 * math.sin(th0) + r0 * math.cos(th0), 0.0))
        guides.append({
            "kind": "curve", "source": src, "closed": True,
            "start": samples[0], "end": samples[0],
            "start_tangent": list(t0), "end_tangent": list(t0),
            "samples": samples + [samples[0]],
        })
    return mb, {"shape": "gear", "group": "gear", "guides": guides,
                "parameters": {"R": R, "A": A, "A2": A2, "N": N, "H": H}}


def close_folds(box=1.6, thick=0.12, gap=0.28):
    """Two disconnected parallel thin boxes separated by a small gap."""
    mb = MeshBuilder()
    tris = []

    def add_box(x0, x1, y0, y1, z0, z1):
        v = [(x0, y0, z0), (x1, y0, z0), (x1, y1, z0), (x0, y1, z0),
             (x0, y0, z1), (x1, y0, z1), (x1, y1, z1), (x0, y1, z1)]
        q = [((0, 3, 2, 1), (0, 0, -1)), ((4, 5, 6, 7), (0, 0, 1)),
             ((0, 1, 5, 4), (0, -1, 0)), ((2, 3, 7, 6), (0, 1, 0)),
             ((1, 2, 6, 5), (1, 0, 0)), ((3, 0, 4, 7), (-1, 0, 0))]
        for ids, exp in q:
            a, b, c, d = [mb.vid(v[k]) for k in ids]
            mb.quad(a, b, c, d, exp)
    # two plates at z centers +/- (thick/2 + gap/2)
    sep = thick + gap
    add_box(-box, box, -box, box, -sep, -sep + thick)
    add_box(-box, box, -box, box, sep - thick, sep)
    return mb, {"shape": "close_folds", "group": "close_folds", "guides": [],
                "gap": gap, "thickness": thick,
                "components": 2}


def transform_point(p, rot=True, scale=1.0, trans=(0.0, 0.0, 0.0)):
    x, y, z = p
    if rot:
        # Rz(37 deg) then Rx(23 deg)
        a = math.radians(37.0)
        ca, sa = math.cos(a), math.sin(a)
        x, y = ca * x - sa * y, sa * x + ca * y
        b = math.radians(23.0)
        cb, sb = math.cos(b), math.sin(b)
        y, z = cb * y - sb * z, sb * y + cb * z
    x, y, z = x * scale, y * scale, z * scale
    return (x + trans[0], y + trans[1], z + trans[2])


def transform_dir(p, rot=True):
    return vunit(transform_point(p, rot=rot, scale=1.0, trans=(0.0, 0.0, 0.0)))


def transform_ground_truth(gt, rot, scale, trans):
    def tp(p):
        return list(transform_point(p, rot=rot, scale=scale, trans=trans))
    out = json.loads(json.dumps(gt))
    for g in out.get("guides", []):
        for key in ("start", "end", "center"):
            if key in g and g[key] is not None:
                g[key] = tp(g[key])
        for key in ("start_tangent", "end_tangent"):
            if key in g and g[key] is not None:
                g[key] = list(transform_dir(g[key], rot=rot))
        if "axis" in g and g["axis"] is not None:
            g["axis"] = list(transform_dir(g["axis"], rot=rot))
        if "radius" in g:
            g["radius"] = g["radius"] * scale
        if "samples" in g:
            g["samples"] = [tp(p) for p in g["samples"]]
    return out


def main():
    out = sys.argv[1] if len(sys.argv) > 1 else OUT_DEFAULT
    os.makedirs(out, exist_ok=True)
    shapes = {
        "rounded_box": rounded_box(),
        "cylinder": slotted_cylinder(),
        "torus": torus(),
        "gear": gear(),
        "close_folds": close_folds(),
    }
    variants = {
        "base": (False, 1.0, (0.0, 0.0, 0.0)),
        "rot37_scale_trans": (True, 1.7, (13.0, -7.0, 5.0)),
    }
    manifest = []
    for name, (mb, gt) in shapes.items():
        for vname, (rot, scale, trans) in variants.items():
            fname = "%s__%s.stl" % (name, vname)
            path = os.path.join(out, fname)
            tris = mb.tri_points()
            tris_t = []
            for a, b, c in tris:
                pa = transform_point(a, rot, scale, trans)
                pb = transform_point(b, rot, scale, trans)
                pc = transform_point(c, rot, scale, trans)
                if rot:
                    # preserve orientation (rotation has det +1)
                    pass
                tris_t.append((pa, pb, pc))
            write_stl(path, tris_t)
            with open(path, "rb") as f:
                sha = hashlib.sha256(f.read()).hexdigest()
            gt_t = transform_ground_truth(gt, rot, scale, trans)
            gt_t["variant"] = vname
            gt_t["file"] = fname
            gt_t["sha256"] = sha
            gt_t["triangles"] = len(tris_t)
            gt_t["vertices"] = len(mb.verts)
            gt_path = os.path.join(out, "%s__%s.json" % (name, vname))
            with open(gt_path, "w") as f:
                json.dump(gt_t, f, sort_keys=True, separators=(",", ":"))
                f.write("\n")
            manifest.append({"shape": name, "variant": vname, "file": fname,
                             "sha256": sha, "triangles": len(tris_t),
                             "ground_truth_guides": len(gt_t.get("guides", []))})
            print("wrote", fname, "tris", len(tris_t), "gt_guides", len(gt_t.get("guides", [])))
    with open(os.path.join(out, "manifest.json"), "w") as f:
        json.dump({"fixtures": manifest}, f, indent=2, sort_keys=True)
        f.write("\n")


if __name__ == "__main__":
    main()

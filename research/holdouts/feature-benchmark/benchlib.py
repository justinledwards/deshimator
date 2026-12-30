#!/usr/bin/env python3
"""Standalone geometry/IO helpers for the independent feature-guide benchmark.

Python standard library only.  This module intentionally contains no imports
from the repository solver and no per-model tuning.  It is shared by the
classical baseline processes and by the metrics harness.
"""
import collections
import hashlib
import json
import math
import os
import struct

# ---------------------------------------------------------------------------
# Basic vector helpers (tuples of 3 floats)
# ---------------------------------------------------------------------------

def vsub(a, b):
    return (a[0] - b[0], a[1] - b[1], a[2] - b[2])


def vadd(a, b):
    return (a[0] + b[0], a[1] + b[1], a[2] + b[2])


def vmul(a, s):
    return (a[0] * s, a[1] * s, a[2] * s)


def vdot(a, b):
    return a[0] * b[0] + a[1] * b[1] + a[2] * b[2]


def vcross(a, b):
    return (a[1] * b[2] - a[2] * b[1],
            a[2] * b[0] - a[0] * b[2],
            a[0] * b[1] - a[1] * b[0])


def vnorm(a):
    return math.sqrt(a[0] * a[0] + a[1] * a[1] + a[2] * a[2])


def vunit(a):
    n = vnorm(a)
    if n <= 1e-300:
        return (0.0, 0.0, 0.0)
    return (a[0] / n, a[1] / n, a[2] / n)


def vdist(a, b):
    return math.sqrt((a[0] - b[0]) ** 2 + (a[1] - b[1]) ** 2 + (a[2] - b[2]) ** 2)


def bbox_diag(verts):
    if not verts:
        return 0.0
    lo = [min(v[k] for v in verts) for k in range(3)]
    hi = [max(v[k] for v in verts) for k in range(3)]
    return math.sqrt(sum((hi[k] - lo[k]) ** 2 for k in range(3)))


def sha256_file(path):
    h = hashlib.sha256()
    with open(path, "rb") as f:
        for chunk in iter(lambda: f.read(1 << 20), b""):
            h.update(chunk)
    return h.hexdigest()


# ---------------------------------------------------------------------------
# Mesh loaders
# ---------------------------------------------------------------------------

def read_obj(path):
    """Read an indexed triangle mesh from OBJ without position welding.

    This preserves the file's vertex indices (important for ABC annotation
    vert_indices).  Polygons are fan-triangulated.
    """
    verts = []
    faces = []
    with open(path, "r", errors="replace") as f:
        for line in f:
            if line.startswith("v "):
                p = line.split()
                if len(p) >= 4:
                    verts.append((float(p[1]), float(p[2]), float(p[3])))
            elif line.startswith("f "):
                idx = []
                for tok in line.split()[1:]:
                    if tok.startswith("#"):
                        break
                    a = int(tok.split("/")[0])
                    if a < 0:
                        a = len(verts) + a
                    else:
                        a -= 1
                    idx.append(a)
                for i in range(1, len(idx) - 1):
                    faces.append((idx[0], idx[i], idx[i + 1]))
    return verts, faces


def _weld_face_vertices(positions):
    mp = {}
    verts = []
    faces = []
    for tri in positions:
        f = []
        for p in tri:
            key = (float(p[0]), float(p[1]), float(p[2]))
            j = mp.get(key)
            if j is None:
                j = len(verts)
                mp[key] = j
                verts.append(key)
            f.append(j)
        faces.append((f[0], f[1], f[2]))
    return verts, faces


def _read_stl_ascii(path):
    tris = []
    cur = []
    with open(path, "r", errors="replace") as f:
        for line in f:
            s = line.strip()
            if s.startswith("vertex"):
                p = s.split()
                cur.append((float(p[1]), float(p[2]), float(p[3])))
                if len(cur) == 3:
                    tris.append(tuple(cur))
                    cur = []
    return tris


def _read_stl_binary(path):
    with open(path, "rb") as f:
        data = f.read()
    if len(data) < 84:
        raise ValueError("short binary STL")
    n = struct.unpack_from("<I", data, 80)[0]
    if 84 + 50 * n != len(data):
        raise ValueError("binary STL size mismatch")
    tris = []
    off = 84
    for _ in range(n):
        vals = struct.unpack_from("<9f", data, off + 12)
        tris.append(((vals[0], vals[1], vals[2]),
                     (vals[3], vals[4], vals[5]),
                     (vals[6], vals[7], vals[8])))
        off += 50
    return tris


def read_stl(path, weld=True):
    """Read binary/ASCII STL.  Triangle-soup vertices are exact-welded by
    default (no epsilon merging), matching the benchmark's weld rule."""
    tris = None
    try:
        with open(path, "rb") as f:
            head = f.read(5)
        if head.lower().startswith(b"solid"):
            # ASCII files can theoretically start with "solid" too; verify
            # that the file length matches a binary STL before choosing.
            size = os.path.getsize(path)
            with open(path, "rb") as f:
                data = f.read()
            binary = False
            if len(data) >= 84:
                n = struct.unpack_from("<I", data, 80)[0]
                if 84 + 50 * n == len(data) and n > 0:
                    binary = True
            tris = _read_stl_binary(path) if binary else _read_stl_ascii(path)
        else:
            tris = _read_stl_binary(path)
    except Exception:
        tris = _read_stl_ascii(path)
    if not weld:
        verts = []
        faces = []
        for tri in tris:
            i = len(verts)
            verts.extend(tri)
            faces.append((i, i + 1, i + 2))
        return verts, faces
    return _weld_face_vertices(tris)


def load_mesh(path):
    ext = os.path.splitext(path)[1].lower()
    if ext == ".obj":
        return read_obj(path)
    if ext == ".stl":
        return read_stl(path, weld=True)
    if ext == ".off":
        verts, faces = [], []
        with open(path, "r", errors="replace") as f:
            header = f.readline().strip()
            if header != "OFF":
                if not header.startswith("OFF"):
                    raise ValueError("not an OFF file")
            counts = None
            for line in f:
                s = line.strip()
                if not s or s.startswith("#"):
                    continue
                counts = s.split()
                break
            nv, nf = int(counts[0]), int(counts[1])
            for _ in range(nv):
                p = f.readline().split()
                verts.append((float(p[0]), float(p[1]), float(p[2])))
            for _ in range(nf):
                p = f.readline().split()
                if not p:
                    continue
                cnt = int(p[0])
                idx = [int(x) for x in p[1:1 + cnt]]
                for i in range(1, cnt - 1):
                    faces.append((idx[0], idx[i], idx[i + 1]))
        return verts, faces
    raise ValueError("unsupported mesh extension: %s" % ext)


# ---------------------------------------------------------------------------
# Polyline helpers
# ---------------------------------------------------------------------------

def polyline_length(points, closed=False):
    if len(points) < 2:
        return 0.0
    l = 0.0
    n = len(points)
    for i in range(n - 1):
        l += vdist(points[i], points[i + 1])
    if closed:
        l += vdist(points[-1], points[0])
    return l


def normalize_curve_points(points, closed=False):
    """Convert a list of 3D points to canonical polyline form: consecutive
    zero-length duplicates removed; if closed and the last point duplicates
    the first, the duplicate is removed and the closure is implicit."""
    pts = [tuple(float(x) for x in p) for p in points]
    if len(pts) >= 2:
        out = [pts[0]]
        for p in pts[1:]:
            if vdist(p, out[-1]) > 1e-12:
                out.append(p)
        pts = out
    if closed and len(pts) >= 2 and vdist(pts[0], pts[-1]) <= 1e-9:
        pts = pts[:-1]
    if len(pts) == 1 and closed:
        closed = False
    return pts, bool(closed)


def polyline_samples(points, closed, step):
    """Midpoint subsegment samples with arc-length weights.

    Each segment is split into ceil(length/step) equal pieces; each piece
    contributes its midpoint and its length as weight.  Sum of weights equals
    polyline_length(points, closed)."""
    out = []
    if len(points) < 2 or step <= 0:
        return out
    n = len(points)
    segs = [(points[i], points[i + 1]) for i in range(n - 1)]
    if closed:
        segs.append((points[-1], points[0]))
    for a, b in segs:
        dx = b[0] - a[0]
        dy = b[1] - a[1]
        dz = b[2] - a[2]
        L = math.sqrt(dx * dx + dy * dy + dz * dz)
        if L <= 1e-15:
            continue
        k = int(math.ceil(L / step))
        if k < 1:
            k = 1
        w = L / k
        for j in range(k):
            t = (j + 0.5) / k
            out.append((a[0] + dx * t, a[1] + dy * t, a[2] + dz * t, w))
    return out


def polyline_end_tangents(points):
    """Return (start_point, end_point, start_tangent, end_tangent) using the
    first and last non-degenerate polyline segments."""
    if not points:
        return None, None, (0.0, 0.0, 0.0), (0.0, 0.0, 0.0)
    start = points[0]
    end = points[-1]
    st = (0.0, 0.0, 0.0)
    for i in range(len(points) - 1):
        d = vsub(points[i + 1], points[i])
        if vnorm(d) > 1e-14:
            st = vunit(d)
            break
    et = (0.0, 0.0, 0.0)
    for i in range(len(points) - 1, 0, -1):
        d = vsub(points[i], points[i - 1])
        if vnorm(d) > 1e-14:
            et = vunit(d)
            break
    return start, end, st, et


# ---------------------------------------------------------------------------
# Spatial index over a set of polylines (for point-to-polyline-set distance)
# ---------------------------------------------------------------------------

def _floor_cell(v, inv_cell):
    return int(math.floor(v * inv_cell))


class PolylineGrid:
    """Uniform-grid index of polyline segments.

    Query searches the 3x3x3 cell neighborhood (cell size = search radius).
    A segment that is within 'radius' of a query point always intersects that
    neighborhood.  Unbounded distances are returned as +inf (only distances
    <= max_tol matter to the benchmark).
    """

    def __init__(self, curves, cell_size):
        self.cell = float(cell_size)
        self.inv = 1.0 / self.cell
        self.segs = []          # (ax,ay,az,bx,by,bz,curve_idx)
        self.cells = {}         # (ix,iy,iz) -> list of seg ids
        cell = self.cell
        inv = self.inv
        for ci, c in enumerate(curves):
            pts = c["points"]
            cl = bool(c.get("closed", False))
            n = len(pts)
            if n < 2:
                continue
            segs = [(pts[i], pts[i + 1]) for i in range(n - 1)]
            if cl:
                segs.append((pts[-1], pts[0]))
            for a, b in segs:
                L = vdist(a, b)
                if L <= 1e-15:
                    continue
                sid = len(self.segs)
                self.segs.append((a[0], a[1], a[2], b[0], b[1], b[2], ci))
                # Split long segments into chunks <= cell/2 so that bbox
                # cell insertion stays local (avoid 3D bbox blow-up).
                nch = max(1, int(math.ceil(L / (0.5 * cell))))
                for j in range(nch):
                    t0 = j / nch
                    t1 = (j + 1) / nch
                    x0 = a[0] + (b[0] - a[0]) * t0
                    y0 = a[1] + (b[1] - a[1]) * t0
                    z0 = a[2] + (b[2] - a[2]) * t0
                    x1 = a[0] + (b[0] - a[0]) * t1
                    y1 = a[1] + (b[1] - a[1]) * t1
                    z1 = a[2] + (b[2] - a[2]) * t1
                    ix0 = _floor_cell(min(x0, x1), inv)
                    ix1 = _floor_cell(max(x0, x1), inv)
                    iy0 = _floor_cell(min(y0, y1), inv)
                    iy1 = _floor_cell(max(y0, y1), inv)
                    iz0 = _floor_cell(min(z0, z1), inv)
                    iz1 = _floor_cell(max(z0, z1), inv)
                    for ix in range(ix0, ix1 + 1):
                        for iy in range(iy0, iy1 + 1):
                            for iz in range(iz0, iz1 + 1):
                                self.cells.setdefault((ix, iy, iz), []).append(sid)
        self._stamp = [0] * len(self.segs)
        self._epoch = 0

    def query(self, p, stop_d2=None, skip_ci=None):
        """Return (min squared distance, nearest segment curve index).

        If stop_d2 is given, the search returns as soon as a distance
        <= stop_d2 is found (useful because all benchmark tolerances are then
        satisfied).  Scans the 27 neighboring cells.  skip_ci optionally
        ignores segments belonging to one curve index."""
        x, y, z = p[0], p[1], p[2]
        inv = self.inv
        cx = _floor_cell(x, inv)
        cy = _floor_cell(y, inv)
        cz = _floor_cell(z, inv)
        best = float("inf")
        best_ci = -1
        self._epoch += 1
        stampv = self._epoch
        stamps = self._stamp
        segs = self.segs
        cells = self.cells
        for ix in (cx - 1, cx, cx + 1):
            for iy in (cy - 1, cy, cy + 1):
                for iz in (cz - 1, cz, cz + 1):
                    ids = cells.get((ix, iy, iz))
                    if not ids:
                        continue
                    for sid in ids:
                        if stamps[sid] == stampv:
                            continue
                        stamps[sid] = stampv
                        ax, ay, az, bx, by, bz, ci = segs[sid]
                        if skip_ci is not None and ci == skip_ci:
                            continue
                        dx = bx - ax
                        dy = by - ay
                        dz = bz - az
                        denom = dx * dx + dy * dy + dz * dz
                        if denom <= 1e-30:
                            ex = x - ax
                            ey = y - ay
                            ez = z - az
                            d2 = ex * ex + ey * ey + ez * ez
                        else:
                            t = ((x - ax) * dx + (y - ay) * dy + (z - az) * dz) / denom
                            if t < 0.0:
                                t = 0.0
                            elif t > 1.0:
                                t = 1.0
                            px = ax + dx * t - x
                            py = ay + dy * t - y
                            pz = az + dz * t - z
                            d2 = px * px + py * py + pz * pz
                        if d2 < best:
                            best = d2
                            best_ci = ci
                            if stop_d2 is not None and best <= stop_d2:
                                return best, best_ci
        return best, best_ci


def point_segments_min_d2(p, curves, tol):
    """Direct point-to-curve-set min squared distance with exact segment
    projection; only used for small pair checks."""
    x, y, z = p
    best = float("inf")
    best_ci = -1
    tol2 = tol * tol
    for ci, c in enumerate(curves):
        pts = c["points"]
        n = len(pts)
        if n < 2:
            continue
        segs = [(pts[i], pts[i + 1]) for i in range(n - 1)]
        if c.get("closed"):
            segs.append((pts[-1], pts[0]))
        for a, b in segs:
            ax, ay, az = a
            dx = b[0] - ax
            dy = b[1] - ay
            dz = b[2] - az
            denom = dx * dx + dy * dy + dz * dz
            if denom <= 1e-30:
                ex = x - ax
                ey = y - ay
                ez = z - az
                d2 = ex * ex + ey * ey + ez * ez
            else:
                t = ((x - ax) * dx + (y - ay) * dy + (z - az) * dz) / denom
                if t < 0.0:
                    t = 0.0
                elif t > 1.0:
                    t = 1.0
                px = ax + dx * t - x
                py = ay + dy * t - y
                pz = az + dz * t - z
                d2 = px * px + py * py + pz * pz
            if d2 < best:
                best = d2
                best_ci = ci
                if best <= tol2 * 0.25:
                    return best, best_ci
    return best, best_ci

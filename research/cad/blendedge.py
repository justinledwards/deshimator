#!/usr/bin/env python3
"""Bounded local witness/radius loop for extended-parent seam transitions.

This is deliberately local.  It samples the source strip that neither parent
owns, sections it in planes perpendicular to a candidate sharp parent
intersection, and compares sharp, rolling-ball, chamfer-like and smooth
section hypotheses on held-out stations.  It does not certify a whole model.

The parent supports are the already-refined fits from shellStudy.  No saved
guided radii, coordinates, operation IDs or source copies are read.
"""
from __future__ import annotations

import argparse
import gzip
import json
import math
import sys
from pathlib import Path

import numpy as np
from scipy.interpolate import CubicSpline
from scipy.optimize import brentq
from scipy.spatial import cKDTree

HERE = Path(__file__).resolve().parent
sys.path.insert(0, str(HERE))
import shellstudy as sh


def edge_lengths(triangles):
    return np.linalg.norm(
        np.stack(
            [
                triangles[:, 1] - triangles[:, 0],
                triangles[:, 2] - triangles[:, 1],
                triangles[:, 0] - triangles[:, 2],
            ],
            axis=1,
        ),
        axis=2,
    )


def dist_points_to_polyline(points, poly):
    """Unsigned 2-D point-to-polyline distance."""
    points = np.asarray(points, dtype=float).reshape(-1, 2)
    poly = np.asarray(poly, dtype=float)
    if len(poly) < 2:
        return np.full(len(points), np.inf)
    a = poly[:-1]
    b = poly[1:]
    ab = b - a
    ap = points[:, None, :] - a[None, :, :]
    t = np.einsum("pij,ij->pi", ap, ab) / np.maximum(
        np.einsum("ij,ij->i", ab, ab)[None, :], 1e-20
    )
    t = np.clip(t, 0.0, 1.0)
    q = a[None, :, :] + t[:, :, None] * ab[None, :, :]
    d = np.linalg.norm(points[:, None, :] - q, axis=2)
    return d.min(axis=1)


def dist_points_to_segments(points, segments):
    """Unsigned 2-D distance to a list of witness segments."""
    if not segments:
        return np.full(len(points), np.inf)
    seg = np.asarray(segments, dtype=float).reshape(-1, 2, 2)
    a, b = seg[:, 0], seg[:, 1]
    ab = b - a
    ap = points[:, None, :] - a[None, :, :]
    t = np.einsum("pij,ij->pi", ap, ab) / np.maximum(
        np.einsum("ij,ij->i", ab, ab)[None, :], 1e-20
    )
    t = np.clip(t, 0.0, 1.0)
    q = a[None, :, :] + t[:, :, None] * ab[None, :, :]
    d = np.linalg.norm(points[:, None, :] - q, axis=2)
    return d.min(axis=1)


def p95(values):
    values = np.asarray(values, dtype=float)
    values = values[np.isfinite(values)]
    return float(np.quantile(values, 0.95)) if len(values) else None


def summarise(values):
    values = np.asarray(values, dtype=float)
    values = values[np.isfinite(values)]
    if not len(values):
        return dict(n=0, p95=None, max=None, median=None, mean=None)
    return dict(
        n=int(len(values)),
        p95=float(np.quantile(values, 0.95)),
        max=float(values.max()),
        median=float(np.median(values)),
        mean=float(values.mean()),
    )


def point_triangle_distance(p, a, b, c):
    ab, ac, ap = b - a, c - a, p - a
    d1, d2 = ab @ ap, ac @ ap
    if d1 <= 0 and d2 <= 0:
        return float(np.linalg.norm(p - a))
    bp = p - b
    d3, d4 = ab @ bp, ac @ bp
    if d3 >= 0 and d4 <= d3:
        return float(np.linalg.norm(p - b))
    vc = d1 * d4 - d3 * d2
    if vc <= 0 and d1 >= 0 and d3 <= 0:
        v = d1 / max(d1 - d3, 1e-20)
        return float(np.linalg.norm(p - (a + v * ab)))
    cp = p - c
    d5, d6 = ab @ cp, ac @ cp
    if d6 >= 0 and d5 <= d6:
        return float(np.linalg.norm(p - c))
    vb = d5 * d2 - d1 * d6
    if vb <= 0 and d2 >= 0 and d6 <= 0:
        w = d2 / max(d2 - d6, 1e-20)
        return float(np.linalg.norm(p - (a + w * ac)))
    va = d3 * d6 - d5 * d4
    if va <= 0 and (d4 - d3) >= 0 and (d5 - d6) >= 0:
        w = (d4 - d3) / max((d4 - d3) + (d5 - d6), 1e-20)
        return float(np.linalg.norm(p - (b + w * (c - b))))
    den = 1.0 / max(va + vb + vc, 1e-30)
    v, w = vb * den, vc * den
    return float(np.linalg.norm(p - (a + ab * v + ac * w)))


def local_to_world(section, points):
    pts = np.asarray(points, dtype=float).reshape(-1, 2)
    S = np.asarray(section["origin"])
    e1 = np.asarray(section["e1"])
    e2 = np.asarray(section["e2"])
    return S[None, :] + pts[:, :1] * e1[None, :] + pts[:, 1:] * e2[None, :]


def nearest_source_distance(points, source, tree, k=64):
    pts = np.asarray(points, dtype=float).reshape(-1, 3)
    out = []
    for p in pts:
        _, idx = tree.query(p, k=min(k, len(source)))
        idx = np.atleast_1d(idx)
        out.append(min(point_triangle_distance(p, *source[i]) for i in idx))
    return np.asarray(out)


def curve_normals(curve):
    curve = np.asarray(curve, dtype=float)
    if len(curve) < 2:
        return np.zeros_like(curve)
    d = np.gradient(curve, axis=0)
    n = np.linalg.norm(d, axis=1, keepdims=True)
    tangent = d / np.maximum(n, 1e-20)
    return np.stack([-tangent[:, 1], tangent[:, 0]], axis=1)


def regularise_curve(curve):
    """Drop duplicate/backtracking samples but keep the fitted root order."""
    if len(curve) < 2:
        return curve
    out = [curve[0]]
    for p in curve[1:]:
        if abs(p[0] - out[-1][0]) > 1e-12:
            out.append(p)
    return np.asarray(out)


def root_curve(parent, origin, e1, e2, s1s, s2s, previous=0.0):
    """Intersect a fitted parent support with one local section plane."""
    out = []
    prev = previous
    for s1 in s1s:
        pts = origin + s1 * e1 + s2s[:, None] * e2
        vals = sh.signed(parent, pts)
        roots = []
        for k in range(len(s2s) - 1):
            a, b = float(vals[k]), float(vals[k + 1])
            if a == 0.0:
                roots.append(float(s2s[k]))
            if a * b < 0:
                try:
                    roots.append(
                        brentq(
                            lambda z: float(sh.signed(parent, origin + s1 * e1 + z * e2)),
                            float(s2s[k]),
                            float(s2s[k + 1]),
                        )
                    )
                except Exception:
                    pass
        if roots:
            r = min(roots, key=lambda q: abs(q - prev))
            out.append((float(s1), float(r)))
            prev = r
    return regularise_curve(np.asarray(out)) if out else np.empty((0, 2))


def plane_segments(triangles, origin, normal, e1, e2):
    """Return 2-D source segments and sampled points from triangle-plane cuts."""
    segs = []
    segments = []
    for tri in triangles:
        sv = (tri - origin) @ normal
        if not (sv.min() < 0.0 < sv.max()):
            continue
        pts = []
        for k in range(3):
            p0, p1 = tri[k], tri[(k + 1) % 3]
            v0, v1 = sv[k], sv[(k + 1) % 3]
            if v0 * v1 < 0:
                u = v0 / (v0 - v1)
                pts.append(p0 + u * (p1 - p0))
        if len(pts) == 2:
            a = np.array([(pts[0] - origin) @ e1, (pts[0] - origin) @ e2])
            b = np.array([(pts[1] - origin) @ e1, (pts[1] - origin) @ e2])
            # Subdivide so the samples follow measured triangle spacing.
            n = 2
            for i in range(n):
                segs.append(a + (b - a) * (i / n))
            segs.append(b)
            segments.append((a, b))
    return segments, segs


def plane_witness(triangles, origin, normal, e1, e2):
    """Like plane_segments, but keep world points and source triangle normals."""
    segments, points, worlds, normals = [], [], [], []
    for tri in triangles:
        sv = (tri - origin) @ normal
        if not (sv.min() < 0.0 < sv.max()):
            continue
        pts = []
        for k in range(3):
            p0, p1 = tri[k], tri[(k + 1) % 3]
            v0, v1 = sv[k], sv[(k + 1) % 3]
            if v0 * v1 < 0:
                u = v0 / (v0 - v1)
                pts.append(p0 + u * (p1 - p0))
        if len(pts) != 2:
            continue
        a3, b3 = pts
        a = np.array([(a3 - origin) @ e1, (a3 - origin) @ e2])
        b = np.array([(b3 - origin) @ e1, (b3 - origin) @ e2])
        tn = np.cross(tri[1] - tri[0], tri[2] - tri[0])
        tn /= max(np.linalg.norm(tn), 1e-30)
        for i in range(2):
            points.append(a + (b - a) * (i / 2))
            worlds.append(a3 + (b3 - a3) * (i / 2))
            normals.append(tn)
        points.append(b)
        worlds.append(b3)
        normals.append(tn)
        segments.append((a, b))
    return segments, points, worlds, normals


def circle_fit(points):
    points = np.asarray(points, dtype=float).reshape(-1, 2)
    if len(points) < 3:
        return None
    A = np.c_[2 * points[:, 0], 2 * points[:, 1], np.ones(len(points))]
    b = np.sum(points * points, axis=1)
    try:
        sol, *_ = np.linalg.lstsq(A, b, rcond=None)
    except Exception:
        return None
    cx, cy, k = sol
    r2 = k + cx * cx + cy * cy
    if not np.isfinite(r2) or r2 <= 0:
        return None
    return dict(center=[float(cx), float(cy)], radius=float(math.sqrt(r2)))


def local_sections(source, owner, parents, seam, scale):
    """Create local witness strips and parent curves along the candidate seam."""
    seam = np.asarray(seam, dtype=float)
    seg = np.linalg.norm(np.diff(seam, axis=0), axis=1)
    seg = np.maximum(seg, 1e-12)
    ts = np.r_[0.0, np.cumsum(seg)]
    length = float(ts[-1])
    ts /= ts[-1]
    spline = CubicSpline(ts, seam, axis=0)
    # measured local triangle density
    dense = np.vstack(
        [np.linspace(a, b, 9)[:-1] for a, b in zip(seam[:-1], seam[1:])]
        + [seam[-1:]]
    )
    centroids = source.mean(1)
    near_any = np.linalg.norm(
        centroids[:, None, :] - dense[None, :, :], axis=2
    ).min(1)
    global_edge = float(np.median(edge_lengths(source)))
    density_corridor = max(0.015 * scale, 6.0 * global_edge)
    density_tris = source[near_any < density_corridor]
    local_edge = float(np.median(edge_lengths(density_tris))) if len(density_tris) else global_edge
    spacing = max(0.75 * local_edge, length / 25.0, 1e-5)
    station_count = int(np.clip(round(length / spacing) + 1, 8, 25))
    witness_corridor = max(0.03 * scale, 3.0 * local_edge)
    witness_tris = source[(owner == -1) & (near_any < witness_corridor)]
    local_tris = source[near_any < witness_corridor]
    witness_area = float(
        np.linalg.norm(
            np.cross(witness_tris[:, 1] - witness_tris[:, 0],
                     witness_tris[:, 2] - witness_tris[:, 0]),
            axis=1,
        ).sum() / 2.0
    ) if len(witness_tris) else 0.0
    gap_all = source[owner == -1]
    out = []
    normal_angles = []
    for index in range(station_count):
        t = index / (station_count - 1)
        S = spline(t)
        T = spline(t, 1)
        T /= max(np.linalg.norm(T), 1e-20)
        eps = max(0.001 * scale, 1e-5)
        normals = []
        for parent in parents:
            g = np.array(
                [
                    (float(sh.signed(parent, S + eps * e)) - float(sh.signed(parent, S - eps * e)))
                    / (2 * eps)
                    for e in np.eye(3)
                ]
            )
            normals.append(g / max(np.linalg.norm(g), 1e-20))
        angle = float(
            np.degrees(np.arccos(np.clip(float(normals[0] @ normals[1]), -1.0, 1.0)))
        )
        normal_angles.append(angle)
        n = normals[0] + normals[1]
        n -= T * (n @ T)
        if np.linalg.norm(n) < 1e-7:
            n = normals[0] - T * (normals[0] @ T)
        if np.linalg.norm(n) < 1e-7:
            n = np.cross(T, np.array([0.0, 0.0, 1.0]))
            if np.linalg.norm(n) < 1e-7:
                n = np.cross(T, np.array([0.0, 1.0, 0.0]))
        e2 = n / np.linalg.norm(n)
        e1 = np.cross(T, e2)
        e1 /= max(np.linalg.norm(e1), 1e-20)
        e2 = np.cross(e1, T)
        e2 /= max(np.linalg.norm(e2), 1e-20)
        segments, points, worlds, tri_normals = plane_witness(witness_tris, S, T, e1, e2)
        source_segments, _ = plane_segments(local_tris, S, T, e1, e2)
        if len(points) < 2 or len(segments) < 1:
            continue
        # Keep witness points local to this section; the strip itself is
        # already bounded by source ownership.
        points = np.asarray(points)
        worlds = np.asarray(worlds)
        tri_normals = np.asarray(tri_normals)
        signed = [
            np.asarray([float(sh.signed(parent, p)) for p in worlds])
            for parent in parents
        ]
        segments_2d = [
            tuple((np.asarray(a), np.asarray(b))) for a, b in segments
        ]
        # measure the witness strip width in this local frame
        w1 = max(2.0 * np.max(np.abs(points[:, 0])), 4.0 * local_edge, 0.03 * scale)
        w2 = max(2.0 * np.max(np.abs(points[:, 1])), 4.0 * local_edge, 0.03 * scale)
        s1s = np.linspace(-w1, w1, 33)
        s2s = np.linspace(-w2, w2, 61)
        curves = [
            root_curve(parent, S, e1, e2, s1s, s2s, previous=0.0)
            for parent in parents
        ]
        if any(len(c) < 4 for c in curves):
            continue
        # The root curve may have started on a non-gap branch; nearest to zero
        # is the candidate parent intersection at the section origin.
        cf = [circle_fit(points) for _ in [0]]
        out.append(
            dict(
                index=index,
                t=float(t),
                origin=S.tolist(),
                tangent=T.tolist(),
                e1=e1.tolist(),
                e2=e2.tolist(),
                normalAngleDegrees=angle,
                witnessLocal=points.tolist(),
                witnessWorld=worlds.tolist(),
                witnessNormals=tri_normals.tolist(),
                witnessSigned=dict(
                    parentA=signed[0].tolist(), parentB=signed[1].tolist(),
                ),
                witnessSegments=[
                    [np.asarray(a).tolist(), np.asarray(b).tolist()]
                    for a, b in segments_2d
                ],
                sourceSegments=[
                    [np.asarray(a).tolist(), np.asarray(b).tolist()]
                    for a, b in source_segments
                ],
                parentCurves=[c.tolist() for c in curves],
                w1=float(w1),
                w2=float(w2),
                circleFit=cf[0],
                witnessCount=int(len(points)),
                witnessS1=float(np.max(np.abs(points[:, 0]))),
                witnessS2=float(np.max(np.abs(points[:, 1]))),
            )
        )
    return out, dict(
        seamLength=length,
        globalEdgeMedian=global_edge,
        localEdgeMedian=local_edge,
        stationSpacing=spacing,
        stationCount=station_count,
        witnessTriangles=int(len(witness_tris)),
        witnessArea=witness_area,
        gapTriangles=int(len(gap_all)),
        witnessCorridor=witness_corridor,
        normalAngleDegrees=normal_angles,
    )


def offset_intersections(curveA, curveB, signA, signB, radius, bound):
    nA = curve_normals(curveA) * signA
    nB = curve_normals(curveB) * signB
    offA = curveA + radius * nA
    offB = curveB + radius * nB
    found = []
    for i in range(len(offA) - 1):
        a0, a1 = offA[i], offA[i + 1]
        base_a0, base_a1 = curveA[i], curveA[i + 1]
        for j in range(len(offB) - 1):
            b0, b1 = offB[j], offB[j + 1]
            base_b0, base_b1 = curveB[j], curveB[j + 1]
            d = a1 - a0
            e = b1 - b0
            den = d[0] * e[1] - d[1] * e[0]
            if abs(den) < 1e-14:
                continue
            w = b0 - a0
            u = (w[0] * e[1] - w[1] * e[0]) / den
            v = (w[0] * d[1] - w[1] * d[0]) / den
            if u < -1e-9 or u > 1 + 1e-9 or v < -1e-9 or v > 1 + 1e-9:
                continue
            c = a0 + u * d
            if np.linalg.norm(c) > bound:
                continue
            pa = base_a0 + u * (base_a1 - base_a0)
            pb = base_b0 + v * (base_b1 - base_b0)
            da = float(np.linalg.norm(c - pa))
            db = float(np.linalg.norm(c - pb))
            if abs(da - radius) > max(0.15 * radius, 1e-4) or abs(db - radius) > max(0.15 * radius, 1e-4):
                continue
            found.append(dict(center=c, pa=pa, pb=pb, da=da, db=db))
    return found


def arc_points(center, pa, pb, radius, count=21):
    va = pa - center
    vb = pb - center
    a0 = math.atan2(va[1], va[0])
    a1 = math.atan2(vb[1], vb[0])
    sweep = (a1 - a0 + math.pi) % (2 * math.pi) - math.pi
    return np.asarray(
        [
            center + radius * np.array([math.cos(a0 + sweep * k / count), math.sin(a0 + sweep * k / count)])
            for k in range(count + 1)
        ]
    )


def find_arc(section, radius, bound):
    curves = [np.asarray(c) for c in section["parentCurves"]]
    witness = np.asarray(section["witnessLocal"])
    sides = []
    for curve in curves:
        normals = curve_normals(curve)
        # choose the normal side containing the witness strip
        d = dist_points_to_polyline(witness, curve)
        # at the nearest segment, use its tangent to get the side
        signs = []
        for w in witness:
            # nearest curve point and local tangent
            a, b = curve[:-1], curve[1:]
            ab = b - a
            ap = w[None, :] - a
            t = np.einsum("ij,ij->i", ap, ab) / np.maximum(np.einsum("ij,ij->i", ab, ab), 1e-20)
            t = np.clip(t, 0, 1)
            q = a + t[:, None] * ab
            k = int(np.argmin(np.linalg.norm(q - w, axis=1)))
            tang = ab[k] / max(np.linalg.norm(ab[k]), 1e-20)
            signs.append(float(tang[0] * (w[1] - q[k, 1]) - tang[1] * (w[0] - q[k, 0])))
        m = float(np.median(signs)) if signs else 0.0
        sides.append(-1.0 if m < 0 else 1.0)
    candidates = []
    for signA in (-1.0, 1.0):
        for signB in (-1.0, 1.0):
            # Try the median-side pair first, but keep both for robustness.
            if (signA, signB) not in ((sides[0], sides[1]), (-sides[0], -sides[1])):
                continue
            for hit in offset_intersections(curves[0], curves[1], signA, signB, radius, bound):
                C = hit["center"]
                if np.linalg.norm(C) > bound:
                    continue
                arc = arc_points(C, hit["pa"], hit["pb"], radius)
                # A fillet arc centre is on the gap side; penalise a centre
                # obviously outside the local witness window.
                score = float(np.linalg.norm(arc.mean(0) - witness.mean(0)))
                candidates.append(
                    dict(
                        center=C.tolist(),
                        pa=hit["pa"].tolist(),
                        pb=hit["pb"].tolist(),
                        radius=radius,
                        da=hit["da"],
                        db=hit["db"],
                        signs=[signA, signB],
                        witnessMidpointDistance=score,
                        arc=arc.tolist(),
                    )
                )
    if not candidates:
        return None
    return min(candidates, key=lambda q: (q["witnessMidpointDistance"], np.linalg.norm(q["center"])))


def model_curves(section, kind, radius=None, arc=None):
    curves = [np.asarray(c) for c in section["parentCurves"]]
    if kind == "noBlend":
        return curves, curves
    if kind == "fillet":
        if arc is None:
            return None, None
        arcPts = np.asarray(arc)
        return curves + [arcPts], [arcPts]
    return curves, curves


def evaluate(section, kind, radius=None, arc=None, witness_points=None):
    """Source->candidate and candidate->source local residuals for one station."""
    curves = [np.asarray(c) for c in section["parentCurves"]]
    if kind == "noBlend":
        # sample the parent extensions across the witness interval
        w = np.asarray(witness_points if witness_points is not None else section["witnessLocal"])
        lo, hi = float(w[:, 0].min()), float(w[:, 0].max())
        sample = []
        for curve in curves:
            c = np.asarray(curve)
            m = (c[:, 0] >= lo) & (c[:, 0] <= hi)
            if np.any(m):
                sample.append(c[m])
        transition = np.vstack(sample) if sample else np.empty((0, 2))
        composite = curves
    elif kind == "fillet":
        if arc is None:
            return None
        arcPts = np.asarray(arc)
        transition = arcPts
        composite = curves + [arcPts]
    else:
        return None
    w = np.asarray(witness_points if witness_points is not None else section["witnessLocal"])
    segments = section["witnessSegments"]
    fwd = np.min(
        np.stack([dist_points_to_polyline(w, c) for c in composite], axis=0), axis=0
    )
    rev = dist_points_to_segments(transition, section["sourceSegments"])
    return dict(forward=summarise(fwd), reverse=summarise(rev), transition=transition.tolist())


def station_split(sections):
    n = len(sections)
    test = [i for i in range(n) if i % 3 == 1]
    train = [i for i in range(n) if i % 3 != 1]
    if len(test) < 2:
        test = list(range(1, n, 2))
        train = list(range(0, n, 2))
    return train, test


def fit_target(sections, indices, radius):
    found = []
    for i in indices:
        sec = sections[i]
        bound = 4.0 * max(sec["w1"], sec["w2"])
        arc = find_arc(sec, radius, bound)
        if arc is None:
            return None
        found.append((sec, arc["arc"]))
    return found


def collect_fillet_metrics(sections, indices, radius, source, source_tree):
    arcs = fit_target(sections, indices, radius)
    if arcs is None:
        return None
    fwd_all, rev_all = [], []
    rows = []
    for sec, arc in arcs:
        r = evaluate(sec, "fillet", radius=radius, arc=arc)
        if r is None:
            return None
        # Re-evaluate distances for aggregation (the summary alone loses them).
        curves = [np.asarray(c) for c in sec["parentCurves"]] + [np.asarray(arc)]
        w = np.asarray(sec["witnessLocal"])
        fwd = np.min(
            np.stack([dist_points_to_polyline(w, c) for c in curves], axis=0), axis=0
        )
        rev = nearest_source_distance(local_to_world(sec, np.asarray(arc)), source, source_tree)
        fwd_all.extend(fwd.tolist())
        rev_all.extend(rev.tolist())
        rows.append(dict(index=sec["index"], forward=summarise(fwd), reverse=summarise(rev)))
    return dict(
        forward=summarise(fwd_all), reverse=summarise(rev_all),
        stations=rows,
    )


def choose_noblend_parent(sections, indices):
    """The lateral sharp-join baseline uses one parent extension, not a union."""
    costs = [[], []]
    for i in indices:
        sec = sections[i]
        w = np.asarray(sec["witnessLocal"])
        for k in range(2):
            d = dist_points_to_polyline(w, np.asarray(sec["parentCurves"][k]))
            costs[k].append(float(np.median(d)))
    return int(np.argmin([np.median(c) for c in costs]))


def collect_noblend_metrics(sections, indices, source, source_tree, active):
    fwd_all, rev_all, signed_all, rows = [], [], [], []
    signed_key = "parentA" if active == 0 else "parentB"
    for i in indices:
        sec = sections[i]
        r = evaluate(sec, "noBlend")
        curves = [np.asarray(sec["parentCurves"][active])]
        w = np.asarray(sec["witnessLocal"])
        fwd = np.min(
            np.stack([dist_points_to_polyline(w, c) for c in curves], axis=0), axis=0
        )
        lo, hi = float(w[:, 0].min()), float(w[:, 0].max())
        sample = []
        for curve in curves:
            c = np.asarray(curve)
            m = (c[:, 0] >= lo) & (c[:, 0] <= hi)
            if np.any(m):
                sample.append(c[m])
        trans = np.vstack(sample) if sample else np.empty((0, 2))
        rev = nearest_source_distance(local_to_world(sec, trans), source, source_tree) if len(trans) else np.array([])
        fwd_all.extend(fwd.tolist())
        rev_all.extend(rev.tolist())
        signed_all.extend(np.asarray(sec["witnessSigned"][signed_key]).tolist())
        rows.append(dict(index=sec["index"], forward=summarise(fwd), reverse=summarise(rev)))
    return dict(
        forward=summarise(fwd_all), reverse=summarise(rev_all),
        signed=dict(
            p95=float(np.quantile(signed_all, 0.95)) if signed_all else None,
            p05=float(np.quantile(signed_all, 0.05)) if signed_all else None,
            maxAbs=float(np.max(np.abs(signed_all))) if signed_all else None,
        ),
        stations=rows,
    )


def circle_radius_estimates(sections):
    values = []
    for sec in sections:
        if sec.get("circleFit"):
            r = sec["circleFit"]["radius"]
            if np.isfinite(r) and r < 1e4 * max(sec["w1"], sec["w2"]):
                values.append(r)
    return values


def chamfer_profile(sections, train, test, source, source_tree):
    """Line/quadratic fits in local sections, profiled across stations."""
    rows = []
    for kind, degree in (("chamfer", 1), ("smooth", 2)):
        tr, te = [], []
        for i in train:
            w = np.asarray(sections[i]["witnessLocal"])
            if len(w) < degree + 2:
                continue
            A = np.stack([w[:, 0] ** p for p in range(degree, -1, -1)], axis=1)
            coef, *_ = np.linalg.lstsq(A, w[:, 1], rcond=None)
            tr.append((sections[i]["t"], coef))
        if len(tr) < 2:
            rows.append(dict(kind=kind, status="insufficient train stations"))
            continue
        ts = np.array([a for a, _ in tr])
        cs = np.array([b for _, b in tr])
        # Keep the profile low order and constant when it is not supported.
        prof = []
        for c in range(cs.shape[1]):
            prof.append(np.polyfit(ts, cs[:, c], 1))
        # Held-out evaluation.
        fwd_all, rev_all, station_rows = [], [], []
        for i in test:
            sec = sections[i]
            w = np.asarray(sec["witnessLocal"])
            A = np.stack([w[:, 0] ** p for p in range(degree, -1, -1)], axis=1)
            coef = np.array([np.polyval(p, sec["t"]) for p in prof])
            pred = A @ coef
            curves = [np.asarray(c) for c in sec["parentCurves"]]
            lo, hi = float(w[:, 0].min()), float(w[:, 0].max())
            xx = np.linspace(lo, hi, 31)
            AA = np.stack([xx ** p for p in range(degree, -1, -1)], axis=1)
            yy = AA @ coef
            curve = np.c_[xx, yy]
            composite = curves + [curve]
            fwd = np.min(
                np.stack([dist_points_to_polyline(w, c) for c in composite], axis=0), axis=0
            )
            rev = nearest_source_distance(local_to_world(sec, curve), source, source_tree)
            fwd_all.extend(fwd.tolist())
            rev_all.extend(rev.tolist())
            station_rows.append(dict(index=sec["index"]))
        rows.append(
            dict(
                kind=kind,
                degree=degree,
                forward=summarise(fwd_all),
                reverse=summarise(rev_all),
                testStations=len(station_rows),
                tangencyValidated=False,
                status="diagnostic shape hypothesis only",
            )
        )
    return rows


def collect_fillet_metrics_radii(sections, indices, radius_for, source, source_tree):
    fwd_all, rev_all, rows = [], [], []
    for i in indices:
        sec = sections[i]
        r = float(radius_for(sec))
        arc = find_arc(sec, r, 4.0 * max(sec["w1"], sec["w2"]))
        if arc is None:
            return None
        curves = [np.asarray(c) for c in sec["parentCurves"]] + [np.asarray(arc["arc"])]
        w = np.asarray(sec["witnessLocal"])
        fwd = np.min(np.stack([dist_points_to_polyline(w, c) for c in curves], axis=0), axis=0)
        rev = nearest_source_distance(local_to_world(sec, np.asarray(arc["arc"])), source, source_tree)
        fwd_all.extend(fwd.tolist())
        rev_all.extend(rev.tolist())
        rows.append(dict(index=sec["index"], radius=r, forward=summarise(fwd), reverse=summarise(rev)))
    return dict(forward=summarise(fwd_all), reverse=summarise(rev_all), stations=rows)


def run(args):
    run_dir = args.run
    recipe = json.loads((run_dir / "recipe.json").read_text())
    parents = recipe.get("shellStudy", {}).get("parents") or json.loads(
        (run_dir / "parents.json").read_text()
    )["Parents"]
    source = sh.read_stl(args.source)
    with gzip.open(run_dir / "membership.json.gz") as f:
        owner = np.asarray(json.load(f))
    study = json.loads((args.study or run_dir / "parent-trim-study.json").read_text())
    scale = float(recipe["sourceDiagonal"])
    source_tree = cKDTree(source.mean(1))
    report = dict(
        protocol=dict(
            source=str(args.source),
            run=str(run_dir),
            sourceDiagonal=scale,
            sampling=(
                "local source ownership strip only; station spacing from measured "
                "local source edge lengths; sections perpendicular to candidate seam"
            ),
            radiusPolicy=(
                "witness circle fits are diagnostics; rolling radius is swept on "
                "held-out station splits, never copied from guided recipes"
            ),
            noGuidedNumericParameters=True,
        ),
        pairs=[],
    )
    for pair in study["pairs"]:
        i, j = pair["parents"]
        sections, meta = local_sections(
            source, owner, [parents[i], parents[j]], pair["seam"], scale
        )
        if not sections:
            report["pairs"].append(dict(parents=[i, j], status="no local sections", meta=meta))
            continue
        train, test = station_split(sections)
        active_parent = choose_noblend_parent(sections, train)
        no_train = collect_noblend_metrics(sections, train, source, source_tree, active_parent)
        no_test = collect_noblend_metrics(sections, test, source, source_tree, active_parent)
        radii = circle_radius_estimates(sections)
        wmed = float(np.median([min(s["w1"], s["w2"]) for s in sections]))
        rmin = max(0.002 * scale, 0.05 * meta["localEdgeMedian"])
        rmax = max(wmed, 0.035 * scale)
        coarse = np.geomspace(rmin, rmax, 12)
        if radii:
            med = float(np.median(radii))
            if rmin < med < rmax:
                coarse = np.unique(np.r_[coarse, med])
        radius_rows = []
        best = None
        for r in coarse:
            m = collect_fillet_metrics(sections, train, float(r), source, source_tree)
            if m is None:
                radius_rows.append(dict(radius=float(r), feasible=False))
                continue
            score = m["forward"]["p95"] + m["reverse"]["p95"]
            radius_rows.append(dict(
                radius=float(r), feasible=True,
                trainForward=m["forward"]["p95"], trainReverse=m["reverse"]["p95"],
                score=float(score),
            ))
            if best is None or score < best[0]:
                best = (score, float(r))
        if best is not None:
            # Local coarse-to-fine feedback.  Keep a bounded bracket around
            # the current best and shrink it; never jump to a distant radius.
            for half in (0.15, 0.05, 0.02):
                lo = max(rmin, best[1] * (1.0 - half))
                hi = min(rmax, best[1] * (1.0 + half))
                rs = np.linspace(lo, hi, 17)
                fine = []
                for r in rs:
                    m = collect_fillet_metrics(sections, train, float(r), source, source_tree)
                    if m is None:
                        continue
                    fine.append((m["forward"]["p95"] + m["reverse"]["p95"], float(r), m))
                if fine:
                    score, r, m = min(fine, key=lambda q: q[0])
                    best = (score, r)
                    radius_rows.append(dict(
                        radius=float(r), feasible=True, fine=True,
                        trainForward=m["forward"]["p95"],
                        trainReverse=m["reverse"]["p95"], score=float(score),
                    ))
        fillet = None
        if best is not None:
            test_metrics = collect_fillet_metrics(sections, test, best[1], source, source_tree)
            if test_metrics is not None:
                fillet = dict(
                    radius=float(best[1]),
                    trainMetrics=(collect_fillet_metrics(sections, train, best[1], source, source_tree)),
                    test=test_metrics,
                )
        # Tangency support: source points near each tangent point in the best arc.
        tangency = []
        if fillet is not None:
            for sec in sections:
                bound = 4.0 * max(sec["w1"], sec["w2"])
                arc = find_arc(sec, fillet["radius"], bound)
                if arc is None:
                    tangency.append(dict(index=sec["index"], feasible=False))
                    continue
                pa, pb = np.asarray(arc["pa"]), np.asarray(arc["pb"])
                segments = [np.asarray(s) for s in sec["witnessSegments"]]
                source_d = nearest_source_distance(
                    local_to_world(sec, np.asarray([pa, pb])), source, source_tree
                )
                witness_d = dist_points_to_segments(
                    np.asarray([pa, pb]), sec["witnessSegments"]
                )
                # distance to the local source witness strip, not to parent fits
                # alone (both directions are reported separately elsewhere).
                tangency.append(dict(
                    index=sec["index"], feasible=True,
                    center=arc["center"], pa=arc["pa"], pb=arc["pb"],
                    radius=arc["radius"],
                    sourceDistancePA=float(source_d[0]),
                    sourceDistancePB=float(source_d[1]),
                    witnessSegmentDistancePA=float(witness_d[0]),
                    witnessSegmentDistancePB=float(witness_d[1]),
                ))
        alternatives = []
        if fillet is not None:
            base_sum = no_test["forward"]["p95"] + no_test["reverse"]["p95"]
            fillet_sum = fillet["test"]["forward"]["p95"] + fillet["test"]["reverse"]["p95"]
            fillet["testImprovement"] = float(base_sum - fillet_sum)
            fillet["accept"] = bool(
                fillet["test"]["forward"]["p95"] < 0.8 * no_test["forward"]["p95"]
                and fillet["test"]["reverse"]["p95"] < 0.8 * no_test["reverse"]["p95"]
            )
        # Witness-shape diagnostics (not tangent-valid).
        diagnostics = chamfer_profile(sections, train, test, source, source_tree)
        # Variable radius: fit low-order profiles to the *measured* witness
        # circle radii on training stations and test the predicted radius on
        # held-out stations.  A variable profile is not promoted unless both
        # directions improve substantially over the constant-radius fit.
        variable = []
        if fillet is not None:
            train_set = set(train)
            usable = [
                (s["t"], s["circleFit"]["radius"])
                for s in sections
                if s["index"] in train_set and s.get("circleFit")
                and rmin <= s["circleFit"]["radius"] <= rmax
            ]
            for degree in (1, 2):
                if len(usable) < degree + 1:
                    continue
                xs = np.array([q[0] for q in usable])
                ys = np.array([q[1] for q in usable])
                coeff = np.polyfit(xs, ys, degree)
                test_r = [float(np.polyval(coeff, s["t"])) for s in sections if s["index"] not in train_set]
                if not test_r or any(r < rmin or r > rmax for r in test_r):
                    continue
                metrics = collect_fillet_metrics_radii(
                    sections, test, lambda s, c=coeff: np.polyval(c, s["t"]),
                    source, source_tree,
                )
                if metrics is None:
                    continue
                base = no_test
                accept = bool(
                    metrics["forward"]["p95"] < 0.8 * base["forward"]["p95"]
                    and metrics["reverse"]["p95"] < 0.8 * base["reverse"]["p95"]
                )
                variable.append(dict(
                    degree=degree, profile=coeff.tolist(),
                    trainStations=len(usable), test=metrics,
                    accept=accept,
                ))
        selected = dict(
            model="noBlend", parameters=0,
            metrics=no_test,
        )
        if fillet is not None and fillet.get("accept"):
            selected = dict(
                model="constantFillet", parameters=1,
                metrics=fillet["test"], radius=fillet["radius"],
            )
            for row in variable:
                if not row["accept"]:
                    continue
                mt = row["test"]
                if (
                    mt["forward"]["p95"] < 0.8 * selected["metrics"]["forward"]["p95"]
                    and mt["reverse"]["p95"] < 0.8 * selected["metrics"]["reverse"]["p95"]
                ):
                    selected = dict(
                        model=f"variableFillet-degree{row['degree']}",
                        parameters=row["degree"] + 1,
                        metrics=mt, profile=row["profile"],
                        radius=None,
                    )
        # Per-station circle radii (measured, not a selected radius).
        measured_radii = [
            dict(index=s["index"], radius=s["circleFit"]["radius"], center=s["circleFit"]["center"])
            for s in sections if s.get("circleFit")
        ]
        station_rows = []
        for s in sections:
            station_rows.append(dict(
                index=s["index"], t=s["t"], origin=s["origin"],
                normalAngleDegrees=s["normalAngleDegrees"],
                witnessCount=s["witnessCount"],
                witnessS1=s["witnessS1"], witnessS2=s["witnessS2"],
                circleFit=s["circleFit"],
                witnessWorld=s["witnessWorld"],
                witnessNormals=s["witnessNormals"],
                witnessSigned=s["witnessSigned"],
                witnessLocal=s["witnessLocal"] if args.full_sections else None,
                witnessSegments=s["witnessSegments"] if args.full_sections else None,
                parentCurves=s["parentCurves"] if args.full_sections else None,
            ))
        report["pairs"].append(dict(
            parents=[i, j],
            status="resolved",
            branchSelected=pair.get("selectedBranch"),
            selectionProvisional=pair.get("selectionIsProvisional"),
            meta=meta,
            stationCount=len(sections),
            trainStations=[sections[k]["index"] for k in train],
            testStations=[sections[k]["index"] for k in test],
            noBlend=dict(train=no_train, test=no_test),
            noBlendActiveParent=int(active_parent),
            witnessRadii=dict(values=radii, median=float(np.median(radii)) if radii else None, perStation=measured_radii),
            radiusSweep=dict(min=float(rmin), max=float(rmax), rows=radius_rows),
            constantFillet=fillet,
            variableFillet=variable,
            selected=selected,
            alternatives=diagnostics,
            tangency=tangency,
            stations=station_rows,
        ))
    report["ledger"] = ledger(report)
    args.out.parent.mkdir(parents=True, exist_ok=True)
    args.out.write_text(json.dumps(report, indent=2) + "\n")
    print(json.dumps(summary(report), indent=2))


def ledger(report):
    out = []
    for pair in report["pairs"]:
        if pair.get("status") != "resolved":
            out.append(dict(kind="unresolved_region", parents=pair.get("parents"),
                            reason="no local witness sections", confidence="low"))
            continue
        p = pair["parents"]
        selected = pair["selected"]
        if selected["model"] == "noBlend":
            reason = "no tangent rolling-ball circle accepted on held-out stations"
            if pair.get("constantFillet") is not None:
                reason = "rolling-ball fit did not improve held-out bidirectional P95 by 20%"
            out.append(dict(
                kind="transition_hypothesis", parents=p, candidate="noBlend",
                reason=reason, confidence="medium",
                metrics=selected["metrics"],
            ))
        else:
            out.append(dict(
                kind="transition_hypothesis", parents=p,
                candidate=selected["model"],
                radius=selected.get("radius"),
                profile=selected.get("profile"),
                confidence="medium",
                reason="held-out bidirectional local P95 improved by more than 20%",
                metrics=selected["metrics"],
            ))
        # Unknown source residuals by station for the selected model only.
        for row in selected["metrics"].get("stations", []):
            if (
                row["forward"]["p95"] is not None
                and (row["forward"]["p95"] > 0.05 or row["reverse"]["p95"] > 0.05)
            ):
                out.append(dict(
                    kind="unresolved_region", parents=p, station=row["index"],
                    forwardP95=row["forward"]["p95"], reverseP95=row["reverse"]["p95"],
                    confidence="low",
                ))
    return out


def summary(report):
    rows = []
    for p in report["pairs"]:
        if p.get("status") != "resolved":
            rows.append(dict(parents=p.get("parents"), status=p.get("status")))
            continue
        f = p.get("constantFillet")
        sel = p.get("selected", {})
        rows.append(dict(
            parents=p["parents"],
            stations=p["stationCount"],
            selectedModel=sel.get("model"),
            selectedParameters=sel.get("parameters"),
            selectedTestForward=(sel.get("metrics") or {}).get("forward", {}).get("p95"),
            selectedTestReverse=(sel.get("metrics") or {}).get("reverse", {}).get("p95"),
            noBlendTest=p["noBlend"]["test"]["forward"]["p95"],
            noBlendTestReverse=p["noBlend"]["test"]["reverse"]["p95"],
            noBlendActiveParent=p.get("noBlendActiveParent"),
            radiusSweepFeasible=sum(1 for r in p["radiusSweep"]["rows"] if r.get("feasible")),
            fillet=(None if f is None else dict(
                radius=f["radius"],
                testForward=f["test"]["forward"]["p95"],
                testReverse=f["test"]["reverse"]["p95"],
                accepted=f["accept"],
            )),
            variableFillet=[
                dict(degree=v["degree"], radiusProfile=v["profile"],
                     testForward=v["test"]["forward"]["p95"],
                     testReverse=v["test"]["reverse"]["p95"],
                     accepted=v["accept"])
                for v in p.get("variableFillet", [])
            ],
        ))
    return dict(pairs=rows, ledger=report.get("ledger"))


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--run", type=Path, required=True)
    parser.add_argument("--source", type=Path, required=True)
    parser.add_argument("--study", type=Path)
    parser.add_argument("--out", type=Path, required=True)
    parser.add_argument("--full-sections", action="store_true",
                        help="include full witness/parent section geometry in the output")
    run(parser.parse_args())

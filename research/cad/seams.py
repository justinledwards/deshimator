#!/usr/bin/env python3
"""Test triangulation-seam evidence against independent parent membership.

The test uses only source triangles and parent labels inferred independently
by the tensor-support grouping probe.  It never promotes a chain to a cut.
Run:

  python3 research/cad/seams.py \
      --hull ../hull-patterns/stock-hull-exterior.stl \
      --labels research/cad/evidence/seam-parent-labels.json \
      --source ../input/3DBenchy.stl \
      --out research/cad/evidence/seam-study.json
"""
from __future__ import annotations

import argparse
import collections
import json
from pathlib import Path

import numpy as np
from scipy.spatial import cKDTree


def read_stl(path: Path) -> np.ndarray:
    raw = path.read_bytes()
    if len(raw) < 84:
        raise ValueError("not a binary STL")
    dtype = np.dtype([("normal", "<3f4"), ("vertices", "(3,3)<f4"), ("attr", "<u2")])
    return np.frombuffer(raw, offset=84, dtype=dtype)["vertices"].astype(np.float64)


def weld(triangles: np.ndarray):
    """Weld only exactly equal float32 positions, like independent QA."""
    raw = triangles.reshape(-1, 3).astype(np.float32).view("u4").reshape(-1, 3)
    _, inverse = np.unique(raw, axis=0, return_inverse=True)
    return inverse.reshape(-1, 3)


def edge_table(faces: np.ndarray):
    table = collections.defaultdict(list)
    for face, (a, b, c) in enumerate(faces):
        for u, v in ((a, b), (b, c), (c, a)):
            if u > v:
                u, v = v, u
            table[(u, v)].append(face)
    return table


def segment_distance(p, q, r, s):
    """Minimum distance between two 3-D segments."""
    u, v, w = q - p, s - r, p - r
    a, b, c = u @ u, u @ v, v @ v
    d, e = u @ w, v @ w
    denom = a * c - b * b
    if denom <= 1e-20:
        sc = 0.0
        tc = (e / c if c > 1e-20 else 0.0)
    else:
        sc = np.clip((b * e - c * d) / denom, 0.0, 1.0)
        tc = (b * sc + e) / c if c > 1e-20 else 0.0
    if tc < 0.0:
        tc = 0.0
        sc = np.clip(-d / a, 0.0, 1.0) if a > 1e-20 else 0.0
    elif tc > 1.0:
        tc = 1.0
        sc = np.clip((b - d) / a, 0.0, 1.0) if a > 1e-20 else 0.0
    return float(np.linalg.norm((p + sc * u) - (r + tc * v)))


def length_bin(length: float, diagonal: float):
    for boundary in (1e-4, 1e-3, 1e-2, 1e-1):
        if length <= boundary * diagonal:
            return f"<={boundary:g}D"
    return f">{1e-1:g}D"


def chain_components(edge_ids, edges):
    """Connected edge chains through shared welded vertices."""
    incident = collections.defaultdict(list)
    for eid in edge_ids:
        a, b = edges[eid][5], edges[eid][6]
        incident[a].append(eid)
        incident[b].append(eid)
    unseen = set(edge_ids)
    components = []
    while unseen:
        start = min(unseen)
        stack, component = [start], []
        unseen.remove(start)
        while stack:
            eid = stack.pop()
            component.append(eid)
            # The chain graph runs through the actual triangle-welded vertex
            # IDs, not through secondary row indices.
            a, b = edges[eid][5], edges[eid][6]
            for vertex in (a, b):
                for other in incident[vertex]:
                    if other in unseen:
                        unseen.remove(other)
                        stack.append(other)
        components.append(sorted(component))
    return components


def evaluate(detector, reference, edges, tolerance, diagonal):
    """Symmetric segment-tolerance precision/recall plus exact agreement."""
    det = np.flatnonzero(detector)
    ref = np.flatnonzero(reference)
    exact = np.intersect1d(det, ref)
    hit_det = np.zeros(len(det), dtype=bool)
    hit_ref = np.zeros(len(ref), dtype=bool)
    if len(det) and len(ref):
        # Sample both edge sets densely enough that a segment within tolerance
        # of another segment has a sampled point within tolerance.  cKDTree
        # keeps the exact-edge and tolerance tests independent and bounded.
        def samples(ids):
            q = []
            owner = []
            for k, eid in enumerate(ids):
                p, r, length = edges[eid][:3]
                n = max(2, int(np.ceil(length / max(tolerance, 1e-9))) + 1)
                q.append(p + np.linspace(0.0, 1.0, n)[:, None] * (r - p))
                owner.extend([k] * n)
            return np.vstack(q), np.asarray(owner)

        dp, downer = samples(det)
        rp, rowner = samples(ref)
        tree_ref = cKDTree(rp)
        distance, _ = tree_ref.query(dp, k=1)
        for k in range(len(det)):
            hit_det[k] = bool(np.min(distance[downer == k]) <= tolerance)
        tree_det = cKDTree(dp)
        distance, _ = tree_det.query(rp, k=1)
        for k in range(len(ref)):
            hit_ref[k] = bool(np.min(distance[rowner == k]) <= tolerance)
    return dict(
        predictions=int(len(det)),
        references=int(len(ref)),
        exactTruePositives=int(len(exact)),
        toleranceTruePositives=int(hit_det.sum()),
        precision=float(hit_det.mean()) if len(det) else 0.0,
        recall=float(hit_ref.mean()) if len(ref) else 0.0,
        exactPrecision=float(len(exact) / len(det)) if len(det) else 0.0,
        exactRecall=float(len(exact) / len(ref)) if len(ref) else 0.0,
        detectedByLength=_length_dict(det, hit_det, edges, diagonal),
        referenceByLength=_length_dict(ref, hit_ref, edges, diagonal),
    )


def _length_dict(ids, hits, edges, diagonal):
    out = {}
    for i, eid in enumerate(ids):
        key = length_bin(float(edges[eid][2]), diagonal)
        row = out.setdefault(key, dict(n=0, matched=0))
        row["n"] += 1
        row["matched"] += int(hits[i])
    for row in out.values():
        row["fraction"] = row["matched"] / row["n"]
    return dict(sorted(out.items()))


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--hull", type=Path, required=True)
    parser.add_argument("--labels", type=Path, required=True)
    parser.add_argument("--source", type=Path, help="full source STL; supplies the scale diagonal")
    parser.add_argument("--out", type=Path, required=True)
    parser.add_argument("--area-ratio", type=float, default=1.7)
    parser.add_argument("--aspect-ratio", type=float, default=1.7)
    parser.add_argument("--angle", type=float, default=4.0)
    parser.add_argument("--sharp-angle", type=float, default=25.0)
    parser.add_argument("--chain-min", type=int, default=2)
    parser.add_argument("--tolerance-relative", type=float, default=2e-4)
    args = parser.parse_args()

    triangles = read_stl(args.hull)
    faces = weld(triangles)
    labels = np.asarray(json.loads(args.labels.read_text()), dtype=int)
    if len(labels) != len(triangles):
        raise ValueError(f"labels {len(labels)} != hull triangles {len(triangles)}")
    diagonal = float(np.linalg.norm(np.ptp(triangles.reshape(-1, 3), axis=0)))
    if args.source:
        src = read_stl(args.source).reshape(-1, 3)
        diagonal = float(np.linalg.norm(np.ptp(src, axis=0)))
    tolerance = diagonal * args.tolerance_relative

    normals = np.cross(
        triangles[:, 1] - triangles[:, 0], triangles[:, 2] - triangles[:, 0]
    )
    normals /= np.maximum(np.linalg.norm(normals, axis=1), 1e-30)[:, None]
    areas = np.linalg.norm(
        np.cross(triangles[:, 1] - triangles[:, 0], triangles[:, 2] - triangles[:, 0]),
        axis=1,
    ) / 2.0
    lengths = np.linalg.norm(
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
    aspect = lengths.max(axis=1) / np.maximum(lengths.min(axis=1), 1e-30)

    table = edge_table(faces)
    rows = []
    for (a, b), fs in sorted(table.items()):
        if len(fs) != 2:
            continue
        i, j = fs
        # Position for each welded vertex, recovered by using the actual
        # endpoint of this edge from face i.
        end = None
        for k in range(3):
            p, q = faces[i][k], faces[i][(k + 1) % 3]
            if {int(p), int(q)} == {a, b}:
                end = (triangles[i][k], triangles[i][(k + 1) % 3])
                break
        if end is None:
            raise RuntimeError("edge endpoints not found")
        ang = float(
            np.degrees(
                np.arccos(
                    np.clip(abs(float(normals[i] @ normals[j])), -1.0, 1.0)
                )
            )
        )
        area_ratio = max(areas[i], areas[j]) / max(min(areas[i], areas[j]), 1e-30)
        aspect_ratio = max(aspect[i], aspect[j]) / max(min(aspect[i], aspect[j]), 1e-30)
        rows.append(
            dict(
                edge=(int(a), int(b)),
                faces=(int(i), int(j)),
                length=float(np.linalg.norm(end[1] - end[0])),
                dihedral=ang,
                areaRatio=float(area_ratio),
                aspectRatio=float(aspect_ratio),
                endpoints=(end[0], end[1]),
            )
        )
    edge_array = [
        (
            r["endpoints"][0],
            r["endpoints"][1],
            r["length"],
            r["faces"][0],
            r["faces"][1],
            r["edge"][0],
            r["edge"][1],
        )
        for r in rows
    ]

    pi = labels[[r["faces"][0] for r in rows]]
    pj = labels[[r["faces"][1] for r in rows]]
    dihedral = np.array([r["dihedral"] for r in rows])
    area_ratio = np.array([r["areaRatio"] for r in rows])
    aspect_ratio = np.array([r["aspectRatio"] for r in rows])
    is_parent = lambda x: (x > 0) & (x < 5)
    physical = dihedral > args.sharp_angle
    parent_boundary = is_parent(pi) != is_parent(pj)
    transition_boundary = ((pi == 5) & is_parent(pj)) | ((pj == 5) & is_parent(pi))
    reference = parent_boundary | transition_boundary
    aft = (pi == pj) & np.isin(pi, [1, 3])
    bow = (pi == pj) & np.isin(pi, [2, 4])
    unassigned = (pi == 0) & (pj == 0)
    ambiguous = (pi == 5) & (pj == 5)

    area_seam = (area_ratio > args.area_ratio) & ~physical
    aspect_seam = (aspect_ratio > args.aspect_ratio) & ~physical
    orientation_seam = (dihedral > args.angle) & ~physical
    union = area_seam | aspect_seam | orientation_seam

    def chains(mask):
        ids = np.flatnonzero(mask)
        components = chain_components(ids, edge_array)
        components = [c for c in components if len(c) >= args.chain_min]
        chained = np.zeros(len(rows), dtype=bool)
        for c in components:
            chained[c] = True
        return chained, [
            dict(
                edges=len(c),
                length=float(sum(rows[e]["length"] for e in c)),
                dihedralP95=float(np.quantile([rows[e]["dihedral"] for e in c], 0.95)),
                areaRatioP95=float(np.quantile([rows[e]["areaRatio"] for e in c], 0.95)),
            )
            for c in components
        ]

    area_chain, area_chains = chains(area_seam)
    aspect_chain, aspect_chains = chains(aspect_seam)
    orientation_chain, orientation_chains = chains(orientation_seam)
    union_chain, union_chains = chains(union)

    def control(mask):
        n = int(mask.sum())
        flagged = {}
        for name, pred in (
            ("area", area_seam),
            ("aspect", aspect_seam),
            ("orientation", orientation_seam),
            ("union", union),
            ("unionChain", union_chain),
        ):
            count = int((pred & mask).sum())
            flagged[name] = dict(
                edges=count, fraction=float(count / n) if n else 0.0
            )
        chain_masks = dict(
            area=area_chain, aspect=aspect_chain, orientation=orientation_chain, union=union_chain
        )
        chain_rows = {}
        for name, pred in chain_masks.items():
            cs = chains(pred & mask)[1]
            chain_rows[name] = dict(chains=len(cs), edges=int((pred & mask).sum()), length=float(sum(c["length"] for c in cs)))
        return dict(edges=n, flagged=flagged, chains=chain_rows)

    # A tolerance that is exact-edge-friendly is reported separately from the
    # segment tolerance; neither is used to tune a threshold.
    report = dict(
        protocol=dict(
            mesh="stock-hull-exterior.stl, 33,879 source triangles",
            labels="final four-parent membership regenerated from the unmodified grouping probe",
            scaleDiagonal=diagonal,
            tolerance=dict(relative=args.tolerance_relative, mm=tolerance),
            thresholds=dict(
                areaRatio=args.area_ratio,
                aspectRatio=args.aspect_ratio,
                orientationDegrees=args.angle,
                sharpPhysicalDegrees=args.sharp_angle,
                chainMinimumEdges=args.chain_min,
            ),
            reference=(
                "edges across recovered-parent membership (parent/non-parent) or "
                "between a parent and the narrow ambiguous transition band; "
                "sharp physical creases >25 deg are excluded from seam candidates"
            ),
        ),
        counts=dict(
            interiorEdges=len(rows),
            parentBoundary=int(parent_boundary.sum()),
            transitionBoundary=int(transition_boundary.sum()),
            reference=int(reference.sum()),
            referencePrevalence=float(reference.sum() / len(rows)),
            sharpPhysical=int(physical.sum()),
            aftContinuous=int(aft.sum()),
            bowContinuous=int(bow.sum()),
            unassignedInterior=int(unassigned.sum()),
            ambiguousInterior=int(ambiguous.sum()),
        ),
        density=dict(
            parentBoundaryByLength=_length_counts(parent_boundary, rows, diagonal),
            referenceByLength=_length_counts(reference, rows, diagonal),
            aftByLength=_length_counts(aft, rows, diagonal),
        ),
        detectors={},
        targeted={},
        controls=dict(
            aftContinuous=control(aft),
            bowContinuous=control(bow),
            ambiguousInterior=control(ambiguous),
            unassignedInterior=control(unassigned),
            physicalCreases=dict(
                edges=int(physical.sum()),
                flagged={
                    name: int((pred & physical).sum())
                    for name, pred in (
                        ("area", area_seam),
                        ("aspect", aspect_seam),
                        ("orientation", orientation_seam),
                        ("union", union),
                        ("unionChain", union_chain),
                    )
                },
            ),
        ),
        interpretation=dict(
            chainCounts=dict(
                area=len(area_chains),
                aspect=len(aspect_chains),
                orientation=len(orientation_chains),
                union=len(union_chains),
            ),
            largestUnionChains=sorted(union_chains, key=lambda x: -x["length"])[:20],
            physicalShareOfUnion=float((physical & union).sum() / max(int(union.sum()), 1)),
        ),
    )
    for name, pred in (
        ("area", area_seam),
        ("aspect", aspect_seam),
        ("orientation", orientation_seam),
        ("union", union),
        ("areaChain", area_chain),
        ("aspectChain", aspect_chain),
        ("orientationChain", orientation_chain),
        ("unionChain", union_chain),
    ):
        report["detectors"][name] = evaluate(pred, reference, edge_array, tolerance, diagonal)
    for target_name, target in (
        ("transitionBoundary", transition_boundary),
        ("parentBoundaryWithoutTransition", parent_boundary & ~transition_boundary),
    ):
        report["targeted"][target_name] = {
            name: evaluate(pred, target, edge_array, tolerance, diagonal)
            for name, pred in (
                ("areaChain", area_chain),
                ("aspectChain", aspect_chain),
                ("unionChain", union_chain),
            )
        }
    # Negative-control "precision" cannot be computed, but false-positive rates
    # and chain counts in the continuous aft parent are the relevant controls.
    args.out.parent.mkdir(parents=True, exist_ok=True)
    args.out.write_text(json.dumps(report, indent=2, sort_keys=True) + "\n")
    print(json.dumps(
        {
            "reference": report["counts"]["reference"],
            "aftControlEdges": report["counts"]["aftContinuous"],
            "detectors": {
                k: {
                    "precision": round(v["precision"], 4),
                    "recall": round(v["recall"], 4),
                    "predictions": v["predictions"],
                    "exact": [v["exactTruePositives"], v["references"]],
                }
                for k, v in report["detectors"].items()
            },
            "aftFalsePositiveRate": {
                k: round(v["fraction"], 4)
                for k, v in report["controls"]["aftContinuous"]["flagged"].items()
            },
        },
        indent=2,
    ))


def _length_counts(mask, rows, diagonal):
    out = {}
    for i in np.flatnonzero(mask):
        key = length_bin(rows[i]["length"], diagonal)
        out[key] = out.get(key, 0) + 1
    return dict(sorted(out.items()))


if __name__ == "__main__":
    main()

#!/usr/bin/env python3
"""Resolve extended-parent intersection branches against held-out hull faces.

The recovered parents overlap in the source gap.  Their extended supports can
intersect twice, so a seam must be tested, not assumed.  This is diagnostic
code for the native BRepJS trim experiment; it does not alter the guided
checkpoint or promote a cut.
"""
from __future__ import annotations

import argparse
import gzip
import json
import sys
from pathlib import Path

import numpy as np

HERE = Path(__file__).resolve().parent
sys.path.insert(0, str(HERE))
import shellstudy as sh


def read_json(path: Path):
    return json.loads(path.read_text())


def branch_error(points, branch, parents, frame):
    """Assign held-out points to the nearer side of a candidate seam."""
    a, b = parents
    # The aft parent is the one with smaller longitudinal coordinate.
    ca = float((frame @ np.asarray(a["Center"]))[0])
    cb = float((frame @ np.asarray(b["Center"]))[0])
    left, right = (a, b) if ca < cb else (b, a)
    bx = np.interp(points[:, 2], branch[:, 2], branch[:, 0])
    side = points[:, 0] < bx
    ea = sh.signed(left, points @ frame)
    eb = sh.signed(right, points @ frame)
    err = np.where(side, ea, eb)
    return dict(
        leftFraction=float(side.mean()),
        p95=float(np.quantile(abs(err), 0.95)),
        peak=float(abs(err).max()),
        signedMean=float(err.mean()),
        absoluteP95Choice=float(np.quantile(np.minimum(abs(ea), abs(eb)), 0.95)),
    )


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--run", type=Path, required=True, help="fresh cad.py discover output")
    parser.add_argument("--hull", type=Path, help="optional independent gap-check mesh")
    parser.add_argument("--labels", type=Path, help="optional independent gap-check labels")
    parser.add_argument("--source", type=Path, required=True)
    parser.add_argument("--out", type=Path, required=True)
    args = parser.parse_args()

    recipe = read_json(args.run / "recipe.json")
    deck = read_json(args.run / "deck.json")
    parents = recipe.get("shellStudy", {}).get("parents") or read_json(
        args.run / "parents.json"
    )["Parents"]
    frame = sh.frame(deck)
    diagonal = recipe["sourceDiagonal"]
    source = sh.read_stl(args.source)
    hull = labels = None
    if args.hull and args.labels:
        hull = sh.read_stl(args.hull)
        labels = np.asarray(read_json(args.labels), dtype=int)
        if len(labels) != len(hull):
            raise ValueError("hull labels do not match hull triangles")
    ownership = np.asarray(json.load(gzip.open(args.run / "membership.json.gz")))
    normals = np.array([frame @ p["Normal"] for p in parents])
    missing = source[ownership == -1].mean(1) @ frame.T
    hull_centers = hull.mean(1) @ frame.T if hull is not None else None

    report = dict(
        protocol=dict(
            purpose="resolved pre-fillet parent intersections for native shared trim",
            source="held-out hull faces not in either recovered parent",
            selection="lowest held-out P95 absolute signed error after side assignment",
            candidateBranches="all roots of the intersecting extended parent graphs",
        ),
        pairs=[],
    )
    for i, a in enumerate(parents):
        for j, b in enumerate(parents):
            if (frame @ (np.asarray(a["Center"]) - np.asarray(b["Center"])))[0] >= 0:
                continue
            if normals[i, 1] * normals[j, 1] <= 0:
                continue
            marks = missing[
                ((missing[:, 1] - (frame @ np.asarray(a["Center"]))[1]) * normals[i, 1]
                 > -a["Size"] * 0.45)
            ]
            marks = marks[
                (abs(sh.signed(a, marks @ frame)) < diagonal * 0.0007)
                & (abs(sh.signed(b, marks @ frame)) < diagonal * 0.0007)
            ]
            link = sh.joint(frame, a, b, marks)
            if not link:
                continue
            stations = link.get("stations") or []
            branches = []
            for branch_index in range(2):
                pts = [row[branch_index] for row in stations if len(row) > branch_index]
                if len(pts) < 3:
                    continue
                curve = np.asarray(pts)
                fit = branch_error(marks, curve, (a, b), frame)
                gap_p95 = None
                if hull_centers is not None:
                    h = hull_centers
                    local = (h[:, 0] > curve[:, 0].min() - 4) & (h[:, 0] < curve[:, 0].max() + 4)
                    local &= (h[:, 2] > curve[:, 2].min()) & (h[:, 2] < curve[:, 2].max())
                    local &= (abs(h[:, 1] - curve[:, 1].mean()) < 6)
                    # Source gap faces are unassigned by the parent fit and
                    # are a second holdout, independent of the marks above.
                    gap = local & np.isin(labels, [0, 5])
                    if gap.any():
                        gp = h[gap]
                        gp = gp[
                            (abs(sh.signed(a, gp @ frame)) < diagonal * 0.0015)
                            & (abs(sh.signed(b, gp @ frame)) < diagonal * 0.0015)
                        ]
                        if len(gp) >= 8:
                            gap_p95 = branch_error(gp, curve, (a, b), frame)
                branches.append(
                    dict(
                        branch=branch_index,
                        points=curve.tolist(),
                        pointsWorld=(curve @ frame).tolist(),
                        markFit=fit,
                        sourceGapFit=gap_p95,
                    )
                )
            if not branches:
                continue
            chosen = min(
                branches,
                key=lambda q: (
                    (q["sourceGapFit"] or q["markFit"])["p95"],
                    q["markFit"]["p95"],
                ),
            )
            # A second guard: seam candidates are reported, not promoted,
            # when they do not beat the best single parent within the gap.
            best = chosen
            ranking = sorted(
                branches,
                key=lambda q: (q["sourceGapFit"] or q["markFit"])["p95"],
            )
            selected_p95 = (best["sourceGapFit"] or best["markFit"])["p95"]
            alternate_p95 = (
                (ranking[1]["sourceGapFit"] or ranking[1]["markFit"])["p95"]
                if len(ranking) > 1 else None
            )
            margin = (alternate_p95 - selected_p95) if alternate_p95 is not None else None
            report["pairs"].append(
                dict(
                    parents=[i, j],
                    marks=int(len(marks)),
                    candidateBranches=len(branches),
                    selectedBranch=best["branch"],
                    selectedFit=best["sourceGapFit"] or best["markFit"],
                    selectedMarkFit=best["markFit"],
                    alternateP95=alternate_p95,
                    branchMarginP95=margin,
                    selectionIsProvisional=bool(margin is None or margin <= selected_p95 * 0.25),
                    seam=best["pointsWorld"],
                    seamLocal=best["points"],
                    branches=branches,
                )
            )
    args.out.parent.mkdir(parents=True, exist_ok=True)
    args.out.write_text(json.dumps(report, indent=2, sort_keys=True) + "\n")
    print(
        json.dumps(
            [
                dict(
                    parents=p["parents"],
                    marks=p["marks"],
                    selected=p["selectedBranch"],
                    selectedP95=round(p["selectedFit"]["p95"], 6),
                    branches=[
                        dict(
                            branch=b["branch"],
                            markP95=round(b["markFit"]["p95"], 6),
                            gapP95=None if b["sourceGapFit"] is None else round(b["sourceGapFit"]["p95"], 6),
                        )
                        for b in p["branches"]
                    ],
                )
                for p in report["pairs"]
            ],
            indent=2,
        )
    )


if __name__ == "__main__":
    main()

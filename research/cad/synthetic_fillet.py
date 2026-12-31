#!/usr/bin/env python3
"""Generate a small joined curved surface with a known rolling fillet.

The fixture is source-only: two plane parents, a quarter-cylinder fillet of
known radius, a sharp virtual parent intersection, and ownership labels.  It
is deliberately unrelated to Benchy geometry.
"""
from __future__ import annotations

import argparse
import gzip
import json
import struct
from pathlib import Path

import numpy as np


def write_stl(path: Path, triangles: np.ndarray):
    b = bytearray(84)
    b[:80] = b"deshimator synthetic two-parent fillet fixture".ljust(80, b"\0")
    b[80:84] = struct.pack("<I", len(triangles))
    for tri in triangles:
        n = np.cross(tri[1] - tri[0], tri[2] - tri[0])
        n /= max(np.linalg.norm(n), 1e-30)
        b += struct.pack("<12fH", *n, *tri.ravel(), 0)
    path.write_bytes(b)


def build(out: Path, radius=1.0, length=6.0, height=10.0, zstep=0.5):
    out.mkdir(parents=True, exist_ok=True)
    # Cross-section path: parent A (y=0) -> arc -> parent B (x=0).
    pathA = [(x, 0.0) for x in np.linspace(length, radius, 7)]
    owner = [1] * (len(pathA) - 1)
    n_arc = 18
    arc = [
        (radius - radius * np.sin(theta), radius - radius * np.cos(theta))
        for theta in np.linspace(0.0, np.pi / 2, n_arc + 1)
    ]
    # The arc row already contains its first point, which is the plane-A
    # tangency.  Add only its remaining points, and one owner per arc segment.
    path = pathA + arc[1:]
    owner.extend([-1] * n_arc)
    pathB = [(0.0, y) for y in np.linspace(radius, length, 7)]
    path.extend(pathB[1:])
    owner.extend([2] * (len(pathB) - 1))
    path = np.asarray(path)
    if len(owner) != len(path) - 1:
        raise RuntimeError(f"path owner mismatch {len(owner)} != {len(path)-1}")
    z = np.arange(0.0, height + zstep * 0.5, zstep)
    vertices = {}
    triangles = []
    owners = []

    def vertex(i, k):
        key = (i, k)
        if key not in vertices:
            vertices[key] = len(vertices)
        return vertices[key]

    for k in range(len(z) - 1):
        for i in range(len(path) - 1):
            a = vertex(i, k)
            b = vertex(i + 1, k)
            c = vertex(i + 1, k + 1)
            d = vertex(i, k + 1)
            triangles.extend([(a, b, c), (a, c, d)])
            owners.extend([owner[i], owner[i]])
    coords = np.zeros((len(vertices), 3))
    for (i, k), v in vertices.items():
        coords[v] = [path[i, 0], path[i, 1], z[k]]
    tri = coords[np.asarray(triangles, dtype=int)]
    # Orient consistently away from the open interior (not important for the
    # local fit, but useful for the STL fixture).
    normals = np.cross(tri[:, 1] - tri[:, 0], tri[:, 2] - tri[:, 0])
    centroid = tri.mean(1)
    flip = np.einsum("ij,ij->i", normals, centroid - np.array([radius, radius, height / 2])) < 0
    tri[flip] = tri[flip][:, [0, 2, 1]]
    write_stl(out / "source.stl", tri)

    parent_a = dict(
        Center=[0.0, 0.0, 0.0], U=[1.0, 0.0, 0.0], V=[0.0, 0.0, 1.0],
        Normal=[0.0, 1.0, 0.0], Size=1.0, Coefficients=[0.0] * 16,
    )
    parent_b = dict(
        Center=[0.0, 0.0, 0.0], U=[0.0, 1.0, 0.0], V=[0.0, 0.0, 1.0],
        Normal=[1.0, 0.0, 0.0], Size=1.0, Coefficients=[0.0] * 16,
    )
    seam = [[0.0, 0.0, float(z[0])], [0.0, 0.0, float(z[-1])]]
    diagonal = float(np.linalg.norm(coords.max(0) - coords.min(0)))
    recipe = dict(
        schema="measured.cad.support.1",
        sourceDiagonal=diagonal,
        shellStudy=dict(parents=[parent_a, parent_b]),
        features={}, nodes=[], outputs=[],
    )
    (out / "recipe.json").write_text(json.dumps(recipe, indent=2) + "\n")
    (out / "deck.json").write_text(json.dumps(dict(
        longitudinal=[1.0, 0.0, 0.0], cross=[0.0, 1.0, 0.0], up=[0.0, 0.0, 1.0],
    )) + "\n")
    (out / "parent-trim-study.json").write_text(json.dumps(dict(
        pairs=[dict(parents=[0, 1], seam=seam, selectedBranch=0, selectionIsProvisional=False)],
    ), indent=2) + "\n")
    with gzip.open(out / "membership.json.gz", "wt") as f:
        json.dump(owners, f)
    (out / "expected.json").write_text(json.dumps(dict(
        radius=radius, length=length, height=height, zstep=zstep,
        sourceDiagonal=diagonal, triangles=len(tri), owners=owners,
    ), indent=2) + "\n")
    print(json.dumps(dict(out=str(out), radius=radius, triangles=len(tri), diagonal=diagonal)))


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("out", type=Path)
    parser.add_argument("--radius", type=float, default=1.0)
    args = parser.parse_args()
    build(args.out, radius=args.radius)

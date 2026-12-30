#!/usr/bin/env python3
"""Independent stdlib-only fixture generator for source intersections/union.

Does not import or link Go/Deshimator solver code. Writes binary STL fixtures
plus fixtures/manifest.json with exact analytic expectations for the explicitly
selected axis-aligned union experiment and diagnostic fixtures.
"""
import hashlib
import json
import math
import os
import struct

HERE = os.path.dirname(os.path.abspath(__file__))
FIX = os.path.join(HERE, "fixtures")


def sub(a, b):
    return (a[0] - b[0], a[1] - b[1], a[2] - b[2])


def cross(a, b):
    return (
        a[1] * b[2] - a[2] * b[1],
        a[2] * b[0] - a[0] * b[2],
        a[0] * b[1] - a[1] * b[0],
    )


def dot(a, b):
    return a[0] * b[0] + a[1] * b[1] + a[2] * b[2]


def norm(a):
    return math.sqrt(dot(a, a))


def unit(a):
    n = norm(a)
    return (0.0, 0.0, 0.0) if n == 0 else (a[0] / n, a[1] / n, a[2] / n)


def signed_volume(tris):
    return sum(dot(a, cross(b, c)) / 6.0 for a, b, c in tris)


def box_tris(lo, hi, reverse=False):
    x0, y0, z0 = lo
    x1, y1, z1 = hi
    v = [
        (x0, y0, z0), (x1, y0, z0), (x1, y1, z0), (x0, y1, z0),
        (x0, y0, z1), (x1, y0, z1), (x1, y1, z1), (x0, y1, z1),
    ]
    f = [
        (0, 3, 2), (0, 2, 1),
        (4, 5, 6), (4, 6, 7),
        (0, 1, 5), (0, 5, 4),
        (3, 7, 6), (3, 6, 2),
        (0, 4, 7), (0, 7, 3),
        (1, 2, 6), (1, 6, 5),
    ]
    tris = [(v[a], v[b], v[c]) for a, b, c in f]
    if reverse:
        tris = [(a, c, b) for a, b, c in tris]
    return tris


def orient_outward(tris, interior):
    out = []
    for a, b, c in tris:
        n = cross(sub(b, a), sub(c, a))
        fc = tuple((a[k] + b[k] + c[k]) / 3.0 for k in range(3))
        if dot(n, sub(fc, interior)) < 0:
            b, c = c, b
        out.append((a, b, c))
    return out


def tetra_tris(verts):
    a, b, c, d = verts
    interior = tuple(sum(p[k] for p in verts) / 4.0 for k in range(3))
    return orient_outward([(a, b, c), (a, b, d), (a, c, d), (b, c, d)], interior)


def octa_tris(center, r):
    cx, cy, cz = center
    v = [
        (cx + r, cy, cz), (cx - r, cy, cz),
        (cx, cy + r, cz), (cx, cy - r, cz),
        (cx, cy, cz + r), (cx, cy, cz - r),
    ]
    raw = []
    for sx in (0, 1):
        for sy in (2, 3):
            for sz in (4, 5):
                raw.append((v[sx], v[sy], v[sz]))
    return orient_outward(raw, center)


def rotated_box_tris(lo, hi, angle_deg):
    a = math.radians(angle_deg)
    ca, sa = math.cos(a), math.sin(a)
    tris = box_tris(lo, hi)
    out = []
    for t in tris:
        q = []
        for x, y, z in t:
            q.append((ca * x - sa * y, sa * x + ca * y, z))
        out.append(tuple(q))
    return out


def solid_tris(outer, cavities=()):
    tris = box_tris(outer["lo"], outer["hi"], False)
    for c in cavities:
        tris += box_tris(c["lo"], c["hi"], True)
    return tris


def union_solid_tris(solids):
    out = []
    for s in solids:
        out += solid_tris(s["outer"], s.get("cavities", []))
    return out


def write_stl(path, tris):
    with open(path, "wb") as f:
        header = ("independent source-intersections fixture: " + os.path.basename(path)).encode("ascii")[:80]
        f.write(header.ljust(80, b" "))
        f.write(struct.pack("<I", len(tris)))
        for a, b, c in tris:
            n = unit(cross(sub(b, a), sub(c, a)))
            f.write(struct.pack("<12fH", n[0], n[1], n[2],
                                a[0], a[1], a[2], b[0], b[1], b[2], c[0], c[1], c[2], 0))


def box(lo, hi):
    return {"lo": list(lo), "hi": list(hi)}


def solid(outer, *cavities):
    return {"outer": box(*outer), "cavities": [box(*c) for c in cavities]}


def build():
    F = {}
    M = {}

    def reg(name, tris, meta):
        F[name] = tris
        M[name] = meta

    # Diagnostic fixtures -------------------------------------------------
    reg("d_clean_box", box_tris((0, 0, 0), (1, 1, 1)), {
        "kind": "diagnostic", "expected": {"status": "clean", "properCrossings": 0, "contacts": 0, "nearContact": 0},
    })
    reg("d_disjoint_boxes",
        box_tris((0, 0, 0), (1, 1, 1)) + box_tris((2, 2, 2), (3, 3, 3)), {
            "kind": "diagnostic", "expected": {"status": "clean", "properCrossings": 0, "contacts": 0, "nearContact": 0},
        })
    # Cube + tetrahedron whose apex is strictly inside one triangulated cube
    # face triangle at x=1 (not on a triangle edge).
    cube = box_tris((0, 0, 0), (1, 1, 1))
    tet_face = tetra_tris([(1.0, 0.25, 0.5), (2.0, 0.25, 0.5), (1.8, 1.25, 0.5), (1.8, 0.25, 1.5)])
    reg("d_touching_vertex_on_face", cube + tet_face, {
        "kind": "diagnostic", "expected": {"status": "unsupported", "properCrossings": 0, "vertexOnFace": 3, "contacts": 3, "nearContact": 0},
    })
    # Apex lies on the cube face triangulation diagonal y=z at x=1.
    tet_edge = tetra_tris([(1.0, 0.5, 0.5), (2.0, 0.5, 0.5), (1.8, 1.5, 0.5), (1.8, 0.5, 1.5)])
    reg("d_touching_vertex_on_edge", cube + tet_edge, {
        "kind": "diagnostic", "expected": {"status": "unsupported", "properCrossings": 0, "vertexOnEdge": 6, "contacts": 6, "nearContact": 0},
    })
    reg("d_intersecting_boxes",
        box_tris((0, 0, 0), (2, 2, 2)) + box_tris((1, 0.5, 0.5), (3, 1.5, 1.5)), {
            "kind": "diagnostic", "expected": {"status": "unsupported", "properCrossings": 8, "edgeOnEdge": 4, "contacts": 4, "nearContact": 0},
        })
    # Partial coplanar face contact: B sits on A's top face with a strictly
    # smaller footprint and no shared vertex coordinates.
    reg("d_partial_face_touch",
        box_tris((0, 0, 0), (2, 2, 1)) + box_tris((0.5, 0.5, 1), (1.5, 1.5, 2)), {
            "kind": "diagnostic", "expected": {"status": "unsupported", "properCrossings": 0, "minCoplanarOverlap": 1, "contactsMin": 1},
        })
    # Two boxes separated by a 1e-5 gap: near-contact only when tolerance is
    # explicitly raised above the gap (documented conservative tolerance).
    reg("d_near_contact_boxes",
        box_tris((0, 0, 0), (1, 1, 1)) + box_tris((1.00001, 0, 0), (2.00001, 1, 1)), {
            "kind": "diagnostic", "expected": {"status": "unsupported", "properCrossings": 0, "contacts": 0, "minNearContact": 1},
        })

    # Union exact fixtures with analytic/independent solid specifications ----
    U = {}
    reg("u_single_box", box_tris((0, 0, 0), (2, 1, 3)), {
        "kind": "union",
        "solids": [solid(((0, 0, 0), (2, 1, 3)))],
        "expected": {
            "status": "exact", "volume": 6.0,
            "bounds": [[0, 0, 0], [2, 1, 3]],
            "surfaceComponents": 1, "solidComponents": 1, "boundedEmpty": 0, "euler": 2,
            "inputNetShells": 1, "removedInternalFaces": 0,
        },
    })
    reg("u_two_overlapping_boxes",
        box_tris((0, 0, 0), (2, 2, 2)) + box_tris((1, 0.5, 0.5), (3, 1.5, 1.5)), {
            "kind": "union",
            "solids": [solid(((0, 0, 0), (2, 2, 2))), solid(((1, 0.5, 0.5), (3, 1.5, 1.5)))],
            "expected": {
                "status": "exact", "volume": 9.0,
                "bounds": [[0, 0, 0], [3, 2, 2]],
                "surfaceComponents": 1, "solidComponents": 1, "boundedEmpty": 0, "euler": 2,
                "inputNetShells": 2, "removedInternalFaces": 0,
            },
        })
    reg("u_two_disjoint_boxes",
        box_tris((0, 0, 0), (1, 1, 1)) + box_tris((2, 2, 2), (3, 3, 3)), {
            "kind": "union",
            "solids": [solid(((0, 0, 0), (1, 1, 1))), solid(((2, 2, 2), (3, 3, 3)))],
            "expected": {
                "status": "exact", "volume": 2.0,
                "bounds": [[0, 0, 0], [3, 3, 3]],
                "surfaceComponents": 2, "solidComponents": 2, "boundedEmpty": 0, "euler": 4,
                "inputNetShells": 2, "removedInternalFaces": 0,
            },
        })
    reg("u_touching_full_face",
        box_tris((0, 0, 0), (1, 1, 1)) + box_tris((1, 0, 0), (2, 1, 1)), {
            "kind": "union",
            "solids": [solid(((0, 0, 0), (1, 1, 1))), solid(((1, 0, 0), (2, 1, 1)))],
            "expected": {
                "status": "exact", "volume": 2.0,
                "bounds": [[0, 0, 0], [2, 1, 1]],
                "surfaceComponents": 1, "solidComponents": 1, "boundedEmpty": 0, "euler": 2,
                "inputNetShells": 1, "removedInternalFaces": 4,
            },
        })
    reg("u_partial_face_touch",
        box_tris((0, 0, 0), (2, 2, 1)) + box_tris((0.5, 0.5, 1), (1.5, 1.5, 2)), {
            "kind": "union",
            "solids": [solid(((0, 0, 0), (2, 2, 1))), solid(((0.5, 0.5, 1), (1.5, 1.5, 2)))],
            "expected": {
                "status": "exact", "volume": 5.0,
                "bounds": [[0, 0, 0], [2, 2, 2]],
                "surfaceComponents": 1, "solidComponents": 1, "boundedEmpty": 0, "euler": 2,
                "inputNetShells": 2, "removedInternalFaces": 0,
            },
        })
    reg("u_three_boxes_chain",
        (box_tris((0, 0, 0), (2, 2, 2)) +
         box_tris((1.5, 0, 0), (3.5, 2, 2)) +
         box_tris((3, 0, 0), (5, 2, 2))), {
            "kind": "union",
            "solids": [
                solid(((0, 0, 0), (2, 2, 2))),
                solid(((1.5, 0, 0), (3.5, 2, 2))),
                solid(((3, 0, 0), (5, 2, 2))),
            ],
            "expected": {
                "status": "exact", "volume": 20.0,
                "bounds": [[0, 0, 0], [5, 2, 2]],
                "surfaceComponents": 1, "solidComponents": 1, "boundedEmpty": 0, "euler": 2,
                "inputNetShells": 3, "removedInternalFaces": 0,
            },
        })
    cavity_solid = solid(((0, 0, 0), (4, 4, 4)), ((1, 1, 1), (3, 3, 3)))
    reg("u_box_with_cavity", union_solid_tris([cavity_solid]), {
        "kind": "union", "solids": [cavity_solid],
        "expected": {
            "status": "exact", "volume": 56.0,
            "bounds": [[0, 0, 0], [4, 4, 4]],
            "surfaceComponents": 2, "solidComponents": 1, "boundedEmpty": 1, "euler": 4,
            "inputNetShells": 2, "removedInternalFaces": 0,
        },
    })
    reg("u_box_with_cavity_plus_overlap",
        union_solid_tris([cavity_solid, solid(((3.5, 0, 0), (5, 1, 1)))]), {
            "kind": "union",
            "solids": [cavity_solid, solid(((3.5, 0, 0), (5, 1, 1)))],
            "expected": {
                "status": "exact", "volume": 57.0,
                "bounds": [[0, 0, 0], [5, 4, 4]],
                "surfaceComponents": 2, "solidComponents": 1, "boundedEmpty": 1, "euler": 4,
                "inputNetShells": 3, "removedInternalFaces": 0,
            },
        })
    reg("u_box_with_cavity_filled_by_overlap",
        union_solid_tris([cavity_solid, solid(((2, 1.5, 1.5), (5, 2.5, 2.5)))]), {
            "kind": "union",
            "solids": [cavity_solid, solid(((2, 1.5, 1.5), (5, 2.5, 2.5)))],
            "expected": {
                "status": "exact", "volume": 58.0,
                "bounds": [[0, 0, 0], [5, 4, 4]],
                "surfaceComponents": 2, "solidComponents": 1, "boundedEmpty": 1, "euler": 4,
                "inputNetShells": 3, "removedInternalFaces": 0,
            },
        })
    reg("u_box_with_cavity_plus_island_in_cavity",
        union_solid_tris([cavity_solid, solid(((1.5, 1.5, 1.5), (2.5, 2.5, 2.5)))]), {
            "kind": "union",
            "solids": [cavity_solid, solid(((1.5, 1.5, 1.5), (2.5, 2.5, 2.5)))],
            "expected": {
                "status": "exact", "volume": 57.0,
                "bounds": [[0, 0, 0], [4, 4, 4]],
                "surfaceComponents": 3, "solidComponents": 2, "boundedEmpty": 1, "euler": 6,
                "inputNetShells": 3, "removedInternalFaces": 0,
            },
        })

    # Refused/ambiguous union fixtures --------------------------------------
    reg("u_nested_outward_shells_ambiguous",
        box_tris((0, 0, 0), (3, 3, 3)) + box_tris((1, 1, 1), (2, 2, 2)), {
            "kind": "union_refused",
            "expected": {"status": "refused", "reasonContains": "nested_outward_shells_ambiguous"},
        })
    reg("u_edge_touching_boxes_ambiguous",
        box_tris((0, 0, 0), (1, 1, 1)) + box_tris((1, 1, 0), (2, 2, 1)), {
            "kind": "union_refused",
            "expected": {"status": "refused", "reasonContains": "net_shell_invalid"},
        })
    reg("u_duplicate_coincident_shells",
        box_tris((0, 0, 0), (1, 1, 1)) + box_tris((0, 0, 0), (1, 1, 1)), {
            "kind": "union_refused",
            "expected": {"status": "refused", "reasonContains": "duplicate_same_orientation_faces_ambiguous"},
        })
    reg("u_inverted_shell_no_parent", box_tris((0, 0, 0), (1, 1, 1), reverse=True), {
        "kind": "union_refused",
        "expected": {"status": "refused", "reasonContains": "inverted_shell_without_containing_outer"},
    })
    reg("u_non_axis_rotated_box", rotated_box_tris((0, 0, 0), (2, 1, 1), 37.0), {
        "kind": "union_refused",
        "expected": {"status": "refused", "reasonContains": "unsupported_non_axis_aligned_face"},
    })
    reg("u_non_box_overlapping_shells",
        octa_tris((0, 0, 0), 2.0) + octa_tris((1, 0, 0), 2.0), {
            "kind": "union_refused",
            "expected": {"status": "refused", "reasonContains": "unsupported_non_axis_aligned_face"},
        })
    open_box = box_tris((0, 0, 0), (1, 1, 1))[1:]
    reg("u_open_box_shell_ambiguous", open_box, {
        "kind": "union_refused",
        "expected": {"status": "refused", "reasonContains": "open_or_inconsistently_oriented_surface"},
    })
    return F, M


def main():
    os.makedirs(FIX, exist_ok=True)
    F, M = build()
    manifest = {"fixtures": {}}
    for name in sorted(F):
        tris = F[name]
        path = os.path.join(FIX, name + ".stl")
        write_stl(path, tris)
        raw = open(path, "rb").read()
        meta = dict(M[name])
        meta["file"] = name + ".stl"
        meta["bytes"] = len(raw)
        meta["triangles"] = len(tris)
        meta["sha256"] = hashlib.sha256(raw).hexdigest()
        meta["inputSignedVolumeSum"] = signed_volume(tris)
        manifest["fixtures"][name] = meta
    with open(os.path.join(FIX, "manifest.json"), "w") as f:
        json.dump(manifest, f, indent=2, sort_keys=True)
        f.write("\n")
    print(json.dumps({"fixtures": len(F), "manifest": os.path.join(FIX, "manifest.json")}, indent=2, sort_keys=True))


if __name__ == "__main__":
    main()

#!/usr/bin/env python3
"""Independent stdlib-only adversarial fixture generator.

Does not import or link any Go/Deshimator solver code. Every fixture is written
as a binary STL. Coordinates are exact float32 values (integers or halves) so
coordinate preservation and exact seam cases are unambiguous.
"""
import hashlib
import json
import math
import os
import struct
import sys

def sub(a, b):
    return (a[0]-b[0], a[1]-b[1], a[2]-b[2])

def cross(a, b):
    return (a[1]*b[2]-a[2]*b[1], a[2]*b[0]-a[0]*b[2], a[0]*b[1]-a[1]*b[0])

def dot(a, b):
    return a[0]*b[0] + a[1]*b[1] + a[2]*b[2]

def norm(a):
    return math.sqrt(dot(a, a))

def unit(a):
    n = norm(a)
    return (0.0, 0.0, 0.0) if n == 0 else (a[0]/n, a[1]/n, a[2]/n)

def signed_volume(tris):
    v = 0.0
    for a, b, c in tris:
        v += dot(a, cross(b, c)) / 6.0
    return v

def orient_outward(tris, interior):
    out = []
    for a, b, c in tris:
        n = cross(sub(b, a), sub(c, a))
        fc = ((a[0]+b[0]+c[0])/3.0, (a[1]+b[1]+c[1])/3.0, (a[2]+b[2]+c[2])/3.0)
        if dot(n, sub(fc, interior)) < 0:
            b, c = c, b
        out.append((a, b, c))
    return out

def box_tris(lo, hi, reverse=False):
    x0, y0, z0 = lo
    x1, y1, z1 = hi
    v = [
        (x0, y0, z0), (x1, y0, z0), (x1, y1, z0), (x0, y1, z0),
        (x0, y0, z1), (x1, y0, z1), (x1, y1, z1), (x0, y1, z1),
    ]
    f = [
        (0, 3, 2), (0, 2, 1),  # -z
        (4, 5, 6), (4, 6, 7),  # +z
        (0, 1, 5), (0, 5, 4),  # -y
        (3, 7, 6), (3, 6, 2),  # +y
        (0, 4, 7), (0, 7, 3),  # -x
        (1, 2, 6), (1, 6, 5),  # +x
    ]
    tris = [(v[a], v[b], v[c]) for a, b, c in f]
    if reverse:
        tris = [(a, c, b) for a, b, c in tris]
    return tris

def tetra_tris(verts):
    a, b, c, d = verts
    interior = tuple(sum(p[k] for p in verts)/4.0 for k in range(3))
    tris = [(a, b, c), (a, b, d), (a, c, d), (b, c, d)]
    return orient_outward(tris, interior)

def octahedron_tris(center=(0.0, 0.0, 0.0), r=1.0):
    cx, cy, cz = center
    v = [
        (cx+r, cy, cz), (cx-r, cy, cz),
        (cx, cy+r, cz), (cx, cy-r, cz),
        (cx, cy, cz+r), (cx, cy, cz-r),
    ]
    interior = (cx, cy, cz)
    raw = []
    for sx in (0, 1):
        for sy in (2, 3):
            for sz in (4, 5):
                raw.append((v[sx], v[sy], v[sz]))
    return orient_outward(raw, interior)

def write_stl(path, tris):
    # Binary STL. Normal field is informational; Deshimator derives winding.
    with open(path, 'wb') as f:
        header = ('independent source-topology fixture: ' + os.path.basename(path)).encode('ascii')[:80]
        f.write(header.ljust(80, b' '))
        f.write(struct.pack('<I', len(tris)))
        for a, b, c in tris:
            n = unit(cross(sub(b, a), sub(c, a)))
            f.write(struct.pack('<12fH', n[0], n[1], n[2],
                                a[0], a[1], a[2], b[0], b[1], b[2], c[0], c[1], c[2], 0))

def build_fixtures():
    F = {}
    # Clean controls -------------------------------------------------------
    F['clean_box'] = box_tris((0.0, 0.0, 0.0), (10.0, 20.0, 30.0))
    F['valid_closed_shell'] = octahedron_tris((0.0, 0.0, 0.0), 10.0)
    # Intentional planar open sheet (2 triangles, consistent +z winding).
    F['open_sheet'] = [
        ((0.0, 0.0, 0.0), (10.0, 0.0, 0.0), (10.0, 10.0, 0.0)),
        ((0.0, 0.0, 0.0), (10.0, 10.0, 0.0), (0.0, 10.0, 0.0)),
    ]
    F['clean_two_disjoint_boxes'] = box_tris((0.0, 0.0, 0.0), (4.0, 4.0, 4.0)) + box_tris((10.0, 0.0, 0.0), (14.0, 4.0, 4.0))

    # Dirty cases ----------------------------------------------------------
    b = box_tris((0.0, 0.0, 0.0), (10.0, 10.0, 10.0))
    # Duplicate face (same orientation).
    F['duplicate_face'] = b + [b[0]]
    # Reversed duplicate face (opposite orientation).
    a0, b0, c0 = b[0]
    F['reversed_duplicate'] = b + [(a0, c0, b0)]
    # Extra isolated exact collinear degenerate triangle inside bounds.
    F['degenerate_face'] = b + [
        ((2.0, 2.0, 2.0), (4.0, 2.0, 2.0), (3.0, 2.0, 2.0)),
    ]
    # Exact T-junction seam: tetrahedron one side split at midpoint M on AB,
    # opposing face uses long AB edge, collinear marker [A,B,M] encodes seam.
    A = (0.0, 0.0, 0.0)
    B = (10.0, 0.0, 0.0)
    C = (0.0, 10.0, 0.0)
    D = (0.0, 0.0, 10.0)
    M = (5.0, 0.0, 0.0)
    F['exact_t_junction_seam'] = [
        (A, C, B),      # long face on AB
        (A, M, D),      # split side
        (M, B, D),
        (B, C, D),
        (C, A, D),
        (A, B, M),      # collinear seam marker
    ]
    # Bowtie / pinched vertex: two closed tetrahedra sharing exactly one point.
    t1 = tetra_tris([(0.0, 0.0, 0.0), (-2.0, 0.0, 0.0), (0.0, -2.0, 0.0), (0.0, 0.0, -2.0)])
    t2 = tetra_tris([(0.0, 0.0, 0.0), (2.0, 0.0, 0.0), (0.0, 2.0, 0.0), (0.0, 0.0, 2.0)])
    F['bowtie_pinched_vertex'] = t1 + t2
    # Non-manifold edge with exactly 3 incident faces: closed tetrahedron plus
    # a triangular fin attached along existing edge A-B.
    tt = tetra_tris([(0.0, 0.0, 0.0), (4.0, 0.0, 0.0), (0.0, 4.0, 0.0), (0.0, 0.0, 4.0)])
    F['non_manifold_edge'] = tt + [((0.0, 0.0, 0.0), (4.0, 0.0, 0.0), (2.0, -2.0, 2.0))]
    # One flipped face in a cube.
    flipped = list(b)
    x, y, z = flipped[0]
    flipped[0] = (x, z, y)
    F['one_flipped_face_cube'] = flipped
    # Touching shells: tetrahedron apex touches interior of a cube face; no
    # shared vertex coordinates, no proper crossings, separation 0.
    cubeB = box_tris((0.0, 0.0, 0.0), (1.0, 1.0, 1.0))
    touchT = tetra_tris([
        (1.0, 0.5, 0.5), (2.0, 0.5, 0.5), (1.8, 1.5, 0.5), (1.8, 0.5, 1.5),
    ])
    F['touching_shells'] = cubeB + touchT
    # Nested cavity shell: outer outward box + inward inner box.
    F['nested_cavity_shell'] = (
        box_tris((0.0, 0.0, 0.0), (2.0, 2.0, 2.0)) +
        box_tris((0.5, 0.5, 0.5), (1.5, 1.5, 1.5), reverse=True)
    )
    # Intersecting shells: two overlapping closed boxes with no shared vertices.
    F['intersecting_shells'] = (
        box_tris((0.0, 0.0, 0.0), (2.0, 2.0, 2.0)) +
        box_tris((1.0, 0.5, 0.5), (3.0, 1.5, 1.5))
    )
    # Tiny genuine debris island: small closed tetrahedron disjoint from a box.
    F['tiny_debris_island'] = box_tris((0.0, 0.0, 0.0), (10.0, 10.0, 10.0)) + tetra_tris([
        (12.0, 0.0, 0.0), (12.4, 0.0, 0.0), (12.0, 0.4, 0.0), (12.0, 0.0, 0.4),
    ])
    # Small genuine open-boundary defect: cube missing one triangle.
    F['open_boundary_defect'] = b[1:]
    return F

def main():
    out_dir = sys.argv[1] if len(sys.argv) > 1 else os.path.join(os.path.dirname(os.path.abspath(__file__)), 'fixtures')
    os.makedirs(out_dir, exist_ok=True)
    fixtures = build_fixtures()
    manifest = {}
    for name in sorted(fixtures):
        path = os.path.join(out_dir, name + '.stl')
        tris = fixtures[name]
        write_stl(path, tris)
        raw = open(path, 'rb').read()
        manifest[name + '.stl'] = {
            'bytes': len(raw),
            'triangles': len(tris),
            'sha256': hashlib.sha256(raw).hexdigest(),
            'signed_volume': signed_volume(tris),
        }
    print(json.dumps(manifest, indent=2, sort_keys=True))

if __name__ == '__main__':
    main()

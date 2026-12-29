"""Synthetic clean closed-manifold STL generator for adversarial invariance tests.

Writes binary STL (float32). Shapes are analytic: annular cylinder (genus 1),
a convex box (genus 0), and two disjoint boxes (2 components).
"""
import struct, math, os, sys

def write_stl(path, tris):
    with open(path, 'wb') as f:
        f.write(b'deshimator adversarial synthetic'.ljust(80, b'\0'))
        f.write(struct.pack('<I', len(tris)))
        for a, b, c in tris:
            ux, uy, uz = b[0]-a[0], b[1]-a[1], b[2]-a[2]
            vx, vy, vz = c[0]-a[0], c[1]-a[1], c[2]-a[2]
            nx, ny, nz = uy*vz-uz*vy, uz*vx-ux*vz, ux*vy-uy*vx
            l = math.sqrt(nx*nx+ny*ny+nz*nz) or 1.0
            f.write(struct.pack('<12fH', nx/l, ny/l, nz/l,
                                a[0], a[1], a[2], b[0], b[1], b[2], c[0], c[1], c[2], 0))

def transform(tris, fn):
    return [([fn(p) for p in t]) for t in tris]

def rot_z(deg):
    r = math.radians(deg); c, s = math.cos(r), math.sin(r)
    return lambda p: (c*p[0]-s*p[1], s*p[0]+c*p[1], p[2])

def rot_x(deg):
    r = math.radians(deg); c, s = math.cos(r), math.sin(r)
    return lambda p: (p[0], c*p[1]-s*p[2], s*p[1]+c*p[2])

def scale(s):
    return lambda p: (p[0]*s, p[1]*s, p[2]*s)

def translate(dx, dy, dz):
    return lambda p: (p[0]+dx, p[1]+dy, p[2]+dz)

def annular(ro, ri, h, n=72):
    """Closed annulus extruded along z, z in [0,h]; outward normals via winding."""
    tris = []
    def ring(r, z):
        return [(r*math.cos(2*math.pi*i/n), r*math.sin(2*math.pi*i/n), z) for i in range(n)]
    ob, ot, ib, it = ring(ro, 0.0), ring(ro, h), ring(ri, 0.0), ring(ri, h)
    for i in range(n):
        j = (i+1) % n
        # outer wall (outward)
        tris.append((ob[i], ob[j], ot[j])); tris.append((ob[i], ot[j], ot[i]))
        # inner wall (normals point inward toward axis -> reversed)
        tris.append((ib[i], it[j], ib[j])); tris.append((ib[i], it[i], it[j]))
        # top (z=h) normal +z
        tris.append((ot[i], ot[j], it[j])); tris.append((ot[i], it[j], it[i]))
        # bottom (z=0) normal -z
        tris.append((ob[i], ib[j], ob[j])); tris.append((ob[i], ib[i], ib[j]))
    return tris

def box(x0, y0, z0, x1, y1, z1):
    v = [(x0,y0,z0),(x1,y0,z0),(x1,y1,z0),(x0,y1,z0),
         (x0,y0,z1),(x1,y0,z1),(x1,y1,z1),(x0,y1,z1)]
    q = [(0,3,2,1),(4,5,6,7),(0,1,5,4),(2,3,7,6),(1,2,6,5),(3,0,4,7)]
    tris = []
    for a,b,c,d in q:
        tris.append((v[a], v[b], v[c])); tris.append((v[a], v[c], v[d]))
    return tris

# check outward orientation of box faces by signed volume
def signed_volume(tris):
    s = 0.0
    for a,b,c in tris:
        s += (a[0]*(b[1]*c[2]-b[2]*c[1]) - a[1]*(b[0]*c[2]-b[2]*c[0]) + a[2]*(b[0]*c[1]-b[1]*c[0])) / 6.0
    return s

if __name__ == '__main__':
    out = sys.argv[1]
    os.makedirs(out, exist_ok=True)
    ann = annular(10.0, 4.0, 3.0, 96)
    bx = box(-6, -4, 0, 6, 4, 3)
    two = box(-12, -4, 0, -6, 4, 3) + box(2, -4, 0, 8, 4, 3)
    shapes = {
        'annulus': ann,
        'box': bx,
        'two-boxes': two,
    }
    variants = {
        'base': lambda p: p,
        'rotz30': rot_z(30),
        'rotx30': rot_x(30),
        'rotz17': rot_z(17),
        'scale0.02': scale(0.02),
        'scale50': scale(50.0),
        'shift': translate(137.0, -41.0, 23.0),
    }
    for name, tris in shapes.items():
        for vn, fn in variants.items():
            t = transform(tris, fn)
            sv = signed_volume(t)
            assert sv > 0, (name, vn, sv)
            p = os.path.join(out, '%s__%s.stl' % (name, vn))
            write_stl(p, t)
    print('wrote', len(shapes) * len(variants), 'files to', out)

import json, os
import numpy as np
import trimesh

OUT = os.path.join(os.environ.get('DESHIMATOR_QA_ROOT', '.'), 'runs/classifier-0817e22/labeled')
os.makedirs(OUT, exist_ok=True)
rng = np.random.default_rng(20261229)


def grid(nx, ny, sx, sy, f):
    xs = np.linspace(-sx / 2, sx / 2, nx + 1)
    ys = np.linspace(-sy / 2, sy / 2, ny + 1)
    X, Y = np.meshgrid(xs, ys, indexing='ij')
    Z = f(X, Y)
    V = np.stack([X, Y, Z], axis=-1).reshape(-1, 3).astype(np.float64)
    F = []
    for i in range(nx):
        for j in range(ny):
            a = i * (ny + 1) + j
            b = (i + 1) * (ny + 1) + j
            c = (i + 1) * (ny + 1) + j + 1
            d = i * (ny + 1) + j + 1
            F.append([a, b, c]); F.append([a, c, d])
    return V, np.array(F)


def rot(seed):
    r = np.random.default_rng(seed)
    # random rotation via quaternion
    q = r.normal(size=4); q /= np.linalg.norm(q)
    w, x, y, z = q
    R = np.array([[1 - 2 * (y * y + z * z), 2 * (x * y - z * w), 2 * (x * z + y * w)],
                  [2 * (x * y + z * w), 1 - 2 * (x * x + z * z), 2 * (y * z - x * w)],
                  [2 * (x * z - y * w), 2 * (y * z + x * w), 1 - 2 * (x * x + y * y)]])
    return R


def pick(V, F, center, radius, lo=12, hi=260):
    cent = V[F].mean(axis=1)
    d = np.linalg.norm(cent - np.asarray(center), axis=1)
    sel = np.where(d <= radius)[0]
    return sel


def emit(name, V, F, patches, truth):
    d = dict(position=[float(x) for x in V.reshape(-1)],
             index=[int(x) for x in F.reshape(-1)],
             patches=[[int(i) for i in p] for p in patches])
    json.dump(d, open(f'{OUT}/{name}.json', 'w'))
    return dict(file=f'{name}.json', truth=truth, sizes=[len(p) for p in patches])


meta = []
# ---------- plane patches ----------
R = rot(11)
V, F = grid(14, 14, 26, 26, lambda x, y: 0 * x)
V = V @ R.T
for k, (c, rad) in enumerate([([0, 0, 0], 6), ([5, -4, 0], 8), ([-6, 5, 0], 11)]):
    c = R @ np.array(c)
    p = pick(V, F, c, rad)
    meta.append(emit(f'plane_{k}', V, F, [p], 'plane'))

# ---------- cylinder ----------
def tube(nu, nv, height, rfun):
    th = np.linspace(0, 2 * np.pi, nu, endpoint=False)
    zs = np.linspace(-height / 2, height / 2, nv + 1)
    V = np.array([[rfun(z) * np.cos(t), rfun(z) * np.sin(t), z] for z in zs for t in th])
    F = []
    for i in range(nv):
        for j in range(nu):
            a = i * nu + j; b = i * nu + (j + 1) % nu; c = (i + 1) * nu + (j + 1) % nu; d = (i + 1) * nu + j
            F += [[a, b, c], [a, c, d]]
    return V, np.array(F, dtype=int)

for k, nu in enumerate([64, 32]):
    V, F = tube(nu, 10, 30, lambda z: 10.0)
    centers = V[F].mean(axis=1)
    for kk, (ang, z, rad) in enumerate([(0.0, 5, 7), (1.9, -6, 8), (4.0, 0, 9)]):
        c = np.array([10 * np.cos(ang), 10 * np.sin(ang), z])
        p = np.where(np.linalg.norm(centers - c, axis=1) <= rad)[0]
        meta.append(emit(f'cylinder_s{nu}_{kk}', V, F, [p], 'cylinder'))

# ---------- cone ----------
for k, nu in enumerate([64, 32]):
    V, F = tube(nu, 10, 22, lambda z: 10.0 * (0.5 - z / 22.0))
    centers = V[F].mean(axis=1)
    for kk, (ang, z, rad) in enumerate([(0.3, 3.5, 7), (2.2, -5.0, 7), (4.5, 0.0, 7), (5.4, 2.0, 6)]):
        rr = 10.0 * (0.5 - z / 22.0)
        c = np.array([rr * np.cos(ang), rr * np.sin(ang), z])
        p = np.where(np.linalg.norm(centers - c, axis=1) <= rad)[0]
        meta.append(emit(f'cone_s{nu}_{kk}', V, F, [p], 'cone'))

# ---------- sphere ----------
for k, sub in enumerate([3, 2]):
    m = trimesh.creation.icosphere(subdivisions=sub, radius=12)
    V, F = np.asarray(m.vertices), np.asarray(m.faces)
    centers = V[F].mean(axis=1)
    for kk, c in enumerate([[12, 0, 0], [0, 12, 0], [-6, 6, 8], [5, -5, -8]]):
        p = pick(V, F, c, 9)
        meta.append(emit(f'sphere_s{sub}_{kk}', V, F, [p], 'sphere'))

# ---------- torus ----------
for k, ms in enumerate([64, 32]):
    m = trimesh.creation.torus(major_radius=16, minor_radius=5, major_sections=ms, minor_sections=20)
    V, F = np.asarray(m.vertices), np.asarray(m.faces)
    centers = V[F].mean(axis=1)
    for kk, ang in enumerate([0.2, 1.6, 3.1, 4.4]):
        c = np.array([(16 + 5) * np.cos(ang), (16 + 5) * np.sin(ang), 0])
        p = pick(V, F, c, 9)
        meta.append(emit(f'torus_m{ms}_{kk}', V, F, [p], 'torus'))

# ---------- crease (mixed two planes, 90 deg) ----------
nx, ny = 10, 6
xs = np.linspace(-10, 10, nx + 1)
rows1 = np.linspace(-10, 0, ny + 1)  # y, z=0
V1 = np.array([[x, y, 0.0] for y in rows1 for x in xs])
F1 = []
for i in range(len(rows1) - 1):
    for j in range(nx):
        a = i * (nx + 1) + j; b = (i + 1) * (nx + 1) + j; c = (i + 1) * (nx + 1) + j + 1; d = i * (nx + 1) + j + 1
        F1 += [[a, b, c], [a, c, d]]
rows2 = np.linspace(0, 10, ny + 1)  # z, y=0 (row0 shared with rows1 last row)
V2 = np.array([[x, 0.0, z] for z in rows2 for x in xs])
# shared row: V1 last row = V2 first row -> merge
V = np.vstack([V1, V2[(nx + 1):]])
F = np.array(F1, dtype=int).reshape(-1, 3)

def rowmap(i):
    return (len(V1) - (nx + 1)) if i == 0 else (len(V1) - (nx + 1)) + i * (nx + 1)

F2 = []
for i in range(len(rows2) - 1):
    for j in range(nx):
        a = rowmap(i) + j; b = rowmap(i + 1) + j; c = rowmap(i + 1) + j + 1; d = rowmap(i) + j + 1
        F2 += [[a, b, c], [a, c, d]]
F = np.vstack([F, np.array(F2, dtype=int).reshape(-1, 3)])
V = V @ rot(22).T
centers = V[F].mean(axis=1)
for kk, xc in enumerate([-5, 0, 4, 7]):
    c = rot(22) @ np.array([xc, 0, 0.0])
    p = np.where(np.linalg.norm(centers - c, axis=1) <= 5.5)[0]
    meta.append(emit(f'crease_{kk}', V, F, [p], 'other'))

# ---------- mixed rim: cylinder cap + side ----------
m = trimesh.creation.cylinder(radius=10, height=20, sections=48)
V, F = np.asarray(m.vertices), np.asarray(m.faces)
centers = V[F].mean(axis=1)
for kk, ang in enumerate([0.0, 2.0, 4.2]):
    c = np.array([10 * np.cos(ang), 10 * np.sin(ang), 10.0])
    p = np.where(np.linalg.norm(centers - c, axis=1) <= 10)[0]
    meta.append(emit(f'rim_{kk}', V, F, [p], 'other'))

# ---------- freeform wavy ----------
V, F = grid(16, 16, 26, 26, lambda x, y: 1.1 * np.sin(0.33 * x) * np.cos(0.29 * y))
V = V @ rot(33).T
for kk, (c, rad) in enumerate([([0, 0, 0], 6), ([4, 3, 0], 8), ([-5, -4, 0], 9)]):
    c = rot(33) @ np.array(c, dtype=float)
    p = pick(V, F, c, rad)
    meta.append(emit(f'freeform_{kk}', V, F, [p], 'other'))

json.dump(meta, open(f'{OUT}/meta.json', 'w'), indent=1)
print('wrote', len(meta), 'labeled patch sets')
for m in meta[:6]:
    print(m['file'], m['truth'], m['sizes'])

// Experimental native BRepJS join of adjacent recovered parents at a tested
// pre-fillet intersection.  This is an evidence-producing prototype, not a
// replacement for the guided checkpoint or the fresh operation path.
import {readFile, writeFile, mkdir} from 'node:fs/promises';
import {pathToFileURL} from 'node:url';
import {join} from 'node:path';

const api = await import(process.env.BREPJS_QUICK ? pathToFileURL(process.env.BREPJS_QUICK).href : 'brepjs/quick');
const {
  unwrap, nurbsSurface, pointOnSurface, projectPointOnFace, edgeOnFace,
  wireLoop, subFace, isValid, getFaces, getShells, exportSTEP, isShell,
  exportSTL, compound, getKernel, castResultShape,
  getNurbsSurfaceData,
} = api;

const [runDir, trimFile, outDir] = process.argv.slice(2);
const recipe = JSON.parse(await readFile(join(runDir, 'recipe.json'), 'utf8'));
const parents = recipe.shellStudy?.parents ??
  JSON.parse(await readFile(join(runDir, 'parents.json'), 'utf8')).Parents;
const study = JSON.parse(await readFile(trimFile, 'utf8'));
const scale = recipe.supportedDiagonal || recipe.sourceDiagonal;
const tol = scale * 5e-6;
const meshTol = Math.min(...parents.map(p => p.Size)) * 6.5e-5;
await mkdir(outDir, {recursive: true});

const add = (a, b) => a.map((x, i) => x + b[i]);
const sub = (a, b) => a.map((x, i) => x - b[i]);
const mul = (a, k) => a.map(x => x * k);
const lerp = (a, b, t) => add(mul(a, 1 - t), mul(b, t));

function blossom(P, U, V) {
  let a = P.map(row => row.map(p => p.slice()));
  for (const t of U) {
    const q = [];
    for (let i = 0; i < a.length - 1; i++) q.push(a[i].map((p, k) => lerp(p, a[i + 1][k], t)));
    a = q;
  }
  let b = a[0];
  for (const t of V) {
    const q = [];
    for (let j = 0; j < b.length - 1; j++) q.push(lerp(b[j], b[j + 1], t));
    b = q;
  }
  return b[0];
}

function extended(m, a, b) {
  const P = m.Patch.Control, n = P.length, deg = n - 1, Q = [];
  for (let i = 0; i < n; i++) {
    const U = Array(deg - i).fill(a).concat(Array(i).fill(b));
    Q.push([]);
    for (let j = 0; j < n; j++) {
      const V = Array(deg - j).fill(a).concat(Array(j).fill(b));
      Q[i].push(blossom(P, U, V));
    }
  }
  return unwrap(nurbsSurface({
    degreeU: deg, degreeV: deg, poles: Q,
    knotsU: [a, b], knotsV: [a, b],
    multiplicitiesU: [n, n], multiplicitiesV: [n, n],
  }));
}

function original(m) {
  const P = m.Patch.Control, n = P.length;
  return unwrap(nurbsSurface({
    degreeU: n - 1, degreeV: n - 1, poles: P,
    knotsU: [0, 1], knotsV: [0, 1],
    multiplicitiesU: [n, n], multiplicitiesV: [n, n],
  }));
}

function signedArea(q) {
  let a = 0;
  for (let i = 0; i < q.length; i++) {
    const p = q[i], r = q[(i + 1) % q.length];
    a += p[0] * r[1] - p[1] * r[0];
  }
  return a;
}

function nearestSeamDistance(point, seam) {
  let d = Infinity;
  for (let i = 0; i + 1 < seam.length; i++) {
    const a = seam[i], b = seam[i + 1], u = sub(b, a), w = sub(point, a);
    const den = Math.max(u.reduce((s, x) => s + x * x, 0), 1e-30);
    const t = Math.max(0, Math.min(1, u.reduce((s, x, i) => s + x * w[i], 0) / den));
    d = Math.min(d, Math.hypot(...sub(point, add(a, mul(u, t)))));
  }
  return d;
}

function pathCost(points, seam) {
  if (!points.length) return Infinity;
  return points.reduce((s, p) => s + nearestSeamDistance(p, seam), 0) / points.length;
}

function loopWorld(m, support, loop) {
  return loop.map(([u, v]) => pointOnSurface(support, u, v));
}

function makeTrimmed(m, index, extFace, seam, extRange) {
  const [a, b] = extRange;
  const loops = m.Patch.Loops;
  // Largest loop is the outer boundary; the remaining tiny loops are
  // intentionally reported rather than silently dropped in production.
  let outerIndex = 0, best = -1;
  loops.forEach((loop, k) => {
    const area = Math.abs(signedArea(loop));
    if (area > best) { best = area; outerIndex = k; }
  });
  const outer = loops[outerIndex];
  const world = loopWorld(m, original(m), outer);
  const n = world.length;
  const dist = p => world.map(q => Math.hypot(...sub(p, q)));
  const i0 = dist(seam[0]).indexOf(Math.min(...dist(seam[0])));
  const i1 = dist(seam.at(-1)).indexOf(Math.min(...dist(seam.at(-1))));
  if (i0 === i1) throw Error('seam endpoints map to one loop vertex');
  const forward = [], backward = [];
  for (let k = i0; ; k = (k + 1) % n) { forward.push(k); if (k === i1) break; }
  for (let k = i0; ; k = (k - 1 + n) % n) { backward.push(k); if (k === i1) break; }
  const cf = pathCost(forward.map(k => world[k]), seam);
  const cb = pathCost(backward.map(k => world[k]), seam);
  const replace = cf <= cb ? forward : backward;
  const keep = (replace === forward ? backward : forward).slice().reverse();
  // keep runs from i1 back to i0; new boundary is i0 -> seam -> i1 -> keep.
  const keptPoints = keep.map(k => world[k]);
  const p0 = world[i0], p1 = world[i1];
  // Build every boundary edge on this face's own surface.  A shared freeform
  // edge that is a few microns off the NURBS makes subFace approximate the
  // parent surface instead of preserving it; that is a real fidelity trap.
  const seamEdges = [];
  for (let k = 0; k + 1 < seam.length; k++) {
    seamEdges.push(unwrap(edgeOnFace(extFace, [seam[k], seam[k + 1]], {tolerance: tol})));
  }
  const e0 = unwrap(edgeOnFace(extFace, [p0, seam[0]], {tolerance: tol}));
  const e1 = unwrap(edgeOnFace(extFace, [seam.at(-1), p1], {tolerance: tol}));
  const keptEdges = [];
  for (let k = 0; k + 1 < keptPoints.length; k++) {
    keptEdges.push(unwrap(edgeOnFace(extFace, [keptPoints[k], keptPoints[k + 1]], {tolerance: tol})));
  }
  const wire = unwrap(wireLoop([e0, ...seamEdges, e1, ...keptEdges]));
  const face = subFace(extFace, wire);
  return {
    face, outerIndex, replacedVertices: replace.length, keptVertices: keep.length,
    degree: getNurbsSurfaceData(face)?.degreeU,
    loopCost: {forward: cf, backward: cb},
    endpointDistances: [Math.min(...dist(seam[0])), Math.min(...dist(seam.at(-1)))],
  };
}

const rows = [];
const faces = [];
const shells = [];
// [-1,2] is a generic one-span extrapolation.  The numerical intersection is
// checked against the extended surfaces before anything is retained.
const extRange = [-1, 2];
for (const pair of study.pairs) {
  const [ia, ib] = pair.parents;
  const a = parents[ia], b = parents[ib];
  const ea = extended(a, ...extRange), eb = extended(b, ...extRange);
  const seam = pair.seam.map(p => p.slice());
  const supports = [ea, eb], parentsForPair = [a, b], ids = [ia, ib];
  const trimmed = [];
  for (let k = 0; k < 2; k++) {
    const m = parentsForPair[k], support = supports[k];
    const uv = seam.map(p => projectPointOnFace(support, p));
    const outside = uv.filter(q => !q.ok || q.value.uv.some(x => x < extRange[0] - 1e-6 || x > extRange[1] + 1e-6));
    if (outside.length) throw Error(`seam outside extended parent ${ids[k]} domain (${outside.length} points)`);
    const result = makeTrimmed(m, ids[k], support, seam, extRange);
    trimmed.push(result);
    faces.push(result.face);
    rows.push({
      parent: ids[k], pair: pair.parents, replacedVertices: result.replacedVertices,
      keptVertices: result.keptVertices, loopCost: result.loopCost,
      degree: result.degree,
      seamProjectionP95: Math.max(...uv.map(q => q.value.distance)),
    });
  }
  // Try to sew the two trim faces after their shared seam was reused.
  let sewn = null;
  let sewTolerance = null;
  try {
    const s = api.sewShells([trimmed[0].face, trimmed[1].face]);
    if (s.ok) sewn = s.value;
  } catch {}
  if (!sewn) {
    for (const t of [1e-4, 5e-4, 1e-3, 5e-3, 1e-2, 2e-2]) {
      try {
        const q = castResultShape(getKernel().sew(
          [trimmed[0].face.wrapped, trimmed[1].face.wrapped], t,
        ));
        if (isValid(q) && getShells(q).length) {
          sewn = q;
          sewTolerance = t;
          break;
        }
      } catch {}
    }
  }
  rows.push({
    pair: pair.parents, siblings: true, sewn: Boolean(sewn),
    sewTolerance,
    faces: sewn ? getFaces(sewn).length : null,
    shells: sewn ? getShells(sewn).length : null,
    shell: sewn ? isShell(sewn) : false,
    valid: sewn ? isValid(sewn) : false,
  });
  if (sewn) {
    shells.push(sewn);
    const body = unwrap(exportSTEP(sewn));
    await writeFile(join(outDir, `pair-${ia}-${ib}.step`), Buffer.from(await body.arrayBuffer()));
    const stl = unwrap(exportSTL(sewn, {
      binary: true, tolerance: meshTol, angularTolerance: 0.025,
    }));
    await writeFile(join(outDir, `pair-${ia}-${ib}.stl`), Buffer.from(await stl.arrayBuffer()));
  }
}

if (shells.length) {
  const joined = compound(shells);
  const body = unwrap(exportSTEP(joined));
  await writeFile(join(outDir, 'parent-join.step'), Buffer.from(await body.arrayBuffer()));
  const stl = unwrap(exportSTL(joined, {
    binary: true, tolerance: meshTol, angularTolerance: 0.025,
  }));
  await writeFile(join(outDir, 'parent-join.stl'), Buffer.from(await stl.arrayBuffer()));
}

const summary = {
  protocol: {
    purpose: 'native extended-parent trim and shared pre-fillet seam prototype',
    extensionRange: extRange,
    tolerance: tol,
    note: 'diagnostic only; no final serialized STL is claimed',
  },
  rows,
  faces: faces.length,
  validFaces: faces.filter(f => isValid(f)).length,
  shells: shells.length,
};
await writeFile(join(outDir, 'parent-join.json'), JSON.stringify(summary, null, 2) + '\n');
console.log(JSON.stringify(summary, null, 2));

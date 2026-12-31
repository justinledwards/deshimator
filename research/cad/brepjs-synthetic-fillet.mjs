// Known-radius native BRepJS sanity test for the rolling-fillet operation.
import {writeFile, mkdir} from 'node:fs/promises';
import {pathToFileURL} from 'node:url';
import {join} from 'node:path';

const api = await import(process.env.BREPJS_QUICK ? pathToFileURL(process.env.BREPJS_QUICK).href : 'brepjs/quick');
const {
  box, edgeFinder, getBounds, getFaces, getSurfaceType, getSolids, fillet,
  unwrap, isValid, exportSTEP, exportSTL,
} = api;
const [outDir, radiusArg] = process.argv.slice(2);
const radius = radiusArg ? Number(radiusArg) : 1.0;
await mkdir(outDir, {recursive: true});
const solid = box(10, 10, 10);
const edges = edgeFinder().findAll(solid);
const edge = edges.find(e => {
  const b = getBounds(e);
  return Math.abs(b.xMin - b.xMax) < 1e-9 && Math.abs(b.yMin - b.yMax) < 1e-9 &&
    Math.abs(b.zMax - b.zMin - 10) < 1e-9;
});
if (!edge) throw Error('vertical box edge not found');
const rounded = unwrap(fillet(solid, [edge], radius));
if (!isValid(rounded) || getSolids(rounded).length !== 1) throw Error('native fillet invalid');
const types = {};
for (const face of getFaces(rounded)) {
  const t = getSurfaceType(face).value;
  types[t] = (types[t] || 0) + 1;
}
const step = unwrap(exportSTEP(rounded));
await writeFile(join(outDir, 'synthetic-native-fillet.step'), Buffer.from(await step.arrayBuffer()));
const stl = unwrap(exportSTL(rounded, {binary: true, tolerance: 0.005, angularTolerance: 0.05}));
await writeFile(join(outDir, 'synthetic-native-fillet.stl'), Buffer.from(await stl.arrayBuffer()));
const summary = {
  source: '10 x 10 x 10 mm box with one vertical edge filleted',
  radius,
  valid: true,
  solids: getSolids(rounded).length,
  faces: getFaces(rounded).length,
  surfaceTypes: types,
  step: 'synthetic-native-fillet.step',
  stl: 'synthetic-native-fillet.stl',
};
await writeFile(join(outDir, 'synthetic-native-fillet.json'), JSON.stringify(summary, null, 2) + '\n');
console.log(JSON.stringify(summary));

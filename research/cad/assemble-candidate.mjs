// Build the most complete available candidate as a native STEP compound and
// a serialized multi-body STL.  This deliberately does not claim a union or a
// closed model; the caller must audit the topology gates independently.
import {readFile, writeFile, mkdir} from 'node:fs/promises';
import {pathToFileURL} from 'node:url';
import {join} from 'node:path';

const api = await import(process.env.BREPJS_QUICK ? pathToFileURL(process.env.BREPJS_QUICK).href : 'brepjs/quick');
const {
  unwrap, importSTEP, compound, exportSTEP, isValid, getFaces, getSolids,
  getShells,
} = api;
const [supportStep, bandStep, supportStl, bandStl, outDir] = process.argv.slice(2);
const support = unwrap(await importSTEP(new Blob([await readFile(supportStep)])));
const bands = unwrap(await importSTEP(new Blob([await readFile(bandStep)])));
const assembled = compound([support, bands]);
await mkdir(outDir, {recursive: true});
const step = unwrap(exportSTEP(assembled));
await writeFile(join(outDir, 'candidate-assembly.step'), Buffer.from(await step.arrayBuffer()));

async function triangles(path) {
  const b = await readFile(path);
  const n = b.readUInt32LE(80);
  if (b.length !== 84 + 50 * n) throw Error(`${path}: binary STL size mismatch`);
  return {header: b.subarray(0, 80), n, body: b.subarray(84)};
}

const a = await triangles(supportStl);
const b = await triangles(bandStl);
const out = Buffer.alloc(84 + a.body.length + b.body.length);
out.write('candidate assembly: verified support plus inferred-cleanup side bands'.padEnd(80, ' '), 0, 80);
out.writeUInt32LE(a.n + b.n, 80);
a.body.copy(out, 84);
b.body.copy(out, 84 + a.body.length);
await writeFile(join(outDir, 'candidate-assembly.stl'), out);
const summary = {
  protocol: 'native STEP compound; STL concatenates the already serialized support and native band triangles',
  support: {solids: getSolids(support).length, faces: getFaces(support).length, shells: getShells(support).length, triangles: a.n},
  bands: {faces: getFaces(bands).length, shells: getShells(bands).length, triangles: b.n},
  compound: {valid: isValid(assembled), solids: getSolids(assembled).length, faces: getFaces(assembled).length, shells: getShells(assembled).length},
  triangles: a.n + b.n,
};
await writeFile(join(outDir, 'candidate-assembly.json'), JSON.stringify(summary, null, 2) + '\n');
console.log(JSON.stringify(summary));

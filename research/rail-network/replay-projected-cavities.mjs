// Reconstruct an automatically discovered stepped cavity volume, prior to
// host Boolean subtraction. No source mesh or hard-coded feature positions.
import {readFile,writeFile,mkdir} from 'node:fs/promises';
import {pathToFileURL} from 'node:url';import {join} from 'node:path';
const {line,wireLoop,loft,fuseAll,simplify,unwrap,isValid,getSolids,mesh,exportSTEP}=await import(process.env.BREPJS_QUICK?pathToFileURL(process.env.BREPJS_QUICK).href:'brepjs/quick');
const D=JSON.parse(await readFile(process.argv[2]||'auto-projected-operations.json','utf8')),out=process.argv[3]||'native-projected-cavities';await mkdir(out,{recursive:true});
const records=[];
function wire(p){return unwrap(wireLoop(p.map((x,i)=>line(x,p[(i+1)%p.length]))))}
for(const c of D.Cavities||[]){
 if(!c.Valid)continue;const key=String(c.CeilingPlane);
 try{
  const upper=unwrap(loft([wire(c.CeilingCorners),wire(c.UpperStepCorners)],{ruled:true})),lower=unwrap(loft([wire(c.LowerStepCorners),wire(c.BaseCorners)],{ruled:true}));
  const solid=unwrap(simplify(unwrap(fuseAll([upper,lower]))));
  if(!isValid(solid)||getSolids(solid).length!==1)throw Error('invalid cavity solid');
  const m=mesh(solid,{tolerance:D.Diagonal*.000025,angularTolerance:.04,cache:false});
  const vertices=Array.from({length:m.vertices.length/3},(_,i)=>Array.from(m.vertices.slice(i*3,i*3+3))),faces=Array.from({length:m.triangles.length/3},(_,i)=>Array.from(m.triangles.slice(i*3,i*3+3)));
  await writeFile(join(out,key+'.json'),JSON.stringify({vertices,faces}));const step=unwrap(exportSTEP(solid));await writeFile(join(out,key+'.step'),Buffer.from(await step.arrayBuffer()));
  records.push({key,valid:true,triangles:faces.length,operation:c});
 }catch(e){records.push({key,valid:false,error:String(e)});}
}
await writeFile(join(out,'manifest.json'),JSON.stringify(records,null,2));console.log(records.map(r=>({key:r.key,valid:r.valid,triangles:r.triangles,error:r.error})));

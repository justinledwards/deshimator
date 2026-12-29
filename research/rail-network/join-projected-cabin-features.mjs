// Native host assembly using only discovered operation graph and
// independently validated solid replays. Keep topology and attachment
// checks; do not silently fuse a false candidate or inflate tolerance.
import {readFile,writeFile,mkdir} from 'node:fs/promises';import {pathToFileURL} from 'node:url';import {join} from 'node:path';
const {importSTEP,fuse,cut,simplify,unwrap,isValid,getSolids,mesh,exportSTEP}=await import(process.env.BREPJS_QUICK?pathToFileURL(process.env.BREPJS_QUICK).href:'brepjs/quick');
const D=JSON.parse(await readFile(process.argv[2]||'auto-projected-operations.json','utf8')),out=process.argv[3]||'native-projected-cabin';await mkdir(out,{recursive:true});
const trimValidation=JSON.parse(await readFile('native-projected-trims-validation.json','utf8')),revolveValidation=JSON.parse(await readFile('native-projected-revolutions-validation.json','utf8')),raisedValidation=JSON.parse(await readFile('native-projected-raised-validation.json','utf8'));
const readStep=async p=>unwrap(await importSTEP(new Blob([await readFile(p)])));
const valid=s=>isValid(s)&&getSolids(s).length===1;
const records=[];
for(const e of D.Enclosures||[]){
 if(!e.Valid)continue;const key=String(e.CeilingPlane),c=D.Cavities.find(c=>c.Valid&&c.CeilingPlane===e.CeilingPlane);if(!c)continue;
 const wallSet=new Set(e.OuterPlaneGroups.flat()),inner=new Set([...c.UpperWalls,...c.LowerWalls,c.StepPlane]),steps=[],errors=[];
 let core=await readStep('native-projected-enclosures/'+key+'.step');
 async function addPart(path,desc){
  const part=await readStep(path);
  if(!valid(part))throw Error('invalid imported part '+desc);
  // At most model-relative 20 ppm fuzzy tolerance. Separate diagnostic
  // validation ensures parts already fit their source before touching.
  for(const tol of [0,D.Diagonal*.00001,D.Diagonal*.00002]){
   try{const q=unwrap(fuse(core,part,{fuzzyValue:tol,simplify:true}));if(valid(q)){core=q;steps.push({desc,tol});return true;}}catch{}
  }
  errors.push('unjoined '+desc);return false;
 }
 for(const t of trimValidation){
  if(!t.valid||!wallSet.has(t.operation.HostPlane)||t.validation.reverse.within0p1<.99||t.validation.forwardTop.within0p1<.99)continue;
  await addPart('native-projected-trims/'+t.key+'.step','trim '+t.key);
 }
 for(const r of D.Revolved||[]){
  if(!r.Valid||!r.AttachmentRegions?.some(x=>inner.has(x)))continue;
  const k=r.CylinderRegions.join('-'),v=revolveValidation.find(y=>y.key===k);
  if(!v?.valid||v.sourceValidation.within0p1<.99||v.sourceValidation.p95>D.Diagonal*.00065)continue;
  await addPart('native-projected-revolutions/'+k+'.step','revolved attachment '+k);
 }
 for(const r of raisedValidation){
  if(!r.valid||!r.operation.TopWalls.some(x=>wallSet.has(x))||r.outerValidation.within0p1<.99)continue;
  const ok=await addPart('native-projected-raised/'+r.key+'.step','raised attachment '+r.key);
  if(ok){
   const c=D.Cuts.find(c=>c.Accepted&&c.Plane===r.operation.TopPlane&&c.StopPlane===r.operation.HoleStopPlane);
   if(c){const pair=[c.Plane,c.StopPlane].sort((a,b)=>a-b).join('-');try{const q=unwrap(cut(core,await readStep('native-projected-cuts/'+pair+'.step'),{fuzzyValue:D.Diagonal*.00001,simplify:true}));if(valid(q)){core=q;steps.push({desc:'raised blind pocket '+pair});}else errors.push('pocket subtraction invalid')}catch(e){errors.push(String(e))}}
  }
 }
 if(!valid(core)){records.push({key,valid:false,steps,errors});continue;}
 const m=mesh(core,{tolerance:D.Diagonal*.00008,angularTolerance:.08,cache:false});
 const vertices=Array.from({length:m.vertices.length/3},(_,i)=>Array.from(m.vertices.slice(i*3,i*3+3))),faces=Array.from({length:m.triangles.length/3},(_,i)=>Array.from(m.triangles.slice(i*3,i*3+3)));
 await writeFile(join(out,key+'.json'),JSON.stringify({vertices,faces}));const step=unwrap(exportSTEP(core));await writeFile(join(out,key+'.step'),Buffer.from(await step.arrayBuffer()));
 records.push({key,valid:true,triangles:faces.length,steps,errors,roofPending:true});
}
await writeFile(join(out,'manifest.json'),JSON.stringify(records,null,2));console.log(records);

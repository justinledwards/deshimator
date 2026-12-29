// Rebuild positive raised/drafted parent features from automatic Go
// projected-operation output. Source mesh is not consulted during replay.
import {readFile,writeFile,mkdir} from 'node:fs/promises';
import {pathToFileURL} from 'node:url';
import {join} from 'node:path';
const {line,wireLoop,face,extrude,cut,loft,unwrap,edgeFinder,getBounds,fillet,fuseAll,simplify,isValid,getSolids,mesh,exportSTEP}=await import(process.env.BREPJS_QUICK?pathToFileURL(process.env.BREPJS_QUICK).href:'brepjs/quick');
const D=JSON.parse(await readFile(process.argv[2]||'auto-projected-operations.json','utf8')),out=process.argv[3]||'native-projected-raised';await mkdir(out,{recursive:true});
const records=[];
function wire(p){return unwrap(wireLoop(p.map((x,i)=>line(x,p[(i+1)%p.length]))))}
function boundsError(b,p,q){let e=0;for(let i=0;i<3;i++){let k='xyz'[i];e+=Math.abs(b[k+'Min']-Math.min(p[i],q[i]))+Math.abs(b[k+'Max']-Math.max(p[i],q[i]))}return e}
function chooseEdges(s,wallIDs,A,B,rounds){
 const edges=edgeFinder().findAll(s),map=new Map;
 for(let i=0;i<wallIDs.length;i++){
  const a=wallIDs[i],b=wallIDs[(i+1)%wallIDs.length],r=rounds.find(r=>r.Parents.includes(a)&&r.Parents.includes(b));if(!r)continue;
  const candidates=edges.map(e=>[boundsError(getBounds(e),A[i],B[i]),e]).sort((a,b)=>a[0]-b[0]);
  if(candidates[0][0]>D.Diagonal*.0001)throw Error('unmatched virtual edge');
  map.set(candidates[0][1],r.Radius);
 }
 return map;
}
function rolled(s,edgeMap){
 const radii=[...edgeMap.values()];if(!radii.length)return s;
 const avg=radii.reduce((a,b)=>a+b,0)/radii.length;return unwrap(fillet(s,[...edgeMap.keys()],avg));
}
for(const p of D.Raised||[]){
 if(!p.Valid)continue;
 const key=String(p.TopPlane),B=p.BaseCorners,M=p.TransitionCorners,T=p.TopCorners;
 let result=null,mode=null,errors=[];
 try{
  const sharp=unwrap(loft([wire(B),wire(M),wire(T)],{ruled:true}));
  const low=chooseEdges(sharp,p.LowerWalls,B,M,p.LowerRounds),high=chooseEdges(sharp,p.TopWalls,M,T,p.TopRounds),m=new Map([...low,...high]);
  const q=rolled(sharp,m);if(isValid(q)&&getSolids(q).length===1){result=q;mode='single_three_profile_loft_then_round';}else errors.push('single loft rounded invalid');
 }catch(e){errors.push(String(e));}
 if(!result){
  try{
   const a=unwrap(loft([wire(B),wire(M)],{ruled:true})),b=unwrap(loft([wire(M),wire(T)],{ruled:true}));
   const aa=rolled(a,chooseEdges(a,p.LowerWalls,B,M,p.LowerRounds)),bb=rolled(b,chooseEdges(b,p.TopWalls,M,T,p.TopRounds));
   const q=unwrap(simplify(unwrap(fuseAll([aa,bb]))));if(!isValid(q)||getSolids(q).length!==1)throw Error('layer union invalid');
   result=q;mode='separate_draft_and_upper_then_round_union';
  }catch(e){errors.push(String(e));}
 }
 if(!result){records.push({key,valid:false,errors});continue;}
 const m=mesh(result,{tolerance:D.Diagonal*.000025,angularTolerance:.05,cache:false});
 const vertices=Array.from({length:m.vertices.length/3},(_,i)=>Array.from(m.vertices.slice(i*3,i*3+3))),faces=Array.from({length:m.triangles.length/3},(_,i)=>Array.from(m.triangles.slice(i*3,i*3+3)));
 await writeFile(join(out,key+'.json'),JSON.stringify({vertices,faces}));
 const step=unwrap(exportSTEP(result));await writeFile(join(out,key+'.step'),Buffer.from(await step.arrayBuffer()));
 let preview=null;
 const c=D.Cuts.find(c=>c.Accepted&&c.Plane===p.TopPlane&&c.StopPlane===p.HoleStopPlane&&c.Corners?.length===4);
 if(c){
  try{
   const v=c.Corners[0].map((x,i)=>c.StopCorners[0][i]-x);
   const cutter=unwrap(extrude(unwrap(face(wire(c.Corners))),v));
   const q=unwrap(cut(result,cutter));
   if(!isValid(q)||getSolids(q).length!==1)throw Error('standalone pocket preview invalid');
   const m=mesh(q,{tolerance:D.Diagonal*.000025,angularTolerance:.05,cache:false});
   const vertices=Array.from({length:m.vertices.length/3},(_,i)=>Array.from(m.vertices.slice(i*3,i*3+3))),faces=Array.from({length:m.triangles.length/3},(_,i)=>Array.from(m.triangles.slice(i*3,i*3+3)));
   preview=key+'-pocket-preview';
   await writeFile(join(out,preview+'.json'),JSON.stringify({vertices,faces}));
   const step=unwrap(exportSTEP(q));await writeFile(join(out,preview+'.step'),Buffer.from(await step.arrayBuffer()));
  }catch(e){errors.push(String(e));}
 }
 records.push({key,valid:true,mode,triangles:faces.length,preview,errors,operation:p});
}
await writeFile(join(out,'manifest.json'),JSON.stringify(records,null,2));console.log(records.map(r=>({key:r.key,valid:r.valid,mode:r.mode,triangles:r.triangles,errors:r.errors})));

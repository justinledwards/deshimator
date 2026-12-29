// Plate reconstruction from projected top/underside supports, corner and
// rim radii recovered by Go. No original STL used.
import {readFile,writeFile,mkdir} from 'node:fs/promises';import {pathToFileURL} from 'node:url';import {join} from 'node:path';
const {line,wireLoop,loft,edgeFinder,getBounds,getVertices,vertexPosition,fillet,unwrap,isValid,getSolids,mesh,exportSTEP}=await import(process.env.BREPJS_QUICK?pathToFileURL(process.env.BREPJS_QUICK).href:'brepjs/quick');
const D=JSON.parse(await readFile(process.argv[2]||'auto-projected-operations.json','utf8')),out=process.argv[3]||'native-projected-roofs';await mkdir(out,{recursive:true});
const records=[],dot=(a,b)=>a.reduce((s,x,i)=>s+x*b[i],0),valid=s=>isValid(s)&&getSolids(s).length===1;
function wire(p){return unwrap(wireLoop(p.map((x,i)=>line(x,p[(i+1)%p.length]))))}
function boundsError(b,p,q){let e=0;for(let i=0;i<3;i++){const k='xyz'[i];e+=Math.abs(b[k+'Min']-Math.min(p[i],q[i]))+Math.abs(b[k+'Max']-Math.max(p[i],q[i]))}return e}
for(const r of D.RoofPlates||[]){
 if(!r.Valid)continue;const key=String(r.TopPlane);let errors=[];
 try{
  const B=r.BottomCorners,T=r.TopCorners,sharp=unwrap(loft([wire(B),wire(T)],{ruled:true}));const all=edgeFinder().findAll(sharp),corners=[];
  for(let i=0;i<B.length;i++){const [err,e]=all.map(e=>[boundsError(getBounds(e),B[i],T[i]),e]).sort((a,b)=>a[0]-b[0])[0];if(err>D.Diagonal*.0001)throw Error('virtual corner edge missing');corners.push(e);}
  const base=unwrap(fillet(sharp,corners,r.CornerRadius));if(!valid(base))throw Error('corner round invalid');
  const rim=edgeFinder().when(e=>{
   const v=getVertices(e).map(vertexPosition);
   return v.length>0&&(v.every(p=>Math.abs(dot(p,r.TopNormal)-r.TopOffset)<D.Diagonal*.0001)||v.every(p=>Math.abs(dot(p,r.TopNormal)-r.BottomOffset)<D.Diagonal*.0001));
  }).findAll(base);
  let result=null,radius=null;
  for(const q of [r.EdgeRadius,r.EdgeRadius*.99,r.EdgeRadius*1.01]){try{const s=unwrap(fillet(base,rim,q));if(valid(s)){radius=q;result=s;break;}}catch(e){errors.push(String(e))}}
  if(!result)throw Error('native rim invalid');
  const m=mesh(result,{tolerance:D.Diagonal*.00004,angularTolerance:.06,cache:false});const vertices=Array.from({length:m.vertices.length/3},(_,i)=>Array.from(m.vertices.slice(i*3,i*3+3))),faces=Array.from({length:m.triangles.length/3},(_,i)=>Array.from(m.triangles.slice(i*3,i*3+3)));
  await writeFile(join(out,key+'.json'),JSON.stringify({vertices,faces}));const step=unwrap(exportSTEP(result));await writeFile(join(out,key+'.step'),Buffer.from(await step.arrayBuffer()));
  records.push({key,valid:true,triangles:faces.length,rimEdges:rim.length,rimRadius:radius,errors,operation:r});
 }catch(e){records.push({key,valid:false,errors:[...errors,String(e)],operation:r});}
}
await writeFile(join(out,'manifest.json'),JSON.stringify(records,null,2));console.log(records.map(r=>({key:r.key,valid:r.valid,triangles:r.triangles,errors:r.errors,rimEdges:r.rimEdges})));

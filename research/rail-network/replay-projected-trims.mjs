// Native slim additive features from recovered projected profiles. Uses the
// same exact oblique cylinder-plane intersection for curves as the Go
// detector, not a baked contour polygon. Native interpolation is sampled
// from the recovered analytic arc only.
import {readFile,writeFile,mkdir} from 'node:fs/promises';import {pathToFileURL} from 'node:url';import {join} from 'node:path';
const {line,interpolateCurve,wireLoop,face,extrude,cut,unwrap,isValid,getSolids,mesh,exportSTEP}=await import(process.env.BREPJS_QUICK?pathToFileURL(process.env.BREPJS_QUICK).href:'brepjs/quick');
const D=JSON.parse(await readFile(process.argv[2]||'auto-projected-operations.json','utf8')),out=process.argv[3]||'native-projected-trims';await mkdir(out,{recursive:true});
const add=(a,b)=>a.map((x,i)=>x+b[i]),sub=(a,b)=>a.map((x,i)=>x-b[i]),mul=(a,k)=>a.map(x=>x*k),dot=(a,b)=>a.reduce((s,x,i)=>s+x*b[i],0),norm=a=>Math.hypot(...a),unit=a=>mul(a,1/norm(a)),cross=(a,b)=>[a[1]*b[2]-a[2]*b[1],a[2]*b[0]-a[0]*b[2],a[0]*b[1]-a[1]*b[0]];
const tol=D.Diagonal*.000005;
function project(q,d,p){return add(q,mul(d,(p.PlaneOffset-dot(p.PlaneNormal,q))/dot(p.PlaneNormal,d)))}
function arcPoints(r,p){
 const d=unit(r.Axis),a=sub(r.Start,r.Center),u=unit(sub(a,mul(d,dot(a,d)))),v=cross(d,u),n=Math.max(12,Math.ceil(Math.abs(r.SweepRadians)*20));
 const q=Array.from({length:n+1},(_,i)=>{const t=r.SweepRadians*i/n;return project(add(r.Center,mul(add(mul(u,Math.cos(t)),mul(v,Math.sin(t))),r.Radius)),d,p)});
 q[0]=r.Start;q[n]=r.End;return q;
}
function wire(p){
 if(p.CylinderRadius>0&&!p.Corners?.length){
  const d=unit(p.CylinderAxis),u=unit(cross(d,Math.abs(d[0])>.8?[0,1,0]:[1,0,0])),v=cross(d,u);
  const q=Array.from({length:160},(_,i)=>{const t=i*2*Math.PI/160;return project(add(p.CylinderOrigin,mul(add(mul(u,Math.cos(t)),mul(v,Math.sin(t))),p.CylinderRadius)),d,p)});
  return unwrap(wireLoop([unwrap(interpolateCurve(q,{periodic:true,tolerance:tol}))]));
 }
 const corners=p.Corners.map((q,i)=>{const r=(p.Rounds||[]).find(r=>r.CornerIndex===i);return r?{start:r.Start,end:r.End,arc:r}:{start:q,end:q}});
 const e=[];
 for(let i=0;i<corners.length;i++){
  const a=corners[(i+corners.length-1)%corners.length],b=corners[i];
  if(norm(sub(a.end,b.start))>tol)e.push(line(a.end,b.start));
  if(b.arc)e.push(unwrap(interpolateCurve(arcPoints(b.arc,p),{tolerance:tol})));
 }
 return unwrap(wireLoop(e));
}
const records=[];
for(const t of D.Trims||[]){
 if(!t.Valid)continue;const key=String(t.Plane);
 try{
  const outer=unwrap(extrude(unwrap(face(wire(t.OuterProfile))),t.Extrusion));let s=outer;
  if(t.Opening){const voidSolid=unwrap(extrude(unwrap(face(wire(t.Opening))),t.Extrusion));s=unwrap(cut(outer,voidSolid));}
  if(!isValid(s)||getSolids(s).length!==1)throw Error('native trim invalid');
  const m=mesh(s,{tolerance:D.Diagonal*.000025,angularTolerance:.05,cache:false});
  const vertices=Array.from({length:m.vertices.length/3},(_,i)=>Array.from(m.vertices.slice(i*3,i*3+3))),faces=Array.from({length:m.triangles.length/3},(_,i)=>Array.from(m.triangles.slice(i*3,i*3+3)));
  await writeFile(join(out,key+'.json'),JSON.stringify({vertices,faces}));const step=unwrap(exportSTEP(s));await writeFile(join(out,key+'.step'),Buffer.from(await step.arrayBuffer()));
  records.push({key,valid:true,triangles:faces.length,operation:t});
 }catch(e){records.push({key,valid:false,error:String(e),operation:t});}
}
await writeFile(join(out,'manifest.json'),JSON.stringify(records,null,2));console.log(records.map(x=>({key:x.key,valid:x.valid,triangles:x.triangles,error:x.error})));

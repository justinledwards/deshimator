// Recreate positive CAD cut volumes from Go-recovered projected operation
// recipes. No STL or known object identifiers needed during replay.
import {readFile,writeFile,mkdir} from 'node:fs/promises';
import {pathToFileURL} from 'node:url';
import {join} from 'node:path';
const api=await import(process.env.BREPJS_QUICK?pathToFileURL(process.env.BREPJS_QUICK).href:'brepjs/quick');
const {line,threePointArc,wireLoop,face,extrude,loft,intersect,unwrap,isValid,getSolids,mesh,exportSTEP}=api;
const d=JSON.parse(await readFile(process.argv[2]||'auto-projected-operations.json','utf8')),out=process.argv[3]||'native-projected-cuts';
await mkdir(out,{recursive:true});
const add=(a,b)=>a.map((x,i)=>x+b[i]),sub=(a,b)=>a.map((x,i)=>x-b[i]),mul=(a,k)=>a.map(x=>x*k),dot=(a,b)=>a.reduce((s,x,i)=>s+x*b[i],0),norm=a=>Math.hypot(...a),unit=a=>mul(a,1/norm(a)),mean=a=>mul(a.reduce(add,[0,0,0]),1/a.length);
function wire(p){return unwrap(wireLoop(p.map((a,i)=>line(a,p[(i+1)%p.length]))))}
const seen=new Set(),records=[];
for(const c of d.Cuts){
 if(!c.Accepted||c.StopPlane==null||c.Corners?.length!==4||c.StopCorners?.length!==4)continue;
 const key=[c.Plane,c.StopPlane].sort((a,b)=>a-b).join('-');if(seen.has(key))continue;seen.add(key);
 try{
  const start=performance.now(),v=mean(c.StopCorners.map((p,i)=>sub(p,c.Corners[i])));let solid;
  if(!c.Rounds?.length){
   const mismatch=Math.max(...c.StopCorners.map((p,i)=>norm(sub(p,add(c.Corners[i],v)))));
   solid=mismatch<d.Diagonal*1e-5?unwrap(extrude(unwrap(face(wire(c.Corners))),v)):unwrap(loft([wire(c.Corners),wire(c.StopCorners)],{ruled:true}));
  }else{
   if(c.Rounds.length!==4)throw Error('Mixed sharp/rounded profile needs generalized replay');
   // Native cross-section perpendicular to the actual sweep axis.
   // Its intersections with oblique start/stop planes are not circles;
   // make the circular sections in the sweep frame and clip to those faces.
   const axis=unit(v),coords=[...c.Corners,...c.StopCorners].map(p=>dot(p,axis));
   const pad=.03*norm(v),lo=Math.min(...coords)-pad,hi=Math.max(...coords)+pad;
   const project=p=>add(p,mul(axis,lo-dot(p,axis)));
   const rounds=c.Rounds.map(r=>{
    const center=project(r.Center),a=project(r.Start),b=project(r.End);
    const mid=add(center,mul(unit(add(sub(a,center),sub(b,center))),r.Radius));
    return {a,b,mid};
   });
   const e=[];
   for(let i=0;i<4;i++){
    const r=rounds[i],prev=rounds[(i+3)%4];
    e.push(line(prev.b,r.a),threePointArc(r.a,r.mid,r.b));
   }
   const blank=unwrap(extrude(unwrap(face(unwrap(wireLoop(e)))),mul(axis,hi-lo)));
   // Projected intersection quadrilateral gives the actual start/stop
   // supports. Enlarge only the in-plane trim slab, not cutter dimensions.
   const expand=p=>{const c=mean(p);return p.map(q=>add(c,mul(sub(q,c),1.5)))};
   const slab=unwrap(loft([wire(expand(c.Corners)),wire(expand(c.StopCorners))],{ruled:true}));
   solid=unwrap(intersect(blank,slab));
  }
  const valid=isValid(solid)&&getSolids(solid).length===1;
  if(!valid)throw Error('native cut volume invalid');
  const m=mesh(solid,{tolerance:d.Diagonal*0.000025,angularTolerance:.04,cache:false});
  const vertices=Array.from({length:m.vertices.length/3},(_,i)=>Array.from(m.vertices.slice(i*3,i*3+3))),faces=Array.from({length:m.triangles.length/3},(_,i)=>Array.from(m.triangles.slice(i*3,i*3+3)));
  await writeFile(join(out,key+'.json'),JSON.stringify({vertices,faces}));
  const step=unwrap(exportSTEP(solid));await writeFile(join(out,key+'.step'),Buffer.from(await step.arrayBuffer()));
  records.push({key,kind:c.Kind,plane:c.Plane,stopPlane:c.StopPlane,walls:c.Walls,depth:c.Depth,valid:true,triangles:faces.length,ms:performance.now()-start});
 }catch(e){records.push({key,kind:c.Kind,valid:false,error:String(e)});}
}
await writeFile(join(out,'manifest.json'),JSON.stringify(records,null,2));console.log(records);

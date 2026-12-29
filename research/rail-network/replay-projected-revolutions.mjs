// Generic rotational solid replay from recovered meridian profiles.
import {readFile,writeFile,mkdir} from 'node:fs/promises';import {pathToFileURL} from 'node:url';import {join} from 'node:path';
const {line,wireLoop,face,revolve,unwrap,isValid,getSolids,mesh,exportSTEP}=await import(process.env.BREPJS_QUICK?pathToFileURL(process.env.BREPJS_QUICK).href:'brepjs/quick');
const D=JSON.parse(await readFile(process.argv[2]||'auto-projected-operations.json','utf8')),out=process.argv[3]||'native-projected-revolutions';await mkdir(out,{recursive:true});
const cross=(a,b)=>[a[1]*b[2]-a[2]*b[1],a[2]*b[0]-a[0]*b[2],a[0]*b[1]-a[1]*b[0]],unit=a=>a.map(x=>x/Math.hypot(...a));
const R=[];
for(const p of D.Revolved||[]){
 if(!p.Valid)continue;const key=p.CylinderRegions.join('-');
 try{
  const d=unit(p.Axis),u=unit(cross(d,Math.abs(d[0])>.8?[0,1,0]:[1,0,0]));const points=p.Profile.map(([t,r])=>p.Origin.map((x,i)=>x+t*d[i]+r*u[i]));
  const f=unwrap(face(unwrap(wireLoop(points.map((q,i)=>line(q,points[(i+1)%points.length]))))));
  const solid=unwrap(revolve(f,{axis:d,at:p.Origin}));
  if(!isValid(solid)||getSolids(solid).length!==1)throw Error('invalid revolved candidate');
  const m=mesh(solid,{tolerance:D.Diagonal*.000025,angularTolerance:.04,cache:false});
  const vertices=Array.from({length:m.vertices.length/3},(_,i)=>Array.from(m.vertices.slice(i*3,i*3+3))),faces=Array.from({length:m.triangles.length/3},(_,i)=>Array.from(m.triangles.slice(i*3,i*3+3)));
  await writeFile(join(out,key+'.json'),JSON.stringify({vertices,faces}));const step=unwrap(exportSTEP(solid));await writeFile(join(out,key+'.step'),Buffer.from(await step.arrayBuffer()));
  R.push({key,valid:true,triangles:faces.length,operation:p});
 }catch(e){R.push({key,valid:false,error:String(e)});}
}
await writeFile(join(out,'manifest.json'),JSON.stringify(R,null,2));console.log(R.map(r=>({key:r.key,valid:r.valid,triangles:r.triangles,error:r.error})));

// Axial stack: meridian of native lines/arcs, then blind axial bore.
import {readFile,writeFile,mkdir} from 'node:fs/promises';import {pathToFileURL} from 'node:url';import {join} from 'node:path';
const {line,threePointArc,wireLoop,face,revolve,cylinder,cut,unwrap,isValid,getSolids,mesh,exportSTEP}=await import(process.env.BREPJS_QUICK?pathToFileURL(process.env.BREPJS_QUICK).href:'brepjs/quick');
const D=JSON.parse(await readFile(process.argv[2]||'auto-projected-operations.json','utf8')),out=process.argv[3]||'native-projected-stacks';await mkdir(out,{recursive:true});
const cross=(a,b)=>[a[1]*b[2]-a[2]*b[1],a[2]*b[0]-a[0]*b[2],a[0]*b[1]-a[1]*b[0]],unit=a=>a.map(x=>x/Math.hypot(...a)),add=(a,b)=>a.map((x,i)=>x+b[i]),mul=(a,k)=>a.map(x=>x*k);
const records=[];
for(const p of D.AxialStacks||[]){
 if(!p.Valid)continue;const key=p.Regions.join('-');
 try{
  const d=unit(p.Axis),u=unit(cross(d,Math.abs(d[0])>.8?[0,1,0]:[1,0,0])),world=([t,r])=>add(p.Origin,add(mul(d,t),mul(u,r)));
  const e=[line(world([p.Base,0]),world(p.Segments[0].Start))];
  for(const s of p.Segments){e.push(s.Kind==='arc'?threePointArc(world(s.Start),world(s.Mid),world(s.End)):line(world(s.Start),world(s.End)));}
  const end=p.Segments.at(-1).End;e.push(line(world(end),world([p.Top,0])),line(world([p.Top,0]),world([p.Base,0])));
  const blank=unwrap(revolve(unwrap(face(unwrap(wireLoop(e)))),{axis:d,at:p.Origin}));
  const bore=cylinder(p.BoreRadius,p.BoreMax-p.BoreMin+D.Diagonal*.002,{axis:d,at:world([p.BoreMin,0])});const solid=unwrap(cut(blank,bore));
  if(!isValid(solid)||getSolids(solid).length!==1)throw Error('native stack invalid');
  const m=mesh(solid,{tolerance:D.Diagonal*.000025,angularTolerance:.04,cache:false});
  const vertices=Array.from({length:m.vertices.length/3},(_,i)=>Array.from(m.vertices.slice(i*3,i*3+3))),faces=Array.from({length:m.triangles.length/3},(_,i)=>Array.from(m.triangles.slice(i*3,i*3+3)));
  await writeFile(join(out,key+'.json'),JSON.stringify({vertices,faces}));const step=unwrap(exportSTEP(solid));await writeFile(join(out,key+'.step'),Buffer.from(await step.arrayBuffer()));
  records.push({key,valid:true,triangles:faces.length,operation:p});
 }catch(e){records.push({key,valid:false,error:String(e)});}
}
await writeFile(join(out,'manifest.json'),JSON.stringify(records,null,2));console.log(records.map(x=>({key:x.key,valid:x.valid,triangles:x.triangles,error:x.error})));

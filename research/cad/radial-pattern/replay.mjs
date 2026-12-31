import {readFile,writeFile} from 'node:fs/promises';
import {pathToFileURL} from 'node:url';
const api=await import(pathToFileURL(process.env.BREPJS_QUICK).href);
const {line,wireLoop,face,revolve,interpolateCurve,loft,cut,unwrap,isValid,getSolids,mesh,exportSTEP}=api;
const R=JSON.parse(await readFile(process.argv[2],'utf8')), out=process.argv[3];
const {axis,basisU:u,basisV:v,axisOrigin:o}=R;
const unit=R.featureScale??1;
const point=(x,y,z)=>o.map((a,i)=>a+x*u[i]+y*v[i]+z*axis[i]);
const p=R.profile.map(([r,z])=>point(r,0,z));
const wire=unwrap(wireLoop(p.map((a,i)=>line(a,p[(i+1)%p.length]))));
let s=unwrap(revolve(unwrap(face(wire)),{axis,at:o}));
const valid=s=>isValid(s)&&getSolids(s).length===1;
if(!valid(s))throw Error('revolved profile invalid');
async function save(shape,name){
 const m=mesh(shape,{tolerance:.008*unit,angularTolerance:.08,cache:false});
 const vertices=Array.from({length:m.vertices.length/3},(_,i)=>Array.from(m.vertices.slice(i*3,i*3+3))),faces=Array.from({length:m.triangles.length/3},(_,i)=>Array.from(m.triangles.slice(i*3,i*3+3)));
 await writeFile(out+'/'+name+'.json',JSON.stringify({vertices,faces,groups:m.faceGroups}));
 const b=unwrap(exportSTEP(shape));await writeFile(out+'/'+name+'.step',Buffer.from(await b.arrayBuffer()));
 console.log(name,'valid',valid(shape),'triangles',faces.length);
}
await save(s,'revolved');
for(const q of R.pockets){
 for(let k=0;k<q.repeat;k++){
  const a=k*2*Math.PI/q.repeat,c=Math.cos(a),sn=Math.sin(a);
  // One loft template, rotated in the measured common frame.
  const sections=q.sections.filter((x,j)=>j===0||j===q.sections.length-1||j%2===0);
  const w=sections.map(sec=>unwrap(wireLoop([unwrap(interpolateCurve(sec.xy.filter((_,i)=>i%3===0).map(([x,y])=>point(x*c-y*sn,x*sn+y*c,q.axial+q.sign*sec.depth)),{periodic:true,tolerance:0.001*unit}))])));
  const tool=unwrap(loft(w,{ruled:false,tolerance:.0001*unit}));
  if(!valid(tool))throw Error('pocket loft invalid '+q.end+' '+k);
  const next=unwrap(cut(s,tool,{simplify:true,fuzzyValue:.0001*unit}));
  if(!valid(next))throw Error('pocket cut invalid '+q.end+' '+k);
  s=next; console.log('cut',q.end,k,'ok');
 }
}
await save(s,'patterned');

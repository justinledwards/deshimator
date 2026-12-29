// Native CAD replay, no mesh data and no Benchy-specific coordinates.
import {readFile,writeFile} from 'node:fs/promises';
import {pathToFileURL} from 'node:url';
const {line,threePointArc,wireLoop,face,extrude,unwrap,isValid,getSolids,mesh,exportSTEP}=await import(process.env.BREPJS_QUICK?pathToFileURL(process.env.BREPJS_QUICK).href:'brepjs/quick');
const D=JSON.parse(await readFile(process.argv[2]||'automatic-deck-recipe.json','utf8'));
const out=process.argv[3]||'brepjs-auto-deck';
const [x0,y0,z0]=D.supportBounds.lower,[x1,y1]=D.supportBounds.upper;
const world=([x,z])=>D.longitudinal.map((v,i)=>v*x+D.cross[i]*y0+D.up[i]*z);
const [first,last]=[D.planes[0],D.planes.at(-1)];
const a=[x0,first.slope*x0+first.intercept],b=[x1,last.slope*x1+last.intercept];
const start=performance.now();let edges=[],p=a;
for(const q of D.arcs){
 edges.push(line(world(p),world(q.tangentStart)));
 const u=q.tangentStart.map((x,i)=>(x-q.center[i])/q.radius),v=q.tangentEnd.map((x,i)=>(x-q.center[i])/q.radius);
 const w=u.map((x,i)=>x+v[i]),l=Math.hypot(...w),m=q.center.map((x,i)=>x+q.radius*w[i]/l);
 edges.push(threePointArc(world(q.tangentStart),world(m),world(q.tangentEnd)));
 p=q.tangentEnd;
}
edges.push(line(world(p),world(b)),line(world(b),world([x1,z0])),line(world([x1,z0]),world([x0,z0])),line(world([x0,z0]),world(a)));
const solid=unwrap(extrude(unwrap(face(unwrap(wireLoop(edges)))),D.cross.map(x=>x*(y1-y0))));
const valid=isValid(solid),solids=getSolids(solid).length;
console.log('native deck support valid',valid,'solids',solids,'build ms',performance.now()-start);
if(!valid||solids!==1)throw Error('invalid deck support');
const m=mesh(solid,{tolerance:.002,angularTolerance:.04,cache:false});
const vertices=Array.from({length:m.vertices.length/3},(_,i)=>Array.from(m.vertices.slice(i*3,i*3+3)));
const faces=Array.from({length:m.triangles.length/3},(_,i)=>Array.from(m.triangles.slice(i*3,i*3+3)));
await writeFile(out+'.json',JSON.stringify({vertices,faces}));
const step=unwrap(exportSTEP(solid));await writeFile(out+'.step',Buffer.from(await step.arrayBuffer()));console.log('triangles',faces.length);

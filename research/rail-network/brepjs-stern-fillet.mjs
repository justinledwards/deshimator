import { readFile, writeFile } from 'node:fs/promises';
import { pathToFileURL } from 'node:url';
const api = await import(process.env.BREPJS_QUICK ? pathToFileURL(process.env.BREPJS_QUICK).href : 'brepjs/quick');
const {line,wireLoop,loft,unwrap,edgeFinder,getBounds,fillet,isValid,getSolids,mesh,exportSTEP}=api;
const D=JSON.parse(await readFile('stern-corner-fit.json','utf8'));
const polynomial=(c,x)=>c.reduceRight((a,b)=>a*x+b,0);
const rear=z=>polynomial([...D.rear].reverse(),z);
const side=(x,z)=>polynomial(D.side.slice(0,4),z/8)+(x+20)/5*polynomial(D.side.slice(4,8),z/8);
const zs=Array.from({length:9},(_,i)=>i*8.1/8);
const sections=zs.map(z=>{
  const x=rear(z),xf=-15.5, y=side(x,z),yf=side(xf,z);
  const points=[[x,-y,z],[xf,-yf,z],[xf,yf,z],[x,y,z]];
  return unwrap(wireLoop(points.map((p,i)=>line(p,points[(i+1)%4]))));
});
const t=performance.now();
const parent=unwrap(loft(sections,{ruled:false}));
console.log('parent',isValid(parent),getSolids(parent).length,'elapsed',performance.now()-t);
const edges=edgeFinder().when(e=>{const b=getBounds(e);return b.xMax<-24 && b.zMax-b.zMin>7.9;}).findAll(parent);
console.log('selected edges',edges.map(e=>getBounds(e)));
if(edges.length!==2)throw new Error('Wrong rear edge count');
const t1=performance.now();
const rounded=unwrap(fillet(parent,edges,2));
console.log('fillet',isValid(rounded),getSolids(rounded).length,'elapsed',performance.now()-t1);
if(!isValid(rounded)||getSolids(rounded).length!==1)throw new Error('invalid fillet');
for(const [name,tolerance,angularTolerance] of [['coarse',.05,.25],['fine',.005,.05],['very-fine',.001,.025]]){
 const m=mesh(rounded,{tolerance,angularTolerance,cache:false});
 const vertices=Array.from({length:m.vertices.length/3},(_,i)=>Array.from(m.vertices.slice(i*3,i*3+3)));
 const faces=Array.from({length:m.triangles.length/3},(_,i)=>Array.from(m.triangles.slice(i*3,i*3+3)));
 await writeFile('brepjs-stern-'+name+'.json',JSON.stringify({vertices,faces,tolerance,angularTolerance}));
 console.log(name,faces.length,'triangles',vertices.length,'vertices');
}
const step=unwrap(exportSTEP(rounded));await writeFile('brepjs-stern-fillet.step',Buffer.from(await step.arrayBuffer()));

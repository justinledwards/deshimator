import { readFile, writeFile } from 'node:fs/promises';
import { pathToFileURL } from 'node:url';
const api = await import(process.env.BREPJS_QUICK ? pathToFileURL(process.env.BREPJS_QUICK).href : 'brepjs/quick');
const {line,wireLoop,loft,unwrap,edgeFinder,getBounds,fillet,isValid,getSolids,mesh,exportSTEP,shell,faceFinder}=api;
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

const topFaces=faceFinder().when(f=>{const b=getBounds(f);return Math.abs(b.zMin-8.1)<1e-5&&Math.abs(b.zMax-8.1)<1e-5;}).findAll(rounded);
console.log('top faces',topFaces.length);
for (const t of [1.95,1.9999801255880847,2.0,2.05]){
 const start=performance.now();
 try {
  const h=unwrap(shell(rounded,topFaces,t,.001));
  const m=mesh(h,{tolerance:.005,angularTolerance:.05,cache:false});
  console.log('shell',t,isValid(h),getSolids(h).length,'ms',performance.now()-start,'tris',m.triangles.length/3);
  if(t>1.99&&t<2){const vertices=Array.from({length:m.vertices.length/3},(_,i)=>Array.from(m.vertices.slice(i*3,i*3+3)));const faces=Array.from({length:m.triangles.length/3},(_,i)=>Array.from(m.triangles.slice(i*3,i*3+3)));await writeFile('brepjs-stern-shell.json',JSON.stringify({vertices,faces}));}
 }catch(e){console.log('shell failed',t,String(e));}
}

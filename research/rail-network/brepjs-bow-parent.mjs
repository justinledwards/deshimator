import { readFile, writeFile } from 'node:fs/promises';
import { pathToFileURL } from 'node:url';
const api=await import(process.env.BREPJS_QUICK?pathToFileURL(process.env.BREPJS_QUICK).href:'brepjs/quick');
const {surfaceFromGrid,unwrap,rotate,translate,isValid,getFaces,mesh,exportSTEP}=api;
const D=JSON.parse(await readFile('bow-join-parent-fits.json','utf8')).find(r=>r.kind==='world'&&r.dx===5&&r.dz===8);
function cheb(x,n){const q=[1,x];for(let i=2;i<=n;i++)q.push(2*x*q[i-1]-q[i-2]);return q}
function parent(x,z){const X=cheb((x-10.5)/6.5,D.dx),Z=cheb((z-10)/10,D.dz);let y=0;for(let i=0;i<=D.dx;i++)for(let j=0;j<=D.dz;j++)y+=D.coeff[i*(D.dz+1)+j]*X[i]*Z[j];return y}
for(const [nx,nz] of [[9,13],[13,19],[21,29]]){
  // Interpolation points produced from the 54 fitted coefficients, not the
  // source mesh or a baked array of offsets. The native face is untrimmed.
  const t=performance.now();
  const grid=Array.from({length:nz},(_,r)=>Array.from({length:nx},(_,c)=>-parent(4+13*c/(nx-1),20*r/(nz-1))));
  const f=translate(rotate(unwrap(surfaceFromGrid(grid,{width:13,depth:20})),90,{axis:[1,0,0]}),[4,0,0]);
  const faces=getFaces(f).length;console.log('grid',nx,nz,'valid',isValid(f),'native faces',faces,'ms',performance.now()-t);
  if(!isValid(f)||faces!==1)continue;
  const m=mesh(f,{tolerance:.002,angularTolerance:.05,cache:false});
  const vertices=Array.from({length:m.vertices.length/3},(_,i)=>Array.from(m.vertices.slice(i*3,i*3+3)));
  const ff=Array.from({length:m.triangles.length/3},(_,i)=>Array.from(m.triangles.slice(i*3,i*3+3)));
  await writeFile(`brepjs-bow-parent-${nx}x${nz}.json`,JSON.stringify({vertices,faces:ff,nx,nz}));
  const step=unwrap(exportSTEP(f));await writeFile(`brepjs-bow-parent-${nx}x${nz}.step`,Buffer.from(await step.arrayBuffer()));
  console.log('tris',ff.length);
}

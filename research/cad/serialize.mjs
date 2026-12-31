// Compact an already shared-boundary triangulation before float32 STL.
// No Boolean solids or coordinate weld here. Audit actual bytes separately.
import {readFile,writeFile} from 'node:fs/promises';
import {pathToFileURL} from 'node:url';
const init=(await import(process.env.MANIFOLD_MODULE?pathToFileURL(process.env.MANIFOLD_MODULE).href:'manifold-3d')).default;
const M=await init();M.setup();
const [src,out,tol]=process.argv.slice(2), {vertices,faces,groups}=JSON.parse(await readFile(src,'utf8'));
// The BRep mesher indexes each face independently. Share only identical
// positions on analytic interfaces, never weld by distance.
if(groups){
  const ids=new Map()
  const map=vertices.map((x,i)=>{
   const key=x.join(',')
   if(!ids.has(key))ids.set(key,i)
   return ids.get(key)
  })
  for(const f of faces)for(let i=0;i<3;i++)f[i]=map[f[i]]
}
const input=new M.Mesh64({numProp:3,vertProperties:new Float64Array(vertices.flat()),triVerts:new Uint32Array(faces.flat())});
let q=new M.Manifold(input);
function check(s){if(s.status()!=='NoError'||s.decompose().length!==1||s.volume()<=0)throw Error('invalid tessellated workpiece '+s.status())}
check(q);
const s=q.asOriginal().simplify(Number(tol));
check(s);
const m=s.getMesh64(),v=m.vertProperties,t=m.triVerts,n=t.length/3;
const b=Buffer.alloc(84+50*n);
b.write('Editable measured CAD research | independently validate exported coordinates');
b.writeUInt32LE(n,80);
for(let i=0;i<n;i++){
 const p=[0,1,2].map(j=>[0,1,2].map(k=>Math.fround(v[t[3*i+j]*m.numProp+k])));
 const [a,d,e]=p, u=d.map((x,k)=>x-a[k]),w=e.map((x,k)=>x-a[k]);
 const normal=[0,1,2].map(k=>u[(k+1)%3]*w[(k+2)%3]-u[(k+2)%3]*w[(k+1)%3]);
 const mag=Math.hypot(...normal);
 if(!mag)throw Error('collapsed float32 triangle');
 [...normal.map(x=>x/mag),...p.flat()].forEach((x,k)=>b.writeFloatLE(x,84+50*i+4*k))
}
await writeFile(out,b);
console.log({input:q.numTri(),output:n,volume:s.volume(),tolerance:Number(tol)});

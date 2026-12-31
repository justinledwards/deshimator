// Exact tensor product support, trimmed with a prism through its UV boundary.
// A face is intentionally not capped or reported as a valid solid.
import {readFile,writeFile,mkdir} from 'node:fs/promises';
import {pathToFileURL} from 'node:url';
import {join} from 'node:path';
const api=await import(process.env.BREPJS_QUICK?pathToFileURL(process.env.BREPJS_QUICK).href:'brepjs/quick');
const {unwrap,nurbsSurface,isValid,exportSTEP,importSTEP,intersect,face,extrude,line,wireLoop,getFaces,getWires,mesh}=api;
const [path,out]=process.argv.slice(2);
const recipe=JSON.parse(await readFile(path,'utf8'));
const parents=recipe.shellStudy.parents;
await mkdir(out,{recursive:true});
const add=(a,b)=>a.map((q,i)=>q+b[i]),sub=(a,b)=>a.map((q,i)=>q-b[i]),mul=(a,s)=>a.map(x=>x*s),dot=(a,b)=>a.reduce((s,x,i)=>s+x*b[i],0);
async function build(parent,index){
 const {Patch:{Control:p,Loops:loops},Normal:n,Size:size}=parent;
 const m=p.length;const support=unwrap(nurbsSurface({degreeU:m-1,degreeV:m-1,poles:p,knotsU:[0,1],knotsV:[0,1],multiplicitiesU:[m,m],multiplicitiesV:[m,m]}));
 if(!isValid(support))throw Error('invalid NURBS support');
 const file=join(out,'patch-'+index+'.step');
 const o=p[0][0],u=sub(p[m-1][0],o),v=sub(p[0][m-1],o);
 const height=p.flat().map(x=>dot(sub(x,o),n));
 const lo=Math.min(...height)-size*.1,hi=Math.max(...height)+size*.1;
 function project([x,y]){
  const d=add(mul(u,x),mul(v,y));
  return add(o,add(d,mul(n,lo-dot(d,n))));
 }
 const wires=loops.map(loop=>{
   const q=loop.map(project);
   return unwrap(wireLoop(q.map((a,i)=>line(a,q[(i+1)%q.length]))));
 });
 const tool=unwrap(extrude(unwrap(face(wires[0],wires.slice(1))),mul(n,hi-lo)));
 if(!isValid(tool))throw Error('invalid trim tool');
 const candidate=unwrap(intersect(support,tool));
 const check=q=>isValid(q)&&getFaces(q).length===1&&getWires(q).length===loops.length;
 if(!check(candidate))throw Error('unverified trimmed sheet');
 const body=unwrap(exportSTEP(candidate));
 await writeFile(file,Buffer.from(await body.arrayBuffer()));
 const imported=unwrap(await importSTEP(new Blob([await readFile(file)])));
 if(!check(imported))throw Error('STEP trim count or validity changed');
 const tess=mesh(imported,{tolerance:size*.000065,angularTolerance:.025,cache:false});
 if(!tess.triangles.length)throw Error('empty trimmed face mesh');
 await writeFile(join(out,'patch-'+index+'.json'),JSON.stringify({vertices:Array.from(tess.vertices),faces:Array.from(tess.triangles)}));
 return {index,verifiedFace:true,degree:m-1,wires:loops.length};
}
let rows=[];
for(const [i,parent] of parents.entries()){
 try{rows.push(await build(parent,i))}
 catch(err){rows.push({index:i,verifiedFace:false,reason:String(err).slice(0,320)})}
 console.log(rows.at(-1))
}
await writeFile(join(out,'faces.json'),JSON.stringify(rows,null,2)+'\n');

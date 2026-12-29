// Native cabin-core replay from discovered geometric supports. Generates
// the unroofed structural host, trims to native deck, subtracts the
// stepped cavity and identified wall openings. Not yet the roof or lips.
import {readFile,writeFile,mkdir} from 'node:fs/promises';
import {pathToFileURL} from 'node:url';import {join} from 'node:path';
const {line,threePointArc,wireLoop,face,extrude,cylinder,loft,edgeFinder,getBounds,fillet,cut,simplify,unwrap,isValid,getSolids,mesh,exportSTEP,importSTEP}=await import(process.env.BREPJS_QUICK?pathToFileURL(process.env.BREPJS_QUICK).href:'brepjs/quick');
const D=JSON.parse(await readFile(process.argv[2]||'auto-projected-operations.json','utf8')),out=process.argv[3]||'native-projected-enclosures';await mkdir(out,{recursive:true});
const add=(a,b)=>a.map((x,i)=>x+b[i]),sub=(a,b)=>a.map((x,i)=>x-b[i]),mul=(a,k)=>a.map(x=>x*k),dot=(a,b)=>a.reduce((s,x,i)=>s+x*b[i],0),norm=a=>Math.hypot(...a),unit=a=>mul(a,1/norm(a)),mid=(a,b)=>mul(add(a,b),.5),cross=(a,b)=>[a[1]*b[2]-a[2]*b[1],a[2]*b[0]-a[0]*b[2],a[0]*b[1]-a[1]*b[0]];
function valid(s){return isValid(s)&&getSolids(s).length===1}
function wire(p){return unwrap(wireLoop(p.map((x,i)=>line(x,p[(i+1)%p.length]))))}
const readStep=async path=>unwrap(await importSTEP(new Blob([await readFile(path)])));
function boundsError(b,p,q){let e=0;for(let i=0;i<3;i++){let k='xyz'[i];e+=Math.abs(b[k+'Min']-Math.min(p[i],q[i]))+Math.abs(b[k+'Max']-Math.max(p[i],q[i]))}return e}
function openCutter(c){
 const d=unit(c.Arch.Axis);
 const all=[c.BaseStart,c.BaseEnd,c.OppositeBaseStart,c.OppositeBaseEnd,c.Arch.Start,c.Arch.End,c.Arch.Center];
 const shift=dot(sub(c.OppositeBaseStart,c.BaseStart),d);
 const z=all.map(p=>dot(p,d));z.push(dot(c.Arch.Center,d)+shift,dot(c.Arch.Start,d)+shift,dot(c.Arch.End,d)+shift);
 const pad=D.Diagonal*.005,lo=Math.min(...z)-pad,hi=Math.max(...z)+pad;
 const project=p=>add(p,mul(d,lo-dot(p,d)));
 const a=project(c.Arch.Start),b=project(c.Arch.End),o=project(c.Arch.Center),u=unit(sub(a,o)),v=cross(d,u),theta=c.Arch.SweepRadians/2;
 const m=add(o,mul(add(mul(u,Math.cos(theta)),mul(v,Math.sin(theta))),c.Arch.Radius));
 const p0=project(c.BaseStart),p1=project(c.BaseEnd),down=unit(sub(mid(p0,p1),o));
 const q0=add(p0,mul(down,pad)),q1=add(p1,mul(down,pad));
 const f=unwrap(face(unwrap(wireLoop([line(q0,p0),line(p0,a),threePointArc(a,m,b),line(b,p1),line(p1,q1),line(q1,q0)]))));
 return unwrap(extrude(f,mul(d,hi-lo)));
}
function boreCutter(c){const a=c.CylinderStart,b=c.CylinderEnd,d=unit(sub(b,a)),pad=D.Diagonal*.004;return cylinder(c.CylinderRadius,norm(sub(b,a))+2*pad,{at:sub(a,mul(d,pad)),axis:d})}
const records=[];
for(const c of D.Enclosures||[]){
 if(!c.Valid)continue;const key=String(c.CeilingPlane),steps=[];
 try{
  let core=unwrap(loft([wire(c.BaseCorners),wire(c.TopCorners)],{ruled:true}));if(!valid(core))throw Error('invalid projected core');steps.push('projected four-wall core');
  const edges=edgeFinder().findAll(core),rounds=[];
  for(let i=0;i<c.OuterPlaneGroups.length;i++){
   const a=c.OuterPlaneGroups[i],b=c.OuterPlaneGroups[(i+1)%c.OuterPlaneGroups.length],rr=c.Rounds.find(f=>(a.includes(f.Parents[0])&&b.includes(f.Parents[1]))||(a.includes(f.Parents[1])&&b.includes(f.Parents[0])));
   if(!rr)continue;const best=edges.map(e=>[boundsError(getBounds(e),c.BaseCorners[i],c.TopCorners[i]),e]).sort((a,b)=>a[0]-b[0])[0];
   if(best[0]<D.Diagonal*.0001)rounds.push({edge:best[1],radius:rr.Radius});
  }
  if(rounds.length){core=unwrap(fillet(core,rounds.map(x=>x.edge),rounds.reduce((s,x)=>s+x.radius,0)/rounds.length));if(!valid(core))throw Error('invalid host rounding');steps.push('outer projected rolling fillets '+rounds.length);}
  const deck=await readStep('brepjs-auto-deck.step');core=unwrap(cut(core,deck));if(!valid(core))throw Error('invalid deck-trim host');steps.push('trim lower host by deck');
  const cavity=await readStep('native-projected-cavities/'+key+'.step');core=unwrap(cut(core,cavity));if(!valid(core))throw Error('invalid cavity subtraction');steps.push('stepped cavity');
  const wallSet=new Set([...c.InnerWalls,...c.OuterPlaneGroups.flat()]);const used=new Set();
  for(const q of D.Cuts){
   if(!q.Accepted||q.StopPlane==null||(!wallSet.has(q.Plane)&&!wallSet.has(q.StopPlane)))continue;
   if(!q.Kind.includes('through_cut'))continue;const pair=[q.Plane,q.StopPlane].sort((a,b)=>a-b).join('-');if(used.has(pair))continue;used.add(pair);
   const cutter=q.CylinderRadius>0?boreCutter(q):await readStep('native-projected-cuts/'+pair+'.step');
   const next=unwrap(cut(core,cutter));if(!valid(next))throw Error('invalid opening '+pair);core=next;steps.push('wall through cut '+pair);
  }
  for(const q of D.OpenCuts||[]){
   if(!q.Valid||(!wallSet.has(q.Plane)&&!wallSet.has(q.OppositePlane)))continue;
   const pair=[q.Plane,q.OppositePlane].sort((a,b)=>a-b).join('-');if(used.has(pair))continue;used.add(pair);
   const next=unwrap(cut(core,openCutter(q)));if(!valid(next))throw Error('invalid open arch '+pair);core=next;steps.push('open arch '+pair);
  }
  core=unwrap(simplify(core));if(!valid(core))throw Error('invalid final core');
  const m=mesh(core,{tolerance:D.Diagonal*.000025,angularTolerance:.05,cache:false});
  const vertices=Array.from({length:m.vertices.length/3},(_,i)=>Array.from(m.vertices.slice(i*3,i*3+3))),faces=Array.from({length:m.triangles.length/3},(_,i)=>Array.from(m.triangles.slice(i*3,i*3+3)));
  await writeFile(join(out,key+'.json'),JSON.stringify({vertices,faces}));const step=unwrap(exportSTEP(core));await writeFile(join(out,key+'.step'),Buffer.from(await step.arrayBuffer()));
  records.push({key,valid:true,triangles:faces.length,steps,operation:c});
 }catch(e){records.push({key,valid:false,error:String(e),steps});}
}
await writeFile(join(out,'manifest.json'),JSON.stringify(records,null,2));console.log(records.map(r=>({key:r.key,valid:r.valid,triangles:r.triangles,steps:r.steps,error:r.error})));

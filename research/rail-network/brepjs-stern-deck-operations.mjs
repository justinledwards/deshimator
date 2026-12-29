// Native proof of operation order on the recovered stern parent, not a
// full Benchy solid. Deck height and shell thickness come from automatic
// discovery. Front closure and upper planar cut are test-piece boundaries.
import {readFile,writeFile} from 'node:fs/promises';
import {pathToFileURL} from 'node:url';
const api=await import(process.env.BREPJS_QUICK?pathToFileURL(process.env.BREPJS_QUICK).href:'brepjs/quick');
const {line,threePointArc,wireLoop,face,extrude,loft,unwrap,edgeFinder,faceFinder,getBounds,fillet,shell,intersect,cut,fuseAll,simplify,isValid,getSolids,mesh,exportSTEP}=api;
const D=JSON.parse(await readFile('stern-corner-fit.json','utf8')),K=JSON.parse(await readFile('automatic-deck-recipe.json','utf8')),G=JSON.parse(await readFile('discovered-shell-operations.json','utf8')),F=JSON.parse(await readFile('wall-deck-radius-recipe.json','utf8'));
const poly=(c,x)=>c.reduceRight((a,b)=>a*x+b,0);
const rear=z=>poly([...D.rear].reverse(),z),side=(x,z)=>poly(D.side.slice(0,4),z/8)+(x+20)/5*poly(D.side.slice(4,8),z/8);
const thickness=G.shellCandidates[0].thickness;
const deckZ=K.planes[0].intercept;const H=deckZ+1.35*thickness,xf=-15.5;
const zs=Array.from({length:11},(_,i)=>i*H/10);
const wires=zs.map(z=>{const x=rear(z),y=side(x,z),yf=side(xf,z),p=[[x,-y,z],[xf,-yf,z],[xf,yf,z],[x,y,z]];return unwrap(wireLoop(p.map((v,i)=>line(v,p[(i+1)%4]))))});
const parent=unwrap(loft(wires,{ruled:false}));
const topFaces=faceFinder().when(f=>{const b=getBounds(f);return Math.abs(b.zMin-H)<1e-5&&Math.abs(b.zMax-H)<1e-5}).findAll(parent);
const start=performance.now();const hollow=unwrap(shell(parent,topFaces,thickness,.001));console.log('shell sharp parent',isValid(hollow),getSolids(hollow).length,performance.now()-start);
const [x0,y0,z0]=K.supportBounds.lower,[x1,y1]=K.supportBounds.upper;const world=([x,z])=>K.longitudinal.map((v,i)=>v*x+K.cross[i]*y0+K.up[i]*z);
const first=K.planes[0],last=K.planes.at(-1);const a=[x0,first.slope*x0+first.intercept],b=[x1,last.slope*x1+last.intercept];let e=[],p=a;
for(const q of K.arcs){e.push(line(world(p),world(q.tangentStart)));const u=q.tangentStart.map((x,i)=>(x-q.center[i])/q.radius),v=q.tangentEnd.map((x,i)=>(x-q.center[i])/q.radius);const w=u.map((x,i)=>x+v[i]),l=Math.hypot(...w),m=q.center.map((x,i)=>x+q.radius*w[i]/l);e.push(threePointArc(world(q.tangentStart),world(m),world(q.tangentEnd)));p=q.tangentEnd;}
e.push(line(world(p),world(b)),line(world(b),world([x1,z0])),line(world([x1,z0]),world([x0,z0])),line(world([x0,z0]),world(a)));
const deckSupport=unwrap(extrude(unwrap(face(unwrap(wireLoop(e)))),K.cross.map(x=>x*(y1-y0))));
// Recover the void as a solid cutter, trim its bottom to the native deck
// support, then round the convex cutter edges before subtracting. This
// avoids a difficult concave fillet in the final solid and follows the
// same construction geometry as a cut-to-existing-face operation.
const voidSolid=unwrap(cut(parent,hollow));
const stoppedVoid=unwrap(simplify(unwrap(cut(voidSolid,deckSupport))));
console.log('void stops at deck',isValid(stoppedVoid),getSolids(stoppedVoid).length);
const floorEdges=edgeFinder().when(e=>{const b=getBounds(e);return Math.abs(b.zMin-deckZ)<.003&&Math.abs(b.zMax-deckZ)<.003}).findAll(stoppedVoid);
console.log('cutter floor edge count',floorEdges.length,floorEdges.map(e=>getBounds(e)));
let roundedVoid=null,which=null;
const selections=[floorEdges.filter(e=>getBounds(e).xMax-getBounds(e).xMin>1||getBounds(e).xMin<-24),floorEdges.filter(e=>getBounds(e).xMax-getBounds(e).xMin>1),...floorEdges.map(e=>[e])];
for(const selection of selections){
 if(!selection.length)continue;
 for(const radius of [F.radius,F.radius*.98,F.radius*.9]){
  try{const candidate=unwrap(fillet(stoppedVoid,selection,radius));const valid=isValid(candidate)&&getSolids(candidate).length===1;console.log('rounded cutter candidate',selection.length,radius,valid);if(valid){roundedVoid=candidate;which={edges:selection.length,radius};break;}}
  catch(e){console.log('candidate rejected',selection.length,radius,String(e));}
 }
 if(roundedVoid)break;
}
if(!roundedVoid)throw Error('no valid rounded cavity');
console.log('selected cavity round',which);
const ext=edgeFinder().when(e=>{const b=getBounds(e);return b.xMax<-24&&b.zMax-b.zMin>H*.8}).findAll(parent);
const exteriorRadius=D.rows.map(r=>r.radius).sort((a,b)=>a-b)[Math.floor(D.rows.length/2)];
const roundedParent=unwrap(fillet(parent,ext,exteriorRadius));
const result=unwrap(simplify(unwrap(cut(roundedParent,roundedVoid))));
console.log('rounded cavity subtraction',isValid(result),getSolids(result).length);
if(!isValid(result)||getSolids(result).length!==1)throw Error('invalid final solid');
const m=mesh(result,{tolerance:.004,angularTolerance:.05,cache:false});
const vertices=Array.from({length:m.vertices.length/3},(_,i)=>Array.from(m.vertices.slice(i*3,i*3+3)));const faces=Array.from({length:m.triangles.length/3},(_,i)=>Array.from(m.triangles.slice(i*3,i*3+3)));
await writeFile('brepjs-stern-deck-operations.json',JSON.stringify({vertices,faces}));
const step=unwrap(exportSTEP(result));await writeFile('brepjs-stern-deck-operations.step',Buffer.from(await step.arrayBuffer()));console.log('tris',faces.length);

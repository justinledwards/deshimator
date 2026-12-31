// Source-free editable construction-graph interpreter. Geometry is built
// once in memory. STEP is optional; it is never required as an intermediate.
import {readFile,writeFile,mkdir} from 'node:fs/promises';
import {pathToFileURL} from 'node:url';import {join} from 'node:path';
const api=await import(process.env.BREPJS_QUICK?pathToFileURL(process.env.BREPJS_QUICK).href:'brepjs/quick');
const {line,threePointArc,interpolateCurve,wireLoop,face,extrude,cylinder,revolve,loft,edgeFinder,getBounds,getVertices,vertexPosition,fillet,cut,cutAll,fuse,fuseAll,simplify,translate,unwrap,isValid,getSolids,mesh,exportSTEP}=api;
const R=JSON.parse(await readFile(process.argv[2]||'native-construction-recipe.json','utf8'));const out=process.argv[3]||'construction-replay';const wantStep=process.argv.includes('--step');await mkdir(out,{recursive:true});
if(R.outputs.length!==1||!R.nodes.length||!R.nodes.every(q=>/^[a-z0-9-]+$/i.test(q.id))||!R.nodes.some(q=>q.id===R.outputs[0]))throw Error('invalid recipe outputs');
const turned=R.schema==='measured.cad.turned.1';
if(!turned&&!R.features?.deck)throw Error('unsupported recipe');
R.features??={};
const scale=R.sourceDiagonal,tol=scale*.000005,pad=scale*.004;
const add=(a,b)=>a.map((x,i)=>x+b[i]),sub=(a,b)=>a.map((x,i)=>x-b[i]),mul=(a,k)=>a.map(x=>x*k),dot=(a,b)=>a.reduce((s,x,i)=>s+x*b[i],0),norm=a=>Math.hypot(...a),unit=a=>mul(a,1/norm(a)),mean=a=>mul(a.reduce(add,[0,0,0]),1/a.length),mid=(a,b)=>mul(add(a,b),.5),cross=(a,b)=>[a[1]*b[2]-a[2]*b[1],a[2]*b[0]-a[0]*b[2],a[0]*b[1]-a[1]*b[0]];
const valid=s=>isValid(s)&&getSolids(s).length===1;
function assert(s,msg){if(!valid(s))throw Error(msg);return s}
function wire(p){return unwrap(wireLoop(p.map((x,i)=>line(x,p[(i+1)%p.length]))))}
const solidFace=w=>unwrap(face(w));
function loft2(A,B){return unwrap(loft([wire(A),wire(B)],{ruled:true}))}
function boundsError(b,p,q){let e=0;for(let i=0;i<3;i++){let k='xyz'[i];e+=Math.abs(b[k+'Min']-Math.min(p[i],q[i]))+Math.abs(b[k+'Max']-Math.max(p[i],q[i]))}return e}
function edgeBetween(s,p,q){const all=edgeFinder().findAll(s),best=all.map(e=>[boundsError(getBounds(e),p,q),e]).sort((a,b)=>a[0]-b[0])[0];if(!best||best[0]>scale*.00015)throw Error('projected edge not found');return best[1]}
function roundedEdges(s,rounds,groups,A,B){const ed=[],rr=[];for(let i=0;i<groups.length;i++){const a=groups[i],b=groups[(i+1)%groups.length];const f=rounds.find(r=>(a.includes(r.Parents[0])&&b.includes(r.Parents[1]))||(a.includes(r.Parents[1])&&b.includes(r.Parents[0])));if(f){ed.push(edgeBetween(s,A[i],B[i]));rr.push(f.Radius)}}return ed.length?unwrap(fillet(s,ed,rr.reduce((a,b)=>a+b)/rr.length)):s}
function deck(K){const [x0,y0,z0]=K.supportBounds.lower,[x1,y1]=K.supportBounds.upper;const world=([x,z])=>K.longitudinal.map((v,i)=>v*x+K.cross[i]*y0+K.up[i]*z);
 const first=K.planes[0],last=K.planes.at(-1),a=[x0,first.slope*x0+first.intercept],b=[x1,last.slope*x1+last.intercept];let e=[],p=a;
 for(const q of K.arcs){e.push(line(world(p),world(q.tangentStart)));const u=unit(sub(q.tangentStart,q.center)),v=unit(sub(q.tangentEnd,q.center));const m=add(q.center,mul(unit(add(u,v)),q.radius));e.push(threePointArc(world(q.tangentStart),world(m),world(q.tangentEnd)));p=q.tangentEnd;}
 e.push(line(world(p),world(b)),line(world(b),world([x1,z0])),line(world([x1,z0]),world([x0,z0])),line(world([x0,z0]),world(a)));return unwrap(extrude(solidFace(unwrap(wireLoop(e))),mul(K.cross,y1-y0)))}
function project(q,d,p){return add(q,mul(d,(p.PlaneOffset-dot(p.PlaneNormal,q))/dot(p.PlaneNormal,d)))}
function arcPoints(r,p){const d=unit(r.Axis),a=sub(r.Start,r.Center),u=unit(sub(a,mul(d,dot(a,d)))),v=cross(d,u),n=Math.max(12,Math.ceil(Math.abs(r.SweepRadians)*20));const q=Array.from({length:n+1},(_,i)=>{const t=r.SweepRadians*i/n;return project(add(r.Center,mul(add(mul(u,Math.cos(t)),mul(v,Math.sin(t))),r.Radius)),d,p)});q[0]=r.Start;q[n]=r.End;return q}
function profileWire(p){
 if(p.CylinderRadius>0&&!p.Corners?.length){const d=unit(p.CylinderAxis),u=unit(cross(d,Math.abs(d[0])>.8?[0,1,0]:[1,0,0])),v=cross(d,u);const q=Array.from({length:160},(_,i)=>{const t=i*2*Math.PI/160;return project(add(p.CylinderOrigin,mul(add(mul(u,Math.cos(t)),mul(v,Math.sin(t))),p.CylinderRadius)),d,p)});return unwrap(wireLoop([unwrap(interpolateCurve(q,{periodic:true,tolerance:tol}))]))}
 const corners=p.Corners.map((q,i)=>{const r=(p.Rounds||[]).find(r=>r.CornerIndex===i);return r?{start:r.Start,end:r.End,arc:r}:{start:q,end:q}});let e=[];
 for(let i=0;i<corners.length;i++){const a=corners[(i+corners.length-1)%corners.length],b=corners[i];if(norm(sub(a.end,b.start))>tol)e.push(line(a.end,b.start));if(b.arc)e.push(unwrap(interpolateCurve(arcPoints(b.arc,p),{tolerance:tol})));}
 return unwrap(wireLoop(e))
}
function profileCut(p){const v=mean(p.StopCorners.map((q,i)=>sub(q,p.Corners[i]))),through=p.Kind.includes('through_cut');
 if(!through&&!p.Rounds?.length&&Math.max(...p.StopCorners.map((q,i)=>norm(sub(q,add(p.Corners[i],v)))))>scale*.0001)return loft2(p.Corners,p.StopCorners);
 let f=solidFace(profileWire(p));if(through){const a=mul(unit(v),pad);f=translate(f,mul(a,-1));return unwrap(extrude(f,add(v,mul(a,2))))}return unwrap(extrude(f,v))}
function openCutter(c){const d=unit(c.Arch.Axis),all=[c.BaseStart,c.BaseEnd,c.OppositeBaseStart,c.OppositeBaseEnd,c.Arch.Start,c.Arch.End,c.Arch.Center],shift=dot(sub(c.OppositeBaseStart,c.BaseStart),d),z=all.map(p=>dot(p,d));z.push(dot(c.Arch.Center,d)+shift,dot(c.Arch.Start,d)+shift,dot(c.Arch.End,d)+shift);const lo=Math.min(...z)-pad,hi=Math.max(...z)+pad,proj=p=>add(p,mul(d,lo-dot(p,d)));
 const a=proj(c.Arch.Start),b=proj(c.Arch.End),o=proj(c.Arch.Center),u=unit(sub(a,o)),v=cross(d,u),h=c.Arch.SweepRadians/2,m=add(o,mul(add(mul(u,Math.cos(h)),mul(v,Math.sin(h))),c.Arch.Radius));const p0=proj(c.BaseStart),p1=proj(c.BaseEnd),down=unit(sub(mid(p0,p1),o)),q0=add(p0,mul(down,pad)),q1=add(p1,mul(down,pad));return unwrap(extrude(solidFace(unwrap(wireLoop([line(q0,p0),line(p0,a),threePointArc(a,m,b),line(b,p1),line(p1,q1),line(q1,q0)]))),mul(d,hi-lo)))}
function roof(r){const B=r.BottomCorners,T=r.TopCorners,s=loft2(B,T),edges=B.map((p,i)=>edgeBetween(s,p,T[i]));const rounded=assert(unwrap(fillet(s,edges,r.CornerRadius)),'roof corners invalid');
 const rims=edgeFinder().when(e=>{const v=getVertices(e).map(vertexPosition);return v.length>0&&(v.every(p=>Math.abs(dot(p,r.TopNormal)-r.TopOffset)<scale*.0001)||v.every(p=>Math.abs(dot(p,r.TopNormal)-r.BottomOffset)<scale*.0001))}).findAll(rounded);
 for(const rr of [r.EdgeRadius,r.EdgeRadius*.99,r.EdgeRadius*1.01])try{const q=unwrap(fillet(rounded,rims,rr));if(valid(q))return q;}catch{}throw Error('roof rim invalid')}
function revolution(p){const d=unit(p.Axis),u=unit(cross(d,Math.abs(d[0])>.8?[0,1,0]:[1,0,0])),world=([t,r])=>add(p.Origin,add(mul(d,t),mul(u,r)));return unwrap(revolve(solidFace(wire(p.Profile.map(world))),{axis:d,at:p.Origin}))}
function stackOuter(p){const d=unit(p.Axis),u=unit(cross(d,Math.abs(d[0])>.8?[0,1,0]:[1,0,0])),world=([t,r])=>add(p.Origin,add(mul(d,t),mul(u,r)));let e=[line(world([p.Base,0]),world(p.Segments[0].Start))];for(const s of p.Segments)e.push(s.Kind==='arc'?threePointArc(world(s.Start),world(s.Mid),world(s.End)):line(world(s.Start),world(s.End)));e.push(line(world(p.Segments.at(-1).End),world([p.Top,0])),line(world([p.Top,0]),world([p.Base,0])));return unwrap(revolve(solidFace(unwrap(wireLoop(e))),{axis:d,at:p.Origin}))}
function raised(p){const extend=(points,walls)=>{const k=walls.findIndex(x=>x===p.AttachmentWall),e=p.AttachmentExtension||0;if(k<0||!e)return points;const P=points.map(q=>q.slice()),n=P.length,a=(k+n-1)%n,b=k;P[a]=add(P[a],mul(unit(sub(P[a],P[(a+n-1)%n])),e));P[b]=add(P[b],mul(unit(sub(P[b],P[(b+1)%n])),e));return P};let B=extend(p.BaseCorners,p.LowerWalls);const M=extend(p.TransitionCorners,p.TopWalls),T=extend(p.TopCorners,p.TopWalls);if(p.AttachmentBasePad){const n=unit(cross(sub(B[1],B[0]),sub(B[2],B[0])));B=B.map((q,i)=>add(q,mul(sub(q,M[i]),p.AttachmentBasePad/Math.abs(dot(sub(q,M[i]),n)))))};const groups=ids=>ids.map(x=>[x]);const s=unwrap(loft([wire(B),wire(M),wire(T)],{ruled:true})),all=[];
 for(const [A,Z,W,rounds] of [[B,M,p.LowerWalls,p.LowerRounds],[M,T,p.TopWalls,p.TopRounds]])for(let i=0;i<W.length;i++){const a=W[i],b=W[(i+1)%W.length],r=rounds.find(r=>r.Parents.includes(a)&&r.Parents.includes(b));if(r)all.push([edgeBetween(s,A[i],Z[i]),r.Radius]);}
 return all.length?unwrap(fillet(s,all.map(x=>x[0]),mean1(all.map(x=>x[1])))):s}
function mean1(v){return v.reduce((a,b)=>a+b,0)/v.length}
function feature(f){const p=f.parameters;switch(f.kind){
 case'deck_support':return deck(p);
 case'rounded_enclosure_support':{const e=p.enclosure,B=e.BaseCorners.map((x,i)=>add(x,mul(sub(x,p.topCorners[i]),.002))),s=loft2(B,p.topCorners);return roundedEdges(s,e.Rounds,e.OuterPlaneGroups,B,p.topCorners)}
 case'roof_plate':return roof(p);
 case'stepped_cavity':return unwrap(simplify(unwrap(fuseAll([loft2(p.CeilingCorners,p.UpperStepCorners),loft2(p.LowerStepCorners,p.BaseCorners)]))));
 case'projected_cut':return profileCut(p);
 case'cylindrical_cut':{const d=unit(sub(p.CylinderEnd,p.CylinderStart));return cylinder(p.CylinderRadius,norm(sub(p.CylinderEnd,p.CylinderStart))+2*pad,{axis:d,at:sub(p.CylinderStart,mul(d,pad))})}
 case'open_arch_cut':return openCutter(p);
 case'trim':{const d=add(p.Extrusion,mul(unit(p.Extrusion),p.HostOverlap||0));let s=unwrap(extrude(solidFace(profileWire(p.OuterProfile)),d));return p.Opening?unwrap(cut(s,unwrap(extrude(solidFace(profileWire(p.Opening)),d)))):s}
 case'revolution':return revolution(p);
 case'raised_parent':return raised(p);
 case'axial_outer':return stackOuter(p);
 case'planar_relief':{
 const n=p.Normal,d=p.SignedDepth,clear=scale*.00004,origin=mul(n,d<0?clear:-clear),shift=q=>add(q,origin);
 const paths=p.Paths.map(path=>unwrap(wireLoop(path.map(s=>s.kind==='arc'?threePointArc(shift(s.start),shift(s.mid),shift(s.end)):line(shift(s.start),shift(s.end))))));
 const f=unwrap(face(paths[0],paths.slice(1)));return unwrap(extrude(f,mul(n,d<0?d-clear:d+clear)))}
 case'axial_blind_bore':return cylinder(p.BoreRadius,p.BoreMax-p.BoreMin+pad,{axis:p.Axis,at:add(p.Origin,mul(p.Axis,p.BoreMin))});
 default:throw Error('unknown feature '+f.kind)}}
// Before attaching raised arch trim, extend the inner perimeter inside
// the cutter. The same cylindrical arch then trims both parts together.
for(const q of R.nodes){
 const f=R.features[q.id]
 if(f?.kind!=='trim'||f.parameters.Opening)continue
 const p=f.parameters.OuterProfile,ar=R.nodes.find(n=>{
   const c=R.features[n.id];return c?.kind==='open_arch_cut'&&[c.parameters.Plane,c.parameters.OppositePlane].includes(p.Plane)
 })
 if(!ar)continue
 const c=R.features[ar.id].parameters
 const arc=(p.Rounds||[]).find(a=>Math.abs(a.Radius-c.Arch.Radius)<tol*5)
 if(!arc)continue
 const k=arc.CornerIndex,N=p.Corners.length
 for (const j of [(k-1+N)%N,(k+1)%N]){
   const mid=mean([c.BaseStart,c.BaseEnd]),point=p.Corners[j]
   p.Corners[j]=project(add(point,mul(unit(sub(mid,point)),pad)),c.Arch.Axis,p)
 }
 for(const k of ['Start','End'])arc[k]=project(add(arc[k],mul(unit(sub(arc.Center,arc[k])),pad)),c.Arch.Axis,p)
 arc.Radius-=pad
}
const objects=new Map,results=[],deferred=new Set();
for(const q of R.nodes){
 const start=performance.now();
 try{
  if(turned){
    const base=R.nodes[0];let result
    if(q.operation==='meridian'){
     const d=base.axis,u=unit(cross(d,Math.abs(d[0])>.8?[0,1,0]:[1,0,0]));
     const a=base.base,b=add(a,mul(d,base.height))
     const w=wire([a,add(a,mul(u,q.radii[0])),add(b,mul(u,q.radii[1])),b])
     result=unwrap(revolve(solidFace(w),{axis:d,at:a}))
    }else if(q.operation==='drill'){
      const cutter=cylinder(q.radius,base.height+2*pad,{at:sub(q.base,mul(base.axis,pad)),axis:base.axis})
      result=unwrap(cut(objects.get(q.dependsOn[0]),cutter))
    }else throw Error('unsupported turned operation')
    objects.set(q.id,assert(result,q.id));results.push({id:q.id,ok:true,ms:performance.now()-start});continue
  }
  if(R.features[q.id]){const s=assert(feature(R.features[q.id]),'invalid '+q.id);objects.set(q.id,s);results.push({id:q.id,ok:true,ms:performance.now()-start});continue}
  let deps=q.dependsOn.map(x=>objects.get(x));let [a,b]=deps;if(deps.some(x=>!x))throw Error('dependency missing');

 if(q.parameters?.baseOverlap){objects.set(q.id,a);results.push({id:q.id,ok:true,postponed:true});continue}
 if(q.operation==='roof_junction_fillet'){
  const rr=R.features[q.parameters.roofFeature].parameters,corners=rr.HostTopCorners,lo=corners[0].map((_,i)=>Math.min(...corners.map(p=>p[i]))),hi=corners[0].map((_,i)=>Math.max(...corners.map(p=>p[i])));
  const edges=edgeFinder().findAll(a).filter(e=>{const v=getVertices(e).map(vertexPosition);return v.length>0&&v.every(p=>Math.abs(dot(p,rr.TopNormal)-rr.BottomOffset)<scale*.00006&&p.every((x,i)=>x>=lo[i]-scale*.001&&x<=hi[i]+scale*.001))});
  if(edges.length<4)throw Error('roof junction edge identification incomplete');const s=assert(unwrap(fillet(a,edges,q.parameters.radius)),'roof junction rolling fillet invalid');objects.set(q.id,s);results.push({id:q.id,ok:true,ms:performance.now()-start,radius:q.parameters.radius,edges:edges.length});continue;
 }
  if(q.operation==='subtract_if_attached'&&deferred.size){objects.set(q.id,a);results.push({id:q.id,ok:false,deferred:true,reason:'raised attachment deferred'});continue}
  const right=R.features[q.dependsOn[1]]
 if(right?.kind==='open_arch_cut'){
   objects.set(q.id,a);results.push({id:q.id,ok:true,postponed:true});continue
 }
 if(right?.kind==='trim'&&!right.parameters.Opening)b=translate(b,mul(R.features.deck.parameters.up,-scale*0.000018))
 const op=q.operation==='union'?fuse:cut;let s=null;
  for(const t of (q.parameters?.baseOverlap?[scale*1e-6,scale*1e-5]:[0,scale*.000001,scale*.00001,scale*.00002]))try{const r=unwrap(q.operation==='cut_all'?cutAll(a,deps.slice(1),{fuzzyValue:t,simplify:true}):op(a,b,{fuzzyValue:t,simplify:true}));if(valid(r)){s=r;break;}}catch{}
  if(!s&&q.alternates?.length){objects.set(q.id,a);deferred.add(q.id);results.push({id:q.id,ok:false,deferred:true,reason:'join deferred; preserve separate validated feature'});continue}
  if(!s)throw Error('boolean invalid');if(right?.kind==='trim'&&!right.parameters.Opening){
    let a=Object.entries(R.features).find(([,c])=>c.kind==='open_arch_cut'&&[c.parameters.Plane,c.parameters.OppositePlane].includes(right.parameters.Plane))
    if(a)s=assert(unwrap(cut(s,objects.get(a[0]),{simplify:true,fuzzyValue:tol*.1})),'arch trim')
  }
  objects.set(q.id,s);results.push({id:q.id,ok:true,ms:performance.now()-start});
 }catch(e){console.error(q.id,String(e));results.push({id:q.id,ok:false,error:String(e)});}
}
let shapes=[];
for(const id of R.outputs){let s=objects.get(id);if(!s)continue;
 if(!turned){
 let plate=objects.get('deck')
 for(const [key,f] of Object.entries(R.features))if(f.kind==='stepped_cavity'||(f.kind==='projected_cut'&&f.parameters.Kind.includes('blind_cut')))plate=assert(unwrap(cut(plate,f.kind==='stepped_cavity'?translate(objects.get(key),mul(R.features.deck.parameters.up,-scale*(R.clearance??.000005))):objects.get(key),{simplify:true,fuzzyValue:tol*.1})),'deck floor')
 s=assert(unwrap(fuse(s,plate,{simplify:true,fuzzyValue:tol*.1})),'deck join')
 }
 const t=scale*(turned?.00001:.00008),a=turned?.04:.08,m=mesh(s,{tolerance:t,angularTolerance:a,cache:false});
 const vertices=Array.from({length:m.vertices.length/3},(_,i)=>Array.from(m.vertices.slice(i*3,i*3+3))),faces=Array.from({length:m.triangles.length/3},(_,i)=>Array.from(m.triangles.slice(i*3,i*3+3)));
 await writeFile(join(out,id+'.json'),JSON.stringify({vertices,faces,groups:m.faceGroups}));
 if(wantStep){const b=unwrap(exportSTEP(s));await writeFile(join(out,id+'.step'),Buffer.from(await b.arrayBuffer()));}
 shapes.push({id,valid:valid(s),triangles:faces.length});
}
const manifest={recipe:R.schema,steps:results,shapes,deferred:[...deferred],unresolved:R.unresolved};await writeFile(join(out,'manifest.json'),JSON.stringify(manifest,null,2));console.log(JSON.stringify(manifest,null,2));
if(!shapes.length||deferred.size||results.some(x=>!x.ok))process.exitCode=1;

// Native socket replay from recovered coaxial parameters. Lower sleeve is
// extended only into the attachment, and the full bore cutter is separate.
import {readFile,writeFile,mkdir} from 'node:fs/promises';import {pathToFileURL} from 'node:url';
const {line,threePointArc,wireLoop,face,revolve,cylinder,cut,isValid,getSolids,mesh,unwrap}=await import(process.env.BREPJS_QUICK?pathToFileURL(process.env.BREPJS_QUICK).href:'brepjs/quick');
const D=JSON.parse(await readFile(process.argv[2]||'auto-projected-operations-socket.json','utf8')),out=process.argv[3]||'native-projected-sockets';await mkdir(out,{recursive:true});
const add=(a,b)=>a.map((x,i)=>x+b[i]),mul=(a,t)=>a.map(x=>x*t),cross=(a,b)=>[a[1]*b[2]-a[2]*b[1],a[2]*b[0]-a[0]*b[2],a[0]*b[1]-a[1]*b[0]],unit=a=>mul(a,1/Math.hypot(...a));
const summary=[];
for(const s of D.Sockets||[]){if(!s.Valid)continue;const d=unit(s.Axis),u=unit(cross(d,Math.abs(d[0])>.8?[0,1,0]:[1,0,0])),w=([t,r])=>add(s.Origin,add(mul(d,t),mul(u,r)));const t0=s.OuterBase,t1=s.LipStart,t2=s.BoreMax,R=s.OuterRadius,r=s.LipTopRadius,f=s.LipRadius;const arcMid=[t1+f/Math.sqrt(2),r+f/Math.sqrt(2)];
 const W=unwrap(wireLoop([line(w([t0,0]),w([t0,R])),line(w([t0,R]),w([t1,R])),threePointArc(w([t1,R]),w(arcMid),w([t2,r])),line(w([t2,r]),w([t2,0])),line(w([t2,0]),w([t0,0]))]));const blank=unwrap(revolve(unwrap(face(W)),{axis:d,at:s.Origin}));const bore=cylinder(s.BoreRadius,t2-s.BoreMin+D.Diagonal*.0005,{axis:d,at:add(s.Origin,mul(d,s.BoreMin))});const part=unwrap(cut(blank,bore));const valid=[blank,bore,part].every(x=>isValid(x)&&getSolids(x).length===1);if(!valid)throw Error('socket invalid');
 for(const [k,v] of [['blank',blank],['bore',bore],['sleeve',part]]){const m=mesh(v,{tolerance:.0004,angularTolerance:.06,cache:false});const vertices=Array.from({length:m.vertices.length/3},(_,i)=>Array.from(m.vertices.slice(i*3,i*3+3))),faces=Array.from({length:m.triangles.length/3},(_,i)=>Array.from(m.triangles.slice(i*3,i*3+3)));await writeFile(`${out}/${s.BoreRegion}-${k}.json`,JSON.stringify({vertices,faces}));summary.push({kind:k,region:s.BoreRegion,valid:true,triangles:faces.length})}
}
await writeFile(`${out}/manifest.json`,JSON.stringify(summary,null,2));console.log(summary);

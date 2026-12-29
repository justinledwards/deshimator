// Editable curved-host relief: measured contour loops, fitted quadratic,
// measured depth. No original triangle soup. Generate a tessellated solid
// using a planar profile with parity-correct inner and island outlines,
// then map the extrusion onto the actual curved host.
import {readFile,writeFile} from 'node:fs/promises';import {pathToFileURL} from 'node:url';
const mod=await import(process.env.MANIFOLD_MODULE?pathToFileURL(process.env.MANIFOLD_MODULE).href:'manifold-3d');const M=await mod.default();M.setup();const {CrossSection,Manifold}=M;
const D=JSON.parse(await readFile('stern-plaque-relief-contours.json','utf8'));
const h=D.host, [a,b,c]=h.quadratic, overlap=.05, height=-D.offsetX, spacing=.24, tolerance=.002;
function distance(p,q){return Math.hypot(p[0]-q[0],p[1]-q[1]);}
function segment(p,a,b){const d=[b[0]-a[0],b[1]-a[1]];const t=Math.max(0,Math.min(1,((p[0]-a[0])*d[0]+(p[1]-a[1])*d[1])/Math.max(1e-20,d[0]**2+d[1]**2)));return distance(p,[a[0]+t*d[0],a[1]+t*d[1]]);}
function rdp(P){if(P.length<3)return P;let max=-1,j=0;for(let i=1;i<P.length-1;i++){const e=segment(P[i],P[0],P.at(-1));if(e>max){max=e;j=i}}return max<tolerance?[P[0],P.at(-1)]:rdp(P.slice(0,j+1)).slice(0,-1).concat(rdp(P.slice(j)));}
function simplify(P){let j=1;for(let i=2;i<P.length;i++)if(distance(P[i],P[0])>distance(P[j],P[0]))j=i;return rdp(P.slice(0,j+1)).slice(0,-1).concat(rdp(P.slice(j).concat([P[0]])).slice(0,-1));}
function inside(p,Q){let yes=false;for(let i=0;i<Q.length;i++){const a=Q[i],b=Q[(i+1)%Q.length];if((a[1]>p[1])!==(b[1]>p[1])&&p[0]<(b[0]-a[0])*(p[1]-a[1])/(b[1]-a[1])+a[0])yes=!yes;}return yes;}
function area(Q){return Q.reduce((s,p,i)=>s+p[0]*Q[(i+1)%Q.length][1]-p[1]*Q[(i+1)%Q.length][0],0)/2}
const loops=D.loops.map(r=>simplify(r.points.map(p=>[-p[1],p[2]])));
let depths=[];for(const [i,Q]of loops.entries()){let dep=loops.filter((R,j)=>j!==i&&inside(Q[0],R)).length;depths.push(dep);if((area(Q)>0)!==(dep%2===0))Q.reverse();}
const cross=new CrossSection(loops);console.log('loops',loops.length,'control points',loops.reduce((s,q)=>s+q.length,0),'depths',depths,'projected raised area',cross.area());
let solid=cross.extrude(height+overlap).refineToLength(spacing).warp(v=>{let [u,z,w]=v, t=z-h.originZ;const slope=2*a*t+b, delta=height+overlap-w, q=Math.sqrt(1+slope*slope);const nx=1/q,nz=-slope/q;const normalDistance=delta/q;v[0]=a*t*t+b*t+c-height+normalDistance*nx;v[1]=-u;v[2]=z+normalDistance*nz;});
const m=solid.getMesh64(),V=[],F=[];for(let i=0;i<m.vertProperties.length;i+=m.numProp)V.push(Array.from(m.vertProperties.slice(i,i+3)));for(let i=0;i<m.triVerts.length;i+=3)F.push(Array.from(m.triVerts.slice(i,i+3)));
console.log('badge status',solid.status(),'triangles',F.length,'volume',solid.volume(),'components',solid.decompose().length);if(solid.status()!=='NoError')throw Error('invalid badge');
await writeFile('stern-plaque-solid.json',JSON.stringify({vertices:V,faces:F,parameters:{height,overlap,spacing,tolerance,depths}}));await writeFile('stern-plaque-construction-recipe.json',JSON.stringify({host:h,heightX:height,overlap,spacing,tolerance,profiles:loops,depths,scope:'projected measured loops; quadratic host-normal extrusion'},null,2));

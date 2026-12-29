// node blend-holdout.cjs [segments=8] [scale=1] [angle-deg=0] > coupon.stl
// Offline test-data generator only. Scale is uniform; angle rotates around (1,2,3).
const [n=8,s=1,a=0]=process.argv.slice(2).map(Number);
if(!Number.isInteger(n)||n<1||!(s>0)||!Number.isFinite(s)||!Number.isFinite(a))throw Error("invalid arguments");
const w=20,h=16,d=4,r=.2,t=.1,c=.17,P=[];
function arc(cx,cy,R,start,A,B){
 P.push(A);
 for(let i=1;i<n;i++){
  const q=start+Math.PI*i/(2*n);
  P.push([cx+R*Math.cos(q),cy+R*Math.sin(q)]);
 }
 P.push(B);
}
// Lower-left .2 round; upper-right .1 round; upper-left .17 chamfer; lower-right sharp.
P.push([r,0],[w,0]);
arc(w-t,h-t,t,0,[w,h-t],[w-t,h]);
P.push([c,h],[0,h-c]);
arc(r,r,r,Math.PI,[0,r],[r,0]); P.pop();
const k=[1,2,3].map(x=>x/Math.sqrt(14)), b=a*Math.PI/180;
const dot=(u,v)=>u.reduce((sum,x,i)=>sum+x*v[i],0);
const cross=(u,v)=>[u[1]*v[2]-u[2]*v[1],u[2]*v[0]-u[0]*v[2],u[0]*v[1]-u[1]*v[0]];
function pose(v){
 const u=cross(k,v),z=dot(k,v)*(1-Math.cos(b));
 return v.map((x,i)=>s*(x*Math.cos(b)+u[i]*Math.sin(b)+z*k[i]));
}
const V=[...P.map(p=>pose([...p,0])),...P.map(p=>pose([...p,d])),pose([w/2,h/2,0]),pose([w/2,h/2,d])],m=P.length,F=[];
for(let i=0;i<m;i++){
 const j=(i+1)%m;
 F.push([i,j,j+m],[i,j+m,i+m],[2*m,j,i],[2*m+1,i+m,j+m]);
}
function geometry(i,j,k0){
 const u=V[j].map((x,a)=>x-V[i][a]),v=V[k0].map((x,a)=>x-V[i][a]);
 return cross(u,v);
}
let out="solid coupon\n";
for(const f of F){
 const N=geometry(...f),L=Math.hypot(...N);
 if(!(L>0))throw Error("degenerate triangle");
 out+="facet normal "+N.map(x=>x/L).join(" ")+"\nouter loop\n"+
     f.map(i=>"vertex "+V[i].join(" ")).join("\n")+"\nendloop\nendfacet\n";
}
out+="endsolid coupon\n";
process.stdout.write(out);

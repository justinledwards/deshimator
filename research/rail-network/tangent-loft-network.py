import os
"""Global hull surface with shared rail attachment and tangent derivative.
Optimize compact angular/height correction field; no stored section slices.
Compare error against independently sampled source support. For now this
represents the parent hull; hawse openings and stern cutouts are not adopted."""
import numpy as np,math,json,gzip
from pathlib import Path
from mathutils import Vector
from mathutils.bvhtree import BVHTree
recipe=json.load(open('closed-rail-angular-recipe.json'));R=recipe['radius'];pole=recipe['pole']
src=Path('replay-closed-rail.py').read_text();exec(src[src.index("P=recipe['profile']"):src.index('P,F,nodes=mesh')]);rail_geometry=geometry;rail_mesh=mesh
B0=json.load(open('bottom-guide-uniform-seed-recipe.json'))
# Physical radial orientation of the shared hull tangent points; the
# correspondence is invertible on this closed outline.
phi=np.linspace(-math.pi,math.pi,4097);A=rail_geometry(phi,recipe,5)[:,0,:]
az=np.unwrap(np.arctan2(A[:,1],A[:,0]-pole));order=np.argsort(az);az=az[order];phi=phi[order]
def top_at(a):
 p=np.interp(a,az,phi);v=rail_geometry(p,recipe,5)[:,0,:]
 radial=bmat(np.abs(p)/math.pi,recipe['radial_knots'])@np.array(recipe['radial_controls'])
 xx=pole+radial*np.cos(p);yy=radial*np.sin(p);zz=np.interp(xx,OX,OZ);C=np.c_[xx,yy,zz]
 n=(C-v)/R;nr=n[:,0]*np.cos(a)+n[:,1]*np.sin(a)
 dz=-n[:,2]/np.where(abs(nr)>1e-6,nr,1e-6)
 return v,dz
def radii(a):
 T,dz=top_at(a);rt=np.hypot(T[:,0]-pole,T[:,1]);rb=bmat(abs(a)/math.pi,B0['knots'])@np.array(B0['controls']);return T,rt,rb,dz
dt=np.dtype([('normal','<f4',(3,)),('v','<f4',(3,3)),('attr','<u2')])
TT=np.frombuffer(open(os.environ['BENCHY_STL'],'rb').read(),dtype=dt,offset=84)['v'].astype(float);rid=np.array(json.load(gzip.open(Path(os.environ.get('BENCHY_REPORT','../meshfeatures/results/benchy.json.gz'))))['faceRegion'])
ids=[576,31,38,39,40,37,36,42,24,28,34,29,30,25,26,33,45]
T=TT[np.isin(rid,ids)];N=np.cross(T[:,1]-T[:,0],T[:,2]-T[:,0]);ar=np.linalg.norm(N,axis=1)/2;T=T[ar>1e-12];N=N[ar>1e-12];ar=ar[ar>1e-12];N/=2*ar[:,None]
def sample(seed,n):
 rng=np.random.default_rng(seed);i=rng.choice(len(T),n,p=ar/ar.sum());u=np.sqrt(rng.random(n));v=rng.random(n)
 return T[i,0]*(1-u[:,None])+T[i,1]*(u*(1-v))[:,None]+T[i,2]*(u*v)[:,None],N[i]
def chart(P,N):
 a=np.arctan2(P[:,1],P[:,0]-pole);rad=np.hypot(P[:,0]-pole,P[:,1]);T,rt,rb,dz=radii(a);v=P[:,2]/np.maximum(T[:,2],1e-6);delta=rt-rb;d=T[:,2]*dz
 # Exact endpoint tangent constraint.
 base=rb+delta*v+v*(v-1)*(d-delta)
 w=abs(N[:,0]*np.cos(a)+N[:,1]*np.sin(a));m=(v>=.001)&(v<=.999)&np.isfinite(base)
 return a[m],v[m],rad[m]-base[m],w[m],P[m],N[m]
a,v,y,w,ptrain,Ntrain=chart(*sample(873,42000));at,vt,yt,wt,ptest,Ntest=chart(*sample(621,24000))
def design(a,v,k,degree):
 W=bmat(abs(a)/math.pi,k);H=np.stack([v*(1-v)**2*np.polynomial.chebyshev.chebval(2*v-1,[0]*i+[1]) for i in range(degree)],1)
 return (W[:,:,None]*H[:,None,:]).reshape(len(a),-1)
def stat(e):return {'p95':float(np.percentile(abs(e),95)),'max':float(np.max(abs(e))),'rms':float(np.sqrt(np.mean(e*e))),'within_0p1':float(np.mean(abs(e)<=.1))}
# Single joint solve on continuous surface, adaptive angular knot insertion
# guided by geometric error area, not stack of fixed offsets.
results=[]
for deg in [3,5,7]:
 k=np.linspace(0,1,12)[1:-1].tolist()
 for i in range(13):
  DM=design(a,v,k,deg);W=np.maximum(w,.15)
  # Area-balanced weighted radial residual approximates orthogonal distance.
  c=np.linalg.lstsq(DM*W[:,None],y*W,rcond=None)[0]
  e=(DM@c-y)*w;et=(design(at,vt,k,deg)@c-yt)*wt
  if i in [0,4,8,12]:
   q={'controls':len(c),'radial_knots':k.copy(),'profile_degree':deg,'coeff':c.tolist(),'heldout_normal_proxy':stat(et),'heldout_radial':stat(design(at,vt,k,deg)@c-yt)}
   results.append(q);print('degree',deg,'knots',len(k),q['heldout_normal_proxy'],q['heldout_radial'],flush=True)
  intervals=[];u=abs(a)/math.pi
  for l,h in zip([0.]+k,k+[1.]):
   m=(u>=l)&(u<=h)
   if np.count_nonzero(m)>30 and h-l>.003:intervals.append((float(np.sum(e[m]**2)),l,h))
  if not intervals:break
  _,l,h=max(intervals);k=sorted(k+[(l+h)/2])
Path('tangent-loft-fits.json').write_text(json.dumps(results,separators=(',',':')))
# Test the generated triangle surface along one shared boundary, using
# actual distances (not radial or normal approximations).
best=min(results,key=lambda q:q['heldout_normal_proxy']['p95']);print('best',best['controls'],best['heldout_normal_proxy'],flush=True)
railP,railF,nodes=rail_mesh(recipe,recipe['ni'],recipe['na']);top=railP.reshape(-1,recipe['na'],3)[:,0,:];ang=np.arctan2(top[:,1],top[:,0]-pole);T,rt,rb,dz=radii(ang);T=top;rt=np.hypot(T[:,0]-pole,T[:,1]);d=T[:,2]*dz
def bvh(T):
 P,I=np.unique(T.reshape(-1,3),axis=0,return_inverse=True);return BVHTree.FromPolygons([Vector(x) for x in P],I.reshape(-1,3).tolist(),all_triangles=True)
target=bvh(TT[np.isin(rid,ids)]);whole=bvh(TT)
def mesh(row,nv):
 # Make v positions nonuniform near low-curvature transition and rail. The
 # rail nodes are reused unchanged; v=1 vertices are exactly identical.
 vv=np.linspace(0,1,nv);A,V=np.meshgrid(ang,vv,indexing='ij');A=A.ravel();V=V.ravel()
 delta=rt-rb;base=rb[:,None]+delta[:,None]*vv+vv*(vv-1)*(d-delta)[:,None]
 r=base.ravel()+design(A,V,row['radial_knots'],row['profile_degree'])@np.array(row['coeff'])
 P=np.stack([pole+r*np.cos(A),r*np.sin(A),(T[:,2,None]*vv).ravel()],1).reshape(len(ang),nv,3)
 P[:,-1,:]=top
 F=[]
 for i in range(len(ang)):
  j=(i+1)%len(ang)
  for k in range(nv-1):
   a=i*nv+k;b=j*nv+k;F.extend([(a,b,b+1),(a,b+1,a+1)])
 return P.reshape(-1,3),np.array(F)
res=[]
for row in sorted(results,key=lambda q:q['heldout_normal_proxy']['p95'])[:4]:
 for nv in [13,21,33]:
  P,F=mesh(row,nv);surf=bvh(P[F]);tri=P[F];Q=np.r_[P,tri.mean(1)]
  f=stat(np.array([target.find_nearest(Vector(p))[3] for p in Q]))
  wholef=stat(np.array([whole.find_nearest(Vector(p))[3] for p in Q]))
  r=stat(np.array([surf.find_nearest(Vector(p))[3] for p in ptest]))
  report={'controls':row['controls'],'vertical_samples':nv,'triangles':len(F),'forward_region':f,'forward_whole':wholef,'reverse':r}
  print('mesh',report,flush=True);res.append(report)
  if len(res)==1:Path('tangent-loft-mesh.json').write_text(json.dumps({'vertices':P.tolist(),'faces':F.tolist()},separators=(',',':')))
Path('tangent-loft-validation.json').write_text(json.dumps(res,indent=2))

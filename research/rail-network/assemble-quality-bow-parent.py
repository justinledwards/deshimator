import os
"""Shared indexed parent hull with analytic hole intersections. The rail,
collars and stern shaft are connected through exact common ring vertices.
No source triangles are used for geometry at replay."""
import numpy as np,json,math,gzip,os
from pathlib import Path
from mathutils import Vector
from mathutils.bvhtree import BVHTree
from mathutils.geometry import delaunay_2d_cdt
exec(Path('bow-join-parent-surface.py').read_text())
railP,railF,nodes=mesh(recipe,recipe['ni'],recipe['na']);railP=np.array(railP);railF=np.array(railF)
top=railP.reshape(-1,recipe['na'],3)[:,0,:];alpha=np.arctan2(top[:,1],top[:,0]-pole)
def chart(P):
 a=np.arctan2(P[:,1],P[:,0]-pole);T,*_=radii(a);return a,P[:,2]/T[:,2]
# Shift periodic seam to a side where no opening crosses it.
j=np.argmin(abs(alpha+math.pi/2));seam=alpha[j]
a0=(alpha-seam)%(2*math.pi);a0[j]=0;order=np.argsort(a0);angles=a0[order];tops=top[order]
C=json.load(open('hawse-predicted-ring.json'));ring=np.array(C['base']);ring2=ring.copy();ring2[:,1]*=-1
# Shaft (known analytic bore), find exact intersection with reconstructed
# parent hull by solving axial line; blind cap at the fitted bore end.
th=np.linspace(0,2*np.pi,64,endpoint=False);y=np.cos(th);z=1.6+np.sin(th)
lo=np.full(len(th),-29.0);hi=np.full(len(th),-22.)
def f(x):return implicit(np.stack([x,y,z],1))
fl=f(lo);fh=f(hi);print('shaft bracket failures',np.count_nonzero(fl*fh>0),flush=True)
assert np.all(fl*fh<=0)
for _ in range(35):
 m=(lo+hi)/2;fm=f(m);w=fl*fm<=0;hi=np.where(w,m,hi);lo=np.where(w,lo,m);fl=np.where(w,fl,fm)
shaft=np.stack([(lo+hi)/2,y,z],1)
holes=[ring,ring2,shaft]
# Chart units approximately mm, so CDT uses comparable metric scales.
Sx=22.;Sy=22.
def chart2(P):
 a,v=chart(P);a=(a-seam)%(2*np.pi);return np.stack([a*Sx,v*Sy],1)
hp=[chart2(H) for H in holes]
for p in hp:print('hole chart bounds',p.min(0),p.max(0),flush=True)
# A constrained planar triangulation in the single periodic chart. Make
# rail and trim boundary vertices explicit, do not snap to nearest edge later.
points=[];exact={};edges=[];boundary=[]
def add(p,e=None):
 i=len(points);points.append(list(p))
 if e is not None:exact[i]=np.array(e)
 return i
def loop(ids):
 for a,b in zip(ids,ids[1:]+ids[:1]):edges.append((a,b))
# Use the actual rolling-surface generator's iso-u trajectories.
# No unrelated angular hull-grid vertices on the fillet. Construct shared
# chart edges in both dimensions, so triangles follow the generating arc.
allangles=np.r_[angles,2*np.pi]
# Evaluate second-difference/chord error on the existing continuous parent.
# This is tessellation only, not a fit to or storage of source cross-sections.
sag=float(os.environ.get("HULL_DEFLECTION","0.004"))
angle_tol=float(os.environ.get("HULL_ANGLE_DEGREES","1.5"))
output=os.environ.get("HULL_OUTPUT","quality")
vv=np.linspace(0,1,21)
def rowP(aa,v):return surface(np.asarray(aa)+seam,np.full(len(aa),v))
for _ in range(4):
 mids=(vv[:-1]+vv[1:])/2
 # source-independent error estimates at every existing angular node.
 a_probe=np.tile(allangles,len(mids))
 qlo=surface(a_probe+seam,np.repeat(vv[:-1],len(allangles)))
 qhi=surface(a_probe+seam,np.repeat(vv[1:],len(allangles)))
 qmid=surface(a_probe+seam,np.repeat(mids,len(allangles)))
 chord=qhi-qlo;u=np.clip(np.sum((qmid-qlo)*chord,axis=1)/np.maximum(np.sum(chord*chord,axis=1),1e-18),0,1)
 err=np.linalg.norm(qmid-qlo-u[:,None]*chord,axis=1).reshape(-1,len(allangles))
 mask=(np.abs(qlo[:,0]+25).reshape(-1,len(allangles))>5)
 worst=np.max(np.where(mask,err,0),axis=1)
 addv=mids[(worst>sag)&(vv[1:]-vv[:-1]>max(.002,sag*2))]
 if not len(addv):break
 vv=np.sort(np.r_[vv,addv])
nv=len(vv);print('quality vertical nodes',nv,flush=True)

corner_rings=CP.reshape(81,49,3)
strips=[]
for sign in [1,-1]:
 aa=[];vs=[]
 for k in range(0,49,2):
  q=corner_rings[:,k,:].copy();q[:,1]*=sign
  ca,cv=chart(q);ca=(ca-seam)%(2*np.pi)
  assert np.all(np.diff(cv)>0)
  aa.append(ca);vs.append(cv)
 # terminate just before rail attachment; do not introduce unmatched
 # nodes to another operation. The parent chart handles the remaining trim.
 end=min(.985,min(v[-1] for v in vs))
 levels=np.linspace(0,end,61)
 A=np.array([np.interp(levels,v,a) for a,v in zip(aa,vs)]).T
 if A[0,0]>A[0,-1]:A=A[:,::-1]
 print('fillet strip',sign,'vmax',end,'bottom',A[0,[0,-1]],'top',A[-1,[0,-1]],flush=True)
 strips.append((levels,A))
def in_strip(a,v):
 for levels,A in strips:
  if v<0 or v>levels[-1]+1e-10:continue
  lo=np.interp(v,levels,A[:,0]);hi=np.interp(v,levels,A[:,-1])
  if lo-1e-8<=a<=hi+1e-8:return True
 return False
grid=[];bottom=[]
for i,a in enumerate(allangles):
 col=[]
 for k,v in enumerate(vv):
  if k!=nv-1 and i not in [0,len(allangles)-1] and in_strip(a,v):
   col.append(None);continue
  world=None
  if k==nv-1:world=tops[i%len(tops)]
  elif i in [0,len(allangles)-1]:world=surface(np.array([seam]),np.array([v]))[0]
  p=add([a*Sx,v*Sy],world);col.append(p)
  if k==0:bottom.append((a,p))
 grid.append(col)
# Independently refine the transverse curves wherever the continuous
# surface deflects. Actual rear fillet is excluded from this pass.
def refine_angles(v):
 pairs=np.c_[allangles[:-1],allangles[1:]]
 out=[]
 for depth in range(6):
  l,r=pairs.T
  a=(l+r)/2
  L=rowP(l,v);R=rowP(r,v);M=rowP(a,v)
  d=R-L
  u=np.clip(np.sum((M-L)*d,axis=1)/np.maximum(np.sum(d*d,axis=1),1e-18),0,1)
  err=np.linalg.norm(M-L-u[:,None]*d,axis=1)
  # Explicit independent angular-error check, so broad near-planar
  # areas need few triangles and energetic curvature gets more.
  E=M-L;G=R-M
  cosine=np.sum(E*G,axis=1)/np.maximum(np.linalg.norm(E,axis=1)*np.linalg.norm(G,axis=1),1e-18)
  m=(err>sag)|((cosine<np.cos(np.deg2rad(angle_tol)))&(err>sag/4))
  m &= np.array([not in_strip(x,v) for x in a])
  if not np.any(m):break
  l=l[m];r=r[m];a=a[m];out.extend(a)
  pairs=np.r_[np.c_[l,a],np.c_[a,r]]
 return out
count=0
for v in vv[:-1]:
 for a in refine_angles(v):
  i=add([a*Sx,v*Sy]);count+=1
  if v==0:bottom.append((a,i))
print('refined non-fillet points',count,flush=True)
for levels,A in strips:
 I=[]
 for k,v in enumerate(levels):
  ids=[add([a*Sx,v*Sy]) for a in A[k]]
  I.append(ids)
  if k==0:bottom.extend(zip(A[k],ids))
  # exact shared transverse arc segments.
  edges.extend(zip(ids,ids[1:]))
 for a,b in zip(I,I[1:]):
  edges.extend(zip(a,b))
bottom.sort()
ids=[i for a,i in bottom]+grid[-1][1:]+[grid[i][-1] for i in range(len(grid)-2,-1,-1)]+grid[0][-2:0:-1];loop(ids)
for p,H in zip(hp,holes):loop([add(q,w) for q,w in zip(p,H)])
# Interior points inside holes are discarded with triangles; constraints
# ensure exact topological rings around cutouts.
def inside(P,Q):
 P=np.atleast_2d(P);x,y=P[:,0],P[:,1];hit=np.zeros(len(P),bool)
 for a,b in zip(Q,np.roll(Q,-1,axis=0)):
  if abs(b[1]-a[1])<1e-12:continue
  z=((a[1]>y)!=(b[1]>y))&(x<(b[0]-a[0])*(y-a[1])/(b[1]-a[1])+a[0]);hit^=z
 return hit
V2,_,F2,orig,*_=delaunay_2d_cdt([Vector(p) for p in points],edges,[],0,1e-7,True);V2=np.array(V2);F2=np.array([f for f in F2 if len(f)==3]);m=~np.any([inside(V2[F2].mean(1),p) for p in hp],axis=0);F2=F2[m]
a=V2[:,0]/Sx+seam;a=(a+math.pi)%(2*math.pi)-math.pi;v=V2[:,1]/Sy;VP=surface(a,v)
for i,ids in enumerate(orig):
 for j in ids:
  if j in exact:VP[i]=exact[j];break
# Shared ring assembly with explicit world-coordinate matching at known
# attachment vertices. No geometry deformation or nearest-point stitching.
V=[];F=[];weld={}
def vid(p):
 key=tuple(np.round(p,7))
 if key not in weld:weld[key]=len(V);V.append(np.asarray(p))
 return weld[key]
def append_mesh(P,F0,flip=False):
 I=[vid(p) for p in P]
 for f in F0:
  q=[I[i] for i in f]
  if len(set(q))==3:F.append(q[::-1] if flip else q)
# Avoid unused interior-hole points in topology.
used=sorted(set(F2.ravel()));remap={old:i for i,old in enumerate(used)};append_mesh(VP[used],[[remap[i] for i in f] for f in F2])
nh=len(F);nvh=len(V)
append_mesh(railP,railF)
P=np.array(C['vertices']);F0=np.array(C['faces']);append_mesh(P,F0);P2=P.copy();P2[:,1]*=-1;append_mesh(P2,F0,True)
# Cavity shaft ring and flat blind end, exactly shared with its hull trim.
end=shaft.copy();end[:,0]=-20;SV=np.r_[shaft,end,[[-20,0,1.6]]];SF=[]
for i in range(len(shaft)):
 j=(i+1)%len(shaft);n=len(shaft);SF.extend([(i,j,j+n),(i,j+n,i+n),(i+n,j+n,2*n)])
append_mesh(SV,SF)
V=np.array(V);F=np.array(F);print('hull tris',nh,'combined tris',len(F),'vertices',len(V),flush=True)
Path(f'assembled-{output}-bow-parent-hull.json').write_text(json.dumps({'vertices':V.tolist(),'faces':F.tolist(),'hullTriangles':nh},separators=(',',':')))
# Whole original source distance for assembled shell. Reverse source sample
# uses independently sampled outer hull, blend, collars and shaft regions.
dt=np.dtype([('normal','<f4',(3,)),('v','<f4',(3,3)),('attr','<u2')])
TT=np.frombuffer(open(os.environ['BENCHY_STL'],'rb').read(),dtype=dt,offset=84)['v'].astype(float);rid=np.array(json.load(gzip.open(Path(os.environ.get('BENCHY_REPORT','../meshfeatures/results/benchy.json.gz'))))['faceRegion'])
def bvh(T):
 P,I=np.unique(T.reshape(-1,3),axis=0,return_inverse=True);return BVHTree.FromPolygons([Vector(x) for x in P],I.reshape(-1,3).tolist(),all_triangles=True)
whole=bvh(TT);recon=bvh(V[F]);targetids=[576,31,38,39,40,37,36,42,24,28,34,29,30,25,26,33,45,324,434,438,457,460,92,93]
source=TT[np.isin(rid,targetids)];ar=np.linalg.norm(np.cross(source[:,1]-source[:,0],source[:,2]-source[:,0]),axis=1)/2
rng=np.random.default_rng(294);i=rng.choice(len(source),30000,p=ar/ar.sum());u=np.sqrt(rng.random(len(i)));v=rng.random(len(i));q=source[i,0]*(1-u[:,None])+source[i,1]*(u*(1-v))[:,None]+source[i,2]*(u*v)[:,None]
def stats(e):return dict(p95=float(np.percentile(e,95)),max=float(max(e)),within_0p1=float(np.mean(e<=.1)),rms=float(np.sqrt(np.mean(e*e))))
# Area-weighted forward and reverse plus vertex checks (localized hard details).
target=V[F];ar=np.linalg.norm(np.cross(target[:,1]-target[:,0],target[:,2]-target[:,0]),axis=1)/2
i=rng.choice(len(target),30000,p=ar/ar.sum());u=np.sqrt(rng.random(len(i)));v=rng.random(len(i));p=target[i,0]*(1-u[:,None])+target[i,1]*(u*(1-v))[:,None]+target[i,2]*(u*v)[:,None]
fe=np.array([whole.find_nearest(Vector(x))[3] for x in p]);re=np.array([recon.find_nearest(Vector(x))[3] for x in q])
e=np.array([whole.find_nearest(Vector(x))[3] for x in V]);res={'forward':stats(fe),'reverse':stats(re),'vertices':stats(e),'triangles':len(F),'hullTriangles':nh}
print('validation',res,flush=True)
print('worst',[(np.round(V[i],3).tolist(),round(e[i],4)) for i in np.argsort(-e)[:15]],flush=True)
Path(f'assembled-{output}-bow-parent-validation.json').write_text(json.dumps(dict(res,vertexError=e.tolist()),separators=(',',':')))

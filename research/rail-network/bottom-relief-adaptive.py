import os
"""Predict the recessed underside lettering as a single 0.3mm extrusion.
Only measured recess-floor outlines are used, not source triangles."""
import numpy as np,json,gzip
from pathlib import Path
from collections import Counter,defaultdict
from mathutils import Vector
from mathutils.geometry import delaunay_2d_cdt
from mathutils.bvhtree import BVHTree
dt=np.dtype([('normal','<f4',(3,)),('v','<f4',(3,3)),('attr','<u2')])
T=np.frombuffer(open(os.environ['BENCHY_STL'],'rb').read(),dtype=dt,offset=84)['v'].astype(float)
# Infer stepped surface from planar source faces, using original reported
# uniform short wall height .3mm. Check actual floor and wall geometry.
mask=np.max(abs(T[:,:,2]-.3),axis=1)<1e-5;P,I=np.unique(T[mask].reshape(-1,3),axis=0,return_inverse=True);F=I.reshape(-1,3);print('recess floor tris',len(F),flush=True)
E=Counter(tuple(sorted((int(a),int(b)))) for f in F for a,b in zip(f,np.roll(f,-1)) if a!=b);g=defaultdict(set)
for (a,b),n in E.items():
 if n==1:g[a].add(b);g[b].add(a)
seen=set();paths=[]
for a in sorted(g):
 for b in sorted(g[a]):
  if tuple(sorted((a,b))) in seen:continue
  q=[a];u,v=a,b
  while True:
   seen.add(tuple(sorted((u,v))));q.append(v)
   ns=[n for n in sorted(g[v]) if tuple(sorted((v,n))) not in seen]
   if len(g[v])!=2 or not ns:break
   u,v=v,ns[0]
  if q[0]==q[-1] and len(q)>3:
   A=P[q[:-1],:2];paths.append(A)
print('recess contours',len(paths),[len(p) for p in paths],flush=True)
def rdp(P,tol):
 if len(P)<3:return P
 a,b=P[0],P[-1];d=b-a;t=((P-a)@d)/max(d@d,1e-15);e=np.linalg.norm(P-(a+np.clip(t,0,1)[:,None]*d),axis=1);i=int(np.argmax(e))
 if e[i]<tol:return np.array([a,b])
 return np.r_[rdp(P[:i+1],tol)[:-1],rdp(P[i:],tol)]
loops=[]
for A in paths:
 # split a closed loop around farthest from first point; simplify both arcs.
 j=np.argmax(np.linalg.norm(A-A[0],axis=1));q=np.r_[rdp(A[:j+1],.004)[:-1],rdp(np.r_[A[j:],A[:1]],.004)[:-1]]
 if len(q)>=3:loops.append(q)
print('simplified',sum(len(q) for q in loops),'from',sum(len(q) for q in paths),flush=True)
def inside(P,Q):
 x,y=P[:,0],P[:,1];hit=np.zeros(len(P),bool)
 for a,b in zip(Q,np.roll(Q,-1,axis=0)):
  if abs(a[1]-b[1])>1e-12:hit^=((a[1]>y)!=(b[1]>y))&(x<(b[0]-a[0])*(y-a[1])/(b[1]-a[1])+a[0])
 return hit
def parity(P,loops):
 v=np.zeros(len(P),bool)
 for Q in loops:v^=inside(P,Q)
 return v
D=json.load(open('assembled-stern-adaptive-bottom-hull.json'));V0=np.array(D['vertices']);F0=np.array(D['faces']);rows=json.load(open('adaptive-bottom-boundary-loops.json'));outer=V0[rows[0],:2]
V=[];F=[];weld={}
def vid(p):
 key=tuple(np.round(p,7))
 if key not in weld:weld[key]=len(V);V.append(np.asarray(p))
 return weld[key]
def append(P,F0,flip=False):
 I=[vid(p) for p in P]
 for f in F0:
  q=[I[i] for i in f]
  if len(set(q))==3:F.append(q[::-1] if flip else q)
append(V0,F0)
def triangulate(contours,z,select):
 p=[];edges=[]
 for q in contours:
  n=len(p);p.extend(q.tolist());edges.extend([(n+i,n+(i+1)%len(q)) for i in range(len(q))])
 p2,_,f,*_=delaunay_2d_cdt([Vector(q) for q in p],edges,[],0,1e-7,False);P=np.array(p2,dtype=float);F0=np.array([x for x in f if len(x)==3]);F0=F0[select(P[F0].mean(1))]
 # CDT coordinates float32, map constraint verts back to exact boundaries
 # for shared indices with hull/letter walls.
 allp=np.array(p)
 # Coordinates in mm; matching threshold only removes float32 conversion.
 for i,q in enumerate(P):
  j=np.argmin(np.linalg.norm(allp-q,axis=1))
  if np.linalg.norm(allp[j]-q)<1e-5:P[i]=allp[j]
 return np.c_[P,np.full(len(P),z)],F0
# Original underside floor faces point downward; maintain bottom orientation.
p,f=triangulate([outer]+loops,0,lambda p:inside(p,outer)&~parity(p,loops));append(p,f,True)
p,f=triangulate(loops,.3,lambda p:parity(p,loops));append(p,f,True)
for q in loops:
 p=np.r_[np.c_[q,np.zeros(len(q))],np.c_[q,np.full(len(q),.3)]];f=[];n=len(q)
 for i in range(n):
  j=(i+1)%n;f.extend([(i,j,j+n),(i,j+n,i+n)])
 append(p,f)
V=np.array(V);F=np.array(F);print('combined',len(V),len(F),'added',len(F)-len(F0),flush=True)
Path('hull-with-adaptive-bottom.json').write_text(json.dumps({'vertices':V.tolist(),'faces':F.tolist()},separators=(',',':')))
Path('bottom-adaptive-relief-recipe.json').write_text(json.dumps({'depth':.3,'loops':[q.tolist() for q in loops]},separators=(',',':')))
# Compare only underside new geometry against original below z .3.
def bvh(T):
 P,I=np.unique(T.reshape(-1,3),axis=0,return_inverse=True);return BVHTree.FromPolygons([Vector(x) for x in P],I.reshape(-1,3).tolist(),all_triangles=True)
src=T[np.max(T[:,:,2],axis=1)<.30001];B=bvh(src);U=V[F[len(F0):]];A=bvh(U)
def stat(e):return {'p95':float(np.percentile(e,95)),'max':float(max(e)),'within_0p1':float(np.mean(e<=.1))}
p=np.r_[U.reshape(-1,3),U.mean(1)];q=np.r_[src.reshape(-1,3),src.mean(1)];f=stat(np.array([B.find_nearest(Vector(x))[3] for x in p]));r=stat(np.array([A.find_nearest(Vector(x))[3] for x in q]));print('bottom forward',f,'reverse',r,flush=True)

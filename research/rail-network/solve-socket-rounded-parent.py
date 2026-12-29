"""Trace the rolling center intersection of the measured expanded socket
cylinder and the offset *continuous* rear deck/wall parent (including its
existing 1 mm fillet). Compete 0.1 and 0.2 mm; no separate crossing wedges."""
import os,json,numpy as np,math
from pathlib import Path
from collections import defaultdict
from mathutils import Vector
from mathutils.bvhtree import BVHTree
S=json.load(open('auto-projected-operations-socket.json'))['Sockets'][0];o=np.array(S['Origin']);d=np.array(S['Axis']);R=S['OuterRadius'];u=np.cross(d,[0.,1.,0.]);u/=np.linalg.norm(u);v=np.cross(d,u)
P=json.load(open('rear-deck-analytic-recipe.json'));C=np.array(P['centerXZ']);rr=P['radius'];nw=np.array(P['wallNormalXZ']);W=np.array(P['wallTangentXZ']);tangent=np.array([-nw[1],nw[0]])
T=np.frombuffer(open(os.environ['BENCHY_STL'],'rb').read(),dtype=np.dtype([('n','<f4',(3,)),('v','<f4',(3,3)),('a','<u2')]),offset=84)['v'].astype(float);Q,I=np.unique(T.reshape(-1,3),axis=0,return_inverse=True);tree=BVHTree.FromPolygons([Vector(p)for p in Q],I.reshape(-1,3).tolist(),all_triangles=True)
def parent(p):
 q=p[..., [0,2]];g=q-C;length=np.linalg.norm(g,axis=-1);a=q[...,0]>=C[0];b=(np.sum((q-W)*tangent,axis=-1)>=0)&~a
 dst=np.where(a,q[...,1]-8.5,np.where(b,np.sum((q-W)*nw,axis=-1),rr-length))
 norm=np.where(a[...,None],np.array([0.,1.]),np.where(b[...,None],nw,-g/np.maximum(length[...,None],1e-12)))
 return dst,np.stack([norm[...,0],np.zeros_like(dst),norm[...,1]],axis=-1)
def pos(theta,t,f):return o+t[...,None]*d+(R+f)*(np.cos(theta)[...,None]*u+np.sin(theta)[...,None]*v)
def trace(f):
 n=720;m=420
 th=np.linspace(-math.pi,math.pi,n+1);tt=np.linspace(-1.2,2.22,m+1);A,B=np.meshgrid(th,tt,indexing='ij');G=parent(pos(A,B,f))[0]-f
 # Standard marching squares; interpolate each edge and connect by its
 # shared grid identity, including the periodic theta seam.
 E={};graph=defaultdict(list)
 def edge(i,j,k):
  p0,p1=[((i,j),(i+1,j)),((i+1,j),(i+1,j+1)),((i,j+1),(i+1,j+1)),((i,j),(i,j+1))][k]
  key=tuple(sorted(((p0[0]%n,p0[1]),(p1[0]%n,p1[1]))));a,b=G[p0],G[p1]
  if key not in E:
   A=np.array([th[p0[0]],tt[p0[1]]]);B=np.array([th[p1[0]],tt[p1[1]]]);l=0.;h=1.;ga=a
   for _ in range(24):
    c=(l+h)/2;q=A+(B-A)*c;e=parent(pos(q[0],q[1],f))[0]-f
    if e*ga<=0:h=c
    else:l=c;ga=e
   E[key]=(A+(B-A)*(l+h)/2).tolist()
  return key
 for i,j in zip(*np.where((np.minimum.reduce([G[:-1,:-1],G[1:,:-1],G[1:,1:],G[:-1,1:]])<=0)&(np.maximum.reduce([G[:-1,:-1],G[1:,:-1],G[1:,1:],G[:-1,1:]])>=0))):
  b=np.array([G[i,j],G[i+1,j],G[i+1,j+1],G[i,j+1]]);cross=[k for k in range(4)if b[k]*b[(k+1)%4]<0]
  if len(cross)!=2:continue
  p,q=[edge(i,j,k)for k in cross];graph[p].append(q);graph[q].append(p)
 seen=set();paths=[]
 for k in sorted(graph,key=lambda x:len(graph[x])):
  if k in seen:continue
  p=k;path=[]
  while p not in seen:
   seen.add(p);path.append(E[p]);nxt=[q for q in graph[p]if q not in seen]
   if not nxt:break
   p=nxt[0]
  if len(path)>10:paths.append(np.array(path))
 return paths
def arc(theta,t,f):
 c=pos(theta,t,f);r=np.cos(theta)*u+np.sin(theta)*v;n=parent(c)[1];a=-r;b=-n;dot=np.clip(a@b,-.99999,.99999);angle=math.acos(dot);w=(b-a*dot)/math.sin(angle);z=np.linspace(.02,.98,17)*angle;return c+f*(np.cos(z)[:,None]*a+np.sin(z)[:,None]*w)
results={}
for f in [.1,.2]:
 paths=trace(f);out=[]
 for p in paths:
  scores=[]
  for a,t in p[::3]:
   Q=arc(a,t,f);e=np.array([tree.find_nearest(Vector(x))[3]for x in Q]);scores.append(float(np.percentile(e,95)))
  c=np.array([pos(a,t,f)for a,t in p]);length=np.linalg.norm(np.diff(c,axis=0),axis=1).sum();out.append({'path':p.tolist(),'centerLength':float(length),'sampleP95':scores,'medianP95':float(np.median(scores)),'goodFraction':float(np.mean(np.array(scores)<.015))})
 results[str(f)]=out;print(f,[(round(q['centerLength'],4),round(q['medianP95'],5),round(q['goodFraction'],3),len(q['path']))for q in out],flush=True)
Path('socket-rounded-parent-intersection-evidence.json').write_text(json.dumps(results,separators=(',',':')))

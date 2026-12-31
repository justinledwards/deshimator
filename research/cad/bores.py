"""Trim both inner-wall passages in the native parameter chart using the
projected outer-ring extrusion intersections. Retain the same generating
surface outside the trim; no invented bridge or source triangle is used."""
import numpy as np,json,math
from pathlib import Path
from collections import Counter
from mathutils import Vector
from mathutils.geometry import delaunay_2d_cdt
D=json.load(open('inner-shell-predicted-cap-1.json'));H=json.load(open('projected-hawse-passages.json'));P=np.array(D['vertices']);F=np.array(D['faces']);n=D['ringSize'];m=len(P)//n;grid=P.reshape(m,n,3);outV=P.tolist();outF=F.tolist();weld={tuple(np.round(p,7)):i for i,p in enumerate(P)}
def vid(p):
 key=tuple(np.round(p,7));i=weld.get(key)
 if i is None:i=len(outV);outV.append(np.asarray(p).tolist());weld[key]=i
 return i
def evalUV(p):
 a,b=p;i=int(math.floor(a))%m;k=min(n-2,max(0,int(math.floor(b))));s=a-math.floor(a);t=b-k;A=grid[i,k];B=grid[(i+1)%m,k];C=grid[(i+1)%m,k+1];D=grid[i,k+1];return A*(1-s)+B*(s-t)+C*t if s>=t else A*(1-t)+C*s+D*(t-s)
def inside(Q,P):
 x,y=Q.T;hit=np.zeros(len(Q),bool)
 for a,b in zip(P,np.roll(P,-1,axis=0)):
  if abs(b[1]-a[1])>1e-12:hit^=((a[1]>y)!=(b[1]>y))&(x<(b[0]-a[0])*(y-a[1])/(b[1]-a[1])+a[0])
 return hit
def clear(p,ring,axis):
 # An interior knot can be outside the trim in UV yet inside the actual
 # cylinder in 3D. Constrain the chart in both spaces before triangulation.
 axis=axis/np.linalg.norm(axis)
 u=ring-np.outer(ring@axis,axis)
 o=u.mean(axis=0)
 a=p-np.dot(p,axis)*axis
 return np.linalg.norm(a-o)>np.median(np.linalg.norm(u-o,axis=1))*1.002
for h in H['rings']:
 q=np.array(h['innerChart']);real=np.array(h['inner']);lo=np.floor(q.min(0)).astype(int)-1;hi=np.ceil(q.max(0)).astype(int)+1;assert lo[0]>0 and hi[0]<m-1 and lo[1]>0 and hi[1]<n-1
 # The region is trimmed in the existing chart. Retain every original grid
 # face outside this local excision, and share all its perimeter vertices.
 def excise(f):
  z=np.c_[np.array(f)//n,np.array(f)%n];return np.all(z>=lo)&np.all(z<=hi)
 outF=[f for f in outF if not(len(f)==3 and max(f)<len(P) and excise(f))]
 coords=[];ref={};edges=[];idx={}
 def add(p,v):
  k=tuple(np.round(p,8));i=idx.get(k)
  if i is None:i=len(coords);coords.append(list(p));idx[k]=i;ref[i]=v
  return i
 boundary=[]
 for i in range(lo[0],hi[0]+1):boundary.append([i,lo[1]])
 for k in range(lo[1]+1,hi[1]+1):boundary.append([hi[0],k])
 for i in range(hi[0]-1,lo[0]-1,-1):boundary.append([i,hi[1]])
 for k in range(hi[1]-1,lo[1],-1):boundary.append([lo[0],k])
 bb=[add(p,grid[p[0],p[1]])for p in boundary];edges.extend(zip(bb,bb[1:]+bb[:1]));hh=[add(p,v)for p,v in zip(q,real)];edges.extend(zip(hh,hh[1:]+hh[:1]))
 for i in range(lo[0]+1,hi[0]):
  for k in range(lo[1]+1,hi[1]):
   p=np.array([i,k]);
   if not inside(p[None,:],q)[0] and clear(grid[i,k],real,np.array(h["axis"])):add(p,grid[i,k])
 U,_,ff,orig,*_=delaunay_2d_cdt([Vector(p)for p in coords],edges,[],0,1e-8,True);U=np.array(U);ff=np.array([f for f in ff if len(f)==3]);mids=U[ff].mean(1);ff=ff[~inside(mids,q)]
 W=[evalUV(p)for p in U]
 for i,ids in enumerate(orig):
  if ids:W[i]=ref[ids[0]]
 remap=[vid(p)for p in W]
 for f in ff:
  a,b,c=U[f];cross=(b[0]-a[0])*(c[1]-a[1])-(b[1]-a[1])*(c[0]-a[0]);ids=[remap[i]for i in f];outF.append(ids if cross>0 else ids[::-1])
 print('cut chart',lo.tolist(),hi.tolist(),'new triangles',len(ff),flush=True)
# Join already generated cylinders using the exact trimmed inner ring.
r=[vid(v)for v in H['vertices']];outF.extend([[r[i]for i in f]for f in H['faces']]);E=Counter(tuple(sorted((a,b)))for f in outF for a,b in zip(f,f[1:]+f[:1]));counts=Counter(E.values());print('edge incidence',dict(counts),'expected 400 shell-end and 144 outer-bore edges',flush=True)
Path('inner-shell-hawse-trimmed.json').write_text(json.dumps({'vertices':outV,'faces':outF,'edgeCounts':dict(counts),'scope':'Provisional inner parent with projected hawse openings and shared passage edges; outer hull/rail/deck not yet merged.'},separators=(',',':')))

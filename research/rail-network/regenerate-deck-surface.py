"""Regenerate the deck from its three-plane/two-fillet analytic profile and
observed trim path; no input mesh is read. This is a trimmed parametric face,
not a completed solid. The full hull must share the boundary when joined."""
import json,math,numpy as np
from pathlib import Path
from mathutils import Vector
from mathutils.geometry import delaunay_2d_cdt
D=json.load(open('deck-trim-outlines.json'));K=json.load(open('automatic-deck-recipe.json'));R=json.load(open('native-construction-recipe.json'));L=np.array(K['longitudinal']);C=np.array(K['cross']);U=np.array(K['up']);P=np.array(D['loops'][0]['points']);
# Retain physically recovered trim, simplify exact line portions within a
# small, model-relative sag limit. Sample the generating surface separately.
def rdp(p,t):
 if len(p)<3:return p
 a,b=p[0],p[-1];v=b-a;u=np.clip(((p-a)@v)/max(v@v,1e-30),0,1);e=np.linalg.norm(p-(a+u[:,None]*v),axis=1);j=int(np.argmax(e));return np.r_[rdp(p[:j+1],t)[:-1],rdp(p[j:],t)] if e[j]>t else np.array([a,b])
j=int(np.argmax(np.linalg.norm(P-P[0],axis=1)));P=np.r_[rdp(P[:j+1],.002)[:-1],rdp(np.r_[P[j:],P[:1]],.002)[:-1]]
# Pocket and tilted sleeve intersect the level deck. Use the known projected
# cutting quadrilateral, and exact oblique cylinder/plane intersection.
q=np.array(R['features']['pocket-84']['parameters']['Corners']);holes=[np.c_[q@L,q@C]]
s=R['pendingHullSockets'][0];o=np.array(s['Origin']);ax=np.array(s['Axis']);u=np.cross(ax,[0.,1.,0.]);u/=np.linalg.norm(u);v=np.cross(ax,u);t=np.linspace(0,2*math.pi,128,endpoint=False);p=o+s['OuterRadius']*(np.cos(t)[:,None]*u+np.sin(t)[:,None]*v);p+=(8.500000479-p@U)[:,None]/(ax@U)*ax;holes.append(np.c_[p@L,p@C])
# Cabin floor is a separate planar support, not the exterior foredeck ramp.
cabin=next(v['parameters']['BaseCorners'] for v in R['features'].values() if v['kind']=='stepped_cavity');cabin=np.array(cabin);cabinXY=np.c_[cabin@L,cabin@C];holes.append(cabinXY)
def inside(p,poly):
 x=p[:,0];y=p[:,1];hit=np.zeros(len(p),bool)
 for a,b in zip(poly,np.roll(poly,-1,axis=0)):
  if abs(b[1]-a[1])>1e-12:hit^=((a[1]>y)!=(b[1]>y))&(x<(b[0]-a[0])*(y-a[1])/(b[1]-a[1])+a[0])
 return hit
# Add constraints at true tangent transitions and along curved spans. This
# is adaptive tessellation of one deck profile, not an extra fit to the mesh.
lines=[]
for arc in K['arcs']:
 lo,hi=arc['tangentStart'][0],arc['tangentEnd'][0];lines.extend(np.linspace(lo,hi,19))
# Split the actual outer and hole boundaries at vertical constraint lines,
# then connect intervals that are inside the physical deck footprint.
paths=[P]+holes;vertices=[];edges=[];lookup={}
def vid(q):
 k=tuple(np.round(q,9));i=lookup.get(k)
 if i is None:i=len(vertices);lookup[k]=i;vertices.append(np.array(q))
 return i
for poly in paths:
 for a,b in zip(poly,np.roll(poly,-1,axis=0)):
  values=[0.,1.]
  if abs(b[0]-a[0])>1e-11:values.extend((x-a[0])/(b[0]-a[0])for x in lines if min(a[0],b[0])+1e-9<x<max(a[0],b[0])-1e-9)
  values=sorted(set(values));ids=[vid(a+(b-a)*u)for u in values];edges.extend(zip(ids,ids[1:]))
for x in lines:
 ids=sorted([i for i,q in enumerate(vertices)if abs(q[0]-x)<1e-8],key=lambda i:vertices[i][1]);
 for i,j in zip(ids,ids[1:]):
  m=np.array([(vertices[i]+vertices[j])/2]);
  if inside(m,P)[0] and not any(inside(m,h)[0]for h in holes):edges.append((i,j))
V2,_,F,*_=delaunay_2d_cdt([Vector(p)for p in vertices],edges,[],0,1e-7,True);V2=np.array(V2);F=np.array([f for f in F if len(f)==3]);m=V2[F].mean(1);F=F[inside(m,P)&~np.any([inside(m,h)for h in holes],axis=0)]
X=V2[:,0];z=np.full(len(X),np.nan);ar=K['arcs'];ps=K['planes']
for i,p in enumerate(ps):
 lo=ar[i-1]['tangentEnd'][0]if i else -1e6;hi=ar[i]['tangentStart'][0]if i<len(ar)else 1e6;m=(X>=lo)&(X<=hi);z[m]=p['slope']*X[m]+p['intercept']
for a in ar:
 lo,hi=a['tangentStart'][0],a['tangentEnd'][0];m=(X>=lo)&(X<=hi);cx,cz=a['center'];z[m]=cz-a['sign']*np.sqrt(np.maximum(0,a['radius']**2-(X[m]-cx)**2))
V=X[:,None]*L+V2[:,1,None]*C+z[:,None]*U;assert not np.any(np.isnan(V));base=len(V);V=np.r_[V,cabin];F=np.r_[F,[[base,base+1,base+2],[base,base+2,base+3]]];Path('regenerated-deck-surface.json').write_text(json.dumps({'vertices':V.tolist(),'faces':F.tolist(),'trimLoops':[p.tolist()for p in paths],'profile':K,'cabinFloor':cabin.tolist(),'scope':'parametric exterior deck plus separately flat cabin floor, not yet joined'},separators=(',',':')));print('deck vertices',len(V),'tris',len(F),'trim vertices',len(P),flush=True)

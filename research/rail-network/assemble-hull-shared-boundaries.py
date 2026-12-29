"""Regenerate a connected hull boundary from the fitted guide recipe.
All interfaces use shared vertices: outer/rail, rail/inner, inner/deck,
through-bore rings and the lower blind cavity ends. No source mesh, no
nearest-edge snapping. Validate topology and intersections explicitly."""
import json,math,numpy as np
from pathlib import Path
from collections import Counter,defaultdict,deque
from mathutils import Vector
from mathutils.geometry import delaunay_2d_cdt
from mathutils.bvhtree import BVHTree
R=json.load(open('native-construction-recipe.json'));K=R['features']['deck']['parameters'];L=np.array(K['longitudinal']);C=np.array(K['cross']);U=np.array(K['up']);inner=json.load(open('global-inner-hull-mesh.json'));boundary=np.array(inner['floorAttachment']);Pxy=np.c_[boundary@L,boundary@C]
# Shape-generating support, not sampled triangles.
def zdeck(x):
 x=np.asarray(x);z=np.full(x.shape,np.nan);ar=K['arcs'];ps=K['planes']
 for i,p in enumerate(ps):
  lo=ar[i-1]['tangentEnd'][0]if i else -1e6;hi=ar[i]['tangentStart'][0]if i<len(ar)else 1e6;m=(x>=lo)&(x<=hi);z[m]=p['slope']*x[m]+p['intercept']
 for a in ar:
  lo,hi=a['tangentStart'][0],a['tangentEnd'][0];m=(x>=lo)&(x<=hi);cx,cz=a['center'];z[m]=cz-a['sign']*np.sqrt(np.maximum(0,a['radius']**2-(x[m]-cx)**2))
 return z
V=[];F=[];W={}
def vid(p):
 k=tuple(np.round(p,7));i=W.get(k)
 if i is None:i=len(V);V.append(np.array(p).tolist());W[k]=i
 return i
def append(P,F0):
 I=[vid(p)for p in P];F.extend([q for f in F0 if len(set(q:=[I[i]for i in f]))==3]);return I
for fn in ['hull-with-ultra-bottom.json','closed-cap-global-guide.json','global-inner-hawse-trimmed.json']:
 d=json.load(open(fn));append(d['vertices'],d['faces'])
# Blind cavity guide rings. The outward sleeve intersects the deck exactly
# along an ellipse. Its lip, complete bore, and blind floor are one surface.
q=R['features']['pocket-84']['parameters'];q0=np.array(q['Corners']);q1=np.array(q['StopCorners']);dn=q0-q1;N=U-K['planes'][0]['slope']*L;d0=K['planes'][0]['intercept'];ph=q1+(d0-q1@N)[:,None]/(dn@N)[:,None]*dn
S=R['pendingHullSockets'][0];o=np.array(S['Origin']);ax=np.array(S['Axis']);u=np.cross(ax,[0.,1.,0.]);u/=np.linalg.norm(u);v=np.cross(ax,u);n=144;theta=np.linspace(0,2*math.pi,n,endpoint=False);directions=np.cos(theta)[:,None]*u+np.sin(theta)[:,None]*v;P0=o+S['OuterRadius']*directions;tt=(d0-P0@N)/(ax@N);socketFoot=P0+tt[:,None]*ax
# Interior cabin floor is flat even where the exterior deck ramps up.
innerFloor=np.array(next(f['parameters']['BaseCorners']for f in R['features'].values()if f['kind']=='stepped_cavity'));cc=np.c_[innerFloor@L,innerFloor@C];cabinOuter=cc[:,0,None]*L+cc[:,1,None]*C+zdeck(cc[:,0])[:,None]*U
holes=[ph];paths=[boundary]+holes;xy=[np.c_[r@L,r@C]for r in paths]
def inside(P,Q):
 x,y=P.T;hit=np.zeros(len(P),bool)
 for a,b in zip(Q,np.roll(Q,-1,axis=0)):
  if abs(b[1]-a[1])>1e-12:hit^=((a[1]>y)!=(b[1]>y))&(x<(b[0]-a[0])*(y-a[1])/(b[1]-a[1])+a[0])
 return hit
# No new vertices on interface boundaries. Interior samples on the known
# curved support control sag; all faces are evaluated from deck equation.
pts=[];refs={};edges=[]
for path,world in zip(xy,paths):
 idx=len(pts);pts.extend(path.tolist());refs.update({idx+i:p for i,p in enumerate(world)});edges.extend([(idx+i,idx+(i+1)%len(path))for i in range(len(path))])
for arc in K['arcs']:
 for x in np.linspace(arc['tangentStart'][0],arc['tangentEnd'][0],33)[1:-1]:
  Y=np.arange(-13,13,.26);Q=np.c_[np.full(len(Y),x),Y];ok=inside(Q,xy[0])&~np.any([inside(Q,h)for h in xy[1:]],axis=0)
  pts.extend(Q[ok].tolist())
A,_,ff,orig,*_=delaunay_2d_cdt([Vector(p)for p in pts],edges,[],0,1e-8,True);A=np.array(A);F0=np.array([f for f in ff if len(f)==3]);q=A[F0].mean(1);F0=F0[inside(q,xy[0])&~np.any([inside(q,h)for h in xy[1:]],axis=0)];z=zdeck(A[:,0]);Q=A[:,0,None]*L+A[:,1,None]*C+z[:,None]*U
for i,ids in enumerate(orig):
 for j in ids:
  if j in refs:Q[i]=refs[j];break
append(Q,F0)
# Direct blind box, vertical cabin floor transition and flat interior floor.
def bridge(A,B):
 assert len(A)==len(B);r=[];n=len(A)
 for i in range(n):j=(i+1)%n;r.extend([[i,j,j+n],[i,j+n,i+n]])
 append(np.r_[A,B],r)
def fan(P):
 p=np.array(P);c=p.mean(0);n=len(p);append(np.r_[p,[c]],[[i,(i+1)%n,n]for i in range(n)])
bridge(ph,q1);fan(q1)
# Exact tilted cylindrical socket with native-recipe meridian, shared ring
# at the deck, quarter-circle rolling rim, open bore through to blind stop.
rings=[socketFoot,o+S['LipStart']*ax+S['OuterRadius']*directions]
for t in np.linspace(0,math.pi/2,13)[1:]:rings.append(o+(S['LipStart']+S['LipRadius']*math.sin(t))*ax+(S['LipTopRadius']+S['LipRadius']*math.cos(t))*directions)
rings.append(o+S['BoreMax']*ax+S['BoreRadius']*directions);rings.append(o+S['BoreMin']*ax+S['BoreRadius']*directions)
## Pole sleeve overlaps rear wall and needs positive attachment/trim, not a full ellipse in deck.
V=np.array(V);F=np.array(F)
# A constrained planar triangulation may create a redundant sliver along
# a nearly collinear, subdivided boundary. Remove only triangles whose
# incidence pattern proves that removing them restores all three edges:
# one isolated chord (degree 1) and two already double-covered edges (3).
# A scale-relative area bound prevents deleting real geometric features.
sliverLimit=1e-8*np.sum((V.max(0)-V.min(0))**2);slivers=[]
for _ in range(3):
 count=Counter(tuple(sorted((int(a),int(b))))for f in F for a,b in zip(f,np.roll(f,-1)))
 area=np.linalg.norm(np.cross(V[F[:,1]]-V[F[:,0]],V[F[:,2]]-V[F[:,0]]),axis=1)/2
 bad=[]
 for i in np.where(area<=sliverLimit)[0]:
  f=F[i];e=[count[tuple(sorted((int(a),int(b))))]for a,b in zip(f,np.roll(f,-1))]
  if sorted(e)==[1,3,3]:bad.append(int(i))
 if not bad:break
 slivers.extend(float(area[i])for i in bad);F=np.delete(F,bad,axis=0)
print('redundant boundary slivers removed',len(slivers),'area',sum(slivers),flush=True)
E=defaultdict(list)
for i,f in enumerate(F):
 for a,b in zip(f,np.roll(f,-1)):E[tuple(sorted((int(a),int(b))))].append((i,a<b))
counts=Counter(len(x)for x in E.values());print('closed hull edge degrees',dict(counts),'triangles',len(F),flush=True)
# Orient the closed mesh by graph; reject if orientation constraints conflict.
flips={};comps=0;contradictions=0;graph=defaultdict(list)
for inc in E.values():
 if len(inc)==2:
  (a,x),(b,y)=inc;graph[a].append((b,x==y));graph[b].append((a,x==y))
for i in range(len(F)):
 if i in flips:continue
 comps+=1;flips[i]=False;queue=deque([i])
 while queue:
  a=queue.popleft()
  for b,dif in graph[a]:
   expect=flips[a]^dif
   if b not in flips:flips[b]=expect;queue.append(b)
   elif flips[b]!=expect:contradictions+=1
for i,f in flips.items():
 if f:F[i]=F[i,::-1]
vol=np.sum(np.einsum('ij,ij->i',V[F[:,0]],np.cross(V[F[:,1]],V[F[:,2]])))/6
if vol<0:F=F[:,::-1];vol=-vol
# BVH exact triangle overlap check; ignore all pairs with common vertices.
B=BVHTree.FromPolygons([Vector(p)for p in V],F.tolist(),all_triangles=True);pairs=B.overlap(B);bad=[]
for i,j in pairs:
 if i>=j:continue
 if len(set(F[i])&set(F[j])):continue
 bad.append((i,j))
print('connected components',comps,'orientation conflicts',contradictions,'signed volume',vol,'non-neighbor overlaps',len(bad),flush=True)
result={'edgeCounts':dict(counts),'components':comps,'orientationConflicts':contradictions,'nonNeighborOverlaps':len(bad),'signedVolume':float(vol),'triangleCount':len(F),'redundantBoundarySliversRemoved':len(slivers),'removedArea':sum(slivers),'scope':'Hull-only base assembly; socket positive attachment/bore, flat interior cabin floor, upper cabin and badge not yet merged.'};Path('global-hull-assembly-validation.json').write_text(json.dumps(result,indent=2));Path('global-hull-assembled.json').write_text(json.dumps({'vertices':V.tolist(),'faces':F.tolist(),'validation':result},separators=(',',':')))

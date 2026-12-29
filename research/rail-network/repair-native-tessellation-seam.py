"""Close the microscopic tessellation seam of the already valid BRep. No
shape reconstruction: triangulate only closed open-edge loops smaller than
measured tessellation uncertainty area. Log the added area and reject
anything larger than the relative tolerance."""
import json,numpy as np,collections,os
from collections import deque
from mathutils import Vector
from mathutils.geometry import tessellate_polygon
D=json.load(open(os.environ.get('NATIVE_MESH','construction-replay-trim-first/engrave-10.json')));P0=np.array(D['vertices']);F0=np.array(D['faces']);_,first,I=np.unique(np.round(P0,7),axis=0,return_index=True,return_inverse=True);P=P0[first];F=I[F0].tolist();E=collections.defaultdict(list)
for i,f in enumerate(F):
 for a,b in zip(f,f[1:]+f[:1]):E[tuple(sorted((a,b)))].append((a,b))
G=collections.defaultdict(list)
for k,v in E.items():
 if len(v)==1:a,b=v[0];G[b].append(a)
 elif len(v)!=2:raise RuntimeError('nonmanifold edge before seam correction')
print('open edges',len(G),flush=True);seen=set();added=[];area_total=0
for a in G:
 if a in seen:continue
 path=[a];i=a
 while True:
  seen.add(i)
  if len(G[i])!=1:raise RuntimeError('ambiguous seam')
  j=G[i][0]
  if j==a:break
  if j in seen:raise RuntimeError('unclosed seam')
  path.append(j);i=j
 q=P[path];tris=tessellate_polygon([[Vector(x)for x in q]]);ids={tuple(Vector(x)):k for x,k in zip(q,path)};FF=[[path[x] if isinstance(x,int) else ids[tuple(x)]for x in f]for f in tris];A=P[FF];area=float(np.linalg.norm(np.cross(A[:,1]-A[:,0],A[:,2]-A[:,0]),axis=1).sum()/2);print('seam loop',len(path),'fill area',area,flush=True)
 if area>.005:raise RuntimeError('not a microscopic tessellation seam')
 # Ensure each patch border is directed opposite the source triangle.
 def bad(faces):
  return sum((b,a) in {(x,y)for v in E.values()if len(v)==1 for x,y in v} for f in faces for a,b in zip(f,f[1:]+f[:1]))
 if bad(FF)<bad([f[::-1]for f in FF]):FF=[f[::-1]for f in FF]
 F.extend(FF);added.extend(FF);area_total+=area
E2=collections.Counter(tuple(sorted((a,b)))for f in F for a,b in zip(f,f[1:]+f[:1]));print('edge incidence',collections.Counter(E2.values()),'added faces',len(added),'area',area_total,flush=True);assert all(v==2 for v in E2.values());edge_dir=collections.defaultdict(list)
for i,f in enumerate(F):
 for a,b in zip(f,f[1:]+f[:1]):edge_dir[tuple(sorted((a,b)))].append((i,a<b))
graph=collections.defaultdict(list)
for (a,x),(b,y) in edge_dir.values():graph[a].append((b,x==y));graph[b].append((a,x==y))
flips={};conflicts=0
for i in range(len(F)):
 if i in flips:continue
 flips[i]=False;queue=deque([i])
 while queue:
  a=queue.popleft()
  for b,d in graph[a]:
   e=flips[a]^d
   if b not in flips:flips[b]=e;queue.append(b)
   elif flips[b]!=e:conflicts+=1
assert conflicts==0
for i,f in flips.items():
 if f:F[i]=F[i][::-1]
print('orientation corrected',sum(flips.values()),'faces',flush=True)
json.dump({'vertices':P.tolist(),'faces':F,'seamTriangleCount':len(added),'seamArea':area_total},open('native-upper-seam-corrected.json','w'),separators=(',',':'))

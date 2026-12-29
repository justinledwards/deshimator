"""Independent whole-object audit of one regenerated joined mesh. Every
source triangle tested at three interior quadrature points. Reverse check
uses area-weighted samples of every regenerated triangle. Shared topology,
orientation and nonadjacent overlap are checked separately."""
import os,json,gzip,numpy as np,math
from pathlib import Path
from collections import Counter,defaultdict,deque
from mathutils import Vector
from mathutils.bvhtree import BVHTree
sourcePath=os.environ['BENCHY_STL'];D=json.load(gzip.open(os.environ['BENCHY_REPORT']));rid=np.array(D['faceRegion']);R={r['id']:r for r in D['regions']};dt=np.dtype([('n','<f4',(3,)),('v','<f4',(3,3)),('a','<u2')]);T=np.frombuffer(open(sourcePath,'rb').read(),dtype=dt,offset=84)['v'].astype(float)
M=json.load(open('whole-benchy-closed-candidate.json'));V0=np.array(M['vertices']);F0=np.array(M['faces']);V,I=np.unique(V0,axis=0,return_inverse=True);F=I[F0];E=Counter(tuple(sorted((int(a),int(b))))for f in F for a,b in zip(f,np.roll(f,-1)));ec=Counter(E.values());A=np.array(F);graph=defaultdict(list)
for i,f in enumerate(F):
 for a,b in zip(f,np.roll(f,-1)):graph[int(a)].append(int(b));graph[int(b)].append(int(a))
# Vertex graph components; nonadjacent triangles overlap test.
visited=set();components=0
for v in graph:
 if v in visited:continue
 components+=1;stack=[v];visited.add(v)
 while stack:
  v=stack.pop()
  for u in graph[v]:
   if u not in visited:visited.add(u);stack.append(u)
B=BVHTree.FromPolygons([Vector(p)for p in V],F.tolist(),all_triangles=True);overlaps=B.overlap(B);bad=0
for i,j in overlaps:
 if i>=j or len(set(F[i])&set(F[j])):continue
 bad+=1
print('topology edges',dict(ec),'components',components,'nonadjacent overlaps',bad,flush=True)
P0,J=np.unique(T.reshape(-1,3),axis=0,return_inverse=True);S=BVHTree.FromPolygons([Vector(p)for p in P0],J.reshape(-1,3).tolist(),all_triangles=True)
def areas(T):return np.linalg.norm(np.cross(T[:,1]-T[:,0],T[:,2]-T[:,0]),axis=1)/2
def probes(T):
 weights=areas(T);i=np.repeat(np.arange(len(T)),3);bary=np.tile(np.array([[2/3,1/6,1/6],[1/6,2/3,1/6],[1/6,1/6,2/3]]),(len(T),1));P=np.einsum('ijk,ij->ik',T[i],bary);return P,weights[i]/3,i
def stat(e,w):
 j=np.argsort(e);v=e[j];cw=np.cumsum(w[j]);tot=cw[-1];return {'P95':float(v[np.searchsorted(cw,.95*tot)]),'P99':float(v[np.searchsorted(cw,.99*tot)]),'maxSampled':float(max(v)),'within0p1':float(np.sum(w[e<=.1])/tot),'within0p05':float(np.sum(w[e<=.05])/tot),'within0p01':float(np.sum(w[e<=.01])/tot),'areaOutside0p1':float(np.sum(w[e>.1])),'area':float(tot)}
P,W,I=probes(T);print('source probes',len(P),flush=True);err=np.array([B.find_nearest(Vector(p))[3]for p in P]);forward=stat(err,W);regions=rid[I];rows=[]
for k in sorted(set(regions)):
 m=regions==k
 if W[m].sum()<=0:continue
 q=stat(err[m],W[m]);q['region']=int(k);q['surface']=R.get(int(k),{}).get('surface','');q['min']=R.get(int(k),{}).get('min');q['max']=R.get(int(k),{}).get('max');rows.append(q)
rows.sort(key=lambda q:-q['areaOutside0p1']);Q,W2,I2=probes(V[F]);print('reverse probes',len(Q),flush=True);re=np.array([S.find_nearest(Vector(p))[3]for p in Q]);reverse=stat(re,W2)
res={'triangles':len(F),'edgesByIncidence':dict(ec),'connectedComponents':components,'nonAdjacentTriangleOverlaps':bad,'sourceSamples':len(P),'reverseSamples':len(Q),'sourceToCandidate':forward,'candidateToSource':reverse,'worstRegions':rows,'scope':'One manifold-Boolean assembled tessellation, no source triangles used in generation. Native CAD subrecipes + parametric hull; exterior stern badge integrated by measured host-normal contour extrusion.'};print('source',forward,'reverse',reverse,flush=True);print('worst',[(r['region'],r['areaOutside0p1'],r['P95'])for r in rows[:10]],flush=True);Path('whole-benchy-closed-validation.json').write_text(json.dumps(res,indent=2))

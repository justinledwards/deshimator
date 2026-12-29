"""Automatically rank contiguous source residual hotspots for closed
assembly validation. Area-weighted signed error, connected feature
neighborhoods and candidate operations, not user-selected ROIs. Candidate
hints are hypotheses; require projected-support and held-out validation."""
import os,gzip,json,numpy as np
from pathlib import Path
from collections import defaultdict,Counter
from mathutils import Vector
from mathutils.bvhtree import BVHTree
T=np.frombuffer(open(os.environ['BENCHY_STL'],'rb').read(),dtype=np.dtype([('n','<f4',(3,)),('v','<f4',(3,3)),('a','<u2')]),offset=84)['v'].astype(float);report=json.load(gzip.open(os.environ['BENCHY_REPORT']));rid=np.array(report['faceRegion']);regions={q['id']:q for q in report['regions']}
D=json.load(open(os.environ.get('CANDIDATE','whole-benchy-closed-candidate.json')));V=np.array(D['vertices']);F=np.array(D['faces']);B=BVHTree.FromPolygons([Vector(q)for q in V],F.tolist(),all_triangles=True)
n=np.cross(T[:,1]-T[:,0],T[:,2]-T[:,0]);area=np.linalg.norm(n,axis=1)/2;n/=np.maximum(2*area[:,None],1e-14);q=T.mean(1);diagonal=np.linalg.norm(T.reshape(-1,3).max(0)-T.reshape(-1,3).min(0));threshold=diagonal*.00015
error=np.zeros(len(T));signed=np.zeros(len(T))
for i,p in enumerate(q):
 hit=B.find_nearest(Vector(p));error[i]=hit[3];signed[i]=np.dot(np.array(hit[0])-p,n[i])
# Connect significant-error triangles by exact geometric adjacency, with
# a one-ring bridge only when neighboring signed errors remain meaningful.
P,I=np.unique(T.reshape(-1,3),axis=0,return_inverse=True);faces=I.reshape(-1,3);edges=defaultdict(list)
for i,f in enumerate(faces):
 for a,b in [(f[0],f[1]),(f[1],f[2]),(f[2],f[0])]:edges[tuple(sorted((int(a),int(b))))].append(i)
active=error>threshold;graph=defaultdict(set);neighbor=defaultdict(set)
for inc in edges.values():
 for i in inc:
  if active[i]:
   for j in inc:
    if i!=j:
     neighbor[i].add(j)
     if active[j]:graph[i].add(j)
seen=set();out=[]
for i in np.where(active)[0]:
 if i in seen:continue
 stack=[int(i)];seen.add(int(i));cluster=[]
 while stack:
  k=stack.pop();cluster.append(k)
  for j in graph[k]:
   if j not in seen:stack.append(j);seen.add(j)
 ix=np.array(cluster);a=area[ix].sum()
 if a<.004:continue
 e=error[ix];w=area[ix];j=np.argsort(e);cw=np.cumsum(w[j]);p95=e[j[np.searchsorted(cw,.95*a)]];rp=defaultdict(float);nb=defaultdict(float)
 for k in ix:
  rp[int(rid[k])]+=area[k]
  for p in neighbor[k]:
   if p not in seen:nb[int(rid[p])]+=area[p]
 s=signed[ix];pos=float(w[s>0].sum()/a);neg=float(w[s<0].sum()/a);types=Counter(regions.get(r,{}).get('surface','unknown')for r in nb);hint='re-evaluate guide/parent alignment' if min(pos,neg)>.18 else 'project parent intersection and test fillet/offset' if len(nb)>1 else 'refit local surface or tessellation'
 out.append({'triangles':len(ix),'area':float(a),'centroid':np.average(q[ix],axis=0,weights=w).tolist(),'bounds':[T[ix].reshape(-1,3).min(0).tolist(),T[ix].reshape(-1,3).max(0).tolist()],'P95':float(p95),'max':float(e.max()),'integratedSquaredError':float(np.sum(e*e*w)),'outwardFraction':pos,'inwardFraction':neg,'regionArea':sorted(rp.items(),key=lambda x:-x[1])[:8],'neighborTypes':dict(types),'nextHypothesis':hint})
out.sort(key=lambda q:-q['integratedSquaredError']);Path('automatic-residual-hotspots.json').write_text(json.dumps({'threshold':float(threshold),'clusterCount':len(out),'clusters':out},indent=2))
for i,r in enumerate(out[:10]):print(i+1,'area',round(r['area'],4),'P95',round(r['P95'],4),'center',np.round(r['centroid'],3),'regions',r['regionArea'][:3],'hypothesis',r['nextHypothesis'],flush=True)

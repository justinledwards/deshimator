import os
"""Exact shared triangle edges provide a continuous guide, not parallel offsets."""
import numpy as np,gzip,json
from collections import defaultdict
from pathlib import Path
dt=np.dtype([('normal','<f4',(3,)),('v','<f4',(3,3)),('attr','<u2')])
T=np.frombuffer(open(os.environ['BENCHY_STL'],'rb').read(),dtype=dt,offset=84)['v'].astype(float)
R=json.load(gzip.open(Path(os.environ.get('BENCHY_REPORT','../meshfeatures/results/benchy.json.gz'))));rid=np.array(R['faceRegion'])
# Face groups only to keep the memory budget small. Exact float representations.
support=[576,31,38,39];ids=np.flatnonzero(np.isin(rid,support+[324]));P,I=np.unique(T[ids].reshape(-1,3),axis=0,return_inverse=True);F=I.reshape(-1,3)
E=defaultdict(set)
for i,(a,b,c) in enumerate(F):
 for u,v in [(a,b),(b,c),(c,a)]:
  if u!=v:E[tuple(sorted((int(u),int(v))))].add(int(rid[ids[i]]))
g=defaultdict(set)
for (a,b),z in E.items():
 if 324 in z and any(i in z for i in support):g[a].add(b);g[b].add(a)
seen=set();paths=[]
for a in sorted(g,key=lambda i:(len(g[i])==2,i)):
 for b in sorted(g[a]):
  if tuple(sorted((a,b))) in seen:continue
  q=[a];u,v=a,b
  while True:
   seen.add(tuple(sorted((u,v))));q.append(v)
   ns=[n for n in sorted(g[v]) if tuple(sorted((v,n))) not in seen]
   if len(g[v])!=2 or not ns:break
   u,v=v,ns[0]
  A=P[q];L=np.linalg.norm(np.diff(A,axis=0),axis=1).sum()
  paths.append({'length':float(L),'points':A.tolist()})
paths.sort(key=lambda q:-q['length'])
for p in paths[:10]:
 A=np.array(p['points']);print('chain',p['length'],len(A),A[0],A[-1],A.min(0),A.max(0))
json.dump(paths,open('hull-combined-contact-paths.json','w'),separators=(',',':'))

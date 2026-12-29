import os
import json,gzip,numpy as np
from pathlib import Path
from collections import defaultdict,Counter
dt=np.dtype([('normal','<f4',(3,)),('v','<f4',(3,3)),('attr','<u2')])
T=np.frombuffer(open(os.environ['BENCHY_STL'],'rb').read(),dtype=dt,offset=84)['v'].astype(float);r=json.load(gzip.open(Path(os.environ.get('BENCHY_REPORT','../meshfeatures/results/benchy.json.gz'))));rid=np.array(r['faceRegion'])
P,I=np.unique(T[rid==104].reshape(-1,3),axis=0,return_inverse=True);F=I.reshape(-1,3)
E=Counter(tuple(sorted((int(a),int(b)))) for f in F for a,b in zip(f,np.roll(f,-1)) if a!=b);g=defaultdict(set)
for (a,b),n in E.items():
 if n==1:g[a].add(b);g[b].add(a)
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
  paths.append({'length':float(L),'closed':q[0]==q[-1],'points':A.tolist()})
paths.sort(key=lambda q:-q['length']);print([(p['length'],p['closed'],len(p['points'])) for p in paths[:10]])
json.dump(paths,open('bottom-contact-paths.json','w'),separators=(',',':'))

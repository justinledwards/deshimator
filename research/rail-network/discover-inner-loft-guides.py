"""Extract connected guide evidence from automatically discovered inner wall
and adjacent cap/deck transitions. Keep breaks (bores and actual missing
connections), never silently fabricate a full loop from classifier fragments."""
import os,json,gzip,numpy as np
from pathlib import Path
from collections import defaultdict
D=json.load(open('discovered-shell-operations.json'));g=D['shellCandidates'][0];deck=D['deckCandidates'][0];floor=deck['blend'];top=[i for i in g['commonBlendCandidates'] if i!=floor]
dt=np.dtype([('normal','<f4',(3,)),('v','<f4',(3,3)),('attr','<u2')]);T=np.frombuffer(open(os.environ['BENCHY_STL'],'rb').read(),dtype=dt,offset=84)['v'].astype(float);rid=np.array(json.load(gzip.open(os.environ['BENCHY_REPORT']))['faceRegion'])
P,I=np.unique(T.reshape(-1,3),axis=0,return_inverse=True);F=I.reshape(-1,3)
A=defaultdict(set)
for idx,f in enumerate(F):
 r=int(rid[idx])
 for a,b in zip(f,np.roll(f,-1)):
  if a!=b:A[tuple(sorted((int(a),int(b))))].add(r)
def paths(a,b):
 adj=defaultdict(set)
 for (u,v),r in A.items():
  if a in r and any(j in r for j in b):adj[u].add(v);adj[v].add(u)
 seen=set();out=[]
 def walk(u,v):
  line=[u];start=u
  while True:
   seen.add(tuple(sorted((u,v))));line.append(v)
   q=[k for k in adj[v] if tuple(sorted((v,k))) not in seen]
   if len(adj[v])!=2 or not q:break
   u,v=v,q[0]
   if v==start:line.append(v);break
  Q=P[line];length=float(np.linalg.norm(np.diff(Q,axis=0),axis=1).sum());return {'length':length,'points':Q.tolist(),'closed':line[0]==line[-1]}
 for u in sorted(adj):
  if len(adj[u])==2:continue
  for v in sorted(adj[u]):
   if tuple(sorted((u,v))) not in seen:out.append(walk(u,v))
 for u in sorted(adj):
  for v in sorted(adj[u]):
   if tuple(sorted((u,v))) not in seen:out.append(walk(u,v))
 return sorted(out,key=lambda r:-r['length'])
out=[]
for i in g['inner']:
 row={'innerRegion':i,'topBlendCandidates':top,'floorBlend':floor,'top':paths(i,top),'bottom':paths(i,[floor])}
 print(i, 'top',[(round(p['length'],3),len(p['points']),p['points'][0],p['points'][-1]) for p in row['top'][:8]],'bottom',[(round(p['length'],3),len(p['points']),p['points'][0],p['points'][-1]) for p in row['bottom'][:8]],flush=True)
 out.append(row)
Path('inner-loft-guide-evidence.json').write_text(json.dumps(out,indent=2))

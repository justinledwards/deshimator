"""Discover closed trim paths on the recovered analytic deck support, not
an arbitrary projected wall offset. The planar/filleted support gives the
height for every point. Only the boundary curves survive; source triangles
are not carried into the reconstructed deck."""
import os,json,gzip,numpy as np,math
from collections import Counter,defaultdict
from pathlib import Path
K=json.load(open('automatic-deck-recipe.json'));D=json.load(gzip.open(os.environ['BENCHY_REPORT']));rid=np.array(D['faceRegion']);T=np.frombuffer(open(os.environ['BENCHY_STL'],'rb').read(),dtype=np.dtype([('n','<f4',(3,)),('v','<f4',(3,3)),('a','<u2')]),offset=84)['v'].astype(float);L=np.array(K['longitudinal']);U=np.array(K['up']);C=np.array(K['cross']);X=T@L;Z=T@U
ps=K['planes'];ar=K['arcs'];model=np.full(X.shape,np.nan);slope=np.zeros_like(X)
for i,p in enumerate(ps):
 lo=ar[i-1]['tangentEnd'][0] if i else K['supportBounds']['lower'][0];hi=ar[i]['tangentStart'][0] if i<len(ar) else K['supportBounds']['upper'][0];m=(X>=lo)&(X<=hi);model[m]=p['slope']*X[m]+p['intercept'];slope[m]=p['slope']
for a in ar:
 lo,hi=a['tangentStart'][0],a['tangentEnd'][0];m=(X>=lo)&(X<=hi);cx,cz=a['center'];q=np.sqrt(np.maximum(0,a['radius']**2-(X[m]-cx)**2));model[m]=cz-a['sign']*q;slope[m]=a['sign']*(X[m]-cx)/np.maximum(q,1e-9)
N=np.cross(T[:,1]-T[:,0],T[:,2]-T[:,0]);A=np.linalg.norm(N,axis=1);N/=np.maximum(A[:,None],1e-20);normals=U[None,:]-np.mean(slope,axis=1)[:,None]*L[None,:];normals/=np.linalg.norm(normals,axis=1)[:,None]
ids=set(i for p in ps for i in p['regions'])|set(i for a in ar for i in a['evidenceRegions']);known=np.isin(rid,list(ids));mask=(A>1e-12)&(np.max(abs(model-Z),axis=1)<.008)&(np.sum(N*normals,axis=1)>.99);mask|=known&(np.max(abs(model-Z),axis=1)<.015)&(np.sum(N*normals,axis=1)>.97)
print('selected',sum(mask),'area',A[mask].sum()/2,'known',sum(known),flush=True)
P,I=np.unique(T[mask].reshape(-1,3),axis=0,return_inverse=True);F=I.reshape(-1,3);E=Counter(tuple(sorted((int(a),int(b))))for f in F for a,b in zip(f,np.roll(f,-1))if a!=b);G=defaultdict(list)
for(a,b),n in E.items():
 if n==1:G[a].append(b);G[b].append(a)
seen=set();loops=[];opens=[]
for a in sorted(G):
 for b in G[a]:
  if tuple(sorted((a,b)))in seen:continue
  path=[a];i,j=a,b
  while True:
   seen.add(tuple(sorted((i,j))));path.append(j)
   if j==a:break
   ns=[k for k in G[j]if tuple(sorted((j,k)))not in seen]
   if len(ns)!=1:break
   i,j=j,ns[0]
  if path[-1]==a and len(path)>3:
   w=P[path[:-1]];q=np.c_[w@L,w@C];area=.5*np.sum(q[:,0]*np.roll(q[:,1],-1)-np.roll(q[:,0],-1)*q[:,1]);loops.append({'signedArea':float(area),'points':q.tolist()})
  else:opens.append(P[path].tolist())
loops.sort(key=lambda q:-abs(q['signedArea']));print('closed',len(loops),'open',len(opens),'areas/points',[(round(q['signedArea'],4),len(q['points']))for q in loops],flush=True)
Path('deck-trim-outlines.json').write_text(json.dumps({'loops':loops,'openPaths':opens,'sourceSupportArea':float(A[mask].sum()/2),'sourceFaceCount':int(sum(mask))},separators=(',',':')))

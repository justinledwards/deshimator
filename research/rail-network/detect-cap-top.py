import os
"""Detect ruled top support from recovered exact longitudinal profile,
extract connected loops, not classifier-color boundaries."""
import numpy as np,json,gzip,math
from pathlib import Path
from collections import Counter,defaultdict
src=Path('replay-closed-rail.py').read_text();recipe=json.load(open('closed-rail-angular-recipe.json'));R=recipe['radius'];pole=recipe['pole'];exec(src[src.index("P=recipe['profile']"):src.index('P,F,nodes=mesh')])
dt=np.dtype([('normal','<f4',(3,)),('v','<f4',(3,3)),('attr','<u2')]);TT=np.frombuffer(open(os.environ['BENCHY_STL'],'rb').read(),dtype=dt,offset=84)['v'].astype(float)
mid=TT.mean(1);N0=np.cross(TT[:,1]-TT[:,0],TT[:,2]-TT[:,0]);area=np.linalg.norm(N0,axis=1)/2;N0/=np.maximum(2*area[:,None],1e-12)
zz=np.interp(TT[:,:,0],X,Z);res=np.max(abs(TT[:,:,2]-zz),axis=1);m=np.interp(mid[:,0],X,M);n=np.stack([-m,np.zeros_like(m),np.ones_like(m)],1);n/=np.linalg.norm(n,axis=1)[:,None]
for tol,deg in [(.006,3),(.012,5),(.02,6)]:
 mask=(res<tol)&((N0*n).sum(1)>np.cos(np.deg2rad(deg)))&(area>1e-12)
 P,I=np.unique(TT[mask].reshape(-1,3),axis=0,return_inverse=True);F=I.reshape(-1,3);E=Counter(tuple(sorted((int(a),int(b)))) for f in F for a,b in zip(f,np.roll(f,-1)) if a!=b);g=defaultdict(set)
 for (a,b),nn in E.items():
  if nn==1:g[a].add(b);g[b].add(a)
 seen=set();paths=[]
 for a in sorted(g,key=lambda i:(len(g[i])==2,i)):
  for b in sorted(g[a]):
   if tuple(sorted((a,b))) in seen:continue
   q=[a];u,v=a,b
   while True:
    seen.add(tuple(sorted((u,v))));q.append(v);ns=[n for n in sorted(g[v]) if tuple(sorted((v,n))) not in seen]
    if len(g[v])!=2 or not ns:break
    u,v=v,ns[0]
   A=P[q];L=np.linalg.norm(np.diff(A,axis=0),axis=1).sum();paths.append({'length':float(L),'closed':q[0]==q[-1],'points':A.tolist()})
 paths.sort(key=lambda p:-p['length']);print('tol',tol,'deg',deg,'faces',sum(mask),'area',area[mask].sum(),'paths',[(round(p['length'],3),p['closed'],len(p['points'])) for p in paths[:8]],flush=True)
 Path('cap-top-loops-'+str(tol)+'.json').write_text(json.dumps(paths,separators=(',',':')))

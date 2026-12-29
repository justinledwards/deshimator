import os
"""Top support contours from an inferred ruled surface. Radial probes
measure interval endpoints; the final recipe will fit continuous curves."""
import numpy as np,json,gzip,math
from pathlib import Path
src=Path('replay-closed-rail.py').read_text();recipe=json.load(open('closed-rail-angular-recipe.json'));R=recipe['radius'];pole=recipe['pole'];exec(src[src.index("P=recipe['profile']"):src.index('P,F,nodes=mesh')])
dt=np.dtype([('normal','<f4',(3,)),('v','<f4',(3,3)),('attr','<u2')]);TT=np.frombuffer(open(os.environ['BENCHY_STL'],'rb').read(),dtype=dt,offset=84)['v'].astype(float)
mid=TT.mean(1);N0=np.cross(TT[:,1]-TT[:,0],TT[:,2]-TT[:,0]);ar=np.linalg.norm(N0,axis=1)/2;N0/=np.maximum(2*ar[:,None],1e-12);zz=np.interp(TT[:,:,0],X,Z);res=np.max(abs(TT[:,:,2]-zz),axis=1);m=np.interp(mid[:,0],X,M);n=np.stack([-m,np.zeros_like(m),np.ones_like(m)],1);n/=np.linalg.norm(n,axis=1)[:,None]
Q=TT[(res<.006)&((N0*n).sum(1)>np.cos(np.deg2rad(3)))&(ar>1e-12)][:,:,:2];Q[:,:,0]-=pole
out=[]
for th in np.linspace(-math.pi,math.pi,721):
 e=np.array([math.cos(th),math.sin(th)]);t=np.array([-e[1],e[0]]);d=Q@t;mask=(d.min(1)<0)&(d.max(1)>0);P=Q[mask];d=d[mask]
 nd=np.full((len(P),2),np.nan);cnt=np.zeros(len(P),int)
 for j in range(3):
  a,b=P[:,j],P[:,(j+1)%3];da,db=d[:,j],d[:,(j+1)%3];ii=np.flatnonzero((da<0)!=(db<0));z=-da[ii]/(db[ii]-da[ii]);nd[ii,cnt[ii]]=(a[ii]+z[:,None]*(b[ii]-a[ii]))@e;cnt[ii]+=1
 A=np.sort(nd[cnt==2],axis=1);A=A[A.mean(1)>5];A=A[np.argsort(A[:,0])];merged=[]
 for a,b in A:
  if merged and a<=merged[-1][1]+.015:merged[-1][1]=max(merged[-1][1],b)
  else:merged.append([a,b])
 if not merged:continue
 a,b=max(merged,key=lambda p:p[1]-p[0])
 if b-a<.5:continue
 out.append({'phi':float(th),'inner':float(a),'outer':float(b),'gap_count':len(merged)})
print('valid',len(out),'of 721 width',np.percentile([q['outer']-q['inner'] for q in out],[0,10,50,90,100]),flush=True)
Path('cap-top-radial.json').write_text(json.dumps(out,separators=(',',':')))

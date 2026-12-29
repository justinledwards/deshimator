import os
"""Rear support sketch: compare a ruled rear-face profile across independent
crosswise samples, and identify possible parent primitive."""
import numpy as np,json,gzip,math
from pathlib import Path
dt=np.dtype([('normal','<f4',(3,)),('v','<f4',(3,3)),('attr','<u2')]);TT=np.frombuffer(open(os.environ['BENCHY_STL'],'rb').read(),dtype=dt,offset=84)['v'].astype(float)
D=json.load(gzip.open(Path(os.environ.get('BENCHY_REPORT','../meshfeatures/results/benchy.json.gz'))));rid=np.array(D['faceRegion'])
T=TT[np.isin(rid,[576,31,24,25,26,28,29,30,33,34,90,91,988,989])]
def sample(y):
 d=T[:,:,1]-y;m=(d.min(1)<0)&(d.max(1)>0);Q=T[m];d=d[m];n=np.full((len(Q),2,3),np.nan);cnt=np.zeros(len(Q),int)
 for j in range(3):
  a,b=Q[:,j],Q[:,(j+1)%3];da,db=d[:,j],d[:,(j+1)%3];ii=np.flatnonzero((da<0)!=(db<0));u=-da[ii]/(db[ii]-da[ii]);n[ii,cnt[ii]]=a[ii]+u[:,None]*(b[ii]-a[ii]);cnt[ii]+=1
 A=n[cnt==2][:,:,[0,2]];A=A[A[:,:,0].mean(1)<-24]
 z=np.linspace(.01,8.80,301);out=[]
 for v in z:
  p=[a[0]+(b[0]-a[0])*(v-a[1])/(b[1]-a[1]) for a,b in A if min(a[1],b[1])<=v<=max(a[1],b[1]) and abs(a[1]-b[1])>1e-9]
  if p:out.append((min(p),v))
 return np.array(out)
a=sample(3.);b=sample(-3.);c=sample(5.);print(len(a),len(b),len(c))
def stat(e):return {'p95':float(np.percentile(abs(e),95)),'max':float(max(abs(e)))}
for deg in [1,2,3,4]:
 co=np.polyfit(a[::2,1],a[::2,0],deg);print('poly',deg,'holdout',stat(np.polyval(co,b[:,1])-b[:,0]),'independent y5',stat(np.polyval(co,c[:,1])-c[:,0]),'co',co,flush=True)
Q=a[::2];p=Q.mean(0);v=Q-p;co=np.linalg.lstsq(np.c_[2*v,np.ones(len(v))],(v*v).sum(1),rcond=None)[0];C=co[:2]+p;R=np.sqrt(co[2]+(co[:2]**2).sum())
print('circle',C,R,'heldout',stat(np.linalg.norm(b-C,axis=1)-R),'independent y5',stat(np.linalg.norm(c-C,axis=1)-R),flush=True)
Path('stern-support-profile.json').write_text(json.dumps({'train':a.tolist(),'test':b.tolist(),'test_far':c.tolist(),'circle_center':C.tolist(),'circle_radius':float(R)},separators=(',',':')))

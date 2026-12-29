import os
"""Recover rear/side supports and examine convex corner round in planes
normal to the virtual intersection, not in fixed world-axis slices."""
import numpy as np,json,gzip,math
from pathlib import Path
dt=np.dtype([('normal','<f4',(3,)),('v','<f4',(3,3)),('attr','<u2')]);TT=np.frombuffer(open(os.environ['BENCHY_STL'],'rb').read(),dtype=dt,offset=84)['v'].astype(float)
D=json.load(gzip.open(Path(os.environ.get('BENCHY_REPORT','../meshfeatures/results/benchy.json.gz'))));rid=np.array(D['faceRegion']);H=TT[np.isin(rid,[576,31,38,39,40,37,36,42,24,28,34,29,30,25,26,33])]
a=np.array(json.load(open('stern-support-profile.json'))['train']);a=a[a[:,1]<8.45];rear=np.polyfit(a[::2,1],a[::2,0],3)
def xrear(z):return np.polyval(rear,z)
def basis(x,z,deg):
 X=(x+20)/5;Z=z/8
 return np.stack([X**i*Z**j for i in range(2) for j in range(deg+1)],1)
# Fit actual mostly ruled side using y versus x,z; exclude near rear corner
# and top transition from support training.
P=H.reshape(-1,3);P=P[(P[:,0]>-23.2)&(P[:,0]<-15.5)&(P[:,1]>0)&(P[:,2]>.03)&(P[:,2]<8.2)]
P=np.unique(P,axis=0);good=np.arange(len(P))%2==0
for deg in [1,2,3,4]:
 c=np.linalg.lstsq(basis(P[good,0],P[good,2],deg),P[good,1],rcond=None)[0];e=basis(P[~good,0],P[~good,2],deg)@c-P[~good,1];print('side',deg,'p95',np.percentile(abs(e),95),'max',max(abs(e)),flush=True)
deg=3;c=np.linalg.lstsq(basis(P[good,0],P[good,2],deg),P[good,1],rcond=None)[0]
def side(x,z):return float(basis(np.array([x]),np.array([z]),deg)[0]@c)
def corner(z):x=float(xrear(z));return np.array([x,side(x,z),z])
def cut(Q,o,t):
 d=(Q-o)@t;mask=(d.min(1)<0)&(d.max(1)>0);Q=Q[mask];d=d[mask];n=np.full((len(Q),2,3),np.nan);cnt=np.zeros(len(Q),int)
 for j in range(3):
  a,b=Q[:,j],Q[:,(j+1)%3];da,db=d[:,j],d[:,(j+1)%3];ii=np.flatnonzero((da<0)!=(db<0));u=-da[ii]/(db[ii]-da[ii]);n[ii,cnt[ii]]=a[ii]+u[:,None]*(b[ii]-a[ii]);cnt[ii]+=1
 return n[cnt==2]
def circle(p):
 c0=p.mean(0);q=p-c0;k=np.linalg.lstsq(np.c_[2*q,np.ones(len(q))],(q*q).sum(1),rcond=None)[0];C=k[:2]+c0;R=np.sqrt(k[2]+(k[:2]**2).sum());e=abs(np.linalg.norm(p-C,axis=1)-R);return C,R,np.percentile(e,95)
rows=[]
for z in np.linspace(.4,8.1,15):
 o=corner(z);t=corner(z+.01)-corner(z-.01);t/=np.linalg.norm(t);ex=np.array([1.,0,0]);ex-=t*(ex@t);ex/=np.linalg.norm(ex);ey=np.cross(t,ex);ey*=np.sign(ey[1])
 S=cut(H,o,t);S=S[np.linalg.norm(S.mean(1)-o,axis=1)<5];A=S.reshape(-1,3)
 # Corner target points differ from both predicted side/rear supports; remove
 # points near those support surfaces and use only connected local bend.
 dr=A[:,0]-xrear(A[:,2]);ds=np.array([side(p[0],p[2])-p[1] for p in A])
 # convex rounded corner lies inward from rear and side
 m=(dr>.035)&(ds>.035)&(dr<2.5)&(ds<2.5)
 Q=np.unique(np.stack([(A[m]-o)@ex,(A[m]-o)@ey],1),axis=0)
 if len(Q)<5:continue
 cc,r,e=circle(Q);rows.append({'z':float(z),'corner':o.tolist(),'radius':float(r),'p95':float(e),'n':len(Q),'points':Q.tolist()})
 print('z',round(z,2),'virtual',np.round(o,3),'radius',round(r,4),'residual',round(e,5),'n',len(Q),flush=True)
Path('stern-corner-fit.json').write_text(json.dumps({'rear':rear.tolist(),'side':c.tolist(),'rows':rows},separators=(',',':')))

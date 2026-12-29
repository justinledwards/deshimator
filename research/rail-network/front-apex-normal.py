import os
"""Measure the rounded bow apex perpendicular to its recovered 3D stem
tangent. This tests whether horizontal slices inflated radius."""
import numpy as np,json,gzip,math
from pathlib import Path
dt=np.dtype([('normal','<f4',(3,)),('v','<f4',(3,3)),('attr','<u2')]);T=np.frombuffer(open(os.environ['BENCHY_STL'],'rb').read(),dtype=dt,offset=84)['v'].astype(float)
D=json.load(gzip.open(Path(os.environ.get('BENCHY_REPORT','../meshfeatures/results/benchy.json.gz'))));rid=np.array(D['faceRegion']);H=T[rid==576]
S=json.load(open('../flowloops-experiment/bow-stem-fits.json'));q=next(r for r in S['fits'] if r['degree']==3 and len(r['knots'])==1);lo,hi=S['zrange'];x0,x1=S['endpoints'];a,b,c=q['coefficients'];k=q['knots'][0]
def stem(z):
 t=(z-lo)/(hi-lo);return x0+t*(x1-x0)+a*(t*t-t)+b*(t**3-t)+c*(max(t-k,0)**3-t*(1-k)**3)
def cut(Q,o,t):
 d=(Q-o)@t;mask=(d.min(1)<0)&(d.max(1)>0);Q=Q[mask];d=d[mask];n=np.full((len(Q),2,3),np.nan);cnt=np.zeros(len(Q),int)
 for j in range(3):
  a,b=Q[:,j],Q[:,(j+1)%3];da,db=d[:,j],d[:,(j+1)%3];ii=np.flatnonzero((da<0)!=(db<0));u=-da[ii]/(db[ii]-da[ii]);n[ii,cnt[ii]]=a[ii]+u[:,None]*(b[ii]-a[ii]);cnt[ii]+=1
 return n[cnt==2]
def fit(P):
 # Symmetric circle center constrained to y=0; x coordinate lies along
 # outward normal to stem, not absolute x.
 x,y=P[:,0],P[:,1];A=np.c_[2*x,np.ones(len(x))];c,d=np.linalg.lstsq(A,x*x+y*y,rcond=None)[0];R=math.sqrt(c*c+d);e=abs(np.hypot(x-c,y)-R);return c,R,float(np.percentile(e,95))
rows=[]
for z in np.linspace(.6,25.,25):
 o=np.array([stem(z),0,z]);t=np.array([stem(z+.001)-stem(z-.001),0,.002]);t/=np.linalg.norm(t);ex=np.array([t[2],0,-t[0]]);ey=np.array([0.,1.,0.]);S=cut(H,o,t);P=S.reshape(-1,3);P=np.stack([(P-o)@ex,(P-o)@ey],1)
 row={'z':float(z),'origin':o.tolist(),'tangent':t.tolist(),'fits':[]}
 for w in [.6,1.0,1.5,2.0,2.5,3.0]:
  p=np.unique(P[(np.abs(P[:,1])<w)&(abs(P[:,0])<3)],axis=0)
  if len(p)<7:continue
  C,R,e=fit(p);row['fits'].append({'width':w,'center':float(C),'radius':float(R),'p95':e,'n':len(p)})
 print(round(z,2),[(x['width'],round(x['radius'],4),round(x['p95'],4)) for x in row['fits']],flush=True);rows.append(row)
Path('front-apex-normal-fits.json').write_text(json.dumps(rows,separators=(',',':')))

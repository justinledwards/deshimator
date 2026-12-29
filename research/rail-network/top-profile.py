import numpy as np,json,math
from pathlib import Path
D=json.load(open('../feature-ruled/beny-cap-measurements-v4.json'));P=np.array([[q['x'],q['z']] for q in D if -26.9<q['x']<28.3 and q['flatDeviation']<.01])
def fit_poly(lo,hi,deg):
 Q=P[(P[:,0]>=lo)&(P[:,0]<=hi)];tr=Q[::2];te=Q[1::2];c=np.polyfit(tr[:,0],tr[:,1],deg);e=abs(np.polyval(c,te[:,0])-te[:,1]);return c,float(np.percentile(e,95)),float(max(e))
def circle(lo,hi):
 Q=P[(P[:,0]>=lo)&(P[:,0]<=hi)];q=Q[::2];p0=q.mean(0);A=q-p0
 c0=np.linalg.lstsq(np.c_[2*A,np.ones(len(A))],(A*A).sum(1),rcond=None)[0];C=c0[:2]+p0;R=np.sqrt(c0[2]+(c0[:2]**2).sum());e=abs(np.linalg.norm(Q[1::2]-C,axis=1)-R)
 return C,R,float(np.percentile(e,95)),float(max(e))
result={}
for name,lo,hi,deg in [('rear',-26.8,4,2),('ramp',5.8,9.1,1),('bow',10.3,28.2,1)]:
 c,p,m=fit_poly(lo,hi,deg);result[name]={'coeff':c.tolist(),'p95':p,'max':m};print(name,result[name])
for name,lo,hi in [('rear circle',-26.8,4),('lower bend',4.2,5.2),('upper bend',9.3,10.2)]:
 C,R,p,m=circle(lo,hi);result[name]={'center':C.tolist(),'radius':float(R),'p95':p,'max':m};print(name,result[name])
Path('top-profile-primitive-fits.json').write_text(json.dumps(result,indent=2))

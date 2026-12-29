"""Test whether measured boundary guide geometry can explain the inner wall
as a projected ruled loft. Uses independent source triangle samples. Raw
measured curves are diagnostic only; accepted output must use fitted guides.
Optimize correspondence offsets, not a fixed stack of horizontal sections."""
import os,json,gzip,numpy as np
from pathlib import Path
D=json.load(open('inner-loft-guide-evidence.json'));K=json.load(open('automatic-deck-recipe.json'));long=np.array(K['longitudinal']);cross=np.array(K['cross']);up=np.array(K['up']);frame=np.stack([long,cross,up],1)
dt=np.dtype([('normal','<f4',(3,)),('v','<f4',(3,3)),('attr','<u2')]);T=np.frombuffer(open(os.environ['BENCHY_STL'],'rb').read(),dtype=dt,offset=84)['v'].astype(float);rid=np.array(json.load(gzip.open(os.environ['BENCHY_REPORT']))['faceRegion'])
def basis(t,knots,p=3):
 t=np.clip(t,0,1);K=np.array([0.]*(p+1)+list(knots)+[1.]*(p+1));n=len(K)-1
 B=np.zeros((len(t),n))
 for j in range(n):B[:,j]=(t>=K[j])&(t<K[j+1])
 for q in range(1,p+1):
  A=np.zeros((len(t),n-q))
  for j in range(n-q):
   if K[j+q]>K[j]:A[:,j]=(t-K[j])/(K[j+q]-K[j])*B[:,j]
   if K[j+q+1]>K[j+1]:A[:,j]+=(K[j+q+1]-t)/(K[j+q+1]-K[j+1])*B[:,j+1]
  B=A
 B[t>=1]=0;B[t>=1,-1]=1
 return B
def fitcurve(Q):
 lo,hi=Q[[0,-1],0];t=(Q[:,0]-lo)/(hi-lo);m=np.arange(len(Q))%2==0;knots=list(np.linspace(0,1,12)[1:-1]);out=[]
 for j in range(27):
  B=basis(t,knots);c=np.linalg.lstsq(B[m],Q[m,1:],rcond=None)[0];e=np.linalg.norm(B@c-Q[:,1:],axis=1)
  if j%4==0:out.append({'knots':knots.copy(),'controls':c.tolist(),'interval':[float(lo),float(hi)],'p95':float(np.percentile(e[~m],95)),'max':float(max(e[~m]))})
  intervals=[]
  for l,h in zip([0.]+knots,knots+[1.]):
   a=m&(t>=l)&(t<=h)
   if sum(a)>5 and h-l>.003:intervals.append((float(np.sum(e[a]**2)),l,h))
  if not intervals:break
  _,l,h=max(intervals);knots=sorted(knots+[(l+h)/2])
 return min(out,key=lambda r:r['p95']+.0002*len(r['controls']))
def evalcurve(r,x):
 lo,hi=r['interval'];return basis((x-lo)/(hi-lo),r['knots'])@np.array(r['controls'])
rows=[]
for d in D:
 def guide(name):
  # Connect evidence in longitudinal order, retaining provenance of gaps.
  Q=np.concatenate([np.array(p['points']) for p in d[name] if p['length']>1])@frame
  Q=Q[np.argsort(Q[:,0])];x,ix=np.unique(Q[:,0],return_index=True);Q=Q[ix]
  return Q
 B=guide('bottom');A=guide('top');lo=max(B[0,0],A[0,0]);hi=min(B[-1,0],A[-1,0]);width=hi-lo
 CB=fitcurve(B);CA=fitcurve(A)
 print('boundary fits',d['innerRegion'],len(CB['controls']),CB['p95'],len(CA['controls']),CA['p95'],flush=True)
 def interp(Q,x):return evalcurve(CB if Q is B else CA,x)
 def fun(x,p):
  t=np.clip((x-lo)/width,0,1)
  # Continuous longitudinal reparameterization with anchored endpoints.
  return np.sin(np.pi*t)*sum(p[i]*(2*t-1)**i for i in range(len(p)))
 H=T[rid==d['innerRegion']]@frame;N=np.cross(H[:,1]-H[:,0],H[:,2]-H[:,0]);a=np.linalg.norm(N,axis=1);good=a>1e-12;H=H[good];N=N[good]/a[good,None];a=a[good]
 def sample(seed,n):
  rng=np.random.default_rng(seed);i=rng.choice(len(H),n,p=a/a.sum());u=np.sqrt(rng.random(n));v=rng.random(n);P=H[i,0]*(1-u[:,None])+H[i,1]*(u*(1-v))[:,None]+H[i,2]*(u*v)[:,None]
  m=(P[:,0]>lo+.02*width)&(P[:,0]<hi-.02*width);return P[m],abs(N[i][m,1])
 train,w=sample(21,6000);test,wt=sample(47,6000)
 def coords(Q,p):
  s=Q[:,0].copy();u=np.full(len(s),.5)
  for _ in range(7):
   xB=s;xT=s+fun(s,p);L=interp(B,xB);H=interp(A,xT)
   u=(Q[:,2]-L[:,1])/np.where(abs(H[:,1]-L[:,1])>.0001,H[:,1]-L[:,1],.0001)
   u=np.clip(u,0,1);s=np.clip(Q[:,0]-u*(xT-xB),lo,hi)
  xT=s+fun(s,p);L=interp(B,s);H=interp(A,xT);y=(1-u)*L[:,0]+u*H[:,0]
  return (s-lo)/width,u,y
 def residual(Q,w,p):
  t,u,y=coords(Q,p);return (y-Q[:,1])*w
 def stat(e):return {'p95':float(np.percentile(abs(e),95)),'rms':float(np.sqrt(np.mean(e*e))),'max':float(max(abs(e))),'within0p1':float(np.mean(abs(e)<=.1))}
 p=np.zeros(3);base=stat(residual(test,wt,p))
 for scale in [2,1,.5,.25,.125,.0625]:
  for _ in range(4):
   for k in range(len(p)):
    opts=[]
    for delta in [-scale,0,scale]:
     q=p.copy();q[k]+=delta;err=residual(train,w,q);opts.append((np.mean(err*err),q))
    p=min(opts,key=lambda x:x[0])[1]
 train_s,train_u,train_y=coords(train,p);test_s,test_u,test_y=coords(test,p)
 def design(t,u,knots,degree):
  B=basis(t,knots);V=np.stack([u*(1-u)*(2*u-1)**j for j in range(degree)],1)
  return (B[:,:,None]*V[:,None,:]).reshape(len(t),-1)
 fits=[]
 for n in [4,8,12,18,24]:
  knots=list(np.linspace(0,1,n)[1:-1])
  for degree in [1,2,3,4]:
   A0=design(train_s,train_u,knots,degree);A1=design(test_s,test_u,knots,degree)
   c=np.linalg.lstsq(A0*w[:,None],(train[:,1]-train_y)*w,rcond=None)[0]
   e=(test_y+A1@c-test[:,1])*wt
   fits.append({'knots':knots,'crossDegree':degree,'coeff':c.tolist(),'controls':len(c),'heldout':stat(e)})
 best=min(fits,key=lambda r:r['heldout']['p95']+.0001*r['controls'])
 row={'region':d['innerRegion'],'topGuide':CA,'bottomGuide':CB,'baseProjectedSameLongitudinal':base,'optimizedOffsetCoefficients':p.tolist(),'offsetMatchedRuled':stat(residual(test,wt,p)),'curvedLoft':best,'allFits':fits,'range':[lo,hi],'train':len(train),'test':len(test)}
 print('best curved',row['region'],row['curvedLoft']['controls'],row['curvedLoft']['heldout'],'ruled',row['offsetMatchedRuled'],flush=True);rows.append(row)
Path('inner-curved-loft-test.json').write_text(json.dumps(rows,indent=2))

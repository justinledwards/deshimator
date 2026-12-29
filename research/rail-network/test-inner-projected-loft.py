"""Test whether measured boundary guide geometry can explain the inner wall
as a projected ruled loft. Uses independent source triangle samples. Raw
measured curves are diagnostic only; accepted output must use fitted guides.
Optimize correspondence offsets, not a fixed stack of horizontal sections."""
import os,json,gzip,numpy as np
from pathlib import Path
D=json.load(open('inner-loft-guide-evidence.json'));K=json.load(open('automatic-deck-recipe.json'));long=np.array(K['longitudinal']);cross=np.array(K['cross']);up=np.array(K['up']);frame=np.stack([long,cross,up],1)
dt=np.dtype([('normal','<f4',(3,)),('v','<f4',(3,3)),('attr','<u2')]);T=np.frombuffer(open(os.environ['BENCHY_STL'],'rb').read(),dtype=dt,offset=84)['v'].astype(float);rid=np.array(json.load(gzip.open(os.environ['BENCHY_REPORT']))['faceRegion'])
rows=[]
for d in D:
 def guide(name):
  # Connect evidence in longitudinal order, retaining provenance of gaps.
  Q=np.concatenate([np.array(p['points']) for p in d[name] if p['length']>1])@frame
  Q=Q[np.argsort(Q[:,0])];x,ix=np.unique(Q[:,0],return_index=True);Q=Q[ix]
  return Q
 B=guide('bottom');A=guide('top');lo=max(B[0,0],A[0,0]);hi=min(B[-1,0],A[-1,0]);width=hi-lo
 def interp(Q,x):return np.stack([np.interp(x,Q[:,0],Q[:,k]) for k in [1,2]],1)
 def fun(x,p):
  t=np.clip((x-lo)/width,0,1)
  # Continuous longitudinal reparameterization with anchored endpoints.
  return np.sin(np.pi*t)*sum(p[i]*(2*t-1)**i for i in range(len(p)))
 H=T[rid==d['innerRegion']]@frame;N=np.cross(H[:,1]-H[:,0],H[:,2]-H[:,0]);a=np.linalg.norm(N,axis=1);good=a>1e-12;H=H[good];N=N[good]/a[good,None];a=a[good]
 def sample(seed,n):
  rng=np.random.default_rng(seed);i=rng.choice(len(H),n,p=a/a.sum());u=np.sqrt(rng.random(n));v=rng.random(n);P=H[i,0]*(1-u[:,None])+H[i,1]*(u*(1-v))[:,None]+H[i,2]*(u*v)[:,None]
  m=(P[:,0]>lo+.02*width)&(P[:,0]<hi-.02*width);return P[m],abs(N[i][m,1])
 train,w=sample(21,6000);test,wt=sample(47,6000)
 def residual(Q,w,p):
  s=Q[:,0].copy();u=np.full(len(s),.5)
  for _ in range(7):
   xB=s;xT=s+fun(s,p);L=interp(B,xB);H=interp(A,xT)
   u=(Q[:,2]-L[:,1])/np.where(abs(H[:,1]-L[:,1])>.0001,H[:,1]-L[:,1],.0001)
   u=np.clip(u,0,1);s=np.clip(Q[:,0]-u*(xT-xB),lo,hi)
  xT=s+fun(s,p);L=interp(B,s);H=interp(A,xT)
  y=(1-u)*L[:,0]+u*H[:,0];return (y-Q[:,1])*w
 def stat(e):return {'p95':float(np.percentile(abs(e),95)),'rms':float(np.sqrt(np.mean(e*e))),'max':float(max(abs(e))),'within0p1':float(np.mean(abs(e)<=.1))}
 p=np.zeros(3);base=stat(residual(test,wt,p))
 for scale in [2,1,.5,.25,.125,.0625]:
  for _ in range(4):
   for k in range(len(p)):
    opts=[]
    for delta in [-scale,0,scale]:
     q=p.copy();q[k]+=delta;err=residual(train,w,q);opts.append((np.mean(err*err),q))
    p=min(opts,key=lambda x:x[0])[1]
 row={'region':d['innerRegion'],'baseProjectedSameLongitudinal':base,'optimizedOffsetCoefficients':p.tolist(),'offsetMatchedRuled':stat(residual(test,wt,p)),'range':[lo,hi],'train':len(train),'test':len(test)}
 print(row,flush=True);rows.append(row)
Path('inner-projected-loft-test.json').write_text(json.dumps(rows,indent=2))

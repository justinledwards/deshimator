"""Single global inner-wall fit between independently recovered monotone
cap attachment and measured deck boundary. Surface coordinates are radial
angle and square-root normalized wall height (regularizes floor fillet).
No per-section patches or original source triangles in the recipe."""
import os,json,gzip,math,numpy as np
from pathlib import Path
K=json.load(open('automatic-deck-recipe.json'));cap=json.load(open('closed-cap-global-guide.json'));top=np.array(cap['innerAttachment']);bottom=np.array(json.load(open('deck-trim-outlines.json'))['loops'][0]['points']);L=np.array(K['longitudinal']);C=np.array(K['cross']);U=np.array(K['up']);pole=4.
# Exact deck height evaluator, in fitted deck coordinates.
def zdeck(x):
 x=np.asarray(x);z=np.full(x.shape,np.nan);ar=K['arcs'];ps=K['planes']
 for i,p in enumerate(ps):
  lo=ar[i-1]['tangentEnd'][0]if i else -1e6;hi=ar[i]['tangentStart'][0]if i<len(ar)else 1e6;m=(x>=lo)&(x<=hi);z[m]=p['slope']*x[m]+p['intercept']
 for a in ar:
  lo,hi=a['tangentStart'][0],a['tangentEnd'][0];m=(x>=lo)&(x<=hi);cx,cz=a['center'];z[m]=cz-a['sign']*np.sqrt(np.maximum(0,a['radius']**2-(x[m]-cx)**2))
 return z
bottom=bottom[:,0,None]*L+bottom[:,1,None]*C+zdeck(bottom[:,0])[:,None]*U
# Radial intersections of physical guide polygon: keep exact measured
# paths, not a fitted silhouette sampled at fixed world slices.
def radial(poly,a):
 a=np.asarray(a);E=np.c_[np.cos(a),np.sin(a)];A=poly[:,:2]-[pole,0];B=np.roll(A,-1,axis=0);V=B-A
 den=E[:,0,None]*V[None,:,1]-E[:,1,None]*V[None,:,0];rr=np.divide(A[None,:,0]*V[None,:,1]-A[None,:,1]*V[None,:,0],den,out=np.full_like(den,np.nan),where=abs(den)>1e-12);u=np.divide(A[None,:,0]*E[:,None,1]-A[None,:,1]*E[:,None,0],den,out=np.full_like(den,np.nan),where=abs(den)>1e-12);valid=(rr>0)&(u>=-1e-7)&(u<=1+1e-7);rr=np.where(valid,rr,-np.inf);i=np.argmax(rr,axis=1);r=rr[np.arange(len(a)),i];assert np.all(np.isfinite(r));w=np.clip(u[np.arange(len(a)),i],0,1);q=poly[i]*(1-w[:,None])+poly[(i+1)%len(poly)]*w[:,None];return r,q[:,2]
def guides(a):
 rt,zt=radial(top,a);rb,zb=radial(bottom,a);return rt,zt,rb,zb
D=json.load(gzip.open(os.environ['BENCHY_REPORT']));rid=np.array(D['faceRegion']);dt=np.dtype([('n','<f4',(3,)),('v','<f4',(3,3)),('a','<u2')]);T=np.frombuffer(open(os.environ['BENCHY_STL'],'rb').read(),dtype=dt,offset=84)['v'].astype(float)
# Independent weighted triangle-interior samples (not only scan vertices).
rng=np.random.default_rng(123);Q=T[np.isin(rid,[404,441,321])];labs=rid[np.isin(rid,[404,441,321])];A=np.linalg.norm(np.cross(Q[:,1]-Q[:,0],Q[:,2]-Q[:,0]),axis=1);i=rng.choice(len(Q),35000,p=A/A.sum());u=np.sqrt(rng.random(len(i)));v=rng.random(len(i));P=Q[i,0]*(1-u[:,None])+Q[i,1]*(u*(1-v))[:,None]+Q[i,2]*(u*v)[:,None];labels=labs[i]
a=np.arctan2(P[:,1],P[:,0]-pole);r=np.hypot(P[:,0]-pole,P[:,1]);rt,zt,rb,zb=guides(a);v=(P[:,2]-zb)/(zt-zb);s=np.sqrt(np.clip(v,0,1));base=rb+(rt-rb)*s
mask=(v>0.00005)&(v<.99995)&(abs(r-base)<2.6)&((labels!=321)|(v<.72));P=P[mask];a=a[mask];s=s[mask];r=r[mask];base=base[mask];labels=labels[mask];print('eligible fit samples',len(r),'inner',np.sum(labels!=321),'blend',np.sum(labels==321),flush=True)
# Periodic local cubic splines in angle, polynomial terms in regularized
# height. Boundary agreement guaranteed by s*(1-s), not post-welding.
def basis(a,s,na,degree):
 x=((a+math.pi)%(2*math.pi))*na/(2*math.pi);j=np.floor(x).astype(int);t=x-j
 w=np.c_[((1-t)**3)/6,(3*t**3-6*t*t+4)/6,(-3*t**3+3*t*t+3*t+1)/6,t**3/6];G=np.zeros((len(a),na));ids=(j[:,None]+np.arange(-1,3))%na
 for k in range(4):G[np.arange(len(a)),ids[:,k]]=w[:,k]
 Z=np.polynomial.chebyshev.chebvander(2*s-1,degree)*s[:,None]*(1-s[:,None]);return (G[:,:,None]*Z[:,None,:]).reshape(len(a),-1)
train=np.arange(len(a))%4!=0;test=~train;out=[]
for na,deg,lam in [(48,4,.02),(64,6,.02),(64,6,.08),(64,6,.25),(64,6,1.0)]:
 G=basis(a,s,na,deg);w=np.ones(len(a));coef=None
 # Tensor second-difference in periodic angular controls and a degree-aware
 # ridge. Poorly observed coordinates revert toward the physical guide loft
 # instead of growing huge oscillatory coefficients.
 H=np.eye(na)*-2+np.roll(np.eye(na),1,axis=0)+np.roll(np.eye(na),-1,axis=0);smooth=np.kron(H,np.eye(deg+1));penalty=lam*(smooth.T@smooth+np.diag(np.tile((1+np.arange(deg+1)**2)*.1,na)))
 for _ in range(3):
  Z=G[train]*np.sqrt(w[train,None]);y=(r-base)[train]*np.sqrt(w[train]);coef=np.linalg.solve(Z.T@Z+penalty,Z.T@y);e=G@coef+base-r;sig=max(.015,2*np.median(abs(e[train])));w=1/np.maximum(1,abs(e)/sig)
 e=abs(G@coef+base-r);rec={'angularControls':na,'degree':deg,'regularization':lam,'maxCoefficient':float(max(abs(coef))),'coefficients':coef.tolist(),'heldoutP95':float(np.percentile(e[test],95)),'heldoutWithin0p1':float(np.mean(e[test]<=.1)),'innerHeldoutP95':float(np.percentile(e[test&(labels!=321)],95)),'blendHeldoutP95':float(np.percentile(e[test&(labels==321)],95))};out.append(rec);print({k:v for k,v in rec.items()if k!='coefficients'},flush=True)
best=min(out,key=lambda d:d['heldoutP95']+d['angularControls']*(d['degree']+1)*.000025);best.update({'pole':pole,'top':top.tolist(),'bottom':bottom.tolist(),'notes':'Global periodic cubic angle / sqrt-height regression, exact guide boundaries; no source triangles stored.'});Path('global-inner-hull-recipe.json').write_text(json.dumps(best,separators=(',',':')));Path('global-inner-regularized-candidates.json').write_text(json.dumps(out,separators=(',',':')));print('selected',best['angularControls'],best['degree'],best['heldoutP95'],flush=True)

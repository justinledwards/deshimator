"""Fit a tensor-product cubic spline to the detected sector chart; replay from coefficients."""
import argparse,json,math,time
from pathlib import Path
import numpy as np
import importlib.util
spec=importlib.util.spec_from_file_location("loft",Path(__file__).with_name("symmetry-loft-experiment.py"));loft=importlib.util.module_from_spec(spec);spec.loader.exec_module(loft)
def basis(t,knots,p=3):
 t=np.asarray(t,float);K=np.asarray(knots,float);B=((t[:,None]>=K[:-1])&(t[:,None]<K[1:])).astype(float)
 for d in range(1,p+1):
  n=len(K)-d-1;d1=K[d:d+n]-K[:n];d2=K[d+1:d+1+n]-K[1:1+n]
  left=np.divide(t[:,None]-K[:n],d1,out=np.zeros((len(t),n)),where=d1!=0)
  right=np.divide(K[d+1:d+1+n]-t[:,None],d2,out=np.zeros((len(t),n)),where=d2!=0)
  B=left*B[:,:n]+right*B[:,1:n+1]
 B[t==K[-1],:]=0;B[t==K[-1],-1]=1
 return B
def fit_axis(t,P,tol,maxcontrols,start,percentile=99):
 # fit all rows of the other coordinate simultaneously; pin endpoints.
 shape=P.shape;Y=P.reshape(len(t),-1)
 knots=list(np.r_[np.repeat(t[0],4),np.linspace(t[0],t[-1],start+1)[1:-1],np.repeat(t[-1],4)])
 for it in range(35):
  B=basis(t,knots);n=B.shape[1]
  C=np.empty((n,Y.shape[1]));C[0]=Y[0];C[-1]=Y[-1]
  Z=Y-B[:,0,None]*C[0]-B[:,-1,None]*C[-1]
  D=np.diff(np.eye(n),n=2,axis=0)
  # Stable curvature regularizer: eliminate under-supported control explosions.
  alpha=.003
  L=np.r_[B[:,1:-1],alpha*D[:,1:-1]]
  Yreg=np.r_[Z,-alpha*(D[:,0,None]*C[0]+D[:,-1,None]*C[-1])]
  C[1:-1]=np.linalg.lstsq(L,Yreg,rcond=1e-7)[0]
  err=np.linalg.norm((B@C-Y).reshape(shape),axis=-1)
  row=np.percentile(err.reshape(len(t),-1),percentile,axis=1)
  if it%5==0:print('axis',len(t),'ctrl',n,'P95',np.quantile(err,.95),'max',err.max(),flush=True)
  if row.max()<=tol or n>=maxcontrols:break
  uniq=np.unique(knots);interval=np.clip(np.searchsorted(uniq,t,'right')-1,0,len(uniq)-2)
  ranks=[]
  for i in range(len(uniq)-1):
   ids=np.where((interval==i)&(t>uniq[i]+1e-10)&(t<uniq[i+1]-1e-10))[0]
   if len(ids):
    j=ids[np.argmax(row[ids])]
    if row[j]>tol:ranks.append((row[j],float(t[j])))
  ranks.sort(reverse=True)
  new=[v for _,v in ranks[:min(8,maxcontrols-n)]]
  if not new:break
  knots=sorted(knots+new)
 return np.array(knots),C.reshape((n,)+shape[1:]),float(np.quantile(err,.95)),float(err.max())
def fit(d,tol,nx,nu):
 X=np.asarray(d['x']);U=np.asarray(d['u'],float);P=np.asarray(d['controls']);R=np.asarray(d['innerRadius'])
 # Fit profile curve coordinates first, then smoothly varying coefficients along axis.
 Ku,Cu,eu,mu=fit_axis(U,P.transpose(1,0,2),tol*.35,nu,8,99.5)
 Cu=Cu.transpose(1,0,2)
 # Fit one extra coordinate channel for the independently measured bore radius.
 aug=np.concatenate([Cu,np.stack([R,R],axis=1)[:,None,:]],axis=1)
 Kx,C,ex,mx=fit_axis(X,aug,tol*.35,nx,12,99.5)
 C=C[:,:-1,:];Krx,Cr,er,mr=fit_axis(X,R[:,None],tol*.1,80,10,99.9)
 BX=basis(X,Kx);BU=basis(U,Ku)
 probe=np.einsum('ia,abk,jb->ijk',BX,C,BU,optimize=True)
 err=np.linalg.norm(probe-P,axis=2)
 print('joint p95',np.quantile(err,.95),'max',err.max(),'controls',C.shape,'bore',len(Cr),flush=True)
 return {k:d[k]for k in ('frame','center','symmetry','innerPhase','fitTolerance')} | {'kind':'tensor-cubic-spline-loft-v1','knotsX':np.round(Kx,7).tolist(),'knotsU':np.round(Ku,7).tolist(),'controls':np.round(C,5).tolist(),'boreKnots':np.round(Krx,7).tolist(),'boreControls':np.round(Cr[:,0],5).tolist(),'fitReport':{'profileP95':eu,'profileMax':mu,'axialP95':ex,'axialMax':mx,'jointP95':float(np.quantile(err,.95)),'jointMax':float(err.max()),'boreP95':er,'boreMax':mr}}
def replay(r,out,dx,un):
 kx=np.array(r['knotsX']);ku=np.array(r['knotsU']);kr=np.array(r['boreKnots']);C=np.array(r['controls']);R=np.array(r['boreControls'])
 # Evaluate continuous spline, including all knots to preserve end fillets.
 X=np.unique(np.r_[np.linspace(kx[0],kx[-1],int(np.ceil((kx[-1]-kx[0])/dx))+1),kx,kr])
 U=np.unique(np.r_[np.linspace(ku[0],ku[-1],un+1),ku])
 P=np.einsum('ia,abk,jb->ijk',basis(X,kx),C,basis(U,ku),optimize=True)
 rad=basis(X,kr)@R
 a=(P[:,0]+P[:,-1]@loft.rot(-2*np.pi/r['symmetry']).T)/2;P[:,0]=a;P[:,-1]=a@loft.rot(2*np.pi/r['symmetry']).T
 D={k:r[k]for k in ('frame','center','symmetry','innerPhase','fitTolerance')}|{'x':X.tolist(),'u':U.tolist(),'controls':P.tolist(),'innerRadius':rad.tolist()}
 return loft.replay(D,out)
if __name__=='__main__':
 p=argparse.ArgumentParser();p.add_argument('--chart');p.add_argument('--recipe',required=True);p.add_argument('--stl',required=True);p.add_argument('--tol',type=float,default=.1);p.add_argument('--nx',type=int,default=100);p.add_argument('--nu',type=int,default=80);p.add_argument('--dx',type=float,default=.8);p.add_argument('--un',type=int,default=200);a=p.parse_args();t=time.time()
 r=fit(json.loads(Path(a.chart).read_text()),a.tol,a.nx,a.nu)if a.chart else json.loads(Path(a.recipe).read_text())
 if a.chart:Path(a.recipe).write_text(json.dumps(r,separators=(',',':')))
 print('triangles',replay(r,a.stl,a.dx,a.un),'seconds',time.time()-t)

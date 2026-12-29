"""Re-evaluate one accepted inner guide coefficient field with no source."""
import sys,json,numpy as np
from pathlib import Path
f=json.load(open('inner-guide-feedback-results.json'));trial=f['trials'][int(sys.argv[1])];lo,hi=f['angleLimits'];span=hi-lo;D=json.load(open(sys.argv[2]));V=np.array(D['vertices']);grid=V.reshape(-1,D['ringSize'],3);pole=json.load(open('global-inner-hull-recipe.json'))['pole'];theta=np.arctan2(grid[:,0,1],grid[:,0,0]-pole);order=np.argsort(theta);a0=theta[order];top=grid[order,0,2];bottom=grid[order,-1,2]
def heights(a):return np.interp(a,np.r_[a0-2*np.pi,a0,a0+2*np.pi],np.tile(top,3)),np.interp(a,np.r_[a0-2*np.pi,a0,a0+2*np.pi],np.tile(bottom,3))
def smooth(q):q=np.clip(q,0,1);return q*q*(3-2*q)
def bmat(t,n):
 k=np.linspace(0,1,n-2)[1:-1];K=np.r_[[0]*4,k,[1]*4];m=len(K)-1;B=np.zeros((len(t),m))
 for j in range(m):B[:,j]=(t>=K[j])&(t<K[j+1])
 for d in range(1,4):
  Q=np.zeros((len(t),m-d))
  for j in range(m-d):
   if K[j+d]>K[j]:Q[:,j]+=(t-K[j])/(K[j+d]-K[j])*B[:,j]
   if K[j+d+1]>K[j+1]:Q[:,j]+=(K[j+d+1]-t)/(K[j+d+1]-K[j+1])*B[:,j+1]
  B=Q
 B[t>=1]=0;B[t>=1,-1]=1
 return B
a=np.arctan2(V[:,1],V[:,0]-pole);tz,bz=heights(a);s=np.sqrt(np.clip((V[:,2]-bz)/np.maximum(tz-bz,1e-9),0,1));row=np.arange(len(V))%D["ringSize"];mask=(abs(a)>lo)&(abs(a)<hi)&(s>0)&(s<1)&(row>0)&(row<D["ringSize"]-1);a0=a[mask];ss=s[mask];W=bmat(np.clip((abs(a0)-lo)/span,0,1),trial['angular']);Y=np.polynomial.chebyshev.chebvander(2*ss-1,trial['height']-1);env=4*ss*(1-ss)*smooth((abs(a0)-lo)/(.12*span))*smooth((hi-abs(a0))/(.12*span));A=(W[:,:,None]*Y[:,None,:]).reshape(len(a0),-1)*env[:,None];d=np.clip(A@np.array(trial['coefficients'])*trial['step'],-.35,.35);V[mask,0]+=d*np.cos(a0);V[mask,1]+=d*np.sin(a0);D['vertices']=V.tolist();D['scope']='Feedback-updated parametric inner wall, source-free replay, shared boundaries pinned.';Path(sys.argv[3]).write_text(json.dumps(D,separators=(',',':')))

"""Source-free replay of the selected outer-shell feedback change."""
import sys,json,numpy as np,math
from pathlib import Path
src=Path('reconstruct-hawse.py').read_text();exec(src[src.index('recipe=json.load'):src.index("dt=np.dtype")])
f=json.load(open('outer-guide-feedback-results.json'));trial=f['trials'][int(sys.argv[1])];lo,hi=f['angleLimits'];span=hi-lo;D=json.load(open(sys.argv[2]));V=np.array(D['vertices']);H=json.load(open('hawse-predicted-ring.json'));O=np.array(H['boreOrigin']);axis=np.array(H['boreAxis'])
def smooth(q):q=np.clip(q,0,1);return q*q*(3-2*q)
def envelope(a,s,p):
 Q=p.copy();Q[:,1]=abs(Q[:,1]);d=Q-O;dist=np.linalg.norm(d-(d@axis)[:,None]*axis,axis=1)
 return (s*(1-s))**2*16*smooth((hi-abs(a))/(.16*span))*(smooth((abs(a)-lo)/(.16*span))if lo>0 else 1.)*smooth((dist-3.25)/.8)
a=np.arctan2(V[:,1],V[:,0]-pole);top,*_=radii(a);v=V[:,2]/np.maximum(top[:,2],1e-6);mask=(abs(a)>=lo)&(abs(a)<hi)&(v>.001)&(v<.999);a0=a[mask];h=v[mask];u=(np.cos(lo)-np.cos(abs(a0)))/(np.cos(lo)-np.cos(hi));W=bmat(np.clip(u,0,1),trial['knots']);H=np.polynomial.chebyshev.chebvander(h*2-1,trial['height']-1);B=(W[:,:,None]*H[:,None,:]).reshape(len(a0),-1)*envelope(a0,h,V[mask])[:,None];delta=np.clip((B@np.array(trial['coefficients']))*trial['step'],-.15,.15);V[mask,0]+=delta*np.cos(a0);V[mask,1]+=delta*np.sin(a0);D['vertices']=V.tolist();Path(sys.argv[3]).write_text(json.dumps(D,separators=(',',':')))

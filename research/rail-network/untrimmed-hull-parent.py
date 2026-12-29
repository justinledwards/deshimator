"""Parent evaluator before rail-attachment corrections. Use independent
fitted supports, not the trimmed mesh, for shell offset operations."""
import numpy as np,json,math
from pathlib import Path
# Keep the validated analytic rolling corner and support fit, without the
# seam pin that was only needed for the assembled triangle demonstration.
src=Path('stern-parent-bottom.py').read_text().split("if __name__=='__main__':")[0]
src=src.replace('q=q+V*(rt[active]-r1)','q=q')
exec(src)
stern_untrimmed=surface
# Physical-coordinate bow-side parent solved against withheld source.
D=next(r for r in json.load(open('bow-join-parent-fits.json')) if r['kind']=='world' and r['dx']==5 and r['dz']==8)
bow_coeff=np.array(D['coeff']).reshape(D['dx']+1,D['dz']+1)
bow_deriv=np.polynomial.chebyshev.chebder(bow_coeff,axis=0)/6.5
def yp(x,z):return np.polynomial.chebyshev.chebval2d((x-10.5)/6.5,(z-10)/10,bow_coeff)
def ypdx(x,z):return np.polynomial.chebyshev.chebval2d((x-10.5)/6.5,(z-10)/10,bow_deriv)
def smooth(q):q=np.clip(q,0,1);return q*q*(3-2*q)
def parent_r(a,z,r):
 s=abs(np.sin(a));c=np.cos(a);r=r.copy()
 for _ in range(8):
  x=pole+r*c;f=r*s-yp(x,z);d=s-c*ypdx(x,z);r-=np.clip(f/np.where(abs(d)>1e-6,d,1e-6),-1,1)
 return r
def untrimmed(a,v):
 # For original chart outside measured height, extend the tangent smoothly
 # instead of extrapolating the high-order residual polynomial.
 a=(np.asarray(a)+np.pi)%(2*np.pi)-np.pi;v=np.asarray(v)
 q=np.minimum(v,1);B=stern_untrimmed(a,q)
 above=v>1
 if np.any(above):
  A=a[above];V=v[above];p=stern_untrimmed(A,np.ones(len(A)));p0=stern_untrimmed(A,np.full(len(A),.99))
  B[above]=p+(p-p0)/.01*(V-1)[:,None]
 x=B[:,0];w=smooth((x-4)/2)*smooth((17-x)/3)*smooth((abs(B[:,1])-2)/2);mask=w>0
 if np.any(mask):
  A=a[mask];Z=B[mask,2];old=np.hypot(B[mask,0]-pole,B[mask,1]);r=old+w[mask]*(parent_r(A,Z,old)-old)
  B[mask,0]=pole+r*np.cos(A);B[mask,1]=r*np.sin(A)
 return B
def outward(a,v):
 da=1e-4;dv=1e-4;d1=untrimmed(a+da,v)-untrimmed(a-da,v);d2=untrimmed(a,v+dv)-untrimmed(a,v-dv);N=np.cross(d1,d2);N/=np.maximum(np.linalg.norm(N,axis=1),1e-12)[:,None];return N
def offset_parent(a,v,t):return untrimmed(a,v)-t*outward(a,v)

"""Replace the poor rail-angle representation of the side/bow parent using
one smooth physical-coordinate graph (selected on independent source data).
Retain exact existing rail attachment; trim/pin only close to this boundary.
No source mesh required at evaluation."""
import json,numpy as np
from pathlib import Path
exec(Path('stern-parent-bottom.py').read_text().split("if __name__=='__main__':")[0])
stern_surface=surface
D=next(r for r in json.load(open('bow-join-parent-fits.json')) if r['kind']=='world' and r['dx']==5 and r['dz']==8)
bow_coeff=np.array(D['coeff']).reshape(D['dx']+1,D['dz']+1)
bow_deriv=np.polynomial.chebyshev.chebder(bow_coeff,axis=0)/6.5
def yparent(x,z):return np.polynomial.chebyshev.chebval2d((x-10.5)/6.5,(z-10)/10,bow_coeff)
def xderiv(x,z):return np.polynomial.chebyshev.chebval2d((x-10.5)/6.5,(z-10)/10,bow_deriv)
def parent_r(a,z,r):
 s=abs(np.sin(a));c=np.cos(a);r=r.copy()
 for _ in range(8):
  x=pole+r*c;f=r*s-yparent(x,z);d=s-c*xderiv(x,z)
  r-=np.clip(f/np.where(abs(d)>1e-6,d,1e-6),-1,1)
 return r
def smooth(v):
 q=np.clip(v,0,1);return q*q*(3-2*q)
def surface(a,v):
 a=np.asarray(a);v=np.asarray(v);B=stern_surface(a,v)
 x=B[:,0];w=smooth((x-4)/2)*smooth((17-x)/3)*smooth((abs(B[:,1])-2)/2);mask=w>0
 if not np.any(mask):return B
 A=a[mask];vv=v[mask];Z=B[mask,2];old=np.hypot(B[mask,0]-pole,B[mask,1]);T,rt,rb,dz=radii(A)
 r=parent_r(A,Z,old)
 q=np.zeros_like(r)
 m=(T[:,0]>=4)&(T[:,0]<=17)
 # Correct tiny rail boundary disagreement only near v=1, never globally.
 q[m]=rt[m]-parent_r(A[m],T[m,2],rt[m])
 corrected=r+q*smooth((vv-.8)/.2)
 w=w[mask];r=old+w*(corrected-old)
 B[mask,0]=pole+r*np.cos(A);B[mask,1]=r*np.sin(A)
 return B
def implicit(P):
 a=np.arctan2(P[:,1],P[:,0]-pole);T,*_=radii(a);v=P[:,2]/T[:,2];Q=surface(a,v)
 return np.hypot(P[:,0]-pole,P[:,1])-np.hypot(Q[:,0]-pole,Q[:,1])

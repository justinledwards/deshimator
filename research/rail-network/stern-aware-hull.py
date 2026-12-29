import os
"""Integrate the analytic stern parent supports and rolling corner into
the single hull evaluator. Exact existing rail and bottom curve constraints
remain pinned. Blend only in the independently measured parent-support
overlap; the corner itself is evaluated from the rolling intersection.
Experimental parent operation, no source mesh used during evaluation."""
import json,numpy as np,math
from pathlib import Path
from mathutils import Vector
from mathutils.bvhtree import BVHTree
# Original parent surface/rail parameterization.
src=Path('reconstruct-hawse.py').read_text();exec(src[src.index('recipe=json.load'):src.index("dt=np.dtype")])
def base_surface(a,v):
 T,rt,rb,dz=radii(a);delta=rt-rb;d=T[:,2]*dz;base=rb+delta*v+v*(v-1)*(d-delta)
 r=base+design(a,v,row['radial_knots'],row['profile_degree'])@np.array(row['coeff'])
 return np.stack([pole+r*np.cos(a),r*np.sin(a),T[:,2]*v],1)
# Generate the rolling surface itself from the independent parent supports.
src=Path('replay-stern-corner.py').read_text();start=src.index("D=json.load(open('stern-corner-fit.json'))");end=src.index('# Independent 3D original triangle validation');src1=src[start:end].replace('zroot(.4),zroot(8.1)','zroot(-.1),zroot(9.35)')
# Keep function names distinct from parent surface.
src1=src1.replace('def surface(', 'def corner_surface(').replace('surface(m,R,[u])','corner_surface(m,R,[u])').replace('surface(z,R,[u])','corner_surface(z,R,[u])')
exec(src1)
CP,CF=generate(2.,81,49);Ctree=BVHTree.FromPolygons([Vector(p) for p in CP],CF.tolist(),all_triangles=True)
# Given physical ray and z, exact rear and ruled side equations supply
# the sharp intersection envelope. The generated rolling corner replaces
# that envelope where the convex blend is present.
def stern_r(a,z):
 a=np.abs(a);E=np.c_[np.cos(a),np.sin(a)]
 x0=xrear(z);Z=z/8;c0=np.polynomial.polynomial.polyval(Z,sidec[0]);c1=np.polynomial.polynomial.polyval(Z,sidec[1])
 sidepole=c0+c1*(pole+20)/5;den=np.sin(a)-c1*np.cos(a)/5
 rside=np.divide(sidepole,den,out=np.full_like(z,1000.),where=den>1e-8)
 rrear=np.divide(x0-pole,np.cos(a),out=np.full_like(z,1000.),where=np.cos(a)<-1e-8)
 r=np.minimum(rside,rrear)
 for i in range(len(a)):
  if a[i]<1.9 or a[i]>3.0:continue
  p,n,k,d=Ctree.ray_cast(Vector((pole,0,float(z[i]))),Vector((float(E[i,0]),float(E[i,1]),0)),100)
  if p is not None:r[i]=math.hypot(p[0]-pole,p[1])
 return r
def surface(a,v):
 a=(a+math.pi)%(2*math.pi)-math.pi;B=base_surface(a,v);T,rt,rb,dz=radii(a)
 # The analytic model is only used where its aft parent supports were
 # verified. Outside this domain, preserve the earlier whole hull candidate.
 s=np.clip((-B[:,0]-15.5)/4.5,0,1);w=s*s*(3-2*s);active=w>0
 if not np.any(active):return B
 A=a[active];V=v[active];Z=B[active,2];Tz=T[active,2]
 q=stern_r(A,Z)
 # Pin bottom and top to the same shared boundaries, and smoothly correct
 # only the small support mismatch across the parent chart.
 r0=stern_r(A,np.zeros_like(Z));r1=stern_r(A,Tz)
 q=q+(1-V)*(rb[active]-r0)+V*(rt[active]-r1)
 old=np.hypot(B[active,0]-pole,B[active,1]);q=old+(q-old)*w[active]
 B[active,0]=pole+q*np.cos(A);B[active,1]=q*np.sin(A)
 return B
def implicit(P):
 a=np.arctan2(P[:,1],P[:,0]-pole);T,*_=radii(a);v=P[:,2]/T[:,2];Q=surface(a,v)
 return np.hypot(P[:,0]-pole,P[:,1])-np.hypot(Q[:,0]-pole,Q[:,1])
if __name__=='__main__':
 dt=np.dtype([('normal','<f4',(3,)),('v','<f4',(3,3)),('attr','<u2')]);TT=np.frombuffer(open(os.environ['BENCHY_STL'],'rb').read(),dtype=dt,offset=84)['v'].astype(float)
 def bvh(T):
  P,I=np.unique(T.reshape(-1,3),axis=0,return_inverse=True);return BVHTree.FromPolygons([Vector(x) for x in P],I.reshape(-1,3).tolist(),all_triangles=True)
 target=bvh(TT)
 a=np.linspace(-math.pi,math.pi,301,endpoint=False);v=np.linspace(0,1,31);A,V=np.meshgrid(a,v,indexing='ij');Q=base_surface(A.ravel(),V.ravel());P=surface(A.ravel(),V.ravel());mask=(Q[:,0]<-19.5)&(V.ravel()>.03)&(V.ravel()<.97)
 def stat(Q):
  e=np.array([target.find_nearest(Vector(p))[3] for p in Q]);return dict(p95=float(np.percentile(e,95)),max=float(max(e)),within_0p1=float(np.mean(e<=.1)))
 print('aft before',stat(Q[mask]),'after',stat(P[mask]),flush=True)

import os
"""Test a 2mm normal shell from the recovered parent hull, then predict
the 1mm rolling intersection with tangent deck profile. The exact cap
attachment is reused; deviations of parent support remain flagged."""
import numpy as np,math,json,gzip
from pathlib import Path
from mathutils import Vector
from mathutils.bvhtree import BVHTree
src=Path('reconstruct-hawse.py').read_text();exec(src[src.index('recipe=json.load'):src.index("dt=np.dtype")])
def parent(a,v):
 a=(a+math.pi)%(2*math.pi)-math.pi;T,rt,rb,dz=radii(a);delta=rt-rb;d=T[:,2]*dz
 z=T[:,2]*v;base=rb+delta*v+v*(v-1)*(d-delta)
 v0=np.minimum(v,1);r=base+design(a,v0,row['radial_knots'],row['profile_degree'])@np.array(row['coeff'])
 # Continue the unrounded parent along its recovered tangent past the
 # outer rail fillet. Do not extrapolate the high-order residual modes.
 r=np.where(v>1,rt+(v-1)*d,r)
 return np.stack([pole+r*np.cos(a),r*np.sin(a),z],1)
def normal(a,v):
 da=1e-4;dv=1e-4;u=parent(a+da,v)-parent(a-da,v);z=parent(a,v+dv)-parent(a,v-dv);n=np.cross(u,z);n/=np.maximum(np.linalg.norm(n,axis=1),1e-12)[:,None];return n
def off(a,v,d):return parent(a,v)-d*normal(a,v)
# Exact deck profile, three planar supports and two 1mm tangent bends.
DE=json.load(open('deck-profile-recipe.json'));m0,b0=DE['rear'];m1,b1=DE['ramp'];m2,b2=DE['bow'];C1,C2=np.array(DE['centers']);P0,P1,P2,P3=np.array(DE['tangencies']);Rd=DE['radius']
def dz(x):
 if x<P0[0]:return m0*x+b0
 if x<P1[0]:return C1[1]-math.sqrt(max(0,Rd*Rd-(x-C1[0])**2))
 if x<P2[0]:return m1*x+b1
 if x<P3[0]:return C2[1]+math.sqrt(max(0,Rd*Rd-(x-C2[0])**2))
 return m2*x+b2
def dm(x):
 if x<P0[0]:return m0
 if x<P1[0]:return (x-C1[0])/math.sqrt(max(1e-12,Rd*Rd-(x-C1[0])**2))
 if x<P2[0]:return m1
 if x<P3[0]:return -(x-C2[0])/math.sqrt(max(1e-12,Rd*Rd-(x-C2[0])**2))
 return m2
DX=np.linspace(-30,31,16001);DZ=np.array([dz(x) for x in DX]);DM=np.array([dm(x) for x in DX]);DN=np.sqrt(1+DM*DM)
# Offset upward by floor fillet radius; lower bend collapses to a point
# at its exact 1mm concave radius, so remove numerically repeated x.
OXD=DX-DM/DN;OZD=DZ+1/DN
ii=np.r_[True,np.diff(OXD)>1e-8];OXD=OXD[ii];OZD=OZD[ii];DMS=DM[ii]
I=np.array(json.load(open('closed-cap-constrained.json'))['innerAttachment']);ai=np.arctan2(I[:,1],I[:,0]-pole);T0,*_=radii(ai);a=ai.copy();v=I[:,2]/T0[:,2]
# Invert shell map in (physical azimuth, height) for top cap attachment.
def F(a,v):
 P=off(a,v,2);aa=np.arctan2(P[:,1],P[:,0]-pole);d=(aa-ai+math.pi)%(2*math.pi)-math.pi;return np.stack([d*20,P[:,2]-I[:,2]],1)
for j in range(10):
 f=F(a,v);da=1e-4;dv=1e-4;J=np.stack([(F(a+da,v)-f)/da,(F(a,v+dv)-f)/dv],2);det=J[:,0,0]*J[:,1,1]-J[:,0,1]*J[:,1,0];det=np.where(abs(det)<1e-10,1e-10,det)
 x=(J[:,1,1]*f[:,0]-J[:,0,1]*f[:,1])/det;y=(-J[:,1,0]*f[:,0]+J[:,0,0]*f[:,1])/det
 a-=np.clip(x,-.025,.025);v-=np.clip(y,-.04,.04)
top=off(a,v,2);toperr=np.linalg.norm(top-I,axis=1);print('top attachment offset discrepancy',np.percentile(toperr,[0,50,95,100]),flush=True)
# Intersection of 3mm hull-offset support and 1mm deck-offset support.
def floorF(v):
 C=off(a,v,3);return C[:,2]-np.interp(C[:,0],OXD,OZD)
lo=np.full(len(a),.03);hi=v.copy();fl=floorF(lo);fh=floorF(hi);ok=fl*fh<=0
print('floor brackets',sum(ok),'of',len(ok),flush=True)
for _ in range(36):
 m=(lo+hi)/2;fm=floorF(m);w=fl*fm<=0;hi=np.where(w,m,hi);lo=np.where(w,lo,m);fl=np.where(w,fl,fm)
vb=(lo+hi)/2;C=off(a,vb,3);S=parent(a,vb);No=normal(a,vb);Ndeck=np.c_[-np.interp(C[:,0],OXD,DMS),np.zeros(len(a)),np.ones(len(a))];Ndeck/=np.linalg.norm(Ndeck,axis=1)[:,None]
E=No;F=-Ndeck-E*((-Ndeck*E).sum(1))[:,None];F/=np.maximum(np.linalg.norm(F,axis=1),1e-12)[:,None];th=np.arccos(np.clip((-Ndeck*E).sum(1),-1,1));floor=C-Ndeck
# Wall and floor fillet share the exact rolling contact; top cap exact ring.
# Top discrepancy is an explicit bounded boundary correction, experimental.
rings=[I]
for u in np.linspace(0,1,21)[1:]:
 vv=v+(vb-v)*u;P=off(a,vv,2);P+=(I-top)*(1-u)**3;rings.append(P)
for u in np.linspace(0,1,7)[1:]:rings.append(C+np.cos(th*u)[:,None]*E+np.sin(th*u)[:,None]*F)
P=np.array(rings).transpose(1,0,2).reshape(-1,3);n=len(rings);faces=[]
for i in range(len(a)):
 j=(i+1)%len(a)
 for k in range(n-1):
  p=i*n+k;q=j*n+k;faces.extend([(p,q,q+1),(p,q+1,p+1)])
faces=np.array(faces)
dt=np.dtype([('normal','<f4',(3,)),('v','<f4',(3,3)),('attr','<u2')]);TT=np.frombuffer(open(os.environ['BENCHY_STL'],'rb').read(),dtype=dt,offset=84)['v'].astype(float);rid=np.array(json.load(gzip.open(Path(os.environ.get('BENCHY_REPORT','../meshfeatures/results/benchy.json.gz'))))['faceRegion'])
def bvh(T):
 P,I=np.unique(T.reshape(-1,3),axis=0,return_inverse=True);return BVHTree.FromPolygons([Vector(x) for x in P],I.reshape(-1,3).tolist(),all_triangles=True)
target=bvh(TT);source=TT[np.isin(rid,[404,441,321])];recon=bvh(P[faces])
def stat(e):return {'p95':float(np.percentile(e,95)),'max':float(max(e)),'within_0p1':float(np.mean(e<=.1))}
f=stat(np.array([target.find_nearest(Vector(p))[3] for p in np.r_[P,P[faces].mean(1)]]));q=np.r_[source.reshape(-1,3),source.mean(1)];r=stat(np.array([recon.find_nearest(Vector(p))[3] for p in q]))
print('candidate inner shell',len(faces),f,r,flush=True)
Path('inner-shell-offset-candidate.json').write_text(json.dumps({'vertices':P.tolist(),'faces':faces.tolist(),'ringSize':n,'floorAttachment':floor.tolist(),'topDiscrepancy':toperr.tolist(),'validFloorBrackets':int(sum(ok)),'forward':f,'reverse':r},separators=(',',':')))

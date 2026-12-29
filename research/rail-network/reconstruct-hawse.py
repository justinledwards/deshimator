import os
"""Recover a collar from its two support surfaces, predict intersection
with parent hull, and emit shared ring geometry. No source target boundary
vertices are copied into the recipe."""
import numpy as np,math,json,gzip
from pathlib import Path
from mathutils import Vector
from mathutils.bvhtree import BVHTree
recipe=json.load(open('closed-rail-angular-recipe.json'));R=recipe['radius'];pole=recipe['pole']
src=Path('replay-closed-rail.py').read_text();exec(src[src.index("P=recipe['profile']"):src.index('P,F,nodes=mesh')]);rail_geometry=geometry
B0=json.load(open('bottom-guide-uniform-seed-recipe.json'));row=min(json.load(open('tangent-loft-fits.json')),key=lambda r:r['heldout_normal_proxy']['p95'])
# Use the compact 130 coefficient alternative; same geometry accuracy.
row=next(r for r in json.load(open('tangent-loft-fits.json')) if r['controls']==130)
phi=np.linspace(-math.pi,math.pi,4097);A=rail_geometry(phi,recipe,5)[:,0,:];az=np.unwrap(np.arctan2(A[:,1],A[:,0]-pole));order=np.argsort(az);az=az[order];phi=phi[order]
def radii(a):
 p=np.interp(a,az,phi);T=rail_geometry(p,recipe,5)[:,0,:];radial=bmat(abs(p)/math.pi,recipe['radial_knots'])@np.array(recipe['radial_controls'])
 xx=pole+radial*np.cos(p);yy=radial*np.sin(p);zz=np.interp(xx,OX,OZ);C=np.c_[xx,yy,zz];n=(C-T)/R;nr=n[:,0]*np.cos(a)+n[:,1]*np.sin(a);dz=-n[:,2]/np.where(abs(nr)>1e-6,nr,1e-6)
 rt=np.hypot(T[:,0]-pole,T[:,1]);rb=bmat(abs(a)/math.pi,B0['knots'])@np.array(B0['controls'])
 return T,rt,rb,dz
def design(a,v,k,degree):
 W=bmat(abs(a)/math.pi,k);H=np.stack([v*(1-v)**2*np.polynomial.chebyshev.chebval(2*v-1,[0]*i+[1]) for i in range(degree)],1)
 return (W[:,:,None]*H[:,None,:]).reshape(len(a),-1)
def implicit(P):
 a=np.arctan2(P[:,1],P[:,0]-pole);T,rt,rb,dz=radii(a);v=P[:,2]/T[:,2];delta=rt-rb;d=T[:,2]*dz
 base=rb+delta*v+v*(v-1)*(d-delta);r=base+design(a,v,row['radial_knots'],row['profile_degree'])@np.array(row['coeff'])
 return np.hypot(P[:,0]-pole,P[:,1])-r
dt=np.dtype([('normal','<f4',(3,)),('v','<f4',(3,3)),('attr','<u2')]);T=np.frombuffer(open(os.environ['BENCHY_STL'],'rb').read(),dtype=dt,offset=84)['v'].astype(float)
D=json.load(gzip.open(Path(os.environ.get('BENCHY_REPORT','../meshfeatures/results/benchy.json.gz'))));rid=np.array(D['faceRegion']);b=D['regions'][51]['model'];o=np.array(b['origin']);axis=np.array(b['axis']);U=np.cross(axis,[0,0,1]);U/=np.linalg.norm(U);V=np.cross(axis,U)
def stat(e):return dict(p95=float(np.percentile(abs(e),95)),max=float(max(abs(e))),rms=float(np.sqrt(np.mean(e*e))),within_0p1=float(np.mean(abs(e)<=.1)))
def features(r,th,degree,harmonics):
 cols=[r**i for i in range(degree+1)]
 for j in range(1,harmonics+1):
  cols.extend([np.cos(j*th),np.sin(j*th)])
  if degree>0:cols.extend([r*np.cos(j*th),r*np.sin(j*th)])
 return np.stack(cols,1)
def coords(P):
 A=P-o;x,y,z=A@U,A@V,A@axis;return np.hypot(x,y),np.arctan2(y,x),z
# Learn the collar annulus axial height in bore coordinates. Shape
# hypotheses compete on heldout samples; no source edge vertices stored.
p=np.unique(T[rid==434].reshape(-1,3),axis=0);r,th,z=coords(p);mask=np.arange(len(p))%2==0;fits=[]
for degree in [1,2,3]:
 for harmonics in [1,2,3,4]:
  X0=features(r,th,degree,harmonics);c=np.linalg.lstsq(X0[mask],z[mask],rcond=None)[0];e=stat(X0[~mask]@c-z[~mask]);fits.append({'degree':degree,'harmonics':harmonics,'coeff':c.tolist(),'heldout':e})
print('annulus fits',[(f['degree'],f['harmonics'],f['heldout']['p95']) for f in fits],flush=True)
f=min(fits,key=lambda f:f['heldout']['p95']+.0003*len(f['coeff']));print('selected annular profile',f,flush=True)
p=np.unique(T[rid==438].reshape(-1,3),axis=0);r,th,z=coords(p);mask=np.arange(len(p))%2==0;wall=[]
for degree in [1,2]:
 for harmonics in [1,2,3]:
  X0=features(z,th,degree,harmonics);c=np.linalg.lstsq(X0[mask],r[mask],rcond=None)[0];e=stat(X0[~mask]@c-r[~mask]);wall.append({'degree':degree,'harmonics':harmonics,'coeff':c.tolist(),'heldout':e})
g=min(wall,key=lambda f:f['heldout']['p95']+.0003*len(f['coeff']));print('selected wall profile',g,flush=True)
def h(r,t):return features(r,t,f['degree'],f['harmonics'])@np.array(f['coeff'])
def wallradius(z,t):return features(z,t,g['degree'],g['harmonics'])@np.array(g['coeff'])
def xyz(r,t,z):return o+r[:,None]*(np.cos(t)[:,None]*U+np.sin(t)[:,None]*V)+z[:,None]*axis
def bisect(fn,a,b):
 fa=fn(a);fb=fn(b);print('bracket failures',int(sum(fa*fb>0)),flush=True)
 if np.any(fa*fb>0):raise ValueError('no root')
 for _ in range(33):
  m=(a+b)/2;fm=fn(m);w=fa*fm<=0;b=np.where(w,m,b);a=np.where(w,a,m);fa=np.where(w,fa,fm)
 return (a+b)/2
th=np.linspace(0,2*np.pi,72,endpoint=False)
zt=bisect(lambda a:a-h(wallradius(a,th),th),np.full(len(th),.5),np.full(len(th),1.7));rt=wallradius(zt,th)
zb=bisect(lambda a:implicit(xyz(wallradius(a,th),th,a)),np.full(len(th),.2),np.full(len(th),1.4));rb=wallradius(zb,th)
ri=np.full(len(th),b['radius']);zi=h(ri,th)
# Shared base, wall lip and bore annulus edges generated exactly once.
rings=[]
for a in np.linspace(0,1,4)[:-1]:
 z=zb+(zt-zb)*a;r=wallradius(z,th);rings.append(xyz(r,th,z))
for a in np.linspace(0,1,5):
 r=rt+(ri-rt)*a;z=h(r,th);rings.append(xyz(r,th,z))
P=np.array(rings).transpose(1,0,2).reshape(-1,3);F0=[];n=len(rings)
for i in range(len(th)):
 j=(i+1)%len(th)
 for k in range(n-1):
  a=i*n+k;b=j*n+k;F0.extend([(a,b,b+1),(a,b+1,a+1)])
F0=np.array(F0)
def bvh(T):
 p,i=np.unique(T.reshape(-1,3),axis=0,return_inverse=True);return BVHTree.FromPolygons([Vector(x) for x in p],i.reshape(-1,3).tolist(),all_triangles=True)
target=bvh(T[np.isin(rid,[434,438])]);recon=bvh(P[F0]);Q=np.r_[P,P[F0].mean(1)];ref=T[np.isin(rid,[434,438])];q=np.r_[ref.reshape(-1,3),ref.mean(1)]
print('collar',len(F0),'forward',stat(np.array([target.find_nearest(Vector(x))[3] for x in Q])),'reverse',stat(np.array([recon.find_nearest(Vector(x))[3] for x in q])),flush=True)
# Test predicted base connection to actual region-438↔576 boundary.
a=P.reshape(-1,n,3)[:,0,:];p,idx=np.unique(T[np.isin(rid,[438,576])].reshape(-1,3),axis=0,return_inverse=True);idx=idx.reshape(-1,3);labs=rid[np.isin(rid,[438,576])]
from collections import defaultdict
ed=defaultdict(set)
for f0,i in zip(idx,labs):
 for s,t in zip(f0,np.roll(f0,-1)):ed[tuple(sorted((int(s),int(t))))].add(int(i))
edge=np.array([p[list(e)] for e,z in ed.items() if z=={438,576}])
def dist(q,a,b):
 v=b-a;u=((q[:,None]-a)*v).sum(2)/np.maximum((v*v).sum(1),1e-16);return np.linalg.norm(q[:,None]-(a+np.clip(u,0,1)[:,:,None]*v),axis=2).min(1)
print('predicted base to withheld trim edge',stat(dist(a,edge[:,0],edge[:,1])),'reverse',stat(dist(edge.reshape(-1,3),a,np.roll(a,-1,axis=0))),flush=True)
Path('hawse-predicted-ring.json').write_text(json.dumps({'vertices':P.tolist(),'faces':F0.tolist(),'ringSize':n,'base':a.tolist(),'bore':P.reshape(-1,n,3)[:,-1,:].tolist(),'boreOrigin':o.tolist(),'boreAxis':axis.tolist(),'annulus':f,'wall':g,'boreRadius':float(D['regions'][51]['model']['radius']),'allAnnulusFits':fits,'allWallFits':wall},separators=(',',':')))

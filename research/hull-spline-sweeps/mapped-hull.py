"""Mapped cylindrical spline test on a stock outer skin. No source faces in
the recipe: fixed cylindrical frame plus periodic/radial cubic data only."""
import numpy as np, math, struct, pathlib, gzip, json, sys
from scipy.interpolate import CubicSpline
ROOT=pathlib.Path('.')
SRC=ROOT/'stock-hull-exterior.stl'
raw=SRC.read_bytes()
t=np.frombuffer(raw[84:],dtype=np.dtype([('normal','<f4',(3,)),('v','<f4',(3,3)),('attr','<u2')]))['v'].astype(np.float64)
v=t.reshape(-1,3);origin=(v.min(axis=0)+v.max(axis=0))/2;origin[2]=0
lo=float(v[:,2].min());hi=float(v[:,2].max())
ANGLE=1024;HEIGHT=65
th=np.linspace(0,2*np.pi,ANGLE,endpoint=False);zz=np.linspace(lo,hi,HEIGHT)
uu=np.array([np.cos(th),np.sin(th)]).T
data=[]
for i,z0 in enumerate(zz):
 z=z0+1e-7 if i==0 else z0-1e-7 if i==HEIGHT-1 else z0+1e-9
 f=t[(t[:,:,2].min(axis=1)<z)&(t[:,:,2].max(axis=1)>z)]
 points=[]
 for a,b in ((0,1),(1,2),(2,0)):
  aa=f[:,a];bb=f[:,b];mask=(aa[:,2]-z)*(bb[:,2]-z)<0
  q=np.full((len(f),2),np.nan)
  q[mask]=(aa[mask,:2]+((z-aa[mask,2])/(bb[mask,2]-aa[mask,2]))[:,None]*(bb[mask,:2]-aa[mask,:2]))-origin[:2]
  points.append(q)
 points=np.stack(points,axis=1);valid=np.isfinite(points[:,:,0]);assert (valid.sum(axis=1)==2).all()
 p=points[valid].reshape(-1,2,2);a=p[:,0];d=p[:,1]-a
 det=d[:,0,None]*uu[:,1]-d[:,1,None]*uu[:,0]
 with np.errstate(divide='ignore',invalid='ignore'):
  frac=(a[:,1,None]*uu[:,0]-a[:,0,None]*uu[:,1])/det
  hit=(a[:,0,None]+frac*d[:,0,None])*uu[:,0]+(a[:,1,None]+frac*d[:,1,None])*uu[:,1]
 hit[(frac<0)|(frac>1)|(hit<=0)]=np.nan
 r=np.nanmax(hit,axis=0)
 assert np.isfinite(r).all()
 # Distinct positive radial intersections indicate a non-star-shaped section.
 rmin=np.nanmin(hit,axis=0)
 if np.nanmax(r-rmin)>.005:raise ValueError(f'not star-shaped {z}: {np.nanmax(r-rmin)}')
 data.append(r)
data=np.array(data)
# Greedy feature-relative chord sampling. Evaluate all cross-sections, not
# one favored silhouette. The fit data are used only to propose stations.
xy=data[:,:,None]*uu[None,:,:]
def theta_indices(n):
 x=np.concatenate([xy,xy[:,:1]],axis=1)
 idx=[0,ANGLE//4,ANGLE//2,3*ANGLE//4,ANGLE]
 while len(idx)<n+1:
  best=(-1,None,None)
  for k,(a,b) in enumerate(zip(idx,idx[1:])):
   if b<=a+1:continue
   A=x[:,a,:];B=x[:,b,:];d=B-A
   p=x[:,a+1:b,:]-A[:,None,:]
   frac=np.clip((p*d[:,None,:]).sum(axis=2)/((d*d).sum(axis=1)[:,None]+1e-20),0,1)
   err=np.linalg.norm(p-frac[:,:,None]*d[:,None,:],axis=2)
   mx=err.max(axis=0);j=int(np.argmax(mx))
   if mx[j]>best[0]:best=(float(mx[j]),k,a+1+j)
  idx.insert(best[1]+1,best[2])
 return np.array(idx[:-1])
def height_indices(n):
 idx=[0,HEIGHT-1]
 while len(idx)<n:
  best=(-1,None,None)
  for k,(a,b) in enumerate(zip(idx,idx[1:])):
   if b<=a+1:continue
   A=data[a];B=data[b];frac=(zz[a+1:b]-zz[a])/(zz[b]-zz[a]);pred=A[None,:]+frac[:,None]*(B-A)[None,:]
   mx=np.abs(data[a+1:b]-pred).max(axis=1);j=int(np.argmax(mx))
   if mx[j]>best[0]:best=(float(mx[j]),k,a+1+j)
  idx.insert(best[1]+1,best[2])
 return np.array(idx)
# Compact periodic cubic spline controls; store separately from output tessellation.
kt=theta_indices(200);kz=height_indices(41)
recipe=dict(origin=origin.tolist(),theta=th[kt].tolist(),z=zz[kz].tolist(),rho=data[np.ix_(kz,kt)].astype(np.float32).tolist())
def render(recipe,theta,z,path):
 x=np.array(recipe['theta']);y=np.array(recipe['rho']);h=np.array(recipe['z']);c=np.array(recipe['origin'])
 stage=CubicSpline(np.r_[x,2*np.pi],np.c_[y,y[:,0]],axis=1,bc_type='periodic')(theta)
 rho=CubicSpline(h,stage,axis=0)(z)
 P=np.stack([rho*np.cos(theta)[None,:]+c[0],rho*np.sin(theta)[None,:]+c[1],np.broadcast_to(z[:,None],rho.shape)],axis=-1).astype(np.float32)
 F=[];n=len(theta)
 for j in range(len(z)-1):
  for i in range(n):
   k=(i+1)%n;a,b,c,d=P[j,i],P[j,k],P[j+1,i],P[j+1,k]
   F.extend(((a,b,c),(b,d,c)))
 out=bytearray(b'Mapped periodic cubic spline hull'.ljust(80,b'\0')+struct.pack('<I',len(F)))
 for f in F:
  a,b,c=f;n=np.cross(b-a,c-a);n=n/np.linalg.norm(n);out.extend(struct.pack('<12fH',*n,*a,*b,*c,0))
 pathlib.Path(path).write_bytes(out)
 return len(F)
# Solve station ratios at exactly requested budget; source-free recipe is the
# same measured field, only output station lists differ.
for n in [50,64,80,100,125,160]:
 m=min(HEIGHT,4000//(2*n)+1)
 a=theta_indices(n);b=height_indices(m);name=f'mapped-{n}x{m}'
 r=dict(recipe,outputTheta=th[a].tolist(),outputZ=zz[b].tolist())
 with gzip.open(name+'.json.gz','wt') as f:json.dump(r,f,separators=(',',':'))
 print(name,render(r,np.array(r['outputTheta']),np.array(r['outputZ']),name+'.stl'),pathlib.Path(name+'.json.gz').stat().st_size)

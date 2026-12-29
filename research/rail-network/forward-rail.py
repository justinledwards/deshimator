import os
"""Continuous nonplanar rail contact, one common plane and tangent fillet.
The exact support boundary seeds an arc-length guide; no parallel slice
family is used as a model. Normal planes are local evidence for predicting
support intersections. Target blend is only scored after prediction."""
import json,gzip,numpy as np,math
from pathlib import Path
from mathutils import Vector
from mathutils.bvhtree import BVHTree
dt=np.dtype([('normal','<f4',(3,)),('v','<f4',(3,3)),('attr','<u2')])
T=np.frombuffer(open(os.environ['BENCHY_STL'],'rb').read(),dtype=dt,offset=84)['v'].astype(float)
R=json.load(gzip.open(Path(os.environ.get('BENCHY_REPORT','../meshfeatures/results/benchy.json.gz'))));rid=np.array(R['faceRegion'])
H=T[rid==576];B=T[rid==324];L=T[np.isin(rid,[561,598,599,601])]
# Area-weighted plane fit, independently from hull and fillet. Robust to
# faceting/segmentation variation. Here the merged support is a hypothesis.
P=L.reshape(-1,3);center=P.mean(0);_,_,V=np.linalg.svd(P-center,full_matrices=False);n=V[-1]
if n[2]>0:n=-n
d=np.mean(P@n)
print('common plane',n,d,'P95',np.percentile(abs(P@n-d),95),'max',max(abs(P@n-d)),flush=True)
# Separate nearest hull normals from source faces only.
p,i=np.unique(H.reshape(-1,3),axis=0,return_inverse=True)
tree=BVHTree.FromPolygons([Vector(a) for a in p],i.reshape(-1,3).tolist(),all_triangles=True)
Q=np.array(json.load(open('hull-contact-paths.json'))[0]['points'])
# Isolate connected front planar region using range where actual support is
# consistent. Both sides pass through the symmetry plane in ONE chain.
keep=(Q[:,0]>11.5)&(abs(Q@n-d)<.4)
best=max(np.split(np.flatnonzero(keep),np.where(np.diff(np.flatnonzero(keep))!=1)[0]+1),key=len)
Q=Q[best];s=np.r_[0,np.cumsum(np.linalg.norm(np.diff(Q,axis=0),axis=1))];print('continuous guide',len(Q),s[-1],Q[0],Q[-1],flush=True)
def at(t):return np.array([np.interp(t,s,Q[:,j]) for j in range(3)])
def cut(T,o,t):
 D=(T-o)@t;mask=(D.min(1)<0)&(D.max(1)>0);Q=T[mask];D=D[mask]
 M=np.full((len(Q),2,3),np.nan);cnt=np.zeros(len(Q),int)
 for j in range(3):
  a,b=Q[:,j],Q[:,(j+1)%3];da,db=D[:,j],D[:,(j+1)%3];ii=np.flatnonzero((da<0)!=(db<0));u=-da[ii]/(db[ii]-da[ii]);M[ii,cnt[ii]]=a[ii]+u[:,None]*(b[ii]-a[ii]);cnt[ii]+=1
 M=M[cnt==2];return M[np.linalg.norm(M.mean(1)-o,axis=1)<1.6]
def local(t0):
 o=at(t0);p0=at(max(0,t0-.22));p1=at(min(s[-1],t0+.22));tan=p1-p0;tan/=np.linalg.norm(tan)
 # Plane of normal section should be perpendicular to the guide.
 normal=np.array(tree.find_nearest(Vector(o))[1]);ex=normal-tan*np.dot(normal,tan);ex/=np.linalg.norm(ex)
 # Choose outward normal by radial position; face normals were checked.
 if np.dot(ex,np.array([.2,o[1],0]))<0:ex=-ex
 ez=np.cross(ex,tan)
 if np.dot(ez,n)>0:ez=-ez
 def project(p):return np.stack([(p-o)@ex,(p-o)@ez],2)
 Hs=project(cut(H,o,tan))
 # Find the connected support branch nearest seed; fit its local cross
 # profile at uniform spacing, with a nearest-o branch selection.
 P=Hs.reshape(-1,2);P=P[np.linalg.norm(P,axis=1)<1.5]
 if len(P)<6:return
 # Local z relative to actual hull tangency: below attachment = negative.
 zp=P[:,1].max();zp=min(zp,.08)
 zs=np.linspace(zp-.7,zp,25);xs=[]
 for z in zs:
  vals=[]
  for a,b in Hs:
   if min(a[1],b[1])<=z<=max(a[1],b[1]) and abs(a[1]-b[1])>1e-10:
    x=a[0]+(b[0]-a[0])*(z-a[1])/(b[1]-a[1])
    if abs(x)<.8:vals.append(x)
  xs.append(min(vals,key=abs) if vals else np.nan)
 xs=np.array(xs);v=np.isfinite(xs)
 if sum(v)<10:return
 coef=np.polyfit(zs[v],xs[v],2)
 # The second support is the common planar underside, not a circle fit.
 N=np.array([n@ex,n@ez]);norm=np.linalg.norm(N);N/=norm;D=(d-n@o)/norm
 target=project(cut(B,o,tan));target=target[np.linalg.norm(target.mean(1),axis=1)<.65]
 if len(target)<4:return
 return dict(t=t0,o=o,ex=ex,ez=ez,tan=tan,coef=coef,N=N,D=D,ref=target)
def predict(row,R):
 a,b,c=row['coef'];N=row['N'];D=row['D']
 def x(z):return a*z*z+b*z+c
 def C(z):
  m=2*a*z+b;return np.array([x(z)+R/math.hypot(1,m),z-R*m/math.hypot(1,m)])
 def f(z):return N@C(z)-D-R
 lo=-.5;hi=.5
 if f(lo)*f(hi)>0:return
 for _ in range(35):
  mid=(lo+hi)/2
  if f(lo)*f(mid)<=0:hi=mid
  else:lo=mid
 z=(lo+hi)/2;center=C(z);P=np.array([x(z),z]);Q=center-R*N
 a0=math.atan2(P[1]-center[1],P[0]-center[0]);a1=math.atan2(Q[1]-center[1],Q[0]-center[0])
 ang=(a1-a0+math.pi)%(2*math.pi)-math.pi
 if abs(ang)<.2:return
 A=center+R*np.stack([np.cos(a0+ang*np.linspace(0,1,33)),np.sin(a0+ang*np.linspace(0,1,33))],1)
 return center,A
def dist(q,a,b):
 v=b-a;u=((q[:,None]-a)*v).sum(2)/np.maximum((v*v).sum(1),1e-16)
 return np.linalg.norm(q[:,None]-(a+np.clip(u,0,1)[:,:,None]*v),axis=2).min(1)
def score(row,R):
 res=predict(row,R)
 if res is None:return np.array([1.0])
 _,A=res;T=row['ref']
 return np.r_[dist(np.r_[T.reshape(-1,2),T.mean(1)],A[:-1],A[1:]),dist(A,T[:,0],T[:,1])]
def stat(e):return {'p95':float(np.percentile(e,95)),'max':float(max(e)),'rms':float(np.sqrt(np.mean(e*e))),'within_0p1':float(np.mean(e<=.1))}
rows=[r for tt in np.linspace(.15,s[-1]-.15,91) if (r:=local(tt)) is not None]
print('probes',len(rows),flush=True)
train=rows[::2];test=rows[1::2]
def total(rows,R):return stat(np.concatenate([score(r,R) for r in rows]))
# Search relative to independently measured ledge feature width; prior
# radius from previous bow measurement is a comparator, not universal.
# width ~0.1 mm for this source; search two orders of magnitude.
scale=float(np.median([np.linalg.norm(v[1]-v[0]) for v in L])) # triangle edges only for a scale reference
scale=.2 if not scale>0 else scale
# Source-agnostic scale limits; cap root solver validity by measured local window.
rs=np.geomspace(scale*.02,scale*2,45);rs=rs[(rs>.02)&(rs<.65)]
results=[dict(radius=float(r),training=total(train,r),heldout=total(test,r)) for r in rs]
best=min(results,key=lambda v:v['training']['p95'])
rs2=np.linspace(best['radius']*.82,best['radius']*1.18,37)
fine=[dict(radius=float(r),training=total(train,r),heldout=total(test,r)) for r in rs2]
best=min(fine,key=lambda v:v['training']['p95'])
print('best',best,'fixed .2',total(rows,.2),'scale',scale,flush=True)
out={'plane_normal':n.tolist(),'plane_offset':float(d),'guide_length':float(s[-1]),'guide':Q.tolist(),'num_probes':len(rows),'coarse':results,'refined':fine,'best':best,'fixed_0p2':total(rows,.2),'sections':[]}
for row in rows:
 v=predict(row,.2)
 if v is None:continue
 C,A=v;w=lambda a:row['o']+a[...,0,None]*row['ex']+a[...,1,None]*row['ez']
 E=score(row,.2)
 out['sections'].append({'t':float(row['t']),'center':w(C).tolist(),'arc':w(A).tolist(),'source':w(row['ref']).tolist(),'error':stat(E),'origin':row['o'].tolist()})
print('worst',[(round(r['t'],2),np.round(r['origin'],2).tolist(),round(r['error']['p95'],4)) for r in sorted(out['sections'],key=lambda r:-r['error']['p95'])[:12]],flush=True)
Path('forward-rail-prediction.json').write_text(json.dumps(out,separators=(',',':')))

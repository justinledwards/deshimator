import os
"""Infer a symmetric polar guide in the support plane, searching the pole
and radial spline complexity. Parameter follows natural guide direction
rather than the irregular triangle-edge arclength. Full-mesh validation is
independent from the support-only fit."""
import numpy as np,json,gzip,math
from pathlib import Path
from mathutils import Vector
from mathutils.bvhtree import BVHTree
D=json.load(open('forward-rail-prediction.json'));rows=D['sections'];R=.2
N=np.array(D['plane_normal']);D0=D['plane_offset']+R;orig=N*D0
U=np.array([0.,1.,0.]);U-=N*(U@N);U/=np.linalg.norm(U);V=np.cross(N,U)
C=np.array([r['center'] for r in rows]);A=np.array([r['arc'] for r in rows]);XY=np.stack([(C-orig)@U,(C-orig)@V],1)
T=np.gradient(C,axis=0);T-=N*(T@N)[:,None];T/=np.linalg.norm(T,axis=1)[:,None];E=-N;F=np.cross(T,E);rad=(A[:,0]-C)/R;angle=np.unwrap(np.arctan2((rad*F).sum(1),rad@E))
train=np.arange(len(C))%2==0;train[-1]=True;test=~train
# An even profile in angular coordinates enforces reflection symmetry, while
# the pole and control count compete on training reconstruction accuracy.
def basis(t,knots,p=3):
 t=np.atleast_1d(t);K=np.array([0.]*(p+1)+list(knots)+[1.]*(p+1));n=len(K)-1
 B=np.zeros((len(t),n))
 for j in range(n):B[:,j]=(t>=K[j])&(t<K[j+1])
 for d in range(1,p+1):
  Q=np.zeros((len(t),n-d))
  for j in range(n-d):
   if K[j+d]>K[j]:Q[:,j]+=(t-K[j])/(K[j+d]-K[j])*B[:,j]
   if K[j+d+1]>K[j+1]:Q[:,j]+=(K[j+d+1]-t)/(K[j+d+1]-K[j+1])*B[:,j+1]
  B=Q
 B[t>=1]=0;B[t>=1,-1]=1
 return B
def geometry(pole,amax,controls,knots,phi,na):
 t=(phi/amax)**2;P=basis(t,knots)@controls
 center=orig+(P[:,0]*np.sin(phi))[:,None]*U+(pole+P[:,0]*np.cos(phi))[:,None]*V
 eps=1e-5;lp=np.minimum(amax,phi+eps);lm=np.maximum(-amax,phi-eps)
 r1=(basis((lp/amax)**2,knots)@controls)[:,0];r0=(basis((lm/amax)**2,knots)@controls)[:,0]
 # Traverse from +Y to -Y.
 tan=(r0*np.sin(lm)-r1*np.sin(lp))[:,None]*U+(r0*np.cos(lm)-r1*np.cos(lp))[:,None]*V
 tan/=np.maximum(np.linalg.norm(tan,axis=1),1e-12)[:,None]
 f=np.cross(tan,E);a=P[:,1,None]*np.linspace(1,0,na)[None,:]
 return center[:,None]+R*(np.cos(a)[:,:,None]*E+np.sin(a)[:,:,None]*f[:,None])
def fit(pole,knots):
 phi=np.arctan2(XY[:,0],XY[:,1]-pole);amax=max(abs(phi))
 if np.any(np.diff(phi)>.01):return None
 t=(phi/amax)**2;r=np.hypot(XY[:,0],XY[:,1]-pole);Y=np.c_[r,angle]
 B=basis(t,knots);c=np.linalg.lstsq(B[train],Y[train],rcond=None)[0]
 pred=geometry(pole,amax,c,knots,phi,17);err=np.linalg.norm(pred-A[:,::2],axis=2)
 E1=np.linalg.norm((B@c-Y)*[1,R],axis=1)
 return c,amax,err,E1
def stats(e):return {'p95':float(np.percentile(e,95)),'max':float(np.max(e)),'within_0p1':float(np.mean(e<=.1))}
# Search pole on physically meaningful range, then adaptive interior knot
# positions. Training-only search, no target fillet samples used here.
lo,hi=XY[:,1].min(),XY[:,1].max();poles=np.linspace(lo-(hi-lo)*2,hi-(hi-lo)*.08,25)
rowsOut=[]
for m in range(0,11):
 best=None
 for pole in poles:
  # For each count optimize interior placement near largest fit residual.
  ks=[]
  for j in range(m+1):
   res=fit(pole,ks)
   if res is None:break
   c,amax,e,ce=res
   if j==m:
    obj=np.percentile(e[train],95)
    if best is None or obj<best[0]:best=(obj,pole,ks.copy(),c,amax,e)
   else:
    phi=np.arctan2(XY[:,0],XY[:,1]-pole);t=(phi/amax)**2
    choices=[i for i in np.argsort(-ce) if train[i] and .035<t[i]<.965 and min(abs(t[i]-v) for v in [0,1]+ks)>.028]
    if not choices:break
    ks=sorted(ks+[float(t[choices[0]])])
 if best:
  obj,pole,ks,c,amax,e=best;row={'pole':float(pole),'amax':float(amax),'knots':ks,'controls':c.tolist(),'training':stats(e[train].ravel()),'heldout':stats(e[test].ravel())}
  rowsOut.append(row);print('fit',m,'pole',pole,row['training'],row['heldout'],flush=True)
# Independent bidirectional 3D mesh test.
dt=np.dtype([('normal','<f4',(3,)),('v','<f4',(3,3)),('attr','<u2')])
TT=np.frombuffer(open(os.environ['BENCHY_STL'],'rb').read(),dtype=dt,offset=84)['v'].astype(float)
rid=np.array(json.load(gzip.open(Path(os.environ.get('BENCHY_REPORT','../meshfeatures/results/benchy.json.gz'))))['faceRegion']);B0=TT[rid==324]
def bvh(T):
 P,I=np.unique(T.reshape(-1,3),axis=0,return_inverse=True);return BVHTree.FromPolygons([Vector(x) for x in P],I.reshape(-1,3).tolist(),all_triangles=True)
target=bvh(B0);weights=np.array([[1/3,1/3,1/3],[.6,.2,.2],[.2,.6,.2],[.2,.2,.6]])
q=(B0.transpose(0,2,1)@weights.T).transpose(0,2,1).reshape(-1,3);q=q[(q[:,0]>12.2)&(abs(q@N-D['plane_offset'])<.32)]
def mesh(row,ns,na):
 phi=np.linspace(row['amax'],-row['amax'],ns)
 P=geometry(row['pole'],row['amax'],np.array(row['controls']),row['knots'],phi,na).reshape(-1,3)
 F=[]
 for i in range(ns-1):
  for j in range(na-1):
   a=i*na+j;F.extend([(a,a+na,a+na+1),(a,a+na+1,a+1)])
 return P,np.array(F)
results=[]
for row in rowsOut:
 if row['heldout']['p95']>.15:continue
 for ns,na in [(121,5),(201,7),(301,9)]:
  P,F0=mesh(row,ns,na);T=P[F0];surf=bvh(T);Q=(T.transpose(0,2,1)@weights.T).transpose(0,2,1).reshape(-1,3)
  f=stats(np.array([target.find_nearest(Vector(p))[3] for p in Q]));r=stats(np.array([surf.find_nearest(Vector(p))[3] for p in q]))
  rec={'knots':len(row['knots']),'controls':len(row['controls']),'triangles':len(F0),'forward':f,'reverse':r,'ns':ns,'na':na};print('mesh',rec,flush=True);results.append(rec)
  if max(f['p95'],r['p95'])<=.015 and min(f['within_0p1'],r['within_0p1'])>=.99:
   if not Path('symmetric-rail-recipe.json').exists():
    Path('symmetric-rail-recipe.json').write_text(json.dumps(dict(row,radius=R,normal=N.tolist(),plane_offset=D0,basis_u=U.tolist(),basis_v=V.tolist(),ns=ns,na=na),separators=(',',':')))
    Path('symmetric-rail-mesh.json').write_text(json.dumps({'vertices':P.tolist(),'faces':F0.tolist()},separators=(',',':')))
   break
Path('symmetric-rail-validation.json').write_text(json.dumps({'fits':rowsOut,'meshes':results},separators=(',',':')))

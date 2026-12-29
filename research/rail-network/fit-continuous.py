import os
"""One planar cubic spline for the 3D fillet centerline, one scalar angle law.
Guide frames are computed from curve tangent and support plane normal, not
stored as a bank of cross sections. Fit controls on alternating probes; test
with withheld probes and source triangles."""
import numpy as np, json,gzip,math
from pathlib import Path
from mathutils import Vector
from mathutils.bvhtree import BVHTree
D=json.load(open('forward-rail-prediction.json'));rows=D['sections'];R=.2
N=np.array(D['plane_normal']);D0=D['plane_offset']+R
C=np.array([r['center'] for r in rows]);A=np.array([r['arc'] for r in rows]);t=np.array([r['t'] for r in rows]);t=(t-t[0])/(t[-1]-t[0])
orig=N*D0;U=np.array([0.,1.,0.]);U-=N*(U@N);U/=np.linalg.norm(U);V=np.cross(N,U)
XY=np.stack([(C-orig)@U,(C-orig)@V],1)
T=np.gradient(C,axis=0);T-=N*(T@N)[:,None];T/=np.linalg.norm(T,axis=1)[:,None]
E=-N;F=np.cross(T,E);r=(A[:,0]-C)/R;theta=np.unwrap(np.arctan2((r*F).sum(1),r@E))
Y=np.c_[XY,theta]
train=np.arange(len(t))%2==0;train[-1]=True;test=~train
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
def fit(knots):
 B=basis(t,knots);c=np.zeros((B.shape[1],3));c[0]=Y[0];c[-1]=Y[-1]
 c[1:-1]=np.linalg.lstsq(B[train,1:-1],Y[train]-B[train,0,None]*c[0]-B[train,-1,None]*c[-1],rcond=None)[0]
 P=B@c;e=np.linalg.norm((P-Y)*[1,1,R],axis=1)
 return c,e
def evaluate(x,c,k):
 x=np.array(x);b=basis(x,k);p=b@c
 C=orig+p[:,0,None]*U+p[:,1,None]*V
 d=(basis(np.minimum(1,x+1e-5),k)-basis(np.maximum(0,x-1e-5),k))@c
 T=d[:,0,None]*U+d[:,1,None]*V;T/=np.maximum(np.linalg.norm(T,axis=1),1e-12)[:,None]
 F=np.cross(T,E)
 a=p[:,2,None]*np.linspace(1,0,17)[None,:]
 A=C[:,None]+R*(np.cos(a)[:,:,None]*E+np.sin(a)[:,:,None]*F[:,None])
 return A
def stat(e):return {'p95':float(np.percentile(e,95)),'max':float(np.max(e)),'within_0p1':float(np.mean(e<=.1))}
knots=[];fits=[]
for _ in range(19):
 c,e=fit(knots);A1=evaluate(t,c,knots);E1=np.linalg.norm(A1-A[:,::2],axis=2)
 row={'knots':knots.copy(),'controls':c.tolist(),'training':stat(E1[train].ravel()),'heldout':stat(E1[test].ravel())}
 fits.append(row);print('knots',len(knots),row['training'],row['heldout'],flush=True)
 # Split largest weighted training error interval; global solve all controls.
 choices=[i for i in np.argsort(-e) if train[i] and .025<t[i]<.975 and min(abs(t[i]-v) for v in [0,1]+knots)>.018]
 if not choices:break
 knots=sorted(knots+[float(t[choices[0]])])
# Validate candidate continuous swept triangle mesh independently. Limit source
# reverse to conservative interior of planar forward bow rail. Region 324
# also includes lower stern; positive signed plane gap identifies transition.
dt=np.dtype([('normal','<f4',(3,)),('v','<f4',(3,3)),('attr','<u2')])
T=np.frombuffer(open(os.environ['BENCHY_STL'],'rb').read(),dtype=dt,offset=84)['v'].astype(float)
rid=np.array(json.load(gzip.open(Path(os.environ.get('BENCHY_REPORT','../meshfeatures/results/benchy.json.gz'))))['faceRegion']);B0=T[rid==324]
def bvh(T):
 P,I=np.unique(T.reshape(-1,3),axis=0,return_inverse=True);return BVHTree.FromPolygons([Vector(x) for x in P],I.reshape(-1,3).tolist(),all_triangles=True)
target=bvh(B0);weights=np.array([[1/3,1/3,1/3],[.6,.2,.2],[.2,.6,.2],[.2,.2,.6]])
q=(B0.transpose(0,2,1)@weights.T).transpose(0,2,1).reshape(-1,3)
q=q[(q[:,0]>12.2)&(abs(q@N-D['plane_offset'])<.32)]
def mesh(row,ns,na):
 c=np.array(row['controls']);k=row['knots'];x=np.linspace(0,1,ns)
 # evaluate full new arc and sample angular positions directly (no interpolation
 # of a polygonal cross-section).
 p=basis(x,k)@c;center=orig+p[:,0,None]*U+p[:,1,None]*V
 dd=(basis(np.minimum(1,x+1e-5),k)-basis(np.maximum(0,x-1e-5),k))@c
 tangent=dd[:,0,None]*U+dd[:,1,None]*V;tangent/=np.maximum(np.linalg.norm(tangent,axis=1),1e-12)[:,None]
 f=np.cross(tangent,E);a=p[:,2,None]*np.linspace(1,0,na)[None,:]
 A=center[:,None]+R*(np.cos(a)[:,:,None]*E+np.sin(a)[:,:,None]*f[:,None])
 P=A.reshape(-1,3);F=[]
 for i in range(ns-1):
  for j in range(na-1):
   v=i*na+j;F.extend([(v,v+na,v+na+1),(v,v+na+1,v+1)])
 return P,np.array(F)
candidates=[]
for row in fits:
 if row['heldout']['p95']>.10:continue
 for ns,na in [(101,5),(201,7),(301,9)]:
  P,F0=mesh(row,ns,na);T=P[F0];surf=bvh(T)
  Q=(T.transpose(0,2,1)@weights.T).transpose(0,2,1).reshape(-1,3)
  f=stat(np.array([target.find_nearest(Vector(p))[3] for p in Q]))
  r=stat(np.array([surf.find_nearest(Vector(p))[3] for p in q]))
  rec={'knots':len(row['knots']),'controls':len(row['controls']),'triangles':len(F0),'n_reverse':len(q),'forward':f,'reverse':r,'ns':ns,'na':na}
  print('mesh',rec,flush=True);candidates.append(rec)
  if max(f['p95'],r['p95'])<=.015 and min(f['within_0p1'],r['within_0p1'])>=.99:
   if not Path('continuous-rail-recipe.json').exists():
    Path('continuous-rail-recipe.json').write_text(json.dumps({'radius':R,'normal':N.tolist(),'plane_offset':D0,'basis_u':U.tolist(),'basis_v':V.tolist(),'knots':row['knots'],'controls':row['controls'],'ns':ns,'na':na},separators=(',',':')))
    Path('continuous-rail-mesh.json').write_text(json.dumps({'vertices':P.tolist(),'faces':F0.tolist()},separators=(',',':')))
   break
Path('continuous-rail-validation.json').write_text(json.dumps({'fits':fits,'meshes':candidates},separators=(',',':')))

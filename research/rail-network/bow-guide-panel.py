import os
"""Test a nonplanar curve network panel bounded by the exact swept rail,
center stem and two curvature-following traces. Fit the curves in 3D,
then use transfinite interpolation as a surface candidate."""
import numpy as np,json,gzip,math
from pathlib import Path
from mathutils import Vector
from mathutils.bvhtree import BVHTree
recipe=json.load(open('closed-rail-angular-recipe.json'));R=recipe['radius'];pole=recipe['pole']
src=Path('replay-closed-rail.py').read_text();exec(src[src.index("P=recipe['profile']"):src.index('P,F,nodes=mesh')]);rail_geometry=geometry
G=json.load(open(Path('../meshfeatures/results/sweeps/curvature-hull-guides.json')))
stemdata=json.load(open('../flowloops-experiment/bow-stem-fits.json'));sr=next(r for r in stemdata['fits'] if r['degree']==3 and len(r['knots'])==1);lo,hi=stemdata['zrange'];x0,x1=stemdata['endpoints'];a,b,c=sr['coefficients'];k=sr['knots'][0]
def stem(z):
 z=np.asarray(z);t=(z-lo)/(hi-lo);x=x0+t*(x1-x0)+a*(t*t-t)+b*(t**3-t)+c*(np.maximum(t-k,0)**3-t*(1-k)**3)
 return np.stack([x,np.zeros_like(z),z],axis=-1)
dt=np.dtype([('normal','<f4',(3,)),('v','<f4',(3,3)),('attr','<u2')]);TT=np.frombuffer(open(os.environ['BENCHY_STL'],'rb').read(),dtype=dt,offset=84)['v'].astype(float)
rid=np.array(json.load(gzip.open(Path(os.environ.get('BENCHY_REPORT','../meshfeatures/results/benchy.json.gz'))))['faceRegion'])
H=TT[rid==576]
def bvh(T):
 P,I=np.unique(T.reshape(-1,3),axis=0,return_inverse=True);return BVHTree.FromPolygons([Vector(x) for x in P],I.reshape(-1,3).tolist(),all_triangles=True)
target=bvh(H)
phi_grid=np.linspace(0,math.pi,4097);top=rail_geometry(phi_grid,recipe,5)[:,0,:]
def getguide(i):
 P=np.array(G[i]['Points'])
 if P[0,1]<0:P=P[::-1]
 j=np.flatnonzero((P[:-1,1]>=0)&(P[1:,1]<0))[0]
 u=P[j,1]/(P[j,1]-P[j+1,1]);center=P[j]+u*(P[j+1]-P[j]);P=np.vstack([P[:j+1],center])[::-1]
 # Exact endpoints on shared curves. Use nearest rail boundary and z on stem.
 phi=phi_grid[np.argmin(np.linalg.norm(top-P[-1],axis=1))];P[-1]=rail_geometry(np.array([phi]),recipe,5)[0,0]
 z=center[2];P[0]=stem(z)
 S=np.r_[0,np.cumsum(np.linalg.norm(np.diff(P,axis=0),axis=1))];t=S/S[-1]
 # Curvature trace is noisy. Jointly fit cubic knot family, independent
 # source-triangle distance used to test curve (no rigid plane).
 best=None
 for count in [0,1,2,3,4]:
  knots=np.linspace(0,1,count+2)[1:-1].tolist()
  B=bmat(t,knots);c=np.zeros((B.shape[1],3));c[0]=P[0];c[-1]=P[-1]
  c[1:-1]=np.linalg.lstsq(B[:,1:-1],P-B[:,0,None]*c[0]-B[:,-1,None]*c[-1],rcond=None)[0]
  # Use a regularized geometric projection refinement: smooth curve is
  # evaluated on mesh and refitted, not stored as source-derived polylines.
  ts=np.linspace(0,1,100);J=bmat(ts,knots)
  for _ in range(5):
   q=J@c;s=np.array([target.find_nearest(Vector(p))[0] for p in q])
   # trust original trace shapes and endpoint locations. Project only where
   # the actual source surface supports the candidate.
   d=s-q;q+=np.clip(.03/np.maximum(np.linalg.norm(d,axis=1),1e-8),0,1)[:,None]*d
   A=np.vstack([J[:,1:-1],.35*B[:,1:-1]]);Y=np.vstack([q-J[:,0,None]*c[0]-J[:,-1,None]*c[-1],.35*(P-B[:,0,None]*c[0]-B[:,-1,None]*c[-1])])
   c[1:-1]=np.linalg.lstsq(A,Y,rcond=None)[0]
  e=np.array([target.find_nearest(Vector(p))[3] for p in J@c]);score=np.percentile(e,95)+.003*count
  if best is None or score<best[0]:best=(score,knots,c,float(np.percentile(e,95)))
 print('guide',i,'phi',phi,'stem z',z,'controls',len(best[2]),'p95',best[3],flush=True)
 return {'id':i,'phi':float(phi),'z':float(z),'knots':best[1],'controls':best[2].tolist(),'p95':best[3]}
ga,gb=getguide(6),getguide(10)
def curve(g,v):return bmat(np.atleast_1d(v),g['knots'])@np.array(g['controls'])
def coons(u,v):
 # Parametric blending of four shared curves. Endpoints are identical;
 # unlike a stack of slices, both guides are nonplanar.
 u,v=np.broadcast_arrays(u,v);uf=u.ravel();vf=v.ravel()
 S=stem(ga['z']+(gb['z']-ga['z'])*uf)
 rail=rail_geometry(ga['phi']+(gb['phi']-ga['phi'])*uf,recipe,5)[:,0,:]
 A=curve(ga,vf);B=curve(gb,vf);a0=curve(ga,[0])[0];a1=curve(ga,[1])[0];b0=curve(gb,[0])[0];b1=curve(gb,[1])[0]
 U=uf[:,None];V=vf[:,None]
 bil=(1-U)*((1-V)*a0+V*a1)+U*((1-V)*b0+V*b1)
 return ((1-V)*S+V*rail+(1-U)*A+U*B-bil).reshape(*u.shape,3)
def score(P,F):
 t=P[F];weights=np.array([[1/3,1/3,1/3],[.6,.2,.2],[.2,.6,.2],[.2,.2,.6]])
 Q=(t.transpose(0,2,1)@weights.T).transpose(0,2,1).reshape(-1,3)
 e=np.array([target.find_nearest(Vector(p))[3] for p in Q])
 return dict(p95=float(np.percentile(e,95)),max=float(max(e)),within_0p1=float(np.mean(e<=.1)))
u=np.linspace(0,1,41);v=np.linspace(0,1,31);U,V=np.meshgrid(u,v,indexing='ij');P=coons(U,V).reshape(-1,3);F=[]
for i in range(len(u)-1):
 for j in range(len(v)-1):
  a=i*len(v)+j;F.extend([(a,a+len(v),a+len(v)+1),(a,a+len(v)+1,a+1)])
F=np.array(F);print('coons raw',score(P,F),flush=True)
# Solve a global smooth correction using support projection directions.
# Exact shared boundaries stay fixed. Tensor product low-degree interior
# modes are only residual corrections, not offsets or stored source samples.
def interior(u,v,n):
 u=u.ravel();v=v.ravel();return np.stack([u*(1-u)*v*(1-v)*np.polynomial.chebyshev.chebval(2*u-1,[0]*i+[1])*np.polynomial.chebyshev.chebval(2*v-1,[0]*j+[1]) for i in range(n) for j in range(n)],1)
out=[]
for degree in [2,3,4,5]:
 M=interior(U,V,degree);delta=np.zeros((M.shape[1],3));q=P.copy()
 for it in range(5):
  nearest=np.array([target.find_nearest(Vector(p))[0] for p in q]);D=nearest-q
  # add bounded correction, preserving existing exact guides.
  delta+=np.linalg.lstsq(M,np.clip(D,-.2,.2),rcond=None)[0];q=P+M@delta
 r=score(q,F);print('panel refined',degree,'forward',r,flush=True);out.append({'degree':degree,'coeff':delta.tolist(),'forward':r})
Path('bow-guide-panel-results.json').write_text(json.dumps({'guides':[ga,gb],'raw':score(P,F),'fits':out},separators=(',',':')))

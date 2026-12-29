import os
"""Closed cap candidate: exact top ruled support, measured continuous
top-boundary curves, shared 0.2mm upper/lower/inner rounds and 1.7mm
normal wall thickness. Same indexed underside ledge as closed hull."""
import numpy as np,json,math,gzip
from pathlib import Path
from mathutils import Vector
from mathutils.bvhtree import BVHTree
recipe=json.load(open('closed-rail-angular-recipe.json'));R=recipe['radius'];pole=recipe['pole'];src=Path('replay-closed-rail.py').read_text();exec(src[src.index("P=recipe['profile']"):src.index('P,F,nodes=mesh')])
railP,railF,nodes=mesh(recipe,recipe['ni'],recipe['na']);L=railP.reshape(-1,recipe['na'],3)[:,-1,:];E0=lambda x:np.interp(x,X,M)
data=json.load(open('cap-top-radial.json'));t=np.abs(np.array([q['phi'] for q in data]))/math.pi;Y=np.array([[q['outer'],q['inner']] for q in data]);train=np.arange(len(t))%2==0;test=~train
def fit(k):
 B0=bmat(t,k);B=B0[:,1:-1].copy();B[:,0]+=B0[:,0];B[:,-1]+=B0[:,-1];w=np.ones(len(t))
 for _ in range(5):
  c=np.linalg.lstsq(B[train]*np.sqrt(w[train,None]),Y[train]*np.sqrt(w[train,None]),rcond=None)[0];e=np.linalg.norm(B@c-Y,axis=1);sig=max(.02,np.median(e[train])*2);w=1/np.maximum(1,e/sig)
 return np.r_[c[:1],c,c[-1:]],e
def stat(e):return dict(p95=float(np.percentile(abs(e),95)),max=float(max(abs(e))),within_0p1=float(np.mean(abs(e)<=.1)))
k=np.linspace(0,1,24)[1:-1].tolist();out=[]
for j in range(17):
 c,e=fit(k)
 if j%4==0:
  q={'knots':k.copy(),'controls':c.tolist(),'heldout':stat(e[test])};print('top curve',len(c),q['heldout'],flush=True);out.append(q)
 m=[]
 for a,b in zip([0.]+k,k+[1.]):
  v=train&(t>=a)&(t<=b)&(e<.2)
  if np.count_nonzero(v)>=4 and b-a>.003:m.append((np.sum(e[v]**2),a,b))
 if not m:break
 _,a,b=max(m);k=sorted(k+[(a+b)/2])
best=min(out,key=lambda q:q['heldout']['p95']+.0008*len(q['controls']));print('selected',len(best['controls']),best['heldout'],flush=True)
# Map the existing ledge vertices back up to the true un-offset top surface.
SX=X+1.7*M/N;SZ=Z-1.7/N
xTop=np.interp(L[:,0],SX,X);th=np.arctan2(L[:,1],xTop-pole)
def topcurve(th,col):
 r=(bmat(abs(th)/math.pi,best['knots'])@np.array(best['controls']))[:,col]
 x=pole+r*np.cos(th);y=r*np.sin(th);z=np.interp(x,X,Z);return np.c_[x,y,z]
def frame(th,col):
 T=topcurve(th,col);m=np.interp(T[:,0],X,M);E=np.c_[-m,np.zeros(len(th)),np.ones(len(th))];E/=np.linalg.norm(E,axis=1)[:,None]
 a=(th+1e-5+math.pi)%(2*math.pi)-math.pi;b=(th-1e-5+math.pi)%(2*math.pi)-math.pi
 tangent=topcurve(a,col)-topcurve(b,col);tangent/=np.linalg.norm(tangent,axis=1)[:,None];O=np.cross(tangent,E);O/=np.linalg.norm(O,axis=1)[:,None];return T,E,O
To,E,O=frame(th,0);Ti,Ei,Oi=frame(th,1)
Q0=To-1.7*E
# Both support curves must be ordered in the local transverse plane.
# Derive outward from the actual ledge tangent (clockwise sweep).
m=np.interp(L[:,0],SX,M);EL=np.c_[-m,np.zeros(len(L)),np.ones(len(L))];EL/=np.linalg.norm(EL,axis=1)[:,None]
tangent=np.roll(L,-1,axis=0)-np.roll(L,1,axis=0);tangent/=np.linalg.norm(tangent,axis=1)[:,None]
OL=-np.cross(tangent,EL);OL/=np.linalg.norm(OL,axis=1)[:,None]
w=((Q0-L)*OL).sum(1);print('signed width min and negative',min(w),sum(w<0),flush=True)
# A tiny positive minimum avoids impossible inverted strips. Only apply
# where necessary and mark as a constrained hypothesis, not measured width.
w=np.maximum(w,.012)
Q=L+w[:,None]*OL;Q[:,2]=np.interp(Q[:,0],SX,SZ)
# Normal inverse offset of exact underlying support: same thickness law.
xt=np.interp(Q[:,0],SX,X);To=np.c_[xt,Q[:,1],np.interp(xt,X,Z)]
m=np.interp(xt,X,M);E=np.c_[-m,np.zeros(len(xt)),np.ones(len(xt))];E/=np.linalg.norm(E,axis=1)[:,None]
tangent=np.roll(To,-1,axis=0)-np.roll(To,1,axis=0);tangent/=np.linalg.norm(tangent,axis=1)[:,None];O=-np.cross(tangent,E);O/=np.linalg.norm(O,axis=1)[:,None]
Ctop=To-R*E;Cbot=To-(1.7-R)*E;Cin=Ti-R*Ei
# Exact top/underside support, parametric bands; all attachment points
# coincide with single existing ledge ring. No independent welded patches.
rings=[L]
for v in [1/3,2/3,1]:
 p=L*(1-v)+Q*v;p[:,2]=np.interp(p[:,0],SX,SZ);rings.append(p)
# lower round from underside tangent to outer wall, then outer wall, round
# onto top. The normal basis follows the closed nonplanar guide.
for a in np.linspace(-math.pi/2,0,5)[1:]:rings.append(Cbot+R*(np.cos(a)*O+np.sin(a)*E))
for v in [1/2,1]:rings.append((Cbot+R*O)*(1-v)+(Ctop+R*O)*v)
for a in np.linspace(0,math.pi/2,5)[1:]:rings.append(Ctop+R*(np.cos(a)*O+np.sin(a)*E))
# Top exact ruled support. Inner attachment at T_inner.
for v in [1/4,1/2,3/4,1]:
 p=To*(1-v)+Ti*v;p[:,2]=np.interp(p[:,0],X,Z);rings.append(p)
for a in np.linspace(math.pi/2,math.pi,5)[1:]:rings.append(Cin+R*(np.cos(a)*Oi+np.sin(a)*Ei))
P=np.array(rings).transpose(1,0,2).reshape(-1,3);n=len(rings);F=[]
for i in range(len(th)):
 j=(i+1)%len(th)
 for k in range(n-1):
  a=i*n+k;b=j*n+k;F.extend([(a,b,b+1),(a,b+1,a+1)])
F=np.array(F)
dt=np.dtype([('normal','<f4',(3,)),('v','<f4',(3,3)),('attr','<u2')]);TT=np.frombuffer(open(os.environ['BENCHY_STL'],'rb').read(),dtype=dt,offset=84)['v'].astype(float)
rid=np.array(json.load(gzip.open(Path(os.environ.get('BENCHY_REPORT','../meshfeatures/results/benchy.json.gz'))))['faceRegion'])
def bvh(T):
 P,I=np.unique(T.reshape(-1,3),axis=0,return_inverse=True);return BVHTree.FromPolygons([Vector(x) for x in P],I.reshape(-1,3).tolist(),all_triangles=True)
target=bvh(TT);surf=bvh(P[F]);e=np.array([target.find_nearest(Vector(p))[3] for p in np.r_[P,P[F].mean(1)]])
# region 322 and identified top surfaces represent cap, but some extend
# into nearby deck; use actual original samples restricted by cap geometry
# and exact longitudinal support height, not the reconstruction distance.
q=TT[np.isin(rid,[322,43,35,495,23,592,742,497,506,534])].reshape(-1,3)
z=np.interp(q[:,0],X,Z);q=q[(q[:,2]>=z-1.75)&(q[:,2]<=z+.03)]
r=np.array([surf.find_nearest(Vector(p))[3] for p in q]);print('cap mesh',len(F),'forward',stat(e),'reverse',stat(r),'n_reverse',len(q),flush=True)
Path('closed-cap-constrained.json').write_text(json.dumps({'vertices':P.tolist(),'faces':F.tolist(),'ringSize':n,'innerAttachment':P.reshape(-1,n,3)[:,-1,:].tolist(),'outerLedge':L.tolist(),'topFit':best,'forward':stat(e),'reverse':stat(r)},separators=(',',':')))
Path('cap-top-constrained-fit-results.json').write_text(json.dumps(out,separators=(',',':')))

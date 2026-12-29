import os
"""Intersect exact offset parent supports and generate convex rolling-ball
corner. One rear profile, ruled side profile, and shared 2 mm fillet."""
import numpy as np,json,math,gzip
from pathlib import Path
from mathutils import Vector
from mathutils.bvhtree import BVHTree
D=json.load(open('stern-corner-fit.json'));rear=np.array(D['rear']);sidec=np.array(D['side']).reshape(2,4)
def xrear(z):return np.polyval(rear,z)
def nrear(z):
 dz=np.polyval(np.polyder(rear),z);q=np.array([-1.,0.,dz]);return q/np.linalg.norm(q)
def side(x,z):
 X=(x+20)/5;Z=z/8;v=np.array([Z**i for i in range(4)])
 return float((sidec[0]+X*sidec[1])@v)
def nside(x,z):
 X=(x+20)/5;Z=z/8;v=np.array([Z**i for i in range(4)]);dv=np.array([0.,1.,2*Z,3*Z*Z])/8
 dx=sidec[1]@v/5;dz=(sidec[0]+X*sidec[1])@dv
 q=np.array([-dx,1.,-dz]);return q/np.linalg.norm(q)
def predict(zc,R):
 def root(z):return z-R*nrear(z)[2]-zc
 a,b=zc-2.5,zc+2.5;fa=root(a)
 for _ in range(35):
  m=(a+b)/2
  if fa*root(m)<=0:b=m
  else:a=m;fa=root(a)
 zr=(a+b)/2;nr=nrear(zr);xc=xrear(zr)-R*nr[0]
 # Solve both independent side offset coordinates x,z simultaneously.
 q=np.array([xc,zc])
 def fun(q):
  n=nside(*q);return q-R*n[[0,2]]-np.array([xc,zc])
 for _ in range(12):
  r=fun(q)
  if np.linalg.norm(r)<1e-10:break
  J=np.stack([(fun(q+v)-r)/1e-5 for v in np.eye(2)*1e-5],1);q-=np.linalg.solve(J,r)
 ns=nside(*q);yc=side(*q)-R*ns[1];C=np.array([xc,yc,zc])
 v=ns-nr*(ns@nr);v/=np.linalg.norm(v);ang=math.acos(np.clip(nr@ns,-1,1))
 return C,nr,v,ang
def surface(zc,R,u):
 C,nr,v,ang=predict(zc,R);a=np.asarray(u)*ang;return C+R*(np.cos(a)[:,None]*nr+np.sin(a)[:,None]*v)
def generate(R,ns=51,na=17):
 # Solve center-height endpoints independently for every arc angle, to
 # trim the generated rounded surface to the measured z range without
 # introducing crossing rows. The actual rail blend is a later trim.
 U=np.linspace(0,1,na);P=np.empty((ns,na,3))
 for j,u in enumerate(U):
  def zroot(t):
   a,b=t-2.5,t+2.5
   for _ in range(28):
    m=(a+b)/2
    if surface(m,R,[u])[0,2]<t:a=m
    else:b=m
   return (a+b)/2
  zlo,zhi=zroot(.4),zroot(8.1)
  for i,z in enumerate(np.linspace(zlo,zhi,ns)):P[i,j]=surface(z,R,[u])[0]
 F=[]
 for i in range(ns-1):
  for j in range(na-1):
   a=i*na+j;b=a+na;F.extend([(a,b,b+1),(a,b+1,a+1)])
 return P.reshape(-1,3),np.array(F)
# Independent 3D original triangle validation (not same section samples).
dt=np.dtype([('normal','<f4',(3,)),('v','<f4',(3,3)),('attr','<u2')]);TT=np.frombuffer(open(os.environ['BENCHY_STL'],'rb').read(),dtype=dt,offset=84)['v'].astype(float)
D0=json.load(gzip.open(Path(os.environ.get('BENCHY_REPORT','../meshfeatures/results/benchy.json.gz'))));rid=np.array(D0['faceRegion']);source=TT[np.isin(rid,[576,31,38,39,40,37,36,42,24,28,34,29,30,25,26,33])]
def bvh(T):
 P,I=np.unique(T.reshape(-1,3),axis=0,return_inverse=True);return BVHTree.FromPolygons([Vector(x) for x in P],I.reshape(-1,3).tolist(),all_triangles=True)
target=bvh(source);q=source.reshape(-1,3);q=q[(q[:,0]<-22)&(q[:,1]>4)&(q[:,2]>.45)&(q[:,2]<8.05)]
dr=q[:,0]-xrear(q[:,2]);ds=np.array([side(p[0],p[2])-p[1] for p in q]);q=q[(dr>.045)&(ds>.045)&(dr<2.5)&(ds<2.5)]
def stat(e):return {'p95':float(np.percentile(e,95)),'max':float(max(e)),'within_0p1':float(np.mean(e<=.1))}
rows=[]
# Profile-fit radius 2 mm independently proposed from source sections. Other
# candidates use same supports; global geometric validation rejects drifts.
for R in [1.9,1.95,2.0,2.05,2.1]:
 P,F=generate(R,26,13);surf=bvh(P[F]);e=np.array([target.find_nearest(Vector(p))[3] for p in np.r_[P,P[F].mean(1)]]);r=np.array([surf.find_nearest(Vector(p))[3] for p in q]);row={'radius':R,'triangles':len(F),'forward':stat(e),'reverse':stat(r),'n_reverse':len(q)};print(row,flush=True);rows.append(row)
 if R==2.0:Path('stern-corner-generated.json').write_text(json.dumps({'vertices':P.tolist(),'faces':F.tolist(),'radius':R,'rear':rear.tolist(),'side':sidec.tolist()},separators=(',',':')))
Path('stern-corner-replay-validation.json').write_text(json.dumps(rows,indent=2))

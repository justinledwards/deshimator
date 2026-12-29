import os
import json,numpy as np
from mathutils import Vector
from mathutils.bvhtree import BVHTree
from pathlib import Path
dt=np.dtype([('normal','<f4',(3,)),('v','<f4',(3,3)),('attr','<u2')])
T=np.frombuffer(open(os.environ['BENCHY_STL'],'rb').read(),dtype=dt,offset=84)['v'].astype(float)
D=json.load(open('stern-corner-fit.json'));rear=np.array(D['rear']);sidec=np.array(D['side']).reshape(2,4)
def mask(P):
 x,y,z=P.T;yy=np.abs(y);Z=z/8;side=np.polynomial.polynomial.polyval(Z,sidec[0])+((x+20)/5)*np.polynomial.polynomial.polyval(Z,sidec[1]);dr=x-np.polyval(rear,z);ds=side-yy
 return (z>.15)&(z<8.1)&(x<-22)&(yy>3.5)&(dr>.015)&(ds>.015)&(dr<2.2)&(ds<2.2)
def bvh(P,F):return BVHTree.FromPolygons([Vector(p) for p in P],F.tolist(),all_triangles=True)
def sample(Q,n,seed):
 a=np.cross(Q[:,1]-Q[:,0],Q[:,2]-Q[:,0]);area=np.linalg.norm(a,axis=1);good=area>1e-14;Q=Q[good];a=a[good];area=area[good]
 rng=np.random.default_rng(seed);i=rng.choice(len(Q),n,p=area/area.sum());u=np.sqrt(rng.random(n));v=rng.random(n);P=Q[i,0]*(1-u[:,None])+Q[i,1]*(u*(1-v))[:,None]+Q[i,2]*(u*v)[:,None];N=a[i]/area[i,None]
 return P,N
p,n=sample(T[mask(T.mean(1))],15000,17)
P,I=np.unique(T.reshape(-1,3),axis=0,return_inverse=True);source=bvh(P,I.reshape(-1,3))
def stat(e):return {'P95':float(np.percentile(e,95)),'max':float(max(e)),'rms':float(np.sqrt(np.mean(e*e)))}
def measure(P,N,tree):
 e=[];angle=[]
 for q,n in zip(P,N):
  a,b,k,d=tree.find_nearest(Vector(q));e.append(d);angle.append(np.degrees(np.arccos(np.clip(abs(n@np.asarray(b)),0,1))))
 return {'distance':stat(np.array(e)),'normal_degrees':stat(np.array(angle))}
out={}
for name in ['brepjs-stern-coarse','brepjs-stern-fine','brepjs-stern-very-fine']:
 D=json.load(open(name+'.json'));V=np.array(D['vertices']);F=np.array(D['faces']);Q=V[F];Q=Q[mask(Q.mean(1))]
 print(name,'corner faces',len(Q),flush=True)
 a,b=sample(Q,15000,18);result={'triangles':len(F),'local_triangles':len(Q),'forward':measure(a,b,source),'reverse':measure(p,n,bvh(V,F))};out[name]=result;print(result,flush=True)
Path('brepjs-fillet-comparison.json').write_text(json.dumps(out,indent=2))

import os,json,gzip,numpy as np
from mathutils import Vector
from mathutils.bvhtree import BVHTree
D=json.load(gzip.open(os.environ['BENCHY_REPORT']));rid=np.array(D['faceRegion']);dt=np.dtype([('n','<f4',(3,)),('v','<f4',(3,3)),('a','<u2')]);T=np.frombuffer(open(os.environ['BENCHY_STL'],'rb').read(),dtype=dt,offset=84)['v'].astype(float);V,I=np.unique(T.reshape(-1,3),axis=0,return_inverse=True);source=BVHTree.FromPolygons([Vector(x)for x in V],I.reshape(-1,3).tolist(),all_triangles=True)
rng=np.random.default_rng(128)
def sample(T,n):
 a=np.linalg.norm(np.cross(T[:,1]-T[:,0],T[:,2]-T[:,0]),axis=1);i=rng.choice(len(T),n,p=a/a.sum());u=np.sqrt(rng.random(n));v=rng.random(n);return T[i,0]*(1-u[:,None])+T[i,1]*(u*(1-v))[:,None]+T[i,2]*(u*v)[:,None]
def stats(e):return {'p95':float(np.percentile(e,95)),'max':float(max(e)),'within0p1':float(np.mean(e<.1))}
Q=sample(T[np.isin(rid,[404,441])],30000);B0=sample(T[rid==321],30000);result={}
for fn in ['inner-shell-predicted-cap-1','global-inner-hull-mesh']:
 D=json.load(open(fn+'.json'));P=np.array(D['vertices']);F=np.array(D['faces']);B=BVHTree.FromPolygons([Vector(p)for p in P],F.tolist(),all_triangles=True);f=np.array([source.find_nearest(Vector(p))[3]for p in sample(P[F],30000)]);r=np.array([B.find_nearest(Vector(p))[3]for p in Q]);b=np.array([B.find_nearest(Vector(p))[3]for p in B0]);result[fn]={'forward':stats(f),'innerReverse':stats(r),'blendReverse':stats(b)};print(fn,result[fn],flush=True)
json.dump(result,open('global-inner-validation.json','w'),indent=2)

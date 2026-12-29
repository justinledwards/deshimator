import os,json,gzip,numpy as np
from pathlib import Path
from mathutils import Vector
from mathutils.bvhtree import BVHTree
root=Path('native-projected-trims');records=json.load(open(root/'manifest.json'));dt=np.dtype([('normal','<f4',(3,)),('v','<f4',(3,3)),('attr','<u2')]);T=np.frombuffer(open(os.environ['BENCHY_STL'],'rb').read(),dtype=dt,offset=84)['v'].astype(float);rid=np.array(json.load(gzip.open(os.environ['BENCHY_REPORT']))['faceRegion'])
def bvh(Q):
 P,I=np.unique(Q.reshape(-1,3),axis=0,return_inverse=True);return BVHTree.FromPolygons([Vector(p) for p in P],I.reshape(-1,3).tolist(),all_triangles=True)
def sample(H,n,seed):
 ar=np.linalg.norm(np.cross(H[:,1]-H[:,0],H[:,2]-H[:,0]),axis=1);rng=np.random.default_rng(seed);i=rng.choice(len(H),n,p=ar/ar.sum());u=np.sqrt(rng.random(n));v=rng.random(n);return H[i,0]*(1-u[:,None])+H[i,1]*(u*(1-v))[:,None]+H[i,2]*(u*v)[:,None]
def stat(e):return {'p95':float(np.percentile(e,95)),'max':float(max(e)),'within0p1':float(np.mean(e<=.1))}
for r in records:
 if not r['valid']:continue
 t=r['operation'];p=t['OuterProfile'];Q=json.load(open(root/(r['key']+'.json')));V=np.array(Q['vertices']);F=np.array(Q['faces']);A=V[F];source=T[rid==t['Plane']];n=np.array(p['PlaneNormal']);d=p['PlaneOffset'];top=A[np.max(abs(A@ n-d),axis=1)<.002]
 B=bvh(A);S=bvh(source);q=sample(source,15000,17);x=sample(top,15000,19);e=np.array([B.find_nearest(Vector(p))[3] for p in q]);f=np.array([S.find_nearest(Vector(p))[3] for p in x]);r['validation']={'reverse':stat(e),'forwardTop':stat(f)};print(r['key'],r['validation'],flush=True)
Path('native-projected-trims-validation.json').write_text(json.dumps(records,indent=2))

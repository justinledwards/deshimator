import os
import numpy as np,json,gzip
from pathlib import Path
from mathutils import Vector
from mathutils.bvhtree import BVHTree
dt=np.dtype([('normal','<f4',(3,)),('v','<f4',(3,3)),('attr','<u2')])
T=np.frombuffer(open(os.environ['BENCHY_STL'],'rb').read(),dtype=dt,offset=84)['v'].astype(float);rid=np.array(json.load(gzip.open(Path(os.environ.get('BENCHY_REPORT','../meshfeatures/results/benchy.json.gz'))))['faceRegion'])
def bvh(T):
 P,I=np.unique(T.reshape(-1,3),axis=0,return_inverse=True);return BVHTree.FromPolygons([Vector(v) for v in P],I.reshape(-1,3).tolist(),all_triangles=True)
whole=bvh(T)
result={}
for name,ids in [('hull',[576]),('hull_rail_blend',[324]),('rail_lip',[322])]:
 P=T[np.isin(rid,ids)];A=np.linalg.norm(np.cross(P[:,1]-P[:,0],P[:,2]-P[:,0]),axis=1)/2;rng=np.random.default_rng(775);j=rng.choice(len(A),15000,p=A/A.sum());u=np.sqrt(rng.random(len(j)));v=rng.random(len(j));Q=P[j,0]*(1-u[:,None])+P[j,1]*(u*(1-v))[:,None]+P[j,2]*(u*v)[:,None];Q[:,1]*=-1
 target=bvh(P);a=np.array([whole.find_nearest(Vector(p))[3] for p in Q]);b=np.array([target.find_nearest(Vector(p))[3] for p in Q])
 def stat(e):return dict(p95=float(np.percentile(e,95)),p99=float(np.percentile(e,99)),max=float(max(e)),within_0p01=float(np.mean(e<=.01)))
 result[name]={'full_mesh_reflection':stat(a),'same_classifier_region':stat(b)};print(name,result[name],flush=True)
Path('source-symmetry.json').write_text(json.dumps(result,indent=2))

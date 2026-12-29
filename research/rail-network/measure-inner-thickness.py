import os
import numpy as np,json,gzip
from pathlib import Path
from mathutils import Vector
from mathutils.bvhtree import BVHTree
dt=np.dtype([('normal','<f4',(3,)),('v','<f4',(3,3)),('attr','<u2')]);T=np.frombuffer(open(os.environ['BENCHY_STL'],'rb').read(),dtype=dt,offset=84)['v'].astype(float);D=json.load(gzip.open(Path(os.environ.get('BENCHY_REPORT','../meshfeatures/results/benchy.json.gz'))));rid=np.array(D['faceRegion'])
def bvh(T):
 P,I=np.unique(T.reshape(-1,3),axis=0,return_inverse=True);return BVHTree.FromPolygons([Vector(x) for x in P],I.reshape(-1,3).tolist(),all_triangles=True)
outer=bvh(T[np.isin(rid,[576,31,38,39])]);inner=T[np.isin(rid,[404,441])];P=inner.mean(1);p=np.array([outer.find_nearest(Vector(x))[3] for x in P]);
for a,b in [(-27,-20),(-20,0),(0,4),(4,10),(10,20),(20,28.4)]:
 q=p[(P[:,0]>=a)&(P[:,0]<b)];print(a,b,len(q),np.percentile(q,[5,25,50,75,95]),flush=True)
# Recover deck sharp support lines and tangent radii from analytic fits.
for id in [20,21,22,19,32,232,235,233,236]:
 a=D['regions'][id];print(id,a['model'],flush=True)

import os,json,numpy as np,gzip
from mathutils import Vector
from mathutils.bvhtree import BVHTree
dt=np.dtype([('normal','<f4',(3,)),('v','<f4',(3,3)),('attr','<u2')]);T=np.frombuffer(open(os.environ['BENCHY_STL'],'rb').read(),dtype=dt,offset=84)['v'].astype(float);P,I=np.unique(T.reshape(-1,3),axis=0,return_inverse=True);B=BVHTree.FromPolygons([Vector(p) for p in P],I.reshape(-1,3).tolist(),all_triangles=True)
D=json.load(open('inner-shell-radius-2.json'));P=np.array(D['vertices']).reshape(-1,D['ringSize'],3);J=np.array(json.load(open('closed-cap-constrained.json'))['innerAttachment'])
E=np.array([B.find_nearest(Vector(p))[3] for p in P.reshape(-1,3)]).reshape(P.shape[:2])
for k in range(0,E.shape[1],3):
 e=E[:,k];i=np.argmax(e);print('ring',k,'p95',np.percentile(e,95),'max',e[i],'at',P[i,k],flush=True)
ee=np.max(E,axis=1);idx=np.argsort(-ee)[:14]
for i in idx:
 k=np.argmax(E[i]);print('station',i,'bad',k,'err',ee[i],'point',P[i,k],'cap target',J[i],flush=True)

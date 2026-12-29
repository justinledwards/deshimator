"""Compare both integrated outputs to all source triangles in the rear
deck / wall ROI, with separate labels for wall and rolling blend."""
import os,json,gzip,numpy as np
from pathlib import Path
from mathutils import Vector
from mathutils.bvhtree import BVHTree
T=np.frombuffer(open(os.environ['BENCHY_STL'],'rb').read(),dtype=np.dtype([('n','<f4',(3,)),('v','<f4',(3,3)),('a','<u2')]),offset=84)['v'].astype(float);rid=np.array(json.load(gzip.open(os.environ['BENCHY_REPORT']))['faceRegion'])
def bvh(T):
 P,I=np.unique(T.reshape(-1,3),axis=0,return_inverse=True);return BVHTree.FromPolygons([Vector(p)for p in P],I.reshape(-1,3).tolist(),all_triangles=True)
S=bvh(T)
def probes(T):
 area=np.linalg.norm(np.cross(T[:,1]-T[:,0],T[:,2]-T[:,0]),axis=1)/2
 p=np.einsum('ijk,aj->iak',T,np.array([[2/3,1/6,1/6],[1/6,2/3,1/6],[1/6,1/6,2/3]])).reshape(-1,3);return p,np.repeat(area/3,3)
def stat(B,T):
 p,w=probes(T);e=np.array([B.find_nearest(Vector(v))[3]for v in p]);j=np.argsort(e);cw=np.cumsum(w[j]);a=cw[-1];return {'P95':float(e[j[np.searchsorted(cw,a*.95)]]),'P99':float(e[j[np.searchsorted(cw,a*.99)]]),'within01':float(w[e<=.01].sum()/a),'within1':float(w[e<=.1].sum()/a),'area':float(a)}
q=T.mean(1);R=(q[:,0]<-24)&(q[:,0]>-28)&(abs(q[:,1])<2.4)&(q[:,2]>8.49)&(q[:,2]<11.0);D={}
for label,f in [('before','whole-benchy-closed-candidate-before-continuous-socket.json'),('after','whole-benchy-closed-candidate.json')]:
 M=json.load(open(f));P=np.array(M['vertices']);F=np.array(M['faces']);M=P[F];B=bvh(M);d={'blend':stat(B,T[R&(rid==321)]),'wall':stat(B,T[R&np.isin(rid,[711,810])]),'wholeROI':stat(B,T[R])};q=M.mean(1);r=(q[:,0]<-24)&(q[:,0]>-28)&(abs(q[:,1])<2.4)&(q[:,2]>8.49)&(q[:,2]<11.0);d['reverse']=stat(S,M[r]);D[label]=d;print(label,json.dumps(d),flush=True)
Path('socket-continuous-validation.json').write_text(json.dumps(D,indent=2))

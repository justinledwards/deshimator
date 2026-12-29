"""Whole source/regenerated local region comparison, never comparing
the raised profile against itself. Also isolate the glyph flank triangles."""
import json, os, numpy as np
from mathutils import Vector
from mathutils.bvhtree import BVHTree
from pathlib import Path
D=json.load(open('stern-plaque-relief-contours.json'));h=D['host'];a,b,c=h['quadratic']
T=np.frombuffer(open(os.environ['BENCHY_STL'],'rb').read(),dtype=np.dtype([('n','<f4',(3,)),('v','<f4',(3,3)),('a','<u2')]),offset=84)['v'].astype(float)
def bvh(T):
 P,I=np.unique(T.reshape(-1,3),axis=0,return_inverse=True);return BVHTree.FromPolygons([Vector(p)for p in P],I.reshape(-1,3).tolist(),all_triangles=True)
def region(T):
 q=T.mean(1);return (q[:,0]<-26)&(abs(q[:,1])<7.05)&(q[:,2]>5.03)&(q[:,2]<8.1)
def probes(T):
 area=np.linalg.norm(np.cross(T[:,1]-T[:,0],T[:,2]-T[:,0]),axis=1)/2
 q=np.einsum('ijk,aj->iak',T,np.array([[2/3,1/6,1/6],[1/6,2/3,1/6],[1/6,1/6,2/3]])).reshape(-1,3)
 return q,np.repeat(area/3,3)
def err(B,P,W):
 e=np.array([B.find_nearest(Vector(p))[3]for p in P]);j=np.argsort(e);cw=np.cumsum(W[j]);tot=cw[-1];return {'P95':float(e[j[np.searchsorted(cw,.95*tot)]]),'P99':float(e[j[np.searchsorted(cw,.99*tot)]]),'max':float(e.max()),'within0p01':float(W[e<=.01].sum()/tot),'within0p1':float(W[e<=.1].sum()/tot),'area':float(tot)}
A=T[region(T)];z=A[:,:,2]-h['originZ'];d=A[:,:,0]-(a*z*z+b*z+c);flanks=A[(d.min(1)<-.10)&(d.max(1)>-.01)];raised=A[(d.max(1)<-.10)];S=bvh(T);P,W=probes(A);Pf,Wf=probes(flanks);Pr,Wr=probes(raised)
results={}
for f in ['whole-benchy-closed-candidate-overlap-base.json','whole-benchy-closed-candidate-plaque-xonly.json','whole-benchy-closed-candidate.json']:
 D0=json.load(open(f));V=np.array(D0['vertices']);F=np.array(D0['faces']);Q=V[F];B=bvh(Q);q,w=probes(Q[region(Q)]);r={'all':err(B,P,W),'raised':err(B,Pr,Wr),'flanks':err(B,Pf,Wf),'reverse':err(S,q,w)};results[f]=r;print(f,json.dumps(r),flush=True)
Path('stern-plaque-joined-validation.json').write_text(json.dumps(results,indent=2))

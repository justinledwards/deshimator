"""Independent source-to-native comparison of engraving floor and sidewalls.
Also verify that the recovered signed depth remains in the Boolean output.
Run with Blender's Python to use its exact triangle BVH."""
import os,json,gzip,numpy as np
from mathutils import Vector
from mathutils.bvhtree import BVHTree
from pathlib import Path
R=json.load(open('relief-construction-profiles.json'));D=json.load(open('construction-replay-engraving/engrave-10.json'));p=np.array(D['vertices']);f=np.array(D['faces']);
# Crop output BVH to actual relief footprint plus depth margin. No mesh is
# used by replay; only validation reads the source STL.
B=np.array([q for r in R for l in r['Paths'] for s in l for q in [s['start'],s['end']]]);lo,hi=B.min(0)-.15,B.max(0)+.15
V=p[f];mask=np.all(V.max(1)>=lo,1)&np.all(V.min(1)<=hi,1);v=V[mask];P,I=np.unique(v.reshape(-1,3),axis=0,return_inverse=True);tree=BVHTree.FromPolygons([Vector(x) for x in P],I.reshape(-1,3).tolist(),all_triangles=True)
print('validation triangles',len(v),flush=True)
dt=np.dtype([('normal','<f4',(3,)),('v','<f4',(3,3)),('attr','<u2')]);T=np.frombuffer(open(os.environ['BENCHY_STL'],'rb').read(),dtype=dt,offset=84)['v'].astype(float);rid=np.array(json.load(gzip.open(os.environ['BENCHY_REPORT']))['faceRegion']);ids=set(i for r in R for i in r['SourceRegions']);Q=T[np.isin(rid,list(ids))];Q=Q[np.all(Q.max(1)>=lo,1)&np.all(Q.min(1)<=hi,1)]
rng=np.random.default_rng(178);n=24000;A=np.linalg.norm(np.cross(Q[:,1]-Q[:,0],Q[:,2]-Q[:,0]),axis=1);i=rng.choice(len(Q),n,p=A/A.sum());u=np.sqrt(rng.random(n));w=rng.random(n);samples=Q[i,0]*(1-u[:,None])+Q[i,1]*(u*(1-w))[:,None]+Q[i,2]*(u*w)[:,None];E=np.array([tree.find_nearest(Vector(x))[3] for x in samples]);N=np.array(R[0]['Normal']);d=R[0]['PlaneOffset'];depth=samples@N-d;floor=samples[depth<-.016];raw=json.load(open('auto-projected-operations-relief.json'))['Reliefs'];plane=floor-(floor@N-d)[:,None]*N;mind=np.full(len(plane),np.inf)
for rr in raw:
 for l in rr['Loops']:
  a=np.array(l);b=np.roll(a,-1,axis=0)
  for x,y in zip(a,b):
   v=y-x;w=plane-x;t=np.clip(w@v/max(v@v,1e-30),0,1);mind=np.minimum(mind,np.linalg.norm(w-t[:,None]*v,axis=1))
floor=floor[mind>.002];out=[]
for q in floor[:6000]:
 h,no,idx,dist=tree.ray_cast(Vector(q+N*.08),Vector(-N),.15)
 if h is not None:out.append(float(np.dot(h,N)-d))
report={'sourceFaces':len(Q),'samples':n,'P95':float(np.percentile(E,95)),'max':float(max(E)),'median':float(np.median(E)),'within0p002':float(np.mean(E<=.002)),'sourceInteriorFloorSamplesBeyond2umFromOutline':len(floor),'regeneratedFloorRaySamples':len(out),'regeneratedFloorMedianDepth':float(np.median(out)),'regeneratedFloorP95DepthError':float(np.percentile(abs(np.array(out)-np.median([r['SignedDepth']for r in R])),95))}
print(report,flush=True);Path('native-relief-validation.json').write_text(json.dumps(report,indent=2))

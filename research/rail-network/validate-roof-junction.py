import os,json,gzip,numpy as np
from mathutils import Vector
from mathutils.bvhtree import BVHTree
D=json.load(open('construction-replay-roof-junction/engrave-10.json'));B=BVHTree.FromPolygons([Vector(p)for p in D['vertices']],D['faces'],all_triangles=True);rid=np.array(json.load(gzip.open(os.environ['BENCHY_REPORT']))['faceRegion']);dt=np.dtype([('n','<f4',(3,)),('v','<f4',(3,3)),('a','<u2')]);T=np.frombuffer(open(os.environ['BENCHY_STL'],'rb').read(),dtype=dt,offset=84)['v'].astype(float);rng=np.random.default_rng(12);result={}
for id in [244,246,247,331,332,337,340]:
 Q=T[rid==id];a=np.linalg.norm(np.cross(Q[:,1]-Q[:,0],Q[:,2]-Q[:,0]),axis=1);i=rng.choice(len(Q),12000,p=a/a.sum());u=np.sqrt(rng.random(len(i)));v=rng.random(len(i));P=Q[i,0]*(1-u[:,None])+Q[i,1]*(u*(1-v))[:,None]+Q[i,2]*(u*v)[:,None];e=np.array([B.find_nearest(Vector(q))[3]for q in P]);result[id]={'p95':float(np.percentile(e,95)),'max':float(max(e)),'within0p1':float(np.mean(e<=.1))}
print(result,flush=True);json.dump(result,open('native-roof-junction-validation.json','w'),indent=2)

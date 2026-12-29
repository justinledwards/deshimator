import os,json,gzip,numpy as np
from pathlib import Path
from mathutils import Vector
from mathutils.bvhtree import BVHTree
root=Path('native-projected-cavities');R=json.load(open(root/'manifest.json'))
dt=np.dtype([('normal','<f4',(3,)),('v','<f4',(3,3)),('attr','<u2')]);T=np.frombuffer(open(os.environ['BENCHY_STL'],'rb').read(),dtype=dt,offset=84)['v'].astype(float);rid=np.array(json.load(gzip.open(os.environ['BENCHY_REPORT']))['faceRegion'])
for r in R:
 if not r['valid']:continue
 c=r['operation'];ids=set(c['UpperWalls']+c['LowerWalls']+[c['CeilingPlane'],c['StepPlane']]);Q=json.load(open(root/(r['key']+'.json')));P=np.array(Q['vertices']);F=np.array(Q['faces']);B=BVHTree.FromPolygons([Vector(p) for p in P],F.tolist(),all_triangles=True)
 H=T[np.isin(rid,list(ids))];a=np.linalg.norm(np.cross(H[:,1]-H[:,0],H[:,2]-H[:,0]),axis=1);rng=np.random.default_rng(8);i=rng.choice(len(H),24000,p=a/a.sum());u=np.sqrt(rng.random(len(i)));v=rng.random(len(i));q=H[i,0]*(1-u[:,None])+H[i,1]*(u*(1-v))[:,None]+H[i,2]*(u*v)[:,None]
 e=np.array([B.find_nearest(Vector(p))[3] for p in q]);r['sourceWallValidation']={'samples':len(q),'p95':float(np.percentile(e,95)),'max':float(max(e)),'median':float(np.median(e)),'within0p1':float(np.mean(e<=.1))};print(r['key'],r['sourceWallValidation'],flush=True)
Path('native-projected-cavities-validation.json').write_text(json.dumps(R,indent=2))

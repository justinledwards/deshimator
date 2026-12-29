"""Check native CAD cut volumes against the independently observed source
wall regions, not merely the aperture outline used to infer operations."""
import os,json,gzip,numpy as np
from pathlib import Path
from mathutils import Vector
from mathutils.bvhtree import BVHTree
root=Path('native-projected-cuts');R=json.load(open(root/'manifest.json'))
dt=np.dtype([('normal','<f4',(3,)),('v','<f4',(3,3)),('attr','<u2')]);T=np.frombuffer(open(os.environ['BENCHY_STL'],'rb').read(),dtype=dt,offset=84)['v'].astype(float);rid=np.array(json.load(gzip.open(os.environ['BENCHY_REPORT']))['faceRegion'])
for r in R:
 if not r['valid']:continue
 Q=json.load(open(root/(r['key']+'.json')));P=np.array(Q['vertices']);F=np.array(Q['faces']);B=BVHTree.FromPolygons([Vector(p) for p in P],F.tolist(),all_triangles=True)
 H=T[np.isin(rid,r['walls'])];a=np.linalg.norm(np.cross(H[:,1]-H[:,0],H[:,2]-H[:,0]),axis=1);rng=np.random.default_rng(530);i=rng.choice(len(H),15000,p=a/a.sum());u=np.sqrt(rng.random(len(i)));v=rng.random(len(i));p=H[i,0]*(1-u[:,None])+H[i,1]*(u*(1-v))[:,None]+H[i,2]*(u*v)[:,None]
 e=np.array([B.find_nearest(Vector(q))[3] for q in p]);r['sourceWallValidation']={'p95':float(np.percentile(e,95)),'max':float(max(e)),'median':float(np.median(e)),'within0p1':float(np.mean(e<=.1))};print(r,flush=True)
Path('native-projected-cuts-validation.json').write_text(json.dumps(R,indent=2))

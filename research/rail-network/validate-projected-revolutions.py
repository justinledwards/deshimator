import os,json,gzip,numpy as np
from pathlib import Path
from mathutils import Vector
from mathutils.bvhtree import BVHTree
root=Path('native-projected-revolutions');R=json.load(open(root/'manifest.json'));dt=np.dtype([('normal','<f4',(3,)),('v','<f4',(3,3)),('attr','<u2')]);T=np.frombuffer(open(os.environ['BENCHY_STL'],'rb').read(),dtype=dt,offset=84)['v'].astype(float);rid=np.array(json.load(gzip.open(os.environ['BENCHY_REPORT']))['faceRegion'])
for r in R:
 if not r['valid']:continue
 p=r['operation'];ids=p['CylinderRegions']+p['PlaneRegions'];H=T[np.isin(rid,ids)]
 d=json.load(open(root/(r['key']+'.json')));P=np.array(d['vertices']);F=np.array(d['faces']);B=BVHTree.FromPolygons([Vector(q) for q in P],F.tolist(),all_triangles=True)
 E=np.linalg.norm(np.cross(H[:,1]-H[:,0],H[:,2]-H[:,0]),axis=1);rng=np.random.default_rng(14);i=rng.choice(len(H),16000,p=E/E.sum());u=np.sqrt(rng.random(len(i)));v=rng.random(len(i));Q=H[i,0]*(1-u[:,None])+H[i,1]*(u*(1-v))[:,None]+H[i,2]*(u*v)[:,None]
 e=np.array([B.find_nearest(Vector(q))[3] for q in Q]);r['sourceValidation']={'samples':len(Q),'p95':float(np.percentile(e,95)),'max':float(max(e)),'median':float(np.median(e)),'within0p1':float(np.mean(e<=.1))};print(r['key'],r['sourceValidation'],flush=True)
Path('native-projected-revolutions-validation.json').write_text(json.dumps(R,indent=2))

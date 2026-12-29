import os,json,gzip,numpy as np
from pathlib import Path
from mathutils import Vector
from mathutils.bvhtree import BVHTree
root=Path('native-projected-raised');records=json.load(open(root/'manifest.json'))
dt=np.dtype([('normal','<f4',(3,)),('v','<f4',(3,3)),('attr','<u2')]);T=np.frombuffer(open(os.environ['BENCHY_STL'],'rb').read(),dtype=dt,offset=84)['v'].astype(float);rid=np.array(json.load(gzip.open(os.environ['BENCHY_REPORT']))['faceRegion'])
for r in records:
 if not r['valid']:continue
 p=r['operation'];ids=set(p['TopWalls']+p['LowerWalls']+[q['Region'] for q in p['TopRounds']+p['LowerRounds']])
 # The shared cabin parent extends beyond this additive feature; use
 # actual source regions plus projected feature bounds for validation.
 q=json.load(open(root/(r['key']+'.json')));V=np.array(q['vertices']);F=np.array(q['faces']);B=BVHTree.FromPolygons([Vector(x) for x in V],F.tolist(),all_triangles=True)
 H=T[np.isin(rid,list(ids))];a=np.linalg.norm(np.cross(H[:,1]-H[:,0],H[:,2]-H[:,0]),axis=1);rng=np.random.default_rng(17);i=rng.choice(len(H),24000,p=a/a.sum());u=np.sqrt(rng.random(len(i)));v=rng.random(len(i));Q=H[i,0]*(1-u[:,None])+H[i,1]*(u*(1-v))[:,None]+H[i,2]*(u*v)[:,None]
 lo,hi=V.min(0),V.max(0);tol=.0001*np.linalg.norm(hi-lo);mask=np.all((Q>=lo-tol)&(Q<=hi+tol),axis=1);Q=Q[mask]
 e=np.array([B.find_nearest(Vector(x))[3] for x in Q]);r['outerValidation']={'samples':len(Q),'p95':float(np.percentile(e,95)),'max':float(max(e)),'median':float(np.median(e)),'within0p1':float(np.mean(e<=.1))};print(r['key'],r['outerValidation'],flush=True)
Path('native-projected-raised-validation.json').write_text(json.dumps(records,indent=2))

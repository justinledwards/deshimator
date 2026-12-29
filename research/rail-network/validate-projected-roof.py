import os,json,gzip,numpy as np
from pathlib import Path
from mathutils import Vector
from mathutils.bvhtree import BVHTree
root=Path('native-projected-roofs');records=json.load(open(root/'manifest.json'));D=json.load(open('auto-projected-operations.json'))
dt=np.dtype([('normal','<f4',(3,)),('v','<f4',(3,3)),('attr','<u2')]);T=np.frombuffer(open(os.environ['BENCHY_STL'],'rb').read(),dtype=dt,offset=84)['v'].astype(float);rid=np.array(json.load(gzip.open(os.environ['BENCHY_REPORT']))['faceRegion'])
for r in records:
 if not r['valid']:continue
 q=r['operation'];ids=set(q['SideWalls']+[q['TopPlane']]+q['BottomRadiusEvidence']+q['CornerEvidence']);ids.update(f['Region'] for f in D['Fillets'] if f['Accepted'] and q['TopPlane']in f['Parents'] and any(i in q['SideWalls'] for i in f['Parents']))
 H=T[np.isin(rid,list(ids))];a=np.linalg.norm(np.cross(H[:,1]-H[:,0],H[:,2]-H[:,0]),axis=1);rng=np.random.default_rng(3);i=rng.choice(len(H),24000,p=a/a.sum());u=np.sqrt(rng.random(len(i)));v=rng.random(len(i));Q=H[i,0]*(1-u[:,None])+H[i,1]*(u*(1-v))[:,None]+H[i,2]*(u*v)[:,None]
 d=json.load(open(root/(r['key']+'.json')));P=np.array(d['vertices']);F=np.array(d['faces']);B=BVHTree.FromPolygons([Vector(p) for p in P],F.tolist(),all_triangles=True)
 e=np.array([B.find_nearest(Vector(p))[3] for p in Q]);r['validation']={'n':len(Q),'p95':float(np.percentile(e,95)),'max':float(max(e)),'median':float(np.median(e)),'within0p1':float(np.mean(e<=.1))};print(r['key'],r['validation'],flush=True)
Path('native-projected-roofs-validation.json').write_text(json.dumps(records,indent=2))

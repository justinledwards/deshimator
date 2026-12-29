"""Compare recovered native cabin-core STEP tessellation to observed source
supports. Unmodeled decorative surrounds/roof excluded; no full-model
coverage claimed."""
import os,json,gzip,numpy as np
from pathlib import Path
from mathutils import Vector
from mathutils.bvhtree import BVHTree
D=json.load(open('auto-projected-operations.json'));records=json.load(open('native-projected-enclosures/manifest.json'))
dt=np.dtype([('normal','<f4',(3,)),('v','<f4',(3,3)),('attr','<u2')]);T=np.frombuffer(open(os.environ['BENCHY_STL'],'rb').read(),dtype=dt,offset=84)['v'].astype(float);rid=np.array(json.load(gzip.open(os.environ['BENCHY_REPORT']))['faceRegion'])
def sample(H,n,seed):
 a=np.linalg.norm(np.cross(H[:,1]-H[:,0],H[:,2]-H[:,0]),axis=1);rng=np.random.default_rng(seed);i=rng.choice(len(H),n,p=a/a.sum());u=np.sqrt(rng.random(n));v=rng.random(n);return H[i,0]*(1-u[:,None])+H[i,1]*(u*(1-v))[:,None]+H[i,2]*(u*v)[:,None]
for r in records:
 if not r['valid']:continue
 e=r['operation'];c=next(x for x in D['Cavities'] if x['Valid'] and x['CeilingPlane']==e['CeilingPlane'])
 outer=set(i for g in e['OuterPlaneGroups'] for i in g)+set() if False else set(i for g in e['OuterPlaneGroups'] for i in g)
 outer.update(f['Region'] for f in e['Rounds']);inner=set(c['UpperWalls']+c['LowerWalls']+[c['StepPlane']])
 links=outer|inner;holes=set()
 for q in D['Cuts']:
  if q['Accepted'] and q['StopPlane']is not None and 'through_cut' in q['Kind'] and (q['Plane']in links or q['StopPlane']in links):holes.update(q['Walls'])
 for q in D.get('OpenCuts',[]):
  if q['Valid'] and (q['Plane']in links or q['OppositePlane']in links):holes.update(q['Legs']+[q['Arch']['Region']])
 M=json.load(open('native-projected-enclosures/'+r['key']+'.json'));P=np.array(M['vertices']);F=np.array(M['faces']);B=BVHTree.FromPolygons([Vector(p) for p in P],F.tolist(),all_triangles=True)
 lo,hi=P.min(0),P.max(0);tol=np.linalg.norm(hi-lo)*.001
 report={}
 for name,ids in [('outer',outer),('interior',inner),('cutWalls',holes)]:
  Q=sample(T[np.isin(rid,list(ids))],24000,91);Q=Q[np.all((Q>=lo-tol)&(Q<=hi+tol),axis=1)]
  z=np.array([B.find_nearest(Vector(p))[3] for p in Q]);report[name]={'n':len(z),'p95':float(np.percentile(z,95)),'max':float(max(z)),'median':float(np.median(z)),'within0p1':float(np.mean(z<=.1))}
 r['validation']=report;print(r['key'],report,flush=True)
Path('native-projected-enclosure-validation.json').write_text(json.dumps(records,indent=2))

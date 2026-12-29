import os,json,gzip,numpy as np
from mathutils import Vector
from mathutils.bvhtree import BVHTree
D=json.load(open('discovered-shell-operations.json'));g=D['shellCandidates'][0];deck=D['deckCandidates'][0]
dt=np.dtype([('normal','<f4',(3,)),('v','<f4',(3,3)),('attr','<u2')]);T=np.frombuffer(open(os.environ['BENCHY_STL'],'rb').read(),dtype=dt,offset=84)['v'].astype(float);rid=np.array(json.load(gzip.open(os.environ['BENCHY_REPORT']))['faceRegion'])
def sample(H,n,seed):
 ar=np.linalg.norm(np.cross(H[:,1]-H[:,0],H[:,2]-H[:,0]),axis=1);rng=np.random.default_rng(seed);i=rng.choice(len(H),n,p=ar/ar.sum());u=np.sqrt(rng.random(n));v=rng.random(n);return H[i,0]*(1-u[:,None])+H[i,1]*(u*(1-v))[:,None]+H[i,2]*(u*v)[:,None]
tests={}
for label,ids in [('inner',g['inner']),('floorBlend',[deck['blend']])]:
 H=T[np.isin(rid,ids)];P0=sample(H,40000,55);m=(P0[:,0]<-20)&(P0[:,2]>8.5)&(P0[:,2]<10.5);tests[label]=P0[m]
out=[]
for count in [4,5,7,9]:
 for rec in json.load(open(f'native-cavity-simpler-{count}.json')):
  if not rec['valid']:continue
  Q=json.load(open(rec['file']));P=np.array(Q['vertices']);F=np.array(Q['faces']);B=BVHTree.FromPolygons([Vector(v) for v in P],F.tolist(),all_triangles=True)
  validation={}
  for label,p in tests.items():
   e=np.array([B.find_nearest(Vector(v))[3] for v in p]);validation[label]={'n':len(p),'p95':float(np.percentile(e,95)),'max':float(max(e)),'median':float(np.median(e))}
  r={'sections':count,**rec,'validation':validation};print(r,flush=True);out.append(r)
json.dump(out,open('native-cavity-simple-validation.json','w'),indent=2)

"""Test operation discovery independently of upstream segmentation: rotate,
scale, translate the input triangles and relabel all region IDs, preserving
segmentation topology. No transformed scans published."""
import json,gzip,numpy as np,os
from pathlib import Path
src=os.environ['BENCHY_STL'];rp=os.environ['BENCHY_REPORT']
D=json.load(gzip.open(rp));rng=np.random.default_rng(701)
Q,R=np.linalg.qr(rng.normal(size=(3,3)))
if np.linalg.det(Q)<0:Q[:,0]*=-1
scale=1.7;b=np.array([73.,-31.,12.])
dt=np.dtype([('normal','<f4',(3,)),('v','<f4',(3,3)),('attr','<u2')]);A=np.frombuffer(open(src,'rb').read(),dtype=dt,offset=84).copy()
A['v']=(A['v']@Q.T)*scale+b;A['normal']=A['normal']@Q.T
perm=rng.permutation([r['id'] for r in D['regions']]);mp={r['id']:int(i) for r,i in zip(D['regions'],perm)}
D['area']*=scale*scale;old_face_ids=np.array(D['faceRegion'])
D['faceRegion']=[mp.get(int(i),int(i)) for i in old_face_ids]
for r in D['regions']:
 i=r['id'];r['id']=mp[i];r['area']*=scale*scale
 for k in ['neighbors','supports']:
  if k in r:r[k]=[mp[j] for j in r[k]]
 m=r.get('model')
 if m:
  if 'origin' in m:m['origin']=(np.array(m['origin'])@Q.T*scale+b).tolist()
  if 'axis' in m:m['axis']=(np.array(m['axis'])@Q.T).tolist()
  if 'radius' in m:m['radius']*=scale
 p=A['v'][old_face_ids==i].reshape(-1,3)
 if len(p):r['min']=p.min(0).tolist();r['max']=p.max(0).tolist()
with open('/tmp/ben-invariance.stl','wb') as f:
 f.write(b'Invariant shell operation discovery'.ljust(80,b' '));f.write(len(A).to_bytes(4,'little'));f.write(A.tobytes())
with gzip.open('/tmp/ben-invariance.json.gz','wt') as f:json.dump(D,f)
Path('/tmp/ben-invariance-map.json').write_text(json.dumps({'regionMap':mp,'scale':scale,'rotation':Q.tolist(),'translation':b.tolist()}))

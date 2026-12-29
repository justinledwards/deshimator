import os
import numpy as np,json,gzip
from pathlib import Path
from mathutils import Vector
from mathutils.bvhtree import BVHTree
dt=np.dtype([('normal','<f4',(3,)),('v','<f4',(3,3)),('attr','<u2')]);T=np.frombuffer(open(os.environ['BENCHY_STL'],'rb').read(),dtype=dt,offset=84)['v'].astype(float);rid=np.array(json.load(gzip.open(Path(os.environ.get('BENCHY_REPORT','../meshfeatures/results/benchy.json.gz'))))['faceRegion'])
ids=[576,31,38,39,40,37,36,42,24,28,34,29,30,25,26,33,45]
H=T[np.isin(rid,ids)];hr=rid[np.isin(rid,ids)]
P,I=np.unique(H.reshape(-1,3),axis=0,return_inverse=True);tree=BVHTree.FromPolygons([Vector(p) for p in P],I.reshape(-1,3).tolist(),all_triangles=True)
D=json.load(open('assembled-stern-flow-hull.json'));P=np.array(D['vertices']);F=np.array(D['faces']);model=BVHTree.FromPolygons([Vector(p) for p in P],F.tolist(),all_triangles=True)
# Row sections are diagnostics only, not reconstruction geometry.
rows=[]
for z in [1,3,5,7,9,11,13,15,17,19]:
 xs=np.linspace(4,17,521);y=[];nr=[];regs=[];e=[]
 for x in xs:
  p,n,k,_=tree.ray_cast(Vector((x,50,z)),Vector((0,-1,0)),100)
  y.append(p[1] if p else np.nan);nr.append(list(n) if n else [np.nan]*3);regs.append(int(hr[k]) if p else -1)
  e.append(model.find_nearest(p)[3] if p else np.nan)
 y=np.array(y);e=np.array(e);nr=np.array(nr);ang=np.unwrap(np.arctan2(-nr[:,0],nr[:,1]));m=np.isfinite(e)
 if not np.any(m):continue
 i=np.nanargmax(e);regchanges=[(round(xs[j],3),regs[j]) for j in range(1,len(xs)) if regs[j]!=regs[j-1]]
 print('z',z,'max',round(e[i],4),'x',round(xs[i],3),'y',round(y[i],3),'reg',regs[i],'region changes',regchanges,flush=True)
 # List samples of profile near worst join
 if z in [5,9,13,17]:
  for j in range(max(0,i-50),min(len(xs),i+51),5):print(round(xs[j],3),round(y[j],4),round(float(ang[j]),4),regs[j],round(e[j],4),flush=True)
 rows.append({'z':z,'x':xs.tolist(),'y':y.tolist(),'n':nr.tolist(),'regions':regs,'error':e.tolist()})
Path('bow-join-section-diagnostic.json').write_text(json.dumps(rows,separators=(',',':')))

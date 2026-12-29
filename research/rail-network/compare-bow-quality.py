import json,numpy as np
from pathlib import Path
from mathutils import Vector
from mathutils.bvhtree import BVHTree
src=open('tangent-loft-network.py').read();exec(src[:src.index('# Single joint solve')])
Q,N=ptest,Ntest
m=(Q[:,0]>=4.05)&(Q[:,0]<=16.95)&(Q[:,2]>=.05)&(Q[:,2]<=19.95)&(Q[:,1]>2)&(abs(N[:,1])>.4)
Q=Q[m];N=N[m]
out={}
for name in ['flow','quality','ultra']:
 D=json.load(open('assembled-'+name+'-bow-parent-hull.json'));V=np.array(D['vertices']);F=np.array(D['faces']);B=BVHTree.FromPolygons([Vector(p) for p in V],F.tolist(),all_triangles=True)
 e=[];ang=[]
 for p,n in zip(Q,N):
  q,m,k,d=B.find_nearest(Vector(p));e.append(d);ang.append(np.degrees(np.arccos(np.clip(abs(n@np.asarray(m)),0,1))))
 out[name]={'triangles':len(F),'heldout':stat(np.array(e)),'normal_degrees':stat(np.array(ang)),'samples':len(Q)};print(name,out[name],flush=True)
Path('bow-quality-comparison.json').write_text(json.dumps(out,indent=2))

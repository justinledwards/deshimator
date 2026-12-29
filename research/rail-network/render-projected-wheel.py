import os,json,gzip,numpy as np
from mathutils import Vector
from mathutils.bvhtree import BVHTree
from pathlib import Path
rec=next(r for r in json.load(open('native-projected-revolutions-validation.json')) if r['valid'] and len(r['operation']['CylinderRegions'])==3 and r['sourceValidation']['p95']<.01);p=rec['operation']
dt=np.dtype([('normal','<f4',(3,)),('v','<f4',(3,3)),('attr','<u2')]);T=np.frombuffer(open(os.environ['BENCHY_STL'],'rb').read(),dtype=dt,offset=84)['v'].astype(float);rid=np.array(json.load(gzip.open(os.environ['BENCHY_REPORT']))['faceRegion'])
source=T[np.isin(rid,p['CylinderRegions']+p['PlaneRegions'])];d=json.load(open('native-projected-revolutions/'+rec['key']+'.json'));P=np.array(d['vertices']);F=np.array(d['faces']);lo,hi=P.min(0),P.max(0)
def bvh(Q):
 P,I=np.unique(Q.reshape(-1,3),axis=0,return_inverse=True);return BVHTree.FromPolygons([Vector(p) for p in P],I.reshape(-1,3).tolist(),all_triangles=True)
def render(groups,name):
 trees=[(bvh(Q),np.array(col)) for Q,col in groups];d=Vector((-1,-.65,.5)).normalized();right=Vector((0,0,1)).cross(d).normalized();up=d.cross(right).normalized();org=Vector((lo+hi)/2)+d*65;light=(d*.75+up*.7-right*.4).normalized();W=950;H=850;arr=np.empty((H,W,3),np.uint8);arr[:]=[15,22,31]
 for j in range(H):
  y=(.5-(j+.5)/H)*13
  for i in range(W):
   x=((i+.5)/W-.5)*14;o=org+right*x+up*y;dist=140;col=None
   for tree,c in trees:
    p,n,k,s=tree.ray_cast(o,-d,dist)
    if p is not None and s<dist:
     dist=s
     if n.dot(d)<0:n=-n
     col=c*(.35+.65*max(0,n.dot(light)))
   if col is not None:arr[j,i]=np.minimum(255,col).astype(np.uint8)
 with open(name+'.ppm','wb') as f:f.write(f'P6\n{W} {H}\n255\n'.encode());f.write(arr.tobytes())
gold=(221,190,134)
render([(source,gold)],'wheel-source')
render([(P[F],gold)],'wheel-native')

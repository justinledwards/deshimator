import os
import numpy as np,json
from mathutils import Vector
from mathutils.bvhtree import BVHTree
dt=np.dtype([('normal','<f4',(3,)),('v','<f4',(3,3)),('attr','<u2')]);T=np.frombuffer(open(os.environ['BENCHY_STL'],'rb').read(),dtype=dt,offset=84)['v'].astype(float);P,I=np.unique(T.reshape(-1,3),axis=0,return_inverse=True);source=BVHTree.FromPolygons([Vector(v) for v in P],I.reshape(-1,3).tolist(),all_triangles=True)
D=json.load(open('hull-with-analytic-bottom.json'));P=np.array(D['vertices']);F=np.array(D['faces']);ours=BVHTree.FromPolygons([Vector(v) for v in P],F.tolist(),all_triangles=True)
def render(tree,name,W=1400,H=730):
 bg=[12,19,28];arr=np.empty((H,W,3),dtype=np.uint8);arr[:]=bg
 d=Vector((0,0,-1));light=Vector((-.35,.65,-1)).normalized();scale=45/W
 for j in range(H):
  y=(.5-(j+.5)/H)*H*scale
  for i in range(W):
   x=(i+.5)*scale-28
   p,n,k,_=tree.ray_cast(Vector((x,y,-100)),Vector((0,0,1)),200)
   if p is None:continue
   if n.dot(d)<0:n=-n
   s=.34+.64*max(0,n.dot(light))
   arr[j,i]=np.minimum(255,np.array([211,192,157])*s).astype(np.uint8)
 with open(name+'.ppm','wb') as f:f.write(f'P6\n{W} {H}\n255\n'.encode());f.write(arr.tobytes())
render(source,'bottom-plan-original');render(ours,'bottom-plan-analytic')

import os
import numpy as np,json,math
from mathutils import Vector
from mathutils.bvhtree import BVHTree
dt=np.dtype([('normal','<f4',(3,)),('v','<f4',(3,3)),('attr','<u2')]);T=np.frombuffer(open(os.environ['BENCHY_STL'],'rb').read(),dtype=dt,offset=84)['v'].astype(float);P,I=np.unique(T.reshape(-1,3),axis=0,return_inverse=True);source=BVHTree.FromPolygons([Vector(v) for v in P],I.reshape(-1,3).tolist(),all_triangles=True)
D=json.load(open('hull-bow-parent-with-cap.json'));P=np.array(D['vertices']);F=np.array(D['faces']);model=BVHTree.FromPolygons([Vector(v) for v in P],F.tolist(),all_triangles=True)
def render(tree,other,view,center,name,width=19,height=15,W=1200,H=945,error=False):
 d=Vector(view).normalized();right=Vector((0,0,1)).cross(d).normalized();up=d.cross(right).normalized();origin=Vector(center)+d*150;li=(-right*.5+up*.9+d*.5).normalized();arr=np.empty((H,W,3),dtype=np.uint8);arr[:]=[16,23,34]
 for j in range(H):
  y=(.5-(j+.5)/H)*height
  for i in range(W):
   x=((i+.5)/W-.5)*width;p,n,k,_=tree.ray_cast(origin+right*x+up*y,-d,320)
   if p is None:continue
   if n.dot(d)<0:n=-n
   val=.40+.60*max(0,n.dot(li))
   if error:
    err=other.find_nearest(p)[3];q=min(1,err/.2)
    col=np.array([70+185*q,204*(1-q)+50*q,227*(1-q)+30*q])
   else: col=np.array([213,192,161])
   arr[j,i]=np.minimum(255,col*val).astype(np.uint8)
 with open(name+'.ppm','wb') as f:f.write(f'P6\n{W} {H}\n255\n'.encode());f.write(arr.tobytes())

D=json.load(open('hull-adaptive-bottom-with-cap.json'));P=np.array(D['vertices']);F=np.array(D['faces']);old=BVHTree.FromPolygons([Vector(v) for v in P],F.tolist(),all_triangles=True)
for label,tree in [('original',source),('previous',old),('new',model)]:
 render(tree,source,(1,1.5,.15),(10,13,12),'bow-parent-'+label,width=19,height=15,W=1000,H=790)
 if label!='original':render(tree,source,(1,1.5,.15),(10,13,12),'bow-parent-'+label+'-error',width=19,height=15,W=1000,H=790,error=True)

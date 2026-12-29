import numpy as np,json,math
from mathutils import Vector
from mathutils.bvhtree import BVHTree
D=json.load(open('hull-with-bottom-relief.json'));P=np.array(D['vertices']);F=np.array(D['faces']);tree=BVHTree.FromPolygons([Vector(p) for p in P],F.tolist(),all_triangles=True)
def render(view,name,W,H,width,height):
 d=Vector(view).normalized();right=Vector((0,0,1)).cross(d).normalized();up=d.cross(right).normalized();center=Vector((0,0,12));origin=center+d*150
 li=(-right*.6+up*.9+d*.75).normalized();li2=(right*.8+up*.15+d*.4).normalized();bg=np.array([12,19,28],dtype=np.uint8);arr=np.empty((H,W,3),dtype=np.uint8);arr[:]=bg
 base=np.array([217,181,124])
 for j in range(H):
  y=(.5-(j+.5)/H)*height
  for i in range(W):
   x=((i+.5)/W-.5)*width;p,n,k,_=tree.ray_cast(origin+right*x+up*y,-d,320)
   if p is None:continue
   if n.dot(d)<0:n=-n
   shadow=1.
   if n.dot(li)>0:
    p2,_,_,_=tree.ray_cast(p+n*.025,li,120)
    if p2 is not None:shadow=.5
   s=.3+.60*max(0,n.dot(li))*shadow+.14*max(0,n.dot(li2))
   arr[j,i]=np.minimum(255,base*s).astype(np.uint8)
 with open(name+'.ppm','wb') as fp:fp.write(f'P6\n{W} {H}\n255\n'.encode());fp.write(arr.tobytes())
render((1,-1.6,.55),'joined-bow',1600,1020,73,46.5)
render((-.3,-1,-.85),'joined-bottom',1600,1020,73,46.5)

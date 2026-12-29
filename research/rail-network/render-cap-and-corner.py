import os
import numpy as np,json,math
from mathutils import Vector
from mathutils.bvhtree import BVHTree
D=json.load(open('hull-with-cap-constrained.json'));P=np.array(D['vertices']);F=np.array(D['faces']);hull=BVHTree.FromPolygons([Vector(p) for p in P],F.tolist(),all_triangles=True)
D=json.load(open('stern-corner-generated.json'));P=np.array(D['vertices']);F=np.array(D['faces']);corner=BVHTree.FromPolygons([Vector(p) for p in P],F.tolist(),all_triangles=True)
dt=np.dtype([('normal','<f4',(3,)),('v','<f4',(3,3)),('attr','<u2')]);T=np.frombuffer(open(os.environ['BENCHY_STL'],'rb').read(),dtype=dt,offset=84)['v'].astype(float);P,I=np.unique(T.reshape(-1,3),axis=0,return_inverse=True);source=BVHTree.FromPolygons([Vector(p) for p in P],I.reshape(-1,3).tolist(),all_triangles=True)
def render(view,center,name,W,H,width,height,tree,overlay=None):
 d=Vector(view).normalized();right=Vector((0,0,1)).cross(d).normalized();up=d.cross(right).normalized();origin=Vector(center)+d*150;li=(-right*.65+up*.95+d*.7).normalized();li2=(right*.7+up*.1+d*.4).normalized();arr=np.empty((H,W,3),dtype=np.uint8);arr[:]=[12,19,28]
 for j in range(H):
  y=(.5-(j+.5)/H)*height
  for i in range(W):
   x=((i+.5)/W-.5)*width;ray=origin+right*x+up*y;p,n,k,dist=tree.ray_cast(ray,-d,320);base=np.array([217,181,124])
   if overlay is not None:
    q,m,_,dd=overlay.ray_cast(ray,-d,320)
    # Color independently generated corner strip gold even when difference
    # is below tessellation error; gray is actual source for context.
    if q is not None and (p is None or dd<=dist+.02):p,n=q,m
    else:base=np.array([122,149,168])
   if p is None:continue
   if n.dot(d)<0:n=-n
   sh=1.
   if n.dot(li)>0:
    p2,_,_,_=tree.ray_cast(p+n*.025,li,120)
    if p2 is not None:sh=.65
   s=.32+.60*max(0,n.dot(li))*sh+.14*max(0,n.dot(li2));arr[j,i]=np.minimum(255,base*s).astype(np.uint8)
 with open(name+'.ppm','wb') as f:f.write(f'P6\n{W} {H}\n255\n'.encode());f.write(arr.tobytes())
render((1.2,-1.6,.7),(0,0,13),'cap-joined-pic',1600,1020,73,46.5,hull)
render((-1,1.25,.18),(-26,9,4.5),'stern-corner-pic',1200,1000,15,12.5,source,corner)
